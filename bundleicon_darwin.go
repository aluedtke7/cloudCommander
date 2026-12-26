//go:build !server

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa

#import <Cocoa/Cocoa.h>

// An empty image restores the icon built into the app.
static void setBundleIcon(const void *bytes, int length, bool onlyIfMissing) {
	NSData *data = length > 0 ? [NSData dataWithBytes:bytes length:length] : nil;
	dispatch_async(dispatch_get_main_queue(), ^{
		NSString *app = [[NSBundle mainBundle] bundlePath];
		if (![[app pathExtension] isEqualToString:@"app"]) {
			return; // a development build without a bundle
		}
		// macOS keeps the icon in a file with this name.
		BOOL present = [[NSFileManager defaultManager] fileExistsAtPath:[app stringByAppendingPathComponent:@"Icon\r"]];
		if (data == nil ? !present : (present && onlyIfMissing)) {
			return;
		}
		NSImage *image = data == nil ? nil : [[[NSImage alloc] initWithData:data] autorelease];
		if (![[NSWorkspace sharedWorkspace] setIcon:image forFile:app options:0]) {
			NSLog(@"cloudCommander: could not change the icon of the app, it may be in a read-only folder");
		}
	});
}
*/
import "C"

import (
	"unsafe"

	"github.com/aluedtke7/cloudCommander/internal/settings"
)

// setBundleIcon gives the app on disk the chosen icon, so the Dock and the
// Finder show it while the app is not running. An update replaces the app and
// with it the icon, so this is also called on start, with onlyIfMissing.
func setBundleIcon(icon settings.Icon, onlyIfMissing bool) {
	if icon == settings.IconGlass {
		C.setBundleIcon(nil, 0, C.bool(onlyIfMissing))
		return
	}
	data := iconImage(icon)
	C.setBundleIcon(unsafe.Pointer(&data[0]), C.int(len(data)), C.bool(onlyIfMissing))
}
