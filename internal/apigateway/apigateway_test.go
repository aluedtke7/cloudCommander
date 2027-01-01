package apigateway

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/apigateway"
	resttypes "github.com/aws/aws-sdk-go-v2/service/apigateway/types"
	"github.com/aws/aws-sdk-go-v2/service/apigatewayv2"
	httptypes "github.com/aws/aws-sdk-go-v2/service/apigatewayv2/types"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	cloudwatchtypes "github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	logtypes "github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"

	"github.com/aluedtke7/cloudCommander/internal/metrics"
	"github.com/aluedtke7/cloudCommander/internal/period"
)

const (
	functions = "arn:aws:lambda:eu-central-1:111122223333:function:"
	invoke    = "arn:aws:apigateway:eu-central-1:lambda:path/2015-03-31/functions/" + functions
	created   = "2026-12-29T16:20:00Z"
)

var (
	errDenied     = errors.New("denied")
	errReadOnly   = errors.New("read-only")
	errNotAllowed = errors.New("not allowed")
)

// denials are errors by call, or by call and ID.
type denials map[string]error

func (d denials) of(call string, id *string) error {
	if err := d[call]; err != nil {
		return err
	}
	return d[call+" "+aws.ToString(id)]
}

// page returns two entries at a time.
func page[T any](all []T, token *string) ([]T, *string) {
	first, _ := strconv.Atoi(aws.ToString(token))
	last := min(first+2, len(all))
	if last == len(all) {
		return all[first:], nil
	}
	return all[first:last], aws.String(strconv.Itoa(last))
}

type fakeREST struct {
	denied      denials
	apis        []resttypes.RestApi
	stages      map[string][]resttypes.Stage
	resources   []resttypes.Resource
	authorizers []resttypes.Authorizer
	summary     map[string]map[string]resttypes.MethodSnapshot
	summaries   map[string]map[string]map[string]resttypes.MethodSnapshot // by deployment, in place of summary
	deployments []resttypes.Deployment
	updates     []*apigateway.UpdateStageInput
}

func (f *fakeREST) GetRestApis(_ context.Context, in *apigateway.GetRestApisInput, _ ...func(*apigateway.Options)) (*apigateway.GetRestApisOutput, error) {
	found, next := page(f.apis, in.Position)
	return &apigateway.GetRestApisOutput{Items: found, Position: next}, f.denied.of("GetRestApis", nil)
}

func (f *fakeREST) GetStages(_ context.Context, in *apigateway.GetStagesInput, _ ...func(*apigateway.Options)) (*apigateway.GetStagesOutput, error) {
	return &apigateway.GetStagesOutput{Item: f.stages[*in.RestApiId]}, f.denied.of("GetStages", in.RestApiId)
}

func (f *fakeREST) GetResources(_ context.Context, in *apigateway.GetResourcesInput, _ ...func(*apigateway.Options)) (*apigateway.GetResourcesOutput, error) {
	if !slices.Equal(in.Embed, []string{"methods"}) {
		return nil, errors.New("the methods are missing")
	}
	found, next := page(f.resources, in.Position)
	return &apigateway.GetResourcesOutput{Items: found, Position: next}, f.denied.of("GetResources", nil)
}

func (f *fakeREST) GetAuthorizers(_ context.Context, in *apigateway.GetAuthorizersInput, _ ...func(*apigateway.Options)) (*apigateway.GetAuthorizersOutput, error) {
	found, next := page(f.authorizers, in.Position)
	return &apigateway.GetAuthorizersOutput{Items: found, Position: next}, f.denied.of("GetAuthorizers", nil)
}

func (f *fakeREST) GetDeployment(_ context.Context, in *apigateway.GetDeploymentInput, _ ...func(*apigateway.Options)) (*apigateway.GetDeploymentOutput, error) {
	if !slices.Equal(in.Embed, []string{"apisummary"}) {
		return nil, errors.New("the summary is missing")
	}
	if f.summaries != nil {
		return &apigateway.GetDeploymentOutput{ApiSummary: f.summaries[*in.DeploymentId]}, f.denied.of("GetDeployment", in.DeploymentId)
	}
	return &apigateway.GetDeploymentOutput{Id: in.DeploymentId, Description: aws.String("Checkout v2"), CreatedDate: at(created), ApiSummary: f.summary}, f.denied.of("GetDeployment", nil)
}

