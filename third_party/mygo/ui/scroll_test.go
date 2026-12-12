package ui

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// Pre-1.0's tests of ScrollState and ScrollIntoView (ui/scroll_test.go
// at 53e31139c).

// The app scrolls a container through its state: past the end is the
// end, before the start the start, and the axis it does not scroll stays
// put.
func TestTrackScroll(t *testing.T) {
	s := NewScrollState()
	tt := NewTester(func() {
		ScrollView().TrackScroll(s).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Label("top").Style(style.Height(1000), style.NoShrink(true))
		})
	}, 200, 200)
	top := func() Rect { return box(t, tt, "top") }
	if s.Y() != 0 || s.MaxY() != 800 || s.MaxX() != 0 {
		t.Fatalf("at the start: y %v of %v, x of %v", s.Y(), s.MaxY(), s.MaxX())
	}
	tt.Scroll(Point{100, 100}, 0, 120)
	if s.Y() != 120 || top().Y != -120 {
		t.Errorf("scrolled 120 down: y %v, the content at %v", s.Y(), top().Y)
	}
	s.ScrollTo(0, 300)
	tt.Frame()
	if top().Y != -300 {
		t.Errorf("set to 300: the content is at %v", top().Y)
	}
	s.ScrollTo(0, math.MaxFloat32)
	tt.Frame()
	if s.Y() != 800 || top().Y != -800 {
		t.Errorf("set past the end: y %v, the content at %v", s.Y(), top().Y)
	}
	s.ScrollTo(50, -10)
	tt.Frame()
	if s.X() != 0 || s.Y() != 0 || top().X != 0 || top().Y != 0 {
		t.Errorf("set to (50, -10): %v, %v, the content at %v", s.X(), s.Y(), top())
	}
}

// What the view shows from the state follows the place the layout keeps,
// as the content shrinks to nothing.
func TestTrackScrollSettles(t *testing.T) {
	s := NewScrollState()
	long := NewSignal(true)
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Show(func() bool { return s.Y() > 0 }, func() { Text("Back to top") })
			ScrollView().TrackScroll(s).Style(style.Grow(1)).Children(func() {
				Show(long.Get, func() { Box().Style(style.Height(1000), style.NoShrink(true)) })
			})
		})
	}, 200, 200)
	s.ScrollTo(0, math.MaxFloat32)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("Back to top") {
		t.Fatalf("scrolled to the end, y %v", s.Y())
	}
	long.Set(false)
	tt.Frame()
	tt.Frame()
	if tt.HasText("Back to top") || s.Y() != 0 {
		t.Errorf("the content shrank to nothing, yet y is %v", s.Y())
	}
}

// A view following the end of what grows, as a log, keeps to it while
// it is there, and stays where the user scrolled up to.
func TestTrackScrollFollowsTheEnd(t *testing.T) {
	s := NewScrollState()
	lines := NewSignal(10)
	tt := NewTester(func() {
		Watch(s.MaxY, func(max, prev float32) {
			if s.place.Peek().y >= prev {
				s.ScrollTo(0, max)
			}
		})
		ScrollView().TrackScroll(s).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			For(func() []int { return ints(lines.Get()) }, self, func(int) {
				Box().Style(style.Height(50), style.NoShrink(true))
			})
		})
	}, 200, 200)
	tt.Frame()
	if s.Y() != 300 || s.MaxY() != 300 {
		t.Fatalf("ten lines of 50 in 200: y %v of %v", s.Y(), s.MaxY())
	}
	lines.Set(20)
	tt.Frame()
	tt.Frame()
	if s.Y() != 800 || s.MaxY() != 800 {
		t.Errorf("ten lines more: y %v of %v", s.Y(), s.MaxY())
	}
	tt.Scroll(Point{100, 100}, 0, -100)
	lines.Set(30)
	tt.Frame()
	tt.Frame()
	if s.Y() != 700 || s.MaxY() != 1300 {
		t.Errorf("scrolled up, then ten lines more: y %v of %v", s.Y(), s.MaxY())
	}
}

// A List scrolled by its state shows the rows of the place in the frame
// that scrolls.
func TestTrackScrollList(t *testing.T) {
	s := NewScrollState()
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(1000), self, textRow).RowHeight(20).
			Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0))
		l.TrackScroll(s)
	}, 200, 200)
	s.ScrollTo(0, 500*20)
	tt.Frame()
	if r, ok := rowBox(l, 500); !ok || r.Y != 0 {
		t.Errorf("scrolled to row 500, it is at %v (%v)", r.Y, ok)
	}
	s.ScrollTo(0, math.MaxFloat32)
	tt.Frame()
	if r, ok := rowBox(l, 999); !ok || r.Y+r.H != 200 {
		t.Errorf("scrolled to the end, the last row is at %v (%v)", r, ok)
	}
}

