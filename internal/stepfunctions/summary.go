package stepfunctions

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/aws/aws-sdk-go-v2/service/sfn"
	"github.com/aws/aws-sdk-go-v2/service/sfn/types"
)

// TaskCounts says how many ECS tasks ended in which way.
type TaskCounts struct {
	Succeeded int `json:"succeeded"`
	Failed    int `json:"failed"`
	Aborted   int `json:"aborted"`
	Running   int `json:"running"`
	// Started tasks run on their own, the execution does not wait for them.
	Started int `json:"started"`
}

func (c *TaskCounts) add(other TaskCounts) {
	c.Succeeded += other.Succeeded
	c.Failed += other.Failed
	c.Aborted += other.Aborted
	c.Running += other.Running
	c.Started += other.Started
}

func (c *TaskCounts) count(state TaskState) {
	switch state {
	case TaskSucceeded:
		c.Succeeded++
	case TaskFailed:
		c.Failed++
	case TaskAborted:
		c.Aborted++
	case TaskRunning:
		c.Running++
	case TaskStarted:
		c.Started++
	}
}

func (c TaskCounts) total() int { return c.Succeeded + c.Failed + c.Aborted + c.Running + c.Started }

// StepTasks are the ECS tasks a step has started. It is also used to count the
// executions it has started, whose own tasks do not count.
type StepTasks struct {
	Step   string     `json:"step"`
	Counts TaskCounts `json:"counts"`
}

// TaskSummary says which steps of an execution started ECS tasks or other state
// machines.
type TaskSummary struct {
	Steps []StepTasks `json:"steps"`
	Total int         `json:"total"`
	// Approximate is true if the numbers are partly derived from the definition.
	Approximate bool `json:"approximate"`
	// Executions counts the state machines each step has started. The children
	// of a distributed Map do not count.
	Executions            []StepTasks `json:"executions"`
	ExecutionTotal        int         `json:"executionTotal"`
	ExecutionsApproximate bool        `json:"executionsApproximate"`
}

// running reports whether the numbers may still change, although the execution
// has finished: it may have started another one without waiting for it.
func (t TaskSummary) running() bool {
	running := func(s StepTasks) bool { return s.Counts.Running > 0 }
	return slices.ContainsFunc(t.Steps, running) || slices.ContainsFunc(t.Executions, running)
}

func (t *TaskSummary) addTasks(step string, counts TaskCounts) {
	t.Steps = addCounts(t.Steps, step, counts)
	t.Total += counts.total()
}

func (t *TaskSummary) addExecutions(step string, counts TaskCounts) {
	t.Executions = addCounts(t.Executions, step, counts)
	t.ExecutionTotal += counts.total()
}

func addCounts(steps []StepTasks, step string, counts TaskCounts) []StepTasks {
	if counts.total() == 0 {
		return steps
	}
	for i := range steps {
		if steps[i].Step == step {
			steps[i].Counts.add(counts)
			return steps
		}
	}
	return append(steps, StepTasks{step, counts})
}

// Tasks finds out which ECS tasks an execution has started. AWS does not list
// them, so this reads the whole history. Results of finished executions are
// kept.
func (s *Service) Tasks(ctx context.Context, stageID string, execution Execution) (TaskSummary, error) {
	client, err := s.client(stageID)
	if err != nil {
		return TaskSummary{}, err
	}
	slots := s.slotsOf(stageID)
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	case <-ctx.Done():
		return TaskSummary{}, ctx.Err()
	}
	return s.tasks(ctx, client, stageID, execution)
}

func (s *Service) slotsOf(stageID string) chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.slots[stageID] == nil {
		s.slots[stageID] = make(chan struct{}, parallelSummaries)
	}
	return s.slots[stageID]
}

func finished(status types.ExecutionStatus) bool {
	return status != types.ExecutionStatusRunning && status != types.ExecutionStatusPendingRedrive
}

func (s *Service) tasks(ctx context.Context, client api, stageID string, execution Execution) (TaskSummary, error) {
	// A redrive continues a finished execution.
	key := fmt.Sprint(execution.ARN, "|", execution.Redrives)
	done := finished(execution.Status)
	if done {
		s.mu.Lock()
		summary, ok := s.summaries[key]
		s.mu.Unlock()
		if ok {
			return summary, nil
		}
	}
	events, err := history(ctx, client, execution.ARN)
	if err != nil {
		return TaskSummary{}, err
	}
	visits := analyse(events, done)
	s.learnOrigins(stageID, execution.ARN, visits)
	summary, err := summarise(ctx, client, visits, func() (Flow, error) {
		return s.currentFlow(ctx, client, stateMachineOf(execution.ARN))
	})
	if err != nil {
		return TaskSummary{}, err
	}
	if done && !summary.running() {
		s.mu.Lock()
		if len(s.summaries) >= maxCached {
			clear(s.summaries)
		}
		s.summaries[key] = summary
		s.mu.Unlock()
	}
	return summary, nil
}

