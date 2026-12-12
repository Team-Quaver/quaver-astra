package ui

import (
	"fmt"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// drawnMenuApp is a button and a row with a menu drawn in the window: Open
// (Cmd+O), Pinned (a check), a separator, Move to and Sort by (submenus,
// Sort by's of radio items) and Delete, disabled. hidden leaves the row
// out.
type drawnMenuApp struct {
	chosen []string
	pinned bool
	sort   string
	hidden *Signal[bool]
}

func (a *drawnMenuApp) build(m *Menu) {
	m.Item("Open").Shortcut(Cmd, KeyO).OnClick(func() { a.chosen = append(a.chosen, "Open") })
	m.Item("Pinned").Checked(a.pinned).OnClick(func() { a.pinned = !a.pinned })
	m.Separator()
	m.Submenu("Move to", func(m *Menu) {
		for _, f := range []string{"Desktop", "Documents"} {
			m.Item(f).OnClick(func() { a.chosen = append(a.chosen, "Move to "+f) })
		}
	})
	m.Submenu("Sort by", func(m *Menu) {
		for _, by := range []string{"Name", "Date"} {
			m.Item(by).Radio(a.sort == by).OnClick(func() { a.sort = by })
		}
	})
	m.Item("Delete").Disabled(true).OnClick(func() { a.chosen = append(a.chosen, "Delete") })
}

func (a *drawnMenuApp) view() {
	if a.hidden == nil {
		a.hidden = NewSignal(false)
	}
	Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Gap(10)).Children(func() {
		Button("Edit")
		Show(func() bool { return !a.hidden.Get() }, func() {
			Row().Style(style.Padding(8)).Focusable().Label("Report").Children(func() {
				Text("Report.pdf")
			}).PopoverMenu(a.build)
		})
	})
}

// drawnMenuShows reports whether the drawn menu shows.
func drawnMenuShows(tt *Tester) bool { return tt.HasText("Open") }

// focusIsMenu reports whether the focus is on a menu's panel, as a menu
// the pointer opened has it.
func focusIsMenu(tt *Tester) bool {
	x := tt.e.ext[tt.e.focused]
	return tt.e.focused != 0 && x != nil && x.role == RoleMenu
}

// TestPopoverMenuOpensAtThePointer: a right-click opens the drawn menu
// below and after the pointer, the menu taking the focus; the press that
// opened it does not close it; Open shows its shortcut; a right-click
// elsewhere opens it there.
func TestPopoverMenuOpensAtThePointer(t *testing.T) {
	a := &drawnMenuApp{}
	tt := NewTester(a.view, 400, 300)
	r := box(t, tt, "Report.pdf")
	x, y := r.X+10, r.Y+r.H/2
	tt.RightClickAt(Point{x, y})
	if !drawnMenuShows(tt) {
		t.Fatalf("no menu after a right-click: texts %q", tt.Texts())
	}
	if tt.SystemMenu() != nil {
		t.Errorf("the system shows a menu too: %v", tt.SystemMenu().Items)
	}
	if open := box(t, tt, "Open"); open.X < x || open.Y < y || open.X > x+20 || open.Y > y+20 {
		t.Errorf("Open at %+v, not below and after the click at (%v, %v)", open, x, y)
	}
	if !focusIsMenu(tt) {
		t.Error("the focus is not on the menu as it opens")
	}
	tt.Frame()
	if !drawnMenuShows(tt) {
		t.Fatal("the menu closed after it opened")
	}
	for _, s := range []string{"Pinned", "Move to", "Delete"} {
		if !tt.HasText(s) {
			t.Errorf("no item %q", s)
		}
	}
	keys := "Ctrl+O"
	if runtime.GOOS == "darwin" {
		keys = "⌘O"
	}
	if !tt.HasText(keys) {
		t.Errorf("Open does not show its shortcut %q: %q", keys, tt.Texts())
	}
	// A right-click elsewhere on the row opens it there.
	tt.RightClickAt(Point{x + 250, y})
	if open, _ := tt.Find("Open"); !drawnMenuShows(tt) || open.X+open.W > x+250 {
		t.Errorf("a right-click at %v puts the menu at %+v", x+250, open)
	}
}