type fakeHTTP struct {
	denied       denials
	apis         []httptypes.Api
	stages       map[string][]httptypes.Stage
	routes       []httptypes.Route
	integrations []httptypes.Integration
	authorizers  []httptypes.Authorizer
	domains      []string
	mappings     map[string][]httptypes.ApiMapping
	deployments  []httptypes.Deployment
	updates      []*apigatewayv2.UpdateStageInput
	domainReads  int
}

func (f *fakeHTTP) GetApis(_ context.Context, in *apigatewayv2.GetApisInput, _ ...func(*apigatewayv2.Options)) (*apigatewayv2.GetApisOutput, error) {
	found, next := page(f.apis, in.NextToken)
	return &apigatewayv2.GetApisOutput{Items: found, NextToken: next}, f.denied.of("GetApis", nil)
}

func (f *fakeHTTP) GetApi(_ context.Context, in *apigatewayv2.GetApiInput, _ ...func(*apigatewayv2.Options)) (*apigatewayv2.GetApiOutput, error) {
	for _, a := range f.apis {
		if *a.ApiId == *in.ApiId {
			return &apigatewayv2.GetApiOutput{ApiId: a.ApiId, Name: a.Name, ProtocolType: a.ProtocolType, ApiEndpoint: a.ApiEndpoint, DisableExecuteApiEndpoint: a.DisableExecuteApiEndpoint}, f.denied.of("GetApi", nil)
		}
	}
	return nil, &httptypes.NotFoundException{}
}

func (f *fakeHTTP) GetStages(_ context.Context, in *apigatewayv2.GetStagesInput, _ ...func(*apigatewayv2.Options)) (*apigatewayv2.GetStagesOutput, error) {
	found, next := page(f.stages[*in.ApiId], in.NextToken)
	return &apigatewayv2.GetStagesOutput{Items: found, NextToken: next}, f.denied.of("GetStages", in.ApiId)
}

func (f *fakeHTTP) GetRoutes(_ context.Context, in *apigatewayv2.GetRoutesInput, _ ...func(*apigatewayv2.Options)) (*apigatewayv2.GetRoutesOutput, error) {
	found, next := page(f.routes, in.NextToken)
	return &apigatewayv2.GetRoutesOutput{Items: found, NextToken: next}, f.denied.of("GetRoutes", nil)
}

func (f *fakeHTTP) GetIntegrations(_ context.Context, in *apigatewayv2.GetIntegrationsInput, _ ...func(*apigatewayv2.Options)) (*apigatewayv2.GetIntegrationsOutput, error) {
	found, next := page(f.integrations, in.NextToken)
	return &apigatewayv2.GetIntegrationsOutput{Items: found, NextToken: next}, f.denied.of("GetIntegrations", nil)
}

func (f *fakeHTTP) GetAuthorizers(_ context.Context, in *apigatewayv2.GetAuthorizersInput, _ ...func(*apigatewayv2.Options)) (*apigatewayv2.GetAuthorizersOutput, error) {
	found, next := page(f.authorizers, in.NextToken)
	return &apigatewayv2.GetAuthorizersOutput{Items: found, NextToken: next}, f.denied.of("GetAuthorizers", nil)
}

func (f *fakeHTTP) GetDeployment(_ context.Context, in *apigatewayv2.GetDeploymentInput, _ ...func(*apigatewayv2.Options)) (*apigatewayv2.GetDeploymentOutput, error) {
	return &apigatewayv2.GetDeploymentOutput{DeploymentId: in.DeploymentId, CreatedDate: at(created)}, f.denied.of("GetDeployment", nil)
}

func (f *fakeHTTP) GetDomainNames(_ context.Context, in *apigatewayv2.GetDomainNamesInput, _ ...func(*apigatewayv2.Options)) (*apigatewayv2.GetDomainNamesOutput, error) {
	if in.NextToken == nil {
		f.domainReads++
	}
	names, next := page(f.domains, in.NextToken)
	out := &apigatewayv2.GetDomainNamesOutput{NextToken: next}
	for _, name := range names {
		out.Items = append(out.Items, httptypes.DomainName{DomainName: &name})
	}
	return out, f.denied.of("GetDomainNames", nil)
}

