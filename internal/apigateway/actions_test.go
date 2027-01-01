package apigateway

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/apigateway"
	resttypes "github.com/aws/aws-sdk-go-v2/service/apigateway/types"
	"github.com/aws/aws-sdk-go-v2/service/apigatewayv2"
	httptypes "github.com/aws/aws-sdk-go-v2/service/apigatewayv2/types"
)

var errRepeats = errors.New("the change may be made twice")

func (f *fakeREST) GetDeployments(_ context.Context, in *apigateway.GetDeploymentsInput, _ ...func(*apigateway.Options)) (*apigateway.GetDeploymentsOutput, error) {
	found, next := page(f.deployments, in.Position)
	return &apigateway.GetDeploymentsOutput{Items: found, Position: next}, f.denied.of("GetDeployments", nil)
}

func (f *fakeREST) UpdateStage(_ context.Context, in *apigateway.UpdateStageInput, options ...func(*apigateway.Options)) (*apigateway.UpdateStageOutput, error) {
	var o apigateway.Options
	for _, set := range options {
		set(&o)
	}
	if o.Retryer == nil || o.Retryer.MaxAttempts() != 1 {
		return nil, errRepeats
	}
	f.updates = append(f.updates, in)
	return &apigateway.UpdateStageOutput{}, f.denied.of("UpdateStage", nil)
}

func (f *fakeHTTP) GetDeployments(_ context.Context, in *apigatewayv2.GetDeploymentsInput, _ ...func(*apigatewayv2.Options)) (*apigatewayv2.GetDeploymentsOutput, error) {
	found, next := page(f.deployments, in.NextToken)
	return &apigatewayv2.GetDeploymentsOutput{Items: found, NextToken: next}, f.denied.of("GetDeployments", nil)
}

func (f *fakeHTTP) UpdateStage(_ context.Context, in *apigatewayv2.UpdateStageInput, options ...func(*apigatewayv2.Options)) (*apigatewayv2.UpdateStageOutput, error) {
	var o apigatewayv2.Options
	for _, set := range options {
		set(&o)
	}
	if o.Retryer == nil || o.Retryer.MaxAttempts() != 1 {
		return nil, errRepeats
	}
	f.updates = append(f.updates, in)
	return &apigatewayv2.UpdateStageOutput{}, f.denied.of("UpdateStage", nil)
}

func TestDeployments(t *testing.T) {
	s, rest, http, _ := newFixture(t)
	day := func(n int) *time.Time { return aws.Time(time.Date(2026, 12, n, 0, 0, 0, 0, time.UTC)) }
	rest.deployments = []resttypes.Deployment{{Id: aws.String("b"), CreatedDate: day(2)}, {Id: aws.String("a"), CreatedDate: day(1), Description: aws.String("first")}, {Id: aws.String("c"), CreatedDate: day(3)}}
	http.deployments = []httptypes.Deployment{
		{DeploymentId: aws.String("a"), CreatedDate: day(1), DeploymentStatus: httptypes.DeploymentStatusDeployed},
		{DeploymentId: aws.String("b"), CreatedDate: day(2), DeploymentStatus: httptypes.DeploymentStatusFailed},
		{DeploymentId: aws.String("c"), CreatedDate: day(3), DeploymentStatus: httptypes.DeploymentStatusPending},
	}
	got, err := s.Deployments(t.Context(), "dev", REST, "r1")
	if want := []Deployment{{"c", "", *day(3)}, {"b", "", *day(2)}, {"a", "first", *day(1)}}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("of a REST API = %v, %v, want %v", got, err, want)
	}
	got, err = s.Deployments(t.Context(), "dev", HTTP, "h1")
	if want := []Deployment{{"a", "", *day(1)}}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("of an HTTP API = %v, %v, want %v", got, err, want)
	}
	rest.denied["GetDeployments"], http.denied["GetDeployments"] = errDenied, errDenied
	for _, kind := range []Kind{REST, HTTP} {
		if _, err := s.Deployments(t.Context(), "dev", kind, "x"); !errors.Is(err, errDenied) {
			t.Errorf("%s without permission: %v", kind, err)
		}
	}
}

