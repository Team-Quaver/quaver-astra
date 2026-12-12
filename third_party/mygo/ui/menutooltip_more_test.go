package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TestMenuItemTooltip: an item's tooltip goes to the system's menu, and
// a menu drawn in the window shows it as the pointer rests on the item.
func TestMenuItemTooltip(t *testing.T) {
	const tip = "Runs the query under the caret"
	menu := func(m *Menu) {
		m.Item("Open")
		m.Item("Run").Tooltip(tip)
	}
	t.Run("system", func(t *testing.T) {
		tt := NewTester(func() {
			Row().Style(style.Padding(20)).Children(func() { Text("Report.pdf") }).ContextMenu(menu)
		}, 400, 300)
		tt.RightClick("Report.pdf")
		if m := tt.SystemMenu(); m == nil || len(m.Items) != 2 || m.Items[1].ToolTip != tip || m.Items[0].ToolTip != "" {
			t.Fatalf("the system's menu %v", m)
		}
	})
	t.Run("drawn", func(t *testing.T) {
		tt := NewTester(func() {
			Row().Style(style.Padding(20)).Children(func() { Text("Report.pdf") }).PopoverMenu(menu)
		}, 400, 300)
		tt.RightClick("Report.pdf")
		tt.Hover("Run")
		tt.Advance(time.Second)
		if !tt.HasText(tip) {
			t.Fatalf("no tip once the pointer rested on the item: texts %q", tt.Texts())
		}
	})
}

// TestMenuItemTooltipByKeys: the tip of a drawn menu's item shows as the
// keys rest on it, and assistive technology reads it as the item's
// description, with its shortcut.
func TestMenuItemTooltipByKeys(t *testing.T) {
	const tip = "Runs the query under the caret"
	tt := NewTester(func() {
		Row().Style(style.Padding(20)).Focusable().Label("Report").Children(func() { Text("Report.pdf") }).PopoverMenu(func(m *Menu) {
			m.Item("Open")
			m.Item("Run").Shortcut(Cmd, KeyEnter).Tooltip(tip)
		})
	}, 400, 300)
	tt.Click("Report.pdf")
	tt.Key(0, KeyContextMenu)
	tt.Key(0, KeyDown)
	wantFocus(t, tt, "Run")
	if n, _ := accessNodeOf(tt, "Run"); n.Description != tip || n.KeyShortcuts == "" {
		t.Errorf("Run reads with the description %q and key shortcuts %q", n.Description, n.KeyShortcuts)
	}
	tt.Advance(time.Second)
	if !tt.HasText(tip) {
		t.Error("no tip once the keys rested on the item")
	}
}

// TestMenuKeysThenPointer: after the pointer chose from a menu the keys
// moved in, the button it opened from shows no focus ring and no tip.
func TestMenuKeysThenPointer(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(40), style.Align(style.Start)).Children(func() {
			Button("More").Tooltip("More actions").PopoverMenuButton(func(m *Menu) {
				m.Item("Copy")
				m.Item("Paste")
			})
		})
	}, 400, 300)
	tt.Click("More")
	tt.Key(0, KeyDown)
	tt.Hover("Paste")
	tt.Click("Paste")
	if tt.HasText("Copy") {
		t.Fatal("the menu stays after a choice")
	}
	tt.MoveTo(Point{380, 280})
	tt.Advance(time.Second)
	if tt.e.focusVisible || tt.HasText("More actions") {
		t.Errorf("after a pointer's choice: focus visible %v, tip %v", tt.e.focusVisible, tt.HasText("More actions"))
	}
}

// TestAccessDisabledMenuButtonTip: a menu button read as unavailable
// shows its tip, and a press opens its menu and hides the tip.
func TestAccessDisabledMenuButtonTip(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(40), style.Align(style.Start)).Children(func() {
			Button("More").AccessDisabled(true).Tooltip("Read only").PopoverMenuButton(func(m *Menu) { m.Item("Copy") })
		})
	}, 400, 300)
	tt.Hover("More")
	tt.Advance(time.Second)
	if !tt.HasText("Read only") {
		t.Fatal("no tip on the menu button")
	}
	tt.Click("More")
	tt.Advance(100 * time.Millisecond)
	if !tt.HasText("Copy") || tt.HasText("Read only") {
		t.Errorf("pressed: menu shows %v, tip %v", tt.HasText("Copy"), tt.HasText("Read only"))
	}
}

// unavailableApp is a row with a drawn menu whose disabled item says why,
// and the items chosen from it.
type unavailableApp struct{ chosen []string }

const runTip = "Connect to run queries"

func (a *unavailableApp) view() {
	Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20)).Children(func() {
		Row().Style(style.Padding(8)).Focusable().Label("Report").Children(func() { Text("Report.pdf") }).PopoverMenu(func(m *Menu) {
			m.Item("Open").OnClick(func() { a.chosen = append(a.chosen, "Open") })
			m.Item("Run").Disabled(true).Tooltip(runTip).OnClick(func() { a.chosen = append(a.chosen, "Run") })
			m.Submenu("Export", func(m *Menu) { m.Item("CSV") }).Disabled(true)
			m.Item("Copy").OnClick(func() { a.chosen = append(a.chosen, "Copy") })
		})
	})
}

// reachUnavailable sets whether the keys reach unavailable menu items for
// the test, as on Windows or as elsewhere.
func reachUnavailable(t *testing.T, on bool) {
	saved := menusReachUnavailable
	menusReachUnavailable = on
	t.Cleanup(func() { menusReachUnavailable = saved })
}

