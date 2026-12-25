package ui

import (
	"fmt"
	"slices"
	"testing"

	sty "github.com/egoist/mygo/style"
)

// gridOf shows n items, "Item i", in a grid view of cells at least 100
// wide and 60 high, in a window 448 wide: four columns.
func gridOf(n int, sel *Signal[int], set *Set[int], moves *[][]int) *Tester {
	return NewTester(func() {
		g := GridView(ints(n), self, func(i int, _ ListRow) { Textf("Item %d", i) }).
			CellSize(100, 60).Label("Items").Style(sty.Grow(1))
		if sel != nil {
			g.Select(sel)
		}
		if set != nil {
			g.SelectMany(set)
		}
		if moves != nil {
			g.Reorder(func(items []int, to int) { *moves = append(*moves, append(slices.Clone(items), to)) })
		}
	}, 448, 400)
}

func TestGridViewReorder(t *testing.T) {
	var moves [][]int
	tt := gridOf(12, NewSignal(-1), nil, &moves)
	from, to := textBox(tt, "Item 0"), textBox(tt, "Item 2")
	// Item 0 on the right half of item 2: before item 3.
	tt.Drag(from.Center(), Point{to.X + to.W + 20, to.Y})
	if len(moves) != 1 || !slices.Equal(moves[0], []int{0, 3}) {
		t.Fatalf("moves %v", moves)
	}
	// On the left half of an item: before it.
	five := textBox(tt, "Item 5")
	tt.Drag(to.Center(), Point{five.X - 20, five.Y})
	if len(moves) != 2 || !slices.Equal(moves[1], []int{2, 5}) {
		t.Fatalf("moves %v", fmt.Sprint(moves))
	}
	// Dropped where it is, nothing moves.
	tt.Drag(five.Center(), Point{five.X + 2, five.Y + 2})
	if len(moves) != 2 {
		t.Errorf("moves %v after dropping item 5 on itself", moves)
	}
	// Below the cells: past the last.
	eleven := textBox(tt, "Item 11")
	tt.Press(from.Center(), 0)
	tt.MoveTo(Point{from.X + 20, from.Y})
	tt.MoveTo(Point{eleven.X, eleven.Y + 120})
	// A line shows where the item goes, beside the last cell.
	if !paints(tt, func(op sceneOp) bool { return op.W == 2 && op.H == 52 }) {
		t.Error("no line where the item would go")
	}
	tt.Release(Point{eleven.X, eleven.Y + 120})
	if len(moves) != 3 || !slices.Equal(moves[2], []int{0, 12}) {
		t.Errorf("moves %v", fmt.Sprint(moves))
	}
}

// TestGridViewReorderChosen drags the items chosen together, the press
// on one of them keeping them.
func TestGridViewReorderChosen(t *testing.T) {
	var moves [][]int
	set := NewSet[int]()
	tt := gridOf(8, nil, set, &moves)
	tt.Click("Item 1")
	clickWith(tt, "Item 3", Cmd)
	three, six := textBox(tt, "Item 3"), textBox(tt, "Item 6")
	tt.Press(three.Center(), 0)
	tt.MoveTo(Point{three.X + 20, three.Y})
	tt.MoveTo(Point{six.X + six.W + 20, six.Y})
	if !paints(tt, func(op sceneOp) bool { return op.H == 18 && op.W >= 18 && op.W < 30 }) {
		t.Error("no badge counting the items dragged")
	}
	tt.Release(Point{six.X + six.W + 20, six.Y})
	if len(moves) != 1 || !slices.Equal(moves[0], []int{1, 3, 7}) {
		t.Errorf("moves %v", moves)
	}
	if set.PeekLen() != 2 {
		t.Errorf("dragging the items chosen left %v chosen", set.PeekKeys())
	}
	// A click on one of them, not dragged, chooses it alone.
	tt.Click("Item 1")
	if set.PeekLen() != 1 || !set.PeekHas(1) {
		t.Errorf("a click on one of two chosen left %v", set.PeekKeys())
	}
}

