#import <Cocoa/Cocoa.h>
#import <ScreenCaptureKit/ScreenCaptureKit.h>
#include <dlfcn.h>

typedef struct { int width, height; unsigned char *pixels; } screenshot;

// toGray draws the image into newly allocated 8-bit gray pixels.
static int toGray(CGImageRef image, screenshot *out) {
	size_t w = CGImageGetWidth(image), h = CGImageGetHeight(image);
	unsigned char *pixels = w && h ? calloc(w, h) : NULL;
	if (pixels == NULL) {
		return 0;
	}
	CGColorSpaceRef gray = CGColorSpaceCreateDeviceGray();
	CGContextRef c = CGBitmapContextCreate(pixels, w, h, 8, w, gray, (CGBitmapInfo)kCGImageAlphaNone);
	CGColorSpaceRelease(gray);
	if (c == NULL) {
		free(pixels);
		return 0;
	}
	CGContextDrawImage(c, CGRectMake(0, 0, w, h), image);
	CGContextRelease(c);
	*out = (screenshot){(int)w, (int)h, pixels};
	return 1;
}

static BOOL waitFor(dispatch_semaphore_t s) {
	return dispatch_semaphore_wait(s, dispatch_time(DISPATCH_TIME_NOW, 10 * NSEC_PER_SEC)) == 0;
}

// captureModern uses ScreenCaptureKit, loaded here as older systems lack it.
API_AVAILABLE(macos(14.0))
static int captureModern(screenshot *out, int max) {
	if (!dlopen("/System/Library/Frameworks/ScreenCaptureKit.framework/ScreenCaptureKit", RTLD_LAZY)) {
		return -1;
	}
	Class contentClass = NSClassFromString(@"SCShareableContent");
	Class filterClass = NSClassFromString(@"SCContentFilter");
	Class configClass = NSClassFromString(@"SCStreamConfiguration");
	Class shotClass = NSClassFromString(@"SCScreenshotManager");
	// Blocks keep these alive if an answer arrives after the time limit.
	NSMutableArray *displays = [NSMutableArray array];
	dispatch_semaphore_t listed = dispatch_semaphore_create(0);
	[contentClass getShareableContentWithCompletionHandler:^(SCShareableContent *c, NSError *e) {
		if (c != nil) {
			@synchronized(displays) {
				[displays addObjectsFromArray:c.displays];
			}
		}
		dispatch_semaphore_signal(listed);
	}];
	BOOL ok = waitFor(listed);
	dispatch_release(listed);
	NSArray *found;
	@synchronized(displays) {
		found = [[displays copy] autorelease];
	}
	if (!ok || found.count == 0) {
		return -1;
	}
	int n = 0;
	for (SCDisplay *d in found) {
		if (n == max) {
			break;
		}
		SCContentFilter *filter = [[[filterClass alloc] initWithDisplay:d excludingWindows:@[]] autorelease];
		SCStreamConfiguration *config = [[[configClass alloc] init] autorelease];
		config.width = (size_t)(d.width * filter.pointPixelScale);
		config.height = (size_t)(d.height * filter.pointPixelScale);
		config.showsCursor = NO;
		NSMutableArray *images = [NSMutableArray array];
		dispatch_semaphore_t taken = dispatch_semaphore_create(0);
		[shotClass captureImageWithFilter:filter configuration:config
		                completionHandler:^(CGImageRef image, NSError *e) {
			if (image != NULL) {
				@synchronized(images) {
					[images addObject:(id)image];
				}
			}
			dispatch_semaphore_signal(taken);
		}];
		waitFor(taken);
		dispatch_release(taken);
		@synchronized(images) {
			if (images.count > 0) {
				n += toGray((CGImageRef)images[0], &out[n]);
			}
		}
	}
	return n > 0 ? n : -1;
}

// captureOld serves macOS 13 and earlier; newer SDKs no longer declare it.
static int captureOld(screenshot *out, int max) {
	CGImageRef (*create)(CGDirectDisplayID) = dlsym(RTLD_DEFAULT, "CGDisplayCreateImage");
	CGDirectDisplayID ids[16];
	uint32_t count = 0;
	if (create == NULL || CGGetActiveDisplayList(16, ids, &count) != kCGErrorSuccess) {
		return -1;
	}
	int n = 0;
	for (uint32_t i = 0; i < count && n < max; i++) {
		CGImageRef image = create(ids[i]);
		if (image != NULL) {
			n += toGray(image, &out[n]);
			CGImageRelease(image);
		}
	}
	return n > 0 ? n : -1;
}

// captureScreens returns the number of pictures, or -1 without permission. The
// caller frees the pixels.
int captureScreens(screenshot *out, int max) {
	@autoreleasepool {
		if (!CGPreflightScreenCaptureAccess() && !CGRequestScreenCaptureAccess()) {
			return -1;
		}
		if (@available(macOS 14.0, *)) {
			return captureModern(out, max);
		}
		return captureOld(out, max);
	}
}
