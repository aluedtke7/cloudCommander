package dashboards

import (
	"time"

	"github.com/aluedtke7/cloudCommander/internal/period"
)

// defaultHours is how far a dashboard goes back until the user chooses a period.
const defaultHours = 3

func bounds(r period.Range, now time.Time) (start, end time.Time) {
	return r.Normalised(defaultHours).Bounds(now)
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
func (s *Service) Range(stageID string) period.Range {
	return s.ranges.Get(stageID).Normalised(defaultHours)
}

// SaveRange remembers a period.
func (s *Service) SaveRange(stageID string, r period.Range) error {
	return s.ranges.Set(stageID, r.Normalised(defaultHours))
}
