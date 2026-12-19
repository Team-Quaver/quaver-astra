package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// Keys typed while an input method composes in the focus are its own, as
// Enter choosing a candidate: a text input submits nothing until the
// composition is committed (#1815).
func TestComposingEnterSubmitsNothing(t *testing.T) {
	v := NewSignal("")
	submits := 0
	tt := NewTester(func() {
		TextInput(v).OnSubmit(func() { submits++ }).Label("field").AutoFocus()
	}, 400, 200)
	tt.Frame()
	ed := editOf(t, tt, "field")
	tt.Compose("ご", 1)
	tt.Key(0, KeyEnter)
	if submits != 0 || v.Peek() != "" || ed.composing == "" {
		t.Fatalf("Enter while composing: %d submits, value %q, composing %q; want none, \"\", composing", submits, v.Peek(), ed.composing)
	}
	// The input method commits, and Enter submits then.
	tt.Type("ご")
	tt.Key(0, KeyEnter)
	if submits != 1 || v.Peek() != "ご" || ed.composing != "" {
		t.Fatalf("Enter once committed: %d submits, value %q, composing %q; want 1, \"ご\", none", submits, v.Peek(), ed.composing)
	}
}

// A shortcut around the focus or the window's is not pressed by a key the
// input method has, but is by a chord with Cmd, which input methods leave,
// as macOS sends it.
func TestComposingKeyPressesNoShortcut(t *testing.T) {
	v := NewSignal("")
	var f5, save int
	tt := NewTester(func() {
		Shortcut(0, KeyF5, func() { f5++ })
		Shortcut(Cmd, KeyS, func() { save++ })
		TextInput(v).Label("field").AutoFocus()
	}, 400, 200)
	tt.Frame()
	tt.Compose("にほ", 2)
	tt.Key(0, KeyF5)
	tt.Key(Cmd, KeyS)
	if f5 != 0 || save != 1 {
		t.Fatalf("while composing: F5 pressed %d times, Cmd+S %d; want 0 and 1", f5, save)
	}
	tt.Compose("", 0)
	tt.Key(0, KeyF5)
	if f5 != 1 {
		t.Fatalf("F5 once the composition ended pressed %d times, want 1", f5)
	}
}

// Escape giving a composition up in a dialog's text input closes no
// dialog, and the composition is left to the input method.
func TestComposingEscapeClosesNoDialog(t *testing.T) {
	open := NewSignal(true)
	v := NewSignal("")
	tt := NewTester(func() {
		Dialog(open, func(panel Element) {
			TextInput(v).Label("field").AutoFocus()
		})
	}, 500, 400)
	tt.Frame()
	tt.Compose("か", 1)
	tt.Key(0, KeyEscape)
	if !open.Peek() || editOf(t, tt, "field").composing == "" {
		t.Fatalf("Escape while composing: dialog open %v, composing %q; want open, composing", open.Peek(), editOf(t, tt, "field").composing)
	}
	tt.Compose("", 0) // the input method gives it up
	tt.Key(0, KeyEscape)
	if open.Peek() {
		t.Fatal("Escape once the composition ended did not close the dialog")
	}
}

// A composition typed through events (a Tester's Compose and Type, and
// platforms without the client) in place of a selection is one step of
// undo with the selection it replaced, as through the client.
func TestComposingEventsUndoOnce(t *testing.T) {
	for _, area := range []bool{false, true} {
		v := NewSignal("ab")
		tt := NewTester(func() {
			if area {
				TextArea(v).Label("field").Style(style.Width(200), style.Height(60))
			} else {
				TextInput(v).Label("field").Style(style.Width(200))
			}
		}, 300, 100)
		tt.Focus("field")
		tt.Key(0, KeyEnd)
		tt.Key(Shift, KeyLeft)
		tt.Compose("中文", 1)
		if v.Peek() != "a" {
			t.Fatalf("area %v: composing over the selection left %q", area, v.Peek())
		}
		tt.Type("中文")
		if v.Peek() != "a中文" {
			t.Fatalf("area %v: committed %q", area, v.Peek())
		}
		tt.Command("undo")
		if ed := editOf(t, tt, "field"); v.Peek() != "ab" || ed.anchor != 2 || ed.caret != 1 {
			t.Fatalf("area %v: one undo of a composition left %q selecting %d,%d, want ab selecting 2,1", area, v.Peek(), ed.anchor, ed.caret)
		}
		tt.Command("redo")
		if v.Peek() != "a中文" {
			t.Fatalf("area %v: redone to %q", area, v.Peek())
		}
		// Given up, a composition that replaced nothing leaves no step:
		// what is typed next is a step of its own.
		tt.Compose("x", 1)
		tt.Compose("", 0)
		tt.Type("!")
		tt.Command("undo")
		if v.Peek() != "a中文" {
			t.Fatalf("area %v: undo after a composition given up left %q", area, v.Peek())
		}
	}
}

// Composing tells whether an input method composes in a text input or a
// text area, and a binding reading it follows it, as composing starts and
// as the input method commits.
func TestComposingFollowed(t *testing.T) {
	for _, area := range []bool{false, true} {
		v := NewSignal("")
		var composing func() bool
		tt := NewTester(func() {
			if area {
				a := TextArea(v)
				a.Label("field").AutoFocus()
				composing = a.Composing
			} else {
				in := TextInput(v)
				in.Label("field").AutoFocus()
				composing = in.Composing
			}
			Text(func() string {
				if composing() {
					return "composing"
				}
				return "idle"
			})
		}, 400, 200)
		tt.Frame()
		if !tt.HasExactText("idle") || composing() {
			t.Fatalf("area %v: composing before the input method", area)
		}
		tt.Compose("ni", 2)
		if !tt.HasExactText("composing") || !composing() {
			t.Fatalf("area %v: the binding does not show the composition", area)
		}
		tt.Type("你")
		if !tt.HasExactText("idle") || composing() || v.Peek() != "你" {
			t.Fatalf("area %v: once committed, composing %v, value %q", area, composing(), v.Peek())
		}
	}
}
