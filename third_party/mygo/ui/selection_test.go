package ui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// sbChosen fails unless set holds exactly keys.
func sbChosen[K int | string](t *testing.T, set *Set[K], keys ...K) {
	t.Helper()
	got := slices.Clone(set.PeekKeys())
	slices.Sort(got)
	slices.Sort(keys)
	if !slices.Equal(got, keys) {
		t.Fatalf("chosen %v, not %v", got, keys)
	}
}

// sbSeveral is a list of 20 rows 30 high of which the user chooses
// several.
func sbSeveral(set *Set[int], l **ListElement[int, int]) func() {
	return func() {
		el := List(ints(20), self, textRow).RowHeight(30).SelectMany(set)
		if l != nil {
			*l = el
		}
	}
}

// A click's modifier keys are those held as it came; a click by the keys
// has none.
func TestClickModifiers(t *testing.T) {
	var got Modifiers = 0xff
	tt := NewTester(func() {
		Button("Go").OnClick(func() { got = Current().Modifiers() })
	}, 300, 200)
	clickWith(tt, "Go", Shift|Alt)
	if got != Shift|Alt {
		t.Errorf("Shift+Alt-click: %v", got)
	}
	tt.Click("Go")
	if got != 0 {
		t.Errorf("click: %v", got)
	}
	clickWith(tt, "Go", Cmd)
	tt.Key(0, KeyEnter) // focused by the click
	if got != 0 {
		t.Errorf("Enter: %v", got)
	}
}

func TestListChoosesSeveral(t *testing.T) {
	set := NewSet[int]()
	tt := NewTester(sbSeveral(set, nil), 300, 400)
	tt.Click("Row 2")
	clickWith(tt, "Row 5", Cmd)
	sbChosen(t, set, 2, 5)
	// Shift chooses from the row last chosen: on macOS with the others,
	// elsewhere in their place.
	clickWith(tt, "Row 7", Shift)
	if macKeys {
		sbChosen(t, set, 2, 5, 6, 7)
	} else {
		sbChosen(t, set, 5, 6, 7)
	}
	// Again, from the same row: in place of the rows it chose.
	clickWith(tt, "Row 4", Shift)
	if macKeys {
		sbChosen(t, set, 2, 4, 5)
	} else {
		sbChosen(t, set, 4, 5)
	}
	clickWith(tt, "Row 5", Cmd)
	if macKeys {
		sbChosen(t, set, 2, 4)
	} else {
		sbChosen(t, set, 4)
	}
	// Cmd+Shift keeps the others everywhere.
	clickWith(tt, "Row 7", Cmd|Shift)
	if macKeys {
		sbChosen(t, set, 2, 4, 5, 6, 7)
	} else {
		sbChosen(t, set, 4, 5, 6, 7)
	}
	tt.Click("Row 9")
	sbChosen(t, set, 9)
	// Choosing the row chosen alone again changes nothing.
	if n := sbSetChanges(t, tt, set, func() { tt.Click("Row 9") }); n != 0 {
		t.Errorf("choosing the row chosen alone again: %d changes", n)
	}
}

// sbSetChanges counts the changes of set that do makes.
func sbSetChanges[K comparable](t *testing.T, tt *Tester, set *Set[K], do func()) int {
	t.Helper()
	n := 0
	Effect(func() { set.Len(); n++ })
	_ = tt
	n0 := n
	do()
	return n - n0
}

func TestListExtendsTheChoiceWithTheKeys(t *testing.T) {
	set := NewSet[int]()
	var l *ListElement[int, int]
	tt := NewTester(sbSeveral(set, &l), 300, 400)
	tt.Click("Row 3")
	tt.Key(Shift, KeyDown)
	tt.Key(Shift, KeyDown)
	sbChosen(t, set, 3, 4, 5)
	for range 3 {
		tt.Key(Shift, KeyUp)
	}
	sbChosen(t, set, 2, 3)
	tt.Key(Cmd, KeyA)
	if set.PeekLen() != 20 {
		t.Fatalf("Cmd+A chose %d", set.PeekLen())
	}
	// Down goes from the row last chosen, alone.
	tt.Key(0, KeyDown)
	sbChosen(t, set, 3)
	tt.Key(Shift, KeyEnd)
	if set.PeekLen() != 17 || !set.PeekHas(19) {
		t.Fatalf("Shift+End: %v", set.PeekKeys())
	}
	tt.Key(Shift, KeyHome)
	sbChosen(t, set, 0, 1, 2, 3)
	if _, last := l.Visible(); last >= 19 {
		t.Error("the list did not show the start again")
	}
}

