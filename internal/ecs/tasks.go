package ecs

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"
)

// TaskState sums up how a task is doing.
type TaskState string

const (
	TaskStarting  TaskState = "starting"
	TaskRunning   TaskState = "running"
	TaskStopping  TaskState = "stopping"
	TaskSucceeded TaskState = "succeeded" // all containers ended with 0
	TaskFailed    TaskState = "failed"
	TaskStopped   TaskState = "stopped" // on request, such as by a deployment
)

// Task is a running or recently stopped task.
type Task struct {
	ARN        string    `json:"arn"`
	State      TaskState `json:"state"`
	Definition string    `json:"definition"`
	// Service is the name of the service the task belongs to, if any.
	Service string `json:"service"`
	// StartedBy is what the starter has written there, for other tasks.
	StartedBy  string      `json:"startedBy"`
	CPU        string      `json:"cpu"`    // units, 1024 are a vCPU
	Memory     string      `json:"memory"` // MiB
	Zone       string      `json:"zone"`
	Health     string      `json:"health"`
	Created    time.Time   `json:"created"`
	Started    *time.Time  `json:"started"`
	Stopped    *time.Time  `json:"stopped"`
	Reason     string      `json:"reason"`
	Containers []Container `json:"containers"`
}

// Container is a container of a task.
type Container struct {
	Name     string `json:"name"`
	Status   string `json:"status"`
	ExitCode *int   `json:"exitCode"`
	Reason   string `json:"reason"`
}

// TaskList is a list of tasks, newest first.
type TaskList struct {
	Tasks []Task `json:"tasks"`
	// Limited is true if there are more tasks than the app loads.
	Limited bool `json:"limited"`
}

func newTask(t types.Task) Task {
	task := Task{
		ARN: aws.ToString(t.TaskArn), Definition: afterSlash(aws.ToString(t.TaskDefinitionArn)),
		CPU: aws.ToString(t.Cpu), Memory: aws.ToString(t.Memory), Zone: aws.ToString(t.AvailabilityZone),
		Created: aws.ToTime(t.CreatedAt), Started: t.StartedAt, Stopped: t.StoppedAt,
		Reason: aws.ToString(t.StoppedReason), State: stateOf(t), Containers: []Container{},
	}
	if t.HealthStatus != types.HealthStatusUnknown {
		task.Health = string(t.HealthStatus)
	}
	if name, ok := strings.CutPrefix(aws.ToString(t.Group), "service:"); ok {
		task.Service = name
	} else {
		task.StartedBy = aws.ToString(t.StartedBy)
	}
	for _, c := range t.Containers {
		container := Container{Name: aws.ToString(c.Name), Status: aws.ToString(c.LastStatus), Reason: aws.ToString(c.Reason)}
		if c.ExitCode != nil {
			code := int(*c.ExitCode)
			container.ExitCode = &code
		}
		task.Containers = append(task.Containers, container)
	}
	return task
}

func stateOf(t types.Task) TaskState {
	switch last := aws.ToString(t.LastStatus); {
	case last == "STOPPED":
		return endOf(t)
	case aws.ToString(t.DesiredStatus) == "STOPPED":
		return TaskStopping
	case last == "RUNNING":
		return TaskRunning
	default:
		return TaskStarting
	}
}

// endOf judges a stopped task. A container that was told to stop often ends with
// a code other than 0, which is no failure.
func endOf(t types.Task) TaskState {
	switch t.StopCode {
	case types.TaskStopCodeUserInitiated, types.TaskStopCodeServiceSchedulerInitiated:
		return TaskStopped
	case types.TaskStopCodeEssentialContainerExited, "":
		succeeded := func(c types.Container) bool { return c.ExitCode != nil && *c.ExitCode == 0 }
		if slices.ContainsFunc(t.Containers, func(c types.Container) bool { return !succeeded(c) && !stoppedAlong(c) }) ||
			!slices.ContainsFunc(t.Containers, succeeded) {
			return TaskFailed
		}
		return TaskSucceeded
	default:
		return TaskFailed
	}
}

// stoppedAlong reports whether ECS has probably stopped a container because the
// main one ended. The codes stand for SIGTERM and SIGKILL. Without memory, a
// container also ends with SIGKILL, but then there is a reason.
func stoppedAlong(c types.Container) bool {
	code := aws.ToInt32(c.ExitCode)
	return (code == 143 || code == 137) && aws.ToString(c.Reason) == ""
}

// tasks returns the running and the recently stopped tasks that input selects.
func tasks(ctx context.Context, client ecsAPI, input ecs.ListTasksInput) (TaskList, error) {
	var arns []string
	limited := false
	for _, status := range []types.DesiredStatus{types.DesiredStatusRunning, types.DesiredStatusStopped} {
		input.DesiredStatus = status
		found, more, err := listTasks(ctx, client, input)
		if err != nil {
			return TaskList{}, err
		}
		arns, limited = append(arns, found...), limited || more
	}
	slices.Sort(arns) // a task may stop between the two calls
	described, err := describeTasks(ctx, client, *input.Cluster, slices.Compact(arns))
	if err != nil {
		return TaskList{}, err
	}
	list := TaskList{Tasks: []Task{}, Limited: limited}
	for _, t := range described {
		list.Tasks = append(list.Tasks, newTask(t))
	}
	slices.SortStableFunc(list.Tasks, func(a, b Task) int {
		return cmp.Or(compareNames(a.family(), b.family()), b.Created.Compare(a.Created))
	})
	return list, nil
}

func describeTasks(ctx context.Context, client ecsAPI, cluster string, arns []string) ([]types.Task, error) {
	batches := slices.Collect(slices.Chunk(arns, taskBatch))
	results := make([][]types.Task, len(batches))
	jobs := make([]func(context.Context) error, len(batches))
	for i, batch := range batches {
		jobs[i] = func(ctx context.Context) error {
			out, err := client.DescribeTasks(ctx, &ecs.DescribeTasksInput{Cluster: &cluster, Tasks: batch})
			if err == nil {
				results[i] = out.Tasks
			}
			return err
		}
	}
	err := together(ctx, jobs...)
	return slices.Concat(results...), err
}

// family returns the name of the task definition, without its revision.
func (t Task) family() string {
	name, _, _ := strings.Cut(t.Definition, ":")
	return name
}

func listTasks(ctx context.Context, client ecsAPI, input ecs.ListTasksInput) (arns []string, more bool, err error) {
	for len(arns) < maxTasks {
		out, err := client.ListTasks(ctx, &input)
		if err != nil {
			return nil, false, err
		}
		arns = append(arns, out.TaskArns...)
		if input.NextToken = out.NextToken; input.NextToken == nil {
			return arns, false, nil
		}
	}
	return arns, true, nil
}
