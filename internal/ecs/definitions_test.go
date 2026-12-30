package ecs

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"
)

func (f *fakeAWS) ListTaskDefinitionFamilies(_ context.Context, in *ecs.ListTaskDefinitionFamiliesInput, _ ...func(*ecs.Options)) (*ecs.ListTaskDefinitionFamiliesOutput, error) {
	if in.Status != types.TaskDefinitionFamilyStatusActive {
		return nil, errors.New("AWS would return families without an active revision too")
	}
	families, next := page(f.families, in.NextToken)
	return &ecs.ListTaskDefinitionFamiliesOutput{Families: families, NextToken: next}, f.called("ListTaskDefinitionFamilies")
}

func TestFamilies(t *testing.T) {
	s, f := newFixture(t)
	f.families = []string{"worker", "Api", "import"}
	if got, err := s.Families(t.Context(), "dev"); err != nil || !slices.Equal(got, []string{"Api", "import", "worker"}) {
		t.Errorf("Families = %v, %v", got, err)
	}
	f.families = nil
	if got, err := s.Families(t.Context(), "dev"); err != nil || got == nil || len(got) != 0 {
		t.Errorf("without any: Families = %v, %v", got, err)
	}
	f.denied["ListTaskDefinitionFamilies"] = errors.New("denied")
	if _, err := s.Families(t.Context(), "dev"); !errors.Is(err, f.denied["ListTaskDefinitionFamilies"]) {
		t.Errorf("error %v", err)
	}
	if _, err := s.Families(t.Context(), "prod"); err == nil {
		t.Error("no error in a stage that is not signed in")
	}
}

func TestDefinition(t *testing.T) {
	s, f := newFixture(t)
	f.definitions["api"] = &types.TaskDefinition{
		TaskDefinitionArn: aws.String(arnPrefix + "task-definition/api:8"), Family: aws.String("api"), Revision: 8,
		RegisteredAt: &start, RegisteredBy: aws.String("arn:aws:sts::111122223333:assumed-role/deploy/run"),
		Cpu: aws.String("512"), Memory: aws.String("1024"), NetworkMode: types.NetworkModeAwsvpc,
		RequiresCompatibilities: []types.Compatibility{types.CompatibilityFargate},
		RuntimePlatform:         &types.RuntimePlatform{CpuArchitecture: types.CPUArchitectureArm64, OperatingSystemFamily: types.OSFamilyLinux},
		TaskRoleArn:             aws.String("arn:task"), ExecutionRoleArn: aws.String("arn:execution"),
		ContainerDefinitions: []types.ContainerDefinition{
			{
				Name: aws.String("app"), Image: aws.String("repo/api:2"), Environment: []types.KeyValuePair{{Name: aws.String("PASSWORD"), Value: aws.String("top secret")}},
				PortMappings:     []types.PortMapping{{ContainerPort: aws.Int32(8080)}, {ContainerPortRange: aws.String("9000-9010"), Protocol: types.TransportProtocolUdp}},
				LogConfiguration: &types.LogConfiguration{LogDriver: types.LogDriverAwslogs, Options: map[string]string{"awslogs-group": "/ecs/api"}},
			},
			{Name: aws.String("proxy"), Image: aws.String("proxy:1"), Essential: aws.Bool(false)},
		},
	}
	want := Definition{
		Name: "api:8", Family: "api", Revision: 8, Registered: &start, RegisteredBy: "arn:aws:sts::111122223333:assumed-role/deploy/run",
		CPU: "512", Memory: "1024", NetworkMode: "awsvpc", LaunchTypes: []string{"FARGATE"}, Platform: "LINUX ARM64", TaskRole: "arn:task", ExecutionRole: "arn:execution",
		Containers: []ContainerSpec{{"app", "repo/api:2", true, []string{"8080/tcp", "9000-9010/udp"}, "/ecs/api"}, {"proxy", "proxy:1", false, []string{}, ""}},
	}
	if got, err := s.Definition(t.Context(), "dev", "api"); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Definition =\n%+v, %v, want\n%+v", got, err, want)
	}
	// There is a new revision.
	f.definitions["api"] = &types.TaskDefinition{Family: aws.String("api"), Revision: 9}
	if got, err := s.Definition(t.Context(), "dev", "api"); err != nil || got.Revision != 9 || got.Containers == nil {
		t.Errorf("after a new revision: Definition = %+v, %v", got, err)
	}
	f.denied["DescribeTaskDefinition"] = errors.New("denied")
	if _, err := s.Definition(t.Context(), "dev", "api"); !errors.Is(err, f.denied["DescribeTaskDefinition"]) {
		t.Errorf("error %v", err)
	}
}

