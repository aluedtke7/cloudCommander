package stepfunctions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sfn"
	"github.com/aws/aws-sdk-go-v2/service/sfn/types"
)

const (
	machineARN = "arn:aws:states:eu-central-1:111122223333:stateMachine:orders"
	childARN   = "arn:aws:states:eu-central-1:111122223333:stateMachine:child"
	runARN     = "arn:aws:states:eu-central-1:111122223333:execution:orders:"
	mapRunARN  = "arn:aws:states:eu-central-1:111122223333:mapRun:orders/batches:1"
)

var start = time.Date(2026, 12, 24, 2, 0, 0, 0, time.UTC)

// log builds the history of an execution. Every event happens a second after
// the one before.
type log struct{ events []types.HistoryEvent }

// add appends an event that follows the event with the ID previous, and returns
// its own ID.
func (l *log) add(previous int64, kind types.HistoryEventType, fill func(*types.HistoryEvent)) int64 {
	id := int64(len(l.events) + 1)
	e := types.HistoryEvent{Id: id, PreviousEventId: previous, Type: kind, Timestamp: aws.Time(start.Add(time.Duration(id) * time.Second))}
	if fill != nil {
		fill(&e)
	}
	l.events = append(l.events, e)
	return id
}

func (l *log) enter(previous int64, kind, name string) int64 {
	return l.add(previous, types.HistoryEventType(kind+"StateEntered"), func(e *types.HistoryEvent) {
		e.StateEnteredEventDetails = &types.StateEnteredEventDetails{Name: &name}
	})
}

func (l *log) exit(previous int64, kind, name string) int64 {
	return l.add(previous, types.HistoryEventType(kind+"StateExited"), func(e *types.HistoryEvent) {
		e.StateExitedEventDetails = &types.StateExitedEventDetails{Name: &name}
	})
}

func (l *log) schedule(previous int64, service, action string) int64 {
	return l.add(previous, types.HistoryEventTypeTaskScheduled, func(e *types.HistoryEvent) {
		e.TaskScheduledEventDetails = &types.TaskScheduledEventDetails{ResourceType: &service, Resource: &action}
	})
}

func (l *log) submit(previous int64, output string) int64 {
	return l.add(previous, types.HistoryEventTypeTaskSubmitted, func(e *types.HistoryEvent) {
		e.TaskSubmittedEventDetails = &types.TaskSubmittedEventDetails{Output: &output}
	})
}

func (l *log) succeed(previous int64, output string) int64 {
	return l.add(previous, types.HistoryEventTypeTaskSucceeded, func(e *types.HistoryEvent) {
		e.TaskSucceededEventDetails = &types.TaskSucceededEventDetails{Output: &output}
	})
}

func (l *log) fail(previous int64, cause string) int64 {
	return l.add(previous, types.HistoryEventTypeTaskFailed, func(e *types.HistoryEvent) {
		e.TaskFailedEventDetails = &types.TaskFailedEventDetails{Error: aws.String("States.TaskFailed"), Cause: &cause}
	})
}

// ecs runs a task in a step, up to the point where it is submitted.
func (l *log) ecs(previous int64, step, task string) int64 {
	id := l.schedule(l.enter(previous, "Task", step), "ecs", "runTask.sync")
	return l.submit(id, `{"Tasks":[`+taskJSON(task, "")+`],"Failures":[]}`)
}

func taskJSON(id, containers string) string {
	return `{"TaskArn":"arn:aws:ecs:eu-central-1:111122223333:task/main/` + id + `","ClusterArn":"arn:aws:ecs:eu-central-1:111122223333:cluster/main",` +
		`"TaskDefinitionArn":"arn:aws:ecs:eu-central-1:111122223333:task-definition/job:7","Containers":[` + containers + `]}`
}

type fakeSFN struct {
	started     []*sfn.StartExecutionInput
	stopped     []string
	redriven    []string
	unreadable  string // an execution that ends with an error
	mu          sync.Mutex
	definitions map[string]string // by state machine
	histories   map[string]*log   // by execution
	executions  map[string]*sfn.DescribeExecutionOutput
	mapRuns     map[string]*types.MapRunExecutionCounts
	list        []types.ExecutionListItem
	err         error
	calls       map[string]int
}

func (f *fakeSFN) called(name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls[name]++
	return f.err
}

func (f *fakeSFN) ListStateMachines(_ context.Context, in *sfn.ListStateMachinesInput, _ ...func(*sfn.Options)) (*sfn.ListStateMachinesOutput, error) {
	if in.NextToken == nil {
		return &sfn.ListStateMachinesOutput{NextToken: aws.String("2"), StateMachines: []types.StateMachineListItem{
			{Name: aws.String("zebra"), StateMachineArn: aws.String("z"), Type: types.StateMachineTypeStandard},
			{Name: aws.String("quick"), StateMachineArn: aws.String("q"), Type: types.StateMachineTypeExpress},
		}}, f.err
	}
	return &sfn.ListStateMachinesOutput{StateMachines: []types.StateMachineListItem{
		{Name: aws.String("Apple"), StateMachineArn: aws.String("a"), Type: types.StateMachineTypeStandard},
	}}, f.err
}

