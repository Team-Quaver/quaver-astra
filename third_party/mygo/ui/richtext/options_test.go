package richtext

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/uihook"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// about reports whether a and b are the same to a tenth of a DIP.
func about(a, b float32) bool { return abs32(a-b) < 0.1 }

// Spans draws the paragraphs otherwise, their text the same, and the
// paragraphs are laid out again, asking it, as SpansVersion changes.
func TestRichTextSpans(t *testing.T) {
	doc := NewDocument(NewText("plain\ncolored"))
	plain, _ := editorTester(t, doc, 500, 300)
	plain.Frame()
	before := bytes.Clone(plain.Image().Pix)

	calls := 0
	ver := ui.NewSignal(0)
	var got []string
	tt, _ := editorTester(t, doc, 500, 300, EditorOptions{SpansVersion: ver.Get, Spans: func(p int, st ParagraphStyle, spans []ui.Span) []ui.Span {
		calls++
		var out []ui.Span
		for _, sp := range spans {
			got = append(got, sp.Text)
			// Split in two, the second half red and spaced.
			h := len(sp.Text) / 2
			red := sp
			red.Text = sp.Text[h:]
			red.Style = style.Of(red.Style, style.TextColor(style.RGB(220, 0, 0)), style.LetterSpacing(2))
			sp.Text = sp.Text[:h]
			out = append(out, sp, red)
		}
		return out
	}})
	tt.Frame()
	if calls == 0 || bytes.Equal(tt.Image().Pix, before) {
		t.Fatalf("the spans were not drawn otherwise: %d calls", calls)
	}
	if !strings.Contains(strings.Join(got, "|"), "plain") || !strings.Contains(strings.Join(got, "|"), "colored") {
		t.Errorf("Spans got %q", got)
	}
	// Red ink, where the text is drawn.
	red := false
	img := tt.Image()
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i] > 180 && img.Pix[i+1] < 80 && img.Pix[i+2] < 80 {
			red = true
			break
		}
	}
	if !red {
		t.Error("no red text drawn")
	}
	was := calls
	tt.Frame()
	tt.Advance(time.Second)
	if calls != was {
		t.Fatalf("laid out again with nothing changed: %d calls", calls-was)
	}
	ver.Set(1)
	tt.Frame()
	if calls == was {
		t.Fatal("not laid out again when the version changed")
	}
	if doc.Text().String() != "plain\ncolored" {
		t.Fatal("the text changed")
	}
}

// Spans whose text is not the paragraph's leave it as it was.
func TestRichTextSpansOtherText(t *testing.T) {
	doc := NewDocument(NewText("plain"))
	plain, _ := editorTester(t, doc, 300, 100)
	plain.Frame()
	tt, _ := editorTester(t, doc, 300, 100, EditorOptions{Spans: func(int, ParagraphStyle, []ui.Span) []ui.Span {
		return []ui.Span{{Text: "other", Style: style.TextColor(style.RGB(220, 0, 0))}}
	}})
	tt.Frame()
	if !bytes.Equal(tt.Image().Pix, plain.Image().Pix) {
		t.Error("spans of another text changed the paragraph")
	}
}

// Space leaves room above a paragraph, following what it reads.
func TestRichTextSpace(t *testing.T) {
	doc := NewDocument(NewText("one\ntwo\nthree"))
	room := ui.NewSignal[float32](0)
	tt, _ := editorTester(t, doc, 500, 400, EditorOptions{Space: func(p int) float32 {
		if p == 1 {
			return room.Get()
		}
		return 0
	}})
	tt.Frame()
	before := doc.VisibleParagraphs()
	room.Set(40)
	tt.Frame()
	after := doc.VisibleParagraphs()
	if after[0].Top != before[0].Top || !about(after[1].Top, before[1].Top+40) || !about(after[2].Top, before[2].Top+40) {
		t.Fatalf("room above the second: %+v, then %+v", before, after)
	}
	room.Set(0)
	tt.Frame()
	if back := doc.VisibleParagraphs(); back[1].Top != before[1].Top || back[2].Top != before[2].Top {
		t.Fatalf("the room gone: %+v, then %+v", before, back)
	}
}

