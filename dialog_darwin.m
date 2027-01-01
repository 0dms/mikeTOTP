#import <Cocoa/Cocoa.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#include <stdlib.h>
#include <string.h>

// Texts in the chosen language, in the order of setLabels in dialog_darwin.go
enum { labelCancel, labelName, labelSecret, labelShortcut, hintSecret, hintShortcut, labelGitHub, labelCount };
static NSString *labels[labelCount];

void setLabels(char **texts) {
	for (int i = 0; i < labelCount; i++) {
		labels[i] = [[NSString alloc] initWithUTF8String:texts[i]];
	}
}

static BOOL dialogOpen;            // main thread only
static NSTextField *shortcutField; // main thread only; nil without a dialog

// shortcutForKey names the shortcut for a key press, or returns nil if it is
// ordinary typing or editing. Key codes match those that get registered.
static NSString *shortcutForKey(unsigned short code, NSUInteger flags) {
	static const char *names[128] = {
		[0] = "A", [11] = "B", [8] = "C", [2] = "D", [14] = "E", [3] = "F",
		[5] = "G", [4] = "H", [34] = "I", [38] = "J", [40] = "K", [37] = "L",
		[46] = "M", [45] = "N", [31] = "O", [35] = "P", [12] = "Q", [15] = "R",
		[1] = "S", [17] = "T", [32] = "U", [9] = "V", [13] = "W", [7] = "X",
		[16] = "Y", [6] = "Z", [29] = "0", [18] = "1", [19] = "2", [20] = "3",
		[21] = "4", [23] = "5", [22] = "6", [26] = "7", [28] = "8", [25] = "9",
		[0x7A] = "F1", [0x78] = "F2", [0x63] = "F3", [0x76] = "F4",
		[0x60] = "F5", [0x61] = "F6", [0x62] = "F7", [0x64] = "F8",
		[0x65] = "F9", [0x6D] = "F10", [0x67] = "F11", [0x6F] = "F12",
	};
	if (code >= 128 || names[code] == NULL) {
		return nil;
	}
	NSString *key = @(names[code]);
	BOOL function = key.length > 1; // macOS always reports Fn with these
	NSUInteger strong = NSEventModifierFlagControl | NSEventModifierFlagOption |
	                    NSEventModifierFlagCommand | NSEventModifierFlagFunction;
	if (!function && !(flags & strong)) {
		return nil;
	}
	NSUInteger all = strong | NSEventModifierFlagShift;
	if ((flags & all) == NSEventModifierFlagCommand &&
	    [@[@"A", @"C", @"V", @"X", @"Z", @"Q", @"W"] containsObject:key]) {
		return nil; // keep Cmd+V and similar for editing
	}
	NSMutableArray *parts = [NSMutableArray array];
	if (!function && (flags & NSEventModifierFlagFunction)) [parts addObject:@"FN"];
	if (flags & NSEventModifierFlagControl) [parts addObject:@"CTRL"];
	if (flags & NSEventModifierFlagOption) [parts addObject:@"ALT"];
	if (flags & NSEventModifierFlagShift) [parts addObject:@"SHIFT"];
	if (flags & NSEventModifierFlagCommand) [parts addObject:@"CMD"];
	[parts addObject:key];
	return [parts componentsJoinedByString:@"+"];
}

// shortcutName exposes shortcutForKey to tests; the caller frees the result.
char *shortcutName(int code, unsigned long flags) {
	@autoreleasepool {
		NSString *s = shortcutForKey(code, flags);
		return s ? strdup(s.UTF8String) : NULL;
	}
}

// record fills the shortcut field if it has the focus.
static BOOL record(NSString *shortcut) {
	if (shortcutField.currentEditor == nil || !shortcutField.window.keyWindow) {
		return NO;
	}
	shortcutField.stringValue = shortcut;
	[shortcutField.currentEditor selectAll:nil];
	return YES;
}

// captureShortcut offers an already registered shortcut, which never arrives as
// a key event, to the shortcut field. It returns 1 if the field took it.
int captureShortcut(const char *shortcut) {
	__block int taken = 0;
	NSString *s = [[NSString alloc] initWithUTF8String:shortcut];
	dispatch_sync(dispatch_get_main_queue(), ^{ taken = record(s); });
	[s release];
	return taken;
}