// rowsTester shows rows 100 high, row 7 400, in a container 250 high,
// and scrolls the row show names into view as it is made, or, made
// already, when show changes.
func rowsTester(n *Signal[int], show *Signal[int]) *Tester {
	return NewTester(func() {
		ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			For(func() []int { return ints(n.Get()) }, self, func(i int) {
				h := float32(100)
				if i == 7 {
					h = 400
				}
				var el Element
				Box().Ref(&el).Label(rowName(i)).Style(style.Height(h), style.NoShrink(true))
				Watch(show.Get, func(v, _ int) {
					if v == i {
						el.ScrollIntoView(ScrollIntoViewOptions{})
					}
				})
			})
		})
	}, 200, 250)
}

func rowName(i int) string { return "row " + string(rune('0'+i)) }

// A row added below shows in the frame that adds it, at the bottom; a row
// above comes down to the top, one in view stays, and what is taller than
// the view shows from its start.
func TestScrollIntoView(t *testing.T) {
	n, show := NewSignal(2), NewSignal(-1)
	tt := rowsTester(n, show)
	n.Set(10)
	show.Set(9)
	tt.Frame()
	if r := box(t, tt, rowName(9)); r.Y != 150 {
		t.Errorf("row 9 shows at %v", r.Y)
	}
	show.Set(4)
	tt.Frame()
	if r := box(t, tt, rowName(4)); r.Y != 0 {
		t.Errorf("row 4 shows at %v", r.Y)
	}
	show.Set(5)
	tt.Frame()
	if r := box(t, tt, rowName(4)); r.Y != 0 {
		t.Errorf("showing row 5, in view, moved row 4 to %v", r.Y)
	}
	show.Set(7)
	tt.Frame()
	if r := box(t, tt, rowName(7)); r.Y != 0 {
		t.Errorf("row 7, 400 high, shows from %v", r.Y)
	}
}

// nestedTester shows a container 150 high of ten rows 50 high, 300 DIPs
// down a window's container 200 high, with 1000 below it.
func nestedTester(outer, inner *ScrollState, row *Element) *Tester {
	return NewTester(func() {
		ScrollView().TrackScroll(outer).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Height(300), style.NoShrink(true))
			ScrollView().TrackScroll(inner).Style(style.Height(150), style.NoShrink(true)).Children(func() {
				for i := range 10 {
					el := Box().Style(style.Height(50), style.NoShrink(true))
					if i == 8 {
						el.Label("row 8").Ref(row)
					}
				}
			})
			Box().Style(style.Height(1000), style.NoShrink(true))
		})
	}, 200, 200)
}

// The inner container shows row 8 at its bottom, and the window the
// container's bottom at its own.
func TestScrollIntoViewNested(t *testing.T) {
	var row Element
	tt := nestedTester(NewScrollState(), NewScrollState(), &row)
	row.ScrollIntoView(ScrollIntoViewOptions{})
	tt.Frame()
	if r := box(t, tt, "row 8"); r.Y != 150 {
		t.Errorf("row 8 shows at %v", r.Y)
	}
}

// revealTester shows 30 boxes of 20 DIPs in a container 100 DIPs long,
// down or sideways, whose place s tracks; box 15 is box.
func revealTester(sideways bool, s *ScrollState, box *Element) *Tester {
	return NewTester(func() {
		over := style.Scroll
		dir := style.Vertical
		if sideways {
			over, dir = style.ScrollX, style.Horizontal
		}
		Box().TrackScroll(s).Style(style.Width(100), style.Height(100), style.Overflow(over), style.Direction(dir)).Children(func() {
			for i := range 30 {
				el := Box().Style(style.Width(20), style.Height(20), style.NoShrink(true))
				if i == 15 {
					el.Ref(box)
				}
			}
		})
	}, 200, 200)
}

