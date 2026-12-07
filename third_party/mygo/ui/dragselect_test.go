package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// chosenKeys returns the keys of set, sorted.
func chosenKeys(set *Set[int]) []int {
	k := slices.Clone(set.PeekKeys())
	slices.Sort(k)
	return k
}

func TestListDragSelect(t *testing.T) {
	set := NewSet[int]()
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(1000), self, textRow).RowHeight(20).SelectMany(set).DragSelect()
	}, 300, 408) // rows from y 4, 20 high
	at := func(i int) Point { return Point{100, float32(4 + 20*i + 10)} }
	tt.PressButton(at(2), 0, 1)
	if got := chosenKeys(set); !slices.Equal(got, []int{2}) || l.DragSelecting() {
		t.Fatalf("pressed row 2: chose %v, dragging %v", got, l.DragSelecting())
	}
	tt.MoveTo(at(6))
	if got := chosenKeys(set); !slices.Equal(got, []int{2, 3, 4, 5, 6}) || !l.DragSelecting() {
		t.Fatalf("dragged to row 6: chose %v, dragging %v", got, l.DragSelecting())
	}
	// Back: the rows it leaves are no longer chosen; up past the press,
	// the other way.
	tt.MoveTo(at(4))
	if got := chosenKeys(set); !slices.Equal(got, []int{2, 3, 4}) {
		t.Fatalf("back to row 4: chose %v", got)
	}
	tt.MoveTo(at(0))
	if got := chosenKeys(set); !slices.Equal(got, []int{0, 1, 2}) {
		t.Fatalf("up to row 0: chose %v", got)
	}
	tt.ReleaseButton(at(0), 0)
	if l.DragSelecting() {
		t.Fatal("released: still dragging")
	}
	// With Cmd, the rows chosen stay.
	tt.HoldModifiers(Cmd)
	tt.PressButton(at(8), 0, 1)
	tt.MoveTo(at(10))
	tt.ReleaseButton(at(10), 0)
	tt.HoldModifiers(0)
	if got := chosenKeys(set); !slices.Equal(got, []int{0, 1, 2, 8, 9, 10}) {
		t.Fatalf("Cmd-drag 8 to 10: chose %v", got)
	}
	// Held at the bottom, it scrolls, choosing the rows coming, and the
	// row pressed, scrolled away, keeps the drag.
	tt.PressButton(at(5), 0, 1)
	tt.MoveTo(Point{100, 404})
	for range 60 {
		tt.Advance(16 * time.Millisecond)
	}
	first, last := l.Visible()
	if first < 20 {
		t.Fatalf("held at the bottom: rows %d to %d show", first, last)
	}
	got := chosenKeys(set)
	if got[0] != 5 || got[len(got)-1] < last-2 || len(got) != got[len(got)-1]-4 {
		t.Fatalf("held at the bottom, rows to %d in view: chose %d from %d to %d", last, len(got), got[0], got[len(got)-1])
	}
	tt.ReleaseButton(Point{100, 404}, 0)
	stopped, _ := l.Visible()
	tt.Advance(time.Second)
	if f, _ := l.Visible(); f != stopped {
		t.Errorf("released: scrolled on from %d to %d", stopped, f)
	}
}

func TestListDragSelectOff(t *testing.T) {
	// Without DragSelect a drag chooses the row pressed alone.
	set := NewSet[int]()
	tt := NewTester(func() {
		List(ints(100), self, textRow).RowHeight(20).SelectMany(set)
	}, 300, 408)
	tt.Drag(Point{100, 54}, Point{100, 154})
	if got := chosenKeys(set); !slices.Equal(got, []int{2}) {
		t.Errorf("chose %v", got)
	}
}

// sbDragList is a list of n rows choosing several, with DragSelect, in a
// window 300 square.
func sbDragList(n int) (*Tester, *ListElement[int, int], *Set[int]) {
	set := NewSet[int]()
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(n), self, textRow).SelectMany(set).DragSelect()
	}, 300, 300)
	return tt, l, set
}

// sbAt returns the middle of the element showing s.
func sbAt(t *testing.T, tt *Tester, s string) Point {
	t.Helper()
	r, ok := tt.Find(s)
	if !ok {
		t.Fatalf("no %q", s)
	}
	return r.Center()
}

