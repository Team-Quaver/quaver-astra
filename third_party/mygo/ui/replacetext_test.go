package ui

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

// replacer shows a text input, or a text area, of v, and replaces runes of
// its text as a handler of the app does.
type replacer struct {
	tt      *Tester
	v       *Signal[string]
	replace func(start, end int, s string)
	sel     func() (int, int)
}

func newReplacer(t *testing.T, v *Signal[string], multi bool) *replacer {
	r := &replacer{v: v}
	r.tt = NewTester(func() {
		if multi {
			in := TextArea(v)
			r.replace = func(a, b int, s string) { in.ReplaceText(a, b, s) }
			r.sel = in.TextSelection
			in.Label("field").Style(style.Width(380), style.Height(200))
		} else {
			in := TextInput(v)
			r.replace = func(a, b int, s string) { in.ReplaceText(a, b, s) }
			r.sel = in.TextSelection
			in.Label("field").Style(style.Width(380))
		}
	}, 400, 300)
	if err := r.tt.Focus("field"); err != nil {
		t.Fatal(err)
	}
	return r
}

// do replaces the runes from start to end with s, in a handler.
func (r *replacer) do(start, end int, s string) {
	r.tt.e.handle(func() { r.replace(start, end, s) })
	r.tt.Frame()
}

// A text the app puts in place of the user's is a step of undo of its
// own: Undo brings the user's words back, and Redo the app's text.
func TestReplaceTextUndo(t *testing.T) {
	for _, multi := range []bool{false, true} {
		v := NewSignal("")
		r := newReplacer(t, v, multi)
		tt := r.tt
		tt.Type("my words")
		var changes []string
		tt.e.handle(func() {
			r.replace(0, math.MaxInt, "Generated title")
			changes = append(changes, v.Peek())
		})
		tt.Frame()
		if v.Peek() != "Generated title" || len(changes) != 1 {
			t.Fatalf("multi %v: replaced to %q", multi, v.Peek())
		}
		ed := editOf(t, tt, "field")
		if ed.caret != ed.n() || ed.anchor != ed.caret {
			t.Errorf("multi %v: caret %d, anchor %d of %d runes", multi, ed.caret, ed.anchor, ed.n())
		}
		tt.Key(Cmd, KeyZ)
		if v.Peek() != "my words" {
			t.Errorf("multi %v: undo made %q", multi, v.Peek())
		}
		tt.Key(Cmd|Shift, KeyZ)
		if v.Peek() != "Generated title" {
			t.Errorf("multi %v: redo made %q", multi, v.Peek())
		}
		// Typing at once after it is a step of its own.
		tt.Type("!")
		tt.Key(Cmd, KeyZ)
		if v.Peek() != "Generated title" {
			t.Errorf("multi %v: undoing the typing made %q", multi, v.Peek())
		}
	}
}

// What was typed before the app replaces the text comes first, so that
// Undo brings it back.
func TestReplaceTextAfterTyping(t *testing.T) {
	v := NewSignal("")
	r := newReplacer(t, v, true)
	r.tt.Type("ab")
	r.do(0, math.MaxInt, "new")
	if v.Peek() != "new" {
		t.Fatalf("replaced to %q", v.Peek())
	}
	r.tt.Key(Cmd, KeyZ)
	if v.Peek() != "ab" {
		t.Errorf("undo made %q", v.Peek())
	}
}

// Replacing the text with itself makes no step and no change.
func TestReplaceTextSame(t *testing.T) {
	v := NewSignal("")
	r := newReplacer(t, v, false)
	r.tt.Type("same")
	ed := editOf(t, r.tt, "field")
	steps := len(ed.hist.undo)
	changes := 0
	r.tt.e.handle(func() {
		Watch(v.Get, func(string, string) { changes++ })
	})
	changes = 0
	r.do(0, math.MaxInt, "same")
	if changes != 0 || len(ed.hist.undo) != steps {
		t.Errorf("%d changes, %d steps, want %d", changes, len(ed.hist.undo), steps)
	}
}

// A one-line input takes line breaks as spaces, and MaxLength does not
// cut the app's text.
func TestReplaceTextLimits(t *testing.T) {
	v := NewSignal("")
	var in *TextInputElement
	tt := NewTester(func() {
		in = TextInput(v).MaxLength(3)
		in.Label("field")
	}, 400, 300)
	tt.e.handle(func() { in.ReplaceText(0, math.MaxInt, "one\ntwo") })
	tt.Frame()
	if v.Peek() != "one two" {
		t.Errorf("replaced to %q", v.Peek())
	}
}

// A line break of two characters is one, as in a paste: a space of a
// one-line input and a line feed of a text area; a text the input holds
// already, once its line breaks are taken so, makes no step.
func TestReplaceTextCRLF(t *testing.T) {
	for _, multi := range []bool{false, true} {
		want := "one two three"
		if multi {
			want = "one\ntwo\nthree"
		}
		v := NewSignal("")
		r := newReplacer(t, v, multi)
		r.do(0, math.MaxInt, "one\r\ntwo\rthree")
		if v.Peek() != want {
			t.Errorf("multi %v: replaced to %q, want %q", multi, v.Peek(), want)
		}
		ed := editOf(t, r.tt, "field")
		steps := len(ed.hist.undo)
		r.do(0, math.MaxInt, "one\r\ntwo\rthree")
		if v.Peek() != want || len(ed.hist.undo) != steps {
			t.Errorf("multi %v: the same text made %q, %d steps, want %d", multi, v.Peek(), len(ed.hist.undo), steps)
		}
	}
}

