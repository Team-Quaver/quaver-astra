package ui

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// listScrollY returns the vertical scroll offset of a virtual list.
func listScrollY(tt *Tester, id nodeID) float64 {
	off, _, _ := virtualList(tt.e.ext[id]).bar()
	return off
}

// A finger on a selectable List row pans when dragged (even after
// pressDelay) without choosing the row, and chooses on lift for both
// quick and held taps. A mouse still chooses on press.
func TestTouchListRowTapAndScroll(t *testing.T) {
	sel := NewSignal(-1)
	var list *ListElement[int, int]
	tt := NewTester(func() {
		list = List(ints(40), self, func(i int, _ ListRow) {
			Textf("Row %d", i)
		}).RowHeight(32).Select(sel).Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 393, 300)
	tt.e.enableTouch()
	tt.Frame()

	// Quick tap: does not choose on FingerDown, chooses on lift.
	r2 := textBox(tt, "Row 2").Center()
	tt.FingerDown(r2)
	if sel.Peek() != -1 {
		t.Fatalf("FingerDown chose row %d", sel.Peek())
	}
	tt.Advance(16 * time.Millisecond)
	tt.FingerUp(r2)
	if sel.Peek() != 2 {
		t.Fatalf("quick tap chose %d, want 2", sel.Peek())
	}

	// Quick drag past slop: scrolls and leaves selection unchanged.
	sel.Set(-1)
	tt.Frame()
	start := textBox(tt, "Row 4").Center()
	tt.FingerDown(start)
	for i := 1; i <= 6; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{start.X, start.Y - float32(i)*16})
	}
	tt.FingerUp(Point{start.X, start.Y - 96})
	if sel.Peek() != -1 {
		t.Fatalf("quick drag chose row %d", sel.Peek())
	}
	scrolled := listScrollY(tt, list.id)
	if scrolled <= 0 {
		t.Fatalf("quick drag scrolled to %v", scrolled)
	}
	for range 120 {
		tt.Advance(16 * time.Millisecond)
	}
	scrolled = listScrollY(tt, list.id)

	// Slow-to-start drag (past pressDelay): still scrolls without choosing.
	mid := Point{100, 180}
	tt.FingerDown(mid)
	tt.Advance(150 * time.Millisecond)
	if sel.Peek() != -1 {
		t.Fatalf("holding past pressDelay chose row %d before lift", sel.Peek())
	}
	for i := 1; i <= 6; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{mid.X, mid.Y - float32(i)*16})
	}
	tt.FingerUp(Point{mid.X, mid.Y - 96})
	if sel.Peek() != -1 {
		t.Fatalf("slow drag chose row %d", sel.Peek())
	}
	if after := listScrollY(tt, list.id); after <= scrolled {
		t.Fatalf("slow drag scrolled from %v to %v", scrolled, after)
	}
	for range 120 {
		tt.Advance(16 * time.Millisecond)
	}

	// Held tap (past pressDelay, lifted without moving): chooses on lift.
	tt.FingerDown(mid)
	tt.Advance(200 * time.Millisecond)
	if sel.Peek() != -1 {
		t.Fatalf("held press chose row %d before lift", sel.Peek())
	}
	tt.FingerUp(mid)
	if sel.Peek() < 0 {
		t.Fatal("held tap did not choose a row on lift")
	}

	// Mouse click still chooses immediately on press.
	sel.Set(-1)
	tt.Frame()
	tt.PressButton(mid, 0, 1)
	if sel.Peek() < 0 {
		t.Fatal("mouse press did not choose immediately")
	}
	tt.ReleaseButton(mid, 0)
}

