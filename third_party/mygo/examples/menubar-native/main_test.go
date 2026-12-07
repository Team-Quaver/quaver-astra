package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A note typed copies, clears, and the keys of a panel hide it.
func TestQuickNotes(t *testing.T) {
	s := newNotes()
	hidden, copied := 0, ""
	s.hide = func() { hidden++ }
	s.copy = func(text string) { copied = text }
	tt := ui.NewTester(s.view, 380, 340)
	if err := tt.Click("Note"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Call Ana")
	if err := tt.Click("Copy note"); err != nil {
		t.Fatal(err)
	}
	if copied != "Call Ana" || !tt.HasText("Copied to clipboard.") {
		t.Errorf("copied %q, texts %q", copied, tt.Texts())
	}
	tt.Focus("Note")
	tt.Type("!")
	if tt.HasText("Copied to clipboard.") {
		t.Error("editing kept what the last action said")
	}
	if err := tt.Click("Clear"); err != nil {
		t.Fatal(err)
	}
	if s.text.Peek() != "" || !tt.Focused("Note") {
		t.Errorf("Clear left %q, the note focused %v", s.text.Peek(), tt.Focused("Note"))
	}
	tt.Key(0, ui.KeyEscape)
	tt.Key(ui.Cmd, ui.KeyW)
	if hidden != 2 {
		t.Errorf("Escape and Cmd+W hid the panel %d times", hidden)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