func (f *fakeSFN) DescribeStateMachine(_ context.Context, in *sfn.DescribeStateMachineInput, _ ...func(*sfn.Options)) (*sfn.DescribeStateMachineOutput, error) {
	definition, ok := f.definitions[*in.StateMachineArn]
	if !ok {
		return nil, &types.StateMachineDoesNotExist{}
	}
	return &sfn.DescribeStateMachineOutput{Definition: &definition}, f.called("DescribeStateMachine")
}

func (f *fakeSFN) DescribeStateMachineForExecution(_ context.Context, in *sfn.DescribeStateMachineForExecutionInput, _ ...func(*sfn.Options)) (*sfn.DescribeStateMachineForExecutionOutput, error) {
	return &sfn.DescribeStateMachineForExecutionOutput{Definition: aws.String(f.definitions[stateMachineOf(*in.ExecutionArn)])}, f.err
}

func (f *fakeSFN) ListExecutions(_ context.Context, in *sfn.ListExecutionsInput, _ ...func(*sfn.Options)) (*sfn.ListExecutionsOutput, error) {
	first := 0
	if in.NextToken != nil {
		first, _ = strconv.Atoi(*in.NextToken)
	}
	out := &sfn.ListExecutionsOutput{}
	for i, e := range f.list {
		if i >= first && (in.StatusFilter == "" || e.Status == in.StatusFilter) && aws.ToString(e.MapRunArn) == aws.ToString(in.MapRunArn) {
			if len(out.Executions) == 2 {
				out.NextToken = aws.String(strconv.Itoa(i))
				break
			}
			out.Executions = append(out.Executions, e)
		}
	}
	return out, f.err
}

func (f *fakeSFN) DescribeExecution(_ context.Context, in *sfn.DescribeExecutionInput, _ ...func(*sfn.Options)) (*sfn.DescribeExecutionOutput, error) {
	if *in.ExecutionArn == f.unreadable {
		return nil, errors.New("denied")
	}
	out, ok := f.executions[*in.ExecutionArn]
	if !ok {
		return nil, &types.ExecutionDoesNotExist{}
	}
	return out, f.err
}

func (f *fakeSFN) StartExecution(_ context.Context, in *sfn.StartExecutionInput, _ ...func(*sfn.Options)) (*sfn.StartExecutionOutput, error) {
	f.started = append(f.started, in)
	return &sfn.StartExecutionOutput{ExecutionArn: aws.String("started")}, f.called("StartExecution")
}

func (f *fakeSFN) StopExecution(_ context.Context, in *sfn.StopExecutionInput, _ ...func(*sfn.Options)) (*sfn.StopExecutionOutput, error) {
	f.stopped = append(f.stopped, *in.ExecutionArn)
	return &sfn.StopExecutionOutput{}, f.called("StopExecution")
}

func (f *fakeSFN) RedriveExecution(_ context.Context, in *sfn.RedriveExecutionInput, _ ...func(*sfn.Options)) (*sfn.RedriveExecutionOutput, error) {
	f.redriven = append(f.redriven, *in.ExecutionArn)
	return &sfn.RedriveExecutionOutput{}, f.called("RedriveExecution")
}

func (f *fakeSFN) GetExecutionHistory(_ context.Context, in *sfn.GetExecutionHistoryInput, _ ...func(*sfn.Options)) (*sfn.GetExecutionHistoryOutput, error) {
	if err := f.called("GetExecutionHistory"); err != nil {
		return nil, err
	}
	events := f.histories[*in.ExecutionArn].events
	first := 0
	if in.NextToken != nil {
		first, _ = strconv.Atoi(*in.NextToken)
	}
	last := min(first+4, len(events))
	out := &sfn.GetExecutionHistoryOutput{Events: events[first:last]}
	if last < len(events) {
		out.NextToken = aws.String(strconv.Itoa(last))
	}
	return out, nil
}

func (f *fakeSFN) DescribeMapRun(_ context.Context, in *sfn.DescribeMapRunInput, _ ...func(*sfn.Options)) (*sfn.DescribeMapRunOutput, error) {
	return &sfn.DescribeMapRunOutput{ExecutionCounts: f.mapRuns[*in.MapRunArn]}, f.err
}

type fixture struct {
	*Service
	aws *fakeSFN
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{aws: &fakeSFN{
		definitions: map[string]string{}, histories: map[string]*log{}, executions: map[string]*sfn.DescribeExecutionOutput{},
		mapRuns: map[string]*types.MapRunExecutionCounts{}, calls: map[string]int{},
	}}
	f.Service = f.open(t, filepath.Join(t.TempDir(), "filters.json"))
	return f
}

