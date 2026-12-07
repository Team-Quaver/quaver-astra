package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The view runs without a window in tests, which click and press keys as a
// user would.
func TestCounter(t *testing.T) {
	tt := ui.NewTester(counter, 360, 260)
	for _, label := range []string{"Increment", "Increment", "Decrement"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	if !tt.HasText("1") {
		t.Errorf("texts %q after the buttons, want 1", tt.Texts())
	}
	tt.Key(0, ui.KeyUp)
	tt.Key(0, ui.KeyUp)
	tt.Key(0, ui.KeyDown)
	if !tt.HasText("2") {
		t.Errorf("texts %q after the arrow keys, want 2", tt.Texts())
	}
	if err := tt.Click("Reset"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("0") {
		t.Errorf("texts %q after Reset, want 0", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
