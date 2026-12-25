package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// accessCell makes a cell of a table showing its name.
func accessCell(name string) Element {
	return Box().Role(RoleCell).Label(name).Style(style.Padding(4)).Children(func() { Text(name) })
}

// A spreadsheet of 10,000 rows made only where it shows tells assistive
// technology its size and which of all its rows and cells are, and that
// several rows are chosen: the grid holds its rows' and cells' choice, as
// ARIA's grid does its gridcells' aria-selected.
func TestAccessGrid(t *testing.T) {
	chosen := NewSet(4120, 4121)
	cells := NewSet("C4122")
	tt := NewTester(func() {
		Column().Role(RoleGrid).Label("Sheet").RowCount(10001).ColumnCount(3).Multiselectable(true).Children(func() {
			Row().Role(RoleRow).Label("A B C").RowIndex(1).Children(func() {
				for _, col := range []string{"A", "B", "C"} {
					Box().Role(RoleColumnHeader).Label(col)
				}
			})
			for r := 4119; r < 4122; r++ {
				Row().Role(RoleRow).Label(fmt.Sprintf("A%d C%d", r+1, r+1)).RowIndex(r + 2).AccessSelected(func() bool { return chosen.Has(r) }).Children(func() {
					accessCell(fmt.Sprintf("A%d", r+1))
					// Column B is left out, as scrolled away.
					c := fmt.Sprintf("C%d", r+1)
					accessCell(c).ColumnIndex(3).AccessSelected(func() bool { return cells.Has(c) })
				})
			}
		})
		Column().Role(RoleTable).Label("Plain").Children(func() {
			Row().Role(RoleRow).Children(func() { accessCell("x") })
		})
	}, 400, 400)

	grid := accessOf(t, tt, RoleGrid, "Sheet")
	if grid.RowCount != 10001 || grid.ColumnCount != 3 || !grid.Multiselectable || !grid.Selectable {
		t.Errorf("the grid: %+v", grid)
	}
	for r, want := range map[int]bool{4120: false, 4121: true, 4122: true} {
		row := accessOf(t, tt, RoleRow, fmt.Sprintf("A%d C%d", r, r))
		if row.RowIndex != r+1 || !row.Selectable || row.Selected != want || row.Checked {
			t.Errorf("row %d: %+v", r, row)
		}
	}
	if head := accessOf(t, tt, RoleRow, "A B C"); head.RowIndex != 1 || head.Selectable {
		t.Errorf("the header row: %+v", head)
	}
	if c := accessOf(t, tt, RoleCell, "C4122"); c.ColumnIndex != 3 || !c.Selectable || !c.Selected {
		t.Errorf("C4122: %+v", c)
	}
	if c := accessOf(t, tt, RoleCell, "A4122"); c.ColumnIndex != 0 || c.Selectable {
		t.Errorf("A4122: %+v", c)
	}
	// A table whose rows and cells say nothing of a choice chooses none.
	if p := accessOf(t, tt, RoleTable, "Plain"); p.Selectable {
		t.Errorf("the plain table: %+v", p)
	}
	// The word for a chosen cell, for VoiceOver, which reads no chosen
	// state of a cell.
	if s := tt.accessTree().Selected; s != "selected" {
		t.Errorf("the tree's word for a chosen cell is %q", s)
	}
	// Choosing one alone.
	chosen.Delete(4120)
	tt.Frame()
	if row := accessOf(t, tt, RoleRow, "A4121 C4121"); row.Selected {
		t.Errorf("row 4121 is still chosen: %+v", row)
	}
}

// The platforms read the choice among rows, items, tabs and cells as
// AccessChecked where they are AccessSelectable: what the window gives
// them says AccessSelected so.
func TestAccessSelectedToPlatforms(t *testing.T) {
	tree := &platform.AccessTree{Nodes: []platform.AccessNode{
		{Role: platform.RoleRow, States: platform.AccessSelectable | platform.AccessSelected},
		{Role: platform.RoleCell, States: platform.AccessSelectable},
		{Role: platform.RoleTab, States: platform.AccessSelected},
		{Role: platform.RoleButton, States: platform.AccessSelected},
	}}
	platformChoice(tree)
	want := []platform.AccessStates{
		platform.AccessSelectable | platform.AccessChecked,
		platform.AccessSelectable,
		platform.AccessChecked,
		platform.AccessSelected,
	}
	for i, n := range tree.Nodes {
		if n.States != want[i] {
			t.Errorf("node %d (%v): states %b, want %b", i, n.Role, n.States, want[i])
		}
	}
}

// The buttons opening a menu as they are pressed tell assistive
// technology so (aria-haspopup="menu"), with no HasPopup of the app's
// (#1434); HasPopup before or after wins over it, and an element with a
// context menu tells nothing.
func TestMenuButtonHasPopup(t *testing.T) {
	open := NewSignal(false)
	build := func(m *Menu) { m.Item("Duplicate") }
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Gap(10), style.Align(style.Start)).Children(func() {
			MenuButton("Sort by", build)
			PopoverMenuButton("View", build)
			ButtonBase().Label("More").Style(style.Padding(4)).Children(func() { Text("…") }).Menu(build)
			ButtonBase().Label("Options").Style(style.Padding(4)).Children(func() { Text("⋯") }).PopoverMenuButton(build)
			m := MenuBase(open)
			m.Trigger.Label("Actions").Style(style.Padding(4)).Children(func() { Text("Actions") })
			m.Popup(func(panel Element) { m.Item().Children(func() { Text("Open") }) })
			MenuButton("Share", build).HasPopup(PopupDialog)
			ButtonBase().Label("Plain").Style(style.Padding(4)).Children(func() { Text("Plain") }).HasPopup(PopupNone).Menu(build)
			Row().Style(style.Padding(8)).Focusable().Label("Report").Children(func() { Text("Report.pdf") }).ContextMenu(build)
		})
	}, 400, 600)
	for name, want := range map[string]Popup{
		"Sort by": PopupMenu, "View": PopupMenu, "More": PopupMenu, "Options": PopupMenu, "Actions": PopupMenu,
		"Share": PopupDialog, "Plain": PopupNone,
	} {
		info, ok := tt.AccessByRole(RoleMenuButton, name)
		if !ok {
			t.Errorf("no menu button %q", name)
			continue
		}
		if info.HasPopup != want {
			t.Errorf("%q: HasPopup = %d, want %d", name, info.HasPopup, want)
		}
	}
	if info, ok := tt.AccessNamed("Report"); !ok || info.HasPopup != PopupNone {
		t.Errorf("the row with a context menu: %+v", info)
	}
	// A drawn menu's button is expanded while its menu shows, and still
	// opens a menu.
	if info, _ := tt.AccessByRole(RoleMenuButton, "View"); info.Expanded {
		t.Error("View is expanded before its menu opens")
	}
	if err := tt.Click("View"); err != nil {
		t.Fatal(err)
	}
	if info, _ := tt.AccessByRole(RoleMenuButton, "View"); !info.Expanded || info.HasPopup != PopupMenu {
		t.Errorf("View with its menu open: %+v", info)
	}
}
