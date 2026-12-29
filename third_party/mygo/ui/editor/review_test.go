package editor

import (
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Regressions found by reviewing the editor.

// Clicking a completion other than the last chose it while the rows after
// it were still being built from the list it closed.
func TestReviewCompletionClickMiddle(t *testing.T) {
	ct := newEditorTest(t, "go", "|")
	ct.st.OnCompletion = func(r CompletionRequest) {
		ct.st.ShowCompletions(r.Offset-len(r.Prefix), []Completion{{Label: "alpha"}, {Label: "alpine"}, {Label: "alps"}})
	}
	ct.typ("al")
	if err := ct.tt.Click("alpha"); err != nil {
		t.Fatal(err)
	}
	ct.want("alpha|")
}

// The lines a highlighter reports final hold the tokens a fresh
// tokenization gives, whatever edits and passes came before: a pass that
// stopped short left lines past it unknown, which a later edit's
// converging must not confirm.
func TestReviewHighlighterConfirmed(t *testing.T) {
	lang := LanguageNamed("go")
	pieces := []string{"/*", "*/", "\n", "x := 1", "`", "\"", "y", "\n\n"}
	for seed := range uint64(300) {
		r := rand.New(rand.NewPCG(seed, 7))
		lines := make([]string, 80)
		for i := range lines {
			lines[i] = "x := 1"
		}
		buf := NewBuffer(strings.Join(lines, "\n"))
		buf.SetLanguage(lang)
		for step := range 12 {
			h := buf.highlighter()
			h.Highlight(r.IntN(buf.LineCount()), time.Second)
			off := r.IntN(buf.Len() + 1)
			end := min(buf.Len(), off+r.IntN(4))
			buf.Edit(Edit{Start: off, End: end, Text: pieces[r.IntN(len(pieces))]})
			h = buf.highlighter()
			h.Highlight(r.IntN(buf.LineCount()), time.Second)
			var state uint64
			for i := range buf.LineCount() {
				want, next := lang.Tokenizer.Tokenize(buf.Line(i), state, nil)
				state = next
				got, ok := h.Tokens(i, buf.Line(i), nil)
				if ok && !slices.Equal(got, want) {
					t.Fatalf("seed %d step %d: line %d final with %v, want %v", seed, step, i, got, want)
				}
			}
		}
	}
}

// Diagnostics given for a version are moved through the edits since, a
// new buffer's version 0 too, and keep End at or after Start.
func TestReviewDiagnosticsVersionZero(t *testing.T) {
	ct := newEditorTest(t, "go", "|abc def")
	v0 := ct.st.Buffer.Version()
	ct.typ("xx")
	ct.st.SetDiagnostics(v0, []Diagnostic{{Start: 4, End: 7}})
	d := ct.st.Diagnostics()[0]
	if got := ct.st.Buffer.Slice(d.Start, d.End); got != "def" {
		t.Fatalf("diagnostic covers %q, want def", got)
	}
}

// Several insertions at one offset: a left-biased offset stays before
// them all.
func TestReviewMapOffsetInsertions(t *testing.T) {
	b := NewBuffer("ab")
	b.Edit(Edit{1, 1, "X"}, Edit{1, 1, "Y"})
	cs, _, _ := b.changesSince(0)
	if got := mapOffset(1, cs[0], biasLeft); got != 1 {
		t.Fatalf("left of two insertions at 1: %d, want 1", got)
	}
	if got := mapOffset(1, cs[0], biasRight); got != 3 {
		t.Fatalf("right of two insertions at 1: %d, want 3", got)
	}
	ct := newEditorTest(t, "go", "[abc][de]")
	ct.typ("(")
	ct.want("([abc])([de])")
}

// A selection keeps what it holds as text is inserted at its edges, by
// another editor or a command that leaves the selections to the buffer.
func TestReviewSelectionBias(t *testing.T) {
	buf := NewBuffer("hello world")
	a, b := &State{Buffer: buf}, &State{Buffer: buf}
	tt := newTester(func() {
		ui.Row().Style(fillStyle).Children(func() {
			View(a).Style(style.Grow(1))
			View(b).Style(style.Grow(1))
		})
	}, 800, 300)
	tt.Frame()
	b.Select(0, 5)
	a.Select(5, 5)
	tt.Frame()
	a.Insert("X")
	tt.Frame()
	if s := b.Selection(); s.Start() != 0 || s.End() != 5 {
		t.Fatalf("b's selection %+v grew over what a typed", s)
	}
	ct := newEditorTest(t, "go", "x := [foo]")
	ct.run(ToggleBlockComment)
	ct.want("x := /* [foo] */")
}

// Undo Selection takes back selections moved through the edits since.
func TestReviewUndoSelectionMapped(t *testing.T) {
	ct := newEditorTest(t, "", "abc def|")
	ct.st.Select(0, 0)
	ct.tt.Frame()
	ct.typ("XX")
	ct.key(ui.Cmd, ui.KeyU)
	ct.want("XXabc def|")
}

// Find in the selection: the selection found in moves with the edits,
// so that replacing stays within it.
func TestReviewFindScopeMoves(t *testing.T) {
	ct := newEditorTest(t, "", "[aaa aaa aaa] aaa")
	f := &ct.st.ed.find
	ct.run(FindInSelection)
	f.query, f.replace, f.stale = "aaa", "b", true
	ct.tt.Frame()
	for range 4 {
		f.replaceOne(&ct.st.ed)
		ct.tt.Frame()
	}
	if got := ct.st.Buffer.String(); got != "b b b aaa" {
		t.Fatalf("replaced in the selection: %q", got)
	}
}

// The scope filter keeps matches inside one selection, without letting a
// boundary-crossing candidate swallow a valid match inside a selection.
func TestReviewFindScopeBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, text, query string
		want              []diffRange
	}{
		{"adjacent", "[a][b]--[ab]", "ab", []diffRange{{4, 6}}},
		{"overlapping candidate", "a[aa]--[zz]", "aa", []diffRange{{1, 3}}},
		{"sparse", strings.Repeat("[abc] ", 32) + "[needle] needle", "needle", []diffRange{{128, 134}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ct := newEditorTest(t, "", tc.text)
			ct.run(FindInSelection)
			ct.st.SetFindQuery(FindQuery{Text: tc.query, CaseSensitive: true})
			ct.st.FindMatches()
			if got := ct.st.ed.find.matches; !slices.Equal(got, tc.want) {
				t.Fatalf("matches = %v, want %v", got, tc.want)
			}
		})
	}
}