// Reproducer for #4033: a Table whose selection opens a fullscreen
// overlay capturing pointers must still scroll when touch-dragged from a
// row, rather than selecting on FingerDown and letting the overlay steal
// subsequent moves.
func TestTouchTableRowOverlayDragScrolls(t *testing.T) {
	sel := NewSignal("")
	items := make([]string, 40)
	for i := range items {
		items[i] = fmt.Sprintf("default/web-%02d", i)
	}
	cols := []TableColumn{{Title: "Name", Width: 240}, {Title: "Status", Width: 120}}
	var tb *TableElement[string, string]
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			tb = Table(items, func(s string) string { return s }, cols, func(name string, col int) {
				if col == 0 {
					Text(name)
				} else {
					Text("Running")
				}
			}).Select(sel).Style(style.Width(style.Fill), style.Height(style.Fill))
			Show(func() bool { return sel.Get() != "" }, func() {
				Box().Label("Inspector").Style(
					style.Position(style.Absolute),
					style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
				).OnPointer(func(PointerEvent) {})
			})
		})
	}, 393, 785)
	tt.e.enableTouch()
	tt.Frame()

	row8 := textBox(tt, "default/web-08").Center()
	tt.FingerDown(row8)
	if sel.Peek() != "" {
		t.Fatalf("FingerDown on table row selected %q", sel.Peek())
	}
	for i := 1; i <= 6; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{row8.X, row8.Y - float32(i)*20})
	}
	tt.FingerUp(Point{row8.X, row8.Y - 120})
	if sel.Peek() != "" {
		t.Fatalf("touch drag on table row selected %q", sel.Peek())
	}
	scrolled := listScrollY(tt, tb.Rows.id)
	if scrolled <= 0 {
		t.Fatalf("touch drag on table scrolled to %v", scrolled)
	}
	for range 120 {
		tt.Advance(16 * time.Millisecond)
	}

	// Slow-to-start drag also scrolls without opening the overlay.
	at := Point{100, 300}
	tt.FingerDown(at)
	tt.Advance(150 * time.Millisecond)
	if sel.Peek() != "" {
		t.Fatalf("holding on table row selected %q before lift", sel.Peek())
	}
	for i := 1; i <= 6; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{at.X, at.Y - float32(i)*20})
	}
	tt.FingerUp(Point{at.X, at.Y - 120})
	if sel.Peek() != "" {
		t.Fatalf("slow drag on table row selected %q", sel.Peek())
	}
	if after := listScrollY(tt, tb.Rows.id); after <= scrolled {
		t.Fatalf("slow drag on table scrolled from %v to %v", scrolled, after)
	}
	for range 120 {
		tt.Advance(16 * time.Millisecond)
	}

	// Quick tap opens the inspector on lift.
	tt.FingerDown(at)
	tt.Advance(16 * time.Millisecond)
	tt.FingerUp(at)
	if sel.Peek() == "" {
		t.Fatal("quick tap on table row did not select it")
	}

	// Mouse click still chooses on press.
	sel.Set("")
	tt.Frame()
	tt.PressButton(at, 0, 1)
	if sel.Peek() == "" {
		t.Fatal("mouse press on table row did not select immediately")
	}
	tt.ReleaseButton(at, 0)
}

// DragSelect still drag-selects with a mouse, while a finger swipe pans
// the scrollable list without choosing and a tap chooses on lift.
func TestTouchListDragSelect(t *testing.T) {
	set := NewSet[int]()
	var list *ListElement[int, int]
	tt := NewTester(func() {
		list = List(ints(40), self, func(i int, _ ListRow) {
			Textf("Item %d", i)
		}).RowHeight(30).SelectMany(set).DragSelect().Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 300, 240)
	tt.e.enableTouch()
	tt.Frame()

	// Finger swipe pans and chooses nothing.
	start := textBox(tt, "Item 3").Center()
	tt.FingerDown(start)
	for i := 1; i <= 6; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{start.X, start.Y - float32(i)*16})
	}
	tt.FingerUp(Point{start.X, start.Y - 96})
	if set.PeekLen() != 0 {
		t.Fatalf("finger swipe on DragSelect list chose %v", set.PeekKeys())
	}
	if y := listScrollY(tt, list.id); y <= 0 {
		t.Fatalf("finger swipe on DragSelect list scrolled to %v", y)
	}
	for range 120 {
		tt.Advance(16 * time.Millisecond)
	}

	// Finger tap chooses one row on lift.
	tap := Point{100, 75}
	tt.FingerDown(tap)
	if set.PeekLen() != 0 {
		t.Fatalf("FingerDown on DragSelect list chose %v", set.PeekKeys())
	}
	tt.Advance(16 * time.Millisecond)
	tt.FingerUp(tap)
	if set.PeekLen() != 1 {
		t.Fatalf("finger tap on DragSelect list chose %v", set.PeekKeys())
	}

	// Mouse drag still drag-selects multiple rows.
	set.Clear()
	tt.Frame()
	tt.Drag(Point{100, 15}, Point{100, 105})
	if set.PeekLen() < 3 {
		t.Fatalf("mouse DragSelect chose %v, want at least 3 rows", set.PeekKeys())
	}
}