// Pressing a row and dragging over others chooses the rows between, and
// the release leaves them chosen, though it comes back to the first row.
func TestDragSelectRows(t *testing.T) {
	tt, _, set := sbDragList(20)
	p := sbAt(t, tt, "Row 1")
	y4 := sbAt(t, tt, "Row 4").Y
	tt.Press(p, 0)
	tt.MoveTo(Point{p.X, p.Y + 3})
	tt.MoveTo(Point{p.X, y4})
	sbChosen(t, set, 1, 2, 3, 4)
	y2 := sbAt(t, tt, "Row 2").Y
	tt.MoveTo(Point{p.X, y2})
	tt.Release(Point{p.X, y2})
	sbChosen(t, set, 1, 2)
	// A drag back onto the row pressed does not end as a click on it.
	tt.Press(p, 0)
	tt.MoveTo(Point{p.X, y4})
	tt.MoveTo(p)
	tt.Release(p)
	sbChosen(t, set, 1)
	// Cmd adds the rows dragged over to those chosen.
	tt.Click("Row 9")
	tt.Press(p, Cmd)
	tt.MoveTo(Point{p.X, p.Y + 3})
	y3 := sbAt(t, tt, "Row 3").Y
	tt.MoveTo(Point{p.X, y3})
	tt.Release(Point{p.X, y3})
	sbChosen(t, set, 1, 2, 3, 9)
}

// A drag whose moves and release all come between two frames, as when
// frames are slow, chooses the rows up to where the pointer let go, though
// it moved on since, before the keys that came after it and unless a press
// came after it; so does a drag over a table's cells.
func TestDragSelectBetweenFrames(t *testing.T) {
	tt, _, set := sbDragList(20)
	p := sbAt(t, tt, "Row 1")
	y7, y9 := sbAt(t, tt, "Row 7").Y, sbAt(t, tt, "Row 9").Y
	event := func(kind platform.SurfaceEventKind, y float32) {
		ev := platform.SurfaceEvent{Kind: kind, X: float64(p.X), Y: float64(y)}
		if kind == platform.PointerDown {
			ev.Clicks = 1
		}
		tt.e.event(ev)
	}
	drag := func() {
		event(platform.PointerDown, p.Y)
		event(platform.PointerMove, y7)
		event(platform.PointerUp, y7)
	}
	drag()
	event(platform.PointerMove, y9)
	tt.Frame()
	sbChosen(t, set, 1, 2, 3, 4, 5, 6, 7)
	drag()
	tt.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key(KeyDown)})
	tt.Frame()
	sbChosen(t, set, 8)
	drag()
	event(platform.PointerDown, y9)
	event(platform.PointerUp, y9)
	tt.Frame()
	sbChosen(t, set, 9)

	s := cellTable(8, 3, 0, nil)
	c1, c2 := textBox(s.tt, "r1c1").Center(), textBox(s.tt, "r4c2").Center()
	c3 := textBox(s.tt, "r4c3").Center()
	s.tt.e.event(platform.SurfaceEvent{Kind: platform.PointerDown, X: float64(c1.X), Y: float64(c1.Y), Clicks: 1})
	s.tt.e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(c2.X), Y: float64(c2.Y)})
	s.tt.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: float64(c2.X), Y: float64(c2.Y)})
	s.tt.e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(c3.X), Y: float64(c2.Y)})
	s.tt.Frame()
	s.want(t, "dragged r1c1 to r4c2 and released within a frame", []int{1, 2, 3, 4}, ColumnRange{Cursor: "B", Anchor: "A"}, []string{"A", "B"})
}

// A drag adding to the choice (Cmd) chooses the rows from the one pressed
// to the one under the pointer besides those chosen before, on every
// platform: going back takes out the rows it leaves.
func TestDragSelectAddingShrinksBack(t *testing.T) {
	tt, _, set := sbDragList(20)
	tt.Click("Row 9")
	p := sbAt(t, tt, "Row 1")
	y5, y2 := sbAt(t, tt, "Row 5").Y, sbAt(t, tt, "Row 2").Y
	tt.Press(p, Cmd)
	tt.MoveTo(Point{p.X, p.Y + 3})
	tt.MoveTo(Point{p.X, y5})
	sbChosen(t, set, 1, 2, 3, 4, 5, 9)
	tt.MoveTo(Point{p.X, y2})
	tt.Release(Point{p.X, y2})
	sbChosen(t, set, 1, 2, 9)
}

// Held below the list, the drag scrolls it and goes on choosing, to the
// end, though the row pressed scrolls out of view.
func TestDragSelectScrollsAtEdge(t *testing.T) {
	tt, l, set := sbDragList(200)
	p := sbAt(t, tt, "Row 1")
	tt.Press(p, 0)
	tt.MoveTo(Point{p.X, p.Y + 3})
	tt.MoveTo(Point{p.X, 299})
	for range 400 {
		tt.Advance(16 * time.Millisecond)
	}
	got := chosenKeys(set)
	if !l.DragSelecting() || len(got) != 199 || got[0] != 1 || got[len(got)-1] != 199 {
		t.Fatalf("held at the bottom edge: drag on %v, chose %d rows (%v…%v)", l.DragSelecting(), len(got), got[:min(2, len(got))], got[max(0, len(got)-2):])
	}
	tt.Release(Point{p.X, 299})
}

