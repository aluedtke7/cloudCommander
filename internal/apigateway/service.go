// Package apigateway shows the APIs of API Gateway with their stages, routes and
// numbers.
//
// A stage of API Gateway is not a stage of the app. In this package, stageID is
// always one of the app, and stage one of API Gateway.
package apigateway

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/apigateway"
	resttypes "github.com/aws/aws-sdk-go-v2/service/apigateway/types"
	"github.com/aws/aws-sdk-go-v2/service/apigatewayv2"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"

	"github.com/aluedtke7/cloudCommander/internal/awsclient"
	"github.com/aluedtke7/cloudCommander/internal/jsonfile"
	"github.com/aluedtke7/cloudCommander/internal/memo"
	"github.com/aluedtke7/cloudCommander/internal/metrics"
	"github.com/aluedtke7/cloudCommander/internal/pace"
)

// restAPI is for REST APIs.
type restAPI interface {
	GetRestApis(context.Context, *apigateway.GetRestApisInput, ...func(*apigateway.Options)) (*apigateway.GetRestApisOutput, error)
	GetStages(context.Context, *apigateway.GetStagesInput, ...func(*apigateway.Options)) (*apigateway.GetStagesOutput, error)
	GetResources(context.Context, *apigateway.GetResourcesInput, ...func(*apigateway.Options)) (*apigateway.GetResourcesOutput, error)
	GetAuthorizers(context.Context, *apigateway.GetAuthorizersInput, ...func(*apigateway.Options)) (*apigateway.GetAuthorizersOutput, error)
	GetDeployment(context.Context, *apigateway.GetDeploymentInput, ...func(*apigateway.Options)) (*apigateway.GetDeploymentOutput, error)
	GetDeployments(context.Context, *apigateway.GetDeploymentsInput, ...func(*apigateway.Options)) (*apigateway.GetDeploymentsOutput, error)
	UpdateStage(context.Context, *apigateway.UpdateStageInput, ...func(*apigateway.Options)) (*apigateway.UpdateStageOutput, error)
}

// httpAPI is for HTTP and WebSocket APIs, and for the domains of all APIs.
type httpAPI interface {
	GetApis(context.Context, *apigatewayv2.GetApisInput, ...func(*apigatewayv2.Options)) (*apigatewayv2.GetApisOutput, error)
	GetApi(context.Context, *apigatewayv2.GetApiInput, ...func(*apigatewayv2.Options)) (*apigatewayv2.GetApiOutput, error)
	GetStages(context.Context, *apigatewayv2.GetStagesInput, ...func(*apigatewayv2.Options)) (*apigatewayv2.GetStagesOutput, error)
	GetRoutes(context.Context, *apigatewayv2.GetRoutesInput, ...func(*apigatewayv2.Options)) (*apigatewayv2.GetRoutesOutput, error)
	GetIntegrations(context.Context, *apigatewayv2.GetIntegrationsInput, ...func(*apigatewayv2.Options)) (*apigatewayv2.GetIntegrationsOutput, error)
	GetAuthorizers(context.Context, *apigatewayv2.GetAuthorizersInput, ...func(*apigatewayv2.Options)) (*apigatewayv2.GetAuthorizersOutput, error)
	GetDeployment(context.Context, *apigatewayv2.GetDeploymentInput, ...func(*apigatewayv2.Options)) (*apigatewayv2.GetDeploymentOutput, error)
	GetDeployments(context.Context, *apigatewayv2.GetDeploymentsInput, ...func(*apigatewayv2.Options)) (*apigatewayv2.GetDeploymentsOutput, error)
	UpdateStage(context.Context, *apigatewayv2.UpdateStageInput, ...func(*apigatewayv2.Options)) (*apigatewayv2.UpdateStageOutput, error)
	GetDomainNames(context.Context, *apigatewayv2.GetDomainNamesInput, ...func(*apigatewayv2.Options)) (*apigatewayv2.GetDomainNamesOutput, error)
	GetApiMappings(context.Context, *apigatewayv2.GetApiMappingsInput, ...func(*apigatewayv2.Options)) (*apigatewayv2.GetApiMappingsOutput, error)
}

// logsAPI reads access logs.
type logsAPI interface {
	FilterLogEvents(context.Context, *cloudwatchlogs.FilterLogEventsInput, ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.FilterLogEventsOutput, error)
}

// clients are what a stage needs. Tests replace them.
type clients struct {
	rest       restAPI
	http       httpAPI
	cloudWatch metrics.API
	logs       logsAPI
	region     string
}

// Allow reports whether a resource of a stage may be changed. typed is what the
// user has typed to confirm it.
type Allow func(stageID, resource, typed string) error

// Service gives the frontend access to API Gateway. Every method names the stage
// of the app it works with.
type Service struct {
	client    func(stageID string) (clients, error)
	allow     Allow
	addresses memo.Memo[addresses]
	filters   *jsonfile.Store[Filter]
	// Tests make these smaller.
	entryPage      int32
	enoughRequests int
}

