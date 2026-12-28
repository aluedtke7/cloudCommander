package lambda

import (
	"slices"

	"github.com/aluedtke7/cloudCommander/internal/period"
)

// Trait is something about a function that needs attention.
type Trait string

const (
	TraitErrors    Trait = "errors"
	TraitThrottled Trait = "throttled"
	TraitOutdated  Trait = "outdated"
)

// InvocationKind selects invocations.
type InvocationKind string

const (
	InvocationsAll    InvocationKind = "all"
	InvocationsFailed InvocationKind = "failed"
	InvocationsCold   InvocationKind = "cold" // with a cold start
)

// Filter is what the user wants to see of the functions of a stage.
type Filter struct {
	// Traits is empty for all.
	Traits []Trait `json:"traits"`
	// Range is what the numbers and invocations are about.
	period.Range
	// Runtime is empty for all.
	Runtime string `json:"runtime"`
	// Search is a part of the name or of what triggers the function.
	Search string `json:"search"`
	// Invocations applies to the view of a function.
	Invocations InvocationKind `json:"invocations"`
}

const defaultHours = 24

func (f Filter) normalised() Filter {
	traits := []Trait{}
	for _, trait := range []Trait{TraitErrors, TraitThrottled, TraitOutdated} {
		if slices.Contains(f.Traits, trait) {
			traits = append(traits, trait)
		}
	}
	if f.Invocations != InvocationsFailed && f.Invocations != InvocationsCold {
		f.Invocations = InvocationsAll
	}
	f.Traits, f.Range = traits, f.Normalised(defaultHours)
	return f
}

// Filter returns the filter the user last chose in a stage.
func (s *Service) Filter(stageID string) Filter { return s.filters.Get(stageID).normalised() }

// SaveFilter remembers a filter.
func (s *Service) SaveFilter(stageID string, filter Filter) error {
	return s.filters.Set(stageID, filter.normalised())
}
