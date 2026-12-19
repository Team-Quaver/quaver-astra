package editor

import (
	"image/color"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// parserHighlighter stands for a parser's highlighter, as tree-sitter's
// would be: it follows the edits, works "in the background" for a
// while, and knows the structure of the text.
type parserHighlighter struct {
	text       Snapshot
	edits      int
	pending    int // calls to Highlight until it is ready
	invalidate func()
}

func (h *parserHighlighter) Edit(old, new Snapshot, changes []Change) {
	// The changes and the texts give back the new text.
	var b strings.Builder
	at := 0
	for _, c := range changes {
		b.WriteString(old.Slice(at, c.OldStart))
		b.WriteString(new.Slice(c.NewStart, c.NewEnd))
		at = c.OldEnd
	}
	b.WriteString(old.Slice(at, old.Len()))
	if b.String() != new.String() {
		panic("changes do not make the new text: " + b.String())
	}
	h.text = new
	h.edits++
	h.pending = 2
}

func (h *parserHighlighter) Highlight(last int, budget time.Duration) bool {
	if h.pending > 0 {
		h.pending--
		return false
	}
	return true
}

// Tokens makes "fn" a keyword.
func (h *parserHighlighter) Tokens(i int, text string, dst []Token) ([]Token, bool) {
	from := 0
	for {
		k := strings.Index(text[from:], "fn")
		if k < 0 {
			break
		}
		if from+k > 0 {
			dst = append(dst, Token{End: from + k, Kind: TokenText})
		}
		dst = append(dst, Token{End: from + k + 2, Kind: TokenKeyword})
		from += k + 2
	}
	if from < len(text) {
		dst = append(dst, Token{End: len(text), Kind: TokenText})
	}
	return dst, h.pending == 0
}

// The whole text is the node around anything.
func (h *parserHighlighter) Enclosing(start, end int) (Range, bool) {
	return Range{0, h.text.Len()}, true
}

// Line 0 folds to the end.
func (h *parserHighlighter) FoldEnd(line int) (int, bool) {
	if line == 0 {
		return h.text.LineCount() - 1, true
	}
	return 0, false
}

// The first and last bytes are brackets around everything.
func (h *parserHighlighter) EnclosingBrackets(start, end int) (Range, Range, bool) {
	return Range{0, 2}, Range{h.text.Len() - 3, h.text.Len()}, true
}

// Return indents two levels.
func (h *parserHighlighter) IndentAfter(offset int) (int, bool) { return 2, true }

func TestHighlighterAPI(t *testing.T) {
	var made *parserHighlighter
	lang := &Language{Name: "Parsed", Tokenizer: HighlighterFunc(func(text Snapshot, invalidate func()) Highlighter {
		made = &parserHighlighter{text: text, invalidate: invalidate}
		return made
	})}
	st := &State{Buffer: NewBuffer("fn a() do\n  body\nend"), Indent: IndentSpaces, TabSize: 2}
	st.Buffer.SetLanguage(lang)
	tt := newTester(func() {
		focus(View(st).Style(fillStyle))
	}, 500, 300)
	tt.Frame()
	if made == nil {
		t.Fatal("no highlighter made")
	}
	if toks := st.ed.view.line(0).toks; len(toks) == 0 || toks[0] != (Token{End: 2, Kind: TokenKeyword}) {
		t.Fatalf("tokens %+v", toks)
	}
	// Edits reach it, and the frames go on while it works.
	st.Select(0, 0)
	tt.Type("x")
	tt.Frame() // the next frame, which the highlighter's work asked for
	if made.edits != 1 || made.pending != 0 {
		t.Fatalf("edits %d, pending %d", made.edits, made.pending)
	}
	if !st.ed.view.line(0).exact {
		t.Fatal("tokens of line 0 still a guess once the highlighter is done")
	}
	// Select Larger takes its node.
	st.Select(5, 5)
	st.Run(SelectLarger)
	if s := st.Selection(); s.Start() != 0 || s.End() != st.Buffer.Len() {
		t.Fatalf("selected %+v", s)
	}
	// Moving to the bracket takes its brackets.
	st.Select(5, 5)
	st.Run(MoveToBracket)
	if c := st.Cursor(); c != st.Buffer.Len()-3 {
		t.Fatalf("moved to %d", c)
	}
	// Folding takes its folds.
	st.Fold(0)
	tt.Frame()
	if f := st.Folded(); len(f) != 1 || f[0] != 0 {
		t.Fatalf("folds %v", f)
	}
	st.Run(UnfoldAll)
	// Return takes its indentation.
	st.Select(st.Buffer.Len(), st.Buffer.Len())
	st.Run(Newline)
	if got := st.Buffer.String(); !strings.HasSuffix(got, "end\n    ") {
		t.Fatalf("text after Return %q", got)
	}
}

// The tokenizer of a language is its default highlighter.
func TestTokenHighlighterDefault(t *testing.T) {
	b := NewBuffer("x := `a\nb`")
	b.SetLanguage(LanguageNamed("go"))
	h, ok := b.highlighter().(*tokenHighlighter)
	if !ok {
		t.Fatalf("highlighter %T", b.highlighter())
	}
	h.Highlight(1, time.Hour)
	toks, final := h.Tokens(1, b.Line(1), nil)
	if !final || len(toks) == 0 || toks[0].Kind != TokenString {
		t.Fatalf("line 1 tokens %+v, final %v", toks, final)
	}
	// A language without a tokenizer or highlighter leaves text plain.
	b.SetLanguage(&Language{Name: "Plain"})
	if b.highlighter() != nil {
		t.Fatal("plain text highlighted")
	}
}

// The find bar's buttons take clicks, not the editor around them.
func TestFindBarButtons(t *testing.T) {
	// Opening the bar finds the word at the caret, and selects its match.
	ct := newEditorTest(t, "", "|a a a")
	ct.key(ui.Cmd, ui.KeyF)
	ct.tt.Frame()
	ct.want("[a] a a")
	if err := ct.tt.Click("Next match"); err != nil {
		t.Fatal(err)
	}
	if _, cur := ct.st.FindMatches(); cur != 1 {
		t.Fatalf("current match %d after Next", cur)
	}
	if err := ct.tt.Click("Close"); err != nil {
		t.Fatal(err)
	}
	if ct.st.ed.find.open {
		t.Fatal("find bar open after Close")
	}
}

// snapshotHighlighter colors from the text it follows, as a highlighter
// that parses the whole text does, rather than from the line it is
// given; behind marks a line asked of it before it heard of its text.
type snapshotHighlighter struct {
	text   Snapshot
	behind []string
}

func (h *snapshotHighlighter) Edit(_, new Snapshot, _ []Change)  { h.text = new }
func (h *snapshotHighlighter) Highlight(int, time.Duration) bool { return true }
func (h *snapshotHighlighter) Tokens(i int, text string, dst []Token) ([]Token, bool) {
	if i >= h.text.LineCount() || h.text.Slice(h.text.LineStart(i), h.text.LineEnd(i)) != text {
		h.behind = append(h.behind, text)
	}
	return append(dst, Token{End: len(text), Kind: TokenKeyword}), true
}

// An edit reaches the highlighter before a line of its text is laid out,
// as when the selection is set before the next frame.
func TestHighlighterHearsEditsBeforeLayout(t *testing.T) {
	h := &snapshotHighlighter{}
	lang := &Language{Name: "Snapshot", Tokenizer: HighlighterFunc(func(text Snapshot, _ func()) Highlighter {
		h.text = text
		return h
	})}
	st := &State{Buffer: NewBuffer("")}
	st.Buffer.SetLanguage(lang)
	tt := newTester(func() {
		focus(View(st).Style(fillStyle))
	}, 500, 300)
	tt.Frame()
	st.Buffer.Set("SELECT 1")
	st.Select(8, 8)
	tt.Frame()
	if len(h.behind) > 0 {
		t.Fatalf("asked for the tokens of %q before hearing of the edit", h.behind)
	}
}

// A highlighter's invalidate, called from its own goroutine, and edits
// from another, as editors of their buffer close, race nothing (go test
// -race, #3756).
func TestHighlighterInvalidatesAsEditorsClose(t *testing.T) {
	var invalidate func()
	lang := &Language{Name: "Background", Tokenizer: HighlighterFunc(func(_ Snapshot, inv func()) Highlighter {
		invalidate = inv
		return &recordingHighlighter{}
	})}
	buf := NewBuffer("one\ntwo\n")
	buf.SetLanguage(lang)
	states := make([]*State, 30)
	for i := range states {
		states[i] = &State{Buffer: buf}
	}
	tt := newTester(func() {
		ui.Column().Children(func() {
			for _, st := range states {
				View(st).Style(style.Width(style.Fill), style.Height(10))
			}
		})
	}, 400, 300)
	if invalidate == nil {
		t.Fatal("no highlighter made")
	}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
				invalidate()
			}
		}
	})
	wg.Go(func() {
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
				buf.Set([]string{"one\ntwo\n", "three\n"}[i%2])
			}
		}
	})
	tt.Close()
	close(stop)
	wg.Wait()
}

