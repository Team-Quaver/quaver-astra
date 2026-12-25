package ui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// A right-click between a change of the items and the next frame chooses
// by the items the app has then: a row whose item went is not chosen, and
// opens no menu; a row whose item moved is chosen as its item, with its
// menu.
func TestRightClickAfterRowsChanged(t *testing.T) {
	items := NewSignalFunc([]string{"a", "b", "c", "d", "e"}, nil)
	set := NewSet[string]()
	menuRow := ""
	tt := NewTester(func() {
		List(items, func(s string) string { return s }, func(s string, r ListRow) {
			Text("Row " + s)
			r.Element().ContextMenu(func(m *Menu) {
				menuRow = s
				m.Item("Delete")
			})
		}).RowHeight(20).SelectMany(set)
	}, 300, 400)
	e, _ := tt.Find("Row e")
	items.Set([]string{"a", "b"})
	tt.RightClickAt(e.Center())
	if set.PeekLen() != 0 || tt.Menu() != nil {
		t.Errorf("right-click on a row gone: chose %v, menu %v", set.PeekKeys(), tt.Menu())
	}
	tt.CloseMenu()
	items.Set([]string{"a", "b", "c", "d"})
	tt.Frame()
	b, _ := tt.Find("Row b")
	items.Set([]string{"x", "y", "a", "b", "c", "d"})
	tt.RightClickAt(b.Center())
	if got := set.PeekKeys(); !slices.Equal(got, []string{"b"}) || menuRow != "b" {
		t.Errorf("right-click on b with rows added above: chose %v, menu of %q", got, menuRow)
	}
	tt.CloseMenu()
	// A click as well.
	tt.Click("Row a")
	b, _ = tt.Find("Row b")
	items.Set([]string{"v", "w", "x", "y", "a", "b", "c", "d"})
	tt.ClickAt(b.Center())
	if got := set.PeekKeys(); !slices.Equal(got, []string{"b"}) {
		t.Errorf("click on b with rows added above: chose %v", got)
	}
}

// laMenuList is a list of six rows with menus, and a menu of its own.
func laMenuList(menuRow *int) func(l *ListElement[int, int]) {
	return func(l *ListElement[int, int]) {
		l.ContextMenu(func(m *Menu) {
			*menuRow = -2
			m.Item("New")
		})
	}
}

// The menu key, and Shift+F10, open the context menu of the row chosen
// in the focused list, below the row, as a right-click on it opens it at
// the pointer.
func TestMenuKeyOpensChosenRowsMenu(t *testing.T) {
	for _, multi := range []bool{false, true} {
		t.Run(fmt.Sprint("several ", multi), func(t *testing.T) {
			menuRow := -1
			tt := NewTester(func() {
				l := List(ints(6), self, func(i int, r ListRow) {
					Textf("Row %d", i)
					r.Element().ContextMenu(func(m *Menu) {
						menuRow = i
						m.Item("Delete")
					})
				}).RowHeight(30)
				if multi {
					l.SelectMany(NewSet[int]())
				} else {
					l.Select(NewSignal(-1))
				}
				laMenuList(&menuRow)(l)
			}, 300, 300)
			tt.Click("Row 2")
			tt.Key(0, KeyDown)
			tt.Key(0, KeyContextMenu)
			if got := tt.Menu(); !slices.Equal(got, []string{"Delete"}) || menuRow != 3 {
				t.Fatalf("the menu key opened %q for row %d, want Row 3's", got, menuRow)
			}
			row := tt.e.absRect(nodeOfRowAt(tt, 3))
			if at := tt.h.menuAt; at.X < row.X-1 || at.X > row.X+row.W || at.Y < row.Y+row.H-1 || at.Y > row.Y+row.H+8 {
				t.Errorf("the menu at %v, not below Row 3 at %+v", at, row)
			}
			tt.CloseMenu()
			tt.Key(Shift, KeyF10)
			if err := tt.ChooseMenuItem("Delete"); err != nil || menuRow != 3 {
				t.Fatalf("Shift+F10: %v, row %d", err, menuRow)
			}
		})
	}
}

// Without a row chosen, the menu key opens the list's own menu.
func TestMenuKeyWithoutChosenRow(t *testing.T) {
	menuRow := -1
	tt := NewTester(func() {
		l := List(ints(6), self, func(i int, r ListRow) {
			Textf("Row %d", i)
			r.Element().ContextMenu(func(m *Menu) { m.Item("Delete") })
		}).RowHeight(30).Select(NewSignal(-1))
		laMenuList(&menuRow)(l)
	}, 300, 300)
	tt.Key(0, KeyTab)
	tt.Key(0, KeyContextMenu)
	if got := tt.Menu(); !slices.Equal(got, []string{"New"}) {
		t.Fatalf("the menu key opened %q, want the list's", got)
	}
}