// TestPopoverMenuInAScrolledElement: the menu of an element scrolled
// partly out of view opens at the pointer (#894).
func TestPopoverMenuInAScrolledElement(t *testing.T) {
	tt := NewTester(func() {
		ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
				for i := range 60 {
					Text(fmt.Sprintf("Line %d", i))
				}
			}).PopoverMenu(func(m *Menu) { m.Item("Open") })
		})
	}, 400, 300)
	tt.Scroll(Point{200, 150}, 0, 400)
	x, y := float32(100), float32(200)
	tt.RightClickAt(Point{x, y})
	open, ok := tt.Find("Open")
	if !ok {
		t.Fatalf("no menu: %q", tt.Texts())
	}
	if open.X < x || open.Y < y || open.X > x+20 || open.Y > y+20 {
		t.Errorf("Open at %+v, not below and after the click at (%v, %v)", open, x, y)
	}
}

// TestPopoverMenuFlipsAtTheWindowsEdges: in the window's corner the menu
// opens before and above the pointer; right to left, before it.
func TestPopoverMenuFlipsAtTheWindowsEdges(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Justify(style.End), style.Padding(4)).Children(func() {
			Row().Style(style.Padding(8)).Children(func() { Text("Report.pdf") }).PopoverMenu(func(m *Menu) {
				m.Item("Open")
				m.Item("Rename")
			})
		})
	}, 400, 300)
	r := box(t, tt, "Report.pdf")
	x, y := float32(390), r.Y+r.H/2
	tt.RightClickAt(Point{x, y})
	open, ok := tt.Find("Open")
	if !ok {
		t.Fatal("no menu")
	}
	if open.X+open.W > x || open.Y > y {
		t.Errorf("Open at %+v, not before and above the click at (%v, %v) in the window's corner", open, x, y)
	}

	a := &drawnMenuApp{}
	tt = NewTester(a.view, 400, 300)
	tt.SetDirection(RightToLeft)
	r = box(t, tt, "Report.pdf")
	x, y = r.X+r.W-10, r.Y+r.H/2
	tt.RightClickAt(Point{x, y})
	open = box(t, tt, "Open")
	if open.X+open.W > x || open.Y < y {
		t.Errorf("right to left, Open at %+v is not below and before the click at (%v, %v)", open, x, y)
	}
}

// TestPopoverMenuRightToLeftKeys: right to left, Left opens a submenu,
// which opens on the left, and Right closes it.
func TestPopoverMenuRightToLeftKeys(t *testing.T) {
	reachUnavailable(t, false) // skipping Delete, as macOS's and Linux's menus do
	a := &drawnMenuApp{}
	tt := NewTester(a.view, 400, 400)
	tt.SetDirection(RightToLeft)
	tt.Click("Report.pdf")
	tt.Key(0, KeyContextMenu)
	tt.Key(0, KeyEnd)
	tt.Key(0, KeyRight) // not into the submenu, which opens to the left
	wantFocus(t, tt, "Sort by")
	tt.Key(0, KeyLeft)
	wantFocus(t, tt, "Name")
	sort, name := box(t, tt, "Sort by"), box(t, tt, "Name")
	if name.X+name.W > sort.X {
		t.Errorf("the submenu at %+v is not left of its item at %+v", name, sort)
	}
	tt.Key(0, KeyRight)
	wantFocus(t, tt, "Sort by")
}

// TestPopoverMenuCloses: Escape closes the menu, the focus back where it
// was; a press outside, or on the row, closes it, but not one in a
// submenu; the menu goes with its element.
func TestPopoverMenuCloses(t *testing.T) {
	a := &drawnMenuApp{}
	tt := NewTester(a.view, 400, 400)
	tt.Click("Edit")
	wantFocus(t, tt, "Edit")
	tt.RightClick("Report.pdf")
	if tt.Focused("Edit") || !drawnMenuShows(tt) {
		t.Fatal("the menu did not take the focus")
	}
	tt.Key(0, KeyEscape)
	if drawnMenuShows(tt) {
		t.Fatal("Escape left the menu open")
	}
	if !tt.Focused("Edit") {
		t.Error("the focus did not go back to the button it came from")
	}
	tt.RightClick("Report.pdf")
	tt.ClickAt(Point{390, 390})
	if drawnMenuShows(tt) {
		t.Error("a press outside left the menu open")
	}
	tt.RightClick("Report.pdf")
	r := box(t, tt, "Report.pdf")
	tt.ClickAt(Point{r.X + 1, r.Y + 1})
	if drawnMenuShows(tt) {
		t.Error("a press on the row left the menu open")
	}
	// A press in a submenu does not.
	tt.RightClick("Report.pdf")
	tt.Hover("Move to")
	r = box(t, tt, "Desktop")
	tt.Press(Point{r.X + 1, r.Y + 1}, 0)
	if !drawnMenuShows(tt) || !tt.HasText("Desktop") {
		t.Error("a press in the submenu closed the menu")
	}
	tt.Release(Point{r.X + 1, r.Y + 1})
	// The menu goes with its element.
	tt.RightClick("Report.pdf")
	a.hidden.Set(true)
	tt.Frame()
	if drawnMenuShows(tt) {
		t.Error("the menu stays without its element")
	}
}

