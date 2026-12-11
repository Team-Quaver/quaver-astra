package richtext

import (
	"bytes"
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The pre-1.0 tests of the editor's pointer, keys, caret and scrolling.

// pt is a point.
func pt(x, y float32) ui.Point { return ui.Point{X: x, Y: y} }

// Attachments that are links open on a click anywhere in their box, with
// a hand over them, editable or read-only; a press outside them, or a
// drag, opens nothing.
func TestAttachmentLinkBounds(t *testing.T) {
	for _, readOnly := range []bool{false, true} {
		var boxes [2]ui.Rect
		var opened []string
		tx := NewText("before ")
		for i, link := range []string{"first", "second"} {
			tx = tx.Append(string(ObjectReplacement), Attributes{Link: link, Attachment: &Attachment{
				Name: link, Width: 120, Height: 24,
				Draw: func(_ *ui.Painter, r ui.Rect) { boxes[i] = r },
			}})
		}
		tx = tx.Append(" after", Attributes{})
		doc := NewDocument(tx)
		tt, _ := editorTester(t, doc, 500, 200, EditorOptions{ReadOnly: readOnly, OnLink: func(s string) { opened = append(opened, s) }})
		tt.Frame()
		for i, box := range boxes {
			for _, dx := range []float32{1, 20, 60, 119} {
				tt.Advance(time.Second)
				p := pt(box.X+dx, box.Y+box.H/2)
				tt.MoveTo(p)
				if tt.Cursor() != style.CursorPointer {
					t.Fatalf("read-only %v: attachment %d at %v has no hand over it", readOnly, i, dx)
				}
				tt.ClickAt(p)
				if want := []string{"first", "second"}[i]; len(opened) != 1 || opened[0] != want {
					t.Fatalf("read-only %v: attachment %d at %v opened %v", readOnly, i, dx, opened)
				}
				opened = nil
			}
		}
		for _, p := range []ui.Point{
			pt(boxes[0].X-1, boxes[0].Y+12),
			pt(boxes[1].X+121, boxes[1].Y+12),
			pt(boxes[0].X+100, boxes[0].Y+30),
		} {
			tt.Advance(time.Second)
			tt.ClickAt(p)
			if len(opened) != 0 {
				t.Fatalf("read-only %v: a click outside the attachments at %+v opened %v", readOnly, p, opened)
			}
		}
		box := boxes[0]
		tt.Advance(time.Second)
		tt.Press(pt(box.X+4, box.Y+12), 0)
		tt.MoveTo(pt(box.X+116, box.Y+12))
		tt.Release(pt(box.X+116, box.Y+12))
		if a, z := doc.Selection(); len(opened) != 0 || min(a, z) != 7 || max(a, z) != 8 {
			t.Fatalf("read-only %v: a drag over the attachment opened %v, selected %d…%d", readOnly, opened, a, z)
		}
		if doc.Text().PlainText() != tx.PlainText() {
			t.Fatal("the pointer changed the text")
		}
	}
}

// HideMarker leaves the markers it names unpainted, the task's box here,
// and paints the others, the bullet; it is asked about lists alone.
func TestHideMarker(t *testing.T) {
	tx := TextOf(
		Paragraph{Style: ParagraphStyle{List: Tasks}, Runs: []Run{{Text: "a"}}},
		Paragraph{Style: ParagraphStyle{List: Bullets}, Runs: []Run{{Text: "b"}}},
		Paragraph{Runs: []Run{{Text: "c"}}},
	)
	var asked []ListKind
	shot := func(hide bool) (*image.RGBA, []ParagraphBox) {
		doc := NewDocument(tx)
		var o EditorOptions
		if hide {
			o.HideMarker = func(st ParagraphStyle) bool {
				asked = append(asked, st.List)
				return st.List == Tasks
			}
		}
		tt, _ := editorTester(t, doc, 300, 200, o)
		tt.Frame()
		return tt.Image(), doc.VisibleParagraphs()
	}
	shown, boxes := shot(false)
	hidden, _ := shot(true)
	marks := func(img *image.RGBA, b ParagraphBox) []byte {
		s := img.Bounds().Dx() / 300
		return img.Pix[int(b.Top)*s*img.Stride : int(b.Top+b.Height)*s*img.Stride]
	}
	if bytes.Equal(marks(shown, boxes[0]), marks(hidden, boxes[0])) {
		t.Error("the task's box is painted")
	}
	if !bytes.Equal(marks(shown, boxes[1]), marks(hidden, boxes[1])) {
		t.Error("the bullet is not painted as it was")
	}
	if !slices.Contains(asked, Tasks) || !slices.Contains(asked, Bullets) || slices.Contains(asked, NoList) {
		t.Errorf("HideMarker was asked about %v", asked)
	}
}

// Left and Right go through an offset with two places for the caret, the
// edge of a run padded (code within text here) or a line wrapped within a
// word, in two steps, and leave the paragraph only past its start or end.
func TestRichTextArrowsThroughTwoPlaces(t *testing.T) {
	doc := NewDocument(TextOf(
		Paragraph{Runs: []Run{{Text: "one"}}},
		Paragraph{Runs: []Run{{Text: "say "}, {Text: "ok", Attributes: Attributes{Code: true}}, {Text: " now"}}},
		Paragraph{Runs: []Run{{Text: strings.Repeat("会议", 40)}}},
		Paragraph{Runs: []Run{{Text: "three"}}},
	))
	tt, _ := editorTester(t, doc, 300, 400, EditorOptions{Spans: func(_ int, _ ParagraphStyle, spans []ui.Span) []ui.Span {
		for i := range spans {
			if style.Resolve(spans[i].Style).Background().IsSet() {
				spans[i].Style = style.Of(spans[i].Style, style.Padding(0, 4))
			}
		}
		return spans
	}})
	focusEditor(t, tt)
	walk := func(from int, key ui.Key, n int) []int {
		doc.SetSelection(from, from)
		tt.Frame()
		var at []int
		for range n {
			tt.Key(0, key)
			_, c := doc.Selection()
			at = append(at, c)
		}
		return at
	}
	// "say " is 4..8, "ok" 8..10, " now" 10..14.
	if got, want := walk(4, ui.KeyRight, 13), []int{5, 6, 7, 8, 8, 9, 10, 10, 11, 12, 13, 14, 15}; !slices.Equal(got, want) {
		t.Errorf("Right through the code: %v, want %v", got, want)
	}
	if got, want := walk(14, ui.KeyLeft, 13), []int{13, 12, 11, 10, 10, 9, 8, 8, 7, 6, 5, 4, 3}; !slices.Equal(got, want) {
		t.Errorf("Left through the code: %v, want %v", got, want)
	}
	// The wrapped paragraph is 15..95: each offset in turn, a wrap's twice.
	for _, key := range []ui.Key{ui.KeyRight, ui.KeyLeft} {
		from, dir, past := 15, 1, 96
		if key == ui.KeyLeft {
			from, dir, past = 95, -1, 14
		}
		at := walk(from, key, 120)
		last, twice := from, 0
		for _, c := range at {
			if c == past {
				break
			}
			if c == last {
				twice++
			} else if c != last+dir {
				t.Fatalf("%v through the wrapped paragraph went from %d to %d: %v", key, last, c, at)
			}
			last = c
		}
		if last != from+dir*80 || twice == 0 {
			t.Errorf("%v through the wrapped paragraph: %v", key, at)
		}
	}
}

// The caret before a paragraph laid out right to left shows inside the
// box, on its right edge, where the clip would not cut it away.
func TestRichTextCaretShowsAtTheRight(t *testing.T) {
	doc := NewDocument(NewText("שלום"))
	doc.SetSelection(0, 0)
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Padding(20)).Children(func() {
			EditorBase(doc).Style(style.Width(200), style.Height(60))
		})
	}, 260, 120)
	focusEditor(t, tt)
	on := bytes.Clone(tt.Image().Pix)
	tt.Advance(530 * time.Millisecond)
	off := tt.Image()
	s := off.Bounds().Dx() / 260
	blinked := -1
	for i := range on {
		if on[i] != off.Pix[i] {
			blinked = max(blinked, (i%off.Stride)/4/s)
		}
	}
	if blinked < 0 {
		t.Fatal("no caret blinks")
	}
	if blinked >= 220 || blinked < 216 {
		t.Errorf("the caret blinks at column %d, not at the right of the editor (20 to 220)", blinked)
	}
}

