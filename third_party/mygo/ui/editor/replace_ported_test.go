package editor

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Hidden ranges show nothing, and the text stays whole: the buffer, the
// selection and find see it.
func TestReplacementsHide(t *testing.T) {
	src := "a **b** c\nz"
	ct := newEditorTest(t, "", src)
	ct.st.SetReplacements([]Replacement{hide(2, 4), hide(5, 7)})
	ct.tt.Frame()
	ed := &ct.st.ed
	if got := ed.view.line(0).disp; got != "a b c" {
		t.Fatalf("displayed %q", got)
	}
	if a, b := ct.caretX(2), ct.caretX(4); a != b {
		t.Fatalf("the ends of a hidden range show at %v and %v", a, b)
	}
	if got, want := ct.caretX(8), 4*ed.view.charWidth; got < want-1 || got > want+1 {
		t.Fatalf("c shows at %v, want %v", got, want)
	}
	if got := ct.st.Buffer.String(); got != src {
		t.Fatalf("the buffer holds %q", got)
	}
	if n, _ := accessOf(ct.tt, ui.RoleTextField, ""); n.Value != src {
		t.Fatalf("assistive technology reads %q", n.Value)
	}
	ct.st.Select(0, len(src))
	if got := ct.st.SelectedText(); got != src {
		t.Fatalf("selected %q", got)
	}
	ct.st.Find("*")
	if count, _ := ct.st.FindMatches(); count != 4 {
		t.Fatalf("found %d marks in the text", count)
	}
}

// A replacement's element takes its range's place, as wide as it says or
// a row's height, named for assistive technology; presses on it go to
// the text, to the nearer end.
func TestReplacementsElements(t *testing.T) {
	ct := newEditorTest(t, "", "abXXXcd\nz")
	ct.st.SetReplacements([]Replacement{box(2, 5, 40, "Done")})
	ct.tt.Frame()
	ct.tt.Frame()
	ed := &ct.st.ed
	cw := ed.view.charWidth
	if got, want := ct.caretX(5), 2*cw+40; got < want-1 || got > want+1 {
		t.Fatalf("the text after it shows at %v, want %v", got, want)
	}
	r, ok := ct.tt.Find("Done")
	if !ok {
		t.Fatal("the element isn't made")
	}
	if got, want := r.X, ed.r.X+ed.textX+ct.caretX(2); got < want-1 || got > want+1 {
		t.Fatalf("the element is at %v, want %v", got, want)
	}
	if r.W != 40 || r.H != ed.view.lineHeight {
		t.Fatalf("the element is %v by %v", r.W, r.H)
	}
	if _, ok := accessOf(ct.tt, ui.RoleImage, "Done"); !ok {
		t.Fatal("assistive technology doesn't see the element's label")
	}
	// As high as a row, and square, without a width.
	ct.st.SetReplacements([]Replacement{box(2, 5, 0, "Done")})
	ct.tt.Frame()
	ct.tt.Frame()
	if r, _ := ct.tt.Find("Done"); r.W != ed.view.lineHeight {
		t.Fatalf("the square element is %v wide", r.W)
	}
	// A press on an element taking none goes to the text.
	r, _ = ct.tt.Find("Done")
	ct.tt.ClickAt(r.X+r.W-1, r.Y+r.H/2)
	ct.wantCursor(5)
	ct.tt.ClickAt(r.X+1, r.Y+r.H/2)
	ct.wantCursor(2)
}

// An interactive replacement takes its presses, with its range where the
// edits moved it, leaving the editor the keyboard; the wheel over it
// scrolls the text.
func TestReplacementsElementTakesClick(t *testing.T) {
	ct := newEditorTest(t, "", "abXXXcd")
	clicks := 0
	var got Replacement
	ct.st.SetReplacements([]Replacement{{Start: 2, End: 5, Width: 30, Interactive: true, Content: func(e ui.Element, r Replacement) {
		e.Children(func() {
			openButton("Toggle", 0, 0, func() {
				clicks++
				// Where the edits moved it.
				for _, rr := range ct.st.Replacements() {
					got = rr
				}
			})
		})
	}}})
	ct.tt.Frame()
	ct.tt.Frame()
	ct.st.Buffer.Edit(Edit{Start: 0, End: 0, Text: "__"})
	ct.tt.Frame()
	ct.tt.Frame()
	if err := ct.tt.Click("Toggle"); err != nil {
		t.Fatal(err)
	}
	ct.tt.Frame()
	if clicks != 1 {
		t.Fatalf("clicked %d times", clicks)
	}
	if got.Start != 4 || got.End != 7 {
		t.Fatalf("its range is %d to %d, where the edit didn't move it", got.Start, got.End)
	}
	if !ct.st.Focused() {
		t.Fatal("the click took the keyboard from the editor")
	}
	// The wheel over it still scrolls the text.
	ct.st.Buffer.Edit(Edit{Start: ct.st.Buffer.Len(), End: ct.st.Buffer.Len(), Text: strings.Repeat("\nmore", 200)})
	ct.tt.Frame()
	ct.tt.Frame()
	r, ok := ct.tt.Find("Toggle")
	if !ok {
		t.Fatal("the button isn't made")
	}
	ct.tt.Wheel(r.X+r.W/2, r.Y+r.H/2, 0, 60)
	ct.tt.Frame()
	if ct.st.ScrollY() == 0 {
		t.Fatal("the wheel over the element didn't scroll")
	}
}

