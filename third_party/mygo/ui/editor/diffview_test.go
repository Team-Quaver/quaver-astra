package editor

import (
	"fmt"
	"image/color"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/diff"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// checkHunks checks that hunks turn old's lines into new's.
func checkHunks(t *testing.T, old, nw string, hunks []diff.Hunk) {
	t.Helper()
	a, b := strings.Split(old, "\n"), strings.Split(nw, "\n")
	var out []string
	i, j := 0, 0
	for _, h := range hunks {
		if h.A0 < i || h.B0 < j || h.A0-i != h.B0-j {
			t.Fatalf("hunk %+v out of order after %d, %d: %+v", h, i, j, hunks)
		}
		for ; i < h.A0; i, j = i+1, j+1 {
			if a[i] != b[j] {
				t.Fatalf("unchanged old line %d %q is %q in new: %+v", i, a[i], b[j], hunks)
			}
			out = append(out, a[i])
		}
		out = append(out, b[h.B0:h.B1]...)
		i, j = h.A1, h.B1
	}
	if len(a)-i != len(b)-j {
		t.Fatalf("tails differ: %d, %d: %+v", len(a)-i, len(b)-j, hunks)
	}
	out = append(out, a[i:]...)
	if got := strings.Join(out, "\n"); got != nw {
		t.Fatalf("hunks make %q, want %q", got, nw)
	}
}

// Edits of the new text compare again only around them, and the hunks
// stay those of the texts.
func TestCodeDiffIncremental(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 10))
	pieces := []string{"x", "\n", "", "line\n", "a\nb\n", "{", "}\n", "\n\n"}
	for round := range 300 {
		var sb strings.Builder
		for i := range 30 + r.IntN(30) {
			sb.WriteString([]string{"func a() {", "\treturn", "}", "", "x := 1", "y"}[i%6])
			sb.WriteByte('\n')
		}
		old := NewBuffer(sb.String())
		nw := NewBuffer(sb.String())
		var d diffModel
		d.set(old, nw, false, false)
		d.update()
		for range 20 {
			text := nw.String()
			at := r.IntN(len(text) + 1)
			end := min(len(text), at+r.IntN(8))
			nw.Edit(Edit{Start: at, End: end, Text: pieces[r.IntN(len(pieces))]})
			if r.IntN(3) == 0 {
				d.update()
				checkHunks(t, old.String(), nw.String(), d.hunks)
			}
		}
		d.update()
		checkHunks(t, old.String(), nw.String(), d.hunks)
		if round%10 == 0 {
			// A change of the old text compares the whole.
			old.Edit(Edit{Start: 0, End: 0, Text: "// new first line\n"})
			d.update()
			checkHunks(t, old.String(), nw.String(), d.hunks)
		}
	}
}

func TestCodeDiffRevertAccept(t *testing.T) {
	for _, c := range []struct{ old, new string }{
		{"a\nb\nc", "a\nx\nc"},
		{"a\nb\nc", "a\nc"},
		{"a\nc", "a\nb\nc"},
		{"a\nb", "a"},
		{"a", "a\nb"},
		{"b\na", "a"},
		{"", "a\nb"},
		{"a\nb", ""},
		{"a\nb\n", "a\nb\nc\n"},
	} {
		old, nw := NewBuffer(c.old), NewBuffer(c.new)
		var d diffModel
		d.set(old, nw, false, false)
		d.update()
		for i := 0; len(d.hunks) > 0 && i < 10; i++ {
			d.revert(0)
			d.update()
		}
		if nw.String() != c.old {
			t.Errorf("reverting %q to %q gave %q", c.new, c.old, nw.String())
		}
		old, nw = NewBuffer(c.old), NewBuffer(c.new)
		d = diffModel{}
		d.set(old, nw, false, false)
		d.update()
		for i := 0; len(d.hunks) > 0 && i < 10; i++ {
			d.accept(0)
			d.update()
		}
		if old.String() != c.new {
			t.Errorf("accepting %q over %q gave %q", c.new, c.old, old.String())
		}
	}
}

// TestCodeDiffRevertAcceptEmptyTarget checks that reverting or accepting
// a single hunk into an empty buffer settles in one edit with no trailing
// newline added.
func TestCodeDiffRevertAcceptEmptyTarget(t *testing.T) {
	for _, src := range []string{"a\nb", "a\nb\n", "a\n", "\n", "origo"} {
		old, nw := NewBuffer(src), NewBuffer("")
		var d diffModel
		d.set(old, nw, false, false)
		d.update()
		d.revert(0)
		d.update()
		if nw.String() != src || len(d.hunks) != 0 {
			t.Errorf("one revert of %q over empty gave %q with hunks %v", src, nw.String(), d.hunks)
		}

		old, nw = NewBuffer(""), NewBuffer(src)
		d = diffModel{}
		d.set(old, nw, false, false)
		d.update()
		d.accept(0)
		d.update()
		if old.String() != src || len(d.hunks) != 0 {
			t.Errorf("one accept of %q over empty gave %q with hunks %v", src, old.String(), d.hunks)
		}
	}
	// A buffer ending with a newline is not empty: keep its preceding lines.
	old, nw := NewBuffer("a\nb\n"), NewBuffer("a\n")
	var d diffModel
	d.set(old, nw, false, false)
	d.update()
	d.revert(0)
	d.update()
	if nw.String() != "a\nb\n" || len(d.hunks) != 0 {
		t.Errorf("one revert of %q over %q gave %q with hunks %v", "a\nb\n", "a\n", nw.String(), d.hunks)
	}
}

func TestDiffViewer(t *testing.T) {
	var oldText, newText strings.Builder
	for i := range 200 {
		line := "line " + strconv.Itoa(i)
		oldText.WriteString(line + "\n")
		if i == 100 {
			newText.WriteString("changed\n")
			continue
		}
		newText.WriteString(line + "\n")
	}
	for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
		d := &DiffState{Old: NewBuffer(oldText.String()), New: NewBuffer(newText.String()), Layout: layout, Editable: true}
		tt := newTester(func() {
			DiffView(d).Style(fillStyle)
		}, 900, 500)
		tt.Frame()
		if hs := d.Hunks(); len(hs) != 1 || hs[0] != (DiffHunk{100, 101, 100, 101}) {
			t.Fatalf("hunks %+v", hs)
		}
		if a, del := d.Stats(); a != 1 || del != 1 {
			t.Fatalf("stats %d, %d", a, del)
		}
		// Unchanged lines collapse but 3 around the change: 97 before, 97
		// after, with the empty line after the last newline.
		gaps := d.gapList
		if len(gaps) != 2 || gaps[0].hidden != 97 || gaps[1].hidden != 97 {
			t.Fatalf("gaps %+v", gaps)
		}
		ed := &d.eds[1]
		total := ed.view.heights.total()
		lh := float64(ed.view.lineHeight)
		want := float64(3+1+3)*lh + 2*diffSeparatorHeight
		if layout == DiffUnified {
			want += lh
		}
		if total != want {
			t.Fatalf("%v: height %v, want %v", layout, total, want)
		}
		// Expanding shows the lines.
		d.expand(gaps[0].a, 1, true)
		tt.Frame()
		if d.gapList[0].hidden != 0 {
			t.Fatalf("expanded gap %+v", d.gapList[0])
		}
		// Editing the new side follows: reverting the change by hand.
		ed.sync()
		r := &ed.view.text
		st := &State{}
		_ = st
		a, z := r.LineStart(100), r.LineEnd(100)
		d.New.Edit(Edit{Start: a, End: z, Text: "line 100"})
		tt.Frame()
		if hs := d.Hunks(); len(hs) != 0 {
			t.Fatalf("hunks after reverting by hand %+v", hs)
		}
		d.New.Undo()
		tt.Frame()
		d.Revert(0)
		tt.Frame()
		if d.New.String() != d.Old.String() {
			t.Fatal("Revert left the texts different")
		}
	}
}

// A split view's sides are as high as each other, line for line.
func TestDiffViewerAlign(t *testing.T) {
	old := "a\nb\nc\nd\ne\nf\n"
	nw := "a\nB\nB2\nB3\nc\nf\ng\n"
	for _, wrap := range []bool{false, true} {
		d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw), ExpandUnchanged: true, Wrap: wrap,
			Annotations:      []DiffAnnotation{{Side: DiffNew, Line: 2, Height: 40}, {Side: DiffOld, Line: 0, Height: 25}},
			RenderAnnotation: func(a DiffAnnotation) { ui.Text("note") }}
		tt := newTester(func() {
			DiffView(d).Style(fillStyle)
		}, 600, 400)
		tt.Frame()
		ha, hb := &d.eds[0].view.heights, &d.eds[1].view.heights
		if ha.total() != hb.total() {
			t.Fatalf("wrap %v: heights %v and %v", wrap, ha.total(), hb.total())
		}
		// Unchanged lines line up.
		for _, p := range [][2]int{{0, 0}, {2, 4}, {5, 5}} {
			if ga, gb := ha.geometry(p[0]).rows, hb.geometry(p[1]).rows; ga != gb {
				t.Fatalf("wrap %v: old line %d at %v, new line %d at %v", wrap, p[0], ga, p[1], gb)
			}
		}
		if !tt.HasText("note") {
			t.Fatal("no annotation")
		}
	}
}

// An annotation of a collapsed line goes with it, on both sides of a
// split view: the other side leaves it no room, and the lines after it
// stay in line.
func TestDiffViewerAnnotationCollapsed(t *testing.T) {
	var lines []string
	for i := range 40 {
		lines = append(lines, "line "+strconv.Itoa(i))
	}
	old := strings.Join(lines, "\n") + "\n"
	lines[30] = "changed"
	nw := strings.Join(lines, "\n") + "\n"
	for _, side := range []DiffSide{DiffOld, DiffNew} {
		// Lines 5 and 39 are collapsed, above the change and below it.
		for _, line := range []int{5, 39} {
			d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw),
				Annotations:      []DiffAnnotation{{Side: side, Line: line, Height: 40}},
				RenderAnnotation: func(a DiffAnnotation) { ui.Text("note") }}
			tt := newTester(func() {
				DiffView(d).Style(fillStyle)
			}, 600, 1000)
			tt.Frame()
			if tt.HasText("note") {
				t.Fatalf("side %d, line %d: the annotation of a collapsed line shows", side, line)
			}
			ha, hb := &d.eds[0].view.heights, &d.eds[1].view.heights
			if ha.total() != hb.total() {
				t.Errorf("side %d, line %d: heights %v and %v", side, line, ha.total(), hb.total())
			}
			if ga, gb := ha.geometry(30).rows, hb.geometry(30).rows; ga != gb {
				t.Errorf("side %d, line %d: the changed line at %v and %v", side, line, ga, gb)
			}
			// Expanded, it shows, with its room on the other side.
			d.ExpandAll()
			tt.Frame()
			if !tt.HasText("note") {
				t.Fatalf("side %d, line %d: no annotation once expanded", side, line)
			}
			if ha.total() != hb.total() {
				t.Errorf("side %d, line %d: expanded heights %v and %v", side, line, ha.total(), hb.total())
			}
		}
	}
}

func TestDiffViewerLineSelection(t *testing.T) {
	var got DiffLineRange
	d := &DiffState{Old: NewBuffer("a\nb\nc\n"), New: NewBuffer("a\nx\nc\n"), Layout: DiffUnified, ExpandUnchanged: true,
		LineSelection: true, OnLineSelection: func(r DiffLineRange) { got = r }}
	tt := newTester(func() {
		DiffView(d).Style(fillStyle)
	}, 600, 400)
	tt.Frame()
	ed := &d.eds[1]
	lh := ed.view.lineHeight
	// The number of new line 2, below the deleted line.
	y := float32(ed.view.heights.geometry(1).rows) + lh/2
	tt.ClickAt(ed.gutterW-8, y)
	if r, ok := d.SelectedLines(); !ok || r != (DiffLineRange{DiffNew, 1, 1}) || got != r {
		t.Fatalf("selected %+v %v, reported %+v", r, ok, got)
	}
	tt.ClickAtWith(ui.Shift, ed.gutterW-8, float32(ed.view.heights.geometry(2).rows)+lh/2)
	if r, _ := d.SelectedLines(); r != (DiffLineRange{DiffNew, 1, 2}) {
		t.Fatalf("extended %+v", r)
	}
	// Clicking the number of the one line selected clears the selection,
	// which is reported too, for an app mirroring it to drop the range.
	tt.ClickAt(ed.gutterW-8, y)
	if r, ok := d.SelectedLines(); !ok || r != (DiffLineRange{DiffNew, 1, 1}) {
		t.Fatalf("a click back on line 1 selected %+v %v", r, ok)
	}
	got = DiffLineRange{DiffNew, 9, 9}
	tt.ClickAt(ed.gutterW-8, y)
	if _, ok := d.SelectedLines(); ok {
		t.Fatal("a click on the one line selected did not clear it")
	}
	if got != (DiffLineRange{}) {
		t.Errorf("clearing reported %+v, want the zero range", got)
	}
}