// spaceTester shows an EditorBase of doc, 15 DIPs an em with lines 22
// high, in theme th, with room above paragraph 1 that room says, and
// returns the room between paragraphs 0 and 1.
func spaceTester(t *testing.T, doc *Document, th *Theme, room *ui.Signal[float32]) func() float32 {
	t.Helper()
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			EditorBase(doc, EditorOptions{FontSize: 15, LineHeight: 22.0 / 15, Theme: th, Space: func(p int) float32 {
				if p == 1 {
					return room.Get()
				}
				return 0
			}})
		})
	}, 300, 200)
	return func() float32 {
		tt.Frame()
		b := doc.VisibleParagraphs()
		return b[1].Top - (b[0].Top + b[0].Height)
	}
}

// Space less than zero takes room away from the theme's, down to none:
// a paragraph never runs into the one above.
func TestSpaceTakesAway(t *testing.T) {
	doc := NewDocument(NewText("one\ntwo\nthree"))
	room := ui.NewSignal[float32](0)
	gap := spaceTester(t, doc, &Theme{ParagraphSpacing: 8.0 / 15}, room)
	for _, c := range []struct{ room, want float32 }{{0, 8}, {12, 20}, {-3, 5}, {-8, 0}, {-40, 0}} {
		room.Set(c.room)
		if g := gap(); !about(g, c.want) {
			t.Errorf("Space %v: %v between the paragraphs, want %v", c.room, g, c.want)
		}
	}
	b := doc.VisibleParagraphs()
	if g := b[2].Top - (b[1].Top + b[1].Height); !about(g, 8) {
		t.Errorf("the paragraph after: %v above it", g)
	}
}

// Above a block of code, Space less than zero takes room away from the
// block's padding at its top, inside its background, down to none, and
// more than zero is a margin outside it.
func TestSpaceAboveCode(t *testing.T) {
	doc := NewDocument(TextOf(
		para("before"),
		Paragraph{Style: ParagraphStyle{CodeBlock: true}, Runs: []Run{{Text: "code"}}},
	))
	room := ui.NewSignal[float32](0)
	gap := spaceTester(t, doc, &Theme{CodeBlockPadding: [2]float32{12.0 / 15, 10.0 / 15}}, room)
	for _, c := range []struct{ room, want float32 }{{0, 10}, {-4, 6}, {-10, 0}, {-30, 0}, {20, 30}} {
		room.Set(c.room)
		if g := gap(); !about(g, c.want) {
			t.Errorf("Space %v above a block of code: %v between the paragraphs, want %v", c.room, g, c.want)
		}
	}
}

// A margin above a block of code is outside its background.
func TestSpaceMarginOutsideCode(t *testing.T) {
	doc := NewDocument(TextOf(
		para("before"),
		Paragraph{Style: ParagraphStyle{CodeBlock: true}, Runs: []Run{{Text: "code"}}},
	))
	shot := func(room float32) (ParagraphBox, func(y int) bool) {
		tt := ui.NewTester(func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				EditorBase(doc, EditorOptions{FontSize: 15, Space: func(p int) float32 {
					if p == 1 {
						return room
					}
					return 0
				}})
			})
		}, 300, 200)
		tt.Frame()
		img := tt.Image()
		bg := img.RGBAAt(150, 199)
		return doc.VisibleParagraphs()[1], func(y int) bool { return img.RGBAAt(150, y) != bg }
	}
	b, filled := shot(30)
	// The block's background starts at the padding above its text, 30
	// below the paragraph before.
	pad := DefaultTheme().CodeBlockPadding[1] * 15
	top := int(b.Top - pad)
	if !filled(top+2) || filled(top-4) {
		t.Errorf("the code's background does not start at %d, below the margin", top)
	}
}

