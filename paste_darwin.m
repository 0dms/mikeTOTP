#import <ApplicationServices/ApplicationServices.h>
#import <Cocoa/Cocoa.h>

int pasteAllowed(void) { return AXIsProcessTrusted() ? 1 : 0; }

int pasteKeysHeld(void) {
	CGEventFlags held = CGEventSourceFlagsState(kCGEventSourceStateHIDSystemState);
	return (held & (kCGEventFlagMaskShift | kCGEventFlagMaskControl |
	                kCGEventFlagMaskAlternate | kCGEventFlagMaskCommand |
	                kCGEventFlagMaskSecondaryFn)) != 0;
}

// pasteKeyCode finds the key that means Cmd+V in the current keyboard layout,
// falling back to its ANSI position. Layouts may only be read on the main thread.
CGKeyCode pasteKeyCode(CGEventSourceRef source) {
	const CGKeyCode ansiV = 9;
	CGKeyCode found = ansiV;
	for (int i = -1; i < 128; i++) { // the usual position first
		CGKeyCode code = i < 0 ? ansiV : (CGKeyCode)i;
		CGEventRef e = CGEventCreateKeyboardEvent(source, code, true);
		if (e == NULL) {
			continue;
		}
		CGEventSetFlags(e, kCGEventFlagMaskCommand);
		BOOL match = [[NSEvent eventWithCGEvent:e].characters isEqualToString:@"v"];
		CFRelease(e);
		if (match) {
			found = code;
			break;
		}
	}
	return found;
}

// sendPaste presses Cmd+V in the active application.
int sendPaste(void) {
	__block int ok = 0;
	dispatch_sync(dispatch_get_main_queue(), ^{
		@autoreleasepool {
			CGEventSourceRef source = CGEventSourceCreate(kCGEventSourceStatePrivate);
			CGKeyCode v = pasteKeyCode(source);
			CGEventRef down = CGEventCreateKeyboardEvent(source, v, true);
			CGEventRef up = CGEventCreateKeyboardEvent(source, v, false);
			if (down != NULL && up != NULL) {
				CGEventSetFlags(down, kCGEventFlagMaskCommand);
				CGEventSetFlags(up, kCGEventFlagMaskCommand);
				CGEventPost(kCGSessionEventTap, down);
				CGEventPost(kCGSessionEventTap, up);
				ok = 1;
			}
			if (down != NULL) CFRelease(down);
			if (up != NULL) CFRelease(up);
			if (source != NULL) CFRelease(source);
		}
	});
	return ok;
}
