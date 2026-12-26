// Package stepfunctions shows state machines and their executions.
package stepfunctions

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sfn"
	"github.com/aws/aws-sdk-go-v2/service/sfn/types"

	"github.com/aluedtke7/cloudCommander/internal/jsonfile"
)

type api interface {
	ListStateMachines(context.Context, *sfn.ListStateMachinesInput, ...func(*sfn.Options)) (*sfn.ListStateMachinesOutput, error)
	DescribeStateMachine(context.Context, *sfn.DescribeStateMachineInput, ...func(*sfn.Options)) (*sfn.DescribeStateMachineOutput, error)
	ListExecutions(context.Context, *sfn.ListExecutionsInput, ...func(*sfn.Options)) (*sfn.ListExecutionsOutput, error)
	DescribeExecution(context.Context, *sfn.DescribeExecutionInput, ...func(*sfn.Options)) (*sfn.DescribeExecutionOutput, error)
	DescribeStateMachineForExecution(context.Context, *sfn.DescribeStateMachineForExecutionInput, ...func(*sfn.Options)) (*sfn.DescribeStateMachineForExecutionOutput, error)
	GetExecutionHistory(context.Context, *sfn.GetExecutionHistoryInput, ...func(*sfn.Options)) (*sfn.GetExecutionHistoryOutput, error)
	DescribeMapRun(context.Context, *sfn.DescribeMapRunInput, ...func(*sfn.Options)) (*sfn.DescribeMapRunOutput, error)
}

const (
	pageSize = 100
	// parallelSummaries limits the histories read at the same time per stage.
	// AWS throttles per account, other tools need their share.
	parallelSummaries = 4
	// maxDepth limits how far started executions are followed.
	maxDepth = 3
	// flowLifetime is how long the definition of a state machine is reused.
	flowLifetime = 5 * time.Minute
	maxCached    = 5000
)

// Service gives the frontend access to Step Functions. Every method names the
// stage it works with.
type Service struct {
	client  func(stageID string) (api, error)
	filters *jsonfile.Store[Filter]

	mu        sync.Mutex
	summaries map[string]TaskSummary // of finished executions
	flows     map[string]cachedFlow
	slots     map[string]chan struct{} // by stage
	histories []cachedHistory          // the latest ones, newest last
	origins   map[string]Origin        // by ECS task
}

type cachedFlow struct {
	flow Flow
	read time.Time
}

// New returns a service that gets its credentials from config. It remembers the
// filters in the file at filterPath and returns an error if it cannot read them,
// together with a usable service.
func New(config func(stageID string) (aws.Config, error), filterPath string) (*Service, error) {
	return newService(func(stageID string) (api, error) {
		cfg, err := config(stageID)
		if err != nil {
			return nil, err
		}
		return sfn.NewFromConfig(cfg), nil
	}, filterPath)
}

func newService(client func(string) (api, error), filterPath string) (*Service, error) {
	filters, err := jsonfile.OpenStore[Filter](filterPath)
	return &Service{
		client: client, filters: filters, summaries: map[string]TaskSummary{}, flows: map[string]cachedFlow{},
		slots: map[string]chan struct{}{}, origins: map[string]Origin{},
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
	s.mu.Lock()
	cached, ok := s.flows[arn]
	s.mu.Unlock()
	if ok && time.Since(cached.read) < flowLifetime {
		return cached.flow, nil
	}
	out, err := client.DescribeStateMachine(ctx, &sfn.DescribeStateMachineInput{StateMachineArn: &arn})
	if err != nil {
		return Flow{}, err
	}
	flow, err := parseFlow(aws.ToString(out.Definition))
	if err != nil {
		return Flow{}, err
	}
	s.mu.Lock()
	s.flows[arn] = cachedFlow{flow, time.Now()}
	s.mu.Unlock()
	return flow, nil
}