// findCursor returns where in the window's top left the pointer takes
// the shape c.
func findCursor(tt *ui.Tester, c style.CursorShape) (ui.Point, bool) {
	for y := float32(2); y < 80; y += 2 {
		for x := float32(0); x < 200; x += 2 {
			if tt.MoveTo(pt(x, y)); tt.Cursor() == c {
				return pt(x, y), true
			}
		}
	}
	return ui.Point{}, false
}

// The pointer is an arrow over a task's box, which a click checks, an
// I-beam over text and a hand over links.
func TestRichTextCursor(t *testing.T) {
	doc := NewDocument(TextOf(
		Paragraph{Runs: []Run{{Text: "milk"}}, Style: ParagraphStyle{List: Tasks}},
		Paragraph{Runs: []Run{{Text: "see "}, {Text: "the site", Attributes: Attributes{Link: "https://example.com"}}}},
	))
	tt, _ := richTester(t, doc)
	p, ok := findCursor(tt, style.CursorDefault)
	if !ok {
		t.Fatal("no arrow over the task's box")
	}
	tt.ClickAt(p)
	if !doc.Text().ParagraphStyleAt(0).Checked {
		t.Fatal("a click where the arrow shows doesn't check the task")
	}
	tt.MoveTo(pt(p.X+60, p.Y))
	if got := tt.Cursor(); got != style.CursorText {
		t.Errorf("over the task's text the pointer is %v, want an I-beam", got)
	}
	if _, ok := findCursor(tt, style.CursorPointer); !ok {
		t.Error("no hand over the link")
	}
}

