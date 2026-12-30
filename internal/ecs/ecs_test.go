package ecs

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/applicationautoscaling"
	scalingtypes "github.com/aws/aws-sdk-go-v2/service/applicationautoscaling/types"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	metrictypes "github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"
	"github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
	balancertypes "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2/types"
)

const (
	arnPrefix  = "arn:aws:ecs:eu-central-1:111122223333:"
	clusterARN = arnPrefix + "cluster/main"
)

var start = time.Date(2026, 12, 24, 2, 0, 0, 0, time.UTC)

// fakeAWS has a single cluster. It returns two entries per page.
type fakeAWS struct {
	ended       []string // tasks the app has stopped
	updated     []*ecs.UpdateServiceInput
	clusters    []string
	services    []types.Service
	running     []types.Task
	stopped     []types.Task
	definitions map[string]*types.TaskDefinition
	families    []string
	deployments []types.ServiceDeploymentBrief
	targets     []balancertypes.TargetHealthDescription
	metrics     map[string][]float64
	scaling     []scalingtypes.ScalableTarget
	denied      map[string]error // by call

	mu    sync.Mutex
	calls map[string]int
}

func (f *fakeAWS) called(name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls[name]++
	return f.denied[name]
}

func page[T any](all []T, token *string) ([]T, *string) {
	first, _ := strconv.Atoi(aws.ToString(token))
	last := min(first+2, len(all))
	if last == len(all) {
		return all[first:], nil
	}
	return all[first:last], aws.String(strconv.Itoa(last))
}

func (f *fakeAWS) ListClusters(_ context.Context, in *ecs.ListClustersInput, _ ...func(*ecs.Options)) (*ecs.ListClustersOutput, error) {
	arns, next := page(f.clusters, in.NextToken)
	return &ecs.ListClustersOutput{ClusterArns: arns, NextToken: next}, f.called("ListClusters")
}

func (f *fakeAWS) DescribeClusters(_ context.Context, in *ecs.DescribeClustersInput, _ ...func(*ecs.Options)) (*ecs.DescribeClustersOutput, error) {
	out := &ecs.DescribeClustersOutput{}
	for _, arn := range in.Clusters {
		if slices.Contains(f.clusters, arn) {
			out.Clusters = append(out.Clusters, types.Cluster{ClusterArn: &arn, ClusterName: aws.String(afterSlash(arn)), RunningTasksCount: 3})
		}
	}
	return out, f.called("DescribeClusters")
}

func (f *fakeAWS) ListServices(_ context.Context, in *ecs.ListServicesInput, _ ...func(*ecs.Options)) (*ecs.ListServicesOutput, error) {
	services, next := page(f.services, in.NextToken)
	out := &ecs.ListServicesOutput{NextToken: next}
	for _, s := range services {
		out.ServiceArns = append(out.ServiceArns, *s.ServiceArn)
	}
	return out, f.called("ListServices")
}

func (f *fakeAWS) DescribeServices(_ context.Context, in *ecs.DescribeServicesInput, _ ...func(*ecs.Options)) (*ecs.DescribeServicesOutput, error) {
	out := &ecs.DescribeServicesOutput{}
	for _, s := range f.services {
		if slices.Contains(in.Services, *s.ServiceArn) {
			out.Services = append(out.Services, s)
		}
	}
	return out, f.called("DescribeServices")
}

func (f *fakeAWS) ListTasks(_ context.Context, in *ecs.ListTasksInput, _ ...func(*ecs.Options)) (*ecs.ListTasksOutput, error) {
	all := f.running
	if in.DesiredStatus == types.DesiredStatusStopped {
		all = f.stopped
	}
	tasks, next := page(all, in.NextToken)
	out := &ecs.ListTasksOutput{NextToken: next}
	for _, t := range tasks {
		out.TaskArns = append(out.TaskArns, *t.TaskArn)
	}
	return out, f.called("ListTasks")
}

func (f *fakeAWS) DescribeTasks(_ context.Context, in *ecs.DescribeTasksInput, _ ...func(*ecs.Options)) (*ecs.DescribeTasksOutput, error) {
	if len(in.Tasks) > taskBatch {
		return nil, errors.New("too many tasks")
	}
	out := &ecs.DescribeTasksOutput{}
	seen := map[string]bool{}
	for _, t := range slices.Concat(f.running, f.stopped) {
		if slices.Contains(in.Tasks, *t.TaskArn) && !seen[*t.TaskArn] {
			seen[*t.TaskArn] = true
			out.Tasks = append(out.Tasks, t)
		}
	}
	return out, f.called("DescribeTasks")
}