// TestPopoverMenuAccessibility: the menu the pointer opened has the
// focus; its items read with their places, shortcuts, checks, disabled
// and expandable states; a submenu opened by the keys is named by its
// item, its radio items checked as chosen.
func TestPopoverMenuAccessibility(t *testing.T) {
	reachUnavailable(t, false) // skipping Delete, as macOS's and Linux's menus do
	a := &drawnMenuApp{sort: "Date", pinned: true}
	tt := NewTester(a.view, 400, 400)
	tt.RightClick("Report.pdf")
	tree := tt.Access()
	menu := accessNode(t, tree, platform.RoleMenu, "")
	if !focusIsMenu(tt) {
		t.Error("the focus is not on the menu, which the pointer opened")
	}
	open := accessNode(t, tree, platform.RoleMenuItem, "Open")
	if open.KeyShortcuts == "" || open.PosInSet != 1 || open.SetSize != 5 {
		t.Errorf("Open: %+v", open)
	}
	if n := tree.Nodes[open.Parent]; n.ID != menu.ID {
		t.Errorf("Open is in %q, not the menu", n.Label)
	}
	if pinned := accessNode(t, tree, platform.RoleMenuItemCheckBox, "Pinned"); pinned.States&platform.AccessChecked == 0 {
		t.Error("Pinned is not checked")
	}
	if del := accessNode(t, tree, platform.RoleMenuItem, "Delete"); del.States&platform.AccessDisabled == 0 {
		t.Error("Delete is not disabled")
	}
	if sortBy := accessNode(t, tree, platform.RoleMenuItem, "Sort by"); sortBy.States&platform.AccessExpandable == 0 || sortBy.States&platform.AccessExpanded != 0 {
		t.Errorf("Sort by, closed: states %b", sortBy.States)
	}
	tt.Key(0, KeyEnd)
	tt.Key(0, KeyRight)
	tree = tt.Access()
	if n := accessNode(t, tree, platform.RoleMenuItem, "Sort by"); n.States&platform.AccessExpanded == 0 {
		t.Error("Sort by is not expanded with its submenu open")
	}
	accessNode(t, tree, platform.RoleMenu, "Sort by")
	name := accessNode(t, tree, platform.RoleMenuItemRadio, "Name")
	date := accessNode(t, tree, platform.RoleMenuItemRadio, "Date")
	if name.States&platform.AccessChecked != 0 || date.States&platform.AccessChecked == 0 {
		t.Errorf("radio items: Name %b, Date %b", name.States, date.States)
	}
	wantFocus(t, tt, "Name")
}

