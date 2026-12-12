// frames is the probe the dashboard runner injects into each app it measures
// (DYLD_INSERT_LIBRARIES), whatever its framework: it watches Metal and Core
// Animation from inside the process and tells the runner, on a pipe, when each
// frame was committed, when the GPU finished it, when the display showed it,
// what a region of its pixels holds, and when the app took input and its
// display link ticked. It changes nothing the app draws.
//
// Records, one per line, times in nanoseconds of mach_absolute_time:
//
//	C <drawable> <commit> <gpu end> <tick> <hash>   a command buffer that drew into a drawable, done on the GPU
//	P <drawable> <time>                             the drawable is presented (presentDrawable: or present)
//	S <drawable> <presented>                        the display showed it (0: it was dropped)
//	T <start> <end>                                 a display link callback ran (CADisplayLink, CAMetalDisplayLink)
//	E <type> <start> <end>                          -[NSApplication sendEvent:] handled an event of an NSEventType
//	I <id> <time>                                   the runner's input <id> was posted to the app's event queue
//	K <active> <key>                                the app is active, its window key ("key?", "front")
//	G <window> <w> <h> <x> <y> <frame w> <frame h>  the window the input goes to: content size, frame (global, top left)
//
// <tick> is the start of the display link callback the command buffer was
// committed in, or 0 outside one. <hash> is that of the region the runner set
// with "roi x y w h content-height" on the control pipe (points, from the top
// left of the window's content), read back from the drawable after the app's
// own commands, or 0 without one. The runner's input ("move", "click",
// "key", "scroll", "wheel" with an id and content points) is posted to the
// app's own event queue, never to the window server: no other app sees it,
// and it needs no permission. Reading back needs drawables that are not
// framebuffer-only, which BENCH_READBACK=1 asks every layer for.
//
// Built by the runner: clang -dynamiclib -fno-objc-arc -framework Foundation
// -framework Metal -framework QuartzCore -framework AppKit frames.m.

#import <AppKit/AppKit.h>
#include <dlfcn.h>
#import <Foundation/Foundation.h>
#import <Metal/Metal.h>
#import <QuartzCore/QuartzCore.h>
#include <mach/mach_time.h>
#include <objc/message.h>
#include <objc/runtime.h>
#include <os/lock.h>
#include <pthread.h>
#include <stdarg.h>
#include <stdatomic.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

static int outFD = -1;
static BOOL readback;
static mach_timebase_info_data_t timebase;
static atomic_uint_fast64_t drawableSeq;
static __thread uint64_t tickStart;

static inline uint64_t now(void) { return mach_absolute_time() * timebase.numer / timebase.denom; }

static void emit(const char *format, ...) {
	if (outFD < 0) {
		return;
	}
	char line[256];
	va_list ap;
	va_start(ap, format);
	int n = vsnprintf(line, sizeof line - 1, format, ap);
	va_end(ap);
	if (n <= 0) {
		return;
	}
	line[n++] = '\n';
	// Shorter than PIPE_BUF: one write, never mixed with another thread's.
	write(outFD, line, (size_t)n);
}

// The region the runner reads back, in points from the top left of the
// window's content, whose height is contentHeight.
static os_unfair_lock roiLock = OS_UNFAIR_LOCK_INIT;
static double roiX, roiY, roiW, roiH, contentHeight;
static BOOL roiOn;

// ---- Input ---------------------------------------------------------------

// The window the input goes to, which "geom" finds on the main thread: its
// number, frame (Cocoa's coordinates) and content height.
static NSInteger winNumber;
static NSRect winFrame;
static double winContentH, primaryH;
static NSInteger eventNumber;
// BENCH_DEBUG=1 adds notes on the input the probe posts.
static BOOL debugNotes;
static void hookTrackingOwners(NSView *v);
static void (*setWindowLocation)(CGEventRef, CGPoint);

