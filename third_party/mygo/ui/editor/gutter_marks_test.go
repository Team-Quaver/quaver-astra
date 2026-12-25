package editor

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// Icons widen the gutter, and a mark's Tooltip shows as an element's
// does once the pointer rests on the mark: not before, not for a mark
// without one, and not over the text.
func TestGutterIconsWidenTheGutterAndShowTheirTooltips(t *testing.T) {
	ct := newEditorTest(t, "", "first\nsecond\nthird\n")
	ct.tt.Frame()
	ed := &ct.st.ed
	plain := ed.gutterW
	const tip = "Expression expected."
	ct.st.GutterMarks = []GutterMark{
		{Line: 1, Color: style.RGB(200, 40, 40), Icon: GutterError, Tooltip: tip},
		{Line: 2, Color: style.RGB(200, 160, 0), Icon: GutterWarning},
	}
	ct.tt.Frame()
	if ed.gutterW <= plain {
		t.Fatalf("gutter %v did not widen from %v for icons", ed.gutterW, plain)
	}
	shown := func() bool { return slices.Contains(ct.tt.Texts(), tip) }
	lh := ed.view.lineHeight
	ct.tt.Move(6, lh*1.5)
	ct.tt.Frame()
	if shown() {
		t.Fatal("the tooltip showed before the pointer rested")
	}
	ct.tt.Advance(time.Second)
	r, ok := ct.tt.Find(tip)
	if !ok {
		t.Fatalf("the tooltip did not show once the pointer rested: %q", ct.tt.Texts())
	}
	if r.Y+r.H > lh && r.Y < lh*2 {
		t.Errorf("the tooltip at %v covers the mark's row", r)
	}
	// A mark with no tooltip, and the text, show none.
	ct.tt.Move(6, lh*2.5)
	ct.tt.Advance(time.Second)
	if shown() {
		t.Fatal("a mark without a tooltip showed one")
	}
	ct.tt.Move(ed.gutterW+40, lh*1.5)
	ct.tt.Advance(time.Second)
	if shown() {
		t.Fatal("the tooltip showed over the text")
	}
	// The tooltip's anchor leaves presses to the editor: a click on the
	// mark's row of the gutter selects that line, as on a row without one.
	ct.tt.Move(6, lh*1.5)
	ct.tt.Advance(time.Second)
	ct.tt.ClickAt(6, lh*1.5)
	ct.tt.Frame()
	if sel := ct.st.Selection(); sel.Anchor != len("first\n") || sel.Head != len("first\nsecond\n") {
		t.Errorf("a click on the mark selected %+v, want line 1", sel)
	}
	if !ed.pointerIn {
		t.Error("the editor lost the hover to the tooltip's anchor")
	}
}
