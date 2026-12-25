package ui

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// Before 1.0 a row's elements asked RowClicked and RowDoubleClicked; in
// 1.0 they take handlers of their own (OnClick, OnPointer), and the list's
// OnActivate hears a double click. These tests check that such handlers
// in a row leave the click to the row, which chooses as before.

var sbFill = style.Width(style.Fill)

// A cell hearing its row's double click (ObserveInput) leaves the click to
// the row, which chooses as a click, Shift-click and Cmd-click do.
func TestCellSeesRowDoubleClick(t *testing.T) {
	set := NewSet[int]()
	cols := []TableColumn{{Title: "A"}, {Title: "B"}}
	doubleCol, doubles := -1, 0
	tt := NewTester(func() {
		Table(ints(6), self, cols, func(row, col int) {
			Box().Style(sbFill).ObserveInput(func(ev InputEvent) {
				if ev.Kind == InputPointerDown && ev.Clicks == 2 {
					doubleCol, doubles = col, doubles+1
				}
			}).Children(func() { Textf("r%dc%d", row, col) })
		}).SelectMany(set)
	}, 400, 300)
	tt.Click("r1c1")
	sbChosen(t, set, 1)
	clickWith(tt, "r3c0", Shift)
	sbChosen(t, set, 1, 2, 3)
	clickWith(tt, "r5c1", Cmd)
	sbChosen(t, set, 1, 2, 3, 5)
	// The keys extend from the row clicked last.
	tt.Click("r0c0")
	tt.Key(Shift, KeyDown)
	sbChosen(t, set, 0, 1)
	r, _ := tt.Find("r4c1")
	p := Point{r.X + 2, r.Y + 2}
	tt.ClickCount(p, 1)
	tt.ClickCount(p, 2)
	if doubles != 1 || doubleCol != 1 {
		t.Fatalf("double click r4c1: the cell saw %d, in column %d", doubles, doubleCol)
	}
	sbChosen(t, set, 4)
}

// A row whose double click opens a text input keeps the input focused: the
// row's click does not take the focus back to the list.
func TestRowDoubleClickEditorKeepsFocus(t *testing.T) {
	sel := NewSignal(-1)
	editing := NewSignal(-1)
	text := NewSignal("x")
	var in *TextInputElement
	tt := NewTester(func() {
		List(ints(4), self, func(i int, r ListRow) {
			Show(func() bool { return editing.Get() == i }, func() {
				in = TextInput(text)
				in.AutoFocus()
			})
			Show(func() bool { return editing.Get() != i }, func() {
				Box().Style(sbFill).Children(func() { Textf("Row %d", i) })
			})
		}).Select(sel).OnActivate(func(i int) { editing.Set(i) })
	}, 300, 300)
	r, _ := tt.Find("Row 2")
	p := Point{r.X + 2, r.Y + 2}
	tt.ClickCount(p, 1)
	tt.ClickCount(p, 2)
	tt.Frame()
	if editing.Peek() != 2 || in == nil || !in.Focused() {
		t.Fatalf("double-clicked Row 2: editing %d, input focused %v", editing.Peek(), in != nil && in.Focused())
	}
}

// A handler on a row's element hears each click on it, on the row chosen
// too, and leaves the click to the row, which chooses: Tester.Click on the
// row's label reaches it. The keys moving the choice click nothing; a
// double click is one click, then the row's activation.
func TestRowClicked(t *testing.T) {
	set := NewSet[int]()
	var clicked, doubled []int
	tt := NewTester(func() {
		List(ints(5), self, func(i int, r ListRow) {
			r.Element().OnPointer(func(ev PointerEvent) {
				if ev.Kind == PointerPress && ev.Button == 0 && ev.Clicks == 1 && ev.Mods == 0 {
					clicked = append(clicked, i)
				}
			})
			Box().Style(style.Width(style.Fill), style.Padding(6, 12)).Children(func() { Textf("Row %d", i) })
		}).SelectMany(set).RowLabel(func(i int) string { return fmt.Sprint("File ", i) }).
			OnActivate(func(i int) { doubled = append(doubled, i) })
	}, 300, 300)
	// Clicks far enough apart in time not to make a double click.
	click := func(label string, mods Modifiers) {
		t.Helper()
		tt.Advance(time.Second)
		if mods == 0 {
			if err := tt.Click(label); err != nil {
				t.Fatal(err)
			}
			return
		}
		clickWith(tt, label, mods)
	}
	click("File 1", 0)
	if !slices.Equal(clicked, []int{1}) {
		t.Fatalf("clicked File 1: heard %v", clicked)
	}
	sbChosen(t, set, 1)
	click("File 1", 0)
	if !slices.Equal(clicked, []int{1, 1}) || len(doubled) != 0 {
		t.Fatalf("clicked File 1 again, chosen: heard %v, activated %v", clicked, doubled)
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyDown)
	if !slices.Equal(clicked, []int{1, 1}) {
		t.Fatalf("Down, Down: heard %v", clicked)
	}
	sbChosen(t, set, 3)
	click("File 0", Cmd)
	if !slices.Equal(clicked, []int{1, 1}) {
		t.Fatalf("Cmd-clicked File 0: heard %v", clicked)
	}
	sbChosen(t, set, 0, 3)
	clicked = nil
	tt.Advance(time.Second)
	r, _ := tt.Find("Row 4")
	p := Point{r.X + 2, r.Y + 2}
	tt.ClickCount(p, 1)
	tt.ClickCount(p, 2)
	if !slices.Equal(doubled, []int{4}) || len(clicked) == 0 || clicked[0] != 4 {
		t.Fatalf("double-clicked Row 4: heard %v, activated %v", clicked, doubled)
	}
}

