package main

import (
	"slices"
	"sync"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestZoomOffersThreeSmallerSizes(t *testing.T) {
	if slices.Index(zoomLevels, 1) != 3 || !slices.IsSorted(zoomLevels) {
		t.Errorf("zoomLevels = %v", zoomLevels)
	}
}

func TestZoomStepsThroughAllLevels(t *testing.T) {
	last := len(zoomLevels) - 1
	for i, level := range zoomLevels {
		current := float64(float32(level)) // as macOS returns it
		if got, want := zoomAfter(zoomIn, current), zoomLevels[min(i+1, last)]; got != want {
			t.Errorf("zoom in from %v = %v, want %v", level, got, want)
		}
		if got, want := zoomAfter(zoomOut, current), zoomLevels[max(i-1, 0)]; got != want {
			t.Errorf("zoom out from %v = %v, want %v", level, got, want)
		}
		if got := zoomAfter(actualSize, current); got != 1 {
			t.Errorf("actual size from %v = %v", level, got)
		}
	}
}

// fakeWindow only knows its zoom.
type fakeWindow struct {
	application.Window
	mu    sync.Mutex
	level float64
	told  any // what its page heard last
}

func (w *fakeWindow) GetZoom() float64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.level
}

func (w *fakeWindow) SetZoom(level float64) application.Window {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.level = level
	return w
}

func (w *fakeWindow) DispatchWailsEvent(event *application.CustomEvent) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.told = event.Data
}

func TestQuickZoomLosesNoStep(t *testing.T) {
	for range 200 {
		window := &fakeWindow{level: 1}
		var saved float64
		var wg sync.WaitGroup
		for range 5 {
			wg.Go(func() { zoom(window, zoomIn, func(level float64) { saved = level }) })
		}
		wg.Wait()
		if window.level != 1.5 || window.told != 1.5 || saved != 1.5 {
			t.Fatalf("level = %v, page was told %v, saved %v, want 1.5", window.level, window.told, saved)
		}
	}
}

func TestSavedZoomIsOneOfTheLevels(t *testing.T) {
	for saved, want := range map[float64]float64{0: 1, 0.7: 0.7, 1: 1, 2: 2, 0.05: 1, -1: 1, 50: 1} {
		if got := savedZoom(saved); got != want {
			t.Errorf("savedZoom(%v) = %v, want %v", saved, got, want)
		}
	}
}
