package main

import (
	_ "embed"

	"github.com/aluedtke7/cloudCommander/internal/settings"
)

// Wails reads the bytes after SetIcon has returned. Embedded ones stay valid.
var (
	//go:embed frontend/src/icons/glass.png
	iconGlass []byte
	//go:embed frontend/src/icons/flat.png
	iconFlat []byte
	//go:embed frontend/src/icons/neon.png
	iconNeon []byte
)

// iconImage returns the app icon as a PNG file.
func iconImage(icon settings.Icon) []byte {
	switch icon {
	case settings.IconFlat:
		return iconFlat
	case settings.IconNeon:
		return iconNeon
	default:
		return iconGlass
	}
}
