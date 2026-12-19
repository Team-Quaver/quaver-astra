package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// A popover whose anchor goes stays where it was as it closes, rather
// than move to the window's corner.
func TestPopoverStaysAsItsAnchorGoes(t *testing.T) {
	open, shown := NewSignal(true), NewSignal(true)
	tt := NewTester(func() {
		Column().Style(style.Height(style.Fill), style.Padding(80)).Children(func() {
			var b Element
			Show(shown.Get, func() { b = Button("Anchor") })
			Popover(b, open, func(panel Element) {
				panel.Style(style.Width(120), style.Height(60)).Label("Panel")
			})
		})
	}, 400, 300)
	was := tt.e.absRect(tt.find("Panel"))
	shown.Set(false)
	tt.Frame()
	id := tt.find("Panel")
	if id == 0 {
		t.Fatal("the popover went at once: nothing to see")
	}
	if now := tt.e.absRect(id); now != was {
		t.Errorf("the anchor gone, the popover moved from %v to %v", was, now)
	}
}
