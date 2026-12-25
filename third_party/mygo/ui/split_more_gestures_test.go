package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// Pre-1.0's tests of Split's limits, second pane and gap
// (ui/split_limits_test.go, split_second_test.go and split_test.go at
// 53e31139c).

type splitMaker func(size *Signal[float32], first, second func()) *SplitElement

// splitTester shows a split filling a window w×h, made by mk, whose panes
// are boxes filling them labeled first and second, set up by setup.
func splitLimitsTester(w, h float32, mk splitMaker, size *Signal[float32], setup func(*SplitElement)) *Tester {
	return NewTester(func() {
		sp := mk(size,
			func() { Box().Label("first").Style(style.Width(style.Fill), style.Height(style.Fill)) },
			func() { Box().Label("second").Style(style.Width(style.Fill), style.Height(style.Fill)) })
		sp.Style(style.Width(style.Fill), style.Height(style.Fill))
		if setup != nil {
			setup(sp)
		}
	}, w, h)
}

// panes returns the boxes the layout gave the panes, which the window
// does not cut.
func panes(tt *Tester) (first, second Rect) {
	return tt.e.absRect(tt.find("first")), tt.e.absRect(tt.find("second"))
}

// divider returns what the divider tells assistive technology: where it
// is, from where to where it goes.
func divider(t *testing.T, tt *Tester) (now, lo, hi float64) {
	t.Helper()
	n := accessNode(t, tt.accessTree(), RoleSplitter, "Divider")
	return n.Now, n.Min, n.Max
}

// splitDrag presses at (x, y), moves the pointer to (to, y) and lets go.
func splitDrag(tt *Tester, from, to Point) {
	tt.Press(from, 0)
	tt.MoveTo(to)
	tt.Release(to)
}

// The divider stops at either pane's limits, and keeps how far the
// pointer went past them: coming back moves it only once the pointer is
// over it again, as at the 40 DIPs every pane keeps (#1474).
func TestSplitLimitsDrag(t *testing.T) {
	size := NewSignal[float32](300)
	tt := splitLimitsTester(800, 200, Split, size, func(sp *SplitElement) {
		sp.Limits(SplitLimits{FirstMin: 200, FirstMax: 400, SecondMin: 250})
	})
	x, y := float32(300.5), float32(100)
	tt.Press(Point{x, y}, 0)
	tt.MoveTo(Point{x + 300, y})
	if size.Peek() != 400 {
		t.Fatalf("dragged past first's maximum, it is %v wide, want 400", size.Peek())
	}
	if _, b := panes(tt); b.X != 401 || b.W != 399 {
		t.Errorf("first at its maximum, second is at %v, %v wide, want at 401, 399 wide", b.X, b.W)
	}
	tt.MoveTo(Point{x + 150, y})
	if size.Peek() != 400 {
		t.Errorf("150 DIPs back, still 50 past the divider, first is %v wide", size.Peek())
	}
	tt.MoveTo(Point{x + 50, y})
	if size.Peek() != 350 {
		t.Errorf("100 more back, 50 over the divider, first is %v wide, want 350", size.Peek())
	}
	tt.MoveTo(Point{x - 200, y})
	if size.Peek() != 200 {
		t.Errorf("dragged past first's minimum, it is %v wide, want 200", size.Peek())
	}
	tt.MoveTo(Point{x - 150, y})
	if size.Peek() != 200 {
		t.Errorf("50 DIPs back, still 50 past the divider, first is %v wide", size.Peek())
	}
	tt.MoveTo(Point{x - 50, y})
	if size.Peek() != 250 {
		t.Errorf("100 more back, 50 over the divider, first is %v wide, want 250", size.Peek())
	}
	tt.Release(Point{x - 50, y})

	// Second's minimum stops it before first's maximum: 599 DIPs of room
	// leave first 349.
	tt.Resize(600, 200)
	x = 250.5
	tt.Press(Point{x, y}, 0)
	tt.MoveTo(Point{x + 200, y})
	if size.Peek() != 349 {
		t.Errorf("dragged past second's minimum, first is %v wide, want 349", size.Peek())
	}
	if _, b := panes(tt); b.W != 250 {
		t.Errorf("at its minimum, second is %v wide, want 250", b.W)
	}
	tt.MoveTo(Point{x + 120, y})
	if size.Peek() != 349 {
		t.Errorf("80 DIPs back, still 21 past the divider, first is %v wide", size.Peek())
	}
	tt.MoveTo(Point{x + 80, y})
	if size.Peek() != 330 {
		t.Errorf("40 more back, 19 over the divider, first is %v wide, want 330", size.Peek())
	}
	tt.Release(Point{x + 80, y})
}

// First takes the room second can't, at its maximum, as the use case of
// #2041: a side panel between 280 and 480 DIPs after a chat no narrower
// than 360.
func TestSplitLimitsSecondMax(t *testing.T) {
	size := NewSignal[float32](500)
	tt := splitLimitsTester(1201, 200, Split, size, func(sp *SplitElement) {
		sp.Limits(SplitLimits{FirstMin: 360, SecondMin: 280, SecondMax: 480})
	})
	a, b := panes(tt)
	if a.W != 720 || b.X != 721 || b.W != 480 {
		t.Fatalf("second at its maximum: panes %v and %v, want first 720 wide, second at 721, 480 wide", a, b)
	}
	// The divider moves from where it shows, and waits at second's
	// maximum until the pointer comes back over it.
	x, y := float32(720.5), float32(100)
	tt.Press(Point{x, y}, 0)
	tt.MoveTo(Point{x - 100, y})
	if size.Peek() != 720 {
		t.Errorf("dragged past second's maximum, first is %v wide, want 720", size.Peek())
	}
	tt.MoveTo(Point{x + 30, y})
	if size.Peek() != 750 {
		t.Errorf("back over the divider and 30 on, first is %v wide, want 750", size.Peek())
	}
	tt.Release(Point{x + 30, y})
	if _, b := panes(tt); b.W != 450 {
		t.Errorf("second is %v wide, want 450", b.W)
	}
	for range 4 {
		tt.Key(0, KeyLeft)
	}
	if size.Peek() != 720 {
		t.Errorf("Left four times from 750, first is %v wide, want 720", size.Peek())
	}
}

