package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// drawingMenus is view in a window that draws its menus (PopoverMenus).
func drawingMenus(view func()) func() {
	return func() {
		Current().SetMenuPresentation(PopoverMenus)
		view()
	}
}

// wantDrawn fails unless a menu showing item is drawn in the window, and
// the system's shows none.
func wantDrawn(t *testing.T, tt *Tester, item string) {
	t.Helper()
	if tt.SystemMenu() != nil || !tt.HasText(item) {
		t.Fatalf("the system's menu %v; drawn %q: %q", tt.Menu(), item, tt.Texts())
	}
}

// rightClickField right-clicks the middle of the field labeled s.
func rightClickField(t *testing.T, tt *Tester, s string) {
	t.Helper()
	tt.RightClickAt(box(t, tt, s).Center())
}

// TestMenuPresentationContextMenu: PopoverMenus draws a ContextMenu in
// the window, which a click chooses from; SystemMenus has the system's
// show it again.
func TestMenuPresentationContextMenu(t *testing.T) {
	drawn := NewSignal(true)
	var chosen []string
	tt := NewTester(func() {
		Effect(func() {
			p := SystemMenus
			if drawn.Get() {
				p = PopoverMenus
			}
			Current().SetMenuPresentation(p)
		})
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20)).Children(func() {
			Row().Style(style.Padding(8)).Children(func() { Text("Report.pdf") }).ContextMenu(func(m *Menu) {
				m.Item("Open").OnClick(func() { chosen = append(chosen, "Open") })
				m.Separator()
				m.Submenu("Move to", func(m *Menu) {
					m.Item("Desktop").OnClick(func() { chosen = append(chosen, "Desktop") })
				})
			})
		})
	}, 400, 300)
	tt.RightClick("Report.pdf")
	wantDrawn(t, tt, "Open")
	tt.Hover("Move to")
	tt.Click("Desktop")
	if !slices.Equal(chosen, []string{"Desktop"}) || tt.HasText("Open") {
		t.Fatalf("chose %q; menu still drawn %v", chosen, tt.HasText("Open"))
	}
	tt.RightClick("Report.pdf")
	tt.Click("Open")
	if !slices.Equal(chosen, []string{"Desktop", "Open"}) {
		t.Fatalf("chose %q", chosen)
	}
	// Back to the system's.
	drawn.Set(false)
	tt.Frame()
	tt.RightClick("Report.pdf")
	if tt.SystemMenu() == nil || tt.HasText("Open") {
		t.Fatalf("SystemMenus: system menu %v, drawn %v", tt.SystemMenu() != nil, tt.HasText("Open"))
	}
}

// TestMenuPresentationMenuButton: a menu button's menu is drawn, and a
// second press closes it.
func TestMenuPresentationMenuButton(t *testing.T) {
	var chosen string
	tt := NewTester(drawingMenus(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Align(style.Start)).Children(func() {
			MenuButton("Actions", func(m *Menu) {
				m.Item("Duplicate").OnClick(func() { chosen = "Duplicate" })
			})
		})
	}), 400, 300)
	tt.Click("Actions")
	wantDrawn(t, tt, "Duplicate")
	tt.Click("Actions")
	if tt.HasText("Duplicate") {
		t.Fatal("a second press left the menu open")
	}
	tt.Click("Actions")
	tt.Click("Duplicate")
	if chosen != "Duplicate" {
		t.Fatalf("chose %q", chosen)
	}
}

// TestMenuPresentationTextInput: a text input's editing menu is drawn,
// its commands acting on the field; Shift+F10 opens it, and Escape
// closes it.
func TestMenuPresentationTextInput(t *testing.T) {
	value := NewSignal("hello")
	tt := NewTester(drawingMenus(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20)).Children(func() {
			TextInput(value).Label("Name").Style(style.Width(200))
		})
	}), 400, 300)
	rightClickField(t, tt, "Name")
	wantDrawn(t, tt, "Select All")
	if !tt.HasText("Paste") {
		t.Fatalf("no editing menu drawn: %q", tt.Texts())
	}
	tt.Click("Select All")
	if tt.HasText("Select All") {
		t.Fatal("the menu stayed open after a choice")
	}
	// In the selection, a right-click keeps it.
	rightClickField(t, tt, "Name")
	tt.Click("Cut")
	if value.Peek() != "" || tt.Clipboard() != "hello" {
		t.Fatalf("after Cut: value %q, clipboard %q", value.Peek(), tt.Clipboard())
	}
	value.Set("again")
	tt.Frame()
	tt.Key(Shift, KeyF10)
	wantDrawn(t, tt, "Select All")
	tt.Key(0, KeyEscape)
	if tt.HasText("Select All") {
		t.Fatal("Escape left the editing menu open")
	}
}

// TestMenuPresentationSelectableText: selectable text's menu is drawn,
// and copies.
func TestMenuPresentationSelectableText(t *testing.T) {
	tt := NewTester(drawingMenus(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20)).Children(func() {
			Text("Some words to copy").Selectable()
		})
	}), 400, 300)
	tt.RightClick("Some words to copy")
	wantDrawn(t, tt, "Select All")
	tt.Click("Select All")
	tt.RightClick("Some words to copy")
	tt.Click("Copy")
	if tt.Clipboard() != "Some words to copy" {
		t.Fatalf("copied %q", tt.Clipboard())
	}
}

