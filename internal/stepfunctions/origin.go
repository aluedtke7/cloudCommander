package stepfunctions

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/sfn/types"
)

// Origin says what started an ECS task or a Lambda function.
type Origin struct {
	// Execution is an ARN. It is empty if the origin is unknown.
	Execution string `json:"execution"`
	Step      string `json:"step"`
}

const (
	maxOrigins = 50_000
	// These limit a search, which reads whole histories. Pages with executions
	// that started after the task cost little, there may be many of them.
	searchPages     = 40
	searchedPages   = 5
	searchHistories = 100
	// clockTolerance is how far the clocks of two AWS services may differ.
	clockTolerance = 5 * time.Second
)

func originKey(stageID, task string) string { return stageID + "|" + task }

// learnOrigins remembers which tasks and functions an execution has started.
// ECS and Lambda do not tell, and AWS has no way to ask for it.
func (s *Service) learnOrigins(stageID, execution string, visits []*visit) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.origins) >= maxOrigins {
		clear(s.origins)
	}
	for _, v := range visits {
		for _, c := range v.calls {
			for _, t := range c.tasks {
				s.origins[originKey(stageID, t.ARN)] = Origin{execution, v.state}
			}
			if c.invocation != nil && c.invocation.RequestID != "" {
				s.origins[originKey(stageID, c.invocation.RequestID)] = Origin{execution, v.state}
			}
		}
	}
}

// Origins returns what is already known about the origin of ECS tasks, by ARN,
// and of Lambda invocations, by request ID.
func (s *Service) Origins(stageID string, tasks []string) map[string]Origin {
	s.mu.Lock()
	defer s.mu.Unlock()
	found := map[string]Origin{}
	for _, task := range tasks {
		if origin, ok := s.origins[originKey(stageID, task)]; ok {
			found[task] = origin
		}
	}
	return found
}

// OriginSearch is the result of looking for the execution behind a task.
type OriginSearch struct {
	Origin Origin `json:"origin"`
	// Complete is false if there were more executions than the search reads, or
	// some it could not read.
	Complete bool `json:"complete"`
}

// FindOrigin looks for the execution that started a task or an invocation at the
// given time. It reads the histories of all executions that were running then.
func (s *Service) FindOrigin(ctx context.Context, stageID, task string, created time.Time) (OriginSearch, error) {
	client, err := s.client(stageID)
	if err != nil {
		return OriginSearch{}, err
	}
	machines, err := s.StateMachines(ctx, stageID)
	if err != nil {
		return OriginSearch{}, err
	}
	starts := State.invokesFunction
	if strings.HasPrefix(task, "arn:") {
		starts = State.startsTasks
	}
	search := originSearch{service: s, client: client, stageID: stageID, task: task, created: created, complete: true}
	for _, machine := range machines {
		flow, err := s.currentFlow(ctx, client, machine.ARN)
		if ctx.Err() != nil {
			return OriginSearch{}, ctx.Err()
		}
		if err != nil { // the others may still be readable
			search.complete = false
			continue
		}
		if !flow.contains(starts) {
			continue
		}
		origin, err := search.in(ctx, machine.ARN)
		if ctx.Err() != nil {
			return OriginSearch{}, ctx.Err()
		}
		if err != nil {
			search.complete = false
		}
		if origin.Execution != "" {
			return OriginSearch{origin, true}, nil
		}
	}
	return OriginSearch{Complete: search.complete}, nil
}

// contains reports whether any state of the flow meets the condition.
func (f Flow) contains(condition func(State) bool) bool {
	return slices.ContainsFunc(f.States, func(s State) bool {
		return condition(s) || slices.ContainsFunc(s.Flows, func(inner Flow) bool { return inner.contains(condition) })
	})
}

type originSearch struct {
	service       *Service
	client        api
	stageID, task string
	created       time.Time
	histories     int
	complete      bool
}

// in searches the executions of a state machine or a Map Run.
func (o *originSearch) in(ctx context.Context, parent string) (Origin, error) {
	candidates, err := o.runningThen(ctx, parent)
	if err != nil {
		return Origin{}, err
	}
	for _, execution := range candidates {
		if o.histories >= searchHistories {
			o.complete = false
			return Origin{}, nil
		}
		o.histories++
		events, err := history(ctx, o.client, execution.ARN)
		if err != nil {
			return Origin{}, err
		}
		visits := analyse(events, finished(execution.Status))
		o.service.learnOrigins(o.stageID, execution.ARN, visits)
		if origin, ok := o.service.Origins(o.stageID, []string{o.task})[o.task]; ok {
			return origin, nil
		}
		for _, v := range visits {
			if v.mapRun == "" {
				continue
			}
			if origin, err := o.in(ctx, v.mapRun); err != nil || origin.Execution != "" {
				return origin, err
			}
		}
	}
	return Origin{}, nil
}

// runningThen returns the executions that were running when the task was
// created. The latest one comes first, it is the most likely.
func (o *originSearch) runningThen(ctx context.Context, parent string) ([]Execution, error) {
	var found []Execution
	next, searched := "", 0
	for range searchPages {
		page, err := o.service.Executions(ctx, o.stageID, parent, types.ExecutionStatus(""), time.Time{}, nil, next)
		if err != nil {
			return nil, err
		}
		for _, e := range page.Executions {
			started := !e.Started.After(o.created.Add(clockTolerance))
			ended := e.Stopped != nil && e.Stopped.Before(o.created.Add(-clockTolerance))
			if started && !ended {
				found = append(found, e)
			}
		}
		if next = page.Next; next == "" {
			return found, nil
		}
		// The list begins with the newest one.
		if n := len(page.Executions); n > 0 && !page.Executions[n-1].Started.After(o.created) {
			searched++
		}
		if searched == searchedPages {
			break
		}
	}
	o.complete = false
	return found, nil
}