static void findWindow(void) {
	dispatch_sync(dispatch_get_main_queue(), ^{
		NSWindow *best = nil;
		for (NSWindow *w in NSApp.windows) {
			if (!w.visible || w.level != NSNormalWindowLevel) {
				continue;
			}
			if (!best || w.frame.size.width * w.frame.size.height > best.frame.size.width * best.frame.size.height) {
				best = w;
			}
		}
		if (!best) {
			emit("G 0 0 0 0 0 0 0");
			return;
		}
		NSRect content = [best contentRectForFrameRect:best.frame];
		if (best.styleMask & NSWindowStyleMaskFullSizeContentView) {
			content = best.frame;
		}
		hookTrackingOwners(best.contentView);
		winNumber = best.windowNumber;
		winFrame = best.frame;
		winContentH = content.size.height;
		primaryH = NSScreen.screens.firstObject.frame.size.height;
		setWindowLocation = dlsym(RTLD_DEFAULT, "CGEventSetWindowLocation");
		emit("G %ld %.0f %.0f %.0f %.0f %.0f %.0f", (long)winNumber, content.size.width, content.size.height,
		     winFrame.origin.x, primaryH - winFrame.origin.y - winFrame.size.height, winFrame.size.width,
		     winFrame.size.height);
	});
}

// keyState reports whether the app is active and its window key, which
// mouse moves need (AppKit sends them to the key window only); front first
// makes them so.
static void keyState(BOOL front) {
	dispatch_sync(dispatch_get_main_queue(), ^{
		NSWindow *w = [NSApp windowWithWindowNumber:winNumber];
		if (front && w) {
			[NSApp activateIgnoringOtherApps:YES];
			[w makeKeyAndOrderFront:nil];
		}
		emit("K %d %d", NSApp.isActive ? 1 : 0, w.isKeyWindow ? 1 : 0);
	});
}

// inWindow turns a point of the content (from its top left) into the
// window's coordinates (from its bottom left); onScreen into the global
// ones of Quartz events (from the top left of the main display).
static NSPoint inWindow(double x, double y) { return NSMakePoint(x, winContentH - y); }
static CGPoint onScreen(double x, double y) {
	return CGPointMake(winFrame.origin.x + x, primaryH - (winFrame.origin.y + winContentH - y));
}

static void post(NSEvent *e, long id) {
	uint64_t t = now();
	[NSApp postEvent:e atStart:NO];
	emit("I %ld %llu", id, t);
}

static void mouse(NSEventType type, double x, double y, long id) {
	NSEvent *e = [NSEvent mouseEventWithType:type
	                                location:inWindow(x, y)
	                           modifierFlags:0
	                               timestamp:NSProcessInfo.processInfo.systemUptime
	                            windowNumber:winNumber
	                                 context:nil
	                             eventNumber:++eventNumber
	                              clickCount:type == NSEventTypeMouseMoved ? 0 : 1
	                                pressure:type == NSEventTypeLeftMouseDown ? 1 : 0];
	post(e, id);
}

static void key(unsigned short code, unichar ch, long id) {
	NSString *chars = [NSString stringWithCharacters:&ch length:1];
	for (int down = 1; down >= 0; down--) {
		NSEvent *e = [NSEvent keyEventWithType:down ? NSEventTypeKeyDown : NSEventTypeKeyUp
		                              location:NSZeroPoint
		                         modifierFlags:0
		                             timestamp:NSProcessInfo.processInfo.systemUptime
		                          windowNumber:winNumber
		                               context:nil
		                            characters:chars
		                       charactersIgnoringModifiers:chars
		                             isARepeat:NO
		                               keyCode:code];
		post(e, down ? id : -1);
	}
}

