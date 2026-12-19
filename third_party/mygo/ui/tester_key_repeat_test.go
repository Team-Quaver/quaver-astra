package ui_test

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// An app's test holds a key down with the Tester's API alone: its first
// press, then its auto-repeat, which a shortcut's handler tells apart.
func TestTesterKeyRepeat(t *testing.T) {
	var got []bool
	tt := ui.NewTester(func() {
		c := ui.Current()
		ui.Shortcut(0, ui.KeyEscape, func() { got = append(got, c.ShortcutRepeated()) })
	}, 200, 100)
	tt.KeyPress(0, ui.KeyEscape)
	tt.KeyRepeat(0, ui.KeyEscape)
	tt.KeyRepeat(0, ui.KeyEscape)
	tt.KeyRelease(0, ui.KeyEscape)
	tt.Key(0, ui.KeyEscape)
	if !slices.Equal(got, []bool{false, true, true, false}) {
		t.Fatalf("ShortcutRepeated said %v, want [false true true false]", got)
	}
}
