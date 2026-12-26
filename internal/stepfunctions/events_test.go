package stepfunctions

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sfn/types"
)

// withData returns the history of a step that runs twice and fails the second
// time, with inputs and outputs.
func withData() *log {
	l := &log{}
	id := l.add(0, types.HistoryEventTypeExecutionStarted, func(e *types.HistoryEvent) {
		e.ExecutionStartedEventDetails = &types.ExecutionStartedEventDetails{Input: aws.String(`{"day":1}`)}
	})
	id = l.enter(id, "Task", "Work")
	l.events[id-1].StateEnteredEventDetails.Input = aws.String(`{"try":1}`)
	id = l.exit(l.succeed(l.schedule(id, "ecs", "runTask.sync"), ""), "Task", "Work")
	l.events[id-1].StateExitedEventDetails.Output = aws.String(`{"done":true}`)
	id = l.enter(id, "Task", "Work")
	l.events[id-1].StateEnteredEventDetails.Input = aws.String(`{"try":2}`)
	id = l.fail(l.schedule(id, "ecs", "runTask.sync"), `{"ExitCode":1}`)
	l.add(id, types.HistoryEventTypeExecutionFailed, func(e *types.HistoryEvent) {
		e.ExecutionFailedEventDetails = &types.ExecutionFailedEventDetails{Error: aws.String("States.TaskFailed"), Cause: aws.String("no")}
	})
	return l
}

func TestStepData(t *testing.T) {
	f := newFixture(t)
	arn := f.run(runARN+"1", types.ExecutionStatusFailed, withData()).ARN
	for name, test := range map[string]struct {
		step string
		run  int
		want Data
	}{
		"execution": {"", 0, Data{Input: `{"day":1}`, Error: "States.TaskFailed", Cause: "no", Runs: 1}},
		"first run": {"Work", 0, Data{Input: `{"try":1}`, Output: `{"done":true}`, Runs: 2}},
		"failed":    {"Work", MostRelevantRun, Data{Input: `{"try":2}`, Error: "States.TaskFailed", Cause: `{"ExitCode":1}`, Run: 1, Runs: 2}},
	} {
		if got, err := f.StepData(t.Context(), "dev", arn, test.step, test.run); err != nil || !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s: %+v, %v, want %+v", name, got, err, test.want)
		}
	}
	if got, err := f.StepData(t.Context(), "dev", arn, "Other", 0); err != nil || got.Runs != 0 {
		t.Errorf("a step that never ran: %+v, %v", got, err)
	}
	if _, err := f.StepData(t.Context(), "dev", arn, "Work", 2); err == nil {
		t.Error("no error for a missing run")
	}
}

func TestExecutionInput(t *testing.T) {
	f := newFixture(t)
	arn := f.run(runARN+"1", types.ExecutionStatusSucceeded, withData()).ARN
	if got, err := f.ExecutionInput(t.Context(), "dev", arn); err != nil || got != `{"day":1}` {
		t.Errorf("input = %q, %v", got, err)
	}
	if n := f.aws.calls["GetExecutionHistory"]; n != 1 {
		t.Errorf("read %d pages of the history, want 1", n)
	}
	if _, err := f.ExecutionInput(t.Context(), "prod", arn); err == nil {
		t.Error("answered for a stage that is not signed in")
	}
	f.aws.err = errors.New("throttled")
	if _, err := f.ExecutionInput(t.Context(), "dev", arn); err == nil {
		t.Error("an error must not look like an empty input")
	}
}

func TestInputsArePaced(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		arn := f.run(runARN+"1", types.ExecutionStatusSucceeded, withData()).ARN
		began := time.Now()
		read := func(count int) time.Duration {
			for range count {
				if _, err := f.ExecutionInput(t.Context(), "dev", arn); err != nil {
					t.Fatal(err)
				}
			}
			return time.Since(began).Round(time.Second)
		}
		if waited := read(inputBurst); waited != 0 {
			t.Errorf("the first inputs took %v", waited)
		}
		if waited := read(3 * inputsPerSecond); waited != 3*time.Second {
			t.Errorf("more inputs took %v, want 3s", waited)
		}
	})
}

func TestDataOfTasks(t *testing.T) {
	f := newFixture(t)
	f.aws.definitions[machineARN] = `{"StartAt":"Work","States":{"Work":{` + ecsTaskState + `,"End":true}}}`
	long := `{"text":"` + strings.Repeat("ä", previewLength) + `"}`
	l := &log{}
	id := l.enter(0, "Task", "Work")
	l.events[id-1].StateEnteredEventDetails.Input = aws.String(`{"try":1}`)
	id = l.fail(l.schedule(id, "ecs", "runTask.sync"), taskJSON("1", ""))
	id = l.exit(l.succeed(l.schedule(id, "ecs", "runTask.sync"), taskJSON("2", "")), "Task", "Work")
	l.events[id-1].StateExitedEventDetails.Output = aws.String(`{"done":true}`)
	id = l.enter(id, "Task", "Work")
	l.events[id-1].StateEnteredEventDetails.Input = &long
	l.submit(l.schedule(id, "ecs", "runTask.sync"), `{"Tasks":[`+taskJSON("3", "")+`]}`)
	e := f.run(runARN+"1", types.ExecutionStatusRunning, l)

	_, steps := f.detail(t, e)
	tasks := steps["Work"].Tasks
	if len(tasks) != 3 {
		t.Fatalf("tasks = %+v", tasks)
	}
	if first := tasks[0]; first.Run != 0 || first.Input != `{"try":1}` || first.Output != "" {
		t.Errorf("failed attempt = %+v", first)
	}
	if second := tasks[1]; second.Run != 0 || second.Input != `{"try":1}` || second.Output != `{"done":true}` {
		t.Errorf("successful attempt = %+v", second)
	}
	third := tasks[2]
	if third.Run != 1 || third.Output != "" || len(third.Input) != previewLength-1 || !strings.HasPrefix(long, third.Input) {
		t.Errorf("second run = %+v", third)
	}
	if data, err := f.StepData(t.Context(), "dev", e.ARN, "Work", third.Run); err != nil || data.Input != long {
		t.Errorf("data of the second run = %+v, %v", data, err)
	}
}

