package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/surface"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// TestActiveRepaintRestsStyles reproduces a window that browses several
// pages and then keeps repainting something small (like a seek bar) every
// 250 ms, so it is never quiet for frameIdle. Once nothing has been mounted
// or retired for frameIdle, the style table must still sweep and compact,
// while frame-level trims (GPU renderer, surface, software framebuffer)
// wait for a quiet window.
func TestActiveRepaintRestsStyles(t *testing.T) {
	t.Setenv("MYGO_GPU", "")
	g := &trimmingGPU{}
	newGPU = func(platform.SurfaceNative) (gpuRenderer, error) { return g, nil }
	t.Cleanup(func() { newGPU = newGPURenderer })

	s := &idleSurface{}
	gen := NewSignal(0)
	var bar Element
	now := time.Now()
	h := &windowHost{
		conn:     &surface.Conn{Surface: s, Post: func(func()) {}},
		clock:    func() time.Time { return now },
		shown:    true,
		gpuAsked: true,
	}
	h.e = newEngine(h)
	t.Cleanup(h.detach)

	size := NewMemo(func() float32 { return 13 })
	ramp := style.Of(style.FontSize(size), style.LineHeight(1.4))
	h.e.mount(func() {
		Column().Children(func() {
			bar = Box().DrawOver(func(*Painter, Rect) {})
			Dynamic(func() {
				g := gen.Get()
				for i := range 200 {
					Text(fmt.Sprint(g, ".", i)).Style(ramp, style.TextColor(style.RGB(uint8(g), 0, 0)))
				}
			})
		})
	})
	frame := func() {
		h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	}
	frame()

	busiest := 0
	for i := range 40 {
		now = now.Add(50 * time.Millisecond)
		gen.Set(i + 1)
		frame()
		busiest = max(busiest, len(h.e.styles.list))
	}
	if busiest < 2000 {
		t.Fatalf("busiest table had only %d slots; test did not grow it", busiest)
	}

	// Keep repainting the small bar every 250 ms for more than frameIdle.
	for range 10 {
		now = now.Add(250 * time.Millisecond)
		bar.Repaint()
		frame()
	}
	// The idle timer fires while frames are still presenting 250 ms apart.
	now = now.Add(250 * time.Millisecond)
	h.idle()

	tb := &h.e.styles
	inUse := len(tb.list) - len(tb.free)
	t.Logf("busiest %d slots; active rest %d (%d in use), cap %d", busiest, len(tb.list), inUse, cap(tb.list))
	if busiest < 2*len(tb.list) {
		t.Errorf("after active rest, style table did not shrink: %d slots (busiest %d)", len(tb.list), busiest)
	}
	if len(tb.list) > 2*inUse+64 {
		t.Errorf("after active rest, style table still has %d slots for %d in use (busiest %d)", len(tb.list), inUse, busiest)
	}
	if cap(tb.list) > 4*len(tb.list) {
		t.Errorf("after active rest, style table cap is %d for %d slots", cap(tb.list), len(tb.list))
	}
	if g.trims != 0 || s.idles != 0 {
		t.Errorf("active window trimmed frame buffers: gpu=%d surface=%d, want 0", g.trims, s.idles)
	}
	if !h.idleArmed {
		t.Error("active window did not rearm idle timer")
	}

	// Further idle ticks while the bar keeps repainting must not re-sweep.
	sweeps := tb.sweeps
	for range 4 {
		now = now.Add(250 * time.Millisecond)
		bar.Repaint()
		frame()
		now = now.Add(250 * time.Millisecond)
		h.idle()
	}
	if tb.sweeps != sweeps {
		t.Errorf("active rest re-swept %d times with no tree or style changes", tb.sweeps-sweeps)
	}

	// Once the bar stops repainting and frameIdle passes, full idle runs.
	now = now.Add(frameIdle)
	h.idle()
	if g.trims != 1 || s.idles != 1 {
		t.Errorf("quiet window: gpu trims=%d surface idles=%d, want 1 each", g.trims, s.idles)
	}
	if h.idleArmed {
		t.Error("quiet window rearmed idle timer")
	}
}

