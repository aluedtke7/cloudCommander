package rds

import "slices"

// Kind selects databases.
type Kind string

const (
	// KindLow has little storage left, or will run out of it soon.
	KindLow         Kind = "low"
	KindMaintenance Kind = "maintenance"
	KindStopped     Kind = "stopped"
)

// Filter is what the user wants to see of the databases of a stage.
type Filter struct {
	// Kinds is empty for all.
	Kinds []Kind `json:"kinds"`
	// Search is a part of the name or the engine.
	Search string `json:"search"`
}

func (f Filter) normalised() Filter {
	kinds := []Kind{}
	for _, kind := range []Kind{KindLow, KindMaintenance, KindStopped} {
		if slices.Contains(f.Kinds, kind) {
			kinds = append(kinds, kind)
		}
	}
	f.Kinds = kinds
	return f
}

// Filter returns the filter the user last chose in a stage.
func (s *Service) Filter(stageID string) Filter { return s.filters.Get(stageID).normalised() }

// SaveFilter remembers a filter.
func (s *Service) SaveFilter(stageID string, filter Filter) error {
	return s.filters.Set(stageID, filter.normalised())
}
