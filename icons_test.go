package main

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/aluedtke7/cloudCommander/internal/settings"
)

func TestIconImages(t *testing.T) {
	seen := map[string]settings.Icon{}
	for _, icon := range []settings.Icon{settings.IconGlass, settings.IconFlat, settings.IconNeon} {
		data := iconImage(icon)
		if _, err := png.Decode(bytes.NewReader(data)); err != nil {
			t.Errorf("icon %q: %v", icon, err)
		}
		if other, ok := seen[string(data)]; ok {
			t.Errorf("icons %q and %q are the same", icon, other)
		}
		seen[string(data)] = icon
	}
}
