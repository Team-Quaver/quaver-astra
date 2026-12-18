package ui

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/surface"
	"github.com/egoist/mygo/internal/wait"
)

// pacedSurface is a test surface whose frames following each other are
// paced by the display, which draws one at once on FrameNow, counts the
// frames drawn in memory and asked for, and may be out of sight.
type pacedSurface struct {
	platform.Surface
	h                  *windowHost
	pixels, now, asked int
	hidden             bool
	occludedAsked      int
}

func (s *pacedSurface) Native() platform.SurfaceNative           { return platform.SurfaceNative{HWND: 1} }
func (s *pacedSurface) Size() (float64, float64, float64)        { return 200, 100, 1 }
func (s *pacedSurface) RequestFrame()                            { s.asked++ }
func (s *pacedSurface) RefreshRate() float64                     { return 60 }
func (s *pacedSurface) PresentPixels([]byte, int, int, int)      { s.pixels++ }
func (s *pacedSurface) SetCursor(platform.Cursor)                {}
func (s *pacedSurface) SetTextInput(platform.TextInputState)     {}
func (s *pacedSurface) UpdateAccessibility(*platform.AccessTree) {}
func (s *pacedSurface) SetFrameRate(float64)                     {}
func (s *pacedSurface) Occluded() bool                           { s.occludedAsked++; return s.hidden }

func (s *pacedSurface) FrameNow() {
	s.now++
	s.h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
}

// refreshSurface is a paced test surface that shows frames drawn in
// memory at once, as Windows' does, and whose display refreshes as the
// test sends on refresh.
type refreshSurface struct {
	pacedSurface
	refresh chan struct{}
}

func (s *refreshSurface) AwaitRefresh() { <-s.refresh }

// pacedHost returns a window host showing view (Hello when nil) on s, and
// functions drawing a frame the surface asks for, at once or paced by the
// display, the view painted anew in each.
func pacedHost(t *testing.T, s platform.Surface, view func()) (h *windowHost, frame, paced func()) {
	t.Setenv("MYGO_GPU", "0")
	// No GPU device to prepare first, as Vulkan's on Linux and Direct3D's
	// on Windows are: the renderers these tests make stand in for them.
	saved := prepareGPU
	prepareGPU = nil
	t.Cleanup(func() { prepareGPU = saved })
	h = &windowHost{conn: &surface.Conn{Surface: s}}
	h.e = newEngine(h)
	if view == nil {
		view = func() { Text("Hello") }
	}
	h.view = view
	draw := func(paced bool) func() {
		return func() {
			if !h.detached && h.e.root != 0 {
				h.e.markAll(dirtyPaint)
			}
			h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame, Paced: paced})
		}
	}
	return h, draw(false), draw(true)
}

// waitingGPU is a GPU renderer that has a frame wait until wake is called,
// while ready is false, and whose device goes away when fail is set.
type waitingGPU struct {
	ready, fail bool
	wake        func()
	frames      int
}

func (g *waitingGPU) Render(*scene.Scene) error {
	if g.fail {
		return errors.New("the device was removed")
	}
	g.frames++
	return nil
}

func (g *waitingGPU) Release() {}

func (g *waitingGPU) Ready(wake func()) bool {
	if g.ready {
		return true
	}
	g.wake = wake
	return false
}