func unavailableShows(tt *Tester) bool { return tt.HasText("Copy") }

// TestMenuUnavailableItem shows a drawn menu's disabled item, dimmed and
// read as unavailable, with its tip as the pointer rests on it, on every
// platform; choosing it, or its submenu, does nothing and keeps the menu
// open, and its tip with it.
func TestMenuUnavailableItem(t *testing.T) {
	for _, reach := range []bool{false, true} {
		reachUnavailable(t, reach)
		a := &unavailableApp{}
		tt := NewTester(a.view, 400, 300)
		tt.RightClick("Report.pdf")
		if n, _ := accessNodeOf(tt, "Run"); n.States&platform.AccessDisabled == 0 {
			t.Errorf("reach %v: Run is not read as unavailable", reach)
		}
		tt.Hover("Run")
		tt.Advance(700 * time.Millisecond)
		if !tt.HasText(runTip) {
			t.Fatalf("reach %v: no tip once the pointer rested on the disabled item", reach)
		}
		tt.ClickAt(box(t, tt, "Run").Center())
		tt.Advance(100 * time.Millisecond)
		if len(a.chosen) != 0 || !unavailableShows(tt) || !tt.HasText(runTip) {
			t.Fatalf("reach %v: a click on it chose %q, menu shows %v, tip %v", reach, a.chosen, unavailableShows(tt), tt.HasText(runTip))
		}
		tt.Hover("Export")
		tt.Advance(100 * time.Millisecond)
		if tt.HasText("CSV") {
			t.Fatalf("reach %v: the disabled submenu opened", reach)
		}
	}
}

// TestMenuUnavailableItemKeys skips a disabled item with the keys, as
// macOS's and Linux's menus do, and reaches it on Windows, as Windows'
// do; Enter on it does nothing there.
func TestMenuUnavailableItemKeys(t *testing.T) {
	for _, tc := range []struct {
		reach bool
		down  string
	}{{false, "Copy"}, {true, "Run"}} {
		reachUnavailable(t, tc.reach)
		a := &unavailableApp{}
		tt := NewTester(a.view, 400, 300)
		tt.Click("Report.pdf")
		tt.Key(0, KeyContextMenu)
		wantFocus(t, tt, "Open")
		tt.Key(0, KeyDown)
		wantFocus(t, tt, tc.down)
		if tc.reach {
			tt.Advance(time.Second)
			if !tt.HasText(runTip) {
				t.Error("reach: no tip once the keys rested on the disabled item")
			}
			tt.Key(0, KeyEnter)
			if len(a.chosen) != 0 || !unavailableShows(tt) {
				t.Errorf("reach: Enter on the disabled item chose %q, menu shows %v", a.chosen, unavailableShows(tt))
			}
		}
	}
}

// TestMenuUnavailablePointerSkip: where the keys skip a disabled item,
// the pointer on it highlights nothing and closes the submenu open.
func TestMenuUnavailablePointerSkip(t *testing.T) {
	reachUnavailable(t, false)
	var chosen []string
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20)).Children(func() {
			Row().Style(style.Padding(8)).Focusable().Label("Report").Children(func() { Text("Report.pdf") }).PopoverMenu(func(m *Menu) {
				m.Submenu("More", func(m *Menu) { m.Item("Deeper") })
				m.Item("Run").Disabled(true).OnClick(func() { chosen = append(chosen, "Run") })
				m.Item("Copy").OnClick(func() { chosen = append(chosen, "Copy") })
			})
		})
	}, 400, 300)
	tt.RightClick("Report.pdf")
	tt.Hover("More")
	if !tt.HasText("Deeper") {
		t.Fatal("More's submenu did not open")
	}
	// Straight down, not toward the submenu.
	more, run := box(t, tt, "More"), box(t, tt, "Run")
	tt.MoveTo(Point{more.X + 10, more.Y + more.H/2})
	tt.MoveTo(Point{run.X + 10, run.Y + run.H/2})
	if tt.HasText("Deeper") {
		t.Error("More's submenu stayed open with the pointer on Run")
	}
	tt.Key(0, KeyEnter)
	if len(chosen) != 0 || !tt.HasText("Copy") {
		t.Errorf("Enter chose %q, menu shows %v", chosen, tt.HasText("Copy"))
	}
}

// TestMenuUnavailableSubmenu: a disabled item opening a submenu reads as
// unavailable and expandable, and neither the keys nor the pointer open
// its submenu.
func TestMenuUnavailableSubmenu(t *testing.T) {
	for _, reach := range []bool{false, true} {
		reachUnavailable(t, reach)
		tt := NewTester((&unavailableApp{}).view, 400, 300)
		tt.Click("Report.pdf")
		tt.Key(0, KeyContextMenu)
		n, _ := accessNodeOf(tt, "Export")
		if n.States&platform.AccessExpandable == 0 || n.States&platform.AccessDisabled == 0 {
			t.Errorf("reach %v: Export reads as states %b", reach, n.States)
		}
		if reach {
			tt.Key(0, KeyEnd)
			tt.Key(0, KeyUp) // Export
			wantFocus(t, tt, "Export")
			tt.Key(0, KeyRight)
			if tt.HasText("CSV") {
				t.Error("Right opened the disabled submenu")
			}
		}
		tt.Hover("Export")
		tt.ClickAt(box(t, tt, "Export").Center())
		if tt.HasText("CSV") || !slices.Contains(tt.Texts(), "Copy") {
			t.Errorf("reach %v: the pointer opened the disabled submenu, or closed the menu", reach)
		}
	}
}
