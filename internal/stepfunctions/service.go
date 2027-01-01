// Package stepfunctions shows state machines and their executions.
package stepfunctions

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sfn"
	"github.com/aws/aws-sdk-go-v2/service/sfn/types"
	"golang.org/x/time/rate"

	"github.com/aluedtke7/cloudCommander/internal/awsclient"
	"github.com/aluedtke7/cloudCommander/internal/jsonfile"
)

type api interface {
	ListStateMachines(context.Context, *sfn.ListStateMachinesInput, ...func(*sfn.Options)) (*sfn.ListStateMachinesOutput, error)
	DescribeStateMachine(context.Context, *sfn.DescribeStateMachineInput, ...func(*sfn.Options)) (*sfn.DescribeStateMachineOutput, error)
	ListExecutions(context.Context, *sfn.ListExecutionsInput, ...func(*sfn.Options)) (*sfn.ListExecutionsOutput, error)
	DescribeExecution(context.Context, *sfn.DescribeExecutionInput, ...func(*sfn.Options)) (*sfn.DescribeExecutionOutput, error)
	DescribeStateMachineForExecution(context.Context, *sfn.DescribeStateMachineForExecutionInput, ...func(*sfn.Options)) (*sfn.DescribeStateMachineForExecutionOutput, error)
	GetExecutionHistory(context.Context, *sfn.GetExecutionHistoryInput, ...func(*sfn.Options)) (*sfn.GetExecutionHistoryOutput, error)
	StartExecution(context.Context, *sfn.StartExecutionInput, ...func(*sfn.Options)) (*sfn.StartExecutionOutput, error)
	StopExecution(context.Context, *sfn.StopExecutionInput, ...func(*sfn.Options)) (*sfn.StopExecutionOutput, error)
	RedriveExecution(context.Context, *sfn.RedriveExecutionInput, ...func(*sfn.Options)) (*sfn.RedriveExecutionOutput, error)
	DescribeMapRun(context.Context, *sfn.DescribeMapRunInput, ...func(*sfn.Options)) (*sfn.DescribeMapRunOutput, error)
}

const (
	pageSize = 100
	// parallelSummaries limits the histories read at the same time per stage.
	// AWS throttles per account, other tools need their share.
	parallelSummaries = 4
	// flowLifetime is how long the definition of a state machine is reused.
	flowLifetime = 5 * time.Minute
	maxCached    = 5000
)

// Service gives the frontend access to Step Functions. Every method names the
// stage it works with.
type Service struct {
	client  func(stageID string) (api, error)
	allow   Allow
	filters *jsonfile.Store[Filter]

	mu        sync.Mutex
	summaries map[string]TaskSummary // of finished executions
	flows     map[string]cachedFlow
	slots     map[string]chan struct{} // by stage
	histories []cachedHistory          // the latest ones, newest last
	origins   map[string]Origin        // by ECS task
	paces     map[string]*rate.Limiter // of inputs, by stage
}

type cachedFlow struct {
	flow       Flow
	definition string
	read       time.Time
}

// Allow reports whether a resource of a stage may be changed. typed is what the
// user has typed to confirm it.
type Allow func(stageID, resource, typed string) error

// New returns a service that gets its credentials from config. It asks allow
// before it changes anything. It remembers the
// filters in the file at filterPath and returns an error if it cannot read them,
// together with a usable service.
func New(config func(stageID string) (aws.Config, error), allow Allow, filterPath string) (*Service, error) {
	return newService(func(stageID string) (api, error) {
		cfg, err := config(stageID)
		if err != nil {
			return nil, err
		}
		return awsclient.NewStepFunctions(cfg), nil
	}, allow, filterPath)
}

func newService(client func(string) (api, error), allow Allow, filterPath string) (*Service, error) {
	filters, err := jsonfile.OpenStore[Filter](filterPath)
	return &Service{
		client: client, allow: allow, filters: filters, summaries: map[string]TaskSummary{}, flows: map[string]cachedFlow{},
		slots: map[string]chan struct{}{}, origins: map[string]Origin{}, paces: map[string]*rate.Limiter{},
	}, err
}

// StateMachine is a Standard workflow.
type StateMachine struct {
	ARN     string    `json:"arn"`
	Name    string    `json:"name"`
	Created time.Time `json:"created"`
}

