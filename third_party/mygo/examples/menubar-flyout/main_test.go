package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The panel's switches and slider set the app's state, and over the
// popover's material it draws no background.
func TestPanel(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 280, 230)
	// The switch is at the end of the row its text starts.
	r, ok := tt.Find("Focus mode")
	if !ok {
		t.Fatal("no Focus mode")
	}
	tt.ClickAt(ui.Point{X: 280 - 16 - 16, Y: r.Center().Y})
	if !a.focus.Peek() {
		t.Error("the switch did not turn focus mode on")
	}
	tt.Focus("Session length")
	tt.Key(0, ui.KeyRight)
	if !tt.HasText("Sessions of 27 minutes") {
		t.Errorf("Right set %v minutes, texts %q", a.minutes.Peek(), tt.Texts())
	}
	tt.SetVibrancy(true)
	if img := tt.Image(); img.Pix[img.PixOffset(4, 4)+3] != 0 {
		t.Error("over the material, the panel draws a background")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