// With NoScrollbar the editor draws no scroll bar, the pointer over it or
// not, and a press where the bar would be places the caret in the text.
func TestNoScrollbar(t *testing.T) {
	doc := NewDocument(NewText(strings.Repeat("line\n", 200)))
	tt, _ := editorTester(t, doc, 500, 400, EditorOptions{NoScrollbar: true})
	with, _ := editorTester(t, doc, 500, 400)
	for _, x := range []*ui.Tester{tt, with} {
		x.MoveTo(ui.Point{X: 250, Y: 200})
		x.Scroll(ui.Point{X: 250, Y: 200}, 0, 40)
		x.Frame()
	}
	differs := func(tt *ui.Tester) bool {
		img := tt.Image()
		for y := 10; y < 390; y++ {
			if img.RGBAAt(494, y) != img.RGBAAt(480, y) {
				return true
			}
		}
		return false
	}
	if !differs(with) {
		t.Fatal("no scroll bar shows without NoScrollbar: the test sees none")
	}
	if differs(tt) {
		t.Fatal("a scroll bar shows")
	}
	tt.ClickAt(ui.Point{X: 494, Y: 30})
	if a, z := doc.Selection(); a != z || a == 0 {
		t.Fatalf("a press on the bar's place did not place the caret in the text: %d, %d", a, z)
	}
}

// longDoc returns a document of n paragraphs, each long enough to wrap in
// a narrow editor.
func longDoc(n int) *Document {
	paras := make([]Paragraph, n)
	for i := range paras {
		paras[i] = para(strings.Repeat("word ", 12) + string(rune('a'+i%26)))
	}
	return NewDocument(TextOf(paras...))
}

// boxOf returns the box of paragraph i among boxes.
func boxOf(t *testing.T, boxes []ParagraphBox, i int) ParagraphBox {
	t.Helper()
	for _, b := range boxes {
		if b.Index == i {
			return b
		}
	}
	t.Fatalf("paragraph %d is not in view: %v", i, boxes)
	return ParagraphBox{}
}

// ScrollBy scrolls the editor by as much as asked, as far as its text
// goes, and reports whether it moved; before an editor showed the
// document, it does nothing.
func TestScrollBy(t *testing.T) {
	doc := longDoc(200)
	if doc.ScrollBy(100) {
		t.Fatal("no editor shows the document, and it scrolled")
	}
	tt, _ := proseTester(t, doc, &Theme{ParagraphSpacing: 0.5}, 400)
	tt.Frame()
	boxes := doc.VisibleParagraphs()
	if boxes[0].Index != 0 || boxes[0].Top != 0 {
		t.Fatalf("the first frame shows %v", boxes[0])
	}
	// A paragraph that stays in view moves up by as much.
	b := boxes[len(boxes)/2]
	if !doc.ScrollBy(b.Top / 2) {
		t.Fatal("ScrollBy did not scroll")
	}
	tt.Frame()
	if got := boxOf(t, doc.VisibleParagraphs(), b.Index); !near(got.Top, b.Top/2) {
		t.Fatalf("scrolled by %v, paragraph %d went from %v to %v", b.Top/2, b.Index, b.Top, got.Top)
	}
	// As far as the text goes.
	for range 20 {
		doc.ScrollBy(1e9)
		tt.Frame()
	}
	boxes = doc.VisibleParagraphs()
	last := boxes[len(boxes)-1]
	if last.Index != 199 || last.Top+last.Height > 400.5 {
		t.Fatalf("at the end, the last box is %+v", last)
	}
	if doc.ScrollBy(10) {
		t.Fatal("ScrollBy scrolled past the end")
	}
	for range 20 {
		doc.ScrollBy(-1e9)
		tt.Frame()
	}
	if first := doc.VisibleParagraphs()[0]; first.Index != 0 || first.Top != 0 {
		t.Fatalf("at the start, the first box is %+v", first)
	}
	if doc.ScrollBy(-10) {
		t.Fatal("ScrollBy scrolled past the start")
	}
}

