package ec2

import "slices"

// Kind selects instances.
type Kind string

const (
	KindRunning Kind = "running"
	KindStopped Kind = "stopped"
	// KindImpaired has failed a check.
	KindImpaired Kind = "impaired"
)

// Filter is what the user wants to see of the instances of a stage.
type Filter struct {
	// Kinds is empty for all.
	Kinds []Kind `json:"kinds"`
	// Search is a part of the name, the ID, an address or a tag.
	Search string `json:"search"`
}

func (f Filter) normalised() Filter {
	kinds := []Kind{}
	for _, kind := range []Kind{KindRunning, KindStopped, KindImpaired} {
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