// retroHighlighter colours line 0 as TokenKeyword once line 1 contains "x",
// reporting every token as final, like a parser whose earlier lines change when
// a later line closes a fence, tag or setext heading (#3963).
type retroHighlighter struct {
	text      Snapshot
	line0Call int
}

func (h *retroHighlighter) Edit(_, new Snapshot, _ []Change)  { h.text = new }
func (h *retroHighlighter) Highlight(int, time.Duration) bool { return true }
func (h *retroHighlighter) hasTrigger() bool {
	return h.text.LineCount() > 1 && strings.Contains(h.text.Line(1), "x")
}
func (h *retroHighlighter) Tokens(i int, text string, dst []Token) ([]Token, bool) {
	if i == 0 {
		h.line0Call++
	}
	k := TokenText
	if i == 0 && h.hasTrigger() {
		k = TokenKeyword
	}
	if len(text) > 0 {
		dst = append(dst, Token{End: len(text), Kind: k})
	}
	return dst, true
}

func TestHighlighterRefreshesLinesAboveEdit(t *testing.T) {
	ink := color.RGBA{255, 0, 255, 255}
	hasInk := func(tt *tester) bool {
		img := tt.Image()
		for y := range img.Bounds().Dy() {
			for x := range img.Bounds().Dx() {
				if img.RGBAAt(x, y) == ink {
					return true
				}
			}
		}
		return false
	}

	for _, tc := range []struct {
		name   string
		insert string
	}{
		{"same line count", "x"},
		{"adds line", "x\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var made *retroHighlighter
			th := &Theme{}
			th.Tokens[TokenKeyword].Color = style.RGB(255, 0, 255)
			buf := NewBuffer("alpha\nbeta\ngamma\n")
			buf.SetLanguage(&Language{Name: "Retro", Tokenizer: HighlighterFunc(func(s Snapshot, _ func()) Highlighter {
				made = &retroHighlighter{text: s}
				return made
			})})
			st := &State{Buffer: buf, Theme: th, Label: "Retro"}
			tt := newTester(func() { View(st).Style(fillStyle) }, 400, 200)
			tt.Frame()
			if hasInk(tt) {
				t.Fatal("keyword colour before edit")
			}
			line0Before := st.ed.view.lines.m[0]
			laidBefore := st.ed.view.laidOut

			st.GoTo(Pos{Line: 1})
			st.Insert(tc.insert)
			tt.Frame()
			if !hasInk(tt) {
				t.Fatal("line 0 kept stale tokens after edit on line 1")
			}
			// Line 0 keeps its layout rather than laying out anew.
			if st.ed.view.lines.m[0] != line0Before {
				t.Fatal("line 0 layout was discarded instead of refreshed in place")
			}
			if laid := st.ed.view.laidOut - laidBefore; laid > 2 {
				t.Fatalf("edit laid out %d lines, expected only the edited line(s)", laid)
			}
			// Once final again, idle frames do not re-ask line 0.
			calls := made.line0Call
			tt.Frame()
			if made.line0Call != calls {
				t.Fatalf("idle frame asked for line 0 tokens %d more times", made.line0Call-calls)
			}
		})
	}
}

