package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// TestBasesKeepTheirSize: the bases that kept their size before 1.0 keep
// it in a column too short for them, as a sidebar's: a button, a check
// box, a switch, a radio, a toggle, a list of tabs and its tabs, a
// segmented control and its segments, and a
// collapsible's trigger, which is a row, as it was, and its panel.
func TestBasesKeepTheirSize(t *testing.T) {
	on, state, tab, open := NewSignal(false), NewSignal(CheckOff), NewSignal(0), NewSignal(false)
	choice := NewSignal(1)
	square := func(name string) func() {
		return func() {
			Box().Style(style.Width(30), style.Height(30)).Label(name + " a")
			Box().Style(style.Width(30), style.Height(30)).Label(name + " b")
		}
	}
	names := []string{"button", "checkbox", "checkstate", "switch", "radio", "toggle", "tab", "segment", "collapsible", "accordion"}
	tt := NewTester(func() {
		Column().Style(style.Height(60), style.Width(300), style.Align(style.Start)).Children(func() {
			ButtonBase().Label("button").Children(square("button"))
			CheckboxBase(on).Label("checkbox").Children(square("checkbox"))
			CheckboxStateBase(state).Label("checkstate").Children(square("checkstate"))
			SwitchBase(on).Label("switch").Children(square("switch"))
			RadioBase(choice, 1).Label("radio").Children(square("radio"))
			ToggleBase(on).Label("toggle").Children(square("toggle"))
			tb := TabsBase(tab)
			tb.List.Label("tabs").Children(func() { tb.Tab().Label("tab").Children(square("tab")) })
			sg := SegmentedBase(tab)
			sg.Group.Label("segments").Children(func() { sg.Segment().Label("segment").Children(square("segment")) })
			co := CollapsibleBase(open)
			co.Trigger.Label("collapsible").Children(square("collapsible"))
			co.Panel(func(p Element) { p.Label("panel").Children(square("panel")) })
			acc := AccordionBase()
			acc.Root.Children(func() {
				it := acc.Item(open)
				it.Trigger.Label("accordion").Children(square("accordion"))
			})
		})
	}, 400, 600)
	for _, name := range names {
		if r := box(t, tt, name); r.H != 30 {
			t.Errorf("%s is %v high in a column too short for it, want 30", name, r.H)
		}
	}
	open.Set(true)
	tt.Frame()
	if r := box(t, tt, "panel"); r.H != 60 {
		t.Errorf("a collapsible's panel is %v high in a column too short for it, want 60", r.H)
	}
	for _, name := range []string{"tabs", "segments"} {
		if r := box(t, tt, name); r.H != 30 {
			t.Errorf("the %s are %v high in a column too short for them, want 30", name, r.H)
		}
	}
	for _, name := range []string{"collapsible", "accordion"} {
		a, b := box(t, tt, name+" a"), box(t, tt, name+" b")
		if b.X < a.X+a.W || b.Y != a.Y {
			t.Errorf("%s's trigger stacks its children: %v and %v", name, a, b)
		}
	}
}

// TestWidgetsKeepTheirSize: the widgets that kept their size before 1.0
// keep it in a column too short for them: the buttons, check boxes,
// switches, toggles, triggers of selects and menus, segmented controls,
// collapsibles, text, date and number inputs.
func TestWidgetsKeepTheirSize(t *testing.T) {
	on, tab, open := NewSignal(false), NewSignal(0), NewSignal(false)
	state := NewSignal(CheckMixed)
	choice := NewSignal("a")
	n, d := NewSignal(0.5), NewSignal("5")
	date := NewSignal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	tt := NewTester(func() {
		Column().Style(style.Height(40), style.Width(300), style.Align(style.Start)).Children(func() {
			Button("button")
			PrimaryButton("primary")
			Checkbox(on, "checkbox")
			CheckboxState(state, "checkstate")
			Switch(on, "switch")
			Toggle(on, "toggle")
			Select(choice, []string{"a", "b"}).Label("select")
			MenuButton("menu", func(m *Menu) { m.Item("x") })
			Segmented(tab, "s1", "s2").Label("segmented")
			Collapsible("collapsible", open, func() {})
			TextInput(NewSignal("")).Label("input")
			DateInput(date).Label("date")
			NumberInput(n, 0, 1, 0.1).Label("number")
			DecimalInput(d, "0", "10", "1").Label("decimal")
		})
	}, 400, 800)
	for _, name := range []string{"button", "primary", "checkbox", "checkstate", "switch", "toggle", "select", "menu", "segmented", "collapsible", "input", "date", "number", "decimal"} {
		if r := box(t, tt, name); r.H < 16 {
			t.Errorf("%s is %v high in a column too short for it", name, r.H)
		}
	}
}
