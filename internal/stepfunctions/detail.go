package stepfunctions

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sfn"
	"github.com/aws/aws-sdk-go-v2/service/sfn/types"
)

// StepStatus is the state of a step in an execution.
type StepStatus string

const (
	StepWaiting   StepStatus = "waiting" // not started, maybe never
	StepRunning   StepStatus = "running"
	StepSucceeded StepStatus = "succeeded"
	StepFailed    StepStatus = "failed"
	StepAborted   StepStatus = "aborted"
)

// Step is what happened in a state of the flow.
type Step struct {
	Name   string     `json:"name"`
	Status StepStatus `json:"status"`
	// Caught is true for a failed step whose error the state machine handled.
	Caught bool `json:"caught"`
	// Runs is how often the step ran, in iterations or loops.
	Runs int `json:"runs"`
	// Retries is how many attempts there were beyond the first of each run.
	Retries int        `json:"retries"`
	Started *time.Time `json:"started"`
	Stopped *time.Time `json:"stopped"`
	// Next are the steps that followed this one, over all runs.
	Next  []string `json:"next"`
	Error string   `json:"error"`
	Cause string   `json:"cause"`
	// Tasks are the ECS tasks the step started itself. The list is limited, the
	// counts are complete.
	Tasks  []Task     `json:"tasks"`
	Counts TaskCounts `json:"counts"`
	// Executions are the ARNs of executions the step has started. This list is
	// limited too.
	Executions      []string   `json:"executions"`
	ExecutionCounts TaskCounts `json:"executionCounts"`
	// Invocations are the Lambda functions the step has invoked, limited as well.
	Invocations []Invocation `json:"invocations"`
	MapRun      *MapRun      `json:"mapRun"`
}

// MapRun is the run of a distributed Map.
type MapRun struct {
	ARN       string `json:"arn"`
	Total     int    `json:"total"`
	Pending   int    `json:"pending"`
	Running   int    `json:"running"`
	Succeeded int    `json:"succeeded"`
	Failed    int    `json:"failed"`
	TimedOut  int    `json:"timedOut"`
	Aborted   int    `json:"aborted"`
}

// maxListed limits the tasks and executions a step carries to the frontend.
const maxListed = 200

// previewLength is enough to fill a line with the beginning of some data.
const previewLength = 300

// Detail is an execution with everything that happened in it.
type Detail struct {
	Execution    Execution `json:"execution"`
	StateMachine string    `json:"stateMachine"` // ARN
	// MapRun is the ARN of the Map Run that started the execution, if any.
	MapRun string `json:"mapRun"`
	// Redrivable is true if the execution can go on from where it failed.
	Redrivable bool   `json:"redrivable"`
	Error      string `json:"error"`
	Cause      string `json:"cause"`
	Flow       Flow   `json:"flow"`
	// Steps has an entry for every state of the flow, including nested ones.
	Steps   []Step      `json:"steps"`
	Summary TaskSummary `json:"summary"`
}

// Execution returns one execution in detail.
func (s *Service) Execution(ctx context.Context, stageID, arn string) (Detail, error) {
	client, err := s.client(stageID)
	if err != nil {
		return Detail{}, err
	}
	out, err := client.DescribeExecution(ctx, &sfn.DescribeExecutionInput{ExecutionArn: &arn})
	if err != nil {
		return Detail{}, err
	}
	flow, err := executedFlow(ctx, client, arn)
	if err != nil {
		return Detail{}, err
	}
	events, err := history(ctx, client, arn)
	if err != nil {
		return Detail{}, err
	}
	s.remember(stageID, arn, events)
	visits := analyse(events, finished(out.Status))
	s.learnOrigins(stageID, arn, visits)
	if out.MapRunArn != nil {
		flow = flow.insideOfMap(visits)
	}
	detail := Detail{
		Execution: described(out), StateMachine: stateMachineOf(arn), MapRun: aws.ToString(out.MapRunArn),
		Redrivable: out.RedriveStatus == types.ExecutionRedriveStatusRedrivable,
		Error:      aws.ToString(out.Error), Cause: aws.ToString(out.Cause), Flow: flow,
	}
	if detail.Summary, err = summarise(ctx, client, visits, func() (Flow, error) { return flow, nil }); err != nil {
		return Detail{}, err
	}
	if detail.Steps, err = steps(ctx, client, flow, visits); err != nil {
		return Detail{}, err
	}
	detail.completeSteps()
	return detail, nil
}

// executedFlow returns the flow an execution uses. The state machine may have
// changed since it started.
func executedFlow(ctx context.Context, client api, arn string) (Flow, error) {
	machine, err := client.DescribeStateMachineForExecution(ctx, &sfn.DescribeStateMachineForExecutionInput{ExecutionArn: &arn})
	if err != nil {
		return Flow{}, err
	}
	return parseFlow(aws.ToString(machine.Definition))
}

// insideOfMap returns the part of the flow that a child execution of a Map Run
// goes through.
func (f Flow) insideOfMap(visits []*visit) Flow {
	if len(visits) == 0 {
		return f
	}
	if inner, ok := f.around(visits[0].state); ok {
		return inner
	}
	return f
}

// completeSteps adds what the history alone does not tell.
func (d *Detail) completeSteps() {
	for i := range d.Steps {
		step := &d.Steps[i]
		step.Counts = countsOf(d.Summary.Steps, step.Name)
		step.ExecutionCounts = countsOf(d.Summary.Executions, step.Name)
		step.insideMapRun(d.Flow, d.Steps)
		if step.Started != nil && step.Stopped == nil {
			step.Stopped = d.Execution.Stopped
		}
	}
}

