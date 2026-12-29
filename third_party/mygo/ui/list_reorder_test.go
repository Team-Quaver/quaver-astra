package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// reorderTester shows a list of the letters a to f, reordered by
// dragging, with the moves it made.
func reorderTester(t *testing.T, many bool, anim bool) (*Tester, *Signal[[]string], *[][]int, *Set[string]) {
	t.Helper()
	items := NewSignalFunc([]string{"a", "b", "c", "d", "e", "f"}, nil)
	var moves [][]int
	set := NewSet[string]()
	tt := NewTester(func() {
		l := List(items, func(s string) string { return s }, func(s string, r ListRow) {
			Text(s)
		}).RowHeight(30)
		if many {
			l.SelectMany(set)
		}
		if anim {
			l.MoveAnimation(Animation{Duration: 200 * time.Millisecond})
		}
		l.Reorder(func(rows []int, to int) {
			moves = append(moves, append(slices.Clone(rows), to))
			items.Set(MoveItems(items.Peek(), rows, to))
		})
	}, 300, 400)
	return tt, items, &moves, set
}

func TestListReorder(t *testing.T) {
	tt, items, moves, _ := reorderTester(t, false, false)
	b, d := textBox(tt, "b"), textBox(tt, "d")
	rb, rd := tt.e.absRect(rowNodeOf(tt, "b")), tt.e.absRect(rowNodeOf(tt, "d"))
	// b below d's middle: before e.
	tt.Drag(b.Center(), Point{d.X, rd.Y + rd.H - 2})
	if len(*moves) != 1 || !slices.Equal((*moves)[0], []int{1, 4}) || !slices.Equal(items.Peek(), []string{"a", "c", "d", "b", "e", "f"}) {
		t.Fatalf("moves %v, items %q", *moves, items.Peek())
	}
	// Dropped where it is, nothing moves.
	f := textBox(tt, "f")
	tt.Drag(f.Center(), Point{f.X, f.Y + f.H/2 + 6})
	// Above the first row's middle: first.
	e := textBox(tt, "e")
	tt.Drag(e.Center(), Point{e.X, rb.Y - 30 + 4})
	if len(*moves) != 2 || !slices.Equal((*moves)[1], []int{4, 0}) || !slices.Equal(items.Peek(), []string{"e", "a", "c", "d", "b", "f"}) {
		t.Fatalf("moves %v, items %q", *moves, items.Peek())
	}
	// Escape gives it up.
	a := textBox(tt, "a")
	tt.Press(a.Center(), 0)
	tt.MoveTo(Point{a.X, a.Y + 80})
	if tt.e.gesture.(*dragger).active == nil {
		t.Fatal("no drag")
	}
	// Where the rows would go shows as a line.
	if !paints(tt, func(op sceneOp) bool { return op.H == 2 && op.W > 200 }) {
		t.Error("no line shows where the row goes")
	}
	tt.Key(0, KeyEscape)
	tt.Release(Point{a.X, a.Y + 80})
	if len(*moves) != 2 {
		t.Errorf("moves %v after Escape", *moves)
	}
}

func TestListReorderDragMissed(t *testing.T) {
	for _, at := range []Point{{50, -20}, {50, 400}, {50, 450}, {-20, 60}, {320, 60}, {50, 300}, {50, 5}} {
		for _, handler := range []bool{true, false} {
			t.Run(fmt.Sprint(at, handler), func(t *testing.T) {
				items := NewSignalFunc([]string{"a", "b", "c"}, nil)
				var moved []int
				var missed []Point
				tt := NewTester(func() {
					List(items, func(s string) string { return s }, func(s string, r ListRow) {
						if handler {
							r.Element().OnDragMissed(func(p Point) { missed = append(missed, p) })
						}
						Text(s)
					}).RowHeight(30).Style(style.Width(200), style.Height(180)).Reorder(func(rows []int, to int) { moved = append(moved, to) })
				}, 300, 400)
				tt.Press(textBox(tt, "b").Center(), 0)
				tt.MoveTo(Point{50, 55})
				tt.MoveTo(at)
				tt.Release(at)
				t.Logf("to=%v missed=%v", moved, missed)
				if handler && (at.X < 0 || at.X >= 300 || at.Y < 0 || at.Y >= 400) && (len(moved) != 0 || len(missed) != 1 || missed[0] != at) {
					t.Error("expected one outside miss")
				}
				if at.X == 50 && (!handler || (at.Y >= 0 && at.Y < 400)) {
					want := 3
					if at.Y < 15 {
						want = 0
					}
					if len(moved) != 1 || moved[0] != want || len(missed) != 0 {
						t.Error("expected edge reorder")
					}
				}
			})
		}
	}
}

