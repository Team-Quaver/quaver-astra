package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// A horizontal scroll bar of a container taller than the clip that holds
// it sits at the bottom of what shows of it, not at the bottom of its own
// box, which the clip cuts off; its track still maps the whole box.
func TestHorizontalScrollbarPinsToVisibleBottom(t *testing.T) {
	var outer, inner Element
	tt := NewTester(func() {
		outer = Box().Label("viewport").Style(style.Width(200), style.Height(120), style.Overflow(style.Scroll)).Children(func() {
			inner = Box().Label("wide").Style(style.Width(200), style.Height(400), style.NoShrink(true), style.Overflow(style.ScrollX)).
				ScrollbarStyle(ScrollbarStyle{TrackWidth: 12, ThumbWidth: 6, Track: barRed, Thumb: barRed}).Children(func() {
				Box().Style(style.Width(600), style.Height(400), style.NoShrink(true))
			})
			Box().Style(style.Width(200), style.Height(300), style.NoShrink(true))
		})
	}, 240, 160)
	id := inner.node()
	tt.MoveTo(Point{100, 50})
	g := tt.e.barGeometry(id, tt.e.absRect(id))
	if !g.horizontal || g.hTrack.W != 200 {
		t.Fatalf("horizontal track = %+v, want the full 200 DIP box", g.hTrack)
	}
	// The box runs to y=400, clipped at the outer viewport's bottom y=120:
	// the bar's 12 DIP track ends there.
	if g.hTrack.Y != 108 || g.hTrack.H != 12 {
		t.Fatalf("horizontal track at y=%v h=%v, want y=108 h=12 at the visible bottom", g.hTrack.Y, g.hTrack.H)
	}
	if !overBar(tt, id, Point{150, 114}) {
		t.Fatal("the pinned horizontal bar does not take presses at the visible bottom")
	}
	img := tt.Image()
	if got := img.RGBAAt(int(150*float32(img.Bounds().Dx())/240), int(114*float32(img.Bounds().Dy())/160)); got != asRGBA(barRed) {
		t.Errorf("track pixel at the visible bottom = %v, want %v", got, asRGBA(barRed))
	}

	// The drag still maps the full track: halfway along x scrolls halfway.
	tt.Press(Point{g.h.X + g.h.W/2, g.h.Y + g.h.H/2}, 0)
	if tt.e.barDrag.id != id {
		t.Fatal("pressing the pinned thumb did not start a drag")
	}
	tt.MoveTo(Point{g.h.X + g.h.W/2 + (g.hTrack.W-4-g.h.W)/2, g.h.Y + g.h.H/2})
	xe := tt.e.ext[id]
	if xe.scroll.scrollX <= 0 || xe.scroll.scrollX >= xe.scroll.contentW-xe.scroll.contentW/2 {
		t.Errorf("dragging the pinned thumb halfway scrolled x to %v", xe.scroll.scrollX)
	}
	tt.Release(Point{g.h.X + g.h.W/2 + (g.hTrack.W-4-g.h.W)/2, g.h.Y + g.h.H/2})

	// Scrolled partway off the top, the bar follows the clip's bottom.
	tt.MoveTo(Point{100, 50})
	outer.ScrollTo(0, 300)
	tt.Frame()
	g = tt.e.barGeometry(id, tt.e.absRect(id))
	if g.hTrack.Y != 88 {
		t.Fatalf("partly visible horizontal track at y=%v, want 88", g.hTrack.Y)
	}
	// Scrolled wholly out of view, it has no bar and takes no presses.
	outer.ScrollTo(0, 500)
	tt.Frame()
	tt.MoveTo(Point{100, 50})
	g = tt.e.barGeometry(id, tt.e.absRect(id))
	if g.horizontal || g.vertical {
		t.Fatalf("the bar of a container out of view still shows: %+v", g)
	}
	if overBar(tt, id, Point{150, 114}) {
		t.Fatal("the bar of a container out of view takes presses")
	}
}

