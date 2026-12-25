//go:build !server

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa

#import <Cocoa/Cocoa.h>

static void setAppearance(int theme) {
	dispatch_async(dispatch_get_main_queue(), ^{
		NSAppearanceName name = theme == 1 ? NSAppearanceNameAqua : NSAppearanceNameDarkAqua;
		[NSApplication sharedApplication].appearance = theme == 0 ? nil : [NSAppearance appearanceNamed:name];
	});
}
*/
import "C"

import "github.com/aluedtke7/cloudCommander/internal/settings"

// setAppearance makes everything macOS draws, such as the frosted sidebar and
// the window buttons, follow theme.
func setAppearance(theme settings.Theme) {
	switch theme {
	case settings.ThemeLight:
		C.setAppearance(1)
	case settings.ThemeDark:
		C.setAppearance(2)
	default:
		C.setAppearance(0)
	}
}
