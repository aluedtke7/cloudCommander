package stepfunctions

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sfn/types"
)

// Invocation is a Lambda function that a step has invoked.
type Invocation struct {
	// Function is the name or ARN from the definition, without a version or alias.
	Function string `json:"function"`
	// RequestID is empty if the history does not tell it.
	RequestID string    `json:"requestId"`
	State     TaskState `json:"state"`
	Started   time.Time `json:"started"`
	// Stopped is nil while the function runs, and if the step did not wait for it.
	Stopped *time.Time `json:"stopped"`
	// Run says which run of the step it was, as in StepData.
	Run int `json:"run"`
}

func (s State) invokesFunction() bool { return s.Service == "lambda" }

// newInvocation returns the invocation that an event schedules, or nil if it
// schedules something else.
func newInvocation(event *types.HistoryEvent, at time.Time) *Invocation {
	if d := event.LambdaFunctionScheduledEventDetails; d != nil {
		return &Invocation{Function: unqualified(aws.ToString(d.Resource)), Started: at}
	}
	d := event.TaskScheduledEventDetails
	if d == nil || strings.TrimPrefix(aws.ToString(d.ResourceType), "aws-sdk:") != "lambda" || !isInvoke(aws.ToString(d.Resource)) {
		return nil
	}
	var parameters struct{ FunctionName, InvocationType string }
	if json.Unmarshal([]byte(aws.ToString(d.Parameters)), &parameters) != nil {
		return nil
	}
	invocation := &Invocation{Function: unqualified(parameters.FunctionName), Started: at}
	if parameters.InvocationType == "Event" {
		invocation.State = TaskStarted // nobody waits for it
	}
	return invocation
}

func isInvoke(action string) bool { return action == "invoke" || strings.HasPrefix(action, "invoke.") }

// unqualified removes the version or alias from a name or an ARN.
func unqualified(function string) string {
	parts := strings.Split(function, ":")
	name := 0
	if i := slices.Index(parts, "function"); i >= 0 {
		name = i + 1
	}
	return strings.Join(parts[:min(name+1, len(parts))], ":")
}

// answered takes what Lambda has returned. The function has ended by then, even
// if the step goes on to wait for a token.
func (i *Invocation) answered(output string, at time.Time) {
	var response struct{ SdkResponseMetadata struct{ RequestID string } }
	if json.Unmarshal([]byte(output), &response) == nil && response.SdkResponseMetadata.RequestID != "" {
		i.RequestID = response.SdkResponseMetadata.RequestID
	}
	i.end(TaskSucceeded, at)
}

func (i *Invocation) failed(cause string, at time.Time) {
	if i.RequestID != "" || i.Stopped != nil {
		return // Lambda had answered before
	}
	i.RequestID = failedRequestID(cause)
	i.State, i.Stopped = TaskFailed, &at
}

func (i *Invocation) end(state TaskState, at time.Time) {
	if i.State == "" {
		i.State, i.Stopped = state, &at
	}
}

// close settles an invocation that the history leaves open.
func (i *Invocation) close(aborted bool) {
	switch {
	case i.State != "":
	case aborted:
		i.State = TaskAborted
	default:
		i.State = TaskRunning
	}
}

const uuid = `[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}`

// lambdaError matches the messages that Lambda writes itself. A function may
// mention the IDs of other services in its own ones.
var lambdaError = regexp.MustCompile(`^(?:RequestId: (` + uuid + `) |\S+ (` + uuid + `) Task timed out after )`)

// failedRequestID finds the ID in the cause of an error. Some runtimes leave it
// out.
func failedRequestID(cause string) string {
	var problem struct{ RequestID, ErrorMessage string }
	if json.Unmarshal([]byte(cause), &problem) != nil {
		return ""
	}
	if problem.RequestID != "" {
		return problem.RequestID
	}
	if found := lambdaError.FindStringSubmatch(problem.ErrorMessage); found != nil {
		return found[1] + found[2]
	}
	return ""
}

// Caller is a state machine that invokes a function.
type Caller struct {
	Function     string `json:"function"`     // name or ARN, as in Invocation
	StateMachine string `json:"stateMachine"` // ARN
}

// CallerList has the callers of all functions in a stage.
type CallerList struct {
	Callers []Caller `json:"callers"`
	// Complete is false if a state machine could not be read.
	Complete bool `json:"complete"`
}

// Callers finds out from the definitions which state machines invoke which
// functions. It misses functions whose name is only known at run time.
func (s *Service) Callers(ctx context.Context, stageID string) (CallerList, error) {
	client, err := s.client(stageID)
	if err != nil {
		return CallerList{}, err
	}
	machines, err := s.StateMachines(ctx, stageID)
	if err != nil {
		return CallerList{}, err
	}
	list := CallerList{Callers: []Caller{}, Complete: true}
	for _, machine := range machines {
		flow, err := s.currentFlow(ctx, client, machine.ARN)
		if ctx.Err() != nil {
			return CallerList{}, ctx.Err()
		}
		if err != nil { // the others may still be readable
			list.Complete = false
			continue
		}
		for _, function := range flow.functions() {
			if caller := (Caller{function, machine.ARN}); !slices.Contains(list.Callers, caller) {
				list.Callers = append(list.Callers, caller)
			}
		}
	}
	return list, nil
}

// functions returns the functions that the states of a flow invoke.
func (f Flow) functions() (names []string) {
	for _, s := range f.States {
		if s.Function != "" {
			names = append(names, s.Function)
		}
		for _, inner := range s.Flows {
			names = append(names, inner.functions()...)
		}
	}
	return names
}