// The arrows move the divider as far as the limits, side by side and one
// above the other.
func TestSplitLimitsKeys(t *testing.T) {
	for _, vertical := range []bool{false, true} {
		size := NewSignal[float32](205)
		mk := Split
		if vertical {
			mk = SplitVertical
		}
		tt := splitLimitsTester(600, 600, mk, size, func(sp *SplitElement) { sp.Limits(SplitLimits{FirstMin: 200, FirstMax: 300}) })
		back, forth := KeyLeft, KeyRight
		if vertical {
			back, forth = KeyUp, KeyDown
			tt.ClickAt(Point{300, 205.5})
		} else {
			tt.ClickAt(Point{205.5, 300})
		}
		tt.Key(0, back)
		if size.Peek() != 200 {
			t.Errorf("vertical %v: back 10 DIPs from 205, first is %v, want its minimum, 200", vertical, size.Peek())
		}
		tt.Key(0, back)
		if size.Peek() != 200 {
			t.Errorf("vertical %v: back past its minimum, first is %v", vertical, size.Peek())
		}
		for range 12 {
			tt.Key(0, forth)
		}
		if size.Peek() != 300 {
			t.Errorf("vertical %v: forth past its maximum, first is %v, want 300", vertical, size.Peek())
		}
		_, b := panes(tt)
		if !vertical && b.X != 301 || vertical && b.Y != 301 {
			t.Errorf("vertical %v: second starts at %v", vertical, b)
		}
	}
}

// TestSplitLimitsDrag one pane above the other.
func TestSplitLimitsVerticalDrag(t *testing.T) {
	size := NewSignal[float32](150)
	tt := splitLimitsTester(300, 501, SplitVertical, size, func(sp *SplitElement) {
		sp.Limits(SplitLimits{FirstMin: 100, SecondMin: 200, SecondMax: 300})
	})
	// 500 DIPs of room, second at most 300: first is at least 200.
	if _, b := panes(tt); b.Y != 201 || b.H != 300 {
		t.Fatalf("second is at %v, %v high, want at 201, 300 high", b.Y, b.H)
	}
	x, y := float32(100), float32(200.5)
	tt.Press(Point{x, y}, 0)
	tt.MoveTo(Point{x, y + 200})
	if size.Peek() != 300 {
		t.Errorf("dragged down past second's minimum, first is %v high, want 300", size.Peek())
	}
	tt.MoveTo(Point{x, y + 150})
	if size.Peek() != 300 {
		t.Errorf("back to 50 DIPs past the divider, first is %v high", size.Peek())
	}
	tt.MoveTo(Point{x, y + 50})
	if size.Peek() != 250 {
		t.Errorf("back over the divider and 50 on, first is %v high, want 250", size.Peek())
	}
	tt.MoveTo(Point{x, y - 100})
	if size.Peek() != 200 {
		t.Errorf("dragged up past second's maximum, first is %v high, want 200", size.Peek())
	}
	tt.Release(Point{x, y - 100})
}

// Both panes keep within their limits as the window changes, and the size
// as it was; assistive technology hears the size that shows and the range
// the limits leave.
func TestSplitLimitsResize(t *testing.T) {
	size := NewSignal[float32](300)
	tt := splitLimitsTester(1001, 200, Split, size, func(sp *SplitElement) {
		sp.Limits(SplitLimits{FirstMin: 200, SecondMin: 250, SecondMax: 400})
	})
	for _, c := range []struct{ w, x, sw float32 }{{1001, 601, 400}, {601, 301, 300}, {501, 251, 250}} {
		tt.Resize(c.w, 200)
		if _, b := panes(tt); b.X != c.x || b.W != c.sw {
			t.Errorf("%v DIPs of room: second at %v, %v wide, want at %v, %v wide", c.w-1, b.X, b.W, c.x, c.sw)
		}
	}
	if now, lo, hi := divider(t, tt); now != 250 || lo != 200 || hi != 250 {
		t.Errorf("the divider says %v from %v to %v, want 250 from 200 to 250", now, lo, hi)
	}
	tt.Resize(801, 200)
	if _, b := panes(tt); b.X != 401 || b.W != 400 {
		t.Errorf("800 DIPs of room: second at %v, %v wide, want at 401, 400 wide", b.X, b.W)
	}
	if size.Peek() != 300 {
		t.Errorf("resizing the window changed the size to %v", size.Peek())
	}
}

