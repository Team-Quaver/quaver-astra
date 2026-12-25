package richtext

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/uihook"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The pre-1.0 tests of blocks: the elements of attachments alone in
// their paragraphs.

// blockDocAt returns a document with the attachment at between two
// paragraphs, the last of them last, its element made by build, and the
// number of times it was made.
func blockDocAt(at *Attachment, build func(width float32) ui.Element, last string) (*Document, *int) {
	made := new(int)
	at.Element = func(width float32) ui.Element {
		*made++
		return build(width)
	}
	return NewDocument(TextOf(
		para("Before"),
		Paragraph{Runs: []Run{{Text: string(ObjectReplacement), Attributes: Attributes{Attachment: at}}}},
		para(last),
	)), made
}

// focusableCard returns a block's maker of a focusable card, and the
// card it made last.
func focusableCard() (func(width float32) ui.Element, *ui.Element) {
	var card ui.Element
	return func(width float32) ui.Element {
		card = ui.Box().Style(style.Height(40)).Focusable().Label("Card")
		return card
	}, &card
}

// The app is asked about a key before the editor moves the focus into a
// block, so that it may take the key itself.
func TestBlockOnKeyFirst(t *testing.T) {
	build, card := focusableCard()
	doc, _ := blockDoc(build)
	tt := blockTester(t, doc, EditorOptions{OnKey: func(k ui.Key, _ ui.Modifiers) bool { return k == ui.KeyEnter }})
	doc.SetSelection(7, 7)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	if (*card).Focused() {
		t.Fatal("the element of the block has the focus, and the app took the key")
	}
}

// The wheel over the element of a block scrolls the text, as it does
// over the text.
func TestBlockWheelScrollsTheText(t *testing.T) {
	doc, _ := blockDocAt(&Attachment{Name: "Card"}, func(width float32) ui.Element {
		return ui.Box().Style(style.Height(40)).Label("Card")
	}, strings.Repeat("more\n", 200))
	tt := blockTester(t, doc)
	r, ok := tt.Find("Card")
	if !ok {
		t.Fatal("the element of the block isn't shown")
	}
	before := doc.VisibleParagraphs()
	tt.Scroll(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0, 120)
	after := doc.VisibleParagraphs()
	if len(before) == 0 || len(after) == 0 || after[0].Index <= before[0].Index {
		t.Fatalf("the text did not scroll: %+v then %+v", before, after)
	}
}

// The wheel over the element of a block in an editor that cannot scroll
// goes on to the containers around it.
func TestBlockWheelGoesOn(t *testing.T) {
	doc, _ := blockDocAt(&Attachment{Name: "Card"}, func(width float32) ui.Element {
		return ui.Box().Style(style.Height(40)).Label("Card")
	}, strings.Repeat("more\n", 20))
	scroll := ui.NewScrollState()
	tt := ui.NewTester(func() {
		ui.ScrollView().TrackScroll(scroll).Style(style.Height(200), style.Width(style.Fill)).Children(func() {
			Editor(doc).Style(style.Height(600))
		})
	}, 500, 400)
	r, ok := tt.Find("Card")
	if !ok {
		t.Fatal("the element of the block isn't shown")
	}
	tt.Scroll(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0, 120)
	tt.Advance(time.Second)
	if ui.Untrack(scroll.Y) == 0 {
		t.Fatal("the wheel over the block did not scroll the container around it")
	}
}

// Only the blocks in view are made, and the text keeps the height of a
// block that is not.
func TestBlockOnlyInView(t *testing.T) {
	doc, made := blockDocAt(&Attachment{Name: "Card"}, func(width float32) ui.Element {
		return ui.Box().Style(style.Height(40)).Label("Card")
	}, strings.Repeat("more\n", 500))
	tt := blockTester(t, doc)
	if *made == 0 {
		t.Fatal("the element of the block isn't made")
	}
	*made = 0
	doc.ScrollBy(1000)
	tt.Frame()
	if *made != 0 {
		t.Fatalf("the element of the block was made %d times out of view", *made)
	}
	doc.ScrollBy(-1000)
	tt.Frame()
	boxes := doc.VisibleParagraphs()
	if len(boxes) < 2 || boxes[1].Height != 40 {
		t.Fatalf("scrolled back, the block is %+v, the element 40 high", boxes)
	}
}

// Assistive technology reads the text of the editor, and sees the
// element of a block in it.
func TestBlockAccessible(t *testing.T) {
	doc, _ := blockDoc(func(width float32) ui.Element {
		return ui.Box().Style(style.Height(40)).Label("Card")
	})
	tt := blockTester(t, doc)
	if _, ok := tt.AccessByRole(ui.RoleGroup, "Card"); !ok {
		t.Error("the element of the block isn't seen")
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, "Rich text")
	if !ok || field.Value == "" {
		t.Errorf("the field reads %+v (%v)", field, ok)
	}
}

// Tab with the caret on the attachment gives the focus to the element of
// the card.
func TestBlockTabAndReturnAfterTheAttachment(t *testing.T) {
	build, card := focusableCard()
	doc, _ := blockDoc(build)
	tt := blockTester(t, doc)
	doc.SetSelection(7, 7)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	if !(*card).Focused() {
		t.Fatal("the element of the card does not have the focus")
	}
}

