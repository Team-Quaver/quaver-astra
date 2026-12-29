package ui

import (
	"errors"
	"image"
	"runtime"
	"slices"
	"testing"
	"time"
	"weak"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/surface"
	"github.com/egoist/mygo/style"
)

// testSurface is a surface that counts the frames drawn in memory.
type testSurface struct {
	platform.Surface
	pixels int
}

func (s *testSurface) Native() platform.SurfaceNative           { return platform.SurfaceNative{HWND: 1} }
func (s *testSurface) Size() (float64, float64, float64)        { return 200, 100, 1 }
func (s *testSurface) RequestFrame()                            {}
func (s *testSurface) RefreshRate() float64                     { return 60 }
func (s *testSurface) PresentPixels([]byte, int, int, int)      { s.pixels++ }
func (s *testSurface) SetCursor(platform.Cursor)                {}
func (s *testSurface) SetTextInput(platform.TextInputState)     {}
func (s *testSurface) UpdateAccessibility(*platform.AccessTree) {}

// testGPU is a GPU renderer whose device goes away when fail is set.
type testGPU struct {
	fail             bool
	frames, released int
}

func (g *testGPU) Render(*scene.Scene) error {
	if g.fail {
		return errors.New("the device was removed")
	}
	g.frames++
	return nil
}

func (g *testGPU) Release() { g.released++ }

// windowGPUHost returns a window host showing view on a test surface whose GPU
// renderers newGPU makes, and a function drawing a frame, the view
// painted anew in each.
func windowGPUHost(t *testing.T, view func(), make func() (gpuRenderer, error)) (*windowHost, *testSurface, func()) {
	t.Setenv("MYGO_GPU", "")
	newGPU = func(platform.SurfaceNative) (gpuRenderer, error) { return make() }
	t.Cleanup(func() { newGPU = newGPURenderer })
	s := &testSurface{}
	h := &windowHost{conn: &surface.Conn{Surface: s}}
	h.e = newEngine(h)
	if view == nil {
		view = func() { Text("Hello") }
	}
	h.view = view
	return h, s, func() {
		if !h.detached && h.e.root != 0 {
			h.e.markAll(dirtyPaint)
		}
		h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	}
}

// softGPU is a renderer drawing on the CPU, as Direct3D's WARP.
type softGPU struct{ testGPU }

func (g *softGPU) Software() bool { return true }

// A renderer that fails gives way to another at once; without a device,
// frames draw in memory, trying for one again after a wait that grows.
func TestGPUComesBack(t *testing.T) {
	var made []*testGPU
	gone := false
	h, s, frame := windowGPUHost(t, nil, func() (gpuRenderer, error) {
		if gone {
			return nil, errors.New("no device")
		}
		g := &testGPU{}
		made = append(made, g)
		return g, nil
	})
	frame()
	if len(made) != 1 || made[0].frames != 1 || s.pixels != 0 {
		t.Fatalf("first frame: %d renderers, %d frames in memory", len(made), s.pixels)
	}
	made[0].fail = true
	frame()
	if made[0].released != 1 || len(made) != 2 || made[1].frames != 1 || s.pixels != 0 {
		t.Fatalf("after a failure: released %d, %d renderers, %d frames in memory", made[0].released, len(made), s.pixels)
	}
	gone = true
	made[1].fail = true
	frame()
	frame()
	if len(made) != 2 || s.pixels != 2 || h.backoff != time.Second {
		t.Fatalf("without a device: %d renderers, %d frames in memory, wait %v", len(made), s.pixels, h.backoff)
	}
	h.retryAt = time.Now()
	frame()
	if s.pixels != 3 || h.backoff != 2*time.Second || h.retryAt.IsZero() {
		t.Fatalf("still without a device: %d frames in memory, wait %v", s.pixels, h.backoff)
	}
	gone = false
	h.retryAt = time.Now()
	frame()
	if len(made) != 3 || made[2].frames != 1 || s.pixels != 3 || !h.retryAt.IsZero() {
		t.Fatalf("once back: %d renderers, %d frames in memory", len(made), s.pixels)
	}
}

// timingOutGPU is a GPU renderer whose frames the GPU does not finish in
// time: the device is not gone, it is wedged.
type timingOutGPU struct{ testGPU }