// ContentHeight is the height of the text with the room around it: an
// editor that is as tall shows all of it without scrolling.
func TestContentHeight(t *testing.T) {
	doc := NewDocument(NewText("one\ntwo\nthree"))
	if _, ok := doc.ContentHeight(); ok {
		t.Fatal("a height before an editor showed the document")
	}
	h := ui.NewSignal[float32](400)
	tt := ui.NewTester(func() {
		Editor(doc).Style(style.Dynamic(func() style.Attr { return style.Height(h.Get()) }))
	}, 300, 400)
	tt.Frame()
	ch, ok := doc.ContentHeight()
	if !ok || ch <= 0 {
		t.Fatalf("ContentHeight %v, %v", ch, ok)
	}
	b := doc.VisibleParagraphs()
	last := b[len(b)-1]
	if ch < last.Top+last.Height {
		t.Errorf("ContentHeight %v, the text ends at %v", ch, last.Top+last.Height)
	}
	// Sized to it, the editor shows the last paragraph whole.
	h.Set(ch)
	tt.Frame()
	if b := doc.VisibleParagraphs(); len(b) != 3 || b[2].Top+b[2].Height > ch {
		t.Errorf("sized to its content, the editor shows %+v of %v", b, ch)
	}
	// It grows with the text.
	doc.SetSelection(doc.Text().Len(), doc.Text().Len())
	doc.InsertText("\nfour\nfive")
	tt.Frame()
	if more, _ := doc.ContentHeight(); more <= ch {
		t.Errorf("two more lines, and the height went from %v to %v", ch, more)
	}
}

// The caret blinks by the window's clock, and shows again as it moves.
func TestRichTextCaretBlinks(t *testing.T) {
	tt, _ := richTester(t, NewDocument(Text{}))
	tt.Type("hello")
	shown := bytes.Clone(tt.Image().Pix)
	tt.Advance(blinkInterval)
	if bytes.Equal(tt.Image().Pix, shown) {
		t.Fatal("the caret still shows a blink on")
	}
	tt.Advance(blinkInterval)
	if !bytes.Equal(tt.Image().Pix, shown) {
		t.Fatal("the caret did not show again")
	}
	tt.Advance(blinkInterval)
	tt.Key(0, ui.KeyLeft)
	tt.Key(0, ui.KeyRight)
	if !bytes.Equal(tt.Image().Pix, shown) {
		t.Error("the caret does not show as it moved")
	}
	// Typing shows it a whole blink (each frame of the Tester moves its
	// clock on 16 ms).
	tt.Advance(blinkInterval)
	tt.Type("!")
	typed := bytes.Clone(tt.Image().Pix)
	tt.Advance(blinkInterval - 50*time.Millisecond)
	if !bytes.Equal(tt.Image().Pix, typed) {
		t.Error("the caret hid within a blink of typing")
	}
	tt.Advance(50 * time.Millisecond)
	if bytes.Equal(tt.Image().Pix, typed) {
		t.Error("the caret did not blink a blink after typing")
	}
}

// The caret stops blinking after blinkFor with no key or move, as a text
// input's does: it stays shown and the window sleeps, until a move starts
// the blink again.
func TestRichTextCaretStopsBlinkingWhenIdle(t *testing.T) {
	tt, _ := richTester(t, NewDocument(Text{}))
	tt.Type("hello")
	shown := bytes.Clone(tt.Image().Pix)
	tt.Advance(blinkFor + blinkInterval)
	if !bytes.Equal(tt.Image().Pix, shown) {
		t.Fatal("the caret does not stay shown once it stopped blinking")
	}
	from := tt.Stats().Frames
	tt.Advance(10 * time.Second)
	if n := tt.Stats().Frames - from; n != 0 {
		t.Fatalf("%d frames in 10 s of an idle editor: the caret still blinks", n)
	}
	tt.Key(0, ui.KeyLeft)
	tt.Key(0, ui.KeyRight)
	tt.Advance(blinkInterval)
	if bytes.Equal(tt.Image().Pix, shown) {
		t.Fatal("the caret does not blink again after it moved")
	}
}

