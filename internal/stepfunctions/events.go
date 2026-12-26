package stepfunctions

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sfn"
	"github.com/aws/aws-sdk-go-v2/service/sfn/types"
	"golang.org/x/time/rate"
)

const (
	// keptHistories is enough to compare two executions. A history can be large.
	keptHistories = 2
	// growingLifetime is how long the history of a running execution is reused.
	growingLifetime = 10 * time.Second
	// AWS allows an account 400 requests for histories at once and 20 per second
	// after that. These leave a share for ECS tasks and other tools.
	inputBurst      = 200
	inputsPerSecond = 15
)

// cachedHistory saves reading a history again for every step the user looks at.
type cachedHistory struct {
	stageID, arn string
	events       []types.HistoryEvent
	read         time.Time
}

// current reports whether AWS would still give the same answer.
func (c cachedHistory) current() bool {
	return ended(c.events) || time.Since(c.read) < growingLifetime
}

func ended(events []types.HistoryEvent) bool {
	if len(events) == 0 {
		return false
	}
	switch events[len(events)-1].Type {
	case types.HistoryEventTypeExecutionSucceeded, types.HistoryEventTypeExecutionFailed,
		types.HistoryEventTypeExecutionTimedOut, types.HistoryEventTypeExecutionAborted:
		return true
	}
	return false
}

func (c cachedHistory) of(stageID, arn string) bool { return c.stageID == stageID && c.arn == arn }

func (s *Service) remember(stageID, arn string, events []types.HistoryEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.histories = slices.DeleteFunc(s.histories, func(c cachedHistory) bool { return c.of(stageID, arn) })
	s.histories = append(s.histories, cachedHistory{stageID, arn, events, time.Now()})
	if excess := len(s.histories) - keptHistories; excess > 0 {
		s.histories = slices.Delete(s.histories, 0, excess)
	}
}

// recentHistory returns the history of an execution as it was read last.
func (s *Service) recentHistory(ctx context.Context, stageID, arn string) ([]types.HistoryEvent, error) {
	s.mu.Lock()
	i := slices.IndexFunc(s.histories, func(c cachedHistory) bool { return c.of(stageID, arn) && c.current() })
	if i >= 0 {
		events := s.histories[i].events
		s.mu.Unlock()
		return events, nil
	}
	s.mu.Unlock()
	client, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	events, err := history(ctx, client, arn)
	if err != nil {
		return nil, err
	}
	s.remember(stageID, arn, events)
	return events, nil
}

// Event is an entry in the history of an execution, without its details.
type Event struct {
	ID   int64                  `json:"id"`
	Type types.HistoryEventType `json:"type"`
	Time time.Time              `json:"time"`
	// Step is the state the event belongs to. It is empty for the execution.
	Step   string `json:"step"`
	Failed bool   `json:"failed"`
}

// Events returns the history of an execution.
func (s *Service) Events(ctx context.Context, stageID, arn string) ([]Event, error) {
	entries, err := s.recentHistory(ctx, stageID, arn)
	if err != nil {
		return nil, err
	}
	owner := follow(entries).owner
	events := make([]Event, len(entries))
	for i, e := range entries {
		events[i] = Event{ID: e.Id, Type: e.Type, Time: aws.ToTime(e.Timestamp), Failed: reportsFailure(e.Type)}
		if v := owner[e.Id]; v != nil && !strings.HasPrefix(string(e.Type), "Execution") {
			events[i].Step = v.state
		}
	}
	return events, nil
}

func reportsFailure(t types.HistoryEventType) bool {
	return slices.ContainsFunc([]string{"Failed", "TimedOut", "Aborted"}, func(end string) bool {
		return strings.HasSuffix(string(t), end)
	})
}

// EventDetails returns everything AWS knows about an event as JSON. It is empty
// if there is nothing beyond its type and time.
func (s *Service) EventDetails(ctx context.Context, stageID, arn string, id int64) (string, error) {
	events, err := s.recentHistory(ctx, stageID, arn)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(events, func(e types.HistoryEvent) bool { return e.Id == id })
	if i < 0 {
		return "", fmt.Errorf("the execution has no event %d", id)
	}
	return details(events[i])
}

// details finds the one set of details that belongs to the type of the event.
func details(event types.HistoryEvent) (string, error) {
	data, err := json.Marshal(event)
	if err != nil {
		return "", err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return "", err
	}
	for name, value := range fields {
		if strings.HasSuffix(name, "EventDetails") && string(value) != "null" {
			return readable(value)
		}
	}
	return "", nil
}

