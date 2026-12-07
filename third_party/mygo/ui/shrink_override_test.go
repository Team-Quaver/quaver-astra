package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// A widget that keeps its size where the room is short, as a check box,
// shrinks when the app gives it a Shrink, as an app's Shrink(1) over a
// widget's Shrink(0) did before 1.0.
func TestAppShrinkOverWidgetNoShrink(t *testing.T) {
	var kept, shrunk Element
	NewTester(func() {
		Row().Style(style.Width(s(100))).Children(func() {
			kept = Checkbox(NewSignal(false), "alpha beta gamma delta")
		})
		Row().Style(style.Width(s(100))).Children(func() {
			shrunk = Checkbox(NewSignal(false), "alpha beta gamma delta").Style(style.Shrink(1))
		})
	}, 400, 200)
	if w := kept.Bounds().W; w <= 100 {
		t.Errorf("the check box shrank to %v in a row of 100", w)
	}
	if w := shrunk.Bounds().W; w > 100 {
		t.Errorf("with Shrink(1), the check box is %v wide in a row of 100", w)
	}
}