// The percent kinds' panes share the room in proportion within their
// limits, in DIPs.
func TestSplitLimitsPercent(t *testing.T) {
	p := NewSignal[float32](50)
	tt := splitLimitsTester(1001, 200, SplitPercent, p, func(sp *SplitElement) {
		sp.Limits(SplitLimits{FirstMax: 300, SecondMin: 100})
	})
	if _, b := panes(tt); b.X != 301 || b.W != 700 {
		t.Fatalf("half of 1000 past first's maximum: second at %v, %v wide, want at 301, 700 wide", b.X, b.W)
	}
	tt.Resize(401, 200)
	if _, b := panes(tt); b.X != 201 || b.W != 200 {
		t.Errorf("half of 400: second at %v, %v wide, want at 201, 200 wide", b.X, b.W)
	}
	if p.Peek() != 50 {
		t.Errorf("resizing the window changed the percentage to %v", p.Peek())
	}
	x, y := float32(200.5), float32(100)
	tt.Press(Point{x, y}, 0)
	tt.MoveTo(Point{x + 200, y})
	if p.Peek() != 75 {
		t.Errorf("dragged past second's minimum, first takes %v%%, want 75", p.Peek())
	}
	tt.MoveTo(Point{x + 120, y})
	if p.Peek() != 75 {
		t.Errorf("80 DIPs back, still 20 past the divider, first takes %v%%", p.Peek())
	}
	tt.MoveTo(Point{x + 60, y})
	if p.Peek() != 65 {
		t.Errorf("60 more back, 40 over the divider, first takes %v%%, want 65", p.Peek())
	}
	tt.Release(Point{x + 60, y})
	for range 5 {
		tt.Key(0, KeyRight)
	}
	if p.Peek() != 75 {
		t.Errorf("Right past second's minimum, first takes %v%%, want 75", p.Peek())
	}

	// A pane at no share of the room still takes what the other can't.
	q := NewSignal[float32](0)
	tt = splitLimitsTester(200, 501, SplitVerticalPercent, q, func(sp *SplitElement) { sp.Limits(SplitLimits{SecondMax: 300}) })
	if _, b := panes(tt); b.Y != 201 || b.H != 300 {
		t.Errorf("first at 0%%, second at most 300: second at %v, %v high, want at 201, 300 high", b.Y, b.H)
	}
	q.Set(100)
	tt.Frame()
	if _, b := panes(tt); b.Y != 461 || b.H != 40 {
		t.Errorf("first at 100%%: second at %v, %v high, want at 461, 40 high", b.Y, b.H)
	}
}

// Where the limits can't all hold, a minimum wins over a maximum and over
// the room, and room beyond both maximums stays empty.
func TestSplitLimitsConflict(t *testing.T) {
	type pane struct{ x, w float32 }
	for _, tc := range []struct {
		name          string
		percent       bool
		limits        SplitLimits
		width         float32
		size          float32
		first, second pane
	}{
		{"first's minimum over its maximum", false, SplitLimits{FirstMin: 300, FirstMax: 200}, 801, 100, pane{0, 300}, pane{301, 500}},
		{"second's minimum over its maximum", false, SplitLimits{SecondMin: 300, SecondMax: 200}, 801, 600, pane{0, 500}, pane{501, 300}},
		{"both minimums over the room", false, SplitLimits{FirstMin: 300, SecondMin: 300}, 401, 350, pane{0, 300}, pane{301, 300}},
		{"both minimums over the room, in percent", true, SplitLimits{FirstMin: 300, SecondMin: 300}, 401, 50, pane{0, 300}, pane{301, 300}},
		{"room beyond both maximums", false, SplitLimits{FirstMax: 200, SecondMax: 300}, 1001, 500, pane{0, 200}, pane{201, 300}},
		{"room beyond both maximums, in percent", true, SplitLimits{FirstMax: 200, SecondMax: 300}, 1001, 50, pane{0, 200}, pane{201, 300}},
	} {
		mk := Split
		if tc.percent {
			mk = SplitPercent
		}
		tt := splitLimitsTester(tc.width, 200, mk, NewSignal(tc.size), func(sp *SplitElement) { sp.Limits(tc.limits) })
		a, b := panes(tt)
		if a.X != tc.first.x || a.W != tc.first.w {
			t.Errorf("%s: first at %v, %v wide, want at %v, %v wide", tc.name, a.X, a.W, tc.first.x, tc.first.w)
		}
		if b.X != tc.second.x || b.W != tc.second.w {
			t.Errorf("%s: second at %v, %v wide, want at %v, %v wide", tc.name, b.X, b.W, tc.second.x, tc.second.w)
		}
		// The divider doesn't move from there.
		x := tc.second.x - 0.5
		splitDrag(tt, Point{x, 100}, Point{x + 30, 100})
		splitDrag(tt, Point{x, 100}, Point{x - 30, 100})
		if _, b := panes(tt); b.X != tc.second.x {
			t.Errorf("%s: dragged both ways, second is at %v, want %v", tc.name, b.X, tc.second.x)
		}
	}
}

// A double click puts first at Reset's size within its limits, which do
// not depend on the room.
func TestSplitLimitsReset(t *testing.T) {
	size := NewSignal[float32](250)
	tt := splitLimitsTester(800, 200, Split, size, func(sp *SplitElement) {
		sp.Limits(SplitLimits{FirstMin: 200, FirstMax: 300}).Reset(500)
	})
	tt.ClickCount(Point{250.5, 100}, 2)
	if size.Peek() != 300 {
		t.Errorf("double click to reset to 500: first is %v, want its maximum, 300", size.Peek())
	}
}

