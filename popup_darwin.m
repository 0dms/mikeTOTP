#import <Cocoa/Cocoa.h>

// A small floating panel. It never takes focus or mouse clicks, so pasting into
// the active application keeps working. All state is used on the main thread.
static NSPanel *panel;
static NSTextField *titleLabel, *detailLabel;
static NSUInteger generation;

static NSTextField *makeLabel(NSFont *font, NSColor *color) {
	NSTextField *l = [[NSTextField labelWithString:@""] retain];
	l.font = font;
	l.textColor = color;
	return l;
}

static void createPanel(void) {
	panel = [[NSPanel alloc]
		initWithContentRect:NSMakeRect(0, 0, 200, 60)
		          styleMask:NSWindowStyleMaskBorderless |
		                    NSWindowStyleMaskNonactivatingPanel
		            backing:NSBackingStoreBuffered
		              defer:NO];
	panel.level = NSStatusWindowLevel;
	panel.opaque = NO;
	panel.backgroundColor = NSColor.clearColor;
	panel.hasShadow = YES;
	panel.hidesOnDeactivate = NO;
	panel.ignoresMouseEvents = YES;
	panel.collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces |
	                           NSWindowCollectionBehaviorFullScreenAuxiliary |
	                           NSWindowCollectionBehaviorStationary;
	NSVisualEffectView *back = [[NSVisualEffectView alloc] init];
	back.material = NSVisualEffectMaterialPopover;
	back.state = NSVisualEffectStateActive;
	back.wantsLayer = YES;
	back.layer.cornerRadius = 12;
	back.layer.masksToBounds = YES;
	panel.contentView = back;
	[back release];
	titleLabel = makeLabel([NSFont systemFontOfSize:14 weight:NSFontWeightSemibold],
	                       NSColor.labelColor);
	detailLabel = makeLabel([NSFont monospacedDigitSystemFontOfSize:12
	                                                        weight:NSFontWeightRegular],
	                        NSColor.secondaryLabelColor);
	[back addSubview:titleLabel];
	[back addSubview:detailLabel];
}

static void layoutPanel(void) {
	[titleLabel sizeToFit];
	[detailLabel sizeToFit];
	NSSize t = titleLabel.frame.size, d = detailLabel.frame.size;
	CGFloat w = MIN(MAX(t.width, d.width), 480), h = t.height + 2 + d.height;
	NSScreen *screen = NSScreen.mainScreen;
	for (NSScreen *s in NSScreen.screens) {
		if (NSMouseInRect(NSEvent.mouseLocation, s.frame, NO)) {
			screen = s;
		}
	}
	NSRect v = screen.visibleFrame;
	[panel setFrame:NSMakeRect(NSMaxX(v) - w - 32 - 12, NSMaxY(v) - h - 24 - 12,
	                           w + 32, h + 24)
	        display:YES];
	detailLabel.frame = NSMakeRect(16, 12, w, d.height);
	titleLabel.frame = NSMakeRect(16, 12 + d.height + 2, w, t.height);
}

static void showLine(NSArray<NSString *> *lines, NSUInteger i, NSUInteger gen) {
	if (gen != generation) {
		return; // replaced by a newer popup
	}
	if (i >= lines.count) {
		[panel orderOut:nil];
		return;
	}
	detailLabel.stringValue = lines[i];
	if (i == 0) {
		layoutPanel();
		[panel orderFrontRegardless];
	}
	dispatch_after(dispatch_time(DISPATCH_TIME_NOW, NSEC_PER_SEC),
	               dispatch_get_main_queue(), ^{ showLine(lines, i + 1, gen); });
}

// showPopup shows title above each newline-separated line for one second.
void showPopup(const char *title, const char *lines) {
	@autoreleasepool {
		NSString *t = @(title);
		NSArray *l = [@(lines) componentsSeparatedByString:@"\n"];
		dispatch_async(dispatch_get_main_queue(), ^{
			if (panel == nil) {
				createPanel();
			}
			titleLabel.stringValue = t;
			showLine(l, 0, ++generation);
		});
	}
}