func (f *fakeHTTP) GetApiMappings(_ context.Context, in *apigatewayv2.GetApiMappingsInput, _ ...func(*apigatewayv2.Options)) (*apigatewayv2.GetApiMappingsOutput, error) {
	found, next := page(f.mappings[*in.DomainName], in.NextToken)
	return &apigatewayv2.GetApiMappingsOutput{Items: found, NextToken: next}, f.denied.of("GetApiMappings", in.DomainName)
}

// fakeCloudWatch has points by metric, statistic, period and the values of the
// dimensions.
type fakeCloudWatch struct {
	denied   denials
	points   map[string][]metrics.Point
	entries  []logtypes.FilteredLogEvent // oldest first
	patterns []string
}

func (f *fakeCloudWatch) GetMetricData(_ context.Context, in *cloudwatch.GetMetricDataInput, _ ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error) {
	out := &cloudwatch.GetMetricDataOutput{}
	for _, q := range in.MetricDataQueries {
		m := q.MetricStat.Metric
		key := []string{*m.Namespace, *m.MetricName, *q.MetricStat.Stat, (time.Duration(*q.MetricStat.Period) * time.Second).String()}
		for _, d := range m.Dimensions {
			if *d.Value == "" {
				return nil, errors.New("a dimension is empty")
			}
			key = append(key, *d.Name+"="+*d.Value)
		}
		r := cloudwatchtypes.MetricDataResult{Id: q.Id}
		for _, p := range f.points[strings.Join(key, " ")] {
			r.Timestamps, r.Values = append(r.Timestamps, p.At), append(r.Values, p.Value)
		}
		out.MetricDataResults = append(out.MetricDataResults, r)
	}
	return out, f.denied.of("GetMetricData", nil)
}

func at(text string) *time.Time {
	t, err := time.Parse(time.RFC3339, text)
	if err != nil {
		panic(err)
	}
	return &t
}

func newFixture(t *testing.T) (*Service, *fakeREST, *fakeHTTP, *fakeCloudWatch) {
	t.Helper()
	rest, http, numbers := &fakeREST{denied: denials{}}, &fakeHTTP{denied: denials{}}, &fakeCloudWatch{denied: denials{}, points: map[string][]metrics.Point{}}
	s, err := newService(func(stageID string) (clients, error) {
		if stageID == "prod" {
			return clients{}, errors.New("not signed in")
		}
		return clients{rest, http, numbers, numbers, "eu-central-1"}, nil
	}, func(stageID, resource, typed string) error {
		switch {
		case stageID == "locked":
			return errReadOnly
		case typed != resource:
			return errNotAllowed
		}
		return nil
	}, filepath.Join(t.TempDir(), "filters.json"))
	if err != nil {
		t.Fatal(err)
	}
	return s, rest, http, numbers
}

func restAPINamed(id, name string) resttypes.RestApi { return resttypes.RestApi{Id: &id, Name: &name} }

func restStagesNamed(names ...string) (stages []resttypes.Stage) {
	for _, name := range names {
		stages = append(stages, resttypes.Stage{StageName: &name})
	}
	return stages
}

func httpAPINamed(id, name string, kind httptypes.ProtocolType) httptypes.Api {
	scheme := "https://"
	if kind == httptypes.ProtocolTypeWebsocket {
		scheme = "wss://"
	}
	return httptypes.Api{ApiId: &id, Name: &name, ProtocolType: kind, ApiEndpoint: aws.String(scheme + id + ".example.com")}
}

func httpStagesNamed(names ...string) (stages []httptypes.Stage) {
	for _, name := range names {
		stages = append(stages, httptypes.Stage{StageName: &name})
	}
	return stages
}

func mapping(api, stage, path string) httptypes.ApiMapping {
	return httptypes.ApiMapping{ApiId: &api, Stage: &stage, ApiMappingKey: &path}
}