func TestListMovesWithoutChoosing(t *testing.T) {
	if macKeys {
		t.Skip("Ctrl with the arrows is for Linux and Windows")
	}
	set := NewSet[int]()
	tt := NewTester(sbSeveral(set, nil), 300, 400)
	tt.Click("Row 3")
	tt.Key(Ctrl, KeyDown)
	tt.Key(Ctrl, KeyDown)
	sbChosen(t, set, 3)
	tt.Key(Ctrl, KeySpace)
	sbChosen(t, set, 3, 5)
	tt.Key(Ctrl, KeySpace)
	sbChosen(t, set, 3)
	tt.Key(Ctrl, KeySpace)
	tt.Key(Shift, KeyDown)
	sbChosen(t, set, 5, 6)
}

func TestListArrowsAfterRowsRemoved(t *testing.T) {
	// The app drops rows below the one chosen: Down, as Up, starts again
	// from the first row.
	for name, key := range map[string]Key{"Down": KeyDown, "Up": KeyUp} {
		sel := NewSignal(4)
		items := NewSignalFunc(ints(5), nil)
		var tb *TableElement[int, int]
		tt := NewTester(func() {
			tb = Table(items, self, []TableColumn{{Title: "Name"}}, func(i, _ int) { Textf("Row %d", i) }).Select(sel)
		}, 300, 400)
		tt.e.setFocus(tb.Rows.id, true)
		items.Set(ints(2))
		tt.Frame()
		tt.Key(0, key)
		if sel.Peek() != 0 {
			t.Errorf("%s with row 4 of 2 chosen went to %d", name, sel.Peek())
		}
	}
	// Typing a row's first letter, too.
	sel := NewSignal(4)
	items := NewSignalFunc(ints(5), nil)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(items, self, textRow).Select(sel).RowLabel(func(i int) string { return fmt.Sprint("Row ", i) })
	}, 300, 400)
	tt.e.setFocus(l.id, true)
	items.Set(ints(2))
	tt.Frame()
	tt.Key(0, KeyR)
	if sel.Peek() != 0 {
		t.Errorf("R with row 4 of 2 chosen went to %d", sel.Peek())
	}
}

func TestListPageKeys(t *testing.T) {
	sel := NewSignal(-1)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(100), self, textRow).RowHeight(30).Select(sel)
	}, 300, 400)
	tt.Click("Row 1")
	first, last := l.Visible()
	tt.Key(0, KeyPageDown)
	if macKeys {
		// Page Down scrolls, as in AppKit.
		if f, _ := l.Visible(); sel.Peek() != 1 || f <= first {
			t.Errorf("Page Down chose %d, scrolled to %d", sel.Peek(), f)
		}
		return
	}
	// The last row in view: Visible's last is past it.
	if sel.Peek() != last-1 {
		t.Fatalf("Page Down chose %d, not the last row in view, %d", sel.Peek(), last-1)
	}
	tt.Key(0, KeyPageDown)
	if f, l := l.Visible(); sel.Peek() < last+10 || sel.Peek() < f || sel.Peek() >= l {
		t.Fatalf("Page Down again chose %d, showing %d to %d", sel.Peek(), f, l)
	}
	first, _ = l.Visible()
	tt.Key(0, KeyPageUp)
	if sel.Peek() != first {
		t.Errorf("Page Up chose %d, not the first row in view, %d", sel.Peek(), first)
	}
}