// The caret steps over the attachment of a card, and Return after it
// makes a new paragraph: the card does not take the focus.
func TestBlockCaretStepsOverTheAttachment(t *testing.T) {
	build, card := focusableCard()
	doc, _ := blockDoc(build)
	tt := blockTester(t, doc)
	doc.SetSelection(6, 6)
	tt.Frame()
	tt.Key(0, ui.KeyRight)
	if _, caret := doc.Selection(); caret != 7 {
		t.Fatalf("the caret is at %d, the attachment is at 7", caret)
	}
	tt.Key(0, ui.KeyRight)
	if _, caret := doc.Selection(); caret != 8 {
		t.Fatalf("the caret is at %d, after the attachment is 8", caret)
	}
	tt.Key(0, ui.KeyEnter)
	if (*card).Focused() {
		t.Fatal("the element of the card has the focus")
	}
	if n := doc.Text().ParagraphCount(); n != 4 {
		t.Fatalf("the text has %d paragraphs, a new one was not made", n)
	}
}

// Return with a selection in the card's paragraph is the text's: it
// takes the selection away.
func TestBlockReturnWithASelection(t *testing.T) {
	build, card := focusableCard()
	doc, _ := blockDoc(build)
	tt := blockTester(t, doc)
	doc.SetSelection(8, 7)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	if (*card).Focused() {
		t.Fatal("the element of the card has the focus")
	}
	if strings.ContainsRune(doc.Text().String(), ObjectReplacement) {
		t.Fatalf("Return did not replace the selected attachment: %q", doc.Text().String())
	}
}

// Undoing the edit that took the card away brings it back, and the
// element of the card is made again.
func TestBlockUndo(t *testing.T) {
	doc, made := blockDoc(func(width float32) ui.Element {
		return ui.Box().Style(style.Height(40)).Label("Card")
	})
	tt := blockTester(t, doc)
	// Backspace with the caret on the attachment takes the paragraph
	// break away: the card is not a card any more.
	doc.SetSelection(7, 7)
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	if _, ok := tt.Find("Card"); ok {
		t.Fatalf("the card shows with its paragraph joined: %q", doc.Text().String())
	}
	*made = 0
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if *made == 0 {
		t.Fatal("the element of the card is not made after the undo")
	}
	if _, ok := tt.Find("Card"); !ok {
		t.Fatal("the card is not shown after the undo")
	}
}

// A card that deletes its own paragraph leaves the text whole: the focus
// it had goes back to the text, and the keys go on reaching it.
func TestBlockDeletesItsParagraph(t *testing.T) {
	var doc *Document
	doc, _ = blockDoc(func(width float32) ui.Element {
		return ui.Box().Style(style.Height(40)).Children(func() {
			ui.Button("Delete").OnClick(func() {
				doc.Edit(func(e *Edit) { e.ReplaceString(7, 8, "", Attributes{}) })
			})
		})
	})
	tt := blockTester(t, doc)
	doc.SetSelection(7, 7)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	if err := tt.Click("Delete"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if n := doc.Text().ParagraphCount(); n != 3 {
		t.Fatalf("the text has %d paragraphs: %q", n, doc.Text().String())
	}
	if !tt.Focused("Rich text") {
		t.Fatal("the focus did not go back to the text")
	}
	tt.Type("x")
	if !strings.Contains(doc.Text().String(), "x") {
		t.Fatalf("the keys went nowhere: the text is %q", doc.Text().String())
	}
}

// A control in a card sees the Escape pressed in it first: one that
// takes it keeps the focus, as Escape is the element's that handles it
// (docs/ui/input.md), and one that lets it go gives the keys back to
// the text, the caret on the attachment.
func TestBlockEscapeInAControl(t *testing.T) {
	escaped, take := false, true
	var field ui.Element
	doc, _ := blockDoc(func(width float32) ui.Element {
		return ui.Box().Style(style.Height(40)).Children(func() {
			field = ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Focusable().Label("Field").OnKey(func(k ui.KeyEvent) bool {
				if k.Key == ui.KeyEscape {
					escaped = true
					return take
				}
				return false
			})
		})
	})
	tt := blockTester(t, doc)
	if err := tt.Click("Field"); err != nil {
		t.Fatal(err)
	}
	if !field.Focused() {
		t.Fatal("the control does not have the focus")
	}
	tt.Key(0, ui.KeyEscape)
	if !escaped || !field.Focused() {
		t.Fatalf("the control taking Escape: saw it %v, has the focus %v", escaped, field.Focused())
	}
	escaped, take = false, false
	tt.Key(0, ui.KeyEscape)
	if !escaped {
		t.Fatal("the control did not see the Escape")
	}
	if field.Focused() {
		t.Fatal("the editor did not take the focus back from the control")
	}
	tt.Type("x")
	if got, want := doc.Text().String(), "Before\nx￼\nAfter"; got != want {
		t.Fatalf("the keys went nowhere after the Escape: %q, want %q", got, want)
	}
}

// Escape on a button in a card gives the keys back to the text, the
// caret on the attachment.
func TestBlockEscapeOnAButton(t *testing.T) {
	var button ui.Element
	doc, _ := blockDoc(func(width float32) ui.Element {
		return ui.Box().Style(style.Height(40)).Children(func() {
			button = ui.Button("Press me")
		})
	})
	tt := blockTester(t, doc)
	if err := tt.Click("Press me"); err != nil {
		t.Fatal(err)
	}
	if !button.Focused() {
		t.Fatal("the button does not have the focus")
	}
	tt.Key(0, ui.KeyEscape)
	if button.Focused() {
		t.Fatal("the button still has the focus")
	}
	if _, caret := doc.Selection(); caret != 7 {
		t.Fatalf("the caret is at %d, the attachment is at 7", caret)
	}
	tt.Type("x")
	if got, want := doc.Text().String(), "Before\nx￼\nAfter"; got != want {
		t.Fatalf("the keys went nowhere after the Escape: %q, want %q", got, want)
	}
}

// A press on a card partly above the view does not scroll the text to
// the caret.
func TestBlockPressDoesNotScroll(t *testing.T) {
	doc, _ := blockDocAt(&Attachment{Name: "Card"}, func(width float32) ui.Element {
		return ui.Box().Style(style.Height(40)).Children(func() {
			ui.Button("Press me").Style(style.Width(style.Fill), style.Height(style.Fill))
		})
	}, strings.Repeat("more\n", 100))
	tt := blockTester(t, doc)
	doc.ScrollBy(40)
	tt.Frame()
	r, ok := tt.Find("Press me")
	if !ok {
		t.Fatal("the button is not shown")
	}
	before := doc.VisibleParagraphs()
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H - 4})
	tt.Frame()
	after := doc.VisibleParagraphs()
	if len(before) == 0 || len(after) == 0 || after[0].Index != before[0].Index || after[0].Top != before[0].Top {
		t.Fatalf("the text moved: %+v, then %+v", before, after)
	}
}

