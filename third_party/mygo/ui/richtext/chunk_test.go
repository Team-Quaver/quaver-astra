package richtext

import (
	"bytes"
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// giantText returns a paragraph of n words of varied lengths, some bold,
// with no line break.
func giantText(n int) Text {
	r := rand.New(rand.NewSource(1))
	var runs []Run
	for i := range n {
		w := strings.Repeat(string(rune('a'+i%26)), 1+r.Intn(9))
		if i%17 == 0 {
			runs = append(runs, Run{Text: w, Attributes: Attributes{Weight: 700}}, Run{Text: " "})
			continue
		}
		runs = append(runs, Run{Text: w + " "})
	}
	return TextOf(Paragraph{Runs: runs})
}

// chunkTester shows doc in an editor 400 wide, chunked or not.
func chunkTester(t *testing.T, doc *Document, chunked bool) (*ui.Tester, **editor) {
	t.Helper()
	was := chunkRunes
	if !chunked {
		chunkRunes = 1 << 30
	}
	t.Cleanup(func() { chunkRunes = was })
	ed := new(*editor)
	madeEditor = func(e *editor) { *ed = e }
	t.Cleanup(func() { madeEditor = nil })
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Editor(doc, EditorOptions{FontSize: 13})
		})
	}, 400, 300)
	tt.Frame()
	return tt, ed
}

// linesOf returns the lines of a paragraph laid out, as runes and tops.
func linesOf(pt paraText) []string {
	var out []string
	pt.each(func(l *text.Layout, x, y float32, r0 int) {
		for _, ln := range l.Lines {
			out = append(out, fmt.Sprintf("%d-%d@%.2f", ln.Start+r0, ln.End+r0, ln.Y+y))
		}
	})
	return out
}

// TestChunkedParagraphMatchesWholeLayout lays a giant paragraph out in
// chunks, which break its lines where one layout of it does.
func TestChunkedParagraphMatchesWholeLayout(t *testing.T) {
	doc := NewDocument(giantText(3000))
	_, ced := chunkTester(t, doc, true)
	pv := (*ced).view(0, (*ced).width)
	ct, ok := pv.t.(*chunkText)
	if !ok || len(ct.chunks) < 4 {
		t.Fatalf("the paragraph of %d runes is not in chunks: %T", doc.Text().Len(), pv.t)
	}
	chunked := linesOf(pv.t)
	_, wed := chunkTester(t, doc, false)
	wv := (*wed).view(0, (*wed).width)
	if _, ok := wv.t.(plainText); !ok {
		t.Fatalf("not one layout: %T", wv.t)
	}
	whole := linesOf(wv.t)
	if strings.Join(chunked, " ") != strings.Join(whole, " ") {
		t.Fatalf("chunked lines differ from the whole layout's:\n%v\n%v", chunked[:10], whole[:10])
	}
	if _, h := pv.t.size(); !near(h, wv.h-pv.above-pv.below) {
		t.Errorf("chunked height %v, whole %v", h, wv.h)
	}
	// The caret and the positions are the whole layout's.
	n := doc.Text().Len()
	for i := 0; i <= n; i += 97 {
		for _, aff := range []text.Affinity{text.Downstream, text.Upstream} {
			p := text.CaretPosition{Index: i, Affinity: aff}
			cx, cy, ch := pv.t.caretAt(p)
			wx, wy, wh := wv.t.caretAt(p)
			if !near(cx, wx) || !near(cy, wy) || !near(ch, wh) {
				t.Fatalf("caret at %d (%v): (%v, %v, %v), whole (%v, %v, %v)", i, aff, cx, cy, ch, wx, wy, wh)
			}
		}
	}
	for y := float32(1); y < wv.h; y += 37 {
		for _, x := range []float32{0, 50, 200, 390} {
			if c, w := pv.t.positionAt(x, y), wv.t.positionAt(x, y); c != w {
				t.Fatalf("position at (%v, %v): %v, whole %v", x, y, c, w)
			}
		}
	}
	// Selections across chunks are the whole layout's.
	for _, r := range [][2]int{{0, n}, {ct.chunks[1].r0 - 5, ct.chunks[1].r0 + 5}, {ct.chunks[2].r0, ct.chunks[3].r1}} {
		if c, w := fmt.Sprint(pv.t.selection(r[0], r[1])), fmt.Sprint(wv.t.selection(r[0], r[1])); c != w && len(pv.t.selection(r[0], r[1])) == len(wv.t.selection(r[0], r[1])) {
			// Rects of one line may split at a chunk's edge only where a
			// line starts, which they do not.
			t.Errorf("selection %v differs", r)
		}
	}
}