func TestStages(t *testing.T) {
	s, rest, http, _ := newFixture(t)
	private := restAPINamed("r2", "internal")
	private.EndpointConfiguration = &resttypes.EndpointConfiguration{Types: []resttypes.EndpointType{resttypes.EndpointTypePrivate}}
	hidden := restAPINamed("r3", "hidden")
	hidden.DisableExecuteApiEndpoint = true
	rest.apis = []resttypes.RestApi{restAPINamed("r1", "Shop"), private, hidden, restAPINamed("r4", "empty"), restAPINamed("r5", "gone")}
	rest.stages = map[string][]resttypes.Stage{"r1": restStagesNamed("v2", "v1"), "r2": restStagesNamed("live"), "r3": restStagesNamed("live")}
	rest.denied["GetStages r5"] = &resttypes.NotFoundException{}
	http.apis = []httptypes.Api{httpAPINamed("h1", "admin", httptypes.ProtocolTypeHttp), httpAPINamed("w1", "tracking", httptypes.ProtocolTypeWebsocket), httpAPINamed("h2", "denied", httptypes.ProtocolTypeHttp)}
	http.stages = map[string][]httptypes.Stage{"h1": httpStagesNamed("$default", "beta", "alpha"), "w1": httpStagesNamed("live")}
	http.denied["GetStages h2"] = errDenied
	http.domains = []string{"api.example.com", "shop.example.com", "admin.example.com"}
	http.mappings = map[string][]httptypes.ApiMapping{
		"api.example.com":   {mapping("r1", "v2", "shop/v2"), mapping("r1", "v1", "(none)"), mapping("h1", "beta", "admin")},
		"shop.example.com":  {mapping("r1", "v2", "")},
		"admin.example.com": {mapping("h1", "$default", "")},
	}

	got, err := s.Stages(t.Context(), "dev")
	const aws1 = ".execute-api.eu-central-1.amazonaws.com"
	none := []string{}
	want := []Stage{
		{API{"h1", "admin", HTTP}, "$default", "https://h1.example.com", []string{"admin.example.com"}, false, false, ""},
		{API{"h1", "admin", HTTP}, "alpha", "https://h1.example.com/alpha", none, false, false, ""},
		{API{"h1", "admin", HTTP}, "beta", "https://h1.example.com/beta", []string{"api.example.com/admin"}, false, false, ""},
		{API{"h2", "denied", HTTP}, "", "", none, false, false, "denied"},
		{API{"r4", "empty", REST}, "", "", none, false, false, ""},
		{API{"r3", "hidden", REST}, "live", "", none, false, false, ""},
		{API{"r2", "internal", REST}, "live", "https://r2" + aws1 + "/live", none, true, false, ""},
		{API{"r1", "Shop", REST}, "v1", "https://r1" + aws1 + "/v1", []string{"api.example.com"}, false, false, ""},
		{API{"r1", "Shop", REST}, "v2", "https://r1" + aws1 + "/v2", []string{"shop.example.com", "api.example.com/shop/v2"}, false, false, ""},
		{API{"w1", "tracking", WebSocket}, "live", "wss://w1.example.com/live", none, false, false, ""},
	}
	if err != nil || got.AddressesError != "" || !reflect.DeepEqual(got.Stages, want) {
		t.Errorf("Stages =\n%+v, %v, want\n%+v", got, err, want)
	}

	http.denied["GetApiMappings api.example.com"] = errDenied
	if got, err := s.Stages(t.Context(), "dev"); err != nil || got.AddressesError != "denied" || !slices.Equal(got.Stages[8].Addresses, []string{"shop.example.com"}) {
		t.Errorf("without one of the domains: %+v, %v", got, err)
	}
	http.denied["GetDomainNames"] = errDenied
	if got, err := s.Stages(t.Context(), "dev"); err != nil || got.AddressesError != "denied" || len(got.Stages) != len(want) {
		t.Errorf("without domains: %+v, %v", got, err)
	}
	for _, denied := range []denials{http.denied, rest.denied} {
		call := "GetApis"
		if _, ok := denied["GetStages r5"]; ok {
			call = "GetRestApis"
		}
		denied[call] = errDenied
		if _, err := s.Stages(t.Context(), "dev"); !errors.Is(err, errDenied) {
			t.Errorf("without %s: %v", call, err)
		}
		delete(denied, call)
	}
	if _, err := s.Stages(t.Context(), "prod"); err == nil {
		t.Error("no error in a stage that is not signed in")
	}
}

