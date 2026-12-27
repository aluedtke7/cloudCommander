package ecr

import (
	"cmp"
	"context"
	"errors"
	"regexp"
	"slices"
	"time"
)

// UseKind says what runs an image.
type UseKind string

const (
	UseService  UseKind = "service"  // of ECS
	UseTask     UseKind = "task"     // tasks of ECS without a service
	UseFunction UseKind = "function" // of Lambda
)

// Use is something that runs an image.
type Use struct {
	Kind UseKind `json:"kind"`
	// Name is that of the service, of the task definition or of the function.
	Name string `json:"name"`
	// ARN is that of the function, and empty for others.
	ARN string `json:"arn"`
	// Cluster is the ARN of the cluster, for ECS.
	Cluster string `json:"cluster"`
	// Tasks is how many tasks run it, for ECS.
	Tasks int `json:"tasks"`
	// Aliases are those of the function that lead to the image.
	Aliases []string `json:"aliases"`
	// Address is where the image comes from.
	Address string `json:"address"`
	// Digest is empty if it is not known.
	Digest string `json:"digest"`
}

// UseSource lists what runs images in a stage. If there is an error, the result
// may lack some.
type UseSource func(ctx context.Context, stageID string) ([]Use, error)

// Placement is what a stage runs of a repository.
type Placement struct {
	StageID string `json:"stageId"`
	// Versions are the newest first. Those that cannot be compared come last.
	Versions []Version `json:"versions"`
	// Error says why some may be missing.
	Error string `json:"error"`
}

// Version is an image that a stage runs.
type Version struct {
	// Tag is empty if the image has none.
	Tag string `json:"tag"`
	// Digest is that of the image in the repository, or empty if it is not there.
	Digest string `json:"digest"`
	// ByTag is true if only the tag tells that it is this image. The stage runs
	// one of the same name from another registry.
	ByTag bool `json:"byTag"`
	// Behind is how many images are newer, up to the newest one that any of the
	// stages runs. It is nil if that is not known.
	Behind *int  `json:"behind"`
	Uses   []Use `json:"uses"`
}

// place is where a repository is. Those of the same name elsewhere are taken for
// copies.
type place struct{ registry, region, name string }

type address struct {
	place
	tag, digest string
}

var addressPattern = regexp.MustCompile(`^(\d{12})\.dkr[.-]ecr(?:-fips)?\.([a-z0-9-]+)\.(?:amazonaws\.com(?:\.cn)?|on\.aws)/([^:@]+)(?::([^@]+))?(?:@(.+))?$`)

// parseAddress reads the address of an image in ECR.
func parseAddress(text string) (address, bool) {
	m := addressPattern.FindStringSubmatch(text)
	if m == nil {
		return address{}, false
	}
	a := address{place{m[1], m[2], m[3]}, m[4], m[5]}
	if a.tag == "" && a.digest == "" {
		a.tag = latestTag
	}
	return a, true
}

// latestTag says nothing about which image it is.
const latestTag = "latest"

// Placements returns what the stages run of a repository, which belongs to
// stageID. Nothing in it was read before since.
func (s *Service) Placements(ctx context.Context, stageID string, repository Repository, stages []string, since time.Time) ([]Placement, error) {
	all, err := s.images(ctx, stageID, repository, since)
	if err != nil {
		return nil, err
	}
	home, ok := parseAddress(repository.URI)
	if !ok {
		return nil, errNoRepository
	}
	placements := make([]Placement, 0, len(stages))
	for _, stage := range stages {
		uses, err := s.uses(ctx, stage, since)
		placement := Placement{StageID: stage, Versions: versions(all, home.place, uses)}
		if err != nil {
			placement.Error = err.Error()
		}
		placements = append(placements, placement)
	}
	compare(all, placements)
	return placements, nil
}

// stageUses is what runs images in a stage, and why some may be missing.
type stageUses struct {
	uses []Use
	err  error
}

// uses remembers an error as well. It takes many calls to find out that a
// permission is missing, and every repository asks for the same.
func (s *Service) uses(ctx context.Context, stageID string, since time.Time) ([]Use, error) {
	found, err := s.running.get(ctx, stageID, since, func() (stageUses, error) {
		var all []Use
		var errs []error
		for _, source := range s.options.Sources {
			uses, err := source(ctx, stageID)
			all, errs = append(all, uses...), append(errs, err)
		}
		return stageUses{all, errors.Join(errs...)}, ctx.Err()
	})
	return found.uses, cmp.Or(err, found.err)
}

