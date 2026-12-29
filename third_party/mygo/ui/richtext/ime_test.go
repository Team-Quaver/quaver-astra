package richtext

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// client returns the input methods' client of the window: the editor
// with the focus, in window DIPs.
func client(t *testing.T, tt *ui.Tester) platform.TextInputClient {
	t.Helper()
	s := tt.TextInputState()
	if !s.Active || s.Client == nil {
		t.Fatalf("no client of input methods: %+v", s)
	}
	return s.Client
}

// Input methods read the whole text and the selection in it, in UTF-16
// units, and the caret's box in the window.
func TestTextInputState(t *testing.T) {
	doc := NewDocument(NewText("first\nsecond 𝄞 line"))
	tt, _ := richTester(t, doc)
	doc.SetSelection(9, 12)
	tt.Frame()
	c := client(t, tt)
	if s, got := c.TextForRange(platform.TextRange{Start: 0, End: 100}); s != "first\nsecond 𝄞 line" || got.End != 20 {
		t.Fatalf("text %q of %+v", s, got)
	}
	if s, _ := c.TextForRange(platform.TextRange{Start: 13, End: 15}); s != "𝄞" {
		t.Fatalf("the clef reads %q", s)
	}
	if sel := c.Selection(); sel.Range != (platform.TextRange{Start: 9, End: 12}) || sel.Reversed {
		t.Fatalf("selection %+v", sel)
	}
	doc.SetSelection(16, 16)
	tt.Frame()
	if sel := c.Selection(); sel.Range != (platform.TextRange{Start: 17, End: 17}) {
		t.Fatalf("the caret after the clef at %+v, want unit 17", sel)
	}
	if !tt.TextInputState().Traits.Multiline {
		t.Fatal("not multiline")
	}
	doc.SetSelection(6, 6)
	tt.Frame()
	at := tt.TextInputState().Caret
	doc.SetSelection(11, 11)
	tt.Frame()
	if c := tt.TextInputState().Caret; c.X <= at.X || c.Y != at.Y || c.H <= 0 {
		t.Fatalf("caret at 11 %+v, at 6 %+v", c, at)
	}
}

