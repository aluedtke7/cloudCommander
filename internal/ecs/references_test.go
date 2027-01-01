package ecs

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"

	"github.com/aluedtke7/cloudCommander/internal/uses"
)

var paths = uses.Names{Key: "paths", Is: func(value string) bool { return strings.HasPrefix(value, "/") }}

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
		"api:8":  {ContainerDefinitions: []types.ContainerDefinition{container, container}},
		"api:7":  {ContainerDefinitions: []types.ContainerDefinition{{Secrets: []types.Secret{secret("POOL", "/orders/old")}}}},
		"idle:1": {ContainerDefinitions: []types.ContainerDefinition{{Secrets: []types.Secret{secret("KEY", "/idle")}}}},
		"export:3": {
			ContainerDefinitions: []types.ContainerDefinition{{
				Secrets:               []types.Secret{secret("KEY", "/export")},
				RepositoryCredentials: &types.RepositoryCredentials{CredentialsParameter: aws.String("registry/login")},
			}},
			Volumes: []types.Volume{{FsxWindowsFileServerVolumeConfiguration: &types.FSxWindowsFileServerVolumeConfiguration{
				AuthorizationConfig: &types.FSxWindowsFileServerAuthorizationConfig{CredentialsParameter: aws.String("volume/login")},
			}}, {}},
		},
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

	got, err := s.References(t.Context(), "dev", paths)
	api, first := arnPrefix+"service/main/api", uses.TaskStart{Created: start, Started: &later}
	both := []uses.TaskStart{first, {Created: later}}
	want := []uses.Reference{
		{Kind: uses.Service, ARN: api, Name: "api", Cluster: clusterARN, Definition: "api:8", Variable: "", Value: "/logs/token", AtStart: true, Tasks: both},
		{Kind: uses.Service, ARN: api, Name: "api", Cluster: clusterARN, Definition: "api:8", Variable: "PARAM", Value: "/orders/flags", AtStart: false, Tasks: both},
		{Kind: uses.Service, ARN: api, Name: "api", Cluster: clusterARN, Definition: "api:7", Variable: "POOL", Value: "/orders/old", AtStart: true, Tasks: []uses.TaskStart{first}},
		{Kind: uses.Service, ARN: api, Name: "api", Cluster: clusterARN, Definition: "api:8", Variable: "POOL", Value: "/orders/pool", AtStart: true, Tasks: both},
		{Kind: uses.Task, Name: "export", Cluster: clusterARN, Definition: "export:3", Value: "registry/login", AtStart: true, Registry: true, Tasks: []uses.TaskStart{first}},
		{Kind: uses.Task, Name: "export", Cluster: clusterARN, Definition: "export:3", Value: "volume/login", AtStart: true, Tasks: []uses.TaskStart{first}},
		{Kind: uses.Task, ARN: "", Name: "export", Cluster: clusterARN, Definition: "export:3", Variable: "KEY", Value: "/export", AtStart: true, Tasks: []uses.TaskStart{first}},
		{Kind: uses.Service, ARN: arnPrefix + "service/main/idle", Name: "idle", Cluster: clusterARN, Definition: "idle:1", Variable: "KEY", Value: "/idle", AtStart: true, Tasks: nil},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("References =\n%+v, %v, want\n%+v", got, err, want)
	}

	// Others look at the variables of a single service. This looks at all of them.
	if len(s.definitions) != 0 {
		t.Errorf("%d task definitions with their variables are remembered", len(s.definitions))
	}
	described := f.calls["DescribeTaskDefinition"]
	if again, err := s.References(t.Context(), "dev", paths); err != nil || !reflect.DeepEqual(again, want) || f.calls["DescribeTaskDefinition"] != described {
		t.Errorf("the second time: %+v, %v, %d descriptions after %d", again, err, f.calls["DescribeTaskDefinition"], described)
	}

	// Other names are looked for again, in what AWS says about the definitions.
	flags := uses.Names{Key: "flags", Is: func(value string) bool { return value == "/orders/flags" }}
	f.definitions["idle:1"].ContainerDefinitions[0].Environment = []types.KeyValuePair{{Name: aws.String("FLAGS"), Value: aws.String("/orders/flags")}}
	if other, err := s.References(t.Context(), "dev", flags); err != nil || len(other) != len(want)+1 {
		t.Errorf("with other names: %+v, %v", other, err)
	}

	// A part of a variable is the name, and the rest may be a password.
	host := uses.Names{Key: "host", Part: func(value string) string { _, host, _ := strings.Cut(value, "@"); return host }}
	f.definitions["idle:1"].ContainerDefinitions[0].Environment = []types.KeyValuePair{{Name: aws.String("URL"), Value: aws.String("postgres://app:hunter2@db.example.com")}}
	parts, err := s.References(t.Context(), "dev", host)
	if err != nil || !slices.ContainsFunc(parts, func(r uses.Reference) bool { return r.Value == "db.example.com" && !r.AtStart }) {
		t.Errorf("with a part: %+v, %v", parts, err)
	}
	for _, settings := range s.settings {
		if slices.ContainsFunc(settings, func(s setting) bool { return strings.Contains(s.value, "hunter2") }) {
			t.Errorf("a password is remembered: %+v", settings)
		}
	}

	for _, call := range []string{"ListClusters", "ListServices", "DescribeServices", "ListTasks", "DescribeTasks", "DescribeTaskDefinition"} {
		f.denied = map[string]error{call: errors.New("denied")}
		clear(s.settings)
		if _, err := s.References(t.Context(), "dev", paths); !errors.Is(err, f.denied[call]) {
			t.Errorf("%s: error %v", call, err)
		}
	}
	if _, err := s.References(t.Context(), "prod", paths); err == nil {
		t.Error("no error in a stage that is not signed in")
	}
}
