package main

import (
	"maps"
	"slices"
	"testing"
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
