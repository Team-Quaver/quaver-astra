package richtext

import "testing"

// Steps of undo carry names for an Edit menu: the editor's own (typing,
// formatting, pasting, cutting) and an app's (Edit.Name), kept by Undo
// and Redo.
func TestRichTextStepNames(t *testing.T) {
	doc := NewDocument(NewText("one two"))
	tt, _ := editorTester(t, doc, 500, 400, EditorOptions{})
	focusEditor(t, tt)
	if doc.UndoName() != "" || doc.RedoName() != "" {
		t.Fatal("names with no steps")
	}
	doc.SetSelection(7, 7)
	tt.Frame()
	tt.Type("s")
	if got := doc.UndoName(); got != "Typing" {
		t.Errorf("after typing: %q, want Typing", got)
	}
	doc.SetSelection(0, 3)
	tt.Frame()
	tt.Command("bold")
	if got := doc.UndoName(); got != "Format" {
		t.Errorf("after bold: %q, want Format", got)
	}
	doc.Undo()
	if doc.UndoName() != "Typing" || doc.RedoName() != "Format" {
		t.Errorf("after Undo: undo %q, redo %q", doc.UndoName(), doc.RedoName())
	}
	doc.Redo()
	tt.SetClipboard("")
	tt.Command("cut")
	if got := doc.UndoName(); got != "Cut" {
		t.Errorf("after cut: %q, want Cut", got)
	}
	tt.Command("paste")
	if got := doc.UndoName(); got != "Paste" {
		t.Errorf("after paste: %q, want Paste", got)
	}
	doc.Edit(func(e *Edit) {
		e.Name("Insert Signature")
		e.ReplaceString(0, 0, "Ann: ", Attributes{})
	})
	if got := doc.UndoName(); got != "Insert Signature" {
		t.Errorf("an app's step: %q", got)
	}
	doc.Edit(func(e *Edit) { e.ReplaceString(0, 0, "> ", Attributes{}) })
	if got := doc.UndoName(); got != "" {
		t.Errorf("an app's unnamed step: %q", got)
	}
}