// TestActiveRepaintTrimsSharedAtlases checks that oversized shared glyph
// atlases shrink while a window keeps repainting something small, while
// respecting the nested-frame guard for another window sharing the text
// system.
func TestActiveRepaintTrimsSharedAtlases(t *testing.T) {
	sys := text.New()
	sys.MaskAtlas = scene.NewAtlas(1, 4096, 4096)
	sys.ColorAtlas = scene.NewAtlas(4, 2048, 2048)

	now := time.Now()
	var bar Element
	a := newHeldHost(t, false, func(*heldHost) {
		Column().Children(func() {
			bar = Box().DrawOver(func(*Painter, Rect) {})
			Text("Playing")
		})
	})
	a.clock = func() time.Time { return now }
	a.e.text = sys
	a.conn.Post = func(func()) {}
	t.Cleanup(a.detach)

	nested := false
	b := newHeldHost(t, false, func(*heldHost) {
		Box().Children(func() { Text("Other") }).DrawOver(func(*Painter, Rect) {
			nested = true
			a.idle()
		})
	})
	b.e.text = sys
	b.conn.Post = nil
	t.Cleanup(b.detach)

	a.frame()
	// Advance past frameIdle while keeping lastPresent fresh via Repaint.
	for range 10 {
		now = now.Add(250 * time.Millisecond)
		bar.Repaint()
		a.frame()
	}
	now = now.Add(250 * time.Millisecond)

	// While b is mid-frame, a's active rest must not shrink the shared atlases.
	b.size()
	b.capture()
	if !nested {
		t.Fatal("nested idle did not run during b's capture")
	}
	if sys.MaskAtlas.W != 4096 || sys.ColorAtlas.W != 2048 {
		t.Fatal("active rest shrank shared atlases during another window's frame")
	}

	// Once b is not in a frame, a's active rest shrinks the atlases even
	// though a presented only 250 ms ago.
	a.idle()
	for _, atlas := range []*scene.Atlas{sys.MaskAtlas, sys.ColorAtlas} {
		if len(atlas.Pix) != 4<<20 {
			t.Errorf("active rest atlas holds %d bytes, want 4 MiB", len(atlas.Pix))
		}
	}
	if a.shapingRest {
		t.Error("active rest did not release shaping")
	}

	// Next frame repaints cleanly with the smaller atlases.
	now = now.Add(250 * time.Millisecond)
	bar.Repaint()
	a.frame()
	if a.e.atlasesMoved() {
		t.Error("next frame did not update to the shrunken atlases")
	}
}

// TestActiveRepaintAtlasRetryOnceAfterKeptFrames checks that if an atlas
// stays oversized at the first active rest (because recent glyphs have not
// yet aged past KeptGlyphFrames), it schedules one retry after
// KeptGlyphFrames frames and shrinks then without retrying again.
func TestActiveRepaintAtlasRetryOnceAfterKeptFrames(t *testing.T) {
	sys := text.New()
	now := time.Now()
	var bar Element
	a := newHeldHost(t, false, func(*heldHost) {
		Column().Children(func() {
			bar = Box().DrawOver(func(*Painter, Rect) {})
			Text("Playing")
		})
	})
	a.clock = func() time.Time { return now }
	a.e.text = sys
	a.conn.Post = func(func()) {}
	t.Cleanup(a.detach)

	a.frame()

	// Fill a 4096×4096 mask atlas with recent lasting masks/glyphs exceeding
	// half of a 2048×2048 atlas so the first TrimAtlases cannot shrink yet.
	sys.MaskAtlas = scene.NewAtlas(1, 4096, 4096)
	sys.BeginFrame()
	for i := range 80 {
		k := uint64(i + 1)
		draw := func() (int, int, []byte) { return 200, 200, make([]byte, 200*200) }
		// Mark each mask twice across frames so it becomes a lasting mask.
		sys.Mask(k, draw)
	}
	sys.EndFrame()
	sys.BeginFrame()
	for i := range 80 {
		k := uint64(i + 1)
		sys.Mask(k, func() (int, int, []byte) { return 200, 200, make([]byte, 200*200) })
	}
	sys.EndFrame()

	// Advance past frameIdle with one bar repaint (tree quiet).
	// Because the lasting masks are from last frame, re-insert them right
	// before idle so TrimAtlases leaves MaskAtlas at 4096×4096 on the first try.
	now = now.Add(frameIdle)
	bar.Repaint()
	a.frame()
	// Make the atlas stay oversized by putting 80 fresh lasting masks in the
	// frame just ended (their area > half of 2048×2048).
	sys.BeginFrame()
	for i := range 80 {
		k := uint64(i + 1)
		sys.Mask(k, func() (int, int, []byte) { return 200, 200, make([]byte, 200*200) })
	}
	sys.EndFrame()

	now = now.Add(250 * time.Millisecond)
	a.idle()
	if sys.MaskAtlas.W != 4096 {
		t.Fatalf("first trim shrank atlas still filled with current masks to %d×%d", sys.MaskAtlas.W, sys.MaskAtlas.H)
	}
	if !a.atlasRetry {
		t.Fatal("oversized atlas after first active rest did not schedule a retry")
	}

	// Present KeptGlyphFrames bar-only frames; old masks are no longer used.
	for range text.KeptGlyphFrames {
		now = now.Add(16 * time.Millisecond)
		bar.Repaint()
		a.frame()
	}
	now = now.Add(16 * time.Millisecond)
	a.idle()
	if len(sys.MaskAtlas.Pix) != 4<<20 {
		t.Errorf("retry after KeptGlyphFrames left atlas at %d bytes, want 4 MiB", len(sys.MaskAtlas.Pix))
	}
	if a.atlasRetry {
		t.Error("atlasRetry stayed armed after retry ran")
	}
}

