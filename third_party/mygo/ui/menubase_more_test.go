package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// baseMenuApp is a menu button and a row with a context menu, both
// MenuBases of the same items: Open, Pinned (a check), a separator of
// the app's own, Sort by (a submenu of Name and Date) and Delete,
// disabled.
type baseMenuApp struct {
	open, rowOpen *Signal[bool]
	chosen        []string
	pinned        *Signal[bool]
	sort          *Signal[string]
}

func newBaseMenuApp(sort string, pinned bool) *baseMenuApp {
	return &baseMenuApp{open: NewSignal(false), rowOpen: NewSignal(false), pinned: NewSignal(pinned), sort: NewSignal(sort)}
}

func (a *baseMenuApp) view() {
	Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Gap(10), style.Align(style.Start)).Children(func() {
		Button("Edit")
		m := MenuBase(a.open)
		m.Trigger.Label("Actions").Style(style.Padding(4)).Children(func() { Text("Actions") })
		m.Popup(func(panel Element) { a.items(m, panel) })
		row := Row().Style(style.Padding(8)).Focusable().Label("Report").Children(func() { Text("Report.pdf") })
		rm := ContextMenuBase(row, a.rowOpen)
		rm.Popup(func(panel Element) { a.items(rm, panel) })
	})
}

// items makes the items of m, each a row holding its name.
func (a *baseMenuApp) items(m *MenuParts, panel Element) {
	panel.Style(style.Padding(4))
	item := func(e Element, name string) Element {
		return e.Label(name).Style(style.Padding(4)).Children(func() { Text(name) })
	}
	item(m.Item(), "Open").OnClick(func() { a.chosen = append(a.chosen, "Open") })
	item(m.CheckItem(a.pinned), "Pinned")
	Box().Style(style.Height(1)) // a separator of its own
	sortBy := m.Submenu()
	item(sortBy.Trigger, "Sort by")
	sortBy.Popup(func(panel Element) {
		panel.Style(style.Padding(4))
		for _, by := range []string{"Name", "Date"} {
			item(sortBy.RadioItem(a.sort, by), by)
		}
	})
	item(m.Item(), "Delete").Disabled(true)
}

// menuShows reports whether a menu shows in the window.
func menuShows(tt *Tester) bool {
	for _, n := range tt.accessTree().Nodes {
		if n.Role == platform.RoleMenu {
			return true
		}
	}
	return false
}