// A scope that collapsed during an edit is still a restriction, not a
// request to search the entire buffer.
func TestReviewFindScopeCollapsed(t *testing.T) {
	ct := newEditorTest(t, "", "[a]-[a]")
	ct.run(FindInSelection)
	ct.st.SetFindQuery(FindQuery{Text: "a", CaseSensitive: true})
	if n, _ := ct.st.FindMatches(); n != 2 {
		t.Fatalf("initial matches = %d, want 2", n)
	}
	ct.st.Buffer.Edit(Edit{Start: 0, End: 3, Text: "a"})
	ct.st.SetFindQuery(FindQuery{Text: "a", CaseSensitive: true})
	if n, _ := ct.st.FindMatches(); n != 0 {
		t.Fatalf("matches after collapsing selections = %d, want 0", n)
	}
	scope := ct.st.ed.find.scope
	if len(scope) != 2 || !scope[0].empty() || !scope[1].empty() {
		t.Fatalf("scope = %v, want two collapsed selections", scope)
	}
}

// An editor scrolled down stays on the lines it shows as another editor
// of the buffer adds lines above them.
func TestReviewScrollAnchorMoves(t *testing.T) {
	lines := make([]string, 200)
	for i := range lines {
		lines[i] = "line " + strings.Repeat("x", i%7)
	}
	buf := NewBuffer(strings.Join(lines, "\n"))
	a, b := &State{Buffer: buf}, &State{Buffer: buf}
	tt := newTester(func() {
		ui.Row().Style(fillStyle).Children(func() {
			focus(View(a).Style(style.Grow(1)))
			View(b).Style(style.Grow(1))
		})
	}, 800, 300)
	tt.Frame()
	b.ScrollTo(100)
	tt.Frame()
	top := func() string { return buf.Line(b.ed.view.heights.lineAt(b.ed.scrollY)) }
	before := top()
	a.Select(0, 0)
	tt.Frame()
	for range 5 {
		tt.Key(0, ui.KeyEnter)
	}
	tt.Frame()
	if got := top(); got != before {
		t.Fatalf("b's top line %q, was %q", got, before)
	}
}

// A language set after the first frame highlights the lines shown.
func TestReviewSetLanguageLate(t *testing.T) {
	ct := newEditorTest(t, "", "|func main() {}")
	ct.st.Buffer.SetLanguage(LanguageNamed("go"))
	ct.tt.Frame()
	ct.tt.Frame()
	if toks := ct.st.ed.view.line(0).toks; len(toks) == 0 || toks[0].Kind != TokenKeyword {
		t.Fatalf("tokens %v after setting the language", toks)
	}
}

// An editor not built while more edits than the log keeps were made
// follows them by the lines that changed, rather than keeping offsets of
// the old text.
func TestReviewFarBehindEditor(t *testing.T) {
	buf := NewBuffer("hello world\nsecond\n")
	a, b := &State{Buffer: buf}, &State{Buffer: buf}
	showB := true
	tt := newTester(func() {
		ui.Row().Style(fillStyle).Children(func() {
			focus(View(a).Style(style.Grow(1)))
			if showB {
				View(b).Style(style.Grow(1))
			}
		})
	}, 800, 300)
	tt.Frame()
	b.Select(len("hello world\n"), len("hello world\nsecond"))
	tt.Frame()
	showB = false
	a.Select(0, 0)
	tt.Frame()
	for range 300 {
		tt.Type("x")
	}
	showB = true
	tt.Frame()
	if got := b.SelectedText(); got != "second" {
		t.Fatalf("b selects %q, want second", got)
	}
}

func TestSingleLineSelection(t *testing.T) {
	for _, cmd := range []Command{SortLines, SortLinesCaseInsensitive, ReverseLines, UniqueLines} {
		t.Run(cmd.String(), func(t *testing.T) {
			for _, text := range []string{"c\n[b\n]a\nc", "c\nb[b]b\na\nc", "c\n|b|\na\nc"} {
				t.Run(text, func(t *testing.T) {
					ct := newEditorTest(t, "", text)
					if ct.st.Run(cmd) {
						t.Errorf("%s changed %q", cmd, text)
					}
					ct.want(text)
				})
			}
		})
	}
}

// Line commands with whole-line selections, as Cmd+L makes, and with
// adjacent carets.
func TestReviewLineCommands(t *testing.T) {
	ct := newEditorTest(t, "go", "one\n[two\n]three")
	ct.run(MoveLinesUp)
	ct.want("[two\n]one\nthree")
	ct = newEditorTest(t, "go", "[one\n]two\nthree")
	ct.run(MoveLinesDown)
	ct.want("two\n[one\n]three")
	ct = newEditorTest(t, "go", "one\n[two\n]three")
	ct.run(DuplicateLinesDown)
	ct.want("one\ntwo\n[two\n]three")
	ct = newEditorTest(t, "go", "one\n[two\n]three")
	ct.run(DuplicateLinesUp)
	ct.want("one\n[two\n]two\nthree")
	// Transposing at carets next to each other.
	ct = newEditorTest(t, "", "ab|c|d")
	ct.run(Transpose)
	if got := ct.st.Buffer.String(); len(got) != 4 {
		t.Fatalf("transposed into %q", got)
	}
	// Sorting keeps the lines selected.
	ct = newEditorTest(t, "", "[c\nb\na]")
	ct.run(SortLines)
	ct.want("[a\nb\nc]")
	// Select Line again extends to the next line.
	ct = newEditorTest(t, "", "o|ne\ntwo\nthree")
	ct.run(SelectLine)
	ct.run(SelectLine)
	ct.want("[one\ntwo\n]three")
	// Delete Line keeps the column.
	ct = newEditorTest(t, "", "one\ntw|o\nthree")
	ct.run(DeleteLine)
	ct.want("one\nth|ree")
	// A whole line moved down to the last ends with the text.
	ct = newEditorTest(t, "", "[one\n]two")
	ct.run(MoveLinesDown)
	ct.want("two\n[one]")
	// A caret stays at its place, at the start of the character that
	// came there.
	ct = newEditorTest(t, "", "語\n|a")
	ct.run(SortLines)
	ct.want("a\n|語")
	ct = newEditorTest(t, "", "é|\n")
	ct.run(ReverseLines)
	ct.want("\n|é")
	ct = newEditorTest(t, "", "\n\n|é ")
	ct.run(UniqueLines)
	ct.want("\n|é ")
}