// Limits set and taken away again as the app runs: the split is then as
// it was without them.
func TestSplitLimitsThroughTheFacade(t *testing.T) {
	size := NewSignal[float32](300)
	limits := NewSignal(true)
	tt := splitLimitsTester(800, 200, Split, size, func(sp *SplitElement) {
		Effect(func() {
			l := SplitLimits{}
			if limits.Get() {
				l.FirstMax = 350
			}
			sp.Limits(l)
		})
	})
	splitDrag(tt, Point{300.5, 100}, Point{500.5, 100})
	if size.Peek() != 350 {
		t.Errorf("dragged past first's maximum: %v, want 350", size.Peek())
	}
	if _, b := panes(tt); b.X != 351 {
		t.Errorf("second starts at %v, want 351", b.X)
	}
	limits.Set(false)
	tt.Frame()
	splitDrag(tt, Point{350.5, 100}, Point{550.5, 100})
	if size.Peek() != 550 {
		t.Errorf("without limits, dragged 200 DIPs right: %v, want 550", size.Peek())
	}
}

// A split with limits allocates no more for a move of its divider than
// one without.
func TestSplitLimitsAllocs(t *testing.T) {
	frame := func(l *SplitLimits) float64 {
		size := NewSignal[float32](300)
		tt := NewTester(func() {
			sp := Split(size, func() { Text("first") }, func() { Text("second") })
			sp.Style(style.Width(style.Fill), style.Height(style.Fill))
			if l != nil {
				sp.Limits(*l)
			}
		}, 800, 200)
		v := float32(300)
		return testing.AllocsPerRun(50, func() {
			v = 600 - v
			size.Set(v)
			tt.Frame()
		})
	}
	without, with := frame(nil), frame(&SplitLimits{FirstMin: 200, FirstMax: 400, SecondMin: 100, SecondMax: 500})
	if with > without {
		t.Errorf("a move of a split with limits allocates %v times, %v without", with, without)
	}
}

// The panes of a split whose size is the second pane's (Second), 8 DIPs
// apart (Gap), keep within their limits in whichever order the app calls
// the three: a side panel between 280 and 480 DIPs wide after a chat no
// narrower than 360 (#2041).
func TestSplitLimitsSecond(t *testing.T) {
	mods := map[string]func(*SplitElement){
		"second": func(sp *SplitElement) { sp.Second() },
		"gap":    func(sp *SplitElement) { sp.Gap(8) },
		"limits": func(sp *SplitElement) { sp.Limits(SplitLimits{FirstMin: 360, SecondMin: 280, SecondMax: 480}) },
	}
	for _, order := range [][3]string{
		{"second", "gap", "limits"}, {"second", "limits", "gap"}, {"gap", "second", "limits"},
		{"gap", "limits", "second"}, {"limits", "second", "gap"}, {"limits", "gap", "second"},
	} {
		size := NewSignal[float32](300)
		tt := splitLimitsTester(1000, 200, Split, size, func(sp *SplitElement) {
			for _, m := range order {
				mods[m](sp)
			}
		})
		if a, b := panes(tt); a.W != 692 || b.X != 700 || b.W != 300 {
			t.Fatalf("%v: panes %v and %v, want the second at 700, 300 wide", order, a, b)
		}
		if now, lo, hi := divider(t, tt); now != 692 || lo != 992-480 || hi != 992-280 {
			t.Errorf("%v: the divider reads %v in %v..%v, want 692 in 512..712", order, now, lo, hi)
		}
		y := float32(100)
		splitDrag(tt, Point{696, y}, Point{396, y})
		if size.Peek() != 480 {
			t.Errorf("%v: dragged past the second's maximum, it is %v wide, want 480", order, size.Peek())
		}
		splitDrag(tt, Point{516, y}, Point{916, y})
		if size.Peek() != 280 {
			t.Errorf("%v: dragged past the second's minimum, it is %v wide, want 280", order, size.Peek())
		}
		// A narrower window: the first keeps its minimum, the second gives
		// way down to its own, keeping the size.
		size.Set(450)
		tt.Resize(700, 200)
		if a, b := panes(tt); a.W != 360 || b.W != 332 || size.Peek() != 450 {
			t.Errorf("%v: in 700 DIPs, panes %v and %v (size %v), want 360 and 332 wide", order, a, b, size.Peek())
		}
	}
}

// With Second and room larger than both maximums, the first pane stops at
// its own and the second follows it: the divider is at the first's
// maximum, for assistive technology too.
func TestSplitLimitsSecondPastMaximums(t *testing.T) {
	for _, percent := range []bool{false, true} {
		size := NewSignal[float32](200)
		mk := Split
		if percent {
			size.Set(20)
			mk = SplitPercent
		}
		tt := splitLimitsTester(811, 200, mk, size, func(sp *SplitElement) {
			sp.Second().Limits(SplitLimits{FirstMax: 350, SecondMax: 250})
		})
		if a, b := panes(tt); a.W != 350 || b.X != 351 || b.W != 250 {
			t.Fatalf("percent %v: panes %v and %v, want 350 wide and the second at 351, 250 wide", percent, a, b)
		}
		if now, lo, hi := divider(t, tt); now != 350 || lo != 350 || hi != 350 {
			t.Errorf("percent %v: the divider reads %v in %v..%v, want 350 in 350..350", percent, now, lo, hi)
		}
	}
}

// With Second and room smaller than both minimums, the first pane keeps
// its own and the second overflows the split's end: the divider is at the
// first's minimum, for assistive technology too.
func TestSplitLimitsSecondUnderMinimums(t *testing.T) {
	for _, percent := range []bool{false, true} {
		size := NewSignal[float32](300)
		mk := Split
		if percent {
			size.Set(50)
			mk = SplitPercent
		}
		tt := splitLimitsTester(401, 200, mk, size, func(sp *SplitElement) {
			sp.Second().Limits(SplitLimits{FirstMin: 300, SecondMin: 250})
		})
		if a, b := panes(tt); a.W != 300 || b.X != 301 || b.W != 250 {
			t.Fatalf("percent %v: panes %v and %v, want 300 wide and the second at 301, 250 wide", percent, a, b)
		}
		if now, lo, hi := divider(t, tt); now != 300 || lo != 300 || hi != 300 {
			t.Errorf("percent %v: the divider reads %v in %v..%v, want 300 in 300..300", percent, now, lo, hi)
		}
	}
}