// TestPopoverMenuEditItems: a drawn menu's editing items act on the text
// it opened on.
func TestPopoverMenuEditItems(t *testing.T) {
	value := NewSignal("hello")
	cleared := false
	tt := NewTester(func() {
		Column().Style(style.Padding(20)).Children(func() {
			TextInput(value).Label("Name").PopoverMenu(func(m *Menu) {
				m.Item("Clear").OnClick(func() { cleared = true })
				m.Separator()
				m.EditItems()
			})
		})
	}, 400, 300)
	tt.RightClick("Name")
	if !tt.HasText("Select All") || !tt.HasText("Clear") {
		t.Fatalf("no editing items: %q", tt.Texts())
	}
	if err := tt.Click("Select All"); err != nil {
		t.Fatal(err)
	}
	tt.RightClick("Name")
	if err := tt.Click("Copy"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != "hello" || cleared {
		t.Errorf("Select All, Copy: clipboard %q, cleared %v", tt.Clipboard(), cleared)
	}
}

// TestRadioMenuItems: Radio makes items of the system's menus radio
// items.
func TestRadioMenuItems(t *testing.T) {
	sort := "Date"
	tt := NewTester(func() {
		Text("Files").ContextMenu(func(m *Menu) {
			for _, by := range []string{"Name", "Date"} {
				m.Item(by).Radio(sort == by).OnClick(func() { sort = by })
			}
		})
	}, 300, 200)
	tt.RightClick("Files")
	items := tt.SystemMenu().Items
	if items[0].Type != platform.MenuItemRadio || items[0].Checked || !items[1].Checked {
		t.Errorf("items %+v, %+v", items[0], items[1])
	}
	if err := tt.ChooseMenuItem("Name"); err != nil || sort != "Name" {
		t.Errorf("chose Name: %v, sort %q", err, sort)
	}
}

// TestOverlayOpenedByAPress: the press opening an overlay is not outside
// it, as a right-click opening a menu of one's own, even pressed and
// released in one frame.
func TestOverlayOpenedByAPress(t *testing.T) {
	open := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Width(80), style.Height(30)).Label("Card").OnPointer(func(ev PointerEvent) {
				if ev.Kind == PointerPress && ev.Button == 1 {
					open.Set(true)
				}
			})
		})
		Show(open, func() {
			Overlay(func() {
				Text("Panel").Style(style.Position(style.Absolute), style.Left(200), style.Top(100)).OnPressOutside(func() { open.Set(false) })
			})
		})
	}, 400, 300)
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerDown, X: 10, Y: 10, Button: 1, Clicks: 1})
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: 10, Y: 10, Button: 1})
	tt.Frame()
	if !open.Peek() || !tt.HasText("Panel") {
		t.Fatal("the press opening the overlay closed it")
	}
	tt.ClickAt(Point{300, 250})
	if open.Peek() {
		t.Error("a press outside left the overlay open")
	}
}

// TestPopoverMenuInAList: the menu of a list's row, which the list makes
// as it lays out, chooses for its row.
func TestPopoverMenuInAList(t *testing.T) {
	opened := -1
	rows := make([]int, 50)
	for i := range rows {
		rows[i] = i
	}
	tt := NewTester(func() {
		List(rows, func(i int) int { return i }, func(i int, r ListRow) {
			Row().Style(style.Height(28)).Children(func() { Text("Row " + string(rune('A'+i%26))) }).PopoverMenu(func(m *Menu) {
				m.Item("Open row").OnClick(func() { opened = i })
			})
		}).Style(style.Grow(1))
	}, 300, 300)
	tt.RightClick("Row C")
	if err := tt.Click("Open row"); err != nil {
		t.Fatal(err)
	}
	if opened != 2 || tt.HasText("Open row") {
		t.Errorf("opened row %d, menu shows %v", opened, tt.HasText("Open row"))
	}
}

// buttonMenuApp is a button and a menu button whose menu is drawn in the
// window, of drawnMenuApp's items; bottom and end put it at the window's
// bottom and end.
type buttonMenuApp struct {
	drawnMenuApp
	disabled    *Signal[bool]
	bottom, end bool
}

func (a *buttonMenuApp) view() {
	if a.disabled == nil {
		a.disabled = NewSignal(false)
	}
	st := style.Of(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Gap(10), style.Align(style.Start))
	if a.bottom {
		st = style.Of(st, style.Justify(style.End))
	}
	if a.end {
		st = style.Of(st, style.Align(style.End))
	}
	Column().Style(st).Children(func() {
		Button("Edit")
		PopoverMenuButton("Actions", a.build).Disabled(a.disabled)
	})
}