// Carets in one word, or in a word with a selection, convert its case
// once, as one selection.
func TestReviewCaseOverlap(t *testing.T) {
	ct := newEditorTest(t, "", "ab|cd|ef")
	ct.run(Uppercase)
	ct.want("[ABCDEF]")
	ct = newEditorTest(t, "", "[ab]cd| ef")
	ct.run(Uppercase)
	ct.want("[ABCD] ef")
	ct = newEditorTest(t, "", "| | ")
	ct.run(SnakeCase)
	ct.want("|")
}

// Tab goes to the next tab stop past hard tabs, and indents the line of
// a selection, as Zed's.
func TestReviewTab(t *testing.T) {
	ct := newEditorTest(t, "python", "\tx|")
	ct.key(0, ui.KeyTab)
	ct.want("\tx   |")
	ct = newEditorTest(t, "python", "x = [foo]")
	ct.key(0, ui.KeyTab)
	ct.want("    x = [foo]")
}

// Turning soft wrap on scrolls back to the lines' start.
func TestReviewWrapResetsScrollX(t *testing.T) {
	ct := newEditorTest(t, "", "|"+strings.Repeat("word ", 100))
	ct.run(MoveLineEnd)
	ct.tt.Frame()
	ct.run(ToggleSoftWrap)
	ct.tt.Frame()
	ct.tt.Frame()
	if x := ct.st.ed.scrollX; x != 0 {
		t.Fatalf("scrolled %v sideways with soft wrap on", x)
	}
}

// Folding keeps carets on the line a fold starts at.
func TestReviewFoldCarets(t *testing.T) {
	ct := newEditorTest(t, "go", "func a() {\n\tx()\n}\nfunc b() {\n\ty|()\n}\n")
	ct.run(FoldAll)
	if p := ct.st.CursorPos(); p.Line != 3 {
		t.Fatalf("caret at %+v after Fold All, want line 3", p)
	}
	ct = newEditorTest(t, "", "[a\nb\nc\nd]\ne")
	ct.run(FoldSelection)
	ct.tt.Frame()
	if _, ok := ct.st.ed.caretRect(ct.st.Cursor()); !ok {
		t.Fatal("the caret is in the lines Fold Selection hid")
	}
}

// Go to line's column counts characters.
func TestReviewGoToColumn(t *testing.T) {
	ct := newEditorTest(t, "", "|héllo")
	ed := &ct.st.ed
	ed.goTo.show(ed)
	ed.goTo.text = "1:3"
	(&GoToLineBar{ed: ed}).Go()
	ct.tt.Frame()
	ct.typ("x")
	if got := ct.st.Buffer.String(); got != "héxllo" {
		t.Fatalf("typed at column 3: %q", got)
	}
}

// Finding scrolls sideways to the match it selects.
func TestReviewFindScrollsSideways(t *testing.T) {
	ct := newEditorTest(t, "", "|"+strings.Repeat("x", 300)+"needle")
	ct.st.Find("needle")
	ct.tt.Frame()
	ct.tt.Frame()
	cr, _ := ct.st.ed.caretRect(ct.st.Cursor())
	if cr.X < ct.st.ed.scrollX || cr.X > ct.st.ed.scrollX+ct.st.ed.r.W {
		t.Fatalf("match at x %v, view from %v", cr.X, ct.st.ed.scrollX)
	}
}

// Lua's --[[ comments are block comments.
func TestReviewLuaBlockComment(t *testing.T) {
	tk := LanguageNamed("lua").Tokenizer
	var state uint64
	var toks []Token
	for _, line := range []string{"--[[ a", "b ]]"} {
		toks, state = tk.Tokenize(line, state, toks[:0])
	}
	if len(toks) != 1 || toks[0].Kind != TokenComment {
		t.Fatalf("the second line of a block comment: %v", toks)
	}
}

// Moving sideways goes over a fold, rather than into it.
func TestReviewMoveOverFold(t *testing.T) {
	ct := newEditorTest(t, "go", "func a() {\n\tx()\n\ty()\n}\n")
	ct.st.Fold(0)
	ct.tt.Frame()
	ct.st.Select(10, 10)
	ct.tt.Frame()
	ct.key(0, ui.KeyRight)
	ct.tt.Frame()
	if len(ct.st.Folded()) != 1 || ct.st.CursorPos().Line != 3 {
		t.Fatalf("folds %v, caret %+v", ct.st.Folded(), ct.st.CursorPos())
	}
	ct.key(0, ui.KeyLeft)
	ct.tt.Frame()
	if len(ct.st.Folded()) != 1 || ct.st.Cursor() != 10 {
		t.Fatalf("back: folds %v, caret %d", ct.st.Folded(), ct.st.Cursor())
	}
}

// A suggestion goes as the caret moves, and the caret shows before it.
func TestReviewSuggestion(t *testing.T) {
	ct := newEditorTest(t, "", "abc|")
	ct.st.SetSuggestion(3, "defgh")
	ct.tt.Frame()
	ed := &ct.st.ed
	if cr, _ := ed.caretRect(3); cr.X > 3*ed.view.charWidth+1 {
		t.Fatalf("caret at x %v, after the suggestion", cr.X)
	}
	ct.key(0, ui.KeyLeft)
	if ed.suggestion != "" || len(ed.view.inlays) != 0 {
		t.Fatal("the suggestion stayed as the caret moved")
	}
}