// TestMenuBaseKeyboard: the keys move among the items past the
// separator and the disabled ones, going round, into and out of the
// submenu, and to the item whose first letters are typed; Enter chooses,
// closing every menu, the focus back on the button; Enter, Space and Down
// on the button open the menu on its first item; Escape and Tab close it.
func TestMenuBaseKeyboard(t *testing.T) {
	a := newBaseMenuApp("Name", false)
	tt := NewTester(a.view, 400, 400)
	tt.Click("Actions")
	if !a.open.Peek() || !menuShows(tt) {
		t.Fatalf("a click: open %v", a.open.Peek())
	}
	steps := []struct {
		key  Key
		want string
	}{
		{KeyDown, "Open"}, // from none, the first
		{KeyDown, "Pinned"},
		{KeyDown, "Sort by"}, // past the separator
		{KeyDown, "Open"},    // past Delete, disabled, and round
		{KeyUp, "Sort by"},
		{KeyHome, "Open"},
		{KeyEnd, "Sort by"},
		{KeyRight, "Name"}, // into the submenu, on its first item
		{KeyDown, "Date"},
		{KeyLeft, "Sort by"}, // out of it
		{KeyEnter, "Name"},   // into it again
		{KeyEscape, "Sort by"},
	}
	for i, s := range steps {
		tt.Key(0, s.key)
		if !menuShows(tt) {
			t.Fatalf("step %d: the menu closed", i)
		}
		wantFocus(t, tt, s.want)
	}
	if tt.HasText("Date") {
		t.Error("Escape left the submenu open")
	}
	// Typing the first letters of an item goes to it.
	tt.Key(0, KeyP)
	wantFocus(t, tt, "Pinned")

	// Enter in the submenu chooses, closing the menu, and the focus goes
	// back to the button.
	tt.Key(0, KeyEnd)
	tt.Key(0, KeyRight)
	tt.Key(0, KeyDown)
	tt.Key(0, KeyEnter)
	if a.sort.Peek() != "Date" || a.open.Peek() || menuShows(tt) {
		t.Errorf("Enter on Date: sort %q, open %v", a.sort.Peek(), a.open.Peek())
	}
	wantFocus(t, tt, "Actions")
	// Enter on the button opens the menu on its first item; Space chooses.
	tt.Key(0, KeyEnter)
	wantFocus(t, tt, "Open")
	tt.Key(0, KeySpace)
	if !slices.Equal(a.chosen, []string{"Open"}) || a.open.Peek() {
		t.Errorf("Space: chose %q, open %v", a.chosen, a.open.Peek())
	}
	// Down opens it too, and Escape and Tab close it.
	for _, k := range []Key{KeyEscape, KeyTab} {
		tt.Focus("Actions")
		tt.Key(0, KeyDown)
		if !a.open.Peek() {
			t.Fatal("Down did not open the menu")
		}
		tt.Key(0, k)
		if a.open.Peek() || menuShows(tt) || !tt.Focused("Actions") {
			t.Errorf("key %d: open %v, focus back %v", k, a.open.Peek(), tt.Focused("Actions"))
		}
	}
}

// TestMenuBaseUpOpensOnLast: Up on the button opens the menu on its last
// item that can be chosen.
func TestMenuBaseUpOpensOnLast(t *testing.T) {
	a := newBaseMenuApp("Name", false)
	tt := NewTester(a.view, 400, 400)
	tt.Click("Edit")
	tt.Key(0, KeyTab)
	wantFocus(t, tt, "Actions")
	tt.Key(0, KeyUp)
	if !a.open.Peek() || !menuShows(tt) {
		t.Fatalf("Up did not open the menu: open %v", a.open.Peek())
	}
	wantFocus(t, tt, "Sort by")
	tt.Key(0, KeyDown)
	wantFocus(t, tt, "Open")
	tt.Key(0, KeyEscape)
	tt.Key(0, KeyDown)
	wantFocus(t, tt, "Open")
}

// TestMenuBasePointer: the pointer highlights the item it moves onto and
// opens a submenu after its item; a click chooses, closing the menu, but
// not a disabled item; a press on the button or outside closes the menu;
// the app's signal opens it below the button, and closes it.
func TestMenuBasePointer(t *testing.T) {
	a := newBaseMenuApp("Name", false)
	tt := NewTester(a.view, 400, 400)
	tt.Click("Actions")
	tt.Hover("Pinned")
	wantFocus(t, tt, "Pinned")
	tt.Hover("Sort by")
	if !tt.HasText("Date") {
		t.Fatal("the submenu did not open under the pointer")
	}
	r := box(t, tt, "Sort by")
	if d := box(t, tt, "Date"); d.X < r.X+r.W-10 {
		t.Errorf("the submenu at %+v, not after its item at %+v", d, r)
	}
	tt.Click("Date")
	if a.sort.Peek() != "Date" || a.open.Peek() {
		t.Errorf("clicking Date: sort %q, open %v", a.sort.Peek(), a.open.Peek())
	}
	// A disabled item takes no click, and the menu stays.
	tt.Click("Actions")
	tt.ClickAt(box(t, tt, "Delete").Center())
	if len(a.chosen) != 0 || !a.open.Peek() {
		t.Errorf("clicking Delete, disabled: chose %q, open %v", a.chosen, a.open.Peek())
	}
	tt.Click("Pinned")
	if !a.pinned.Peek() || a.open.Peek() {
		t.Errorf("clicking Pinned: pinned %v, open %v", a.pinned.Peek(), a.open.Peek())
	}
	// A press on the button closes it, as one outside does.
	tt.Click("Actions")
	tt.ClickAt(box(t, tt, "Actions").Center())
	if a.open.Peek() || menuShows(tt) {
		t.Error("the button pressed again left the menu open")
	}
	tt.Click("Actions")
	tt.ClickAt(Point{390, 390})
	if a.open.Peek() {
		t.Error("a press outside left the menu open")
	}
	// The app opens it too, below the button, and closes it.
	a.open.Set(true)
	tt.Frame()
	b := box(t, tt, "Actions")
	if o, ok := tt.Find("Open"); !ok || o.Y < b.Y+b.H {
		t.Errorf("opened by the app: Open at %+v, the button at %+v", o, b)
	}
	a.open.Set(false)
	tt.Frame()
	if menuShows(tt) {
		t.Error("closed by the app, the menu shows")
	}
}