// Second sizes the second pane: it keeps its width at the end of the
// window, the first takes the rest, and the divider moves it with the
// pointer and the arrows, 40 DIPs from either edge (#1967).
func TestSplitSecond(t *testing.T) {
	size := NewSignal[float32](120)
	tt := splitLimitsTester(400, 200, Split, size, func(sp *SplitElement) { sp.Second() })
	if a, b := panes(tt); b.X != 400-120 || a.X != 0 {
		t.Fatalf("panes at %v and %v, want the second at %v", a.X, b.X, 400-120)
	}
	y := float32(100)
	splitDrag(tt, Point{279.5, y}, Point{329.5, y})
	if size.Peek() != 70 {
		t.Errorf("dragged 50 DIPs right, the second pane is %v wide, want 70", size.Peek())
	}
	splitDrag(tt, Point{329.5, y}, Point{399.5, y})
	if size.Peek() != 40 {
		t.Errorf("dragged to the right edge, the second pane is %v wide, want 40", size.Peek())
	}
	tt.ClickAt(Point{359.5, y})
	tt.Key(0, KeyLeft)
	if size.Peek() != 50 {
		t.Errorf("Left on the divider: %v, want 50", size.Peek())
	}
	if _, b := panes(tt); b.X != 350 {
		t.Errorf("the second pane follows to %v, want 350", b.X)
	}
	tt.Key(0, KeyRight)
	if size.Peek() != 40 {
		t.Errorf("Right on the divider: %v, want 40", size.Peek())
	}
	splitDrag(tt, Point{359.5, y}, Point{0, y})
	if size.Peek() != 400-1-40 {
		t.Errorf("dragged to the left edge, the second pane is %v wide, want %v", size.Peek(), 400-1-40)
	}
	size.Set(120)
	tt.Resize(600, 200)
	if _, b := panes(tt); b.X != 600-120 {
		t.Errorf("in a window 600 wide, the second pane starts at %v, want %v", b.X, 600-120)
	}
}

// Past the second pane's least, the divider waits until the pointer is
// over it again.
func TestSplitSecondKeepsOvershoot(t *testing.T) {
	size := NewSignal[float32](120)
	tt := splitLimitsTester(400, 200, Split, size, func(sp *SplitElement) { sp.Second() })
	x, y := float32(279.5), float32(100)
	tt.Press(Point{x, y}, 0)
	tt.MoveTo(Point{x + 280, y})
	if size.Peek() != 40 {
		t.Fatalf("dragged past the least, the second pane is %v wide", size.Peek())
	}
	tt.MoveTo(Point{x + 130, y})
	if size.Peek() != 40 {
		t.Errorf("150 DIPs back, still 50 past the divider, the second pane is %v wide", size.Peek())
	}
	tt.MoveTo(Point{x + 30, y})
	tt.Release(Point{x + 30, y})
	if size.Peek() != 90 {
		t.Errorf("100 more back, 50 over the divider, the second pane is %v wide", size.Peek())
	}
}

// Second sizes the bottom pane of SplitVertical.
func TestSplitSecondVertical(t *testing.T) {
	size := NewSignal[float32](60)
	tt := splitLimitsTester(300, 200, SplitVertical, size, func(sp *SplitElement) { sp.Second() })
	if _, b := panes(tt); b.Y != 200-60 {
		t.Fatalf("the second pane starts at %v, want %v", b.Y, 200-60)
	}
	splitDrag(tt, Point{100, 139.5}, Point{100, 99.5})
	if size.Peek() != 100 {
		t.Errorf("dragged 40 DIPs up, the second pane is %v high, want 100", size.Peek())
	}
	tt.Key(0, KeyDown)
	if size.Peek() != 90 {
		t.Errorf("Down on the divider: %v, want 90", size.Peek())
	}
}

// In a window made smaller, the second pane keeps its size while the
// first gives way down to its 40 DIPs, then the second gives way, and
// takes its size back when there is room again; the divider moves from
// where it shows.
func TestSplitSecondShrinks(t *testing.T) {
	size := NewSignal[float32](100)
	tt := splitLimitsTester(300, 600, SplitVertical, size, func(sp *SplitElement) { sp.Second() })
	tt.Resize(300, 300)
	if _, b := panes(tt); b.Y != 300-100 {
		t.Fatalf("in a window 300 high, the second pane starts at %v, want 200", b.Y)
	}
	tt.Resize(300, 120)
	if _, b := panes(tt); b.Y != 41 {
		t.Fatalf("in a window 120 high, the second pane starts at %v, want 41", b.Y)
	}
	if size.Peek() != 100 {
		t.Errorf("shrinking the window changed the size to %v", size.Peek())
	}
	if now, lo, hi := divider(t, tt); now != 40 || lo != 40 || hi != 79 {
		t.Errorf("the divider says %v of %v to %v, want 40 of 40 to 79", now, lo, hi)
	}
	tt.Resize(300, 300)
	if _, b := panes(tt); b.Y != 200 {
		t.Errorf("made high again, the second pane starts at %v, want 200", b.Y)
	}
	tt.Resize(300, 120)
	splitDrag(tt, Point{100, 40.5}, Point{100, 60.5})
	if size.Peek() != 59 {
		t.Errorf("dragged 20 DIPs down from where it shows, the second pane is %v high, want 59", size.Peek())
	}
}