// scroll sends a precise (touchpad) scroll of dy points toward the end of
// the content, in a phase of a gesture or its momentum, or lines notches of
// a wheel for lines != 0. NSEvent makes scroll events only from Quartz ones.
static void scroll(double x, double y, double dy, int phase, int momentum, int lines, long id) {
	CGEventRef cg;
	if (lines) {
		cg = CGEventCreateScrollWheelEvent2(NULL, kCGScrollEventUnitLine, 1, -lines, 0, 0);
	} else {
		cg = CGEventCreateScrollWheelEvent2(NULL, kCGScrollEventUnitPixel, 1, (int32_t)lround(-dy), 0, 0);
		CGEventSetIntegerValueField(cg, kCGScrollWheelEventIsContinuous, 1);
		CGEventSetDoubleValueField(cg, kCGScrollWheelEventFixedPtDeltaAxis1, -dy);
		CGEventSetIntegerValueField(cg, kCGScrollWheelEventPointDeltaAxis1, lround(-dy));
		CGEventSetIntegerValueField(cg, kCGScrollWheelEventScrollPhase, phase);
		CGEventSetIntegerValueField(cg, kCGScrollWheelEventMomentumPhase, momentum);
	}
	CGEventSetLocation(cg, onScreen(x, y));
	CGEventSetIntegerValueField(cg, kCGMouseEventWindowUnderMousePointer, winNumber);
	CGEventSetIntegerValueField(cg, kCGMouseEventWindowUnderMousePointerThatCanHandleThisEvent, winNumber);
	// The window the NSEvent is for: field 51, not in the headers, which
	// the window server sets on the events it routes to a window.
	CGEventSetIntegerValueField(cg, (CGEventField)51, winNumber);
	if (setWindowLocation) {
		// CoreGraphics' own, not in the headers: the point in the window,
		// from the top left of its frame.
		setWindowLocation(cg, CGPointMake(x, winFrame.size.height - winContentH + y));
	}
	NSEvent *e = [NSEvent eventWithCGEvent:cg];
	CFRelease(cg);
	if (debugNotes) {
		emit("N scroll window %ld %p at %.1f,%.1f dy %.1f", (long)e.windowNumber, e.window, e.locationInWindow.x, e.locationInWindow.y, e.scrollingDeltaY);
	}
	post(e, id);
}

// controlLoop reads the runner's commands: the region to read back, and
// input to post to the app's own event queue, as if the window server had
// sent it, so that no other app ever sees it.
static void *controlLoop(void *arg) {
	FILE *f = fdopen((int)(intptr_t)arg, "r");
	char line[256];
	while (f && fgets(line, sizeof line, f)) {
		@autoreleasepool {
			double x, y, w, h, ch, dy;
			long id;
			int a, b, c;
			if (sscanf(line, "roi %lf %lf %lf %lf %lf", &x, &y, &w, &h, &ch) == 5) {
				os_unfair_lock_lock(&roiLock);
				roiX = x, roiY = y, roiW = w, roiH = h, contentHeight = ch, roiOn = YES;
				os_unfair_lock_unlock(&roiLock);
			} else if (strncmp(line, "off", 3) == 0) {
				os_unfair_lock_lock(&roiLock);
				roiOn = NO;
				os_unfair_lock_unlock(&roiLock);
			} else if (strncmp(line, "geom", 4) == 0) {
				findWindow();
			} else if (strncmp(line, "key?", 4) == 0) {
				keyState(NO);
			} else if (strncmp(line, "front", 5) == 0) {
				keyState(YES);
			} else if (sscanf(line, "move %ld %lf %lf", &id, &x, &y) == 3) {
				mouse(NSEventTypeMouseMoved, x, y, id);
			} else if (sscanf(line, "click %ld %lf %lf", &id, &x, &y) == 3) {
				mouse(NSEventTypeLeftMouseDown, x, y, id);
				mouse(NSEventTypeLeftMouseUp, x, y, -1);
			} else if (sscanf(line, "key %ld %d %d", &id, &a, &b) == 3) {
				key((unsigned short)a, (unichar)b, id);
			} else if (sscanf(line, "scroll %ld %lf %lf %lf %d %d", &id, &x, &y, &dy, &a, &b) == 6) {
				scroll(x, y, dy, a, b, 0, id);
			} else if (sscanf(line, "wheel %ld %lf %lf %d", &id, &x, &y, &c) == 4) {
				scroll(x, y, 0, 0, 0, c, id);
			}
		}
	}
	return NULL;
}

// Input methods, as Pinyin, would turn the key probes' letters into
// compositions: the app's text input takes Roman input sources only, as a
// password field does, which concerns this app alone.
static IMP origInitWithClient;

static id hookInitWithClient(id self, SEL _cmd, id client) {
	id ctx = ((id(*)(id, SEL, id))origInitWithClient)(self, _cmd, client);
	[ctx setAllowedInputSourceLocales:@[ NSAllRomanInputSourcesLocaleIdentifier ]];
	return ctx;
}

// ---- Drawables ----------------------------------------------------------

static char kSeq, kLayerSize, kCBSeq, kCBTexture;

// seqOf returns the number of a drawable, given at first sight.
static uint64_t seqOf(id drawable) {
	NSNumber *n = objc_getAssociatedObject(drawable, &kSeq);
	if (n) {
		return n.unsignedLongLongValue;
	}
	uint64_t seq = atomic_fetch_add(&drawableSeq, 1) + 1;
	objc_setAssociatedObject(drawable, &kSeq, @(seq), OBJC_ASSOCIATION_RETAIN_NONATOMIC);
	return seq;
}