// In a list shorter than its two edges, a drag held below its middle
// scrolls it down and one held above scrolls it up.
func TestDragSelectShortListScrollsTowardThePointer(t *testing.T) {
	set := NewSet[int]()
	var l *ListElement[int, int]
	tt := NewTester(func() {
		Column().Children(func() {
			l = List(ints(30), self, textRow).SelectMany(set).DragSelect().Style(style.Height(50), style.Grow(-1))
		})
	}, 300, 300)
	place := func() float64 { return l.v.top(l.v.anchor) + l.v.off }
	for _, held := range []struct {
		y    float32
		down bool
	}{{30, true}, {20, false}} {
		l.ScrollBy(float32(100 - place()))
		tt.Frame()
		b := l.Bounds()
		x, from := b.X+20, place()
		tt.Press(Point{x, b.Y + 25}, 0)
		tt.MoveTo(Point{x, b.Y + 25 + 4})
		tt.MoveTo(Point{x, b.Y + held.y})
		tt.Frame()
		if moved := place() - from; held.down && moved <= 0 || !held.down && moved >= 0 {
			t.Errorf("held %v down a list 50 tall: scrolled by %v", held.y, moved)
		}
		tt.Release(Point{x, b.Y + held.y})
	}
}

// DragSelect is off in a list that reorders, whose rows a drag moves
// (porting.md): a drag from a row chooses no rows between.
func TestDragSelectWithReorderIsOff(t *testing.T) {
	set := NewSet[int]()
	var moved []int
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(20), self, textRow).RowHeight(20).SelectMany(set).DragSelect().
			Reorder(func(rows []int, to int) { moved = append(rows, to) })
	}, 300, 300)
	p := sbAt(t, tt, "Row 1")
	y4 := sbAt(t, tt, "Row 4").Y
	tt.Press(p, 0)
	tt.MoveTo(Point{p.X, p.Y + 6})
	tt.MoveTo(Point{p.X, y4})
	if l.DragSelecting() || set.PeekLen() > 1 {
		t.Fatalf("a drag in a list that reorders chose %v, drag selecting %v", chosenKeys(set), l.DragSelecting())
	}
	tt.Release(Point{p.X, y4})
	if len(moved) == 0 {
		t.Errorf("the drag moved no rows")
	}
}

// A press that chose a row but did not end as a click on it, as one
// dragged away, does not swallow the next click on the row; nor does the
// release of one row and the press of another in one frame cross them.
func TestPressChoiceDoesNotSwallowClicks(t *testing.T) {
	tt, _, set := sbDragList(20)
	p := sbAt(t, tt, "Row 3")
	y5 := sbAt(t, tt, "Row 5").Y
	tt.Press(p, 0)
	tt.MoveTo(Point{p.X, p.Y + 6})
	tt.MoveTo(Point{p.X, y5})
	tt.Release(Point{p.X, y5})
	sbChosen(t, set, 3, 4, 5)
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerDown, X: float64(p.X), Y: float64(p.Y), Clicks: 1})
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: float64(p.X), Y: float64(p.Y)})
	tt.Frame()
	sbChosen(t, set, 3)

	y1, y7 := sbAt(t, tt, "Row 1").Y, sbAt(t, tt, "Row 7").Y
	tt.Press(Point{p.X, y7}, 0)
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: float64(p.X), Y: float64(y7)})
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerDown, X: float64(p.X), Y: float64(y1), Clicks: 1})
	tt.Frame()
	tt.Release(Point{p.X, y1})
	sbChosen(t, set, 1)
}

// A Shift-press extends the choice, and a drag from it goes on extending
// from where the choice began rather than starting again from the row.
func TestShiftPressDragExtends(t *testing.T) {
	tt, _, set := sbDragList(20)
	tt.Click("Row 2")
	p := sbAt(t, tt, "Row 5")
	y6 := sbAt(t, tt, "Row 6").Y
	tt.Press(p, Shift)
	tt.MoveTo(Point{p.X, p.Y + 6})
	tt.MoveTo(Point{p.X, y6})
	sbChosen(t, set, 2, 3, 4, 5, 6)
	tt.Release(Point{p.X, y6})
	sbChosen(t, set, 2, 3, 4, 5, 6)
}

