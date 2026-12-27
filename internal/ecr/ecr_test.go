package ecr

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecr"
	"github.com/aws/aws-sdk-go-v2/service/ecr/types"
)

const (
	registry  = "111122223333"
	arnPrefix = "arn:aws:ecr:eu-central-1:111122223333:repository/"
	uriPrefix = "111122223333.dkr.ecr.eu-central-1.amazonaws.com/"
	signedTag = "sha256-0000000000000000000000000000000000000000000000000000000000000000.sig"
)

var errNotAllowed = errors.New("not allowed")

// fakeAWS returns two entries per page.
type fakeAWS struct {
	deleted      []string
	failures     []types.ImageFailure // of deleting
	mu           sync.Mutex           // of usesRead
	repositories []types.Repository
	images       map[string][]types.ImageDetail                  // by repository
	scans        map[string]*ecr.DescribeImageScanFindingsOutput // by digest
	scanned      []string                                        // digests that were asked for
	denied       map[string]error                                // by call
	uses         map[string][]Use                                // by stage
	usesError    map[string]error
	usesRead     int
	slow         time.Duration // of reading the uses
}

func page[T any](all []T, token *string) ([]T, *string) {
	first, _ := strconv.Atoi(aws.ToString(token))
	last := min(first+2, len(all))
	if last == len(all) {
		return all[first:], nil
	}
	return all[first:last], aws.String(strconv.Itoa(last))
}

func (f *fakeAWS) DescribeRepositories(_ context.Context, in *ecr.DescribeRepositoriesInput, _ ...func(*ecr.Options)) (*ecr.DescribeRepositoriesOutput, error) {
	if in.RepositoryNames != nil {
		named := slices.DeleteFunc(slices.Clone(f.repositories), func(r types.Repository) bool { return !slices.Contains(in.RepositoryNames, *r.RepositoryName) })
		return &ecr.DescribeRepositoriesOutput{Repositories: named}, f.denied["DescribeRepositories"]
	}
	repositories, next := page(f.repositories, in.NextToken)
	return &ecr.DescribeRepositoriesOutput{Repositories: repositories, NextToken: next}, f.denied["DescribeRepositories"]
}

func (f *fakeAWS) DescribeImages(_ context.Context, in *ecr.DescribeImagesInput, _ ...func(*ecr.Options)) (*ecr.DescribeImagesOutput, error) {
	images, ok := f.images[*in.RepositoryName]
	if !ok {
		return nil, &types.RepositoryNotFoundException{}
	}
	images, next := page(images, in.NextToken)
	return &ecr.DescribeImagesOutput{ImageDetails: images, NextToken: next}, f.denied["DescribeImages"]
}

func (f *fakeAWS) DescribeImageScanFindings(_ context.Context, in *ecr.DescribeImageScanFindingsInput, _ ...func(*ecr.Options)) (*ecr.DescribeImageScanFindingsOutput, error) {
	digest := *in.ImageId.ImageDigest
	f.scanned = append(f.scanned, digest)
	if err := f.denied["DescribeImageScanFindings"]; err != nil {
		return nil, err
	}
	scan := f.scans[digest]
	if scan == nil {
		return nil, &types.ScanNotFoundException{}
	}
	if scan.ImageScanFindings == nil {
		return scan, nil
	}
	out, findings := *scan, *scan.ImageScanFindings
	findings.Findings, out.NextToken = page(findings.Findings, in.NextToken)
	out.ImageScanFindings = &findings
	return &out, nil
}

func newFixture(t *testing.T) (*Service, *fakeAWS) {
	f := &fakeAWS{images: map[string][]types.ImageDetail{}, scans: map[string]*ecr.DescribeImageScanFindingsOutput{}, denied: map[string]error{}}
	options := Options{
		Allow: func(_, resource, typed string) error {
			if typed != resource {
				return errNotAllowed
			}
			return nil
		},
		SignedIn: func() []string { return []string{"dev", "prod"} },
		Sources:  []UseSource{f.source},
	}
	s, err := newService(options, func(stageID string) (api, error) {
		if stageID != "dev" {
			return nil, errors.New("not signed in")
		}
		return f, nil
	}, filepath.Join(t.TempDir(), "filters.json"))
	if err != nil {
		t.Fatal(err)
	}
	return s, f
}

func at(hour int) time.Time { return time.Date(2026, 12, 27, hour, 0, 0, 0, time.UTC) }

func image(digest string, hour int, size int64, tags ...string) types.ImageDetail {
	return types.ImageDetail{
		ImageDigest: &digest, ImagePushedAt: aws.Time(at(hour)), ImageSizeInBytes: &size, ImageTags: tags,
		ImageManifestMediaType: aws.String("application/vnd.oci.image.manifest.v1+json"),
	}
}

