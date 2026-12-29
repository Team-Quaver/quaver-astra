package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// posedTester makes view in a box of 400×300 at the window's corner with
// pose, and returns where the pose shows a rectangle of the box as it is
// laid out.
func posedTester(pose style.Attr, view func()) (*Tester, func(Rect) Rect) {
	var box Element
	tt := NewTester(func() {
		box = Column().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(400), style.Height(300), style.Align(style.Start), pose)
		box.Children(view)
	}, 1000, 800)
	tt.Frame()
	return tt, func(r Rect) Rect { return tt.e.posedRect(box.id, r) }
}

// reorderPoses are poses an app gives what is around a list.
var reorderPoses = map[string]style.Attr{
	"in place": style.Of(),
	"moved":    style.Of(style.X(250), style.Y(40)),
	"larger":   style.Of(style.Scale(1.5), style.X(150), style.Y(100)),
	"smaller":  style.Scale(0.5),
	"turned":   style.Of(style.Rotate(90), style.X(200), style.Y(200)),
}

// Rows, items and tabs dropped in an element that is moved, scaled or
// turned go where the pointer shows them, as out of one, as does the line
// that shows the place, and the copy dragged stays under the pointer where
// it was pressed.
func TestReorderUnderPoses(t *testing.T) {
	moved := ""
	note := func(rows []int, to int) { moved = fmt.Sprint(rows, to) }
	names := []string{"a", "b", "c", "d", "e", "f"}
	for _, c := range []struct {
		name     string
		view     func()
		from, to Point
		want     string
		// line is where the line shows, as laid out.
		line Rect
	}{
		{"a row", func() {
			List(ints(6), self, func(i int, r ListRow) { mark() }).RowHeight(30).Reorder(note).
				Style(style.Width(200), style.Height(200), style.NoShrink(true))
		}, Point{50, 15}, Point{50, 100}, "[0] 3", Rect{0, 89, 200, 2}},
		{"a row above the list", func() {
			Box().Style(style.Height(60), style.NoShrink(true))
			List(ints(6), self, func(i int, r ListRow) { mark() }).RowHeight(30).Reorder(note).
				Style(style.Width(200), style.Height(200), style.NoShrink(true))
		}, Point{150, 135}, Point{150, 30}, "[2] 0", Rect{}},
		{"an item", func() {
			GridView(ints(6), self, func(i int, r ListRow) { mark() }).CellSize(100, 50).Reorder(note).
				Style(style.Width(332), style.Height(200), style.NoShrink(true))
		}, Point{50, 25}, Point{200, 30}, "[0] 2", Rect{219, 12, 2, 42}},
		{"a tab", func() {
			tabs := TabsBase(NewSignal(0))
			tabs.Reorder(func(from, to int) { note([]int{from}, to) })
			tabs.List.Style(style.Direction(style.Horizontal)).Children(func() {
				for _, s := range names {
					tabs.Tab().Label(s).Style(style.Width(60), style.Height(30), style.NoShrink(true)).Children(mark)
				}
			})
		}, Point{30, 15}, Point{170, 15}, "[0] 3", Rect{179, 4, 2, 22}},
	} {
		for name, pose := range reorderPoses {
			t.Run(c.name+"/"+name, func(t *testing.T) {
				moved = ""
				tt, shown := posedTester(pose, c.view)
				at := func(p Point) Point {
					r := shown(Rect{p.X, p.Y, 0, 0})
					return Point{r.X, r.Y}
				}
				// has reports whether the frame paints r, to the pixel.
				has := func(r Rect) bool {
					near := func(a, b float32) bool { return abs32(a-b) <= 1 }
					for _, op := range tt.scene().Ops {
						if o := op.Rect; near(o.X, r.X) && near(o.Y, r.Y) && near(o.W, r.W) && near(o.H, r.H) {
							return true
						}
					}
					return false
				}
				mark := markIn(tt, c.from)
				tt.Press(at(c.from), 0)
				tt.MoveTo(at(Point{(c.from.X + c.to.X) / 2, (c.from.Y + c.to.Y) / 2}))
				tt.MoveTo(at(c.to))
				tt.Frame()
				if c.line != (Rect{}) && !has(shown(c.line)) {
					t.Errorf("no line at %v", shown(c.line))
				}
				p := at(c.to)
				if copied := (Rect{p.X + mark.X, p.Y + mark.Y, mark.W, mark.H}); !has(copied) {
					t.Errorf("no copy under the pointer, at %v", copied)
				}
				tt.Release(p)
				if moved != c.want {
					t.Errorf("moved %q, want %q", moved, c.want)
				}
			})
		}
	}
}