func TestStagesWithTheSameNumbers(t *testing.T) {
	s, rest, _, _ := newFixture(t)
	rest.apis = []resttypes.RestApi{restAPINamed("1", "shop"), restAPINamed("2", "shöp"), restAPINamed("3", "shp"), restAPINamed("4", "empty"), restAPINamed("5", "empty")}
	rest.stages = map[string][]resttypes.Stage{"1": restStagesNamed("live"), "2": restStagesNamed("live", "test"), "3": restStagesNamed("live")}
	got, err := s.Stages(t.Context(), "dev")
	if err != nil {
		t.Fatal(err)
	}
	var shared []string
	for _, stage := range got.Stages {
		if stage.SharedNumbers {
			shared = append(shared, stage.ID+" "+stage.Stage)
		}
	}
	if !slices.Equal(shared, []string{"3 live", "2 live"}) {
		t.Errorf("shared = %v", shared)
	}
}

func TestManyAPIsStayBelowTheLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, rest, _, _ := newFixture(t)
		for i := range 110 {
			rest.apis = append(rest.apis, restAPINamed(strconv.Itoa(i), "api"))
		}
		begin := time.Now()
		got, err := s.Stages(t.Context(), "dev")
		if took := time.Since(begin); err != nil || len(got.Stages) != 110 || took < 10*time.Second {
			t.Errorf("%d stages after %v, %v", len(got.Stages), took, err)
		}

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if _, err := s.Stages(ctx, "dev"); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("after the end of the context: %v", err)
		}
	})
}

func TestNames(t *testing.T) {
	s, rest, http, _ := newFixture(t)
	if got, err := s.Names(t.Context(), "dev"); err != nil || got == nil || len(got) != 0 {
		t.Errorf("without APIs: %v, %v", got, err)
	}
	rest.apis = []resttypes.RestApi{restAPINamed("2", "b"), restAPINamed("1", "b")}
	http.apis = []httptypes.Api{httpAPINamed("3", "A", httptypes.ProtocolTypeHttp)}
	got, err := s.Names(t.Context(), "dev")
	if want := []API{{"3", "A", HTTP}, {"1", "b", REST}, {"2", "b", REST}}; err != nil || !slices.Equal(got, want) {
		t.Errorf("Names = %v, %v, want %v", got, err, want)
	}
	if _, err := s.Names(t.Context(), "prod"); err == nil {
		t.Error("no error in a stage that is not signed in")
	}
}

func restMethod(uri, authorizer string) resttypes.Method {
	return resttypes.Method{AuthorizerId: &authorizer, MethodIntegration: &resttypes.Integration{Type: resttypes.IntegrationTypeAwsProxy, Uri: &uri}}
}

func snapshotOf(authorization string, key bool) resttypes.MethodSnapshot {
	return resttypes.MethodSnapshot{AuthorizationType: &authorization, ApiKeyRequired: key}
}