// Text fields get Cmd+V and friends from the main menu, which a menu bar app
// does not have by default. The menu itself is never shown.
static void installEditMenu(void) {
	if (NSApp.mainMenu != nil) {
		return;
	}
	NSMenu *edit = [[[NSMenu alloc] initWithTitle:@"Edit"] autorelease];
	[edit addItemWithTitle:@"Cut" action:@selector(cut:) keyEquivalent:@"x"];
	[edit addItemWithTitle:@"Copy" action:@selector(copy:) keyEquivalent:@"c"];
	[edit addItemWithTitle:@"Paste" action:@selector(paste:) keyEquivalent:@"v"];
	[edit addItemWithTitle:@"Select All" action:@selector(selectAll:) keyEquivalent:@"a"];
	NSMenu *bar = [[[NSMenu alloc] init] autorelease];
	[bar addItemWithTitle:@"" action:nil keyEquivalent:@""].submenu = edit;
	NSApp.mainMenu = bar;
}

static NSTextField *addRow(NSView *view, NSString *label, NSTextField *field,
                           NSString *value, NSString *hint, CGFloat y) {
	NSTextField *l = [NSTextField labelWithString:label];
	l.alignment = NSTextAlignmentRight;
	l.frame = NSMakeRect(0, y + 2, 70, 18);
	field.frame = NSMakeRect(78, y, 242, 24);
	field.stringValue = value;
	field.placeholderString = hint;
	field.accessibilityLabel = label;
	field.cell.usesSingleLineMode = YES;
	field.cell.scrollable = YES;
	[view addSubview:l];
	[view addSubview:field];
	return field;
}

// runMain runs block from the main run loop rather than the main dispatch
// queue, which must stay free while the modal dialog is open.
static void runMain(void (^block)(void)) {
	CFRunLoopPerformBlock(CFRunLoopGetMain(), kCFRunLoopCommonModes, block);
	CFRunLoopWakeUp(CFRunLoopGetMain());
}

// askAccount shows a form with the given values and waits. fields selects the
// rows: 1 name, 2 secret, 4 shortcut. It returns 1
// and replaces the values (to be freed by the caller) unless cancelled.
int askAccount(const char *title, const char *info, const char *button,
               int fields, char **name, char **secret, char **shortcut, const char *error) {
	__block int result = 0;
	dispatch_semaphore_t done = dispatch_semaphore_create(0);
	runMain(^{
		@autoreleasepool {
			installEditMenu();
			NSAlert *alert = [[[NSAlert alloc] init] autorelease];
			alert.messageText = @(title);
			alert.informativeText = @(*error ? error : info);
			alert.alertStyle = *error ? NSAlertStyleWarning : NSAlertStyleInformational;
			[alert addButtonWithTitle:@(button)];
			[alert addButtonWithTitle:labels[labelCancel]].keyEquivalent = @"\033";
			NSView *view = [[[NSView alloc] initWithFrame:NSMakeRect(0, 0, 320, 0)] autorelease];
			NSTextField *n = nil, *s = nil, *k = nil;
			CGFloat y = 2;
			if (fields & 4) {
				k = addRow(view, labels[labelShortcut], [[[NSTextField alloc] init] autorelease],
				           @(*shortcut), labels[hintShortcut], y);
				y += 32;
			}
			if (fields & 2) {
				s = addRow(view, labels[labelSecret], [[[NSSecureTextField alloc] init] autorelease],
				           @(*secret), labels[hintSecret], y);
				y += 32;
			}
			if (fields & 1) {
				n = addRow(view, labels[labelName], [[[NSTextField alloc] init] autorelease],
				           @(*name), @"github", y);
				y += 32;
			}
			view.frame = NSMakeRect(0, 0, 320, y - 6);
			n.nextKeyView = s ?: k;
			s.nextKeyView = k ?: n;
			k.nextKeyView = n ?: s;
			alert.accessoryView = view;
			[alert layout];
			alert.window.level = NSFloatingWindowLevel;
			alert.window.initialFirstResponder = n ?: s ?: k;
			[NSApp activateIgnoringOtherApps:YES];
			shortcutField = k;
			id monitor = [NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskKeyDown
				handler:^NSEvent *(NSEvent *e) {
					NSString *name = shortcutForKey(e.keyCode, e.modifierFlags);
					return name != nil && record(name) ? nil : e;
				}];
			dialogOpen = YES;
			NSModalResponse r = [alert runModal];
			dialogOpen = NO;
			[NSEvent removeMonitor:monitor];
			shortcutField = nil;
			if (r == NSAlertFirstButtonReturn) {
				*name = strdup((n.stringValue ?: @"").UTF8String);
				*secret = strdup((s.stringValue ?: @"").UTF8String);
				*shortcut = strdup((k.stringValue ?: @"").UTF8String);
				result = 1;
			}
			s.stringValue = @"";
			[alert.window orderOut:nil];
		}
		dispatch_semaphore_signal(done);
	});
	dispatch_semaphore_wait(done, DISPATCH_TIME_FOREVER);
	dispatch_release(done);
	return result;
}

