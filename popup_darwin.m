#import <Cocoa/Cocoa.h>

// A small floating panel. It never takes focus or mouse clicks, so pasting into
// the active application keeps working. All state is used on the main thread.
static NSPanel *panel;
static NSTextField *titleLabel, *detailLabel;
static NSUInteger generation;

// The countdown circle, with the seconds left inside.
@interface CountdownView : NSView
@property NSInteger seconds;
@property CGFloat fraction;
@end

@implementation CountdownView
- (void)drawRect:(NSRect)dirty {
	const CGFloat width = 5;
	NSPoint c = NSMakePoint(NSMidX(self.bounds), NSMidY(self.bounds));
	CGFloat r = (self.bounds.size.width - width) / 2;
	NSBezierPath *track = [NSBezierPath bezierPath];
	[track appendBezierPathWithArcWithCenter:c radius:r startAngle:0 endAngle:360];
	track.lineWidth = width;
	[[NSColor.labelColor colorWithAlphaComponent:0.15] setStroke];
	[track stroke];
	if (self.fraction > 0) {
		NSBezierPath *left = [NSBezierPath bezierPath];
		[left appendBezierPathWithArcWithCenter:c radius:r startAngle:90
		                               endAngle:90 - 360 * self.fraction clockwise:YES];
		left.lineWidth = width;
		[(self.seconds < 4 ? NSColor.systemRedColor : NSColor.systemTealColor) setStroke];
		[left stroke];
	}
	NSDictionary *style = @{
		NSFontAttributeName : [NSFont monospacedDigitSystemFontOfSize:16 weight:NSFontWeightSemibold],
		NSForegroundColorAttributeName : NSColor.labelColor,
	};
	NSString *s = [NSString stringWithFormat:@"%ld", (long)self.seconds];
	NSSize size = [s sizeWithAttributes:style];
	[s drawAtPoint:NSMakePoint(c.x - size.width / 2, c.y - size.height / 2) withAttributes:style];
}
@end

static CountdownView *circle;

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
	circle = [[CountdownView alloc] initWithFrame:NSMakeRect(14, 12, 46, 46)];
	[back addSubview:circle];
}

// layoutPanel makes room for the widest line, as the panel keeps its size.
static void layoutPanel(NSArray<NSString *> *lines) {
	[titleLabel sizeToFit];
	NSSize t = titleLabel.frame.size, d = NSZeroSize;
	NSString *shown = detailLabel.stringValue;
	for (NSString *line in lines) {
		detailLabel.stringValue = [line componentsSeparatedByString:@"\t"][2];
		[detailLabel sizeToFit];
		d.width = MAX(d.width, detailLabel.frame.size.width);
		d.height = MAX(d.height, detailLabel.frame.size.height);
	}
	detailLabel.stringValue = shown;
	CGFloat w = MIN(MAX(t.width, d.width), 480), h = t.height + 2 + d.height;
	CGFloat x = 16, y = 12;
	if (!circle.hidden) {
		x = 74;
		y += (46 - h) / 2;
		h = 46;
	}
	NSScreen *screen = NSScreen.mainScreen;
	for (NSScreen *s in NSScreen.screens) {
		if (NSMouseInRect(NSEvent.mouseLocation, s.frame, NO)) {
			screen = s;
		}
	}
	NSRect v = screen.visibleFrame;
	[panel setFrame:NSMakeRect(NSMaxX(v) - w - x - 16 - 12, NSMaxY(v) - h - 24 - 12,
	                           w + x + 16, h + 24)
	        display:YES];
	detailLabel.frame = NSMakeRect(x, y, w, d.height);
	titleLabel.frame = NSMakeRect(x, y + d.height + 2, w, t.height);
}

static void showLine(NSArray<NSString *> *lines, NSUInteger i, NSUInteger gen) {
	if (gen != generation) {
		return; // replaced by a newer popup
	}
	if (i >= lines.count) {
		[panel orderOut:nil];
		return;
	}
	// Seconds (-1: no circle), filled fraction and text
	NSArray<NSString *> *parts = [lines[i] componentsSeparatedByString:@"\t"];
	circle.seconds = parts[0].integerValue;
	circle.fraction = parts[1].doubleValue;
	circle.hidden = circle.seconds < 0;
	circle.needsDisplay = YES;
	detailLabel.stringValue = parts[2];
	if (i == 0) {
		layoutPanel(lines);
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
