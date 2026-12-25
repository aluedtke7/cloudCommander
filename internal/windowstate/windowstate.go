// Package windowstate remembers where a window was.
package windowstate

import (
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

// State is the size and position of a window. Bounds are those of the window
// when it is not maximised.
type State struct {
	Bounds    Rect `json:"bounds"`
	Maximised bool `json:"maximised"`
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

// Tracker keeps the latest state of a window and writes it to a file.
type Tracker struct {
	path    string
	onError func(error)

	mu    sync.Mutex
	state State
	timer *time.Timer
}

// Open reads the last state from path. The returned tracker is usable even if
// err is not nil.
func Open(path string, onError func(error)) (*Tracker, error) {
	t := &Tracker{path: path, onError: onError}
	err := jsonfile.Read(path, &t.state)
	if err != nil {
		t.state = State{}
	}
	return t, err
}

// State returns the latest state. Its bounds are empty if none was stored yet.
func (t *Tracker) State() State {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.state
}

// Update records the window's current state and saves it shortly afterwards.
func (t *Tracker) Update(bounds Rect, maximised bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	next := State{Bounds: bounds, Maximised: maximised}
	if maximised {
		next.Bounds = t.state.Bounds
	}
	if next == t.state {
		return
	}
	t.state = next
	if t.timer == nil {
		t.timer = time.AfterFunc(saveDelay, t.Flush)
	}
}

// Flush writes a change that is still waiting.
func (t *Tracker) Flush() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.timer == nil {
		return
	}
	t.timer.Stop()
	t.timer = nil
	if err := jsonfile.Write(t.path, t.state); err != nil {
		t.onError(err)
	}
}
