package ecs

import "slices"

// Filter is what the user wants to see of the tasks of a cluster.
type Filter struct {
	// States is empty for all.
	States []TaskState `json:"states"`
	// Search is a part of the task, its definition or what has started it.
	Search string `json:"search"`
}

func (f Filter) normalised() Filter {
	known := []TaskState{TaskStarting, TaskRunning, TaskStopping, TaskSucceeded, TaskFailed, TaskStopped}
	states := []TaskState{}
	for _, state := range known {
		if slices.Contains(f.States, state) {
			states = append(states, state)
		}
	}
	f.States = states
	return f
}

func filterKey(stageID, cluster string) string { return stageID + "|" + cluster }

// Filter returns the filter the user last chose for a cluster in a stage.
func (s *Service) Filter(stageID, cluster string) Filter {
	return s.filters.Get(filterKey(stageID, cluster)).normalised()
}

// SaveFilter remembers a filter.
func (s *Service) SaveFilter(stageID, cluster string, filter Filter) error {
	return s.filters.Set(filterKey(stageID, cluster), filter.normalised())
}