// Assistive technology sees an interactive replacement as a group named
// by its Label, what is in it, and the find bar opened over the text.
func TestReplacementsAccessible(t *testing.T) {
	ct := newEditorTest(t, "", "abXXXcd")
	ct.st.SetReplacements([]Replacement{{Start: 2, End: 5, Width: 30, Label: "Task", Interactive: true,
		Content: func(e ui.Element, r Replacement) {
			e.Children(func() { openButton("Toggle", 0, 0, func() {}) })
		}}})
	ct.tt.Frame()
	ct.tt.Frame()
	if _, ok := accessOf(ct.tt, ui.RoleGroup, "Task"); !ok {
		t.Fatal("the element isn't seen")
	}
	if _, ok := accessOf(ct.tt, ui.RoleButton, "Toggle"); !ok {
		t.Fatal("the button in it isn't seen")
	}
	if field, ok := accessOf(ct.tt, ui.RoleTextField, ""); !ok || field.Value != "abXXXcd" {
		t.Fatalf("the text field reads %q (%v)", field.Value, ok)
	}
	ct.st.Find("X")
	ct.tt.Frame()
	ct.tt.Frame()
	if _, ok := accessOf(ct.tt, ui.RoleGroup, ct.st.ed.texts.Find()); !ok {
		t.Fatal("the find bar isn't seen")
	}
}

// The elements follow the scroll, placed again with the rows, and ask for
// no frames once placed.
func TestReplacementsFollowScroll(t *testing.T) {
	ct := newEditorTest(t, "", strings.Repeat("abXXXcd\n", 200))
	ct.st.SetReplacements([]Replacement{box(2, 5, 20, "First")})
	ct.tt.Frame()
	ct.tt.Frame()
	if ct.tt.FramePending() {
		t.Fatal("placed elements keep asking for frames")
	}
	before, ok := ct.tt.Find("First")
	if !ok {
		t.Fatal("the element isn't made")
	}
	ct.tt.Wheel(before.X+1, before.Y+1, 0, 10)
	ct.tt.Frame()
	after, ok := ct.tt.Find("First")
	if !ok || after.Y != before.Y-10 {
		t.Fatalf("scrolled by 10, the element went from %v to %v (%v)", before.Y, after.Y, ok)
	}
	// Scrolled out of view, it goes.
	ct.st.SetScrollY(2000)
	ct.tt.Frame()
	if _, ok := ct.tt.Find("First"); ok {
		t.Fatal("the element stayed out of view")
	}
}

// Hidden lines' blocks keep their geometry: filtering the sticky ones of
// a hidden line keeps their order, and showing the line again shows all
// of them, from what was stored.
func TestPaintLinesSkipsHiddenGeometry(t *testing.T) {
	ed := blockModel()
	h := &ed.view.heights
	h.setLines(ed.view.text.LineCount())
	h.setHidden([]lineSpan{{1, 4}})
	h.setBlocks([]block{
		{line: 1, kind: blockDeleted, height: 10, sticky: true},
		{line: 1, kind: blockSpacer, height: 100},
		{line: 1, kind: blockSeparator, height: 20, sticky: true},
		{line: 1, below: true, kind: blockAnnotation, height: 30, sticky: true},
		{line: 1, below: true, kind: blockHeader, height: 100},
		{line: 1, below: true, kind: blockApp, height: 40, sticky: true},
	})
	before := slices.Clone(h.blocks)
	total := h.total()
	above, below := h.blocksOf(1)
	if !slices.Equal(above, []block{before[0], before[2]}) || !slices.Equal(below, []block{before[3], before[5]}) {
		t.Fatalf("mixed hidden blocks: above %+v, below %+v", above, below)
	}
	g := h.geometry(1)
	top := float64(h.lh)
	rows := top + float64(before[0].height+before[2].height)
	bottom := rows + float64(before[3].height+before[5].height)
	if !g.hidden || g.top != top || g.rows != rows || g.below != rows || g.bottom != bottom || h.dirty || h.total() != total || !slices.Equal(h.blocks, before) {
		t.Fatalf("filtering corrupted the geometry: %+v", g)
	}
	// Changing the hidden lines shows all blocks again: filtering removed
	// none from what is stored.
	h.setHidden(nil)
	above, below = h.blocksOf(1)
	if !slices.Equal(above, before[:3]) || !slices.Equal(below, before[3:]) {
		t.Fatal("a change of the hidden lines lost the blocks filtered before")
	}
	g = h.geometry(1)
	if g.hidden || g.below-g.rows != float64(h.lh) || !slices.Equal(h.blocks, before) {
		t.Fatalf("the line shown took the hidden geometry: %+v", g)
	}
}
