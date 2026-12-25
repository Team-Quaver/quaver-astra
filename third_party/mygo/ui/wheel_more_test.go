package ui

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// Pre-1.0's tests of the wheel and of scrolls the window takes
// (ui/wheel_test.go at 53e31139c).

// wheelNotch turns a mouse wheel at p by dy DIPs.
func wheelNotch(tt *Tester, p Point, dy float32) bool {
	return tt.e.event(platform.SurfaceEvent{Kind: platform.PointerScroll, X: float64(p.X), Y: float64(p.Y), DY: float64(dy)})
}

// wheelView is a scroll view filling a window 200 square over content
// 1000 tall, tracked by s.
func wheelView(s *ScrollState) *Tester {
	return NewTester(func() {
		ScrollView().TrackScroll(s).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Height(1000), style.NoShrink(true))
		})
	}, 200, 200)
}

// Notches of a wheel glide there and stop at the end; the app setting the
// offset on the way takes over, and a touchpad scrolls at once.
func TestWheelGlides(t *testing.T) {
	s := NewScrollState()
	tt := wheelView(s)
	p := Point{100, 100}
	tt.MoveTo(p)
	wheelNotch(tt, p, 100)
	if s.Y() != 0 {
		t.Errorf("a notch scrolled at once, to %v", s.Y())
	}
	tt.Advance(50 * time.Millisecond)
	if s.Y() <= 0 || s.Y() >= 100 {
		t.Errorf("a notch on its way: at %v", s.Y())
	}
	wheelNotch(tt, p, 100)
	tt.Advance(time.Second)
	if s.Y() != 200 || tt.FrameRequested() {
		t.Errorf("after two notches: at %v, frames asked for %v", s.Y(), tt.FrameRequested())
	}
	for range 10 {
		wheelNotch(tt, p, 100)
	}
	tt.Advance(time.Second)
	if s.Y() != 800 {
		t.Errorf("past the end: at %v", s.Y())
	}
	wheelNotch(tt, p, -100)
	tt.Advance(50 * time.Millisecond)
	s.ScrollTo(0, 10)
	tt.Advance(time.Second)
	if s.Y() != 10 {
		t.Errorf("set to 10 on the way: at %v", s.Y())
	}
	tt.Scroll(p, 0, 30)
	if s.Y() != 40 {
		t.Errorf("a touchpad scrolled to %v", s.Y())
	}
}

// What a touchpad keeps on scrolling with after the fingers left it
// comes to what hears the scroll as momentum.
func TestWheelMomentumReachesInput(t *testing.T) {
	var got ScrollEvent
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).OnScroll(func(ev ScrollEvent) bool {
			got = ev
			return true
		})
	}, 200, 200)
	tt.MoveTo(Point{100, 100})
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 100, Y: 100, DY: -40, Precise: true, Momentum: true})
	if got.DY != -40 || !got.Precise || !got.Momentum {
		t.Errorf("heard %+v; want DY -40, precise, momentum", got)
	}
}

// With less motion, a notch scrolls at once.
func TestWheelReducedMotion(t *testing.T) {
	s := NewScrollState()
	tt := wheelView(s)
	tt.SetReduceMotion(true)
	tt.MoveTo(Point{100, 100})
	wheelNotch(tt, Point{100, 100}, 100)
	tt.Frame()
	if s.Y() != 100 {
		t.Errorf("with less motion, a notch scrolled to %v", s.Y())
	}
}

// The inner container takes the notches it has room for, the outer the
// next.
func TestWheelInnerAtEnd(t *testing.T) {
	outer, inner := NewScrollState(), NewScrollState()
	tt := NewTester(func() {
		ScrollView().TrackScroll(outer).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ScrollView().TrackScroll(inner).Style(style.Height(100), style.NoShrink(true)).Children(func() {
				Box().Style(style.Height(150), style.NoShrink(true))
			})
			Box().Style(style.Height(1000), style.NoShrink(true))
		})
	}, 200, 200)
	p := Point{100, 50}
	tt.MoveTo(p)
	wheelNotch(tt, p, 40)
	wheelNotch(tt, p, 40)
	tt.Advance(time.Second)
	if inner.Y() != 50 || outer.Y() != 0 {
		t.Errorf("two notches: inner at %v, outer at %v", inner.Y(), outer.Y())
	}
	wheelNotch(tt, p, 40)
	tt.Advance(time.Second)
	if inner.Y() != 50 || outer.Y() != 40 {
		t.Errorf("three notches: inner at %v, outer at %v", inner.Y(), outer.Y())
	}
}

