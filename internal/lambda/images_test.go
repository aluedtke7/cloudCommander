package lambda

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/lambda/types"
)

// GetFunction resolves the address of a version to a digest with its name.
func (f *fakeAWS) GetFunction(_ context.Context, in *lambda.GetFunctionInput, _ ...func(*lambda.Options)) (*lambda.GetFunctionOutput, error) {
	return &lambda.GetFunctionOutput{Code: &types.FunctionCodeLocation{
		ImageUri: aws.String("repo/" + *in.FunctionName + ":1.0"), ResolvedImageUri: aws.String("repo/" + *in.FunctionName + "@sha256:" + *in.Qualifier),
		Location: aws.String("https://example.com/secret"),
	}}, f.denied["GetFunction "+*in.Qualifier]
}

func TestImages(t *testing.T) {
	s, f := newFixture(t)
	container := func(c *types.FunctionConfiguration) { c.Runtime, c.PackageType = "", types.PackageTypeImage }
	f.functions = []types.FunctionConfiguration{function("zip", nil), function("pdf", container)}
	f.aliases = []types.AliasConfiguration{
		{Name: aws.String("live"), FunctionVersion: aws.String("42")},
		{Name: aws.String("canary"), FunctionVersion: aws.String("42")},
		{Name: aws.String("next"), FunctionVersion: aws.String("$LATEST")},
	}
	image := func(digest string, aliases ...string) FunctionImage {
		return FunctionImage{ARN: arnPrefix + "pdf", Name: "pdf", Aliases: aliases, Address: "repo/pdf:1.0", Digest: "sha256:" + digest}
	}
	got, err := s.Images(t.Context(), "dev")
	if want := []FunctionImage{image("42", "live", "canary"), image("$LATEST", "next")}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Images =\n%+v, %v, want\n%+v", got, err, want)
	}

	f.denied["GetFunction 42"] = errors.New("denied")
	got, err = s.Images(t.Context(), "dev")
	if want := []FunctionImage{image("$LATEST", "next")}; !errors.Is(err, f.denied["GetFunction 42"]) || !reflect.DeepEqual(got, want) {
		t.Errorf("with an error: Images = %+v, %v, want %+v", got, err, want)
	}
	f.denied["ListAliases"] = errors.New("no aliases")
	if got, err := s.Images(t.Context(), "dev"); !errors.Is(err, f.denied["ListAliases"]) || len(got) != 1 {
		t.Errorf("without aliases: Images = %+v, %v", got, err)
	}
	if _, err := s.Images(t.Context(), "prod"); err == nil {
		t.Error("no error in a stage that is not signed in")
	}
}