func index(d types.ImageDetail) types.ImageDetail {
	d.ImageManifestMediaType = aws.String("application/vnd.oci.image.index.v1+json")
	return d
}

func scan(status types.ScanStatus, counts map[string]int32) *ecr.DescribeImageScanFindingsOutput {
	return &ecr.DescribeImageScanFindingsOutput{
		ImageScanStatus:   &types.ImageScanStatus{Status: status, Description: aws.String("why")},
		ImageScanFindings: &types.ImageScanFindings{FindingSeverityCounts: counts, ImageScanCompletedAt: aws.Time(at(12))},
	}
}

func repository(name string) types.Repository {
	return types.Repository{
		RepositoryArn: aws.String(arnPrefix + name), RepositoryName: &name, RepositoryUri: aws.String(uriPrefix + name), RegistryId: aws.String(registry),
	}
}

func TestRepositories(t *testing.T) {
	s, f := newFixture(t)
	for _, name := range []string{"shop/web", "Orders", "base/python"} {
		f.repositories = append(f.repositories, repository(name))
	}
	got, err := s.Repositories(t.Context(), "dev")
	want := []Repository{}
	for _, name := range []string{"base/python", "Orders", "shop/web"} {
		want = append(want, Repository{ARN: arnPrefix + name, Name: name, URI: uriPrefix + name, Registry: registry})
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Repositories = %+v, %v, want %+v", got, err, want)
	}
}

func TestDetails(t *testing.T) {
	s, f := newFixture(t)
	signature := image("signature", 12, 1)
	signature.SubjectManifestDigest = aws.String("b")
	list := index(image("list", 11, 50, "2.0"))
	list.ImageManifestMediaType = aws.String("application/vnd.docker.distribution.manifest.list.v2+json")
	f.images["orders"] = []types.ImageDetail{
		image("a", 8, 10), image("b", 10, 30, "latest", "1.1"), index(image("index", 9, 20, "1.0")), signature,
		image("cosign", 13, 1, signedTag), list, {ImageDigest: aws.String("bare")},
	}
	f.repositories = []types.Repository{repository("other"), repository("orders")}
	got, err := s.Details(t.Context(), "dev", "orders")
	pushed := func(hour int) *time.Time { return aws.Time(at(hour)) }
	images := []Image{
		{Digest: "cosign", Tags: []string{signedTag}, Pushed: pushed(13), Size: 1, Attached: true},
		{Digest: "signature", Tags: []string{}, Pushed: pushed(12), Size: 1, Attached: true},
		{Digest: "list", Tags: []string{"2.0"}, Pushed: pushed(11), Size: 50, Index: true},
		{Digest: "b", Tags: []string{"1.1", "latest"}, Pushed: pushed(10), Size: 30},
		{Digest: "index", Tags: []string{"1.0"}, Pushed: pushed(9), Size: 20, Index: true},
		{Digest: "a", Tags: []string{}, Pushed: pushed(8), Size: 10},
		{Digest: "bare", Tags: []string{}},
	}
	want := Details{Repository{arnPrefix + "orders", "orders", uriPrefix + "orders", registry}, images}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Details =\n%+v, %v, want\n%+v", got, err, want)
	}
}

func TestOverview(t *testing.T) {
	s, f := newFixture(t)
	// The parts of an index have no tag, and it is as large as the largest of them.
	f.images["orders"] = []types.ImageDetail{
		image("old", 8, 10, "1.0"), image("arm64", 10, 30), image("amd64", 10, 40), index(image("new", 10, 40, "1.1")),
		image("untagged", 11, 5), image("cosign", 12, 1, signedTag),
	}
	f.scans["new"] = scan(types.ScanStatusComplete, map[string]int32{"HIGH": 2})
	got, err := s.Overview(t.Context(), "dev", Repository{ARN: "orders", Name: "orders"}, time.Now())
	if err != nil || got.Newest == nil || got.Newest.Digest != "new" || got.Count != 5 || got.Size != 86 || got.Scan == nil || got.Scan.High != 2 || got.ScanError != "" {
		t.Errorf("Overview = %+v, %v", got, err)
	}
	f.denied["DescribeImageScanFindings"] = errors.New("denied")
	if got, err := s.Overview(t.Context(), "dev", Repository{ARN: "orders", Name: "orders"}, time.Now()); err != nil || got.Newest == nil || got.Scan != nil || got.ScanError != "denied" {
		t.Errorf("without the scan: Overview = %+v, %v", got, err)
	}

	f.images["untagged"] = []types.ImageDetail{image("a", 8, 1), image("b", 9, 1)}
	if got, err := s.Overview(t.Context(), "dev", Repository{ARN: "untagged", Name: "untagged"}, time.Now()); err != nil || got.Newest == nil || got.Newest.Digest != "b" {
		t.Errorf("without tags: Overview = %+v, %v", got, err)
	}
	f.images["empty"], f.scanned = nil, nil
	if got, err := s.Overview(t.Context(), "dev", Repository{ARN: "empty", Name: "empty"}, time.Now()); err != nil || !reflect.DeepEqual(got, Overview{}) || len(f.scanned) != 0 {
		t.Errorf("without images: Overview = %+v, %v after scans of %v", got, err, f.scanned)
	}
}

