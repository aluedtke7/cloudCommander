// Package lambda shows Lambda functions and what they have done.
package lambda

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/lambda/types"

	"github.com/aluedtke7/cloudCommander/internal/awsclient"
	"github.com/aluedtke7/cloudCommander/internal/jsonfile"
)

type lambdaAPI interface {
	Invoke(context.Context, *lambda.InvokeInput, ...func(*lambda.Options)) (*lambda.InvokeOutput, error)
	ListFunctions(context.Context, *lambda.ListFunctionsInput, ...func(*lambda.Options)) (*lambda.ListFunctionsOutput, error)
	GetFunctionConfiguration(context.Context, *lambda.GetFunctionConfigurationInput, ...func(*lambda.Options)) (*lambda.GetFunctionConfigurationOutput, error)
	GetFunction(context.Context, *lambda.GetFunctionInput, ...func(*lambda.Options)) (*lambda.GetFunctionOutput, error)
	ListAliases(context.Context, *lambda.ListAliasesInput, ...func(*lambda.Options)) (*lambda.ListAliasesOutput, error)
	ListEventSourceMappings(context.Context, *lambda.ListEventSourceMappingsInput, ...func(*lambda.Options)) (*lambda.ListEventSourceMappingsOutput, error)
	GetPolicy(context.Context, *lambda.GetPolicyInput, ...func(*lambda.Options)) (*lambda.GetPolicyOutput, error)
}

type metricsAPI interface {
	GetMetricData(context.Context, *cloudwatch.GetMetricDataInput, ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error)
}

type logsAPI interface {
	FilterLogEvents(context.Context, *cloudwatchlogs.FilterLogEventsInput, ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.FilterLogEventsOutput, error)
	GetLogEvents(context.Context, *cloudwatchlogs.GetLogEventsInput, ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.GetLogEventsOutput, error)
}

// clients are what a stage needs. Tests replace them.
type clients struct {
	lambda  lambdaAPI
	metrics metricsAPI
	logs    logsAPI
}

// invocationPage is how many invocations a page has at least, if there are more.
const invocationPage = 50

// Allow reports whether a stage may change a resource, given what the user has
// typed to confirm it.
type Allow func(stageID, resource, typed string) error

// Service gives the frontend access to Lambda. Every method names the stage it
// works with.
type Service struct {
	client     func(stageID string) (clients, error)
	allow      Allow
	filters    *jsonfile.Store[Filter]
	pageSize   int // of invocations
	eventPages int // to read for a page of invocations, at most
	logPages   int // of the log of an invocation, at most
	coldPages  int // to read to count cold starts, at most

	mu      sync.Mutex
	usages  map[string]cachedUsage // by stage and ARN
	running map[string]*invoking   // by ID
}

// New returns a service that gets its credentials from config. It asks allow
// before it changes something. It remembers the
// filters in the file at filterPath and returns an error if it cannot read them,
// together with a usable service.
func New(config func(stageID string) (aws.Config, error), allow Allow, filterPath string) (*Service, error) {
	return newService(func(stageID string) (clients, error) {
		cfg, err := config(stageID)
		if err != nil {
			return clients{}, err
		}
		return clients{lambda: awsclient.NewLambda(cfg), metrics: awsclient.NewCloudWatch(cfg), logs: awsclient.NewLogs(cfg)}, nil
	}, allow, filterPath)
}

func newService(client func(string) (clients, error), allow Allow, filterPath string) (*Service, error) {
	filters, err := jsonfile.OpenStore[Filter](filterPath)
	return &Service{client: client, allow: allow, filters: filters, pageSize: invocationPage, eventPages: maxEventPages, logPages: maxLogPages, coldPages: maxColdPages, usages: map[string]cachedUsage{}, running: map[string]*invoking{}}, err
}

// Function is a function and how it is set up. It leaves out the environment
// variables, because they often contain secrets.
type Function struct {
	ARN         string `json:"arn"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// Runtime is empty for a container.
	Runtime   string `json:"runtime"`
	Container bool   `json:"container"`
	// Outdated is true if AWS no longer supports the runtime.
	Outdated     bool       `json:"outdated"`
	Architecture string     `json:"architecture"`
	Handler      string     `json:"handler"`
	Memory       int        `json:"memory"`  // MB
	Timeout      int        `json:"timeout"` // seconds
	Role         string     `json:"role"`    // ARN
	LogGroup     string     `json:"logGroup"`
	Modified     *time.Time `json:"modified"`
}

// modifiedLayout is how Lambda writes a time.
const modifiedLayout = "2006-01-02T15:04:05.000-0700"

func newFunction(c types.FunctionConfiguration) Function {
	f := Function{
		ARN: aws.ToString(c.FunctionArn), Name: aws.ToString(c.FunctionName), Description: aws.ToString(c.Description),
		Runtime: string(c.Runtime), Container: c.PackageType == types.PackageTypeImage, Outdated: outdated(c.Runtime, time.Now()),
		Handler: aws.ToString(c.Handler), Memory: int(aws.ToInt32(c.MemorySize)), Timeout: int(aws.ToInt32(c.Timeout)),
		Role: aws.ToString(c.Role), LogGroup: "/aws/lambda/" + aws.ToString(c.FunctionName),
	}
	if len(c.Architectures) > 0 {
		f.Architecture = string(c.Architectures[0])
	}
	if c.LoggingConfig != nil && aws.ToString(c.LoggingConfig.LogGroup) != "" {
		f.LogGroup = *c.LoggingConfig.LogGroup
	}
	if modified, err := time.Parse(modifiedLayout, aws.ToString(c.LastModified)); err == nil {
		f.Modified = &modified
	}
	return f
}

// Functions lists the functions of a stage by name.
func (s *Service) Functions(ctx context.Context, stageID string) ([]Function, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	configurations, err := configurations(ctx, c.lambda)
	if err != nil {
		return nil, err
	}
	functions := make([]Function, len(configurations))
	for i, f := range configurations {
		functions[i] = newFunction(f)
	}
	return functions, nil
}

// configurations returns the functions of a stage by name, as Lambda describes
// them.
func configurations(ctx context.Context, client lambdaAPI) ([]types.FunctionConfiguration, error) {
	var found []types.FunctionConfiguration
	pages := lambda.NewListFunctionsPaginator(client, &lambda.ListFunctionsInput{})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		found = append(found, page.Functions...)
	}
	slices.SortFunc(found, func(a, b types.FunctionConfiguration) int {
		return strings.Compare(strings.ToLower(aws.ToString(a.FunctionName)), strings.ToLower(aws.ToString(b.FunctionName)))
	})
	return found, nil
}
