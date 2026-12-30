package main

/*
#cgo LDFLAGS: -framework ApplicationServices
#include <ApplicationServices/ApplicationServices.h>

static int requestAccessibility(void) {
	const void *k[] = { kAXTrustedCheckOptionPrompt };
	const void *v[] = { kCFBooleanTrue };
	CFDictionaryRef o = CFDictionaryCreate(NULL, k, v, 1,
		&kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	int ok = AXIsProcessTrustedWithOptions(o);
	CFRelease(o);
	return ok;
}
*/
import "C"
import "strings"

// needsShortcutPermission reports whether a normalized shortcut needs
// Accessibility access. Only Fn shortcuts do.
func needsShortcutPermission(s string) bool { return strings.HasPrefix(s, "FN+") }

// requestShortcutPermission reports whether macOS allows Fn shortcuts. If
// not, macOS shows its permission dialog and lists the app in the Accessibility
// settings, where only the user can enable it.
func requestShortcutPermission() bool { return C.requestAccessibility() != 0 }