func TestListReorderDragMissedAfterScroll(t *testing.T) {
	for _, side := range []bool{true, false} {
		var moved []int
		var missed []int
		var list *ListElement[int, int]
		tt := NewTester(func() {
			list = List(ints(100), self, func(i int, r ListRow) {
				r.Element().OnDragMissed(func(p Point) { missed = append(missed, i) })
				Text(fmt.Sprint("row ", i))
			}).RowHeight(30).Style(style.Width(200), style.Height(180)).Reorder(func(rows []int, to int) { moved = append(moved, to) })
		}, 300, 400)
		tt.Press(textBox(tt, "row 1").Center(), 0)
		tt.MoveTo(Point{50, 179})
		for range 90 {
			tt.Frame()
		}
		first, last := list.Visible()
		if first <= 1 {
			t.Fatal("source row did not scroll away")
		}
		at := Point{50, 450}
		if side {
			at = Point{-20, 90}
		}
		tt.MoveTo(at)
		tt.Release(at)
		t.Logf("at=%v visible=%d..%d moved=%v missed=%v", at, first, last, moved, missed)
		if len(missed) != 1 || missed[0] != 1 || len(moved) != 0 {
			t.Error("lost tear off")
		}
	}
}

func TestListReorderChosenRows(t *testing.T) {
	tt, items, moves, set := reorderTester(t, true, false)
	tt.Click("c")
	clickWith(tt, "e", Cmd)
	// The rows chosen move together, and the press on one keeps them.
	e, a := textBox(tt, "e"), textBox(tt, "a")
	tt.Press(e.Center(), 0)
	tt.MoveTo(Point{a.X, a.Y + 2})
	// A badge counts them.
	// 18 high, a pixel more where its edges fall between pixels.
	if !paints(tt, func(op sceneOp) bool { return op.H >= 18 && op.H <= 19 && op.W >= 18 && op.W < 30 }) {
		t.Error("no badge counts the rows dragged")
	}
	tt.Release(Point{a.X, a.Y + 2})
	if len(*moves) != 1 || !slices.Equal((*moves)[0], []int{2, 4, 0}) || !slices.Equal(items.Peek(), []string{"c", "e", "a", "b", "d", "f"}) {
		t.Fatalf("moves %v, items %q", *moves, items.Peek())
	}
	if set.PeekLen() != 2 {
		t.Errorf("chosen %v after the drag", set.PeekKeys())
	}
	// A click on one of them chooses it alone, as it is released.
	tt.Click("e")
	if got := set.PeekKeys(); !slices.Equal(got, []string{"e"}) {
		t.Errorf("chosen %v after a click", got)
	}
}

// TestListReorderItemsChanged changes the items while rows are dragged, as
// a sync does: the rows dragged move, wherever they are by then, and
// nothing does once they are gone.
func TestListReorderItemsChanged(t *testing.T) {
	for _, c := range []struct {
		name   string
		chosen []string
		now    string
		moves  [][]int
		items  string
	}{
		{"more before", nil, "xyabcdef", [][]int{{5, 0}}, "dxyabcef"},
		{"fewer before", nil, "cdef", [][]int{{1, 0}}, "dcef"},
		{"fewer than its place", nil, "ad", [][]int{{1, 0}}, "da"},
		{"another order", nil, "fedcba", [][]int{{2, 0}}, "dfecba"},
		{"first already", nil, "dabcef", nil, "dabcef"},
		{"gone", nil, "abcef", nil, "abcef"},
		{"chosen", []string{"b", "d"}, "xdeb", [][]int{{1, 3, 0}}, "dbxe"},
		{"one chosen gone", []string{"b", "d"}, "xacd", [][]int{{3, 0}}, "dxac"},
		{"all chosen gone", []string{"b", "d"}, "xac", nil, "xac"},
	} {
		t.Run(c.name, func(t *testing.T) {
			tt, items, moves, set := reorderTester(t, c.chosen != nil, false)
			for _, k := range c.chosen {
				set.Add(k)
			}
			tt.Frame()
			a, d := textBox(tt, "a"), textBox(tt, "d")
			tt.Press(d.Center(), 0)
			tt.MoveTo(Point{a.X, a.Y + 2})
			items.Set(strings.Split(c.now, ""))
			tt.Frame()
			tt.Release(Point{a.X, a.Y + 2})
			if got := strings.Join(items.Peek(), ""); !slices.EqualFunc(*moves, c.moves, slices.Equal) || got != c.items {
				t.Errorf("moves %v, items %q; want %v, %q", *moves, got, c.moves, c.items)
			}
		})
	}
}

