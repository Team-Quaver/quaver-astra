package richtext

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// anchorTester shows doc in an editor 300×400, scrolled to paragraph 50
// with the caret in the middle of the view, and room as Space leaves
// above paragraph at; with focus, the editor has the keyboard.
func anchorTester(t *testing.T, doc *Document, focus bool) (tt *ui.Tester, at *ui.Signal[int], room *ui.Signal[float32]) {
	t.Helper()
	at, room = ui.NewSignal(-1), ui.NewSignal[float32](0)
	tt = ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			EditorBase(doc, EditorOptions{FontSize: 10, Space: func(p int) float32 {
				if p == at.Get() {
					return room.Get()
				}
				return 0
			}})
		})
	}, 300, 400)
	t.Cleanup(func() { runtime.KeepAlive(tt) })
	if focus {
		tt.ClickAt(ui.Point{X: 150, Y: 5})
		if !tt.Focused("Rich text") {
			t.Fatal("the editor did not take the focus")
		}
	}
	doc.ScrollToParagraph(50, style.Start)
	tt.Frame()
	boxes := doc.VisibleParagraphs()
	mid := boxes[len(boxes)/2]
	doc.SetSelection(mid.Start, mid.Start)
	tt.Frame()
	if first := doc.VisibleParagraphs()[0]; first.Index != 50 {
		t.Fatalf("the view starts at paragraph %d", first.Index)
	}
	return tt, at, room
}

// caretRect returns where the editor shows the caret, which is in view.
func caretRect(t *testing.T, doc *Document) ui.Rect {
	t.Helper()
	r, ok := doc.CaretRect()
	if !ok {
		t.Fatal("the caret is out of view")
	}
	return r
}

// While the editor has the keyboard, what grows between the top of the
// view and the caret moves the text above it up, and the line being typed
// stays, as browsers keep the focused editable element in place.
func TestScrollAnchorCaret(t *testing.T) {
	doc := longDoc(200)
	tt, at, room := anchorTester(t, doc, true)
	caret := caretRect(t, doc)
	boxes := doc.VisibleParagraphs()
	// second is the first paragraph that stays in view once the text
	// above the caret moves 40 up, however tall the font's lines make
	// paragraphs.
	second := boxes[0]
	for _, b := range boxes {
		if b.Top >= 45 {
			second = b
			break
		}
	}
	_, at0 := doc.Selection()
	cp := doc.Text().paraAt(at0)
	if second.Index+1 >= cp {
		t.Fatalf("paragraph %d, 45 below the top, is not above the caret's, %d", second.Index, cp)
	}

	// Room opens above a paragraph between the top of the view and the
	// caret's.
	at.Set(second.Index + 1)
	room.Set(40)
	tt.Frame()
	if got := caretRect(t, doc); got != caret {
		t.Fatalf("room above paragraph %d moved the caret from %v to %v", at.Peek(), caret, got)
	}
	if got := boxOf(t, doc.VisibleParagraphs(), second.Index); !near(got.Top, second.Top-40) {
		t.Fatalf("room above paragraph %d: paragraph %d went from %v to %v, want 40 up", at.Peek(), second.Index, second.Top, got.Top)
	}
	// It grows, and goes.
	room.Set(90)
	tt.Frame()
	if got := caretRect(t, doc); got != caret {
		t.Fatalf("more room moved the caret from %v to %v", caret, got)
	}
	room.Set(0)
	tt.Frame()
	if got := caretRect(t, doc); got != caret {
		t.Fatalf("the room gone moved the caret from %v to %v", caret, got)
	}
	// Room above the caret's own paragraph keeps its line too.
	at.Set(cp)
	room.Set(30)
	tt.Frame()
	if got := caretRect(t, doc); got != caret {
		t.Fatalf("room above the caret's paragraph moved the caret from %v to %v", caret, got)
	}
	// Room below the caret moves nothing above it.
	at.Set(cp + 2)
	tt.Frame()
	if got := caretRect(t, doc); got != caret {
		t.Fatalf("room below the caret moved it from %v to %v", caret, got)
	}
	// Typing keeps its line, and so does an edit above it in view.
	tt.Type("abc")
	typed := caretRect(t, doc)
	if typed.Y != caret.Y || typed.X <= caret.X {
		t.Fatalf("typed from %v, the caret is at %v", caret, typed)
	}
	start := doc.VisibleParagraphs()[1].Start
	doc.Edit(func(e *Edit) { e.ReplaceString(start, start, "Inserted\n", Attributes{}) })
	tt.Frame()
	if got := caretRect(t, doc); got.Y != typed.Y {
		t.Fatalf("a paragraph inserted above moved the caret from %v to %v", typed, got)
	}
	// Frames that change nothing lay out nothing more.
	tt.Frame()
	s0 := tt.Stats()
	tt.Frame()
	if s := tt.Stats(); s.Measured != s0.Measured || s.Arranged != s0.Arranged {
		t.Fatalf("the frames do not settle: %+v, then %+v", s0, s)
	}
}