// Trailing text at the end of a line, as a diagnostic or a blame, keeps the
// caret and a selection to the end before it; a hint there does not.
func TestReviewTrailingInlay(t *testing.T) {
	ct := newEditorTest(t, "", "abc|")
	ed := &ct.st.ed
	ct.st.SetInlays([]Inlay{{Offset: 3, Text: "  blame", Trailing: true}})
	ct.tt.Frame()
	l := ed.view.line(0)
	if d := l.toDisp(3, true); d != 3 {
		t.Fatalf("caret at displayed byte %d, after the trailing text", d)
	}
	if d := l.toDisp(3, false); d != 3 {
		t.Fatalf("range end at displayed byte %d, past the trailing text", d)
	}
	ct.st.SetInlays([]Inlay{{Offset: 3, Text: "  hint"}})
	ct.tt.Frame()
	if d := ed.view.line(0).toDisp(3, true); d != len("abc  hint") {
		t.Fatalf("caret at displayed byte %d, before the hint", d)
	}
	ct.st.SetSuggestion(3, "def")
	ct.st.SetInlays(nil)
	if len(ed.view.inlays) != 1 || ed.view.inlays[0].kind != 1 {
		t.Fatalf("inlays %+v, want the suggestion alone", ed.view.inlays)
	}
}

// Completing at several carets replaces the word typed only where it is.
func TestReviewCompletionCarets(t *testing.T) {
	ct := newEditorTest(t, "", "ab x|\nfoo|")
	ct.st.OnCompletion = func(r CompletionRequest) {
		ct.st.ShowCompletions(r.Offset-len(r.Prefix), []Completion{{Label: "fooBar"}})
	}
	ct.tt.Frame()
	ct.st.Run(ShowCompletions)
	ct.tt.Frame()
	ct.key(0, ui.KeyEnter)
	if got := ct.st.Buffer.String(); got != "ab xfooBar\nfooBar" {
		t.Fatalf("completed into %q", got)
	}
}

// Completions close when the caret goes elsewhere than by typing: the
// one accepted then went in where the word was typed, not at the caret,
// in place of the text from there to it.
func TestReviewCompletionCaretMoved(t *testing.T) {
	for _, c := range []struct {
		name string
		move func(ct *editorTest)
		want string
	}{
		{"a caret added below", func(ct *editorTest) { ct.run(AddCursorBelow) }, "one\nfo\n|\nth\n|ree\n"},
		{"a caret added above", func(ct *editorTest) { ct.run(AddCursorAbove) }, "on\n|e\nfo\n|\nthree\n"},
		{"the selection undone", func(ct *editorTest) { ct.run(UndoSelection) }, "\n|one\nfo\nthree\n"},
		{"the app's selection, after", func(ct *editorTest) { ct.st.Select(13, 13) }, "one\nfo\nthree\n\n|"},
		{"the app's selection, before", func(ct *editorTest) { ct.st.Select(1, 1) }, "o\n|ne\nfo\nthree\n"},
		{"typing and deleting", func(ct *editorTest) { ct.typ("o"); ct.key(0, ui.KeyBackspace) }, "one\nfooBar|\nthree\n"},
	} {
		ct := newEditorTest(t, "", "|one\nfo\nthree\n")
		ct.st.OnCompletion = func(r CompletionRequest) {
			ct.st.ShowCompletions(r.Offset-len(r.Prefix), []Completion{{Label: "fooBar"}})
		}
		ct.st.Select(6, 6)
		ct.tt.Frame()
		ct.run(ShowCompletions)
		if !ct.st.ed.complete.open() {
			t.Fatalf("%s: no completions", c.name)
		}
		c.move(ct)
		ct.tt.Frame()
		ct.key(0, ui.KeyEnter)
		if got := ct.show(); got != c.want {
			t.Errorf("%s: Enter gives %q, want %q", c.name, got, c.want)
		}
	}
}

// A regular expression's replacement expands its groups as found in the
// text, \B and all.
func TestReviewRegexReplace(t *testing.T) {
	ct := newEditorTest(t, "", "|fooBar bazQux")
	f := &ct.st.ed.find
	f.open, f.regex, f.caseSens, f.query, f.replace, f.stale = true, true, true, `\B([A-Z])`, "_$1", true
	f.replaceAll(&ct.st.ed)
	if got := ct.st.Buffer.String(); got != "foo_Bar baz_Qux" {
		t.Fatalf("replaced into %q", got)
	}
}

// A plain editor's regex find holds its anchors to the whole text, and
// never runs past it on the empty matches an anchored or starred pattern
// finds: $ of every line, ^ of every line, a* without an a at all, and a
// word edge once per word.
func TestEditorFindRegexAnchors(t *testing.T) {
	for _, tc := range []struct {
		text, query string
		n           int
	}{
		{"foo\nbar\n", `$`, 0}, // empty matches hold nothing, as they did
		{"foo\nbar\n", `^`, 0},
		{"bbb", `a*`, 0},        // no a at all, and never a step past the text
		{"aaa bbb", `a*`, 1},    // the run of a's, whole
		{"xxxx", `\bx`, 1},      // one word edge, not one per letter
		{"foo\nbar\n", `o$`, 1}, // the o before the first line's end
	} {
		ct := newEditorTest(t, "", "|"+tc.text)
		f := &ct.st.ed.find
		f.open, f.regex, f.query, f.stale = true, true, tc.query, true
		ct.st.Find(tc.query)
		ct.tt.Frame()
		ct.tt.Frame()
		if len(f.matches) != tc.n {
			t.Fatalf("%q of %q: %v matches, want %d", tc.query, tc.text, f.matches, tc.n)
		}
	}
}

