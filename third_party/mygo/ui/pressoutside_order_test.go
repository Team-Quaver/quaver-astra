package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// OnPressOutside and OnPressInside run once the press went to what is
// under the pointer: the focus is already on what it pressed, as pre-1.0's
// PressedOutside saw it.
func TestPressOutsideAfterFocusMoves(t *testing.T) {
	body, other := NewSignal(""), NewSignal("")
	var seen []string
	tt := NewTester(func() {
		Column().Children(func() {
			var in Element
			Column().Style(style.Padding(10)).Children(func() {
				in = TextInput(body).Label("Body")
			}).OnPressOutside(func() {
				if Untrack(in.Focused) {
					seen = append(seen, "outside, body focused")
				} else {
					seen = append(seen, "outside, body unfocused")
				}
			}).OnPressInside(func() {
				if Untrack(in.Focused) {
					seen = append(seen, "inside, body focused")
				} else {
					seen = append(seen, "inside, body unfocused")
				}
			})
			TextInput(other).Label("Other")
		})
	}, 300, 200)
	if err := tt.Click("Body"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Other"); err != nil {
		t.Fatal(err)
	}
	want := []string{"inside, body focused", "outside, body unfocused"}
	if len(seen) != 2 || seen[0] != want[0] || seen[1] != want[1] {
		t.Fatalf("the presses saw %q, want %q", seen, want)
	}
}
