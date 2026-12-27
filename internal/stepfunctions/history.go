package stepfunctions

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sfn/types"
)

// visit is one run of a state. In a Map or a loop, a state has several.
type visit struct {
	state           string
	next            string // the state that followed, in the same flow
	entered, exited time.Time
	// ended is when a failure ended the state without leaving it.
	ended time.Time
	// failed is true while the last attempt has failed.
	failed       bool
	aborted      bool
	error, cause string
	calls        []*call
	mapRun       string // ARN, for a distributed Map
	input        string
	output       string
	kind         types.HistoryEventType
}

// call is one attempt of a Task.
type call struct {
	service, action string
	scheduled       time.Time
	ended           time.Time
	failed          bool
	succeeded       bool
	tasks           []Task
	executions      []string // ARNs of started executions
	invocation      *Invocation
}

// waits reports whether the call lasts as long as the job it has started.
func (c *call) waits() bool { return strings.Contains(c.action, ".") }

// Task is an ECS task started by a step.
type Task struct {
	ARN        string     `json:"arn"`
	Cluster    string     `json:"cluster"`
	Definition string     `json:"definition"`
	State      TaskState  `json:"state"`
	Started    time.Time  `json:"started"`
	Stopped    *time.Time `json:"stopped"`
	// Reason is why ECS stopped the task.
	Reason     string      `json:"reason"`
	Containers []Container `json:"containers"`
	// Run says which run of the step started the task, as in StepData.
	Run int `json:"run"`
	// Input and Output are the beginning of what went into that run and what came
	// out. StepData has all of it.
	Input  string `json:"input"`
	Output string `json:"output"`
}

// Container is a container of an ECS task that has ended.
type Container struct {
	Name     string `json:"name"`
	ExitCode *int   `json:"exitCode"`
	Reason   string `json:"reason"`
}

// TaskState is the result of an ECS task, as far as the execution knows it.
type TaskState string

const (
	TaskRunning   TaskState = "running"
	TaskSucceeded TaskState = "succeeded"
	TaskFailed    TaskState = "failed"
	TaskAborted   TaskState = "aborted" // the execution ended first
	TaskStarted   TaskState = "started" // the execution did not wait for it
)

// analyse turns the history of an execution into the visits of its states. If
// the execution has finished, everything still open was aborted.
func analyse(events []types.HistoryEvent, finished bool) []*visit {
	visits := follow(events).visits
	for _, v := range visits {
		v.close(finished)
	}
	return visits
}

// replay follows the events of an execution. The branches of Map and Parallel
// states are mixed in the history. What belongs together is only visible from
// the previous event that each one names.
type replay struct {
	visits   []*visit
	owner    map[int64]*visit  // the visit an event belongs to, by event ID
	previous map[*visit]*visit // the visit that surrounds or precedes another
}

// follow replays all events in their order.
func follow(events []types.HistoryEvent) *replay {
	r := &replay{owner: make(map[int64]*visit, len(events)), previous: map[*visit]*visit{}}
	for i := range events {
		r.owner[events[i].Id] = r.play(&events[i])
	}
	return r
}

// play applies an event and returns the visit it belongs to, if any.
func (r *replay) play(event *types.HistoryEvent) *visit {
	v, at := r.owner[event.PreviousEventId], aws.ToTime(event.Timestamp)
	if d := event.StateEnteredEventDetails; d != nil {
		entered := r.enter(aws.ToString(d.Name), event.Type, at, v)
		entered.input = aws.ToString(d.Input)
		return entered
	}
	if d := event.StateExitedEventDetails; d != nil {
		exited := r.exit(aws.ToString(d.Name), at, v)
		if exited != nil {
			exited.output = aws.ToString(d.Output)
		}
		return exited
	}
	if kind := surrounding(event.Type); kind != "" {
		v = r.around(kind, v)
	}
	if v != nil {
		v.apply(event, at)
	}
	return v
}

func (r *replay) enter(state string, kind types.HistoryEventType, at time.Time, before *visit) *visit {
	entered := &visit{state: state, entered: at, kind: kind}
	r.visits = append(r.visits, entered)
	r.previous[entered] = before
	// Otherwise before is a Map or Parallel state around the new one.
	if before != nil && !before.exited.IsZero() {
		before.next = state
	}
	if kind == types.HistoryEventTypeFailStateEntered {
		entered.failed, entered.exited = true, at
	}
	return entered
}

// exit starts at last, because the exit of a Map follows an event inside of it.
func (r *replay) exit(state string, at time.Time, last *visit) *visit {
	v := last
	for v != nil && v.state != state {
		v = r.previous[v]
	}
	if v != nil {
		v.exited = at
	}
	return v
}