static void watchPresented(id<MTLDrawable> drawable, uint64_t seq) {
	[drawable addPresentedHandler:^(id<MTLDrawable> d) {
		CFTimeInterval at = d.presentedTime;
		emit("S %llu %llu", seq, at > 0 ? (unsigned long long)(at * 1e9) : 0ULL);
	}];
}

static IMP origTexture, origPresent, origPresentAt, origPresentAfter;

// The drawable's texture, marked with the drawable's number and its layer's
// size, so that a render pass into it tells which drawable it draws.
static id hookTexture(id self, SEL _cmd) {
	id t = ((id(*)(id, SEL))origTexture)(self, _cmd);
	if (t) {
		uint64_t seq = seqOf(self);
		objc_setAssociatedObject(t, &kSeq, @(seq), OBJC_ASSOCIATION_RETAIN_NONATOMIC);
		CAMetalLayer *layer = ((CAMetalLayer * (*)(id, SEL)) objc_msgSend)(self, @selector(layer));
		if (layer) {
			CGSize size = layer.bounds.size;
			objc_setAssociatedObject(t, &kLayerSize, [NSValue valueWithSize:NSMakeSize(size.width, size.height)],
			                         OBJC_ASSOCIATION_RETAIN_NONATOMIC);
		}
	}
	return t;
}

static void presenting(id drawable) {
	uint64_t seq = seqOf(drawable);
	watchPresented(drawable, seq);
	emit("P %llu %llu", seq, now());
}

static void hookPresent(id self, SEL _cmd) {
	presenting(self);
	((void (*)(id, SEL))origPresent)(self, _cmd);
}

static void hookPresentAt(id self, SEL _cmd, CFTimeInterval t) {
	presenting(self);
	((void (*)(id, SEL, CFTimeInterval))origPresentAt)(self, _cmd, t);
}

static void hookPresentAfter(id self, SEL _cmd, CFTimeInterval t) {
	presenting(self);
	((void (*)(id, SEL, CFTimeInterval))origPresentAfter)(self, _cmd, t);
}

// ---- Command buffers ----------------------------------------------------

static IMP origRenderEncoder, origParallelEncoder, origCommit, origPresentDrawable, origPresentDrawableAt,
    origPresentDrawableAfter;

