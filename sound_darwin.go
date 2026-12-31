package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#include <stdlib.h>
#import <Cocoa/Cocoa.h>

static int soundExists(const char *name) {
	@autoreleasepool { return [NSSound soundNamed:@(name)] != nil; }
}
static void playSound(const char *name) {
	@autoreleasepool {
		NSString *s = @(name);
		dispatch_async(dispatch_get_main_queue(), ^{
			NSSound *sound = [NSSound soundNamed:s];
			[sound stop]; // restart if it is still playing
			[sound play];
		});
	}
}
*/
import "C"
import "unsafe"

const soundSupported = true

// Built-in macOS sounds.
const (
	soundCopied   = "Tink"
	soundExpiring = "Morse"
	soundFailed   = "Basso"
)

func soundExists(name string) bool {
	n := C.CString(name)
	defer C.free(unsafe.Pointer(n))
	return C.soundExists(n) != 0
}

func playSound(name string) {
	n := C.CString(name)
	defer C.free(unsafe.Pointer(n))
	C.playSound(n)
}