// around returns the Map or Parallel state that v is in, or v itself. One that
// has been exited is inside of the right one.
func (r *replay) around(kind string, v *visit) *visit {
	for v != nil && (!strings.HasPrefix(string(v.kind), kind) || !v.exited.IsZero()) {
		v = r.previous[v]
	}
	return v
}

// close settles what the history leaves open at its end.
func (v *visit) close(finished bool) {
	switch {
	case !v.exited.IsZero():
	case !finished:
		v.failed = false // it may be about to try again
	case !v.failed:
		v.aborted = true
	case len(v.calls) > 0:
		v.ended = v.calls[len(v.calls)-1].ended
	}
	for _, c := range v.calls {
		c.setStates(v.aborted)
	}
}

// surrounding returns the kind of state an event belongs to if it can follow
// the events of states inside of it.
func surrounding(t types.HistoryEventType) string {
	switch name := string(t); {
	case strings.HasPrefix(name, "MapState"), strings.HasPrefix(name, "MapIteration"), strings.HasPrefix(name, "MapRun"):
		return "MapState"
	case strings.HasPrefix(name, "ParallelState"):
		return "ParallelState"
	}
	return ""
}

func (v *visit) apply(event *types.HistoryEvent, at time.Time) {
	if d := event.MapRunStartedEventDetails; d != nil {
		v.mapRun = aws.ToString(d.MapRunArn)
	}
	switch event.Type {
	case types.HistoryEventTypeTaskScheduled, types.HistoryEventTypeLambdaFunctionScheduled, types.HistoryEventTypeActivityScheduled:
		v.schedule(event, at)
	case types.HistoryEventTypeTaskSubmitted:
		if d := event.TaskSubmittedEventDetails; d != nil && len(v.calls) > 0 {
			v.lastCall().read(aws.ToString(d.Output))
			v.lastCall().answered(aws.ToString(d.Output), at)
		}
	case types.HistoryEventTypeTaskSucceeded, types.HistoryEventTypeLambdaFunctionSucceeded, types.HistoryEventTypeActivitySucceeded:
		v.succeed(event.TaskSucceededEventDetails, at)
	case types.HistoryEventTypeTaskStateAborted, types.HistoryEventTypeMapStateAborted, types.HistoryEventTypeParallelStateAborted,
		types.HistoryEventTypeWaitStateAborted:
		v.aborted, v.exited = true, at
	default:
		if message, cause, ok := failure(event); ok {
			v.fail(message, cause, at)
		}
	}
}

func (v *visit) lastCall() *call { return v.calls[len(v.calls)-1] }

// schedule begins an attempt. The details are missing for Lambda functions
// called by their ARN, and for activities.
func (v *visit) schedule(event *types.HistoryEvent, at time.Time) {
	c := &call{scheduled: at, invocation: newInvocation(event, at)}
	if d := event.TaskScheduledEventDetails; d != nil {
		c.service = strings.TrimPrefix(aws.ToString(d.ResourceType), "aws-sdk:")
		c.action = aws.ToString(d.Resource)
	}
	v.calls = append(v.calls, c)
	v.failed, v.error, v.cause = false, "", ""
}

func (v *visit) succeed(d *types.TaskSucceededEventDetails, at time.Time) {
	if len(v.calls) == 0 {
		return
	}
	c := v.lastCall()
	c.succeeded, c.ended = true, at
	output := ""
	if d != nil {
		output = aws.ToString(d.Output)
	}
	c.read(output)
	c.answered(output, at)
}

// answered passes on what a Lambda function has returned.
func (c *call) answered(output string, at time.Time) {
	if c.invocation != nil {
		c.invocation.answered(output, at)
	}
}

func (v *visit) fail(message, cause string, at time.Time) {
	v.failed = true
	if message != "" || cause != "" { // the end of a Map has no details
		v.error, v.cause = message, cause
	}
	if len(v.calls) == 0 || v.lastCall().succeeded {
		return
	}
	c := v.lastCall()
	c.failed, c.ended = true, at
	c.read(cause)
	if c.invocation != nil {
		c.invocation.failed(cause, at)
	}
}

