package richtext

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// blockDoc returns a document with a card between two paragraphs, and the
// number of times the card's element was made.
func blockDoc(build func(width float32) ui.Element) (*Document, *int) {
	made := new(int)
	at := &Attachment{Name: "Card", Element: func(width float32) ui.Element {
		*made++
		return build(width)
	}}
	doc := NewDocument(TextOf(
		para("Before"),
		Paragraph{Runs: []Run{{Text: string(ObjectReplacement), Attributes: Attributes{Attachment: at}}}},
		para("After"),
	))
	return doc, made
}

// blockTester shows an editor of doc with the focus.
func blockTester(t *testing.T, doc *Document, opts ...EditorOptions) *ui.Tester {
	t.Helper()
	tt, _ := editorTester(t, doc, 500, 400, opts...)
	focusEditor(t, tt)
	return tt
}

// A block's element is made for the text's width, the first layout's
// too.
func TestBlockElementTakesTheTextsWidth(t *testing.T) {
	var widths []float32
	at := &Attachment{Name: "Card", Element: func(width float32) ui.Element {
		widths = append(widths, width)
		return ui.Box().Style(style.Height(40)).Label("Card")
	}}
	// The block first: no paragraph of text is laid out before it.
	doc := NewDocument(TextOf(
		Paragraph{Runs: []Run{{Text: string(ObjectReplacement), Attributes: Attributes{Attachment: at}}}},
		para("After"),
	))
	tt := blockTester(t, doc)
	r, ok := tt.Find("Card")
	if !ok || len(widths) != 1 || widths[0] <= 100 || widths[0] != r.W {
		t.Fatalf("made for %v, as wide as %v (%v)", widths, r.W, ok)
	}
}

// The element of a block is made where its paragraph is, once, and the
// text below it is below it.
func TestBlockElementIsPlaced(t *testing.T) {
	doc, made := blockDoc(func(width float32) ui.Element {
		return ui.Box().Style(style.Height(40), style.Background(style.RGB(200, 200, 200))).Label("Card")
	})
	tt := blockTester(t, doc)
	r, ok := tt.Find("Card")
	if !ok || r.W <= 100 || r.H != 40 {
		t.Fatalf("the element of the block is %v (%v)", r, ok)
	}
	boxes := doc.VisibleParagraphs()
	if len(boxes) != 3 || boxes[1].Height != 40 || boxes[2].Top < boxes[1].Top+40 {
		t.Fatalf("the paragraphs are at %+v", boxes)
	}
	// Typing around it keeps it as it is.
	doc.SetSelection(6, 6)
	tt.Frame()
	tt.Type("!")
	n := doc.Text().Len()
	doc.SetSelection(n, n)
	tt.Frame()
	tt.Type("?")
	if *made != 1 {
		t.Errorf("the element was made %d times", *made)
	}
}

// The text below a block moves as its element grows.
func TestBlockHeightFollowsTheElement(t *testing.T) {
	height := ui.NewSignal(float32(40))
	doc, _ := blockDoc(func(width float32) ui.Element {
		return ui.Box().Style(style.Dynamic(func() style.Attr { return style.Height(height.Get()) })).Label("Card")
	})
	tt := blockTester(t, doc)
	height.Set(80)
	tt.Frame()
	boxes := doc.VisibleParagraphs()
	if boxes[1].Height != 80 || boxes[2].Top < boxes[1].Top+80 {
		t.Fatalf("after the card grew to 80: %+v", boxes)
	}
}

// A press on the element of a block goes to it, and one on the room
// beside it puts the caret by the attachment.
func TestBlockElementTakesPress(t *testing.T) {
	clicks := 0
	doc, _ := blockDoc(func(width float32) ui.Element {
		return ui.Row().Style(style.Height(40)).Children(func() {
			ui.Button("Press me").OnClick(func() { clicks++ })
		})
	})
	tt := blockTester(t, doc)
	if err := tt.Click("Press me"); err != nil {
		t.Fatal(err)
	}
	if clicks != 1 {
		t.Fatalf("clicked %d times", clicks)
	}
	r, _ := tt.Find("Press me")
	tt.ClickAt(ui.Point{X: 400, Y: r.Y + r.H/2})
	if _, caret := doc.Selection(); caret != 8 {
		t.Fatalf("the caret is at %d, after the attachment at 7", caret)
	}
}