static void noteTarget(id cb, MTLRenderPassDescriptor *desc) {
	MTLRenderPassColorAttachmentDescriptor *a = desc.colorAttachments[0];
	for (id<MTLTexture> t in @[ a.texture ?: (id)[NSNull null], a.resolveTexture ?: (id)[NSNull null] ]) {
		if ((id)t == [NSNull null]) {
			continue;
		}
		NSNumber *seq = objc_getAssociatedObject(t, &kSeq);
		if (seq) {
			objc_setAssociatedObject(cb, &kCBSeq, seq, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
			objc_setAssociatedObject(cb, &kCBTexture, t, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
		}
	}
}

static id hookRenderEncoder(id self, SEL _cmd, MTLRenderPassDescriptor *desc) {
	noteTarget(self, desc);
	return ((id(*)(id, SEL, id))origRenderEncoder)(self, _cmd, desc);
}

static id hookParallelEncoder(id self, SEL _cmd, MTLRenderPassDescriptor *desc) {
	noteTarget(self, desc);
	return ((id(*)(id, SEL, id))origParallelEncoder)(self, _cmd, desc);
}

static void hookPresentDrawable(id self, SEL _cmd, id drawable) {
	presenting(drawable);
	((void (*)(id, SEL, id))origPresentDrawable)(self, _cmd, drawable);
}

static void hookPresentDrawableAt(id self, SEL _cmd, id drawable, CFTimeInterval t) {
	presenting(drawable);
	((void (*)(id, SEL, id, CFTimeInterval))origPresentDrawableAt)(self, _cmd, drawable, t);
}

static void hookPresentDrawableAfter(id self, SEL _cmd, id drawable, CFTimeInterval t) {
	presenting(drawable);
	((void (*)(id, SEL, id, CFTimeInterval))origPresentDrawableAfter)(self, _cmd, drawable, t);
}

// Staging buffers of the read back regions, used in turn.
enum { kSlots = 4 };
static id<MTLBuffer> slots[kSlots];
static atomic_bool slotBusy[kSlots];

static int bytesPerPixel(MTLPixelFormat f) {
	switch (f) {
	case MTLPixelFormatRGBA16Float:
	case MTLPixelFormatBGRA10_XR:
	case MTLPixelFormatBGRA10_XR_sRGB:
		return 8;
	default:
		return 4;
	}
}

static uint64_t hashBytes(const uint8_t *p, size_t n, uint64_t seed) {
	uint64_t h = 0xcbf29ce484222325ULL ^ seed;
	size_t words = n / 8;
	const uint64_t *w = (const uint64_t *)p;
	for (size_t i = 0; i < words; i++) {
		h = (h ^ w[i]) * 0x100000001b3ULL;
		h ^= h >> 29;
	}
	for (size_t i = words * 8; i < n; i++) {
		h = (h ^ p[i]) * 0x100000001b3ULL;
	}
	return h ? h : 1;
}

static void hookCommit(id<MTLCommandBuffer> self, SEL _cmd) {
	NSNumber *seqN = objc_getAssociatedObject(self, &kCBSeq);
	if (!seqN) {
		((void (*)(id, SEL))origCommit)(self, _cmd);
		return;
	}
	uint64_t seq = seqN.unsignedLongLongValue;
	uint64_t committed = now(), tick = tickStart;
	int slot = -1;
	size_t length = 0, rowBytes = 0;
	if (readback) {
		os_unfair_lock_lock(&roiLock);
		BOOL on = roiOn;
		double x = roiX, y = roiY, w = roiW, h = roiH, ch = contentHeight;
		os_unfair_lock_unlock(&roiLock);
		id<MTLTexture> t = objc_getAssociatedObject(self, &kCBTexture);
		NSValue *ls = t ? objc_getAssociatedObject(t, &kLayerSize) : nil;
		if (on && t && ls && !t.framebufferOnly) {
			NSSize size = ls.sizeValue;
			double scale = (double)t.width / size.width;
			// The content is at the bottom of the layer, which a title bar
			// drawn over it makes taller.
			// Without the content's height (0: the runner does not know it
			// yet), the region is from the top of the layer.
			double top = ch > 0 && ch <= size.height ? size.height - ch : 0;
			NSUInteger px = (NSUInteger)(x * scale), py = (NSUInteger)((y + top) * scale);
			NSUInteger pw = (NSUInteger)(w * scale), ph = (NSUInteger)(h * scale);
			if (px < t.width && py < t.height) {
				pw = MIN(pw, t.width - px), ph = MIN(ph, t.height - py);
				int bpp = bytesPerPixel(t.pixelFormat);
				rowBytes = pw * (NSUInteger)bpp;
				length = rowBytes * ph;
				for (int i = 0; i < kSlots; i++) {
					bool idle = false;
					if (atomic_compare_exchange_strong(&slotBusy[i], &idle, true)) {
						slot = i;
						break;
					}
				}
				if (slot >= 0) {
					if (!slots[slot] || slots[slot].length < length) {
						[slots[slot] release];
						slots[slot] = [self.device newBufferWithLength:length options:MTLResourceStorageModeShared];
					}
					id<MTLBlitCommandEncoder> blit = [self blitCommandEncoder];
					[blit copyFromTexture:t
					             sourceSlice:0
					             sourceLevel:0
					            sourceOrigin:MTLOriginMake(px, py, 0)
					              sourceSize:MTLSizeMake(pw, ph, 1)
					                toBuffer:slots[slot]
					       destinationOffset:0
					  destinationBytesPerRow:rowBytes
					destinationBytesPerImage:length];
					[blit endEncoding];
				}
			}
		}
	}
	[self addCompletedHandler:^(id<MTLCommandBuffer> cb) {
		uint64_t end = (uint64_t)(cb.GPUEndTime * 1e9);
		uint64_t hash = 0;
		if (slot >= 0) {
			hash = hashBytes(slots[slot].contents, length, rowBytes);
			atomic_store(&slotBusy[slot], false);
		}
		emit("C %llu %llu %llu %llu %llu", seq, committed, end, tick, hash);
	}];
	((void (*)(id, SEL))origCommit)(self, _cmd);
}

static void swizzle(Class c, SEL s, IMP hook, IMP *orig) {
	Method m = class_getInstanceMethod(c, s);
	if (!m) {
		return;
	}
	// Added to the class itself, should it inherit the method, so that its
	// superclass keeps its own.
	IMP old = method_getImplementation(m);
	if (!class_addMethod(c, s, hook, method_getTypeEncoding(m))) {
		old = method_setImplementation(m, hook);
	}
	*orig = old;
}

static void hookCommandBuffers(id<MTLDevice> device) {
	static dispatch_once_t once;
	dispatch_once(&once, ^{
		id<MTLCommandQueue> q = [device newCommandQueue];
		Class c = [[q commandBuffer] class];
		swizzle(c, @selector(renderCommandEncoderWithDescriptor:), (IMP)hookRenderEncoder, &origRenderEncoder);
		swizzle(c, @selector(parallelRenderCommandEncoderWithDescriptor:), (IMP)hookParallelEncoder,
		        &origParallelEncoder);
		swizzle(c, @selector(commit), (IMP)hookCommit, &origCommit);
		swizzle(c, @selector(presentDrawable:), (IMP)hookPresentDrawable, &origPresentDrawable);
		swizzle(c, @selector(presentDrawable:atTime:), (IMP)hookPresentDrawableAt, &origPresentDrawableAt);
		swizzle(c, @selector(presentDrawable:afterMinimumDuration:), (IMP)hookPresentDrawableAfter,
		        &origPresentDrawableAfter);
		[q release];
		emit("N commandbuffer %s", class_getName(c));
	});
}

// ---- Layers -------------------------------------------------------------

static IMP origSetDevice, origSetFramebufferOnly;

static void hookSetDevice(CAMetalLayer *self, SEL _cmd, id<MTLDevice> device) {
	((void (*)(id, SEL, id))origSetDevice)(self, _cmd, device);
	if (device) {
		hookCommandBuffers(device);
	}
	if (readback) {
		((void (*)(id, SEL, BOOL))origSetFramebufferOnly)(self, @selector(setFramebufferOnly:), NO);
	}
}

static void hookSetFramebufferOnly(CAMetalLayer *self, SEL _cmd, BOOL only) {
	((void (*)(id, SEL, BOOL))origSetFramebufferOnly)(self, _cmd, readback ? NO : only);
}

// ---- Display links ------------------------------------------------------

static void ticked(uint64_t start) { emit("T %llu %llu", start, now()); }

// Display link targets' selectors, wrapped once per class: the original
// implementation of each, keyed by class and selector.
static NSMutableDictionary *tickTargets;
static os_unfair_lock tickLock = OS_UNFAIR_LOCK_INIT;

static IMP tickOriginal(id self, SEL _cmd) {
	os_unfair_lock_lock(&tickLock);
	Class c = object_getClass(self);
	NSValue *v = nil;
	for (; c && !v; c = class_getSuperclass(c)) {
		v = tickTargets[[NSString stringWithFormat:@"%s %s", class_getName(c), sel_getName(_cmd)]];
	}
	os_unfair_lock_unlock(&tickLock);
	return (IMP)v.pointerValue;
}

static void hookTick(id self, SEL _cmd, id link) {
	IMP orig = tickOriginal(self, _cmd);
	uint64_t outer = tickStart, start = now();
	tickStart = start;
	((void (*)(id, SEL, id))orig)(self, _cmd, link);
	tickStart = outer;
	ticked(start);
}

static void hookMetalTick(id self, SEL _cmd, id link, id update) {
	IMP orig = tickOriginal(self, _cmd);
	uint64_t outer = tickStart, start = now();
	tickStart = start;
	((void (*)(id, SEL, id, id))orig)(self, _cmd, link, update);
	tickStart = outer;
	ticked(start);
}

static void wrapTick(id target, SEL s, IMP hook) {
	if (!target) {
		return;
	}
	Class c = object_getClass(target);
	Method m = class_getInstanceMethod(c, s);
	if (!m) {
		return;
	}
	NSString *key = [NSString stringWithFormat:@"%s %s", class_getName(c), sel_getName(s)];
	os_unfair_lock_lock(&tickLock);
	if (!tickTargets[key]) {
		IMP old = method_getImplementation(m);
		if (old != hook) {
			if (!class_addMethod(c, s, hook, method_getTypeEncoding(m))) {
				method_setImplementation(m, hook);
			}
			tickTargets[key] = [NSValue valueWithPointer:(const void *)old];
		}
	}
	os_unfair_lock_unlock(&tickLock);
}

static IMP origViewLink, origWindowLink, origScreenLink, origClassLink, origSetMetalDelegate;

static id hookViewLink(id self, SEL _cmd, id target, SEL action) {
	wrapTick(target, action, (IMP)hookTick);
	return ((id(*)(id, SEL, id, SEL))origViewLink)(self, _cmd, target, action);
}

static id hookWindowLink(id self, SEL _cmd, id target, SEL action) {
	wrapTick(target, action, (IMP)hookTick);
	return ((id(*)(id, SEL, id, SEL))origWindowLink)(self, _cmd, target, action);
}

static id hookScreenLink(id self, SEL _cmd, id target, SEL action) {
	wrapTick(target, action, (IMP)hookTick);
	return ((id(*)(id, SEL, id, SEL))origScreenLink)(self, _cmd, target, action);
}

static id hookClassLink(id self, SEL _cmd, id target, SEL action) {
	wrapTick(target, action, (IMP)hookTick);
	return ((id(*)(id, SEL, id, SEL))origClassLink)(self, _cmd, target, action);
}

static void hookSetMetalDelegate(id self, SEL _cmd, id delegate) {
	wrapTick(delegate, @selector(metalDisplayLink:needsUpdate:), (IMP)hookMetalTick);
	((void (*)(id, SEL, id))origSetMetalDelegate)(self, _cmd, delegate);
}

// ---- Events -------------------------------------------------------------

static IMP origSendEvent;

// Mouse moves: AppKit hands a posted move to the tracking areas under it
// only while the real cursor is over the window, which the runner leaves
// wherever the user put it. The probe sees whether a move reached a
// mouseMoved: of an owner of a tracking area that asks for moves (which
// may also be the first responder of a window that takes moves) and, if not, hands it to the owners of the
// tracking areas under its point itself: each move arrives once.
static __thread BOOL moveDelivered;
static NSMutableDictionary<NSValue *, NSValue *> *origMoved; // class → its own mouseMoved:

static void hookMouseMoved(id self, SEL _cmd, NSEvent *e) {
	moveDelivered = YES;
	if (debugNotes) {
		emit("N mouseMoved: of %s", class_getName(object_getClass(self)));
	}
	IMP orig = NULL;
	for (Class c = object_getClass(self); c && !orig; c = class_getSuperclass(c)) {
		orig = [origMoved[[NSValue valueWithPointer:(__bridge void *)c]] pointerValue];
	}
	if (orig) {
		((void (*)(id, SEL, id))orig)(self, _cmd, e);
	}
}

static void hookMovedOf(id owner) {
	Class c = object_getClass(owner);
	if (c == [NSView class] || c == [NSResponder class]) {
		return; // the default, which passes the move on
	}
	NSValue *k = [NSValue valueWithPointer:(__bridge void *)c];
	if (origMoved[k]) {
		return;
	}
	Method m = class_getInstanceMethod(c, @selector(mouseMoved:));
	if (!m) {
		return;
	}
	IMP old = method_getImplementation(m);
	if (old == (IMP)hookMouseMoved) {
		return; // a superclass's hook, which finds that class's original
	}
	origMoved[k] = [NSValue valueWithPointer:(void *)old];
	if (!class_addMethod(c, @selector(mouseMoved:), (IMP)hookMouseMoved, method_getTypeEncoding(m))) {
		method_setImplementation(m, (IMP)hookMouseMoved);
	}
}

static void hookTrackingOwners(NSView *v) {
	if (!origMoved) {
		origMoved = [[NSMutableDictionary alloc] init];
	}
	for (NSTrackingArea *t in v.trackingAreas) {
		if (t.owner && (t.options & NSTrackingMouseMoved)) {
			hookMovedOf(t.owner);
		}
	}
	for (NSView *sub in v.subviews) {
		hookTrackingOwners(sub);
	}
}

static void moveToTracking(NSView *v, NSEvent *e) {
	if (v.hidden) {
		return;
	}
	NSPoint p = [v convertPoint:e.locationInWindow fromView:nil];
	for (NSTrackingArea *t in v.trackingAreas) {
		if (!(t.options & NSTrackingMouseMoved) || !t.owner) {
			continue;
		}
		NSRect r = (t.options & NSTrackingInVisibleRect) ? v.visibleRect : t.rect;
		if (NSPointInRect(p, r)) {
			hookMovedOf(t.owner);
			[t.owner mouseMoved:e];
		}
	}
	for (NSView *sub in v.subviews) {
		moveToTracking(sub, e);
	}
}

static void hookSendEvent(id self, SEL _cmd, NSEvent *event) {
	NSEventType type = event.type;
	BOOL watched = type == NSEventTypeMouseMoved || type == NSEventTypeLeftMouseDown ||
	               type == NSEventTypeLeftMouseUp || type == NSEventTypeKeyDown || type == NSEventTypeKeyUp ||
	               type == NSEventTypeScrollWheel || type == NSEventTypeLeftMouseDragged;
	uint64_t start = watched ? now() : 0;
	BOOL move = type == NSEventTypeMouseMoved;
	moveDelivered = NO;
	((void (*)(id, SEL, id))origSendEvent)(self, _cmd, event);
	if (move && debugNotes) {
		emit("N move delivered %d window %p hooked %lu", moveDelivered, event.window, (unsigned long)origMoved.count);
	}
	if (move && !moveDelivered && event.window) {
		moveToTracking(event.window.contentView, event);
		if (debugNotes) {
			emit("N move handed to the tracking areas");
		}
	}

	if (watched) {
		emit("E %d %llu %llu", (int)type, start, now());
	}
}

__attribute__((constructor)) static void start(void) {
	mach_timebase_info(&timebase);
	const char *fd = getenv("BENCH_FRAMES_FD");
	if (!fd) {
		return;
	}
	outFD = atoi(fd);
	debugNotes = getenv("BENCH_DEBUG") != NULL;
	readback = getenv("BENCH_READBACK") && strcmp(getenv("BENCH_READBACK"), "1") == 0;
	// The apps' children, if any, must not write to the pipe.
	unsetenv("DYLD_INSERT_LIBRARIES");
	tickTargets = [[NSMutableDictionary alloc] init];
	const char *ctl = getenv("BENCH_CTL_FD");
	if (ctl) {
		pthread_t t;
		pthread_create(&t, NULL, controlLoop, (void *)(intptr_t)atoi(ctl));
		pthread_detach(t);
	}

	swizzle([CAMetalLayer class], @selector(setDevice:), (IMP)hookSetDevice, &origSetDevice);
	swizzle([CAMetalLayer class], @selector(setFramebufferOnly:), (IMP)hookSetFramebufferOnly,
	        &origSetFramebufferOnly);
	Class drawable = NSClassFromString(@"CAMetalDrawable");
	swizzle(drawable, @selector(texture), (IMP)hookTexture, &origTexture);
	swizzle(drawable, @selector(present), (IMP)hookPresent, &origPresent);
	swizzle(drawable, @selector(presentAtTime:), (IMP)hookPresentAt, &origPresentAt);
	swizzle(drawable, @selector(presentAfterMinimumDuration:), (IMP)hookPresentAfter, &origPresentAfter);

	swizzle([NSView class], @selector(displayLinkWithTarget:selector:), (IMP)hookViewLink, &origViewLink);
	swizzle([NSWindow class], @selector(displayLinkWithTarget:selector:), (IMP)hookWindowLink, &origWindowLink);
	swizzle([NSScreen class], @selector(displayLinkWithTarget:selector:), (IMP)hookScreenLink, &origScreenLink);
	Class link = NSClassFromString(@"CADisplayLink");
	if (link) {
		Method m = class_getClassMethod(link, @selector(displayLinkWithTarget:selector:));
		if (m) {
			origClassLink = method_setImplementation(m, (IMP)hookClassLink);
		}
	}
	Class metalLink = NSClassFromString(@"CAMetalDisplayLink");
	if (metalLink) {
		swizzle(metalLink, @selector(setDelegate:), (IMP)hookSetMetalDelegate, &origSetMetalDelegate);
	}
	swizzle([NSApplication class], @selector(sendEvent:), (IMP)hookSendEvent, &origSendEvent);
	swizzle([NSTextInputContext class], @selector(initWithClient:), (IMP)hookInitWithClient, &origInitWithClient);
	emit("N start %d %d", getpid(), readback);
}
