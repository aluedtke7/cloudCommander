// Package ecr shows the container images in Amazon ECR.
package ecr

import (
	"cmp"
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecr"
	"github.com/aws/aws-sdk-go-v2/service/ecr/types"

	"github.com/aluedtke7/cloudCommander/internal/awsclient"
	"github.com/aluedtke7/cloudCommander/internal/jsonfile"
	"github.com/aluedtke7/cloudCommander/internal/memo"
)

// api has no BatchGetImage on purpose. ECR takes it for the pull of an image,
// so that looking at a repository could keep old images from expiring.
type api interface {
	BatchDeleteImage(context.Context, *ecr.BatchDeleteImageInput, ...func(*ecr.Options)) (*ecr.BatchDeleteImageOutput, error)
	DescribeRepositories(context.Context, *ecr.DescribeRepositoriesInput, ...func(*ecr.Options)) (*ecr.DescribeRepositoriesOutput, error)
	DescribeImages(context.Context, *ecr.DescribeImagesInput, ...func(*ecr.Options)) (*ecr.DescribeImagesOutput, error)
	DescribeImageScanFindings(context.Context, *ecr.DescribeImageScanFindingsInput, ...func(*ecr.Options)) (*ecr.DescribeImageScanFindingsOutput, error)
}

var errNoRepository = errors.New("the repository does not exist")

// pageSize is the most that ECR returns at once.
const pageSize = 1000

// Service gives the frontend access to ECR. Every method names the stage it
// works with.
type Service struct {
	options Options
	client  func(stageID string) (api, error)
	filters *jsonfile.Store[Filter]

	listed  memo.Memo[[]Image]   // by repository
	scans   memo.Memo[Scan]      // by repository and digest
	running memo.Memo[stageUses] // by stage
}

// Options are what the service needs from others.
type Options struct {
	// Config returns the credentials of a stage.
	Config func(stageID string) (aws.Config, error)
	// Allow reports whether a resource of a stage may be changed. typed is what
	// the user has typed to confirm it.
	Allow func(stageID, resource, typed string) error
	// SignedIn returns the IDs of the stages that can be read.
	SignedIn func() []string
	// Sources tell what runs the images.
	Sources []UseSource
}

// New returns a service that remembers the filters in the file at filterPath. It
// returns an error if it cannot read them, together with a usable service.
func New(options Options, filterPath string) (*Service, error) {
	return newService(options, func(stageID string) (api, error) {
		cfg, err := options.Config(stageID)
		if err != nil {
			return nil, err
		}
		return awsclient.NewECR(cfg), nil
	}, filterPath)
}

func newService(options Options, client func(string) (api, error), filterPath string) (*Service, error) {
	filters, err := jsonfile.OpenStore[Filter](filterPath)
	return &Service{options: options, client: client, filters: filters}, err
}

// Repository holds the versions of an image.
type Repository struct {
	ARN  string `json:"arn"`
	Name string `json:"name"`
	// URI is the address of its images, without a tag or digest.
	URI string `json:"uri"`
	// Registry is the ID of the account it belongs to.
	Registry string `json:"registry"`
}

func newRepository(r types.Repository) Repository {
	return Repository{
		ARN: aws.ToString(r.RepositoryArn), Name: aws.ToString(r.RepositoryName),
		URI: aws.ToString(r.RepositoryUri), Registry: aws.ToString(r.RegistryId),
	}
}

// Repositories lists the repositories in the account of a stage by name.
func (s *Service) Repositories(ctx context.Context, stageID string) ([]Repository, error) {
	client, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	repositories := []Repository{}
	pages := ecr.NewDescribeRepositoriesPaginator(client, &ecr.DescribeRepositoriesInput{MaxResults: aws.Int32(pageSize)})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range page.Repositories {
			repositories = append(repositories, newRepository(r))
		}
	}
	slices.SortFunc(repositories, func(a, b Repository) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return repositories, nil
}

// Details is what the view of a repository shows.
type Details struct {
	Repository Repository `json:"repository"`
	// Images are the newest first.
	Images []Image `json:"images"`
}

// Details returns a repository with its images.
func (s *Service) Details(ctx context.Context, stageID, repository string) (Details, error) {
	client, err := s.client(stageID)
	if err != nil {
		return Details{}, err
	}
	out, err := client.DescribeRepositories(ctx, &ecr.DescribeRepositoriesInput{RepositoryNames: []string{repository}})
	if err != nil {
		return Details{}, err
	}
	if len(out.Repositories) == 0 {
		return Details{}, errNoRepository
	}
	all, err := images(ctx, client, repository)
	return Details{Repository: newRepository(out.Repositories[0]), Images: all}, err
}