func TestEvents(t *testing.T) {
	f := newFixture(t)
	arn := f.run(runARN+"1", types.ExecutionStatusFailed, withData()).ARN
	events, err := f.Events(t.Context(), "dev", arn)
	if err != nil {
		t.Fatal(err)
	}
	first, failed, last := events[0], events[len(events)-2], events[len(events)-1]
	if first.Step != "" || first.Failed || first.ID != 1 || first.Time.IsZero() {
		t.Errorf("first event = %+v", first)
	}
	if failed.Step != "Work" || !failed.Failed || last.Step != "" || !last.Failed {
		t.Errorf("last events = %+v, %+v", failed, last)
	}

	details, err := f.EventDetails(t.Context(), "dev", arn, failed.ID)
	if want := `{"Cause":{"ExitCode":1},"Error":"States.TaskFailed"}`; err != nil || details != want {
		t.Errorf("details = %s, %v, want %s", details, err, want)
	}
	if _, err := f.EventDetails(t.Context(), "dev", arn, 99); err == nil {
		t.Error("no error for a missing event")
	}
}

func TestDetailsWithoutContent(t *testing.T) {
	if got, err := details(types.HistoryEvent{Id: 1, Type: types.HistoryEventTypeMapStateSucceeded}); got != "" || err != nil {
		t.Errorf("details = %q, %v", got, err)
	}
	got, err := details(types.HistoryEvent{TaskSucceededEventDetails: &types.TaskSucceededEventDetails{Output: aws.String("[not JSON")}})
	if err != nil || !strings.Contains(got, `"[not JSON"`) {
		t.Errorf("details = %s, %v", got, err)
	}
}

func TestHistoriesAreReadOnce(t *testing.T) {
	f := newFixture(t)
	f.aws.definitions[machineARN] = `{"StartAt":"Work","States":{"Work":{` + ecsTaskState + `,"End":true}}}`
	var arns []string
	for _, id := range []string{"1", "2", "3"} {
		arns = append(arns, f.run(runARN+id, types.ExecutionStatusFailed, withData()).ARN)
	}
	read := func(arn string) int {
		before := f.aws.calls["GetExecutionHistory"]
		if _, err := f.Events(t.Context(), "dev", arn); err != nil {
			t.Fatal(err)
		}
		return f.aws.calls["GetExecutionHistory"] - before
	}
	if _, err := f.Execution(t.Context(), "dev", arns[0]); err != nil {
		t.Fatal(err)
	}
	if read(arns[0]) != 0 {
		t.Error("read the history again after opening the execution")
	}
	if read(arns[1]) == 0 || read(arns[0]) != 0 {
		t.Error("the second history replaced the first")
	}
	if read(arns[2]); read(arns[0]) == 0 {
		t.Error("kept more than two histories")
	}
	if _, err := f.Events(t.Context(), "prod", arns[2]); err == nil {
		t.Error("answered for a stage that is not signed in")
	}
}

func TestHistoryOfRunningExecutionExpires(t *testing.T) {
	long := time.Now().Add(-time.Minute)
	running, finished := &log{}, withData()
	running.enter(0, "Task", "Work")
	for name, test := range map[string]struct {
		entry cachedHistory
		want  bool
	}{
		"just read": {cachedHistory{events: running.events, read: time.Now()}, true},
		"running":   {cachedHistory{events: running.events, read: long}, false},
		"finished":  {cachedHistory{events: finished.events, read: long}, true},
		"empty":     {cachedHistory{read: long}, false},
	} {
		if got := test.entry.current(); got != test.want {
			t.Errorf("%s: current = %v", name, got)
		}
	}
}

func TestRedriveClearsError(t *testing.T) {
	l := withData()
	id := l.add(int64(len(l.events)), types.HistoryEventTypeExecutionRedriven, func(e *types.HistoryEvent) {
		e.ExecutionRedrivenEventDetails = &types.ExecutionRedrivenEventDetails{}
	})
	l.add(id, types.HistoryEventTypeExecutionSucceeded, func(e *types.HistoryEvent) {
		e.ExecutionSucceededEventDetails = &types.ExecutionSucceededEventDetails{Output: aws.String(`{}`)}
	})
	if got, want := executionData(l.events), (Data{Input: `{"day":1}`, Output: `{}`, Runs: 1}); got != want {
		t.Errorf("data = %+v, want %+v", got, want)
	}
}
