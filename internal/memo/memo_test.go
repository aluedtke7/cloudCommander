package memo

import (
	"testing"
	"testing/synctest"
	"time"
)

// The clock stands still in a synctest bubble, as it does for a moment on Windows.
func TestMemoReadsAgainIfTheClockStandsStill(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var m Memo[int]
		reads := 0
		for want := 1; want <= 2; want++ {
			got, err := m.Get(t.Context(), "key", time.Now(), func() (int, error) { reads++; return reads, nil })
			if err != nil || got != want {
				t.Errorf("Get = %d, %v, want %d", got, err, want)
			}
		}
	})
}