func (f *fakeAWS) DescribeTaskDefinition(_ context.Context, in *ecs.DescribeTaskDefinitionInput, _ ...func(*ecs.Options)) (*ecs.DescribeTaskDefinitionOutput, error) {
	return &ecs.DescribeTaskDefinitionOutput{TaskDefinition: f.definitions[afterSlash(*in.TaskDefinition)]}, f.called("DescribeTaskDefinition")
}

func (f *fakeAWS) ListTaskDefinitions(_ context.Context, in *ecs.ListTaskDefinitionsInput, _ ...func(*ecs.Options)) (*ecs.ListTaskDefinitionsOutput, error) {
	out := &ecs.ListTaskDefinitionsOutput{}
	if in.Sort == types.SortOrderDesc {
		out.TaskDefinitionArns = []string{arnPrefix + "task-definition/" + *in.FamilyPrefix + ":8", arnPrefix + "task-definition/" + *in.FamilyPrefix + ":7"}
	}
	return out, f.called("ListTaskDefinitions")
}

func (f *fakeAWS) ListServiceDeployments(context.Context, *ecs.ListServiceDeploymentsInput, ...func(*ecs.Options)) (*ecs.ListServiceDeploymentsOutput, error) {
	return &ecs.ListServiceDeploymentsOutput{ServiceDeployments: f.deployments}, f.called("ListServiceDeployments")
}

func (f *fakeAWS) DescribeServiceRevisions(_ context.Context, in *ecs.DescribeServiceRevisionsInput, _ ...func(*ecs.Options)) (*ecs.DescribeServiceRevisionsOutput, error) {
	out := &ecs.DescribeServiceRevisionsOutput{}
	for _, arn := range in.ServiceRevisionArns {
		out.ServiceRevisions = append(out.ServiceRevisions, types.ServiceRevision{ServiceRevisionArn: &arn, TaskDefinition: aws.String("x/api:" + afterSlash(arn))})
	}
	return out, f.called("DescribeServiceRevisions")
}

func (f *fakeAWS) GetMetricData(_ context.Context, in *cloudwatch.GetMetricDataInput, _ ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error) {
	out := &cloudwatch.GetMetricDataOutput{}
	for _, q := range in.MetricDataQueries {
		out.MetricDataResults = append(out.MetricDataResults, metrictypes.MetricDataResult{Id: q.Id, Values: f.metrics[*q.MetricStat.Metric.MetricName]})
	}
	return out, f.called("GetMetricData")
}

func (f *fakeAWS) DescribeTargetHealth(context.Context, *elasticloadbalancingv2.DescribeTargetHealthInput, ...func(*elasticloadbalancingv2.Options)) (*elasticloadbalancingv2.DescribeTargetHealthOutput, error) {
	return &elasticloadbalancingv2.DescribeTargetHealthOutput{TargetHealthDescriptions: f.targets}, f.called("DescribeTargetHealth")
}

func (f *fakeAWS) DescribeScalableTargets(_ context.Context, in *applicationautoscaling.DescribeScalableTargetsInput, _ ...func(*applicationautoscaling.Options)) (*applicationautoscaling.DescribeScalableTargetsOutput, error) {
	if !slices.Equal(in.ResourceIds, []string{"service/main/api"}) {
		return nil, fmt.Errorf("resource IDs %q", in.ResourceIds)
	}
	return &applicationautoscaling.DescribeScalableTargetsOutput{ScalableTargets: f.scaling}, f.called("DescribeScalableTargets")
}

func (f *fakeAWS) allow(stageID, resource, typed string) error {
	if stageID != "dev" || resource != typed {
		return errors.New("not allowed")
	}
	return nil
}

func (f *fakeAWS) StopTask(_ context.Context, in *ecs.StopTaskInput, _ ...func(*ecs.Options)) (*ecs.StopTaskOutput, error) {
	f.ended = append(f.ended, *in.Task)
	return &ecs.StopTaskOutput{}, f.called("StopTask")
}