// Scrolling or resizing the outer clip repaints the pinned horizontal bar
// at the new visible bottom instead of replaying or translating the last
// paint, and keeps it pinned during an animated scroll.
func TestHorizontalScrollbarPinnedRepaintsOnOuterScrollAndResize(t *testing.T) {
	outerH := NewSignal(float32(200))
	var outer, inner Element
	tt := NewTester(func() {
		outer = Box().Label("viewport").Style(style.Width(200), style.Overflow(style.Scroll), style.Dynamic(func() style.Attr {
			return style.Height(style.Px(outerH.Get()))
		})).Children(func() {
			Column().Style(style.Width(200), style.Height(400), style.NoShrink(true)).Children(func() {
				inner = Box().Label("wide").Style(style.Width(200), style.Height(400), style.NoShrink(true), style.Overflow(style.ScrollX)).
					KeepScrollbars(true).
					ScrollbarStyle(ScrollbarStyle{TrackWidth: 12, ThumbWidth: 6, Track: barRed, Thumb: barRed}).Children(func() {
					Box().Style(style.Width(600), style.Height(400), style.NoShrink(true), style.Background(style.RGB(255, 255, 255)))
				})
			})
			Box().Style(style.Width(200), style.Height(300), style.NoShrink(true))
		})
	}, 240, 240)
	tt.Frame()
	// Shrinking the outer clip repaints the bar at the new visible bottom
	// even though inner did not move.
	outerH.Set(120)
	tt.Frame()
	img := tt.Image()
	if got := img.RGBAAt(150, 114); got != asRGBA(barRed) {
		t.Fatalf("after shrinking outer to 120: pixel at (150,114) = %v, want %v", got, asRGBA(barRed))
	}
	// Scrolling outer by whole pixels must keep the painted bar at y=114,
	// not copyMoved-translate it up to y=64.
	outer.ScrollTo(0, 50)
	tt.Frame()
	img = tt.Image()
	if got := img.RGBAAt(150, 114); got != asRGBA(barRed) {
		t.Fatalf("after outer scroll(50): pixel at (150,114) = %v, want %v", got, asRGBA(barRed))
	}
	if got := img.RGBAAt(150, 64); got == asRGBA(barRed) {
		t.Fatalf("after outer scroll(50): stale translated bar painted at (150,64) = %v", got)
	}
	// Animated scroll on outer sets flagMoving without a pose matrix: the
	// bar must stay pinned mid-scroll.
	outer.ScrollTo(0, 150, Animation{Duration: 200 * time.Millisecond, Ease: Linear})
	tt.Advance(50 * time.Millisecond)
	g := tt.e.barGeometry(inner.node(), tt.e.absRect(inner.node()))
	if g.hTrack.Y != 108 {
		t.Fatalf("during animated outer scroll: hTrack.Y = %v, want 108", g.hTrack.Y)
	}
	img = tt.Image()
	if got := img.RGBAAt(150, 114); got != asRGBA(barRed) {
		t.Fatalf("during animated outer scroll: pixel at (150,114) = %v, want %v", got, asRGBA(barRed))
	}
}

