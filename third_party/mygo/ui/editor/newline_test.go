package editor

import (
	"testing"
)

// newlineAbove starts a line above the caret's, indented as it is, and
// puts the caret at the new line's end; the buffer's first line keeps.
func TestNewlineAbove(t *testing.T) {
	ct := newEditorTest(t, "", "hello\n  world")
	ed := &ct.st.ed
	r := &ed.view.text
	ct.st.SetSelections(Selection{Anchor: r.LineStart(1) + 2, Head: r.LineStart(1) + 2})
	if !ed.newlineAround(true) {
		t.Fatal("newlineAbove did not take")
	}
	if got, want := ed.view.text.String(), "hello\n  \n  world"; got != want {
		t.Fatalf("text %q, want %q", got, want)
	}
	if head := ed.sels[0].head; head != r.LineStart(1)+2 {
		t.Fatalf("the caret is at %d, want %d", head, r.LineStart(1)+2)
	}
}

// newlineBelow starts a line below the caret's and puts the caret on
// it.
func TestNewlineBelow(t *testing.T) {
	ct := newEditorTest(t, "", "hello\nworld")
	ed := &ct.st.ed
	r := &ed.view.text
	ct.st.SetSelections(Selection{Anchor: r.LineStart(1), Head: r.LineStart(1)})
	if !ed.newlineAround(false) {
		t.Fatal("newlineBelow did not take")
	}
	if got, want := ed.view.text.String(), "hello\nworld\n"; got != want {
		t.Fatalf("text %q, want %q", got, want)
	}
	if head := ed.sels[0].head; head != r.LineEnd(1)+1 {
		t.Fatalf("the caret is at %d, want %d", head, r.LineEnd(1)+1)
	}
}

// A line ending in an opening bracket indents the line below it one
// more than the line itself.
func TestNewlineBelowIndents(t *testing.T) {
	ct := newEditorTest(t, "go", "func a() {\n\tif x {\n\t\tdeep()\n\t}\n}")
	ed := &ct.st.ed
	r := &ed.view.text
	// The caret on the line itself, which ends in an opening bracket.
	ct.st.SetSelections(Selection{Anchor: r.LineStart(1), Head: r.LineStart(1)})
	if !ed.newlineAround(false) {
		t.Fatal("newlineBelow did not take")
	}
	unit := "\t"
	if !ed.hardTabs() {
		unit = spaces(ed.tabSize())
	}
	if got, want := ed.view.text.Line(2), "\t"+unit; got != want {
		t.Fatalf("the new line is %q, want %q", got, want)
	}
}
