package dashboards

import (
	"slices"
	"time"
)

// Range is the period a dashboard shows.
type Range struct {
	// Hours is how far it goes back, unless From is set.
	Hours int `json:"hours"`
	// From and To are a period the user has chosen. Both are set, or none.
	From *time.Time `json:"from"`
	To   *time.Time `json:"to"`
}

const defaultHours = 3

// ranges are the ones the user can choose from, in hours.
var ranges = []int{1, 3, 12, 24, 7 * 24}

func (r Range) normalised() Range {
	if !slices.Contains(ranges, r.Hours) {
		r.Hours = defaultHours
	}
	if r.From == nil || r.To == nil || !r.From.Before(*r.To) {
		r.From, r.To = nil, nil
	}
	return r
}

// bounds returns the begin and the end.
func (r Range) bounds(now time.Time) (start, end time.Time) {
	r = r.normalised()
	if r.From != nil {
		return *r.From, *r.To
	}
	return now.Add(-time.Duration(r.Hours) * time.Hour), now
}

// steps are the periods for which numbers are put together.
var steps = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, 6 * time.Hour, 24 * time.Hour}

const (
	// maxPoints is how many numbers a line may have. More cannot be told apart.
	maxPoints = 400
	// defaultStep is for metrics that name none. Most services report that often.
	defaultStep = 5 * time.Minute
	day         = 24 * time.Hour
)

// stepFor returns how much time a number is about: what the author wants, or
// more if the period is too long for that or if AWS has forgotten the details.
func stepFor(wanted time.Duration, start, end, now time.Time) time.Duration {
	if wanted <= 0 {
		wanted = defaultStep
	}
	least := end.Sub(start) / maxPoints
	switch age := now.Sub(start); {
	case age > 63*day:
		least = max(least, time.Hour)
	case age > 15*day:
		least = max(least, 5*time.Minute)
	case age > 3*time.Hour:
		least = max(least, time.Minute)
	}
	if wanted >= least {
		return wanted
	}
	for _, step := range steps {
		if step >= least {
			return step
		}
	}
	return steps[len(steps)-1]
}

// Range returns the period the user last chose in a stage.
func (s *Service) Range(stageID string) Range { return s.ranges.Get(stageID).normalised() }

// SaveRange remembers a period.
func (s *Service) SaveRange(stageID string, r Range) error {
	return s.ranges.Set(stageID, r.normalised())
}