// Between blinks no frame is asked for, and in a window drawn inactive,
// none at all: the caret hides and stays hidden.
func TestRichTextCaretSleeps(t *testing.T) {
	tt, _ := richTester(t, NewDocument(NewText("text")))
	tt.Key(0, ui.KeyLeft)
	// A move of the caret shows it.
	on := bytes.Clone(tt.Image().Pix)
	before := tt.Stats()
	tt.Advance(blinkInterval - 50*time.Millisecond)
	if n := tt.Stats().Painted - before.Painted; n != 0 {
		t.Fatalf("%d nodes painted between blinks", n)
	}
	before = tt.Stats()
	for range 10 {
		tt.Advance(blinkInterval)
	}
	if n := tt.Stats().Painted - before.Painted; n == 0 || n > 60 {
		t.Errorf("%d nodes painted over ten blinks", n)
	}
	tt.SetWindowActive(false)
	off := bytes.Clone(tt.Image().Pix)
	before = tt.Stats()
	for range 10 {
		tt.Advance(blinkInterval)
	}
	if n := tt.Stats().Painted - before.Painted; n != 0 {
		t.Errorf("%d nodes painted over ten blinks in an inactive window", n)
	}
	if bytes.Equal(on, off) {
		t.Error("the caret shows in an inactive window")
	}
	tt.SetWindowActive(true)
	if !bytes.Equal(tt.Image().Pix, on) {
		t.Error("the caret does not show as the window comes back")
	}
}

// The caret's paragraph paints again as the window is drawn inactive
// and active again, in a theme with no InactiveAccent, whose change of
// look repaints nothing else: the caret hides, and shows again.
func TestRichTextCaretFollowsWindowActive(t *testing.T) {
	doc := NewDocument(Text{})
	th := *ui.LightTheme()
	th.InactiveAccent = style.Color{}
	tt := ui.NewTester(func() {
		ui.Current().SetTheme(&th)
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Editor(doc)
		})
	}, 500, 400)
	focusEditor(t, tt)
	tt.Type("hello")
	on := bytes.Clone(tt.Image().Pix)
	tt.Advance(blinkInterval)
	if bytes.Equal(tt.Image().Pix, on) {
		t.Fatal("the caret does not blink")
	}
	hidden := bytes.Clone(tt.Image().Pix)
	tt.Advance(blinkInterval)
	if !bytes.Equal(tt.Image().Pix, on) {
		t.Fatal("the caret did not show again")
	}
	before := tt.Stats()
	tt.SetWindowActive(false)
	if n := tt.Stats().Painted - before.Painted; n == 0 {
		t.Error("no paragraph painted as the window was drawn inactive")
	}
	if !bytes.Equal(tt.Image().Pix, hidden) {
		t.Error("the caret shows in an inactive window")
	}
	tt.SetWindowActive(true)
	if !bytes.Equal(tt.Image().Pix, on) {
		t.Error("the caret does not show as the window is drawn active again")
	}
}

