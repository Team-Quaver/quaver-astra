package ui_test

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// tooltipDesk is a column of buttons with tooltips and, over it, a
// DialogBase with a field that takes the focus.
func tooltipDesk(open *bool) func(c *ui.Context) {
	return func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			for i := 0; i < 6; i++ {
				ui.Row(c).Height(40).Children(func() {
					ui.ButtonBase(c).Width(300).Height(36).Label("row").Tooltip("A row's tooltip").
						Children(func() { ui.Text(c, "row") })
				})
			}
		})
		ui.DialogBase(c, open, func(backdrop, panel ui.Element) {
			panel.Width(300).Padding(20).Children(func() {
				ui.Text(c, "A dialog")
				ui.TextInput(c, new(string)).Label("Field").AutoFocus()
			})
		})
	}
}

func roleCount(tt *ui.Tester, r ui.Role) int {
	n := 0
	for _, a := range tt.AccessAll() {
		if a.Role == r {
			n++
		}
	}
	return n
}

// A dialog opened while the tooltip of a button under the pointer shows
// closes on the first Escape, the pointer still on the button (#2578).
func TestDialogClosesOnEscapeOverAShownTooltip(t *testing.T) {
	open := new(bool)
	tt := ui.NewTester(tooltipDesk(open), 640, 480)
	tt.Frame()
	tt.Move(150, 20)
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if n := roleCount(tt, ui.RoleTooltip); n != 1 {
		t.Fatalf("%d tooltips before the dialog, want 1", n)
	}
	*open = true
	tt.Frame()
	tt.Frame()
	if n := roleCount(tt, ui.RoleDialog); n != 1 {
		t.Fatalf("%d dialogs, want 1", n)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Frame()
	if n := roleCount(tt, ui.RoleDialog); n != 0 {
		t.Errorf("Escape left %d dialogs, want 0", n)
	}
	if *open {
		t.Error("Escape left open true")
	}
}
