package richtext

import (
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// runsOf describes the runs of a text: their text, marked with what they
// are, as "plain|*bold*|_italic_|[link]".
func runsOf(at Text) string {
	var parts []string
	var last Attributes
	for i, r := range at.Runs(0, at.Len()) {
		if i > 0 && r.Attributes == last && len(parts) > 0 {
			// A run of the next paragraph, as the one before.
			parts[len(parts)-1] = joinRun(parts[len(parts)-1], r.Text)
			continue
		}
		last = r.Attributes
		s := r.Text
		a := r.Attributes
		if a.Bold() {
			s = "*" + s + "*"
		}
		if a.Italic {
			s = "_" + s + "_"
		}
		if a.Underline {
			s = "~" + s + "~"
		}
		if a.Code {
			s = "`" + s + "`"
		}
		if a.Link != "" {
			s = "[" + s + "]"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, "|")
}

// joinRun puts text inside the marks of a run runsOf described.
func joinRun(run, text string) string {
	i := strings.LastIndexFunc(run, func(r rune) bool { return !strings.ContainsRune("*_~`]", r) })
	return run[:i+1] + text + run[i+1:]
}

// typeRunes types s a rune at a time, as a keyboard does.
func typeRunes(tt *ui.Tester, s string) {
	for _, r := range s {
		tt.Type(string(r))
	}
}

func TestRichTextTyping(t *testing.T) {
	doc := NewDocument(Text{})
	tt, changed := richTester(t, doc)
	tt.Type("plain ")
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Type("bold")
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Type(" more")
	if got := runsOf(doc.Text()); got != "plain |*bold*| more" {
		t.Fatalf("runs %q", got)
	}
	if *changed == 0 {
		t.Fatal("typing reports no change")
	}
	// Typing at the end of bold continues it; at its start, it does not.
	doc.SetSelection(10, 10)
	tt.Frame()
	tt.Type("er")
	doc.SetSelection(6, 6)
	tt.Frame()
	tt.Type("x")
	if got := runsOf(doc.Text()); got != "plain x|*bolder*| more" {
		t.Fatalf("runs %q", got)
	}
}

func TestRichTextLinkEdges(t *testing.T) {
	doc := NewDocument(TextOf(Paragraph{Runs: []Run{
		{Text: "see "}, {Text: "docs", Attributes: Attributes{Link: "https://x"}}, {Text: " now"},
	}}))
	tt, _ := richTester(t, doc)
	doc.SetSelection(8, 8)
	tt.Frame()
	tt.Type("!")
	doc.SetSelection(6, 6)
	tt.Frame()
	tt.Type("o")
	if got := runsOf(doc.Text()); got != "see |[doocs]|! now" {
		t.Fatalf("runs %q", got)
	}
}

func TestRichTextCaretFormatIsNoStep(t *testing.T) {
	doc := NewDocument(NewText("hello"))
	tt, _ := richTester(t, doc)
	tt.Key(ui.Cmd, ui.KeyB)
	if doc.CanUndo() {
		t.Fatal("⌘B at a caret made a step of undo")
	}
	if f := doc.Formatting(); f.Bold != FormatOn {
		t.Fatalf("typing attributes not bold: %+v", f)
	}
	// Moving the caret forgets them.
	tt.Key(0, ui.KeyLeft)
	if doc.Formatting().Bold != FormatOff {
		t.Fatal("moving the caret kept the typing attributes")
	}
}

// Backspace takes a combining mark, or sara am, alone, and an emoji
// sequence whole.
func TestRichTextBackspaceMarks(t *testing.T) {
	for _, c := range []struct{ s, want string }{
		{"aนี้", "aนี"},
		{"ทำ", "ท"},
		{"❤️", ""},
	} {
		doc := NewDocument(TextOf(Paragraph{Runs: []Run{{Text: c.s}}}))
		tt, _ := richTester(t, doc)
		n := doc.Text().Len()
		doc.SetSelection(n, n)
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)
		if got := doc.Text().String(); got != c.want {
			t.Errorf("backspace in %q leaves %q, want %q", c.s, got, c.want)
		}
	}
}

func TestRichTextUndoRestoresAttributes(t *testing.T) {
	doc := NewDocument(TextOf(Paragraph{Runs: []Run{
		{Text: "a "}, {Text: "bold", Attributes: Attributes{Weight: 700}}, {Text: " word"},
	}}))
	tt, _ := richTester(t, doc)
	before := doc.Text()
	doc.SetSelection(2, 6)
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	if got := doc.Text().String(); got != "a  word" {
		t.Fatalf("deleted to %q", got)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if !doc.Text().Equal(before) {
		t.Fatalf("undo made %q", runsOf(doc.Text()))
	}
	if a, c := doc.Selection(); a != 2 || c != 6 {
		t.Fatalf("undo selected %d–%d", a, c)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if got := doc.Text().String(); got != "a  word" {
		t.Fatalf("redo made %q", got)
	}
}

func TestRichTextFormatUndo(t *testing.T) {
	doc := NewDocument(NewText("one two"))
	tt, _ := richTester(t, doc)
	doc.SetSelection(4, 7)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyI)
	tt.Key(ui.Cmd, ui.KeyU)
	if got := runsOf(doc.Text()); got != "one |~_two_~" {
		t.Fatalf("runs %q", got)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if got := runsOf(doc.Text()); got != "one |_two_" {
		t.Fatalf("after one undo %q", got)
	}
	if a, c := doc.Selection(); a != 4 || c != 7 {
		t.Fatalf("undo selected %d–%d", a, c)
	}
}

func TestRichTextLists(t *testing.T) {
	doc := NewDocument(Text{})
	tt, _ := richTester(t, doc)
	typeRunes(tt, "- milk")
	tt.Key(0, ui.KeyEnter)
	typeRunes(tt, "eggs")
	tt.Key(0, ui.KeyEnter)
	at := doc.Text()
	if got := at.String(); got != "milk\neggs\n" {
		t.Fatalf("text %q", got)
	}
	for i, want := range []ListKind{Bullets, Bullets, Bullets} {
		if got := at.ParagraphStyleAt(at.paraStart(i)).List; got != want {
			t.Fatalf("paragraph %d: list %d, want %d", i, got, want)
		}
	}
	// Enter on an empty item leaves the list.
	tt.Key(0, ui.KeyEnter)
	at = doc.Text()
	if at.String() != "milk\neggs\n" || at.ParagraphStyleAt(at.Len()).List != NoList {
		t.Fatalf("%q %+v", at.String(), at.ParagraphStyleAt(at.Len()))
	}
	// Tab indents an item, Backspace at its start outdents it, then takes
	// it out of the list.
	doc.SetSelection(5, 5)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	if got := doc.Text().ParagraphStyleAt(5).Indent; got != 1 {
		t.Fatalf("indent %d", got)
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Key(0, ui.KeyBackspace)
	if st := doc.Text().ParagraphStyleAt(5); st.List != NoList || st.Indent != 0 {
		t.Fatalf("style %+v", st)
	}
}

func TestRichTextHeadings(t *testing.T) {
	doc := NewDocument(Text{})
	tt, _ := richTester(t, doc)
	typeRunes(tt, "## Title")
	tt.Key(0, ui.KeyEnter)
	typeRunes(tt, "body")
	at := doc.Text()
	if at.String() != "Title\nbody" || at.ParagraphStyleAt(0).Heading != 2 || at.ParagraphStyleAt(7).Heading != 0 {
		t.Fatalf("%q %+v %+v", at.String(), at.ParagraphStyleAt(0), at.ParagraphStyleAt(7))
	}
	// Undo takes the shortcut back to what was typed.
	doc2 := NewDocument(Text{})
	tt2, _ := richTester(t, doc2)
	typeRunes(tt2, "# ")
	tt2.Key(ui.Cmd, ui.KeyZ)
	if got := doc2.Text(); got.String() != "# " || got.ParagraphStyleAt(0).Heading != 0 {
		t.Fatalf("undo of the shortcut: %q", got.String())
	}
}

func TestRichTextInlineShortcuts(t *testing.T) {
	doc := NewDocument(Text{})
	tt, _ := richTester(t, doc)
	typeRunes(tt, "a **big** and `x` then")
	if got := runsOf(doc.Text()); got != "a |*big*| and |`x`| then" {
		t.Fatalf("runs %q", got)
	}
}

// TestRichTextInlineShortcutAtTheEnd checks that a mark closed at the end
// of the text leaves the end as it was: a list the next line's "- " makes
// starts plain, not in the format of the marks.
func TestRichTextInlineShortcutAtTheEnd(t *testing.T) {
	for _, c := range []struct{ typed, want string }{
		{"see **Belem** today", "see |*Belem*| today\na"},
		{"see **Belem**", "see |*Belem*|\na"},
		{"see _Belem_", "see |_Belem_|\na"},
	} {
		doc := NewDocument(Text{})
		tt, _ := richTester(t, doc)
		typeRunes(tt, c.typed)
		tt.Key(0, ui.KeyEnter)
		typeRunes(tt, "- a")
		if got := runsOf(doc.Text()); got != c.want {
			t.Errorf("after %q: runs %q, want %q", c.typed, got, c.want)
		}
	}
}

func TestRichTextCompose(t *testing.T) {
	doc := NewDocument(NewText("ab"))
	tt, _ := richTester(t, doc)
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Compose("ni", 2)
	tt.Compose("你", 1)
	tt.Compose("", 0)
	tt.Type("你")
	if got := runsOf(doc.Text()); got != "ab|*你*" {
		t.Fatalf("runs %q", got)
	}
}

func TestRichTextAppCommands(t *testing.T) {
	doc := NewDocument(NewText("first\nsecond"))
	tt, _ := richTester(t, doc)
	doc.SetSelection(0, 3)
	doc.ToggleBold()
	doc.SetHeading(1)
	tt.Frame()
	at := doc.Text()
	if runsOf(at) != "*fir*|st\nsecond" || at.ParagraphStyleAt(0).Heading != 1 {
		t.Fatalf("%q %+v", runsOf(at), at.ParagraphStyleAt(0))
	}
	// The editor follows: typing replaces the selection the app set.
	tt.Type("X")
	if got := runsOf(doc.Text()); got != "*X*|st\nsecond" {
		t.Fatalf("runs %q", got)
	}
}

// TestRichTextEdgesAsNSTextView checks the edges a Swift probe measured of
// NSTextView on macOS 27: Enter and Backspace after bold keep typing bold,
// a link extends only inside, never at its start.
func TestRichTextEdgesAsNSTextView(t *testing.T) {
	bold := Attributes{Weight: 700}
	link := Attributes{Link: "https://x"}
	cases := []struct {
		name  string
		text  Text
		caret int
		keys  func(tt *ui.Tester)
		want  string
	}{
		{"enter at the end of bold", TextOf(Paragraph{Runs: []Run{{Text: "plain "}, {Text: "bold", Attributes: bold}}}, Paragraph{Runs: []Run{{Text: "next"}}}), 10,
			func(tt *ui.Tester) { tt.Key(0, ui.KeyEnter); typeRunes(tt, "x") }, "plain |*bold\nx\n*|next"},
		{"backspace a bold character", TextOf(Paragraph{Runs: []Run{{Text: "plain "}, {Text: "B", Attributes: bold}}}), 7,
			func(tt *ui.Tester) { tt.Key(0, ui.KeyBackspace); typeRunes(tt, "x") }, "plain |*x*"},
		{"the start of a link", TextOf(Paragraph{Runs: []Run{{Text: "see "}, {Text: "docs", Attributes: link}}}), 4,
			func(tt *ui.Tester) { typeRunes(tt, "x") }, "see x|[docs]"},
		{"a link starting a paragraph", TextOf(Paragraph{Runs: []Run{{Text: "docs", Attributes: link}, {Text: " now"}}}), 0,
			func(tt *ui.Tester) { typeRunes(tt, "x") }, "x|[docs]| now"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			doc := NewDocument(c.text)
			tt, _ := richTester(t, doc)
			doc.SetSelection(c.caret, c.caret)
			tt.Frame()
			c.keys(tt)
			if got := runsOf(doc.Text()); got != c.want {
				t.Fatalf("runs %q, want %q", got, c.want)
			}
		})
	}
}

// TestRichTextTypingIsOneStep types a word and undoes it whole, as
// NSTextView and TextArea do.
func TestRichTextTypingIsOneStep(t *testing.T) {
	doc := NewDocument(NewText(""))
	tt, _ := richTester(t, doc)
	typeRunes(tt, "abc")
	tt.Key(ui.Cmd, ui.KeyZ)
	if got := doc.Text().String(); got != "" {
		t.Fatalf("one undo left %q", got)
	}
}

// TestRichTextComposeUndo checks that undo takes back what an input method
// committed at a caret, not the typing before it too.
func TestRichTextComposeUndo(t *testing.T) {
	doc := NewDocument(Text{})
	tt, _ := richTester(t, doc)
	typeRunes(tt, "hello")
	tt.Key(0, ui.KeyLeft)
	tt.Key(0, ui.KeyRight)
	tt.Compose("ni", 2)
	tt.Type("你")
	if got := doc.Text().String(); got != "hello你" {
		t.Fatalf("text %q", got)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if got := doc.Text().String(); got != "hello" {
		t.Fatalf("after undo %q, want %q", got, "hello")
	}
}

// TestRichTextEnterAtCheckedTask checks that Enter at the start of a
// checked task keeps it checked, with an empty item above, as Notes.
func TestRichTextEnterAtCheckedTask(t *testing.T) {
	doc := NewDocument(TextOf(Paragraph{Runs: []Run{{Text: "done"}}, Style: ParagraphStyle{List: Tasks, Checked: true}}))
	tt, _ := richTester(t, doc)
	doc.SetSelection(0, 0)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	at := doc.Text()
	if at.String() != "\ndone" || at.ParagraphStyleAt(0).Checked || !at.ParagraphStyleAt(1).Checked {
		t.Fatalf("%q: checked %v, %v", at.String(), at.ParagraphStyleAt(0).Checked, at.ParagraphStyleAt(1).Checked)
	}
}

// TestRichTextUnderscoreInWord checks that snake_case stays as typed.
func TestRichTextUnderscoreInWord(t *testing.T) {
	doc := NewDocument(Text{})
	tt, _ := richTester(t, doc)
	typeRunes(tt, "snake_case_name and _this_")
	if got := runsOf(doc.Text()); got != "snake_case_name and |_this_" {
		t.Fatalf("runs %q", got)
	}
}

// TestRichTextParagraphKeys checks moving by paragraphs: ⌥↑↓ on macOS,
// Ctrl+↑↓ elsewhere.
func TestRichTextParagraphKeys(t *testing.T) {
	doc := NewDocument(NewText("one two\nthree four\nfive"))
	tt, _ := richTester(t, doc)
	mod := ui.Ctrl
	if runtime.GOOS == "darwin" {
		mod = ui.Alt
	}
	doc.SetSelection(12, 12)
	tt.Frame()
	tt.Key(mod, ui.KeyUp)
	if _, c := doc.Selection(); c != 8 {
		t.Fatalf("up to %d, want 8", c)
	}
	tt.Key(mod, ui.KeyUp)
	if _, c := doc.Selection(); c != 0 {
		t.Fatalf("up again to %d, want 0", c)
	}
	tt.Key(mod, ui.KeyDown)
	want := 7 // the end of the paragraph on macOS
	if runtime.GOOS != "darwin" {
		want = 8 // the start of the next elsewhere
	}
	if _, c := doc.Selection(); c != want {
		t.Fatalf("down to %d, want %d", c, want)
	}
}

// TestRichTextVerticalCollapsesSelection checks that a plain Up or Down
// collapses a non-empty selection to its start (up) or end (down) before
// moving vertically, while Shift+Up/Down keeps extending from the caret.
func TestRichTextVerticalCollapsesSelection(t *testing.T) {
	doc := NewDocument(NewText("one\ntwo\nthree\nfour"))
	tt, _ := richTester(t, doc)

	// Backward selection from paragraph 2 ("th|ree") to paragraph 0 ("o|ne"):
	// plain Down collapses to the selection end in paragraph 2 and steps to paragraph 3.
	doc.SetSelection(10, 1)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	if a, c := doc.Selection(); a != c || doc.Text().paraAt(c) != 3 {
		t.Fatalf("backward selection + Down = (%d, %d) in paragraph %d, want collapsed in paragraph 3", a, c, doc.Text().paraAt(c))
	}

	// Forward selection from paragraph 1 ("t|wo") to paragraph 3 ("fo|ur"):
	// plain Up collapses to the selection start in paragraph 1 and steps to paragraph 0.
	doc.SetSelection(5, 16)
	tt.Frame()
	tt.Key(0, ui.KeyUp)
	if a, c := doc.Selection(); a != c || doc.Text().paraAt(c) != 0 {
		t.Fatalf("forward selection + Up = (%d, %d) in paragraph %d, want collapsed in paragraph 0", a, c, doc.Text().paraAt(c))
	}

	// Same-line backward selection on a uniform line: plain Down collapses
	// to the end of the selection so x stays at the line end, and plain
	// Up on a forward selection collapses to the start so x stays at 0.
	sameDoc := NewDocument(NewText("aaa\naaa\naaa"))
	st, _ := richTester(t, sameDoc)
	sameDoc.SetSelection(7, 4)
	st.Frame()
	st.Key(0, ui.KeyDown)
	if a, c := sameDoc.Selection(); a != c || c != 11 {
		t.Fatalf("same-line backward selection + Down = (%d, %d), want (11, 11)", a, c)
	}
	sameDoc.SetSelection(4, 7)
	st.Frame()
	st.Key(0, ui.KeyUp)
	if a, c := sameDoc.Selection(); a != c || c != 0 {
		t.Fatalf("same-line forward selection + Up = (%d, %d), want (0, 0)", a, c)
	}

	// Shift+Up still extends from the caret rather than collapsing.
	doc.SetSelection(5, 16)
	tt.Frame()
	tt.Key(ui.Shift, ui.KeyUp)
	if a, c := doc.Selection(); a != 5 || doc.Text().paraAt(c) != 2 {
		t.Fatalf("forward selection + Shift+Up = (%d, %d) in paragraph %d, want anchor 5 and caret in paragraph 2", a, c, doc.Text().paraAt(c))
	}

	t.Run("soft-wrap-boundary-affinity", func(t *testing.T) {
		// Paragraph 0 is "top"; paragraph 1 wraps across at least three visual
		// lines in a narrow 200px viewport.
		wrapDoc := NewDocument(NewText("top\n" + strings.Repeat("会议", 40)))
		wt, _ := editorTester(t, wrapDoc, 200, 400)
		focusEditor(t, wt)

		p1Start := 4 // after "top\n"
		wrapDoc.SetSelection(p1Start, p1Start)
		wt.Frame()
		wt.Key(0, ui.KeyEnd)
		_, line0End := wrapDoc.Selection()
		wt.Key(0, ui.KeyDown)
		_, line1End := wrapDoc.Selection()
		wt.Key(0, ui.KeyDown)
		_, line2End := wrapDoc.Selection()
		if !(p1Start < line0End && line0End < line1End && line1End < line2End) {
			t.Fatalf("expected >= 3 wrapped lines in paragraph 1, got ends (%d, %d, %d)", line0End, line1End, line2End)
		}

		// Forward selection ending at soft-wrap boundary (Home, Shift+End):
		// v.affinity is TextUpstream on line 0; plain Down must preserve it so
		// it steps onto line 1 instead of flipping to TextDownstream and
		// skipping to line 2.
		wrapDoc.SetSelection(p1Start, p1Start)
		wt.Frame()
		wt.Key(0, ui.KeyHome)
		wt.Key(ui.Shift, ui.KeyEnd)
		if a, c := wrapDoc.Selection(); a != p1Start || c != line0End {
			t.Fatalf("Home + Shift+End = (%d, %d), want (%d, %d)", a, c, p1Start, line0End)
		}
		wt.Key(0, ui.KeyDown)
		if a, c := wrapDoc.Selection(); a != c || c != line1End {
			t.Fatalf("soft-wrap forward selection + Down = (%d, %d), want (%d, %d) on line 1 (line 2 end is %d)", a, c, line1End, line1End, line2End)
		}

		// Backward selection whose caret (start edge) sits at the soft-wrap
		// boundary with TextUpstream: plain Up must preserve v.affinity on
		// v.caret so it steps up into paragraph 0 ("top") instead of flipping
		// to TextDownstream on line 1 and moving back onto line 0.
		wrapDoc.SetSelection(line0End+1, line0End+1)
		wt.Frame()
		wt.Key(ui.Shift, ui.KeyLeft) // (line0End, TextDownstream) on line 1
		wt.Key(ui.Shift, ui.KeyLeft) // (line0End, TextUpstream) on line 0
		if a, c := wrapDoc.Selection(); a != line0End+1 || c != line0End {
			t.Fatalf("Shift+Left across wrap = (%d, %d), want (%d, %d)", a, c, line0End+1, line0End)
		}
		wt.Key(0, ui.KeyUp)
		if a, c := wrapDoc.Selection(); a != c || wrapDoc.Text().paraAt(c) != 0 {
			t.Fatalf("soft-wrap backward selection + Up = (%d, %d) in paragraph %d, want collapsed in paragraph 0", a, c, wrapDoc.Text().paraAt(c))
		}
	})

	t.Run("resets-stale-desired-x", func(t *testing.T) {
		desiredDoc := NewDocument(NewText("aaaaaa\naaaaaa\naaaaaa"))
		dt, _ := richTester(t, desiredDoc)

		// Down from col 0 sets v.desiredX to col 0 and v.hasDesired = true.
		// Shift+End selects to the end of line 1 without clearing v.hasDesired.
		// Plain Down must collapse to line 1 end and reset v.hasDesired so it
		// steps to the end of line 2 (20), not col 0 of line 2 (14).
		desiredDoc.SetSelection(0, 0)
		dt.Frame()
		dt.Key(0, ui.KeyDown)
		if a, c := desiredDoc.Selection(); a != 7 || c != 7 {
			t.Fatalf("Down from 0 = (%d, %d), want (7, 7)", a, c)
		}
		dt.Key(ui.Shift, ui.KeyEnd)
		if a, c := desiredDoc.Selection(); a != 7 || c != 13 {
			t.Fatalf("Shift+End = (%d, %d), want (7, 13)", a, c)
		}
		dt.Key(0, ui.KeyDown)
		if a, c := desiredDoc.Selection(); a != c || c != 20 {
			t.Fatalf("Down after stale desiredX + Shift+End = (%d, %d), want (20, 20)", a, c)
		}

		// Symmetric upward case: Down from line 0 end sets v.desiredX to line end;
		// Shift+Home selects backward to col 0 without clearing v.hasDesired;
		// plain Up must collapse to col 0 and step to 0, not line 0 end (6).
		desiredDoc.SetSelection(6, 6)
		dt.Frame()
		dt.Key(0, ui.KeyDown)
		if a, c := desiredDoc.Selection(); a != 13 || c != 13 {
			t.Fatalf("Down from 6 = (%d, %d), want (13, 13)", a, c)
		}
		dt.Key(ui.Shift, ui.KeyHome)
		if a, c := desiredDoc.Selection(); a != 13 || c != 7 {
			t.Fatalf("Shift+Home = (%d, %d), want (13, 7)", a, c)
		}
		dt.Key(0, ui.KeyUp)
		if a, c := desiredDoc.Selection(); a != c || c != 0 {
			t.Fatalf("Up after stale desiredX + Shift+Home = (%d, %d), want (0, 0)", a, c)
		}
	})
}

func TestRichTextCJKWords(t *testing.T) {
	word := ui.Ctrl
	if runtime.GOOS == "darwin" {
		word = ui.Alt
	}
	doc := NewDocument(TextOf(Paragraph{Runs: []Run{{Text: "Go语言，今日は"}}}))
	tt, _ := richTester(t, doc)
	tt.Key(word, ui.KeyBackspace)
	if got := doc.Text().String(); got != "Go语言，今日" {
		t.Fatalf("word backspace left %q", got)
	}
	for _, want := range []int{6, 5, 3, 2, 0} {
		tt.Key(word, ui.KeyLeft)
		if a, c := doc.Selection(); a != want || c != want {
			t.Fatalf("word left went to %d–%d, want %d", a, c, want)
		}
	}
}

// OnKey is asked first: a key it takes does nothing in the editor, and one it lets go is the editor's as before.
func TestRichTextOnKey(t *testing.T) {
	doc := NewDocument(NewText("one\ntwo"))
	var asked []ui.Key
	tt, _ := editorTester(t, doc, 500, 400, EditorOptions{OnKey: func(k ui.Key, _ ui.Modifiers) bool {
		asked = append(asked, k)
		return k == ui.KeyDown || k == ui.KeyEnter
	}})
	focusEditor(t, tt)
	doc.SetSelection(1, 1)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	if _, c := doc.Selection(); c != 1 || doc.Text().String() != "one\ntwo" {
		t.Fatalf("a key taken by OnKey moved or changed the text: caret %d, %q", c, doc.Text().String())
	}
	tt.Key(0, ui.KeyRight)
	if _, c := doc.Selection(); c != 2 {
		t.Fatalf("a key let go is not the editor's: caret %d", c)
	}
	if len(asked) != 3 {
		t.Fatalf("asked about %v", asked)
	}
	// what OnKey does to the document is kept: the editor does not give its own selection back over it
	tt2, _ := editorTester(t, doc, 500, 400, EditorOptions{OnKey: func(k ui.Key, _ ui.Modifiers) bool {
		if k == ui.KeyEnter {
			doc.Edit(func(ed *Edit) { ed.Replace(0, 3, NewText("ONE")); ed.Select(1, 1) })
			return true
		}
		return false
	}})
	focusEditor(t, tt2)
	doc.SetSelection(3, 3)
	tt2.Frame()
	tt2.Key(0, ui.KeyEnter)
	tt2.Frame()
	if _, c := doc.Selection(); c != 1 || doc.Text().String() != "ONE\ntwo" {
		t.Fatalf("what OnKey did was undone: caret %d, %q", c, doc.Text().String())
	}
}

// Redo puts the caret where a paste or typing over a selection left it,
// as undo puts back the selection it replaced.
func TestRichTextRedoPutsCaretAfterReplacedSelection(t *testing.T) {
	for _, tc := range []struct {
		name string
		a, z int
		act  func(tt *ui.Tester)
	}{
		{"paste over a forward selection", 2, 8, func(tt *ui.Tester) {
			tt.SetClipboardData(clipboardData(NewText("X")))
			tt.Key(ui.Cmd, ui.KeyV)
		}},
		{"paste over a backward selection", 8, 2, func(tt *ui.Tester) {
			tt.SetClipboardData(clipboardData(NewText("X")))
			tt.Key(ui.Cmd, ui.KeyV)
		}},
		{"plain paste over a selection", 2, 8, func(tt *ui.Tester) {
			tt.SetClipboard("XY")
			tt.Key(ui.Cmd, ui.KeyV)
		}},
		{"typing over a selection", 2, 8, func(tt *ui.Tester) { tt.Type("X") }},
	} {
		doc := NewDocument(NewText("hello world"))
		tt, _ := richTester(t, doc)
		doc.SetSelection(tc.a, tc.z)
		tt.Frame()
		tc.act(tt)
		wantA, wantZ := doc.Selection()
		tt.Key(ui.Cmd, ui.KeyZ)
		if a, z := doc.Selection(); a != tc.a || z != tc.z {
			t.Errorf("%s: undo selected %d,%d, want %d,%d", tc.name, a, z, tc.a, tc.z)
		}
		tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
		if a, z := doc.Selection(); a != wantA || z != wantZ {
			t.Errorf("%s: redo selected %d,%d, want %d,%d as the edit left", tc.name, a, z, wantA, wantZ)
		}
	}
}

// A paste is a step of undo of its own, even of one character right after
// typing, as NSTextView's: typing before it and after it stay apart.
func TestRichTextPasteIsItsOwnUndoStep(t *testing.T) {
	doc := NewDocument(Text{})
	tt, _ := richTester(t, doc)
	typeRunes(tt, "ab")
	tt.SetClipboard("x")
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Type("c")
	for _, want := range []string{"abx", "ab", ""} {
		tt.Key(ui.Cmd, ui.KeyZ)
		if got := doc.Text().String(); got != want {
			t.Fatalf("undo made %q, want %q", got, want)
		}
	}
}

// A rich format with no text in it, as the HTML some apps copy beside
// their plain text, gives way to the next format, not to an empty paste
// that deletes the selection.
func TestRichTextPasteSkipsEmptyFormats(t *testing.T) {
	for _, f := range []struct {
		format transfer.Format
		data   string
	}{
		{transfer.HTML, "<meta charset='utf-8'><!--StartFragment--><!--EndFragment-->"},
		{transfer.HTML, "<div></div>"},
		{RTF, `{\rtf1\ansi }`},
		{transfer.Markdown, "\n"},
	} {
		doc := NewDocument(NewText("hello"))
		tt, _ := richTester(t, doc)
		doc.SetSelection(1, 4)
		tt.Frame()
		tt.SetClipboardData(transfer.New(transfer.NewItem(
			transfer.Bytes(f.format, []byte(f.data)),
			transfer.Bytes(transfer.Text, []byte("xyz")),
		)))
		tt.Key(ui.Cmd, ui.KeyV)
		if got := doc.Text().String(); got != "hxyzo" {
			t.Errorf("pasted %s %q: made %q, want %q from the plain text", f.format, f.data, got, "hxyzo")
		}
	}
}

// Up and Down after a rich paste go from the caret's column after it, as
// after a plain one, not from a column they remembered before it.
func TestRichTextPasteForgetsColumn(t *testing.T) {
	for _, rich := range []bool{false, true} {
		doc := NewDocument(NewText("aaaaaaaaaa\nbb\naaaaaaaaaa"))
		tt, _ := richTester(t, doc)
		doc.SetSelection(10, 10)
		tt.Frame()
		tt.Key(0, ui.KeyDown) // the end of "bb", remembering column 10
		if rich {
			tt.SetClipboardData(clipboardData(NewText("X")))
		} else {
			tt.SetClipboard("X")
		}
		tt.Key(ui.Cmd, ui.KeyV)
		tt.Key(0, ui.KeyDown)
		if a, _ := doc.Selection(); a != 18 {
			t.Errorf("rich %v: Down after the paste went to %d, want 18, column 3 of the last line", rich, a)
		}
	}
}

// TestRichTextCodeBlockSpace checks that a code block's last line gets its
// space below back when the line after it leaves the block.
func TestRichTextCodeBlockSpace(t *testing.T) {
	doc := NewDocument(TextOf(
		Paragraph{Runs: []Run{{Text: "code"}}, Style: ParagraphStyle{CodeBlock: true}},
		Paragraph{Style: ParagraphStyle{CodeBlock: true}},
		Paragraph{Runs: []Run{{Text: "after"}}},
	))
	tt, _ := richTester(t, doc)
	doc.SetSelection(5, 5)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	doc.SetSelection(doc.Text().Len(), doc.Text().Len())
	tt.Frame()
	got := tt.TextInputState().Caret
	fresh := NewDocument(doc.Text())
	ft, _ := richTester(t, fresh)
	want := ft.TextInputState().Caret
	if got.Y != want.Y {
		t.Fatalf("last line at y %v, want %v as laid out afresh", got.Y, want.Y)
	}
}

// TestRichTextLinkOpensSafely clicks links: only those ui.SafeToOpen
// allows open, as "calc" would run a program on Windows.
func TestRichTextLinkOpensSafely(t *testing.T) {
	doc := NewDocument(TextOf(
		Paragraph{Runs: []Run{{Text: "run", Attributes: Attributes{Link: "calc"}}}},
		Paragraph{Runs: []Run{{Text: "site", Attributes: Attributes{Link: "https://example.com"}}}},
	))
	tt, _ := richTester(t, doc)
	for y := float32(2); y < 80; y += 6 { // apart, so that no click is a double click
		tt.MoveTo(ui.Point{X: 16, Y: y})
		if tt.Cursor() == style.CursorPointer {
			tt.ClickAt(ui.Point{X: 16, Y: y})
		}
	}
	got := tt.OpenedURLs()
	if len(got) == 0 || slices.ContainsFunc(got, func(u string) bool { return u != "https://example.com" }) {
		t.Errorf("opened %q", got)
	}
}
