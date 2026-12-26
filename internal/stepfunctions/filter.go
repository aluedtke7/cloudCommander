package stepfunctions

import (
	"slices"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/sfn/types"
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
	// Hours is how far the list goes back, unless From is set.
	Hours int `json:"hours"`
	// From and To are a period the user has chosen. Both are set, or none.
	From *time.Time `json:"from"`
	To   *time.Time `json:"to"`
	// Tasks is about ECS tasks, Subs about executions of other state machines.
	Tasks Presence `json:"tasks"`
	Subs  Presence `json:"subs"`
	// Search has words that occur in the name or the input.
	Search string `json:"search"`
}

const (
	defaultHours = 24
	maxHours     = 90 * 24 // AWS deletes older executions
)

func (f Filter) normalised() Filter {
	known := types.ExecutionStatus("").Values()
	statuses := []types.ExecutionStatus{}
	for _, status := range f.Statuses {
		if slices.Contains(known, status) && !slices.Contains(statuses, status) {
			statuses = append(statuses, status)
		}
	}
	f.Statuses = statuses
	if f.Hours <= 0 || f.Hours > maxHours {
		f.Hours = defaultHours
	}
	if f.From == nil || f.To == nil || f.To.Before(*f.From) {
		f.From, f.To = nil, nil
	}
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