// After edits, the matches found by searching only the lines changed are
// those of a search of the whole text.
func TestReviewIncrementalFind(t *testing.T) {
	pieces := []string{"cat", "Cat", " ", "\n", "dog", "ca", "t", "é", "catalog"}
	for seed := range uint64(150) {
		r := rand.New(rand.NewPCG(seed, 11))
		ct := newEditorTest(t, "", "|cat dog\ncat cat\nnothing\ncatalog Cat\n")
		f := &ct.st.ed.find
		ct.st.Find("cat")
		f.caseSens, f.wholeWord = r.IntN(2) == 0, r.IntN(2) == 0
		if r.IntN(3) == 0 {
			f.query = "é"
		}
		ct.tt.Frame()
		for step := range 15 {
			b := ct.st.Buffer
			off := r.IntN(b.Len() + 1)
			end := min(b.Len(), off+r.IntN(5))
			b.Edit(Edit{Start: off, End: end, Text: pieces[r.IntN(len(pieces))]})
			ct.tt.Frame()
			got := slices.Clone(f.matches)
			f.stale = true
			f.search(&ct.st.ed)
			if !slices.Equal(got, f.matches) {
				t.Fatalf("seed %d step %d: %q: found %v, a full search %v", seed, step, b.String(), got, f.matches)
			}
		}
	}
}

// Lines copied whole paste as lines, from several carets at one, and in
// another editor.
func TestReviewWholeLinePaste(t *testing.T) {
	ct := newEditorTest(t, "", "a|\nb|\nc")
	ct.key(ui.Cmd, ui.KeyC)
	ct.st.Select(5, 5)
	ct.key(ui.Cmd, ui.KeyV)
	ct.want("a\nb\na\nb\nc|")
	a := newEditorTest(t, "", "o|ne\ntwo")
	a.key(ui.Cmd, ui.KeyC)
	b := newEditorTest(t, "", "abc\nd|ef")
	b.tt.SetClipboard(a.tt.Clipboard())
	b.key(ui.Cmd, ui.KeyV)
	b.want("abc\none\nd|ef")
}

// Backspace takes a pair together only when the editor closed it.
func TestReviewBackspacePair(t *testing.T) {
	ct := newEditorTest(t, "go", "f(|)")
	ct.key(0, ui.KeyBackspace)
	ct.want("f|)")
}

// Select Next skips matches overlapping a selection.
func TestReviewSelectNextOverlap(t *testing.T) {
	ct := newEditorTest(t, "", "[aa]aa")
	ct.run(SelectNext)
	ct.run(SelectNext)
	ct.want("[aa][aa]")
}

// A flag is one character to the caret.
func TestReviewFlag(t *testing.T) {
	ct := newEditorTest(t, "", "|🇺🇸🇫🇷x")
	ct.run(MoveRight)
	ct.want("🇺🇸|🇫🇷x")
	ct.run(MoveRight)
	ct.want("🇺🇸🇫🇷|x")
	ct.key(0, ui.KeyBackspace)
	ct.want("🇺🇸|x")
}

// Text with \r\n line endings edits as lines ending in \n, and is
// written back with \r\n.
func TestReviewCRLF(t *testing.T) {
	ct := newEditorTest(t, "", "a|b\r\ncd")
	ct.run(MoveLineEnd)
	ct.typ("x")
	b := ct.st.Buffer
	if got := b.String(); got != "abx\ncd" {
		t.Fatalf("text %q", got)
	}
	var out strings.Builder
	b.WriteTo(&out)
	if out.String() != "abx\r\ncd" || b.LineEnding() != "\r\n" {
		t.Fatalf("written %q, line ending %q", out.String(), b.LineEnding())
	}
	ct = newEditorTest(t, "", "one\r\ntw|o\r\nthree")
	ct.key(ui.Cmd, ui.KeyC)
	ct.st.Select(1, 1)
	ct.key(ui.Cmd, ui.KeyV)
	ct.want("two\no|ne\ntwo\nthree")
}

// Text typed, put in by an input method or taken from a suggestion with
// \r\n line endings goes in with \n, as a paste's, the caret after it: a
// byte further for each line, it could be inside a character.
func TestReviewCRLFTyped(t *testing.T) {
	ct := newEditorTest(t, "", "a|語b|語")
	ct.tt.Type("x\r\ny\r\n")
	ct.want("ax\ny\n|語bx\ny\n|語")
	ct = newEditorTest(t, "", "ab|語")
	ct.st.ed.ReplaceText(&ui.TextInputRange{Start: 0, End: 1}, "x\r\ny")
	ct.tt.Frame()
	ct.want("x\ny|b語")
	ct = newEditorTest(t, "", "ab|語")
	ct.st.SetSuggestion(2, "x\r\ny")
	ct.tt.Frame()
	ct.key(0, ui.KeyTab)
	ct.want("abx\ny|語")
	// Replacing a match goes on from the end of what went in, to the
	// match after it.
	ct = newEditorTest(t, "", "[a]aa")
	f := &ct.st.ed.find
	f.query, f.replace, f.stale = "a", "\r\n", true
	ct.tt.Frame()
	f.replaceOne(&ct.st.ed)
	ct.tt.Frame()
	ct.want("\n[a]a")
}

// Set replaces the whole text at once, edits from other goroutines
// before or after it.
func TestReviewSetAtomic(t *testing.T) {
	b := NewBuffer("")
	done := make(chan bool)
	go func() {
		for range 2000 {
			b.Edit(Edit{Start: 0, End: 0, Text: "y"})
		}
		close(done)
	}()
	for {
		select {
		case <-done:
			return
		default:
		}
		b.Set("x")
		if n := strings.Count(b.String(), "x"); n > 1 {
			t.Fatalf("%d x after Set", n)
		}
	}
}

// Typing while another goroutine edits the buffer keeps every keystroke,
// in order.
func TestReviewConcurrentTyping(t *testing.T) {
	ct := newEditorTest(t, "", "|")
	b := ct.st.Buffer
	stop := make(chan bool)
	done := make(chan bool)
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
			}
			b.Edit(Edit{Start: 0, End: 0, Text: "z"})
			time.Sleep(20 * time.Microsecond)
		}
	}()
	letters := "abcdefghijklmnopqrstuvwxy"
	var typed strings.Builder
	for i := range 1500 {
		c := string(letters[i%len(letters)])
		typed.WriteString(c)
		ct.tt.Type(c)
	}
	close(stop)
	<-done
	got := strings.ReplaceAll(b.String(), "z", "")
	if got != typed.String() {
		t.Fatalf("typed %d letters, the text has %d of them: ...%q", typed.Len(), len(got), got[max(0, len(got)-40):])
	}
}

