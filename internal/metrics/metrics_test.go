package metrics

import (
	"testing"
	"time"
)

func TestResolution(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	for age, want := range map[time.Duration]time.Duration{time.Hour: time.Minute, 20 * day: 5 * time.Minute, 90 * day: time.Hour} {
		if got := Resolution(now.Add(-age), now); got != want {
			t.Errorf("Resolution(%s ago) = %s, want %s", age, got, want)
		}
	}
}

func TestWhole(t *testing.T) {
	for _, tt := range []struct{ length, unit, want time.Duration }{
		{time.Hour, time.Minute, time.Hour},
		{time.Hour + 59*time.Second, time.Minute, 61 * time.Minute},
		{day, time.Minute, day},
		{36 * time.Hour, time.Minute, 18 * time.Hour},
		{90 * day, time.Hour, day},
		{0, time.Minute, time.Minute},
	} {
		if got := Whole(tt.length, tt.unit); got != tt.want {
			t.Errorf("Whole(%s, %s) = %s, want %s", tt.length, tt.unit, got, tt.want)
		}
	}
}

func TestHistory(t *testing.T) {
	start := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	got := History([]Point{{start.Add(-time.Second), 1}, {start.Add(time.Minute), 2}, {start.Add(3 * time.Minute), 3}}, start, time.Minute, 3)
	if len(got) != 3 || got[0] != nil || got[1] == nil || *got[1] != 2 || got[2] != nil {
		t.Errorf("History = %v", got)
	}
}

func TestHighest(t *testing.T) {
	if got := Highest(nil); got != nil {
		t.Errorf("without points: %v", *got)
	}
	if got := Highest([]Point{{Value: 1}, {Value: 3}, {Value: 2}}); got == nil || *got != 3 {
		t.Errorf("Highest = %v", got)
	}
}

func TestSums(t *testing.T) {
	one, two := 1.0, 2.0
	if got := Add([]*float64{nil, &one, &one}, []*float64{nil, nil, &two}); got[0] != nil || *got[1] != 1 || *got[2] != 3 || one != 1 {
		t.Errorf("Add = %v", got)
	}
	if got := Total(nil); got != nil {
		t.Errorf("without points: %v", *got)
	}
	if got := Total([]Point{{Value: 1}, {Value: 2}}); got == nil || *got != 3 {
		t.Errorf("Total = %v", got)
	}
}