func TestRouteChanges(t *testing.T) {
	s, rest, _, _ := newFixture(t)
	type methods = map[string]resttypes.MethodSnapshot
	open, closed := snapshotOf("NONE", false), snapshotOf("AWS_IAM", false)
	rest.summaries = map[string]map[string]methods{
		"new": {"/orders": {"GET": open, "POST": closed}, "/checkout": {"POST": open, "GET": open}, "/keys": {"GET": open}},
		"old": {"/orders": {"GET": open, "POST": open}, "/carts": {"GET": open}, "/keys": {"GET": snapshotOf("NONE", true)}},
	}
	got, err := s.RouteChanges(t.Context(), "dev", "r1", "new", "old")
	want := RouteChanges{true, []RouteName{{"GET", "/carts"}}, []RouteName{{"GET", "/checkout"}, {"POST", "/checkout"}}, []RouteName{{"GET", "/keys"}, {"POST", "/orders"}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("RouteChanges = %+v, %v, want %+v", got, err, want)
	}
	if got, err := s.RouteChanges(t.Context(), "dev", "r1", "new", "unknown"); err != nil || got.Known || got.Removed == nil {
		t.Errorf("without the routes of one: %+v, %v", got, err)
	}
	rest.denied["GetDeployment old"] = errDenied
	if _, err := s.RouteChanges(t.Context(), "dev", "r1", "new", "old"); !errors.Is(err, errDenied) {
		t.Errorf("without permission: %v", err)
	}
}

func TestRedeploy(t *testing.T) {
	s, rest, http, _ := newFixture(t)
	rest.apis = []resttypes.RestApi{restAPINamed("r1", "shop")}
	rest.stages = map[string][]resttypes.Stage{"r1": {{StageName: aws.String("live"), DeploymentId: aws.String("new")}}}
	http.apis = []httptypes.Api{httpAPINamed("h1", "admin", httptypes.ProtocolTypeHttp)}
	http.stages = map[string][]httptypes.Stage{"h1": {{StageName: aws.String("live"), DeploymentId: aws.String("new")}, {StageName: aws.String("auto"), DeploymentId: aws.String("new"), AutoDeploy: aws.Bool(true)}}}
	ofREST, ofHTTP := Redeployment{REST, "r1", "live", "new", "old"}, Redeployment{HTTP, "h1", "live", "new", "old"}
	with := func(r Redeployment, change func(*Redeployment)) Redeployment {
		change(&r)
		return r
	}
	for name, test := range map[string]struct {
		stageID string
		r       Redeployment
		typed   string
		want    error
	}{
		"REST, read-only":         {"locked", ofREST, "shop", errReadOnly},
		"HTTP, read-only":         {"locked", ofHTTP, "admin", errReadOnly},
		"REST, wrong name":        {"dev", ofREST, "live", errNotAllowed},
		"HTTP, wrong name":        {"dev", ofHTTP, "", errNotAllowed},
		"REST, changed by now":    {"dev", with(ofREST, func(r *Redeployment) { r.From = "other" }), "shop", errMoved},
		"HTTP, changed by now":    {"dev", with(ofHTTP, func(r *Redeployment) { r.From = "other" }), "admin", errMoved},
		"REST, no such stage":     {"dev", with(ofREST, func(r *Redeployment) { r.Stage = "x" }), "shop", errMoved},
		"HTTP, no such stage":     {"dev", with(ofHTTP, func(r *Redeployment) { r.Stage = "x" }), "admin", errMoved},
		"REST, no such API":       {"dev", with(ofREST, func(r *Redeployment) { r.API = "x" }), "shop", errGone},
		"HTTP, deploys by itself": {"dev", with(ofHTTP, func(r *Redeployment) { r.Stage = "auto" }), "admin", errAutoDeploy},
	} {
		if err := s.Redeploy(t.Context(), test.stageID, test.r, test.typed); !errors.Is(err, test.want) {
			t.Errorf("%s: %v, want %v", name, err, test.want)
		}
	}
	if len(rest.updates)+len(http.updates) != 0 {
		t.Fatalf("changed something: %v, %v", rest.updates, http.updates)
	}

	if err := s.Redeploy(t.Context(), "dev", ofREST, "shop"); err != nil {
		t.Error(err)
	}
	if err := s.Redeploy(t.Context(), "dev", ofHTTP, "admin"); err != nil {
		t.Error(err)
	}
	if want := []*apigateway.UpdateStageInput{{RestApiId: aws.String("r1"), StageName: aws.String("live"), PatchOperations: []resttypes.PatchOperation{{Op: "replace", Path: aws.String("/deploymentId"), Value: aws.String("old")}}}}; !reflect.DeepEqual(rest.updates, want) {
		t.Errorf("REST: %+v", rest.updates)
	}
	if want := []*apigatewayv2.UpdateStageInput{{ApiId: aws.String("h1"), StageName: aws.String("live"), DeploymentId: aws.String("old")}}; !reflect.DeepEqual(http.updates, want) {
		t.Errorf("HTTP: %+v", http.updates)
	}
	rest.denied["UpdateStage"], http.denied["UpdateStage"] = errDenied, errDenied
	if err := s.Redeploy(t.Context(), "dev", ofREST, "shop"); !errors.Is(err, errDenied) {
		t.Errorf("REST without permission: %v", err)
	}
	if err := s.Redeploy(t.Context(), "dev", ofHTTP, "admin"); !errors.Is(err, errDenied) {
		t.Errorf("HTTP without permission: %v", err)
	}
	if err := s.Redeploy(t.Context(), "prod", ofREST, "shop"); err == nil {
		t.Error("no error in a stage that is not signed in")
	}
}
