package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The field takes the focus as it shows, and types, deletes and moves its
// caret by graphemes through the text services' UTF-16 offsets.
func TestField(t *testing.T) {
	f := newField("ab😀")
	tt := ui.NewTester(f.view, 760, 240)
	if !tt.Focused("Custom text field") {
		t.Fatal("the field does not have the focus")
	}
	tt.Type("c")
	if f.text != "ab😀c" || !tt.HasText("4 characters") {
		t.Fatalf("typed: %q, texts %q", f.text, tt.Texts())
	}
	tt.Key(0, ui.KeyLeft)
	tt.Key(0, ui.KeyLeft)
	tt.Key(0, ui.KeyBackspace)
	if f.text != "a😀c" {
		t.Errorf("after a backspace before the emoji: %q", f.text)
	}
	tt.Key(0, ui.KeyDelete)
	if f.text != "ac" {
		t.Errorf("Delete took %q, want the emoji whole", f.text)
	}
	tt.Key(ui.Shift, ui.KeyEnd)
	if got := f.selection.Range; got != (ui.TextInputRange{Start: 1, End: 2}) {
		t.Errorf("Shift+End selected %v", got)
	}
	tt.Compose("ü", 1)
	if _, ok := f.MarkedRange(); !ok || f.text != "aü" {
		t.Errorf("composing: %q, marked %v", f.text, ok)
	}
	tt.Type("ü")
	if _, ok := f.MarkedRange(); ok || f.text != "aü" {
		t.Errorf("committed: %q, still marked %v", f.text, ok)
	}
	if !tt.Command("selectAll") || f.selection.Range != (ui.TextInputRange{End: 2}) {
		t.Errorf("Select All from the Edit menu selected %v", f.selection.Range)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
