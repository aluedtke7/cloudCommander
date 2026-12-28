package stepfunctions

import (
	"slices"

	"github.com/aws/aws-sdk-go-v2/service/sfn/types"

	"github.com/aluedtke7/cloudCommander/internal/period"
)

// Presence selects executions by whether they have started something.
type Presence string

const (
	PresenceAny     Presence = "all"
	PresenceWith    Presence = "with"
	PresenceWithout Presence = "without"
)

// Filter is what the user wants to see of a list of executions.
type Filter struct {
	// Statuses is empty for all.
	Statuses []types.ExecutionStatus `json:"statuses"`
	period.Range
	// Tasks is about ECS tasks, Subs about executions of other state machines.
	Tasks Presence `json:"tasks"`
	Subs  Presence `json:"subs"`
	// Search has words that occur in the name or the input.
	Search string `json:"search"`
}

const defaultHours = 24

func (f Filter) normalised() Filter {
	known := types.ExecutionStatus("").Values()
	statuses := []types.ExecutionStatus{}
	for _, status := range f.Statuses {
		if slices.Contains(known, status) && !slices.Contains(statuses, status) {
			statuses = append(statuses, status)
		}
	}
	f.Statuses = statuses
	f.Range = f.Normalised(defaultHours)
	f.Tasks, f.Subs = f.Tasks.normalised(), f.Subs.normalised()
	return f
}

func (p Presence) normalised() Presence {
	switch p {
	case PresenceWith, PresenceWithout:
		return p
	default:
		return PresenceAny
	}
}

func filterKey(stageID, stateMachine string) string { return stageID + "|" + stateMachine }

// Filter returns the filter the user last chose for a state machine in a stage.
func (s *Service) Filter(stageID, stateMachine string) Filter {
	return s.filters.Get(filterKey(stageID, stateMachine)).normalised()
}

// SaveFilter remembers a filter.
func (s *Service) SaveFilter(stageID, stateMachine string, filter Filter) error {
	return s.filters.Set(filterKey(stageID, stateMachine), filter.normalised())
}
