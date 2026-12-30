package secretsmanager

import "slices"

// Kind selects secrets.
type Kind string

const (
	// KindOverdue should have been rotated already.
	KindOverdue Kind = "overdue"
	// KindUnrotated is never rotated.
	KindUnrotated Kind = "unrotated"
	// KindUnused has not been read for long.
	KindUnused Kind = "unused"
	// KindDeleted is marked for deletion.
	KindDeleted Kind = "deleted"
)

// Filter is what the user wants to see of the secrets of a stage.
type Filter struct {
	// Kinds is empty for all.
	Kinds []Kind `json:"kinds"`
	// Search is a part of the name.
	Search string `json:"search"`
}

func (f Filter) normalised() Filter {
	kinds := []Kind{}
	for _, kind := range []Kind{KindOverdue, KindUnrotated, KindUnused, KindDeleted} {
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