func TestHighlighterRefreshesStyledFaceAboveEdit(t *testing.T) {
	th := &Theme{}
	th.Tokens[TokenKeyword] = TokenStyle{Color: style.RGB(255, 0, 255), Bold: true}
	buf := NewBuffer("alpha\nbeta\n")
	buf.SetLanguage(&Language{Name: "RetroBold", Tokenizer: HighlighterFunc(func(s Snapshot, _ func()) Highlighter {
		return &retroHighlighter{text: s}
	})})
	st := &State{Buffer: buf, Theme: th}
	tt := newTester(func() { View(st).Style(fillStyle) }, 400, 200)
	tt.Frame()
	if len(st.ed.view.line(0).faces) != 0 {
		t.Fatalf("line 0 had non-regular faces before edit: %+v", st.ed.view.line(0).faces)
	}
	st.GoTo(Pos{Line: 1})
	st.Insert("x")
	tt.Frame()
	if l := st.ed.view.line(0); len(l.faces) == 0 || l.faces[0].face == 0 {
		t.Fatalf("line 0 did not re-layout with bold face after edit below: %+v", l.faces)
	}
}

type asyncHighlighter struct {
	kind       atomic.Int32
	invalidate func()
}

func (h *asyncHighlighter) Edit(Snapshot, Snapshot, []Change) {}
func (h *asyncHighlighter) Highlight(int, time.Duration) bool { return true }
func (h *asyncHighlighter) Tokens(i int, text string, dst []Token) ([]Token, bool) {
	k := TokenText
	if i == 0 {
		k = TokenKind(h.kind.Load())
	}
	if len(text) > 0 {
		dst = append(dst, Token{End: len(text), Kind: k})
	}
	return dst, true
}