// ScrollIntoView lines a box up as the web's scrollIntoView does, down
// and sideways, right to left too, and from below as from above.
func TestScrollIntoViewAlign(t *testing.T) {
	for _, tc := range []struct {
		name  string
		align style.Alignment
		want  float32
	}{
		{"nearest", 0, 220},
		{"start", style.Start, 300},
		{"center", style.Center, 260},
		{"end", style.End, 220},
	} {
		for _, way := range []string{"down", "sideways", "sideways right to left"} {
			s := NewScrollState()
			var el Element
			tt := revealTester(way != "down", s, &el)
			if way == "sideways right to left" {
				// Places count from the start, at the right, as does the
				// inline start: the same places line the box up.
				tt.SetDirection(RightToLeft)
			}
			el.ScrollIntoView(ScrollIntoViewOptions{Align: tc.align})
			tt.Frame()
			got := s.Y()
			if way != "down" {
				got = s.X()
			}
			if got != tc.want {
				t.Errorf("%s, %s: scrolled to %v, want %v", tc.name, way, got, tc.want)
			}
			tt.Frame()
			if way == "down" && s.Y() != got || way != "down" && s.X() != got {
				t.Errorf("%s, %s: moved on to %v, %v in the next frame", tc.name, way, s.X(), s.Y())
			}
		}
	}
	s := NewScrollState()
	var el Element
	tt := revealTester(false, s, &el)
	s.ScrollTo(0, math.MaxFloat32)
	tt.Frame()
	el.ScrollIntoView(ScrollIntoViewOptions{Align: style.Start})
	tt.Frame()
	if s.Y() != 300 {
		t.Errorf("start from the end: scrolled to %v, want 300", s.Y())
	}
}

// With an Animation, it glides to the box; asked again on the way, it
// goes on; the wheel and the app take over; with less motion, it scrolls
// at once.
func TestScrollIntoViewSmooth(t *testing.T) {
	s := NewScrollState()
	var el Element
	tt := revealTester(false, s, &el)
	a := Animation{Duration: 200 * time.Millisecond, Ease: Linear}
	o := ScrollIntoViewOptions{Align: style.Center, Animation: &a}
	el.ScrollIntoView(o)
	if s.Y() != 0 || !tt.FrameRequested() {
		t.Fatalf("a glide scrolled at once to %v, or asked for no frame (%v)", s.Y(), tt.FrameRequested())
	}
	tt.Advance(84 * time.Millisecond)
	if s.Y() < 100 || s.Y() > 160 {
		t.Errorf("half way: at %v, want about 130", s.Y())
	}
	tt.Advance(time.Second)
	if math.Abs(float64(s.Y()-260)) > 0.01 || tt.Animating() {
		t.Errorf("there: at %v, want 260, animating %v", s.Y(), tt.Animating())
	}
	s.ScrollTo(0, 0)
	tt.Frame()
	for range 30 {
		el.ScrollIntoView(o)
		tt.Advance(10 * time.Millisecond)
	}
	tt.Advance(time.Second)
	if math.Abs(float64(s.Y()-260)) > 0.01 {
		t.Errorf("asked in every frame: at %v, want 260", s.Y())
	}
	// The wheel takes over.
	s.ScrollTo(0, 0)
	tt.Frame()
	el.ScrollIntoView(o)
	tt.Advance(50 * time.Millisecond)
	tt.Wheel(Point{50, 50}, 0, -100, false, 0)
	tt.Advance(time.Second)
	if s.Y() != 0 {
		t.Errorf("a notch up on the way: at %v, want 0", s.Y())
	}
	// So does the app.
	el.ScrollIntoView(o)
	tt.Advance(50 * time.Millisecond)
	s.ScrollTo(0, 10)
	tt.Advance(time.Second)
	if s.Y() != 10 {
		t.Errorf("set to 10 on the way: at %v", s.Y())
	}
	tt.SetReduceMotion(true)
	s.ScrollTo(0, 0)
	tt.Frame()
	el.ScrollIntoView(o)
	tt.Frame()
	if s.Y() != 260 {
		t.Errorf("with less motion: at %v, want 260", s.Y())
	}
}

// It glides sideways, right to left too.
func TestScrollIntoViewSmoothSideways(t *testing.T) {
	for _, dir := range []Direction{LeftToRight, RightToLeft} {
		s := NewScrollState()
		var el Element
		tt := revealTester(true, s, &el)
		tt.SetDirection(dir)
		a := Smooth
		el.ScrollIntoView(ScrollIntoViewOptions{Align: style.Center, Animation: &a})
		tt.Advance(50 * time.Millisecond)
		if s.X() <= 0 || s.X() >= 260 {
			t.Errorf("%v: on the way at %v", dir, s.X())
		}
		tt.Advance(2 * time.Second)
		if math.Abs(float64(s.X()-260)) > 0.01 {
			t.Errorf("%v: at %v, want 260", dir, s.X())
		}
	}
}