func TestScan(t *testing.T) {
	s, f := newFixture(t)
	f.scans["counts"] = scan(types.ScanStatusActive, map[string]int32{"CRITICAL": 1, "HIGH": 2, "MEDIUM": 3, "LOW": 4, "INFORMATIONAL": 5, "UNTRIAGED": 6})
	got, err := s.Scan(t.Context(), "dev", "orders", "counts")
	if want := (Scan{State: ScanDone, Critical: 1, High: 2, Medium: 3, Low: 4, Other: 11, Completed: aws.Time(at(12))}); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Scan = %+v, %v, want %+v", got, err, want)
	}
	for status, want := range map[types.ScanStatus]Scan{
		types.ScanStatusInProgress:             {State: ScanRunning},
		types.ScanStatusPending:                {State: ScanRunning},
		types.ScanStatusUnsupportedImage:       {State: ScanUnsupported, Reason: "why"},
		types.ScanStatusFailed:                 {State: ScanFailed, Reason: "why"},
		types.ScanStatusScanEligibilityExpired: {State: ScanOutdated, Reason: "why"},
		"SOMETHING_NEW":                        {State: ScanFailed, Reason: "why"},
	} {
		f.scans["x"] = scan(status, nil)
		f.scans["x"].ImageScanFindings = nil
		if got, err := s.Scan(t.Context(), "dev", "orders", "x"); err != nil || got != want {
			t.Errorf("%s: Scan = %+v, %v, want %+v", status, got, err, want)
		}
	}
	if got, err := s.Scan(t.Context(), "dev", "orders", "never"); err != nil || got.State != ScanNone {
		t.Errorf("without a scan: Scan = %+v, %v", got, err)
	}
}

func TestFindings(t *testing.T) {
	s, f := newFixture(t)
	attributes := []types.Attribute{{Key: aws.String("package_name"), Value: aws.String("openssl")}, {Key: aws.String("package_version"), Value: aws.String("3.2.1")}}
	f.scans["basic"] = scan(types.ScanStatusComplete, nil)
	f.scans["basic"].ImageScanFindings.Findings = []types.ImageScanFinding{
		{Name: aws.String("CVE-3"), Severity: types.FindingSeverityLow}, {Name: aws.String("CVE-2"), Severity: types.FindingSeverityHigh, Uri: aws.String("https://example.com/2"), Attributes: attributes},
		{Name: aws.String("CVE-1"), Severity: types.FindingSeverityHigh},
	}
	got, err := s.Findings(t.Context(), "dev", "orders", "basic")
	want := Findings{Findings: []Finding{
		{ID: "CVE-1", Severity: "HIGH", Packages: []Package{}},
		{ID: "CVE-2", Severity: "HIGH", URL: "https://example.com/2", Packages: []Package{{Name: "openssl", Version: "3.2.1"}}},
		{ID: "CVE-3", Severity: "LOW", Packages: []Package{}},
	}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Findings =\n%+v, %v, want\n%+v", got, err, want)
	}

	f.scans["enhanced"] = scan(types.ScanStatusActive, nil)
	f.scans["enhanced"].ImageScanFindings.EnhancedFindings = []types.EnhancedImageScanFinding{
		{Severity: aws.String("UNTRIAGED"), Title: aws.String("no package")},
		{Severity: aws.String("CRITICAL"), PackageVulnerabilityDetails: &types.PackageVulnerabilityDetails{
			VulnerabilityId: aws.String("CVE-4"), SourceUrl: aws.String("https://example.com/4"),
			VulnerablePackages: []types.VulnerablePackage{
				{Name: aws.String("urllib3"), Version: aws.String("2.2.0"), FixedInVersion: aws.String("2.2.3")},
				{Name: aws.String("libxml2"), Version: aws.String("2.12.5"), FixedInVersion: aws.String("NotAvailable")},
			},
		}},
	}
	got, err = s.Findings(t.Context(), "dev", "orders", "enhanced")
	want = Findings{Findings: []Finding{
		{ID: "CVE-4", Severity: "CRITICAL", URL: "https://example.com/4", Packages: []Package{{"urllib3", "2.2.0", "2.2.3"}, {"libxml2", "2.12.5", ""}}},
		{ID: "no package", Severity: "UNTRIAGED", Packages: []Package{}},
	}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Findings =\n%+v, %v, want\n%+v", got, err, want)
	}

	if got, err := s.Findings(t.Context(), "dev", "orders", "never"); err != nil || got.Findings == nil || len(got.Findings) != 0 {
		t.Errorf("without a scan: Findings = %+v, %v", got, err)
	}
}