// Up and Down after an on-screen keyboard moved the caret go from where
// it put it, not from the column a vertical move remembered before.
func TestRichTextKeyboardSelectionForgetsColumn(t *testing.T) {
	doc := NewDocument(NewText("aaaaaa\naaaaaa\naaaaaa"))
	tt, _ := richTester(t, doc)
	doc.SetSelection(0, 0)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	if a, c := doc.Selection(); a != 7 || c != 7 {
		t.Fatalf("Down from 0 went to %d…%d, want 7", a, c)
	}
	set, ok := client(t, tt).(platform.TextSelectionSetter)
	if !ok {
		t.Fatal("the editor's selection can't be moved by a keyboard")
	}
	set.SetTextSelection(platform.TextRange{Start: 12, End: 12})
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	if a, c := doc.Selection(); a != 19 || c != 19 {
		t.Errorf("Down after the keyboard put the caret at 12 went to %d…%d, want 19", a, c)
	}
}

// A press on a link the system cancels opens nothing: a link opens only
// for a click.
func TestRichTextLinkCanceledPress(t *testing.T) {
	doc := NewDocument(TextOf(Paragraph{Runs: []Run{{Text: "site", Attributes: Attributes{Link: "https://example.com"}}}}))
	tt, _ := richTester(t, doc)
	p, ok := findCursor(tt, style.CursorPointer)
	if !ok {
		t.Fatal("no link under the pointer")
	}
	tt.FingerDown(p)
	tt.FingerCancel()
	if got := tt.OpenedURLs(); len(got) != 0 {
		t.Fatalf("a canceled press opened %q", got)
	}
	tt.Advance(time.Second)
	tt.ClickAt(p)
	if got := tt.OpenedURLs(); !slices.Equal(got, []string{"https://example.com"}) {
		t.Errorf("a click opened %q", got)
	}
}

// A click in the margin away from a task's box doesn't check it.
func TestRichTextTaskBoxOnly(t *testing.T) {
	doc := NewDocument(TextOf(Paragraph{Runs: []Run{{Text: "todo"}}, Style: ParagraphStyle{List: Tasks}}))
	tt, _ := richTester(t, doc)
	for x := float32(0); x < 40; x += 2 {
		tt.ClickAt(pt(x, 300))
		tt.Advance(time.Second)
	}
	if doc.Text().ParagraphStyleAt(0).Checked {
		t.Fatal("a click below the task checked it")
	}
}

// Up and Down go to the line above and below however much room there is
// between them, a heading's margin or Space, though it is over half a
// line: the caret never stays where it was.
func TestRichTextVerticalPastRoom(t *testing.T) {
	doc := NewDocument(NewText("one\ntwo\nthree"))
	theme := &Theme{Headings: [6]HeadingStyle{{Size: 1.5, Top: 2}}}
	tt, _ := editorTester(t, doc, 500, 400, EditorOptions{Theme: theme, Space: func(p int) float32 {
		if p == 1 {
			return 40
		}
		return 0
	}})
	focusEditor(t, tt)
	doc.SetSelection(5, 5) // in "two"
	tt.Frame()
	for _, step := range []struct {
		key  ui.Key
		para int
	}{{ui.KeyUp, 0}, {ui.KeyDown, 1}, {ui.KeyDown, 2}, {ui.KeyUp, 1}} {
		tt.Key(0, step.key)
		if _, c := doc.Selection(); doc.Text().paraAt(c) != step.para {
			t.Fatalf("past Space: %v to %d, want paragraph %d", step.key, c, step.para)
		}
	}
	doc.SetSelection(9, 9) // in "three"
	doc.SetHeading(1)
	tt.Frame()
	tt.Key(0, ui.KeyUp)
	if _, c := doc.Selection(); doc.Text().paraAt(c) != 1 {
		t.Errorf("Up from a heading with a wide margin went to %d, want paragraph 1", c)
	}
}