// A drag selecting past the bottom of the editor scrolls it, faster the
// further out, extending the selection, and stops at the end of the text
// or as the pointer comes back.
func TestDragScrollsPastTheEdges(t *testing.T) {
	doc := longDoc(100)
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(50, 0)).Children(func() {
			Editor(doc)
		})
	}, 300, 400)
	tt.Frame()
	start := ui.Point{X: 20, Y: 70}
	tt.Press(start, 0)
	tt.MoveTo(ui.Point{X: 100, Y: 340})
	_, z0 := doc.Selection()
	top0 := doc.VisibleParagraphs()[0].Index
	// Past the bottom, held still.
	tt.MoveTo(ui.Point{X: 100, Y: 370})
	steps(tt, 200*time.Millisecond)
	_, z1 := doc.Selection()
	if top := doc.VisibleParagraphs()[0].Index; top <= top0 || z1 <= z0 {
		t.Fatalf("held past the bottom: the top paragraph went from %d to %d, the selection's end from %d to %d", top0, top, z0, z1)
	}
	// Further out, faster.
	slow := doc.VisibleParagraphs()[0].Index - top0
	mark := doc.VisibleParagraphs()[0].Index
	tt.MoveTo(ui.Point{X: 100, Y: 399})
	steps(tt, 200*time.Millisecond)
	if fast := doc.VisibleParagraphs()[0].Index - mark; fast <= slow {
		t.Errorf("further out it scrolled %d paragraphs, %d nearer", fast, slow)
	}
	// Back inside, it stops.
	tt.MoveTo(ui.Point{X: 100, Y: 200})
	tt.Frame()
	still := doc.VisibleParagraphs()[0].Index
	steps(tt, 200*time.Millisecond)
	if doc.VisibleParagraphs()[0].Index != still {
		t.Error("it kept scrolling with the pointer back inside")
	}
	// To the end, where the timer stops.
	tt.MoveTo(ui.Point{X: 100, Y: 399})
	steps(tt, 20*time.Second)
	if _, z := doc.Selection(); z < doc.Text().paraStart(99) {
		t.Errorf("at the end, the selection ends at %d, before the last paragraph", z)
	}
	before := tt.Stats()
	steps(tt, time.Second)
	if n := tt.Stats().Painted - before.Painted; n != 0 {
		t.Errorf("%d nodes painted in a second at the end of the text", n)
	}
	tt.Release(ui.Point{X: 100, Y: 399})
	// Up past the top.
	b := doc.VisibleParagraphs()
	tt.Press(ui.Point{X: 20, Y: 300}, 0)
	tt.MoveTo(ui.Point{X: 20, Y: 10})
	steps(tt, 500*time.Millisecond)
	if after := doc.VisibleParagraphs(); after[0].Index >= b[0].Index {
		t.Errorf("past the top, the top paragraph went from %d to %d", b[0].Index, after[0].Index)
	}
	tt.Release(ui.Point{X: 20, Y: 10})
}

// steps advances the Tester's clock by d in frames, as a window's run.
func steps(tt *ui.Tester, d time.Duration) {
	for ; d > 0; d -= 16 * time.Millisecond {
		tt.Frame()
	}
}

