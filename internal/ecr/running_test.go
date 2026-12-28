package ecr

import (
	"cmp"
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecr/types"
)

const prodURI = "444455556666.dkr.ecr.eu-central-1.amazonaws.com/"

var orders = Repository{ARN: arnPrefix + "orders", Name: "orders", URI: uriPrefix + "orders", Registry: registry}

func TestParseAddress(t *testing.T) {
	place := func(registry, region, name string) place { return place{registry, region, name} }
	for text, want := range map[string]address{
		uriPrefix + "orders:1.0":                                    {place(registry, "eu-central-1", "orders"), "1.0", ""},
		uriPrefix + "base/python@sha256:a":                          {place(registry, "eu-central-1", "base/python"), "", "sha256:a"},
		uriPrefix + "orders:1.0@sha256:a":                           {place(registry, "eu-central-1", "orders"), "1.0", "sha256:a"},
		uriPrefix + "orders":                                        {place(registry, "eu-central-1", "orders"), "latest", ""},
		registry + ".dkr.ecr-fips.us-east-1.amazonaws.com/orders:1": {place(registry, "us-east-1", "orders"), "1", ""},
		registry + ".dkr.ecr.cn-north-1.amazonaws.com.cn/orders:1":  {place(registry, "cn-north-1", "orders"), "1", ""},
		registry + ".dkr-ecr.eu-central-1.on.aws/orders:1":          {place(registry, "eu-central-1", "orders"), "1", ""},
	} {
		if got, ok := parseAddress(text); !ok || got != want {
			t.Errorf("parseAddress(%q) = %+v, %v, want %+v", text, got, ok, want)
		}
	}
	for _, text := range []string{"", "nginx:latest", "public.ecr.aws/nginx/nginx:1", "docker.io/" + uriPrefix + "orders:1"} {
		if got, ok := parseAddress(text); ok {
			t.Errorf("parseAddress(%q) = %+v, want nothing", text, got)
		}
	}
}

