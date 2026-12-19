package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// The bases that were rows before 1.0 are rows again, under the app's
// Style: 1.0 made them columns, so a select's trigger stacked its label
// over its chevron and an item its check mark over its text.
func TestBasesAreRows(t *testing.T) {
	on := NewSignal(false)
	state := NewSignal(CheckOff)
	chosen := NewSignal("a")
	menuOpen, selOpen := NewSignal(true), NewSignal(true)
	text := NewSignal("")
	tabs, segs := NewSignal(0), NewSignal(0)
	var cb *ComboboxParts
	two := func(el Element, name string) {
		el.Label(name).Children(func() {
			Box().Style(style.Width(10), style.Height(10)).Label(name + " a")
			Box().Style(style.Width(10), style.Height(10)).Label(name + " b")
		})
	}
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start), style.Gap(4)).Children(func() {
			two(ButtonBase(), "button")
			two(ButtonBase().Style(style.Direction(style.Vertical)), "column")
			two(CheckboxBase(on), "checkbox")
			two(CheckboxStateBase(state), "checkstate")
			m := MenuBase(menuOpen)
			two(m.Trigger, "menu")
			m.Popup(func(Element) { two(m.Item(), "menu item") })
			s := SelectBaseOpen(chosen, selOpen)
			two(s.Trigger, "select")
			s.Popup(func(Element) { two(s.Item("a"), "option") })
			cb = ComboboxBase(text)
			cb.Popup(func(Element) { two(cb.Item("x"), "suggestion") })
			tb := TabsBase(tabs)
			tb.List.Label("tabs").Children(func() {
				two(tb.Tab(), "tab")
				tb.Tab().Label("tab 2")
			})
			sg := SegmentedBase(segs)
			sg.Group.Label("segments").Children(func() {
				two(sg.Segment(), "segment")
				sg.Segment().Label("segment 2")
			})
		})
	}, 600, 800)
	cb.Input.Focus()
	text.Set("x")
	tt.Frame()
	beside := func(name string) bool {
		t.Helper()
		a, okA := tt.Find(name + " a")
		b, okB := tt.Find(name + " b")
		if !okA || !okB {
			t.Fatalf("%s isn't shown", name)
		}
		return b.X >= a.X+a.W && b.Y == a.Y
	}
	for _, name := range []string{"button", "checkbox", "checkstate", "menu", "menu item", "select", "option", "suggestion", "tab", "segment"} {
		if !beside(name) {
			t.Errorf("%s stacks its children", name)
		}
	}
	for _, pair := range [][2]string{{"tab", "tab 2"}, {"segment", "segment 2"}} {
		a, _ := tt.Find(pair[0])
		b, _ := tt.Find(pair[1])
		if b.X < a.X+a.W {
			t.Errorf("%s stacks under %s", pair[1], pair[0])
		}
	}
	// The app's Direction wins.
	if beside("column") {
		t.Error("a ButtonBase styled as a column is a row")
	}
}