// The text of an input editing a TextBuffer: the buffer takes it, and
// Undo brings the user's text back.
func TestReplaceTextBuffer(t *testing.T) {
	for _, multi := range []bool{false, true} {
		b := NewTextBuffer("")
		var replace func(a, z int, s string)
		tt := NewTester(func() {
			if multi {
				in := TextAreaBuffer(b)
				replace = func(a, z int, s string) { in.ReplaceText(a, z, s) }
				in.Label("field").Style(style.Width(380), style.Height(120))
			} else {
				in := TextInputBuffer(b)
				replace = func(a, z int, s string) { in.ReplaceText(a, z, s) }
				in.Label("field").Style(style.Width(380))
			}
		}, 400, 140)
		tt.Focus("field")
		tt.Type("mine")
		theirs := strings.Repeat("theirs ", 3)
		tt.e.handle(func() { replace(0, math.MaxInt, theirs) })
		tt.Frame()
		if b.String() != theirs {
			t.Fatalf("multi %v: the buffer holds %q", multi, b.String())
		}
		tt.Key(Cmd, KeyZ)
		if b.String() != "mine" {
			t.Errorf("multi %v: undo left %q", multi, b.String())
		}
		tt.Key(Cmd|Shift, KeyZ)
		if b.String() != theirs {
			t.Errorf("multi %v: redo left %q", multi, b.String())
		}
	}
}

// A completion of the word before the caret and an insert at it, each a
// step of undo, the caret after the text put in.
func TestReplaceTextRange(t *testing.T) {
	v := NewSignal("")
	r := newReplacer(t, v, false)
	tt := r.tt
	tt.Type("hi @br")
	tt.e.handle(func() {
		_, caret := r.sel()
		r.replace(caret-3, caret, "@brodie ")
	})
	tt.Frame()
	ed := editOf(t, tt, "field")
	if v.Peek() != "hi @brodie " || ed.caret != 11 || ed.anchor != 11 {
		t.Fatalf("completed to %q, caret %d, anchor %d", v.Peek(), ed.caret, ed.anchor)
	}
	ed.anchor, ed.caret = 2, 2
	tt.e.handle(func() {
		a, z := r.sel()
		r.replace(a, z, " 👋")
	})
	tt.Frame()
	if v.Peek() != "hi 👋 @brodie " || ed.caret != 4 {
		t.Fatalf("inserted to %q, caret %d", v.Peek(), ed.caret)
	}
	tt.Key(Cmd, KeyZ)
	if v.Peek() != "hi @brodie " {
		t.Errorf("first undo made %q", v.Peek())
	}
	tt.Key(Cmd, KeyZ)
	if v.Peek() != "hi @br" {
		t.Errorf("second undo made %q", v.Peek())
	}
	// Offsets out of the text or the wrong way round are kept within it.
	r.do(math.MaxInt, -1, "x")
	if v.Peek() != "x" {
		t.Errorf("clamped replace made %q", v.Peek())
	}
}

// OnPaste's pattern for text of the app's own in place of a paste: fn
// takes the paste, as of an image it uploads, and inserts a link with
// ReplaceText at the caret or over the selection, as one step of undo.
func TestOnPasteReplaceText(t *testing.T) {
	v := NewSignal("before after")
	var in *TextAreaElement
	tt := NewTester(func() {
		in = TextArea(v).OnPaste(func(s string) bool {
			if s != "" {
				return false
			}
			// An image: the clipboard holds no text.
			a, z := in.TextSelection()
			in.ReplaceText(a, z, "![image](u)")
			return true
		})
		in.Label("draft").Style(style.Width(300))
	}, 400, 200)
	tt.Focus("draft")
	tt.Key(0, KeyHome)
	for range len("before ") {
		tt.Key(0, KeyRight)
	}
	tt.SetClipboard("")
	tt.Key(Cmd, KeyV)
	if v.Peek() != "before ![image](u)after" {
		t.Fatalf("inserted at the caret, it became %q", v.Peek())
	}
	tt.Type("!")
	if v.Peek() != "before ![image](u)!after" {
		t.Fatalf("typed after the insert, it became %q", v.Peek())
	}
	tt.Key(Cmd, KeyZ)
	tt.Key(Cmd, KeyZ)
	if v.Peek() != "before after" {
		t.Fatalf("undone, it became %q", v.Peek())
	}
	// Over a selection.
	tt.Key(Cmd, KeyA)
	tt.Key(Cmd, KeyV)
	if v.Peek() != "![image](u)" {
		t.Fatalf("inserted over the selection, it became %q", v.Peek())
	}
	tt.Key(Cmd, KeyZ)
	if v.Peek() != "before after" {
		t.Fatalf("undone, it became %q", v.Peek())
	}
}
