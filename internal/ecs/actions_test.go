package ecs

import (
	"errors"
	"slices"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"
)

func TestRedeploy(t *testing.T) {
	const arn = arnPrefix + "service/main/api"
	s, f := newFixture(t)
	if err := s.Redeploy(t.Context(), "dev", clusterARN, arn, "", "ap"); err == nil || len(f.updated) != 0 {
		t.Fatalf("%d updates without a confirmation, error %v", len(f.updated), err)
	}
	if err := s.Redeploy(t.Context(), "dev", clusterARN, arn, "", "api"); err != nil {
		t.Fatal(err)
	}
	if len(f.updated) != 1 {
		t.Fatalf("%d updates, want 1", len(f.updated))
	}
	in := f.updated[0]
	if !in.ForceNewDeployment || aws.ToString(in.Cluster) != clusterARN || aws.ToString(in.Service) != arn {
		t.Errorf("UpdateService(%+v)", in)
	}
	if in.TaskDefinition != nil || in.DesiredCount != nil {
		t.Error("the revision and the number of tasks must stay as they are")
	}
	f.denied["UpdateService"] = errors.New("denied")
	if err := s.Redeploy(t.Context(), "dev", clusterARN, arn, "", "api"); err == nil {
		t.Error("an error of AWS is lost")
	}
}

func TestRedeployAnotherRevision(t *testing.T) {
	const arn = arnPrefix + "service/main/api"
	s, f := newFixture(t)
	if err := s.Redeploy(t.Context(), "dev", clusterARN, arn, "api:7", "api"); err != nil {
		t.Fatal(err)
	}
	if got := aws.ToString(f.updated[0].TaskDefinition); got != "api:7" {
		t.Errorf("TaskDefinition = %q, want api:7", got)
	}
	if err := s.Redeploy(t.Context(), "dev", clusterARN, arn, "api", "api"); err == nil || len(f.updated) != 1 {
		t.Errorf("%d updates, a family alone must not deploy its latest revision", len(f.updated))
	}
}

func TestScale(t *testing.T) {
	const arn = arnPrefix + "service/main/api"
	s, f := newFixture(t)
	if s.Scale(t.Context(), "dev", clusterARN, arn, 2, "") == nil || s.Scale(t.Context(), "dev", clusterARN, arn, -1, "api") == nil {
		t.Error("scaled without a confirmation, or to a negative number")
	}
	if err := s.Scale(t.Context(), "dev", clusterARN, arn, 0, "api"); err != nil {
		t.Fatal(err)
	}
	if len(f.updated) != 1 {
		t.Fatalf("%d updates, want 1", len(f.updated))
	}
	if in := f.updated[0]; in.DesiredCount == nil || *in.DesiredCount != 0 || in.ForceNewDeployment || in.TaskDefinition != nil {
		t.Errorf("UpdateService(%+v)", in)
	}
}

func TestStopTask(t *testing.T) {
	s, f := newFixture(t)
	f.running = []types.Task{
		task("0123456789abcdef", 0, func(t *types.Task) { t.Group = aws.String("service:api") }),
		task("fedcba9876543210", 0, nil),
	}
	for _, tt := range []struct {
		id, typed string
		stops     bool
	}{
		{"0123456789abcdef", "api", true},
		{"0123456789abcdef", "01234567", false},
		{"fedcba9876543210", "fedcba98", true},
		{"fedcba9876543210", "", false},
		{"gone", "gone", false},
	} {
		f.ended = nil
		arn := arnPrefix + "task/main/" + tt.id
		err := s.StopTask(t.Context(), "dev", clusterARN, arn, tt.typed)
		if (err == nil) != tt.stops || slices.Contains(f.ended, arn) != tt.stops {
			t.Errorf("%s with %q: stopped %v, error %v", tt.id, tt.typed, f.ended, err)
		}
	}
}