// TestListDragItemsChangedAfterPress changes the items between the press
// on a row and the move that drags it, before the list lays them out: the
// row pressed is dragged, to reorder (Reorder) or out (DragRows), and none
// is when it is gone.
func TestListDragItemsChangedAfterPress(t *testing.T) {
	for _, c := range []struct {
		now     string
		moves   [][]int
		dragged [][]int
	}{
		{"xyabcdef", [][]int{{5, 0}}, [][]int{{5}}},
		{"abcef", nil, nil},
	} {
		tt, items, moves, _ := reorderTester(t, false, false)
		a, d := textBox(tt, "a"), textBox(tt, "d")
		tt.Press(d.Center(), 0)
		items.Set(strings.Split(c.now, ""))
		tt.MoveTo(Point{a.X, a.Y + 2})
		tt.Release(Point{a.X, a.Y + 2})
		if !slices.EqualFunc(*moves, c.moves, slices.Equal) {
			t.Errorf("%s: moves %v, want %v", c.now, *moves, c.moves)
		}

		var dragged [][]int
		items = NewSignalFunc(strings.Split("abcdef", ""), nil)
		tt = NewTester(func() {
			List(items, func(s string) string { return s }, func(s string, _ ListRow) { Text(s) }).RowHeight(30).
				DragRows(func(rows []int) any {
					dragged = append(dragged, slices.Clone(rows))
					return "rows"
				})
		}, 300, 400)
		d = textBox(tt, "d")
		tt.Press(d.Center(), 0)
		items.Set(strings.Split(c.now, ""))
		tt.MoveTo(Point{a.X, a.Y + 2})
		tt.Release(Point{a.X, a.Y + 2})
		if !slices.EqualFunc(dragged, c.dragged, slices.Equal) {
			t.Errorf("%s: dragged out %v, want %v", c.now, dragged, c.dragged)
		}
	}
}

func TestListReorderGlides(t *testing.T) {
	tt, items, _, _ := reorderTester(t, false, true)
	b := textBox(tt, "b")
	d := tt.e.absRect(rowNodeOf(tt, "d"))
	before := tt.Stats()
	tt.Drag(b.Center(), Point{b.X, d.Y + d.H - 2})
	if !slices.Equal(items.Peek(), []string{"a", "c", "d", "b", "e", "f"}) {
		t.Fatalf("items %q", items.Peek())
	}
	// c and d glide up from where they showed; b down.
	c := rowNodeOf(tt, "c")
	if y := tt.e.shownBox(c).Y; y <= tt.e.absRect(c).Y {
		t.Errorf("c shows at %v, laid out at %v", y, tt.e.absRect(c).Y)
	}
	s := tt.Stats()
	s.Made -= before.Made
	s.Shaped -= before.Shaped
	tt.Advance(time.Second)
	if y := tt.e.shownBox(c).Y; y != tt.e.absRect(c).Y {
		t.Errorf("c rests at %v, laid out at %v", y, tt.e.absRect(c).Y)
	}
	// The drop made no row anew, and laid out only the list's rows.
	if s.Made > 0 || s.Shaped > 0 {
		t.Errorf("the drop made %d nodes, shaped %d", s.Made, s.Shaped)
	}
	// Scrolling glides nothing.
	tt.Resize(300, 60)
	tt.Scroll(Point{100, 30}, 0, 30)
	if len(tt.e.moving) > 0 {
		t.Errorf("%d nodes glide as the list scrolls", len(tt.e.moving))
	}
}

