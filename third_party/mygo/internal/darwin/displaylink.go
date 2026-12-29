//go:build darwin && !ios

package darwin

import (
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// On macOS, once AppKit enters [NSApp run], any CADisplayLink attached to
// NSRunLoop.mainRunLoop (whether created from NSView, NSWindow, or NSScreen,
// and regardless of preferredFrameRateRange) is throttled to the primary
// display's refresh rate when a window sits on a higher-refresh secondary
// display — e.g. a 60 Hz built-in Main Display alongside a 180 Hz external
// display. Creating the CADisplayLink from the secondary NSScreen and
// attaching it to a dedicated background thread's CFRunLoop delivers ticks
// at that screen's full refresh rate, respects setPaused: and
// setPreferredFrameRateRange:, and sleeps with zero wakeups while paused.

// shouldUseBgDisplayLink reports whether a window's screen refreshes faster
// than the primary display, which triggers AppKit's main-run-loop throttling.
func shouldUseBgDisplayLink(screenHz, primaryHz int) bool {
	return screenHz > 0 && primaryHz > 0 && screenHz > primaryHz
}

// secondaryHighRefreshScreen returns the window's NSScreen when it refreshes
// faster than the primary display (NSScreen.screens[0]), or 0 otherwise.
func (s *surface) secondaryHighRefreshScreen() id {
	if s.w == nil || s.w.win == 0 {
		return 0
	}
	screen := send(s.w.win, "screen")
	if screen == 0 || !respondsTo(screen, "displayLinkWithTarget:selector:") || !respondsTo(screen, "maximumFramesPerSecond") {
		return 0
	}
	screens := send(class("NSScreen"), "screens")
	if sendInt(screens, "count") < 2 {
		return 0
	}
	primary := send(screens, "objectAtIndex:", 0)
	if primary == 0 || primary == screen {
		return 0
	}
	if !shouldUseBgDisplayLink(sendInt(screen, "maximumFramesPerSecond"), sendInt(primary, "maximumFramesPerSecond")) {
		return 0
	}
	return screen
}

// bgDisplayLink is a CADisplayLink driven on bgLinks' background CFRunLoop
// thread and marshaled back to the main thread for frame delivery.
type bgDisplayLink struct {
	s         *surface
	link      id           // CADisplayLink, retained until invalidate on bgLinks thread
	target    id           // MyGoBgLinkTarget, retained until invalidate on bgLinks thread
	post      func(func()) // immutable copy of s.w.b.post for race-free bg access
	deliverFn func()       // pre-bound bl.deliver to avoid per-tick closures
	pending   atomic.Bool  // coalesces ticks while a delivery is queued on main
	dead      bool         // bgLinks thread only: invalidated and released
}

// deliver runs on the main thread for a coalesced tick from the background
// display link.
func (bl *bgDisplayLink) deliver() {
	bl.pending.Store(false)
	s := bl.s
	if s.w.closed || s.bgLink != bl {
		return
	}
	s.tick()
}

// onTick runs on the background display-link thread when CADisplayLink fires.
func (bl *bgDisplayLink) onTick() {
	if bl.pending.CompareAndSwap(false, true) {
		bl.post(bl.deliverFn)
	}
}

// invalidate stops and releases the link on the background thread.
func (bl *bgDisplayLink) invalidate() {
	if bl.dead {
		return
	}
	bl.dead = true
	bgLinks.mu.Lock()
	delete(bgLinks.byTarget, bl.target)
	bgLinks.mu.Unlock()
	send(bl.link, "invalidate")
	release(bl.link)
	release(bl.target)
}

// bgLinkLoop runs a single lazy-started background thread with its own
// CFRunLoop for secondary high-refresh display links.
type bgLinkLoop struct {
	once   sync.Once
	rl     uintptr // CFRunLoopRef of the background thread
	nsRL   id      // NSRunLoop.currentRunLoop of the background thread (retained)
	source uintptr // CFRunLoopSourceRef for running ops on this thread

	mu       sync.Mutex
	ops      []func()
	byTarget map[id]*bgDisplayLink
}

var bgLinks bgLinkLoop

// start initializes the background display-link thread once and waits until
// its CFRunLoop and source are ready to accept operations.
func (l *bgLinkLoop) start() {
	l.once.Do(func() {
		l.byTarget = map[id]*bgDisplayLink{}
		classDef("MyGoBgLinkTarget", "NSObject", nil, []objc.MethodDef{
			method("mygoBgTick:", func(self id, _ objc.SEL, _ id) {
				l.mu.Lock()
				bl := l.byTarget[self]
				l.mu.Unlock()
				if bl != nil {
					bl.onTick()
				}
			}),
		})

		var cfRunLoopGetCurrent func() uintptr
		var cfRunLoopRun func()
		purego.RegisterLibFunc(&cfRunLoopGetCurrent, libCF, "CFRunLoopGetCurrent")
		purego.RegisterLibFunc(&cfRunLoopRun, libCF, "CFRunLoopRun")

		var setQoS func(class uint32, priority int32) int32
		if h, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_GLOBAL|purego.RTLD_NOW); err == nil {
			purego.RegisterLibFunc(&setQoS, h, "pthread_set_qos_class_self_np")
		}

		// One callback for the lifetime of the process (purego callbacks are never freed).
		drainCB := purego.NewCallback(func(info uintptr) {
			l.drain()
		})

		ready := make(chan struct{})
		go func() {
			runtime.LockOSThread()
			if setQoS != nil {
				const qosUserInteractive = 0x21
				setQoS(qosUserInteractive, 0)
			}
			withPool(func() {
				l.rl = cfRunLoopGetCurrent()
				l.nsRL = retain(send(class("NSRunLoop"), "currentRunLoop"))
				var ctx [10]uintptr // CFRunLoopSourceContext; perform is the last field
				ctx[9] = drainCB
				l.source = cfRunLoopSourceCreate(0, 0, unsafe.Pointer(&ctx[0]))
				cfRunLoopAddSource(l.rl, l.source, kCFRunLoopCommonModes)
			})
			close(ready)
			cfRunLoopRun()
		}()
		<-ready
	})
}

// do queues fn to run in FIFO order on the background CFRunLoop thread.
func (l *bgLinkLoop) do(fn func()) {
	l.mu.Lock()
	l.ops = append(l.ops, fn)
	first := len(l.ops) == 1
	l.mu.Unlock()
	if first {
		purego.SyscallN(cfRunLoopSourceSignalFn, l.source)
		purego.SyscallN(cfRunLoopWakeUpFn, l.rl)
	}
}

func (l *bgLinkLoop) drain() {
	for {
		l.mu.Lock()
		if len(l.ops) == 0 {
			l.mu.Unlock()
			return
		}
		fn := l.ops[0]
		l.ops[0] = nil
		l.ops = l.ops[1:]
		l.mu.Unlock()
		withPool(fn)
	}
}