func TestDetailsOfARESTAPI(t *testing.T) {
	s, rest, http, _ := newFixture(t)
	rest.apis = []resttypes.RestApi{restAPINamed("r1", "shop")}
	rest.stages = map[string][]resttypes.Stage{"r1": {{
		StageName: aws.String("live"), Description: aws.String("For everybody"), CreatedDate: at(created), DeploymentId: aws.String("d1"), CanarySettings: &resttypes.CanarySettings{PercentTraffic: 5},
		Variables:         map[string]string{"alias": "blue"},
		AccessLogSettings: &resttypes.AccessLogSettings{DestinationArn: aws.String("arn:aws:logs:eu-central-1:111122223333:log-group:/api/shop:*"), Format: aws.String(` {"id":"$context.requestId","status":$context.status,"function":"$context.integration.requestId"} `)},
		MethodSettings:    map[string]resttypes.MethodSetting{"*/*": {MetricsEnabled: true, ThrottlingRateLimit: 500, ThrottlingBurstLimit: 100}, "~1orders~1{id}/GET": {}},
	}}}
	rest.resources = []resttypes.Resource{
		{Path: aws.String("/")},
		{Path: aws.String("/orders"), ResourceMethods: map[string]resttypes.Method{"POST": restMethod(invoke+"order-validate:${stageVariables.alias}/invocations", "a3"), "DELETE": restMethod(invoke+"new/invocations", "")}},
		{Path: aws.String("/orders/{id}"), ResourceMethods: map[string]resttypes.Method{"GET": {}}},
	}
	rest.authorizers = []resttypes.Authorizer{{Id: aws.String("a1")}, {Id: aws.String("a2")}, {Id: aws.String("a3"), Name: aws.String("customers")}}
	rest.summary = map[string]map[string]resttypes.MethodSnapshot{
		"/orders": {"POST": snapshotOf("COGNITO_USER_POOLS", true)}, "/orders/{id}": {"GET": snapshotOf("NONE", false)}, "/old": {"GET": snapshotOf("NONE", false)},
	}
	http.domains = []string{"api.example.com"}
	http.mappings = map[string][]httptypes.ApiMapping{"api.example.com": {mapping("r1", "live", "")}}

	got, err := s.Details(t.Context(), "dev", REST, "r1", "live")
	want := Details{
		Stage:       Stage{API: API{"r1", "shop", REST}, Stage: "live", URL: "https://r1.execute-api.eu-central-1.amazonaws.com/live", Addresses: []string{"api.example.com"}},
		Stages:      []string{"live"},
		Description: "For everybody", Created: *at(created), Deployment: &Deployment{"d1", "Checkout v2", *at(created)}, Throttling: &Throttling{500, 100}, Canary: 5,
		AccessLog: &AccessLog{ARN: "arn:aws:logs:eu-central-1:111122223333:log-group:/api/shop:*", Group: "/api/shop", Format: ` {"id":"$context.requestId","status":$context.status,"function":"$context.integration.requestId"} `, Readable: true, HasTargetID: true},
		Routes: []Route{
			{Method: "GET", Path: "/old", Authorization: "NONE", Metrics: true},
			{Method: "POST", Path: "/orders", Target: &Target{Kind: TargetLambda, Name: "order-validate", ARN: functions + "order-validate:blue"}, Authorization: "COGNITO_USER_POOLS", Authorizer: "customers", APIKey: true, Metrics: true},
			{Method: "GET", Path: "/orders/{id}", Authorization: "NONE"},
		},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Details =\n%+v, %v, want\n%+v", got, err, want)
	}

	if _, err := s.Details(t.Context(), "dev", REST, "r1", "live"); err != nil || http.domainReads != 1 {
		t.Errorf("read the domains %d times, %v", http.domainReads, err)
	}
	s.Forget()
	if _, err := s.Details(t.Context(), "dev", REST, "r1", "live"); err != nil || http.domainReads != 2 {
		t.Errorf("read the domains %d times after the stages have changed, %v", http.domainReads, err)
	}
	rest.denied["GetDeployment"] = errDenied
	if got, err := s.Details(t.Context(), "dev", REST, "r1", "live"); err != nil || got.DeploymentError != "denied" || got.Deployment != nil || len(got.Routes) != 3 || got.Routes[0].Method != "DELETE" {
		t.Errorf("without the deployment: %+v, %v", got, err)
	}
	rest.denied["GetAuthorizers"] = errDenied
	if got, err := s.Details(t.Context(), "dev", REST, "r1", "live"); err != nil || got.RoutesError != "denied" || got.Routes[1].Target == nil {
		t.Errorf("without the authorizers: %+v, %v", got, err)
	}
	rest.denied["GetResources"] = errDenied
	if got, err := s.Details(t.Context(), "dev", REST, "r1", "live"); err != nil || got.RoutesError == "" || got.Routes == nil {
		t.Errorf("without the routes: %+v, %v", got, err)
	}
	for _, call := range []string{"GetStages", "GetRestApis"} {
		rest.denied[call] = errDenied
		if _, err := s.Details(t.Context(), "dev", REST, "r1", "live"); !errors.Is(err, errDenied) {
			t.Errorf("without %s: %v", call, err)
		}
		delete(rest.denied, call)
	}
	if _, err := s.Details(t.Context(), "dev", REST, "r1", "gone"); err == nil {
		t.Errorf("a stage that is gone: %v", err)
	}
	if _, err := s.Details(t.Context(), "dev", REST, "r9", "live"); !errors.Is(err, errGone) {
		t.Errorf("an API that is gone: %v", err)
	}
	if _, err := s.Details(t.Context(), "prod", REST, "r1", "live"); err == nil {
		t.Error("no error in a stage that is not signed in")
	}
}

