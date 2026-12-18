package editor

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Rect puts an offset where the text shows in the editor's box: right of
// the gutter, a row per line, a column per character, and moved by the
// scroll; a folded line has none.
func TestStateRect(t *testing.T) {
	ct := newEditorTest(t, "", "ab\ncdef\ng\nh|")
	st := ct.st
	r0, ok := st.Rect(0)
	if !ok || r0.X != st.ed.textX || r0.Y != 0 {
		t.Fatalf("Rect(0) = %v %v, want X %v Y 0", r0, ok, st.ed.textX)
	}
	if r0.H != st.ed.view.lineHeight {
		t.Fatalf("Rect height %v, want a row %v", r0.H, st.ed.view.lineHeight)
	}
	r3, _ := st.Rect(3)
	if r3.X != r0.X || r3.Y != st.ed.view.lineHeight {
		t.Fatalf("Rect(3), the start of line 1 = %v, want X %v Y %v", r3, r0.X, st.ed.view.lineHeight)
	}
	r5, _ := st.Rect(5)
	if got := r5.X - r3.X; got != 2*st.ed.view.charWidth {
		t.Fatalf("two columns in take %v, want %v", got, 2*st.ed.view.charWidth)
	}
	// Past the end clamps to the end.
	end, _ := st.Rect(st.ed.view.text.Len())
	if far, _ := st.Rect(1 << 20); far != end {
		t.Fatalf("Rect past the end = %v, want %v", far, end)
	}
	// Folds hide a line's rect.
	ct = newEditorTest(t, "go", "func a() {\n\tx()\n}\nz|")
	ct.st.Fold(0)
	ct.tt.Frame()
	if _, ok := ct.st.Rect(len("func a() {\n")); ok {
		t.Fatal("a folded line has a Rect")
	}
	if r, ok := ct.st.Rect(len("func a() {\n\tx()\n}\n")); !ok || r.Y != 2*ct.st.ed.view.lineHeight {
		t.Fatalf("the line after the fold is at %v %v, want two rows down", r, ok)
	}
	// Soft wrap puts a later offset of a long line on a lower row.
	ct = newEditorTest(t, "", strings.Repeat("x", 150)+"|")
	ct.st.SoftWrap = true
	ct.tt.Frame()
	ct.tt.Frame()
	a, _ := ct.st.Rect(0)
	b, _ := ct.st.Rect(149)
	if b.Y <= a.Y {
		t.Fatalf("a wrapped line's end at Y %v isn't below its start %v", b.Y, a.Y)
	}
}

// TextX is where an unscrolled line starts, and stays there as the text
// scrolls sideways.
func TestStateTextX(t *testing.T) {
	ct := newEditorTest(t, "", strings.Repeat("x", 400)+"\n|")
	st := ct.st
	st.ed.scrollX = 0
	r, _ := st.Rect(0)
	if x := st.TextX(); x <= 0 || r.X != x {
		t.Fatalf("TextX %v, want the unscrolled start of a line %v, right of the gutter", x, r.X)
	}
	st.ed.scrollX = 100
	r, _ = st.Rect(0)
	if x := st.TextX(); r.X != x-100 {
		t.Fatalf("scrolled 100 right, TextX %v and the start of a line %v", x, r.X)
	}
}

func TestStateGutterGeometry(t *testing.T) {
	ct := newEditorTest(t, "", strings.Repeat("x", 400)+"\n|")
	st := ct.st
	gutter := st.GutterWidth()
	if gutter <= 0 || gutter >= st.TextX() {
		t.Fatalf("gutter width %v, want a positive width short of TextX %v", gutter, st.TextX())
	}
	if x := st.ColumnX(0); x != st.TextX() {
		t.Fatalf("ColumnX(0) = %v, want TextX %v before scrolling", x, st.TextX())
	}
	st.SetScrollX(25)
	ct.tt.Frame()
	if x := st.ScrollX(); x != 25 {
		t.Fatalf("horizontal scroll = %v, want 25", x)
	}
	if width := st.GutterWidth(); width != gutter {
		t.Errorf("gutter width after scrolling = %v, want %v", width, gutter)
	}
	const col = 12
	if r, ok := st.Rect(col); !ok || math.Abs(float64(st.ColumnX(col)-r.X)) > 0.01 {
		t.Errorf("ColumnX(%d) = %v, want the monospaced caret's X (%v, %v)", col, st.ColumnX(col), r.X, ok)
	}
}

