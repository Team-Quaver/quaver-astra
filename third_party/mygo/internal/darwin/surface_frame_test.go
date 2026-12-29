//go:build darwin && !ios

package darwin

import (
	"runtime"
	"slices"
	"testing"

	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo/internal/platform"
)

// frameHandler is a window handler that leaves the paced frames it is
// sent to draw later while wait is true.
type frameHandler struct {
	platform.WindowHandler
	wait  bool
	paced []bool
}

func (h *frameHandler) SurfaceEvent(ev platform.SurfaceEvent) bool {
	if ev.Kind != platform.SurfaceFrame {
		return false
	}
	h.paced = append(h.paced, ev.Paced)
	return ev.Paced && h.wait
}

// TestDeferredFrames checks that the display link keeps running while the
// content leaves a paced frame to draw later, and only then: once FrameNow
// draws it, and once the content draws any other frame instead (as a
// resize's, or a paced one it can draw), which draws what the one left
// would have, as the content then never calls FrameNow for it.
func TestDeferredFrames(t *testing.T) {
	h := &frameHandler{}
	s := &surface{w: &window{h: h}}
	h.wait = true
	s.frameNow(true)
	if !s.deferred {
		t.Fatal("a paced frame left to draw later: not deferred")
	}
	h.wait = false
	s.FrameNow()
	if s.deferred || h.paced[len(h.paced)-1] {
		t.Fatalf("drawn at once: deferred %v, sent paced %v", s.deferred, h.paced[len(h.paced)-1])
	}

	// A frame AppKit displays, not paced, draws the one left.
	h.wait = true
	s.frameNow(true)
	s.frameNow(false)
	if s.deferred {
		t.Fatal("a frame drawn meanwhile left the link running")
	}

	// A paced frame the content draws, as after its renderer was let go.
	s.frameNow(true)
	h.wait = false
	s.frameNow(true)
	if s.deferred {
		t.Fatal("a paced frame drawn left the link running")
	}

	// Refreshes passing while the content waits keep it deferred.
	h.wait = true
	s.frameNow(true)
	s.frameNow(true)
	if !s.deferred {
		t.Fatal("refreshes passing while the content waits: not deferred")
	}
}

// TestDrawSoon checks that a frame asked for after a pause draws from the
// backend's queue, outside AppKit's display of views (#883), once however
// often it is asked for meanwhile, and not at all when another drew
// first, as a resize's does when AppKit displays the view, unless it was
// asked for again after that one.
func TestDrawSoon(t *testing.T) {
	h := &frameHandler{}
	b := &Backend{bySurface: map[id]*surface{}}
	s := &surface{w: &window{b: b, h: h}, view: 1}
	b.bySurface[s.view] = s
	s.drawSoon()
	s.drawSoon()
	if len(h.paced) != 0 {
		t.Fatal("drew at once")
	}
	drainMainQueue()
	if len(h.paced) != 1 || h.paced[0] {
		t.Fatalf("frames drawn from the queue: %v, want one not paced", h.paced)
	}

	s.drawSoon()
	s.frameNow(false)
	drainMainQueue()
	if len(h.paced) != 2 {
		t.Fatalf("drew %d frames, want the one drawn meanwhile alone", len(h.paced)-1)
	}

	// One asked for after the frame drawn meanwhile, as once the window
	// whose first frame AppKit drew while the window was out of sight
	// shows (SurfaceShown), still draws: dropped with the first, what
	// moves would stop for good.
	s.drawSoon()
	s.frameNow(false)
	s.drawSoon()
	drainMainQueue()
	if len(h.paced) != 4 || s.soon {
		t.Fatalf("asked for after the frame drawn meanwhile: drew %d frames from the queue, want 1", len(h.paced)-3)
	}

	// A window closed meanwhile draws none.
	s.drawSoon()
	s.w.closed = true
	drainMainQueue()
	if len(h.paced) != 4 || s.soon {
		t.Fatalf("a closed window drew %d frames (soon %v)", len(h.paced)-4, s.soon)
	}
}