// Dragging over the numbers of lines selects the lines it goes over,
// from the one pressed, back above it too, and reports each change.
func TestDiffViewerLineSelectionDrag(t *testing.T) {
	var got []DiffLineRange
	d := &DiffState{Old: NewBuffer("a\nb\nc\nd\ne\n"), New: NewBuffer("a\nB\nC\nD\ne\n"), Layout: DiffSplit, ExpandUnchanged: true,
		LineSelection: true, OnLineSelection: func(r DiffLineRange) { got = append(got, r) }}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 400)
	tt.Frame()
	ed := &d.eds[1]
	mid := func(line int) float32 {
		return float32(ed.view.heights.geometry(line).rows-ed.scrollY) + ed.view.lineHeight/2
	}
	x := ed.r.X + ed.gutterW - 8
	tt.Press(x, mid(2))
	tt.Move(x, mid(4))
	if r, ok := d.SelectedLines(); !ok || r != (DiffLineRange{DiffNew, 2, 4}) {
		t.Fatalf("dragged down to %+v %v, want new lines 2 to 4", r, ok)
	}
	if !d.DraggingLines() {
		t.Fatal("DraggingLines is false while the drag is held")
	}
	tt.Move(x, mid(0))
	tt.Release(x, mid(0))
	if r, _ := d.SelectedLines(); r != (DiffLineRange{DiffNew, 0, 2}) {
		t.Fatalf("dragged back up to %+v, want new lines 0 to 2", r)
	}
	if d.DraggingLines() {
		t.Fatal("the frame of the release still sees DraggingLines")
	}
	if want := []DiffLineRange{{DiffNew, 2, 2}, {DiffNew, 2, 4}, {DiffNew, 0, 2}}; !slices.Equal(got, want) {
		t.Fatalf("reported %+v, want %+v", got, want)
	}
	// The pointer moving after the release selects nothing more.
	tt.Move(x, mid(4))
	if r, _ := d.SelectedLines(); r != (DiffLineRange{DiffNew, 0, 2}) {
		t.Fatalf("a move after the release selected %+v", r)
	}
	// The old side's numbers drag the same way.
	old := &d.eds[0]
	tt.Press(old.r.X+old.gutterW-8, mid(1))
	tt.Move(old.r.X+old.gutterW-8, mid(3))
	tt.Release(old.r.X+old.gutterW-8, mid(3))
	if r, _ := d.SelectedLines(); r != (DiffLineRange{DiffOld, 1, 3}) {
		t.Fatalf("old side dragged to %+v, want old lines 1 to 3", r)
	}
}

// Shift-click moves an end, and a drag from there keeps the other end.
func TestDiffViewerLineSelectionShiftDrag(t *testing.T) {
	d := &DiffState{Old: NewBuffer("a\nb\nc\nd\ne\nf\n"), New: NewBuffer("A\nB\nC\nD\nE\nF\n"), Layout: DiffSplit, ExpandUnchanged: true, LineSelection: true}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 400)
	tt.Frame()
	ed := &d.eds[1]
	mid := func(line int) float32 {
		return float32(ed.view.heights.geometry(line).rows-ed.scrollY) + ed.view.lineHeight/2
	}
	x := ed.r.X + ed.gutterW - 8
	tt.ClickAt(x, mid(2))
	// The editor's own events, as the tester presses with no modifiers.
	shiftDrag := func(from, to int) {
		lx := ed.gutterW - 8
		ed.input(InputEvent{Kind: InputPointerDown, X: lx, Y: mid(from), Mods: ui.Shift, Clicks: 1})
		ed.input(InputEvent{Kind: InputPointerMove, X: lx, Y: mid(to)})
		ed.input(InputEvent{Kind: InputPointerUp, X: lx, Y: mid(to)})
	}
	shiftDrag(4, 5)
	if r, _ := d.SelectedLines(); r != (DiffLineRange{DiffNew, 2, 5}) {
		t.Fatalf("selected %+v, want new lines 2 to 5", r)
	}
	shiftDrag(0, 3)
	if r, _ := d.SelectedLines(); r != (DiffLineRange{DiffNew, 3, 5}) {
		t.Fatalf("selected %+v, want new lines 3 to 5", r)
	}
}

// A unified view's deleted lines show their selection as the lines of
// the text do: their background and gutter tinted.
func TestDiffViewerLineSelectionPaintsDeleted(t *testing.T) {
	d := &DiffState{Old: NewBuffer("a\nb\nc\nd\ne\n"), New: NewBuffer("a\nX\nY\ne\n"), Layout: DiffUnified, ExpandUnchanged: true, LineSelection: true}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 600, 400)
	tt.Frame()
	ed := &d.eds[1]
	lh := ed.view.lineHeight
	top := float32(ed.view.heights.geometry(1).top - ed.scrollY)
	// The colors of old line i's text, past its characters, and gutter.
	colors := func(i int) (text, gutter color.RGBA) {
		img := tt.Image()
		s := float32(img.Bounds().Dx()) / 600
		y := int((top + lh*(float32(i-1)+0.5)) * s)
		return img.RGBAAt(int(400*s), y), img.RGBAAt(int(4*s)+int(8*s), y)
	}
	t1, g1 := colors(1)
	t2, g2 := colors(2)
	if t1 != t2 || g1 != g2 {
		t.Fatalf("unselected deleted lines differ: %v %v, %v %v", t1, g1, t2, g2)
	}
	tt.ClickAt(ed.gutterW-8, top+lh/2) // old line 1, "b"
	if r, ok := d.SelectedLines(); !ok || r != (DiffLineRange{DiffOld, 1, 1}) {
		t.Fatalf("selected %+v %v, want old line 1", r, ok)
	}
	s1, sg1 := colors(1)
	if s1 == t1 || sg1 == g1 {
		t.Fatalf("selected deleted line painted %v %v, as unselected %v %v", s1, sg1, t1, g1)
	}
	if c, g := colors(2); c != t2 || g != g2 {
		t.Fatalf("the line below changed to %v %v", c, g)
	}
}

// In a unified view a drag from a deleted line selects the deleted lines
// it goes over, and the added lines below them leave the selection be.
func TestDiffViewerLineSelectionDragDeleted(t *testing.T) {
	d := &DiffState{Old: NewBuffer("a\nb\nc\nd\ne\n"), New: NewBuffer("a\nX\nY\ne\n"), Layout: DiffUnified, ExpandUnchanged: true, LineSelection: true}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 600, 400)
	tt.Frame()
	ed := &d.eds[1]
	above, _ := ed.view.heights.blocksOf(1)
	if len(above) == 0 || above[0].kind != blockDeleted {
		t.Fatalf("no deleted block: %+v", above)
	}
	lh := ed.view.lineHeight
	top := float32(ed.view.heights.geometry(1).top - ed.scrollY)
	x := ed.gutterW - 8
	tt.Press(x, top+lh/2)  // old line 1, "b"
	tt.Move(x, top+lh*2.5) // old line 3, "d"
	if r, ok := d.SelectedLines(); !ok || r != (DiffLineRange{DiffOld, 1, 3}) {
		t.Fatalf("dragged to %+v %v, want old lines 1 to 3", r, ok)
	}
	tt.Move(x, float32(ed.view.heights.geometry(2).rows-ed.scrollY)+lh/2) // new line 2, "Y"
	tt.Release(x, float32(ed.view.heights.geometry(2).rows-ed.scrollY)+lh/2)
	if r, _ := d.SelectedLines(); r != (DiffLineRange{DiffOld, 1, 3}) {
		t.Fatalf("an added line changed the selection to %+v", r)
	}
}

// A drag held below the view scrolls it and selects the lines that come
// into view, and only up and down.
func TestDiffViewerLineSelectionDragAutoscroll(t *testing.T) {
	var old, nw strings.Builder
	for i := range 200 {
		fmt.Fprintf(&old, "line %d %s\n", i, strings.Repeat("x", 200))
		if i == 100 {
			fmt.Fprintf(&nw, "changed %s\n", strings.Repeat("x", 200))
			continue
		}
		fmt.Fprintf(&nw, "line %d %s\n", i, strings.Repeat("x", 200))
	}
	d := &DiffState{Old: NewBuffer(old.String()), New: NewBuffer(nw.String()), Layout: DiffUnified, ExpandUnchanged: true, LineSelection: true}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 600, 300)
	tt.Frame()
	ed := &d.eds[1]
	ed.scrollX = 40
	y := float32(ed.view.heights.geometry(0).rows-ed.scrollY) + ed.view.lineHeight/2
	x := ed.gutterW - 8
	tt.Press(x, y)
	tt.Move(x, 340)
	// A second of frames, each running the autoscroll's step.
	for range 60 {
		tt.Advance(16 * time.Millisecond)
	}
	tt.Release(x, 340)
	if ed.scrollY <= 0 {
		t.Fatal("holding the drag below the view did not scroll")
	}
	if ed.scrollX != 40 {
		t.Fatalf("the drag scrolled sideways to %v", ed.scrollX)
	}
	if r, _ := d.SelectedLines(); r.Side != DiffNew || r.Start != 0 || r.End < 20 {
		t.Fatalf("selected %+v, want new lines from 0 past the first view", r)
	}
}

// The app runs commands and reads the caret in the side that has the
// keyboard, or had it last: the new side's until the old one has it.
func TestDiffViewerActiveSide(t *testing.T) {
	var oldText, newText strings.Builder
	for i := range 40 {
		line := "line " + strconv.Itoa(i)
		oldText.WriteString(line + "\n")
		switch i {
		case 5, 30:
			newText.WriteString("changed " + strconv.Itoa(i) + "\n")
		default:
			newText.WriteString(line + "\n")
		}
	}
	d := &DiffState{Old: NewBuffer(oldText.String()), New: NewBuffer(newText.String()), ExpandUnchanged: true}
	type caret struct {
		side   DiffSide
		line   int
		hunk   int
		inside bool
	}
	at := func() caret {
		h, in := d.CurrentHunk()
		return caret{d.ActiveSide(), d.CursorPos().Line, h, in}
	}
	// Before the viewer is built, the new side's caret is at the start.
	if c := at(); c != (caret{DiffNew, 0, -1, false}) || d.Cursor() != 0 {
		t.Fatalf("before building: %+v, offset %d", c, d.Cursor())
	}
	tt := newTester(func() {
		DiffView(d).Style(fillStyle)
	}, 900, 500)
	tt.Frame()
	d.GoToHunk(1)
	tt.Frame()
	if c := at(); c != (caret{DiffNew, 30, 1, true}) || d.Cursor() != d.New.Offset(Pos{Line: 30}) {
		t.Fatalf("after GoToHunk(1): %+v, offset %d", c, d.Cursor())
	}
	// Between changes, the current one is the one before the caret: the
	// view shows the second change in its middle, lines of the first
	// above it.
	lh := float32(d.eds[1].view.lineHeight)
	tt.ClickAt(200, 2.5*lh)
	tt.Frame()
	if c := at(); c.side != DiffOld || c.line <= 5 || c.line >= 30 || c.hunk != 0 || c.inside {
		t.Fatalf("clicked in the old side: %+v", c)
	}
	// The old side stays active as the window loses the keyboard.
	tt.SetFocused(false)
	tt.Frame()
	if side := d.ActiveSide(); side != DiffOld {
		t.Fatalf("unfocused: side %v", side)
	}
	// GoToHunk moves the caret CursorPos reads, so an app's Next Change
	// steps from it.
	h, _ := d.CurrentHunk()
	d.GoToHunk(h + 1)
	tt.Frame()
	if c := at(); c != (caret{DiffOld, 30, 1, true}) {
		t.Fatalf("after GoToHunk in the old side: %+v", c)
	}
	tt.SetFocused(true)
	tt.Frame()
	if !d.Run(Find) {
		t.Fatal("Run(Find) did nothing")
	}
	tt.Frame()
	// A split search lights matches on both sides, but only the new side's
	// bar is visible. The old side is its peer, not a second visible bar.
	if !d.eds[1].find.open || d.eds[0].find.master != &d.eds[1].find {
		t.Fatalf("split find does not have one new-side bar: old master %p, new find %p", d.eds[0].find.master, &d.eds[1].find)
	}
	// Back in the new side, between the changes, Find selects the match
	// after the caret.
	tt.ClickAt(650, 2.5*lh)
	tt.Frame()
	d.Find("changed")
	tt.Frame()
	if c := at(); c.side != DiffNew || c.line != 30 || !d.eds[1].find.open {
		t.Fatalf("Find in the new side: %+v, open %v", c, d.eds[1].find.open)
	}
	// A unified view has only the new side's editor.
	d.Layout = DiffUnified
	tt.Frame()
	if side := d.ActiveSide(); side != DiffNew {
		t.Fatalf("unified: side %v", side)
	}
}

// The caret is in a hunk on the lines it changes, and in a deletion on
// the line of the side without its lines where they were; after the last
// line of a hunk, it is after it.
func TestDiffViewerCurrentHunk(t *testing.T) {
	d := &DiffState{Old: NewBuffer("a\nb\nc\nd\ne\n"), New: NewBuffer("a\nB\nc\ne\n"), ExpandUnchanged: true}
	if n := len(d.Hunks()); n != 2 {
		t.Fatalf("%d hunks, want 2", n)
	}
	ed := d.editorOf(DiffNew)
	for _, c := range []struct {
		line, hunk int
		inside     bool
	}{{0, -1, false}, {1, 0, true}, {2, 0, false}, {3, 1, true}, {4, 1, false}} {
		off := d.New.Offset(Pos{Line: c.line})
		ed.setSels([]sel{ed.newSel(off, off)}, revealNone)
		if h, in := d.CurrentHunk(); h != c.hunk || in != c.inside {
			t.Errorf("new line %d: hunk %d inside %v, want %d %v", c.line, h, in, c.hunk, c.inside)
		}
	}
}

