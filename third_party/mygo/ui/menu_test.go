package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// menuApp is a row with a context menu, as a file in a list.
type menuApp struct {
	chosen []string
	pinned *Signal[bool]
	locked *Signal[bool]
	drawn  bool
}

func (a *menuApp) view() {
	if a.pinned == nil {
		a.pinned, a.locked = NewSignal(false), NewSignal(true)
	}
	build := func(m *Menu) {
		m.Item("Open").Shortcut(Cmd, KeyO).OnClick(func() { a.chosen = append(a.chosen, "Open") })
		m.Item("Pinned").Checked(a.pinned.Peek()).OnClick(func() { a.pinned.Set(!a.pinned.Peek()) })
		m.Separator()
		m.Submenu("Move to", func(m *Menu) {
			for _, f := range []string{"Desktop", "Documents"} {
				m.Item(f).OnClick(func() { a.chosen = append(a.chosen, "Move to "+f) })
			}
		})
		m.Item("Delete").Disabled(a.locked.Peek()).OnClick(func() { a.chosen = append(a.chosen, "Delete") })
		m.Submenu("Sort by", func(m *Menu) {
			m.Item("Name")
			m.Item("Date")
		})
	}
	Column().Style(style.Padding(20), style.Gap(10), style.Align(style.Start)).Children(func() {
		row := Row().Style(style.Padding(8)).Focusable().Label("Report.pdf").Children(func() {
			Text("Report.pdf")
		})
		if a.drawn {
			row.PopoverMenu(build)
		} else {
			row.ContextMenu(build)
		}
		Text(func() string {
			if a.pinned.Get() {
				return "pinned"
			}
			return "loose"
		})
		Box().Label("plain").Style(style.Width(60), style.Height(30)).OnClick(func() {})
	})
}

func TestContextMenu(t *testing.T) {
	a := &menuApp{}
	tt := NewTester(a.view, 400, 300)
	if tt.Menu() != nil {
		t.Fatalf("a menu shows before any click: %q", tt.Menu())
	}
	if err := tt.RightClick("Report.pdf"); err != nil {
		t.Fatal(err)
	}
	if got, want := tt.Menu(), []string{"Open", "Pinned", "-", "Move to", "Delete", "Sort by"}; !slices.Equal(got, want) {
		t.Fatalf("menu %q, want %q", got, want)
	}
	items := tt.SystemMenu().Items
	if items[0].Accelerator != accelerator(Cmd, KeyO) || items[0].Accelerator == "" {
		t.Errorf("Open shows the shortcut %q", items[0].Accelerator)
	}
	if items[1].Type != platform.MenuItemCheckbox || items[1].Checked {
		t.Errorf("Pinned is %+v, an unchecked check box item", items[1])
	}
	if items[4].Enabled {
		t.Error("Delete is enabled while locked")
	}
	if err := tt.ChooseMenuItem("Delete"); err == nil {
		t.Error("chose a disabled item")
	}
	if err := tt.ChooseMenuItem("Pinned"); err != nil {
		t.Fatal(err)
	}
	if tt.Menu() != nil {
		t.Error("the menu stays after a choice")
	}
	if !a.pinned.Peek() || !tt.HasText("pinned") {
		t.Errorf("choosing Pinned left pinned %v, texts %q", a.pinned.Peek(), tt.Texts())
	}
	tt.RightClick("Report.pdf")
	if !tt.SystemMenu().Items[1].Checked {
		t.Error("Pinned has no check mark once pinned")
	}
	if err := tt.ChooseMenuItem("Move to", "Documents"); err != nil {
		t.Fatal(err)
	}
	a.locked.Set(false)
	tt.RightClick("Report.pdf")
	if err := tt.ChooseMenuItem("Delete"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"Move to Documents", "Delete"}; !slices.Equal(a.chosen, want) {
		t.Errorf("chosen %q, want %q", a.chosen, want)
	}
	tt.RightClick("Report.pdf")
	tt.CloseMenu()
	if len(a.chosen) != 2 {
		t.Errorf("closing the menu chose %q", a.chosen[2:])
	}
	tt.RightClick("plain")
	if tt.Menu() != nil {
		t.Errorf("a right-click on an element without a menu: menu %q", tt.Menu())
	}
	// The menu key opens it for the focus.
	tt.Focus("Report.pdf")
	tt.Key(0, KeyContextMenu)
	if tt.Menu() == nil {
		t.Error("the menu key opened no menu")
	}
}