// DragSelecting reports a drag choosing rows while the pointer is held,
// for work to put off until it ends, and not from the release on.
func TestDragSelecting(t *testing.T) {
	tt, l, _ := sbDragList(20)
	if l.DragSelecting() {
		t.Fatal("drag selecting before any press")
	}
	p := sbAt(t, tt, "Row 1")
	y4 := sbAt(t, tt, "Row 4").Y
	tt.Press(p, 0)
	if l.DragSelecting() {
		t.Fatal("drag selecting on a press that has not moved")
	}
	tt.MoveTo(Point{p.X, p.Y + 6})
	tt.MoveTo(Point{p.X, y4})
	if !l.DragSelecting() {
		t.Fatal("not drag selecting while dragging Row 1 to Row 4")
	}
	tt.Release(Point{p.X, y4})
	if l.DragSelecting() {
		t.Fatal("drag selecting after the release")
	}
}

// A list running under a bar floating over its end, which its scroll
// bars keep clear of (ScrollbarInsets), scrolls as a drag choosing rows
// nears the bar, not only once it reaches the list's own edge.
func TestDragSelectScrollsAboveBar(t *testing.T) {
	set := NewSet[int]()
	var l *ListElement[int, int]
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			l = List(ints(200), self, textRow).SelectMany(set).DragSelect().
				Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, 0, 84))
			l.ScrollbarInsets(style.Pad(0, 0, 84, 0))
			Box().Style(style.Position(style.Absolute), style.Left(0), style.Bottom(0), style.Width(300), style.Height(84), style.Background(style.Hex("#000")))
		})
	}, 300, 300)
	p := sbAt(t, tt, "Row 1")
	tt.Press(p, 0)
	tt.MoveTo(Point{p.X, p.Y + 3})
	tt.MoveTo(Point{p.X, 300 - 84 - 8})
	tt.Advance(16 * time.Millisecond)
	if f, _ := l.Visible(); f == 0 && l.v.off <= 0 {
		t.Errorf("held just above the bar: did not scroll")
	}
	tt.Release(Point{p.X, 300 - 84 - 8})
}

// In a list with DragSelect, and a table choosing cells, a press on a row
// or a cell not chosen chooses it as the pointer goes down; a press on one
// chosen waits for the release, which keeps a drag of the choice.
func TestPressChoosesInDragAndCellLists(t *testing.T) {
	tt, _, set := sbDragList(20)
	p := sbAt(t, tt, "Row 3")
	tt.Press(p, 0)
	sbChosen(t, set, 3)
	tt.Release(p)
	sbChosen(t, set, 3)
	p5 := sbAt(t, tt, "Row 5")
	tt.Press(p5, Cmd)
	sbChosen(t, set, 3, 5)
	tt.HoldModifiers(Cmd)
	tt.Release(p5)
	tt.HoldModifiers(0)
	sbChosen(t, set, 3, 5)
	tt.Press(p, 0)
	if got := chosenKeys(set); !slices.Equal(got, []int{3, 5}) {
		t.Fatalf("DragSelect: a press on chosen Row 3 changed the choice before the release: %v", got)
	}
	tt.Release(p)
	sbChosen(t, set, 3)
	// A drag from a row chosen among others chooses from it, alone.
	tt.Press(p5, Cmd)
	tt.HoldModifiers(Cmd)
	tt.Release(p5)
	tt.HoldModifiers(0)
	tt.Press(p, 0)
	p4 := sbAt(t, tt, "Row 4")
	tt.MoveTo(Point{p.X, p.Y + 3})
	tt.MoveTo(p4)
	sbChosen(t, set, 3, 4)
	tt.Release(p4)
	sbChosen(t, set, 3, 4)

	s := cellTable(8, 3, 0, nil)
	c := textBox(s.tt, "r4c2").Center()
	s.tt.Press(c, 0)
	s.want(t, "CellSelect: press on r4c2", []int{4}, ColumnRange{Cursor: "B", Anchor: "B"}, []string{"B"})
	s.tt.Release(c)
}

// A drag chooses the rows under the pointer as the list shows them, moved
// by a pose of an element around it.
func TestDragSelectUnderTransform(t *testing.T) {
	set := NewSet[int]()
	tt := NewTester(func() {
		Box().Style(style.Grow(1), style.Width(style.Fill), style.Y(-40)).Children(func() {
			List(ints(20), self, textRow).SelectMany(set).DragSelect()
		})
	}, 300, 400)
	p := sbAt(t, tt, "Row 2")
	y5 := sbAt(t, tt, "Row 5").Y
	tt.Press(p, 0)
	tt.MoveTo(Point{p.X, p.Y + 6})
	tt.MoveTo(Point{p.X, y5})
	tt.Release(Point{p.X, y5})
	sbChosen(t, set, 2, 3, 4, 5)
}
