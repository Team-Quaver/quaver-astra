package richtext

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// fillEditor is an EditorBase of doc filling the window, 10 DIPs an em.
func fillEditor(doc *Document, o EditorOptions) {
	if o.FontSize == 0 {
		o.FontSize = 10
	}
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		EditorBase(doc, o)
	})
}

// VisibleParagraphs is nil before an editor shows the document, and its
// paragraphs once one did, with no help from the app; frames that change
// nothing ask for none more.
func TestVisibleParagraphsBeforeEditor(t *testing.T) {
	doc := NewDocument(TextOf(para("One"), para("Two")))
	if b := doc.VisibleParagraphs(); b != nil {
		t.Fatalf("no editor yet, and %v", b)
	}
	tt := ui.NewTester(func() { fillEditor(doc, EditorOptions{}) }, 300, 200)
	got := doc.VisibleParagraphs()
	if len(got) != 2 || got[0].Top != 0 || got[1].Top != got[0].Height {
		t.Fatalf("read %v", got)
	}
	n := tt.Stats().Frames
	tt.Frame()
	if f := tt.Stats().Frames - n; f != 0 || tt.FrameRequested() {
		t.Fatalf("a frame that changes nothing did work in %d and asked for another: %v", f, tt.FrameRequested())
	}
}

// A gutter beside the editor, painted from VisibleParagraphs as the
// editor scrolls (a ScrollState on it tells when), puts a mark at each
// paragraph's caret.
func TestVisibleParagraphsGutter(t *testing.T) {
	paras := make([]Paragraph, 60)
	for i := range paras {
		paras[i] = para(fmt.Sprintf("Paragraph %d", i))
	}
	doc := NewDocument(TextOf(paras...))
	var boxes []ParagraphBox
	var marks []ui.Rect
	scroll := ui.NewScrollState()
	tt := ui.NewTester(func() {
		var gutter ui.Element
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
			gutter = ui.Box().Style(style.Width(40), style.Overflow(style.Clip)).Draw(func(p *ui.Painter, r ui.Rect) {
				boxes = doc.VisibleParagraphs()
				marks = marks[:0]
				for _, b := range boxes {
					mark := ui.Rect{X: r.X + 16, Y: r.Y + b.Top, W: 8, H: b.Height}
					marks = append(marks, mark)
					p.Fill(mark, style.RGB(0, 0, 0), 2)
				}
			})
			Editor(doc, EditorOptions{Theme: &Theme{ParagraphSpacing: 1}}).TrackScroll(scroll).
				Style(style.Grow(1))
		})
		ui.Effect(func() {
			scroll.Y()
			gutter.Repaint()
		})
	}, 400, 300)
	tt.ClickAt(ui.Point{X: 200, Y: 150})
	for _, dy := range []float32{0, 230} {
		tt.Scroll(ui.Point{X: 200, Y: 150}, 0, dy)
		// The scroll state reads as the last frame showed it: the gutter
		// paints in the frame after.
		tt.Frame()
		if len(marks) < 3 || len(marks) != len(boxes) {
			t.Fatalf("scrolled %v: marks %v of boxes %v", dy, marks, boxes)
		}
		// Paragraphs whole in view, so that the caret does not scroll.
		for k := 1; k < 3; k++ {
			b, m := boxes[k], marks[k]
			doc.SetSelection(b.Start, b.Start)
			tt.Frame()
			if r := textCaret(tt); r.Y != m.Y || marks[k] != m {
				t.Errorf("scrolled %v: paragraph %d's caret at %v, its mark at %v", dy, b.Index, r.Y, m.Y)
			}
		}
	}
	if boxes[0].Index == 0 {
		t.Error("the editor did not scroll")
	}
}

// CaretRect reads where the editor shows the caret, in the frame that
// shows it: focused, moved by the app, typed, revealed, scrolled out of
// view and back, and the window narrower.
func TestCaretRect(t *testing.T) {
	paras := make([]Paragraph, 60)
	for i := range paras {
		paras[i] = para(fmt.Sprintf("Paragraph %d, long enough to wrap in a window this narrow.", i))
	}
	doc := NewDocument(TextOf(paras...))
	doc.SetSelection(0, 0)
	if _, ok := doc.CaretRect(); ok {
		t.Fatal("no editor shows the document, and a caret")
	}
	tt := ui.NewTester(func() { fillEditor(doc, EditorOptions{}) }, 300, 200)
	if _, ok := doc.CaretRect(); !ok {
		t.Fatal("the first frame shows the caret, and the view reads none")
	}
	tt.Press(ui.Point{X: 150, Y: 5}, 0)
	tt.Release(ui.Point{X: 150, Y: 5})
	var read ui.Rect
	check := func(what string, inView bool) {
		t.Helper()
		r, ok := doc.CaretRect()
		read = r
		if ok != inView {
			t.Fatalf("%s: the view read %v %v, want in view %v", what, r, ok, inView)
		}
		if !inView {
			return
		}
		// The editor fills the window from its top left.
		if c := textCaret(tt); c.X != r.X || c.Y != r.Y || c.H != r.H {
			t.Fatalf("%s: the view read %v, the input method has %v", what, r, c)
		}
	}
	check("focused", true)
	moveTo := func(what string, i int) {
		t.Helper()
		doc.SetSelection(i, i)
		tt.Frame()
		check(what, true)
		// Rows made for a jump far away may paint once more; what the
		// view read stays.
		got := read
		for k := 0; tt.FrameRequested(); k++ {
			if k == 3 {
				t.Fatalf("%s: frames go on", what)
			}
			tt.Frame()
		}
		if check(what+", settled", true); read != got {
			t.Fatalf("%s: the view read %v, then %v", what, got, read)
		}
	}
	moveTo("moved by the app", 0)
	start := read
	tt.Type("abc")
	check("typed", true)
	if read.X <= start.X || read.Y != start.Y {
		t.Fatalf("typed from %v, the caret read at %v", start, read)
	}
	// The end is far below: the editor scrolls to reveal it, and the view
	// reads where.
	moveTo("revealed", doc.Text().Len())
	if read.Y < 100 {
		t.Fatalf("at the end, the caret read at %v", read)
	}
	tt.Scroll(ui.Point{X: 150, Y: 100}, 0, -100000)
	check("scrolled out of view", false)
	moveTo("moved back into view", 40)
	tt.Resize(160, 200)
	check("narrower", true)
	for k := 0; tt.FrameRequested() && k < 3; k++ {
		tt.Frame()
	}
	n := tt.Stats().Frames
	tt.Frame()
	if f := tt.Stats().Frames - n; f != 0 || tt.FrameRequested() {
		t.Fatalf("a frame that changes nothing did work in %d and asked for another: %v", f, tt.FrameRequested())
	}
}