func (f *fakeAWS) UpdateService(_ context.Context, in *ecs.UpdateServiceInput, _ ...func(*ecs.Options)) (*ecs.UpdateServiceOutput, error) {
	f.updated = append(f.updated, in)
	return &ecs.UpdateServiceOutput{}, f.called("UpdateService")
}

func newFixture(t *testing.T) (*Service, *fakeAWS) {
	t.Helper()
	f := &fakeAWS{clusters: []string{clusterARN}, calls: map[string]int{}, denied: map[string]error{}, definitions: map[string]*types.TaskDefinition{}}
	s, err := newService(func(stageID string) (clients, error) {
		if stageID != "dev" {
			return clients{}, errors.New("not signed in")
		}
		return clients{f, f, f, f}, nil
	}, f.allow, filepath.Join(t.TempDir(), "filters.json"))
	if err != nil {
		t.Fatal(err)
	}
	return s, f
}

func task(id string, age time.Duration, change func(*types.Task)) types.Task {
	t := types.Task{
		TaskArn: aws.String(arnPrefix + "task/main/" + id), TaskDefinitionArn: aws.String(arnPrefix + "task-definition/job:7"),
		LastStatus: aws.String("RUNNING"), DesiredStatus: aws.String("RUNNING"), CreatedAt: aws.Time(start.Add(-age)),
	}
	if change != nil {
		change(&t)
	}
	return t
}

func service(name string) types.Service {
	return types.Service{
		ServiceArn: aws.String(arnPrefix + "service/main/" + name), ServiceName: &name, ClusterArn: aws.String(clusterARN),
		TaskDefinition: aws.String(arnPrefix + "task-definition/job:7"), DesiredCount: 2,
		Deployments: []types.Deployment{{Status: aws.String("ACTIVE")}, {Status: aws.String("PRIMARY"), RolloutState: types.DeploymentRolloutStateInProgress, CreatedAt: &start}},
	}
}

func TestClusters(t *testing.T) {
	s, f := newFixture(t)
	f.clusters = []string{arnPrefix + "cluster/zebra", arnPrefix + "cluster/Apple", arnPrefix + "cluster/main"}
	got, err := s.Clusters(t.Context(), "dev")
	if err != nil || len(got) != 3 || got[0].Name != "Apple" || got[2].Name != "zebra" || got[0].Running != 3 {
		t.Errorf("clusters = %+v, %v", got, err)
	}
	if _, err := s.Clusters(t.Context(), "prod"); err == nil {
		t.Error("answered for a stage that is not signed in")
	}
}

func TestCluster(t *testing.T) {
	s, f := newFixture(t)
	f.services = []types.Service{service("worker"), service("api"), service("Batch")}
	f.running = []types.Task{task("a", time.Hour, nil), task("b", time.Minute, nil), task("c", 2*time.Hour, nil)}
	f.stopped = []types.Task{task("c", 2*time.Hour, nil), task("d", 0, nil)} // c stopped between the calls
	got, err := s.Cluster(t.Context(), "dev", clusterARN)
	if err != nil {
		t.Fatal(err)
	}
	var names, tasks []string
	for _, service := range got.Services {
		names = append(names, service.Name)
	}
	for _, task := range got.Tasks.Tasks {
		tasks = append(tasks, afterSlash(task.ARN))
	}
	if !slices.Equal(names, []string{"api", "Batch", "worker"}) || !slices.Equal(tasks, []string{"d", "b", "a", "c"}) || got.Tasks.Limited {
		t.Errorf("services %q, tasks %q, limited %v", names, tasks, got.Tasks.Limited)
	}
	if api := got.Services[0]; api.Rollout != types.DeploymentRolloutStateInProgress || api.Definition != "job:7" || !api.Deployed.Equal(start) {
		t.Errorf("service = %+v", api)
	}

	if _, err := s.Cluster(t.Context(), "dev", arnPrefix+"cluster/gone"); !errors.Is(err, errNoCluster) {
		t.Errorf("missing cluster: %v", err)
	}
	denied := errors.New("AccessDenied")
	f.denied["DescribeTasks"] = denied
	if _, err := s.Cluster(t.Context(), "dev", clusterARN); !errors.Is(err, denied) {
		t.Errorf("err = %v, want %v", err, denied)
	}
}