// Image is a version in a repository.
type Image struct {
	Digest string   `json:"digest"`
	Tags   []string `json:"tags"`
	// Pushed is nil if AWS does not tell.
	Pushed *time.Time `json:"pushed"`
	// Size is in bytes, compressed. That of an index is the size of its largest
	// image.
	Size int64 `json:"size"`
	// Index is true for a list of images for several platforms. Those are in the
	// repository as well, usually without a tag.
	Index bool `json:"index"`
	// Attached is true for something that belongs to an image, like a signature.
	Attached bool `json:"attached"`
}

// attachedTag is how tools like cosign name what belongs to an image, after its
// digest.
var attachedTag = regexp.MustCompile(`^sha256-[0-9a-f]{64}(\.|$)`)

func newImage(d types.ImageDetail) Image {
	tags := slices.Sorted(slices.Values(d.ImageTags))
	if tags == nil {
		tags = []string{}
	}
	mediaType := aws.ToString(d.ImageManifestMediaType)
	return Image{
		Digest: aws.ToString(d.ImageDigest), Tags: tags, Pushed: d.ImagePushedAt, Size: aws.ToInt64(d.ImageSizeInBytes),
		Index:    strings.Contains(mediaType, "image.index") || strings.Contains(mediaType, "manifest.list"),
		Attached: d.SubjectManifestDigest != nil || slices.ContainsFunc(tags, attachedTag.MatchString),
	}
}

// keyOf identifies a repository. A stage may lead to another account later.
func keyOf(stageID string, repository Repository) string { return stageID + "|" + repository.ARN }

// Forget drops everything that was read, because stages have changed.
//
//wails:ignore
func (s *Service) Forget() {
	s.listed.Forget()
	s.scans.Forget()
	s.running.Forget()
}

func (s *Service) images(ctx context.Context, stageID string, repository Repository, since time.Time) ([]Image, error) {
	return s.listed.Get(ctx, keyOf(stageID, repository), since, func() ([]Image, error) {
		client, err := s.client(stageID)
		if err != nil {
			return nil, err
		}
		return images(ctx, client, repository.Name)
	})
}

// images lists the images of a repository, the newest first. It leaves out
// those in the archive, which nobody can pull.
func images(ctx context.Context, client api, repository string) ([]Image, error) {
	found := []Image{}
	pages := ecr.NewDescribeImagesPaginator(client, &ecr.DescribeImagesInput{RepositoryName: &repository, MaxResults: aws.Int32(pageSize)})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, d := range page.ImageDetails {
			found = append(found, newImage(d))
		}
	}
	slices.SortFunc(found, func(a, b Image) int {
		return cmp.Or(aws.ToTime(b.Pushed).Compare(aws.ToTime(a.Pushed)), strings.Compare(a.Digest, b.Digest))
	})
	return found, nil
}

// Overview is what the list shows about a repository. It takes several calls.
type Overview struct {
	// Newest is nil if there are no images.
	Newest *Image `json:"newest"`
	Count  int    `json:"count"`
	// Size is the sum of all images in bytes. AWS stores and charges less if they
	// share layers.
	Size int64 `json:"size"`
	// Scan is that of the newest image. It is nil without one, or if there was an
	// error.
	Scan      *Scan  `json:"scan"`
	ScanError string `json:"scanError"`
}

// Overview returns the overview of a repository. Nothing in it was read before
// since.
func (s *Service) Overview(ctx context.Context, stageID string, repository Repository, since time.Time) (Overview, error) {
	all, err := s.images(ctx, stageID, repository, since)
	if err != nil {
		return Overview{}, err
	}
	o := Overview{Newest: newest(all)}
	for _, i := range all {
		if !i.Attached {
			o.Count++
		}
		if !i.Index { // its images are in the list as well
			o.Size += i.Size
		}
	}
	if o.Newest == nil {
		return o, nil
	}
	scan, err := s.scans.Get(ctx, keyOf(stageID, repository)+"|"+o.Newest.Digest, since, func() (Scan, error) {
		return s.Scan(ctx, stageID, repository.Name, o.Newest.Digest)
	})
	if err != nil {
		o.ScanError = err.Error()
		return o, nil
	}
	o.Scan = &scan
	return o, nil
}

// newest returns the first image with a tag. Those without one are often only a
// part of an index.
func newest(sorted []Image) *Image {
	own := slices.DeleteFunc(slices.Clone(sorted), func(i Image) bool { return i.Attached })
	if len(own) == 0 {
		return nil
	}
	tagged := slices.IndexFunc(own, func(i Image) bool { return len(i.Tags) > 0 })
	return &own[max(0, tagged)]
}