// mark is what the rows of TestReorderUnderPoses show, of a size nothing
// else has.
func mark() {
	Box().Style(style.Width(17), style.Height(13), style.Background(style.RGB(200, 30, 30)))
}

// markIn returns the box of the mark of the row, item or tab at p, as laid
// out, from p.
func markIn(tt *Tester, p Point) Rect {
	for id := range tt.e.nodes {
		n := &tt.e.nodes[id]
		if id == 0 || n.flags&flagRemoved != 0 || n.w != 17 || n.h != 13 {
			continue
		}
		if r := tt.e.absRect(n.parent); r.Contains(p) {
			m := tt.e.absRect(nodeID(id))
			return Rect{m.X - p.X, m.Y - p.Y, m.W, m.H}
		}
	}
	return Rect{}
}

// A value, rows reordered and a text selected scroll what they are dragged
// in near its edges where it shows, moved, scaled or turned, and not where
// it would be out of the pose.
func TestEdgeScrollUnderPoses(t *testing.T) {
	var scrolled func() float32
	tall := func(children func()) func() {
		return func() {
			el := ScrollView().Style(style.Width(200), style.Height(200), style.NoShrink(true))
			el.Children(func() {
				children()
				Box().Style(style.Height(1000), style.NoShrink(true))
			})
			scrolled = func() float32 { return el.c.e.ext[el.id].scroll.scrollY }
		}
	}
	for what, view := range map[string]func(){
		"a value": tall(func() { Box().Style(style.Height(100), style.NoShrink(true)).Drag("value") }),
		"rows": func() {
			l := List(ints(50), self, func(i int, r ListRow) { Textf("%d", i) }).RowHeight(20).Reorder(func([]int, int) {})
			l.Style(style.Width(200), style.Height(200), style.NoShrink(true))
			scrolled = func() float32 { _, y := barOffsets(l.c.e.ext[l.id]); return y }
		},
		"a text": tall(func() { Text("some words to select").Selectable() }),
	} {
		for name, pose := range reorderPoses {
			t.Run(what+"/"+name, func(t *testing.T) {
				// dragged returns how far it scrolled with the pointer held
				// at to.
				dragged := func(to Point) float32 {
					tt, shown := posedTester(pose, view)
					at := func(p Point) Point {
						r := shown(Rect{p.X, p.Y, 0, 0})
						return Point{r.X, r.Y}
					}
					tt.Press(at(Point{10, 8}), 0)
					tt.MoveTo(at(Point{30, 60}))
					tt.MoveTo(at(to))
					for range 10 {
						tt.Advance(16 * time.Millisecond)
					}
					y := scrolled()
					tt.Release(at(to))
					return y
				}
				if y := dragged(Point{50, 100}); y != 0 {
					t.Errorf("held in the middle, it scrolled to %v", y)
				}
				if y := dragged(Point{50, 196}); y <= 0 {
					t.Error("held near its bottom, it did not scroll")
				}
			})
		}
	}
}

// A draggable element with a pose of its own keeps its copy under the
// pointer where it was pressed, even inside a moved ancestor.
func TestDragCopySelfPosed(t *testing.T) {
	for parentName, parentPose := range map[string]style.Attr{
		"in place": style.Of(),
		"moved":    style.Of(style.X(80), style.Y(20)),
	} {
		for name, pose := range reorderPoses {
			t.Run(parentName+"/"+name, func(t *testing.T) {
				var item Element
				tt := NewTester(func() {
					Column().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(400), style.Height(300), parentPose).Children(func() {
						item = Box().Style(style.Width(100), style.Height(40), style.Background(style.RGB(200, 30, 30)), pose).Drag("value")
					})
				}, 1000, 800)
				tt.Frame()
				shown := tt.e.shownBox(item.id)
				from := Point{shown.X + shown.W/4, shown.Y + shown.H/4}
				to := Point{from.X + 40, from.Y + 25}
				tt.Press(from, 0)
				tt.MoveTo(Point{(from.X + to.X) / 2, (from.Y + to.Y) / 2})
				tt.MoveTo(to)
				tt.Frame()
				want := Rect{shown.X + 40, shown.Y + 25, shown.W, shown.H}
				near := func(a, b float32) bool { return abs32(a-b) <= 1 }
				found := false
				for _, op := range tt.scene().Ops {
					b := op.Rect
					if op.Transform.Set {
						b = op.Transform.Bounds(b)
					}
					if near(b.X, want.X) && near(b.Y, want.Y) && near(b.W, want.W) && near(b.H, want.H) {
						found = true
						break
					}
				}
				tt.Release(to)
				if !found {
					t.Errorf("no copy at %v", want)
				}
			})
		}
	}
}