// In a Table, the menu key opens the menu of the chosen row's cells.
func TestMenuKeyOpensChosenTableRowsMenu(t *testing.T) {
	cols := []TableColumn{{Title: "Name"}, {Title: "Size", Width: 80}}
	menuRow := -1
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Table(ints(4), self, cols, func(row, col int) { Textf("r%dc%d", row, col) }).
				Select(NewSignal(-1)).
				CellMenu(func(m *Menu, row, col int) {
					menuRow = row
					m.Item("Open")
				})
		})
	}, 400, 300)
	tt.Click("r1c0")
	tt.Key(0, KeyContextMenu)
	if got := tt.Menu(); !slices.Equal(got, []string{"Open"}) || menuRow != 1 {
		t.Fatalf("the menu key opened %q for row %d, want r1's", got, menuRow)
	}
}

// An app may replace its items between frames, as it reloads its rows.
// What reads the rows before the next frame lays them out (assistive
// technology, a right-click, a drag choosing rows) must not panic.

func TestAccessAfterListStateReset(t *testing.T) {
	items := NewSignalFunc(ints(3), nil)
	sel := NewSignal(0)
	tt := NewTester(func() {
		List(items, self, textRow).Select(sel)
	}, 300, 400)
	tt.Click("Row 1") // the focus on the list, which the tree follows to its row
	tt.e.event(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	items.Set(nil)
	tt.accessTree()
	tt.Frame()
	if tt.HasText("Row 1") {
		t.Errorf("reloaded empty: %q", tt.Texts())
	}
}

func TestRightClickAfterListStateReset(t *testing.T) {
	items := NewSignalFunc(ints(3), nil)
	set := NewSet[int]()
	tt := NewTester(func() {
		List(items, self, func(i int, r ListRow) {
			Textf("Row %d", i)
			r.Element().ContextMenu(func(m *Menu) { m.Item("Delete") })
		}).SelectMany(set)
	}, 300, 400)
	r, _ := tt.Find("Row 1")
	items.Set(nil)
	tt.RightClickAt(r.Center())
	if set.PeekLen() != 0 {
		t.Errorf("chose %v of no rows", set.PeekKeys())
	}
}

func TestDragSelectAfterListStateReset(t *testing.T) {
	items := NewSignalFunc(ints(30), nil)
	set := NewSet[int]()
	tt := NewTester(func() {
		List(items, self, textRow).RowHeight(20).SelectMany(set).DragSelect().Style(style.Height(100))
	}, 300, 400)
	r, _ := tt.Find("Row 1")
	tt.Press(r.Center(), 0)
	tt.MoveTo(Point{r.X, r.Y + 90}) // at the bottom edge, which scrolls each frame
	tt.Frame()
	items.Set(nil)
	tt.Frame()
	tt.MoveTo(Point{r.X, r.Y + 95})
	tt.Frame()
	tt.Release(Point{r.X, r.Y + 95})
}

// A right-click on a row gives its list the keyboard focus, as Finder's
// and Explorer's do: a key then acts on what the menu acted on.
func TestRightClickFocusesList(t *testing.T) {
	items := NewSignalFunc([]string{"a", "b", "c"}, nil)
	set := NewSet[string]()
	text := NewSignal("")
	tt := NewTester(func() {
		Column().Style(style.Grow(1)).Children(func() {
			TextInput(text).Label("Field")
			List(items, func(s string) string { return s }, func(s string, r ListRow) {
				Text("Row " + s)
				r.Element().ContextMenu(func(m *Menu) { m.Item("Cut") })
			}).RowHeight(20).SelectMany(set).Label("Files")
		})
	}, 300, 300)
	tt.Click("Field")
	if !tt.Focused("Field") || tt.Focused("Files") {
		t.Fatal("the field clicked has not the focus")
	}
	if err := tt.RightClick("Row b"); err != nil {
		t.Fatal(err)
	}
	tt.CloseMenu()
	tt.Frame()
	if tt.Focused("Field") || !tt.Focused("Files") {
		t.Error("a right-click on a row leaves its list without the focus")
	}
	if got := set.PeekKeys(); !slices.Equal(got, []string{"b"}) {
		t.Errorf("chose %v", got)
	}
}