// TestMenuPresentationSwitchingBackClosesTheEditMenu: the system's menus
// coming back close the editing menu drawn.
func TestMenuPresentationSwitchingBackClosesTheEditMenu(t *testing.T) {
	drawn := NewSignal(true)
	tt := NewTester(func() {
		Effect(func() {
			p := SystemMenus
			if drawn.Get() {
				p = PopoverMenus
			}
			Current().SetMenuPresentation(p)
		})
		TextInput(NewSignal("hello")).Label("Name").Style(style.Width(200))
	}, 400, 300)
	rightClickField(t, tt, "Name")
	wantDrawn(t, tt, "Select All")
	drawn.Set(false)
	tt.Frame()
	if tt.HasText("Select All") || tt.Menu() != nil {
		t.Fatalf("the drawn editing menu stayed: %q", tt.Texts())
	}
}

// TestMenuPresentationEditMenuTakesTheThemed: the editing menu drawn for
// a field in a Themed takes its theme.
func TestMenuPresentationEditMenuTakesTheThemed(t *testing.T) {
	dark := DarkTheme()
	tt := NewTester(drawingMenus(func() {
		Themed(dark).Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20)).Children(func() {
			TextInput(NewSignal("themed")).Label("Dark field").Style(style.Width(200))
		})
	}), 400, 300)
	rightClickField(t, tt, "Dark field")
	wantDrawn(t, tt, "Select All")
	tt.Advance(time.Second)
	menu, ok := tt.AccessByRole(RoleMenu, "")
	if !ok {
		t.Fatal("no menu")
	}
	c := pixel(tt, Point{menu.Bounds.X + menu.Bounds.W/2, menu.Bounds.Y + 2})
	if bg := dark.Background; absDiff(c.R, bg.R) > 3 || absDiff(c.G, bg.G) > 3 || absDiff(c.B, bg.B) > 3 {
		t.Fatalf("the editing menu's panel is %v, want the Themed's background %v", c, bg)
	}
}

// TestMenuPresentationEditMenuOfALeavingPage: the editing menu of a page
// going away closes as it goes.
func TestMenuPresentationEditMenuOfALeavingPage(t *testing.T) {
	r := NewRouter("/")
	r.Transition = PageMatch
	tt := NewTester(drawingMenus(func() {
		r.View(func(rt *Route) {
			if rt.Match("/") {
				TextInput(NewSignal("on the first page")).Label("First field").Style(style.Width(200))
			} else {
				Text("Second page")
			}
		}).Style(style.Width(style.Fill), style.Height(style.Fill))
	}), 400, 300)
	rightClickField(t, tt, "First field")
	wantDrawn(t, tt, "Select All")
	handle(func() { r.Push("/second") })
	// The frame the page goes in dismisses the menu, which closes after.
	tt.Frame()
	tt.Frame()
	if !tt.HasText("Second page") {
		t.Fatalf("no second page: %q", tt.Texts())
	}
	if tt.HasText("Select All") {
		t.Fatal("the editing menu of the page going away still shows")
	}
}

// TestMenuPresentationTextInputInAnOverlay: a field in an overlay has its
// editing menu drawn.
func TestMenuPresentationTextInputInAnOverlay(t *testing.T) {
	tt := NewTester(drawingMenus(func() {
		Overlay(func() {
			Column().Style(style.Position(style.Absolute), style.Left(40), style.Top(40), style.Padding(10)).Children(func() {
				TextInput(NewSignal("in a dialog")).Label("Dialog field").Style(style.Width(200))
			})
		})
	}), 400, 300)
	rightClickField(t, tt, "Dialog field")
	wantDrawn(t, tt, "Select All")
}

// TestMenuPresentationTableHeaderMenu: a table's header menu is drawn.
func TestMenuPresentationTableHeaderMenu(t *testing.T) {
	chosen := -1
	cols := []TableColumn{{Title: "Name"}, {Title: "Kind", Width: 100}}
	tt := NewTester(drawingMenus(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Table([]string{"a.txt"}, func(s string) string { return s }, cols, func(s string, col int) { Text(s) }).
				HeaderMenu(func(m *Menu, col int) {
					m.Item("Hide Column").OnClick(func() { chosen = col })
				})
		})
	}), 500, 300)
	tt.RightClick("Kind")
	wantDrawn(t, tt, "Hide Column")
	tt.Click("Hide Column")
	if chosen != 1 {
		t.Fatalf("chose column %d", chosen)
	}
}

// TestMenuPresentationToolbarOverflow: a toolbar's overflow menu is
// drawn, a menu button's menu in it a submenu.
func TestMenuPresentationToolbarOverflow(t *testing.T) {
	chosen := ""
	tt := NewTester(drawingMenus(func() {
		Toolbar(func() {
			for _, n := range []string{"Alpha", "Bravo", "Charlie", "Delta"} {
				Button(n)
			}
			MenuButton("Export", func(m *Menu) {
				for _, as := range []string{"PDF", "PNG"} {
					m.Item("As " + as).OnClick(func() { chosen = as })
				}
			})
		}).Style(style.Width(style.Fill))
	}), 260, 300)
	if err := tt.Click("More"); err != nil {
		t.Fatal(err)
	}
	wantDrawn(t, tt, "Export")
	tt.Hover("Export")
	wantDrawn(t, tt, "As PDF")
	tt.Click("As PNG")
	if chosen != "PNG" {
		t.Fatalf("chose %q", chosen)
	}
}