// A container that snaps glides to the place of the box, in place of
// the alignment asked ("Snapping what comes into view" in
// docs/rfc/porting.md: before 1.0 it glided to the alignment, then to the
// place nearest it).
func TestScrollIntoViewSmoothSnaps(t *testing.T) {
	s := NewScrollState()
	var el Element
	tt := NewTester(func() {
		ScrollView().TrackScroll(s).ScrollSnap(style.SnapMandatory).Style(style.Height(100)).Children(func() {
			for i := range 30 {
				b := Box().Style(style.Height(30), style.NoShrink(true), style.SnapAlign(style.Start))
				if i == 15 {
					b.Ref(&el)
				}
			}
		})
	}, 200, 200)
	a := Smooth
	el.ScrollIntoView(ScrollIntoViewOptions{Align: style.Center, Animation: &a})
	tt.Frame()
	if !tt.Animating() {
		t.Error("it jumped")
	}
	tt.Advance(3 * time.Second)
	if math.Abs(float64(s.Y()-450)) > 0.01 {
		t.Errorf("at %v, want box 15's place, 450", s.Y())
	}
}

// The containers around the box glide, each to where it lines the box up
// once they all are there.
func TestScrollIntoViewSmoothNested(t *testing.T) {
	outer, inner := NewScrollState(), NewScrollState()
	var row Element
	tt := nestedTester(outer, inner, &row)
	a := Smooth
	row.ScrollIntoView(ScrollIntoViewOptions{Align: style.Start, Animation: &a})
	tt.Advance(2 * time.Second)
	// The inner container scrolls as far as it goes, showing row 8 50
	// DIPs from its top, and the window row 8 at its own.
	r := box(t, tt, "row 8")
	if math.Abs(float64(inner.Y()-350)) > 0.01 || math.Abs(float64(outer.Y()-350)) > 0.01 || math.Abs(float64(r.Y)) > 0.01 {
		t.Errorf("inner at %v, outer at %v, row 8 at %v; want 350, 350, 0", inner.Y(), outer.Y(), r.Y)
	}
}

// A List glides to a row it made, lined up as asked.
func TestScrollIntoViewSmoothList(t *testing.T) {
	var row Element
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(200), self, func(i int, _ ListRow) {
			b := Box().Style(style.Height(20))
			if i == 9 {
				b.Label("row 9").Ref(&row)
			}
		}).Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0))
	}, 200, 200)
	a := Smooth
	row.ScrollIntoView(ScrollIntoViewOptions{Align: style.Center, Animation: &a})
	tt.Frame()
	if r := box(t, tt, "row 9"); !tt.Animating() || r.Y == 90 {
		t.Error("the list jumped to the row")
	}
	tt.Advance(2 * time.Second)
	if r := box(t, tt, "row 9"); math.Abs(float64(r.Y-90)) > 0.01 {
		t.Errorf("row 9 shows at %v, want 90", r.Y)
	}
	if r, ok := rowBox(l, 9); !ok || math.Abs(float64(r.Y+r.H/2-100)) > 0.01 {
		t.Errorf("row 9's row is at %v (%v), not centered", r, ok)
	}
}

// Options out of their range panic as ScrollIntoView is asked.
func TestScrollIntoViewOptionsPanic(t *testing.T) {
	for name, o := range map[string]ScrollIntoViewOptions{
		"animation": {Animation: &Animation{Duration: -1}},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: no panic", name)
				}
			}()
			var el Element
			NewTester(func() { Box().Ref(&el) }, 100, 100)
			el.ScrollIntoView(o)
		}()
	}
}

// Tab to a button in a container below the window scrolls both
// containers to show it.
func TestTabScrollsTheFocusIntoView(t *testing.T) {
	tt := NewTester(func() {
		ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Height(300), style.NoShrink(true))
			ScrollView().Style(style.Height(150), style.NoShrink(true)).Children(func() {
				Box().Style(style.Height(400), style.NoShrink(true))
				Button("Deep")
			})
			Box().Style(style.Height(1000), style.NoShrink(true))
		})
	}, 200, 200)
	tt.Key(0, KeyTab)
	r := box(t, tt, "Deep")
	if !tt.Focused("Deep") || r.Y < 0 || r.Y+r.H > 200 {
		t.Errorf("Tab to a button in a container below the window: it is at %v..%v", r.Y, r.Y+r.H)
	}
}