// The scroll bar's thumb shows while the pointer is over the editor, as
// a scroll container's does, and not otherwise.
func TestScrollbarOnHover(t *testing.T) {
	doc := NewDocument(NewText(strings.Repeat("line\n", 200)))
	tt, _ := editorTester(t, doc, 500, 400)
	thumb := func() bool {
		img := tt.Image()
		s := img.Bounds().Dx() / 500
		for y := 10 * s; y < 390*s; y++ {
			if img.RGBAAt(494*s, y) != img.RGBAAt(480*s, y) {
				return true
			}
		}
		return false
	}
	tt.MoveTo(pt(-10, -10))
	tt.Advance(2 * time.Second)
	if thumb() {
		t.Fatal("the thumb shows with the pointer away")
	}
	tt.MoveTo(pt(250, 200))
	tt.Advance(time.Second)
	if !thumb() {
		t.Fatal("the thumb doesn't show with the pointer over the editor")
	}
	tt.MoveTo(pt(-10, -10))
	tt.Advance(3 * time.Second)
	if thumb() {
		t.Error("the thumb stayed as the pointer left")
	}
}

// tallText returns a text of n paragraphs with letters of two bytes, and
// the rune each starts at.
func tallText(n int) (Text, []int) {
	var b strings.Builder
	var starts []int
	at := 0
	for i := range n {
		line := fmt.Sprintf("paragraph %d: çok güzel, %s", i, strings.Repeat("é", i%7))
		starts = append(starts, at)
		at += utf8.RuneCountInString(line) + 1
		b.WriteString(line + "\n")
	}
	return NewText(strings.TrimSuffix(b.String(), "\n")), starts
}

// An editor as tall as its text, in a scroll container (a page that
// scrolls as a whole), gives each paragraph's box with the rune it
// starts at, and paints the paragraphs the container shows when it is
// scrolled down the text.
func TestTallEditorInScroll(t *testing.T) {
	tx, starts := tallText(300)
	doc := NewDocument(tx)
	tt := ui.NewTester(func() {
		ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Editor(doc, EditorOptions{NoScrollbar: true}).Style(style.Width(style.Fill), style.Height(300*40))
		})
	}, 500, 400)
	boxes := doc.VisibleParagraphs()
	if len(boxes) != len(starts) {
		t.Fatalf("%d boxes in an editor as tall as its %d paragraphs", len(boxes), len(starts))
	}
	slices.SortFunc(boxes, func(a, b ParagraphBox) int { return a.Index - b.Index })
	for i, bx := range boxes {
		if bx.Index != i || bx.Start != starts[i] {
			t.Fatalf("box %d: paragraph %d at rune %d, want %d", i, bx.Index, bx.Start, starts[i])
		}
	}
	tt.Scroll(pt(250, 200), 0, 2000)
	tt.Advance(time.Second)
	img := tt.Image()
	s := img.Bounds().Dx() / 500
	ground := img.RGBAAt(498*s, 2*s)
	ink := 0
	for y := 0; y < 400*s; y += 2 {
		for x := 0; x < 300*s; x += 2 {
			if img.RGBAAt(x, y) != ground {
				ink++
			}
		}
	}
	if ink < 2000 {
		t.Errorf("scrolled down the text, the view shows no text (%d marked pixels)", ink)
	}
}

