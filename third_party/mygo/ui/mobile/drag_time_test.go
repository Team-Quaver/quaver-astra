package mobile

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/surface"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// drag.pointer must time its velocity samples by PointerEvent.Time when the
// platform reports one, so batched historical touch samples delivered
// microseconds apart (as Android's SurfaceWindow.kt sends from a MotionEvent)
// do not read as a fast throw. Without a timestamp it falls back to
// Context.Now, and samples of the two clocks never mix.
func TestDragUsesPointerEventTime(t *testing.T) {
	t.Run("batched historical samples", func(t *testing.T) {
		var c *ui.Context
		tt := ui.NewTester(func() { c = ui.Current() }, 400, 200)
		d := newDrag(c, style.Horizontal)
		var gotPos, gotVel float32
		d.release = func(pos, velocity float32) { gotPos, gotVel = pos, velocity }

		// 57.14 DIP left over 300 ms (~190.5 DIP/s), arriving 10 µs apart on
		// the window's clock: the SwipeRow swipe from #4722.
		const (
			startX  = float32(266.67)
			travel  = float32(-150.0 / 2.625) // -57.142857 DIP (700 -> 550 px at 420 dpi)
			steps   = 20
			stepMS  = 15.0
			baseMS  = 1000.0
			wantVel = travel / 0.3
		)
		d.pointer(ui.PointerEvent{Kind: ui.PointerPress, Window: ui.Point{X: startX, Y: 30}, Time: baseMS})
		for i := 1; i <= steps; i++ {
			tt.Advance(10 * time.Microsecond)
			x := startX + travel*float32(i)/steps
			d.pointer(ui.PointerEvent{Kind: ui.PointerMove, Window: ui.Point{X: x, Y: 30}, Time: baseMS + float64(i)*stepMS})
		}
		tt.Advance(10 * time.Microsecond)
		d.pointer(ui.PointerEvent{Kind: ui.PointerRelease, Window: ui.Point{X: startX + travel, Y: 30}, Time: baseMS + steps*stepMS})

		if math.Abs(float64(gotVel-wantVel)) > 5 {
			t.Fatalf("velocity = %.1f DIP/s, want ~%.1f DIP/s", gotVel, wantVel)
		}
		// Open on Leading (rest 80), swiped back 57.14 DIP at -190.5 DIP/s:
		// must settle at 0 (closed), not Trailing (-80).
		to := 80 + gotPos + throw(gotVel)
		points := []float32{0, -80, 80}
		if got := points[nearest(to, points)]; got != 0 {
			t.Fatalf("settled at %v (to=%.1f, pos=%.1f, vel=%.1f), want 0", got, to, gotPos, gotVel)
		}
	})

	t.Run("paused before release on host clock", func(t *testing.T) {
		var c *ui.Context
		tt := ui.NewTester(func() { c = ui.Current() }, 400, 200)
		d := newDrag(c, style.Horizontal)
		var gotVel float32
		d.release = func(_, velocity float32) { gotVel = velocity }

		d.pointer(ui.PointerEvent{Kind: ui.PointerPress, Window: ui.Point{X: 200, Y: 30}, Time: 1000})
		d.pointer(ui.PointerEvent{Kind: ui.PointerMove, Window: ui.Point{X: 160, Y: 30}, Time: 1020})
		d.pointer(ui.PointerEvent{Kind: ui.PointerMove, Window: ui.Point{X: 120, Y: 30}, Time: 1040})
		tt.Advance(time.Millisecond)
		d.pointer(ui.PointerEvent{Kind: ui.PointerRelease, Window: ui.Point{X: 120, Y: 30}, Time: 1200})

		if gotVel != 0 {
			t.Fatalf("velocity after 160 ms pause = %.1f DIP/s, want 0", gotVel)
		}
	})

	t.Run("fallback to context clock when Time is 0", func(t *testing.T) {
		var c *ui.Context
		tt := ui.NewTester(func() { c = ui.Current() }, 400, 200)
		d := newDrag(c, style.Horizontal)
		var gotVel float32
		d.release = func(_, velocity float32) { gotVel = velocity }

		d.pointer(ui.PointerEvent{Kind: ui.PointerPress, Window: ui.Point{X: 200, Y: 30}})
		tt.Advance(16 * time.Millisecond)
		d.pointer(ui.PointerEvent{Kind: ui.PointerMove, Window: ui.Point{X: 184, Y: 30}})
		tt.Advance(16 * time.Millisecond)
		d.pointer(ui.PointerEvent{Kind: ui.PointerMove, Window: ui.Point{X: 168, Y: 30}})
		tt.Advance(16 * time.Millisecond)
		d.pointer(ui.PointerEvent{Kind: ui.PointerRelease, Window: ui.Point{X: 152, Y: 30}})

		if gotVel >= -100 {
			t.Fatalf("fallback velocity = %.1f DIP/s, want fast leftward throw", gotVel)
		}
	})

	t.Run("host and context clocks never mix", func(t *testing.T) {
		var c *ui.Context
		tt := ui.NewTester(func() { c = ui.Current() }, 400, 200)
		d := newDrag(c, style.Horizontal)
		var gotVel float32
		d.release = func(_, velocity float32) { gotVel = velocity }

		// Host-timed moves followed by an untimed release: drop old samples
		// rather than subtracting 1970 from today's clock.
		d.pointer(ui.PointerEvent{Kind: ui.PointerPress, Window: ui.Point{X: 200, Y: 30}, Time: 1000})
		d.pointer(ui.PointerEvent{Kind: ui.PointerMove, Window: ui.Point{X: 160, Y: 30}, Time: 1020})
		d.pointer(ui.PointerEvent{Kind: ui.PointerMove, Window: ui.Point{X: 120, Y: 30}, Time: 1040})
		d.pointer(ui.PointerEvent{Kind: ui.PointerRelease, Window: ui.Point{X: 120, Y: 30}, Time: 0})
		if gotVel != 0 {
			t.Fatalf("untimed release after host-timed moves: velocity = %.1f, want 0", gotVel)
		}

		// Untimed press followed by host-timed moves and release: keep only
		// the host-timed samples.
		d.pointer(ui.PointerEvent{Kind: ui.PointerPress, Window: ui.Point{X: 200, Y: 30}, Time: 0})
		d.pointer(ui.PointerEvent{Kind: ui.PointerMove, Window: ui.Point{X: 180, Y: 30}, Time: 2000})
		d.pointer(ui.PointerEvent{Kind: ui.PointerMove, Window: ui.Point{X: 160, Y: 30}, Time: 2040})
		d.pointer(ui.PointerEvent{Kind: ui.PointerRelease, Window: ui.Point{X: 160, Y: 30}, Time: 2040})
		if want := float32(-500); math.Abs(float64(gotVel-want)) > 1 {
			t.Fatalf("host-timed moves after untimed press: velocity = %.1f, want %.1f", gotVel, want)
		}
		_ = tt
	})
}