func TestDetailsOfAnHTTPAPI(t *testing.T) {
	s, _, http, _ := newFixture(t)
	http.apis = []httptypes.Api{httpAPINamed("h1", "admin", httptypes.ProtocolTypeHttp)}
	http.stages = map[string][]httptypes.Stage{"h1": {{
		StageName: aws.String("$default"), CreatedDate: at(created), AutoDeploy: aws.Bool(true), DeploymentId: aws.String("d1"),
		AccessLogSettings:    &httptypes.AccessLogSettings{DestinationArn: aws.String("arn:aws:firehose:eu-central-1:111122223333:deliverystream/amazon-apigateway-x"), Format: aws.String("$context.requestId")},
		DefaultRouteSettings: &httptypes.RouteSettings{DetailedMetricsEnabled: aws.Bool(true), ThrottlingRateLimit: aws.Float64(50), ThrottlingBurstLimit: aws.Int32(20)},
		RouteSettings:        map[string]httptypes.RouteSettings{"GET /users": {DetailedMetricsEnabled: aws.Bool(false)}, "POST /users": {ThrottlingRateLimit: aws.Float64(1)}},
	}}}
	http.routes = []httptypes.Route{
		{RouteKey: aws.String("POST /users"), Target: aws.String("integrations/i3"), AuthorizationType: httptypes.AuthorizationTypeJwt, AuthorizerId: aws.String("a1")},
		{RouteKey: aws.String("$default"), Target: aws.String("integrations/i1"), AuthorizationType: httptypes.AuthorizationTypeNone},
		{RouteKey: aws.String("GET /users"), AuthorizationType: httptypes.AuthorizationTypeNone},
	}
	http.integrations = []httptypes.Integration{
		{IntegrationId: aws.String("i1"), IntegrationType: httptypes.IntegrationTypeHttpProxy, IntegrationUri: aws.String("https://me:secret@example.com/{proxy}?key=secret")},
		{IntegrationId: aws.String("i2")},
		{IntegrationId: aws.String("i3"), IntegrationType: httptypes.IntegrationTypeAwsProxy, IntegrationUri: aws.String(functions + "users")},
	}
	http.authorizers = []httptypes.Authorizer{{AuthorizerId: aws.String("a1"), Name: aws.String("staff")}}

	got, err := s.Details(t.Context(), "dev", HTTP, "h1", "$default")
	want := Details{
		Stage:   Stage{API: API{"h1", "admin", HTTP}, Stage: "$default", URL: "https://h1.example.com", Addresses: []string{}},
		Stages:  []string{"$default"},
		Created: *at(created), Deployment: &Deployment{ID: "d1", Created: *at(created)}, AutoDeploy: true, Throttling: &Throttling{50, 20},
		AccessLog: &AccessLog{ARN: "arn:aws:firehose:eu-central-1:111122223333:deliverystream/amazon-apigateway-x", Format: "$context.requestId"},
		Routes: []Route{
			{Path: "$default", Target: &Target{Kind: TargetHTTP, Name: "example.com", URL: "https://example.com/{proxy}"}, Authorization: "NONE"},
			{Method: "GET", Path: "/users", Authorization: "NONE"},
			{Method: "POST", Path: "/users", Target: &Target{Kind: TargetLambda, Name: "users", ARN: functions + "users"}, Authorization: "JWT", Authorizer: "staff", Metrics: true},
		},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Details =\n%+v, %v, want\n%+v", got, err, want)
	}

	http.denied["GetIntegrations"], http.denied["GetDeployment"], http.denied["GetDomainNames"] = errDenied, errDenied, errDenied
	s.Forget()
	if got, err := s.Details(t.Context(), "dev", HTTP, "h1", "$default"); err != nil || got.RoutesError != "denied" || got.DeploymentError != "denied" || got.AddressesError != "denied" || len(got.Routes) != 3 {
		t.Errorf("without the parts: %+v, %v", got, err)
	}
	http.denied["GetRoutes"] = errDenied
	if got, err := s.Details(t.Context(), "dev", HTTP, "h1", "$default"); err != nil || got.RoutesError != "denied" || got.Routes == nil {
		t.Errorf("without the routes: %+v, %v", got, err)
	}
	http.denied["GetStages"] = errDenied
	if _, err := s.Details(t.Context(), "dev", HTTP, "h1", "$default"); !errors.Is(err, errDenied) {
		t.Errorf("without the stage: %v", err)
	}
}