// TestTickCommitsTransaction checks that the display link's tick commits
// the transaction the last frame presents with, as a resize's does, before
// it draws: that frame keeps its drawable until then, so the next could
// wait a second for one on the thread that commits. After a frame
// presented at once, it commits nothing.
func TestTickCommitsTransaction(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	load()
	if objc.GetClass("MyGoSurfaceView") == 0 {
		registerSurfaceClass()
	}
	var did []string
	flush, backend := flushTransaction, theBackend
	flushTransaction = func() { did = append(did, "commit") }
	defer func() { flushTransaction, theBackend = flush, backend }()
	withPool(func() {
		view := send(send(class("MyGoSurfaceView"), "alloc"), "init")
		defer release(view)
		root, layer := send(class("CALayer"), "layer"), send(class("CAMetalLayer"), "layer")
		send(root, "addSublayer:", uintptr(layer))
		send(view, "setLayer:", uintptr(root))

		b := &Backend{bySurface: map[id]*surface{}}
		s := &surface{w: &window{b: b, h: &tickHandler{did: &did}}, view: view}
		b.bySurface[view], theBackend = s, b
		for _, tc := range []struct {
			transaction uintptr
			want        []string
		}{
			{1, []string{"commit", "frame"}},
			{0, []string{"frame"}},
		} {
			did, s.due = nil, true
			send(layer, "setPresentsWithTransaction:", tc.transaction)
			send(view, "mygoTick:", 0)
			if !slices.Equal(did, tc.want) {
				t.Errorf("presentsWithTransaction %d: the tick did %v, want %v", tc.transaction, did, tc.want)
			}
		}
	})
}

// tickHandler is a window handler that records the frames it is sent.
type tickHandler struct {
	platform.WindowHandler
	did *[]string
}

func (h *tickHandler) SurfaceEvent(ev platform.SurfaceEvent) bool {
	if ev.Kind == platform.SurfaceFrame {
		*h.did = append(*h.did, "frame")
	}
	return false
}

func TestShouldUseBgDisplayLink(t *testing.T) {
	cases := []struct {
		screenHz, primaryHz int
		want                bool
	}{
		{0, 60, false},
		{60, 0, false},
		{60, 60, false},
		{60, 120, false},
		{60, 180, false},
		{120, 120, false},
		{120, 60, true},
		{144, 60, true},
		{180, 60, true},
		{240, 120, true},
	}
	for _, tc := range cases {
		if got := shouldUseBgDisplayLink(tc.screenHz, tc.primaryHz); got != tc.want {
			t.Errorf("shouldUseBgDisplayLink(%d, %d) = %v, want %v", tc.screenHz, tc.primaryHz, got, tc.want)
		}
	}
}

// TestBgDisplayLinkCoalesceAndStale checks that rapid ticks from the
// background display-link thread coalesce into a single main-thread delivery,
// pause the link when no frame is due, and discard ticks from replaced or
// closed links.
func TestBgDisplayLinkCoalesceAndStale(t *testing.T) {
	h := &frameHandler{}
	s := &surface{w: &window{h: h}, due: true, linkRunning: true}

	var posted []func()
	bl := &bgDisplayLink{
		s:    s,
		post: func(fn func()) { posted = append(posted, fn) },
	}
	bl.deliverFn = bl.deliver
	s.bgLink = bl

	// Multiple ticks before the main thread drains coalesce to one post.
	bl.onTick()
	bl.onTick()
	bl.onTick()
	if len(posted) != 1 {
		t.Fatalf("posted %d deliveries for 3 coalesced ticks, want 1", len(posted))
	}

	// Draining delivers one paced frame and clears pending for the next tick.
	fn := posted[0]
	posted = posted[:0]
	fn()
	if len(h.paced) != 1 || !h.paced[0] {
		t.Fatalf("delivered frames = %v, want [true]", h.paced)
	}
	if s.due {
		t.Fatal("s.due stayed true after frame delivery")
	}

	// A tick when nothing is due or deferred pauses the link without drawing.
	bl.onTick()
	if len(posted) != 1 {
		t.Fatalf("posted %d deliveries after drain, want 1", len(posted))
	}
	fn = posted[0]
	posted = posted[:0]
	fn()
	if len(h.paced) != 1 {
		t.Fatalf("idle tick drew a frame: %v", h.paced)
	}
	if s.linkRunning {
		t.Fatal("idle tick did not clear linkRunning")
	}

	// A tick queued before relink replaced s.bgLink is discarded.
	s.due, s.linkRunning = true, true
	bl.onTick()
	s.bgLink = &bgDisplayLink{s: s}
	fn = posted[0]
	posted = posted[:0]
	fn()
	if len(h.paced) != 1 || !s.due {
		t.Fatalf("stale link tick was not discarded: frames=%v due=%v", h.paced, s.due)
	}

	// A tick queued before the window closed is discarded.
	s.bgLink = bl
	bl.onTick()
	s.w.closed = true
	fn = posted[0]
	posted = posted[:0]
	fn()
	if len(h.paced) != 1 {
		t.Fatalf("closed window drew a frame: %v", h.paced)
	}
}