// An editor of a long text lays out again only the paragraphs it shows
// when the window's theme changes, keeping its height, and an editor of
// it made anew in a larger font lays out only those it shows, its
// height, ContentHeight, following.
func TestTallEditorNewLook(t *testing.T) {
	paras := make([]Paragraph, 3000)
	for i := range paras {
		paras[i] = para(fmt.Sprintf("Paragraph %d, long enough to wrap in a window this narrow at times.", i))
	}
	doc := NewDocument(TextOf(paras...))
	var ed *editor
	madeEditor = func(e *editor) { ed = e }
	t.Cleanup(func() { madeEditor = nil })
	size := ui.NewSignal[float32](14)
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Dynamic(func() {
				Editor(doc, EditorOptions{FontSize: size.Get()})
			})
		})
	}, 500, 400)
	tall, _ := doc.ContentHeight()
	shows := func(what string, laid int) {
		t.Helper()
		if n := ed.stats.laid - laid; n > 100 {
			t.Fatalf("%s: %d paragraphs laid out", what, n)
		}
	}
	laid := ed.stats.laid
	tt.SetDark(true)
	shows("another theme", laid)
	if h, _ := doc.ContentHeight(); h != tall {
		t.Errorf("another theme: %v tall, was %v", h, tall)
	}
	first := ed
	size.Set(21)
	tt.Frame()
	if ed == first {
		t.Fatal("the editor was not made anew")
	}
	shows("an editor made anew in a larger font", 0)
	if h, _ := doc.ContentHeight(); h < tall*1.3 {
		t.Errorf("a larger font: %v tall, was %v", h, tall)
	}
	laid = ed.stats.laid
	tt.Scroll(pt(250, 200), 0, 20000)
	tt.Advance(time.Second)
	if b := doc.VisibleParagraphs(); len(b) == 0 || b[0].Index < 100 {
		t.Fatalf("scrolled down, the editor shows %+v", b)
	}
	shows("scrolled down", laid)
}

// A document shown in two editors of other widths: each lays out its own
// paragraphs, and the frames settle.
func TestVisibleParagraphsPerEditor(t *testing.T) {
	doc := NewDocument(NewText(strings.Repeat("a word or two, again and again, to wrap at a narrow width; ", 6) + "\nsecond\nthird"))
	var eds []*editor
	madeEditor = func(e *editor) { eds = append(eds, e) }
	t.Cleanup(func() { madeEditor = nil })
	tt := ui.NewTester(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			EditorBase(doc).Style(style.Width(600), style.Height(400))
			EditorBase(doc).Style(style.Width(150), style.Height(400))
		})
	}, 800, 400)
	if len(eds) != 2 {
		t.Fatalf("%d editors made", len(eds))
	}
	wide, narrow := eds[0].view(0, eds[0].width), eds[1].view(0, eds[1].width)
	if narrow.h <= wide.h {
		t.Errorf("the narrow editor's first paragraph is %v high, the wide one's %v", narrow.h, wide.h)
	}
	before := tt.Stats()
	tt.Frame()
	if d := tt.Stats(); d.Painted != before.Painted || d.Arranged != before.Arranged {
		t.Errorf("the frames do not settle: %+v, then %+v", before, d)
	}
}

// An outer OnPointer attached to Editor or EditorBase composes with
// presses and drags over its paragraphs while keeping editing and
// interactive block attachments working.
func TestEditorOuterOnPointerComposesWithParagraphs(t *testing.T) {
	clicks := 0
	doc, _ := blockDoc(func(width float32) ui.Element {
		return ui.Button("inside").OnClick(func() { clicks++ })
	})
	var kinds []ui.PointerEventKind
	var edEl ui.Element
	tt := ui.NewTester(func() {
		edEl = EditorBase(doc).Style(style.Width(300), style.Height(200)).OnPointer(func(ev ui.PointerEvent) {
			kinds = append(kinds, ev.Kind)
		})
	}, 300, 200)
	boxes := doc.VisibleParagraphs()
	if len(boxes) < 1 {
		t.Fatal("no paragraph boxes")
	}
	slices.SortFunc(boxes, func(a, b ParagraphBox) int { return a.Index - b.Index })
	b := edEl.Bounds()
	y := b.Y + boxes[0].Top + boxes[0].Height/2
	p0 := pt(b.X+4, y)
	p1 := pt(b.X+120, y)
	tt.Press(p0, 0)
	tt.MoveTo(p1)
	tt.Release(p1)
	want := []ui.PointerEventKind{ui.PointerPress, ui.PointerMove, ui.PointerRelease}
	if !slices.Equal(kinds, want) {
		t.Errorf("outer OnPointer saw %v, want %v", kinds, want)
	}
	if a, z := doc.Selection(); a == z {
		t.Errorf("dragging across paragraph did not select text: %d..%d", a, z)
	}
	if err := tt.Click("inside"); err != nil {
		t.Fatal(err)
	}
	if clicks != 1 {
		t.Errorf("block attachment button clicks = %d, want 1", clicks)
	}
}
