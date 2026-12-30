package main

/*
#cgo LDFLAGS: -framework ServiceManagement
#include <stdlib.h>
#include <string.h>
#import <Foundation/Foundation.h>
#import <ServiceManagement/ServiceManagement.h>

static int loginSupported(void) {
	@autoreleasepool {
		if (@available(macOS 13.0, *)) return NSBundle.mainBundle.bundleIdentifier != nil;
		return 0;
	}
}
// 0: off, 1: on, 2: waiting for approval in System Settings.
static int loginState(void) {
	@autoreleasepool {
		if (@available(macOS 13.0, *)) {
			switch (SMAppService.mainAppService.status) {
			case SMAppServiceStatusEnabled: return 1;
			case SMAppServiceStatusRequiresApproval: return 2;
			default: return 0;
			}
		}
		return 0;
	}
}
// Returns NULL on success, otherwise a message to free.
static char *setLogin(int on) {
	@autoreleasepool {
		if (@available(macOS 13.0, *)) {
			NSError *err = nil;
			SMAppService *app = SMAppService.mainAppService;
			BOOL ok = on ? [app registerAndReturnError:&err] : [app unregisterAndReturnError:&err];
			if (ok) return NULL;
			return strdup((err.localizedDescription ?: @"unknown error").UTF8String);
		}
		return strdup("requires macOS 13 or later");
	}
}
static void openLoginSettings(void) {
	@autoreleasepool {
		if (@available(macOS 13.0, *)) [SMAppService openSystemSettingsLoginItems];
	}
}
*/
import "C"
import (
	"errors"
	"unsafe"
)

// loginSupported is false for the standalone binary: only an app bundle can be
// a login item.
func loginSupported() bool { return C.loginSupported() != 0 }
func loginEnabled() bool   { return C.loginState() == 1 }

// setLogin adds or removes the running app bundle as a login item.
func setLogin(on bool) error {
	msg := C.setLogin(C.int(b2i(on)))
	if on && C.loginState() == 2 {
		C.free(unsafe.Pointer(msg))
		C.openLoginSettings()
		return errLoginApproval
	}
	if msg != nil {
		defer C.free(unsafe.Pointer(msg))
		return errors.New(C.GoString(msg))
	}
	return nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