func TestHighlighterInvalidateRefreshesFinalLinesAcrossViews(t *testing.T) {
	var made *asyncHighlighter
	th := &Theme{}
	th.Tokens[TokenKeyword].Color = style.RGB(255, 0, 255)
	buf := NewBuffer("alpha\nbeta\n")
	buf.SetLanguage(&Language{Name: "Async", Tokenizer: HighlighterFunc(func(_ Snapshot, inv func()) Highlighter {
		made = &asyncHighlighter{invalidate: inv}
		return made
	})})
	st1 := &State{Buffer: buf, Theme: th, Label: "One"}
	st2 := &State{Buffer: buf, Theme: th, Label: "Two"}
	st2.SetLineStyles([]LineStyle{{Line: 0, Font: Font{Size: 18}}})
	tt := newTester(func() {
		ui.Row().Style(fillStyle).Children(func() {
			View(st1).Style(style.Grow(1), style.Height(style.Fill))
			View(st2).Style(style.Grow(1), style.Height(style.Fill))
		})
	}, 600, 200)
	tt.Frame()
	if got := st1.ed.view.line(0).toks[0].Kind; got != TokenText {
		t.Fatalf("view 1 initial kind = %v, want TokenText", got)
	}
	if got := st2.ed.view.line(0).toks[0].Kind; got != TokenText {
		t.Fatalf("view 2 initial kind = %v, want TokenText", got)
	}
	// Background parse completes and updates line 0 without a new edit.
	made.kind.Store(int32(TokenKeyword))
	made.invalidate()
	tt.Frame()
	if got := st1.ed.view.line(0).toks[0].Kind; got != TokenKeyword {
		t.Fatalf("view 1 kind after invalidate = %v, want TokenKeyword", got)
	}
	if got := st2.ed.view.line(0).toks[0].Kind; got != TokenKeyword {
		t.Fatalf("view 2 styled line kind after invalidate = %v, want TokenKeyword", got)
	}
}

