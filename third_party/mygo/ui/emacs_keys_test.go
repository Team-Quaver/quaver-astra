package ui

import (
	"runtime"
	"testing"

	sty "github.com/egoist/mygo/style"
)

// macOS's text fields take Emacs's keys.
func TestEmacsKeys(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("only macOS text fields have them")
	}
	text := NewSignal("one two\nthree")
	tt := NewTester(func() {
		TextArea(text).AutoFocus().Style(sty.Width(sty.Fill), sty.Height(sty.Fill))
	}, 300, 200)
	tt.Key(Cmd, KeyDown) // the end of the text
	tt.Key(Ctrl, KeyA)   // the start of "three"
	tt.Type(">")
	if text.Peek() != "one two\n>three" {
		t.Fatalf("Control-A, then typing: %q", text.Peek())
	}
	tt.Key(Ctrl, KeyP) // up into "one two"
	tt.Key(Ctrl, KeyE)
	tt.Key(Ctrl, KeyK) // at the end, joins the next paragraph
	if text.Peek() != "one two>three" {
		t.Fatalf("Control-P, -E, -K: %q", text.Peek())
	}
	tt.Key(Ctrl, KeyA)
	tt.Key(Ctrl, KeyF)
	tt.Key(Ctrl, KeyD)
	if text.Peek() != "oe two>three" {
		t.Fatalf("Control-A, -F, -D: %q", text.Peek())
	}
	tt.Key(Ctrl, KeyK)
	tt.Key(Ctrl, KeyH)
	if text.Peek() != "" {
		t.Errorf("Control-K, -H: %q", text.Peek())
	}
}