// Reorder on a scrollable selectable list: swiping (even after pressDelay
// with small sub-slop steps) scrolls without selecting or dragging;
// holding past longPressDelay lifts and reorders; tapping selects on lift.
func TestTouchListReorderScrollAndLift(t *testing.T) {
	items := NewSignalFunc([]string{"r0", "r1", "r2", "r3", "r4", "r5", "r6", "r7", "r8", "r9", "r10", "r11", "r12", "r13", "r14", "r15"}, nil)
	sel := NewSignal("")
	var list *ListElement[string, string]
	var moves [][]int
	tt := NewTester(func() {
		list = List(items, func(s string) string { return s }, func(s string, _ ListRow) {
			Text(s)
		}).RowHeight(40).Select(sel).Reorder(func(rows []int, to int) {
			moves = append(moves, append(slices.Clone(rows), to))
			items.Set(MoveItems(items.Peek(), rows, to))
		}).Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 300, 240)
	tt.e.enableTouch()
	tt.Frame()

	// Slow swipe starting past pressDelay with a 5px sub-slop move first:
	// must scroll without selecting or starting a drag.
	start := textBox(tt, "r3").Center()
	tt.FingerDown(start)
	tt.Advance(150 * time.Millisecond)
	tt.FingerMove(Point{start.X, start.Y - 5})
	if dragging(tt) {
		t.Fatal("sub-slop move after pressDelay started dragging before long press")
	}
	for i := 1; i <= 5; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{start.X, start.Y - 5 - float32(i)*16})
	}
	tt.FingerUp(Point{start.X, start.Y - 85})
	if sel.Peek() != "" || len(moves) != 0 {
		t.Fatalf("slow swipe on reorder list: sel %q, moves %v", sel.Peek(), moves)
	}
	if y := listScrollY(tt, list.id); y <= 0 {
		t.Fatalf("slow swipe on reorder list scrolled to %v", y)
	}
	for range 120 {
		tt.Advance(16 * time.Millisecond)
	}

	// Scroll back to top and verify long press lifts and reorders.
	list.ScrollTo(0, style.Start)
	tt.Frame()
	r1, r3 := textBox(tt, "r1").Center(), textBox(tt, "r3")
	rd := tt.e.absRect(rowNodeOf(tt, "r3"))
	tt.FingerDown(r1)
	tt.Advance(600 * time.Millisecond)
	to := Point{r3.X, rd.Y + rd.H - 2}
	for i := 1; i <= 4; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{r1.X, r1.Y + (to.Y-r1.Y)*float32(i)/4})
	}
	tt.FingerUp(Point{r1.X, to.Y})
	if len(moves) != 1 || !slices.Equal(moves[0], []int{1, 4}) {
		t.Fatalf("long-press reorder: moves %v, want [[1 4]]", moves)
	}
	if sel.Peek() != "" {
		t.Fatalf("long-press reorder also selected %q", sel.Peek())
	}

	// Quick tap still selects on lift.
	r0 := textBox(tt, "r0").Center()
	tt.FingerDown(r0)
	tt.Advance(16 * time.Millisecond)
	tt.FingerUp(r0)
	if sel.Peek() != "r0" {
		t.Fatalf("quick tap on reorder list selected %q, want r0", sel.Peek())
	}

	// Long press and lift without moving does not reorder or change selection.
	r2 := textBox(tt, "r2").Center()
	tt.FingerDown(r2)
	tt.Advance(600 * time.Millisecond)
	tt.FingerUp(r2)
	if len(moves) != 1 || sel.Peek() != "r0" {
		t.Fatalf("long press lifted in place: moves %v, sel %q, want sel r0", moves, sel.Peek())
	}
}

// DragRows on a scrollable selectable list: swiping scrolls without
// selecting or dragging; long-pressing drags the row to a drop target;
// tapping selects on lift.
func TestTouchListDragRowsScrollAndLift(t *testing.T) {
	sel := NewSignal(-1)
	var list *ListElement[int, int]
	var dropped []int
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			list = List(ints(20), self, func(i int, _ ListRow) {
				Textf("File %d", i)
			}).RowHeight(40).Select(sel).DragRows(func(rows []int) any {
				return rows[0]
			}).Style(style.Width(style.Fill), style.Grow(1))
			Box().Label("Trash").Style(style.Height(50), style.NoShrink(true), style.Width(style.Fill)).
				OnDrop(func(v int, _ Point) { dropped = append(dropped, v) })
		})
	}, 300, 290)
	tt.e.enableTouch()
	tt.Frame()

	// Swipe scrolls without dragging or selecting.
	start := textBox(tt, "File 3").Center()
	tt.FingerDown(start)
	for i := 1; i <= 5; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{start.X, start.Y - float32(i)*16})
	}
	tt.FingerUp(Point{start.X, start.Y - 80})
	if sel.Peek() != -1 || len(dropped) != 0 {
		t.Fatalf("swipe on DragRows list: sel %d, dropped %v", sel.Peek(), dropped)
	}
	if y := listScrollY(tt, list.id); y <= 0 {
		t.Fatalf("swipe on DragRows list scrolled to %v", y)
	}
	for range 120 {
		tt.Advance(16 * time.Millisecond)
	}

	// Long press drags row to Trash.
	list.ScrollTo(0, style.Start)
	tt.Frame()
	f1 := textBox(tt, "File 1").Center()
	trash := box(t, tt, "Trash").Center()
	tt.FingerDown(f1)
	tt.Advance(600 * time.Millisecond)
	for i := 1; i <= 4; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{f1.X, f1.Y + (trash.Y-f1.Y)*float32(i)/4})
	}
	tt.FingerUp(Point{f1.X, trash.Y})
	if !slices.Equal(dropped, []int{1}) || sel.Peek() != -1 {
		t.Fatalf("long-press DragRows: dropped %v, sel %d", dropped, sel.Peek())
	}

	// Quick tap selects on lift.
	f0 := textBox(tt, "File 0").Center()
	tt.FingerDown(f0)
	tt.Advance(16 * time.Millisecond)
	tt.FingerUp(f0)
	if sel.Peek() != 0 {
		t.Fatalf("quick tap on DragRows list selected %d, want 0", sel.Peek())
	}
}