// TestMenuBaseAccessibility: assistive technology sees a menu button,
// expanded while its menu shows, which pressing opens on its first item;
// a menu of items with their places in it, a check item checked, a
// disabled item, an item expanding its submenu, which its item names,
// and radio items.
func TestMenuBaseAccessibility(t *testing.T) {
	a := newBaseMenuApp("Date", true)
	tt := NewTester(a.view, 400, 400)
	n := accessNode(t, tt.accessTree(), platform.RoleMenuButton, "Actions")
	if n.Actions&platform.ActionPress == 0 || n.States&platform.AccessExpanded != 0 {
		t.Errorf("the menu button: %+v", n)
	}
	// Pressing it opens the menu, on its first item.
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: n.ID, Action: platform.AccessPress})
	wantFocus(t, tt, "Open")
	tree := tt.accessTree()
	if n := accessNode(t, tree, platform.RoleMenuButton, "Actions"); n.States&platform.AccessExpanded == 0 {
		t.Error("the button is not expanded with its menu open")
	}
	// The menu is named by its button, as ARIA's menu button pattern.
	menu := accessNode(t, tree, platform.RoleMenu, "Actions")
	open := accessNode(t, tree, platform.RoleMenuItem, "Open")
	if open.PosInSet != 1 || open.SetSize != 4 || tree.Nodes[open.Parent].ID != menu.ID {
		t.Errorf("Open: %+v", open)
	}
	if pinned := accessNode(t, tree, platform.RoleMenuItemCheckBox, "Pinned"); pinned.States&platform.AccessChecked == 0 {
		t.Error("Pinned is not checked")
	}
	if del := accessNode(t, tree, platform.RoleMenuItem, "Delete"); del.States&platform.AccessDisabled == 0 {
		t.Error("Delete is not disabled")
	}
	sortBy := accessNode(t, tree, platform.RoleMenuItem, "Sort by")
	if sortBy.States&platform.AccessExpandable == 0 || sortBy.States&platform.AccessExpanded != 0 {
		t.Errorf("Sort by, closed: states %b", sortBy.States)
	}
	tt.Key(0, KeyEnd)
	tt.Key(0, KeyRight)
	tree = tt.accessTree()
	if n := accessNode(t, tree, platform.RoleMenuItem, "Sort by"); n.States&platform.AccessExpanded == 0 {
		t.Error("Sort by is not expanded with its submenu open")
	}
	// The submenu is named by its item.
	accessNode(t, tree, platform.RoleMenu, "Sort by")
	name := accessNode(t, tree, platform.RoleMenuItemRadio, "Name")
	date := accessNode(t, tree, platform.RoleMenuItemRadio, "Date")
	if name.States&platform.AccessChecked != 0 || date.States&platform.AccessChecked == 0 {
		t.Errorf("radio items: Name %b, Date %b", name.States, date.States)
	}
}