// readable leaves out empty fields and unpacks JSON inside of strings.
func readable(object json.RawMessage) (string, error) {
	var fields map[string]any
	if err := json.Unmarshal(object, &fields); err != nil {
		return "", err
	}
	for name, value := range fields {
		if value == nil {
			delete(fields, name)
		}
		if text, ok := value.(string); ok && holdsJSON(text) {
			fields[name] = json.RawMessage(text)
		}
	}
	result, err := json.Marshal(fields)
	return string(result), err
}

func holdsJSON(text string) bool {
	return strings.ContainsAny(firstCharacter(text), "{[") && json.Valid([]byte(text))
}

func firstCharacter(text string) string {
	text = strings.TrimSpace(text)
	return text[:min(1, len(text))]
}

// Data is what went into a step or an execution, and what came out.
type Data struct {
	// Input and Output are JSON, or empty if there is none (yet).
	Input  string `json:"input"`
	Output string `json:"output"`
	Error  string `json:"error"`
	Cause  string `json:"cause"`
	// Run says which run of the step this is, starting at 0.
	Run  int `json:"run"`
	Runs int `json:"runs"`
}

// MostRelevantRun asks for the first failed run of a step, or its first one.
const MostRelevantRun = -1

// StepData returns the data of a step. Without a name, it is the data of the
// whole execution. A step that never ran has no runs.
func (s *Service) StepData(ctx context.Context, stageID, arn, step string, run int) (Data, error) {
	events, err := s.recentHistory(ctx, stageID, arn)
	if err != nil {
		return Data{}, err
	}
	if step == "" {
		return executionData(events), nil
	}
	visits := slices.DeleteFunc(follow(events).visits, func(v *visit) bool { return v.state != step })
	if len(visits) == 0 {
		return Data{}, nil
	}
	if run == MostRelevantRun {
		run = max(0, slices.IndexFunc(visits, func(v *visit) bool { return v.failed }))
	}
	if run < 0 || run >= len(visits) {
		return Data{}, fmt.Errorf("the step has no run %d", run)
	}
	v := visits[run]
	return Data{Input: v.input, Output: v.output, Error: v.error, Cause: v.cause, Run: run, Runs: len(visits)}, nil
}

// ExecutionInput returns what an execution was started with. It reads the first
// event of the history only, because AWS allows more of these requests than of
// DescribeExecution. A search asks for many inputs, so they are paced.
func (s *Service) ExecutionInput(ctx context.Context, stageID, arn string) (string, error) {
	client, err := s.client(stageID)
	if err != nil {
		return "", err
	}
	if err := s.paceOf(stageID).Wait(ctx); err != nil {
		return "", err
	}
	out, err := client.GetExecutionHistory(ctx, &sfn.GetExecutionHistoryInput{ExecutionArn: &arn, MaxResults: 1, IncludeExecutionData: aws.Bool(true)})
	if err != nil {
		return "", err
	}
	return executionData(out.Events).Input, nil
}

func (s *Service) paceOf(stageID string) *rate.Limiter {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.paces[stageID] == nil {
		s.paces[stageID] = rate.NewLimiter(inputsPerSecond, inputBurst)
	}
	return s.paces[stageID]
}

func executionData(events []types.HistoryEvent) Data {
	data := Data{Runs: 1}
	for _, e := range events {
		switch {
		case e.ExecutionStartedEventDetails != nil:
			data.Input = aws.ToString(e.ExecutionStartedEventDetails.Input)
		case e.ExecutionRedrivenEventDetails != nil:
			data.Error, data.Cause = "", ""
		case e.ExecutionSucceededEventDetails != nil:
			data.Output = aws.ToString(e.ExecutionSucceededEventDetails.Output)
		case e.ExecutionFailedEventDetails != nil:
			data.Error, data.Cause = aws.ToString(e.ExecutionFailedEventDetails.Error), aws.ToString(e.ExecutionFailedEventDetails.Cause)
		case e.ExecutionTimedOutEventDetails != nil:
			data.Error, data.Cause = aws.ToString(e.ExecutionTimedOutEventDetails.Error), aws.ToString(e.ExecutionTimedOutEventDetails.Cause)
		case e.ExecutionAbortedEventDetails != nil:
			data.Error, data.Cause = aws.ToString(e.ExecutionAbortedEventDetails.Error), aws.ToString(e.ExecutionAbortedEventDetails.Cause)
		}
	}
	return data
}
