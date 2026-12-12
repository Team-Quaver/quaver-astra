package richtext

import (
	"fmt"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The pre-1.0 tests of long paragraphs laid out in chunks, on real prose.

// prose returns sample repeated to n runes.
func prose(sample string, n int) string {
	var b strings.Builder
	for utf8.RuneCountInString(b.String()) < n {
		b.WriteString(sample)
	}
	return string([]rune(b.String())[:n])
}

const (
	englishSample = "The quick brown fox jumps over the lazy dog, and a long paragraph of real English prose wraps cleanly across visual lines with punctuation, numbers like 12345, and \"quoted phrases\"—without losing alignment. "
	chineseSample = "这是一段用于测试超长段落视口分片排版的真实中文散文内容，包含常见标点符号、长短句切分以及连续汉字换行边界，确保与整段排版完全一致。"
	mixedSample   = "中文排版遇上EnglishWord和CoreText12345混排时，行首行尾的中英间距与断行位置必须保持一致，再加一段普通说明文字TestingMixedBoundary。"
)

// richProse returns a long paragraph of n sentences with bold, italic,
// code, a link, an astral emoji and an attachment in each.
func richProse(n int) Text {
	attachment := &Attachment{Name: "picture", Width: 12, Height: 12}
	var runs []Run
	for range n {
		runs = append(runs,
			Run{Text: "This sentence has "},
			Run{Text: "bold words", Attributes: Attributes{Weight: 700}},
			Run{Text: ", an "},
			Run{Text: "italic phrase", Attributes: Attributes{Italic: true}},
			Run{Text: ", "},
			Run{Text: "inline_code()", Attributes: Attributes{Code: true}},
			Run{Text: ", a "},
			Run{Text: "link", Attributes: Attributes{Link: "https://example.com"}},
			Run{Text: " and 😀 in one long line. "},
			Run{Text: string(ObjectReplacement), Attributes: Attributes{Attachment: attachment}},
		)
	}
	return TextOf(Paragraph{Runs: runs})
}

// chunkTesterSized is chunkTester in a window w wide.
func chunkTesterSized(t *testing.T, doc *Document, chunked bool, w float32, opts ...EditorOptions) (*ui.Tester, **editor) {
	t.Helper()
	ed := new(*editor)
	madeEditor = func(e *editor) { *ed = e }
	t.Cleanup(func() { madeEditor = nil })
	o := EditorOptions{FontSize: 13}
	if len(opts) > 0 {
		o = opts[0]
	}
	var tt *ui.Tester
	make := func() {
		tt = ui.NewTester(func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				Editor(doc, o)
			})
		}, w, 300)
		tt.Frame()
	}
	if chunked {
		make()
	} else {
		asWhole(make)
	}
	return tt, ed
}

// asWhole runs fn with paragraphs laid out whole, however long: the
// editors it lays out are those a test compares chunks with.
func asWhole(fn func()) {
	was := chunkRunes
	chunkRunes = 1 << 30
	defer func() { chunkRunes = was }()
	fn()
}

// lineBox is a line of a paragraph laid out: its runes and its top.
type lineBox struct {
	start, end int
	x, y, w    float32
}

// lineBoxes returns the lines of a paragraph laid out.
func lineBoxes(pt paraText) []lineBox {
	var out []lineBox
	pt.each(func(l *text.Layout, x, y float32, r0 int) {
		for _, ln := range l.Lines {
			out = append(out, lineBox{ln.Start + r0, ln.End + r0, ln.X + x, ln.Y + y, ln.Width})
		}
	})
	return out
}

// nearY reports whether two heights in a paragraph are the same but for
// the rounding of float32 sums: a chunk's top is the sum of the heights
// of those above it, which rounds otherwise than one layout's sum of its
// lines' heights, by a hundredth of a DIP every thousand or so.
func nearY(a, b float32) bool {
	d := a - b
	return d < 0.01+b*1e-5 && -d < 0.01+b*1e-5
}

// sameLines checks that the lines of c are those of w, to a hundredth
// of a DIP.
func sameLines(t *testing.T, what string, c, w paraText) {
	t.Helper()
	cl, wl := lineBoxes(c), lineBoxes(w)
	if len(cl) != len(wl) {
		t.Fatalf("%s: %d lines in chunks, %d in one layout", what, len(cl), len(wl))
	}
	for k := range cl {
		a, b := cl[k], wl[k]
		if a.start != b.start || a.end != b.end || !near(a.x, b.x) || !nearY(a.y, b.y) || !near(a.w, b.w) {
			t.Fatalf("%s: line %d is %+v in chunks, %+v in one layout", what, k, a, b)
		}
	}
}