func (g *timingOutGPU) TimedOut() bool { return g.fail }

// A frame the GPU did not finish in time draws in memory, and the GPU is
// left alone until the wait is over.
func TestFrameTimeoutDrawsInMemory(t *testing.T) {
	var made []*timingOutGPU
	h, s, frame := windowGPUHost(t, nil, func() (gpuRenderer, error) {
		g := &timingOutGPU{}
		made = append(made, g)
		return g, nil
	})
	frame()
	if len(made) != 1 || made[0].frames != 1 || s.pixels != 0 {
		t.Fatalf("first frame: %d renderers, %d frames in memory", len(made), s.pixels)
	}
	made[0].fail = true
	frame()
	if made[0].released != 1 || len(made) != 1 || s.pixels != 1 {
		t.Fatalf("after a timeout: released %d, %d renderers, %d frames in memory", made[0].released, len(made), s.pixels)
	}
	if h.backoff != time.Second || h.retryAt.IsZero() {
		t.Fatalf("after a timeout: wait %v, retry at %v", h.backoff, h.retryAt)
	}
	frame()
	if len(made) != 1 || s.pixels != 2 {
		t.Fatalf("during the wait: %d renderers, %d frames in memory", len(made), s.pixels)
	}
	h.retryAt = time.Now()
	frame()
	if len(made) != 2 || made[1].frames != 1 || s.pixels != 2 {
		t.Fatalf("once the wait is over: %d renderers, %d frames in memory", len(made), s.pixels)
	}
}

// A renderer drawing in software takes the place of a GPU gone, and the
// window tries for the GPU again from time to time until it is back.
func TestSoftwareUntilTheGPUIsBack(t *testing.T) {
	onGPU := true
	var gpus []*testGPU
	var soft *softGPU
	h, s, frame := windowGPUHost(t, nil, func() (gpuRenderer, error) {
		if onGPU {
			g := &testGPU{}
			gpus = append(gpus, g)
			return g, nil
		}
		soft = &softGPU{}
		return soft, nil
	})
	frame()
	onGPU = false
	gpus[0].fail = true
	frame()
	if soft == nil || soft.frames != 1 || s.pixels != 0 || !h.degraded || h.retryAt.IsZero() {
		t.Fatalf("after the loss: software %v, %d frames in memory, degraded %v", soft != nil, s.pixels, h.degraded)
	}
	first := soft
	h.retryAt = time.Now()
	frame()
	if first.released != 1 || soft == first || soft.frames != 1 || h.backoff != 2*time.Second {
		t.Fatalf("trying again: released %d, wait %v", first.released, h.backoff)
	}
	onGPU = true
	h.retryAt = time.Now()
	frame()
	if soft.released != 1 || len(gpus) != 2 || gpus[1].frames != 1 || h.degraded || !h.retryAt.IsZero() {
		t.Errorf("once back: software released %d, %d GPU renderers, degraded %v", soft.released, len(gpus), h.degraded)
	}
}

// A window that has no GPU renderer for its first frame draws in memory
// for good, and one whose renderer draws in software from the start keeps
// it.
func TestNoGPUFromTheStart(t *testing.T) {
	tries := 0
	h, s, frame := windowGPUHost(t, nil, func() (gpuRenderer, error) {
		tries++
		return nil, errors.New("no device")
	})
	frame()
	frame()
	if tries != 1 || s.pixels != 2 || !h.retryAt.IsZero() {
		t.Errorf("%d tries, %d frames in memory, retry at %v", tries, s.pixels, h.retryAt)
	}
	tries = 0
	h, s, frame = windowGPUHost(t, nil, func() (gpuRenderer, error) {
		tries++
		return &softGPU{}, nil
	})
	frame()
	frame()
	if tries != 1 || s.pixels != 0 || h.degraded || !h.retryAt.IsZero() {
		t.Errorf("software from the start: %d tries, degraded %v, retry at %v", tries, h.degraded, h.retryAt)
	}
}