func TestListTypeRightAfterAClick(t *testing.T) {
	names := []string{"Apple", "Banana", "Cherry"}
	sel := NewSignal("")
	tt := NewTester(func() {
		List(names, func(s string) string { return s }, func(s string, r ListRow) { Text(s) }).
			RowHeight(30).Select(sel).RowLabel(func(s string) string { return s })
	}, 300, 400)
	r, _ := tt.Find("Apple")
	x, y := float64(r.X+r.W/2), float64(r.Y+r.H/2)
	// The click and the letter come before the next frame, as from a quick
	// hand: the letter goes on from the row clicked.
	for _, ev := range []platform.SurfaceEvent{
		{Kind: platform.PointerDown, X: x, Y: y, Clicks: 1},
		{Kind: platform.PointerUp, X: x, Y: y},
		{Kind: platform.KeyPressed, Key: platform.Key(KeyC)},
		{Kind: platform.KeyReleased, Key: platform.Key(KeyC)},
	} {
		tt.e.event(ev)
	}
	tt.Frame()
	if sel.Peek() != "Cherry" {
		t.Errorf("a click on Apple, then c, chose %q", sel.Peek())
	}
}

// A press on a row choosing it shows the choice in the frame the press
// paints, in a list and in rows of the app's own; it runs no binding
// but those of what changed, and holding the pointer runs none.
func TestPressedSelectionRebuildsBeforePaint(t *testing.T) {
	for _, virtual := range []bool{false, true} {
		t.Run(fmt.Sprintf("virtual=%v", virtual), func(t *testing.T) {
			selected := NewSignal(0)
			draft := NewSignal("")
			tt := NewTester(func() {
				Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					Textf("Selected %d", selected)
					list := Column().Style(style.Grow(1)).Focusable().Label("Items")
					list.Children(func() {
						row := func(i int) {
							Row().Key(i).Label(fmt.Sprintf("Row %d", i)).
								Style(style.Dynamic(func() style.Attr {
									if selected.Get() == i {
										return style.Of(style.Height(32), style.Background(style.Palette.Accent))
									}
									return style.Height(32)
								})).
								OnPointer(func(ev PointerEvent) {
									if ev.Kind == PointerPress {
										selected.Set(i)
									}
								}).
								Children(func() { Textf("Row %d", i) })
						}
						if virtual {
							List(ints(2), self, func(i int, r ListRow) { row(i) })
						} else {
							for i := range 2 {
								row(i)
							}
						}
					})
					TextInput(draft).Label("Editor")
				})
			}, 240, 200)
			if err := tt.Click("Editor"); err != nil {
				t.Fatal(err)
			}
			r, ok := tt.Find("Row 1")
			if !ok {
				t.Fatal("row is missing")
			}
			tt.Press(r.Center(), 0)
			if selected.Peek() != 1 || !tt.HasText("Selected 1") {
				t.Fatalf("pointer down chose %d, but the painted frame still shows %q", selected.Peek(), tt.Texts())
			}
			before := tt.Stats()
			tt.Frame()
			if n := tt.Stats().Bindings - before.Bindings; n != 0 {
				t.Fatalf("holding the pointer ran %d bindings", n)
			}
			tt.Release(r.Center())
		})
	}
}

func TestButtonClickStillWaitsForRelease(t *testing.T) {
	clicks := 0
	tt := NewTester(func() {
		Button("Button").Label("Button control").OnClick(func() { clicks++ })
	}, 240, 100)
	r, _ := tt.Find("Button control")
	tt.Press(r.Center(), 0)
	if clicks != 0 {
		t.Fatal("button activated on pointer down")
	}
	tt.Release(r.Center())
	if clicks != 1 {
		t.Fatalf("button click count %d", clicks)
	}
	tt.Press(r.Center(), 0)
	tt.MoveTo(Point{r.X + r.W + 10, r.Y + r.H/2})
	tt.Release(Point{r.X + r.W + 10, r.Y + r.H/2})
	if clicks != 1 {
		t.Fatal("releasing outside the button activated it")
	}
}