// The wheel over what the diff shows over its lines, as a comment under a
// line, scrolls the diff, as it does over the lines.
func TestDiffScrollsUnderAnnotation(t *testing.T) {
	var a []string
	for i := range 300 {
		a = append(a, "line "+strconv.Itoa(i))
	}
	b := append([]string(nil), a...)
	b[1] = "changed"
	d := &DiffState{Old: NewBuffer(strings.Join(a, "\n")), New: NewBuffer(strings.Join(b, "\n")), Layout: DiffUnified, ExpandUnchanged: true}
	d.Annotations = []DiffAnnotation{{Side: DiffNew, Line: 1, Height: 300, Key: "comment"}}
	d.RenderAnnotation = func(an DiffAnnotation) {
		ui.Column().Style(fillStyle).Children(func() { ui.Text("comment") })
	}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 600, 400)
	tt.Frame()
	r, ok := tt.Find("comment")
	if !ok {
		t.Fatal("no comment shown")
	}
	tt.Scroll(r.X+r.W/2, r.Y+r.H/2, 0, 40)
	tt.Frame()
	if y := d.eds[1].scrollY; y != 40 {
		t.Fatalf("scrolled to %v over the comment, want 40", y)
	}
}

// The wheel over a separator, a hunk's header or the bar expanding the
// unmodified lines, scrolls the diff, as it does over the lines, in both
// layouts.
func TestDiffScrollsOverSeparator(t *testing.T) {
	var patch strings.Builder
	patch.WriteString("--- a/x\n+++ b/x\n")
	for h := range 12 {
		n := strconv.Itoa(1 + h*100)
		patch.WriteString("@@ -" + n + ",6 +" + n + ",6 @@ hunk " + strconv.Itoa(h) + "\n")
		for i := range 6 {
			patch.WriteString("-old " + strconv.Itoa(i) + "\n+new " + strconv.Itoa(i) + "\n")
		}
	}
	files, err := ParsePatch(patch.String())
	if err != nil {
		t.Fatal(err)
	}
	var a []string
	for i := range 600 {
		a = append(a, "line "+strconv.Itoa(i))
	}
	b := append([]string(nil), a...)
	for i := 0; i < len(b); i += 50 {
		b[i] = "changed"
	}
	for _, tc := range []struct {
		name, find string
		diff       func() *DiffState
	}{
		{"header", "@@ -201,6 +201,6 @@ hunk 2", func() *DiffState {
			d := &DiffState{}
			d.SetPatch(files[0])
			return d
		}},
		{"separator", "unmodified lines", func() *DiffState {
			return &DiffState{Old: NewBuffer(strings.Join(a, "\n")), New: NewBuffer(strings.Join(b, "\n"))}
		}},
	} {
		for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
			d := tc.diff()
			d.Layout = layout
			tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 600)
			tt.Frame()
			tt.Frame()
			var r ui.Rect
			found := false
			for _, n := range tt.Texts() {
				if strings.Contains(n, tc.find) {
					r, found = tt.Find(n)
					break
				}
			}
			if !found {
				t.Fatalf("%s, layout %v: no %q in %q", tc.name, layout, tc.find, tt.Texts())
			}
			tt.Scroll(r.X+r.W/2, r.Y+r.H/2, 0, 40)
			tt.Frame()
			if y := d.eds[1].scrollY; y != 40 {
				t.Errorf("%s, layout %v: scrolled to %v over the %s, want 40", tc.name, layout, y, tc.name)
			}
		}
	}
}

// A diff's find matches the lines it shows: the lines a gap collapses
// hold no matches, and the matches come and go as the user expands and
// collapses the gaps, in both layouts.
func TestDiffFindMatchesTheShownLines(t *testing.T) {
	var a []string
	for i := range 600 {
		a = append(a, "line "+strconv.Itoa(i))
	}
	b := append([]string(nil), a...)
	b[0] = "changed"
	for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
		d := &DiffState{Old: NewBuffer(strings.Join(a, "\n")), New: NewBuffer(strings.Join(b, "\n"))}
		d.Layout = layout
		tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 600)
		tt.Frame()
		tt.Frame()
		d.Find("line 500")
		tt.Frame()
		if ed := &d.eds[1]; len(ed.find.matches) != 0 {
			t.Fatalf("%v: matches in the collapsed lines: %v", layout, ed.find.matches)
		}
		d.ExpandAll()
		tt.Frame()
		tt.Frame()
		ed := &d.eds[1]
		if len(ed.find.matches) == 0 || ed.find.matches[0].start != ed.view.text.LineStart(500) {
			t.Fatalf("%v: no match in the lines the expand shows: %v", layout, ed.find.matches)
		}
		d.CollapseAll()
		tt.Frame()
		tt.Frame()
		if ed := &d.eds[1]; len(ed.find.matches) != 0 {
			t.Fatalf("%v: matches stayed over the collapsed lines: %v", layout, ed.find.matches)
		}
		// The shown lines keep matching: the change, in view from the start.
		d.Find("changed")
		tt.Frame()
		if ed := &d.eds[1]; len(ed.find.matches) != 1 {
			t.Fatalf("%v: the shown change matched %v, want once", layout, ed.find.matches)
		}
		// A regular expression's anchors hold at the shown lines' own
		// ends: three line starts hold "line", one line ends in "3", and
		// the collapsed lines' worth of both hold nothing.
		d.eds[1].find.regex = true
		d.Find(`^line`)
		tt.Frame()
		ed = &d.eds[1]
		if len(ed.find.matches) != 3 || ed.find.matches[0].start != ed.view.text.LineStart(1) {
			t.Fatalf("%v: ^line matched %v, want the three shown line starts", layout, ed.find.matches)
		}
		d.Find(`3$`)
		tt.Frame()
		if ed := &d.eds[1]; len(ed.find.matches) != 1 {
			t.Fatalf("%v: 3$ matched %v, want the shown line's own end", layout, ed.find.matches)
		}
		d.Find(`a*`)
		tt.Frame()
		// a* holds the one a of "changed" and skips its empties.
		ed = &d.eds[1]
		if len(ed.find.matches) != 1 || ed.find.matches[0].start != ed.view.text.LineStart(0)+2 {
			t.Fatalf("%v: a* matched %v, want the shown change's a", layout, ed.find.matches)
		}
		d.Find(`\bline\b`)
		tt.Frame()
		// \b holds at the line ends: three whole words of line.
		if len(ed.find.matches) != 3 {
			t.Fatalf("%v: \\bline\\b matched %v, want the three shown lines", layout, ed.find.matches)
		}
	}
	// The old side finds by its own hidden lines: the same query over the
	// same gap of its text (split).
	d := &DiffState{Old: NewBuffer(strings.Join(a, "\n")), New: NewBuffer(strings.Join(b, "\n"))}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 600)
	tt.Frame()
	tt.Frame()
	d.oldActive = true
	d.Find("line 500")
	tt.Frame()
	if ed := d.editorOf(DiffOld); len(ed.find.matches) != 0 {
		t.Fatalf("the old side matched the collapsed lines: %v", ed.find.matches)
	}
	d.ExpandAll()
	tt.Frame()
	tt.Frame()
	if ed := d.editorOf(DiffOld); len(ed.find.matches) == 0 {
		t.Fatal("the old side found nothing in the lines the expand shows")
	}
}

func TestDiffFindQuery(t *testing.T) {
	d := &DiffState{
		Old:    NewBuffer("alpha Alpha oldhit\nbeta"),
		New:    NewBuffer("alpha Alpha newhit\nbeta"),
		Layout: DiffSplit,
	}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 400)
	tt.Frame()

	q := FindQuery{Text: "Alpha", CaseSensitive: true}
	d.SetFindQuery(q)
	if got := d.FindQuery(); got != q {
		t.Fatalf("new side FindQuery = %+v, want %+v", got, q)
	}
	if d.eds[0].find.open || d.eds[1].find.open {
		t.Fatal("SetFindQuery opened a find bar")
	}
	if !d.Run(FindNext) {
		t.Fatal("FindNext on new side found no match")
	}
	if got := d.eds[1].selectedText(); got != "Alpha" {
		t.Fatalf("new side FindNext selected %q, want \"Alpha\"", got)
	}

	// Switch to the old side: SetFindQuery seeded both sides.
	tt.ClickAt(200, 10)
	tt.Frame()
	if d.ActiveSide() != DiffOld {
		t.Fatalf("ActiveSide after clicking old side = %v, want DiffOld", d.ActiveSide())
	}
	if got := d.FindQuery(); got != q {
		t.Fatalf("old side FindQuery = %+v, want %+v", got, q)
	}
	// From the old side's caret, through the one search of both sides:
	// its match, then on past its last to the new side's.
	d.eds[0].setSels([]sel{d.eds[0].newSel(0, 0)}, revealNone)
	if !d.Run(FindNext) || d.eds[0].selectedText() != "Alpha" {
		t.Fatalf("old side FindNext selected %q, want \"Alpha\"", d.eds[0].selectedText())
	}
	d.eds[1].setSels([]sel{d.eds[1].newSel(0, 0)}, revealNone)
	if !d.Run(FindNext) || d.eds[1].primary().start() != 6 || d.eds[1].selectedText() != "Alpha" {
		t.Fatalf("old side's second FindNext selected %q on the new side, want its \"Alpha\"", d.eds[1].selectedText())
	}

	// UseSelectionForFind updates the active side's query and can be read back.
	d.eds[0].setSels([]sel{d.eds[0].newSel(12, 18)}, revealNone) // "oldhit"
	d.Run(UseSelectionForFind)
	if got := d.FindQuery(); got.Text != "oldhit" || !got.CaseSensitive {
		t.Fatalf("FindQuery after UseSelectionForFind = %+v, want Text=\"oldhit\" CaseSensitive=true", got)
	}

	// SetFindQuery with an open bar after a non-matching query does not move the selection.
	d.eds[0].setSels([]sel{d.eds[0].newSel(0, 0)}, revealNone)
	d.Find("missing")
	tt.Frame()
	d.SetFindQuery(FindQuery{Text: "beta"})
	tt.Frame()
	if got := d.Cursor(); got != 0 {
		t.Fatalf("SetFindQuery with open diff find bar moved cursor to %d, want 0", got)
	}
}

// Typing in a shown line of an editable diff, with gaps before and after
// it, searches the touched lines by their own: no panic, and the matches
// are those of a search of the whole text.
func TestDiffSearchLinesOfAnEdit(t *testing.T) {
	var a []string
	for i := range 600 {
		a = append(a, "line "+strconv.Itoa(i))
	}
	b := append([]string(nil), a...)
	b[300] = "changed"
	d := &DiffState{Old: NewBuffer(strings.Join(a, "\n")), New: NewBuffer(strings.Join(b, "\n")), Editable: true}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 600)
	tt.Frame()
	tt.Frame()
	d.Find("line 30")
	tt.Frame()
	// Type in a shown line: 301, a line of context the gaps leave shown
	// before and after.
	off := d.eds[1].view.text.LineStart(301)
	d.New.Edit(Edit{Start: off, End: off + 1, Text: "x"})
	tt.Frame()
	ed := &d.eds[1]
	f := &ed.find
	// Searching only the lines the edit touched (searchLines) holds the
	// same matches as the whole text has: the edited line is dirty, of
	// the version the view is at, and the gaps around it lie past the
	// line's window — the path where the hidden spans search a slice of
	// the text.
	f.version = ed.view.version
	f.hiddenVer = ed.o.decor.(*diffSide).hideV
	f.dirty = []lineSpan{{301, 302}}
	tt.Frame()
	got := slices.Clone(f.matches)
	// The matches are those of a search of the whole text. The edit also
	// widens the hunk around it, and the context's own matches with it.
	f.stale = true
	tt.Frame()
	if !slices.Equal(got, f.matches) {
		t.Fatalf("the touched lines matched %v, a full search %v", got, f.matches)
	}
}

// A filler's stripes are those in sight, however high it is, at -45°
// every 8 DIPs from its bottom-left corner, which they keep to as it
// scrolls.
func TestFillerStripes(t *testing.T) {
	v := ui.Rect{X: 100, Y: 0, W: 600, H: 800}
	// pieces returns the stripes in v of a filler whose bottom-left corner
	// is at (100, bottom), where x+y is each at its bottom.
	pieces := func(v ui.Rect, bottom float64) []float64 {
		var out []float64
		fillerStripes(v, [2]float64{100, bottom}, func(a, b [2]float32) {
			if a[1] != v.Y+v.H || b[1] != v.Y || math.Abs(float64(b[0]-a[0]-v.H)) > 1e-3 {
				t.Fatalf("stripe from %v to %v, want from the bottom of %v to its top at -45°", a, b, v)
			}
			if a[0] >= v.X+v.W || b[0] <= v.X {
				t.Fatalf("stripe from %v to %v misses %v", a, b, v)
			}
			out = append(out, float64(a[0])+float64(a[1]))
		})
		return out
	}
	// 12M DIPs high, 700k lines, scrolled to its middle.
	bottom := 6e6 + 0.3
	got := pieces(v, bottom)
	if want := int(v.W+v.H) / 8; len(got) < want-1 || len(got) > want+1 {
		t.Fatalf("%d stripes, want about %d", len(got), want)
	}
	for i, s := range got {
		if d := math.Mod(s-(100+bottom), 8); math.Abs(d) > 1e-3 && math.Abs(math.Abs(d)-8) > 1e-3 {
			t.Fatalf("stripe %d at %v, off the corner's phase by %v", i, s, d)
		}
		if i > 0 && math.Abs(s-got[i-1]-8) > 1e-3 {
			t.Fatalf("stripes at %v and %v, want 8 DIPs apart", got[i-1], s)
		}
	}
	// Scrolled by 13.25 DIPs, the stripes move with the filler.
	moved := pieces(v, bottom-13.25)
	for _, s := range moved {
		if d := math.Mod(s+13.25-(100+bottom), 8); math.Abs(d) > 1e-3 && math.Abs(math.Abs(d)-8) > 1e-3 {
			t.Fatalf("scrolled, a stripe at %v, off the filler's phase by %v", s, d)
		}
	}
	if got := pieces(ui.Rect{X: 100, Y: 50}, bottom); len(got) != 0 {
		t.Fatalf("%d stripes in an empty rectangle", len(got))
	}
}

