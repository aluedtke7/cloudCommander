package lambda

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
)

// latest is the version that everyone invokes who names no other.
const latest = "$LATEST"

// FunctionImage is an image that a function runs.
type FunctionImage struct {
	ARN  string
	Name string
	// Aliases are those that lead to a version with this image. The current code
	// of the function has none.
	Aliases []string
	// Address is as the user has set it, usually with a tag.
	Address string
	Digest  string
}

// Images returns the images of the functions in a stage that are made of one.
// Besides the current code, that includes the versions behind aliases. If there
// is an error, the result may lack some.
//
//wails:ignore
func (s *Service) Images(ctx context.Context, stageID string) ([]FunctionImage, error) {
	functions, err := s.Functions(ctx, stageID)
	if err != nil {
		return nil, err
	}
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	functions = slices.DeleteFunc(functions, func(f Function) bool { return !f.Container })
	images := make([][]FunctionImage, len(functions))
	errs := make([]error, len(functions))
	slots := make(chan struct{}, parallelCalls)
	var wg sync.WaitGroup
	for i, f := range functions {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			images[i], errs[i] = imagesOf(ctx, c.lambda, f)
		})
	}
	wg.Wait()
	return slices.Concat(images...), errors.Join(errs...)
}

func imagesOf(ctx context.Context, client lambdaAPI, f Function) ([]FunctionImage, error) {
	known, err := aliases(ctx, client, f.Name)
	names := map[string][]string{latest: nil} // of the aliases, by version
	for _, a := range known {
		names[a.Version] = append(names[a.Version], a.Name)
	}
	var images []FunctionImage
	for version, aliases := range names {
		out, failed := client.GetFunction(ctx, &lambda.GetFunctionInput{FunctionName: &f.Name, Qualifier: &version})
		if failed != nil {
			err = errors.Join(err, failed)
			continue
		}
		if out.Code == nil {
			continue
		}
		_, digest, _ := strings.Cut(aws.ToString(out.Code.ResolvedImageUri), "@")
		images = append(images, FunctionImage{ARN: f.ARN, Name: f.Name, Aliases: aliases, Address: aws.ToString(out.Code.ImageUri), Digest: digest})
	}
	slices.SortFunc(images, func(a, b FunctionImage) int { return slices.Compare(a.Aliases, b.Aliases) })
	return images, err
}
