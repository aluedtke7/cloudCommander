package apigateway

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/apigateway"
	resttypes "github.com/aws/aws-sdk-go-v2/service/apigateway/types"
	"github.com/aws/aws-sdk-go-v2/service/apigatewayv2"
	httptypes "github.com/aws/aws-sdk-go-v2/service/apigatewayv2/types"
)

var (
	errAutoDeploy = errors.New("API Gateway: the stage takes every change to the API by itself, so its deployment cannot be chosen")
	errMoved      = errors.New("API Gateway: somebody has changed the deployment of the stage in the meantime")
)

// Deployments lists what a stage of an API can offer, newest first.
func (s *Service) Deployments(ctx context.Context, stageID string, kind Kind, id string) ([]Deployment, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	var found []Deployment
	if kind == REST {
		found, err = restDeployments(ctx, c.rest, id)
	} else {
		found, err = httpDeployments(ctx, c.http, id)
	}
	slices.SortStableFunc(found, func(a, b Deployment) int { return b.Created.Compare(a.Created) })
	return found, err
}

func restDeployments(ctx context.Context, client restAPI, id string) ([]Deployment, error) {
	return every(func(position *string) ([]Deployment, *string, error) {
		out, err := client.GetDeployments(ctx, &apigateway.GetDeploymentsInput{RestApiId: &id, Limit: aws.Int32(restPage), Position: position})
		if err != nil {
			return nil, nil, err
		}
		page := make([]Deployment, len(out.Items))
		for i, d := range out.Items {
			page[i] = Deployment{ID: aws.ToString(d.Id), Description: aws.ToString(d.Description), Created: aws.ToTime(d.CreatedDate)}
		}
		return page, out.Position, nil
	})
}

// httpDeployments leaves out those that are not complete.
func httpDeployments(ctx context.Context, client httpAPI, id string) ([]Deployment, error) {
	return every(func(token *string) ([]Deployment, *string, error) {
		out, err := client.GetDeployments(ctx, &apigatewayv2.GetDeploymentsInput{ApiId: &id, NextToken: token})
		if err != nil {
			return nil, nil, err
		}
		var page []Deployment
		for _, d := range out.Items {
			if d.DeploymentStatus != httptypes.DeploymentStatusFailed && d.DeploymentStatus != httptypes.DeploymentStatusPending {
				page = append(page, Deployment{ID: aws.ToString(d.DeploymentId), Description: aws.ToString(d.Description), Created: aws.ToTime(d.CreatedDate)})
			}
		}
		return page, out.NextToken, nil
	})
}

// RouteChanges are how the routes of two deployments differ.
type RouteChanges struct {
	// Known is false if AWS does not tell the routes of both.
	Known   bool        `json:"known"`
	Added   []RouteName `json:"added"`
	Removed []RouteName `json:"removed"`
	// Changed ask for another authorization or API key. AWS does not tell whether
	// their targets differ.
	Changed []RouteName `json:"changed"`
}

// RouteChanges compares two deployments of a REST API. AWS does not tell the
// routes of those of other APIs.
func (s *Service) RouteChanges(ctx context.Context, stageID, id, from, to string) (RouteChanges, error) {
	c, err := s.client(stageID)
	if err != nil {
		return RouteChanges{}, err
	}
	before, err := deployedRoutes(ctx, c.rest, id, from)
	if err != nil {
		return RouteChanges{}, err
	}
	after, err := deployedRoutes(ctx, c.rest, id, to)
	if err != nil {
		return RouteChanges{}, err
	}
	changes := RouteChanges{Known: before != nil && after != nil, Added: []RouteName{}, Removed: []RouteName{}, Changed: []RouteName{}}
	if !changes.Known {
		return changes, nil
	}
	for route, method := range after {
		if old, ok := before[route]; !ok {
			changes.Added = append(changes.Added, route)
		} else if old.ApiKeyRequired != method.ApiKeyRequired || aws.ToString(old.AuthorizationType) != aws.ToString(method.AuthorizationType) {
			changes.Changed = append(changes.Changed, route)
		}
	}
	for route := range before {
		if _, ok := after[route]; !ok {
			changes.Removed = append(changes.Removed, route)
		}
	}
	for _, routes := range [][]RouteName{changes.Added, changes.Removed, changes.Changed} {
		slices.SortFunc(routes, func(a, b RouteName) int {
			return cmp.Or(strings.Compare(a.Path, b.Path), strings.Compare(a.Method, b.Method))
		})
	}
	return changes, nil
}