// A split view hatches the filler of rows a side lacks with diagonal
// stripes, as many as show, however many lines it stands for: not a
// line across its top.
func TestDiffViewerFillerHatched(t *testing.T) {
	var nw strings.Builder
	nw.WriteString("a\n")
	const added = 200_000
	for range added {
		nw.WriteString("0x4d, 0x5a, 0x90, 0x00,\n")
	}
	nw.WriteString("z\n")
	d := &DiffState{Old: NewBuffer("a\nz\n"), New: NewBuffer(nw.String()), Layout: DiffSplit}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 900, 500)
	waitCompared(t, tt, d)
	tt.SetScale(2)
	tt.Frame()
	ed := &d.eds[0]
	lh := ed.view.lineHeight
	if h := ed.view.heights.total(); h < added*float64(lh) {
		t.Fatalf("the old side is %v DIPs high, want a filler of %d lines", h, added)
	}
	bg := ed.theme.Background
	// stripes returns where, in DIPs across the old side's text, the row
	// at y in the window is darker than the background: the middle of
	// each run of such pixels.
	stripes := func(y float32) []float32 {
		img := tt.Image()
		s := float32(img.Bounds().Dx()) / 900
		var out []float32
		from := -1
		x0, x1 := int((ed.r.X+ed.gutterW+2)*s), int((ed.r.X+ed.r.W-scrollbarWidth-2)*s)
		for x := x0; x <= x1; x++ {
			c := img.RGBAAt(x, int(y*s))
			dark := x < x1 && math.Abs(float64(c.R)-float64(bg.R))+math.Abs(float64(c.G)-float64(bg.G))+math.Abs(float64(c.B)-float64(bg.B)) > 3
			switch {
			case dark && from < 0:
				from = x
			case !dark && from >= 0:
				out = append(out, float32(from+x-1)/2/s)
				from = -1
			}
		}
		return out
	}
	// In the filler's top row of pixels, a stripe every 8 DIPs, not a
	// line across.
	top := ed.r.Y + lh + 0.25
	n := (ed.r.W - ed.gutterW - scrollbarWidth - 4) / 8
	if got := stripes(top); float32(len(got)) < n-2 || float32(len(got)) > n+2 {
		t.Fatalf("at the filler's top, the row is dark in %d runs %v, want a stripe every 8 DIPs (%v)", len(got), got, n)
	}
	// Halfway down, the stripes go up to the right, at -45°.
	tt.Scroll(ed.r.X+ed.r.W/2, ed.r.Y+ed.r.H/2, 0, float32(added/2)*lh+0.5)
	tt.Frame()
	if ed.scrollY < float64(added/4)*float64(lh) {
		t.Fatalf("scrolled to %v", ed.scrollY)
	}
	y := ed.r.Y + ed.r.H/2
	a, b := stripes(y), stripes(y+3)
	if float32(len(a)) < n-2 || float32(len(a)) > n+2 {
		t.Fatalf("halfway down the filler, the row is dark in %d runs %v, want a stripe every 8 DIPs (%v)", len(a), a, n)
	}
	for i := 1; i < len(a)-1; i++ {
		// 3 DIPs lower, a stripe is 3 DIPs to the left.
		found := false
		for _, x := range b {
			if math.Abs(float64(x-(a[i]-3))) < 1 {
				found = true
			}
		}
		if !found {
			t.Fatalf("a stripe at %v, and 3 DIPs lower at %v, want one at %v", a[i], b, a[i]-3)
		}
	}
}

// A diff as high as its lines, in a scroll container, shows a horizontal
// scroll bar at the bottom of the part of it the window shows, on both
// sides of a split diff, and dragging it scrolls the lines sideways.
func TestFitContentDiffHorizontalScrollbar(t *testing.T) {
	var a []string
	for i := range 200 {
		a = append(a, "line "+strconv.Itoa(i)+" "+strings.Repeat("x", 200))
	}
	b := append([]string(nil), a...)
	b[1] = "changed " + strings.Repeat("y", 200)
	for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
		d := &DiffState{Old: NewBuffer(strings.Join(a, "\n")), New: NewBuffer(strings.Join(b, "\n")), Layout: layout, FitContent: true, ExpandUnchanged: true}
		tt := newTester(func() {
			ui.ScrollView().Style(fillStyle).Children(func() { DiffView(d).Style(style.Width(style.Fill)) })
		}, 900, 400)
		tt.Frame()
		tt.Frame()
		eds := []*editor{&d.eds[1]}
		if layout == DiffSplit {
			eds = append(eds, &d.eds[0])
		}
		for _, ed := range eds {
			if ed.r.H <= 400 {
				t.Fatalf("%v: editor %v high, want its lines", layout, ed.r.H)
			}
			if _, h := ed.scrollbars(); !h {
				t.Fatalf("%v: no horizontal scroll bar over lines wider than the view", layout)
			}
			if want := 400 - ed.r.Y - scrollbarWidth; ed.hbarY != want {
				t.Fatalf("%v: horizontal bar at %v, want %v, at the window's bottom", layout, ed.hbarY, want)
			}
		}
		ed := eds[0]
		y := ed.r.Y + ed.hbarY + scrollbarWidth/2
		x := ed.r.X + ed.textX + 2
		tt.Move(x, y)
		tt.Press(x, y)
		tt.Move(x+200, y)
		tt.Release(x+200, y)
		tt.Frame()
		if ed.scrollX <= 0 {
			t.Fatalf("%v: dragging the bar scrolled to %v", layout, ed.scrollX)
		}
	}
}

// A diff's scroll position, the height it shows and where its lines are
// read as the last frame laid them out, however it scrolled: the wheel,
// the keys, the scroll bar's thumb, GoToHunk and SetScrollY; and the view
// built after a scroll reads it, as a minimap beside the diff does.
func TestDiffScrollPosition(t *testing.T) {
	var a []string
	for i := range 600 {
		a = append(a, "line "+strconv.Itoa(i))
	}
	b := append([]string(nil), a...)
	for i := 25; i < len(b); i += 50 {
		b[i] = "changed"
	}
	for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
		d := &DiffState{Old: NewBuffer(strings.Join(a, "\n")), New: NewBuffer(strings.Join(b, "\n")), Layout: layout, Editable: true}
		tt := newTester(func() {
			DiffView(d).Style(fillStyle)
		}, 800, 600)
		tt.Frame()
		tt.Frame()
		check := func(how string) {
			t.Helper()
			tt.Frame()
			y := d.ScrollY()
			if y != d.eds[1].scrollY || layout == DiffSplit && y != d.eds[0].scrollY {
				t.Fatalf("layout %v, %s: ScrollY %v, the sides %v and %v", layout, how, y, d.eds[0].scrollY, d.eds[1].scrollY)
			}
		}
		if h := d.ViewportHeight(); h != 600 {
			t.Fatalf("layout %v: ViewportHeight %v, want 600", layout, h)
		}
		total := d.LineTop(DiffNew, d.New.LineCount())
		if total != d.eds[1].view.heights.total() || total <= 600 {
			t.Fatalf("layout %v: the diff is %v high, its rows %v", layout, total, d.eds[1].view.heights.total())
		}
		// The collapsed lines take no room: far less than 600 lines.
		if lh := float64(d.eds[1].view.lineHeight); total >= 600*lh {
			t.Fatalf("layout %v: the diff is %v high, as all its lines", layout, total)
		}
		if old := d.LineTop(DiffOld, d.Old.LineCount()); old != total {
			t.Errorf("layout %v: the old side is %v high, the new %v", layout, old, total)
		}
		// The wheel.
		tt.Scroll(600, 300, 0, 40)
		check("the wheel")
		if d.ScrollY() != 40 {
			t.Fatalf("layout %v: ScrollY %v after the wheel, want 40", layout, d.ScrollY())
		}
		// The keys, in the new side's editor.
		tt.ClickAt(700, 300)
		before := d.ScrollY()
		for range 3 {
			tt.Key(0, ui.KeyPageDown)
		}
		check("the keys")
		if d.ScrollY() <= before {
			t.Fatalf("layout %v: Page Down left ScrollY at %v", layout, d.ScrollY())
		}
		// The thumb.
		ed := &d.eds[1]
		t0, n := ed.bar(false).Thumb()
		x, y := ed.r.X+ed.r.W-scrollbarWidth/2, ed.r.Y+t0+n/2
		before = d.ScrollY()
		// Up, as Page Down went to the end.
		tt.Press(x, y)
		tt.Move(x, y-100)
		tt.Release(x, y-100)
		check("the thumb")
		if d.ScrollY() >= before {
			t.Fatalf("layout %v: dragging the thumb left ScrollY at %v", layout, d.ScrollY())
		}
		// GoToHunk, which scrolls as the frame lays the view out.
		last := len(d.Hunks()) - 1
		d.GoToHunk(last)
		check("GoToHunk")
		top := d.LineTop(DiffNew, d.Hunks()[last].NewStart)
		if y := d.ScrollY(); top < y || top >= y+d.ViewportHeight() {
			t.Fatalf("layout %v: GoToHunk showed %v to %v, the hunk at %v", layout, y, y+d.ViewportHeight(), top)
		}
		// SetScrollY, as far as the diff scrolls.
		// Line 323, the first after the lines collapsed under line 275's
		// change.
		d.SetScrollY(d.LineTop(DiffNew, 323))
		check("SetScrollY")
		if d.ScrollY() != d.LineTop(DiffNew, 323) {
			t.Fatalf("layout %v: SetScrollY scrolled to %v, want %v", layout, d.ScrollY(), d.LineTop(DiffNew, 323))
		}
		if first := d.eds[1].shown[0]; first != 323 {
			t.Errorf("layout %v: SetScrollY to line 323 shows line %d first", layout, first)
		}
		d.SetScrollY(-5)
		check("SetScrollY above the top")
		if d.ScrollY() != 0 {
			t.Fatalf("layout %v: SetScrollY(-5) scrolled to %v", layout, d.ScrollY())
		}
		d.SetScrollY(math.MaxFloat64)
		check("SetScrollY past the end")
		if y := d.ScrollY(); y != d.eds[1].scrollMax() || y <= 0 {
			t.Fatalf("layout %v: SetScrollY past the end scrolled to %v, want %v", layout, y, d.eds[1].scrollMax())
		}
	}
}

// LineTop places the lines of both sides where they show: side by side,
// a changed line across from its new version; one over the other, the
// deleted line above the new one, and an unchanged line of the old text
// where it is in the new.
func TestDiffLineTop(t *testing.T) {
	a := []string{"a", "b", "c", "d", "e", "f"}
	b := []string{"a", "B", "c", "d", "e", "f", "g"}
	for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
		d := &DiffState{Old: NewBuffer(strings.Join(a, "\n") + "\n"), New: NewBuffer(strings.Join(b, "\n") + "\n"), Layout: layout, ExpandUnchanged: true}
		tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 600)
		tt.Frame()
		tt.Frame()
		lh := float64(d.eds[1].view.lineHeight)
		for line := range b {
			if got, want := d.LineTop(DiffNew, line), float64(line)*lh; layout == DiffSplit && got != want {
				t.Errorf("split: new line %d at %v, want %v", line, got, want)
			}
		}
		switch layout {
		case DiffSplit:
			if got, want := d.LineTop(DiffOld, 1), d.LineTop(DiffNew, 1); got != want {
				t.Errorf("split: old line 1 at %v, its new version at %v", got, want)
			}
		case DiffUnified:
			if got, want := d.LineTop(DiffOld, 1), 1*lh; got != want {
				t.Errorf("unified: deleted line 1 at %v, want %v", got, want)
			}
			if got, want := d.LineTop(DiffNew, 1), 2*lh; got != want {
				t.Errorf("unified: new line 1 at %v, want %v below the deleted one", got, want)
			}
			for _, line := range []int{0, 2, 5} {
				if got, want := d.LineTop(DiffOld, line), d.LineTop(DiffNew, line); got != want {
					t.Errorf("unified: unchanged old line %d at %v, the new at %v", line, got, want)
				}
			}
			if got, want := d.LineTop(DiffNew, len(b)), float64(len(b)+1)*lh; got != want {
				t.Errorf("unified: the diff is %v high, want %v", got, want)
			}
		}
		if got, want := d.LineTop(DiffOld, len(a)), d.LineTop(DiffNew, len(b)); got != want {
			t.Errorf("layout %v: the old side ends at %v, the new at %v", layout, got, want)
		}
	}
}

// A file added or deleted has an empty side, which shows no line: the diff
// is as high as the other side's lines, which LineTop of either side's
// count of lines tells, 0 for the empty one.
func TestDiffEmptySideShowsNoLine(t *testing.T) {
	for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
		for _, text := range []string{"a\nb\nc\n", "a\nb\nc"} {
			for _, deleted := range []bool{true, false} {
				d := &DiffState{Old: NewBuffer(text), New: NewBuffer(""), Layout: layout, FitContent: true}
				oldN, newN := 3, 0
				what := "deleted"
				if !deleted {
					d.Old, d.New = NewBuffer(""), NewBuffer(text)
					oldN, newN = 0, 3
					what = "added"
				}
				tt := newTester(func() { DiffView(d).Style(style.Width(style.Fill)) }, 800, 600)
				tt.Frame()
				tt.Frame()
				want := 3 * float64(d.eds[1].view.lineHeight)
				if got := d.ViewportHeight(); got != want {
					t.Errorf("layout %v, %q %s: the diff is %v high, want %v", layout, text, what, got, want)
				}
				if a, b := d.LineTop(DiffOld, oldN), d.LineTop(DiffNew, newN); a != want || b != want {
					t.Errorf("layout %v, %q %s: the old side ends at %v, the new at %v, want %v", layout, text, what, a, b, want)
				}
				// As a minimap takes the height, from the buffer's lines.
				if a, b := d.LineTop(DiffOld, d.Old.LineCount()), d.LineTop(DiffNew, d.New.LineCount()); a != want || b != want {
					t.Errorf("layout %v, %q %s: past the buffers' lines, the old side at %v, the new at %v, want %v", layout, text, what, a, b, want)
				}
			}
		}
	}
}

