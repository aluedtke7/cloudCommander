package main

import (
	"slices"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// zoomEvent tells the page of a window how large it is shown.
const zoomEvent = "window:zoom"

func init() {
	application.RegisterEvent[float64](zoomEvent)
}

// zoomLevels are the text sizes on offer. Wails itself has no upper limit and
// never goes below the actual size.
var zoomLevels = []float64{0.7, 0.8, 0.9, 1, 1.1, 1.2, 1.3, 1.4, 1.5, 1.75, 2}

// savedZoom returns the level that was saved for a window, or the actual size if
// there is none that the app offers.
func savedZoom(level float64) float64 {
	if slices.Contains(zoomLevels, level) {
		return level
	}
	return 1
}

// zoomAfter returns the level that a command of the menu leads to.
func zoomAfter(command string, current float64) float64 {
	// The web view does not return exactly what was set.
	const tolerance = 0.01
	first, last := zoomLevels[0], zoomLevels[len(zoomLevels)-1]
	switch command {
	case zoomIn:
		for _, level := range zoomLevels {
			if level > current+tolerance {
				return level
			}
		}
		return last
	case zoomOut:
		smaller := first
		for _, level := range zoomLevels {
			if level < current-tolerance {
				smaller = level
			}
		}
		return smaller
	}
	return 1
}

// zooming lets one change end before the next begins, as Wails runs every
// command of a menu in a goroutine of its own.
var zooming sync.Mutex

// zoom changes the text size of a window and passes it on to save.
func zoom(window application.Window, command string, save func(level float64)) {
	zooming.Lock()
	defer zooming.Unlock()
	level := zoomAfter(command, window.GetZoom())
	setZoom(window, level)
	save(level)
}

func setZoom(window application.Window, level float64) {
	window.SetZoom(level)
	window.DispatchWailsEvent(&application.CustomEvent{Name: zoomEvent, Data: level})
}
