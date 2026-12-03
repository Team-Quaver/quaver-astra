package editor

import (
	"testing"
)

// foldAt folds the lines a fold at or above the caret holds, afterFold
// moving carets out of what it hides; unfoldAt unfolds it again.
func TestFoldAtUnfoldAt(t *testing.T) {
	ct := newEditorTest(t, "", "func a() {\n\tone()\n\ttwo()\n}\ntail")
	ed := &ct.st.ed
	r := &ed.view.text
	// A caret inside what the fold of the first line hides.
	ct.st.SetSelections(Selection{Anchor: r.LineStart(2), Head: r.LineStart(2)})
	if !ed.foldAt(r.LineStart(2)) {
		t.Fatal("the fold did not take")
	}
	if len(ed.folds) != 1 || ed.folds[0] != (fold{0, 2}) {
		t.Fatalf("folds %v", ed.folds)
	}
	// The caret left the hidden lines for the end of the folding line.
	if head := ed.sels[0].head; head != r.LineEnd(0) {
		t.Fatalf("the caret moved to %d, want %d", head, r.LineEnd(0))
	}
	// Unfolding the line it hides takes the fold away.
	if !ed.unfoldAt(r.LineStart(2), false) {
		t.Fatal("the unfold did not take")
	}
	if len(ed.folds) != 0 {
		t.Fatalf("folds %v", ed.folds)
	}
	// Unfolding again has nothing to take.
	if ed.unfoldAt(r.LineStart(2), false) {
		t.Fatal("unfolded a fold there was not")
	}
}

// unfoldAt takes the folds holding a line, and, recursively, those
// inside the widest of them.
func TestUnfoldAtRecursive(t *testing.T) {
	ct := newEditorTest(t, "", "func a() {\n\tif x {\n\t\tdeep()\n\t\tmore()\n\t}\n}\ntail")
	ed := &ct.st.ed
	r := &ed.view.text
	ed.foldAt(0)
	ed.foldAt(r.LineStart(1))
	if len(ed.folds) != 2 {
		t.Fatalf("folds %v", ed.folds)
	}
	// The line of more() holds the inner fold and sits in the outer
	// one, which only the recursive unfold takes.
	if !ed.unfoldAt(r.LineStart(3), true) {
		t.Fatal("the unfold did not take")
	}
	if len(ed.folds) != 0 {
		t.Fatalf("folds %v", ed.folds)
	}
}

// foldRecursive folds the fold at a line and those inside it.
func TestFoldRecursive(t *testing.T) {
	ct := newEditorTest(t, "", "func a() {\n\tif x {\n\t\tdeep()\n\t}\n}\ntail")
	ed := &ct.st.ed
	if !ed.foldRecursive(0) {
		t.Fatal("the fold did not take")
	}
	if len(ed.folds) != 2 || ed.folds[0] != (fold{0, 3}) || ed.folds[1] != (fold{1, 2}) {
		t.Fatalf("folds %v", ed.folds)
	}
	// An inner fold already folded does not fold again.
	ed.unfoldAt(0, false)
	if len(ed.folds) != 1 {
		t.Fatalf("folds %v", ed.folds)
	}
	if !ed.foldRecursive(0) {
		t.Fatal("the fold did not take")
	}
	if len(ed.folds) != 2 || !ed.isFolded(0) || !ed.isFolded(1) {
		t.Fatalf("folds %v", ed.folds)
	}
}

// foldRecursive reports a fold it could not start.
func TestFoldRecursiveNone(t *testing.T) {
	ct := newEditorTest(t, "", "one\ntwo\n")
	ed := &ct.st.ed
	if ed.foldRecursive(0) {
		t.Fatal("folded lines that fold not")
	}
}

// foldAt does not fold again below folds it walks past going up.
func TestFoldAtPastFolds(t *testing.T) {
	ct := newEditorTest(t, "", "func a() {\n\tif x {\n\t\tdeep()\n\t\tmore()\n\t}\n}\ntail")
	ed := &ct.st.ed
	r := &ed.view.text
	ed.foldAt(0)
	ed.foldAt(r.LineStart(1))
	before := len(ed.folds)
	// The line of } folds nothing: the folds above it are folded
	// already, and it starts none.
	if ed.foldAt(r.LineStart(4)) {
		t.Fatal("folded a line that folds not")
	}
	if len(ed.folds) != before {
		t.Fatalf("folds %v", ed.folds)
	}
}
