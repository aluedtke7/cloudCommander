package windowstate

import (
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"
)

func openTracker(t *testing.T, path string) *Tracker {
	t.Helper()
	tr, err := Open(path, func(err error) { t.Errorf("save: %v", err) })
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return tr
}

func TestFlushSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "window.json")
	want := State{Bounds: Rect{10, 20, 800, 600}}
	tr := openTracker(t, path)
	tr.Update(want.Bounds, false)
	tr.Flush()
	if got := openTracker(t, path).State(); got != want {
		t.Errorf("State = %+v, want %+v", got, want)
	}
}

func TestUpdateSavesAfterDelay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "window.json")
	synctest.Test(t, func(t *testing.T) {
		tr := openTracker(t, path)
		tr.Update(Rect{0, 0, 800, 600}, false)
		if got := openTracker(t, path).State(); got != (State{}) {
			t.Errorf("saved %+v before the delay", got)
		}
		time.Sleep(saveDelay)
		synctest.Wait()
		if got := openTracker(t, path).State(); got != tr.State() {
			t.Errorf("saved %+v, want %+v", got, tr.State())
		}
	})
}

func TestMaximisedKeepsNormalBounds(t *testing.T) {
	tr := openTracker(t, filepath.Join(t.TempDir(), "window.json"))
	normal := Rect{10, 20, 800, 600}
	tr.Update(normal, false)
	tr.Update(Rect{0, 0, 1920, 1080}, true)
	if got, want := tr.State(), (State{Bounds: normal, Maximised: true}); got != want {
		t.Errorf("State = %+v, want %+v", got, want)
	}
	tr.Flush()
}

func TestFit(t *testing.T) {
	laptop := Rect{0, 30, 1512, 900}
	external := Rect{1512, 0, 2560, 1400}
	both := []Rect{laptop, external}
	tests := []struct {
		name    string
		rect    Rect
		screens []Rect
		want    Rect
	}{
		{"main screen", Rect{100, 100, 800, 600}, both, Rect{100, 100, 800, 600}},
		{"second screen", Rect{2000, 300, 800, 600}, both, Rect{2000, 300, 800, 600}},
		{"spans both screens", Rect{100, 100, 3000, 700}, both, Rect{100, 100, 3000, 700}},
		{"unplugged screen", Rect{2000, 300, 800, 600}, []Rect{laptop}, Rect{356, 180, 800, 600}},
		{"larger than the remaining screen", Rect{0, 30, 3000, 1300}, []Rect{laptop}, laptop},
		{"only a sliver visible", Rect{-780, 100, 800, 600}, []Rect{laptop}, Rect{356, 180, 800, 600}},
		{"title bar above the screen", Rect{100, -50, 800, 600}, []Rect{laptop}, Rect{356, 180, 800, 600}},
		{"title bar below the screen", Rect{100, 920, 800, 600}, []Rect{laptop}, Rect{356, 180, 800, 600}},
		{"screens unknown", Rect{100, 100, 800, 600}, nil, Rect{100, 100, 800, 600}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.rect.Fit(tt.screens); got != tt.want {
				t.Errorf("Fit = %+v, want %+v", got, tt.want)
			}
		})
	}
}