// New returns a service that gets its credentials from config. It asks allow
// before it changes anything. It remembers the filters in the file at filterPath
// and returns an error if it cannot read them, together with a usable service.
func New(config func(stageID string) (aws.Config, error), allow Allow, filterPath string) (*Service, error) {
	return newService(func(stageID string) (clients, error) {
		cfg, err := config(stageID)
		if err != nil {
			return clients{}, err
		}
		return clients{
			rest: awsclient.NewAPIGateway(cfg), http: awsclient.NewAPIGatewayV2(cfg), cloudWatch: awsclient.NewCloudWatch(cfg), logs: awsclient.NewLogs(cfg), region: cfg.Region,
		}, nil
	}, allow, filterPath)
}

func newService(client func(string) (clients, error), allow Allow, filterPath string) (*Service, error) {
	filters, err := jsonfile.OpenStore[Filter](filterPath)
	return &Service{client: client, allow: allow, filters: filters, entryPage: entryPage, enoughRequests: enoughRequests}, err
}

// Kind says how an API works.
type Kind string

const (
	REST      Kind = "REST"
	HTTP      Kind = "HTTP"
	WebSocket Kind = "WEBSOCKET"
)

// API is what identifies an API. Several may have the same name.
type API struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind Kind   `json:"kind"`
}

// api is an API with where AWS offers it.
type api struct {
	API
	// url is the address without the stage, or empty if it is turned off.
	url string
	// private is true if only a VPC can reach the API.
	private bool
}

func newRESTAPI(r resttypes.RestApi, region string) api {
	a := api{API: API{ID: aws.ToString(r.Id), Name: aws.ToString(r.Name), Kind: REST}}
	if !r.DisableExecuteApiEndpoint {
		a.url = "https://" + a.ID + ".execute-api." + region + ".amazonaws.com"
		if inChina(region) {
			a.url += ".cn"
		}
	}
	a.private = r.EndpointConfiguration != nil && slices.Contains(r.EndpointConfiguration.Types, resttypes.EndpointTypePrivate)
	return a
}

// inChina is true for regions whose addresses and ARNs differ from the others.
func inChina(region string) bool { return strings.HasPrefix(region, "cn-") }

func newHTTPAPI(id, name *string, kind Kind, disabled *bool, endpoint *string) api {
	a := api{API: API{ID: aws.ToString(id), Name: aws.ToString(name), Kind: kind}}
	if !aws.ToBool(disabled) {
		a.url = aws.ToString(endpoint)
	}
	return a
}

// defaultStage is the stage of an HTTP API that is not part of the address.
const defaultStage = "$default"

// stageURL is where AWS offers a stage, or empty if it does not.
func (a api) stageURL(stage string) string {
	switch {
	case a.url == "" || stage == "":
		return ""
	case stage == defaultStage:
		return a.url
	}
	return a.url + "/" + stage
}

func compareAPIs(a, b API) int {
	return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.ID, b.ID))
}

// Names lists the APIs of a stage by name.
func (s *Service) Names(ctx context.Context, stageID string) ([]API, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	all, err := apis(ctx, c)
	if err != nil {
		return nil, err
	}
	names := make([]API, len(all))
	for i, a := range all {
		names[i] = a.API
	}
	return names, nil
}

// restAPIs lists the REST APIs in no particular order.
func restAPIs(ctx context.Context, c clients) ([]api, error) {
	return every(func(position *string) ([]api, *string, error) {
		out, err := c.rest.GetRestApis(ctx, &apigateway.GetRestApisInput{Limit: aws.Int32(restPage), Position: position})
		if err != nil {
			return nil, nil, err
		}
		page := make([]api, len(out.Items))
		for i, a := range out.Items {
			page[i] = newRESTAPI(a, c.region)
		}
		return page, out.Position, nil
	})
}

func apis(ctx context.Context, c clients) ([]api, error) {
	rest, err := restAPIs(ctx, c)
	if err != nil {
		return nil, err
	}
	others, err := every(func(token *string) ([]api, *string, error) {
		out, err := c.http.GetApis(ctx, &apigatewayv2.GetApisInput{NextToken: token})
		if err != nil {
			return nil, nil, err
		}
		page := make([]api, len(out.Items))
		for i, a := range out.Items {
			page[i] = newHTTPAPI(a.ApiId, a.Name, Kind(a.ProtocolType), a.DisableExecuteApiEndpoint, a.ApiEndpoint)
		}
		return page, out.NextToken, nil
	})
	if err != nil {
		return nil, err
	}
	found := append(rest, others...)
	slices.SortFunc(found, func(a, b api) int { return compareAPIs(a.API, b.API) })
	return found, nil
}

// restPage is how many entries of a REST API AWS returns at once at most.
const restPage = 500

// every reads all pages. read gets nil for the first one.
func every[T any](read func(token *string) ([]T, *string, error)) ([]T, error) {
	var all []T
	var token *string
	for {
		page, next, err := read(token)
		if err != nil {
			return nil, err
		}
		all = append(all, page...)
		if aws.ToString(next) == "" {
			return all, nil
		}
		token = next
	}
}

// AWS allows 10 calls a second for the whole account, and 40 for a moment. The app
// starts a few at once, and then leaves room for other tools.
const (
	firstCalls = 10
	callPause  = 150 * time.Millisecond
)

func paced(ctx context.Context, n int, do func(i int)) {
	pace.Each(ctx, n, firstCalls, callPause, do)
}