// Each line of a file deleted is at its own top, as what an app shows by a
// line is placed: in a unified view, among the deleted lines above the
// empty text's hidden line, whether the texts are compared or a patch
// shows them under its hunk's header.
func TestDiffDeletedFileLineTop(t *testing.T) {
	patch, err := ParsePatch("diff --git a/x.go b/x.go\ndeleted file mode 100644\n--- a/x.go\n+++ /dev/null\n@@ -1,3 +0,0 @@\n-a\n-b\n-c\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
		for _, fromPatch := range []bool{false, true} {
			d, top := &DiffState{Old: NewBuffer("a\nb\nc\n"), Layout: layout}, 0.0
			if fromPatch {
				d.SetPatch(patch[0])
				top = diffSeparatorHeight
			}
			tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 600)
			tt.Frame()
			tt.Frame()
			lh := float64(d.eds[1].view.lineHeight)
			for line := range 3 {
				if got, want := d.LineTop(DiffOld, line), top+float64(line)*lh; got != want {
					t.Errorf("layout %v, patch %v: deleted line %d at %v, want %v", layout, fromPatch, line, got, want)
				}
			}
		}
	}
}

// A patch's empty line with lines added around it stands across from the
// same line of the new text in a split view.
func TestDiffSplitAlignsAPatchsEmptyLine(t *testing.T) {
	p, err := ParsePatch("diff --git a/x b/x\n--- a/x\n+++ b/x\n@@ -1 +1,3 @@\n+before\n \n+after\n")
	if err != nil {
		t.Fatal(err)
	}
	d := &DiffState{}
	d.SetPatch(p[0])
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 600)
	tt.Frame()
	tt.Frame()
	if a, b := d.LineTop(DiffOld, 0), d.LineTop(DiffNew, 1); a != b || b <= diffSeparatorHeight {
		t.Errorf("the empty line at %v on the old side, at %v on the new", a, b)
	}
}

// A patch's texts that Revert or Accept edits are compared as any texts:
// an empty one has no line, on either side, though the patch's had one.
func TestDiffPatchEditedToEmpty(t *testing.T) {
	for _, c := range []struct {
		name, patch string
		edit        func(d *DiffState)
	}{
		{"reverted", "@@ -0,0 +1 @@\n+x\n", func(d *DiffState) { d.Revert(0) }},
		{"reverted to a blank line", "@@ -1 +1 @@\n-\n+x\n", func(d *DiffState) { d.Revert(0) }},
		{"accepted", "@@ -1 +1 @@\n-x\n+\n", func(d *DiffState) { d.Accept(0) }},
	} {
		p, err := ParsePatch("diff --git a/x b/x\n--- a/x\n+++ b/x\n" + c.patch)
		if err != nil {
			t.Fatal(err)
		}
		for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
			d := &DiffState{Layout: layout, FitContent: true}
			d.SetPatch(p[0])
			tt := newTester(func() { DiffView(d).Style(style.Width(style.Fill)) }, 800, 600)
			tt.Frame()
			c.edit(d)
			tt.Frame()
			tt.Frame()
			if a, b := d.LineTop(DiffOld, 1), d.LineTop(DiffNew, 1); d.Old.Len()+d.New.Len() != 0 || a != diffSeparatorHeight || b != diffSeparatorHeight {
				t.Errorf("%s, layout %v: to %q and %q, the old side ends at %v, the new at %v, want both at %v", c.name, layout, d.Old.String(), d.New.String(), a, b, diffSeparatorHeight)
			}
		}
	}
}

// KeepScrollbars shows the diff's thumb with the pointer away, and
// NoScrollbars takes it away, with its room, on both sides.
func TestDiffScrollbarsKeptAndHidden(t *testing.T) {
	var a []string
	for i := range 200 {
		a = append(a, "line "+strconv.Itoa(i))
	}
	b := append([]string(nil), a...)
	b[100] = "changed"
	for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
		d := &DiffState{Old: NewBuffer(strings.Join(a, "\n")), New: NewBuffer(strings.Join(b, "\n")), Layout: layout, ExpandUnchanged: true}
		tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 600)
		tt.Move(-10, -10)
		tt.Frame()
		column := func() []uint32 {
			img := tt.Image()
			s := img.Bounds().Dx() / 800
			var px []uint32
			for y := 0; y < 600*s; y++ {
				for x := (800 - scrollbarWidth) * s; x < 800*s; x++ {
					c := img.RGBAAt(x, y)
					px = append(px, uint32(c.R)<<24|uint32(c.G)<<16|uint32(c.B)<<8|uint32(c.A))
				}
			}
			return px
		}
		none := column()
		d.KeepScrollbars = true
		tt.Frame()
		if slices.Equal(column(), none) {
			t.Errorf("layout %v: a kept thumb doesn't show with the pointer away", layout)
		}
		d.KeepScrollbars, d.NoScrollbars = false, true
		tt.Move(400, 300)
		tt.Frame()
		for i := range d.eds {
			if i == 0 && layout == DiffUnified {
				continue
			}
			ed := &d.eds[i]
			if v, h := ed.scrollbars(); v || h || ed.trackWidth() != 0 {
				t.Errorf("layout %v, side %d: NoScrollbars left bars %v %v, room %v", layout, i, v, h, ed.trackWidth())
			}
		}
		if layout == DiffSplit && d.eds[0].view.wrapWidth != d.eds[1].view.wrapWidth {
			t.Errorf("NoScrollbars: the sides wrap at %v and %v", d.eds[0].view.wrapWidth, d.eds[1].view.wrapWidth)
		}
	}
}

// The diff's shared vertical scroll bar shows while the pointer is anywhere
// over the diff viewer: on the old side, the divider, a collapsed-region
// separator, or the find bar, and hides once the pointer leaves.
func TestDiffScrollbarsOnHover(t *testing.T) {
	column := func(tt *ui.Tester, w, h int) []uint32 {
		img := tt.Image()
		s := img.Bounds().Dx() / w
		var px []uint32
		for y := range h * s {
			for x := (w - scrollbarWidth) * s; x < w*s; x++ {
				c := img.RGBAAt(x, y)
				px = append(px, uint32(c.R)<<24|uint32(c.G)<<16|uint32(c.B)<<8|uint32(c.A))
			}
		}
		return px
	}

	var a []string
	for i := range 200 {
		a = append(a, "line "+strconv.Itoa(i))
	}
	b := append([]string(nil), a...)
	b[100] = "changed"
	away := ui.Point{X: -10, Y: -10}

	// Split layout: hovering or scrolling the old (left) side or the divider
	// keeps the right side's shared vertical scroll bar visible.
	t.Run("split", func(t *testing.T) {
		d := &DiffState{Old: NewBuffer(strings.Join(a, "\n")), New: NewBuffer(strings.Join(b, "\n")), Layout: DiffSplit, ExpandUnchanged: true}
		tt := ui.NewTester(func() { DiffView(d).Style(fillStyle) }, 800, 400)
		defer tt.Close()

		tt.MoveTo(away)
		none := column(tt, 800, 400)

		left := ui.Point{X: 150, Y: 200}
		tt.MoveTo(left)
		atLeft := column(tt, 800, 400)
		if slices.Equal(atLeft, none) {
			t.Error("vertical thumb did not show with pointer over the old side")
		}

		tt.Scroll(left, 0, 600)
		if d.ScrollY() <= 0 {
			t.Fatal("scrolling on the old side did not move ScrollY")
		}
		if slices.Equal(column(tt, 800, 400), atLeft) {
			t.Error("vertical thumb did not move when scrolling from the old side")
		}

		tt.MoveTo(ui.Point{X: 400, Y: 200})
		if slices.Equal(column(tt, 800, 400), none) {
			t.Error("vertical thumb did not show with pointer over the divider")
		}

		tt.MoveTo(away)
		if !slices.Equal(column(tt, 800, 400), none) {
			t.Error("vertical thumb stayed visible after the pointer left")
		}
	})

	// Both layouts: hovering a collapsed-region separator or the find bar
	// keeps the vertical scroll bar visible.
	b2 := append([]string(nil), a...)
	for i := 40; i < len(b2); i += 10 {
		b2[i] = "changed " + strconv.Itoa(i)
	}
	for _, tc := range []struct {
		name   string
		layout DiffLayout
	}{
		{"split-parts", DiffSplit},
		{"unified-parts", DiffUnified},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sepEl ui.Element
			d := &DiffState{Old: NewBuffer(strings.Join(a, "\n")), New: NewBuffer(strings.Join(b2, "\n")), Layout: tc.layout}
			d.RenderSeparator = func(sep ui.Element, s *DiffSeparator) {
				if !sepEl.Valid() {
					sepEl = sep
				}
				DefaultSeparator(sep, s)
			}
			tt := ui.NewTester(func() { DiffView(d).Style(fillStyle) }, 800, 300)
			defer tt.Close()

			tt.MoveTo(away)
			none := column(tt, 800, 300)

			if !sepEl.Valid() {
				t.Fatal("setup produced no separator")
			}
			tt.MoveTo(sepEl.Bounds().Center())
			if slices.Equal(column(tt, 800, 300), none) {
				t.Error("vertical thumb did not show with pointer over a separator")
			}

			d.Find("changed")
			tt.MoveTo(away)
			noneWithFind := column(tt, 800, 300)
			closeBtn, ok := tt.Find("Close")
			if !ok {
				t.Fatal("find bar Close button not found")
			}
			tt.MoveTo(closeBtn.Center())
			if slices.Equal(column(tt, 800, 300), noneWithFind) {
				t.Error("vertical thumb did not show with pointer over the find bar")
			}

			tt.MoveTo(away)
			if !slices.Equal(column(tt, 800, 300), noneWithFind) {
				t.Error("vertical thumb stayed visible after the pointer left")
			}
		})
	}
}

// Unchanged lines collapsed into a separator are at the separator's top,
// before the first change, between changes and after the last, on both
// sides of both layouts; past the last line is the height of the diff.
func TestDiffLineTopCollapsed(t *testing.T) {
	var a []string
	for i := range 100 {
		a = append(a, "line "+strconv.Itoa(i))
	}
	b := append([]string(nil), a...)
	b[20], b[60] = "changed", "changed"
	for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
		d := &DiffState{Old: NewBuffer(strings.Join(a, "\n")), New: NewBuffer(strings.Join(b, "\n")), Layout: layout}
		sepEls := map[int]ui.Element{} // by the old line the gap starts at
		d.RenderSeparator = func(sep ui.Element, s *DiffSeparator) {
			sepEls[s.a] = sep
			DefaultSeparator(sep, s)
		}
		tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 2000)
		tt.Frame()
		tt.Frame()
		seps := map[int]float64{}
		for a, el := range sepEls {
			if el.Valid() {
				seps[a] = float64(el.Bounds().Y)
			}
		}
		// The gaps: lines 0 to 16, 24 to 56 and 64 to 99 collapse.
		for _, gap := range []struct{ start, line int }{{0, 5}, {21, 40}, {61, 80}} {
			top, ok := seps[gap.start]
			if !ok {
				t.Fatalf("layout %v: no separator of the gap at %d: %v", layout, gap.start, seps)
			}
			for _, side := range []DiffSide{DiffOld, DiffNew} {
				if got := d.LineTop(side, gap.line); got != top {
					t.Errorf("layout %v, side %v: collapsed line %d at %v, its separator's top %v", layout, side, gap.line, got, top)
				}
			}
		}
		total := d.eds[1].view.heights.total()
		for _, side := range []DiffSide{DiffOld, DiffNew} {
			if got := d.LineTop(side, 100); got != total {
				t.Errorf("layout %v, side %v: past the last line at %v, want the height %v", layout, side, got, total)
			}
		}
	}
}

// A view built after the diff or the editor was resized reads the height
// it shows now, though the scroll and the content stay.
func TestViewportHeightAfterResize(t *testing.T) {
	d := &DiffState{Old: NewBuffer("a\nb\nc"), New: NewBuffer("a\nB\nc")}
	st := &State{Buffer: NewBuffer("a\nb\nc")}
	var diffH, editorH float64
	tt := newTester(func() {
		ui.Column().Style(fillStyle).Children(func() {
			DiffView(d).Style(style.Grow(1), style.Width(style.Fill))
			View(st).Style(style.Grow(1), style.Width(style.Fill))
		})
	}, 800, 600)
	tt.Frame()
	// Retained, the view reads them after a frame laid it out.
	diffH, editorH = d.ViewportHeight(), st.ViewportHeight()
	if diffH != 300 || editorH != 300 {
		t.Fatalf("the view read heights %v and %v, want 300", diffH, editorH)
	}
	// The frame of the resize builds before it lays out: the view is
	// built again, with no other frame asked for.
	tt.SetSize(800, 400)
	diffH, editorH = d.ViewportHeight(), st.ViewportHeight()
	if d.ViewportHeight() != 200 || diffH != 200 || editorH != 200 {
		t.Fatalf("after a resize the view read heights %v and %v, the diff's %v, want 200", diffH, editorH, d.ViewportHeight())
	}
}