// sameAsWhole checks that paragraph p of the chunked editor ced is laid
// out as the whole layout's of wed: its lines, carets, positions and
// selections.
func sameAsWhole(t *testing.T, what string, ced, wed *editor, p int) {
	t.Helper()
	cv := ced.view(p, ced.width)
	var wv *paraView
	asWhole(func() { wv = wed.view(p, wed.width) })
	if _, ok := cv.t.(*chunkText); !ok {
		t.Fatalf("%s: not in chunks: %T", what, cv.t)
	}
	if _, ok := wv.t.(plainText); !ok {
		t.Fatalf("%s: not one layout: %T", what, wv.t)
	}
	sameLines(t, what, cv.t, wv.t)
	n := seqAt(ced.text.seq(), p).n
	for i := 0; i <= n; i += 89 {
		for _, aff := range []text.Affinity{text.Downstream, text.Upstream} {
			pos := text.CaretPosition{Index: i, Affinity: aff}
			cx, cy, ch := cv.t.caretAt(pos)
			wx, wy, wh := wv.t.caretAt(pos)
			if !near(cx, wx) || !nearY(cy, wy) || !near(ch, wh) {
				t.Fatalf("%s: caret at %d (%v): (%v, %v, %v), whole (%v, %v, %v)", what, i, aff, cx, cy, ch, wx, wy, wh)
			}
			for _, dir := range []int{-1, 1} {
				if t := cv.t.(*chunkText); t.chunks[t.at(i, false)].r0 == i {
					// At a chunk's first rune, Left and Right go on to
					// the next rune rather than to the same one on the
					// line next to it (TestChunkedLeftRightBackspaceAtEdge).
					continue
				}
				if c, w := cv.t.moveCaret(pos, dir), wv.t.moveCaret(pos, dir); c != w {
					t.Fatalf("%s: a line %d from %v: %v, whole %v", what, dir, pos, c, w)
				}
			}
		}
	}
	_, h := wv.t.size()
	for y := float32(1); y < h; y += 23 {
		for _, x := range []float32{0, 41, 150, 290} {
			if c, w := cv.t.positionAt(x, y), wv.t.positionAt(x, y); c != w {
				t.Fatalf("%s: position at (%v, %v): %v, whole %v", what, x, y, c, w)
			}
		}
	}
	ct := cv.t.(*chunkText)
	for k := 1; k < len(ct.chunks); k++ {
		e := ct.chunks[k].r0
		c, w := cv.t.selection(e-7, e+7), wv.t.selection(e-7, e+7)
		same := len(c) == len(w)
		for j := 0; same && j < len(c); j++ {
			same = near(c[j].X, w[j].X) && nearY(c[j].Y, w[j].Y) && near(c[j].W, w[j].W) && near(c[j].H, w[j].H)
		}
		if !same {
			t.Fatalf("%s: the selection across chunk %d's edge is %v, whole %v", what, k, c, w)
		}
	}
}

// Long paragraphs of English, Chinese, Chinese with Latin words against
// it, and rich text with emoji and attachments, laid out in chunks at
// several widths, as a window resized live, are laid out as one layout
// of them, line for line, caret for caret.
func TestChunkedCaretAndPositionParity(t *testing.T) {
	for name, tx := range map[string]Text{
		"english": NewText(prose(englishSample, 8000)),
		"chinese": NewText(prose(chineseSample, 6000)),
		"mixed":   NewText(prose(mixedSample, 6000)),
		"rich":    richProse(60),
		"heading": TextOf(Paragraph{Style: ParagraphStyle{Heading: 2}, Runs: []Run{{Text: prose(englishSample, 8000)}}}),
		"quote":   TextOf(Paragraph{Style: ParagraphStyle{Quote: true, List: Bullets}, Runs: []Run{{Text: prose(englishSample, 8000)}}}),
		"code":    TextOf(Paragraph{Style: ParagraphStyle{CodeBlock: true}, Runs: []Run{{Text: prose(englishSample, 8000)}}}),
		"center":  TextOf(Paragraph{Style: ParagraphStyle{Align: AlignCenter}, Runs: []Run{{Text: prose(englishSample, 8000)}}}),
		"end":     TextOf(Paragraph{Style: ParagraphStyle{Align: AlignEnd}, Runs: []Run{{Text: prose(englishSample, 8000)}}}),
	} {
		cdoc, wdoc := NewDocument(tx), NewDocument(tx)
		ctt, ced := chunkTesterSized(t, cdoc, true, 400)
		wtt, wed := chunkTesterSized(t, wdoc, false, 400)
		for _, w := range []float32{400, 333, 517, 280, 640} {
			ctt.Resize(w, 300)
			asWhole(func() { wtt.Resize(w, 300) })
			sameAsWhole(t, fmt.Sprintf("%s at %v", name, w), *ced, *wed, 0)
		}
	}
}