// Enter with the caret on the attachment gives the element of the block
// the focus, and Escape brings it back to the text, where the keys typed
// in the element do nothing.
func TestBlockFocusRoundTrip(t *testing.T) {
	var card ui.Element
	doc, _ := blockDoc(func(width float32) ui.Element {
		card = ui.Box().Style(style.Height(40)).Focusable().Label("Card")
		return card
	})
	tt := blockTester(t, doc)
	doc.SetSelection(7, 7)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	if !card.Focused() {
		t.Fatal("the element of the block does not have the focus")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	if got := doc.Text().Len(); got != 14 {
		t.Fatalf("keys in the card changed the text to %q", doc.Text().String())
	}
	tt.Key(0, ui.KeyEscape)
	if card.Focused() || !tt.Focused("Rich text") {
		t.Fatal("Escape left the focus in the card")
	}
	if _, caret := doc.Selection(); caret != 7 {
		t.Fatalf("the caret is at %d, the attachment is at 7", caret)
	}
}

// The elements of blocks out of view are not made: a document of many
// cards makes those in view alone, and makes the others as they come into
// view.
func TestBlocksInViewAreMade(t *testing.T) {
	made := 0
	var paras []Paragraph
	for i := range 200 {
		at := &Attachment{Name: "Card", Element: func(width float32) ui.Element {
			made++
			return ui.Box().Style(style.Height(60)).Label(fmt.Sprint("Card ", i))
		}}
		paras = append(paras, para(fmt.Sprint("Paragraph ", i)),
			Paragraph{Runs: []Run{{Text: string(ObjectReplacement), Attributes: Attributes{Attachment: at}}}})
	}
	doc := NewDocument(TextOf(paras...))
	tt := blockTester(t, doc)
	if made == 0 || made > 12 {
		t.Fatalf("%d cards of 200 made in a view of 400 DIPs", made)
	}
	before := made
	tt.Scroll(ui.Point{X: 250, Y: 200}, 0, 200)
	if made <= before || made > before+6 {
		t.Fatalf("a scroll of 200 DIPs made %d cards", made-before)
	}
}

// cardParagraphs returns n paragraphs of a card each, 40 DIPs high,
// labeled "Card i", counting the cards made in built and those that
// went in dropped.
func cardParagraphs(n int, built, dropped *int) []Paragraph {
	paras := make([]Paragraph, 0, n)
	for i := range n {
		paras = append(paras, Paragraph{Runs: []Run{{Text: string(ObjectReplacement), Attributes: Attributes{Attachment: &Attachment{
			Name: "Card",
			Element: func(width float32) ui.Element {
				*built++
				ui.OnCleanup(func() { *dropped++ })
				return ui.Box().Style(style.Height(40)).Label(fmt.Sprint("Card ", i))
			},
		}}}}})
	}
	return paras
}

// An editor as tall as its text, in a scroll container, makes the blocks
// the container's clip shows, not all of them: the List of its rows
// windows by what shows of it, not by its own box alone.
func TestBlockClippedToTheClip(t *testing.T) {
	const cards = 40
	built, dropped := 0, 0
	doc := NewDocument(TextOf(cardParagraphs(cards, &built, &dropped)...))
	tt := ui.NewTester(func() {
		ui.ScrollView().Style(style.Height(200), style.Width(style.Fill)).Children(func() {
			Editor(doc).Style(style.Height(2000))
		})
	}, 500, 400)
	tt.Frame()
	if built == 0 {
		t.Fatal("no card is built")
	}
	if built*2 > cards {
		t.Fatalf("%d cards are built of %d, the clip shows a few", built, cards)
	}
}

// clipScroller shows doc in an editor as tall as its text, narrower than
// the scroll container 300 DIPs high around it, and returns the
// container's state and step, which scrolls it by dy with the wheel beside
// the editor and fails the test if a card that showed before and after
// moved by other than the container did, or more than three screens of
// cards and a few are made.
func clipScroller(t *testing.T, doc *Document, cards int, built, dropped *int) (*ui.ScrollState, func(dy float32)) {
	scroll := ui.NewScrollState()
	tt := ui.NewTester(func() {
		ui.ScrollView().TrackScroll(scroll).Style(style.Height(300), style.Width(style.Fill)).Children(func() {
			EditorBase(doc, EditorOptions{NoScrollbar: true}).Style(style.Width(400))
		})
	}, 500, 300)
	tt.Frame()
	// shown returns the cards in the container's view, by label, and
	// where they are.
	shown := func() map[string]float32 {
		at := map[string]float32{}
		for i := range cards {
			if r, ok := tt.Find(fmt.Sprint("Card ", i)); ok && r.Y+r.H > 0 && r.Y < 300 {
				at[fmt.Sprint("Card ", i)] = r.Y
			}
		}
		return at
	}
	return scroll, func(dy float32) {
		t.Helper()
		before, y0 := shown(), ui.Untrack(scroll.Y)
		if dy != 0 {
			tt.Scroll(ui.Point{X: 470, Y: 150}, 0, dy)
		}
		tt.Advance(time.Second)
		moved := ui.Untrack(scroll.Y) - y0
		after := shown()
		if len(after) == 0 {
			t.Fatalf("scrolled to %v, no card shows", ui.Untrack(scroll.Y))
		}
		for k, y := range after {
			if was, ok := before[k]; ok && math.Abs(float64(was-moved-y)) > 0.5 {
				t.Fatalf("scrolled %v to %v: %s went from %v to %v", moved, ui.Untrack(scroll.Y), k, was, y)
			}
		}
		// What shows and a screen beyond each edge, and half a screen
		// scrolled before the list places its rows again: 30 cards and
		// a few.
		if live := *built - *dropped; live > 36 {
			t.Fatalf("scrolled to %v: %d cards are made, the view shows about 8", ui.Untrack(scroll.Y), live)
		}
	}
}

// Scrolling the container around an editor as tall as its text makes the
// blocks as they come into what it shows and drops those that leave it,
// each made once on the way down, and the blocks that show move by as
// much as the container scrolled: none jumps as others come and go.
func TestBlocksFollowTheClipScrolling(t *testing.T) {
	const cards = 300
	built, dropped := 0, 0
	doc := NewDocument(TextOf(cardParagraphs(cards, &built, &dropped)...))
	scroll, step := clipScroller(t, doc, cards, &built, &dropped)
	for ui.Untrack(scroll.Y) < ui.Untrack(scroll.MaxY) {
		step(100)
	}
	if built-dropped == 0 || dropped == 0 {
		t.Fatalf("scrolled to the end, %d cards made and %d dropped", built, dropped)
	}
	if built > cards+36 {
		t.Fatalf("%d cards made on the way down of %d", built, cards)
	}
	for ui.Untrack(scroll.Y) > 0 {
		step(-100)
	}
}

// Scrolled far down at once, the blocks above what shows were never made:
// scrolling up makes them, as high as those made, and the text added
// below what shows, which has the list forget the heights it measured,
// moves none of those that show.
func TestBlocksKeepTheirPlacesAfterAJump(t *testing.T) {
	const cards = 300
	built, dropped := 0, 0
	paras := cardParagraphs(cards, &built, &dropped)
	for i := 0; i < len(paras); i += 7 {
		paras[i] = para(fmt.Sprint("Paragraph ", i))
	}
	doc := NewDocument(TextOf(paras...))
	scroll, step := clipScroller(t, doc, cards, &built, &dropped)
	scroll.ScrollTo(0, ui.Untrack(scroll.MaxY)/2)
	step(0)
	for range 5 {
		step(-100)
	}
	doc.Edit(func(e *Edit) {
		n := e.Text().Len()
		e.ReplaceString(n, n, "\nmore", Attributes{})
	})
	step(0)
	for range 5 {
		step(100)
	}
}

// An edit can change a row from a block to inline without changing its ID
// or the paragraph count, even before the row comes into view.
func TestOffscreenBlockBecomesInline(t *testing.T) {
	const target = 100
	attachment := &Attachment{
		Name: "Card",
		Element: func(float32) ui.Element {
			return ui.Box().Style(style.Height(35)).Label("Standalone card")
		},
	}
	paras := make([]Paragraph, target+20)
	for i := range paras {
		paras[i] = para("A line of text")
	}
	paras[target] = Paragraph{Runs: []Run{{
		Text: string(ObjectReplacement), Attributes: Attributes{Attachment: attachment},
	}}}
	txt := TextOf(paras...)
	doc := NewDocument(txt)
	tt := blockTester(t, doc)
	ed := doc.shown
	id := seqAt(txt.seq(), target).id
	if ed.rows[id] != nil || !ed.items.Peek()[target].block {
		t.Fatal("expected an unmounted block")
	}

	at := txt.paraStart(target) + 1
	doc.Edit(func(e *Edit) { e.ReplaceString(at, at, "x", Attributes{}) })
	tt.Frame()
	now := doc.Text()
	if now.ParagraphCount() != txt.ParagraphCount() || seqAt(now.seq(), target).id != id {
		t.Fatal("edit changed the paragraph count or ID")
	}
	if ed.rows[id] != nil || ed.items.Peek()[target].block {
		t.Fatal("offscreen row did not become inline")
	}

	doc.ScrollToParagraph(target, style.Start)
	tt.Frame()
	if ed.rows[id] == nil {
		t.Fatal("inline row did not mount after scrolling to it")
	}
	if _, ok := tt.Find("Standalone card"); ok {
		t.Fatal("inline attachment mounted a standalone element")
	}

	doc.Undo()
	tt.Frame()
	doc.ScrollToParagraph(target, style.Start)
	tt.Frame()
	if !ed.items.Peek()[target].block {
		t.Fatal("undo did not restore the block row")
	}
	if _, ok := tt.Find("Standalone card"); !ok {
		t.Fatal("undo did not restore the standalone element")
	}
}