type stubSurface struct {
	platform.Surface
	w, h float64
}

func (s *stubSurface) Native() platform.SurfaceNative            { return platform.SurfaceNative{} }
func (s *stubSurface) Size() (float64, float64, float64)         { return s.w, s.h, 1 }
func (s *stubSurface) RequestFrame()                             {}
func (s *stubSurface) RefreshRate() float64                      { return 60 }
func (s *stubSurface) PresentPixels([]byte, int, int, int)       {}
func (s *stubSurface) SetCursor(platform.Cursor)                 {}
func (s *stubSurface) SetTextInput(platform.TextInputState)      {}
func (s *stubSurface) UpdateAccessibility(*platform.AccessTree)  {}

func mountHost(t *testing.T, w, h float64, view func()) *surface.Conn {
	t.Helper()
	conn := &surface.Conn{
		Surface:     &stubSurface{w: w, h: h},
		Post:        func(fn func()) { fn() },
		Preferences: func() platform.Preferences { return platform.Preferences{ReduceMotion: true} },
	}
	ui.View(view).AttachContent(conn)
	t.Cleanup(func() { conn.Detach() })
	conn.Event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	return conn
}

func sendBatchedSwipe(conn *surface.Conn, from, to ui.Point, startMS, durMS float64, steps int) {
	touch := func(kind platform.SurfaceEventKind, p ui.Point, ms float64) {
		conn.Event(platform.SurfaceEvent{
			Kind:      kind,
			X:         float64(p.X),
			Y:         float64(p.Y),
			Clicks:    1,
			Touch:     true,
			Pointer:   platform.PointerTouch,
			TouchTime: ms / 1000,
			Time:      ms,
		})
	}
	touch(platform.PointerMove, from, startMS)
	touch(platform.PointerDown, from, startMS)
	for i := 1; i <= steps; i++ {
		f := float32(i) / float32(steps)
		p := ui.Point{X: from.X + (to.X-from.X)*f, Y: from.Y + (to.Y-from.Y)*f}
		touch(platform.PointerMove, p, startMS+durMS*float64(i)/float64(steps))
	}
	touch(platform.PointerUp, to, startMS+durMS)
	conn.Event(platform.SurfaceEvent{Kind: platform.PointerLeave, Touch: true})
}