// With a GPU, every frame draws on it.
func TestEveryFrameOnTheGPU(t *testing.T) {
	g := &testGPU{}
	x := NewSignal[float32](10)
	h, s, frame := windowGPUHost(t, func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(200, 200, 200))).Children(func() {
			Box().Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Width(10), style.Height(10), style.Background(style.RGB(0, 0, 255)), style.Position(style.Absolute), style.Left(x.Get()), style.Top(10))
			}))
		})
	}, func() (gpuRenderer, error) { return g, nil })
	frame()
	x.Set(30)
	frame()
	x.Set(40)
	frame()
	if g.frames != 3 || s.pixels != 0 || h.framePath() != "drawn on the GPU" {
		t.Errorf("%d frames on the GPU, %d drawn in memory, the last %q", g.frames, s.pixels, h.framePath())
	}
}

// Frames with transformed elements, moving or at rest, draw on the GPU.
func TestTransformedFramesStayOnGPU(t *testing.T) {
	g := &testGPU{}
	active := true
	h, s, frame := windowGPUHost(t, func() {
		Box().Style(style.Width(30), style.Height(20), style.Translate(10, 10), style.Rotate(8), style.Background(style.RGB(50, 80, 200))).
			Draw(func(p *Painter, r Rect) {
				if active {
					p.AnimationFrame()
				}
			})
	}, func() (gpuRenderer, error) { return g, nil })
	frame()
	frame()
	active = false
	frame()
	if g.frames != 3 || s.pixels != 0 || h.soft.Image.Pix != nil {
		t.Fatal("active or resting transforms switched to CPU rendering")
	}
}

// A painter tells whether its frame draws on a GPU: from the first frame,
// whose renderer is made as it paints; not with a renderer drawing in
// software, nor in memory, nor headless. When that changes as a frame is
// presented, the window is painted again.
func TestAccelerated(t *testing.T) {
	soft, fail := false, false
	var told []bool
	h, _, frame := windowGPUHost(t, func() {
		Box().Style(style.Width(20), style.Height(20)).Draw(func(p *Painter, r Rect) { told = append(told, p.Accelerated()) })
	}, func() (gpuRenderer, error) {
		switch {
		case fail:
			return nil, errors.New("no device")
		case soft:
			return &softGPU{}, nil
		}
		return &testGPU{}, nil
	})
	surfaceFrame := func() { h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame}) }
	frame()
	if len(told) != 1 || !told[0] {
		t.Fatalf("on a GPU: told %v", told)
	}
	h.gpu.(*testGPU).fail, fail = true, true
	frame()
	if h.gpu != nil || !h.e.dirty() {
		t.Fatalf("after the loss: renderer %v, painted again %v", h.gpu, h.e.dirty())
	}
	told = told[:0]
	surfaceFrame()
	if len(told) != 1 || told[0] {
		t.Fatalf("in memory: told %v", told)
	}
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceRenew})
	soft, fail = true, false
	told = told[:0]
	surfaceFrame()
	if len(told) != 1 || told[0] {
		t.Errorf("in software: told %v", told)
	}
	var headless []bool
	Render(func() {
		Box().Style(style.Width(20), style.Height(20)).Draw(func(p *Painter, r Rect) { headless = append(headless, p.Accelerated()) })
	}, 40, 40, 1)
	if len(headless) == 0 || slices.Contains(headless, true) {
		t.Errorf("headless: told %v", headless)
	}
}

// backgroundSurface is a test surface that records the backgrounds it is
// told (platform.BackgroundSurface).
type backgroundSurface struct {
	testSurface
	told []platform.Color
}

func (s *backgroundSurface) SetBackground(c platform.Color) { s.told = append(s.told, c) }

// bgGPU is a GPU renderer that records the background of the last scene.
type bgGPU struct {
	testGPU
	bg scene.Color
}

func (g *bgGPU) Render(s *scene.Scene) error {
	g.bg = s.Background
	return g.testGPU.Render(s)
}

