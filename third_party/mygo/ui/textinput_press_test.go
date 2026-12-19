package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// Typing while the button is still down, as a touchpad's late release
// lets it, does not move the caret back to the pointer between the keys.
func TestTypingEndsTheDragOfAPress(t *testing.T) {
	for _, tc := range []struct {
		name   string
		clicks int
		x      float32
		want   string
	}{
		{"caret at the start", 1, 2, "8085"},
		{"caret at the end", 1, 150, "8580"},
		{"a word selected", 2, 20, "80"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := NewSignal("85")
			tt := NewTester(func() {
				TextInput(v).Label("field").Style(style.Width(200))
			}, 300, 100)
			r := box(t, tt, "field")
			p := Point{r.X + tc.x, r.Y + r.H/2}
			for range tc.clicks - 1 {
				tt.Press(p, 0)
				tt.Release(p)
			}
			tt.PressButton(p, 0, tc.clicks)
			tt.KeyPress(0, Key8)
			tt.Type("8")
			tt.KeyRelease(0, Key8)
			tt.KeyPress(0, Key0)
			tt.Type("0")
			tt.KeyRelease(0, Key0)
			tt.Release(p)
			if v.Peek() != tc.want {
				t.Errorf("value %q, want %q", v.Peek(), tc.want)
			}
		})
	}
}
