package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

// The thumb of a scroll bar follows the pointer, and a press on its track
// pages, where the bar shows in an element that is moved, scaled or
// turned, as they do out of one.
func TestScrollbarUnderPoses(t *testing.T) {
	const lines = 200
	offset := func(el Element) func() [2]float32 {
		return func() [2]float32 { x := el.c.e.ext[el.id]; return [2]float32{x.scroll.scrollX, x.scroll.scrollY} }
	}
	// Each makes what scrolls, 200×200, and returns its offsets.
	views := map[string]func() func() [2]float32{
		"scroll view": func() func() [2]float32 {
			el := ScrollView().Style(style.Width(200), style.Height(200), style.NoShrink(true))
			el.Children(func() { Box().Style(style.Height(1000), style.NoShrink(true)) })
			return offset(el)
		},
		"sideways": func() func() [2]float32 {
			el := Row().Style(style.Overflow(style.ScrollX), style.Width(200), style.Height(200), style.NoShrink(true))
			el.Children(func() { Box().Style(style.Width(1000), style.Height(50), style.NoShrink(true)) })
			return offset(el)
		},
		"list": func() func() [2]float32 {
			l := List(ints(lines), self, func(i int, r ListRow) { Textf("%d", i) }).RowHeight(20)
			l.Style(style.Width(200), style.Height(200), style.NoShrink(true))
			return func() [2]float32 { x, y := barOffsets(l.c.e.ext[l.id]); return [2]float32{x, y} }
		},
		"text area": func() func() [2]float32 {
			el := TextArea(NewSignal(strings.Repeat("line\n", lines)))
			el.Style(style.Width(200), style.Height(200), style.NoShrink(true))
			return func() [2]float32 { return [2]float32{el.ed.scrollX, el.ed.scrollY} }
		},
	}
	// drag presses the bar at from, moves to to and lets go, in a box with
	// pose, and returns the offsets then. The points are where the bar is
	// laid out.
	drag := func(view func() func() [2]float32, pose style.Attr, from, to Point) [2]float32 {
		var box Element
		var at func() [2]float32
		tt := NewTester(func() {
			box = Column().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(400), style.Height(300), style.Align(style.Start), pose)
			box.Children(func() { at = view() })
		}, 1000, 800)
		tt.Frame()
		shown := func(p Point) Point {
			r := tt.e.posedRect(box.id, Rect{p.X, p.Y, 0, 0})
			return Point{r.X, r.Y}
		}
		tt.MoveTo(shown(Point{100, 100}))
		tt.Frame()
		tt.Press(shown(from), 0)
		tt.MoveTo(shown(Point{(from.X + to.X) / 2, (from.Y + to.Y) / 2}))
		tt.MoveTo(shown(to))
		tt.Release(shown(to))
		tt.Frame()
		return at()
	}
	for name, view := range views {
		thumb, along, track := Point{194, 10}, Point{194, 60}, Point{194, 180}
		if name == "sideways" {
			thumb, along, track = Point{10, 194}, Point{60, 194}, Point{180, 194}
		}
		none := style.Of()
		dragged, paged := drag(view, none, thumb, along), drag(view, none, track, track)
		if dragged == [2]float32{} || paged == [2]float32{} || dragged == paged {
			t.Fatalf("%s: dragged to %v and paged to %v in place", name, dragged, paged)
		}
		for what, pose := range map[string]style.Attr{
			"moved":   style.Of(style.X(250), style.Y(40)),
			"larger":  style.Of(style.Scale(1.5), style.X(150), style.Y(100)),
			"smaller": style.Scale(0.5),
			"turned":  style.Of(style.Rotate(90), style.X(200), style.Y(200)),
		} {
			near := func(what string, got, want [2]float32) {
				t.Helper()
				if abs32(got[0]-want[0]) > 0.5 || abs32(got[1]-want[1]) > 0.5 {
					t.Errorf("%s: %v, want %v as in place", what, got, want)
				}
			}
			near(name+" "+what+", its thumb dragged", drag(view, pose, thumb, along), dragged)
			near(name+" "+what+", its track pressed", drag(view, pose, track, track), paged)
		}
	}
}