// The surface and the GPU renderer learn the theme's background, which a
// window shows where it grew before the frame of its new size (#222):
// once per change, and none for a transparent root.
func TestWindowBackground(t *testing.T) {
	g := &bgGPU{}
	dark, transparent := NewSignal(false), NewSignal(false)
	h, _, frame := windowGPUHost(t, func() {
		c := cur()
		Effect(func() {
			if dark.Get() {
				c.SetTheme(DarkTheme())
			} else {
				c.SetTheme(LightTheme())
			}
		})
		c.Root().Style(style.Dynamic(func() style.Attr {
			if transparent.Get() {
				return style.Background(style.Transparent)
			}
			return style.Attr{}
		}))
		Text("Hello")
	}, func() (gpuRenderer, error) { return g, nil })
	s := &backgroundSurface{}
	h.conn.Surface = s
	light, darkBG := sceneColor(LightTheme().Background), sceneColor(DarkTheme().Background)
	step := func(what string, want scene.Color, told []platform.Color) {
		t.Helper()
		frame()
		if g.bg != want || !slices.Equal(s.told, told) {
			t.Fatalf("%s: the renderer drew on %v, the surface was told %v; want %v and %v", what, g.bg, s.told, want, told)
		}
	}
	step("light", light, []platform.Color{platform.Color(light)})
	step("light again", light, []platform.Color{platform.Color(light)})
	dark.Set(true)
	step("dark", darkBG, []platform.Color{platform.Color(light), platform.Color(darkBG)})
	transparent.Set(true)
	step("transparent", scene.Color{}, []platform.Color{platform.Color(light), platform.Color(darkBG), {}})
}

// sceneGPU is a GPU renderer that keeps the last scene it drew, as
// renderers that draw only what changed keep it to compare with the next.
type sceneGPU struct {
	testGPU
	last *scene.Scene
}

func (g *sceneGPU) Render(s *scene.Scene) error {
	g.last = s
	return g.testGPU.Render(s)
}

// A closed window's host lets go of its view, the elements and the scene
// of its last frame, and the bitmaps they drew (#1281), in case something
// still holds the host: only the app's references keep them.
func TestClosedWindowKeepsNoFrame(t *testing.T) {
	var gpu *sceneGPU
	src := image.NewRGBA(image.Rect(0, 0, 256, 256))
	pix := weak.Make(&src.Pix[0])
	bm := NewBitmap(src)
	bitmap := weak.Make(bm)
	h, _, frame := windowGPUHost(t, bitmapView(bm), func() (gpuRenderer, error) {
		gpu = &sceneGPU{}
		return gpu, nil
	})
	src, bm = nil, nil // the view alone holds it
	frame()
	if gpu == nil || gpu.frames != 1 {
		t.Fatal("no frame drawn on the GPU")
	}
	h.detach()
	if gpu.released != 1 {
		t.Errorf("the renderer was released %d times", gpu.released)
	}
	for range 3 {
		runtime.GC()
	}
	if bitmap.Value() != nil || pix.Value() != nil {
		t.Errorf("the closed window's host keeps the bitmap %v, its pixels %v", bitmap.Value() != nil, pix.Value() != nil)
	}
	frame()
	if gpu.frames != 1 || h.last != nil {
		t.Errorf("a closed window drew %d frames", gpu.frames)
	}
	runtime.KeepAlive(h)
}

// bitmapView returns a view that shows bm as an image and draws it.
func bitmapView(bm *Bitmap) func() {
	return func() {
		Image(bm).Style(style.Width(100), style.Height(100))
		Box().Style(style.Width(100), style.Height(100)).Draw(func(p *Painter, r Rect) {
			p.ImageRegion(bm, Rect{}, r)
		})
	}
}

// renewSurface is a test surface whose native objects go and come back,
// as Android's SurfaceView's surface does as the app goes to the
// background and returns, and which counts the first frames it is told of.
type renewSurface struct {
	testSurface
	native      platform.SurfaceNative
	firstFrames int
}

func (s *renewSurface) Native() platform.SurfaceNative { return s.native }
func (s *renewSurface) FirstFrame()                    { s.firstFrames++ }

// renewGPU is a GPU renderer that outlives the surface's native objects,
// as Android's does (renewableRenderer); Attach fails while failAttach.
type renewGPU struct {
	testGPU
	detached, invalidated int
	attached              []platform.SurfaceNative
	failAttach            bool
}

func (g *renewGPU) Detach()     { g.detached++ }
func (g *renewGPU) Invalidate() { g.invalidated++ }
func (g *renewGPU) Attach(n platform.SurfaceNative) error {
	if g.failAttach {
		return errors.New("no surface")
	}
	g.attached = append(g.attached, n)
	return nil
}

