package ecr

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecr"
	"github.com/aws/aws-sdk-go-v2/service/ecr/types"
)

func (f *fakeAWS) BatchDeleteImage(_ context.Context, in *ecr.BatchDeleteImageInput, _ ...func(*ecr.Options)) (*ecr.BatchDeleteImageOutput, error) {
	for _, id := range in.ImageIds {
		f.deleted = append(f.deleted, *in.RepositoryName+"@"+aws.ToString(id.ImageDigest)+aws.ToString(id.ImageTag))
	}
	return &ecr.BatchDeleteImageOutput{Failures: f.failures}, f.denied["BatchDeleteImage"]
}

func TestDeleteImage(t *testing.T) {
	images := []types.ImageDetail{
		index(image("i2", 12, 1, "2.0")), image("arm2", 12, 1), image("d1", 9, 1, "1.0", "stable"), image("d0", 8, 1, "0.9"),
	}
	use := func(address, digest string) []Use { return []Use{{Name: "api", Address: address, Digest: digest}} }
	for name, test := range map[string]struct {
		digest string
		uses   []Use
		used   bool
	}{
		"unused":                            {"d1", nil, false},
		"another image is used":             {"d1", use(orders.URI+":0.9", "d0"), false},
		"used":                              {"d1", use(orders.URI+":1.0", "d1"), true},
		"used by its digest only":           {"d1", use(orders.URI+"@d1", ""), true},
		"used, but the digest is not known": {"d1", use(orders.URI+":stable", ""), true},
		// New tasks would look for the tag.
		"tasks run an older image with its tag": {"d1", use(orders.URI+":stable", "gone"), true},
		"an index whose part is used":           {"i2", use(orders.URI+":2.0", "arm2"), true},
		"a part of an index that is used":       {"arm2", use(orders.URI+":2.0", "i2"), true},
		"a part that is used":                   {"arm2", use(orders.URI+":2.0", "arm2"), true},
		"a copy in another registry is used":    {"d1", use(prodURI+"orders:1.0", "d1"), false},
		"another repository":                    {"d1", use(uriPrefix+"orders/api:1.0", "d1"), false},
	} {
		t.Run(name, func(t *testing.T) {
			s, f := newFixture(t)
			f.repositories, f.images["orders"] = []types.Repository{repository("orders")}, images
			f.uses = map[string][]Use{"prod": test.uses}
			err := s.DeleteImage(t.Context(), "dev", "orders", test.digest, "orders")
			if test.used {
				if !errors.Is(err, errInUse) || !strings.Contains(err.Error(), "api") || len(f.deleted) != 0 {
					t.Errorf("error %v, deleted %v", err, f.deleted)
				}
				return
			}
			if err != nil || len(f.deleted) != 1 || f.deleted[0] != "orders@"+test.digest {
				t.Errorf("error %v, deleted %v", err, f.deleted)
			}
		})
	}
}

func TestDeleteImageKeepsEveryPossibleIndex(t *testing.T) {
	pushed := func(d types.ImageDetail, minutes int) types.ImageDetail {
		d.ImagePushedAt = aws.Time(at(12).Add(time.Duration(minutes) * time.Minute))
		return d
	}
	// The tag has moved to the second build. The first one still runs.
	images := []types.ImageDetail{
		pushed(image("part1", 0, 1), 0), pushed(index(image("build1", 0, 1)), 1),
		pushed(image("part2", 0, 1), 5), pushed(index(image("build2", 0, 1, "latest")), 6),
		pushed(index(image("old", 0, 1, "0.9")), -30),
	}
	for digest, used := range map[string]bool{"build1": true, "build2": true, "part1": true, "old": false} {
		s, f := newFixture(t)
		f.repositories, f.images["orders"] = []types.Repository{repository("orders")}, images
		f.uses = map[string][]Use{"prod": {{Name: "api", Address: orders.URI + ":latest", Digest: "part1"}}}
		if err := s.DeleteImage(t.Context(), "dev", "orders", digest, "orders"); errors.Is(err, errInUse) != used || !used && err != nil {
			t.Errorf("%s: error %v, want in use: %v", digest, err, used)
		}
	}
}

func TestDeleteImageRefuses(t *testing.T) {
	denied := errors.New("denied")
	for name, test := range map[string]struct {
		change        func(*fakeAWS)
		digest, typed string
		want          error
	}{
		"not confirmed": {func(*fakeAWS) {}, "d1", "order", errNotAllowed},
		"no such image": {func(*fakeAWS) {}, "gone", "orders", errNoImage},
		// Nobody knows whether it runs there.
		"a stage that cannot be read": {func(f *fakeAWS) { f.usesError = map[string]error{"prod": denied} }, "d1", "orders", denied},
		"images that cannot be read":  {func(f *fakeAWS) { f.denied["DescribeImages"] = denied }, "d1", "orders", denied},
	} {
		s, f := newFixture(t)
		f.repositories, f.images["orders"] = []types.Repository{repository("orders")}, []types.ImageDetail{image("d1", 9, 1, "1.0")}
		test.change(f)
		if err := s.DeleteImage(t.Context(), "dev", "orders", test.digest, test.typed); !errors.Is(err, test.want) || len(f.deleted) != 0 {
			t.Errorf("%s: error %v, want %v, deleted %v", name, err, test.want, f.deleted)
		}
	}
}

func TestDeleteImageLooksAgain(t *testing.T) {
	s, f := newFixture(t)
	f.repositories, f.images["orders"] = []types.Repository{repository("orders")}, []types.ImageDetail{image("d1", 9, 1, "1.0")}
	since := time.Now()
	if _, err := s.Placements(t.Context(), "dev", orders, []string{"dev", "prod"}, since); err != nil {
		t.Fatal(err)
	}
	f.uses = map[string][]Use{"prod": {{Name: "new", Address: orders.URI + ":1.0", Digest: "d1"}}}
	if err := s.DeleteImage(t.Context(), "dev", "orders", "d1", "orders"); !errors.Is(err, errInUse) {
		t.Errorf("error %v, a task that has just started is overlooked", err)
	}
	f.uses = nil
	if err := s.DeleteImage(t.Context(), "dev", "orders", "d1", "orders"); err != nil {
		t.Fatal(err)
	}
	f.images["orders"] = nil
	if o, err := s.Overview(t.Context(), "dev", orders, since); err != nil || o.Count != 0 {
		t.Errorf("Overview = %+v, %v, still has the image", o, err)
	}
}

func TestDeleteImageReportsFailures(t *testing.T) {
	s, f := newFixture(t)
	f.repositories, f.images["orders"] = []types.Repository{repository("orders")}, []types.ImageDetail{image("d1", 9, 1)}
	f.failures = []types.ImageFailure{{FailureCode: types.ImageFailureCodeImageReferencedByManifestList, FailureReason: aws.String("part of a list")}}
	if err := s.DeleteImage(t.Context(), "dev", "orders", "d1", "orders"); err == nil || !strings.Contains(err.Error(), "part of a list") {
		t.Errorf("error %v, want the reason of AWS", err)
	}
	// The SDK repeats a request whose answer got lost.
	f.failures[0].FailureCode = types.ImageFailureCodeImageNotFound
	if err := s.DeleteImage(t.Context(), "dev", "orders", "d1", "orders"); err != nil {
		t.Errorf("error %v for an image that is gone", err)
	}
	f.denied["BatchDeleteImage"] = errors.New("denied")
	if err := s.DeleteImage(t.Context(), "dev", "orders", "d1", "orders"); !errors.Is(err, f.denied["BatchDeleteImage"]) {
		t.Errorf("error %v", err)
	}
}
