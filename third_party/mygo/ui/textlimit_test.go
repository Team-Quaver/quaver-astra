package ui

import (
	"bytes"
	"testing"
)

// TestMaxLength cuts what the user types, pastes and commits to what
// fits, in UTF-16 units, and replaces a selection with what fits in its
// place; a value the app sets is not cut.
func TestMaxLength(t *testing.T) {
	v := NewSignal("")
	tt := NewTester(func() { TextInput(v).MaxLength(5).Label("field") }, 400, 100)
	tt.Focus("field")
	tt.Type("abcdefg")
	if v.Peek() != "abcde" {
		t.Fatalf("typed to %q", v.Peek())
	}
	tt.Command("selectAll")
	tt.SetClipboard("x😀😀y") // 😀 is two units
	tt.Command("paste")
	if v.Peek() != "x😀😀" {
		t.Errorf("pasted %q, want what fits without half an emoji", v.Peek())
	}
	tt.Command("selectAll")
	tt.SetClipboard("1234")
	tt.Command("paste")
	tt.Type("56789")
	if v.Peek() != "12345" {
		t.Errorf("pasted and typed %q", v.Peek())
	}
	v.Set("a longer value")
	tt.Frame()
	if v.Peek() != "a longer value" {
		t.Errorf("the app's value cut to %q", v.Peek())
	}
	area := NewSignal("")
	tt = NewTester(func() { TextArea(area).MaxLength(3).Label("area") }, 400, 100)
	tt.Focus("area")
	tt.Type("a")
	tt.Key(0, KeyEnter)
	tt.Type("bc")
	if area.Peek() != "a\nb" {
		t.Errorf("area %q, a newline counting as one", area.Peek())
	}
}

// TestOnPaste: a paste OnPaste takes changes nothing; one it leaves
// pastes; with it, Paste is on whatever the clipboard holds.
func TestOnPaste(t *testing.T) {
	v := NewSignal("hi")
	var seen []string
	take := true
	tt := NewTester(func() {
		TextArea(v).OnPaste(func(s string) bool {
			seen = append(seen, s)
			return take
		}).Label("area")
	}, 400, 100)
	tt.Focus("area")
	tt.SetClipboard("")
	if !commandEnabled(tt, "paste") {
		t.Error("paste off with OnPaste and an empty clipboard")
	}
	tt.Command("paste")
	tt.SetClipboard("there")
	tt.Command("paste")
	if v.Peek() != "hi" || len(seen) != 2 || seen[0] != "" || seen[1] != "there" {
		t.Errorf("taken pastes: %q, seen %q", v.Peek(), seen)
	}
	if commandEnabled(tt, "undo") {
		t.Error("a paste taken left a step of undo")
	}
	take = false
	tt.Command("paste")
	if v.Peek() != "hithere" {
		t.Errorf("a paste left: %q", v.Peek())
	}
}

// TestMaxLengthDropsComposition commits a composition with no room left:
// nothing of it goes in, and what was composed no longer shows, whether
// the input method commits it or the user pastes over it.
func TestMaxLengthDropsComposition(t *testing.T) {
	v := NewSignal("")
	tt := NewTester(func() { TextInput(v).MaxLength(3).Label("field") }, 400, 100)
	tt.Focus("field")
	tt.Type("abc")
	full := bytes.Clone(tt.Image().Pix)
	for _, commit := range []func(){
		func() { tt.Type("xy") },
		func() { tt.SetClipboard("z"); tt.Command("paste") },
	} {
		tt.Compose("xy", 2)
		if bytes.Equal(tt.Image().Pix, full) {
			t.Fatal("the composition does not show")
		}
		commit()
		if v.Peek() != "abc" {
			t.Errorf("committed with no room: %q", v.Peek())
		}
		if !bytes.Equal(tt.Image().Pix, full) {
			t.Error("what was composed still shows")
		}
	}
}

// TestOnPasteMovesSelection: an OnPaste that leaves the paste after it
// moved the selection pastes over the selection it made.
func TestOnPasteMovesSelection(t *testing.T) {
	v := NewSignal("hello")
	var area *TextAreaElement
	tt := NewTester(func() {
		area = TextArea(v).OnPaste(func(string) bool {
			area.SetTextSelection(0, 5)
			return false
		})
		area.Label("area")
	}, 400, 100)
	tt.Focus("area")
	tt.Key(Cmd, KeyEnd)
	tt.SetClipboard("bye")
	tt.Command("paste")
	if v.Peek() != "bye" {
		t.Errorf("pasted %q, want over the selection OnPaste made", v.Peek())
	}
}

// A value the app set past the limit stays: typing adds nothing to it,
// and Backspace still takes from it.
func TestMaxLengthLeavesValueSetByApp(t *testing.T) {
	v := NewSignal("abc")
	tt := NewTester(func() { TextInput(v).MaxLength(3).Label("field").AutoFocus() }, 300, 120)
	tt.Frame()
	tt.e.handle(func() { v.Set("abcdef") })
	tt.Frame()
	tt.Key(0, KeyEnd)
	tt.Type("X")
	if v.Peek() != "abcdef" {
		t.Fatalf("a value the app set became %q", v.Peek())
	}
	tt.Key(0, KeyBackspace)
	if v.Peek() != "abcde" {
		t.Fatalf("Backspace in a value past the limit gave %q", v.Peek())
	}
}