// TestPopoverMenuButtonOpensBelow: the menu opens as the button goes
// down, below it at its start, the menu taking the focus and the button
// expanded; the release leaves it open; the button again closes it,
// giving it the focus back; a disabled button opens none.
func TestPopoverMenuButtonOpensBelow(t *testing.T) {
	a := &buttonMenuApp{}
	tt := NewTester(a.view, 400, 300)
	b := box(t, tt, "Actions")
	tt.Press(b.Center(), 0)
	if !drawnMenuShows(tt) {
		t.Fatalf("no menu as the button goes down: texts %q", tt.Texts())
	}
	if tt.SystemMenu() != nil {
		t.Errorf("the system shows a menu too: %v", tt.SystemMenu().Items)
	}
	if open := box(t, tt, "Open"); open.Y < b.Y+b.H || open.Y > b.Y+b.H+20 || open.X < b.X || open.X > b.X+20 {
		t.Errorf("Open at %+v, not below the button at %+v, at its start", open, b)
	}
	if !focusIsMenu(tt) {
		t.Error("the focus is not on the menu as it opens")
	}
	if n := accessNode(t, tt.Access(), platform.RoleMenuButton, "Actions"); n.States&platform.AccessExpanded == 0 {
		t.Errorf("the button is not expanded with its menu open: states %b", n.States)
	}
	tt.Release(b.Center())
	tt.Frame()
	if !drawnMenuShows(tt) {
		t.Fatal("the menu closed after it opened")
	}
	tt.ClickAt(b.Center())
	if drawnMenuShows(tt) {
		t.Error("pressing the button again left the menu open")
	}
	if !tt.Focused("Actions") {
		t.Error("the focus did not go back to the button")
	}
	if n := accessNode(t, tt.Access(), platform.RoleMenuButton, "Actions"); n.States&platform.AccessExpanded != 0 {
		t.Error("the button is expanded with its menu closed")
	}
	tt.ClickAt(b.Center())
	if !drawnMenuShows(tt) {
		t.Error("the button does not open its menu once closed")
	}
	tt.Key(0, KeyEscape)
	a.disabled.Set(true)
	tt.Frame()
	tt.ClickAt(b.Center())
	if drawnMenuShows(tt) {
		t.Error("a disabled menu button opens its menu")
	}
}

// TestPopoverMenuButtonFlipsAtTheWindowsEdges: with no room below, the
// menu goes above the button; right to left, it lines up with the
// button's right; at the window's end, it stays in the window.
func TestPopoverMenuButtonFlipsAtTheWindowsEdges(t *testing.T) {
	a := &buttonMenuApp{bottom: true}
	tt := NewTester(a.view, 400, 300)
	tt.Click("Actions")
	b := box(t, tt, "Actions")
	open, ok := tt.Find("Open")
	if !ok {
		t.Fatal("no menu")
	}
	if del := box(t, tt, "Delete"); del.Y+del.H > b.Y || open.Y < 0 {
		t.Errorf("Open at %+v, Delete at %+v: not above the button at %+v at the window's bottom", open, del, b)
	}

	a = &buttonMenuApp{}
	tt = NewTester(a.view, 400, 300)
	tt.SetDirection(RightToLeft)
	tt.Click("Actions")
	b, open = box(t, tt, "Actions"), box(t, tt, "Open")
	if open.Y < b.Y+b.H || open.X+open.W > b.X+b.W || open.X+open.W < b.X+b.W-20 {
		t.Errorf("right to left, Open at %+v is not below the button at %+v, at its right", open, b)
	}

	a = &buttonMenuApp{end: true}
	tt = NewTester(a.view, 400, 300)
	tt.Click("Actions")
	b, open = box(t, tt, "Actions"), box(t, tt, "Open")
	if open.Y < b.Y+b.H || open.X+open.W > 400 {
		t.Errorf("at the window's end, Open at %+v is not below the button at %+v, in the window", open, b)
	}
}