// The app scrolling a List takes over from the notches of a wheel on
// their way, and a notch after glides as usual.
func TestWheelListScrollTakesOver(t *testing.T) {
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(200), self, func(int, ListRow) {
			Box().Style(style.Height(20), style.NoShrink(true))
		}).RowHeight(20)
		l.Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 200, 200)
	offset := func() float32 { off, _, _ := l.v.bar(); return float32(off) }
	p := Point{100, 100}
	tt.MoveTo(p)
	wheelNotch(tt, p, 300)
	tt.Advance(30 * time.Millisecond)
	if offset() <= 0 {
		t.Fatalf("a notch on its way: at %v", offset())
	}
	l.ScrollTo(0, style.Start)
	tt.Advance(time.Second)
	if offset() != 0 {
		t.Errorf("ScrollTo(0) on the way: at %v", offset())
	}
	wheelNotch(tt, p, 100)
	tt.Advance(time.Second)
	if math.Abs(float64(offset()-100)) > 0.01 {
		t.Errorf("a notch after ScrollTo: at %v", offset())
	}
	wheelNotch(tt, p, -100)
	tt.Advance(30 * time.Millisecond)
	l.ScrollToEnd()
	tt.Advance(time.Second)
	_, total, view := l.v.bar()
	if end := float32(total - view); math.Abs(float64(offset()-end)) > 0.01 {
		t.Errorf("ScrollToEnd on the way up: at %v, want %v", offset(), end)
	}
}

// An element brought into view takes over from the notches on their
// way.
func TestWheelRevealTakesOver(t *testing.T) {
	var sv, first Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			for i := range 50 {
				b := Box().Style(style.Height(40), style.NoShrink(true))
				if i == 0 {
					first = b
				}
			}
		})
	}, 200, 200)
	p := Point{100, 100}
	tt.MoveTo(p)
	wheelNotch(tt, p, 400)
	tt.Advance(30 * time.Millisecond)
	if y, _ := scrollOf(tt, sv); y <= 0 {
		t.Fatalf("a notch on its way: at %v", y)
	}
	first.ScrollIntoView(ScrollIntoViewOptions{})
	tt.Advance(time.Second)
	if y, _ := scrollOf(tt, sv); y != 0 {
		t.Errorf("the first box brought into view on the way: at %v", y)
	}
}

// A wheel gliding to the end of the content, turned the other way while
// the notches are still on their way: the travel left does not absorb
// the turn, or the wheel seems not to respond until the old notches run
// out.
func TestWheelReverseAtEnd(t *testing.T) {
	s := NewScrollState()
	tt := wheelView(s)
	p := Point{100, 100}
	tt.MoveTo(p)
	for range 10 {
		wheelNotch(tt, p, 100)
	}
	tt.Advance(wheelDuration / 10)
	if s.Y() <= 0 || s.Y() >= 800 {
		t.Fatalf("setup: gliding at %v, want between 0 and 800", s.Y())
	}
	for range 10 {
		wheelNotch(tt, p, 100)
	}
	// Frame by frame until the end, rather than a time that may land it
	// a hair short: what matters is reaching it.
	for i := 0; s.Y() < 800 && i < 100; i++ {
		tt.Advance(16 * time.Millisecond)
	}
	if s.Y() != 800 {
		t.Fatalf("setup: at the end %v, want 800", s.Y())
	}
	wheelNotch(tt, p, -100)
	tt.Advance(50 * time.Millisecond)
	if s.Y() >= 800 {
		t.Fatalf("the wheel did not turn back at the end: still at %v, want < 800", s.Y())
	}
}

