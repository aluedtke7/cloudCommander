package parameters

import "slices"

// Kind selects parameters.
type Kind string

const (
	KindSecret Kind = "secret"
	// KindRecent has been changed in the last days.
	KindRecent Kind = "recent"
)

// Filter is what the user wants to see of the parameters of a stage.
type Filter struct {
	// Kinds is empty for all.
	Kinds []Kind `json:"kinds"`
	// Search is a part of the name or of a value that is not secret.
	Search string `json:"search"`
	// Flat shows full names instead of folders.
	Flat bool `json:"flat"`
	// Open are the folders whose parameters are shown, such as /orders/db.
	Open []string `json:"open"`
}

func (f Filter) normalised() Filter {
	kinds := []Kind{}
	for _, kind := range []Kind{KindSecret, KindRecent} {
		if slices.Contains(f.Kinds, kind) {
			kinds = append(kinds, kind)
		}
	}
	f.Kinds = kinds
	if f.Open == nil {
		f.Open = []string{}
	}
	return f
}

// Filter returns the filter the user last chose in a stage.
func (s *Service) Filter(stageID string) Filter { return s.filters.Get(stageID).normalised() }

// SaveFilter remembers a filter.
func (s *Service) SaveFilter(stageID string, filter Filter) error {
	return s.filters.Set(stageID, filter.normalised())
}