// A command that finds the buffer edited before its own edit runs again
// until its edit goes in, however many times another goroutine edits
// first: the letter typed is kept, not left out.
func TestReviewRetryUntilApplied(t *testing.T) {
	ct := newEditorTest(t, "", "|")
	ed, b := &ct.st.ed, ct.st.Buffer
	runs := 0
	ed.retry(func() bool {
		runs++
		if runs <= 6 {
			// As another goroutine, between the editor's look and its edit.
			b.Edit(Edit{Start: 0, End: 0, Text: "z"})
		}
		ed.insert("a")
		return true
	})
	if got := strings.ReplaceAll(b.String(), "z", ""); got != "a" {
		t.Fatalf("after %d runs the text has %q of the letter typed, want \"a\"", runs, got)
	}
}

// A caret placed in the text an edit made follows the edits another
// goroutine makes before the editor looks, even more of them than the
// buffer's log keeps.
func TestReviewSelsFollowPastLog(t *testing.T) {
	for _, n := range []int{3, logMax * 2} {
		b := NewBuffer("")
		b.Edit(Edit{Text: "abc"})
		b.mu.Lock()
		made, madeText := b.version, b.text
		b.mu.Unlock()
		for range n {
			b.Edit(Edit{Start: 0, End: 0, Text: "z"})
		}
		b.mu.Lock()
		to, toText := b.version, b.text
		b.mu.Unlock()
		sels := followSels(b, []sel{{anchor: 3, head: 3, goal: -1}}, made, madeText, to, toText)
		if want := toText.Len(); sels[0].head != want || sels[0].anchor != want {
			t.Fatalf("after %d edits: caret at %d, want the end, %d", n, sels[0].head, want)
		}
	}
}

// An input method composing in a range it names, with several carets,
// composes there alone and commits there.
func TestReviewMarkedRangeCarets(t *testing.T) {
	ct := newEditorTest(t, "", "e|\ne|")
	ed := &ct.st.ed
	ed.SetMarkedText(&ui.TextInputRange{Start: 2, End: 3}, "ab", ui.TextInputRange{Start: 2, End: 2})
	if got := ct.st.Buffer.String(); got != "e\nab" {
		t.Fatalf("marked into %q", got)
	}
	ed.ReplaceText(nil, "X")
	if got := ct.st.Buffer.String(); got != "e\nX" {
		t.Fatalf("committed into %q", got)
	}
}

// Undo and redo of a step of several edits give a highlighter each
// edit's own texts, as an incremental parser needs.
func TestReviewUndoHighlighterTexts(t *testing.T) {
	var bad []string
	lang := &Language{Name: "Check", Tokenizer: HighlighterFunc(func(text Snapshot, invalidate func()) Highlighter {
		return &checkingHighlighter{bad: &bad}
	})}
	ct := newEditorTest(t, "", "|")
	ct.st.Buffer.SetLanguage(lang)
	ct.tt.Frame()
	ct.typ("abc")
	ct.tt.Frame()
	ct.key(ui.Cmd, ui.KeyZ)
	ct.tt.Frame()
	ct.key(ui.Cmd|ui.Shift, ui.KeyZ)
	ct.tt.Frame()
	if len(bad) > 0 {
		t.Fatalf("edits that do not agree: %v", bad)
	}
}

// checkingHighlighter checks that each edit's old text and changes give
// its new text.
type checkingHighlighter struct{ bad *[]string }

func (h *checkingHighlighter) Edit(old, new Snapshot, changes []Change) {
	text := old.String()
	for i := len(changes) - 1; i >= 0; i-- {
		c := changes[i]
		text = text[:c.OldStart] + new.Slice(c.NewStart, c.NewEnd) + text[c.OldEnd:]
	}
	if text != new.String() {
		*h.bad = append(*h.bad, old.String()+" -> "+text+", not "+new.String())
	}
}
func (h *checkingHighlighter) Highlight(int, time.Duration) bool { return true }
func (h *checkingHighlighter) Tokens(_ int, _ string, dst []Token) ([]Token, bool) {
	return dst, true
}

func TestReplaceAllBatches(t *testing.T) {
	gap := strings.Repeat("z", 8192)
	before := strings.Repeat("id1 ID2\r\n", 900) + gap + "\rid3 id4\n"
	after := strings.Repeat("值1 值2\r\n", 900) + gap + "\r值3 值4\n"
	ct := newEditorTest(t, "", "|"+before)
	f := &ct.st.ed.find
	f.open, f.regex, f.caseSens, f.stale = true, true, false, true
	f.query, f.replace = `id(?P<num>[0-9]+)`, "值${num}"
	b := ct.st.Buffer
	f.replaceAll(&ct.st.ed)
	if written(t, b) != after {
		t.Fatal("replacement changed text or line endings")
	}
	if !b.Undo() || written(t, b) != before || b.CanUndo() {
		t.Fatal("one undo did not restore the original document")
	}
	if !b.Redo() || written(t, b) != after {
		t.Fatal("redo did not restore the replacements")
	}
}

// A selection does not cover a hint at either of its ends, only those
// inside it.
func TestSelectionSkipsEndHints(t *testing.T) {
	ct := newEditorTest(t, "", "|foo(x)")
	ct.st.SetInlays([]Inlay{{Offset: 3, Text: ": T"}, {Offset: 4, Text: "n: "}})
	ct.tt.Frame()
	l := ct.st.ed.view.line(0)
	for _, c := range []struct {
		a, b int
		want string
	}{{0, 3, "foo"}, {4, 5, "x"}, {0, 6, "foo: T(n: x)"}} {
		da, db := l.dispSpan(c.a, c.b)
		if got := l.disp[da:db]; got != c.want {
			t.Errorf("selection %d to %d covers %q, want %q", c.a, c.b, got, c.want)
		}
	}
}

// The caret stays before a hint on the text before it, and after one that
// leads the text that follows.
func TestSuffixHintCaret(t *testing.T) {
	ct := newEditorTest(t, "", "|foo(x)")
	ct.st.SetInlays([]Inlay{{Offset: 3, Text: ": T", Suffix: true}, {Offset: 4, Text: "n: "}})
	ct.tt.Frame()
	l := ct.st.ed.view.line(0)
	if got := l.disp[:l.toDisp(3, true)]; got != "foo" {
		t.Errorf("caret after a suffix hint shows after %q", got)
	}
	if got := l.disp[:l.toDisp(4, true)]; got != "foo: T(n: " {
		t.Errorf("caret at a parameter shows after %q", got)
	}
}