// OnPressInside tells a press on an element or inside it without the
// element taking the pointer: a table's row still chooses on a click on
// a cell asking it, and a press elsewhere is not one.
func TestPressedInsideLeavesThePress(t *testing.T) {
	sel := NewSignal(-1)
	pressed := map[int]int{}
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(10)).Children(func() {
			Table(ints(3), self, []TableColumn{{Title: "Name"}}, func(row, col int) {
				Box().OnPressInside(func() { pressed[row]++ }).Children(func() { Textf("row %d", row) })
			}).Select(sel)
			Text("elsewhere")
		})
	}, 400, 300)
	r, _ := tt.Find("row 1")
	tt.ClickAt(Point{r.X + 5, r.Y + r.H/2}) // on the cell's text, inside it
	if pressed[1] != 1 || sel.Peek() != 1 {
		t.Fatalf("pressed %v, chosen %d", pressed, sel.Peek())
	}
	tt.Click("elsewhere")
	if len(pressed) != 1 || pressed[1] != 1 {
		t.Fatalf("a press elsewhere counted: %v", pressed)
	}
}

func TestListChoiceOfSeveralFollowsItsItems(t *testing.T) {
	items := NewSignalFunc([]string{"a", "b", "c", "d", "e", "f", "g", "h"}, nil)
	set := NewSet[string]()
	tt := NewTester(func() {
		List(items, func(s string) string { return s }, func(s string, r ListRow) { Text(s) }).
			RowHeight(30).SelectMany(set).RowLabel(func(s string) string { return s })
	}, 300, 400)
	tt.Click("c")
	clickWith(tt, "e", Shift)
	sbChosen(t, set, "c", "d", "e")
	items.Set(append([]string{"x", "y"}, items.Peek()...))
	tt.Frame()
	// Shift goes on from where it was, at c, the keys from e.
	tt.Key(Shift, KeyDown)
	sbChosen(t, set, "c", "d", "e", "f")
	var shown []string
	for _, n := range tt.accessTree().Nodes {
		if n.Role == platform.RoleListItem && n.States&platform.AccessSelected != 0 {
			shown = append(shown, n.Label)
		}
	}
	if !slices.Equal(shown, []string{"c", "d", "e", "f"}) {
		t.Errorf("the rows shown chosen are %q", shown)
	}
}

// TestListKeepOffset sorts a keyed list again under its place, which
// stays with KeepOffset, as the choice and the row Shift chooses from
// follow their items; without it, the list goes along with the item at
// its top.
func TestListKeepOffset(t *testing.T) {
	ids := make([]int, 200)
	for i := range ids {
		ids[i] = 1000 + i
	}
	items := NewSignalFunc(ids, nil)
	keep := NewSignal(true)
	set := NewSet[int]()
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(items, self, func(id int, r ListRow) { Textf("Item %d", id) }).RowHeight(30).SelectMany(set).KeepOffset(keep)
	}, 300, 400)
	l.ScrollTo(100, style.Start)
	tt.Frame()
	tt.Click("Item 1102")
	sbChosen(t, set, 1102)
	// Sorted the other way: the list stays at row 100, not with item 1100.
	rev := slices.Clone(items.Peek())
	slices.Reverse(rev)
	items.Set(rev)
	tt.Frame()
	if first, _ := l.Visible(); first != 100 {
		t.Errorf("sorted again, the first row in view is %d", first)
	}
	if _, ok := tt.Find("Item 1099"); !ok {
		t.Fatalf("row 100 shows no item 1099: %q", tt.Texts())
	}
	// Shift chooses from item 1102, now at row 97, to item 1099.
	clickWith(tt, "Item 1099", Shift)
	sbChosen(t, set, 1099, 1100, 1101, 1102)

	// Without KeepOffset, the list goes along with the item at its top.
	keep.Set(false)
	tt.Frame()
	first, _ := l.Visible()
	rev = slices.Clone(items.Peek())
	slices.Reverse(rev)
	items.Set(rev)
	tt.Frame()
	if f, _ := l.Visible(); f != len(ids)-1-first {
		t.Errorf("without KeepOffset, sorted again, the first row in view is %d, not %d", f, len(ids)-1-first)
	}
}

// A list of the newest first, kept at its offset while it shows its top,
// shows the items that come above; scrolled down, it keeps its item.
func TestListKeepOffsetAtTop(t *testing.T) {
	items := NewSignalFunc(ints(100), nil)
	atTop := NewSignal(true)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(items, self, func(id int, r ListRow) { Textf("Item %d", id) }).RowHeight(20).KeepOffset(atTop)
	}, 300, 300)
	tt.Frame()
	items.Set(append([]int{-5, -4, -3, -2, -1}, items.Peek()...))
	tt.Frame()
	if first, _ := l.Visible(); first != 0 {
		t.Errorf("at the top, 5 items came above: the first row shown is %d", first)
	}
	l.ScrollTo(20, style.Start)
	tt.Frame()
	atTop.Set(false)
	items.Set(append([]int{-7, -6}, items.Peek()...))
	tt.Frame()
	if first, _ := l.Visible(); first != 22 {
		t.Errorf("scrolled down, 2 items came above: the first row shown is %d, not 22", first)
	}
}