// TestActiveRepaintWaitsDuringTreeActivity checks that while nodes are still
// being mounted/retired every 250 ms (e.g., scrolling a list or flipping
// pages), active rest waits instead of compacting mid-activity, and rests
// once the tree goes quiet even while a small Repaint continues.
func TestActiveRepaintWaitsDuringTreeActivity(t *testing.T) {
	now := time.Now()
	gen := NewSignal(0)
	size := NewMemo(func() float32 { return 13 })
	ramp := style.Of(style.FontSize(size), style.LineHeight(1.4))
	var bar Element
	h := newHeldHost(t, false, func(*heldHost) {
		Column().Children(func() {
			bar = Box().DrawOver(func(*Painter, Rect) {})
			Dynamic(func() {
				g := gen.Get()
				for i := range 100 {
					Text(fmt.Sprint(g, ".", i)).Style(ramp, style.TextColor(style.RGB(uint8(g), 1, 2)))
				}
			})
		})
	})
	h.clock = func() time.Time { return now }
	h.conn.Post = func(func()) {}
	t.Cleanup(h.detach)

	h.frame()
	busiest := 0
	for i := range 30 {
		now = now.Add(250 * time.Millisecond)
		gen.Set(i + 1)
		h.frame()
		busiest = max(busiest, len(h.e.styles.list))
	}
	if busiest < 2000 {
		t.Fatalf("busiest table had only %d slots; test did not grow it", busiest)
	}
	sweepsBefore := h.e.styles.sweeps

	// Tree changed 250 ms ago: idle must not rest yet.
	now = now.Add(250 * time.Millisecond)
	h.idle()
	if h.e.styles.sweeps != sweepsBefore {
		t.Fatalf("active rest swept while tree was still changing (%d -> %d)", sweepsBefore, h.e.styles.sweeps)
	}

	// Now stop changing the tree and only repaint the bar for frameIdle.
	for range 9 {
		now = now.Add(250 * time.Millisecond)
		bar.Repaint()
		h.frame()
	}
	now = now.Add(250 * time.Millisecond)
	h.idle()
	if busiest < 2*len(h.e.styles.list) {
		t.Errorf("style table did not shrink once tree went quiet: %d slots (busiest %d)", len(h.e.styles.list), busiest)
	}
}

// TestActiveRepaintReactiveStylesNoThrash checks that a window whose seek
// bar creates a new style each frame still compacts what earlier pages left
// once the tree goes quiet, and does not keep re-sweeping every frameIdle.
func TestActiveRepaintReactiveStylesNoThrash(t *testing.T) {
	now := time.Now()
	gen := NewSignal(0)
	tick := NewSignal(0)
	size := NewMemo(func() float32 { return 13 })
	ramp := style.Of(style.FontSize(size), style.LineHeight(1.4))
	h := newHeldHost(t, false, func(*heldHost) {
		Column().Children(func() {
			// A widget with a base style whose reactive width changes each frame.
			Button("Play").Style(style.Width(func() float32 { return 100 + float32(tick.Get()%200) }))
			Dynamic(func() {
				g := gen.Get()
				for i := range 200 {
					Text(fmt.Sprint(g, ".", i)).Style(ramp, style.TextColor(style.RGB(uint8(g), 0, 0)))
				}
			})
		})
	})
	h.clock = func() time.Time { return now }
	h.conn.Post = func(func()) {}
	t.Cleanup(h.detach)

	h.frame()
	busiest := 0
	for i := range 35 {
		now = now.Add(50 * time.Millisecond)
		gen.Set(i + 1)
		h.frame()
		busiest = max(busiest, len(h.e.styles.list))
	}
	if busiest < 2000 {
		t.Fatalf("busiest table had only %d slots; test did not grow it", busiest)
	}

	// Keep changing the button's reactive width every 250 ms for > frameIdle.
	for i := range 10 {
		now = now.Add(250 * time.Millisecond)
		tick.Set(i + 1)
		h.frame()
	}
	now = now.Add(250 * time.Millisecond)
	h.idle()
	if busiest < 2*len(h.e.styles.list) {
		t.Fatalf("peak style table did not shrink: %d slots (busiest %d)", len(h.e.styles.list), busiest)
	}

	// Continuing reactive style ticks must not trigger repeated sweeps.
	sweeps := h.e.styles.sweeps
	for i := 10; i < 30; i++ {
		now = now.Add(250 * time.Millisecond)
		tick.Set(i + 1)
		h.frame()
		if i%8 == 0 {
			h.idle()
		}
	}
	if h.e.styles.sweeps != sweeps {
		t.Errorf("reactive style ticks caused %d extra sweeps", h.e.styles.sweeps-sweeps)
	}
}

