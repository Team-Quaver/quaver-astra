package editor

import "testing"

// A step of undo carries a name for an Edit menu: an app's, set with
// NameStep in Transact or after an Edit, kept by Undo and Redo.
func TestBufferStepNames(t *testing.T) {
	b := NewBuffer("one")
	if b.UndoName() != "" || b.RedoName() != "" {
		t.Fatal("names with no steps")
	}
	b.Edit(Edit{Start: 3, End: 3, Text: " two"})
	if got := b.UndoName(); got != "" {
		t.Errorf("an Edit's step is named %q", got)
	}
	b.NameStep("Append")
	if got := b.UndoName(); got != "Append" {
		t.Errorf("UndoName %q after NameStep, want Append", got)
	}
	// Named before its first edit, in Transact: the step it makes.
	b.Transact(func() {
		b.NameStep("Rename Symbol")
		b.Edit(Edit{Start: 0, End: 3, Text: "uno"})
		b.Edit(Edit{Start: 4, End: 7, Text: "dos"})
	})
	if got := b.UndoName(); got != "Rename Symbol" {
		t.Errorf("UndoName %q after a named Transact, want Rename Symbol", got)
	}
	// Named after its edits, in Transact.
	b.Transact(func() {
		b.Edit(Edit{Start: 0, End: 0, Text: "> "})
		b.NameStep("Quote")
	})
	if got := b.UndoName(); got != "Quote" {
		t.Errorf("UndoName %q, want Quote", got)
	}
	b.Undo()
	if b.UndoName() != "Rename Symbol" || b.RedoName() != "Quote" {
		t.Errorf("after Undo: undo %q, redo %q", b.UndoName(), b.RedoName())
	}
	b.Redo()
	if b.UndoName() != "Quote" || b.RedoName() != "" {
		t.Errorf("after Redo: undo %q, redo %q", b.UndoName(), b.RedoName())
	}
	// The name of a Transact doesn't reach the next one.
	b.Transact(func() { b.Edit(Edit{Start: 0, End: 0, Text: "x"}) })
	if got := b.UndoName(); got != "" {
		t.Errorf("an unnamed Transact's step is named %q", got)
	}
}

// The editor names the steps it makes, in the window's language, as
// NSUndoManager's action names: typing, pasting, moving lines…
func TestEditorStepNames(t *testing.T) {
	ct := newEditorTest(t, "go", "one\ntwo|")
	ct.typ("s")
	if got := ct.st.Buffer.UndoName(); got != "Typing" {
		t.Errorf("after typing: %q, want Typing", got)
	}
	ct.run(MoveLinesUp)
	if got := ct.st.Buffer.UndoName(); got != "Move Lines" {
		t.Errorf("after MoveLinesUp: %q, want Move Lines", got)
	}
	ct.run(Undo)
	if got := ct.st.Buffer.RedoName(); got != "Move Lines" {
		t.Errorf("RedoName %q after undoing, want Move Lines", got)
	}
	ct.tt.SetClipboard("three")
	ct.run(Paste)
	if got := ct.st.Buffer.UndoName(); got != "Paste" {
		t.Errorf("after Paste: %q, want Paste", got)
	}
	ct.run(SelectAll)
	ct.run(Uppercase)
	if got := ct.st.Buffer.UndoName(); got != "Change Case" {
		t.Errorf("after Uppercase: %q, want Change Case", got)
	}
	ct.run(Cut)
	if got := ct.st.Buffer.UndoName(); got != "Cut" {
		t.Errorf("after Cut: %q, want Cut", got)
	}
	// An app's step through the editor keeps its own name.
	ct.st.Buffer.Transact(func() {
		ct.st.Buffer.NameStep("Insert Template")
		ct.typ("t")
	})
	if got := ct.st.Buffer.UndoName(); got != "Insert Template" {
		t.Errorf("an app's named step: %q", got)
	}

	ct = newEditorTest(t, "", "|")
	ct.tt.SetLocale("zh-Hans")
	t.Cleanup(func() { ct.tt.SetLocale("") })
	ct.tt.Frame()
	ct.typ("x")
	if got := ct.st.Buffer.UndoName(); got != "键入" {
		t.Errorf("typing in Chinese: %q, want 键入", got)
	}
}