func TestDefinitionJSON(t *testing.T) {
	s, f := newFixture(t)
	f.definitions["job:7"] = &types.TaskDefinition{
		TaskDefinitionArn: aws.String(arnPrefix + "task-definition/job:7"), Family: aws.String("job"), Revision: 7, Status: types.TaskDefinitionStatusActive, RegisteredAt: &start,
		ContainerDefinitions: []types.ContainerDefinition{{
			Name: aws.String("app"), Essential: aws.Bool(false), Environment: []types.KeyValuePair{{Name: aws.String("B"), Value: aws.String("2")}, {Name: aws.String("A"), Value: aws.String("")}},
			LogConfiguration: &types.LogConfiguration{LogDriver: types.LogDriverAwslogs, Options: map[string]string{"awslogs-group": "/ecs/job"}},
		}},
		Volumes: []types.Volume{{Name: aws.String("data"), EfsVolumeConfiguration: &types.EFSVolumeConfiguration{FileSystemId: aws.String("fs-1")}}},
	}
	got, err := s.DefinitionJSON(t.Context(), "dev", "job:7")
	want := `{"taskDefinitionArn":"` + arnPrefix + `task-definition/job:7","family":"job","revision":7,"status":"ACTIVE","registeredAt":"2026-12-24T02:00:00Z",
		"containerDefinitions":[{"name":"app","essential":false,"cpu":0,"environment":[{"name":"B","value":"2"},{"name":"A","value":""}],
			"logConfiguration":{"logDriver":"awslogs","options":{"awslogs-group":"/ecs/job"}}}],
		"volumes":[{"name":"data","efsVolumeConfiguration":{"fileSystemId":"fs-1"}}]}`
	var gotJSON, wantJSON any
	if err != nil || json.Unmarshal([]byte(got), &gotJSON) != nil || json.Unmarshal([]byte(want), &wantJSON) != nil {
		t.Fatalf("DefinitionJSON = %s, %v", got, err)
	}
	if !reflect.DeepEqual(gotJSON, wantJSON) {
		t.Errorf("DefinitionJSON = %s, want %s", got, want)
	}
	if len(s.definitions) != 0 {
		t.Error("the definition with its variables is remembered")
	}
	f.denied["DescribeTaskDefinition"] = errors.New("denied")
	if _, err := s.DefinitionJSON(t.Context(), "dev", "job:7"); !errors.Is(err, f.denied["DescribeTaskDefinition"]) {
		t.Errorf("error %v", err)
	}
}

func TestDefinitionUses(t *testing.T) {
	s, f := newFixture(t)
	service := func(name, definition string) types.Service {
		return types.Service{ServiceArn: aws.String(arnPrefix + "service/main/" + name), ServiceName: &name, TaskDefinition: aws.String(arnPrefix + "task-definition/" + definition)}
	}
	task := func(id, group, definition string) types.Task {
		return types.Task{TaskArn: aws.String(clusterARN + "/" + id), ClusterArn: aws.String(clusterARN), Group: &group, TaskDefinitionArn: aws.String(arnPrefix + "task-definition/" + definition)}
	}
	f.services = []types.Service{service("api", "api:8"), service("idle", "api:7")}
	f.running = []types.Task{task("1", "service:api", "api:8"), task("2", "service:api", "api:7"), task("3", "service:api", "api:8"), task("4", "family:import", "import:3")}
	want := []DefinitionUse{
		{"api:7", clusterARN, arnPrefix + "service/main/api", "api", 1},
		{"api:8", clusterARN, arnPrefix + "service/main/api", "api", 2},
		{"api:7", clusterARN, arnPrefix + "service/main/idle", "idle", 0},
		{"import:3", clusterARN, "", "import", 1},
	}
	uses := func(fresh bool, reads int) {
		t.Helper()
		if got, err := s.DefinitionUses(t.Context(), "dev", fresh); err != nil || !reflect.DeepEqual(got, want) || f.calls["ListClusters"] != reads {
			t.Errorf("DefinitionUses = %+v, %v after %d reads, want %+v after %d", got, err, f.calls["ListClusters"], want, reads)
		}
	}
	uses(false, 1)
	uses(false, 1)
	uses(true, 2)
	s.Forget()
	uses(false, 3)
	s.Forget()
	f.denied["ListTasks"] = errors.New("denied")
	if _, err := s.DefinitionUses(t.Context(), "dev", false); !errors.Is(err, f.denied["ListTasks"]) {
		t.Errorf("error %v", err)
	}
}