func TestListReorderScrolls(t *testing.T) {
	items := NewSignalFunc(make([]string, 40), nil)
	for i := range items.Peek() {
		items.Peek()[i] = fmt.Sprint("Row ", i)
	}
	var moves [][]int
	tt := NewTester(func() {
		List(items, func(s string) string { return s }, func(s string, r ListRow) { Text(s) }).
			RowHeight(30).Style(style.Height(200)).
			Reorder(func(rows []int, to int) { moves = append(moves, append(slices.Clone(rows), to)) })
	}, 300, 400)
	r := textBox(tt, "Row 1")
	list := tt.e.absRect(tt.e.n(rowNodeOf(tt, "Row 1")).parent)
	tt.Press(r.Center(), 0)
	// Near the bottom, the list scrolls as long as the pointer stays.
	tt.MoveTo(Point{r.X, list.Y + list.H - 2})
	for range 30 {
		tt.Frame()
	}
	first, _ := visible(tt)
	if first < 10 {
		t.Fatalf("the list scrolled to row %d", first)
	}
	tt.Release(Point{r.X, list.Y + list.H - 2})
	if len(moves) != 1 || moves[0][0] != 1 || moves[0][1] < 15 {
		t.Errorf("moves %v", moves)
	}
	// Once dropped, it stops.
	was, _ := visible(tt)
	for range 10 {
		tt.Frame()
	}
	if now, _ := visible(tt); now != was {
		t.Errorf("the list scrolled from %d to %d after the drop", was, now)
	}
}

func TestMoveItems(t *testing.T) {
	in := []int{0, 1, 2, 3, 4, 5}
	for _, c := range []struct {
		rows []int
		to   int
		want []int
	}{
		{[]int{1}, 4, []int{0, 2, 3, 1, 4, 5}},
		{[]int{4}, 0, []int{4, 0, 1, 2, 3, 5}},
		{[]int{1, 3}, 6, []int{0, 2, 4, 5, 1, 3}},
		{[]int{2, 4}, 3, []int{0, 1, 2, 4, 3, 5}},
	} {
		if got := MoveItems(in, c.rows, c.to); !slices.Equal(got, c.want) {
			t.Errorf("MoveItems(%v, %d) = %v, want %v", c.rows, c.to, got, c.want)
		}
	}
}

// rowNodeOf returns the row node of a virtual container holding the text
// s.
func rowNodeOf(tt *Tester, s string) nodeID {
	id := tt.find(s)
	for id != 0 && tt.e.n(tt.e.n(id).parent).flags&flagVirtual == 0 {
		id = tt.e.n(id).parent
	}
	return id
}

// visible returns the rows the virtual container of the window shows.
func visible(tt *Tester) (int, int) {
	for id := range tt.e.nodes {
		if x := tt.e.ext[nodeID(id)]; x != nil && x.scroll.virt != nil {
			if v, ok := x.scroll.virt.(*virtual[string, string]); ok {
				return v.first, v.last
			}
		}
	}
	return -1, -1
}

type sceneOp = struct{ W, H float32 }

// paints reports whether the last frame painted a rectangle that ok
// takes, in DIPs.
func paints(tt *Tester, ok func(sceneOp) bool) bool {
	for _, op := range tt.scene().Ops {
		if ok(sceneOp{op.Rect.W / tt.e.scale, op.Rect.H / tt.e.scale}) {
			return true
		}
	}
	return false
}

// A finger reorders a list's rows once it held one: moving sooner
// scrolls, as ItemTouchHelper's long press drag.
func TestListReorderFinger(t *testing.T) {
	tt, items, moves, _ := reorderTester(t, false, false)
	tt.e.enableTouch()
	tt.Frame()
	b, d := textBox(tt, "b"), textBox(tt, "d")
	rd := tt.e.absRect(rowNodeOf(tt, "d"))
	tt.FingerDown(b.Center())
	tt.Advance(600 * time.Millisecond)
	to := Point{d.X, rd.Y + rd.H - 2}
	for i := 1; i <= 4; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{b.Center().X, b.Center().Y + (to.Y-b.Center().Y)*float32(i)/4})
	}
	tt.FingerUp(Point{b.Center().X, to.Y})
	if len(*moves) != 1 || !slices.Equal((*moves)[0], []int{1, 4}) || !slices.Equal(items.Peek(), []string{"a", "c", "d", "b", "e", "f"}) {
		t.Fatalf("moves %v, items %q", *moves, items.Peek())
	}
}

