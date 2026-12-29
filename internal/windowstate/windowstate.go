// Package windowstate remembers which windows were open, where, and with which tabs.
package windowstate

import (
	"encoding/json"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/aluedtke7/cloudCommander/internal/jsonfile"
)

// saveDelay bundles the many events of one drag into a single write.
const saveDelay = 500 * time.Millisecond

// Rect is a rectangle in device independent pixels.
type Rect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Window is what is needed to open a window again. Bounds are those of the
// window when it is not maximised.
type Window struct {
	ID        string `json:"id"`
	Bounds    Rect   `json:"bounds"`
	Maximised bool   `json:"maximised"`
	// Zoom is the text size, where 1 is the actual size and 0 means that the user
	// has not changed it.
	Zoom float64 `json:"zoom,omitempty"`
	// Tabs belong to the page in the window, nothing else reads them.
	Tabs json.RawMessage `json:"tabs,omitempty"`
}

// Fit returns r if the window can be used there on the given screens. Otherwise,
// for example after a monitor was unplugged, it returns a rectangle in the
// middle of a screen, no larger than that screen.
func (r Rect) Fit(screens []Rect) Rect {
	if len(screens) == 0 {
		return r
	}
	target := screens[0]
	reachable := false
	left, top, right, bottom := target.X, target.Y, target.X+target.Width, target.Y+target.Height
	for _, s := range screens {
		if r.reachableOn(s) {
			target, reachable = s, true
		}
		left, top = min(left, s.X), min(top, s.Y)
		right, bottom = max(right, s.X+s.Width), max(bottom, s.Y+s.Height)
	}
	// A window may span several screens on purpose.
	if reachable && r.Width <= right-left && r.Height <= bottom-top {
		return r
	}
	width, height := min(r.Width, target.Width), min(r.Height, target.Height)
	return Rect{
		X:      target.X + (target.Width-width)/2,
		Y:      target.Y + (target.Height-height)/2,
		Width:  width,
		Height: height,
	}
}

// reachableOn reports whether enough of the top edge is on screen s to grab and
// move the window.
func (r Rect) reachableOn(s Rect) bool {
	const grip = 80
	overlap := min(r.X+r.Width, s.X+s.Width) - max(r.X, s.X)
	return overlap >= grip && r.Y >= s.Y && r.Y <= s.Y+s.Height-grip
}

// Session keeps the open windows and writes them to a file.
type Session struct {
	path    string
	onError func(error)

	mu      sync.Mutex
	windows []Window // the one used last comes last
	timer   *time.Timer
}

// Open reads the last session from path. The returned one is usable even if err
// is not nil.
func Open(path string, onError func(error)) (*Session, error) {
	s := &Session{path: path, onError: onError}
	err := jsonfile.Read(path, &s.windows)
	if err != nil {
		s.windows = nil
	}
	return s, err
}

// Windows returns the open windows. The one used last comes last.
func (s *Session) Windows() []Window {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.windows)
}

// Window returns the window with the given ID, or an empty one.
func (s *Session) Window(id string) Window {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.index(id); i >= 0 {
		return s.windows[i]
	}
	return Window{}
}

// Clear forgets all windows.
func (s *Session) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.windows = nil
	s.saveSoon()
}

// Add records a new window and returns it with an ID that no other one has.
func (s *Session) Add(window Window) Window {
	s.mu.Lock()
	defer s.mu.Unlock()
	for n := 1; window.ID == "" || s.index(window.ID) >= 0; n++ {
		window.ID = "main-" + strconv.Itoa(n)
	}
	s.windows = append(s.windows, window)
	s.saveSoon()
	return window
}

// Remove forgets a window that the user has closed.
func (s *Session) Remove(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.windows = slices.DeleteFunc(s.windows, func(w Window) bool { return w.ID == id })
	s.saveSoon()
}

// Place records where a window is. The bounds of a maximised one do not count.
func (s *Session) Place(id string, bounds Rect, maximised bool) {
	s.change(id, func(w *Window) bool {
		if maximised {
			bounds = w.Bounds
		}
		changed := w.Bounds != bounds || w.Maximised != maximised
		w.Bounds, w.Maximised = bounds, maximised
		return changed
	})
}

// SetZoom records the text size of a window.
func (s *Session) SetZoom(id string, level float64) {
	s.change(id, func(w *Window) bool {
		changed := w.Zoom != level
		w.Zoom = level
		return changed
	})
}

// SetTabs records what a window shows.
func (s *Session) SetTabs(id string, tabs json.RawMessage) {
	s.change(id, func(w *Window) bool {
		w.Tabs = tabs
		return true
	})
}

// Used records that the user has turned to a window.
func (s *Session) Used(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.index(id); i >= 0 && i < len(s.windows)-1 {
		window := s.windows[i]
		s.windows = append(slices.Delete(s.windows, i, i+1), window)
		s.saveSoon()
	}
}

// change applies edit to a window, which reports whether it changed anything.
// Late news of a window that is closed already do not count.
func (s *Session) change(id string, edit func(*Window) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.index(id); i >= 0 && edit(&s.windows[i]) {
		s.saveSoon()
	}
}

func (s *Session) index(id string) int {
	return slices.IndexFunc(s.windows, func(w Window) bool { return w.ID == id })
}

func (s *Session) saveSoon() {
	if s.timer == nil {
		s.timer = time.AfterFunc(saveDelay, s.Flush)
	}
}

// Flush writes a change that is still waiting.
func (s *Session) Flush() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.timer == nil {
		return
	}
	s.timer.Stop()
	s.timer = nil
	if err := jsonfile.Write(s.path, s.windows); err != nil {
		s.onError(err)
	}
}