// deployedRoutes returns nil if AWS does not tell.
func deployedRoutes(ctx context.Context, client restAPI, id, deployment string) (map[RouteName]resttypes.MethodSnapshot, error) {
	out, err := client.GetDeployment(ctx, &apigateway.GetDeploymentInput{RestApiId: &id, DeploymentId: &deployment, Embed: []string{"apisummary"}})
	if err != nil || out.ApiSummary == nil {
		return nil, err
	}
	routes := map[RouteName]resttypes.MethodSnapshot{}
	for path, methods := range out.ApiSummary {
		for method, m := range methods {
			routes[RouteName{Method: method, Path: path}] = m
		}
	}
	return routes, nil
}

// Redeployment says which deployment a stage gets in place of which.
type Redeployment struct {
	Kind  Kind   `json:"kind"`
	API   string `json:"api"` // its ID
	Stage string `json:"stage"`
	// From is the deployment the user has seen. If the stage has another one by now,
	// nothing changes.
	From string `json:"from"`
	To   string `json:"to"`
}

// Redeploy lets a stage offer another deployment. As with all changes, typed is
// what the user has typed to confirm it: the name of the API.
func (s *Service) Redeploy(ctx context.Context, stageID string, r Redeployment, typed string) error {
	c, err := s.client(stageID)
	if err != nil {
		return err
	}
	if r.Kind == REST {
		return s.redeployREST(ctx, stageID, c, r, typed)
	}
	return s.redeployHTTP(ctx, stageID, c, r, typed)
}

func (s *Service) redeployREST(ctx context.Context, stageID string, c clients, r Redeployment, typed string) error {
	all, err := restAPIs(ctx, c)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(all, func(a api) bool { return a.ID == r.API })
	if i < 0 {
		return errGone
	}
	if err := s.allow(stageID, all[i].Name, typed); err != nil {
		return err
	}
	stages, err := restStages(ctx, c.rest, r.API)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(stages, func(s resttypes.Stage) bool {
		return aws.ToString(s.StageName) == r.Stage && aws.ToString(s.DeploymentId) == r.From
	}) {
		return errMoved
	}
	_, err = c.rest.UpdateStage(ctx, &apigateway.UpdateStageInput{RestApiId: &r.API, StageName: &r.Stage, PatchOperations: []resttypes.PatchOperation{
		{Op: resttypes.OpReplace, Path: aws.String("/deploymentId"), Value: &r.To},
	}}, func(o *apigateway.Options) { o.Retryer = once })
	return err
}

func (s *Service) redeployHTTP(ctx context.Context, stageID string, c clients, r Redeployment, typed string) error {
	about, err := c.http.GetApi(ctx, &apigatewayv2.GetApiInput{ApiId: &r.API})
	if err != nil {
		return err
	}
	if err := s.allow(stageID, aws.ToString(about.Name), typed); err != nil {
		return err
	}
	stages, err := httpStages(ctx, c.http, r.API)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(stages, func(s httptypes.Stage) bool { return aws.ToString(s.StageName) == r.Stage })
	switch {
	case i < 0 || aws.ToString(stages[i].DeploymentId) != r.From:
		return errMoved
	case aws.ToBool(stages[i].AutoDeploy):
		return errAutoDeploy
	}
	_, err = c.http.UpdateStage(ctx, &apigatewayv2.UpdateStageInput{ApiId: &r.API, StageName: &r.Stage, DeploymentId: &r.To}, func(o *apigatewayv2.Options) { o.Retryer = once })
	return err
}

// once stops the SDK from repeating a request whose answer got lost. Somebody may
// have chosen another deployment by then.
var once = aws.NopRetryer{}
