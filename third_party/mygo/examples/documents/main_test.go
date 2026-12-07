package main

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// doc is a document that keeps what the note sets.
type doc struct {
	text     string
	reverted bool
}

func (d *doc) Set(text string)   { d.text = text }
func (d *doc) Revert() error     { d.reverted = true; return nil }
func (d *doc) SaveAnyway() error { return nil }

// What is typed goes to the document, and the window shows its state: the
// words, whether it is saved, and the bar of a conflict.
func TestNote(t *testing.T) {
	d := &doc{}
	n := newNote(d, "Hello", mygo.DocumentState{Path: "/tmp/a.md"})
	tt := ui.NewTester(n.view, 640, 480)
	if !tt.HasText("1 words") || !tt.HasText("Saved") || tt.HasText("Revert") {
		t.Fatalf("texts %q", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyEnd)
	tt.Type(" world")
	if d.text != "Hello world" || !tt.HasText("2 words") {
		t.Errorf("the document has %q, texts %q", d.text, tt.Texts())
	}
	n.state.Set(mygo.DocumentState{Path: "/tmp/a.md", Edited: true, Conflict: true})
	tt.Frame()
	if !tt.HasText("Edited") || !tt.HasText("Revert") {
		t.Errorf("in a conflict, texts %q", tt.Texts())
	}
	n.state.Set(mygo.DocumentState{Path: "/tmp/a.md"})
	tt.Frame()
	if tt.HasText("Revert") {
		t.Errorf("the conflict's bar stays")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
