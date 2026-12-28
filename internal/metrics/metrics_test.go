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
