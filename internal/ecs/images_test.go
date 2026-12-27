package ecs

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"
)

func TestRunningImages(t *testing.T) {
	s, f := newFixture(t)
	for i := range 5 {
		task := types.Task{
			TaskArn: aws.String(clusterARN + "/" + strconv.Itoa(i)), ClusterArn: aws.String(clusterARN), Group: aws.String("service:api"),
			TaskDefinitionArn: aws.String(arnPrefix + "task-definition/api:7"),
			Containers: []types.Container{
				{Image: aws.String("repo/api:1.0"), ImageDigest: aws.String("sha256:a")},
				{Image: aws.String("repo/proxy:2"), ImageDigest: aws.String("sha256:p")},
				{Image: aws.String("repo/proxy:2"), ImageDigest: aws.String("sha256:p")},
			},
		}
		if i == 4 {
			task.Group, task.TaskDefinitionArn = aws.String("family:export"), aws.String(arnPrefix+"task-definition/export:3")
			task.Containers = []types.Container{{Image: aws.String("repo/api:1.1")}}
		}
		f.running = append(f.running, task)
	}
	f.stopped = []types.Task{{TaskArn: aws.String("gone"), Containers: []types.Container{{Image: aws.String("repo/old:1")}}}}
	got, err := s.RunningImages(t.Context(), "dev")
	want := []RunningImage{
		{Cluster: clusterARN, Family: "export", Address: "repo/api:1.1", Tasks: 1},
		{Cluster: clusterARN, Service: "api", Family: "api", Address: "repo/api:1.0", Digest: "sha256:a", Tasks: 4},
		{Cluster: clusterARN, Service: "api", Family: "api", Address: "repo/proxy:2", Digest: "sha256:p", Tasks: 4},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("RunningImages =\n%+v, %v, want\n%+v", got, err, want)
	}
	for _, call := range []string{"ListClusters", "ListTasks", "DescribeTasks"} {
		f.denied = map[string]error{call: errors.New("denied")}
		if _, err := s.RunningImages(t.Context(), "dev"); !errors.Is(err, f.denied[call]) {
			t.Errorf("%s: error %v", call, err)
		}
	}
}