func TestInnermostContextMenu(t *testing.T) {
	var got string
	tt := NewTester(func() {
		Column().Style(style.Padding(20)).Children(func() {
			Text("outer")
			Box().Style(style.Padding(10)).Children(func() {
				Text("inner")
			}).ContextMenu(func(m *Menu) { m.Item("Inner").OnClick(func() { got = "inner" }) })
		}).ContextMenu(func(m *Menu) { m.Item("Outer").OnClick(func() { got = "outer" }) })
	}, 300, 300)
	tt.RightClick("inner")
	if !slices.Equal(tt.Menu(), []string{"Inner"}) {
		t.Errorf("menu %q over the inner element", tt.Menu())
	}
	tt.ChooseMenuItem("Inner")
	tt.RightClick("outer")
	tt.ChooseMenuItem("Outer")
	if got != "outer" {
		t.Errorf("got %q", got)
	}
}

func TestMenuButton(t *testing.T) {
	var got []string
	tt := NewTester(func() {
		MenuButton("Edit", func(m *Menu) {
			m.Item("Copy").OnClick(func() { got = append(got, "copy") })
		})
	}, 300, 300)
	tt.Click("Edit")
	if !slices.Equal(tt.Menu(), []string{"Copy"}) {
		t.Fatalf("menu %q", tt.Menu())
	}
	tt.ChooseMenuItem("Copy")
	tt.Focus("Edit")
	tt.Key(0, KeyDown)
	if tt.Menu() == nil {
		t.Error("Down opened no menu")
	}
	for _, n := range tt.accessTree().Nodes {
		if n.Label == "Edit" && n.Role != RoleMenuButton {
			t.Errorf("Edit's role is %v", n.Role)
		}
	}
	// Without the system's menus, it is drawn.
	tt.CloseMenu()
	tt.SetSystemMenus(false)
	tt.Click("Edit")
	if !tt.HasText("Copy") {
		t.Errorf("no menu drawn: %q", tt.Texts())
	}
	tt.Click("Copy")
	if !slices.Equal(got, []string{"copy", "copy"}) || tt.HasText("Copy") {
		t.Errorf("got %q, texts %q", got, tt.Texts())
	}
}

// wantFocus fails unless the element labeled s has the focus.
func wantFocus(t *testing.T, tt *Tester, s string) {
	t.Helper()
	if !tt.Focused(s) {
		var at string
		if f := tt.e.focused; f != 0 && tt.e.ext[f] != nil {
			at = tt.e.ext[f].label
		}
		t.Fatalf("the focus is on %q, not %q", at, s)
	}
}

func TestPopoverMenuKeyboard(t *testing.T) {
	reachUnavailable(t, false) // skipping Delete, as macOS's and Linux's menus do
	a := &menuApp{drawn: true}
	tt := NewTester(a.view, 400, 400)
	tt.Click("Report.pdf")
	wantFocus(t, tt, "Report.pdf")
	tt.Key(0, KeyContextMenu)
	if !tt.HasText("Open") {
		t.Fatal("the menu key opened no menu")
	}
	r, open := box(t, tt, "Report.pdf"), box(t, tt, "Open")
	if open.Y < r.Y || open.Y > r.Y+r.H+20 {
		t.Errorf("Open at %+v, not below the row's top at %+v", open, r)
	}
	wantFocus(t, tt, "Open")
	steps := []struct {
		key  Key
		want string
	}{
		{KeyDown, "Pinned"},
		{KeyDown, "Move to"}, // past the separator
		{KeyDown, "Sort by"}, // past Delete, disabled
		{KeyDown, "Open"},    // round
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
		if !tt.HasText("Open") {
			t.Fatalf("step %d: the menu closed", i)
		}
		wantFocus(t, tt, s.want)
	}
	if tt.HasText("Desktop") {
		t.Error("Escape left the submenu open")
	}
	// Typing the first letters of an item goes to it.
	tt.Key(0, KeyP)
	wantFocus(t, tt, "Pinned")
	tt.Advance(2 * time.Second)
	tt.Key(0, KeyS)
	wantFocus(t, tt, "Sort by")
	tt.Advance(2 * time.Second)
	tt.Key(0, KeyM)
	tt.Key(0, KeyO)
	wantFocus(t, tt, "Move to")
	tt.Advance(2 * time.Second)
	tt.Key(0, KeyD) // Delete is disabled
	wantFocus(t, tt, "Move to")

	// Enter in the submenu chooses, and the focus goes back to the row.
	tt.Key(0, KeyRight)
	tt.Key(0, KeyDown)
	wantFocus(t, tt, "Documents")
	tt.Key(0, KeyEnter)
	if tt.HasText("Open") {
		t.Error("the menu stays after a choice")
	}
	if !slices.Equal(a.chosen, []string{"Move to Documents"}) {
		t.Errorf("chose %q", a.chosen)
	}
	wantFocus(t, tt, "Report.pdf")

	// Space chooses too, and Shift+F10 opens it.
	tt.Key(Shift, KeyF10)
	wantFocus(t, tt, "Open")
	tt.Key(0, KeySpace)
	if !slices.Equal(a.chosen, []string{"Move to Documents", "Open"}) || tt.HasText("Pinned") {
		t.Errorf("Space: chose %q", a.chosen)
	}
	// Escape closes the menu, and Tab too.
	for _, k := range []Key{KeyEscape, KeyTab} {
		tt.Key(0, KeyContextMenu)
		tt.Key(0, k)
		if tt.HasText("Pinned") {
			t.Errorf("key %d left the menu open", k)
		}
		wantFocus(t, tt, "Report.pdf")
	}
}

