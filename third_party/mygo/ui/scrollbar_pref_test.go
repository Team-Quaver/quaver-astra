package ui

import (
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// MaxLengthRatio caps the thumb to a fraction of the track's inner length,
// keeps MinLength as a floor (clamped to the track), maps OffsetAt and
// container drags accurately with zero jump, and inherits/overrides via
// Resolve.
func TestScrollbarStyleMaxLengthRatio(t *testing.T) {
	th := *LightTheme()
	// Default (0) leaves the thumb uncapped.
	s := Scrollbar{Box: Rect{0, 0, 100, 204}, View: 200, Content: 210}
	if _, length := s.Thumb(); math.Abs(float64(length-200*200/float32(210))) > 0.01 {
		t.Fatalf("uncapped thumb length = %v, want ~%v", length, 200*200/float32(210))
	}

	// 0.4 caps barely-overflowing content to 40% of the inner track (200 * 0.4 = 80).
	s.Style.MaxLengthRatio = 0.4
	if start, length := s.Thumb(); start != 2 || length != 80 {
		t.Fatalf("capped at top: start=%v length=%v, want 2, 80", start, length)
	}
	for _, off := range []float32{0, 2.5, 5, 7.5, 10} {
		s.Offset = off
		start, length := s.Thumb()
		if length != 80 {
			t.Fatalf("at offset %v: length=%v, want 80", off, length)
		}
		if got := s.OffsetAt(start); math.Abs(float64(got-off)) > 0.01 {
			t.Errorf("capped OffsetAt(Thumb()) at %v = %v", off, got)
		}
	}
	if got := s.OffsetAt(-10); got != 0 {
		t.Errorf("OffsetAt above track = %v, want 0", got)
	}
	if got := s.OffsetAt(500); got != 10 {
		t.Errorf("OffsetAt below track = %v, want 10", got)
	}

	// MinLength wins as a floor when inner*MaxLengthRatio < MinLength,
	// while still clamping to inner on a tiny track.
	small := Scrollbar{
		Box: Rect{0, 0, 100, 54}, View: 50, Content: 55,
		Style: ScrollbarStyle{MinLength: 24, MaxLengthRatio: 0.3}, // 50*0.3 = 15 < 24
	}
	if _, length := small.Thumb(); length != 24 {
		t.Errorf("MinLength floor under MaxLengthRatio: length=%v, want 24", length)
	}
	tiny := Scrollbar{
		Box: Rect{0, 0, 100, 20}, View: 20, Content: 25,
		Style: ScrollbarStyle{MinLength: 24, MaxLengthRatio: 0.3}, // inner = 16 < 24
	}
	if _, length := tiny.Thumb(); length != 16 {
		t.Errorf("tiny track clamp: length=%v, want 16", length)
	}

	// Resolve inherits from theme, allows override (including 1 for uncapped),
	// and clamps out-of-range values.
	th.ScrollbarStyle = ScrollbarStyle{MaxLengthRatio: 0.4}
	if r := (ScrollbarStyle{}).Resolve(&th); r.MaxLengthRatio != 0.4 {
		t.Errorf("Resolve inherited MaxLengthRatio = %v, want 0.4", r.MaxLengthRatio)
	}
	if r := (ScrollbarStyle{MaxLengthRatio: 0.6}).Resolve(&th); r.MaxLengthRatio != 0.6 {
		t.Errorf("Resolve overridden MaxLengthRatio = %v, want 0.6", r.MaxLengthRatio)
	}
	if r := (ScrollbarStyle{MaxLengthRatio: 1}).Resolve(&th); r.MaxLengthRatio != 1 {
		t.Errorf("Resolve uncapped override MaxLengthRatio = %v, want 1", r.MaxLengthRatio)
	}
	if r := (ScrollbarStyle{MaxLengthRatio: 1.5}).Resolve(&th); r.MaxLengthRatio != 1 {
		t.Errorf("Resolve clamped high MaxLengthRatio = %v, want 1", r.MaxLengthRatio)
	}
	th.ScrollbarStyle.MaxLengthRatio = -0.5
	if r := (ScrollbarStyle{}).Resolve(&th); r.MaxLengthRatio != 0 {
		t.Errorf("Resolve clamped negative MaxLengthRatio = %v, want 0", r.MaxLengthRatio)
	}

	// Container thumb drag with MaxLengthRatio maps accurately across [0, reach].
	var sc Element
	tt := NewTester(func() {
		sc = Box().Style(style.Width(100), style.Height(204), style.Overflow(style.Scroll)).
			ScrollbarStyle(ScrollbarStyle{MaxLengthRatio: 0.4}).
			Children(func() {
				Box().Style(style.Width(100), style.Height(244), style.NoShrink(true))
			})
	}, 120, 220)
	tt.MoveTo(Point{50, 100})
	g := tt.e.barGeometry(sc.node(), tt.e.absRect(sc.node()))
	if g.v.H != 80 {
		t.Fatalf("container capped thumb height = %v, want 80", g.v.H)
	}
	tx, ty := g.v.X+g.v.W/2, g.v.Y+g.v.H/2
	travel := g.vTrack.H - 4 - g.v.H // 204 - 4 - 80 = 120
	tt.Press(Point{tx, ty}, 0)
	tt.MoveTo(Point{tx, ty + travel/2})
	if got := tt.e.ext[sc.node()].scroll.scrollY; !near(got, 20) {
		t.Errorf("halfway drag scrolled to %v, want 20", got)
	}
	tt.MoveTo(Point{tx, ty + travel})
	if got := tt.e.ext[sc.node()].scroll.scrollY; !near(got, 40) {
		t.Errorf("end drag scrolled to %v, want 40", got)
	}
	tt.Release(Point{tx, ty + travel})
}

// AlwaysShowScrollbars keeps overflowing containers' bars visible at rest
// with the pointer away (using Thumb at rest and Hover when over the bar),
// allows dragging them immediately, and still respects Scrollbars(false)
// and ScrollbarAxes.
func TestScrollbarsFollowAlwaysShowPreference(t *testing.T) {
	thumb, hover := style.RGB(200, 10, 20), style.RGB(30, 200, 40)
	tt, sc := scrollerTester(ScrollbarStyle{TrackWidth: 20, ThumbWidth: 8, MinLength: 40, Thumb: thumb, Hover: hover}, nil)
	id := sc.node()
	at := func(x, y float32) color.RGBA { return pixelAt(tt.Image(), 140, x, y) }

	// Overlay default: hidden with pointer away.
	tt.MoveTo(Point{130, 130})
	if tt.e.barsShown(id, tt.e.ext[id]) || at(90, 20) == asRGBA(thumb) {
		t.Fatal("overlay bars showed at rest with pointer away")
	}

	// System AlwaysShowScrollbars: visible at rest with Thumb color.
	tt.SetPreferences(Preferences{AlwaysShowScrollbars: true})
	if !tt.e.barsShown(id, tt.e.ext[id]) {
		t.Fatal("AlwaysShowScrollbars did not show bars at rest")
	}
	if got := at(90, 20); got != asRGBA(thumb) {
		t.Errorf("at rest under AlwaysShowScrollbars, thumb = %v, want Thumb %v", got, thumb)
	}
	// Moving onto the bar track switches to Hover color.
	tt.MoveTo(Point{90, 70})
	if got := at(90, 20); got != asRGBA(hover) {
		t.Errorf("hovered under AlwaysShowScrollbars, thumb = %v, want Hover %v", got, hover)
	}
	// Dragging immediately from pointer-away works.
	tt.MoveTo(Point{130, 130})
	g := tt.e.barGeometry(id, tt.e.absRect(id))
	x, y := g.v.X+g.v.W/2, g.v.Y+g.v.H/2
	tt.Press(Point{x, y}, 0)
	tt.MoveTo(Point{x, y + 20})
	tt.Release(Point{x, y + 20})
	if tt.e.ext[id].scroll.scrollY <= 0 {
		t.Error("dragging thumb shown via AlwaysShowScrollbars did not scroll")
	}

	// Toggling back off hides bars at rest again.
	tt.MoveTo(Point{130, 130})
	tt.SetPreferences(Preferences{AlwaysShowScrollbars: false})
	if tt.e.barsShown(id, tt.e.ext[id]) || at(90, 20) == asRGBA(thumb) {
		t.Error("turning AlwaysShowScrollbars off left bars showing at rest")
	}

	// Explicit Scrollbars(false) still hides bars even when AlwaysShowScrollbars is true.
	tt, sc = scrollerTester(ScrollbarStyle{Thumb: thumb}, func(sc Element) { sc.Scrollbars(false) })
	tt.SetPreferences(Preferences{AlwaysShowScrollbars: true})
	tt.MoveTo(Point{130, 130})
	if tt.e.barsShown(sc.node(), tt.e.ext[sc.node()]) {
		t.Error("Scrollbars(false) did not override AlwaysShowScrollbars")
	}

	// ScrollbarAxes still hides disabled axis under AlwaysShowScrollbars.
	tt, sc = scrollerTester(ScrollbarStyle{Thumb: thumb}, func(sc Element) { sc.ScrollbarAxes(true, false) })
	tt.SetPreferences(Preferences{AlwaysShowScrollbars: true})
	g = tt.e.barGeometry(sc.node(), tt.e.absRect(sc.node()))
	if g.vertical || !g.horizontal {
		t.Errorf("ScrollbarAxes(true, false) under AlwaysShowScrollbars: h=%v v=%v", g.horizontal, g.vertical)
	}
}

// Under overlay scroll bars, scrolling flashes the bars at full opacity
// during the hold (with no extra frames requested), smoothly fades them out
// afterward, and hides them instantly under ReduceMotion.
func TestScrollbarsOverlayFlashAndFade(t *testing.T) {
	thumb := style.RGB(200, 10, 20)
	white := color.RGBA{255, 255, 255, 255}

	t.Run("hold and fade", func(t *testing.T) {
		tt, sc := scrollerTester(ScrollbarStyle{TrackWidth: 20, ThumbWidth: 8, MinLength: 40, Thumb: thumb}, nil)
		at := func(x, y float32) color.RGBA { return pixelAt(tt.Image(), 140, x, y) }
		tt.MoveTo(Point{130, 130})
		if at(90, 20) != white || tt.Timers() != 0 {
			t.Fatalf("before scroll: pixel %v, timers %d", at(90, 20), tt.Timers())
		}

		// Scroll with pointer outside: bar appears immediately and holds with no frames asked.
		sc.ScrollTo(0, 60)
		tt.Frame()
		g := tt.e.barGeometry(sc.node(), tt.e.absRect(sc.node()))
		tx, ty := g.v.X+g.v.W/2, g.v.Y+g.v.H/2
		if got := at(tx, ty); got != asRGBA(thumb) {
			t.Fatalf("after scroll: thumb pixel = %v, want %v", got, thumb)
		}
		if tt.FrameRequested() {
			t.Error("hold phase asked for frames before hold elapsed")
		}
		// Mid-hold: still solid, still no frames asked.
		tt.Advance(300 * time.Millisecond)
		if got := at(tx, ty); got != asRGBA(thumb) {
			t.Fatalf("mid-hold: thumb pixel = %v, want %v", got, thumb)
		}
		if tt.FrameRequested() {
			t.Error("mid-hold asked for frames")
		}
		// Mid-fade (~825ms after scroll): partially translucent (blended toward white) and fading.
		tt.Advance(500 * time.Millisecond)
		mid := at(tx, ty)
		if mid == asRGBA(thumb) || mid == white {
			t.Fatalf("mid-fade: thumb pixel = %v, want blended between %v and %v", mid, thumb, white)
		}
		if !tt.FrameRequested() {
			t.Error("mid-fade did not ask for next frame")
		}
		// After fade finishes: completely gone, idle, zero timers.
		tt.Advance(300 * time.Millisecond)
		if got := at(tx, ty); got != white {
			t.Errorf("after fade: pixel = %v, want %v", got, white)
		}
		if tt.FrameRequested() || tt.Timers() != 0 {
			t.Errorf("after fade: FrameRequested=%v, timers=%d", tt.FrameRequested(), tt.Timers())
		}
	})

	t.Run("reduce motion hides instantly", func(t *testing.T) {
		tt, sc := scrollerTester(ScrollbarStyle{TrackWidth: 20, ThumbWidth: 8, MinLength: 40, Thumb: thumb}, nil)
		tt.SetReduceMotion(true)
		at := func(x, y float32) color.RGBA { return pixelAt(tt.Image(), 140, x, y) }
		tt.MoveTo(Point{130, 130})
		sc.ScrollTo(0, 60)
		tt.Frame()
		g := tt.e.barGeometry(sc.node(), tt.e.absRect(sc.node()))
		tx, ty := g.v.X+g.v.W/2, g.v.Y+g.v.H/2
		if got := at(tx, ty); got != asRGBA(thumb) {
			t.Fatalf("after scroll under ReduceMotion: pixel = %v, want %v", got, thumb)
		}
		// Just after barFlashHold: already completely gone with no fade frames.
		tt.Advance(barFlashHold + 20*time.Millisecond)
		if got := at(tx, ty); got != white {
			t.Errorf("after hold under ReduceMotion: pixel = %v, want %v", got, white)
		}
		if tt.FrameRequested() || tt.Timers() != 0 {
			t.Errorf("after hold under ReduceMotion: FrameRequested=%v, timers=%d", tt.FrameRequested(), tt.Timers())
		}
	})

	// A frame's time lags the clock where it is the display's, as on
	// Android, or where the frame waited for the display: the frame the
	// end of the hold wakes may come at a time before that end.
	t.Run("frames that lag the clock still fade", func(t *testing.T) {
		tt, sc := scrollerTester(ScrollbarStyle{TrackWidth: 20, ThumbWidth: 8, MinLength: 40, Thumb: thumb}, nil)
		tt.MoveTo(Point{130, 130})
		sc.ScrollTo(0, 60)
		tt.Frame()
		const lag = 5 * time.Millisecond
		hold, ok := tt.NextTimer()
		if !ok {
			t.Fatal("scroll did not arm hold timer")
		}
		tt.h.clock = tt.now.Add(hold)
		tt.e.runTimers(tt.h.clock)
		// As a window does, draw while something asks for a frame.
		frames := 0
		for ; tt.FrameRequested() && frames < 100; frames++ {
			tt.h.asked = false
			tt.e.frame(tt.h.clock.Add(-lag))
			tt.h.clock = tt.h.clock.Add(refresh)
		}
		g := tt.e.barGeometry(sc.node(), tt.e.absRect(sc.node()))
		if got := pixelAt(tt.Image(), 140, g.v.X+g.v.W/2, g.v.Y+g.v.H/2); got != white {
			t.Errorf("idle after %d frames: thumb pixel = %v, want %v", frames, got, white)
		}
		if tt.FrameRequested() || tt.Timers() != 0 {
			t.Errorf("after fade: FrameRequested=%v, timers=%d", tt.FrameRequested(), tt.Timers())
		}
	})

	t.Run("hide and unmount cancel timer", func(t *testing.T) {
		mounted := NewSignal(true)
		var sc Element
		tt := NewTester(func() {
			Show(mounted, func() {
				sc = Box().Style(style.Width(100), style.Height(100), style.Overflow(style.Scroll)).
					ScrollbarStyle(ScrollbarStyle{Thumb: thumb}).
					Children(func() {
						Box().Style(style.Width(100), style.Height(400), style.NoShrink(true))
					})
			})
		}, 140, 140)
		tt.MoveTo(Point{130, 130})
		sc.ScrollTo(0, 50)
		tt.Frame()
		if tt.Timers() == 0 {
			t.Fatal("scroll did not arm hold timer")
		}
		sc.Scrollbars(false)
		tt.Frame()
		if tt.Timers() != 0 {
			t.Errorf("Scrollbars(false) left %d timers", tt.Timers())
		}
		sc.Scrollbars(true)
		tt.Frame()
		sc.ScrollTo(0, 100)
		tt.Frame()
		if tt.Timers() == 0 {
			t.Fatal("second scroll did not arm hold timer")
		}
		mounted.Set(false)
		tt.Frame()
		if tt.Timers() != 0 {
			t.Errorf("unmounting scrolled container left %d timers", tt.Timers())
		}
	})

	t.Run("staggered second flash ignores fading deadline", func(t *testing.T) {
		var a, b Element
		tt := NewTester(func() {
			Row().Style(style.Width(240), style.Height(140)).Children(func() {
				a = Box().Style(style.Width(100), style.Height(100), style.Overflow(style.Scroll)).
					ScrollbarStyle(ScrollbarStyle{TrackWidth: 20, ThumbWidth: 8, MinLength: 30, Thumb: thumb}).
					Children(func() { Box().Style(style.Width(100), style.Height(400), style.NoShrink(true)) })
				b = Box().Style(style.Width(100), style.Height(100), style.Overflow(style.Scroll)).
					ScrollbarStyle(ScrollbarStyle{TrackWidth: 20, ThumbWidth: 8, MinLength: 30, Thumb: thumb}).
					Children(func() { Box().Style(style.Width(100), style.Height(400), style.NoShrink(true)) })
			})
		}, 240, 140)
		tt.MoveTo(Point{230, 130})
		a.ScrollTo(0, 50)
		tt.Frame()
		tt.Advance(800 * time.Millisecond)
		if !tt.e.barFading {
			t.Fatal("first container did not enter fade")
		}
		b.ScrollTo(0, 50)
		now := tt.e.clock()
		for _, tm := range tt.e.timers {
			if !tm.at.After(now) {
				t.Errorf("armBarFlash scheduled past/zero timer at %v (now=%v)", tm.at, now)
			}
		}
		tt.Frame()
		tt.Advance(200 * time.Millisecond)
		if got := tt.e.barFlashAlpha(a.node()); got != 0 {
			t.Errorf("first container alpha after fade = %v, want 0", got)
		}
		if got := tt.e.barFlashAlpha(b.node()); got != 1 {
			t.Errorf("second container alpha mid-hold = %v, want 1", got)
		}
		tt.Advance(barFlashHold + barFlashFade)
		if tt.FrameRequested() || tt.Timers() != 0 {
			t.Errorf("after both fades: FrameRequested=%v, timers=%d", tt.FrameRequested(), tt.Timers())
		}
	})

	t.Run("touch switch and hidden axes drop flash", func(t *testing.T) {
		tt, sc := scrollerTester(ScrollbarStyle{TrackWidth: 20, ThumbWidth: 8, MinLength: 40, Thumb: thumb}, nil)
		tt.e.touch = &fingers{e: tt.e}
		tt.MoveTo(Point{130, 130})
		sc.ScrollTo(0, 50)
		tt.Frame()
		if tt.Timers() == 0 {
			t.Fatal("mouse scroll did not arm hold timer")
		}
		tt.e.lastTouch = true
		tt.Advance(barFlashHold + 50*time.Millisecond)
		if tt.e.barFading || tt.FrameRequested() || tt.Timers() != 0 {
			t.Errorf("touch switch left flash active: barFading=%v FrameRequested=%v timers=%d", tt.e.barFading, tt.FrameRequested(), tt.Timers())
		}

		tt, sc = scrollerTester(ScrollbarStyle{TrackWidth: 20, ThumbWidth: 8, MinLength: 40, Thumb: thumb}, nil)
		tt.MoveTo(Point{130, 130})
		sc.ScrollTo(0, 50)
		tt.Frame()
		sc.ScrollbarAxes(false, false)
		tt.Frame()
		if tt.Timers() != 0 {
			t.Errorf("ScrollbarAxes(false, false) left %d timers", tt.Timers())
		}
		sc.ScrollTo(0, 100)
		tt.Frame()
		if tt.Timers() != 0 {
			t.Errorf("scrolling with both axes hidden armed %d timers", tt.Timers())
		}
	})
}
