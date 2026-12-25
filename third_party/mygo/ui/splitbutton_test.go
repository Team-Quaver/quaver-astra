package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// splitApp is a view of a split button between two buttons, counting what
// its segments did.
type splitApp struct {
	saved, savedAs, copied int
	drawn                  bool
	disabled, actionOff    *Signal[bool]
	parts                  SplitButtonParts
}

func newSplitApp(drawn bool) *splitApp {
	return &splitApp{drawn: drawn, disabled: NewSignal(false), actionOff: NewSignal(false)}
}

func (a *splitApp) menu(m *Menu) {
	m.Item("Save As…").OnClick(func() { a.savedAs++ })
	m.Item("Save a Copy").OnClick(func() { a.copied++ })
}

func (a *splitApp) view() {
	Column().Style(style.Padding(20), style.Gap(10), style.Align(style.Start)).Children(func() {
		Button("Before")
		save := SplitButton("Save")
		save.Group.Label("Saving").Disabled(a.disabled)
		save.Button.Disabled(a.actionOff).OnClick(func() { a.saved++ })
		if a.drawn {
			save.Arrow.PopoverMenuButton(a.menu)
		} else {
			save.Arrow.Menu(a.menu)
		}
		a.parts = save
		Button("After")
	})
}

// TestSplitButtonClicksAndMenu checks that the button of a split button
// does its action and its arrow opens the system's menu.
func TestSplitButtonClicksAndMenu(t *testing.T) {
	a := newSplitApp(false)
	tt := NewTester(a.view, 400, 300)
	tt.SetSystemMenus(true)
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	if a.saved != 1 || len(tt.Menu()) != 0 {
		t.Fatalf("a click on Save: saved %d, menu %q", a.saved, tt.Menu())
	}
	if err := tt.Click("More options"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Menu(); !slices.Equal(got, []string{"Save As…", "Save a Copy"}) {
		t.Fatalf("the arrow opened %q", got)
	}
	if err := tt.ChooseMenuItem("Save a Copy"); err != nil {
		t.Fatal(err)
	}
	if a.copied != 1 || a.savedAs != 0 || a.saved != 1 {
		t.Fatalf("choosing Save a Copy: copied %d, saved as %d, saved %d", a.copied, a.savedAs, a.saved)
	}
}

// TestSplitButtonKeys checks that a split button is one stop of Tab, that
// the arrows move between its segments, and that the keys click its
// button and open its menu.
func TestSplitButtonKeys(t *testing.T) {
	a := newSplitApp(false)
	labels := []string{"Before", "Save", "More options", "After"}
	tt := NewTester(a.view, 400, 300)
	tt.SetSystemMenus(true)
	if got := tabs(tt, 0, 3, labels...); !slices.Equal(got, []string{"Before", "Save", "After"}) {
		t.Fatalf("Tab went %q", got)
	}
	tt.Key(Shift, KeyTab)
	var went []string
	for _, k := range []Key{KeyRight, KeyRight, KeyLeft, KeyEnd, KeyHome} {
		tt.Key(0, k)
		went = append(went, focusedOf(tt, labels...))
	}
	if want := []string{"More options", "Save", "More options", "More options", "Save"}; !slices.Equal(went, want) {
		t.Fatalf("the arrows went %q, not %q", went, want)
	}
	tt.Key(0, KeyEnter)
	tt.Key(0, KeySpace)
	if a.saved != 2 || len(tt.Menu()) != 0 {
		t.Fatalf("Enter and Space on Save saved %d times, menu %q", a.saved, tt.Menu())
	}
	tt.Key(Alt, KeyDown)
	if len(tt.Menu()) != 2 || a.saved != 2 {
		t.Fatalf("Alt+Down on Save: menu %q, saved %d", tt.Menu(), a.saved)
	}
	tt.CloseMenu()
	tt.Key(0, KeyRight)
	tt.Key(0, KeyDown)
	if len(tt.Menu()) != 2 {
		t.Fatalf("Down on the arrow opened %q", tt.Menu())
	}
	if err := tt.ChooseMenuItem("Save As…"); err != nil {
		t.Fatal(err)
	}
	if a.savedAs != 1 || a.saved != 2 {
		t.Fatalf("saved as %d, saved %d", a.savedAs, a.saved)
	}
	// Tab leaves it, and comes back to the segment it left.
	if got := tabs(tt, 0, 1, labels...); got[0] != "After" {
		t.Fatalf("Tab from the arrow went to %q", got[0])
	}
	if got := tabs(tt, Shift, 1, labels...); got[0] != "More options" {
		t.Fatalf("Shift+Tab came back to %q", got[0])
	}
}

// TestSplitButtonAccess checks what assistive technology sees: a group
// holding a button and a menu button, expanded while its drawn menu
// shows.
func TestSplitButtonAccess(t *testing.T) {
	a := newSplitApp(true)
	tt := NewTester(a.view, 400, 300)
	acc := tt.accessTree()
	g := accessNode(t, acc, platform.RoleGroup, "Saving")
	b := accessNode(t, acc, platform.RoleButton, "Save")
	m := accessNode(t, acc, platform.RoleMenuButton, "More options")
	if acc.Nodes[b.Parent].ID != g.ID || acc.Nodes[m.Parent].ID != g.ID {
		t.Fatalf("the segments are not in their group: %+v %+v", b, m)
	}
	if m.States&platform.AccessExpanded != 0 {
		t.Error("expanded before its menu shows")
	}
	tt.Click("More options")
	if m := accessNode(t, tt.accessTree(), platform.RoleMenuButton, "More options"); m.States&platform.AccessExpanded == 0 {
		t.Errorf("not expanded while its menu shows: %+v", m)
	}
	// The drawn menu opens from Alt+Down on Save, and Escape gives the
	// focus back to it.
	tt.Key(0, KeyEscape)
	tt.Focus("Save")
	tt.Key(Alt, KeyDown)
	if !tt.HasText("Save a Copy") {
		t.Fatal("Alt+Down on Save opened no drawn menu")
	}
	tt.Key(0, KeyEscape)
	if tt.HasText("Save a Copy") || !tt.Focused("Save") {
		t.Fatalf("Escape: focus on %q", focusedOf(tt, "Save", "More options"))
	}
	tt.Key(Alt, KeyDown)
	tt.Key(0, KeyDown)
	tt.Key(0, KeyEnter)
	if a.copied != 1 || a.saved != 0 || tt.HasText("Save a Copy") {
		t.Fatalf("Down, Enter: copied %d, saved %d", a.copied, a.saved)
	}
}

// TestSplitButtonDisabled checks that disabling the group disables both
// segments, and disabling the button leaves the menu.
func TestSplitButtonDisabled(t *testing.T) {
	a := newSplitApp(false)
	a.disabled.Set(true)
	tt := NewTester(a.view, 400, 300)
	tt.SetSystemMenus(true)
	tt.Click("Save")
	tt.Click("More options")
	if a.saved != 0 || len(tt.Menu()) != 0 {
		t.Fatalf("disabled: saved %d, menu %q", a.saved, tt.Menu())
	}
	acc := tt.accessTree()
	for _, name := range []string{"Save", "More options"} {
		for _, n := range acc.Nodes {
			if n.Label == name && n.States&platform.AccessDisabled == 0 {
				t.Errorf("%s is not disabled to assistive technology", name)
			}
		}
	}
	if got := tabs(tt, 0, 2, "Before", "Save", "More options", "After"); !slices.Equal(got, []string{"Before", "After"}) {
		t.Errorf("Tab went %q", got)
	}
	a.disabled.Set(false)
	a.actionOff.Set(true)
	tt.Frame()
	tt.Click("Save")
	tt.Click("More options")
	if a.saved != 0 || len(tt.Menu()) != 2 {
		t.Fatalf("the button disabled: saved %d, menu %q", a.saved, tt.Menu())
	}
	tt.CloseMenu()
	// Tab stops at the arrow, the only segment left.
	tt.Focus("Before")
	if got := tabs(tt, 0, 2, "Before", "Save", "More options", "After"); !slices.Equal(got, []string{"More options", "After"}) {
		t.Errorf("with the button disabled, Tab went %q", got)
	}
}

// TestSplitButtonLook checks that a split button is as high as a button,
// its arrow at its end, and that a primary one is in the accent.
func TestSplitButtonLook(t *testing.T) {
	var plain, primary SplitButtonParts
	tt := NewTester(func() {
		Row().Style(style.Padding(20), style.Gap(8)).Children(func() {
			Button("Open").Label("Open")
			plain = SplitButton("Save")
			primary = PrimarySplitButton("Send")
		})
	}, 400, 100)
	open, save, arrow := box(t, tt, "Open"), plain.Group.Bounds(), plain.Arrow.Bounds()
	if save.H != open.H {
		t.Errorf("the split button is %v high, a button %v", save.H, open.H)
	}
	if arrow.X+arrow.W > save.X+save.W || save.X+save.W-(arrow.X+arrow.W) > 1.5 || arrow.X < plain.Button.Bounds().X {
		t.Errorf("the arrow %+v in %+v", arrow, save)
	}
	e := tt.e
	if bg := e.style(primary.Group.id).Background; bg != style.Palette.Accent {
		t.Errorf("a primary split button's face is %v", bg)
	}
}

// TestSplitButtonMenuBase: the arrow takes an app-built menu, whose panel
// and rows are the app's, keeping the split button's face and keys.
func TestSplitButtonMenuBase(t *testing.T) {
	open := NewSignal(false)
	disabled := NewSignal(false)
	var chose []string
	var save SplitButtonParts
	var menu *MenuParts
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Gap(10), style.Align(style.Start)).Children(func() {
			Button("Before")
			save = SplitButton("Save")
			save.Group.Disabled(disabled)
			save.Button.OnClick(func() { chose = append(chose, "Save") })
			menu = save.Arrow.MenuBase(open)
			menu.Popup(func(panel Element) {
				panel.Label("Save menu").Style(style.Padding(6), style.Radius(10))
				for _, name := range []string{"Save As…", "Save a Copy"} {
					menu.Item().Label(name).Style(style.Padding(8, 12)).
						OnClick(func() { chose = append(chose, name) }).Children(func() { Text(name) })
				}
			})
			Button("After")
		})
	}, 400, 300)
	n := accessNode(t, tt.accessTree(), platform.RoleMenuButton, "More options")
	if n.States&platform.AccessExpanded != 0 {
		t.Fatal("the arrow is expanded before its menu shows")
	}
	tt.Click("More options")
	if !open.Peek() || !tt.HasText("Save As…") {
		t.Fatalf("a click: open %v", open.Peek())
	}
	if pad := tt.e.style(menu.p.items[0].id).Padding; pad.Top != 8 || pad.Left != 12 {
		t.Errorf("the app's row style is %+v", pad)
	}
	if r := tt.e.style(menu.p.panel).Radius; r != 10 {
		t.Errorf("the app's panel style is %v", r)
	}
	n = accessNode(t, tt.accessTree(), platform.RoleMenuButton, "More options")
	if n.States&platform.AccessExpanded == 0 {
		t.Error("the arrow is not expanded while its menu shows")
	}
	// Up moves to its last item, Escape closes it, the focus back on the
	// arrow.
	tt.Key(0, KeyUp)
	wantFocus(t, tt, "Save a Copy")
	tt.Key(0, KeyEscape)
	if open.Peek() || !tt.Focused("More options") {
		t.Errorf("Escape: open %v, focus %q", open.Peek(), focusedOf(tt, "Save", "More options"))
	}
	// Alt+Down on the button opens the same menu; Enter chooses, the
	// focus back on the button.
	tt.Focus("Save")
	tt.Key(Alt, KeyDown)
	if !open.Peek() || !tt.HasText("Save As…") {
		t.Fatalf("Alt+Down: open %v", open.Peek())
	}
	tt.Key(0, KeyEnter)
	if !slices.Equal(chose, []string{"Save As…"}) || open.Peek() || !tt.Focused("Save") {
		t.Errorf("Enter: chose %q, open %v, focus %q", chose, open.Peek(), focusedOf(tt, "Save", "More options"))
	}
	// The app opens and closes it too, below the arrow.
	open.Set(true)
	tt.Frame()
	panel, arrow := box(t, tt, "Save menu"), box(t, tt, "More options")
	if panel.Y < arrow.Y+arrow.H {
		t.Errorf("the app opened it at %+v, not below the arrow at %+v", panel, arrow)
	}
	open.Set(false)
	tt.Frame()
	tt.Frame()
	if open.Peek() || tt.HasText("Save As…") {
		t.Error("the app closed it, and it shows")
	}
	// Disabled, the arrow opens none.
	disabled.Set(true)
	tt.Frame()
	tt.Click("More options")
	if open.Peek() || tt.HasText("Save As…") {
		t.Error("a disabled arrow opened its menu")
	}
}