// TestPopoverMenuButtonKeyboard: Enter, Space and Down open the menu on
// its first item and Escape closes it, the focus back on the button; the
// keys move as in a context menu; Enter in a submenu chooses; Space
// chooses, Tab closes.
func TestPopoverMenuButtonKeyboard(t *testing.T) {
	reachUnavailable(t, false) // skipping Delete, as macOS's and Linux's menus do
	a := &buttonMenuApp{}
	tt := NewTester(a.view, 400, 400)
	tt.Click("Edit")
	tt.Key(0, KeyTab)
	wantFocus(t, tt, "Actions")
	for _, k := range []Key{KeyEnter, KeySpace, KeyDown} {
		tt.Key(0, k)
		if !drawnMenuShows(tt) {
			t.Fatalf("key %d opened no menu", k)
		}
		wantFocus(t, tt, "Open")
		tt.Key(0, KeyEscape)
		if drawnMenuShows(tt) {
			t.Fatalf("Escape left the menu open")
		}
		if !tt.Focused("Actions") {
			t.Fatalf("key %d: the focus did not go back to the button", k)
		}
	}
	tt.Key(0, KeyDown)
	if b, open := box(t, tt, "Actions"), box(t, tt, "Open"); open.Y < b.Y+b.H {
		t.Errorf("Open at %+v, not below the button at %+v", open, b)
	}
	steps := []struct {
		key  Key
		want string
	}{
		{KeyDown, "Pinned"},
		{KeyDown, "Move to"}, // past the separator
		{KeyDown, "Sort by"},
		{KeyDown, "Open"}, // past Delete, disabled, and round
		{KeyUp, "Sort by"},
		{KeyHome, "Open"},
		{KeyEnd, "Sort by"},
		{KeyRight, "Name"}, // into the submenu
		{KeyDown, "Date"},
		{KeyLeft, "Sort by"}, // out of it
		{KeyUp, "Move to"},
		{KeyEnter, "Desktop"}, // into the submenu
		{KeyEscape, "Move to"},
	}
	for i, s := range steps {
		tt.Key(0, s.key)
		if !drawnMenuShows(tt) {
			t.Fatalf("step %d: the menu closed", i)
		}
		wantFocus(t, tt, s.want)
	}
	tt.Key(0, KeyP)
	wantFocus(t, tt, "Pinned")
	tt.Advance(2 * time.Second)
	tt.Key(0, KeyS)
	wantFocus(t, tt, "Sort by")
	tt.Advance(2 * time.Second)
	tt.Key(0, KeyM)
	tt.Key(0, KeyO)
	wantFocus(t, tt, "Move to")
	tt.Key(0, KeyRight)
	tt.Key(0, KeyDown)
	wantFocus(t, tt, "Documents")
	tt.Key(0, KeyEnter)
	if drawnMenuShows(tt) {
		t.Error("the menu stays after a choice")
	}
	if !slices.Equal(a.chosen, []string{"Move to Documents"}) {
		t.Errorf("chose %q", a.chosen)
	}
	wantFocus(t, tt, "Actions")
	tt.Key(0, KeyEnter)
	tt.Key(0, KeySpace)
	if !slices.Equal(a.chosen, []string{"Move to Documents", "Open"}) || drawnMenuShows(tt) {
		t.Errorf("Space: chose %q, menu shows %v", a.chosen, drawnMenuShows(tt))
	}
	tt.Key(0, KeyEnter)
	tt.Key(0, KeyTab)
	if drawnMenuShows(tt) || !tt.Focused("Actions") {
		t.Errorf("Tab: menu shows %v, button focused %v", drawnMenuShows(tt), tt.Focused("Actions"))
	}
}

// TestPopoverMenuButtonKeysInOneFrame: keys typed quickly, coming in one
// frame, each go where the one before left the menu, in order: Enter
// chooses the item highlighted before the Down after it, which goes to
// the button the focus went back to, opening its menu again.
func TestPopoverMenuButtonKeysInOneFrame(t *testing.T) {
	a := &buttonMenuApp{}
	tt := NewTester(a.view, 400, 400)
	keys := func(ks ...Key) {
		for _, k := range ks {
			tt.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key(k)})
			tt.e.event(platform.SurfaceEvent{Kind: platform.KeyReleased, Key: platform.Key(k)})
		}
		tt.Frame()
	}
	tt.Click("Actions")
	keys(KeyDown, KeyDown, KeyEnter)
	if !a.pinned || drawnMenuShows(tt) {
		t.Errorf("Down, Down and Enter: pinned %v, menu shows %v", a.pinned, drawnMenuShows(tt))
	}
	tt.Click("Actions")
	keys(KeyDown)
	keys(KeyEnter, KeyDown)
	if !slices.Equal(a.chosen, []string{"Open"}) || !a.pinned {
		t.Errorf("Enter and Down: chose %q, pinned %v", a.chosen, a.pinned)
	}
	wantFocus(t, tt, "Open")
}

