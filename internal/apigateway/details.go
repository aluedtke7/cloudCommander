package apigateway

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/apigateway"
	resttypes "github.com/aws/aws-sdk-go-v2/service/apigateway/types"
	"github.com/aws/aws-sdk-go-v2/service/apigatewayv2"
	httptypes "github.com/aws/aws-sdk-go-v2/service/apigatewayv2/types"
)

// Details is a stage of an API with how it is set up.
type Details struct {
	// Stage has no name if the API has no stages. Then the rest is missing, too.
	Stage Stage `json:"stage"`
	// Stages are the names of all stages of the API.
	Stages      []string  `json:"stages"`
	Description string    `json:"description"`
	Created     time.Time `json:"created"`
	// Deployment is what the stage offers, or nil if that is not known.
	Deployment *Deployment `json:"deployment"`
	// AutoDeploy is true if every change to the API goes live by itself.
	AutoDeploy bool `json:"autoDeploy"`
	// Canary is the share of the calls that another deployment answers, in percent.
	Canary float64 `json:"canary"`
	// Throttling is nil if only the limit of the account holds.
	Throttling *Throttling `json:"throttling"`
	// AccessLog is nil if it is turned off.
	AccessLog *AccessLog `json:"accessLog"`
	Routes    []Route    `json:"routes"`
	// The errors say why parts are missing. Each needs a permission of its own.
	DeploymentError string `json:"deploymentError"`
	AddressesError  string `json:"addressesError"`
	RoutesError     string `json:"routesError"`
}

// Deployment is a state of an API that was put into effect.
type Deployment struct {
	ID          string    `json:"id"`
	Description string    `json:"description"`
	Created     time.Time `json:"created"`
}

// Throttling is how many calls a stage takes before it refuses them.
type Throttling struct {
	Rate  float64 `json:"rate"` // per second
	Burst int     `json:"burst"`
}

// AccessLog is where a stage writes down its calls.
type AccessLog struct {
	ARN string `json:"arn"`
	// Group is the name of the log group, or empty for a stream of Firehose.
	Group  string `json:"group"`
	Format string `json:"format"`
	// Readable is true if the app can read the entries.
	Readable bool `json:"readable"`
	// HasTargetID is true if the entries tell which invocation of a function has
	// answered.
	HasTargetID bool `json:"hasTargetId"`
	// HasLatency is true if the entries tell how long a call took.
	HasLatency bool `json:"hasLatency"`
}

// Route is a way to call an API.
type Route struct {
	// Method is empty for routes such as $default and those of a WebSocket API.
	Method string `json:"method"`
	Path   string `json:"path"`
	// Target is nil if it is not known.
	Target *Target `json:"target"`
	// Authorization is NONE, AWS_IAM, CUSTOM, JWT or COGNITO_USER_POOLS.
	Authorization string `json:"authorization"`
	// Authorizer is the name of who checks the callers, if anybody does.
	Authorizer string `json:"authorizer"`
	APIKey     bool   `json:"apiKey"`
	// Metrics is true if CloudWatch has numbers for the route. The app does not know
	// how it calls routes without a method.
	Metrics bool `json:"metrics"`
}

// addressAge is how old the domains in the details may be. Reading them takes a
// call for each.
const addressAge = 5 * time.Minute

var errGone = errors.New("API Gateway: the API does not exist any more")

// pick returns the index of a stage, or of the most likely one if none is asked
// for. It returns -1 if there are no stages at all.
func pick(names []string, wanted string) (int, error) {
	if wanted != "" {
		if i := slices.Index(names, wanted); i >= 0 {
			return i, nil
		}
		return 0, fmt.Errorf("API Gateway: the API has no stage %q any more", wanted)
	}
	if i := slices.Index(names, defaultStage); i >= 0 || len(names) == 0 {
		return i, nil
	}
	return slices.Index(names, slices.Min(names)), nil
}