// TestPacedFrameWaitsForTheDisplay checks that a frame paced by the
// display waits, without drawing, for the GPU renderer to be able to draw
// it, and draws once it wakes the window, through the main thread, at the
// time the display asked for it.
func TestPacedFrameWaitsForTheDisplay(t *testing.T) {
	var gpus []*waitingGPU
	newGPU = func(platform.SurfaceNative) (gpuRenderer, error) {
		g := &waitingGPU{ready: true}
		gpus = append(gpus, g)
		return g, nil
	}
	t.Cleanup(func() { newGPU = newGPURenderer })
	s := &pacedSurface{}
	h, frame, paced := pacedHost(t, s, nil)
	t.Setenv("MYGO_GPU", "")
	s.h = h
	var posted []func()
	h.conn.Post = func(fn func()) { posted = append(posted, fn) }
	runPosted := func() {
		fns := posted
		posted = nil
		for _, fn := range fns {
			fn()
		}
	}
	frame()
	g := gpus[0]
	paced()
	if g.frames != 2 {
		t.Fatalf("a paced frame the renderer is ready for: %d frames, want 2", g.frames)
	}

	// Not ready: the frame waits.
	g.ready = false
	paced()
	if g.frames != 2 || g.wake == nil || h.wait == nil || !h.wait.waiting {
		t.Fatalf("waiting: %d frames, wake %v", g.frames, g.wake != nil)
	}
	// The renderer wakes the window through the main thread, which draws
	// the frame at once.
	g.ready = true
	g.wake()
	if g.frames != 2 || len(posted) != 1 {
		t.Fatalf("woken off the main thread: %d frames, %d posted", g.frames, len(posted))
	}
	h.e.markAll(dirtyPaint)
	runPosted()
	if g.frames != 3 || s.now != 1 || h.wait.waiting {
		t.Fatalf("woken: %d frames, %d drawn at once, waiting %v", g.frames, s.now, h.wait.waiting)
	}

	// Refreshes passing while a frame waits ask for the same frame, which
	// draws at the time the first asked for it.
	g.ready = false
	paced()
	asked := h.wait.at
	paced()
	if h.wait.at != asked {
		t.Fatal("a later refresh changed the time of the frame waiting")
	}
	g.ready = true
	g.wake()
	h.e.markAll(dirtyPaint)
	runPosted()
	if g.frames != 4 || s.now != 2 || h.wait.waiting || !h.e.now.Equal(asked) {
		t.Fatalf("waited across refreshes: %d frames, %d drawn at once, waiting %v, frame time %v (asked %v)", g.frames, s.now, h.wait.waiting, h.e.now, asked)
	}

	// A frame the surface draws for another reason, as a resize's, draws
	// the waiting one: a wake after it draws nothing more.
	g.ready = false
	g.wake = nil
	paced()
	frame()
	if g.frames != 5 || h.wait.waiting {
		t.Fatalf("drawn meanwhile: %d frames, waiting %v", g.frames, h.wait.waiting)
	}
	g.wake()
	runPosted()
	if g.frames != 5 || s.now != 2 {
		t.Fatalf("a late wake: %d frames, %d drawn at once", g.frames, s.now)
	}

	// A renderer let go while a frame waits for it never wakes the window:
	// the next paced frame asks the renderer taking its place.
	paced()
	if !h.wait.waiting {
		t.Fatal("not waiting")
	}
	g.fail = true
	frame() // fails: another renderer draws the frames after it
	h.retryAt = time.Now().Add(-time.Second)
	frame()
	if len(gpus) != 2 || h.gpu != gpus[1] || h.wait.waiting {
		t.Fatalf("after a failure: %d renderers, waiting %v", len(gpus), h.wait.waiting)
	}
	gpus[1].ready = false
	paced()
	if !h.wait.waiting || h.wait.on != gpus[1] {
		t.Fatal("the paced frame did not wait for the new renderer")
	}
	h.gpu = &waitingGPU{ready: true}
	paced()
	if h.wait.waiting {
		t.Fatal("a paced frame still waits for a renderer let go")
	}
}

// TestFramesInMemoryWaitForTheRefresh checks that, on a surface that
// shows frames drawn in memory at once, a paced frame following one waits,
// without drawing, for the display's next refresh, and draws at once
// then; that the wait lasts at least half a refresh, and at most two when
// none comes; and that elsewhere paced frames drawn in memory draw at once.
func TestFramesInMemoryWaitForTheRefresh(t *testing.T) {
	s := &refreshSurface{refresh: make(chan struct{})}
	t.Cleanup(func() { close(s.refresh) })
	h, frame, paced := pacedHost(t, s, nil)
	s.h = h
	posted := make(chan func(), 8)
	h.conn.Post = func(fn func()) { posted <- fn }
	runPosted := func() {
		t.Helper()
		wait.For(t, "a function posted to the main thread", posted)()
	}
	waiting := func() bool { return h.wait != nil && h.wait.waiting }
	period := time.Second / 60

	start := time.Now()
	frame()
	if s.pixels != 1 || h.gpu != nil {
		t.Fatalf("first frame: %d drawn in memory, GPU %v", s.pixels, h.gpu != nil)
	}
	paced()
	paced() // a later refresh asks for the same frame
	if s.pixels != 1 || !waiting() {
		t.Fatalf("before the refresh: %d frames, waiting %v", s.pixels, waiting())
	}
	s.refresh <- struct{}{}
	runPosted() // the refresh came
	if d := time.Since(start); d < period/2 {
		t.Errorf("the refresh came after %v, before half a refresh", d)
	}
	if s.pixels != 1 {
		t.Fatalf("woken off the main thread: %d frames", s.pixels)
	}
	h.e.markAll(dirtyPaint)
	runPosted() // the window draws the frame waiting
	if s.pixels != 2 || s.now != 1 || waiting() {
		t.Fatalf("after the refresh: %d frames, %d drawn at once, waiting %v", s.pixels, s.now, waiting())
	}

	// A refresh that never comes holds the next frame two refreshes at most.
	paced()
	if s.pixels != 2 || !waiting() {
		t.Fatalf("waiting again: %d frames, waiting %v", s.pixels, waiting())
	}
	runPosted()
	h.e.markAll(dirtyPaint)
	runPosted()
	if s.pixels != 3 || s.now != 2 {
		t.Fatalf("without a refresh: %d frames, %d drawn at once", s.pixels, s.now)
	}

	// A frame drawn at once, as a resize's, draws while a refresh is
	// awaited, and the paced one waiting with it.
	paced()
	frame()
	if s.pixels != 4 || waiting() {
		t.Fatalf("drawn at once: %d frames, waiting %v", s.pixels, waiting())
	}

	// A surface whose display paces the frames itself, as macOS's and
	// Linux's, draws paced frames in memory at once.
	ps := &pacedSurface{h: h}
	h.conn.Surface = ps
	h.wait.refresh = nil
	frame()
	paced()
	paced()
	if ps.pixels != 3 || waiting() {
		t.Fatalf("paced by the display: %d frames, waiting %v", ps.pixels, waiting())
	}
}