// A word wider than the text breaks in chunks where it does in one
// layout, and attachments in a chunked paragraph show once each.
func TestChunkedUnbreakableWordAndAttachments(t *testing.T) {
	att := &Attachment{Name: "x", Width: 14, Height: 14}
	runs := []Run{{Text: prose(englishSample, 1500)}, {Text: strings.Repeat("unbreakable", 400)}, {Text: " " + prose(englishSample, 1500)}}
	for range 30 {
		runs = append(runs, Run{Text: string(ObjectReplacement), Attributes: Attributes{Attachment: att}}, Run{Text: " word "})
	}
	tx := TextOf(Paragraph{Runs: runs})
	cdoc, wdoc := NewDocument(tx), NewDocument(tx)
	_, ced := chunkTesterSized(t, cdoc, true, 400)
	_, wed := chunkTesterSized(t, wdoc, false, 400)
	sameAsWhole(t, "a long word and attachments", *ced, *wed, 0)
	objects := 0
	(*ced).view(0, (*ced).width).t.each(func(l *text.Layout, x, y float32, r0 int) {
		for _, r := range l.Runes {
			if r == ObjectReplacement {
				objects++
			}
		}
	})
	if objects != 30 {
		t.Errorf("the chunks hold %d attachments, the paragraph 30", objects)
	}
}

// Paragraphs whose direction a chunk alone could not tell, right to left
// or with direction controls, are laid out as one layout of them.
func TestChunkedUnsupportedParagraphsFallBackToWholeLayout(t *testing.T) {
	for name, s := range map[string]string{
		"rtl in ltr":   prose(englishSample, 4000) + "مرحبا " + prose(englishSample, 4000),
		"rtl first":    "مرحبا بكم في هذا النص. " + prose(englishSample, 8000),
		"lrm":          prose(englishSample, 8000) + "‎",
		"rlm":          prose(englishSample, 8000) + "‏",
		"rlo":          "‮" + prose(englishSample, 8000),
		"isolate":      "⁧" + prose(englishSample, 8000),
		"hebrew mixed": prose("שלום עולם, this is mixed text עם עברית ו-English words. ", 8000),
	} {
		cdoc, wdoc := NewDocument(NewText(s)), NewDocument(NewText(s))
		_, ced := chunkTesterSized(t, cdoc, true, 400)
		_, wed := chunkTesterSized(t, wdoc, false, 400)
		cv := (*ced).view(0, (*ced).width)
		var wv *paraView
		asWhole(func() { wv = (*wed).view(0, (*wed).width) })
		sameLines(t, name, cv.t, wv.t)
		n := cdoc.Text().Len()
		for i := 0; i <= n; i += 97 {
			pos := text.CaretPosition{Index: i}
			cx, cy, _ := cv.t.caretAt(pos)
			wx, wy, _ := wv.t.caretAt(pos)
			if !near(cx, wx) || !nearY(cy, wy) {
				t.Errorf("%s: caret at %d is at (%v, %v), in one layout (%v, %v)", name, i, cx, cy, wx, wy)
				break
			}
		}
	}
	// A table's row is laid out as a row, however long.
	row := TextOf(
		Paragraph{Style: ParagraphStyle{Row: HeaderRow, Columns: "--"}, Runs: []Run{{Text: "a\tb"}}},
		Paragraph{Style: ParagraphStyle{Row: BodyRow, Columns: "--"}, Runs: []Run{{Text: prose(englishSample, 8000) + "\tx"}}},
	)
	doc := NewDocument(row)
	tt, ced := chunkTesterSized(t, doc, true, 400)
	at := doc.Text().paraStart(1) + 10
	doc.SetSelection(at, at)
	tt.Frame()
	if err := tt.Focus("Rich text"); err != nil {
		t.Fatal(err)
	}
	tt.Type("z")
	if _, ok := (*ced).view(1, (*ced).width).t.(*chunkText); ok {
		t.Error("a long table row is laid out in chunks")
	}
}

