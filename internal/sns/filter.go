package sns

import "slices"

// Kind selects topics.
type Kind string

const (
	// KindFailed has messages that could not be delivered.
	KindFailed Kind = "failed"
	// KindPending has a subscription that nobody has confirmed.
	KindPending Kind = "pending"
	// KindUnsubscribed has nobody who receives its messages.
	KindUnsubscribed Kind = "unsubscribed"
	KindFIFO         Kind = "fifo"
)

// Filter is what the user wants to see of the topics of a stage.
type Filter struct {
	// Kinds is empty for all.
	Kinds []Kind `json:"kinds"`
	// Search is a part of the name or of a target.
	Search string `json:"search"`
}

func (f Filter) normalised() Filter {
	kinds := []Kind{}
	for _, kind := range []Kind{KindFailed, KindPending, KindUnsubscribed, KindFIFO} {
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