// Second sizes the second pane left to right, where it is on the right,
// and right to left, where it is on the left.
func TestSplitSecondSideways(t *testing.T) {
	for _, rtl := range []bool{false, true} {
		size := NewSignal[float32](100)
		tt := splitLimitsTester(400, 200, Split, size, func(sp *SplitElement) { sp.Second() })
		if rtl {
			tt.SetDirection(RightToLeft)
		}
		a, b := panes(tt)
		if !rtl && (b.X != 300 || a.X != 0) || rtl && (b.X != 0 || a.X != 101) {
			t.Fatalf("rtl %v: the first pane is at %v, the second at %v", rtl, a.X, b.X)
		}
		x, to := float32(299.5), float32(269.5)
		if rtl {
			x, to = 100.5, 130.5
		}
		splitDrag(tt, Point{x, 100}, Point{to, 100})
		if size.Peek() != 130 {
			t.Errorf("rtl %v: dragged 30 DIPs toward the first pane, the second is %v wide, want 130", rtl, size.Peek())
		}
		// Left moves the divider left: the second pane widens left to
		// right, and narrows right to left.
		tt.Key(0, KeyLeft)
		if want := map[bool]float32{false: 140, true: 120}[rtl]; size.Peek() != want {
			t.Errorf("rtl %v: Left made the second pane %v wide, want %v", rtl, size.Peek(), want)
		}
		tt.Resize(150, 200)
		if a, _ := panes(tt); !rtl && a.X != 0 || rtl && a.X != 150-40 {
			t.Errorf("rtl %v: in a window 150 wide, the first pane is at %v", rtl, a.X)
		}
	}
}

// With SplitVerticalPercent, Second makes the size the second pane's
// percentage.
func TestSplitSecondPercent(t *testing.T) {
	p := NewSignal[float32](25)
	tt := splitLimitsTester(300, 401, SplitVerticalPercent, p, func(sp *SplitElement) { sp.Second() })
	if _, b := panes(tt); b.Y != 301 {
		t.Fatalf("a quarter of 400 for the second pane: it starts at %v, want 301", b.Y)
	}
	splitDrag(tt, Point{100, 300.5}, Point{100, 200.5})
	if p.Peek() != 50 {
		t.Errorf("dragged to the middle, the second pane takes %v%%, want 50", p.Peek())
	}
	tt.Key(0, KeyUp)
	if p.Peek() != 52.5 {
		t.Errorf("Up from the middle: %v, want 52.5", p.Peek())
	}
}

// A double click puts the second pane at Reset's size.
func TestSplitSecondReset(t *testing.T) {
	size := NewSignal[float32](120)
	tt := splitLimitsTester(400, 200, Split, size, func(sp *SplitElement) { sp.Second().Reset(220) })
	splitDrag(tt, Point{279.5, 100}, Point{329.5, 100})
	if size.Peek() != 70 {
		t.Fatalf("dragged 50 DIPs right, the second pane is %v wide", size.Peek())
	}
	tt.ClickCount(Point{329.5, 100}, 2)
	tt.Frame()
	if size.Peek() != 220 {
		t.Errorf("double click on the divider: second pane %v, want 220", size.Peek())
	}
	if _, b := panes(tt); b.X != 400-220 {
		t.Errorf("the second pane starts at %v after the reset, want %v", b.X, 400-220)
	}
}