// Details returns a stage of an API with its routes. Without the name of a stage,
// it chooses one.
func (s *Service) Details(ctx context.Context, stageID string, kind Kind, id, stage string) (Details, error) {
	c, err := s.client(stageID)
	if err != nil {
		return Details{}, err
	}
	var d Details
	var a api
	if kind == REST {
		d, a, err = restDetails(ctx, c, id, stage)
	} else {
		d, a, err = httpDetails(ctx, c, id, stage)
	}
	if err != nil {
		return Details{}, err
	}
	domains, err := s.addressesOf(ctx, stageID, c, time.Now().Add(-addressAge))
	if err != nil {
		d.AddressesError = err.Error()
	}
	shared := d.Stage.SharedNumbers
	d.Stage = newStage(a, d.Stage.Stage, domains)
	d.Stage.SharedNumbers = shared
	slices.Sort(d.Stages)
	slices.SortFunc(d.Routes, func(a, b Route) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), strings.Compare(a.Method, b.Method))
	})
	return d, ctx.Err()
}

func message(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func newAccessLog(arn, format *string) *AccessLog {
	if aws.ToString(arn) == "" {
		return nil
	}
	log := &AccessLog{ARN: *arn, Format: aws.ToString(format)}
	if _, group, ok := strings.Cut(log.ARN, ":log-group:"); ok {
		log.Group = strings.TrimSuffix(group, ":*")
	}
	fields := parseFormat(log.Format)
	log.Readable, log.HasTargetID = log.Group != "" && fields.isReadable(), fields.has(targetIDs...)
	log.HasLatency = fields.has("responseLatency") || fields.has(targetLatencies...)
	return log
}

func restDetails(ctx context.Context, c clients, id, stage string) (Details, api, error) {
	all, err := restAPIs(ctx, c)
	if err != nil {
		return Details{}, api{}, err
	}
	i := slices.IndexFunc(all, func(a api) bool { return a.ID == id })
	if i < 0 {
		return Details{}, api{}, errGone
	}
	stages, err := restStages(ctx, c.rest, id)
	if err != nil {
		return Details{}, api{}, err
	}
	names := make([]string, len(stages))
	for k, s := range stages {
		names[k] = aws.ToString(s.StageName)
	}
	chosen, err := pick(names, stage)
	if err != nil {
		return Details{}, api{}, err
	}
	d := Details{Stages: names, Routes: []Route{}}
	if chosen < 0 {
		return d, all[i], nil
	}
	s := stages[chosen]
	d.Stage.Stage = names[chosen]
	d.Stage.SharedNumbers = sharesNumbers(ctx, c.rest, all, all[i].API, names[chosen])
	d.Description, d.Created = aws.ToString(s.Description), aws.ToTime(s.CreatedDate)
	if log := s.AccessLogSettings; log != nil {
		d.AccessLog = newAccessLog(log.DestinationArn, log.Format)
	}
	if s.CanarySettings != nil {
		d.Canary = s.CanarySettings.PercentTraffic
	}
	// A negative rate means no limit.
	if all, ok := s.MethodSettings["*/*"]; ok && all.ThrottlingRateLimit >= 0 {
		d.Throttling = &Throttling{Rate: all.ThrottlingRateLimit, Burst: int(all.ThrottlingBurstLimit)}
	}
	var deployed map[string]map[string]resttypes.MethodSnapshot
	out, err := c.rest.GetDeployment(ctx, &apigateway.GetDeploymentInput{RestApiId: &id, DeploymentId: s.DeploymentId, Embed: []string{"apisummary"}})
	if err != nil {
		d.DeploymentError = err.Error()
	} else {
		deployed = out.ApiSummary
		d.Deployment = &Deployment{ID: aws.ToString(out.Id), Description: aws.ToString(out.Description), Created: aws.ToTime(out.CreatedDate)}
	}
	d.Routes, err = restRoutes(ctx, c.rest, id, deployed, s.MethodSettings, s.Variables)
	d.RoutesError = message(err)
	return d, all[i], nil
}

// sharesNumbers reports whether CloudWatch does not tell a stage from one of
// another REST API. It says no if the stages of the other cannot be read.
func sharesNumbers(ctx context.Context, client restAPI, all []api, a API, stage string) bool {
	return slices.ContainsFunc(all, func(other api) bool {
		if other.ID == a.ID || metricName(other.API) != metricName(a) {
			return false
		}
		stages, err := restStages(ctx, client, other.ID)
		return err == nil && slices.ContainsFunc(stages, func(s resttypes.Stage) bool { return aws.ToString(s.StageName) == stage })
	})
}

// restRoutes returns the routes of a deployment. AWS does not tell their targets,
// so they are those the API has now. Without a deployment, so are the routes.
func restRoutes(ctx context.Context, client restAPI, id string, deployed map[string]map[string]resttypes.MethodSnapshot, settings map[string]resttypes.MethodSetting, variables map[string]string) ([]Route, error) {
	resources, err := every(func(position *string) ([]resttypes.Resource, *string, error) {
		out, err := client.GetResources(ctx, &apigateway.GetResourcesInput{RestApiId: &id, Embed: []string{"methods"}, Limit: aws.Int32(restPage), Position: position})
		if err != nil {
			return nil, nil, err
		}
		return out.Items, out.Position, nil
	})
	authorizers, authorizersErr := every(func(position *string) ([]resttypes.Authorizer, *string, error) {
		out, err := client.GetAuthorizers(ctx, &apigateway.GetAuthorizersInput{RestApiId: &id, Limit: aws.Int32(restPage), Position: position})
		if err != nil {
			return nil, nil, err
		}
		return out.Items, out.Position, nil
	})
	names := map[string]string{}
	for _, a := range authorizers {
		names[aws.ToString(a.Id)] = aws.ToString(a.Name)
	}
	current := map[string]map[string]resttypes.Method{}
	for _, r := range resources {
		current[aws.ToString(r.Path)] = r.ResourceMethods
	}
	if deployed == nil {
		deployed = snapshot(current)
	}
	measured := measuredMethods(settings)
	routes := []Route{}
	for path, methods := range deployed {
		for method, m := range methods {
			r := Route{Method: method, Path: path, Authorization: aws.ToString(m.AuthorizationType), APIKey: m.ApiKeyRequired, Metrics: measured(path, method)}
			if now, ok := current[path][method]; ok {
				r.Authorizer = names[aws.ToString(now.AuthorizerId)]
				if now.MethodIntegration != nil {
					t := newTarget(restIntegration(*now.MethodIntegration), variables)
					r.Target = &t
				}
			}
			routes = append(routes, r)
		}
	}
	return routes, errors.Join(err, authorizersErr)
}

// snapshot returns the methods as if they were deployed.
func snapshot(current map[string]map[string]resttypes.Method) map[string]map[string]resttypes.MethodSnapshot {
	all := map[string]map[string]resttypes.MethodSnapshot{}
	for path, methods := range current {
		all[path] = map[string]resttypes.MethodSnapshot{}
		for method, m := range methods {
			all[path][method] = resttypes.MethodSnapshot{ApiKeyRequired: aws.ToBool(m.ApiKeyRequired), AuthorizationType: m.AuthorizationType}
		}
	}
	return all
}

// measuredMethods tells which methods have numbers of their own. Settings are for
// all methods, or for one such as orders/{id}/GET, whose slashes may be ~1.
func measuredMethods(settings map[string]resttypes.MethodSetting) func(path, method string) bool {
	plain := func(key string) string { return strings.TrimLeft(strings.ReplaceAll(key, "~1", "/"), "/") }
	single := map[string]bool{}
	for key, s := range settings {
		single[plain(key)] = s.MetricsEnabled
	}
	return func(path, method string) bool {
		if enabled, ok := single[plain(path+"/"+method)]; ok {
			return enabled
		}
		return single["*/*"]
	}
}

func restIntegration(i resttypes.Integration) integration {
	return integration{
		kind: string(i.Type), uri: aws.ToString(i.Uri), private: i.ConnectionType == resttypes.ConnectionTypeVpcLink, balancer: aws.ToString(i.IntegrationTarget),
		texts: sortedValues(i.RequestParameters, i.RequestTemplates),
	}
}

func httpDetails(ctx context.Context, c clients, id, stage string) (Details, api, error) {
	about, err := c.http.GetApi(ctx, &apigatewayv2.GetApiInput{ApiId: &id})
	if err != nil {
		return Details{}, api{}, err
	}
	a := newHTTPAPI(about.ApiId, about.Name, Kind(about.ProtocolType), about.DisableExecuteApiEndpoint, about.ApiEndpoint)
	stages, err := httpStages(ctx, c.http, id)
	if err != nil {
		return Details{}, api{}, err
	}
	names := make([]string, len(stages))
	for k, s := range stages {
		names[k] = aws.ToString(s.StageName)
	}
	chosen, err := pick(names, stage)
	if err != nil {
		return Details{}, api{}, err
	}
	d := Details{Stages: names, Routes: []Route{}}
	if chosen < 0 {
		return d, a, nil
	}
	s := stages[chosen]
	d.Stage.Stage, d.AutoDeploy = names[chosen], aws.ToBool(s.AutoDeploy)
	d.Description, d.Created = aws.ToString(s.Description), aws.ToTime(s.CreatedDate)
	if log := s.AccessLogSettings; log != nil {
		d.AccessLog = newAccessLog(log.DestinationArn, log.Format)
	}
	if all := s.DefaultRouteSettings; all != nil && all.ThrottlingRateLimit != nil {
		d.Throttling = &Throttling{Rate: *all.ThrottlingRateLimit, Burst: int(aws.ToInt32(all.ThrottlingBurstLimit))}
	}
	// A stage that was just created has none.
	if s.DeploymentId != nil {
		out, err := c.http.GetDeployment(ctx, &apigatewayv2.GetDeploymentInput{ApiId: &id, DeploymentId: s.DeploymentId})
		if err != nil {
			d.DeploymentError = err.Error()
		} else {
			d.Deployment = &Deployment{ID: aws.ToString(out.DeploymentId), Description: aws.ToString(out.Description), Created: aws.ToTime(out.CreatedDate)}
		}
	}
	d.Routes, err = httpRoutes(ctx, c.http, id, s)
	d.RoutesError = message(err)
	return d, a, nil
}

// httpRoutes returns the routes an API has now. Without AutoDeploy, they may
// differ from those of the deployment, which AWS does not tell.
func httpRoutes(ctx context.Context, client httpAPI, id string, stage httptypes.Stage) ([]Route, error) {
	all, err := every(func(token *string) ([]httptypes.Route, *string, error) {
		out, err := client.GetRoutes(ctx, &apigatewayv2.GetRoutesInput{ApiId: &id, NextToken: token})
		if err != nil {
			return nil, nil, err
		}
		return out.Items, out.NextToken, nil
	})
	if err != nil {
		return []Route{}, err
	}
	integrations, err := every(func(token *string) ([]httptypes.Integration, *string, error) {
		out, err := client.GetIntegrations(ctx, &apigatewayv2.GetIntegrationsInput{ApiId: &id, NextToken: token})
		if err != nil {
			return nil, nil, err
		}
		return out.Items, out.NextToken, nil
	})
	authorizers, authorizersErr := every(func(token *string) ([]httptypes.Authorizer, *string, error) {
		out, err := client.GetAuthorizers(ctx, &apigatewayv2.GetAuthorizersInput{ApiId: &id, NextToken: token})
		if err != nil {
			return nil, nil, err
		}
		return out.Items, out.NextToken, nil
	})
	targets, names := map[string]Target{}, map[string]string{}
	for _, i := range integrations {
		targets["integrations/"+aws.ToString(i.IntegrationId)] = newTarget(httpIntegration(i), stage.StageVariables)
	}
	for _, a := range authorizers {
		names[aws.ToString(a.AuthorizerId)] = aws.ToString(a.Name)
	}
	routes := make([]Route, len(all))
	for i, r := range all {
		key := aws.ToString(r.RouteKey)
		method, path, ok := strings.Cut(key, " ")
		if !ok {
			method, path = "", key
		}
		routes[i] = Route{
			Method: method, Path: path, Authorization: string(r.AuthorizationType), Authorizer: names[aws.ToString(r.AuthorizerId)],
			APIKey: aws.ToBool(r.ApiKeyRequired), Metrics: ok && hasMetrics(stage, key),
		}
		if t, ok := targets[aws.ToString(r.Target)]; ok {
			routes[i].Target = &t
		}
	}
	return routes, errors.Join(err, authorizersErr)
}

func hasMetrics(stage httptypes.Stage, route string) bool {
	if own, ok := stage.RouteSettings[route]; ok && own.DetailedMetricsEnabled != nil {
		return *own.DetailedMetricsEnabled
	}
	return stage.DefaultRouteSettings != nil && aws.ToBool(stage.DefaultRouteSettings.DetailedMetricsEnabled)
}

func httpIntegration(i httptypes.Integration) integration {
	return integration{
		kind: string(i.IntegrationType), uri: aws.ToString(i.IntegrationUri), subtype: aws.ToString(i.IntegrationSubtype),
		private: i.ConnectionType == httptypes.ConnectionTypeVpcLink, texts: sortedValues(i.RequestParameters, i.RequestTemplates),
	}
}
