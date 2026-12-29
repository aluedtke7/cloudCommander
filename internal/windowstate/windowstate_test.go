package windowstate

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func openSession(t *testing.T, path string) *Session {
	t.Helper()
	s, err := Open(path, func(err error) { t.Errorf("save: %v", err) })
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return s
}

func ids(s *Session) (result []string) {
	for _, w := range s.Windows() {
		result = append(result, w.ID)
	}
	return result
}

func TestSessionSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "windows.json")
	s := openSession(t, path)
	first, second := s.Add(Window{}), s.Add(Window{Bounds: Rect{1, 2, 900, 700}})
	s.Place(first.ID, Rect{10, 20, 800, 600}, false)
	s.SetTabs(first.ID, json.RawMessage(`{"tabs":[1]}`))
	s.SetZoom(first.ID, 0.7)
	s.Flush()
	got := openSession(t, path).Windows()
	if len(got) != 2 || got[0].Bounds != (Rect{10, 20, 800, 600}) || got[0].Zoom != 0.7 || got[1].ID != second.ID {
		t.Fatalf("Windows = %+v", got)
	}
	var tabs struct{ Tabs []int }
	if err := json.Unmarshal(got[0].Tabs, &tabs); err != nil || len(tabs.Tabs) != 1 {
		t.Errorf("Tabs = %s, %v", got[0].Tabs, err)
	}
}

func TestIDsAreUnique(t *testing.T) {
	s := openSession(t, filepath.Join(t.TempDir(), "windows.json"))
	s.Add(Window{ID: "main-2"})
	s.Add(Window{})
	s.Add(Window{})
	s.Add(Window{ID: "main-2"})
	if got, want := ids(s), []string{"main-2", "main-1", "main-3", "main-4"}; !slices.Equal(got, want) {
		t.Errorf("IDs = %v, want %v", got, want)
	}
	s.Flush()
}

func TestClosedWindowsStayAway(t *testing.T) {
	s := openSession(t, filepath.Join(t.TempDir(), "windows.json"))
	a, b := s.Add(Window{}), s.Add(Window{})
	s.Used(a.ID)
	if got := ids(s); !slices.Equal(got, []string{b.ID, a.ID}) {
		t.Errorf("after Used: %v", got)
	}
	s.Remove(a.ID)
	s.Place(a.ID, Rect{0, 0, 1, 1}, false)
	s.SetTabs(a.ID, json.RawMessage(`1`))
	s.Used(a.ID)
	if got := ids(s); !slices.Equal(got, []string{b.ID}) {
		t.Errorf("after Remove: %v", got)
	}
	s.Flush()
}

func TestSavesAfterDelay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "windows.json")
	synctest.Test(t, func(t *testing.T) {
		s := openSession(t, path)
		s.Add(Window{})
		if got := openSession(t, path).Windows(); got != nil {
			t.Errorf("saved %+v before the delay", got)
		}
		time.Sleep(saveDelay)
		synctest.Wait()
		if got := openSession(t, path).Windows(); len(got) != 1 {
			t.Errorf("saved %+v", got)
		}
	})
}

func TestMaximisedKeepsNormalBounds(t *testing.T) {
	s := openSession(t, filepath.Join(t.TempDir(), "windows.json"))
	normal := Rect{10, 20, 800, 600}
	id := s.Add(Window{}).ID
	s.Place(id, normal, false)
	s.Place(id, Rect{0, 0, 1920, 1080}, true)
	if got := s.Window(id); got.Bounds != normal || !got.Maximised {
		t.Errorf("Window = %+v", got)
	}
	s.Flush()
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
