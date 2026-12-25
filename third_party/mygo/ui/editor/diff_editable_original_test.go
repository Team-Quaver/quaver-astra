package editor

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// EditableOriginal lets the user type in the old side of a split view,
// and the diff follows; a unified view keeps the old lines read-only.
func TestDiffEditableOriginal(t *testing.T) {
	d := &DiffState{
		Old:              NewBuffer("alpha\nbeta\n"),
		New:              NewBuffer("alpha\ngamma\n"),
		Layout:           DiffSplit,
		EditableOriginal: true,
	}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 400)
	tt.Frame()
	if d.eds[0].opts().readOnly || !d.eds[1].opts().readOnly {
		t.Fatalf("read-only: old %v, new %v; want false, true", d.eds[0].opts().readOnly, d.eds[1].opts().readOnly)
	}
	if hs := d.Hunks(); len(hs) != 1 {
		t.Fatalf("hunks %+v", hs)
	}
	// Type in the old side, after "beta": the user's keys reach the old
	// text, as in an editor, and the diff follows.
	lh := float32(d.eds[0].view.lineHeight)
	tt.ClickAt(390, 1.5*lh)
	tt.Frame()
	tt.Key(0, ui.KeyEnd)
	for range "beta" {
		tt.Key(0, ui.KeyBackspace)
	}
	tt.Type("gamma")
	tt.Frame()
	if got := d.Old.String(); got != "alpha\ngamma\n" {
		t.Fatalf("old text %q after typing in it", got)
	}
	if hs := d.Hunks(); len(hs) != 0 {
		t.Fatalf("hunks %+v once the texts are the same", hs)
	}
	// Like Editable, it shows the empty line after the final newline,
	// where typing adds a line.
	if n := d.shownLines(d.eds[0].view.text, true); n != 3 {
		t.Fatalf("old side shows %d lines, want 3", n)
	}
	// A unified view shows old lines as deleted ones only.
	d.Layout = DiffUnified
	tt.Frame()
	if !d.sideOptions(true).readOnly || d.editable() {
		t.Fatal("unified: the old side is editable")
	}
}