// splitDiff returns a split diff of lines, long ones when long, whose
// line 20 changed.
func splitDiff(long bool) *DiffState {
	var a, b []string
	for i := range 40 {
		line := "line " + strconv.Itoa(i)
		if long {
			line += strings.Repeat(" word", 30)
		}
		a = append(a, line)
		if i == 20 {
			line = "changed " + line
		}
		b = append(b, line)
	}
	return &DiffState{Old: NewBuffer(strings.Join(a, "\n")), New: NewBuffer(strings.Join(b, "\n")), ExpandUnchanged: true}
}

// sideWidths returns the widths the sides of a split diff were drawn at,
// and the left of the new one.
func sideWidths(d *DiffState) (old, nw, newX float32) {
	return d.eds[0].r.W, d.eds[1].r.W, d.eds[1].r.X
}

// A split diff's sides share its width by SplitPercent, as two halves
// with none, the line between them taking a DIP.
func TestDiffSplitShare(t *testing.T) {
	d := splitDiff(false)
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 901, 400)
	tt.Frame()
	if a, b, x := sideWidths(d); a != 450 || b != 450 || x != 451 {
		t.Fatalf("with no share, the sides are %v and %v wide, the new one at %v, want halves", a, b, x)
	}
	if tt.FramePending() {
		t.Fatal("the halves ask for frames")
	}
	d.SplitPercent = 30
	tt.Frame()
	if a, b, x := sideWidths(d); a != 270 || b != 630 || x != 271 {
		t.Fatalf("at 30%%, the sides are %v and %v wide, the new one at %v", a, b, x)
	}
	// They keep the share as the view grows and shrinks.
	tt.SetSize(1201, 400)
	tt.Frame()
	if a, b, _ := sideWidths(d); a != 360 || b != 840 {
		t.Fatalf("at 30%% of a wider view, the sides are %v and %v wide", a, b)
	}
	if tt.FramePending() {
		t.Fatal("the share asks for frames")
	}
}

// The pointer drags the line between the sides, from a few DIPs either
// side of it, which focuses it; SplitPercent follows.
func TestDiffSplitDrag(t *testing.T) {
	d := splitDiff(false)
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 901, 400)
	tt.Frame()
	x, y := float32(450.5), float32(200)
	tt.Press(x, y)
	if !tt.Focused("Divider") {
		t.Fatal("a press on the line does not focus it")
	}
	if tt.Cursor() != style.CursorResizeEW {
		t.Fatalf("the cursor over the line is %v", tt.Cursor())
	}
	tt.Move(x+90, y)
	tt.Release(x+90, y)
	if a, b, nx := sideWidths(d); a != 540 || b != 360 || nx != 541 {
		t.Fatalf("dragged 90 DIPs right, the sides are %v and %v wide, the new one at %v", a, b, nx)
	}
	if d.SplitPercent != 60 {
		t.Fatalf("dragged to 540 of 900 DIPs, SplitPercent is %v", d.SplitPercent)
	}
	// From over the old side as from over the new, and with the
	// release's own move.
	tt.Press(538, y)
	tt.Move(448, y)
	tt.Release(358, y)
	if a, _, _ := sideWidths(d); a != 360 || d.SplitPercent != 40 {
		t.Fatalf("dragged 180 DIPs left, the old side is %v wide, at %v%%", a, d.SplitPercent)
	}
	// A press without a move keeps the share, as the editors' text.
	tt.Press(360.5, y)
	tt.Release(360.5, y)
	if d.SplitPercent != 40 || d.Old.String() != splitDiff(false).Old.String() {
		t.Fatalf("a press moved the line to %v%%", d.SplitPercent)
	}
}

// Tab goes from the old side to the line between the sides and on to the
// new side, and the arrows move the line.
func TestDiffSplitKeys(t *testing.T) {
	d := splitDiff(false)
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 901, 400)
	tt.Frame()
	tt.ClickAt(200, 10)
	if d.ActiveSide() != DiffOld {
		t.Fatal("a click on the old side does not give it the keyboard")
	}
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("Divider") {
		t.Fatal("Tab from the old side does not focus the line")
	}
	// By 10 DIPs, as ui.Split's; the share is a percentage, which the
	// sides' widths come back from as near as floats are.
	near := func(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-3 }
	tt.Key(0, ui.KeyRight)
	if a, b, _ := sideWidths(d); !near(a, 460) || !near(b, 440) {
		t.Fatalf("Right on the line: the sides are %v and %v wide", a, b)
	}
	tt.Key(0, ui.KeyLeft)
	tt.Key(0, ui.KeyLeft)
	if a, _, _ := sideWidths(d); !near(a, 440) || !near(d.SplitPercent, 440*100/float32(900)) {
		t.Fatalf("Left twice: the old side is %v wide, at %v%%", a, d.SplitPercent)
	}
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("New text") {
		t.Fatal("Tab from the line does not go to the new side")
	}
}

// Neither side is dragged narrower than its gutter and 12 columns, and a
// view too narrow for both shows halves, keeping the share for when it is
// wide enough again.
// SideMin keeps each side of a split view at least that wide: the line
// stops there as it is dragged and as the arrows move it, which its range
// says to assistive technology, and a share past it shows there and is
// kept.
func TestDiffSplitSideMin(t *testing.T) {
	d := splitDiff(false)
	d.SideMin = 270
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 901, 400)
	tt.Frame()
	ed := &d.eds[0]
	least := ed.textX + diffMinColumns*ed.view.charWidth + ed.trackWidth() + 4
	if least >= d.SideMin {
		t.Fatal("a side's own least room is not under SideMin")
	}
	if div, ok := tt.AccessByRole(ui.RoleSplitter, ""); !ok || div.Min != 270 || div.Max != 630 || div.Now != 450 {
		t.Fatalf("the line's range is %v to %v, at %v (%v), want 270 to 630, at 450", div.Min, div.Max, div.Now, ok)
	}
	tt.Press(450.5, 200)
	tt.Move(0, 200)
	tt.Release(0, 200)
	if a, b, _ := sideWidths(d); a != 270 || b != 630 {
		t.Fatalf("dragged to the left edge, the sides are %v and %v wide, want the old one 270", a, b)
	}
	tt.Key(0, ui.KeyLeft)
	if a, _, _ := sideWidths(d); a != 270 {
		t.Fatalf("Left at the stop: the old side is %v wide", a)
	}
	tt.Press(270.5, 200)
	tt.Move(900, 200)
	tt.Release(900, 200)
	if a, b, _ := sideWidths(d); a != 630 || b != 270 {
		t.Fatalf("dragged to the right edge, the sides are %v and %v wide, want the new one 270", a, b)
	}
	if div, _ := tt.AccessByRole(ui.RoleSplitter, ""); div.Now != 630 {
		t.Fatalf("at the right stop, the line reads %v", div.Now)
	}
	d.SplitPercent = 10
	d.root.Relayout()
	tt.Frame()
	if a, _, _ := sideWidths(d); a != 270 || d.SplitPercent != 10 {
		t.Fatalf("at 10%%, the old side is %v wide, the share %v", a, d.SplitPercent)
	}
	// Too narrow for both: halves, the share kept.
	tt.SetSize(501, 400)
	tt.Frame()
	if a, b, _ := sideWidths(d); a != 250 || b != 250 || d.SplitPercent != 10 {
		t.Fatalf("in 501 DIPs, the sides are %v and %v wide, the share %v", a, b, d.SplitPercent)
	}
	// One that is not a number keeps none.
	d.SideMin = float32(math.NaN())
	tt.SetSize(901, 400)
	tt.Frame()
	if div, _ := tt.AccessByRole(ui.RoleSplitter, ""); div.Min != float64(least) || div.Max != float64(900-least) {
		t.Fatalf("with a NaN SideMin, the line's range is %v to %v, want %v to %v", div.Min, div.Max, least, 900-least)
	}
}

func TestDiffSplitMinimum(t *testing.T) {
	d := splitDiff(false)
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 901, 400)
	tt.Frame()
	ed := &d.eds[0]
	least := ed.textX + diffMinColumns*ed.view.charWidth + ed.trackWidth() + 4
	if least < 100 {
		t.Fatalf("a side keeps only %v DIPs", least)
	}
	tt.Press(450.5, 200)
	tt.Move(0, 200)
	tt.Release(0, 200)
	if a, b, _ := sideWidths(d); a != least || b != 900-least {
		t.Fatalf("dragged to the left edge, the sides are %v and %v wide, want the old one %v", a, b, least)
	}
	tt.Press(least+0.5, 200)
	tt.Move(900, 200)
	tt.Release(900, 200)
	if a, b, _ := sideWidths(d); b != least || a != 900-least {
		t.Fatalf("dragged to the right edge, the sides are %v and %v wide, want the new one %v", a, b, least)
	}
	// The arrows stop there too.
	tt.Key(0, ui.KeyRight)
	if _, b, _ := sideWidths(d); b != least {
		t.Fatalf("Right at the edge: the new side is %v wide", b)
	}
	// A share the app sets past them shows at them.
	d.SplitPercent = 1
	tt.Frame()
	if a, _, _ := sideWidths(d); a != least {
		t.Fatalf("at 1%%, the old side is %v wide", a)
	}
	// Too narrow for both: halves, the share kept.
	tt.SetSize(201, 400)
	tt.Frame()
	if a, b, x := sideWidths(d); a != 100 || b != 100 || x != 101 {
		t.Fatalf("in 201 DIPs, the sides are %v and %v wide, the new one at %v", a, b, x)
	}
	tt.Press(100.5, 200)
	tt.Move(150, 200)
	tt.Release(150, 200)
	if d.SplitPercent != 1 {
		t.Fatalf("a drag where the sides do not fit set the share to %v", d.SplitPercent)
	}
	tt.SetSize(901, 400)
	tt.Frame()
	if a, _, _ := sideWidths(d); a != least {
		t.Fatalf("wide again, the old side is %v wide", a)
	}
}

// Sides of different widths keep scrolling together and their lines
// aligned, wrapped too, each wrapping at its own width.
func TestDiffSplitAligned(t *testing.T) {
	for _, c := range []struct{ wrap, collapse bool }{{false, false}, {true, false}, {true, true}} {
		wrap := c.wrap
		d := splitDiff(true)
		d.Wrap, d.SplitPercent, d.ExpandUnchanged = wrap, 30, !c.collapse
		d.Annotations = []DiffAnnotation{{Side: DiffNew, Line: 22, Height: 40}}
		d.RenderAnnotation = func(a DiffAnnotation) { ui.Text("note") }
		tt := newTester(func() { DiffView(d).Style(fillStyle) }, 901, 400)
		tt.Frame()
		tt.Press(270.5, 200)
		tt.Move(200, 200)
		tt.Release(200, 200)
		tt.Frame()
		if tt.FramePending() {
			t.Fatalf("%+v: the sides ask for frames", c)
		}
		ha, hb := &d.eds[0].view.heights, &d.eds[1].view.heights
		if ha.total() != hb.total() {
			t.Fatalf("%+v: heights %v and %v", c, ha.total(), hb.total())
		}
		lines := []int{0, 5, 19, 21, 22, 23, 39}
		if c.collapse {
			// The context around the change, and the separators' tops.
			lines = []int{17, 18, 19, 21, 22, 23, 24, 39}
		}
		for _, l := range lines {
			if ga, gb := rowsTop(ha, l), rowsTop(hb, l); ga != gb {
				t.Fatalf("%+v: old line %d at %v, new line at %v", c, l, ga, gb)
			}
		}
		if wrap && ha.wraps.rows(19) <= hb.wraps.rows(19) {
			t.Fatalf("the narrow old side wraps line 19 in %d rows, the new side in %d", ha.wraps.rows(19), hb.wraps.rows(19))
		}
		if c.collapse {
			continue
		}
		tt.Scroll(600, 200, 0, 120)
		tt.Frame()
		if d.eds[0].scrollY != 120 || d.eds[1].scrollY != 120 {
			t.Fatalf("%+v: scrolled the sides to %v and %v", c, d.eds[0].scrollY, d.eds[1].scrollY)
		}
		if !wrap {
			// Sideways the sides scroll together, as before, each as far
			// as its own lines run past it: the narrow old side further.
			old, nw := &d.eds[0], &d.eds[1]
			tt.Scroll(600, 200, 5000, 0)
			tt.Frame()
			if m := nw.maxScrollX(); m <= 0 || nw.scrollX != m || old.scrollX != m {
				t.Fatalf("over the new side, scrolled sideways to %v and %v, the new side's end %v", old.scrollX, nw.scrollX, m)
			}
			tt.Scroll(100, 200, 5000, 0)
			tt.Frame()
			if m := old.maxScrollX(); m <= nw.maxScrollX() || old.scrollX != m || nw.scrollX != nw.maxScrollX() {
				t.Fatalf("over the old side, scrolled sideways to %v of %v, the new side to %v of %v", old.scrollX, m, nw.scrollX, nw.maxScrollX())
			}
		}
	}
}