// GridView cells follow the same touch rule: swiping pans the grid
// without selecting, tapping selects on lift, and mouse clicks select on
// press.
func TestTouchGridCellTapAndScroll(t *testing.T) {
	sel := NewSignal(-1)
	var grid *GridElement[int, int]
	tt := NewTester(func() {
		grid = GridView(ints(40), self, func(i int, _ ListRow) {
			Textf("Card %d", i)
		}).CellSize(100, 80).Select(sel).Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 320, 260)
	tt.e.enableTouch()
	tt.Frame()

	c2 := textBox(tt, "Card 2").Center()
	tt.FingerDown(c2)
	if sel.Peek() != -1 {
		t.Fatalf("FingerDown on grid cell chose %d", sel.Peek())
	}
	for i := 1; i <= 6; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{c2.X, c2.Y - float32(i)*16})
	}
	tt.FingerUp(Point{c2.X, c2.Y - 96})
	if sel.Peek() != -1 {
		t.Fatalf("swipe on grid cell chose %d", sel.Peek())
	}
	if y := listScrollY(tt, grid.id); y <= 0 {
		t.Fatalf("swipe on grid scrolled to %v", y)
	}
	for range 120 {
		tt.Advance(16 * time.Millisecond)
	}

	// Quick tap selects on lift.
	at := Point{60, 60}
	tt.FingerDown(at)
	if sel.Peek() != -1 {
		t.Fatalf("FingerDown before tap on grid chose %d", sel.Peek())
	}
	tt.Advance(16 * time.Millisecond)
	tt.FingerUp(at)
	if sel.Peek() < 0 {
		t.Fatal("quick tap on grid cell did not select")
	}

	// Mouse press selects immediately.
	sel.Set(-1)
	tt.Frame()
	tt.PressButton(at, 0, 1)
	if sel.Peek() < 0 {
		t.Fatal("mouse press on grid cell did not select immediately")
	}
	tt.ReleaseButton(at, 0)
}

// Tree rows share List's touch behavior: swiping scrolls without choosing,
// and a tap chooses on lift.
func TestTouchTreeRowTapAndScroll(t *testing.T) {
	sel := NewSignal(-1)
	var tree *TreeElement[int, int]
	tt := NewTester(func() {
		tree = Tree(ints(40), self, func(int) []int { return nil }, func(i int, _ TreeRow) {
			Textf("Node %d", i)
		}).RowHeight(32).Select(sel).Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 300, 240)
	tt.e.enableTouch()
	tt.Frame()

	n3 := textBox(tt, "Node 3").Center()
	tt.FingerDown(n3)
	if sel.Peek() != -1 {
		t.Fatalf("FingerDown on tree row chose %d", sel.Peek())
	}
	for i := 1; i <= 6; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{n3.X, n3.Y - float32(i)*16})
	}
	tt.FingerUp(Point{n3.X, n3.Y - 96})
	if sel.Peek() != -1 {
		t.Fatalf("swipe on tree row chose %d", sel.Peek())
	}
	if y := listScrollY(tt, tree.id); y <= 0 {
		t.Fatalf("swipe on tree scrolled to %v", y)
	}
	for range 120 {
		tt.Advance(16 * time.Millisecond)
	}

	at := Point{100, 60}
	tt.FingerDown(at)
	tt.Advance(16 * time.Millisecond)
	tt.FingerUp(at)
	if sel.Peek() < 0 {
		t.Fatal("tap on tree row did not choose")
	}
}