// A Table keeps its offset as its rows are sorted again, as a List does.
func TestTableKeepOffset(t *testing.T) {
	items := NewSignalFunc(ints(200), nil)
	cols := []TableColumn{{Title: "Name"}}
	var tb *TableElement[int, int]
	tt := NewTester(func() {
		tb = Table(items, self, cols, func(i, col int) { Textf("Item %d", i) }).KeepOffset(true)
	}, 300, 400)
	tb.Rows.ScrollTo(20, style.Start)
	tt.Frame()
	rev := slices.Clone(items.Peek())
	slices.Reverse(rev)
	items.Set(rev)
	tt.Frame()
	if first, _ := tb.Rows.Visible(); first != 20 {
		t.Errorf("sorted again, the first row in view is %d, not 20", first)
	}
}

func TestListTypeToChooseLeavesShortcuts(t *testing.T) {
	names := []string{"Apple", "Banana", "Cherry"}
	sel := NewSignal("")
	j := 0
	var l *ListElement[string, string]
	tt := NewTester(func() {
		Shortcut(0, KeyJ, func() { j++ })
		l = List(names, func(s string) string { return s }, func(s string, r ListRow) { Text(s) }).
			RowHeight(30).Select(sel).RowLabel(func(s string) string { return s })
	}, 300, 400)
	tt.Click("Apple")
	tt.Key(0, KeyJ)
	tt.Key(0, KeyB)
	if j != 1 || sel.Peek() != "Banana" {
		t.Errorf("the window took J %d times; B chose %q", j, sel.Peek())
	}
	// A space starts nothing, but goes on what was typed.
	tt.Key(0, KeySpace)
	if l.ch.typed != "b " {
		t.Errorf("typed %q", l.ch.typed)
	}
}

func TestTableChoosesSeveral(t *testing.T) {
	set := NewSet[int]()
	cols := []TableColumn{{Title: "Name"}, {Title: "Size", Width: 80}}
	tt := NewTester(func() {
		Table(ints(50), self, cols, func(row, col int) {
			if col == 0 {
				Textf("File %d", row)
			} else {
				Textf("%d KB", row)
			}
		}).SelectMany(set)
	}, 400, 400)
	tt.Click("File 1")
	clickWith(tt, "File 3", Shift)
	clickWith(tt, "File 6", Cmd)
	sbChosen(t, set, 1, 2, 3, 6)
	if n := accessNode(t, tt.accessTree(), platform.RoleTable, ""); n.States&platform.AccessMultiselectable == 0 {
		t.Errorf("the table: %+v", n)
	}
}

func TestAccessibilityOfListsChoosingSeveral(t *testing.T) {
	set := NewSet[int]()
	tt := NewTester(sbSeveral(set, nil), 300, 400)
	tt.Click("Row 2")
	clickWith(tt, "Row 4", Shift)
	tree := tt.accessTree()
	if l := accessNode(t, tree, platform.RoleList, ""); l.States&platform.AccessMultiselectable == 0 {
		t.Errorf("the list: %+v", l)
	}
	var chosen []int
	for _, n := range tree.Nodes {
		if n.Role == platform.RoleListItem && n.States&platform.AccessSelected != 0 {
			chosen = append(chosen, n.PosInSet-1)
		}
	}
	if !slices.Equal(chosen, []int{2, 3, 4}) {
		t.Errorf("assistive technology sees %v chosen", chosen)
	}
	// The focus is on the row last chosen.
	var focus platform.AccessNode
	for _, n := range tree.Nodes {
		if n.ID == tree.Focus {
			focus = n
		}
	}
	if focus.PosInSet != 5 {
		t.Errorf("the focus is on %+v", focus)
	}
}
