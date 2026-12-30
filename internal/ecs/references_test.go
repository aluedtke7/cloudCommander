package ecs

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"
)

func TestReferences(t *testing.T) {
	s, f := newFixture(t)
	secret := func(name, from string) types.Secret {
		return types.Secret{Name: &name, ValueFrom: &from}
	}
	container := types.ContainerDefinition{
		Secrets: []types.Secret{secret("POOL", "/orders/pool")},
		Environment: []types.KeyValuePair{
			{Name: aws.String("PARAM"), Value: aws.String("/orders/flags")}, {Name: aws.String("PASSWORD"), Value: aws.String("top secret")},
		},
		LogConfiguration: &types.LogConfiguration{SecretOptions: []types.Secret{secret("token", "/logs/token")}},
	}
	f.definitions = map[string]*types.TaskDefinition{
		"api:8":    {ContainerDefinitions: []types.ContainerDefinition{container, container}},
		"api:7":    {ContainerDefinitions: []types.ContainerDefinition{{Secrets: []types.Secret{secret("POOL", "/orders/old")}}}},
		"idle:1":   {ContainerDefinitions: []types.ContainerDefinition{{Secrets: []types.Secret{secret("KEY", "/idle")}}}},
		"export:3": {ContainerDefinitions: []types.ContainerDefinition{{Secrets: []types.Secret{secret("KEY", "/export")}}}},
	}
	service := func(name, definition string) types.Service {
		return types.Service{ServiceArn: aws.String(arnPrefix + "service/main/" + name), ServiceName: &name, TaskDefinition: aws.String(arnPrefix + "task-definition/" + definition)}
	}
	f.services = []types.Service{service("api", "api:8"), service("idle", "idle:1")}
	task := func(id, group, definition string, created time.Time, started *time.Time) types.Task {
		return types.Task{
			TaskArn: aws.String(clusterARN + "/" + id), ClusterArn: aws.String(clusterARN), Group: &group,
			TaskDefinitionArn: aws.String(arnPrefix + "task-definition/" + definition), CreatedAt: &created, StartedAt: started,
		}
	}
	later := start.Add(time.Minute)
	f.running = []types.Task{
		task("1", "service:api", "api:8", start, &later), task("2", "service:api", "api:8", later, nil),
		task("3", "service:api", "api:7", start, &later), task("4", "family:export", "export:3", start, &later),
	}
	f.stopped = []types.Task{task("5", "service:api", "gone:1", start, &later)}

	got, err := s.References(t.Context(), "dev", func(value string) bool { return strings.HasPrefix(value, "/") })
	api, first := arnPrefix+"service/main/api", TaskStart{start, &later}
	both := []TaskStart{first, {later, nil}}
	want := []Reference{
		{clusterARN, api, "api", "api:8", "", "/logs/token", true, both},
		{clusterARN, api, "api", "api:8", "PARAM", "/orders/flags", false, both},
		{clusterARN, api, "api", "api:7", "POOL", "/orders/old", true, []TaskStart{first}},
		{clusterARN, api, "api", "api:8", "POOL", "/orders/pool", true, both},
		{clusterARN, "", "export", "export:3", "KEY", "/export", true, []TaskStart{first}},
		{clusterARN, arnPrefix + "service/main/idle", "idle", "idle:1", "KEY", "/idle", true, nil},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("References =\n%+v, %v, want\n%+v", got, err, want)
	}

	// Others look at the variables of a single service. This looks at all of them.
	if len(s.definitions) != 0 {
		t.Errorf("%d task definitions with their variables are remembered", len(s.definitions))
	}
	described := f.calls["DescribeTaskDefinition"]
	if again, err := s.References(t.Context(), "dev", nil); err != nil || !reflect.DeepEqual(again, want) || f.calls["DescribeTaskDefinition"] != described {
		t.Errorf("the second time: %+v, %v, %d descriptions after %d", again, err, f.calls["DescribeTaskDefinition"], described)
	}

	for _, call := range []string{"ListClusters", "ListServices", "DescribeServices", "ListTasks", "DescribeTasks", "DescribeTaskDefinition"} {
		f.denied = map[string]error{call: errors.New("denied")}
		clear(s.settings)
		if _, err := s.References(t.Context(), "dev", func(string) bool { return false }); !errors.Is(err, f.denied[call]) {
			t.Errorf("%s: error %v", call, err)
		}
	}
	if _, err := s.References(t.Context(), "prod", nil); err == nil {
		t.Error("no error in a stage that is not signed in")
	}
}