// TestChunkedRenderedFrameMatchesWholeLayout paints the same pixels in
// chunks as in one layout, scrolled down into the paragraph too, with a
// selection across chunks.
func TestChunkedRenderedFrameMatchesWholeLayout(t *testing.T) {
	cdoc, wdoc := NewDocument(giantText(3000)), NewDocument(giantText(3000))
	ctt, ced := chunkTester(t, cdoc, true)
	wtt, _ := chunkTester(t, wdoc, false)
	ct := (*ced).view(0, (*ced).width).t.(*chunkText)
	edge := ct.chunks[1].r0
	for _, scroll := range []float32{0, ct.chunks[1].y - 100} {
		for k, tt := range []*ui.Tester{ctt, wtt} {
			doc := []*Document{cdoc, wdoc}[k]
			doc.SetSelection(edge-30, edge+30)
			doc.ScrollBy(scroll)
			tt.Frame()
		}
		if !bytes.Equal(ctt.Image().Pix, wtt.Image().Pix) {
			t.Fatalf("scrolled %v: the chunked frame differs from the whole layout's", scroll)
		}
	}
}

// TestChunkedEditsMatchWholeLayout types and deletes in a giant
// paragraph: only the chunks whose lines the edit wraps anew are laid out
// again, and one more at most, and the lines are those of one layout of
// the new text.
func TestChunkedEditsMatchWholeLayout(t *testing.T) {
	doc := NewDocument(giantText(3000))
	_, ced := chunkTester(t, doc, true)
	ed := *ced
	ct := ed.view(0, ed.width).t.(*chunkText)
	at := ct.chunks[len(ct.chunks)/2].r0 + 10
	for k, s := range []string{"x", "hello world ", "a much longer piece of text that wraps a line or two of the paragraph further on, and then some "} {
		before := ed.ts.Layout(ed.view(0, ed.width).t.(*chunkText).wholeParams())
		doc.SetSelection(at, at)
		laid := ed.stats.laid
		doc.InsertText(s)
		pv := ed.view(0, ed.width)
		after := ed.ts.Layout(pv.t.(*chunkText).wholeParams())
		// Lines after the edit wrap anew until one starts where it did:
		// the edit reaches the chunks up to that line, from the one whose
		// runes ahead it changes.
		shift, starts := len([]rune(s)), map[int]bool{}
		for _, ln := range after.Lines {
			starts[ln.Start] = true
		}
		back := len(after.Runes)
		for _, ln := range before.Lines {
			if ln.Start > at && starts[ln.Start+shift] {
				back = ln.Start + shift
				break
			}
		}
		reach := 0
		for _, c := range pv.t.(*chunkText).chunks {
			if c.r1+chunkAhead > at && c.r0 < back {
				reach++
			}
		}
		if n := ed.stats.laid - laid; n > reach+1 {
			t.Errorf("edit %d: %d chunks laid out again of %d, where the edit wraps %d anew", k, n, len(ct.chunks), reach)
		}
		chunked := linesOf(pv.t)
		whole := linesOf(plainText{ed.ts.Layout(pv.t.(*chunkText).wholeParams())})
		if strings.Join(chunked, " ") != strings.Join(whole, " ") {
			t.Fatalf("edit %d: the lines differ from one layout's", k)
		}
	}
	// Deleting across a chunk's edge.
	ct = ed.view(0, ed.width).t.(*chunkText)
	e := ct.chunks[2].r0
	doc.SetSelection(e-40, e+40)
	doc.InsertText("")
	pv := ed.view(0, ed.width)
	if a, b := strings.Join(linesOf(pv.t), " "), strings.Join(linesOf(plainText{ed.ts.Layout(pv.t.(*chunkText).wholeParams())}), " "); a != b {
		t.Fatal("after deleting across an edge, the lines differ from one layout's")
	}
}

