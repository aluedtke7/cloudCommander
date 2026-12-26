package ecs

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"
)

func TestRevisions(t *testing.T) {
	s, _ := newFixture(t)
	if got, err := s.Revisions(t.Context(), "dev", "job"); err != nil || !slices.Equal(got, []string{"job:8", "job:7"}) {
		t.Errorf("revisions = %q, %v", got, err)
	}
	if _, err := s.Revisions(t.Context(), "prod", "job"); err == nil {
		t.Error("answered for a stage that is not signed in")
	}
}

func TestRevision(t *testing.T) {
	s, f := newFixture(t)
	pair := func(name, value string) types.KeyValuePair { return types.KeyValuePair{Name: &name, Value: &value} }
	f.definitions["job:7"] = &types.TaskDefinition{
		TaskDefinitionArn: aws.String(arnPrefix + "task-definition/job:7"), Revision: 7, Status: types.TaskDefinitionStatusActive,
		RegisteredAt: &start, RegisteredBy: aws.String("arn:aws:sts::111122223333:assumed-role/deploy/anna"),
		Family: aws.String("job"), Cpu: aws.String("512"), RequiresCompatibilities: []types.Compatibility{types.CompatibilityFargate},
		ContainerDefinitions: []types.ContainerDefinition{
			{
				Name: aws.String("app"), Image: aws.String("app:1"), Essential: aws.Bool(false),
				Environment:  []types.KeyValuePair{pair("B", "2"), pair("A", ""), pair("name", "x")},
				Secrets:      []types.Secret{{Name: aws.String("KEY"), ValueFrom: aws.String("arn:secret")}},
				DockerLabels: map[string]string{"Team": "Orders"},
				Ulimits:      []types.Ulimit{{Name: types.UlimitNameCore, SoftLimit: 0, HardLimit: 1}},
			},
			{Name: aws.String("twice"), Environment: []types.KeyValuePair{pair("A", "1"), pair("A", "2")}},
		},
	}
	got, err := s.Revision(t.Context(), "dev", "job:7")
	if err != nil || got.RegisteredBy != "anna" || !got.Registered.Equal(start) {
		t.Fatalf("revision = %+v, %v", got, err)
	}
	want := `{"family":"job","cpu":"512","requiresCompatibilities":["FARGATE"],"containerDefinitions":{
		"app":{"image":"app:1","essential":false,"cpu":0,"environment":{"B":"2","A":"","name":"x"},"secrets":{"KEY":"arn:secret"},
			"dockerLabels":{"Team":"Orders"},"ulimits":[{"name":"core","softLimit":0,"hardLimit":1}]},
		"twice":{"cpu":0,"environment":[{"name":"A","value":"1"},{"name":"A","value":"2"}]}}}`
	var gotJSON, wantJSON any
	if err := json.Unmarshal([]byte(got.Content), &gotJSON); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &wantJSON); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotJSON, wantJSON) {
		t.Errorf("content = %s, want %s", got.Content, want)
	}
	// The definition is shared with the logs and must stay as it is.
	if again, _ := s.Revision(t.Context(), "dev", "job:7"); again.Content != got.Content || len(f.definitions["job:7"].ContainerDefinitions) != 2 {
		t.Error("the second answer differs")
	}
}