func TestFindingsAreLimited(t *testing.T) {
	s, f := newFixture(t)
	f.scans["many"] = scan(types.ScanStatusComplete, nil)
	f.scans["many"].ImageScanFindings.Findings = make([]types.ImageScanFinding, 2*maxFindingPages+1)
	if got, err := s.Findings(t.Context(), "dev", "orders", "many"); err != nil || len(got.Findings) != 2*maxFindingPages || !got.More {
		t.Errorf("%d findings, more %v, %v", len(got.Findings), got.More, err)
	}
}

func TestErrorsReachTheCaller(t *testing.T) {
	calls := map[string]func(*Service, context.Context, string) error{
		"DescribeRepositories": func(s *Service, ctx context.Context, stage string) error {
			_, err := s.Repositories(ctx, stage)
			return errors.Join(err, second(s.Details(ctx, stage, "orders")))
		},
		"DescribeImages": func(s *Service, ctx context.Context, stage string) error {
			_, err := s.Details(ctx, stage, "orders")
			return errors.Join(err, second(s.Overview(ctx, stage, Repository{ARN: "orders", Name: "orders"}, time.Now())))
		},
		"DescribeImageScanFindings": func(s *Service, ctx context.Context, stage string) error {
			_, err := s.Scan(ctx, stage, "orders", "a")
			return errors.Join(err, second(s.Findings(ctx, stage, "orders", "a")))
		},
	}
	denied := errors.New("denied")
	for name, call := range calls {
		s, f := newFixture(t)
		f.images["orders"], f.repositories = nil, []types.Repository{repository("orders")}
		f.denied[name] = denied
		if err := call(s, t.Context(), "dev"); !errors.Is(err, denied) {
			t.Errorf("%s: error %v, want %v", name, err, denied)
		}
		if err := call(s, t.Context(), "prod"); err == nil || errors.Is(err, denied) {
			t.Errorf("%s: error %v in a stage that is not signed in", name, err)
		}
	}
}

func second[T any](_ T, err error) error { return err }

func TestDetailsWithoutTheRepository(t *testing.T) {
	s, _ := newFixture(t)
	if _, err := s.Details(t.Context(), "dev", "gone"); !errors.Is(err, errNoRepository) {
		t.Errorf("error %v, want %v", err, errNoRepository)
	}
}

func TestFilter(t *testing.T) {
	s, _ := newFixture(t)
	if got, want := s.Filter("dev"), (Filter{Traits: []Trait{}, Images: ImagesAll}); !reflect.DeepEqual(got, want) {
		t.Errorf("Filter = %+v, want %+v", got, want)
	}
	if err := s.SaveFilter("dev", Filter{Traits: []Trait{"unknown", TraitVulnerable}, Search: "order", Images: ImagesUntagged}); err != nil {
		t.Fatal(err)
	}
	if got, want := s.Filter("dev"), (Filter{Traits: []Trait{TraitVulnerable}, Search: "order", Images: ImagesUntagged}); !reflect.DeepEqual(got, want) {
		t.Errorf("Filter = %+v, want %+v", got, want)
	}
	if got := s.Filter("prod"); got.Search != "" {
		t.Errorf("another stage has the filter %+v", got)
	}
}

func TestOverviewIsRemembered(t *testing.T) {
	s, f := newFixture(t)
	synctest.Test(t, func(t *testing.T) {
		begin := time.Now()
		count := func(repository Repository, since time.Time) int {
			t.Helper()
			time.Sleep(time.Second)
			o, err := s.Overview(t.Context(), "dev", repository, since)
			if err != nil {
				t.Fatal(err)
			}
			return o.Count
		}
		f.images["orders"] = []types.ImageDetail{image("a", 8, 1)}
		f.denied["DescribeImageScanFindings"] = errors.New("denied")
		count(orders, begin)
		delete(f.denied, "DescribeImageScanFindings")
		if o, err := s.Overview(t.Context(), "dev", orders, begin); err != nil || o.ScanError != "" {
			t.Errorf("Overview = %+v, %v, an error is remembered", o, err)
		}
		f.images["orders"] = append(f.images["orders"], image("b", 9, 1))
		if got := count(orders, begin); got != 1 {
			t.Errorf("%d images, the overview is not remembered", got)
		}
		if got := count(Repository{ARN: "in another account", Name: "orders"}, begin); got != 2 {
			t.Errorf("%d images, the overview of another repository is used", got)
		}
		if got := count(orders, time.Now()); got != 2 {
			t.Errorf("%d images, the overview is not fresh", got)
		}
	})
}
