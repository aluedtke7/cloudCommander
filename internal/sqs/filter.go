package sqs

import "slices"

// Kind selects queues.
type Kind string

const (
	// KindBacklog has a message that has been waiting for long.
	KindBacklog Kind = "backlog"
	// KindDeadLetters has messages in its dead-letter queue.
	KindDeadLetters Kind = "deadLetters"
	KindFIFO        Kind = "fifo"
	// KindUnprotected has no dead-letter queue and is none.
	KindUnprotected Kind = "unprotected"
)

// Filter is what the user wants to see of the queues of a stage.
type Filter struct {
	// Kinds is empty for all.
	Kinds []Kind `json:"kinds"`
	// Search is a part of the name or of a consumer.
	Search string `json:"search"`
}

func (f Filter) normalised() Filter {
	kinds := []Kind{}
	for _, kind := range []Kind{KindBacklog, KindDeadLetters, KindFIFO, KindUnprotected} {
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