// summarise counts the tasks and executions of all visits. It asks for the
// definition only if there is a distributed Map.
func summarise(ctx context.Context, client api, visits []*visit, flow func() (Flow, error)) (TaskSummary, error) {
	summary := TaskSummary{Steps: []StepTasks{}, Executions: []StepTasks{}}
	for _, v := range visits {
		var tasks, executions TaskCounts
		for _, c := range v.calls {
			for _, t := range c.tasks {
				tasks.count(t.State)
			}
			for _, arn := range c.executions {
				state, err := executionState(ctx, client, arn)
				if err != nil {
					return TaskSummary{}, err
				}
				executions.count(state)
			}
		}
		summary.addTasks(v.state, tasks)
		summary.addExecutions(v.state, executions)
		if v.mapRun == "" {
			continue
		}
		f, err := flow()
		if err != nil {
			return TaskSummary{}, err
		}
		state, ok := f.find(v.state)
		if !ok || len(state.Flows) == 0 { // the definition has changed
			summary.Approximate, summary.ExecutionsApproximate = true, true
			continue
		}
		if err := summary.addMapRun(ctx, client, v.mapRun, state.Flows[0]); err != nil {
			return TaskSummary{}, err
		}
	}
	return summary, nil
}

// addMapRun derives the numbers of a distributed Map from the results of its
// child executions and what each of them does according to the definition.
func (t *TaskSummary) addMapRun(ctx context.Context, client api, arn string, flow Flow) error {
	tasks, tasksExact := flow.perRun(State.startsTasks)
	executions, executionsExact := flow.perRun(State.startsExecution)
	t.Approximate = t.Approximate || !tasksExact
	t.ExecutionsApproximate = t.ExecutionsApproximate || !executionsExact
	if len(tasks)+len(executions) == 0 {
		return nil
	}
	run, err := client.DescribeMapRun(ctx, &sfn.DescribeMapRunInput{MapRunArn: &arn})
	if err != nil {
		return err
	}
	children := mapRunCounts(run.ExecutionCounts)
	// A child that has not succeeded may have ended before it got to the state.
	unclear := func(s State) bool { return s.Name != flow.StartAt && children.total() != children.Succeeded }
	t.Approximate = t.Approximate || slices.ContainsFunc(tasks, unclear)
	t.ExecutionsApproximate = t.ExecutionsApproximate || slices.ContainsFunc(executions, unclear)
	for _, state := range tasks {
		t.addTasks(state.Name, children.of(state))
	}
	for _, state := range executions {
		t.addExecutions(state.Name, children.of(state))
	}
	return nil
}

// of turns the results of child executions into those of what a state in them
// has started. A state that does not wait never learns the result.
func (c TaskCounts) of(state State) TaskCounts {
	if !state.waits() {
		c.Started, c.Succeeded = c.Started+c.Succeeded, 0
	}
	return c
}

// executionState returns the state of an execution that a step has started.
func executionState(ctx context.Context, client api, arn string) (TaskState, error) {
	if !strings.Contains(arn, ":execution:") {
		return TaskStarted, nil // an Express workflow
	}
	out, err := client.DescribeExecution(ctx, &sfn.DescribeExecutionInput{ExecutionArn: &arn})
	if err != nil {
		var missing *types.ExecutionDoesNotExist
		if errors.As(err, &missing) { // AWS keeps executions for 90 days
			return TaskStarted, nil
		}
		return "", err
	}
	return stateOf(out.Status), nil
}

func stateOf(status types.ExecutionStatus) TaskState {
	switch status {
	case types.ExecutionStatusSucceeded:
		return TaskSucceeded
	case types.ExecutionStatusFailed, types.ExecutionStatusTimedOut:
		return TaskFailed
	case types.ExecutionStatusAborted:
		return TaskAborted
	default:
		return TaskRunning
	}
}

func mapRunCounts(c *types.MapRunExecutionCounts) TaskCounts {
	if c == nil {
		return TaskCounts{}
	}
	return TaskCounts{
		Succeeded: int(c.Succeeded), Failed: int(c.Failed + c.TimedOut), Aborted: int(c.Aborted), Running: int(c.Running),
	}
}