// Select All in a long paragraph lays nothing out again, and paints the
// paragraph's row alone.
func TestChunkedSelectAllStaysBounded(t *testing.T) {
	doc := NewDocument(NewText(prose(englishSample, 20000)))
	tt, ced := chunkTesterSized(t, doc, true, 400)
	if err := tt.Focus("Rich text"); err != nil {
		t.Fatal(err)
	}
	ed := *ced
	laid, painted := ed.stats.laid, ed.stats.painted
	tt.Key(ui.Cmd, ui.KeyA)
	if a, b := doc.Selection(); a != 0 || b != doc.Text().Len() {
		t.Fatalf("selected %d to %d", a, b)
	}
	if n := ed.stats.laid - laid; n != 0 {
		t.Errorf("Select All laid out %d chunks again", n)
	}
	if n := ed.stats.painted - painted; n > 1 {
		t.Errorf("Select All painted %d paragraphs", n)
	}
}

// Assistive technology reads the text and the selection of a chunked
// paragraph; BoundsForRange is a range's box inside a chunk, stops at a
// line's end, and answers past the text.
func TestChunkedAccessAndBoundsForRange(t *testing.T) {
	s := prose(englishSample, 8000)
	doc := NewDocument(NewText(s))
	tt, ced := chunkTesterSized(t, doc, true, 400)
	if err := tt.Focus("Rich text"); err != nil {
		t.Fatal(err)
	}
	ct := (*ced).view(0, (*ced).width).t.(*chunkText)
	e := ct.chunks[1].r0
	doc.SetSelection(e+3, e+9)
	doc.ScrollToParagraph(0, style.Start)
	tt.Frame()
	doc.ScrollBy(ct.chunks[1].y - 40)
	tt.Frame()
	f, ok := tt.AccessByRole(ui.RoleTextField, "Rich text")
	if !ok || f.Value != s {
		t.Fatalf("the field reads %d runes (%v), the text has %d", utf8.RuneCountInString(f.Value), ok, len(s))
	}
	c := client(t, tt)
	if sel := c.Selection(); sel.Range != (platform.TextRange{Start: e + 3, End: e + 9}) {
		t.Errorf("the selection is %+v", sel)
	}
	b, got, ok := c.BoundsForRange(platform.TextRange{Start: e + 3, End: e + 9})
	if !ok || got.Start != e+3 || got.End <= e+3 || b.W <= 1 || b.H <= 1 {
		t.Errorf("the box of a range inside a chunk is %+v of %+v (%v)", b, got, ok)
	}
	// A range over a line's end gives the box of its first line's part.
	l0, l1, _, _ := ct.chunks[1].l.Lines[0].Start, ct.chunks[1].l.Lines[0].End, 0, 0
	end := e + l1 - l0
	if _, got, ok := c.BoundsForRange(platform.TextRange{Start: end - 3, End: end + 5}); ok && got.End > end {
		t.Errorf("a range over a line's end gave the box of %+v", got)
	}
	if _, _, ok := c.BoundsForRange(platform.TextRange{Start: len(s) + 10, End: len(s) + 20}); ok {
		t.Error("a range past the text has a box")
	}
}

