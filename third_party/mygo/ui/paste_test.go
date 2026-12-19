package ui

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo/style"
)

// The Edit menu's Paste, which takes Cmd+V on macOS before the window
// sees it, runs the window's Cmd+V when no text input has the focus, and
// pastes into one that does.
func TestPasteCommandShortcut(t *testing.T) {
	v := NewSignal("")
	pastes := 0
	tt := NewTester(func() {
		TextInput(v).Label("field").Style(style.Width(200))
		Shortcut(Cmd, KeyV, func() { pastes++ })
	}, 300, 100)
	want := 0
	if runtime.GOOS == "darwin" {
		want = 1
	}
	tt.Command("paste")
	if pastes != want {
		t.Fatalf("the menu's Paste ran Cmd+V %d times, want %d", pastes, want)
	}
	tt.Click("field")
	tt.SetClipboard("hi")
	tt.Command("paste")
	if v.Peek() != "hi" || pastes != want {
		t.Fatalf("a paste into the field made %q and ran Cmd+V %d times", v.Peek(), pastes)
	}
}

// Text whose lines end with a lone \r, as old Mac text does: a TextArea
// takes each as a newline, as it does \r\n, and a TextInput as a space
// (#1915).
func TestPasteLoneCR(t *testing.T) {
	area, input := NewSignal(""), NewSignal("")
	tt := NewTester(func() {
		TextArea(area).Label("area").Style(style.Width(200))
		TextInput(input).Label("input").Style(style.Width(200))
	}, 300, 200)
	tt.Click("area")
	tt.SetClipboard("1. A\r2. B\r\n3. C")
	tt.Key(Cmd, KeyV)
	if area.Peek() != "1. A\n2. B\n3. C" {
		t.Errorf("a TextArea pasted %q, want each line break a newline", area.Peek())
	}
	tt.Click("input")
	tt.Key(Cmd, KeyV)
	if input.Peek() != "1. A 2. B 3. C" {
		t.Errorf("a TextInput pasted %q, want each line break a space", input.Peek())
	}
}

// A paste is a step of undo of its own, even of one character right after
// typing, as NSTextView's: typing before it and after it stay apart.
func TestPasteIsItsOwnUndoStep(t *testing.T) {
	v := NewSignal("")
	tt := NewTester(func() { TextArea(v).Label("draft").Style(style.Width(200)) }, 300, 100)
	tt.Click("draft")
	tt.Type("a")
	tt.Type("b")
	tt.SetClipboard("x")
	tt.Key(Cmd, KeyV)
	tt.Type("c")
	for _, want := range []string{"abx", "ab", ""} {
		tt.Key(Cmd, KeyZ)
		if v.Peek() != want {
			t.Fatalf("undo made %q, want %q", v.Peek(), want)
		}
	}
}