// A renderer that outlives the surface's native objects is kept as they
// go (SurfaceRenew), rather than released, and attached to the new ones by
// the next frame, which draws whole with it and is told to the surface as
// its first frame on them: Android's EGL context and its programs stay
// while the app is in the background, and the first frame on its return
// takes milliseconds rather than the second compiling them again took
// (#2055). One that cannot attach is released and another made; one kept
// goes with the system's low memory and with the window.
func TestRendererKeptAcrossSurfaceRenew(t *testing.T) {
	var made []*renewGPU
	h, _, frame := windowGPUHost(t, nil, func() (gpuRenderer, error) {
		g := &renewGPU{}
		made = append(made, g)
		return g, nil
	})
	s := &renewSurface{native: platform.SurfaceNative{Window: 1}}
	h.conn.Surface = s
	frame()
	if len(made) != 1 || made[0].frames != 1 || s.firstFrames != 1 {
		t.Fatalf("first frame: %d renderers, %d first frames", len(made), s.firstFrames)
	}
	g := made[0]
	s.native = platform.SurfaceNative{}
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceRenew})
	if g.detached != 1 || g.released != 0 || h.gpu != nil || h.parked != g {
		t.Fatalf("surface gone: detached %d, released %d times, renderer %v, kept %v", g.detached, g.released, h.gpu, h.parked)
	}
	s.native = platform.SurfaceNative{Window: 2}
	frame()
	if len(made) != 1 || h.gpu != g || h.parked != nil || !slices.Equal(g.attached, []platform.SurfaceNative{s.native}) {
		t.Fatalf("surface back: %d renderers, attached to %v", len(made), g.attached)
	}
	if g.invalidated != 1 || g.frames != 2 || s.firstFrames != 2 || s.pixels != 0 {
		t.Fatalf("surface back: invalidated %d times, %d frames on the GPU, %d first frames, %d in memory", g.invalidated, g.frames, s.firstFrames, s.pixels)
	}
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceRenew})
	g.failAttach = true
	s.native = platform.SurfaceNative{Window: 3}
	frame()
	if g.released != 1 || len(made) != 2 || h.gpu != made[1] || made[1].frames != 1 {
		t.Fatalf("attach failed: released %d times, %d renderers", g.released, len(made))
	}
	g = made[1]
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceRenew})
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceLowMemory})
	if g.released != 1 || h.parked != nil {
		t.Fatalf("low memory: released %d times, kept %v", g.released, h.parked)
	}
	frame()
	if len(made) != 3 || made[2].frames != 1 {
		t.Fatalf("after low memory: %d renderers", len(made))
	}
	g = made[2]
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceRenew})
	h.detach()
	if g.released != 1 || h.parked != nil {
		t.Errorf("closed: released %d times, kept %v", g.released, h.parked)
	}
}

// A renderer that cannot outlive the surface's native objects, as every
// desktop's, is released as they change and made again by the next frame.
func TestRendererReleasedOnSurfaceRenew(t *testing.T) {
	var made []*testGPU
	h, _, frame := windowGPUHost(t, nil, func() (gpuRenderer, error) {
		g := &testGPU{}
		made = append(made, g)
		return g, nil
	})
	frame()
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceRenew})
	if len(made) != 1 || made[0].released != 1 || h.gpu != nil {
		t.Fatalf("renewed: %d renderers, released %d times", len(made), made[0].released)
	}
	frame()
	if len(made) != 2 || made[1].frames != 1 {
		t.Errorf("after: %d renderers", len(made))
	}
}

// composedSurface is a test surface whose frames show through
// DirectComposition.
type composedSurface struct{ testSurface }

func (s *composedSurface) Native() platform.SurfaceNative {
	return platform.SurfaceNative{HWND: 1, Composed: true}
}