// TestGridViewReorderItemsChanged changes the items while some are dragged:
// those dragged move, wherever they are by then, and nothing does once
// they are gone.
func TestGridViewReorderItemsChanged(t *testing.T) {
	for _, c := range []struct {
		name   string
		chosen []int
		now    []int
		moves  [][]int
	}{
		{"more before", nil, []int{8, 9, 0, 1, 2, 3, 4}, [][]int{{5, 0}}},
		{"fewer than its place", nil, []int{0, 3}, [][]int{{1, 0}}},
		{"gone", nil, []int{0, 1, 2, 4, 5}, nil},
		{"chosen", []int{1, 3}, []int{8, 3, 4, 1}, [][]int{{1, 3, 0}}},
		{"one chosen gone", []int{1, 3}, []int{8, 0, 3}, [][]int{{2, 0}}},
		{"all chosen gone", []int{1, 3}, []int{8, 0}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			items := NewSignalFunc(ints(6), nil)
			set := NewSet[int]()
			var moves [][]int
			tt := NewTester(func() {
				g := GridView(items, self, func(i int, _ ListRow) { Textf("Item %d", i) }).CellSize(100, 60)
				if c.chosen != nil {
					g.SelectMany(set)
				}
				g.Reorder(func(rows []int, to int) { moves = append(moves, append(slices.Clone(rows), to)) })
			}, 448, 400)
			for _, i := range c.chosen {
				set.Add(i)
			}
			tt.Frame()
			first, three := textBox(tt, "Item 0"), textBox(tt, "Item 3")
			tt.Press(three.Center(), 0)
			tt.MoveTo(Point{first.X + 2, first.Y + 2})
			items.Set(c.now)
			tt.Frame()
			tt.Release(Point{first.X + 2, first.Y + 2})
			if !slices.EqualFunc(moves, c.moves, slices.Equal) {
				t.Errorf("moves %v, want %v", moves, c.moves)
			}
		})
	}
}

// TestGridViewRightToLeft lays a grid view's items out from the right,
// right to left, and moves Left to the next item.
func TestGridViewRightToLeft(t *testing.T) {
	sel := NewSignal(0)
	var moves [][]int
	tt := gridOf(6, sel, nil, &moves)
	tt.SetDirection(RightToLeft)
	zero, one := textBox(tt, "Item 0"), textBox(tt, "Item 1")
	if one.X >= zero.X || zero.X < 300 {
		t.Fatalf("right to left, item 0 is at %v and item 1 at %v", zero.X, one.X)
	}
	tt.Click("Item 0")
	tt.Key(0, KeyLeft)
	if sel.Peek() != 1 {
		t.Errorf("Left chose item %d, want 1", sel.Peek())
	}
	// Dropped on the left half of item 1, which is its end: after it.
	tt.Drag(zero.Center(), Point{one.X - 20, one.Y})
	if len(moves) != 1 || !slices.Equal(moves[0], []int{0, 2}) {
		t.Errorf("moves %v", moves)
	}
}

// TestGridRightToLeft mirrors a grid's columns right to left.
func TestGridRightToLeft(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(sty.Width(300), sty.Columns(sty.Repeat(3, sty.Fixed(100))), sty.JustifyItems(sty.Start)).Children(func() {
			cellBox("one", sty.Of(sty.Width(20), sty.Height(10)))
			cellBox("two", sty.Of(sty.Width(20), sty.Height(10)))
			cellBox("wide", sty.Of(sty.Width(20), sty.Height(10), sty.ColumnSpan(2), sty.JustifySelf(sty.End)))
		})
	}, 300, 200)
	want := func(m map[string]float32) {
		t.Helper()
		for k, x := range m {
			if b := box(t, tt, k); b.X != x {
				t.Errorf("%s at %v, want %v", k, b.X, x)
			}
		}
	}
	want(map[string]float32{"one": 0, "two": 100, "wide": 180})
	tt.SetDirection(RightToLeft)
	want(map[string]float32{"one": 280, "two": 180, "wide": 100})
}