// A scroll is taken only where something moved, or a handler took it:
// a swipe between pages, or a page in a browser, goes on otherwise.
func TestPointerScrollConsumed(t *testing.T) {
	scroll := func(tt *Tester, dy float64, precise bool) bool {
		return tt.e.event(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 100, Y: 100, DY: dy, Precise: precise})
	}
	t.Run("non-scrollable", func(t *testing.T) {
		tt := NewTester(func() { Box().Style(style.Width(style.Fill), style.Height(style.Fill)) }, 200, 200)
		if scroll(tt, 40, true) {
			t.Error("precise scroll over non-scrollable box reported taken")
		}
		if scroll(tt, 40, false) {
			t.Error("wheel scroll over non-scrollable box reported taken")
		}
	})
	t.Run("scrollable and boundaries", func(t *testing.T) {
		tt := NewTester(func() {
			ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				Box().Style(style.Height(500), style.NoShrink(true))
			})
		}, 200, 200)
		if scroll(tt, -40, true) {
			t.Error("precise scroll up at top reported taken")
		}
		if scroll(tt, -40, false) {
			t.Error("wheel scroll up at top reported taken")
		}
		if !scroll(tt, 100, true) {
			t.Error("precise scroll down with room reported not taken")
		}
		if !scroll(tt, 200, false) {
			t.Error("wheel glide with room reported not taken")
		}
	})
	t.Run("snap container", func(t *testing.T) {
		tt := NewTester(func() {
			ScrollView().ScrollSnap(style.SnapMandatory).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				Box().Style(style.Height(200), style.NoShrink(true), style.SnapAlign(style.Start))
				Box().Style(style.Height(200), style.NoShrink(true), style.SnapAlign(style.Start))
			})
		}, 200, 200)
		if scroll(tt, -40, false) {
			t.Error("snap notch up at first item reported taken")
		}
		if !scroll(tt, 40, false) {
			t.Error("snap notch down to next item reported not taken")
		}
		tt.Advance(time.Second)
		if scroll(tt, 40, false) {
			t.Error("snap notch down at last item reported taken")
		}
	})
	t.Run("handler", func(t *testing.T) {
		take := true
		tt := NewTester(func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill)).OnScroll(func(ScrollEvent) bool { return take })
		}, 200, 200)
		if !scroll(tt, 40, true) {
			t.Error("OnScroll returning true reported not taken")
		}
		take = false
		if scroll(tt, 40, true) {
			t.Error("OnScroll returning false over non-scrollable box reported taken")
		}
	})
}

// What a scroll that may be a touchpad's swipe between pages reports:
// whether the content took it sideways, so that a swipe over a list that
// scrolls down still goes back, and one over what scrolls sideways stays
// a scroll.
func TestPointerScrollSwipe(t *testing.T) {
	swipe := func(tt *Tester, dx, dy float64) bool {
		return tt.e.event(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 50, Y: 50, DX: dx, DY: dy, Precise: true, Swipe: true})
	}
	t.Run("down", func(t *testing.T) {
		s := NewScrollState()
		tt := NewTester(func() {
			ScrollView().TrackScroll(s).Style(style.Width(100), style.Height(100)).Children(func() {
				Box().Style(style.Height(500), style.NoShrink(true))
			})
		}, 200, 200)
		if swipe(tt, -40, 10) {
			t.Error("a swipe that scrolled a list down reported taken sideways")
		}
		tt.Frame()
		if s.Y() != 10 {
			t.Errorf("the list scrolled to %v, want 10", s.Y())
		}
		if !tt.e.event(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 50, Y: 50, DX: -40, DY: 10, Precise: true}) {
			t.Error("a scroll that moved the list reported not taken")
		}
	})
	t.Run("sideways", func(t *testing.T) {
		tt := NewTester(func() {
			Row().Style(style.Width(100), style.Height(100), style.Overflow(style.ScrollX)).Children(func() {
				Box().Style(style.Width(500), style.Height(20), style.NoShrink(true))
			})
		}, 200, 200)
		if swipe(tt, -40, 0) {
			t.Error("a swipe toward the start of a row at its start reported taken")
		}
		if !swipe(tt, 40, 0) {
			t.Error("a swipe that scrolled a row reported not taken")
		}
	})
	t.Run("handler", func(t *testing.T) {
		tt := NewTester(func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill)).OnScroll(func(ScrollEvent) bool { return true })
		}, 200, 200)
		if !swipe(tt, -40, 0) {
			t.Error("a swipe a handler took reported not taken")
		}
	})
}

