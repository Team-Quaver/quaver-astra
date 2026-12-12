package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// TestAccordionDisabledHeaders: in an AccordionBase, the arrows, Home and
// End pass over the triggers disabled.
func TestAccordionDisabledHeaders(t *testing.T) {
	names := []string{"A", "B", "C", "D", "E"}
	off := []bool{false, true, false, true, true}
	tt := NewTester(func() {
		acc := AccordionBase()
		acc.Root.Children(func() {
			for i, name := range names {
				item := acc.Item(NewSignal(false))
				item.Trigger.Label(name).Style(style.Height(30)).Disabled(off[i]).Children(func() { Text(name) })
			}
		})
	}, 200, 200)
	tt.Click("A")
	for _, step := range []struct {
		key  Key
		want string
	}{{KeyDown, "C"}, {KeyDown, "C"}, {KeyUp, "A"}, {KeyUp, "A"}, {KeyEnd, "C"}, {KeyHome, "A"}} {
		tt.Key(0, step.key)
		if !tt.Focused(step.want) {
			t.Fatalf("%v did not move to %s", step.key, step.want)
		}
	}
}