// versions finds the images that are used.
func versions(all []Image, home place, uses []Use) []Version {
	found := []Version{}
	for _, use := range uses {
		from, ok := parseAddress(use.Address)
		if !ok || from.name != home.name {
			continue
		}
		from.digest = cmp.Or(use.Digest, from.digest)
		image, byTag := locate(all, from, from.place == home)
		v := Version{Tag: from.tag, ByTag: byTag, Uses: []Use{use}}
		if image != nil {
			v.Digest, v.Tag = image.Digest, tagOf(*image, from.tag)
		}
		same := func(other Version) bool { return other.Digest == v.Digest && (v.Digest != "" || other.Tag == v.Tag) }
		if i := slices.IndexFunc(found, same); i >= 0 {
			found[i].Uses = append(found[i].Uses, use)
			found[i].ByTag = found[i].ByTag && byTag
			continue
		}
		found = append(found, v)
	}
	return found
}

// locate finds an image in a repository, from which it comes or which has the
// same name.
func locate(all []Image, from address, own bool) (image *Image, byTag bool) {
	find := func(matches func(Image) bool) *Image {
		if i := slices.IndexFunc(all, matches); i >= 0 {
			return &all[i]
		}
		return nil
	}
	tagged := find(func(i Image) bool { return from.tag != "" && slices.Contains(i.Tags, from.tag) })
	if from.digest != "" {
		if image := find(func(i Image) bool { return i.Digest == from.digest }); image != nil {
			return whole(all, image, tagged), false
		}
		// The image is gone, so in its own repository the tag means another one.
		if own {
			return nil, false
		}
	}
	// Every repository has its own latest image.
	if tagged == nil || !own && from.tag == latestTag {
		return nil, false
	}
	return tagged, true
}

// pushTime is how long it may take to push all parts of an index.
const pushTime = 10 * time.Minute

// whole returns the index an image is probably a part of, or the image itself.
// AWS does not document whether ECS reports the digest of the index or of the
// part it runs, so both must lead to the same one. ECR does not tell what belongs
// together either, but an index is pushed right after its parts. The one with the
// tag is the most likely, unless the tag has moved since.
func whole(all []Image, image, tagged *Image) *Image {
	if tagged != nil && mayContain(*tagged, *image) {
		return tagged
	}
	for i := range slices.Backward(all) { // the first one after the image
		if mayContain(all[i], *image) {
			return &all[i]
		}
	}
	return image
}

// mayContain reports whether an image may be a part of an index.
func mayContain(index, image Image) bool {
	if !index.Index || image.Index || len(image.Tags) > 0 || index.Pushed == nil || image.Pushed == nil {
		return false
	}
	wait := index.Pushed.Sub(*image.Pushed)
	return wait >= 0 && wait <= pushTime
}

// tagOf returns the tag that says most about an image: the one it was asked for,
// if it still has that, or another one.
func tagOf(image Image, asked string) string {
	if asked != latestTag && slices.Contains(image.Tags, asked) {
		return asked
	}
	if i := slices.IndexFunc(image.Tags, func(tag string) bool { return tag != latestTag }); i >= 0 {
		return image.Tags[i]
	}
	if len(image.Tags) > 0 {
		return image.Tags[0]
	}
	return ""
}

// compare counts how far the versions are behind the newest one, and sorts them.
func compare(all []Image, placements []Placement) {
	position := map[string]int{} // by digest; 0 is the newest
	for i, image := range all {
		position[image.Digest] = i
	}
	newest := len(all)
	for _, p := range placements {
		for _, v := range p.Versions {
			if v.Digest != "" {
				newest = min(newest, position[v.Digest])
			}
		}
	}
	counts := isRelease(all)
	for _, p := range placements {
		for i, v := range p.Versions {
			if v.Digest == "" {
				continue
			}
			behind := 0
			for _, image := range all[newest:position[v.Digest]] {
				if counts(image) {
					behind++
				}
			}
			p.Versions[i].Behind = &behind
		}
		slices.SortStableFunc(p.Versions, func(a, b Version) int {
			last := func(v Version) int {
				if v.Digest == "" {
					return len(all)
				}
				return position[v.Digest]
			}
			return last(a) - last(b)
		})
	}
}

// isRelease tells which images count as a version of their own. Where there is
// an index, images without a tag are probably parts of one.
func isRelease(all []Image) func(Image) bool {
	indexed := slices.ContainsFunc(all, func(i Image) bool { return i.Index })
	return func(i Image) bool { return !i.Attached && (!indexed || i.Index || len(i.Tags) > 0) }
}
