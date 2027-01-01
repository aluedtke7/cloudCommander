package apigateway

import (
	"slices"

	"github.com/aluedtke7/cloudCommander/internal/period"
)

// Choice selects stages.
type Choice string

const (
	// ChoiceFailed has answers with 5xx.
	ChoiceFailed    Choice = "failed"
	ChoiceREST      Choice = "rest"
	ChoiceHTTP      Choice = "http"
	ChoiceWebSocket Choice = "websocket"
)

// Filter is what the user wants to see of the stages of all APIs.
type Filter struct {
	// Kinds is empty for all.
	Kinds []Choice `json:"kinds"`
	// Search is a part of the name, the stage, the ID or an address.
	Search string `json:"search"`
	// Range and Requests apply to the calls of a stage.
	period.Range
	Requests RequestKind `json:"requests"`
}

// defaultHours is as long as the numbers go back.
const defaultHours = 3

func (f Filter) normalised() Filter {
	kinds := []Choice{}
	for _, kind := range []Choice{ChoiceFailed, ChoiceREST, ChoiceHTTP, ChoiceWebSocket} {
		if slices.Contains(f.Kinds, kind) {
			kinds = append(kinds, kind)
		}
	}
	f.Kinds, f.Range = kinds, f.Normalised(defaultHours)
	if !slices.Contains([]RequestKind{RequestsFailed, RequestsRejected, RequestsSlow}, f.Requests) {
		f.Requests = RequestsAll
	}
	return f
}

// Filter returns the filter the user last chose in a stage of the app.
func (s *Service) Filter(stageID string) Filter { return s.filters.Get(stageID).normalised() }

// SaveFilter remembers a filter.
func (s *Service) SaveFilter(stageID string, filter Filter) error {
	return s.filters.Set(stageID, filter.normalised())
}