// placements describes what runs in each stage like "dev: 1.42.0 (0)", with how
// many images it is behind.
func placements(t *testing.T, s *Service, stages ...string) []string {
	t.Helper()
	found, err := s.Placements(t.Context(), "dev", orders, stages, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, p := range found {
		var versions []string
		for _, v := range p.Versions {
			behind := "?"
			if v.Behind != nil {
				behind = string(rune('0' + *v.Behind))
			}
			text := cmp.Or(v.Tag, "untagged") + " (" + behind + ")"
			if v.ByTag {
				text += " by tag"
			}
			if v.Digest == "" {
				text += " gone"
			}
			versions = append(versions, text)
		}
		lines = append(lines, strings.TrimSpace(p.StageID+": "+strings.Join(versions, ", ")+" "+p.Error))
	}
	return lines
}

func TestPlacements(t *testing.T) {
	plain := []types.ImageDetail{
		image("d3", 12, 1, "1.42.0", "latest"), image("d2", 11, 1, "1.41.4"), image("sig", 11, 1, signedTag), image("d1", 10, 1, "1.41.3"), image("d0", 9, 1, "1.41.2"),
	}
	// Each index comes a moment after its parts.
	parts := []types.ImageDetail{
		index(image("i2", 12, 1, "2.0")), image("arm2", 12, 1), image("amd2", 12, 1), index(image("i1", 10, 1, "1.0", "stable")), image("arm1", 10, 1), image("amd1", 10, 1),
	}
	for i, d := range parts {
		if len(d.ImageTags) == 0 {
			parts[i].ImagePushedAt = aws.Time(d.ImagePushedAt.Add(-time.Minute))
		}
	}
	use := func(address, digest string) Use {
		return Use{Kind: UseService, Name: "api", Address: address, Digest: digest}
	}
	for name, test := range map[string]struct {
		images    []types.ImageDetail
		dev, prod []Use
		want      []string
	}{
		"a shared registry": {
			plain, []Use{use(orders.URI+":1.42.0", "d3")}, []Use{use(orders.URI+":1.41.3", "d1")},
			[]string{"dev: 1.42.0 (0)", "prod: 1.41.3 (2)"},
		},
		"a registry each, with the same images": {
			plain, []Use{use(orders.URI+":1.42.0", "d3")}, []Use{use(prodURI+"orders:1.41.3", "d1")},
			[]string{"dev: 1.42.0 (0)", "prod: 1.41.3 (2)"},
		},
		"a registry each, with images built twice": {
			plain, []Use{use(orders.URI+":1.42.0", "d3")}, []Use{use(prodURI+"orders:1.41.4", "other")},
			[]string{"dev: 1.42.0 (0)", "prod: 1.41.4 (1) by tag"},
		},
		"nothing in common": {
			plain, []Use{use(orders.URI+":1.42.0", "d3")}, []Use{use(prodURI+"orders:7", "other"), use(prodURI+"orders:latest", "another")},
			[]string{"dev: 1.42.0 (0)", "prod: 7 (?) gone, latest (?) gone"},
		},
		"a deleted image, whose tag was given to another one": {
			plain, []Use{use(orders.URI+":1.42.0", "d3")}, []Use{use(orders.URI+":1.41.3", "deleted")},
			[]string{"dev: 1.42.0 (0)", "prod: 1.41.3 (?) gone"},
		},
		"a tag that moves": {
			plain, []Use{use(orders.URI+":latest", "d3")}, []Use{use(orders.URI+":latest", "d1")},
			[]string{"dev: 1.42.0 (0)", "prod: 1.41.3 (2)"},
		},
		"no digest yet": {
			plain, []Use{use(orders.URI+":1.42.0", "")}, []Use{use(orders.URI+"@d1", "")},
			[]string{"dev: 1.42.0 (0) by tag", "prod: 1.41.3 (2)"},
		},
		"the older stage is not always the second one": {
			plain, []Use{use(orders.URI+":1.41.2", "d0")}, []Use{use(orders.URI+":1.41.3", "d1")},
			[]string{"dev: 1.41.2 (1)", "prod: 1.41.3 (0)"},
		},
		"several versions in a stage": {
			plain, []Use{use(orders.URI+":1.41.2", "d0"), use(orders.URI+":1.42.0", "d3")}, nil,
			[]string{"dev: 1.42.0 (0), 1.41.2 (3)", "prod:"},
		},
		"the digest of an index": {
			parts, []Use{use(orders.URI+":2.0", "i2")}, []Use{use(orders.URI+":1.0", "i1")},
			[]string{"dev: 2.0 (0)", "prod: 1.0 (1)"},
		},
		"the digests of parts": {
			parts, []Use{use(orders.URI+":2.0", "arm2")}, []Use{use(orders.URI+":1.0", "amd1")},
			[]string{"dev: 2.0 (0)", "prod: 1.0 (1)"},
		},
		"different parts of the same index": {
			parts, []Use{use(orders.URI+":2.0", "arm2")}, []Use{use(orders.URI+":2.0", "amd2")},
			[]string{"dev: 2.0 (0)", "prod: 2.0 (0)"},
		},
		"a part whose tag has moved to a later index": {
			parts, []Use{use(orders.URI+":2.0", "arm2")}, []Use{use(orders.URI+":2.0", "amd1")},
			[]string{"dev: 2.0 (0)", "prod: 1.0 (1)"},
		},
		"only tags that move": {
			[]types.ImageDetail{image("c", 12, 1, "latest"), image("b", 11, 1), image("a", 10, 1)},
			[]Use{use(orders.URI+":latest", "c")}, []Use{use(orders.URI+":latest", "a")},
			[]string{"dev: latest (0)", "prod: untagged (2)"},
		},
		"another repository": {
			plain, []Use{use(uriPrefix+"orders/api:1.42.0", "d3"), use("nginx:1.42.0", "d3")}, nil, []string{"dev:", "prod:"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, f := newFixture(t)
			f.images["orders"] = test.images
			f.uses = map[string][]Use{"dev": test.dev, "prod": test.prod}
			if got := placements(t, s, "dev", "prod"); !reflect.DeepEqual(got, test.want) {
				t.Errorf("Placements =\n%q, want\n%q", got, test.want)
			}
		})
	}
}

func TestPlacementsJoinTheUsesOfAnImage(t *testing.T) {
	s, f := newFixture(t)
	f.images["orders"] = []types.ImageDetail{image("d1", 10, 1, "1.0")}
	service := Use{Kind: UseService, Name: "api", Address: orders.URI + ":1.0", Digest: "d1", Tasks: 4}
	function := Use{Kind: UseFunction, Name: "warmup", Address: orders.URI + "@d1"}
	f.uses = map[string][]Use{"dev": {service, function}}
	got, err := s.Placements(t.Context(), "dev", orders, []string{"dev"}, time.Now())
	if err != nil || len(got) != 1 || len(got[0].Versions) != 1 || !reflect.DeepEqual(got[0].Versions[0].Uses, []Use{service, function}) {
		t.Errorf("Placements = %+v, %v", got, err)
	}
}

func TestPlacementsTellWhatIsMissing(t *testing.T) {
	s, f := newFixture(t)
	f.images["orders"] = []types.ImageDetail{image("d1", 10, 1, "1.0")}
	f.uses = map[string][]Use{"prod": {{Address: orders.URI + ":1.0", Digest: "d1"}}}
	f.usesError = map[string]error{"prod": errors.New("no Lambda")}
	if got, want := placements(t, s, "dev", "prod"), []string{"dev:", "prod: 1.0 (0) no Lambda"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Placements = %q, want %q", got, want)
	}
	f.denied["DescribeImages"] = errors.New("denied")
	if _, err := s.Placements(t.Context(), "dev", orders, nil, time.Now()); !errors.Is(err, f.denied["DescribeImages"]) {
		t.Errorf("error %v", err)
	}
}

func TestUsesAreReadOnce(t *testing.T) {
	s, f := newFixture(t)
	synctest.Test(t, func(t *testing.T) {
		f.images["orders"] = nil
		f.slow = time.Second
		since := time.Now()
		time.Sleep(time.Second)
		read := func(stageID string) { _, _ = s.Placements(t.Context(), "dev", orders, []string{stageID}, since) }
		for range 3 {
			go read("prod")
		}
		synctest.Wait()
		time.Sleep(f.slow)
		synctest.Wait()
		read("prod")
		if f.usesRead != 1 {
			t.Errorf("read %d times, want once", f.usesRead)
		}
		since = time.Now()
		read("prod")
		s.Forget()
		read("prod")
		if f.usesRead != 3 {
			t.Errorf("read %d times, want again after a refresh and after Forget", f.usesRead)
		}
	})
}

func TestAnErrorIsReadOnceUnlessTheCallerIsGone(t *testing.T) {
	s, f := newFixture(t)
	f.images["orders"] = nil
	f.usesError = map[string]error{"prod": errors.New("no Lambda")}
	since := time.Now().Add(-time.Second)
	read := func(ctx context.Context) string {
		found, err := s.Placements(ctx, "dev", orders, []string{"prod"}, since)
		if err != nil {
			t.Fatal(err)
		}
		return found[0].Error
	}
	read(t.Context()) // the images are known now
	s.running.forget()
	gone, leave := context.WithCancel(t.Context())
	leave()
	f.usesRead = 0
	// With a free turn and a context that has ended, either may win.
	if _, err := s.uses(gone, "prod", since); err == nil {
		t.Error("no error for a caller that is gone")
	}
	f.usesRead = 0
	for range 3 {
		if got := read(t.Context()); got != "no Lambda" {
			t.Errorf("error %q", got)
		}
	}
	if f.usesRead != 1 {
		t.Errorf("read %d times, want once", f.usesRead)
	}
}

// uses is a source for the service.
func (f *fakeAWS) source(_ context.Context, stageID string) ([]Use, error) {
	time.Sleep(f.slow)
	f.mu.Lock()
	f.usesRead++
	f.mu.Unlock()
	return f.uses[stageID], f.usesError[stageID]
}