// TestActiveRepaintRestStylesDeferredWhileHandling checks that if active
// rest fires while an event is being handled (as under a modal's run loop),
// the style rest waits for the next idle after handling finishes.
func TestActiveRepaintRestStylesDeferredWhileHandling(t *testing.T) {
	now := time.Now()
	gen := NewSignal(0)
	size := NewMemo(func() float32 { return 13 })
	ramp := style.Of(style.FontSize(size), style.LineHeight(1.4))
	var bar Element
	h := newHeldHost(t, false, func(*heldHost) {
		Column().Children(func() {
			bar = Box().DrawOver(func(*Painter, Rect) {})
			Dynamic(func() {
				g := gen.Get()
				for i := range 100 {
					Text(fmt.Sprint(g, ".", i)).Style(ramp, style.TextColor(style.RGB(uint8(g), 0, 0)))
				}
			})
		})
	})
	h.clock = func() time.Time { return now }
	h.conn.Post = func(func()) {}
	t.Cleanup(h.detach)

	h.frame()
	for i := range 35 {
		now = now.Add(50 * time.Millisecond)
		gen.Set(i + 1)
		h.frame()
	}
	busiest := len(h.e.styles.list)
	if busiest < 2000 {
		t.Fatalf("busiest table had only %d slots; test did not grow it", busiest)
	}
	for range 10 {
		now = now.Add(250 * time.Millisecond)
		bar.Repaint()
		h.frame()
	}

	now = now.Add(250 * time.Millisecond)
	h.e.handling++
	h.idle()
	h.e.handling--
	if len(h.e.styles.list) != busiest {
		t.Fatalf("rested styles while handling an event: %d slots, want %d", len(h.e.styles.list), busiest)
	}

	// Next active idle after handling finishes must complete the deferred rest.
	now = now.Add(250 * time.Millisecond)
	bar.Repaint()
	h.frame()
	now = now.Add(250 * time.Millisecond)
	h.idle()
	if busiest < 2*len(h.e.styles.list) {
		t.Errorf("deferred active rest did not run after handling ended: %d slots (busiest %d)", len(h.e.styles.list), busiest)
	}
}

// TestActiveRepaintRestsStyleBurstWithoutTreeChange checks that styles
// created without mounting or retiring nodes (e.g., repeated style/theme
// changes) still rest once style creation goes quiet for frameIdle while a
// small Repaint continues.
func TestActiveRepaintRestsStyleBurstWithoutTreeChange(t *testing.T) {
	now := time.Now()
	hue := NewSignal(0)
	var bar Element
	h := newHeldHost(t, false, func(*heldHost) {
		Column().Children(func() {
			bar = Box().DrawOver(func(*Painter, Rect) {})
			for i := range 50 {
				idx := i
				Button(fmt.Sprint(idx)).Style(style.Background(func() style.Color {
					return style.RGB(uint8(hue.Get()), uint8(idx), 0)
				}))
			}
		})
	})
	h.clock = func() time.Time { return now }
	h.conn.Post = func(func()) {}
	t.Cleanup(h.detach)

	h.frame()
	// Let the initial mount rest first so treeRest is false.
	for range 10 {
		now = now.Add(250 * time.Millisecond)
		bar.Repaint()
		h.frame()
	}
	now = now.Add(250 * time.Millisecond)
	h.idle()

	// Now create a burst of styles with zero node mounts/retirements.
	treeGen := h.e.treeGen
	busiest := 0
	for i := range 40 {
		now = now.Add(50 * time.Millisecond)
		hue.Set(i + 1)
		h.frame()
		busiest = max(busiest, len(h.e.styles.list))
	}
	if h.e.treeGen != treeGen {
		t.Fatalf("expected no tree changes, treeGen went %d -> %d", treeGen, h.e.treeGen)
	}
	if busiest < 1000 {
		t.Fatalf("style burst only grew table to %d slots", busiest)
	}

	// Keep repainting the bar for > frameIdle with no further style changes.
	for range 10 {
		now = now.Add(250 * time.Millisecond)
		bar.Repaint()
		h.frame()
	}
	now = now.Add(250 * time.Millisecond)
	h.idle()
	if busiest < 2*len(h.e.styles.list) {
		t.Errorf("style burst did not rest while bar repainted: %d slots (busiest %d)", len(h.e.styles.list), busiest)
	}
}