// A double click selects a word at a chunk's edge, a triple click the
// paragraph, Shift with the arrows extends the selection over the edge,
// and a selection jumped to far into the paragraph, as a find does, is
// scrolled into view.
func TestChunkedSelectionGesturesAndFindJump(t *testing.T) {
	s := prose(englishSample, 20000)
	doc := NewDocument(NewText(s))
	tt, ced := chunkTesterSized(t, doc, true, 400)
	if err := tt.Focus("Rich text"); err != nil {
		t.Fatal(err)
	}
	ed := *ced
	ct := ed.view(0, ed.width).t.(*chunkText)
	// Far into the paragraph, past any chunk in view.
	far := ct.chunks[len(ct.chunks)-2].r0 + 5
	doc.SetSelection(far, far+5)
	tt.Frame()
	_, y, _ := ed.view(0, ed.width).t.caretAt(text.CaretPosition{Index: far})
	eb := ed.el.LayoutBounds()
	top := doc.VisibleParagraphs()[0].Top
	if wy := eb.Y + top + y; wy < eb.Y || wy > eb.Y+eb.H {
		t.Fatalf("the selection jumped to is at %v, out of the view %v", wy, eb)
	}
	// A double click on a word there selects it: on a letter inside the
	// word, where the font puts it.
	r := []rune(s)
	w := far
	for !unicode.IsLetter(r[w-1]) || !unicode.IsLetter(r[w]) || !unicode.IsLetter(r[w+1]) {
		w++
	}
	doc.SetSelection(w, w)
	tt.Frame()
	c0 := ed.caretRect()
	doc.SetSelection(w+1, w+1)
	tt.Frame()
	c1 := ed.caretRect()
	tt.ClickCount(ui.Point{X: (c0.X + c1.X) / 2, Y: c0.Y + c0.H/2}, 2)
	a, b := doc.Selection()
	if word := string(r[a:b]); a > w || b <= w || strings.ContainsAny(word, " ,.") {
		t.Errorf("a double click on %q selected %q", r[w], word)
	}
	// Shift+Right over a chunk's edge extends the selection.
	e := ct.chunks[len(ct.chunks)-2].r0
	doc.SetSelection(e-2, e-2)
	tt.Frame()
	for range 4 {
		tt.Key(ui.Shift, ui.KeyRight)
	}
	if a, b := doc.Selection(); a != e-2 || b != e+2 {
		t.Errorf("Shift+Right four times from %d selected %d to %d", e-2, a, b)
	}
	// A triple click selects the paragraph.
	tt.ClickCount(ui.Point{X: eb.X + 50, Y: eb.Y + eb.H/2}, 3)
	if a, b := doc.Selection(); a != 0 || b < doc.Text().Len() {
		t.Errorf("a triple click selected %d to %d of %d", a, b, doc.Text().Len())
	}
}

// The first line's indent of a body paragraph after another stays on
// the first chunk's first line, as the chunk is edited.
func TestChunkedFirstLineIndentAndEdit(t *testing.T) {
	long := prose(englishSample, 8000)
	tx := TextOf(para("Intro."), para(long))
	o := EditorOptions{FontSize: 13, Theme: &Theme{FirstLineIndent: 2}}
	cdoc, wdoc := NewDocument(tx), NewDocument(tx)
	ctt, ced := chunkTesterSized(t, cdoc, true, 400, o)
	wtt, wed := chunkTesterSized(t, wdoc, false, 400, o)
	indent := func(ed *editor) (x float32) {
		lay := func() { x, _, _ = ed.view(1, ed.width).t.caretAt(text.CaretPosition{Index: 0}) }
		if ed == *wed {
			asWhole(lay)
		} else {
			lay()
		}
		return x
	}
	if indent(*ced) <= 1 {
		t.Fatalf("the first line is indented %v", indent(*ced))
	}
	sameAsWhole(t, "indented", *ced, *wed, 1)
	at := cdoc.Text().paraStart(1) + 20
	cdoc.SetSelection(at, at)
	cdoc.InsertText("edited ")
	ctt.Frame()
	asWhole(func() {
		wdoc.SetSelection(at, at)
		wdoc.InsertText("edited ")
		wtt.Frame()
	})
	if indent(*ced) != indent(*wed) {
		t.Errorf("edited, the first line is indented %v, in one layout %v", indent(*ced), indent(*wed))
	}
	sameAsWhole(t, "indented, edited", *ced, *wed, 1)
}

// Return splitting a chunked paragraph and Backspace joining it again,
// undone and redone, leave the lines of one layout.
func TestChunkedSplitJoinAndUndo(t *testing.T) {
	long := prose(englishSample, 9000)
	cdoc, wdoc := NewDocument(NewText(long)), NewDocument(NewText(long))
	ctt, ced := chunkTesterSized(t, cdoc, true, 400)
	wtt, wed := chunkTesterSized(t, wdoc, false, 400)
	steps := []func(tt *ui.Tester, doc *Document){
		func(tt *ui.Tester, doc *Document) { doc.SetSelection(4000, 4000); tt.Frame(); tt.Key(0, ui.KeyEnter) },
		func(tt *ui.Tester, doc *Document) { tt.Key(0, ui.KeyBackspace) },
		func(tt *ui.Tester, doc *Document) { tt.Key(ui.Cmd, ui.KeyZ) },
		func(tt *ui.Tester, doc *Document) { tt.Key(ui.Cmd, ui.KeyZ) },
		func(tt *ui.Tester, doc *Document) { tt.Key(ui.Cmd|ui.Shift, ui.KeyZ) },
	}
	for _, tt := range []*ui.Tester{ctt, wtt} {
		if err := tt.Focus("Rich text"); err != nil {
			t.Fatal(err)
		}
	}
	for k, step := range steps {
		step(ctt, cdoc)
		asWhole(func() { step(wtt, wdoc) })
		if c, w := cdoc.Text().String(), wdoc.Text().String(); c != w {
			t.Fatalf("step %d: the texts differ", k)
		}
		for p := range cdoc.Text().ParagraphCount() {
			if seqAt(cdoc.Text().seq(), p).n > chunkRunes {
				sameAsWhole(t, fmt.Sprintf("step %d, paragraph %d", k, p), *ced, *wed, p)
			}
		}
	}
	if n := cdoc.Text().ParagraphCount(); n != 2 {
		t.Errorf("after undo and redo of the split, %d paragraphs", n)
	}
}

