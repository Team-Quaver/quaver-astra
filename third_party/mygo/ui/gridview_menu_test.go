package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

// A right-click on a cell between a change of the items and the next
// frame acts on the items the app has then, as on a List's rows: a cell
// whose item went chooses nothing and opens no menu; a cell whose item
// moved chooses its item, with its menu. A click too.
func TestGridViewRightClickAfterItemsChanged(t *testing.T) {
	items := NewSignalFunc([]string{"a", "b", "c", "d", "e", "f"}, nil)
	set := NewSet[string]()
	menuOf := ""
	tt := NewTester(func() {
		GridView(items, pathKey, func(s string, r ListRow) {
			Text("Cell " + s)
			r.Element().ContextMenu(func(m *Menu) {
				menuOf = s
				m.Item("Delete")
			})
		}).CellSize(100, 60).SelectMany(set).Style(style.Padding(0))
	}, 448, 300)
	f, _ := tt.Find("Cell f")
	items.Set([]string{"a", "b"})
	tt.RightClickAt(f.Center())
	if set.PeekLen() != 0 || tt.Menu() != nil {
		t.Errorf("right-click on an item gone: chose %v, menu %v", set.PeekKeys(), tt.Menu())
	}
	tt.CloseMenu()
	items.Set([]string{"a", "b", "c", "d"})
	tt.Frame()
	b, _ := tt.Find("Cell b")
	items.Set([]string{"x", "y", "a", "b", "c", "d"})
	tt.RightClickAt(b.Center())
	if got := set.PeekKeys(); !slices.Equal(got, []string{"b"}) || menuOf != "b" {
		t.Errorf("right-click on b with items added before it: chose %v, menu of %q", got, menuOf)
	}
	tt.CloseMenu()
	tt.Click("Cell a")
	b, _ = tt.Find("Cell b")
	items.Set([]string{"v", "w", "x", "y", "a", "b", "c", "d"})
	tt.ClickAt(b.Center())
	if got := set.PeekKeys(); !slices.Equal(got, []string{"b"}) {
		t.Errorf("click on b with items added before it: chose %v", got)
	}
}

// The menu key, and Shift+F10, open the context menu of the item chosen
// in the focused grid, below its cell, as in a List; with none chosen,
// the grid's own.
func TestGridViewMenuKeyOpensChosenItemsMenu(t *testing.T) {
	for _, multi := range []bool{false, true} {
		t.Run(map[bool]string{false: "one", true: "several"}[multi], func(t *testing.T) {
			menuOf := -1
			tt := NewTester(func() {
				g := GridView(ints(8), self, func(i int, r ListRow) {
					Textf("Cell %d", i)
					r.Element().ContextMenu(func(m *Menu) {
						menuOf = i
						m.Item("Delete")
					})
				}).CellSize(100, 60).Style(style.Padding(0))
				if multi {
					g.SelectMany(NewSet[int]())
				} else {
					g.Select(NewSignal(-1))
				}
				g.ContextMenu(func(m *Menu) {
					menuOf = -2
					m.Item("New")
				})
			}, 448, 300)
			tt.Key(0, KeyTab)
			tt.Key(0, KeyContextMenu)
			if got := tt.Menu(); !slices.Equal(got, []string{"New"}) {
				t.Fatalf("the menu key with no item chosen opened %q, want the grid's", got)
			}
			tt.CloseMenu()
			tt.Click("Cell 1")
			tt.Key(0, KeyDown)
			tt.Key(0, KeyContextMenu)
			if got := tt.Menu(); !slices.Equal(got, []string{"Delete"}) || menuOf != 5 {
				t.Fatalf("the menu key opened %q for item %d, want Cell 5's", got, menuOf)
			}
			cell, _ := tt.Find("Cell 5")
			if at := tt.h.menuAt; at.Y < cell.Y || at.Y > cell.Y+60+8 {
				t.Errorf("the menu at %v, not below Cell 5 at %+v", at, cell)
			}
			tt.CloseMenu()
			tt.Key(Shift, KeyF10)
			if err := tt.ChooseMenuItem("Delete"); err != nil || menuOf != 5 {
				t.Fatalf("Shift+F10: %v, item %d", err, menuOf)
			}
		})
	}
}

// After the items are reordered, which keeps each cell by its key and
// moves it to the row showing its item, the menu key opens the menu of
// the item chosen, below its cell where it went.
func TestGridViewMenuKeyAfterAReorder(t *testing.T) {
	items := NewSignalFunc([]int{0, 1, 2, 3, 4, 5, 6, 7}, nil)
	menuOf := -1
	tt := NewTester(func() {
		GridView(items, self, func(i int, r ListRow) {
			Textf("Cell %d", i)
			r.Element().ContextMenu(func(m *Menu) {
				menuOf = i
				m.Item("Delete")
			})
		}).CellSize(100, 60).Style(style.Padding(0)).Select(NewSignal(-1))
	}, 448, 300)
	tt.Click("Cell 1")
	items.Set([]int{7, 6, 5, 4, 3, 2, 1, 0})
	tt.Frame()
	tt.Key(0, KeyContextMenu)
	if got := tt.Menu(); !slices.Equal(got, []string{"Delete"}) || menuOf != 1 {
		t.Fatalf("the menu key opened %q for item %d, want Cell 1's", got, menuOf)
	}
	cell, _ := tt.Find("Cell 1")
	if at := tt.h.menuAt; at.Y < cell.Y || at.Y > cell.Y+60+8 {
		t.Errorf("the menu at %v, not below Cell 1 at %+v", at, cell)
	}
}
