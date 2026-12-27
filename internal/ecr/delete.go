package ecr

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecr"
	"github.com/aws/aws-sdk-go-v2/service/ecr/types"
)

var (
	errNoImage = errors.New("the image does not exist any more")
	errInUse   = errors.New("the image is in use")
)

// DeleteImage deletes an image with all its tags, unless a stage that is signed
// in runs it. It reads that anew, whatever the page shows. If one of them cannot
// be read, it deletes nothing. As with all changes, typed is what the user has
// typed to confirm it, which is the name of the repository.
func (s *Service) DeleteImage(ctx context.Context, stageID, repository, digest, typed string) error {
	if err := s.options.Allow(stageID, repository, typed); err != nil {
		return err
	}
	now := time.Now()
	details, err := s.Details(ctx, stageID, repository)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(details.Images, func(i Image) bool { return i.Digest == digest })
	if i < 0 {
		return errNoImage
	}
	if err := s.unused(ctx, details, details.Images[i], now); err != nil {
		return err
	}
	client, err := s.client(stageID)
	if err != nil {
		return err
	}
	out, err := client.BatchDeleteImage(ctx, &ecr.BatchDeleteImageInput{
		RepositoryName: &repository, ImageIds: []types.ImageIdentifier{{ImageDigest: &digest}},
	})
	if err != nil {
		return err
	}
	s.listed.forget()
	for _, f := range out.Failures {
		if f.FailureCode != types.ImageFailureCodeImageNotFound { // then the SDK has repeated the request
			return fmt.Errorf("%s: %s", f.FailureCode, aws.ToString(f.FailureReason))
		}
	}
	return nil
}

// unused returns an error if a stage uses the image, or if that is not certain.
func (s *Service) unused(ctx context.Context, details Details, image Image, since time.Time) error {
	home, ok := parseAddress(details.Repository.URI)
	if !ok {
		return errNoRepository
	}
	stages := s.options.SignedIn()
	errs := make([]error, len(stages))
	var wg sync.WaitGroup
	for i, stage := range stages {
		wg.Go(func() {
			uses, err := s.uses(ctx, stage, since)
			for _, use := range uses {
				if needs(details.Images, home.place, use, image) {
					err = errors.Join(err, fmt.Errorf("%w by %s", errInUse, use.Name))
				}
			}
			errs[i] = err
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

// needs reports whether a use would suffer without an image. Besides the image
// it runs, that is the one with its tag, because new tasks may look for that, and
// the other parts of an index.
func needs(all []Image, home place, use Use, image Image) bool {
	from, ok := parseAddress(use.Address)
	if !ok || from.place != home {
		return false
	}
	if slices.Contains(image.Tags, from.tag) {
		return true
	}
	from.digest = cmp.Or(use.Digest, from.digest)
	if from.digest == image.Digest {
		return true
	}
	// It is not certain which index the running part belongs to, so any that is
	// possible stays.
	if slices.ContainsFunc(all, func(i Image) bool { return i.Digest == from.digest && mayContain(image, i) }) {
		return true
	}
	running, _ := locate(all, from, true)
	return running != nil && running.Digest == whole(all, &image, running).Digest
}