// What an input method composes shows at the caret, without being in the
// text, and goes in as one edit when committed.
func TestComposition(t *testing.T) {
	doc := NewDocument(NewText("ab"))
	tt, _ := richTester(t, doc)
	doc.SetSelection(1, 1)
	tt.Frame()
	tt.Compose("ni", 2)
	if got := doc.Text().String(); got != "ab" {
		t.Fatalf("composing changed the text to %q", got)
	}
	if r, ok := client(t, tt).MarkedRange(); !ok || r != (platform.TextRange{Start: 1, End: 3}) {
		t.Fatalf("marked %+v %v", r, ok)
	}
	if s, _ := client(t, tt).TextForRange(platform.TextRange{Start: 0, End: 10}); s != "anib" {
		t.Fatalf("the text with the composition reads %q", s)
	}
	before := tt.TextInputState().Caret
	tt.Compose("nihao", 5)
	if after := tt.TextInputState().Caret; after.X <= before.X {
		t.Fatalf("the caret stays at %v as more is composed (%v)", after.X, before.X)
	}
	tt.Type("你好")
	if got := doc.Text().String(); got != "a你好b" {
		t.Fatalf("committed %q", got)
	}
	if _, c := doc.Selection(); c != 3 {
		t.Fatalf("caret at %d", c)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if got := doc.Text().String(); got != "ab" {
		t.Fatalf("one undo left %q", got)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	// The focus leaving leaves what is composed in the text, as
	// NSTextView does.
	tt.Compose("x", 1)
	tt.SetFocused(false)
	if got := doc.Text().String(); got != "a你好xb" {
		t.Fatalf("the focus leaving left %q", got)
	}
}

// A Pinyin input method composes in place of a selection across
// paragraphs: the selection goes as the composition starts, the
// candidates' window is placed by the composition's box, and the commit
// and the deletion are one step of undo.
func TestCompositionReplacesASelectionAcrossParagraphs(t *testing.T) {
	doc := NewDocument(NewText("one\ntwo\nthree"))
	tt, _ := richTester(t, doc)
	doc.SetSelection(2, 10)
	tt.Frame()
	c := client(t, tt)
	for _, s := range []string{"n", "ni", "nih", "niha", "nihao"} {
		c.SetMarkedText(nil, s, platform.TextRange{Start: len(s), End: len(s)})
		tt.Frame()
	}
	if got := doc.Text().String(); got != "onree" {
		t.Fatalf("composing left %q", got)
	}
	if n := doc.Text().ParagraphCount(); n != 1 {
		t.Fatalf("%d paragraphs", n)
	}
	if s, _ := c.TextForRange(platform.TextRange{Start: 0, End: 100}); s != "onnihaoree" {
		t.Fatalf("read %q", s)
	}
	marked, ok := c.MarkedRange()
	if !ok || marked != (platform.TextRange{Start: 2, End: 7}) {
		t.Fatalf("marked %+v %v", marked, ok)
	}
	if sel := c.Selection(); sel.Range != (platform.TextRange{Start: 7, End: 7}) {
		t.Fatalf("selection in the composition %+v", sel)
	}
	// The candidates go under the composition, which is on the caret's
	// line, as wide as it.
	box, got, ok := c.BoundsForRange(marked)
	caret := tt.TextInputState().Caret
	if !ok || got != marked || box.W <= 10 || box.Y != caret.Y || box.X >= caret.X {
		t.Fatalf("the composition's box %+v of %+v (%v), the caret %+v", box, got, ok, caret)
	}
	// Pinyin picks a candidate for the first syllable: the rest stays
	// composed.
	c.SetMarkedText(nil, "你hao", platform.TextRange{Start: 4, End: 4})
	tt.Frame()
	c.ReplaceText(nil, "你好")
	tt.Frame()
	if got := doc.Text().String(); got != "on你好ree" {
		t.Fatalf("committed %q", got)
	}
	if _, ok := c.MarkedRange(); ok {
		t.Fatal("still composing")
	}
	if a, z := doc.Selection(); a != 4 || z != 4 {
		t.Fatalf("selection %d…%d", a, z)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if got := doc.Text().String(); got != "one\ntwo\nthree" {
		t.Fatalf("one undo left %q", got)
	}
	if a, z := doc.Selection(); a != 2 || z != 10 {
		t.Fatalf("undo selected %d…%d", a, z)
	}
	// Typing goes on as a step of its own.
	doc.SetSelection(0, 0)
	tt.Frame()
	tt.Type("x")
	tt.Key(ui.Cmd, ui.KeyZ)
	if got := doc.Text().String(); got != "one\ntwo\nthree" {
		t.Fatalf("undoing the typing left %q", got)
	}
}

// An input method replaces a range it read anywhere in the text, as
// macOS's reconversion and phones' autocorrection do, and marks one,
// across paragraphs.
func TestReplaceAndMarkRanges(t *testing.T) {
	doc := NewDocument(NewText("hello\nworld\nagain"))
	tt, _ := richTester(t, doc)
	doc.SetSelection(17, 17)
	tt.Frame()
	c := client(t, tt)
	c.ReplaceText(&platform.TextRange{Start: 0, End: 5}, "Hi")
	tt.Frame()
	if got := doc.Text().String(); got != "Hi\nworld\nagain" {
		t.Fatalf("replaced %q", got)
	}
	if _, caret := doc.Selection(); caret != 2 {
		t.Fatalf("the caret after the replacement at %d", caret)
	}
	// Marking a range from the end of one paragraph into the next joins
	// them, as typing over that selection would.
	c.SetMarkedText(&platform.TextRange{Start: 1, End: 5}, "ey", platform.TextRange{Start: 2, End: 2})
	tt.Frame()
	if got := doc.Text().String(); got != "Hrld\nagain" {
		t.Fatalf("marking a range left %q", got)
	}
	c.UnmarkText()
	tt.Frame()
	if got := doc.Text().String(); got != "Heyrld\nagain" {
		t.Fatalf("unmarked %q", got)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if got := doc.Text().String(); got != "Hi\nworld\nagain" {
		t.Fatalf("one undo left %q", got)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if got := doc.Text().String(); got != "hello\nworld\nagain" {
		t.Fatalf("two undos left %q", got)
	}
}

// On-screen keyboards move the selection, as iOS's space bar held down
// does, through the text and across paragraphs, committing what is
// composed.
func TestSetTextSelection(t *testing.T) {
	doc := NewDocument(NewText("a𝄞b\ncd"))
	tt, _ := richTester(t, doc)
	c := client(t, tt)
	set, ok := c.(platform.TextSelectionSetter)
	if !ok {
		t.Fatal("the client takes no selection")
	}
	set.SetTextSelection(platform.TextRange{Start: 1, End: 6})
	tt.Frame()
	if a, z := doc.Selection(); a != 1 || z != 5 {
		t.Fatalf("selected %d…%d", a, z)
	}
	set.SetTextSelection(platform.TextRange{Start: 3, End: 3})
	tt.Frame()
	tt.Compose("x", 1)
	set.SetTextSelection(platform.TextRange{Start: 0, End: 0})
	tt.Frame()
	if got := doc.Text().String(); got != "a𝄞xb\ncd" {
		t.Fatalf("moving the selection while composing left %q", got)
	}
	if a, z := doc.Selection(); a != 0 || z != 0 {
		t.Fatalf("selected %d…%d", a, z)
	}
	tt.Type("z")
	if got := doc.Text().String(); got != "za𝄞xb\ncd" {
		t.Fatalf("typed %q", got)
	}
}

// IndexForPoint finds the text under a point, in the paragraphs after the
// composition too.
func TestIndexForPoint(t *testing.T) {
	doc := NewDocument(NewText("abc\ndef"))
	tt, _ := richTester(t, doc)
	ed := doc.shown
	b, _, ok := ed.BoundsForRange(ui.TextInputRange{Start: 5, End: 5})
	if !ok {
		t.Fatal("no box of the second paragraph")
	}
	if i, ok := ed.IndexForPoint(ui.Point{X: b.X + 0.5, Y: b.Y + b.H/2}); !ok || i != 5 {
		t.Fatalf("index %d %v, want 5", i, ok)
	}
	doc.SetSelection(1, 1)
	tt.Frame()
	tt.Compose("xy", 2)
	b, _, _ = ed.BoundsForRange(ui.TextInputRange{Start: 7, End: 7})
	if i, ok := ed.IndexForPoint(ui.Point{X: b.X + 0.5, Y: b.Y + b.H/2}); !ok || i != 7 {
		t.Fatalf("index after the composition %d %v, want 7", i, ok)
	}
	if s, _ := ed.TextForRange(ui.TextInputRange{Start: 4, End: 7}); s != "c\nd" {
		t.Fatalf("read %q", s)
	}
}

func TestBoundsForRangePlain(t *testing.T) {
	doc := NewDocument(NewText("hello world"))
	richTester(t, doc)
	v := doc.shown

	one, _, ok := v.BoundsForRange(ui.TextInputRange{Start: 0, End: 1})
	if !ok {
		t.Fatal("single-rune bounds not visible")
	}
	endCaret, _, _ := v.BoundsForRange(ui.TextInputRange{Start: 5, End: 5})
	multi, actual, ok := v.BoundsForRange(ui.TextInputRange{Start: 0, End: 5})
	if !ok || actual != (ui.TextInputRange{Start: 0, End: 5}) {
		t.Fatalf("multi-rune bounds: rect=%+v actual=%+v ok=%v", multi, actual, ok)
	}
	if wantW := endCaret.X - one.X; multi.W != wantW || multi.W <= one.W {
		t.Fatalf("multi-rune rect=%+v, want W=%v (> %v)", multi, wantW, one.W)
	}
	rev, revActual, ok := v.BoundsForRange(ui.TextInputRange{Start: 5, End: 0})
	if !ok || revActual != actual || rev != multi {
		t.Fatalf("reversed range: rect=%+v actual=%+v, want rect=%+v actual=%+v", rev, revActual, multi, actual)
	}
}

func TestBoundsForRangeComposition(t *testing.T) {
	doc := NewDocument(NewText("ab"))
	tt, _ := richTester(t, doc)
	doc.SetSelection(1, 1)
	tt.Frame()

	v := doc.shown
	v.SetMarkedText(nil, "nihao", ui.TextInputRange{Start: 5, End: 5})
	tt.Frame()

	// Virtual text is "anihaob"; query subrange "iha" inside the composition.
	startCaret, _, _ := v.BoundsForRange(ui.TextInputRange{Start: 2, End: 2})
	endCaret, _, _ := v.BoundsForRange(ui.TextInputRange{Start: 5, End: 5})
	b, actual, ok := v.BoundsForRange(ui.TextInputRange{Start: 2, End: 5})
	if !ok || actual != (ui.TextInputRange{Start: 2, End: 5}) {
		t.Fatalf("composition bounds: rect=%+v actual=%+v ok=%v", b, actual, ok)
	}
	if wantW := endCaret.X - startCaret.X; b.X != startCaret.X || b.W != wantW || b.W <= 1 {
		t.Fatalf("composition rect=%+v, want X=%v W=%v", b, startCaret.X, wantW)
	}
	full, fullActual, ok := v.BoundsForRange(ui.TextInputRange{Start: 0, End: 7})
	if !ok || fullActual != (ui.TextInputRange{Start: 0, End: 7}) || full.W <= b.W {
		t.Fatalf("full range with composition: rect=%+v actual=%+v ok=%v (innerW=%v)", full, fullActual, ok, b.W)
	}
}

func TestBoundsForRangeLineBreak(t *testing.T) {
	doc := NewDocument(NewText("hi\nhello world"))
	richTester(t, doc)
	v := doc.shown

	startCaret, _, _ := v.BoundsForRange(ui.TextInputRange{Start: 1, End: 1})
	cross, actual, ok := v.BoundsForRange(ui.TextInputRange{Start: 1, End: 10})
	if !ok || actual != (ui.TextInputRange{Start: 1, End: 1}) || cross != startCaret {
		t.Fatalf("newline cross: rect=%+v actual=%+v ok=%v, want rect=%+v", cross, actual, ok, startCaret)
	}

	// Two words that wrap at the width, the second on a line of its own,
	// whatever the system's font.
	const wrapped = "aaaa bbbb"
	wrapDoc := NewDocument(NewText(wrapped))
	tt := ui.NewTester(func() {
		Editor(wrapDoc).Style(style.Width(80), style.Height(200), style.MinHeight(0))
	}, 100, 220)
	tt.ClickAt(ui.Point{X: 10, Y: 10})
	wv := wrapDoc.shown

	line0, _, _ := wv.BoundsForRange(ui.TextInputRange{Start: 0, End: 0})
	wrapAt := -1
	for i := 1; i <= len(wrapped); i++ {
		if c, _, _ := wv.BoundsForRange(ui.TextInputRange{Start: i, End: i}); c.Y > line0.Y {
			wrapAt = i
			break
		}
	}
	if wrapAt <= 0 {
		t.Fatal("text did not soft-wrap")
	}

	firstLine, firstActual, ok := wv.BoundsForRange(ui.TextInputRange{Start: 0, End: wrapAt})
	if !ok || firstActual != (ui.TextInputRange{Start: 0, End: wrapAt}) || firstLine.Y != line0.Y || firstLine.W <= 1 {
		t.Fatalf("first wrapped line: rect=%+v actual=%+v ok=%v (line0Y=%v)", firstLine, firstActual, ok, line0.Y)
	}
	crossWrap, crossActual, ok := wv.BoundsForRange(ui.TextInputRange{Start: 0, End: len(wrapped)})
	if !ok || crossActual != (ui.TextInputRange{Start: 0, End: 0}) || crossWrap != line0 {
		t.Fatalf("cross wrap: rect=%+v actual=%+v ok=%v, want rect=%+v", crossWrap, crossActual, ok, line0)
	}

	wrapDoc.SetSelection(wrapAt, wrapAt)
	tt.Frame()
	wv.affinity = text.Upstream
	secondLine, secondActual, ok := wv.BoundsForRange(ui.TextInputRange{Start: wrapAt, End: len(wrapped)})
	if !ok || secondActual != (ui.TextInputRange{Start: wrapAt, End: len(wrapped)}) || secondLine.Y <= line0.Y || secondLine.W <= 1 {
		t.Fatalf("second wrapped line: rect=%+v actual=%+v ok=%v (line0Y=%v)", secondLine, secondActual, ok, line0.Y)
	}
	atWrapCaret, _, _ := wv.BoundsForRange(ui.TextInputRange{Start: wrapAt, End: wrapAt})
	if atWrapCaret.Y != line0.Y || atWrapCaret.W != 1 {
		t.Fatalf("collapsed caret at wrap with upstream affinity: rect=%+v, want on line 0 (Y=%v)", atWrapCaret, line0.Y)
	}
}

// A paragraph out of view has no box.
func TestBoundsForRangeOutOfView(t *testing.T) {
	doc := NewDocument(NewText(strings.Repeat("line\n", 300)))
	tt, _ := richTester(t, doc)
	doc.SetSelection(0, 0)
	tt.Frame()
	if _, _, ok := doc.shown.BoundsForRange(ui.TextInputRange{Start: 1400, End: 1400}); ok {
		t.Fatal("a paragraph far out of view has a box")
	}
}

// Composing in a paragraph laid out in chunks places it as in one layout.
func TestChunkedComposition(t *testing.T) {
	doc := NewDocument(NewText(strings.Repeat("word ", 1000)))
	tt, _ := richTester(t, doc)
	doc.SetSelection(2500, 2500)
	tt.Frame()
	c := client(t, tt)
	c.SetMarkedText(nil, "nihao", platform.TextRange{Start: 5, End: 5})
	tt.Frame()
	b, got, ok := c.BoundsForRange(platform.TextRange{Start: 2500, End: 2505})
	if !ok || got != (platform.TextRange{Start: 2500, End: 2505}) || b.W <= 1 {
		t.Fatalf("composition's box %+v of %+v (%v)", b, got, ok)
	}
	tt.Type("你好")
	if got := doc.Text().Slice(2500, 2502).String(); got != "你好" {
		t.Fatalf("committed %q", got)
	}
}

func TestRichTextSetMarkedEmpty(t *testing.T) {
	checkCleared := func(t *testing.T, v *editor, label string) {
		t.Helper()
		if v.imeEdit || v.compose != "" || v.composeCaret != 0 || v.composeSelected != (ui.TextInputRange{}) {
			t.Fatalf("%s: composition state not cleared: edit=%v compose=%q caret=%d sel=%+v",
				label, v.imeEdit, v.compose, v.composeCaret, v.composeSelected)
		}
		if mr, marked := v.MarkedRange(); marked {
			t.Fatalf("%s: MarkedRange() = %+v, true; want false", label, mr)
		}
	}

	t.Run("idle", func(t *testing.T) {
		doc := NewDocument(Text{})
		tt, _ := richTester(t, doc)
		typeRunes(tt, "hello")
		v := doc.shown
		v.SetMarkedText(nil, "", ui.TextInputRange{})
		tt.Frame()
		checkCleared(t, v, "idle")
		if got := doc.Text().String(); got != "hello" {
			t.Fatalf("text = %q, want %q", got, "hello")
		}
		tt.Key(ui.Cmd, ui.KeyZ)
		if got := doc.Text().String(); got != "" {
			t.Fatalf("after one undo = %q, want empty", got)
		}
	})

	t.Run("idle with active selection", func(t *testing.T) {
		doc := NewDocument(Text{})
		tt, _ := richTester(t, doc)
		typeRunes(tt, "hello")
		doc.SetSelection(1, 4)
		tt.Frame()
		v := doc.shown
		v.SetMarkedText(nil, "", ui.TextInputRange{})
		tt.Frame()
		checkCleared(t, v, "idle with active selection")
		if got := doc.Text().String(); got != "hello" {
			t.Fatalf("text = %q, want %q", got, "hello")
		}
		if a, c := doc.Selection(); a != 1 || c != 4 {
			t.Fatalf("selection = (%d, %d), want (1, 4)", a, c)
		}
		tt.Key(ui.Cmd, ui.KeyZ)
		if got := doc.Text().String(); got != "" {
			t.Fatalf("after one undo = %q, want empty", got)
		}
	})

	t.Run("GTK commit order", func(t *testing.T) {
		doc := NewDocument(Text{})
		tt, _ := richTester(t, doc)
		typeRunes(tt, "hello")
		doc.SetSelection(1, 4)
		tt.Frame()
		v := doc.shown
		v.SetMarkedText(nil, "ni", ui.TextInputRange{Start: 2, End: 2})
		v.SetMarkedText(nil, "", ui.TextInputRange{})
		v.UnmarkText()
		v.ReplaceText(nil, "你")
		tt.Frame()
		checkCleared(t, v, "GTK commit order")
		if got := doc.Text().String(); got != "h你o" {
			t.Fatalf("text = %q, want %q", got, "h你o")
		}
		if a, c := doc.Selection(); a != 2 || c != 2 {
			t.Fatalf("selection = (%d, %d), want (2, 2)", a, c)
		}
		tt.Key(ui.Cmd, ui.KeyZ)
		if got := doc.Text().String(); got != "hello" {
			t.Fatalf("after one undo = %q, want %q", got, "hello")
		}
		if a, c := doc.Selection(); a != 1 || c != 4 {
			t.Fatalf("after one undo selection = (%d, %d), want (1, 4)", a, c)
		}
	})
}

func TestRichTextReplaceCRLF(t *testing.T) {
	doc := NewDocument(Text{})
	tt, _ := richTester(t, doc)
	typeRunes(tt, "ab")
	tt.Compose("x", 1)
	tt.Type("c\r\nd")
	if got := doc.Text().String(); got != "abc\nd" {
		t.Fatalf("committed %q", got)
	}
	v := doc.shown
	v.ReplaceText(&ui.TextInputRange{Start: 0, End: 1}, "e\r\nf")
	tt.Frame()
	if got := doc.Text().String(); got != "e\nfbc\nd" {
		t.Fatalf("replaced %q", got)
	}
	if _, caret := doc.Selection(); caret != 3 {
		t.Fatalf("caret at %d, want 3", caret)
	}
	tt.Compose("g\r\nh", 4)
	v.UnmarkText()
	tt.Frame()
	if got := doc.Text().String(); got != "e\nfg\nhbc\nd" {
		t.Fatalf("left as it is %q", got)
	}
	if n := doc.Text().ParagraphCount(); n != 4 {
		t.Fatalf("%d paragraphs, want 4", n)
	}
}

func TestRichTextComposeDropped(t *testing.T) {
	doc := NewDocument(Text{})
	tt, _ := richTester(t, doc)
	start := tt.TextInputState().Caret
	typeRunes(tt, "abc")
	tt.Compose("nihao", 5)
	doc.SetSelection(0, 0)
	tt.Frame()
	if got := tt.TextInputState().Caret; got.X != start.X {
		t.Fatalf("caret at x %v, want %v", got.X, start.X)
	}
	tt.Type("z")
	if got := doc.Text().String(); got != "zabc" {
		t.Fatalf("text %q", got)
	}
}

// A keyboard that sets the selection it already has while composing, as
// WeType's voice input does between its partial results on Android, keeps
// the composition: the next result replaces it rather than following it.
func TestSetSelectionKeepsComposition(t *testing.T) {
	doc := NewDocument(NewText(""))
	tt, _ := richTester(t, doc)
	c := client(t, tt)
	set := c.(platform.TextSelectionSetter)
	for _, s := range []string{"语", "语音", "语音输入", "语音输入。"} {
		n := len([]rune(s))
		c.SetMarkedText(nil, s, platform.TextRange{Start: n, End: n})
		set.SetTextSelection(c.Selection().Range)
		tt.Frame()
	}
	c.ReplaceText(nil, "语音输入。")
	tt.Frame()
	if got := doc.Text().String(); got != "语音输入。" {
		t.Fatalf("voice input left %q", got)
	}
}

// Explicit marked-range updates and commits (macOS replacementRange and
// Windows/Linux InputComposition.End -> Replace) must not expose uncommitted
// preedit to OnChange or leave it as a separate undo step; collapsed explicit
// ranges must move the caret to the requested offset.
func TestCompositionExplicitRangeUndoAndOnChange(t *testing.T) {
	t.Run("explicit marked replace", func(t *testing.T) {
		doc := NewDocument(NewText("hello "))
		var seen []string
		tt := ui.NewTester(func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				Editor(doc, EditorOptions{OnChange: func() { seen = append(seen, doc.Text().String()) }})
			})
		}, 500, 400)
		focusEditor(t, tt)
		doc.SetSelection(6, 6)
		tt.Frame()

		c := client(t, tt)
		c.SetMarkedText(nil, "nihao", platform.TextRange{Start: 5, End: 5})
		marked, ok := c.MarkedRange()
		if !ok || marked != (platform.TextRange{Start: 6, End: 11}) {
			t.Fatalf("marked = %+v (%v), want [6,11)", marked, ok)
		}
		c.SetMarkedText(&marked, "ni'hao", platform.TextRange{Start: 6, End: 6})
		marked, _ = c.MarkedRange()
		c.ReplaceText(&marked, "你好")
		tt.Frame()

		if len(seen) != 1 || seen[0] != "hello 你好" {
			t.Fatalf("OnChange saw %q, want [\"hello 你好\"]", seen)
		}
		tt.Key(ui.Cmd, ui.KeyZ)
		if got := doc.Text().String(); got != "hello " {
			t.Fatalf("one undo left %q, want %q", got, "hello ")
		}
	})

	t.Run("InputComposition End before Replace", func(t *testing.T) {
		doc := NewDocument(NewText("cafe"))
		tt, _ := richTester(t, doc)
		c := client(t, tt)
		c.SetMarkedText(&platform.TextRange{Start: 3, End: 4}, "😀", platform.TextRange{Start: 2, End: 2})
		tt.Frame()
		var order platform.InputComposition
		order.End(c)
		order.Replace(c, nil, "é")
		tt.Frame()
		if got := doc.Text().String(); got != "café" {
			t.Fatalf("committed %q, want %q", got, "café")
		}
		tt.Key(ui.Cmd, ui.KeyZ)
		if got := doc.Text().String(); got != "cafe" {
			t.Fatalf("one undo after End->Replace left %q, want %q", got, "cafe")
		}
	})

	t.Run("cancel after explicit marked update", func(t *testing.T) {
		doc := NewDocument(TextOf(Paragraph{Style: ParagraphStyle{Heading: 1}, Runs: []Run{{Text: "hello"}}}))
		tt, changes := richTester(t, doc)
		c := client(t, tt)
		c.SetMarkedText(nil, "ni", platform.TextRange{Start: 2, End: 2})
		marked, _ := c.MarkedRange()
		c.SetMarkedText(&marked, "nihao", platform.TextRange{Start: 5, End: 5})
		marked, _ = c.MarkedRange()
		c.SetMarkedText(&marked, "", platform.TextRange{})
		tt.Frame()
		if *changes != 0 || doc.CanUndo() || doc.Text().String() != "hello" {
			t.Fatalf("cancelled composition: changes=%d canUndo=%v text=%q", *changes, doc.CanUndo(), doc.Text().String())
		}
		if doc.shown.imeEdit {
			t.Fatal("imeEdit remained true after cancelling an explicit marked range")
		}
		// Subsequent ReplaceText(nil, "\n") must still route through enter()
		// (exiting the heading at its end) rather than raw imeReplace.
		c.ReplaceText(nil, "\n")
		tt.Frame()
		var ps []Paragraph
		for _, p := range doc.Text().Paragraphs() {
			ps = append(ps, p)
		}
		if len(ps) != 2 || ps[1].Style.Heading != 0 {
			t.Fatalf("Enter after cancelled explicit mark left paragraphs %+v", ps)
		}
	})

	t.Run("explicit marked updates preserve typing attributes over selection", func(t *testing.T) {
		doc := NewDocument(TextOf(Paragraph{Runs: []Run{
			{Text: "hi "},
			{Text: "world", Attributes: Attributes{Weight: 700}},
		}}))
		tt, _ := richTester(t, doc)
		doc.SetSelection(3, 8)
		tt.Frame()
		c := client(t, tt)
		c.SetMarkedText(nil, "ni", platform.TextRange{Start: 2, End: 2})
		marked, _ := c.MarkedRange()
		c.SetMarkedText(&marked, "nihao", platform.TextRange{Start: 5, End: 5})
		marked, _ = c.MarkedRange()
		c.ReplaceText(&marked, "你好")
		tt.Frame()
		if got := doc.Text().String(); got != "hi 你好" {
			t.Fatalf("committed %q, want %q", got, "hi 你好")
		}
		if w := doc.Text().AttributesAt(3).Weight; w != 700 {
			t.Fatalf("committed weight = %d, want 700", w)
		}
		tt.Key(ui.Cmd, ui.KeyZ)
		if got := doc.Text().String(); got != "hi world" {
			t.Fatalf("one undo left %q, want %q", got, "hi world")
		}
	})

	t.Run("collapsed explicit range moves caret", func(t *testing.T) {
		doc := NewDocument(NewText("hello"))
		tt, _ := richTester(t, doc)
		doc.SetSelection(5, 5)
		tt.Frame()
		c := client(t, tt)
		c.SetMarkedText(&platform.TextRange{Start: 1, End: 1}, "x", platform.TextRange{Start: 1, End: 1})
		tt.Frame()
		marked, ok := c.MarkedRange()
		got, _ := c.TextForRange(platform.TextRange{Start: 0, End: 100})
		if !ok || marked != (platform.TextRange{Start: 1, End: 2}) || got != "hxello" {
			t.Fatalf("collapsed explicit mark: marked=%+v (%v) virtual=%q", marked, ok, got)
		}
		c.ReplaceText(nil, "X")
		tt.Frame()
		if doc.Text().String() != "hXello" {
			t.Fatalf("committed %q, want %q", doc.Text().String(), "hXello")
		}
	})

	t.Run("partial and disjoint explicit replace while composing", func(t *testing.T) {
		doc := NewDocument(NewText("ab"))
		tt, _ := richTester(t, doc)
		doc.SetSelection(1, 1)
		tt.Frame()
		c := client(t, tt)

		// Partial overlap inside composition ("anihaob", replace "ha" [3,5)).
		c.SetMarkedText(nil, "nihao", platform.TextRange{Start: 5, End: 5})
		c.ReplaceText(&platform.TextRange{Start: 3, End: 5}, "X")
		tt.Frame()
		if _, caret := doc.Selection(); doc.Text().String() != "aniXob" || caret != 4 {
			t.Fatalf("partial ReplaceText = %q caret %d, want %q caret 4", doc.Text().String(), caret, "aniXob")
		}
		tt.Key(ui.Cmd, ui.KeyZ)
		if doc.Text().String() != "ab" {
			t.Fatalf("undo partial ReplaceText = %q, want %q", doc.Text().String(), "ab")
		}

		// Disjoint range before composition commits composition and joins one undo step.
		doc.SetSelection(2, 2)
		tt.Frame()
		c.SetMarkedText(nil, "ni", platform.TextRange{Start: 2, End: 2})
		c.ReplaceText(&platform.TextRange{Start: 0, End: 1}, "Z")
		tt.Frame()
		if doc.Text().String() != "Zbni" {
			t.Fatalf("disjoint ReplaceText = %q, want %q", doc.Text().String(), "Zbni")
		}
		tt.Key(ui.Cmd, ui.KeyZ)
		if doc.Text().String() != "ab" {
			t.Fatalf("undo disjoint ReplaceText = %q, want %q", doc.Text().String(), "ab")
		}
	})
}