// From the first frame, Second sizes the second pane, and a watch of the
// size hears a move.
func TestSplitSecondThroughTheFacade(t *testing.T) {
	size := NewSignal[float32](120)
	changed := 0
	tt := NewTester(func() {
		Watch(size.Get, func(float32, float32) { changed++ })
		Split(size, func() { Text("left") }, func() { Text("right") }).Second().Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 400, 200)
	if r, _ := tt.Find("right"); r.X != 400-120 {
		t.Fatalf("on the first frame, the second pane starts at %v, want %v", r.X, 400-120)
	}
	splitDrag(tt, Point{279.5, 100}, Point{229.5, 100})
	if size.Peek() != 170 || changed == 0 {
		t.Errorf("dragged 50 DIPs left, the second pane is %v wide, want 170 (heard %d)", size.Peek(), changed)
	}
	if r, _ := tt.Find("right"); r.X != 400-170 {
		t.Errorf("the second pane starts at %v, want %v", r.X, 400-170)
	}
}

// Second with a gap between the panes, whichever the app calls first: the
// drag, the arrows and the divider's place for assistive technology all
// go by it.
func TestSplitSecondGap(t *testing.T) {
	for _, gapFirst := range []bool{false, true} {
		size := NewSignal[float32](100)
		tt := splitLimitsTester(300, 100, Split, size, func(sp *SplitElement) {
			if gapFirst {
				sp.Gap(8).Second()
			} else {
				sp.Second().Gap(8)
			}
		})
		if a, b := panes(tt); a != (Rect{0, 0, 192, 100}) || b != (Rect{200, 0, 100, 100}) {
			t.Fatalf("gap first %v: panes at %v and %v, want {0 0 192 100} and {200 0 100 100}", gapFirst, a, b)
		}
		if now, _, hi := divider(t, tt); hi != 300-8-40 || now != 192 {
			t.Errorf("gap first %v: the divider reads %v of %v, want 192 of %v", gapFirst, now, hi, 300-8-40)
		}
		splitDrag(tt, Point{196, 50}, Point{166, 50})
		if _, b := panes(tt); size.Peek() != 130 || b.X != 170 {
			t.Errorf("gap first %v: dragged 30 left, the second pane is %v wide at %v, want 130 at 170", gapFirst, size.Peek(), b.X)
		}
		tt.Key(0, KeyRight)
		tt.Frame()
		if a, _ := panes(tt); size.Peek() != 120 || a.W != 172 {
			t.Errorf("gap first %v: Right: the second pane is %v, the first %v, want 120 and 172", gapFirst, size.Peek(), a.W)
		}
		splitDrag(tt, Point{176, 50}, Point{0, 50})
		if size.Peek() != 300-8-40 {
			t.Errorf("gap first %v: dragged to the left edge, the second pane is %v wide, want %v", gapFirst, size.Peek(), 300-8-40)
		}
	}
}

// gapTheme sets a light theme whose background is bg.
func gapTheme(bg style.Color) {
	th := *LightTheme()
	th.Background = bg
	Current().SetTheme(&th)
}

// The panes 8 DIPs apart show no divider at rest; over the gap, the
// pointer shows the resize cursor and the accent line, which a drag
// anywhere across the gap moves, and keeps, and which goes once let go;
// the arrows and Reset go by the gap.
func TestSplitGap(t *testing.T) {
	bg := style.RGB(250, 248, 242)
	accent := asRGBA(LightTheme().Resolve(style.Palette.Accent))
	left := NewSignal[float32](100)
	tt := NewTester(func() {
		gapTheme(bg)
		Split(left,
			func() {
				Box().Label("first").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(220, 230, 245)))
			},
			func() {
				Box().Label("second").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(230, 245, 225)))
			},
		).Gap(8).Reset(120).Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 300, 100)
	if a, b := panes(tt); a != (Rect{0, 0, 100, 100}) || b != (Rect{108, 0, 192, 100}) {
		t.Fatalf("panes at %v and %v, want {0 0 100 100} and {108 0 192 100}", a, b)
	}
	if got := tt.Image().RGBAAt(104, 50); got != asRGBA(bg) {
		t.Fatalf("the gap at rest is %v, want the background %v", got, bg)
	}
	tt.MoveTo(Point{104, 50})
	if tt.Cursor() != style.CursorResizeEW {
		t.Fatalf("the cursor over the gap is %v, want the resize cursor", tt.Cursor())
	}
	if got := tt.Image().RGBAAt(104, 50); got != accent {
		t.Fatalf("the hovered gap is %v, want the accent %v", got, accent)
	}
	tt.Press(Point{107, 50}, 0)
	tt.MoveTo(Point{137, 50})
	if left.Peek() != 130 {
		t.Fatalf("dragging: left is %v, want 130", left.Peek())
	}
	if got := tt.Image().RGBAAt(134, 50); got != accent {
		t.Fatalf("the dragged gap is %v, want the accent %v", got, accent)
	}
	tt.Release(Point{137, 50})
	tt.MoveTo(Point{10, 50})
	if _, b := panes(tt); b.X != 138 || b.W != 162 {
		t.Fatalf("after the drag, the second pane is %v", b)
	}
	if got := tt.Image().RGBAAt(134, 50); got != asRGBA(bg) {
		t.Fatalf("let go, the gap is %v, want the background %v", got, bg)
	}
	tt.Key(0, KeyRight)
	if _, b := panes(tt); left.Peek() != 140 || b.X != 148 {
		t.Fatalf("after Right: left %v, second at %v", left.Peek(), b.X)
	}
	tt.ClickCount(Point{144, 50}, 2)
	tt.Frame()
	if _, b := panes(tt); left.Peek() != 120 || b.X != 128 {
		t.Fatalf("after Reset's double click: left %v, second at %v", left.Peek(), b.X)
	}
}

// Gap(0) puts the panes flush with no line at rest, and the accent line
// over both panes on hover and while dragged; the percent and vertical
// kinds share the room left after the gap.
func TestSplitGapZeroAndPercent(t *testing.T) {
	bg := style.RGB(255, 255, 255)
	paneA, paneB := style.RGB(220, 230, 245), style.RGB(230, 245, 225)
	accent := asRGBA(LightTheme().Resolve(style.Palette.Accent))
	pct, top := NewSignal[float32](50), NewSignal[float32](40)
	tt := NewTester(func() {
		gapTheme(bg)
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			SplitPercent(pct,
				func() {
					Box().Label("a").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(paneA))
				},
				func() {
					Box().Label("b").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(paneB))
				},
			).Gap(0).Style(style.Height(40), style.Width(style.Fill))
			SplitVertical(top,
				func() { Box().Label("va").Style(style.Width(style.Fill), style.Height(style.Fill)) },
				func() { Box().Label("vb").Style(style.Width(style.Fill), style.Height(style.Fill)) },
			).Gap(10).Style(style.Grow(1), style.Width(style.Fill))
		})
	}, 200, 160)
	if a, b := box(t, tt, "a"), box(t, tt, "b"); a != (Rect{0, 0, 100, 40}) || b != (Rect{100, 0, 100, 40}) {
		t.Fatalf("Gap(0) percent panes: %v and %v", a, b)
	}
	if got := tt.Image().RGBAAt(100, 20); got != asRGBA(paneB) {
		t.Fatalf("Gap(0)'s seam at rest is %v, want the second pane's %v", got, paneB)
	}
	tt.MoveTo(Point{100, 20})
	if got := tt.Image().RGBAAt(100, 20); got != accent {
		t.Fatalf("Gap(0)'s seam hovered is %v, want the accent %v", got, accent)
	}
	tt.Press(Point{100, 20}, 0)
	tt.MoveTo(Point{120, 20})
	if got := tt.Image().RGBAAt(120, 20); got != accent {
		t.Fatalf("Gap(0)'s seam dragged is %v, want the accent %v", got, accent)
	}
	tt.Release(Point{120, 20})
	tt.MoveTo(Point{10, 20})
	if got := tt.Image().RGBAAt(120, 20); got != asRGBA(paneB) {
		t.Fatalf("Gap(0)'s seam let go is %v, want the second pane's %v", got, paneB)
	}
	if va, vb := box(t, tt, "va"), box(t, tt, "vb"); va != (Rect{0, 40, 200, 40}) || vb != (Rect{0, 90, 200, 70}) {
		t.Fatalf("SplitVertical's Gap(10) panes: %v and %v", va, vb)
	}
	ttV := splitLimitsTester(200, 160, SplitVertical, NewSignal[float32](60), func(sp *SplitElement) { sp.Gap(0) })
	ttV.MoveTo(Point{100, 60})
	if ttV.Cursor() != style.CursorResizeNS {
		t.Fatalf("vertical Gap(0)'s cursor is %v, want the resize cursor", ttV.Cursor())
	}
}