// When only a thin strip of the container shows at the top or bottom of
// the clip, its horizontal bar never bleeds past its own box.
func TestHorizontalScrollbarEdgesStayInsideContainerBox(t *testing.T) {
	var outer, inner Element
	tt := NewTester(func() {
		outer = Box().Label("viewport").Style(style.Width(200), style.Height(120), style.Overflow(style.Scroll), style.Background(style.RGB(20, 40, 200))).Children(func() {
			Box().Style(style.Width(200), style.Height(116), style.NoShrink(true))
			inner = Box().Label("wide").Style(style.Width(200), style.Height(400), style.NoShrink(true), style.Overflow(style.ScrollX)).
				KeepScrollbars(true).
				ScrollbarStyle(ScrollbarStyle{TrackWidth: 12, ThumbWidth: 6, Track: barRed, Thumb: barRed}).Children(func() {
				Box().Style(style.Width(600), style.Height(400), style.NoShrink(true), style.Background(style.RGB(255, 255, 255)))
			})
			Box().Style(style.Width(200), style.Height(300), style.NoShrink(true))
		})
	}, 240, 160)
	id := inner.node()
	// Entering from the bottom: inner spans y=116..516, clipped to 116..120.
	// The bar clamps to inner's top y=116 and does not paint above it.
	g := tt.e.barGeometry(id, tt.e.absRect(id))
	if g.hTrack.Y != 116 {
		t.Fatalf("entering from bottom: hTrack.Y = %v, want 116", g.hTrack.Y)
	}
	img := tt.Image()
	if got := img.RGBAAt(150, 112); got == asRGBA(barRed) {
		t.Fatalf("entering from bottom: bar bled above inner at (150,112) = %v", got)
	}
	// Leaving at the top: inner spans y=-396..4 (bottom is visible, not clipped).
	// The bar ends at y=4 (hTrack.Y=-8) and does not bleed below inner onto y=8.
	outer.ScrollTo(0, 116+396)
	tt.Frame()
	g = tt.e.barGeometry(id, tt.e.absRect(id))
	if g.hTrack.Y != -8 {
		t.Fatalf("leaving at top: hTrack.Y = %v, want -8", g.hTrack.Y)
	}
	img = tt.Image()
	if got := img.RGBAAt(150, 8); got == asRGBA(barRed) {
		t.Fatalf("leaving at top: bar bled below inner at (150,8) = %v", got)
	}
}

// A scroll container painted into an offscreen layer (Cache) inside an
// offset clip keeps its scroll bars, and a posed container translated from
// off-screen into view keeps its scroll bars too.
func TestScrollbarClipWithCachedLayerAndPose(t *testing.T) {
	t.Run("cached layer in offset clip", func(t *testing.T) {
		tt := NewTester(func() {
			Box().Style(style.Position(style.Absolute), style.Left(140), style.Top(120), style.Width(120), style.Height(120), style.Overflow(style.Clip)).Children(func() {
				Box().Style(style.Width(100), style.Height(100), style.Overflow(style.ScrollBoth)).
					KeepScrollbars(true).Cache().
					ScrollbarStyle(ScrollbarStyle{TrackWidth: 12, ThumbWidth: 6, Track: barRed, Thumb: barRed}).Children(func() {
					Box().Style(style.Width(400), style.Height(400), style.NoShrink(true), style.Background(style.RGB(255, 255, 255)))
				})
			})
		}, 300, 280)
		img := tt.Image()
		if got := img.RGBAAt(234, 170); got != asRGBA(barRed) {
			t.Errorf("cached vertical bar at (234,170) = %v, want %v", got, asRGBA(barRed))
		}
		if got := img.RGBAAt(190, 214); got != asRGBA(barRed) {
			t.Errorf("cached horizontal bar at (190,214) = %v, want %v", got, asRGBA(barRed))
		}
	})
	t.Run("posed from offscreen into view", func(t *testing.T) {
		var sc Element
		tt := NewTester(func() {
			sc = Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(200), style.Width(100), style.Height(100),
				style.Overflow(style.ScrollBoth), style.Translate(0, -180)).
				KeepScrollbars(true).
				ScrollbarStyle(ScrollbarStyle{TrackWidth: 12, ThumbWidth: 6, Track: barRed, Thumb: barRed}).Children(func() {
				Box().Style(style.Width(400), style.Height(400), style.NoShrink(true), style.Background(style.RGB(255, 255, 255)))
			})
		}, 200, 160)
		img := tt.Image()
		if got := img.RGBAAt(50, 114); got != asRGBA(barRed) {
			t.Errorf("posed horizontal bar at (50,114) = %v, want %v", got, asRGBA(barRed))
		}
		if got := img.RGBAAt(94, 70); got != asRGBA(barRed) {
			t.Errorf("posed vertical bar at (94,70) = %v, want %v", got, asRGBA(barRed))
		}
		tt.Press(Point{10, 114}, 0)
		tt.MoveTo(Point{50, 114})
		tt.Release(Point{50, 114})
		if tt.e.ext[sc.node()].scroll.scrollX <= 0 {
			t.Error("dragging the posed horizontal bar did not scroll")
		}
	})
}
