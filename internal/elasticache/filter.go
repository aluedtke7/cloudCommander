package elasticache

import "slices"

// Kind selects caches.
type Kind string

const (
	// KindFull has no room left, or deletes entries to make some.
	KindFull Kind = "full"
	// KindSingle loses data if a node fails, because nothing else has it.
	KindSingle     Kind = "single"
	KindServerless Kind = "serverless"
)

// Filter is what the user wants to see of the caches of a stage.
type Filter struct {
	// Kinds is empty for all.
	Kinds []Kind `json:"kinds"`
	// Search is a part of the name or the engine.
	Search string `json:"search"`
}

func (f Filter) normalised() Filter {
	kinds := []Kind{}
	for _, kind := range []Kind{KindFull, KindSingle, KindServerless} {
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
