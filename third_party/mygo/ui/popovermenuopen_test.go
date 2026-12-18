package ui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

// wantMenuOpen fails unless PopoverMenuOpen says want, and what reads it
// was told so last.
func wantMenuOpen(t *testing.T, c *Context, seen []bool, when string, want bool) {
	t.Helper()
	if got := c.PopoverMenuOpen(); got != want {
		t.Errorf("%s: PopoverMenuOpen = %v", when, got)
	}
	if len(seen) == 0 || seen[len(seen)-1] != want {
		t.Errorf("%s: the effect saw %v, want %v last", when, seen, want)
	}
}

// TestPopoverMenuOpen: each menu drawn in the window counts, however it
// opens and closes; the system's does not.
func TestPopoverMenuOpen(t *testing.T) {
	var c *Context
	var seen []bool
	shown, open := NewSignal(true), NewSignal(false)
	items := func(m *Menu) {
		m.Item("Open").OnClick(func() {})
		m.Submenu("Move to", func(m *Menu) { m.Item("Desktop") })
	}
	tt := NewTester(func() {
		c = Current()
		Effect(func() { seen = append(seen, c.PopoverMenuOpen()) })
		Column().Style(style.Padding(10), style.Gap(120)).Children(func() {
			PopoverMenuButton("Button", items, PopoverMenuButtonOptions{Open: open})
			Show(shown, func() {
				Row().Style(style.Padding(8)).Children(func() { Text("Row") }).PopoverMenu(items)
			})
			Row().Style(style.Padding(8)).Children(func() { Text("Other") }).ContextMenu(items)
		})
	}, 400, 500)
	wantMenuOpen(t, c, seen, "at first", false)

	for _, step := range []struct {
		name string
		do   func()
		want bool
	}{
		{"the button clicked", func() { tt.Click("Button") }, true},
		{"the button clicked again", func() { tt.Click("Button") }, false},
		{"Open set", func() { open.Set(true); tt.Frame() }, true},
		{"Open unset", func() { open.Set(false); tt.Frame() }, false},
		{"the row right-clicked", func() { tt.RightClick("Row") }, true},
		{"Right on Move to", func() { tt.Key(0, KeyDown); tt.Key(0, KeyDown); tt.Key(0, KeyRight) }, true},
		{"Escape in the submenu", func() { tt.Key(0, KeyEscape) }, true},
		{"Escape in the menu", func() { tt.Key(0, KeyEscape) }, false},
		{"the row right-clicked again", func() { tt.RightClick("Row") }, true},
		{"an item chosen", func() { tt.Click("Open") }, false},
		{"the button's menu for the row's", func() { tt.Click("Button"); tt.RightClick("Row") }, true},
		{"the row gone", func() { shown.Set(false); tt.Frame() }, false},
		{"the system's menu", func() { tt.RightClick("Other") }, false},
		{"the window drawing its menus", func() { tt.CloseMenu(); c.SetMenuPresentation(PopoverMenus); tt.RightClick("Other") }, true},
		{"the system's menus back", func() { c.SetMenuPresentation(SystemMenus); tt.Frame() }, false},
	} {
		step.do()
		wantMenuOpen(t, c, seen, step.name, step.want)
	}
}

// TestPopoverMenuOpenKeepsRow: what shows on the row under the pointer
// stays while the menu opened from the row does, and goes as it closes.
func TestPopoverMenuOpenKeepsRow(t *testing.T) {
	tt := NewTester(func() {
		c := Current()
		over, at := NewSignal(-1), NewSignal(-1)
		Effect(func() {
			if i := over.Get(); !c.PopoverMenuOpen() {
				at.Set(i)
			}
		})
		Column().Children(func() {
			for i := range 3 {
				Row().Style(style.Height(40), style.Width(style.Fill)).Children(func() {
					Text(fmt.Sprint("row ", i))
					Show(func() bool { return at.Get() == i }, func() { Text(fmt.Sprint("tools ", i)) })
				}).OnHover(func(on bool) {
					if on {
						over.Set(i)
					} else if over.Peek() == i {
						over.Set(-1)
					}
				}).PopoverMenu(func(m *Menu) { m.Item("Open") })
			}
		})
	}, 400, 300)
	tools := func() (out []string) {
		for _, s := range tt.Texts() {
			if len(s) > 5 && s[:5] == "tools" {
				out = append(out, s)
			}
		}
		return out
	}
	tt.RightClick("row 1")
	tt.MoveTo(Point{X: 390, Y: 290}) // off the rows
	if got := tools(); !slices.Equal(got, []string{"tools 1"}) {
		t.Errorf("with the menu open: %q", got)
	}
	tt.Key(0, KeyEscape)
	if got := tools(); len(got) != 0 {
		t.Errorf("with the menu closed: %q", got)
	}
}

// TestPopoverMenuOpenInBody: read in a view's body it is not followed,
// and is reported as a signal's read there is.
func TestPopoverMenuOpenInBody(t *testing.T) {
	tt := NewTester(func() {
		Textf("%v", Current().PopoverMenuOpen())
	}, 200, 100)
	if u := tt.Untracked(); len(u) != 1 {
		t.Errorf("untracked reads %v, want 1", u)
	}
}
