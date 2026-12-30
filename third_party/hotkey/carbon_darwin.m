// mikeTOTP patch: shortcuts through Carbon RegisterEventHotKey. Unlike an event
// tap this needs no Accessibility permission, but it cannot express Fn.

//go:build darwin

#include <stdint.h>
#import <Carbon/Carbon.h>
#import <Cocoa/Cocoa.h>

extern void keydownCallback(uintptr_t handle);
extern void keyupCallback(uintptr_t handle);

#define CARBON_SIGNATURE 'mTTP'

static OSStatus carbonHandler(EventHandlerCallRef next, EventRef event,
                              void *userInfo) {
	EventHotKeyID hk;
	OSStatus err = GetEventParameter(event, kEventParamDirectObject,
	                                 typeEventHotKeyID, NULL, sizeof(hk), NULL,
	                                 &hk);
	if (err != noErr || hk.signature != CARBON_SIGNATURE) {
		return eventNotHandledErr;
	}
	if (GetEventKind(event) == kEventHotKeyPressed) {
		keydownCallback(hk.id);
	} else {
		keyupCallback(hk.id);
	}
	return noErr;
}

// registerCarbon returns NULL if macOS refuses the shortcut.
void *registerCarbon(uint32_t handle, uint32_t code, uint32_t mods) {
	__block EventHotKeyRef ref = NULL;
	dispatch_sync(dispatch_get_main_queue(), ^{
		static BOOL installed = NO;
		if (!installed) {
			EventTypeSpec types[] = {
				{kEventClassKeyboard, kEventHotKeyPressed},
				{kEventClassKeyboard, kEventHotKeyReleased},
			};
			if (InstallEventHandler(GetEventDispatcherTarget(), carbonHandler,
			                        2, types, NULL, NULL) != noErr) {
				return;
			}
			installed = YES;
		}
		EventHotKeyID hk = {CARBON_SIGNATURE, handle};
		if (RegisterEventHotKey(code, mods, hk, GetEventDispatcherTarget(), 0,
		                        &ref) != noErr) {
			ref = NULL;
		}
	});
	return ref;
}

void unregisterCarbon(void *ref) {
	dispatch_sync(dispatch_get_main_queue(), ^{
		UnregisterEventHotKey((EventHotKeyRef)ref);
	});
}