// StateMachines lists the Standard workflows of a stage by name.
func (s *Service) StateMachines(ctx context.Context, stageID string) ([]StateMachine, error) {
	client, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	machines := []StateMachine{}
	input := &sfn.ListStateMachinesInput{MaxResults: 1000}
	for {
		out, err := client.ListStateMachines(ctx, input)
		if err != nil {
			return nil, err
		}
		for _, m := range out.StateMachines {
			if m.Type != types.StateMachineTypeExpress {
				machines = append(machines, StateMachine{aws.ToString(m.StateMachineArn), aws.ToString(m.Name), aws.ToTime(m.CreationDate)})
			}
		}
		if out.NextToken == nil {
			break
		}
		input.NextToken = out.NextToken
	}
	slices.SortFunc(machines, func(a, b StateMachine) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return machines, nil
}

// FindExecution looks for the execution with the given name in all state
// machines. It returns its ARN, or nothing if there is none. An error means that
// it may be in a state machine that is not readable.
func (s *Service) FindExecution(ctx context.Context, stageID, name string) (string, error) {
	client, err := s.client(stageID)
	if err != nil {
		return "", err
	}
	machines, err := s.StateMachines(ctx, stageID)
	if err != nil {
		return "", err
	}
	var problem error
	for _, machine := range machines {
		arn := strings.Replace(machine.ARN, ":stateMachine:", ":execution:", 1) + ":" + name
		_, err := client.DescribeExecution(ctx, &sfn.DescribeExecutionInput{ExecutionArn: &arn})
		var missing *types.ExecutionDoesNotExist
		if errors.As(err, &missing) {
			continue
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if err != nil { // the others may still be readable
			problem = cmp.Or(problem, err)
			continue
		}
		return arn, nil
	}
	return "", problem
}

// Execution is a run of a state machine.
type Execution struct {
	ARN     string                `json:"arn"`
	Name    string                `json:"name"`
	Status  types.ExecutionStatus `json:"status"`
	Started time.Time             `json:"started"`
	Stopped *time.Time            `json:"stopped"`
	// Redrives is how often the execution was restarted from its failure.
	Redrives int `json:"redrives"`
}

// ExecutionPage is a part of a list of executions, newest first.
type ExecutionPage struct {
	Executions []Execution `json:"executions"`
	// Next continues the list. It is empty at the end.
	Next string `json:"next"`
}

// Executions lists executions that started at or after since, and not after
// until if that is set. AWS always begins with the newest one, so pages may be
// empty until the list gets there. The parent is a
// state machine or a Map Run. AWS can filter by a single status only, an empty
// one means all.
func (s *Service) Executions(ctx context.Context, stageID, parent string, status types.ExecutionStatus, since time.Time, until *time.Time, next string) (ExecutionPage, error) {
	client, err := s.client(stageID)
	if err != nil {
		return ExecutionPage{}, err
	}
	input := &sfn.ListExecutionsInput{MaxResults: pageSize, StatusFilter: status}
	if strings.Contains(parent, ":mapRun:") {
		input.MapRunArn = &parent
	} else {
		input.StateMachineArn = &parent
	}
	if next != "" {
		input.NextToken = &next
	}
	out, err := client.ListExecutions(ctx, input)
	if err != nil {
		return ExecutionPage{}, err
	}
	page := ExecutionPage{Executions: []Execution{}, Next: aws.ToString(out.NextToken)}
	for _, e := range out.Executions {
		if aws.ToTime(e.StartDate).Before(since) {
			page.Next = "" // sorted by start, so nothing newer follows
			break
		}
		if until != nil && aws.ToTime(e.StartDate).After(*until) {
			continue
		}
		page.Executions = append(page.Executions, Execution{
			ARN: aws.ToString(e.ExecutionArn), Name: aws.ToString(e.Name), Status: e.Status,
			Started: aws.ToTime(e.StartDate), Stopped: e.StopDate, Redrives: int(aws.ToInt32(e.RedriveCount)),
		})
	}
	return page, nil
}

func described(out *sfn.DescribeExecutionOutput) Execution {
	return Execution{
		ARN: aws.ToString(out.ExecutionArn), Name: aws.ToString(out.Name), Status: out.Status,
		Started: aws.ToTime(out.StartDate), Stopped: out.StopDate, Redrives: int(aws.ToInt32(out.RedriveCount)),
	}
}

func history(ctx context.Context, client api, arn string) ([]types.HistoryEvent, error) {
	input := &sfn.GetExecutionHistoryInput{ExecutionArn: &arn, MaxResults: 1000, IncludeExecutionData: aws.Bool(true)}
	var events []types.HistoryEvent
	for {
		out, err := client.GetExecutionHistory(ctx, input)
		if err != nil {
			return nil, err
		}
		events = append(events, out.Events...)
		if out.NextToken == nil {
			return events, nil
		}
		input.NextToken = out.NextToken
	}
}

// stateMachineOf returns the state machine an execution belongs to. The name of
// a child execution of a Map Run also contains the label of the Map.
func stateMachineOf(executionARN string) string {
	parts := strings.Split(executionARN, ":")
	if len(parts) < 8 {
		return executionARN
	}
	name, _, _ := strings.Cut(parts[6], "/")
	return strings.Join(append(parts[:5:5], "stateMachine", name), ":")
}

func (s *Service) currentFlow(ctx context.Context, client api, arn string) (Flow, error) {
	current, err := s.current(ctx, client, arn)
	return current.flow, err
}

// current returns the definition of a state machine, as text and as a flow.
func (s *Service) current(ctx context.Context, client api, arn string) (cachedFlow, error) {
	s.mu.Lock()
	cached, ok := s.flows[arn]
	s.mu.Unlock()
	if ok && time.Since(cached.read) < flowLifetime {
		return cached, nil
	}
	out, err := client.DescribeStateMachine(ctx, &sfn.DescribeStateMachineInput{StateMachineArn: &arn})
	if err != nil {
		return cachedFlow{}, err
	}
	flow, err := parseFlow(aws.ToString(out.Definition))
	if err != nil {
		return cachedFlow{}, err
	}
	cached = cachedFlow{flow: flow, definition: aws.ToString(out.Definition), read: time.Now()}
	s.mu.Lock()
	s.flows[arn] = cached
	s.mu.Unlock()
	return cached, nil
}