// multiFrameHighlighter finishes work on the second Highlight call after an
// edit, even though Tokens prematurely reported line 0 as final on the first.
type multiFrameHighlighter struct {
	text    Snapshot
	pending int
}

func (h *multiFrameHighlighter) Edit(_, new Snapshot, _ []Change) {
	h.text = new
	h.pending = 2
}

func (h *multiFrameHighlighter) Highlight(int, time.Duration) bool {
	if h.pending > 0 {
		h.pending--
	}
	return h.pending == 0
}

func (h *multiFrameHighlighter) Tokens(i int, text string, dst []Token) ([]Token, bool) {
	k := TokenText
	if i == 0 && h.pending == 0 && h.text.LineCount() > 1 && strings.Contains(h.text.Line(1), "x") {
		k = TokenKeyword
	}
	if len(text) > 0 {
		dst = append(dst, Token{End: len(text), Kind: k})
	}
	return dst, true
}

func TestHighlighterMultiFrameHighlightRefreshesLines(t *testing.T) {
	buf := NewBuffer("alpha\nbeta\n")
	buf.SetLanguage(&Language{Name: "MultiFrame", Tokenizer: HighlighterFunc(func(s Snapshot, _ func()) Highlighter {
		return &multiFrameHighlighter{text: s}
	})})
	st := &State{Buffer: buf}
	tt := newTester(func() { View(st).Style(fillStyle) }, 400, 200)
	tt.Frame()
	st.GoTo(Pos{Line: 1})
	st.Insert("x")
	tt.Frame()
	tt.Frame()
	if got := st.ed.view.line(0).toks[0].Kind; got != TokenKeyword {
		t.Fatalf("line 0 kind after multi-frame Highlight = %v, want TokenKeyword", got)
	}
}

func TestHighlighterBracketDepthRefreshesAboveEdit(t *testing.T) {
	buf := NewBuffer("(\n)\n")
	buf.SetLanguage(&Language{
		Name:     "RetroBrackets",
		Brackets: []BracketPair{{Open: "(", Close: ")"}},
		Tokenizer: HighlighterFunc(func(s Snapshot, _ func()) Highlighter {
			return &retroCommentHighlighter{text: s}
		}),
	})
	st := &State{Buffer: buf, BracketColors: true}
	tt := newTester(func() { View(st).Style(fillStyle) }, 400, 200)
	tt.Frame()
	if depth, ok := st.ed.bracketDepth(1); !ok || depth != 1 {
		t.Fatalf("initial depth of line 1 = (%d, %v), want (1, true)", depth, ok)
	}
	st.GoTo(Pos{Line: 1})
	st.Insert("x")
	tt.Frame()
	if depth, ok := st.ed.bracketDepth(1); !ok || depth != 0 {
		t.Fatalf("depth of line 1 after line 0 became comment = (%d, %v), want (0, true)", depth, ok)
	}
}

type retroCommentHighlighter struct{ text Snapshot }

func (h *retroCommentHighlighter) Edit(_, new Snapshot, _ []Change)  { h.text = new }
func (h *retroCommentHighlighter) Highlight(int, time.Duration) bool { return true }
func (h *retroCommentHighlighter) Tokens(i int, text string, dst []Token) ([]Token, bool) {
	k := TokenText
	if i == 0 && h.text.LineCount() > 1 && strings.Contains(h.text.Line(1), "x") {
		k = TokenComment
	}
	if len(text) > 0 {
		dst = append(dst, Token{End: len(text), Kind: k})
	}
	return dst, true
}
