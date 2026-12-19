package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/text"

	"github.com/egoist/mygo/style"
)

// TestTextInputBidiSelection selects with Shift and the arrows from the
// middle of a Hebrew word rightward into the English after it: the
// selection covers what shows between the anchor and the caret, runes
// apart in the text's order, which copying, typing over it, undo and an
// input method's composition all take as it shows, in an input and an
// area.
func TestTextInputBidiSelection(t *testing.T) {
	for _, multi := range []bool{false, true} {
		v := NewSignal("abc אבג def")
		tt := NewTester(func() {
			if multi {
				TextArea(v).Label("field").AutoFocus().Style(style.Width(300))
			} else {
				TextInput(v).Label("field").AutoFocus().Style(style.Width(300))
			}
		}, 400, 200)
		ed := editOf(t, tt, "field")
		tt.e.handle(func() { ed.setSelection(6, 6) })
		tt.Frame()
		for range 3 {
			tt.Key(Shift, KeyRight)
		}
		if got := ed.ranges(); !slices.Equal(got, []text.Range{{Start: 4, End: 6}, {Start: 7, End: 8}}) {
			t.Fatalf("multi %v: the selection is %v", multi, got)
		}
		tt.Command("copy")
		if got := tt.Clipboard(); got != "אב " {
			t.Fatalf("multi %v: copied %q", multi, got)
		}
		tt.Type("X")
		if got := v.Peek(); got != "abc Xגdef" {
			t.Fatalf("multi %v: typing over it left %q", multi, got)
		}
		tt.Key(Cmd, KeyZ)
		if got := v.Peek(); got != "abc אבג def" || ed.selected() != "אב " {
			t.Fatalf("multi %v: undo left %q, selecting %q", multi, got, ed.selected())
		}
		c := tt.TextInputState().Client
		c.SetMarkedText(nil, "候補", TextInputRange{Start: 2, End: 2})
		tt.Frame()
		if got := v.Peek(); got != "abc גdef" {
			t.Fatalf("multi %v: a composition over it left %q", multi, got)
		}
		c.ReplaceText(nil, "é")
		tt.Frame()
		if got := v.Peek(); got != "abc éגdef" {
			t.Fatalf("multi %v: the composition committed %q", multi, got)
		}
		tt.Key(Cmd, KeyZ)
		if got := v.Peek(); got != "abc אבג def" || ed.selected() != "אב " {
			t.Fatalf("multi %v: undoing the composition left %q, selecting %q", multi, got, ed.selected())
		}
	}
}

// TestTextInputArrowsMoveVisually moves the caret with the arrows through
// a Hebrew word between English ones: Right goes right as the text shows,
// which is back in the text's order inside the Hebrew word, and Left
// comes back the same way.
func TestTextInputArrowsMoveVisually(t *testing.T) {
	v := NewSignal("abc אבג def")
	tt := NewTester(func() {
		TextInput(v).Label("field").AutoFocus().Style(style.Width(300))
	}, 400, 100)
	ed := editOf(t, tt, "field")
	tt.e.handle(func() { ed.setSelection(0, 0) })
	tt.Frame()
	var xs []float32 // the caret's 12 stops, from the left
	for i := range 12 {
		if i > 0 {
			tt.Key(0, KeyRight)
		}
		x, _, _ := ed.caretXY(ed.caret)
		xs = append(xs, x)
	}
	for i := 1; i < len(xs); i++ {
		if xs[i] <= xs[i-1] {
			t.Fatalf("Right went left on screen at step %d: %v", i, xs)
		}
	}
	for i := len(xs) - 1; i > 0; i-- {
		tt.Key(0, KeyLeft)
		if x, _, _ := ed.caretXY(ed.caret); x != xs[i-1] {
			t.Fatalf("Left from step %d is at %v, Right was at %v", i, x, xs[i-1])
		}
	}
}