// The caret drawn for a selected word stays before its type hint, with text
// after the hint.
func TestSuffixHintCaretAfterSelect(t *testing.T) {
	ct := newEditorTest(t, "", "const na|me = 1")
	ct.st.SetInlays([]Inlay{{Offset: len("const name"), Text: ": number", Suffix: true}})
	ct.tt.Frame()
	ed := &ct.st.ed
	ed.selectNext(false)
	ct.tt.Frame()
	l := ed.view.line(0)
	head := ed.sels[0].head
	if got := l.disp[:l.toDisp(head, true)]; got != "const name" {
		t.Errorf("caret shows after %q", got)
	}
}

// A suffix hint keeps a caret before it when a tab or replacement follows,
// while non-caret point lookups still land at the following segment.
func TestSuffixHintBeforeTabAndReplacement(t *testing.T) {
	ct := newEditorTest(t, "", "|foo\tbar")
	ct.st.SetInlays([]Inlay{{Offset: 3, Text: ": T", Suffix: true}})
	ct.tt.Frame()
	l := ct.st.ed.view.line(0)
	if got := l.disp[:l.toDisp(3, true)]; got != "foo" {
		t.Errorf("caret before tab shows after %q, want %q", got, "foo")
	}
	if got := l.disp[:l.toDisp(3, false)]; got != "foo: T" {
		t.Errorf("tab start shows after %q, want %q", got, "foo: T")
	}

	ct2 := newEditorTest(t, "", "|foo**x**")
	ct2.st.SetInlays([]Inlay{{Offset: 3, Text: ": T", Suffix: true}})
	ct2.st.SetReplacements([]Replacement{{Start: 3, End: 8, Text: "X"}})
	ct2.tt.Frame()
	l2 := ct2.st.ed.view.line(0)
	if got := l2.disp[:l2.toDisp(3, true)]; got != "foo" {
		t.Errorf("caret before replacement shows after %q, want %q", got, "foo")
	}
	if got := l2.disp[:l2.toDisp(3, false)]; got != "foo: T" {
		t.Errorf("replacement start shows after %q, want %q", got, "foo: T")
	}
}

// Selection occurrences, whitespace dots and block carets stay off adjacent
// inlay hints.
func TestInlayRangesExcludeEndHints(t *testing.T) {
	// Selecting "foo" before a non-suffix hint must not paint occurrence
	// highlight over the hint either.
	th := DefaultTheme(ui.LightTheme())
	occ := style.Hex("#00ff00")
	selC := style.Hex("#0000ff")
	th.Occurrence = occ
	th.Selection = selC
	th.Background = style.Hex("#ffffff")
	th.ActiveLine = style.Hex("#ffffff")
	ct := newEditorTest(t, "", "f|oo(x)")
	ct.st.Theme, ct.st.NoActiveLine, ct.st.CursorShape = th, true, CursorNone
	ct.st.SetInlays([]Inlay{{Offset: 3, Text: ": T"}})
	ct.tt.Frame()
	ct.st.ed.selectNext(false)
	ct.tt.Frame()
	ct.tt.Frame()
	ed := &ct.st.ed
	l := ed.view.line(0)
	rects := ed.view.rangeRects(l, &l.rows[0], 3, 6, nil)
	if len(rects) == 0 {
		t.Fatal("hint rects unavailable")
	}
	r0, _ := ct.st.Rect(0)
	ox := ed.r.X + ed.textX - ed.scrollX
	img := ct.tt.Image()
	hintX := int(ox + rects[0].X + rects[0].W/2)
	topY := int(r0.Y) + 1
	if px := img.RGBAAt(hintX, topY); px.R != 0xff || px.G != 0xff || px.B != 0xff {
		t.Errorf("hint pixel = %v, want white background (occurrence or selection bled onto hint)", px)
	}

	// Whitespace dot for a space right after a suffix hint must sit on the
	// space, not inside the hint.
	wsColor := style.Hex("#ff00ff")
	th2 := DefaultTheme(ui.LightTheme())
	th2.Whitespace = wsColor
	th2.Background = style.Hex("#ffffff")
	th2.ActiveLine = style.Hex("#ffffff")
	ct2 := newEditorTest(t, "", "const name = 1")
	ct2.st.Theme, ct2.st.NoActiveLine, ct2.st.CursorShape = th2, true, CursorNone
	ct2.st.Whitespace = WhitespaceAll
	ct2.st.SetInlays([]Inlay{{Offset: len("const name"), Text: ": number", Suffix: true}})
	ct2.st.Refresh()
	ct2.tt.Frame()
	ct2.tt.Frame()
	ed2 := &ct2.st.ed
	l2 := ed2.view.line(0)
	if got := l2.disp[:l2.toDisp(len("const name"), false)]; got != "const name: number" {
		t.Errorf("space start after suffix hint = %q, want %q", got, "const name: number")
	}
	hintRects := ed2.view.rangeRects(l2, &l2.rows[0], 10, 18, nil)
	r2, _ := ct2.st.Rect(0)
	ox2 := ed2.r.X + ed2.textX - ed2.scrollX
	img2 := ct2.tt.Image()
	isMagenta := func(x, y int) bool {
		px := img2.RGBAAt(x, y)
		return int(px.R)-int(px.G) > 40 && int(px.B)-int(px.G) > 40
	}
	for x := int(ox2 + hintRects[0].X); x < int(ox2+hintRects[0].X+hintRects[0].W); x++ {
		for y := int(r2.Y); y < int(r2.Y+r2.H); y++ {
			if isMagenta(x, y) {
				t.Fatalf("whitespace dot painted inside suffix hint at (%d, %d)", x, y)
			}
		}
	}
	spaceRects := ed2.view.rangeRects(l2, &l2.rows[0], 18, 19, nil)
	foundDot := false
	for x := int(ox2 + spaceRects[0].X); x < int(ox2+spaceRects[0].X+spaceRects[0].W); x++ {
		for y := int(r2.Y); y < int(r2.Y+r2.H); y++ {
			if isMagenta(x, y) {
				foundDot = true
			}
		}
	}
	if !foundDot {
		t.Error("whitespace dot not painted on space after suffix hint")
	}

	// Block caret width stays one character wide before a hint or at a suffix hint.
	ct2.st.CursorShape = CursorBlock
	ct2.st.Select(len("const name"), len("const name"))
	ct2.tt.Frame()
	xSuffix := ed2.view.xOf(l2, &l2.rows[0], l2.toDisp(len("const name"), true))
	if w := ed2.caretWidth(l2, &l2.rows[0], len("const name"), xSuffix); w > ed2.view.charWidth*1.5 {
		t.Errorf("block caret at suffix hint is %v wide, want ~%v", w, ed2.view.charWidth)
	}
	xBefore := ed.view.xOf(l, &l.rows[0], l.toDisp(2, true))
	if w := ed.caretWidth(l, &l.rows[0], 2, xBefore); w > ed.view.charWidth*1.5 {
		t.Errorf("block caret before hint is %v wide, want ~%v", w, ed.view.charWidth)
	}
}

