// Package parameters shows the parameters of the Parameter Store. It asks for a
// secret value only if the user wants to see it.
package parameters

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"

	"github.com/aluedtke7/cloudCommander/internal/awsclient"
	"github.com/aluedtke7/cloudCommander/internal/jsonfile"
	"github.com/aluedtke7/cloudCommander/internal/memo"
)

type ssmAPI interface {
	DescribeParameters(context.Context, *ssm.DescribeParametersInput, ...func(*ssm.Options)) (*ssm.DescribeParametersOutput, error)
	GetParameter(context.Context, *ssm.GetParameterInput, ...func(*ssm.Options)) (*ssm.GetParameterOutput, error)
	GetParameters(context.Context, *ssm.GetParametersInput, ...func(*ssm.Options)) (*ssm.GetParametersOutput, error)
	GetParameterHistory(context.Context, *ssm.GetParameterHistoryInput, ...func(*ssm.Options)) (*ssm.GetParameterHistoryOutput, error)
	ListTagsForResource(context.Context, *ssm.ListTagsForResourceInput, ...func(*ssm.Options)) (*ssm.ListTagsForResourceOutput, error)
	PutParameter(context.Context, *ssm.PutParameterInput, ...func(*ssm.Options)) (*ssm.PutParameterOutput, error)
	DeleteParameter(context.Context, *ssm.DeleteParameterInput, ...func(*ssm.Options)) (*ssm.DeleteParameterOutput, error)
}

// Service gives the frontend access to the Parameter Store. Every method names
// the stage it works with.
type Service struct {
	client     func(stageID string) (ssmAPI, error)
	allow      Allow
	sources    []ReferenceSource
	filters    *jsonfile.Store[Filter]
	references memo.Memo[[]Reference] // by stage and number of the source
}

// New returns a service that gets its credentials from config. It asks allow
// before it changes anything. The sources tell what uses the parameters of a
// stage. It remembers the filters in the file at filterPath and returns an error
// if it cannot read them, together with a usable service.
func New(config func(stageID string) (aws.Config, error), allow Allow, sources []ReferenceSource, filterPath string) (*Service, error) {
	return newService(func(stageID string) (ssmAPI, error) {
		cfg, err := config(stageID)
		if err != nil {
			return nil, err
		}
		return awsclient.NewSSM(cfg), nil
	}, allow, sources, filterPath)
}

func newService(client func(string) (ssmAPI, error), allow Allow, sources []ReferenceSource, filterPath string) (*Service, error) {
	filters, err := jsonfile.OpenStore[Filter](filterPath)
	return &Service{client: client, allow: allow, sources: sources, filters: filters}, err
}

// Parameter is a parameter in its current version.
type Parameter struct {
	Name string `json:"name"`
	// Type is String, StringList or SecureString.
	Type string `json:"type"`
	Version
}

// Version is what a parameter was set to at some time.
type Version struct {
	Number int64 `json:"number"`
	// Secret values are encrypted. Reveal returns them.
	Secret bool `json:"secret"`
	// Value is nil if it is secret or could not be read.
	Value   *string    `json:"value"`
	Changed *time.Time `json:"changed"`
	// ChangedBy is the ARN of the role or user, or empty if it is not known.
	ChangedBy string `json:"changedBy"`
}

func newVersion(number int64, kind types.ParameterType, changed *time.Time, user *string) Version {
	return Version{Number: number, Secret: kind == types.ParameterTypeSecureString, Changed: changed, ChangedBy: aws.ToString(user)}
}

// List is the parameters of a stage.
type List struct {
	Parameters []Parameter `json:"parameters"`
	// ValuesError says why values are missing that are not secret. If one is
	// denied, those read together with it are missing too. Details reads each alone.
	ValuesError string `json:"valuesError"`
}

// Names lists the names of the parameters of a stage.
func (s *Service) Names(ctx context.Context, stageID string) ([]string, error) {
	client, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	all, err := describe(ctx, client)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(all))
	for i, p := range all {
		names[i] = aws.ToString(p.Name)
	}
	return names, nil
}

// Parameters lists the parameters of a stage by name.
func (s *Service) Parameters(ctx context.Context, stageID string) (List, error) {
	client, err := s.client(stageID)
	if err != nil {
		return List{}, err
	}
	all, err := describe(ctx, client)
	if err != nil {
		return List{}, err
	}
	list := List{Parameters: make([]Parameter, len(all))}
	for i, p := range all {
		list.Parameters[i] = newParameter(p)
	}
	list.ValuesError = addValues(ctx, client, list.Parameters)
	return list, ctx.Err()
}

func newParameter(p types.ParameterMetadata) Parameter {
	return Parameter{Name: aws.ToString(p.Name), Type: string(p.Type), Version: newVersion(p.Version, p.Type, p.LastModifiedDate, p.LastModifiedUser)}
}

// describePageSize is the most that AWS returns at once, about parameters as well
// as about their versions.
const describePageSize = 50

// describe returns what AWS knows about parameters except their values, sorted by
// name.
func describe(ctx context.Context, client ssmAPI, filters ...types.ParameterStringFilter) ([]types.ParameterMetadata, error) {
	found := []types.ParameterMetadata{}
	pages := ssm.NewDescribeParametersPaginator(client, &ssm.DescribeParametersInput{MaxResults: aws.Int32(describePageSize), ParameterFilters: filters})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		found = append(found, page.Parameters...)
	}
	slices.SortFunc(found, func(a, b types.ParameterMetadata) int {
		nameA, nameB := aws.ToString(a.Name), aws.ToString(b.Name)
		return cmp.Or(strings.Compare(strings.ToLower(nameA), strings.ToLower(nameB)), strings.Compare(nameA, nameB))
	})
	return found, nil
}

const (
	// valuesPerCall is the most that AWS returns at once.
	valuesPerCall = 10
	// parallelCalls is low because everybody in the account shares the 40 calls per
	// second that AWS allows, also the applications that read their settings.
	parallelCalls = 2
)

// addValues reads the values that are not secret. It returns why some are
// missing, if so.
func addValues(ctx context.Context, client ssmAPI, parameters []Parameter) string {
	byName := map[string]*Parameter{}
	names := []string{}
	for i := range parameters {
		if p := &parameters[i]; !p.Secret {
			byName[p.Name] = p
			names = append(names, p.Name)
		}
	}
	values, err := read(ctx, client, names, false)
	for _, v := range values {
		// It may have been replaced by a secret one since. Its value is encrypted then.
		if p := byName[aws.ToString(v.Name)]; p != nil && v.Type != types.ParameterTypeSecureString {
			if v.Version != p.Number { // changed since, AWS does not say here by whom
				p.Version = newVersion(v.Version, v.Type, v.LastModifiedDate, nil)
			}
			p.Value = v.Value
		}
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

// read returns parameters with their values. If some cannot be read, it returns
// the others with the error.
func read(ctx context.Context, client ssmAPI, names []string, decrypt bool) ([]types.Parameter, error) {
	batches := slices.Collect(slices.Chunk(names, valuesPerCall))
	values := make([][]types.Parameter, len(batches))
	failed := make([]error, len(batches))
	var wg sync.WaitGroup
	slots := make(chan struct{}, parallelCalls)
	for i, batch := range batches {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			out, err := client.GetParameters(ctx, &ssm.GetParametersInput{Names: batch, WithDecryption: &decrypt})
			if err != nil {
				failed[i] = err
				return
			}
			values[i] = out.Parameters
		})
	}
	wg.Wait()
	return slices.Concat(values...), cmp.Or(failed...)
}