func TestTasksAreSortedByDefinition(t *testing.T) {
	s, f := newFixture(t)
	of := func(definition string) func(*types.Task) {
		return func(t *types.Task) { t.TaskDefinitionArn = aws.String(arnPrefix + "task-definition/" + definition) }
	}
	f.running = []types.Task{
		task("a", time.Minute, of("web:1")), task("b", 2*time.Hour, of("Api:10")),
		task("c", time.Hour, of("api:9")), task("d", time.Second, of("api-jobs:2")),
	}
	got, err := s.Cluster(t.Context(), "dev", clusterARN)
	if err != nil {
		t.Fatal(err)
	}
	var tasks []string
	for _, task := range got.Tasks.Tasks {
		tasks = append(tasks, afterSlash(task.ARN))
	}
	if want := []string{"c", "b", "d", "a"}; !slices.Equal(tasks, want) {
		t.Errorf("tasks %q, want %q: by name, then the newest first", tasks, want)
	}
}

func TestManyTasksAreLimited(t *testing.T) {
	s, f := newFixture(t)
	for i := range maxTasks + 50 {
		f.stopped = append(f.stopped, task(strconv.Itoa(i), time.Duration(i)*time.Second, nil))
	}
	got, err := s.Cluster(t.Context(), "dev", clusterARN)
	if err != nil || len(got.Tasks.Tasks) != maxTasks || !got.Tasks.Limited {
		t.Errorf("%d tasks, limited %v, %v", len(got.Tasks.Tasks), got.Tasks.Limited, err)
	}
}

func TestTaskStates(t *testing.T) {
	stopped := func(code types.TaskStopCode, exits ...int32) func(*types.Task) {
		return func(t *types.Task) {
			t.LastStatus, t.StopCode = aws.String("STOPPED"), code
			for _, exit := range exits {
				t.Containers = append(t.Containers, types.Container{ExitCode: &exit})
			}
		}
	}
	for name, test := range map[string]struct {
		change func(*types.Task)
		want   TaskState
	}{
		"running":      {nil, TaskRunning},
		"pulling":      {func(t *types.Task) { t.LastStatus = aws.String("PENDING") }, TaskStarting},
		"stopping":     {func(t *types.Task) { t.DesiredStatus = aws.String("STOPPED") }, TaskStopping},
		"done":         {stopped(types.TaskStopCodeEssentialContainerExited, 0, 0), TaskSucceeded},
		"crashed":      {stopped(types.TaskStopCodeEssentialContainerExited, 1, 143), TaskFailed},
		"half":         {stopped(types.TaskStopCodeEssentialContainerExited, 0, 1), TaskFailed},
		"with sidecar": {stopped(types.TaskStopCodeEssentialContainerExited, 0, 143), TaskSucceeded},
		"only killed":  {stopped(types.TaskStopCodeEssentialContainerExited, 137), TaskFailed},
		"no image":     {stopped(types.TaskStopCodeTaskFailedToStart), TaskFailed},
		"by a user":    {stopped(types.TaskStopCodeUserInitiated, 143), TaskStopped},
		"redeployed":   {stopped(types.TaskStopCodeServiceSchedulerInitiated, 143), TaskStopped},
		"interrupted":  {stopped(types.TaskStopCodeSpotInterruption, 0), TaskFailed},
	} {
		if got := newTask(task("x", 0, test.change)).State; got != test.want {
			t.Errorf("%s: %s, want %s", name, got, test.want)
		}
	}
	noMemory := task("x", 0, stopped(types.TaskStopCodeEssentialContainerExited, 0, 137))
	noMemory.Containers[1].Reason = aws.String("OutOfMemoryError")
	if got := newTask(noMemory).State; got != TaskFailed {
		t.Errorf("a container without memory: %s", got)
	}
	container := types.Task{LastStatus: aws.String("STOPPED"), Containers: []types.Container{{Reason: aws.String("CannotPullContainerError")}}}
	if got := newTask(container).State; got != TaskFailed {
		t.Errorf("a container without exit code: %s", got)
	}
}