// Scrolled, a Rect moves with the text, left and up.
func TestStateRectScrolled(t *testing.T) {
	ct := newEditorTest(t, "", strings.Repeat("x", 400)+"\n"+strings.Repeat("y\n", 60)+"|")
	st := ct.st
	st.SetScrollY(0)
	before, _ := st.Rect(300)
	st.ed.scrollX = 100
	st.SetScrollY(2 * float64(st.ed.view.lineHeight))
	after, _ := st.Rect(300)
	if before.X-after.X != 100 {
		t.Fatalf("scrolled 100 right, X moved %v", before.X-after.X)
	}
	if before.Y-after.Y != 2*st.ed.view.lineHeight {
		t.Fatalf("scrolled two rows, Y moved %v", before.Y-after.Y)
	}
}

func TestStateOffsetAt(t *testing.T) {
	// Before the first frame, OffsetAt reports not over text.
	unlaid := &State{Buffer: NewBuffer("hello")}
	if _, ok := unlaid.OffsetAt(ui.Point{X: 10, Y: 5}); ok {
		t.Fatal("OffsetAt succeeded before first frame")
	}

	// Rect's inverse across lines and columns.
	ct := newEditorTest(t, "", "ab\ncdef\n\nghi|")
	st := ct.st
	for _, off := range []int{0, 1, 2, 3, 5, 7, 8, 9, 12} {
		r, ok := st.Rect(off)
		if !ok {
			t.Fatalf("Rect(%d) not visible", off)
		}
		got, ok := st.OffsetAt(ui.Point{X: r.X, Y: r.Y + r.H/2})
		if !ok || got != off {
			t.Fatalf("OffsetAt(Rect(%d)) = (%d, %v), want (%d, true)", off, got, ok, off)
		}
	}

	// Blank space past a line's end and below the last line is not over text.
	rEnd, _ := st.Rect(2) // end of "ab"
	if off, ok := st.OffsetAt(ui.Point{X: rEnd.X + st.ed.view.charWidth*4, Y: rEnd.Y + rEnd.H/2}); ok {
		t.Errorf("OffsetAt past line end = (%d, true), want false", off)
	}
	rLast, _ := st.Rect(12) // end of last line "ghi"
	if off, ok := st.OffsetAt(ui.Point{X: rLast.X, Y: rLast.Y + rLast.H}); ok {
		t.Errorf("OffsetAt on bottom edge of last line = (%d, true), want false", off)
	}
	if off, ok := st.OffsetAt(ui.Point{X: rLast.X, Y: rLast.Y + rLast.H*2}); ok {
		t.Errorf("OffsetAt below last line = (%d, true), want false", off)
	}

	// Out-of-bounds, NaN, Inf, gutter, and scrollbar points are not over text.
	for _, p := range []ui.Point{
		{X: -1, Y: 5},
		{X: 10, Y: -1},
		{X: st.ed.r.W, Y: 5},
		{X: st.ed.textX, Y: st.ed.r.H},
		{X: st.ed.gutterW - 1, Y: 5},
		{X: float32(math.NaN()), Y: 5},
		{X: st.ed.textX, Y: float32(math.Inf(1))},
	} {
		if off, ok := st.OffsetAt(p); ok {
			t.Errorf("OffsetAt(%v) = (%d, true), want false", p, off)
		}
	}

	// Scrolled vertically and horizontally.
	ct = newEditorTest(t, "", strings.Repeat("x", 400)+"\n"+strings.Repeat("yyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyyy\n", 60)+"|")
	st = ct.st
	st.ed.scrollX = 100
	st.SetScrollY(2 * float64(st.ed.view.lineHeight))
	ct.tt.Frame()
	if _, ok := st.OffsetAt(ui.Point{X: st.ed.r.W - 2, Y: 10}); ok {
		t.Fatal("OffsetAt on vertical scrollbar returned true")
	}
	line3Col0 := st.Buffer.Offset(Pos{Line: 3, Col: 0})
	r, ok := st.Rect(line3Col0)
	if !ok {
		t.Fatal("line 3 Rect not visible")
	}
	// Line 3 col 0 is scrolled left behind the gutter when scrollX = 100.
	if _, ok := st.OffsetAt(ui.Point{X: r.X, Y: r.Y + r.H/2}); ok {
		t.Fatal("OffsetAt on gutter-occluded point returned true")
	}
	// Visible offset while both vertical and horizontal scroll are non-zero.
	line3Col30 := st.Buffer.Offset(Pos{Line: 3, Col: 30})
	r30, ok := st.Rect(line3Col30)
	if !ok {
		t.Fatal("line 3 col 30 Rect not visible")
	}
	if got, ok := st.OffsetAt(ui.Point{X: r30.X, Y: r30.Y + r30.H/2}); !ok || got != line3Col30 {
		t.Fatalf("scrolled OffsetAt(Rect(%d)) = (%d, %v), want (%d, true)", line3Col30, got, ok, line3Col30)
	}

	// Folds skip hidden lines.
	ct = newEditorTest(t, "go", "func a() {\n\tx()\n}\nz|")
	ct.st.Fold(0)
	ct.tt.Frame()
	afterFold := len("func a() {\n\tx()\n}\n")
	rf, ok := ct.st.Rect(afterFold)
	if !ok {
		t.Fatal("line after fold has no Rect")
	}
	if got, ok := ct.st.OffsetAt(ui.Point{X: rf.X, Y: rf.Y + rf.H/2}); !ok || got != afterFold {
		t.Fatalf("folded OffsetAt = (%d, %v), want (%d, true)", got, ok, afterFold)
	}

	// SoftWrap maps wrapped rows back to their byte offsets, and blank space
	// to the right of a wrapped row returns false.
	ct = newEditorTest(t, "", "abcdef ghijklmno pqrstuvw xyz123|")
	ct.st.SoftWrap = true
	ct.st.WrapColumn = 8
	ct.tt.Frame()
	ct.tt.Frame()
	for _, off := range []int{0, 6, 7, 15, 25, 32} {
		rw, ok := ct.st.Rect(off)
		if !ok {
			t.Fatalf("SoftWrap Rect(%d) not visible", off)
		}
		if got, ok := ct.st.OffsetAt(ui.Point{X: rw.X, Y: rw.Y + rw.H/2}); !ok || got != off {
			t.Fatalf("SoftWrap OffsetAt(Rect(%d)) = (%d, %v), want (%d, true)", off, got, ok, off)
		}
	}
	rw0, _ := ct.st.Rect(0)
	if off, ok := ct.st.OffsetAt(ui.Point{X: rw0.X + ct.st.ed.view.charWidth*20, Y: rw0.Y + rw0.H/2}); ok {
		t.Fatalf("SoftWrap OffsetAt blank right of wrapped row 0 = (%d, true), want false", off)
	}
	rwLast, _ := ct.st.Rect(32)
	if off, ok := ct.st.OffsetAt(ui.Point{X: rwLast.X, Y: rwLast.Y + rwLast.H}); ok {
		t.Fatalf("SoftWrap OffsetAt bottom edge of last wrapped row = (%d, true), want false", off)
	}

	// Fractional vertical scroll preserves exact Rect top and bottom edges.
	for _, sy := range []float64{0.1, 0.2, 0.7} {
		ct = newEditorTest(t, "", "abcd\nabcd|")
		ct.st.SetScrollY(sy)
		ct.tt.Frame()
		r5, ok := ct.st.Rect(5)
		if !ok {
			t.Fatalf("scrollY=%v: Rect(5) not visible", sy)
		}
		if got, ok := ct.st.OffsetAt(ui.Point{X: r5.X, Y: r5.Y}); !ok || got != 5 {
			t.Errorf("scrollY=%v: OffsetAt(Rect(5) top-left) = (%d, %v), want (5, true)", sy, got, ok)
		}
		if off, ok := ct.st.OffsetAt(ui.Point{X: r5.X, Y: r5.Y + r5.H}); ok {
			t.Errorf("scrollY=%v: OffsetAt(last line bottom edge) = (%d, true), want false", sy, off)
		}
	}

	// SoftWrap with fractional scrollY preserves exact wrapped-row top edges.
	ct = newEditorTest(t, "", strings.Repeat("abcdefgh", 10)+"|")
	ct.st.SoftWrap = true
	ct.st.WrapColumn = 8
	ct.tt.Frame()
	ct.tt.Frame()
	ct.st.SetScrollY(0.01)
	ct.tt.Frame()
	r28, ok := ct.st.Rect(28)
	if !ok {
		t.Fatal("wrapped Rect(28) not visible")
	}
	if got, ok := ct.st.OffsetAt(ui.Point{X: r28.X, Y: r28.Y}); !ok || got != 28 {
		t.Fatalf("SoftWrap scrollY=0.01 OffsetAt(Rect(28) top-left) = (%d, %v), want (28, true)", got, ok)
	}

	// Trailing tab wrapped across two rows maps its first-row columns to LineEnd.
	ct = newEditorTest(t, "", "abc\t|")
	ct.st.SoftWrap = true
	ct.st.WrapColumn = 8
	ct.st.TabSize = 8
	ct.tt.Frame()
	ct.tt.Frame()
	rTab0, _ := ct.st.Rect(0)
	if got, ok := ct.st.OffsetAt(ui.Point{X: rTab0.X + ct.st.ed.view.charWidth*6, Y: rTab0.Y + rTab0.H/2}); !ok || got != 4 {
		t.Fatalf("trailing wrapped tab col 6 OffsetAt = (%d, %v), want (4, true)", got, ok)
	}

	// Soft-wrapped tab spanning two rows keeps OnHover working and lets OffsetAt
	// map the first row's tab columns without accepting blank space past it.
	var hoverReqs []HoverRequest
	stTab := &State{
		Buffer:     NewBuffer("abc\tword word word"),
		SoftWrap:   true,
		WrapColumn: 7,
		TabSize:    8,
		HoverDelay: time.Second,
		OnHover:    func(r HoverRequest) { hoverReqs = append(hoverReqs, r) },
	}
	ttTab := newTester(func() { View(stTab).Style(fillStyle) }, 600, 300)
	ttTab.Frame()
	ttTab.Frame()
	r0, _ := stTab.Rect(0)
	tabCol6 := ui.Point{X: r0.X + stTab.ed.view.charWidth*6, Y: r0.Y + r0.H/2}
	if got, ok := stTab.OffsetAt(tabCol6); !ok || got != 4 {
		t.Fatalf("wrapped tab col 6 OffsetAt = (%d, %v), want (4, true)", got, ok)
	}
	if off, ok := stTab.OffsetAt(ui.Point{X: r0.X + stTab.ed.view.charWidth*20, Y: r0.Y + r0.H/2}); ok {
		t.Fatalf("wrapped tab blank right OffsetAt = (%d, true), want false", off)
	}
	ttTab.Move(tabCol6.X, tabCol6.Y)
	ttTab.Advance(1500 * time.Millisecond)
	ttTab.Frame()
	if len(hoverReqs) != 1 || hoverReqs[0].Offset != 4 {
		t.Fatalf("wrapped tab col 6 OnHover = %+v, want Offset 4", hoverReqs)
	}

	// Regular app blocks are not text.
	ct = newEditorTest(t, "", "top\nbottom|")
	ct.st.SetBlocks([]Block{{
		Line: 0,
		Content: func(box ui.Element, _ Block) {
			box.Style(style.Height(60))
		},
	}})
	ct.tt.Frame()
	ct.tt.Frame()
	topR, _ := ct.st.Rect(0)
	if _, ok := ct.st.OffsetAt(ui.Point{X: topR.X, Y: topR.Y + topR.H + 20}); ok {
		t.Fatal("OffsetAt over app block returned true")
	}

	// Stand-in blocks have a visible caret rect in the left margin whose
	// OffsetAt round-trips back to the replacement's start offset, while
	// points over the block body itself return false.
	ct = newEditorTest(t, "", "top\nhidden\nbottom|")
	standInStart := len("top\n")
	standInEnd := len("top\nhidden\n")
	ct.st.SetReplacements([]Replacement{{Start: standInStart, End: standInEnd}})
	ct.st.SetBlocks([]Block{{
		Line: 1,
		Content: func(box ui.Element, _ Block) {
			box.Style(style.Height(60))
		},
	}})
	ct.tt.Frame()
	ct.tt.Frame()
	sr, ok := ct.st.Rect(standInStart)
	if !ok {
		t.Fatal("stand-in Rect not visible")
	}
	if got, ok := ct.st.OffsetAt(ui.Point{X: sr.X + sr.W/2, Y: sr.Y + sr.H/2}); !ok || got != standInStart {
		t.Fatalf("stand-in caret OffsetAt = (%d, %v), want (%d, true)", got, ok, standInStart)
	}
	if off, ok := ct.st.OffsetAt(ui.Point{X: ct.st.TextX() + 20, Y: sr.Y + sr.H/2}); ok {
		t.Fatalf("stand-in block body OffsetAt = (%d, true), want false", off)
	}
}
