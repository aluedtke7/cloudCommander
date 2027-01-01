package dynamodb

import "slices"

// Kind selects tables.
type Kind string

const (
	// KindThrottled has refused to read or write something.
	KindThrottled Kind = "throttled"
	KindStream    Kind = "stream"
	// KindUnprotected cannot be restored to an earlier point in time.
	KindUnprotected Kind = "unprotected"
)

// Filter is what the user wants to see of the tables of a stage.
type Filter struct {
	// Kinds is empty for all.
	Kinds []Kind `json:"kinds"`
	// Search is a part of the name, a key or what reads the stream.
	Search string `json:"search"`
}

func (f Filter) normalised() Filter {
	kinds := []Kind{}
	for _, kind := range []Kind{KindThrottled, KindStream, KindUnprotected} {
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
