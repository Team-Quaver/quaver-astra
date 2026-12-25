package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// themeMenu is a view with a menu on MenuBase holding a group of radio
// items, a theme's, that the keys take as one stop and that switch it
// without closing the menu (KeepOpen), between items that close it, the
// first left out while noProfile is true.
type themeMenu struct {
	open      *Signal[bool]
	noProfile *Signal[bool]
	theme     *Signal[string]
	chosen    []string
}

func newThemeMenu(theme string, open bool) *themeMenu {
	return &themeMenu{open: NewSignal(open), noProfile: NewSignal(false), theme: NewSignal(theme)}
}

func (a *themeMenu) view() {
	Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
		m := MenuBase(a.open)
		m.Trigger.Label("Account").Style(style.Padding(4)).Children(func() { Text("Account") })
		m.Popup(func(panel Element) {
			panel.Style(style.Padding(4))
			item := func(el Element, name string) Element {
				return el.Label(name).Style(style.Padding(4)).Children(func() { Text(name) }).
					OnClick(func() { a.chosen = append(a.chosen, name) })
			}
			Show(func() bool { return !a.noProfile.Get() }, func() { item(m.Item(), "Profile") })
			m.Group(func(row Element) {
				row.Label("Theme").Style(style.Gap(4))
				for _, th := range []string{"Light", "Dark", "System"} {
					item(m.RadioItem(a.theme, th).KeepOpen(), th)
				}
			})
			item(m.Item(), "Sign out")
		})
	})
}

// The keys take a menu's Group as one stop, at its item checked, and
// Left and Right move among its items, round, the other way right to
// left; its items KeepOpen, choosing them leaves the menu open on them.
func TestMenuBaseGroupKeys(t *testing.T) {
	a := newThemeMenu("Dark", false)
	tt := NewTester(a.view, 400, 400)
	tt.Key(0, KeyTab)
	tt.Key(0, KeyEnter)
	wantFocus(t, tt, "Profile")
	steps := []struct {
		key  Key
		want string
	}{
		{KeyDown, "Dark"}, // the group, at its item checked
		{KeyDown, "Sign out"},
		{KeyUp, "Dark"},
		{KeyRight, "System"},
		{KeyRight, "Light"}, // round
		{KeyLeft, "System"},
		{KeyEnter, "System"}, // chosen, and the menu stays
		{KeyDown, "Sign out"},
		{KeyUp, "System"}, // the group's item checked now
		{KeyLeft, "Dark"},
		{KeyLeft, "Light"},
		{KeySpace, "Light"},
		{KeyHome, "Profile"},
		{KeyEnd, "Sign out"},
		{KeyDown, "Profile"},
		{KeyUp, "Sign out"},
	}
	for i, s := range steps {
		tt.Key(0, s.key)
		if !a.open.Peek() {
			t.Fatalf("step %d: the menu closed", i)
		}
		wantFocus(t, tt, s.want)
	}
	if a.theme.Peek() != "Light" || !slices.Equal(a.chosen, []string{"System", "Light"}) {
		t.Errorf("theme %q, chose %q", a.theme.Peek(), a.chosen)
	}
	// An item that does not keep the menu open closes it.
	tt.Key(0, KeyEnter)
	if a.open.Peek() || !tt.Focused("Account") || !slices.Equal(a.chosen, []string{"System", "Light", "Sign out"}) {
		t.Errorf("Enter on Sign out: open %v, chose %q", a.open.Peek(), a.chosen)
	}
	// Opened by the keyboard on a group, it starts at its item checked.
	a.theme.Set("System")
	a.chosen = nil
	tt.Key(0, KeyDown)
	tt.Key(0, KeyDown)
	wantFocus(t, tt, "System")

	// Right to left, Left moves on and Right back.
	tt.Key(0, KeyEscape)
	tt.SetDirection(RightToLeft)
	tt.Key(0, KeyDown)
	tt.Key(0, KeyDown)
	wantFocus(t, tt, "System")
	tt.Key(0, KeyLeft)
	wantFocus(t, tt, "Light")
	tt.Key(0, KeyRight)
	tt.Key(0, KeyRight)
	wantFocus(t, tt, "Dark")
	if !a.open.Peek() || len(a.chosen) != 0 {
		t.Errorf("moving in the group: open %v, chose %q", a.open.Peek(), a.chosen)
	}

	// A menu starting with the group opens on its item checked.
	tt.Key(0, KeyEscape)
	a.noProfile.Set(true)
	tt.Key(0, KeyEnter)
	wantFocus(t, tt, "System")
}

// A click on an item that KeepOpen chooses it and leaves the menu open,
// on it: the keys go on from there.
func TestMenuBaseKeepOpenPointer(t *testing.T) {
	a := newThemeMenu("Light", false)
	tt := NewTester(a.view, 400, 400)
	if err := tt.Click("Account"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Dark"); err != nil {
		t.Fatal(err)
	}
	if a.theme.Peek() != "Dark" || !a.open.Peek() || !tt.HasText("Profile") {
		t.Fatalf("clicking Dark: theme %q, open %v", a.theme.Peek(), a.open.Peek())
	}
	wantFocus(t, tt, "Dark")
	// The keys go on from the item clicked.
	tt.Key(0, KeyRight)
	tt.Key(0, KeyEnter)
	if a.theme.Peek() != "System" || !a.open.Peek() {
		t.Errorf("Right and Enter after the click: theme %q, open %v", a.theme.Peek(), a.open.Peek())
	}
	if err := tt.Click("Profile"); err != nil {
		t.Fatal(err)
	}
	if a.open.Peek() || tt.HasText("Profile") || !slices.Equal(a.chosen, []string{"Dark", "System", "Profile"}) {
		t.Errorf("clicking Profile: open %v, chose %q", a.open.Peek(), a.chosen)
	}
}

// Assistive technology sees a menu's Group as a group, named by its
// Label, of the items in it, which it counts on their own.
func TestMenuBaseGroupAccessibility(t *testing.T) {
	a := newThemeMenu("Dark", true)
	tt := NewTester(a.view, 400, 400)
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	tree := tt.accessTree()
	menu := accessNode(t, tree, platform.RoleMenu, "Account")
	group := accessNode(t, tree, platform.RoleGroup, "Theme")
	if tree.Nodes[group.Parent].ID != menu.ID {
		t.Errorf("the group is not in the menu: %+v", group)
	}
	for i, th := range []string{"Light", "Dark", "System"} {
		n := accessNode(t, tree, platform.RoleMenuItemRadio, th)
		if tree.Nodes[n.Parent].ID != group.ID || n.PosInSet != i+1 || n.SetSize != 3 {
			t.Errorf("%s: %+v", th, n)
		}
		if checked := n.States&platform.AccessChecked != 0; checked != (th == "Dark") {
			t.Errorf("%s: checked %v", th, checked)
		}
	}
	for i, name := range []string{"Profile", "Sign out"} {
		if n := accessNode(t, tree, platform.RoleMenuItem, name); n.PosInSet != i+1 || n.SetSize != 2 {
			t.Errorf("%s: %+v", name, n)
		}
	}
}