// The second click of a double click coming before a frame activates the
// row once, and chooses it.
func TestRowClickedDoubleInOneFrame(t *testing.T) {
	sel := NewSignal(-1)
	clicked, doubled := 0, 0
	tt := NewTester(func() {
		List(ints(3), self, func(i int, r ListRow) {
			r.Element().OnPointer(func(ev PointerEvent) {
				if ev.Kind == PointerPress && ev.Clicks == 1 {
					clicked++
				}
			})
			Textf("Row %d", i).Style(sbFill)
		}).Select(sel).OnActivate(func(int) { doubled++ })
	}, 300, 300)
	r, _ := tt.Find("Row 1")
	x, y := float64(r.X+2), float64(r.Y+2)
	for _, ev := range []platform.SurfaceEvent{
		{Kind: platform.PointerDown, X: x, Y: y, Clicks: 1},
		{Kind: platform.PointerUp, X: x, Y: y},
		{Kind: platform.PointerDown, X: x, Y: y, Clicks: 2},
		{Kind: platform.PointerUp, X: x, Y: y},
	} {
		tt.e.event(ev)
	}
	tt.Frame()
	if clicked != 1 || doubled != 1 || sel.Peek() != 1 {
		t.Fatalf("double-clicked Row 1 within a frame: %d clicks, %d activations, chose %d", clicked, doubled, sel.Peek())
	}
}

// In a list that does not choose its rows, a click handler on a row's
// element takes the click, which Tester.Click on the row's label reaches.
func TestRowClickedWithoutChoosing(t *testing.T) {
	opened := -1
	tt := NewTester(func() {
		List(ints(4), self, func(i int, r ListRow) {
			r.Element().OnClick(func() { opened = i })
			Textf("Row %d", i).Style(style.Width(style.Fill), style.Padding(6, 12))
		}).RowLabel(func(i int) string { return fmt.Sprint("Item ", i) })
	}, 300, 300)
	if err := tt.Click("Item 2"); err != nil {
		t.Fatal(err)
	}
	if opened != 2 {
		t.Fatalf("clicked Item 2: opened %d", opened)
	}
}

// In a Table, the cell under the pointer hears the click; assistive
// technology focusing a row chooses it without a click, and pressing it
// chooses it.
func TestRowClickedTableAndAccess(t *testing.T) {
	sel := NewSignal(-1)
	cols := []TableColumn{{Title: "A"}, {Title: "B"}}
	type hit struct{ row, col int }
	var hits []hit
	tt := NewTester(func() {
		Table(ints(4), self, cols, func(row, col int) {
			Box().Style(sbFill).ObserveInput(func(ev InputEvent) {
				if ev.Kind == InputPointerDown {
					hits = append(hits, hit{row, col})
				}
			}).Children(func() { Textf("r%dc%d", row, col) })
		}).Select(sel).RowLabel(func(i int) string { return fmt.Sprint("Line ", i) })
	}, 400, 300)
	if err := tt.Click("r2c1"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(hits, []hit{{2, 1}}) || sel.Peek() != 2 {
		t.Fatalf("clicked r2c1: heard %v, chose %d", hits, sel.Peek())
	}
	hits = nil
	row := accessNode(t, tt.accessTree(), platform.RoleRow, "Line 3")
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: row.ID, Action: platform.AccessFocus})
	tt.Frame()
	if len(hits) != 0 || sel.Peek() != 3 {
		t.Fatalf("focused Line 3 from assistive technology: heard %v, chose %d", hits, sel.Peek())
	}
	row = accessNode(t, tt.accessTree(), platform.RoleRow, "Line 1")
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: row.ID, Action: platform.AccessPress})
	tt.Frame()
	if sel.Peek() != 1 {
		t.Fatalf("pressed Line 1 from assistive technology: chose %d", sel.Peek())
	}
}