// ScrollX and MaxScrollX tell how far a side's lines are scrolled
// sideways and how far they scroll, as an app around the viewer reads
// whether a touchpad's sideways swipe is the viewer's to scroll. A
// unified view shows its lines in the new side's viewer.
func TestDiffStateScrollX(t *testing.T) {
	for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
		d := splitDiff(true)
		d.Layout = layout
		tt := newTester(func() { DiffView(d).Style(fillStyle) }, 901, 400)
		tt.Frame()
		nw := &d.eds[1]
		if got, m := d.ScrollX(DiffNew), d.MaxScrollX(DiffNew); got != 0 || m <= 0 || m != nw.maxScrollX() {
			t.Fatalf("layout %v at rest: the new side at %v of %v; want 0 of %v", layout, got, m, nw.maxScrollX())
		}
		x := float32(nw.r.X + nw.r.W/2)
		tt.Scroll(x, 200, 40, 0)
		tt.Frame()
		if got := d.ScrollX(DiffNew); got != 40 || got != nw.scrollX {
			t.Fatalf("layout %v: scrolled 40 sideways, ScrollX %v, the side at %v", layout, got, nw.scrollX)
		}
		tt.Scroll(x, 200, 1e5, 0)
		tt.Frame()
		if got, m := d.ScrollX(DiffNew), d.MaxScrollX(DiffNew); got != m || m <= 40 {
			t.Fatalf("layout %v: scrolled to the end, ScrollX %v of %v", layout, got, m)
		}
		if layout == DiffSplit {
			old := &d.eds[0]
			if got, m := d.ScrollX(DiffOld), d.MaxScrollX(DiffOld); got != old.scrollX || m != old.maxScrollX() || m <= 0 {
				t.Fatalf("the old side: ScrollX %v, MaxScrollX %v; the side at %v of %v", got, m, old.scrollX, old.maxScrollX())
			}
			d.Layout = DiffUnified
			d.Refresh()
			tt.Frame()
			tt.Frame()
			if d.ScrollX(DiffOld) != d.ScrollX(DiffNew) || d.MaxScrollX(DiffOld) != d.MaxScrollX(DiffNew) {
				t.Fatalf("made unified: the old side at %v of %v, the new at %v of %v; want the one viewer's", d.ScrollX(DiffOld),
					d.MaxScrollX(DiffOld), d.ScrollX(DiffNew), d.MaxScrollX(DiffNew))
			}
		}
	}
}

// A diff whose state is reset between frames, as an app does while it
// reads the next file's texts, can get a pointer move before the next
// frame lays its editors out. The move must not panic.
func TestDiffViewPointerMoveAfterReset(t *testing.T) {
	st := &DiffState{Old: NewBuffer("a\nb\n"), New: NewBuffer("a\nc\n")}
	tt := newTester(func() { DiffView(st).Style(fillStyle) }, 600, 300)
	tt.Frame()
	ed := &st.eds[1]
	x, y := ed.r.X+ed.r.W/2, ed.r.Y+ed.r.H/2
	tt.Move(x, y)
	*st = DiffState{}
	tt.Move(x+1, y+1)
}

// An empty side of a diff, as of a file added or deleted, has no lines,
// as git shows it: the line its editor keeps is not numbered, selected
// by its number or commented on.
func TestDiffViewEmptySide(t *testing.T) {
	added, _ := ParsePatch("diff --git a/x.go b/x.go\nnew file mode 100644\n--- /dev/null\n+++ b/x.go\n@@ -0,0 +1,2 @@\n+a\n+b\n")
	for _, c := range []struct {
		name  string
		st    *DiffState
		empty DiffSide
	}{
		{"added", &DiffState{New: NewBuffer("a\nb\n")}, DiffOld},
		{"deleted", &DiffState{Old: NewBuffer("a\nb\n")}, DiffNew},
		{"deleted unified", &DiffState{Old: NewBuffer("a\nb\n"), Layout: DiffUnified}, DiffNew},
		{"emptied", &DiffState{Old: NewBuffer("a\nb\n"), New: NewBuffer("")}, DiffNew},
		{"added patch", func() *DiffState { d := &DiffState{}; d.SetPatch(added[0]); return d }(), DiffOld},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := c.st
			var selected, commented []DiffLineRange
			d.LineSelection = true
			d.OnLineSelection = func(r DiffLineRange) { selected = append(selected, r) }
			d.OnGutterButton = func(r DiffLineRange) { commented = append(commented, r) }
			d.RenderGutterButton = func(btn ui.Element, line DiffLineRange) { btn.Label("Comment") }
			tt := newTester(func() { DiffView(d).Style(fillStyle) }, 600, 300)
			tt.Frame()
			// inked reports whether the gutter of line 0 of a side shows
			// anything but its background.
			inked := func(side DiffSide) bool {
				ed := &d.eds[side]
				lh := ed.view.lineHeight
				y := ed.r.Y + float32(ed.view.heights.geometry(0).rows-ed.scrollY)
				img := tt.Image()
				s := float32(img.Bounds().Dx()) / 600
				first := img.RGBAAt(int((ed.r.X+1)*s), int((y+1)*s))
				for py := int((y + 1) * s); py < int((y+lh-1)*s); py++ {
					for px := int((ed.r.X + 1) * s); px < int((ed.r.X+ed.gutterW-1)*s); px++ {
						if img.RGBAAt(px, py) != first {
							return true
						}
					}
				}
				return false
			}
			if inked(c.empty) {
				t.Fatal("the empty side's line is numbered")
			}
			if d.Layout == DiffSplit && !inked(1-c.empty) {
				t.Fatal("the other side's first line is not numbered")
			}
			// Its gutter selects nothing and offers no button.
			ed := &d.eds[c.empty]
			y := ed.r.Y + float32(ed.view.heights.geometry(0).rows-ed.scrollY) + ed.view.lineHeight/2
			tt.Move(ed.r.X+ed.gutterW/2, y)
			tt.Frame()
			if tt.HasText("Comment") {
				t.Fatal("the empty side's line has a gutter button")
			}
			tt.ClickAt(ed.r.X+ed.gutterW-8, y)
			if _, ok := d.SelectedLines(); ok || len(selected) > 0 || len(commented) > 0 {
				t.Fatalf("selected %+v, commented %+v on the empty side", selected, commented)
			}
		})
	}
}

// A unified view lays out the deleted lines it shows of a long run, as of
// a file deleted, not those above them, and gives their highlighter the
// frames it asks for.
func TestDiffViewDeletedRunInView(t *testing.T) {
	var lines []string
	for i := range 5000 {
		lines = append(lines, "fn line"+strconv.Itoa(i))
	}
	var hl *parserHighlighter
	lang := &Language{Name: "Parsed", Tokenizer: HighlighterFunc(func(text Snapshot, invalidate func()) Highlighter {
		hl = &parserHighlighter{text: text, invalidate: invalidate, pending: 10}
		return hl
	})}
	d := &DiffState{Old: NewBuffer(strings.Join(lines, "\n")), New: NewBuffer(""), Layout: DiffUnified}
	d.Old.SetLanguage(lang)
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 600, 300)
	tt.Frame()
	d.SetScrollY(math.MaxFloat64)
	// The frames the highlighter asks for, as it works.
	for i := 0; tt.FramePending() && i < 100; i++ {
		tt.Frame()
	}
	if n := len(d.oldView.lines.m); n > 100 {
		t.Fatalf("%d deleted lines laid out to show the last few", n)
	}
	if hl == nil || hl.pending > 0 {
		t.Fatal("the deleted lines' highlighter got no frames to finish in")
	}
	if l := d.oldView.line(len(lines) - 1); !l.exact || len(l.toks) == 0 || l.toks[0].Kind != TokenKeyword {
		t.Fatalf("the last deleted line's tokens: %+v, final %v", l.toks, l.exact)
	}
}

// A unified view forgets the deleted lines it laid out, and the rows it
// shaped, once frames stop showing them, as an editor does its own: a
// diff scrolled through keeps no more of them than of a screen or two.
func TestDiffViewForgetsDeletedLines(t *testing.T) {
	var old, nw []string
	for i := range 6000 {
		line := "line " + strconv.Itoa(i)
		old = append(old, line)
		if i%3 != 0 {
			nw = append(nw, line)
		}
	}
	d := &DiffState{Old: NewBuffer(strings.Join(old, "\n")), New: NewBuffer(strings.Join(nw, "\n")), Layout: DiffUnified, ExpandUnchanged: true}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 600, 300)
	tt.Frame()
	for y := 0.0; y < d.eds[1].view.heights.total(); y += 250 {
		d.SetScrollY(y)
		tt.Frame()
	}
	ov := &d.oldView
	if n := len(ov.lines.m); n > 600 {
		t.Errorf("%d of 2,000 deleted lines still laid out", n)
	}
	if n := len(ov.shaped.cur) + len(ov.shaped.prev); n > 600 {
		t.Errorf("%d shaped rows of 2,000 deleted lines still kept", n)
	}
}

// largeDiffTexts returns texts of n lines each, past what is compared on
// the main thread, every 50th line changed.
func largeDiffTexts(n int) (string, string) {
	var a, b strings.Builder
	for i := range n {
		line := "\tvalue := compute(" + strconv.Itoa(i) + ")\n"
		a.WriteString(line)
		if i%50 == 7 {
			line = "\tvalue := computeAgain(" + strconv.Itoa(i) + ")\n"
		}
		b.WriteString(line)
	}
	return a.String(), b.String()
}

// holdDiffs keeps the comparisons started off the main thread, for the
// test to run when it chooses.
func holdDiffs(t *testing.T) *[]func() {
	var jobs []func()
	prev := startDiff
	startDiff = func(job func()) { jobs = append(jobs, job) }
	t.Cleanup(func() { startDiff = prev })
	return &jobs
}

// waitCompared waits for a comparison of d off the main thread to be
// done and the window to draw it.
func waitCompared(t *testing.T, tt *tester, d *DiffState) {
	t.Helper()
	for d.Comparing() {
		wait.Until(t, "the window to draw again after the comparison", tt.FramePending)
		tt.Frame()
	}
}

// syncHunks returns the hunks of old and nw compared on the spot, as
// with no window.
func syncHunks(old, nw string, editable bool) []DiffHunk {
	return (&DiffState{Old: NewBuffer(old), New: NewBuffer(nw), Editable: editable}).Hunks()
}

// A large diff is compared off the main thread: its first frame shows the
// texts without changes, and the window draws again with them once the
// comparison is done (#1812).
func TestDiffLargeComparesOffMainThread(t *testing.T) {
	jobs := holdDiffs(t)
	old, nw := largeDiffTexts(diffSyncLines)
	d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw)}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 600)
	if len(*jobs) != 1 {
		t.Fatalf("%d comparisons started off the main thread, want 1", len(*jobs))
	}
	if !d.Comparing() || len(d.Hunks()) != 0 {
		t.Fatalf("comparing %v with %d hunks before the comparison ran, want true with none", d.Comparing(), len(d.Hunks()))
	}
	// Hidden: only the empty line after each final newline.
	for i, s := range d.sides {
		if h := s.hidden(); len(h) != 1 || h[0].from != diffSyncLines {
			t.Fatalf("side %d hides %v while compared, want the texts whole", i, h)
		}
	}
	go (*jobs)[0]()
	wait.Until(t, "the window to draw again after the comparison", tt.FramePending)
	tt.Frame()
	if d.Comparing() {
		t.Fatal("still comparing after the comparison was done")
	}
	if got, want := d.Hunks(), syncHunks(old, nw, false); !slices.Equal(got, want) || len(got) != diffSyncLines/50 {
		t.Fatalf("hunks %v, want %v", got, want)
	}
	if len(d.sides[1].hidden()) < 2 {
		t.Fatalf("hidden %v after the comparison, want unchanged lines collapsed", d.sides[1].hidden())
	}
	// Small texts are compared at once.
	d.Old, d.New = NewBuffer("a\nb\n"), NewBuffer("a\nc\n")
	tt.Frame()
	if len(*jobs) != 1 || d.Comparing() || len(d.Hunks()) != 1 {
		t.Fatalf("small texts: %d comparisons started, comparing %v, hunks %v", len(*jobs), d.Comparing(), d.Hunks())
	}
}

// Large texts no window shows are compared at once, as for an app's
// Hunks with no view.
func TestDiffLargeWithoutWindow(t *testing.T) {
	jobs := holdDiffs(t)
	old, nw := largeDiffTexts(diffSyncLines)
	d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw)}
	if n := len(d.Hunks()); n != diffSyncLines/50 || d.Comparing() || len(*jobs) != 0 {
		t.Fatalf("%d hunks, comparing %v, %d comparisons started", n, d.Comparing(), len(*jobs))
	}
}

// Edits while a large diff is compared: of the new text, the result is
// taken and the edits compared again around them; of the old text, the
// result is dropped for a comparison of the old text as it is; of other
// buffers, it is dropped.
func TestDiffLargeEditedWhileComparing(t *testing.T) {
	jobs := holdDiffs(t)
	old, nw := largeDiffTexts(diffSyncLines)
	d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw), Editable: true}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 600)
	d.New.Edit(Edit{Start: 0, End: 0, Text: "added\n"})
	tt.Frame()
	d.New.Edit(Edit{Start: d.New.Len(), End: d.New.Len(), Text: "last\n"})
	tt.Frame()
	if len(*jobs) != 1 || !d.Comparing() {
		t.Fatalf("%d comparisons started, comparing %v, want 1, true", len(*jobs), d.Comparing())
	}
	(*jobs)[0]()
	tt.Frame()
	if got, want := d.Hunks(), syncHunks(old, d.New.String(), true); d.Comparing() || !slices.Equal(got, want) {
		t.Fatalf("after editing the new text: comparing %v, hunks %v, want %v", d.Comparing(), got, want)
	}

	// The old text edited: the comparison started before is stale.
	d.Old.Edit(Edit{Start: 0, End: 0, Text: "x\n"}) // compared anew
	tt.Frame()
	d.Old.Edit(Edit{Start: 0, End: 0, Text: "y\n"}) // and anew
	tt.Frame()
	if len(*jobs) != 3 {
		t.Fatalf("%d comparisons started, want 3", len(*jobs))
	}
	// Meanwhile the last hunks show, moved past the lines added (#3438).
	kept := d.Hunks()
	if len(kept) < diffSyncLines/50 {
		t.Fatalf("hunks while compared again %v, want the last ones moved", kept)
	}
	(*jobs)[1]()
	tt.Frame()
	if got := d.Hunks(); !d.Comparing() || !slices.Equal(got, kept) {
		t.Fatalf("a stale comparison was taken: comparing %v, hunks %v", d.Comparing(), got)
	}
	(*jobs)[2]()
	tt.Frame()
	if got, want := d.Hunks(), syncHunks(d.Old.String(), d.New.String(), true); d.Comparing() || !slices.Equal(got, want) {
		t.Fatalf("after editing the old text: comparing %v, hunks %v, want %v", d.Comparing(), got, want)
	}

	// Other buffers: the comparison of the ones before is dropped.
	d.Old.Edit(Edit{Start: 0, End: 0, Text: "z\n"})
	tt.Frame()
	d.Old, d.New = NewBuffer("a\n"), NewBuffer("b\n")
	tt.Frame()
	(*jobs)[3]()
	tt.Frame()
	if got := d.Hunks(); len(got) != 1 || got[0] != (DiffHunk{0, 1, 0, 1}) {
		t.Fatalf("hunks %v of other buffers, want one", got)
	}
}