func countsOf(steps []StepTasks, name string) TaskCounts {
	for _, s := range steps {
		if s.Step == name {
			return s.Counts
		}
	}
	return TaskCounts{}
}

func steps(ctx context.Context, client api, flow Flow, visits []*visit) ([]Step, error) {
	result := waitingSteps(flow)
	index := make(map[string]int, len(result))
	for i, step := range result {
		index[step.Name] = i
	}
	for _, v := range visits {
		i, ok := index[v.state]
		if !ok {
			continue
		}
		result[i].add(v)
		if v.mapRun == "" {
			continue
		}
		out, err := client.DescribeMapRun(ctx, &sfn.DescribeMapRunInput{MapRunArn: &v.mapRun})
		if err != nil {
			return nil, err
		}
		result[i].MapRun = newMapRun(v.mapRun, out.ExecutionCounts)
	}
	return result, nil
}

// waitingSteps returns a step for every state, as if nothing had run yet.
func waitingSteps(flow Flow) []Step {
	result := []Step{}
	for _, state := range flow.States {
		result = append(result, Step{Name: state.Name, Status: StepWaiting, Next: []string{}, Tasks: []Task{}, Executions: []string{}, Invocations: []Invocation{}})
		for _, inner := range state.Flows {
			result = append(result, waitingSteps(inner)...)
		}
	}
	return result
}

func newMapRun(arn string, c *types.MapRunExecutionCounts) *MapRun {
	if c == nil {
		return &MapRun{ARN: arn}
	}
	return &MapRun{
		ARN: arn, Total: int(c.Total), Pending: int(c.Pending), Running: int(c.Running), Succeeded: int(c.Succeeded),
		Failed: int(c.Failed), TimedOut: int(c.TimedOut), Aborted: int(c.Aborted),
	}
}

func (s *Step) add(v *visit) {
	status := v.status()
	s.Runs++
	s.Retries += max(0, len(v.calls)-1)
	if v.next != "" && !slices.Contains(s.Next, v.next) {
		s.Next = append(s.Next, v.next)
	}
	if s.Started == nil {
		s.Started = &v.entered
	}
	stopped := v.exited
	if stopped.IsZero() {
		stopped = v.ended
	}
	if stopped.IsZero() {
		s.Stopped = nil
	} else if s.Runs == 1 || (s.Stopped != nil && stopped.After(*s.Stopped)) {
		s.Stopped = &stopped
	}
	// The most important result of all runs wins.
	if rank(status) >= rank(s.Status) {
		s.Status = status
		if status == StepFailed {
			s.Error, s.Cause = v.error, v.cause
			s.Caught = !v.exited.IsZero() && v.kind != types.HistoryEventTypeFailStateEntered
		}
	}
	for i, c := range v.calls {
		for _, task := range c.tasks[:min(len(c.tasks), maxListed-len(s.Tasks))] {
			task.Run, task.Input = s.Runs-1, preview(v.input)
			// The attempts before the last one did not lead to the output.
			if i == len(v.calls)-1 {
				task.Output = preview(v.output)
			}
			s.Tasks = append(s.Tasks, task)
		}
		if c.invocation != nil && len(s.Invocations) < maxListed {
			invocation := *c.invocation
			invocation.Run = s.Runs - 1
			s.Invocations = append(s.Invocations, invocation)
		}
		s.Executions = append(s.Executions, c.executions[:min(len(c.executions), maxListed-len(s.Executions))]...)
	}
}

// preview returns the beginning of a text, without half a character at its end.
func preview(text string) string {
	return strings.ToValidUTF8(text[:min(len(text), previewLength)], "")
}

func (v *visit) status() StepStatus {
	switch {
	case v.failed:
		return StepFailed
	case v.aborted:
		return StepAborted
	case v.exited.IsZero():
		return StepRunning
	default:
		return StepSucceeded
	}
}

func rank(s StepStatus) int {
	return slices.Index([]StepStatus{StepWaiting, StepSucceeded, StepAborted, StepRunning, StepFailed}, s)
}

// insideMapRun derives the status of a step inside a distributed Map from the
// executions of the Map. Their histories are not read.
func (s *Step) insideMapRun(flow Flow, all []Step) {
	if s.Status != StepWaiting {
		return
	}
	run := flow.mapRunAround(s.Name, all)
	if run == nil {
		return
	}
	s.Runs = run.Total - run.Pending
	switch {
	case run.Failed+run.TimedOut > 0:
		s.Status = StepFailed
	case run.Running > 0:
		s.Status = StepRunning
	case run.Aborted > 0:
		s.Status = StepAborted
	case run.Succeeded > 0:
		s.Status = StepSucceeded
	}
	// Without a history, the way is only certain if there is no other one.
	if state, ok := flow.find(s.Name); ok && len(state.Next) == 1 && run.Succeeded > 0 {
		s.Next = []string{state.Next[0].To}
	}
}

// mapRunAround returns the Map Run whose executions contain the state.
func (f Flow) mapRunAround(name string, steps []Step) *MapRun {
	for _, state := range f.States {
		for _, inner := range state.Flows {
			if _, ok := inner.find(name); !ok {
				continue
			}
			if !state.Distributed {
				return inner.mapRunAround(name, steps)
			}
			i := slices.IndexFunc(steps, func(s Step) bool { return s.Name == state.Name })
			return steps[i].MapRun
		}
	}
	return nil
}