func (f *fixture) open(t *testing.T, path string) *Service {
	t.Helper()
	s, err := newService(func(stageID string) (api, error) {
		if stageID != "dev" {
			return nil, errors.New("not signed in")
		}
		return f.aws, nil
	}, func(stageID, resource, typed string) error {
		if stageID != "dev" || resource != typed {
			return errors.New("not allowed")
		}
		return nil
	}, path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// run stores an execution with its history.
func (f *fixture) run(arn string, status types.ExecutionStatus, history *log) Execution {
	stopped := start.Add(time.Hour)
	out := &sfn.DescribeExecutionOutput{ExecutionArn: &arn, Name: aws.String("x"), Status: status, StartDate: &start}
	if finished(status) {
		out.StopDate = &stopped
	}
	f.aws.histories[arn], f.aws.executions[arn] = history, out
	return described(out)
}

func (f *fixture) tasks(t *testing.T, e Execution) TaskSummary {
	t.Helper()
	summary, err := f.Tasks(t.Context(), "dev", e)
	if err != nil {
		t.Fatal(err)
	}
	return summary
}

func (f *fixture) detail(t *testing.T, e Execution) (Detail, map[string]Step) {
	t.Helper()
	detail, err := f.Execution(t.Context(), "dev", e.ARN)
	if err != nil {
		t.Fatal(err)
	}
	steps := map[string]Step{}
	for _, step := range detail.Steps {
		steps[step.Name] = step
	}
	return detail, steps
}

func want(t *testing.T, got TaskSummary, want TaskSummary) {
	t.Helper()
	if want.Steps == nil {
		want.Steps = []StepTasks{}
	}
	if want.Executions == nil {
		want.Executions = []StepTasks{}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("summary = %+v, want %+v", got, want)
	}
}

const ecsTaskState = `"Type":"Task","Resource":"arn:aws:states:::ecs:runTask.sync"`

func TestParseFlow(t *testing.T) {
	flow, err := parseFlow(`{"StartAt":"Load","States":{
		"Load":{"Type":"Task","Resource":"arn:aws:lambda:eu-central-1:111122223333:function:load","Next":"Check"},
		"Check":{"Type":"Choice","Choices":[{"Variable":"$.n","NumericEquals":0,"Next":"Done"}],"Default":"Work"},
		"Work":{"Type":"Parallel","Next":"Done","Catch":[{"ErrorEquals":["States.ALL"],"Next":"Oops"}],"Branches":[
			{"StartAt":"A","States":{"A":{` + ecsTaskState + `,"End":true}}},
			{"StartAt":"B","States":{"B":{"Type":"Task","Resource":"arn:aws:states:::aws-sdk:ecs:runTask","End":true}}}]},
		"Oops":{"Type":"Fail"},
		"Lost":{"Type":"Pass","End":true},
		"Done":{"Type":"Succeed"}}}`)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range flow.States {
		names = append(names, s.Name)
	}
	if want := []string{"Load", "Check", "Work", "Done", "Oops", "Lost"}; !slices.Equal(names, want) {
		t.Errorf("order = %q, want %q", names, want)
	}
	if s, _ := flow.find("Load"); s.Service != "lambda" {
		t.Errorf("service of Load = %q", s.Service)
	}
	work, _ := flow.find("Work")
	if want := []Transition{{"Done", TransitionNext}, {"Oops", TransitionCatch}}; !reflect.DeepEqual(work.Next, want) {
		t.Errorf("transitions of Work = %+v, want %+v", work.Next, want)
	}
	for _, name := range []string{"A", "B"} {
		if s, ok := flow.find(name); !ok || !s.startsTasks() {
			t.Errorf("%s = %+v, want an ECS task", name, s)
		}
	}
	if _, err := parseFlow("no"); err == nil {
		t.Error("invalid definition was accepted")
	}
}

func TestPerRun(t *testing.T) {
	for name, test := range map[string]struct {
		states string
		steps  []string
		exact  bool
	}{
		"one task":  {`"A":{` + ecsTaskState + `,"End":true}`, []string{"A"}, true},
		"no task":   {`"A":{"Type":"Pass","End":true}`, nil, true},
		"retry":     {`"A":{` + ecsTaskState + `,"Retry":[{}],"End":true}`, []string{"A"}, false},
		"catch":     {`"A":{` + ecsTaskState + `,"Next":"B","Catch":[{"Next":"C"}]},"B":{"Type":"Pass"},"C":{"Type":"Pass"}`, []string{"A"}, false},
		"execution": {`"A":{"Type":"Task","Resource":"arn:aws:states:::states:startExecution.sync:2","End":true}`, nil, false},
		"inner map": {`"A":{"Type":"Map","End":true,"Iterator":{"StartAt":"B","States":{"B":{` + ecsTaskState + `}}}}`, []string{"B"}, false},
	} {
		flow, err := parseFlow(`{"StartAt":"A","States":{` + test.states + `}}`)
		if err != nil {
			t.Fatal(err)
		}
		states, exact := flow.perRun(State.startsTasks, State.startsExecution)
		var steps []string
		for _, s := range states {
			steps = append(steps, s.Name)
		}
		if !slices.Equal(steps, test.steps) || exact != test.exact {
			t.Errorf("%s: perRun = %q, %v, want %q, %v", name, steps, exact, test.steps, test.exact)
		}
	}
}

func TestRetryAndCatch(t *testing.T) {
	f := newFixture(t)
	f.aws.definitions[machineARN] = `{"StartAt":"Work","States":{
		"Work":{` + ecsTaskState + `,"Next":"Next","Catch":[{"Next":"Next"}]},"Next":{` + ecsTaskState + `,"Next":"Never"},"Never":{"Type":"Pass","End":true}}}`
	l := &log{}
	oom := taskJSON("1", `{"Name":"app","ExitCode":137,"Reason":"OutOfMemoryError: Container killed due to memory usage"}`)
	id := l.fail(l.ecs(l.add(0, types.HistoryEventTypeExecutionStarted, nil), "Work", "1"), oom)
	id = l.submit(l.schedule(id, "ecs", "runTask.sync"), `{"Tasks":[`+taskJSON("2", "")+`]}`)
	id = l.exit(l.fail(id, taskJSON("2", `{"Name":"app","ExitCode":1}`)), "Task", "Work") // caught
	id = l.fail(l.ecs(id, "Next", "3"), "not JSON")
	l.add(id, types.HistoryEventTypeExecutionFailed, nil)
	e := f.run(runARN+"1", types.ExecutionStatusFailed, l)

	want(t, f.tasks(t, e), TaskSummary{Total: 3, Steps: []StepTasks{{"Work", TaskCounts{Failed: 2}}, {"Next", TaskCounts{Failed: 1}}}})
	_, steps := f.detail(t, e)
	work := steps["Work"]
	if work.Status != StepFailed || !work.Caught || work.Retries != 1 || work.Error != "States.TaskFailed" {
		t.Errorf("Work = %+v", work)
	}
	task := work.Tasks[0]
	if len(work.Tasks) != 2 || task.Cluster != "main" || task.Definition != "job:7" || len(task.Containers) != 1 ||
		*task.Containers[0].ExitCode != 137 || !strings.Contains(task.Containers[0].Reason, "memory") {
		t.Errorf("tasks of Work = %+v", work.Tasks)
	}
	if !slices.Equal(work.Next, []string{"Next"}) {
		t.Errorf("Work was followed by %q", work.Next)
	}
	if next := steps["Next"]; next.Status != StepFailed || next.Caught || next.Stopped == nil {
		t.Errorf("Next = %+v", next)
	}
	if never := steps["Never"]; never.Status != StepWaiting || never.Started != nil {
		t.Errorf("Never = %+v", never)
	}
}

func TestRunningAndAborted(t *testing.T) {
	f := newFixture(t)
	f.aws.definitions[machineARN] = `{"StartAt":"Work","States":{"Work":{` + ecsTaskState + `,"End":true}}}`
	l := &log{}
	l.ecs(0, "Work", "1")
	running, aborted := f.run(runARN+"1", types.ExecutionStatusRunning, l), f.run(runARN+"2", types.ExecutionStatusAborted, l)
	want(t, f.tasks(t, running), TaskSummary{Total: 1, Steps: []StepTasks{{"Work", TaskCounts{Running: 1}}}})
	want(t, f.tasks(t, aborted), TaskSummary{Total: 1, Steps: []StepTasks{{"Work", TaskCounts{Aborted: 1}}}})
	if _, steps := f.detail(t, running); steps["Work"].Status != StepRunning || steps["Work"].Stopped != nil {
		t.Errorf("running: %+v", steps["Work"])
	}
	if _, steps := f.detail(t, aborted); steps["Work"].Status != StepAborted || steps["Work"].Stopped == nil {
		t.Errorf("aborted: %+v", steps["Work"])
	}

	// Between two attempts, the step is not over.
	l = &log{}
	l.fail(l.ecs(0, "Work", "1"), "")
	if _, steps := f.detail(t, f.run(runARN+"3", types.ExecutionStatusRunning, l)); steps["Work"].Status != StepRunning {
		t.Errorf("waiting for a retry: %+v", steps["Work"])
	}
}

func TestStartedWithoutWaiting(t *testing.T) {
	f := newFixture(t)
	l := &log{}
	id := l.succeed(l.schedule(l.enter(0, "Task", "Fire"), "ecs", "runTask"), `{"Tasks":[`+taskJSON("1", "")+`,`+taskJSON("2", "")+`]}`)
	l.exit(id, "Task", "Fire")
	want(t, f.tasks(t, f.run(runARN+"1", types.ExecutionStatusSucceeded, l)),
		TaskSummary{Total: 2, Steps: []StepTasks{{"Fire", TaskCounts{Started: 2}}}})
}

// The iterations of a Map and the branches of a Parallel state are mixed in the
// history, only the IDs of the previous events tell them apart.
func TestNestedStates(t *testing.T) {
	f := newFixture(t)
	f.aws.definitions[machineARN] = `{"StartAt":"Outer","States":{"Last":{"Type":"Pass","End":true},"Outer":{"Type":"Map","Next":"Last","ItemProcessor":{"StartAt":"Both","States":{
		"Both":{"Type":"Parallel","Next":"Inner","Branches":[{"StartAt":"A","States":{"A":{` + ecsTaskState + `}}},{"StartAt":"B","States":{"B":{"Type":"Pass"}}}]},
		"Inner":{"Type":"Map","End":true,"Iterator":{"StartAt":"C","States":{"C":{` + ecsTaskState + `}}}}}}}}}`
	l := &log{}
	started := l.add(l.enter(0, "Map", "Outer"), types.HistoryEventTypeMapStateStarted, nil)
	branches := make([]int64, 2)
	for i := range branches {
		both := l.add(l.enter(l.add(started, types.HistoryEventTypeMapIterationStarted, nil), "Parallel", "Both"), types.HistoryEventTypeParallelStateStarted, nil)
		branches[i] = l.ecs(both, "A", fmt.Sprint("a", i))
		l.exit(l.enter(both, "Pass", "B"), "Pass", "B")
	}
	var end int64
	for i, id := range branches {
		id = l.exit(l.succeed(id, taskJSON(fmt.Sprint("a", i), "")), "Task", "A")
		id = l.exit(l.add(id, types.HistoryEventTypeParallelStateSucceeded, nil), "Parallel", "Both")
		id = l.add(l.add(l.enter(id, "Map", "Inner"), types.HistoryEventTypeMapStateStarted, nil), types.HistoryEventTypeMapIterationStarted, nil)
		id = l.exit(l.succeed(l.ecs(id, "C", fmt.Sprint("c", i)), ""), "Task", "C")
		id = l.add(l.add(id, types.HistoryEventTypeMapIterationSucceeded, nil), types.HistoryEventTypeMapStateSucceeded, nil)
		end = l.add(l.exit(id, "Map", "Inner"), types.HistoryEventTypeMapIterationSucceeded, nil)
	}
	id := l.exit(l.add(end, types.HistoryEventTypeMapStateSucceeded, nil), "Map", "Outer")
	l.exit(l.enter(id, "Pass", "Last"), "Pass", "Last")
	e := f.run(runARN+"1", types.ExecutionStatusSucceeded, l)

	want(t, f.tasks(t, e), TaskSummary{Total: 4, Steps: []StepTasks{{"A", TaskCounts{Succeeded: 2}}, {"C", TaskCounts{Succeeded: 2}}}})
	_, steps := f.detail(t, e)
	for name, runs := range map[string]int{"Outer": 1, "Both": 2, "A": 2, "B": 2, "Inner": 2, "C": 2, "Last": 1} {
		if s := steps[name]; s.Status != StepSucceeded || s.Runs != runs || s.Stopped == nil {
			t.Errorf("%s = %+v, want %d successful runs", name, s, runs)
		}
	}
	for name, next := range map[string][]string{"Outer": {"Last"}, "Both": {"Inner"}, "A": {}, "B": {}, "Inner": {}, "C": {}, "Last": {}} {
		if got := steps[name].Next; !slices.Equal(got, next) {
			t.Errorf("%s was followed by %q, want %q", name, got, next)
		}
	}
	if outer, last := steps["Outer"], steps["Last"]; outer.Stopped.After(*last.Started) {
		t.Errorf("Outer stopped at %v, after Last started at %v", outer.Stopped, last.Started)
	}
}

func TestDistributedMap(t *testing.T) {
	f := newFixture(t)
	f.aws.definitions[machineARN] = `{"StartAt":"Batches","States":{"Batches":{"Type":"Map","End":true,"ItemProcessor":{
		"ProcessorConfig":{"Mode":"DISTRIBUTED","ExecutionType":"STANDARD"},"StartAt":"Transform","States":{"Transform":{` + ecsTaskState + `,"End":true}}}}}}`
	f.aws.mapRuns[mapRunARN] = &types.MapRunExecutionCounts{Total: 1240, Pending: 428, Succeeded: 806, Failed: 1, TimedOut: 1, Aborted: 4}
	l := &log{}
	id := l.add(l.enter(0, "Map", "Batches"), types.HistoryEventTypeMapStateStarted, nil)
	id = l.add(id, types.HistoryEventTypeMapRunStarted, func(e *types.HistoryEvent) {
		e.MapRunStartedEventDetails = &types.MapRunStartedEventDetails{MapRunArn: aws.String(mapRunARN)}
	})
	id = l.add(id, types.HistoryEventTypeMapRunFailed, func(e *types.HistoryEvent) {
		e.MapRunFailedEventDetails = &types.MapRunFailedEventDetails{Error: aws.String("States.ExceedToleratedFailureThreshold")}
	})
	l.add(id, types.HistoryEventTypeMapStateFailed, nil)
	e := f.run(runARN+"1", types.ExecutionStatusFailed, l)

	counts := TaskCounts{Succeeded: 806, Failed: 2, Aborted: 4}
	want(t, f.tasks(t, e), TaskSummary{Total: 812, Steps: []StepTasks{{"Transform", counts}}})
	_, steps := f.detail(t, e)
	if s := steps["Transform"]; s.Status != StepFailed || s.Counts != counts || s.Runs != 812 {
		t.Errorf("Transform = %+v", s)
	}
	if s := steps["Batches"]; s.Status != StepFailed || s.Error != "States.ExceedToleratedFailureThreshold" || s.MapRun.Pending != 428 {
		t.Errorf("Batches = %+v", s)
	}

	// A child execution shows only the inside of the Map.
	child := "arn:aws:states:eu-central-1:111122223333:execution:orders/batches:c1"
	l = &log{}
	l.exit(l.succeed(l.ecs(0, "Transform", "1"), ""), "Task", "Transform")
	f.run(child, types.ExecutionStatusSucceeded, l)
	f.aws.executions[child].MapRunArn = aws.String(mapRunARN)
	detail, steps := f.detail(t, Execution{ARN: child})
	if detail.StateMachine != machineARN || detail.MapRun != mapRunARN || len(steps) != 1 || steps["Transform"].Status != StepSucceeded {
		t.Errorf("child = %+v", detail)
	}

	// The definition has changed since then.
	f.aws.definitions[machineARN] = `{"StartAt":"New","States":{"New":{"Type":"Pass"}}}`
	f.Service = f.open(t, filepath.Join(t.TempDir(), "filters.json"))
	want(t, f.tasks(t, e), TaskSummary{Approximate: true, ExecutionsApproximate: true})
}

func TestStartedWithTheSDK(t *testing.T) {
	f := newFixture(t)
	childRun := "arn:aws:states:eu-central-1:111122223333:execution:child:1"
	f.run(childRun, types.ExecutionStatusFailed, &log{})
	l := &log{}
	l.exit(l.succeed(l.schedule(l.enter(0, "Task", "Go"), "aws-sdk:sfn", "startExecution"), `{"ExecutionArn":"`+childRun+`"}`), "Task", "Go")
	want(t, f.tasks(t, f.run(runARN+"1", types.ExecutionStatusSucceeded, l)),
		TaskSummary{ExecutionTotal: 1, Executions: []StepTasks{{"Go", TaskCounts{Failed: 1}}}})
	if s, a := parseResource("arn:aws:states:::aws-sdk:sfn:startExecution"); !startsExecution(s, a) {
		t.Errorf("service %q, action %q do not start an execution", s, a)
	}
}

// Each child execution of the Map starts another state machine.
func TestDistributedMapStartsExecutions(t *testing.T) {
	for name, test := range map[string]struct {
		action string
		first  string
		counts TaskCounts
		approx bool
	}{
		"waits":         {"startExecution.sync:2", "Update", TaskCounts{Succeeded: 48, Failed: 2}, false},
		"does not wait": {"startExecution", "Update", TaskCounts{Started: 48, Failed: 2}, false},
		"second step":   {"startExecution", "Prepare", TaskCounts{Started: 48, Failed: 2}, true},
	} {
		f := newFixture(t)
		f.aws.definitions[machineARN] = `{"StartAt":"Run","States":{"Run":{"Type":"Map","End":true,"ItemProcessor":{"ProcessorConfig":{"Mode":"DISTRIBUTED"},
			"StartAt":"` + test.first + `","States":{"Prepare":{"Type":"Pass","Next":"Update"},"Update":{"Type":"Task","Resource":"arn:aws:states:::states:` + test.action + `","End":true}}}}}}`
		f.aws.mapRuns[mapRunARN] = &types.MapRunExecutionCounts{Total: 50, Succeeded: 48, Failed: 2}
		l := &log{}
		l.add(l.add(l.enter(0, "Map", "Run"), types.HistoryEventTypeMapStateStarted, nil), types.HistoryEventTypeMapRunStarted, func(e *types.HistoryEvent) {
			e.MapRunStartedEventDetails = &types.MapRunStartedEventDetails{MapRunArn: aws.String(mapRunARN)}
		})
		e := f.run(runARN+"1", types.ExecutionStatusFailed, l)
		t.Run(name, func(t *testing.T) {
			// Whether the started state machines run tasks is unknown.
			want(t, f.tasks(t, e), TaskSummary{Approximate: true, ExecutionTotal: 50, ExecutionsApproximate: test.approx,
				Executions: []StepTasks{{"Update", test.counts}}})
			if _, steps := f.detail(t, e); steps["Update"].ExecutionCounts != test.counts {
				t.Errorf("Update = %+v", steps["Update"])
			}
		})
	}
}

func TestStartedExecutionsCount(t *testing.T) {
	f := newFixture(t)
	inner := &log{}
	inner.exit(inner.succeed(inner.ecs(inner.exit(inner.succeed(inner.ecs(0, "A", "1"), ""), "Task", "A"), "B", "2"), ""), "Task", "B")
	childRun := "arn:aws:states:eu-central-1:111122223333:execution:child:1"
	f.run(childRun, types.ExecutionStatusSucceeded, inner)

	outer := &log{}
	id := outer.submit(outer.schedule(outer.enter(0, "Task", "Export"), "states", "startExecution.sync:2"), `{"ExecutionArn":"`+childRun+`"}`)
	outer.exit(outer.succeed(id, `{"ExecutionArn":"`+childRun+`","Status":"SUCCEEDED"}`), "Task", "Export")
	want(t, f.tasks(t, f.run(runARN+"1", types.ExecutionStatusSucceeded, outer)),
		TaskSummary{Total: 2, Steps: []StepTasks{{"Export", TaskCounts{Succeeded: 2}}}, ExecutionTotal: 1, Executions: []StepTasks{{"Export", TaskCounts{Succeeded: 1}}}})

	delete(f.aws.executions, childRun) // too old
	want(t, f.tasks(t, f.run(runARN+"2", types.ExecutionStatusSucceeded, outer)),
		TaskSummary{Approximate: true, ExecutionTotal: 1, Executions: []StepTasks{{"Export", TaskCounts{Started: 1}}}})
}

// The first execution is over, but the one it started is not.
func TestStartedExecutionStillRuns(t *testing.T) {
	f := newFixture(t)
	childRun := "arn:aws:states:eu-central-1:111122223333:execution:child:1"
	inner := &log{}
	id := inner.ecs(0, "A", "1")
	f.run(childRun, types.ExecutionStatusRunning, inner)
	outer := &log{}
	outer.exit(outer.succeed(outer.schedule(outer.enter(0, "Task", "Fire"), "states", "startExecution"), `{"ExecutionArn":"`+childRun+`"}`), "Task", "Fire")
	e := f.run(runARN+"1", types.ExecutionStatusSucceeded, outer)
	want(t, f.tasks(t, e), TaskSummary{Total: 1, Steps: []StepTasks{{"Fire", TaskCounts{Running: 1}}}, ExecutionTotal: 1, Executions: []StepTasks{{"Fire", TaskCounts{Running: 1}}}})

	inner.exit(inner.succeed(id, ""), "Task", "A")
	f.run(childRun, types.ExecutionStatusSucceeded, inner)
	want(t, f.tasks(t, e), TaskSummary{Total: 1, Steps: []StepTasks{{"Fire", TaskCounts{Succeeded: 1}}}, ExecutionTotal: 1, Executions: []StepTasks{{"Fire", TaskCounts{Succeeded: 1}}}})
}

func TestStartedExecutionsMayFormALoop(t *testing.T) {
	f := newFixture(t)
	l := &log{}
	l.succeed(l.schedule(l.enter(0, "Task", "Again"), "states", "startExecution"), `{"ExecutionArn":"`+runARN+`1"}`)
	if got := f.tasks(t, f.run(runARN+"1", types.ExecutionStatusSucceeded, l)); !got.Approximate {
		t.Errorf("summary = %+v", got)
	}
}

func TestSummariesOfFinishedExecutionsAreKept(t *testing.T) {
	f := newFixture(t)
	l := &log{}
	l.exit(l.succeed(l.ecs(0, "Work", "1"), ""), "Task", "Work")
	done, running := f.run(runARN+"1", types.ExecutionStatusSucceeded, l), f.run(runARN+"2", types.ExecutionStatusRunning, l)
	f.tasks(t, done)
	before := f.aws.calls["GetExecutionHistory"]
	f.tasks(t, done)
	if got := f.aws.calls["GetExecutionHistory"]; got != before {
		t.Error("read the history of a finished execution twice")
	}
	f.tasks(t, running)
	f.tasks(t, running)
	if got := f.aws.calls["GetExecutionHistory"]; got != 3*before {
		t.Errorf("%d calls, want %d", got, 3*before)
	}
	done.Redrives++
	f.tasks(t, done)
	if got := f.aws.calls["GetExecutionHistory"]; got != 4*before {
		t.Error("a redrive did not read the history again")
	}
}

func TestStateMachines(t *testing.T) {
	f := newFixture(t)
	got, err := f.StateMachines(t.Context(), "dev")
	if err != nil || len(got) != 2 || got[0].Name != "Apple" || got[1].Name != "zebra" {
		t.Errorf("StateMachines = %+v, %v, want the two Standard ones by name", got, err)
	}
	if _, err := f.StateMachines(t.Context(), "prod"); err == nil {
		t.Error("no error without a sign-in")
	}
	f.aws.err = errors.New("AccessDeniedException")
	if _, err := f.StateMachines(t.Context(), "dev"); err == nil {
		t.Error("no error without permission")
	}
}

func TestExecutions(t *testing.T) {
	f := newFixture(t)
	for i := range 5 {
		status := types.ExecutionStatusSucceeded
		if i == 3 {
			status = types.ExecutionStatusFailed
		}
		f.aws.list = append(f.aws.list, types.ExecutionListItem{
			ExecutionArn: aws.String(fmt.Sprint(runARN, i)), Name: aws.String(fmt.Sprint(i)), Status: status,
			StartDate: aws.Time(start.Add(-time.Duration(i) * time.Hour)),
		})
	}
	var until *time.Time
	list := func(status types.ExecutionStatus, since time.Time) (names string) {
		for next, more := "", true; more; more = next != "" {
			page, err := f.Executions(t.Context(), "dev", machineARN, status, since, until, next)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range page.Executions {
				names += e.Name
			}
			next = page.Next
		}
		return names
	}
	if got := list("", start.Add(-24*time.Hour)); got != "01234" {
		t.Errorf("all = %q", got)
	}
	if got := list("", start.Add(-2*time.Hour)); got != "012" {
		t.Errorf("last two hours = %q", got)
	}
	if got := list(types.ExecutionStatusFailed, start.Add(-24*time.Hour)); got != "3" {
		t.Errorf("failed = %q", got)
	}
	until = aws.Time(start.Add(-3 * time.Hour)) // skips the whole first page
	if got := list("", start.Add(-4*time.Hour)); got != "34" {
		t.Errorf("between four and three hours ago = %q", got)
	}
}

func TestFilterSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "filters.json")
	f := newFixture(t)
	s := f.open(t, path)
	fresh := Filter{Statuses: []types.ExecutionStatus{}, Hours: 24, Tasks: PresenceAny, Subs: PresenceAny}
	if got := s.Filter("dev", machineARN); !reflect.DeepEqual(got, fresh) {
		t.Errorf("default = %+v, want %+v", got, fresh)
	}
	chosen := Filter{Statuses: []types.ExecutionStatus{types.ExecutionStatusFailed}, Hours: 336, Tasks: PresenceWith, Subs: PresenceWithout, Search: "x", From: aws.Time(start), To: aws.Time(start.Add(time.Hour))}
	if err := s.SaveFilter("dev", machineARN, chosen); err != nil {
		t.Fatal(err)
	}
	s = f.open(t, path)
	if got := s.Filter("dev", machineARN); !reflect.DeepEqual(got, chosen) {
		t.Errorf("after restart = %+v, want %+v", got, chosen)
	}
	for _, other := range [][2]string{{"prod", machineARN}, {"dev", childARN}} {
		if got := s.Filter(other[0], other[1]); !reflect.DeepEqual(got, fresh) {
			t.Errorf("filter of %q = %+v, want the default", other, got)
		}
	}
	data, _ := json.Marshal(map[string]any{"dev|" + machineARN: map[string]any{"statuses": []string{"ODD", "FAILED", "FAILED"}, "hours": -1, "tasks": "?", "subs": "?", "from": start, "to": start.Add(-time.Hour)}})
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := f.open(t, path).Filter("dev", machineARN); len(got.Statuses) != 1 || got.Hours != 24 || got.Tasks != PresenceAny || got.Subs != PresenceAny || got.From != nil || got.To != nil {
		t.Errorf("odd values = %+v", got)
	}
}

func TestFindExecution(t *testing.T) {
	f := newFixture(t)
	f.aws.executions = map[string]*sfn.DescribeExecutionOutput{"z:42": {}}
	for name, want := range map[string]string{"42": "z:42", "43": ""} {
		if got, err := f.FindExecution(t.Context(), "dev", name); err != nil || got != want {
			t.Errorf("FindExecution(%s) = %q, %v, want %q", name, got, err, want)
		}
	}
	f.aws.unreadable = "a:42"
	if got, err := f.FindExecution(t.Context(), "dev", "42"); err != nil || got != "z:42" {
		t.Errorf("with an unreadable state machine: %q, %v", got, err)
	}
	f.aws.unreadable = "a:43"
	if _, err := f.FindExecution(t.Context(), "dev", "43"); err == nil {
		t.Error("the execution may be in the unreadable state machine")
	}
	f.aws.err = errors.New("throttled")
	if _, err := f.FindExecution(t.Context(), "dev", "42"); err == nil {
		t.Error("an error must not look like a missing execution")
	}
}