func TestWhoStartedATask(t *testing.T) {
	by := func(group, starter string) Task {
		return newTask(task("x", 0, func(t *types.Task) { t.Group, t.StartedBy = &group, &starter }))
	}
	if got := by("service:api", "ecs-svc/123"); got.Service != "api" || got.StartedBy != "" {
		t.Errorf("task of a service = %+v", got)
	}
	if got := by("family:job", "nightly"); got.Service != "" || got.StartedBy != "nightly" {
		t.Errorf("other task = %+v", got)
	}
}

func definition(containers ...types.ContainerDefinition) *types.TaskDefinition {
	return &types.TaskDefinition{Cpu: aws.String("512"), Memory: aws.String("1024"), ContainerDefinitions: containers}
}

func container(name string, driver types.LogDriver, options map[string]string) types.ContainerDefinition {
	c := types.ContainerDefinition{Name: &name}
	if driver != "" {
		c.LogConfiguration = &types.LogConfiguration{LogDriver: driver, Options: options}
	}
	return c
}

func TestLogSources(t *testing.T) {
	s, f := newFixture(t)
	f.definitions["job:7"] = definition(
		container("app", types.LogDriverAwslogs, map[string]string{"awslogs-group": "/ecs/job", "awslogs-region": "eu-west-1", "awslogs-stream-prefix": "ecs"}),
		container("bare", types.LogDriverAwslogs, map[string]string{"awslogs-group": "/ecs/job"}),
		container("fire", types.LogDriverAwsfirelens, nil),
		container("silent", "", nil),
	)
	arn := arnPrefix + "task/main/0c1d2e3f"
	want := []LogSource{
		{Task: arn, Container: "app", Region: "eu-west-1", Group: "/ecs/job", Stream: "ecs/app/0c1d2e3f"},
		{Task: arn, Container: "bare", Group: "/ecs/job", Problem: LogsWithoutPrefix},
		{Task: arn, Container: "fire", Problem: LogsElsewhere},
		{Task: arn, Container: "silent", Problem: LogsNotConfigured},
	}
	// Step Functions names the definition without its ARN.
	for _, name := range []string{"job:7", arnPrefix + "task-definition/job:7"} {
		if got, err := s.LogSources(t.Context(), "dev", []TaskRef{{arn, name}}); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("sources = %+v, %v, want %+v", got, err, want)
		}
	}
	if f.calls["DescribeTaskDefinition"] != 1 {
		t.Errorf("read the definition %d times", f.calls["DescribeTaskDefinition"])
	}
}

func TestDetails(t *testing.T) {
	s, f := newFixture(t)
	api := service("api")
	api.Events = []types.ServiceEvent{{Id: aws.String("1"), CreatedAt: &start, Message: aws.String("steady")}}
	api.LoadBalancers = []types.LoadBalancer{{TargetGroupArn: aws.String("group")}, {LoadBalancerName: aws.String("classic")}}
	api.DeploymentConfiguration = &types.DeploymentConfiguration{
		MaximumPercent: aws.Int32(200), DeploymentCircuitBreaker: &types.DeploymentCircuitBreaker{Enable: true, Rollback: true},
	}
	f.services = []types.Service{api}
	f.running = []types.Task{task("a", 0, nil)}
	f.definitions["job:7"] = definition(container("app", types.LogDriverAwslogs, map[string]string{"awslogs-group": "/ecs/api"}))
	brief := func(revision string, status types.ServiceDeploymentStatus, age time.Duration) types.ServiceDeploymentBrief {
		return types.ServiceDeploymentBrief{TargetServiceRevisionArn: aws.String("r/" + revision), Status: status, StartedAt: aws.Time(start.Add(-age))}
	}
	f.deployments = []types.ServiceDeploymentBrief{
		brief("128", types.ServiceDeploymentStatusSuccessful, 3*time.Hour), brief("130", types.ServiceDeploymentStatusRollbackSuccessful, time.Hour),
		brief("129", types.ServiceDeploymentStatusSuccessful, 2*time.Hour),
	}
	got, err := s.Details(t.Context(), "dev", clusterARN, *api.ServiceArn)
	if err != nil {
		t.Fatal(err)
	}
	var definitions []string
	for _, d := range got.Deployments {
		definitions = append(definitions, fmt.Sprint(d.Definition, " ", d.Current))
	}
	if want := []string{"api:130 false", "api:129 true", "api:128 false"}; !slices.Equal(definitions, want) {
		t.Errorf("deployments = %q, want %q", definitions, want)
	}
	config := ServiceConfig{
		CPU: "512", Memory: "1024", MaximumPercent: aws.Int32(200), CircuitBreaker: true, Rollback: true,
		LogGroups: []string{"/ecs/api"}, TargetGroups: []string{"group"},
	}
	if !reflect.DeepEqual(got.Config, config) || len(got.Events) != 1 || len(got.Tasks.Tasks) != 1 {
		t.Errorf("details = %+v", got)
	}

	f.denied["ListServiceDeployments"] = errors.New("AccessDenied")
	if got, err = s.Details(t.Context(), "dev", clusterARN, *api.ServiceArn); err != nil || got.HistoryError == "" || got.Deployments == nil {
		t.Errorf("without deployments: %+v, %v", got, err)
	}
	if _, err := s.Details(t.Context(), "dev", clusterARN, "gone"); !errors.Is(err, errNoService) {
		t.Errorf("missing service: %v", err)
	}
}