// Assistive technology reads the editor's text, its selection, and the
// formats of its runs.
func TestAccessTextRuns(t *testing.T) {
	doc := NewDocument(TextOf(
		Paragraph{Style: ParagraphStyle{Heading: 1}, Runs: []Run{{Text: "Title"}}},
		Paragraph{Runs: []Run{{Text: "Some "}, {Text: "bold", Attributes: Attributes{Weight: 700}}, {Text: " and "},
			{Text: "a link", Attributes: Attributes{Link: "https://go.dev"}}, {Text: "."}}},
	))
	tt, _ := editorTester(t, doc, 400, 300)
	tt.UseScreenReader()
	doc.SetSelection(6, 10)
	tt.Frame()
	var n *platform.AccessNode
	for i := range uihook.AccessTree(tt).Nodes {
		if a := &uihook.AccessTree(tt).Nodes[i]; a.Role == ui.RoleTextField {
			n = a
		}
	}
	if n == nil {
		t.Fatal("no text field")
	}
	if n.Value != "Title\nSome bold and a link." || n.SelStart != 6 || n.SelEnd != 10 {
		t.Fatalf("value %q, selection %d to %d", n.Value, n.SelStart, n.SelEnd)
	}
	var heading, bold, link *platform.AccessTextRun
	for k := range n.TextRuns {
		r := &n.TextRuns[k]
		switch {
		case r.Heading == 1:
			heading = r
		case r.Weight == 700:
			bold = r
		case r.Link != "":
			link = r
		}
	}
	if heading == nil || heading.Start != 0 || heading.End != 5 {
		t.Errorf("the heading's run %+v", heading)
	}
	if bold == nil || bold.Start != 11 || bold.End != 15 {
		t.Errorf("the bold run %+v", bold)
	}
	if link == nil || link.Start != 20 || link.End != 26 || link.Link != "https://go.dev" || !link.Underline {
		t.Errorf("the link's run %+v", link)
	}
	for _, r := range n.TextRuns {
		if r.Start >= 5 && r.End <= 11 || r.Start == 15 && r.End == 20 {
			t.Errorf("plain text has a run %+v", r)
		}
	}
	// Typing tells the new text.
	doc.SetSelection(5, 5)
	doc.InsertText("!")
	tt.Frame()
	for _, a := range uihook.AccessTree(tt).Nodes {
		if a.Role == ui.RoleTextField && a.Value != "Title!\nSome bold and a link." {
			t.Errorf("after typing, the value is %q", a.Value)
		}
	}
}

// A block that asks for it is made whether it is in view or not, and the
// text keeps its place as its element changes height out of view.
func TestBlockKeptOutOfView(t *testing.T) {
	made := 0
	height := ui.NewSignal[float32](40)
	at := &Attachment{Name: "Card", KeepBuilt: true, Element: func(width float32) ui.Element {
		made++
		return ui.Box().Style(style.Dynamic(func() style.Attr { return style.Height(height.Get()) })).Label("Card")
	}}
	paras := []Paragraph{para("Before"), {Runs: []Run{{Text: string(ObjectReplacement), Attributes: Attributes{Attachment: at}}}}}
	for range 300 {
		paras = append(paras, para("more"))
	}
	doc := NewDocument(TextOf(paras...))
	tt := blockTester(t, doc)
	if made != 1 {
		t.Fatalf("the element made %d times", made)
	}
	// Scrolled away, it is kept.
	for range 5 {
		doc.ScrollBy(1000)
		tt.Frame()
	}
	if _, ok := tt.Find("Card"); !ok || made != 1 {
		t.Fatalf("scrolled away, the card is not kept: made %d times", made)
	}
	before := doc.VisibleParagraphs()
	height.Set(80)
	tt.Frame()
	after := doc.VisibleParagraphs()
	if len(before) == 0 || len(after) == 0 || after[0].Index != before[0].Index || after[0].Top != before[0].Top {
		t.Fatalf("the element grew out of view and the text moved: %+v, then %+v", before[0], after[0])
	}
	// Back at the top, it is where it was, at its new height.
	for range 5 {
		doc.ScrollBy(-1e9)
		tt.Frame()
	}
	if made != 1 {
		t.Errorf("the element made %d times", made)
	}
	b := doc.VisibleParagraphs()
	if len(b) < 3 || b[2].Top-b[1].Top < 80 {
		t.Errorf("at the top, the card is %v high: %+v", b[2].Top-b[1].Top, b)
	}
}

// Without KeepBuilt, an element out of view goes.
func TestBlockNotKept(t *testing.T) {
	doc, made := blockDoc(func(width float32) ui.Element { return ui.Box().Style(style.Height(40)).Label("Card") })
	doc.SetSelection(doc.Text().Len(), doc.Text().Len())
	doc.InsertText(strings.Repeat("\nmore", 300))
	tt := blockTester(t, doc)
	for range 5 {
		doc.ScrollBy(1000)
		tt.Frame()
	}
	if _, ok := tt.Find("Card"); ok || *made != 1 {
		t.Errorf("scrolled away, the card is kept: made %d times", *made)
	}
}