// Holding a List.Reorder drag near the top or bottom edge sleeps once the
// list cannot scroll further (a short non-scrollable list, or a long list
// scrolled to its end), and moving back out of the edge zone cancels the
// edge-scroll timer immediately.
func TestListReorderEdgeDragSleeps(t *testing.T) {
	t.Run("short list at top edge", func(t *testing.T) {
		tt, _, _, _ := reorderTester(t, false, false)
		b := textBox(tt, "b")
		tt.Press(b.Center(), 0)
		tt.MoveTo(Point{b.X, 10}) // inside top reorderEdge (24 DIPs)
		tt.Advance(2 * time.Second)
		if tt.FrameRequested() || tt.Animating() {
			t.Error("a reorder drag held at the top of a short list asks for a frame")
		}
		if d, ok := tt.NextTimer(); ok {
			t.Errorf("a reorder drag held at the top of a short list sets a timer, due in %v", d)
		}
		tt.Release(Point{b.X, 10})
	})

	t.Run("scrollable list reaches bottom and top", func(t *testing.T) {
		items := NewSignalFunc(make([]string, 20), nil)
		for i := range items.Peek() {
			items.Peek()[i] = fmt.Sprint("Row ", i)
		}
		tt := NewTester(func() {
			List(items, func(s string) string { return s }, func(s string, _ ListRow) { Text(s) }).
				RowHeight(30).Style(style.Height(200)).
				Reorder(func([]int, int) {})
		}, 300, 400)
		r := textBox(tt, "Row 1")
		list := tt.e.absRect(tt.e.n(rowNodeOf(tt, "Row 1")).parent)
		tt.Press(r.Center(), 0)

		// Drag near the bottom edge until it reaches the end, then hold still.
		bottom := Point{r.X, list.Y + list.H - 2}
		tt.MoveTo(bottom)
		tt.Advance(4 * time.Second)
		if _, last := visible(tt); last < 19 {
			t.Fatalf("list did not reach the bottom: last=%d", last)
		}
		if tt.FrameRequested() || tt.Animating() {
			t.Error("a reorder drag held at the bottom end asks for a frame")
		}
		if d, ok := tt.NextTimer(); ok {
			t.Errorf("a reorder drag held at the bottom end sets a timer, due in %v", d)
		}

		// Drag near the top edge until it returns to row 0, then hold still.
		top := Point{r.X, list.Y + 2}
		tt.MoveTo(top)
		tt.Advance(4 * time.Second)
		if first, _ := visible(tt); first != 0 {
			t.Fatalf("list did not return to the top: first=%d", first)
		}
		if tt.FrameRequested() || tt.Animating() {
			t.Error("a reorder drag held at the top end asks for a frame")
		}
		if d, ok := tt.NextTimer(); ok {
			t.Errorf("a reorder drag held at the top end sets a timer, due in %v", d)
		}

		// Start scrolling down again, then move back to the middle: the
		// edge-scroll timer is cancelled immediately without an extra step.
		tt.MoveTo(bottom)
		if d, ok := tt.NextTimer(); !ok || d > 20*time.Millisecond {
			t.Fatalf("expected active 16ms scroll timer near bottom, got (%v, %v)", d, ok)
		}
		firstBefore, _ := visible(tt)
		mid := Point{r.X, list.Y + list.H/2}
		tt.e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(mid.X), Y: float64(mid.Y)})
		if d, ok := tt.NextTimer(); ok && d <= 20*time.Millisecond {
			t.Errorf("leaving the edge zone left the 16ms scroll timer armed (due in %v)", d)
		}
		tt.Advance(2 * time.Second)
		if firstAfter, _ := visible(tt); firstAfter != firstBefore {
			t.Errorf("scrolled after leaving edge zone: %d -> %d", firstBefore, firstAfter)
		}
		if d, ok := tt.NextTimer(); ok {
			t.Errorf("timer still set after settling in middle, due in %v", d)
		}
		tt.Release(mid)
	})

	t.Run("removing list mid-drag stops edge timer", func(t *testing.T) {
		items := NewSignalFunc(make([]string, 20), nil)
		for i := range items.Peek() {
			items.Peek()[i] = fmt.Sprint("Row ", i)
		}
		shown := NewSignal(true)
		tt := NewTester(func() {
			Show(shown, func() {
				List(items, func(s string) string { return s }, func(s string, _ ListRow) { Text(s) }).
					RowHeight(30).Style(style.Height(200)).
					Reorder(func([]int, int) {})
			})
		}, 300, 400)
		r := textBox(tt, "Row 1")
		list := tt.e.absRect(tt.e.n(rowNodeOf(tt, "Row 1")).parent)
		tt.Press(r.Center(), 0)
		bottom := Point{r.X, list.Y + list.H - 2}
		tt.MoveTo(bottom)
		shown.Set(false)
		tt.Advance(2 * time.Second)
		if tt.FrameRequested() || tt.Animating() {
			t.Error("removed list still requests frames during drag")
		}
		if d, ok := tt.NextTimer(); ok {
			t.Errorf("removed list left timer armed, due in %v", d)
		}
		tt.Release(bottom)
	})
}