// A multi-line selection includes a hint at column 0 of a continuation line,
// while a selection starting there skips it; empty spans never invert.
func TestMultiLineSelectionCoversLineStartHint(t *testing.T) {
	ct := newEditorTest(t, "", "|foo(\nx)")
	ct.st.SetInlays([]Inlay{{Offset: 5, Text: "n: "}})
	ct.tt.Frame()
	ed := &ct.st.ed
	l1 := ed.view.line(1)
	if da, db := l1.dispSpan(0, 0); da != db {
		t.Errorf("empty dispSpan(0, 0) = (%d, %d), want equal", da, db)
	}
	single := ed.selectionRects(l1, 0, sel{anchor: 5, head: 6}, nil)
	multi := ed.selectionRects(l1, 0, sel{anchor: 0, head: 6}, nil)
	if len(single) == 0 || len(multi) == 0 {
		t.Fatalf("expected selection rects, got single=%v multi=%v", single, multi)
	}
	if single[0].X <= 0 {
		t.Errorf("single-line selection at line start covered col-0 hint: X=%v", single[0].X)
	}
	if multi[0].X != 0 {
		t.Errorf("multi-line selection skipped col-0 hint: X=%v, want 0", multi[0].X)
	}
}

// A selection going on past a line covers the hints at the line's end, with
// no gap before the newline, but not trailing text or a suggestion there; one
// that ends or starts at them does not.
func TestMultiLineSelectionCoversLineEndHint(t *testing.T) {
	hint, typ := Inlay{Offset: 3, Text: ": T"}, Inlay{Offset: 3, Text: ": T", Suffix: true}
	blame := Inlay{Offset: 3, Text: "blame", Trailing: true}
	for _, c := range []struct {
		name         string
		text         string
		inlays       []Inlay
		line         int
		anchor, head int
		chars        float32 // covered from the line's start, 0 for none
		newline      bool    // right after what is covered
	}{
		{"past a hint", "foo\nbar", []Inlay{hint}, 0, 0, 6, 6, true},
		{"past a suffix hint", "foo\nbar", []Inlay{typ}, 0, 0, 6, 6, true},
		{"past a hint and trailing text", "foo\nbar", []Inlay{hint, blame}, 0, 0, 6, 6, false},
		{"past trailing text", "foo\nbar", []Inlay{blame}, 0, 0, 6, 3, false},
		{"to a hint", "foo\nbar", []Inlay{hint}, 0, 0, 3, 3, false},
		{"from a hint", "foo\nbar", []Inlay{hint}, 0, 3, 6, 0, false},
		{"over an empty line", "fo\n\nbar", []Inlay{hint}, 1, 0, 6, 3, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			ct := newEditorTest(t, "", "|"+c.text)
			ct.st.SetInlays(c.inlays)
			ct.tt.Frame()
			ed := &ct.st.ed
			l, w := ed.view.line(c.line), ed.view.charWidth
			rects := ed.selectionRects(l, 0, sel{anchor: c.anchor, head: c.head}, nil)
			covered := float32(0)
			if len(rects) > 0 && rects[0].X == 0 {
				covered = rects[0].W
			}
			want := c.chars * w
			if c.newline {
				want += w * 0.6
			}
			if math.Abs(float64(covered-want)) > 0.1 {
				t.Errorf("covers %v from the line's start, want %v: %+v", covered, want, rects)
			}
		})
	}
}

// Ranges that meet a row's boundary still contribute its selection and
// newline, while the caret belongs to the row containing its head.
func TestReviewSelectionWindow(t *testing.T) {
	sels := mergeSels([]sel{
		{anchor: 25, head: 20, id: 1},
		{anchor: 10, head: 15, id: 2},
		{anchor: 5, head: 10, id: 3},
		{anchor: 30, head: 30, id: 4},
	})
	for _, window := range []struct {
		a, z          int
		ranges, heads []int
	}{
		{0, 4, nil, nil},
		{5, 10, []int{3, 2}, []int{3}},
		{10, 15, []int{3, 2}, []int{3, 2}},
		{15, 20, []int{2, 1}, []int{2, 1}},
		{21, 25, []int{1}, nil},
		{26, 29, nil, nil},
		{30, 30, []int{4}, []int{4}},
		{31, 40, nil, nil},
	} {
		ids := func(sels []sel) []int {
			var out []int
			for _, s := range sels {
				out = append(out, s.id)
			}
			return out
		}
		if got := ids(selectionsIn(sels, window.a, window.z)); !slices.Equal(got, window.ranges) {
			t.Errorf("ranges in [%d, %d] = %v, want %v", window.a, window.z, got, window.ranges)
		}
		if got := ids(selectionHeadsIn(sels, window.a, window.z)); !slices.Equal(got, window.heads) {
			t.Errorf("heads in [%d, %d] = %v, want %v", window.a, window.z, got, window.heads)
		}
	}
}
