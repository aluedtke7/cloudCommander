package period

import (
	"testing"
	"time"
)

func TestNormalised(t *testing.T) {
	early, late := time.Unix(100, 0), time.Unix(200, 0)
	for name, tt := range map[string]struct {
		given, want Range
	}{
		"hours":           {Range{Hours: 5}, Range{Hours: 5}},
		"longest":         {Range{Hours: 90 * 24}, Range{Hours: 90 * 24}},
		"nothing":         {Range{}, Range{Hours: 24}},
		"too long":        {Range{Hours: 90*24 + 1}, Range{Hours: 24}},
		"custom":          {Range{Hours: 3, From: &early, To: &late}, Range{Hours: 3, From: &early, To: &late}},
		"without an end":  {Range{Hours: 3, From: &early}, Range{Hours: 3}},
		"ends too early":  {Range{Hours: 3, From: &late, To: &early}, Range{Hours: 3}},
		"a single moment": {Range{Hours: 3, From: &early, To: &early}, Range{Hours: 3, From: &early, To: &early}},
	} {
		if got := tt.given.Normalised(24); got != tt.want {
			t.Errorf("%s: %+v, want %+v", name, got, tt.want)
		}
	}
}

func TestBounds(t *testing.T) {
	now, from, to := time.Unix(10_000, 0), time.Unix(100, 0), time.Unix(200, 0)
	if start, end := (Range{Hours: 2}).Bounds(now); !start.Equal(now.Add(-2*time.Hour)) || !end.Equal(now) {
		t.Errorf("last hours: %v to %v", start, end)
	}
	if start, end := (Range{Hours: 2, From: &from, To: &to}).Bounds(now); !start.Equal(from) || !end.Equal(to) {
		t.Errorf("custom: %v to %v", start, end)
	}
}