// TestIdleFrameLoopWaitsForTheRefresh checks that, on a surface whose
// frames come as soon as asked for (Windows'), a frame loop whose frames
// change nothing, and so present nothing, still runs once a refresh,
// drawn in memory: the next frame waits for the display's refresh as one
// following a frame presented does (#3359).
func TestIdleFrameLoopWaitsForTheRefresh(t *testing.T) {
	s := &refreshSurface{refresh: make(chan struct{})}
	t.Cleanup(func() { close(s.refresh) })
	ticks := 0
	h, frame, _ := pacedHost(t, s, func() {
		Text("Hello")
		OnFrame(func(Frame) bool { ticks++; return true })
	})
	s.h = h
	posted := make(chan func(), 8)
	h.conn.Post = func(fn func()) { posted <- fn }
	runPosted := func() { t.Helper(); wait.For(t, "a function posted to the main thread", posted)() }
	// WM_PAINT follows InvalidateRect as soon as the queue is empty.
	paint := func() bool {
		asked := s.asked
		h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame, Paced: true})
		return s.asked > asked
	}
	frame() // the first frame presents, and the next waits for the refresh
	paint()
	s.refresh <- struct{}{}
	runPosted() // the refresh came
	runPosted() // the frame waiting draws: the loop runs, nothing changed
	before := ticks
	for n := 0; n < 1000 && paint(); n++ { // no refresh comes from here on
	}
	if ticks-before > 1 {
		t.Fatalf("%d frames of the loop ran before the display's next refresh", ticks-before)
	}
	// The refresh comes: the frame waiting runs the loop, which changes
	// nothing again, and the one after waits for the next refresh.
	s.refresh <- struct{}{}
	runPosted()
	runPosted()
	before = ticks
	for n := 0; n < 1000 && paint(); n++ {
	}
	if ticks-before > 1 {
		t.Fatalf("after a refresh: %d frames of the loop ran before the next", ticks-before)
	}
}

// skippingGPU is a GPU renderer that, as Direct3D's, paces the frames
// following each other only as it presents one, or as a frame it was not
// given tells it (SkipFrame): the next frame then waits until wake.
type skippingGPU struct {
	waitingGPU
	skips int
}

func (g *skippingGPU) Render(s *scene.Scene) error {
	g.ready = false
	return g.waitingGPU.Render(s)
}

func (g *skippingGPU) SkipFrame() {
	g.skips++
	g.ready = false
}

// TestIdleFrameLoopWaitsForTheGPU checks that a frame loop whose frames
// change nothing has the GPU renderer pace them, as it paces frames it
// presents (#3359).
func TestIdleFrameLoopWaitsForTheGPU(t *testing.T) {
	var g *skippingGPU
	newGPU = func(platform.SurfaceNative) (gpuRenderer, error) {
		g = &skippingGPU{}
		return g, nil
	}
	t.Cleanup(func() { newGPU = newGPURenderer })
	s := &pacedSurface{}
	ticks := 0
	h, frame, _ := pacedHost(t, s, func() {
		Text("Hello")
		OnFrame(func(Frame) bool { ticks++; return true })
	})
	t.Setenv("MYGO_GPU", "")
	s.h = h
	var posted []func()
	h.conn.Post = func(fn func()) { posted = append(posted, fn) }
	paint := func() bool {
		asked := s.asked
		h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame, Paced: true})
		return s.asked > asked
	}
	frame()
	if g == nil || g.frames != 1 {
		t.Fatal("the first frame did not render on the GPU")
	}
	// The display refreshes: the renderer wakes the frame waiting, in
	// which the loop changes nothing.
	refresh := func() {
		t.Helper()
		if g.wake == nil {
			t.Fatal("no frame waits for the renderer")
		}
		g.ready = true
		g.wake()
		g.wake = nil
		for len(posted) > 0 {
			fn := posted[0]
			posted = posted[1:]
			fn()
		}
	}
	paint()
	refresh()
	before := ticks
	for n := 0; n < 1000 && paint(); n++ {
	}
	if ticks-before > 1 || g.frames != 1 || g.skips == 0 {
		t.Fatalf("%d frames of the loop ran before the display's next refresh, %d rendered, %d skipped", ticks-before, g.frames, g.skips)
	}
	refresh()
	before = ticks
	for n := 0; n < 1000 && paint(); n++ {
	}
	if ticks-before > 1 {
		t.Fatalf("after a refresh: %d frames of the loop ran before the next", ticks-before)
	}
}