// failure returns the error of an event that reports one. Failed iterations are
// left out, the Map may tolerate them.
func failure(e *types.HistoryEvent) (message, cause string, ok bool) {
	switch {
	case e.TaskFailedEventDetails != nil:
		return aws.ToString(e.TaskFailedEventDetails.Error), aws.ToString(e.TaskFailedEventDetails.Cause), true
	case e.TaskTimedOutEventDetails != nil:
		return aws.ToString(e.TaskTimedOutEventDetails.Error), aws.ToString(e.TaskTimedOutEventDetails.Cause), true
	case e.TaskSubmitFailedEventDetails != nil:
		return aws.ToString(e.TaskSubmitFailedEventDetails.Error), aws.ToString(e.TaskSubmitFailedEventDetails.Cause), true
	case e.TaskStartFailedEventDetails != nil:
		return aws.ToString(e.TaskStartFailedEventDetails.Error), aws.ToString(e.TaskStartFailedEventDetails.Cause), true
	case e.LambdaFunctionFailedEventDetails != nil:
		return aws.ToString(e.LambdaFunctionFailedEventDetails.Error), aws.ToString(e.LambdaFunctionFailedEventDetails.Cause), true
	case e.LambdaFunctionTimedOutEventDetails != nil:
		return aws.ToString(e.LambdaFunctionTimedOutEventDetails.Error), aws.ToString(e.LambdaFunctionTimedOutEventDetails.Cause), true
	case e.LambdaFunctionScheduleFailedEventDetails != nil:
		d := e.LambdaFunctionScheduleFailedEventDetails
		return aws.ToString(d.Error), aws.ToString(d.Cause), true
	case e.LambdaFunctionStartFailedEventDetails != nil:
		return aws.ToString(e.LambdaFunctionStartFailedEventDetails.Error), aws.ToString(e.LambdaFunctionStartFailedEventDetails.Cause), true
	case e.ActivityFailedEventDetails != nil:
		return aws.ToString(e.ActivityFailedEventDetails.Error), aws.ToString(e.ActivityFailedEventDetails.Cause), true
	case e.ActivityTimedOutEventDetails != nil:
		return aws.ToString(e.ActivityTimedOutEventDetails.Error), aws.ToString(e.ActivityTimedOutEventDetails.Cause), true
	case e.ActivityScheduleFailedEventDetails != nil:
		return aws.ToString(e.ActivityScheduleFailedEventDetails.Error), aws.ToString(e.ActivityScheduleFailedEventDetails.Cause), true
	case e.MapRunFailedEventDetails != nil:
		return aws.ToString(e.MapRunFailedEventDetails.Error), aws.ToString(e.MapRunFailedEventDetails.Cause), true
	case e.EvaluationFailedEventDetails != nil:
		return aws.ToString(e.EvaluationFailedEventDetails.Error), aws.ToString(e.EvaluationFailedEventDetails.Cause), true
	case e.Type == types.HistoryEventTypeMapStateFailed, e.Type == types.HistoryEventTypeParallelStateFailed:
		return "", "", true
	}
	return "", "", false
}

// read takes the ECS tasks or executions from what a service has returned.
// Later answers know more about the same task.
func (c *call) read(output string) {
	switch {
	case c.service == "ecs" && strings.HasPrefix(c.action, "runTask"):
		var response struct {
			Tasks []ecsTask
			ecsTask
		}
		if json.Unmarshal([]byte(output), &response) != nil {
			return
		}
		found := response.Tasks
		if response.TaskArn != "" {
			found = append(found, response.ecsTask)
		}
		for _, t := range found {
			c.add(t)
		}
	case startsExecution(c.service, c.action):
		var response struct{ ExecutionArn string }
		if json.Unmarshal([]byte(output), &response) == nil && response.ExecutionArn != "" && len(c.executions) == 0 {
			c.executions = []string{response.ExecutionArn}
		}
	}
}

// ecsTask is a task as the ECS API describes it.
type ecsTask struct {
	TaskArn           string
	ClusterArn        string
	TaskDefinitionArn string
	StoppedReason     string
	Containers        []struct {
		Name     string
		ExitCode *int
		Reason   string
	}
}

func (c *call) add(t ecsTask) {
	task := Task{
		ARN: t.TaskArn, Cluster: afterSlash(t.ClusterArn), Definition: afterSlash(t.TaskDefinitionArn),
		Started: c.scheduled, Reason: t.StoppedReason, Containers: []Container{},
	}
	for _, container := range t.Containers {
		if container.ExitCode != nil || container.Reason != "" {
			task.Containers = append(task.Containers, Container(container))
		}
	}
	for i := range c.tasks {
		if c.tasks[i].ARN == task.ARN {
			c.tasks[i] = task
			return
		}
	}
	c.tasks = append(c.tasks, task)
}

func (c *call) setStates(aborted bool) {
	if c.invocation != nil {
		c.invocation.close(aborted)
	}
	for i := range c.tasks {
		t := &c.tasks[i]
		switch {
		case !c.waits() && c.succeeded:
			t.State = TaskStarted
			continue
		case c.succeeded:
			t.State = TaskSucceeded
		case c.failed:
			t.State = TaskFailed
		case aborted:
			t.State = TaskAborted
			continue
		default:
			t.State = TaskRunning
			continue
		}
		ended := c.ended
		t.Stopped = &ended
	}
}

func afterSlash(arn string) string { return arn[strings.LastIndex(arn, "/")+1:] }