func TestPopoverMenuPointer(t *testing.T) {
	a := &menuApp{drawn: true}
	tt := NewTester(a.view, 400, 400)
	r := box(t, tt, "Report.pdf")
	tt.RightClickAt(Point{r.X + 30, r.Y + 5})
	if o := box(t, tt, "Open"); o.Y < r.Y+5 || o.X < r.X+30-0.5 {
		t.Errorf("Open at %v, not at the pointer", o)
	}
	// Hovering a submenu's item opens it, and another closes it.
	tt.Hover("Move to")
	if !tt.HasText("Desktop") {
		t.Fatal("hovering Move to opened no submenu")
	}
	mv, d := box(t, tt, "Move to"), box(t, tt, "Desktop")
	if d.X < mv.X+mv.W-8 {
		t.Errorf("the submenu at %v is not right of its item at %v", d, mv)
	}
	tt.Hover("Open")
	if tt.HasText("Desktop") {
		t.Error("the submenu stays as the pointer moved to another item")
	}
	tt.Hover("Move to")
	tt.Click("Desktop")
	if !slices.Equal(a.chosen, []string{"Move to Desktop"}) || tt.HasText("Open") {
		t.Errorf("chose %q, menu shows %v", a.chosen, tt.HasText("Open"))
	}
	// A press outside closes it, and goes on to what it is on.
	tt.RightClick("Report.pdf")
	tt.Click("plain")
	if tt.HasText("Open") {
		t.Error("a press outside left the menu open")
	}
	// A press on a disabled item does nothing.
	tt.RightClick("Report.pdf")
	tt.Click("Delete")
	if !tt.HasText("Open") || len(a.chosen) != 1 {
		t.Errorf("a click on a disabled item: chose %q", a.chosen)
	}
}

func TestPopoverMenuSameLetterAgain(t *testing.T) {
	tt := NewTester(func() {
		PopoverMenuButton("Edit", func(m *Menu) {
			for _, s := range []string{"Open", "Copy", "Cut", "Close"} {
				m.Item(s)
			}
		})
	}, 400, 400)
	tt.Click("Edit")
	for i, want := range []string{"Copy", "Cut", "Close", "Copy"} {
		tt.Key(0, KeyC)
		if !tt.Focused(want) {
			t.Fatalf("c typed %d times did not go to %q", i+1, want)
		}
	}
	tt.Advance(2 * typePause)
	for i, s := range []struct {
		key  Key
		want string
	}{{KeyC, "Cut"}, {KeyL, "Close"}} {
		tt.Key(0, s.key)
		if !tt.Focused(s.want) {
			t.Fatalf("letter %d of cl did not go to %q", i+1, s.want)
		}
	}
}

func TestPopoverMenuButtonOpensBelowAndFlips(t *testing.T) {
	for _, bottom := range []bool{false, true} {
		tt := NewTester(func() {
			st := style.Of(style.Height(style.Fill), style.Padding(10))
			if bottom {
				st = style.Of(st, style.Justify(style.End))
			}
			Column().Style(st).Children(func() {
				PopoverMenuButton("Edit", func(m *Menu) {
					m.Item("Copy")
					m.Item("Paste")
				})
			})
		}, 300, 300)
		tt.Click("Edit")
		b, cp := box(t, tt, "Edit"), box(t, tt, "Copy")
		if !bottom && cp.Y < b.Y+b.H {
			t.Errorf("Copy at %v, not below the button at %v", cp, b)
		}
		if bottom && cp.Y > b.Y {
			t.Errorf("Copy at %v, not above the button at %v at the bottom", cp, b)
		}
		// The button again closes it.
		tt.Click("Edit")
		if tt.HasText("Copy") {
			t.Error("the button pressed again left its menu open")
		}
	}
}

func TestPopoverMenuMakesOnlyItsNodes(t *testing.T) {
	tt := NewTester(func() {
		Column().Children(func() {
			for i := range 200 {
				Button("b" + string(rune('a'+i%26)))
			}
			PopoverMenuButton("Edit", func(m *Menu) {
				m.Item("Copy")
				m.Item("Paste")
			})
		})
	}, 300, 300)
	before := tt.Stats()
	tt.Click("Edit")
	d := diff(tt.Stats(), before)
	if d.Arranged > 10 || d.Painted > 20 {
		t.Errorf("opening a menu laid out or painted the view: %+v", d)
	}
}