// Typing in a large editable diff while it is compared on a goroutine, a
// test for the race detector: the result is of the texts as they are.
func TestDiffLargeTypingWhileComparing(t *testing.T) {
	old, nw := largeDiffTexts(diffSyncLines)
	d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw), Editable: true}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 600)
	for i := 0; i < 20 && d.Comparing(); i++ {
		d.New.Edit(Edit{Start: 0, End: 0, Text: strconv.Itoa(i) + "\n"})
		tt.Frame()
	}
	waitCompared(t, tt, d)
	if got, want := d.Hunks(), syncHunks(old, d.New.String(), true); !slices.Equal(got, want) {
		t.Fatalf("hunks %v, want %v", got, want)
	}
}

// A binding reading Comparing, Hunks and Stats hears that a comparison off
// the main thread ended, in both layouts, also after Refresh while it ran
// and whether the binding sits before or after DiffView (#4614).
func TestDiffComparingBindingEndsAfterRefresh(t *testing.T) {
	old, nw := largeDiffTexts(diffSyncLines)
	wantHunks := diffSyncLines / 50
	for _, layout := range []struct {
		name   string
		layout DiffLayout
	}{{"split", DiffSplit}, {"unified", DiffUnified}} {
		for _, refresh := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/refresh=%v", layout.name, refresh), func(t *testing.T) {
				jobs := holdDiffs(t)
				d := &DiffState{Layout: layout.layout, Old: NewBuffer(old), New: NewBuffer(nw)}
				said := ""
				tt := ui.NewTester(func() {
					ui.Column().Style(fillStyle).Children(func() {
						DiffView(d).Style(style.Width(style.Fill), style.Grow(1))
						ui.Text(func() string {
							a, del := d.Stats()
							said = fmt.Sprintf("comparing=%v hunks=%d +%d -%d", d.Comparing(), len(d.Hunks()), a, del)
							return said
						})
					})
				}, 700, 400)
				tt.Frame()
				if refresh {
					d.Refresh()
					tt.Frame()
				}
				if len(*jobs) != 1 {
					t.Fatalf("started %d comparisons, want 1", len(*jobs))
				}
				if want := "comparing=true hunks=0 +0 -0"; said != want || !tt.HasText(want) {
					t.Fatalf("while comparing: said=%q texts=%q, want %q", said, tt.Texts(), want)
				}
				(*jobs)[0]()
				tt.Frame()
				want := fmt.Sprintf("comparing=false hunks=%d +%d -%d", wantHunks, wantHunks, wantHunks)
				if said != want || !tt.HasText(want) {
					t.Fatalf("after comparison ended: said=%q texts=%q (Comparing=%v), want %q", said, tt.Texts(), d.Comparing(), want)
				}
				if w := tt.OwnedWrites(); len(w) > 0 {
					t.Fatalf("owned writes reported: %v", w)
				}
			})
		}
		// A status bar placed before DiffView updates in the same frame when a
		// comparison started after mount ends.
		t.Run(layout.name+"/before", func(t *testing.T) {
			jobs := holdDiffs(t)
			d := &DiffState{Layout: layout.layout, Old: NewBuffer("a\n"), New: NewBuffer("a\n")}
			said := ""
			tt := ui.NewTester(func() {
				ui.Column().Style(fillStyle).Children(func() {
					ui.Text(func() string {
						a, del := d.Stats()
						said = fmt.Sprintf("comparing=%v hunks=%d +%d -%d", d.Comparing(), len(d.Hunks()), a, del)
						return said
					})
					DiffView(d).Style(style.Width(style.Fill), style.Grow(1))
				})
			}, 700, 400)
			tt.Frame()
			d.Old, d.New = NewBuffer(old), NewBuffer(nw)
			d.Refresh()
			tt.Frame()
			if len(*jobs) != 1 {
				t.Fatalf("started %d comparisons, want 1", len(*jobs))
			}
			if want := "comparing=true hunks=0 +0 -0"; said != want || !tt.HasText(want) {
				t.Fatalf("while comparing: said=%q texts=%q, want %q", said, tt.Texts(), want)
			}
			(*jobs)[0]()
			tt.Frame()
			want := fmt.Sprintf("comparing=false hunks=%d +%d -%d", wantHunks, wantHunks, wantHunks)
			if said != want || !tt.HasText(want) {
				t.Fatalf("after comparison ended: said=%q texts=%q (Comparing=%v), want %q", said, tt.Texts(), d.Comparing(), want)
			}
			if w := tt.OwnedWrites(); len(w) > 0 {
				t.Fatalf("owned writes reported: %v", w)
			}
		})
	}
}

// Swapping Old/New to fresh buffers (or the same buffer while a large
// comparison runs) notifies bindings in both layouts.
func TestDiffBindingsFollowBufferSwap(t *testing.T) {
	old, nw := largeDiffTexts(diffSyncLines)
	for _, layout := range []struct {
		name   string
		layout DiffLayout
	}{{"split", DiffSplit}, {"unified", DiffUnified}} {
		t.Run(layout.name, func(t *testing.T) {
			jobs := holdDiffs(t)
			d := &DiffState{Layout: layout.layout, Old: NewBuffer("a\n"), New: NewBuffer("b\n")}
			tt := ui.NewTester(func() {
				ui.Column().Style(fillStyle).Children(func() {
					DiffView(d).Style(style.Width(style.Fill), style.Grow(1))
					ui.Text(func() string {
						a, del := d.Stats()
						return fmt.Sprintf("comparing=%v +%d -%d", d.Comparing(), a, del)
					})
				})
			}, 700, 400)
			tt.Frame()
			d.Refresh()
			tt.Frame()
			if !tt.HasText("comparing=false +1 -1") {
				t.Fatalf("initial texts=%q", tt.Texts())
			}
			// Fresh buffers both start at version 0.
			d.Old, d.New = NewBuffer("1\n2\n3\n"), NewBuffer("1\n")
			d.Refresh()
			tt.Frame()
			if !tt.HasText("comparing=false +0 -2") {
				t.Fatalf("after buffer swap: texts=%q", tt.Texts())
			}
			// Large buffers start a background comparison, then setting New = Old
			// cancels it without incrementing model.version.
			d.Old, d.New = NewBuffer(old), NewBuffer(nw)
			d.Refresh()
			tt.Frame()
			if len(*jobs) != 1 || !tt.HasText("comparing=true +0 -0") {
				t.Fatalf("after large swap: jobs=%d texts=%q", len(*jobs), tt.Texts())
			}
			d.New = d.Old
			d.Refresh()
			tt.Frame()
			if !tt.HasText("comparing=false +0 -0") {
				t.Fatalf("after setting New = Old: texts=%q (Comparing=%v)", tt.Texts(), d.Comparing())
			}
			if w := tt.OwnedWrites(); len(w) > 0 {
				t.Fatalf("owned writes reported: %v", w)
			}
		})
	}
}

// With ScrollPastEnd, GoToHunk brings the last change to the middle of the
// view, where without it the view stops at the last line; Focus then gives
// the side its caret's editor the keyboard.
func TestDiffScrollPastEndAndFocus(t *testing.T) {
	var a []string
	for i := range 200 {
		a = append(a, "line "+strconv.Itoa(i))
	}
	b := append([]string(nil), a...)
	b[198] = "changed"
	for _, past := range []bool{false, true} {
		for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
			d := &DiffState{Old: NewBuffer(strings.Join(a, "\n")), New: NewBuffer(strings.Join(b, "\n")),
				Layout: layout, ExpandUnchanged: true, ScrollPastEnd: past}
			tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 600)
			tt.Frame()
			d.GoToHunk(0)
			d.Focus()
			tt.Frame()
			tt.Frame()
			end := d.LineTop(DiffNew, d.New.LineCount()) - d.ViewportHeight()
			if y := d.ScrollY(); past != (y > end) {
				t.Errorf("layout %v, ScrollPastEnd %v: ScrollY %v, the last line's bottom at %v", layout, past, y, end)
			}
			if !d.eds[1].focused {
				t.Errorf("layout %v: Focus left the new side without the keyboard", layout)
			}
		}
	}
}

// A unified view shows lines deleted from the end of a text that ends with
// a newline under its last line shown, not on the empty line after the
// newline, which a diff that is not editable hides.
func TestDiffViewDeletionAfterFinalNewline(t *testing.T) {
	d := &DiffState{Old: NewBuffer("a\nb\nc\n"), New: NewBuffer("a\n"), Layout: DiffUnified}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 600, 300)
	tt.Frame()
	tt.Frame()
	_, below := d.eds[1].view.heights.blocksOf(0)
	if !slices.ContainsFunc(below, func(b block) bool { return b.kind == blockDeleted && b.from == 1 && b.to == 3 }) {
		t.Fatalf("the deleted lines are not under the last line: %+v", below)
	}
	// LineTop finds them there, each a line below the one before.
	lh := d.LineTop(DiffOld, 1)
	if lh <= 0 || d.LineTop(DiffOld, 2) != 2*lh || d.LineTop(DiffNew, 1) != 3*lh {
		t.Fatalf("the tops of the old lines 1 and 2 and the end are %v, %v and %v", lh, d.LineTop(DiffOld, 2), d.LineTop(DiffNew, 1))
	}
}

// A diff viewer first placed at scale 1 lays its lines out again at the
// display's scale once it paints there, in the next frame, which its
// paint asks for: not only once something else, as the pointer, asks
// for one.
func TestDiffViewFollowsScaleUnasked(t *testing.T) {
	d := &DiffState{Old: NewBuffer("a\nb\nc\n"), New: NewBuffer("a\nB\nc\n")}
	tt := ui.NewTester(func() {
		DiffView(d).Style(style.Width(400), style.Height(200))
	}, 400, 200)
	if lh := d.eds[1].view.lineHeight; lh != 20 {
		t.Fatalf("at scale 1, lines %v high, want 20", lh)
	}
	tt.SetScale(2)
	if !tt.FrameRequested() {
		t.Fatal("painting at scale 2 asked for no frame to lay the lines out again")
	}
	tt.Frame()
	for i := range d.eds {
		if lh := d.eds[i].view.lineHeight; lh != 19.5 {
			t.Errorf("side %d: at scale 2, lines %v high, want 19.5", i, lh)
		}
	}
}

// Revert and Keep, and the gutter's button, stay as the pointer moves
// from the lines onto them, out of the side, and go as it moves off.
func TestDiffPartsStayUnderThePointer(t *testing.T) {
	var clicked []DiffLineRange
	d := &DiffState{Old: NewBuffer("a\nb\nc\nd\n"), New: NewBuffer("a\nB\nc\nd\n"), Editable: true, HunkActions: true,
		OnGutterButton: func(r DiffLineRange) { clicked = append(clicked, r) }}
	tt := ui.NewTester(func() {
		DiffView(d).Style(style.Width(600), style.Height(200))
	}, 600, 200)
	lh := d.eds[1].view.lineHeight
	tt.MoveTo(ui.Point{X: 400, Y: 1.5 * lh})
	tt.Frame()
	r, ok := tt.Find("Revert")
	if !ok {
		t.Fatal("no Revert over the change under the pointer")
	}
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	if _, ok := tt.Find("Revert"); !ok {
		t.Fatal("Revert went as the pointer moved onto it")
	}
	tt.Press(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0)
	tt.Release(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	if got := d.New.String(); got != "a\nb\nc\nd\n" {
		t.Fatalf("after Revert, the new text is %q", got)
	}
	tt.MoveTo(ui.Point{X: 400, Y: 180})
	tt.Frame()
	if _, ok := tt.Find("Revert"); ok {
		t.Fatal("Revert stayed with no change left")
	}

	// The gutter's button of the new side's third line.
	newX := d.split.widths(600)[0] + 1
	tt.MoveTo(ui.Point{X: newX + 30, Y: 2.5 * lh})
	tt.Frame()
	n := d.elems[fmt.Sprint("gutter button ", DiffNew, " ", 2)]
	if n == nil {
		t.Fatal("no gutter button on the line under the pointer")
	}
	b := n.el.Bounds()
	tt.MoveTo(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
	tt.Frame()
	if d.elems[fmt.Sprint("gutter button ", DiffNew, " ", 2)] == nil {
		t.Fatal("the gutter button went as the pointer moved onto it")
	}
	tt.Press(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}, 0)
	tt.Release(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
	if len(clicked) != 1 || clicked[0].Start != 2 || clicked[0].Side != DiffNew {
		t.Fatalf("the gutter button reported %+v", clicked)
	}
	tt.MoveTo(ui.Point{X: 400, Y: 190})
	tt.Frame()
	if d.elems[fmt.Sprint("gutter button ", DiffNew, " ", 2)] != nil {
		t.Fatal("the gutter button stayed as the pointer left it")
	}
}