// Batched Android-style historical touch samples sent back-to-back must use
// PointerEvent.Time so SwipeRow, Sheet and PageView settle where the swipe's
// true speed takes them (#4722).
func TestMobileWidgetsUseHostTouchTimes(t *testing.T) {
	t.Run("SwipeRow closes instead of overshooting to Trailing", func(t *testing.T) {
		var s SwipeState
		s.offset().Set(swipeActionWidth) // open on Leading (rest 80)
		conn := mountHost(t, 412, 800, func() {
			SwipeRow(&s, SwipeOptions{
				Leading:  []SwipeAction{{Label: "Pin"}},
				Trailing: []SwipeAction{{Label: "Delete", Destructive: true}},
			}, func() {
				ui.Box().Style(style.Width(style.Fill), style.Height(80))
			})
		})
		// 700 -> 550 px at 420 dpi (2.625 density) = 57.14 DIP in 300 ms.
		sendBatchedSwipe(conn, ui.Point{X: 266.67, Y: 40}, ui.Point{X: 209.52, Y: 40}, 1000, 300, 20)
		if got := s.offset().Peek(); got != 0 {
			t.Fatalf("SwipeRow settled at rest=%v, want 0 (closed)", got)
		}
	})

	t.Run("Sheet does not dismiss on a slow downward drag", func(t *testing.T) {
		open := ui.NewSignal(true)
		conn := mountHost(t, 400, 800, func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
			Sheet(open, SheetOptions{Detents: []float32{0.5, 0.92}}, func() {
				ui.Box().Style(style.Width(style.Fill), style.Grow(1))
			})
		})
		// Flush AfterFrame so the sheet enters at detent 0 (0.5, panel top at Y=400).
		conn.Event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
		conn.Event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
		// 40 DIP down in 300 ms (133 DIP/s): throw is 20 DIP, well short of dismiss (200 DIP).
		sendBatchedSwipe(conn, ui.Point{X: 200, Y: 500}, ui.Point{X: 200, Y: 540}, 1000, 300, 20)
		if !open.Peek() {
			t.Fatal("Sheet dismissed on a slow 40 DIP / 300 ms drag")
		}
		// A genuinely fast downward flick (120 DIP in 40 ms = 3000 DIP/s) still dismisses.
		sendBatchedSwipe(conn, ui.Point{X: 200, Y: 500}, ui.Point{X: 200, Y: 620}, 2000, 40, 4)
		if open.Peek() {
			t.Fatal("Sheet stayed open on a fast downward flick")
		}
	})

	t.Run("PageView stays on page on a slow partial swipe", func(t *testing.T) {
		page := ui.NewSignal(0)
		conn := mountHost(t, 400, 800, func() {
			PageView(page, 3, func(i int) {
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
			}).Style(style.Width(style.Fill), style.Height(style.Fill))
		})
		// 57 DIP left in 300 ms (190 DIP/s < pageFlingSpeed 400, and < w/2 = 200).
		sendBatchedSwipe(conn, ui.Point{X: 300, Y: 400}, ui.Point{X: 243, Y: 400}, 1000, 300, 20)
		if got := page.Peek(); got != 0 {
			t.Fatalf("PageView turned to page %d on a slow 57 DIP / 300 ms drag, want 0", got)
		}
	})
}