// Without the keyboard, the first paragraph in view stays, and the caret
// moves with what grows above it.
func TestScrollAnchorUnfocused(t *testing.T) {
	doc := longDoc(200)
	tt, at, room := anchorTester(t, doc, false)
	if tt.Focused("Rich text") {
		t.Fatal("the editor has the focus")
	}
	caret := caretRect(t, doc)
	first := doc.VisibleParagraphs()[0]
	at.Set(first.Index + 2)
	room.Set(40)
	tt.Frame()
	if got := caretRect(t, doc); !near(got.Y, caret.Y+40) {
		t.Fatalf("room above paragraph %d moved the caret from %v to %v, want 40 down", at.Peek(), caret.Y, got.Y)
	}
	if got := doc.VisibleParagraphs()[0]; got != first {
		t.Fatalf("the first paragraph in view went from %+v to %+v", first, got)
	}
}

// Scrolled to the top, the top stays: what grows above the caret moves
// it down.
func TestScrollAnchorAtTop(t *testing.T) {
	doc := longDoc(200)
	room := ui.NewSignal[float32](0)
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			EditorBase(doc, EditorOptions{FontSize: 10, Space: func(p int) float32 {
				if p == 1 {
					return room.Get()
				}
				return 0
			}})
		})
	}, 300, 400)
	defer runtime.KeepAlive(tt)
	tt.ClickAt(ui.Point{X: 150, Y: 200})
	if !tt.Focused("Rich text") {
		t.Fatal("the editor did not take the focus")
	}
	caret := caretRect(t, doc)
	room.Set(40)
	tt.Frame()
	if got := caretRect(t, doc); !near(got.Y, caret.Y+40) {
		t.Fatalf("at the top, room above the caret moved it from %v to %v, want 40 down", caret.Y, got.Y)
	}
	if first := doc.VisibleParagraphs()[0]; first.Index != 0 || first.Top != 0 {
		t.Fatalf("at the top, the first box is %+v", first)
	}
}

// A Return at the start of the caret's line moves the line being typed
// down, the paragraphs above it staying.
func TestScrollAnchorReturn(t *testing.T) {
	doc := longDoc(200)
	tt, _, _ := anchorTester(t, doc, true)
	first := doc.VisibleParagraphs()[0]
	caret := caretRect(t, doc)
	tt.Key(0, ui.KeyEnter)
	if got := caretRect(t, doc); got.Y <= caret.Y {
		t.Fatalf("a Return at the start of the caret's line left it at %v from %v", got.Y, caret.Y)
	}
	if got := doc.VisibleParagraphs()[0]; got != first {
		t.Fatalf("a Return moved the first paragraph in view from %+v to %+v", first, got)
	}
}

// A scroll of the user's moves the caret's line, which then stays where
// it went.
func TestScrollAnchorScrolled(t *testing.T) {
	doc := longDoc(200)
	tt, at, room := anchorTester(t, doc, true)
	caret := caretRect(t, doc)
	doc.ScrollBy(30)
	tt.Frame()
	scrolled := caretRect(t, doc)
	if !near(scrolled.Y, caret.Y-30) {
		t.Fatalf("scrolled 30 down, the caret went from %v to %v", caret.Y, scrolled.Y)
	}
	at.Set(doc.VisibleParagraphs()[1].Index)
	room.Set(20)
	tt.Frame()
	if got := caretRect(t, doc); got != scrolled {
		t.Fatalf("room above moved the caret from %v to %v", scrolled, got)
	}
}

// A block above the caret's paragraph growing moves the text below it,
// unless the editor has the keyboard: the caret's line stays then.
func TestBlockAboveTheCaretResizing(t *testing.T) {
	for _, focus := range []bool{false, true} {
		height := ui.NewSignal[float32](40)
		at := &Attachment{Name: "Card", KeepBuilt: true, Element: func(width float32) ui.Element {
			return ui.Box().Style(style.Dynamic(func() style.Attr { return style.Height(height.Get()) })).Label("Card")
		}}
		paras := []Paragraph{para("Before")}
		paras = append(paras, Paragraph{Runs: []Run{{Text: string(ObjectReplacement), Attributes: Attributes{Attachment: at}}}})
		for range 100 {
			paras = append(paras, para("more"))
		}
		doc := NewDocument(TextOf(paras...))
		tt, _ := editorTester(t, doc, 500, 400)
		if focus {
			focusEditor(t, tt)
		}
		// The caret in the text below the card, scrolled a little.
		doc.SetSelection(60, 60)
		tt.Frame()
		doc.ScrollBy(10)
		tt.Frame()
		before := doc.VisibleParagraphs()
		caret := caretRect(t, doc)
		height.Set(80)
		tt.Frame()
		after := doc.VisibleParagraphs()
		got := caretRect(t, doc)
		switch {
		case focus && got != caret:
			t.Errorf("focused: the card growing moved the caret from %v to %v", caret, got)
		case !focus && (after[0] != before[0] || !near(got.Y, caret.Y+40)):
			t.Errorf("unfocused: the first paragraph went from %+v to %+v, the caret from %v to %v", before[0], after[0], caret.Y, got.Y)
		}
		runtime.KeepAlive(tt)
	}
}