// A pointer resting over a scroll container's content, which takes no
// hover, shows its bars and asks for no frame once they show.
func TestPointerRestingOverScrollAsksNoFrames(t *testing.T) {
	var sv Element
	tt := NewTester(tallScroller(&sv, 1000), 200, 200)
	tt.MoveTo(Point{100, 100})
	tt.Advance(time.Second)
	if !tt.e.barsShown(sv.id, tt.e.ext[sv.id]) {
		t.Fatal("the pointer over it shows no bars")
	}
	if tt.FrameRequested() {
		t.Error("the pointer resting over it asks for frames")
	}
}

// Pressing a scrollbar's thumb or track takes over from an active wheel glide
// on both ScrollView and virtual List instead of letting the wheel keep moving
// the scroll offset while the thumb is held.
func TestScrollbarPressStopsWheelGlide(t *testing.T) {
	t.Run("scrollview thumb", func(t *testing.T) {
		s := NewScrollState()
		var sv Element
		tt := NewTester(func() {
			sv = ScrollView().TrackScroll(s).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				Box().Style(style.Height(1000), style.NoShrink(true))
			})
		}, 200, 200)
		p := Point{100, 100}
		tt.MoveTo(p)
		wheelNotch(tt, p, 200)
		tt.Advance(32 * time.Millisecond)
		if s.Y() <= 0 || s.Y() >= 200 {
			t.Fatalf("mid-glide offset = %v, want between 0 and 200", s.Y())
		}
		g := tt.e.barGeometry(sv.id, tt.e.absRect(sv.id))
		thumb := Point{g.v.X + g.v.W/2, g.v.Y + g.v.H/2}
		tt.MoveTo(thumb)
		tt.Press(thumb, 0)
		held := s.Y()
		tt.Advance(500 * time.Millisecond)
		if math.Abs(float64(s.Y()-held)) > 0.01 {
			t.Fatalf("holding thumb let wheel glide move offset from %v to %v", held, s.Y())
		}
		tt.Release(thumb)
	})
	t.Run("scrollview track", func(t *testing.T) {
		s := NewScrollState()
		var sv Element
		tt := NewTester(func() {
			sv = ScrollView().TrackScroll(s).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				Box().Style(style.Height(1000), style.NoShrink(true))
			})
		}, 200, 200)
		p := Point{100, 100}
		tt.MoveTo(p)
		wheelNotch(tt, p, 200)
		tt.Advance(32 * time.Millisecond)
		g := tt.e.barGeometry(sv.id, tt.e.absRect(sv.id))
		track := Point{g.vTrack.X + g.vTrack.W/2, g.vTrack.Y + g.vTrack.H - 10}
		tt.MoveTo(track)
		tt.Press(track, 0)
		tt.Release(track)
		paged := s.Y()
		tt.Advance(500 * time.Millisecond)
		if math.Abs(float64(s.Y()-paged)) > 0.01 {
			t.Fatalf("paging on track let wheel glide move offset from %v to %v", paged, s.Y())
		}
	})
	t.Run("virtual list thumb", func(t *testing.T) {
		items := make([]int, 100)
		for i := range items {
			items[i] = i
		}
		s := NewScrollState()
		var list Element
		tt := NewTester(func() {
			list = List(func() []int { return items }, func(i int) int { return i }, func(i int, _ ListRow) {
				Box().Style(style.Height(30))
			}).TrackScroll(s).Style(style.Width(style.Fill), style.Height(style.Fill))
		}, 200, 200)
		p := Point{100, 100}
		tt.MoveTo(p)
		wheelNotch(tt, p, 200)
		tt.Advance(32 * time.Millisecond)
		if s.Y() <= 0 || s.Y() >= 200 {
			t.Fatalf("mid-glide list offset = %v, want between 0 and 200", s.Y())
		}
		g := tt.e.barGeometry(list.id, tt.e.absRect(list.id))
		thumb := Point{g.v.X + g.v.W/2, g.v.Y + g.v.H/2}
		tt.MoveTo(thumb)
		tt.Press(thumb, 0)
		held := s.Y()
		tt.Advance(500 * time.Millisecond)
		if math.Abs(float64(s.Y()-held)) > 0.01 {
			t.Fatalf("holding virtual list thumb let wheel glide move offset from %v to %v", held, s.Y())
		}
		tt.Release(thumb)
	})
}