// Where the GPU's device is slow to make (#2688), it is made off the main
// thread from the time the window is attached, its first frame drawn in
// memory meanwhile, which makes the window ready to show, and the next
// drawn with the GPU once the device is made; one made already draws the
// first frame; and a composed window, whose frames in memory need the
// device too, waits as before.
func TestFirstFrameShowsBeforeTheDevice(t *testing.T) {
	made := false
	var asked []func()
	prepareGPU = func(_ platform.Surface, ready func()) bool {
		if !made {
			asked = append(asked, ready)
		}
		return made
	}
	t.Cleanup(func() { prepareGPU = nil })
	var renderers []*testGPU
	host := func() (*windowHost, *testSurface, func(), func()) {
		h, s, frame := windowGPUHost(t, nil, func() (gpuRenderer, error) {
			g := &testGPU{}
			renderers = append(renderers, g)
			return g, nil
		})
		var posted []func()
		h.conn.Post = func(fn func()) { posted = append(posted, fn) }
		run := func() {
			for len(posted) > 0 {
				fn := posted[0]
				posted = posted[1:]
				fn()
			}
		}
		return h, s, frame, run
	}
	h, s, frame, run := host()
	ready := false
	h.conn.Ready = func() { ready = true }
	prepareGPU(nil, nil) // as AttachContent asks
	frame()
	run()
	if s.pixels != 1 || len(renderers) != 0 || !ready {
		t.Fatalf("first frame, the device being made: %d frames in memory, %d renderers, ready to show %v", s.pixels, len(renderers), ready)
	}
	if h.accelerated() {
		t.Error("Painter.Accelerated is true while the device is being made")
	}
	frame()
	if s.pixels != 2 || len(renderers) != 0 || len(asked) != 2 {
		t.Fatalf("second frame, the device being made: %d frames in memory, %d renderers, asked %d times", s.pixels, len(renderers), len(asked))
	}
	made = true
	asked[1]()
	run()
	if h.gpuWaiting || !h.e.dirty() {
		t.Fatalf("once the device is made: waiting %v, to paint again %v", h.gpuWaiting, h.e.dirty())
	}
	frame()
	if s.pixels != 2 || len(renderers) != 1 || renderers[0].frames != 1 {
		t.Fatalf("once the device is made: %d frames in memory, %d renderers", s.pixels, len(renderers))
	}
	h, s, frame, _ = host()
	frame()
	if s.pixels != 0 || len(renderers) != 2 || renderers[1].frames != 1 {
		t.Fatalf("device made: %d frames in memory, %d renderers", s.pixels, len(renderers))
	}
	made, asked = false, nil
	h, _, frame, run = host()
	frame()
	h.detached = true
	asked[0]()
	run()
	if h.e.dirty() {
		t.Error("a window closed while the device was made was to be drawn again")
	}
	asked = nil
	cs := &composedSurface{}
	h = &windowHost{conn: &surface.Conn{Surface: cs, Post: func(func()) {}}}
	h.e = newEngine(h)
	h.view = func() { Text("Hello") }
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	if cs.pixels != 0 || len(renderers) != 3 || len(asked) != 0 {
		t.Fatalf("composed window: %d frames in memory, %d renderers, asked %d times", cs.pixels, len(renderers), len(asked))
	}
}

