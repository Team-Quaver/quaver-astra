package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestAccessReadOnlyRoles: aria-readonly is told by the roles ARIA gives
// it to: a grid, its cells and headers (not those of a table), a slider,
// a stepper, a check box, a switch, a radio group, a combo box and a list
// box of your own, which then take no set-value, increment or decrement
// from assistive technology. Others, and MyGo's own controls, ignore it.
func TestAccessReadOnlyRoles(t *testing.T) {
	value := NewSignal(3.0)
	on := NewSignal(false)
	tt := NewTester(func() {
		Column().Children(func() {
			Column().Role(RoleGrid).Label("Sheet").ReadOnly(true).Children(func() {
				Row().Role(RoleRow).Children(func() {
					Box().Role(RoleColumnHeader).Label("Head").ReadOnly(true)
					Box().Role(RoleCell).Label("Locked cell").ReadOnly(true)
					Box().Role(RoleCell).Label("Open cell")
				})
			})
			Column().Role(RoleTable).Label("Plain table").Children(func() {
				Row().Role(RoleRow).Children(func() {
					Box().Role(RoleCell).Label("Table cell").ReadOnly(true)
				})
			})
			Box().Role(RoleSlider).Label("Locked slider").Focusable().Range(0, 10, 3).ReadOnly(true)
			Box().Role(RoleSlider).Label("Open slider").Focusable().Range(0, 10, 3)
			Box().Role(RoleStepper).Label("Locked stepper").Focusable().Range(0, 10, 3).ReadOnly(true)
			Box().Role(RoleCheckBox).Label("Locked check").Focusable().OnClick(func() {}).ReadOnly(true)
			Box().Role(RoleSwitch).Label("Locked switch").Focusable().OnClick(func() {}).ReadOnly(true)
			Box().Role(RoleRadioGroup).Label("Locked group").ReadOnly(true)
			Box().Role(RoleComboBox).Label("Locked combo").ReadOnly(true)
			Box().Role(RoleListBox).Label("Locked list box").ReadOnly(true)
			Box().Role(RoleList).Label("Plain list").ReadOnly(true)
			Box().Role(RoleButton).Label("Button").Focusable().OnClick(func() {}).ReadOnly(true)
			Box().Role(RoleRadio).Label("Radio").Focusable().ReadOnly(true)
			Slider(value, 0, 10).Label("Built-in slider").ReadOnly(true)
			Checkbox(on, "Built-in check").ReadOnly(true)
		})
	}, 400, 600)
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	node := func(r AccessRole, name string) platform.AccessNode {
		t.Helper()
		return accessNode(t, tt.h.access, r, name)
	}
	ro := func(n platform.AccessNode) bool { return n.States&platform.AccessReadOnly != 0 }
	for _, c := range []struct {
		role AccessRole
		name string
		want bool
	}{
		{RoleGrid, "Sheet", true},
		{RoleColumnHeader, "Head", true},
		{RoleCell, "Locked cell", true},
		{RoleCell, "Open cell", false},
		{RoleCell, "Table cell", false},
		{RoleSlider, "Locked slider", true},
		{RoleSlider, "Open slider", false},
		{RoleStepper, "Locked stepper", true},
		{RoleCheckBox, "Locked check", true},
		{RoleSwitch, "Locked switch", true},
		{RoleRadioGroup, "Locked group", true},
		{RoleComboBox, "Locked combo", true},
		{RoleList, "Locked list box", true},
		{RoleList, "Plain list", false},
		{RoleButton, "Button", false},
		{RoleRadio, "Radio", false},
		{RoleSlider, "Built-in slider", false},
		{RoleCheckBox, "Built-in check", false},
	} {
		if n := node(c.role, c.name); ro(n) != c.want {
			t.Errorf("%q: read-only %v, want %v", c.name, ro(n), c.want)
		}
	}
	const step = platform.ActionIncrement | platform.ActionDecrement
	if n := node(RoleSlider, "Open slider"); n.Actions&step != step {
		t.Errorf("an open slider steps: %v", n.Actions)
	}
	for _, c := range []struct {
		role AccessRole
		name string
	}{{RoleSlider, "Locked slider"}, {RoleStepper, "Locked stepper"}} {
		if n := node(c.role, c.name); n.Actions&(step|platform.ActionSetValue) != 0 || n.Actions&platform.ActionFocus == 0 {
			t.Errorf("%q: a read-only one is focused, not changed: %v", c.name, n.Actions)
		}
	}
	// Core-AAM takes a value's setting away, not a press: the app decides
	// what pressing a read-only check box does.
	for _, c := range []struct {
		role AccessRole
		name string
	}{{RoleCheckBox, "Locked check"}, {RoleButton, "Button"}, {RoleCheckBox, "Built-in check"}} {
		if n := node(c.role, c.name); n.Actions&platform.ActionPress == 0 {
			t.Errorf("%q is not pressed: %v", c.name, n.Actions)
		}
	}
}

// TestAccessReadOnlyInfo: what the Tester reads of a read-only cell of a
// grid.
func TestAccessReadOnlyInfo(t *testing.T) {
	tt := NewTester(func() {
		Column().Role(RoleGrid).Label("Sheet").Children(func() {
			Row().Role(RoleRow).Children(func() {
				Box().Role(RoleCell).Label("Locked").ReadOnly(true)
			})
		})
	}, 300, 200)
	if a, ok := tt.AccessByRole(RoleCell, "Locked"); !ok || !a.ReadOnly {
		t.Errorf("a locked grid cell: %+v, %v", a, ok)
	}
}
