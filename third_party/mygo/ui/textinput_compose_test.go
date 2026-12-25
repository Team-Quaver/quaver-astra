package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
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

// A composition is committed as the focus leaves, as the system's text
// fields keep it: tapping Send straight after a word an on-screen
// keyboard composes sends the word, and the input, its OnChange and its
// OnFocus(false) see it before Send's OnClick runs. Committed, it is the
// composition's step of undo (#4090).
func TestComposingCommittedOnBlur(t *testing.T) {
	for _, area := range []bool{false, true} {
		v := NewSignal("")
		var sent, blurred string
		changes := 0
		tt := NewTester(func() {
			if area {
				TextArea(v).OnChange(func() { changes++ }).Label("Message").OnFocus(func(in bool) {
					if !in {
						blurred = v.Peek()
					}
				}).Style(style.Width(200), style.Height(60))
			} else {
				TextInput(v).OnChange(func() { changes++ }).Label("Message").OnFocus(func(in bool) {
					if !in {
						blurred = v.Peek()
					}
				}).Style(style.Width(200))
			}
			Button("Send").OnClick(func() { sent = v.Peek() })
		}, 300, 200)
		tt.Click("Message")
		tt.Type("hello ")
		tt.Compose("world", 5)
		was := changes
		tt.Click("Send")
		tt.Frame()
		ed := editOf(t, tt, "Message")
		if sent != "hello world" || v.Peek() != "hello world" || blurred != "hello world" || ed.composing != "" {
			t.Fatalf("area %v: sent %q, field %q, seen on blur %q, composing %q; want %q and nothing composed",
				area, sent, v.Peek(), blurred, ed.composing, "hello world")
		}
		if changes != was+1 {
			t.Fatalf("area %v: OnChange ran %d times as the composition was committed, want 1", area, changes-was)
		}
		tt.Focus("Message")
		tt.Command("undo")
		if v.Peek() != "hello " {
			t.Fatalf("area %v: one undo after the commit left %q, want %q", area, v.Peek(), "hello ")
		}
		// What is typed after it is a step of its own.
		tt.Command("redo")
		tt.Type("!")
		tt.Command("undo")
		if v.Peek() != "hello world" {
			t.Fatalf("area %v: undo of what was typed after left %q", area, v.Peek())
		}
	}
}

// The focus leaving commits what an input method composes through the
// client (macOS, Windows' TSF, GTK, phones' keyboards), in each kind of
// input, as one step of undo.
func TestClientCompositionCommittedOnBlur(t *testing.T) {
	for _, f := range imeFields(t, "ab") {
		tt := f.tt
		c := tt.TextInputState().Client
		c.SetMarkedText(nil, "中", TextInputRange{Start: 1, End: 1})
		tt.Frame()
		tt.e.setFocus(0, false)
		tt.Frame()
		if f.value() != "ab中" || tt.TextInputState().Active {
			t.Fatalf("%s: after the focus went the value is %q, input active %v", f.name, f.value(), tt.TextInputState().Active)
		}
		tt.Focus("field")
		tt.Key(Cmd, KeyZ)
		if f.value() != "ab" {
			t.Fatalf("%s: one undo after the commit left %q", f.name, f.value())
		}
	}
}

// An input method asks where it composes as soon as it marked text,
// before the frame that lays the marked text out. A text area as wide as
// what it shows answers from the box the marked text gives it, the caret
// inside: not from the narrower box it had, which the caret is out of,
// and where the input method put its candidates at the screen's corner.
// The caret the edit tells the platform at once is the one the frame
// tells too.
func TestComposingBoundsBeforeTheFrame(t *testing.T) {
	v := NewSignal("")
	composing := NewSignal("")
	tt := NewTester(func() {
		c := Current()
		TextAreaBase(v).Label("note").AutoFocus().
			ObserveInput(func(ev InputEvent) {
				if ev.Kind == InputCompose {
					composing.Set(ev.Text)
				}
			}).
			Style(style.Width(func() float32 {
				// The text's width, and the caret's.
				return c.ShapeText(v.Get()+composing.Get(), style.Of(), 1000).Width + 1
			}))
	}, 600, 200)
	tt.Frame()
	c := tt.TextInputState().Client
	for _, s := range []string{"n", "ni", "nih", "niha", "nihao"} {
		caret := platform.TextRange{Start: len(s), End: len(s)}
		c.SetMarkedText(nil, s, caret)
		b, _, ok := c.BoundsForRange(caret)
		told := tt.TextInputState().Caret
		tt.Frame()
		want, _, wantOK := c.BoundsForRange(caret)
		if !wantOK || !ok || b != want {
			t.Fatalf("composing %q: the caret's bounds before the frame %+v (%v), want %+v (%v) as after it", s, b, ok, want, wantOK)
		}
		if after := tt.TextInputState().Caret; told != after {
			t.Fatalf("composing %q: the caret told before the frame %+v, want %+v as after it", s, told, after)
		}
	}
}