// A quotation starting with a heading has as much room between its bar
// and the paragraph before as between the bar and the paragraph after:
// the heading's room above is inside the quotation.
func TestQuotationHeadingRoomInside(t *testing.T) {
	doc := NewDocument(TextOf(
		para("Before"),
		Paragraph{Style: ParagraphStyle{Quote: true, Heading: 1}, Runs: []Run{{Text: "Title"}}},
		Paragraph{Style: ParagraphStyle{Quote: true}, Runs: []Run{{Text: "Quoted"}}},
		para("After"),
	))
	red := style.RGB(255, 0, 0)
	// The spacing is 5 DIPs; the heading's room, 0.6 of its 18, is 10.8.
	tt := ui.NewTester(func() {
		fillEditor(doc, EditorOptions{Theme: &Theme{QuoteBar: red, QuoteBarWidth: 4, ParagraphSpacing: 0.5}})
	}, 300, 200)
	boxes := doc.VisibleParagraphs()
	if len(boxes) != 4 {
		t.Fatalf("%d paragraphs in view, want 4", len(boxes))
	}
	before, quoted, after := boxes[0], boxes[2], boxes[3]
	img := tt.Image()
	s := float32(img.Bounds().Dx()) / 300
	isRed := func(x, y int) bool {
		c := img.RGBAAt(x, y)
		return c.R > 200 && c.G < 60 && c.B < 60
	}
	row := int((quoted.Top + quoted.Height/2) * s)
	first, last := -1, -1
	for x := 0; x < img.Bounds().Dx()/2; x++ {
		if isRed(x, row) {
			if first < 0 {
				first = x
			}
			last = x
		}
	}
	if first < 0 {
		t.Fatal("no bar beside the quoted line")
	}
	x := (first + last) / 2
	top, bottom := row, row
	for top > 0 && isRed(x, top-1) {
		top--
	}
	for bottom+1 < img.Bounds().Dy() && isRed(x, bottom+1) {
		bottom++
	}
	above := float32(top)/s - (before.Top + before.Height)
	below := after.Top - float32(bottom+1)/s
	if d := above - below; d > 1 || d < -1 {
		t.Errorf("the bar is %v DIPs under the paragraph before and %v over the paragraph after, want them equal", above, below)
	}
}

// A heading's LineHeight sets the height of its lines; a heading without
// one takes the text's.
func TestHeadingLineHeight(t *testing.T) {
	doc := NewDocument(TextOf(
		Paragraph{Style: ParagraphStyle{Heading: 1}, Runs: []Run{{Text: "Title"}}},
		Paragraph{Style: ParagraphStyle{Heading: 2}, Runs: []Run{{Text: "wraps wraps wraps wraps wraps wraps wraps wraps wraps"}}},
		Paragraph{Style: ParagraphStyle{Heading: 3}, Runs: []Run{{Text: "Text's"}}},
		Paragraph{Runs: []Run{{Text: "body"}}},
	))
	th := &Theme{Headings: [6]HeadingStyle{
		{Size: 24.0 / 15, LineHeight: 1.5},
		{Size: 20.0 / 15, LineHeight: 1.5},
		{Size: 16.0 / 15},
	}}
	var ed *editor
	madeEditor = func(e *editor) { ed = e }
	defer func() { madeEditor = nil }()
	ui.NewTester(func() {
		fillEditor(doc, EditorOptions{FontSize: 15, LineHeight: 1.6, Theme: th})
	}, 300, 400)
	boxes := doc.VisibleParagraphs()
	if len(boxes) != 4 {
		t.Fatalf("paragraphs in view: %+v", boxes)
	}
	if h := boxes[0].Height; !about(h, 36) {
		t.Errorf("a heading of 24 with lines of 36: %v high", h)
	}
	// How many lines the second wraps to depends on the platform's font.
	lines := len(lineBoxes(ed.rows[seqAt(ed.text.seq(), 1).id].t))
	if lines < 2 {
		t.Errorf("the second heading is on %d lines, want it to wrap", lines)
	}
	if h := boxes[1].Height; !about(h, float32(lines)*30) {
		t.Errorf("a heading of 20 with lines of 30, on %d lines: %v high", lines, h)
	}
	if h := boxes[2].Height; !about(h, 16*1.6) {
		t.Errorf("a heading without LineHeight takes the text's, %v: %v high", 16*1.6, h)
	}
	if h := boxes[3].Height; !about(h, 24) {
		t.Errorf("body text %v high", h)
	}
}