// confirmAction asks a question. The action is never the default button.
int confirmAction(const char *title, const char *info, const char *button, const char *cancel, int destructive) {
	__block int result = 0;
	dispatch_semaphore_t done = dispatch_semaphore_create(0);
	runMain(^{
		@autoreleasepool {
			NSAlert *alert = [[[NSAlert alloc] init] autorelease];
			alert.messageText = @(title);
			alert.informativeText = @(info);
			alert.alertStyle = destructive ? NSAlertStyleCritical : NSAlertStyleInformational;
			[alert addButtonWithTitle:@(cancel)];
			NSButton *action = [alert addButtonWithTitle:@(button)];
			action.hasDestructiveAction = destructive != 0;
			[alert layout];
			alert.window.level = NSFloatingWindowLevel;
			[NSApp activateIgnoringOtherApps:YES];
			dialogOpen = YES;
			result = [alert runModal] == NSAlertSecondButtonReturn;
			dialogOpen = NO;
			[alert.window orderOut:nil];
		}
		dispatch_semaphore_signal(done);
	});
	dispatch_semaphore_wait(done, DISPATCH_TIME_FOREVER);
	dispatch_release(done);
	return result;
}

// showAbout opens the standard About window, which stays open on its own.
void showAbout(const char *version, const char *build, const char *info, const char *link) {
	NSString *v = [[NSString alloc] initWithUTF8String:version];
	NSString *b = [[NSString alloc] initWithUTF8String:build];
	NSString *i = [[NSString alloc] initWithUTF8String:info];
	NSString *l = [[NSString alloc] initWithUTF8String:link];
	runMain(^{
		@autoreleasepool {
			NSMutableParagraphStyle *center = [[[NSMutableParagraphStyle alloc] init] autorelease];
			center.alignment = NSTextAlignmentCenter;
			NSDictionary *style = @{
				NSFontAttributeName : [NSFont systemFontOfSize:NSFont.smallSystemFontSize],
				NSForegroundColorAttributeName : NSColor.labelColor,
				NSParagraphStyleAttributeName : center,
			};
			NSMutableAttributedString *credits = [[[NSMutableAttributedString alloc]
				initWithString:[i stringByAppendingString:@"\n\n"] attributes:style] autorelease];
			NSMutableDictionary *linked = [[style mutableCopy] autorelease];
			linked[NSLinkAttributeName] = [NSURL URLWithString:l];
			[credits appendAttributedString:[[[NSAttributedString alloc]
				initWithString:labels[labelGitHub] attributes:linked] autorelease]];
			NSArray *before = NSApp.windows;
			[NSApp activateIgnoringOtherApps:YES];
			[NSApp orderFrontStandardAboutPanelWithOptions:@{
				NSAboutPanelOptionApplicationName : @"MikeTOTP",
				NSAboutPanelOptionApplicationVersion : v,
				NSAboutPanelOptionVersion : b,
				NSAboutPanelOptionCredits : credits,
			}];
			for (NSWindow *w in NSApp.windows) {
				if (![before containsObject:w]) {
					w.level = NSFloatingWindowLevel; // like the other dialogs
				}
			}
			[v release];
			[b release];
			[i release];
			[l release];
		}
	});
}

// closeDialog cancels an open dialog.
void closeDialog(void) {
	runMain(^{
		if (dialogOpen) {
			[NSApp abortModal];
		}
	});
}

// pickImage returns the path of the chosen image, which the caller frees, or
// NULL if the user cancelled.
char *pickImage(const char *title, const char *button) {
	__block char *result = NULL;
	dispatch_semaphore_t done = dispatch_semaphore_create(0);
	runMain(^{
		@autoreleasepool {
			NSOpenPanel *panel = [NSOpenPanel openPanel];
			panel.message = @(title);
			panel.prompt = @(button);
			panel.allowedContentTypes = @[ UTTypePNG, UTTypeJPEG, UTTypeGIF ];
			panel.level = NSFloatingWindowLevel;
			[NSApp activateIgnoringOtherApps:YES];
			dialogOpen = YES;
			if ([panel runModal] == NSModalResponseOK && panel.URL != nil) {
				result = strdup(panel.URL.fileSystemRepresentation);
			}
			dialogOpen = NO;
		}
		dispatch_semaphore_signal(done);
	});
	dispatch_semaphore_wait(done, DISPATCH_TIME_FOREVER);
	dispatch_release(done);
	return result;
}