func TestHealth(t *testing.T) {
	s, f := newFixture(t)
	f.metrics = map[string][]float64{"CPUUtilization": {34, 30}}
	f.scaling = []scalingtypes.ScalableTarget{{MinCapacity: aws.Int32(2), MaxCapacity: aws.Int32(8)}}
	target := func(state balancertypes.TargetHealthStateEnum) balancertypes.TargetHealthDescription {
		return balancertypes.TargetHealthDescription{TargetHealth: &balancertypes.TargetHealth{State: state}}
	}
	f.targets = []balancertypes.TargetHealthDescription{
		target(balancertypes.TargetHealthStateEnumHealthy), target(balancertypes.TargetHealthStateEnumUnhealthy), target(balancertypes.TargetHealthStateEnumDraining), {},
	}
	got, err := s.Health(t.Context(), "dev", clusterARN, "api", []string{"group"})
	want := ServiceHealth{CPU: aws.Float64(34), Minimum: aws.Int32(2), Maximum: aws.Int32(8), Healthy: 1, Unhealthy: 1}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("health = %+v, %v, want %+v", got, err, want)
	}

	f.denied["GetMetricData"] = errors.New("AccessDenied")
	if got, err = s.Health(t.Context(), "dev", clusterARN, "api", nil); err != nil || got.MetricsError == "" || got.Maximum == nil || got.TargetsError != "" {
		t.Errorf("without permission for metrics: %+v, %v", got, err)
	}
}

func TestFilter(t *testing.T) {
	s, _ := newFixture(t)
	if got := s.Filter("dev", "a"); !reflect.DeepEqual(got, Filter{States: []TaskState{}}) {
		t.Errorf("default = %+v", got)
	}
	if err := s.SaveFilter("dev", "a", Filter{States: []TaskState{"nonsense", TaskFailed, TaskFailed, TaskRunning}, Search: "x"}); err != nil {
		t.Fatal(err)
	}
	if got, want := s.Filter("dev", "a"), (Filter{States: []TaskState{TaskRunning, TaskFailed}, Search: "x"}); !reflect.DeepEqual(got, want) {
		t.Errorf("filter = %+v, want %+v", got, want)
	}
	if got := s.Filter("prod", "a"); got.Search != "" {
		t.Error("another stage got the filter")
	}
}

func TestServiceNames(t *testing.T) {
	s, f := newFixture(t)
	f.services = []types.Service{{ServiceArn: aws.String(arnPrefix + "service/main/api")}, {ServiceArn: aws.String(arnPrefix + "service/main/worker")}}
	names, err := s.ServiceNames(t.Context(), "dev")
	want := []ServiceName{{arnPrefix + "service/main/api", "api", clusterARN}, {arnPrefix + "service/main/worker", "worker", clusterARN}}
	if err != nil || !slices.Equal(names, want) {
		t.Errorf("ServiceNames = %+v, %v", names, err)
	}
	if f.calls["DescribeServices"] != 0 {
		t.Error("the names alone need no DescribeServices")
	}
	f.denied["ListServices"] = errors.New("denied")
	if _, err := s.ServiceNames(t.Context(), "dev"); err == nil {
		t.Error("an error must not look like a cluster without services")
	}
}