// Turned back at the end before the first notch's frame, the wheel's
// notches the other way take the glide back there: they are not left to
// an ancestor because the content has not moved yet (#3619).
func TestWheelReversedAtEnd(t *testing.T) {
	s := NewScrollState()
	tt := wheelView(s)
	tt.SetReduceMotion(false)
	p := Point{100, 100}
	tt.Scroll(p, 0, 800)
	if s.Y() != 800 {
		t.Fatalf("scrolled to %v, want 800", s.Y())
	}
	wheelNotch(tt, p, -99)
	if !wheelNotch(tt, p, 99) {
		t.Error("the notch back down was not taken")
	}
	for range 5 {
		wheelNotch(tt, p, 99)
	}
	tt.Advance(time.Second)
	if s.Y() != s.MaxY() {
		t.Errorf("rests at %v, want %v", s.Y(), s.MaxY())
	}

	// Same after a slow frame where wheelDuration elapsed before the first
	// glide frame ran: reversing still cancels the glide instead of jumping
	// to its target.
	wheelNotch(tt, p, -99)
	tt.h.clock = tt.h.clock.Add(wheelDuration + time.Millisecond)
	if !wheelNotch(tt, p, 30) {
		t.Error("delayed reversal notch was not taken")
	}
	tt.Frame()
	if s.Y() != s.MaxY() {
		t.Errorf("first frame after delayed reversal at %v, want %v", s.Y(), s.MaxY())
	}
	tt.Advance(time.Second)
	if s.Y() != s.MaxY() {
		t.Errorf("after delayed reversal rests at %v, want %v", s.Y(), s.MaxY())
	}

	// Nested scroll views: the first opposing notch cancels the inner
	// glide, and the next notch past the end still passes on to the outer.
	outer, inner := NewScrollState(), NewScrollState()
	nt := NewTester(func() {
		ScrollView().TrackScroll(outer).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ScrollView().TrackScroll(inner).Style(style.Height(100), style.NoShrink(true)).Children(func() {
				Box().Style(style.Height(150), style.NoShrink(true))
			})
			Box().Style(style.Height(1000), style.NoShrink(true))
		})
	}, 200, 200)
	nt.SetReduceMotion(false)
	np := Point{100, 50}
	nt.MoveTo(np)
	nt.Scroll(np, 0, 50)
	if inner.Y() != 50 || outer.Y() != 0 {
		t.Fatalf("nested start: inner=%v outer=%v", inner.Y(), outer.Y())
	}
	wheelNotch(nt, np, -40)
	wheelNotch(nt, np, 40)
	wheelNotch(nt, np, 40)
	nt.Advance(time.Second)
	if inner.Y() != 50 || outer.Y() != 40 {
		t.Errorf("nested reversal: inner=%v outer=%v, want 50 and 40", inner.Y(), outer.Y())
	}
}

// Notches going past an end of the content slow down into it, as
// browsers scroll them, rather than stopping dead there at full speed:
// the ease ends at the end (#4050).
func TestWheelGlidesIntoTheEnd(t *testing.T) {
	s := NewScrollState()
	tt := wheelView(s)
	p := Point{100, 100}
	tt.MoveTo(p)
	s.ScrollTo(0, 600)
	tt.Frame()
	for range 3 {
		wheelNotch(tt, p, 100)
	}
	tt.Advance(wheelDuration * 2 / 3)
	if y := s.Y(); y <= 600 || y >= 800 {
		t.Errorf("two thirds through the ease into the end: at %v, want still on the way to 800", y)
	}
	tt.Advance(wheelDuration)
	if s.Y() != 800 || tt.FrameRequested() {
		t.Errorf("after the ease: at %v, frames asked for %v; want 800 and none", s.Y(), tt.FrameRequested())
	}
	s.ScrollTo(0, 200)
	tt.Frame()
	for range 3 {
		wheelNotch(tt, p, -100)
	}
	tt.Advance(wheelDuration * 2 / 3)
	if y := s.Y(); y <= 0 || y >= 200 {
		t.Errorf("two thirds through the ease into the top: at %v, want still on the way to 0", y)
	}
	tt.Advance(wheelDuration)
	if s.Y() != 0 {
		t.Errorf("after the ease up: at %v, want 0", s.Y())
	}
}
