package main

import (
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
var zoomLevels = []float64{0.8, 0.9, 1, 1.1, 1.2, 1.3, 1.4, 1.5, 1.75, 2}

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

// zoom changes the text size of a window.
func zoom(window application.Window, command string) {
	zooming.Lock()
	defer zooming.Unlock()
	level := zoomAfter(command, window.GetZoom())
	window.SetZoom(level)
	window.DispatchWailsEvent(&application.CustomEvent{Name: zoomEvent, Data: level})
}