func TestDetailsOfAPlainStage(t *testing.T) {
	s, rest, http, _ := newFixture(t)
	rest.apis = []resttypes.RestApi{restAPINamed("r1", "shop")}
	rest.stages = map[string][]resttypes.Stage{"r1": {{StageName: aws.String("live"), MethodSettings: map[string]resttypes.MethodSetting{"*/*": {ThrottlingRateLimit: -1, ThrottlingBurstLimit: -1}}}}}
	http.apis = []httptypes.Api{httpAPINamed("h1", "admin", httptypes.ProtocolTypeHttp)}
	http.stages = map[string][]httptypes.Stage{"h1": httpStagesNamed("new")}
	for id, kind := range map[string]Kind{"r1": REST, "h1": HTTP} {
		stage := map[Kind]string{REST: "live", HTTP: "new"}[kind]
		got, err := s.Details(t.Context(), "dev", kind, id, stage)
		if err != nil || got.Throttling != nil || got.AccessLog != nil || got.Routes == nil || got.DeploymentError != "" {
			t.Errorf("%s: %+v, %v", kind, got, err)
		}
	}
}

func TestAddressOfARESTAPIInChina(t *testing.T) {
	a := newRESTAPI(restAPINamed("r1", "shop"), "cn-north-1")
	if got := a.stageURL("live"); got != "https://r1.execute-api.cn-north-1.amazonaws.com.cn/live" {
		t.Errorf("address = %s", got)
	}
}

func TestDetailsChooseAStage(t *testing.T) {
	s, rest, http, _ := newFixture(t)
	rest.apis = []resttypes.RestApi{restAPINamed("r1", "shop"), restAPINamed("r2", "shop"), restAPINamed("r3", "empty")}
	rest.stages = map[string][]resttypes.Stage{"r1": restStagesNamed("v2", "v1"), "r2": restStagesNamed("v1")}
	http.apis = []httptypes.Api{httpAPINamed("h1", "admin", httptypes.ProtocolTypeHttp)}
	http.stages = map[string][]httptypes.Stage{"h1": httpStagesNamed("$default", "$beta", "a")}
	for _, test := range []struct {
		kind          Kind
		id, ask, want string
		stages        []string
		shared        bool
	}{
		{REST, "r1", "", "v1", []string{"v1", "v2"}, true},
		{REST, "r1", "v2", "v2", []string{"v1", "v2"}, false},
		{HTTP, "h1", "", "$default", []string{"$beta", "$default", "a"}, false},
		{REST, "r3", "", "", []string{}, false},
	} {
		got, err := s.Details(t.Context(), "dev", test.kind, test.id, test.ask)
		if err != nil || got.Stage.Stage != test.want || !slices.Equal(got.Stages, test.stages) || got.Stages == nil || got.Routes == nil || got.Stage.SharedNumbers != test.shared {
			t.Errorf("%s %q = %+v, %v", test.id, test.ask, got, err)
		}
	}
}

func TestFilter(t *testing.T) {
	s, _, _, _ := newFixture(t)
	if got := s.Filter("dev"); got.Kinds == nil || len(got.Kinds) != 0 || got.Search != "" || got.Hours != 3 || got.Requests != RequestsAll {
		t.Errorf("at first: %+v", got)
	}
	if err := s.SaveFilter("dev", Filter{Kinds: []Choice{"unknown", ChoiceHTTP, ChoiceFailed}, Search: "shop", Range: period.Range{Hours: 24}, Requests: RequestsFailed}); err != nil {
		t.Fatal(err)
	}
	if got := s.Filter("dev"); !slices.Equal(got.Kinds, []Choice{ChoiceFailed, ChoiceHTTP}) || got.Search != "shop" || got.Hours != 24 || got.Requests != RequestsFailed {
		t.Errorf("saved: %+v", got)
	}
}
