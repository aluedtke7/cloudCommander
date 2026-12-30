package parameters

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
)

var errNotFound = errors.New("the parameter does not exist")

// Details is a parameter with its history.
type Details struct {
	Parameter   Parameter `json:"parameter"`
	ARN         string    `json:"arn"`
	Description string    `json:"description"`
	// Tier is Standard, Advanced or Intelligent-Tiering.
	Tier     string `json:"tier"`
	DataType string `json:"dataType"`
	// KMSKey encrypts a secret value.
	KMSKey string `json:"kmsKey"`
	Tags   []Tag  `json:"tags"`
	// Versions has the newest first. AWS keeps the last 100.
	Versions []Version `json:"versions"`
	// The errors say why parts are missing. Each needs a permission of its own.
	ValueError    string `json:"valueError"`
	TagsError     string `json:"tagsError"`
	VersionsError string `json:"versionsError"`
}

// Tag is a tag of a parameter.
type Tag struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Details returns a parameter with its history.
func (s *Service) Details(ctx context.Context, stageID, name string) (Details, error) {
	client, err := s.client(stageID)
	if err != nil {
		return Details{}, err
	}
	known, err := describeOne(ctx, client, name)
	if err != nil {
		return Details{}, err
	}
	current := []Parameter{newParameter(known)}
	d := Details{
		ARN: aws.ToString(known.ARN), Description: aws.ToString(known.Description), Tier: string(known.Tier), DataType: aws.ToString(known.DataType),
		KMSKey: aws.ToString(known.KeyId),
	}
	d.ValueError = addValues(ctx, client, current)
	d.Parameter = current[0]
	if d.Tags, err = tags(ctx, client, name); err != nil {
		d.TagsError = err.Error()
	}
	if d.Versions, err = versions(ctx, client, name); err != nil {
		d.VersionsError = err.Error()
	}
	return d, ctx.Err()
}

// describeOne returns what AWS knows about a parameter except its value.
func describeOne(ctx context.Context, client ssmAPI, name string) (types.ParameterMetadata, error) {
	found, err := describe(ctx, client, types.ParameterStringFilter{Key: aws.String("Name"), Option: aws.String("Equals"), Values: []string{name}})
	if err != nil {
		return types.ParameterMetadata{}, err
	}
	if len(found) == 0 {
		return types.ParameterMetadata{}, errNotFound
	}
	return found[0], nil
}

func tags(ctx context.Context, client ssmAPI, name string) ([]Tag, error) {
	found := []Tag{}
	out, err := client.ListTagsForResource(ctx, &ssm.ListTagsForResourceInput{ResourceId: &name, ResourceType: types.ResourceTypeForTaggingParameter})
	if err != nil {
		return found, err
	}
	for _, t := range out.TagList {
		found = append(found, Tag{Key: aws.ToString(t.Key), Value: aws.ToString(t.Value)})
	}
	slices.SortFunc(found, func(a, b Tag) int { return strings.Compare(a.Key, b.Key) })
	return found, nil
}

// versions returns the history of a parameter, the newest version first.
func versions(ctx context.Context, client ssmAPI, name string) ([]Version, error) {
	found := []Version{}
	pages := ssm.NewGetParameterHistoryPaginator(client, &ssm.GetParameterHistoryInput{Name: &name, MaxResults: aws.Int32(describePageSize)})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return []Version{}, err
		}
		for _, h := range page.Parameters {
			v := newVersion(h.Version, h.Type, h.LastModifiedDate, h.LastModifiedUser)
			if !v.Secret { // otherwise it is encrypted, which helps nobody
				v.Value = h.Value
			}
			found = append(found, v)
		}
	}
	slices.SortFunc(found, func(a, b Version) int { return int(b.Number - a.Number) })
	return found, nil
}

// Reveal returns the value of a version, even if it is secret. AWS records who
// has read it. The app calls it only if the user asks for the value.
func (s *Service) Reveal(ctx context.Context, stageID, name string, number int64) (string, error) {
	client, err := s.client(stageID)
	if err != nil {
		return "", err
	}
	return reveal(ctx, client, name, number)
}

// Content is the value of a version, whether it is secret or not.
type Content struct {
	Text   string `json:"text"`
	Secret bool   `json:"secret"`
	Number int64  `json:"number"`
}

// Content returns the value of a version, or with 0 that of the current one. As
// with Reveal, the app calls it only if the user asks for the value.
func (s *Service) Content(ctx context.Context, stageID, name string, number int64) (Content, error) {
	client, err := s.client(stageID)
	if err != nil {
		return Content{}, err
	}
	if number != 0 {
		name = versionName(name, number)
	}
	out, err := client.GetParameter(ctx, &ssm.GetParameterInput{Name: &name, WithDecryption: aws.Bool(true)})
	if err != nil {
		return Content{}, err
	}
	p := out.Parameter
	return Content{Text: aws.ToString(p.Value), Secret: p.Type == types.ParameterTypeSecureString, Number: p.Version}, nil
}