// Scrolling far down a long paragraph and back up keeps its height and
// its lines those of one layout, and lays nothing out again.
func TestChunkedFarScrollDownAndBackUp(t *testing.T) {
	long := prose(englishSample, 40000)
	doc := NewDocument(TextOf(para(long), para("After")))
	tt, ced := chunkTesterSized(t, doc, true, 400)
	ed := *ced
	h := ed.list.ContentHeight()
	laid := ed.stats.laid
	for range 20 {
		doc.ScrollBy(1500)
		tt.Frame()
		if got := ed.list.ContentHeight(); got != h {
			t.Fatalf("scrolling down, the content is %v high, %v before", got, h)
		}
	}
	for range 25 {
		doc.ScrollBy(-1500)
		tt.Frame()
	}
	if b := doc.VisibleParagraphs(); len(b) == 0 || b[0].Index != 0 || b[0].Top < 0 {
		t.Fatalf("back up, the editor shows %+v", b)
	}
	if n := ed.stats.laid - laid; n != 0 {
		t.Errorf("scrolling laid out %d chunks again", n)
	}
	wdoc := NewDocument(TextOf(para(long), para("After")))
	_, wed := chunkTesterSized(t, wdoc, false, 400)
	sameAsWhole(t, "scrolled down and back", ed, *wed, 0)
}

// The scroll bar of a long paragraph stays still while the view scrolls
// through it: the content's height does not change.
func TestChunkedScrollbarStabilityWhileHeightsSettle(t *testing.T) {
	doc := NewDocument(TextOf(para("Before"), para(prose(chineseSample, 30000)), para("After")))
	tt, ced := chunkTesterSized(t, doc, true, 400)
	ed := *ced
	h := ed.list.ContentHeight()
	for k := range 30 {
		doc.ScrollBy(700)
		tt.Frame()
		if got := ed.list.ContentHeight(); got != h {
			t.Fatalf("step %d: the content is %v high, %v at first", k, got, h)
		}
	}
}

// Selections painted across a chunk's edge and Left, Right, Backspace
// and Delete there.
func TestChunkedSelectionPaintingAndBoundsAtEdge(t *testing.T) {
	long := prose(englishSample, 8000)
	cdoc, wdoc := NewDocument(NewText(long)), NewDocument(NewText(long))
	ctt, ced := chunkTesterSized(t, cdoc, true, 400)
	wtt, _ := chunkTesterSized(t, wdoc, false, 400)
	ct := (*ced).view(0, (*ced).width).t.(*chunkText)
	e := ct.chunks[1].r0
	for k, tt := range []*ui.Tester{ctt, wtt} {
		doc := []*Document{cdoc, wdoc}[k]
		run := func() {
			if err := tt.Focus("Rich text"); err != nil {
				t.Fatal(err)
			}
			doc.SetSelection(e-12, e+12)
			doc.ScrollBy(ct.chunks[1].y - 100)
			tt.Frame()
		}
		if k == 0 {
			run()
		} else {
			asWhole(run)
		}
	}
	var wpix []byte
	asWhole(func() { wpix = wtt.Image().Pix })
	if c, w := ctt.Image().Pix, wpix; string(c) != string(w) {
		t.Fatal("a selection across a chunk's edge paints otherwise than in one layout")
	}
	c := client(t, ctt)
	b, got, ok := c.BoundsForRange(platform.TextRange{Start: e, End: e + 1})
	var wb platform.RectF
	var wgot platform.TextRange
	var wok bool
	asWhole(func() { wb, wgot, wok = client(t, wtt).BoundsForRange(platform.TextRange{Start: e, End: e + 1}) })
	if b != wb || got != wgot || ok != wok {
		t.Errorf("the box of the rune at a chunk's edge is %+v of %+v, in one layout %+v of %+v", b, got, wb, wgot)
	}
}