// The cards kept made out of view are made in the order of the text, so
// that Tab and screen readers go through them as they are in it.
func TestBlockKeptInTextOrder(t *testing.T) {
	var order []int
	card := func(n int) Paragraph {
		return Paragraph{Runs: []Run{{Text: string(ObjectReplacement), Attributes: Attributes{Attachment: &Attachment{
			Name: "Card", KeepBuilt: true,
			Element: func(width float32) ui.Element {
				order = append(order, n)
				return ui.Box().Style(style.Height(40)).Focusable().Label("Card " + string(rune('0'+n)))
			},
		}}}}}
	}
	paras := []Paragraph{para("Before"), card(1)}
	for range 50 {
		paras = append(paras, para("more"))
	}
	paras = append(paras, card(2), para("After"))
	doc := NewDocument(TextOf(paras...))
	doc.ScrollToParagraph(52, style.Start)
	tt := blockTester(t, doc)
	if len(order) != 2 || order[0] != 1 || order[1] != 2 {
		t.Fatalf("the cards were made in the order %v, the text's is 1 then 2", order)
	}
	// Tab goes through them in the text's order too.
	var got []string
	for _, n := range uihook.AccessTree(tt).Nodes {
		if n.Role == ui.RoleGroup && strings.HasPrefix(n.Label, "Card ") {
			got = append(got, n.Label)
		}
	}
	if len(got) != 2 || got[0] != "Card 1" || got[1] != "Card 2" {
		t.Errorf("assistive technology reads the cards as %q", got)
	}
}

// An attachment alone in a row of a table shows in its cell, as an image
// or a drawing does: its element isn't made over the row.
func TestBlockNotInTableRow(t *testing.T) {
	made := 0
	at := &Attachment{Name: "Card", Element: func(width float32) ui.Element {
		made++
		return ui.Box().Style(style.Height(80)).Label("Card element")
	}}
	row := Paragraph{
		Style: ParagraphStyle{Row: BodyRow},
		Runs:  []Run{{Text: string(ObjectReplacement), Attributes: Attributes{Attachment: at}}},
	}
	text := TextOf(para("Before"), Paragraph{Style: ParagraphStyle{Row: HeaderRow}, Runs: []Run{{Text: "A\tB"}}}, row, para("After"))
	doc := NewDocument(text)
	tt := blockTester(t, doc)
	if made != 0 {
		t.Fatalf("the element was made %d times", made)
	}
	if _, ok := tt.Find("Card element"); ok {
		t.Fatal("the element is shown over the row")
	}
	if boxes := doc.VisibleParagraphs(); len(boxes) != 4 || boxes[2].Height >= 80 {
		t.Fatalf("the row is laid out as the element: %+v", boxes)
	}
	// A paragraph of its own, the attachment is a block again.
	at0 := doc.Text().Len() - len("After") - 2
	doc.SetText(doc.Text().FormatParagraphs(at0, at0, func(s *ParagraphStyle) { s.Row = NoRow }))
	tt.Frame()
	if _, ok := tt.Find("Card element"); !ok || made == 0 {
		t.Fatal("the attachment out of the table isn't a block")
	}
}