// TestPopoverMenuButtonPointer: a click chooses an item, the focus back
// on the button the press gave it; a disabled item takes no click; the
// pointer opens a submenu; a press outside closes the menu and goes on
// to what is under the pointer.
func TestPopoverMenuButtonPointer(t *testing.T) {
	a := &buttonMenuApp{}
	tt := NewTester(a.view, 400, 400)
	tt.Click("Edit")
	tt.Click("Actions")
	if err := tt.Click("Pinned"); err != nil {
		t.Fatal(err)
	}
	if !a.pinned || drawnMenuShows(tt) {
		t.Errorf("clicking Pinned: pinned %v, menu shows %v", a.pinned, drawnMenuShows(tt))
	}
	if !tt.Focused("Actions") {
		t.Error("the focus did not go back to the button, which the press gave it")
	}
	tt.Click("Actions")
	tt.Click("Delete")
	if len(a.chosen) != 0 || !drawnMenuShows(tt) {
		t.Errorf("clicking Delete, disabled: chose %q, menu shows %v", a.chosen, drawnMenuShows(tt))
	}
	tt.Hover("Sort by")
	if err := tt.Click("Date"); err != nil {
		t.Fatal(err)
	}
	if a.sort != "Date" || drawnMenuShows(tt) {
		t.Errorf("clicking Date: sort %q, menu shows %v", a.sort, drawnMenuShows(tt))
	}
	tt.Click("Actions")
	tt.ClickAt(box(t, tt, "Edit").Center())
	if drawnMenuShows(tt) || !tt.Focused("Edit") {
		t.Errorf("a press on Edit: menu shows %v, Edit focused %v", drawnMenuShows(tt), tt.Focused("Edit"))
	}
}

// TestPopoverMenuButtonAccessibility: assistive technology sees a menu
// button, which pressing opens, drawn, on its first item, the button
// expanded, the items in the menu with their places and states.
func TestPopoverMenuButtonAccessibility(t *testing.T) {
	a := &buttonMenuApp{drawnMenuApp: drawnMenuApp{sort: "Date", pinned: true}}
	tt := NewTester(a.view, 400, 400)
	n := accessNode(t, tt.Access(), platform.RoleMenuButton, "Actions")
	if n.Actions&platform.ActionPress == 0 || n.States&platform.AccessFocusable == 0 || n.States&platform.AccessExpanded != 0 {
		t.Errorf("the menu button: %+v", n)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: n.ID, Action: platform.AccessPress})
	tt.Frame()
	if !drawnMenuShows(tt) || tt.SystemMenu() != nil {
		t.Fatalf("pressing it: drawn menu %v, system's %v", drawnMenuShows(tt), tt.SystemMenu() != nil)
	}
	wantFocus(t, tt, "Open")
	tree := tt.Access()
	// The menu is named by its button, as ARIA's menu button pattern.
	menu := accessNode(t, tree, platform.RoleMenu, "Actions")
	open := accessNode(t, tree, platform.RoleMenuItem, "Open")
	if open.PosInSet != 1 || open.SetSize != 5 || tree.Nodes[open.Parent].ID != menu.ID {
		t.Errorf("Open: %+v", open)
	}
	if pinned := accessNode(t, tree, platform.RoleMenuItemCheckBox, "Pinned"); pinned.States&platform.AccessChecked == 0 {
		t.Error("Pinned is not checked")
	}
	if sortBy := accessNode(t, tree, platform.RoleMenuItem, "Sort by"); sortBy.States&platform.AccessExpandable == 0 {
		t.Errorf("Sort by: states %b", sortBy.States)
	}
	if n := accessNode(t, tree, platform.RoleMenuButton, "Actions"); n.States&platform.AccessExpanded == 0 {
		t.Error("the button is not expanded with its menu open")
	}
}

// TestPopoverMenuButtonInAToolbar: a menu button that does not fit its
// toolbar has its menu in the overflow menu, as a submenu (a recorded
// change of 1.0: the old one opened the drawn menu below the More
// button), whose items choose as the button's.
func TestPopoverMenuButtonInAToolbar(t *testing.T) {
	chosen := ""
	tt := NewTester(func() {
		Toolbar(func() {
			for _, n := range []string{"Alpha", "Bravo", "Charlie", "Delta"} {
				Button(n)
			}
			PopoverMenuButton("Export", func(m *Menu) {
				for _, as := range []string{"PDF", "PNG"} {
					m.Item("As " + as).OnClick(func() { chosen = as })
				}
			})
		}).Style(style.Width(style.Fill))
	}, 260, 300)
	if tt.HasText("Export") {
		t.Fatal("the menu button fits")
	}
	tt.Click("More")
	if err := tt.ChooseMenuItem("Export", "As PNG"); err != nil {
		t.Fatal(err)
	}
	if chosen != "PNG" {
		t.Errorf("chose %q", chosen)
	}
}
