// Package period describes the time that lists and numbers are about.
package period

import "time"

// maxHours is how far back a period goes at most. AWS deletes older executions.
const maxHours = 90 * 24

// Range is a period the user has chosen.
type Range struct {
	// Hours is how far it goes back from now, unless From is set.
	Hours int `json:"hours"`
	// From and To are a period with a fixed begin and end. Both are set, or none.
	From *time.Time `json:"from"`
	To   *time.Time `json:"to"`
}

// Normalised returns the range without what is not usable.
func (r Range) Normalised(defaultHours int) Range {
	if r.Hours <= 0 || r.Hours > maxHours {
		r.Hours = defaultHours
	}
	if r.From == nil || r.To == nil || r.To.Before(*r.From) {
		r.From, r.To = nil, nil
	}
	return r
}

// Bounds returns the begin and the end of a normalised range.
func (r Range) Bounds(now time.Time) (start, end time.Time) {
	if r.From != nil {
		return *r.From, *r.To
	}
	return now.Add(-time.Duration(r.Hours) * time.Hour), now
}