// With Gap(0), the divider is as wide as its handle for assistive
// technology, side by side and one above the other: where the pointer
// drags it. (Before 1.0 it also checked the divider's bounds cut by what
// clips it and its being off screen out of view, which 1.0 tells of no
// element.)
func TestSplitGapZeroAccessBounds(t *testing.T) {
	grip := float32(splitGrip)
	tt := splitLimitsTester(200, 40, SplitPercent, NewSignal[float32](50), func(sp *SplitElement) { sp.Gap(0) })
	h, ok := tt.AccessByRole(RoleSplitter, "Divider")
	if !ok || h.Bounds.W != grip || h.Bounds.H != 40 || h.Bounds.X != 100-grip/2 {
		t.Fatalf("Gap(0)'s divider is at %v for assistive technology, want X %v, %v wide, 40 high", h.Bounds, 100-grip/2, grip)
	}
	ttV := splitLimitsTester(200, 160, SplitVertical, NewSignal[float32](60), func(sp *SplitElement) { sp.Gap(0) })
	if v, ok := ttV.AccessByRole(RoleSplitter, "Divider"); !ok || v.Bounds.H != grip || v.Bounds.Y != 60-grip/2 {
		t.Fatalf("vertical Gap(0)'s divider is at %v for assistive technology, want Y %v, %v high", v.Bounds, 60-grip/2, grip)
	}
}

// A gap the app changes applies at once, laid out in one frame.
func TestSplitGapDynamic(t *testing.T) {
	bg := style.RGB(255, 255, 255)
	paneB := style.RGB(230, 245, 225)
	gap := NewSignal[float32](8)
	tt := NewTester(func() {
		gapTheme(bg)
		sp := Split(NewSignal[float32](100), func() { Box().Style(style.Width(style.Fill), style.Height(style.Fill)) },
			func() { Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(paneB)) })
		sp.Style(style.Width(style.Fill), style.Height(style.Fill))
		Effect(func() { sp.Gap(gap.Get()) })
	}, 300, 100)
	if got := tt.Image().RGBAAt(108, 50); got != asRGBA(paneB) {
		t.Fatalf("with a gap of 8, x 108 is %v, want the second pane's %v", got, paneB)
	}
	gap.Set(16)
	tt.Frame()
	if got := tt.Image().RGBAAt(115, 50); got != asRGBA(bg) {
		t.Fatalf("with a gap of 16, x 115 is %v, want the background %v", got, bg)
	}
	if got := tt.Image().RGBAAt(116, 50); got != asRGBA(paneB) {
		t.Fatalf("with a gap of 16, x 116 is %v, want the second pane's %v", got, paneB)
	}
}

// A gap changing lays the split out in the frame that changes it, and
// moving the divider of a split with a gap allocates no more than one
// without.
func TestSplitGapSamePassAndKey(t *testing.T) {
	gap := NewSignal[float32](8)
	tt := NewTester(func() {
		sp := Split(NewSignal[float32](100), func() { Box().Label("first").Style(style.Width(style.Fill), style.Height(style.Fill)) },
			func() { Box().Label("second").Style(style.Width(style.Fill), style.Height(style.Fill)) })
		sp.Style(style.Width(style.Fill), style.Height(style.Fill))
		Effect(func() { sp.Gap(gap.Get()) })
	}, 300, 100)
	if _, b := panes(tt); b.X != 108 {
		t.Fatalf("the second pane is at %v, want 108", b.X)
	}
	gap.Set(14)
	tt.Frame()
	if _, b := panes(tt); b.X != 114 {
		t.Fatalf("with a gap of 14, the second pane is at %v, want 114", b.X)
	}
	allocs := func(g float32) float64 {
		size := NewSignal[float32](100)
		tt := NewTester(func() {
			sp := Split(size, func() { Box() }, func() { Box() })
			sp.Style(style.Width(style.Fill), style.Height(style.Fill))
			if g >= 0 {
				sp.Gap(g)
			}
		}, 300, 100)
		v := float32(100)
		return testing.AllocsPerRun(20, func() {
			v = 300 - v
			size.Set(v)
			tt.Frame()
		})
	}
	if plain, gapped := allocs(-1), allocs(8); gapped > plain {
		t.Fatalf("a move of a split with a gap allocates %v times, %v without", gapped, plain)
	}
}