// Showing a window can fire focus or blur synchronously before the first
// SurfaceFrame. Focus state updates do not need layout or paint; real
// pointer input before the first frame still lays out for hit testing,
// and blur after the first frame still clears active input state.
func TestFocusBeforeFirstFrame(t *testing.T) {
	t.Run("focus and blur skip eager layout before first frame", func(t *testing.T) {
		g := &testGPU{}
		draws := 0
		h, s, _ := windowGPUHost(t, func() {
			Box().Style(style.Width(40), style.Height(40)).Draw(func(*Painter, Rect) { draws++ })
		}, func() (gpuRenderer, error) { return g, nil })

		h.event(platform.SurfaceEvent{Kind: platform.SurfaceFocus})
		if h.e.unfocused || h.last != nil || h.unshown || h.e.laidW != 0 || h.e.laidH != 0 || draws != 0 || g.frames != 0 || s.pixels != 0 {
			t.Fatalf("focus before first frame: unfocused=%v painted=%v unshown=%v laid=%vx%v draws=%d gpu=%d pixels=%d",
				h.e.unfocused, h.last != nil, h.unshown, h.e.laidW, h.e.laidH, draws, g.frames, s.pixels)
		}

		h.event(platform.SurfaceEvent{Kind: platform.SurfaceBlur})
		if !h.e.unfocused || h.last != nil || h.unshown || h.e.laidW != 0 || h.e.laidH != 0 || draws != 0 || g.frames != 0 || s.pixels != 0 {
			t.Fatalf("blur before first frame: unfocused=%v painted=%v unshown=%v laid=%vx%v draws=%d gpu=%d pixels=%d",
				h.e.unfocused, h.last != nil, h.unshown, h.e.laidW, h.e.laidH, draws, g.frames, s.pixels)
		}

		h.event(platform.SurfaceEvent{Kind: platform.SurfaceFocus})
		if h.e.unfocused || h.last != nil || h.unshown || h.e.laidW != 0 || h.e.laidH != 0 || draws != 0 || g.frames != 0 || s.pixels != 0 {
			t.Fatalf("refocus before first frame: unfocused=%v painted=%v unshown=%v laid=%vx%v draws=%d gpu=%d pixels=%d",
				h.e.unfocused, h.last != nil, h.unshown, h.e.laidW, h.e.laidH, draws, g.frames, s.pixels)
		}

		// Without input, the first SurfaceFrame lays out and draws normally.
		h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
		if h.last == nil || h.e.laidW != 200 || h.e.laidH != 100 || draws != 1 || g.frames != 1 || s.pixels != 0 {
			t.Fatalf("first frame after focus: painted=%v laid=%vx%v draws=%d gpu=%d pixels=%d",
				h.last != nil, h.e.laidW, h.e.laidH, draws, g.frames, s.pixels)
		}
	})

	t.Run("pointer down before first frame lays out and hit-tests button", func(t *testing.T) {
		g := &testGPU{}
		clicks := 0
		h, _, _ := windowGPUHost(t, func() {
			Button("Go").Style(style.Width(80), style.Height(40)).OnClick(func() { clicks++ })
		}, func() (gpuRenderer, error) { return g, nil })

		h.event(platform.SurfaceEvent{Kind: platform.PointerDown, X: 20, Y: 20, Button: 0, Clicks: 1})
		if h.last == nil || h.e.laidW == 0 || h.e.laidH == 0 {
			t.Fatalf("pointer down before first frame did not run eager layout: painted=%v laid=%vx%v",
				h.last != nil, h.e.laidW, h.e.laidH)
		}
		if h.e.pressed == 0 {
			t.Fatal("pointer down before first frame did not hit-test the button")
		}
		h.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: 20, Y: 20, Button: 0})
		if clicks != 1 {
			t.Fatalf("button clicks after pre-frame press/release = %d, want 1", clicks)
		}
	})

	t.Run("blur after first frame clears press hover and modifiers", func(t *testing.T) {
		g := &testGPU{}
		clicks := 0
		h, _, _ := windowGPUHost(t, func() {
			Button("Go").Style(style.Width(80), style.Height(40)).OnClick(func() { clicks++ })
		}, func() (gpuRenderer, error) { return g, nil })

		h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
		if g.frames != 1 {
			t.Fatalf("first frame gpu draws = %d, want 1", g.frames)
		}

		mods := platform.ModShift | platform.ModCtrl
		h.event(platform.SurfaceEvent{Kind: platform.ModifiersChanged, Mods: mods})
		h.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: 20, Y: 20, Mods: mods})
		h.event(platform.SurfaceEvent{Kind: platform.PointerDown, X: 20, Y: 20, Button: 0, Clicks: 1, Mods: mods})
		if h.e.mods == 0 || h.e.hovered == 0 || h.e.pressed == 0 {
			t.Fatalf("active state before blur: mods=%v hovered=%d pressed=%d", h.e.mods, h.e.hovered, h.e.pressed)
		}

		h.event(platform.SurfaceEvent{Kind: platform.SurfaceBlur})
		if !h.e.unfocused || h.e.pressed != 0 || h.e.hovered != 0 || h.e.mods != 0 {
			t.Fatalf("after blur: unfocused=%v pressed=%d hovered=%d mods=%v",
				h.e.unfocused, h.e.pressed, h.e.hovered, h.e.mods)
		}
		// Releasing after blur must not click the canceled press.
		h.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: 20, Y: 20, Button: 0})
		if clicks != 0 {
			t.Fatalf("button clicks after blur-canceled press = %d, want 0", clicks)
		}
		h.event(platform.SurfaceEvent{Kind: platform.SurfaceFocus})
		if h.e.unfocused {
			t.Fatal("window stayed unfocused after SurfaceFocus")
		}
	})
}