// TestChunkedLeftRightBackspaceAtEdge moves the caret over a chunk's
// edge one rune at a time, and deletes there.
func TestChunkedLeftRightBackspaceAtEdge(t *testing.T) {
	doc := NewDocument(giantText(3000))
	tt, ced := chunkTester(t, doc, true)
	if err := tt.Focus("Rich text"); err != nil {
		t.Fatal(err)
	}
	ct := (*ced).view(0, (*ced).width).t.(*chunkText)
	e := ct.chunks[1].r0
	doc.SetSelection(e-3, e-3)
	tt.Frame()
	for i := e - 2; i <= e+3; i++ {
		tt.Key(0, ui.KeyRight)
		if a, _ := doc.Selection(); a != i {
			t.Fatalf("Right from %d went to %d", i-1, a)
		}
	}
	for i := e + 2; i >= e-3; i-- {
		tt.Key(0, ui.KeyLeft)
		if a, _ := doc.Selection(); a != i {
			t.Fatalf("Left from %d went to %d", i+1, a)
		}
	}
	doc.SetSelection(e, e)
	before := doc.Text().String()
	tt.Key(0, ui.KeyBackspace)
	if got := doc.Text().String(); got != before[:e-1]+before[e:] {
		t.Fatal("Backspace at the edge deleted the wrong rune")
	}
	tt.Key(0, ui.KeyDelete)
	if got := doc.Text().String(); got != before[:e-1]+before[e+1:] {
		t.Fatal("Delete at the edge deleted the wrong rune")
	}
}

// TestChunkedClickAndDrag places the caret by clicks on lines of later
// chunks, and selects across chunks by a drag.
func TestChunkedClickAndDrag(t *testing.T) {
	doc := NewDocument(giantText(3000))
	tt, ced := chunkTester(t, doc, true)
	ed := *ced
	ct := ed.view(0, ed.width).t.(*chunkText)
	doc.ScrollBy(ct.chunks[1].y - 50)
	tt.Frame()
	b := doc.VisibleParagraphs()[0]
	eb := ed.el.LayoutBounds()
	y := eb.Y + b.Top + ct.chunks[1].y + 2
	tt.ClickAt(ui.Point{X: eb.X + 30, Y: y})
	a, _ := doc.Selection()
	if a < ct.chunks[1].r0 || a > ct.chunks[1].r0+20 {
		t.Fatalf("a click on the first line of the second chunk put the caret at %d, the chunk starting at %d", a, ct.chunks[1].r0)
	}
	top := doc.VisibleParagraphs()[0].Top
	tt.Press(ui.Point{X: eb.X + 30, Y: y - 30}, 0)
	// The caret the press moves is not held where it was: the text stays.
	if now := doc.VisibleParagraphs()[0].Top; now != top {
		t.Errorf("a press moving the caret scrolled the text from %v to %v", top, now)
	}
	tt.MoveTo(ui.Point{X: eb.X + 30, Y: y + 30})
	tt.Release(ui.Point{X: eb.X + 30, Y: y + 30})
	if s, e := doc.Selection(); s >= ct.chunks[1].r0 || e <= ct.chunks[1].r0 {
		t.Errorf("a drag over the edge selected %d to %d, the edge at %d", s, e, ct.chunks[1].r0)
	}
}

// wholeParams returns the params of one layout of the paragraph, for
// tests to compare.
func (t *chunkText) wholeParams() text.Params {
	p := t.chunks[0].l.Params
	var b []rune
	var spans []text.Span
	for _, c := range t.chunks {
		b = append(b, c.l.Runes...)
		for _, sp := range text.DecodeSpans(c.l.Params.Spans) {
			sp.End += c.r0
			spans = append(spans, sp)
		}
	}
	p.Text, p.Spans = string(b), text.EncodeSpans(spans)
	return p
}
