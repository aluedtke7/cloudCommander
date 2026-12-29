package main

import (
	"maps"
	"slices"
	"testing"

	"github.com/aluedtke7/cloudCommander/internal/windowstate"
)

func TestKeysBesidesTheMenu(t *testing.T) {
	for goos, want := range map[string][]string{
		"darwin":  {"ctrl+shift+tab", "ctrl+tab"},
		"windows": {"alt+f4"},
		"linux":   {"alt+f4"},
	} {
		if got := slices.Sorted(maps.Keys((&Windows{}).keyBindings(goos))); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", goos, got, want)
		}
	}
}

func TestAsksBeforeFrozenTabsGetLost(t *testing.T) {
	frozen := func() *mainWindow { return &mainWindow{state: ViewState{Tabs: 2, FrozenTabs: 1}} }
	discarded := frozen()
	discarded.discarded = true
	for name, tt := range map[string]struct {
		main map[string]*mainWindow
		want bool
	}{
		"other window open": {map[string]*mainWindow{"a": frozen(), "b": {}}, true},
		"last window":       {map[string]*mainWindow{"a": frozen()}, false},
		"nothing frozen":    {map[string]*mainWindow{"a": {}, "b": frozen()}, false},
		"user has agreed":   {map[string]*mainWindow{"a": discarded, "b": {}}, false},
		"closed already":    {map[string]*mainWindow{"b": frozen(), "c": {}}, false},
	} {
		if got := (&Windows{main: tt.main}).losesFrozenTabs("a"); got != tt.want {
			t.Errorf("%s: %v, want %v", name, got, tt.want)
		}
	}
}

func TestTextSizeSurvivesWithoutTheWindows(t *testing.T) {
	last := []windowstate.Window{{ID: "main-1", Zoom: 1.5}, {ID: "main-2", Zoom: 0.7, Maximised: true}}
	if got := windowsToOpen(last, true); len(got) != 2 || got[0].Zoom != 1.5 || got[1].Zoom != 0.7 {
		t.Errorf("restored: %+v", got)
	}
	if got := windowsToOpen(last, false); len(got) != 1 || got[0].Zoom != 0.7 || got[0].ID != "" || got[0].Maximised {
		t.Errorf("not restored: %+v", got)
	}
	for _, restore := range []bool{true, false} {
		if got := windowsToOpen(nil, restore); len(got) != 1 {
			t.Errorf("first start: %+v", got)
		}
	}
}
