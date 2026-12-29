package editor

import (
	"bytes"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/rope"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// editorTest is an editor in a tester, focused, with the text given; | in
// it marks the carets, and [ ] selections.
type editorTest struct {
	t  *testing.T
	st *State
	tt *tester
}

func newEditorTest(t *testing.T, lang, text string) *editorTest {
	t.Helper()
	plain, sels := parseCarets(text)
	st := &State{Buffer: NewBuffer(plain)}
	if lang != "" {
		st.Buffer.SetLanguage(LanguageNamed(lang))
	}
	ct := &editorTest{t: t, st: st}
	ct.tt = newTester(func() {
		focus(View(st).Style(fillStyle))
	}, 600, 400)
	if len(sels) > 0 {
		st.SetSelections(sels...)
	}
	ct.tt.Frame()
	return ct
}

// parseCarets takes the carets and selections out of text.
func parseCarets(text string) (string, []Selection) {
	var b strings.Builder
	var sels []Selection
	open := -1
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '|':
			sels = append(sels, Selection{Anchor: b.Len(), Head: b.Len()})
		case '[':
			open = b.Len()
		case ']':
			sels = append(sels, Selection{Anchor: open, Head: b.Len()})
		default:
			b.WriteByte(text[i])
		}
	}
	return b.String(), sels
}

// show writes the text with its carets and selections, as parseCarets
// reads them.
func (ct *editorTest) show() string {
	text := ct.st.Buffer.String()
	sels := ct.st.Selections()
	var b strings.Builder
	for i := 0; i <= len(text); i++ {
		// A selection ending here first, then those starting.
		for _, s := range sels {
			if !s.Empty() && s.End() == i {
				b.WriteByte(']')
			}
		}
		for _, s := range sels {
			if s.Empty() && s.Head == i {
				b.WriteByte('|')
			} else if !s.Empty() && s.Start() == i {
				b.WriteByte('[')
			}
		}
		if i < len(text) {
			b.WriteByte(text[i])
		}
	}
	return b.String()
}

func (ct *editorTest) want(want string) {
	ct.t.Helper()
	if got := ct.show(); got != want {
		ct.t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func (ct *editorTest) key(mods ui.Modifiers, key ui.Key) { ct.tt.Key(mods, key) }
func (ct *editorTest) typ(s string) {
	for _, r := range s {
		ct.tt.Type(string(r))
	}
}
func (ct *editorTest) run(cmd Command) { ct.st.Run(cmd); ct.tt.Frame() }

func TestCodeEditorTyping(t *testing.T) {
	ct := newEditorTest(t, "go", "|")
	ct.typ("fmt.Println(")
	ct.want("fmt.Println(|)")
	ct.typ(`"hi`)
	ct.want(`fmt.Println("hi|")`)
	// Closers typed step over those typed.
	ct.typ(`")`)
	ct.want(`fmt.Println("hi")|`)
	ct.key(0, ui.KeyBackspace)
	ct.want(`fmt.Println("hi"|`)
	// Backspace takes an empty pair.
	ct = newEditorTest(t, "go", "x|")
	ct.typ("[")
	ct.want("x[|]")
	ct.key(0, ui.KeyBackspace)
	ct.want("x|")
	// A selection wraps in brackets.
	ct = newEditorTest(t, "go", "[abc]")
	ct.typ("(")
	ct.want("([abc])")
}

func TestCodeEditorAutoPairCJK(t *testing.T) {
	for _, tc := range []struct {
		name string
		lang string
		init string
		typ  string
		want string
	}{
		// Symmetric quotes and backticks auto-pair after CJK characters.
		{name: "double-quote-after-han", lang: "go", init: "中|", typ: `"`, want: `中"|"`},
		{name: "single-quote-after-han", lang: "python", init: "中文|", typ: `'`, want: `中文'|'`},
		{name: "backtick-after-han", lang: "markdown", init: "中文|", typ: "`", want: "中文`|`"},
		{name: "quote-after-hiragana", lang: "go", init: "あ|", typ: `"`, want: `あ"|"`},
		{name: "quote-after-katakana", lang: "go", init: "ア|", typ: `"`, want: `ア"|"`},
		{name: "quote-after-hangul", lang: "go", init: "한|", typ: `"`, want: `한"|"`},
		{name: "backtick-after-hiragana", lang: "markdown", init: "あ|", typ: "`", want: "あ`|`"},
		// Brackets and quotes auto-pair before closing CJK/smart brackets and trailing punctuation.
		{name: "paren-before-cjk-period", lang: "markdown", init: "你好|。", typ: "(", want: "你好(|)。"},
		{name: "bracket-before-cjk-comma", lang: "markdown", init: "你好|，", typ: "[", want: "你好[|]，"},
		{name: "paren-before-cjk-comma", lang: "markdown", init: "|，", typ: "(", want: "(|)，"},
		{name: "paren-before-cjk-closing-paren", lang: "markdown", init: "|）", typ: "(", want: "(|)）"},
		{name: "paren-before-cjk-closing-corner", lang: "markdown", init: "「你好|」", typ: "(", want: "「你好(|)」"},
		{name: "quote-after-han-before-cjk-period", lang: "go", init: "你好|。", typ: `"`, want: `你好"|"。`},
		{name: "quote-before-cjk-closing-quote", lang: "go", init: "你好|”", typ: `"`, want: `你好"|"”`},
		{name: "paren-before-cjk-closing-single-quote", lang: "markdown", init: "‘你好|’", typ: "(", want: "‘你好(|)’"},
		{name: "paren-before-cjk-tilde", lang: "markdown", init: "你好|～", typ: "(", want: "你好(|)～"},
		{name: "paren-before-cjk-middle-dot", lang: "markdown", init: "你好|·", typ: "(", want: "你好(|)·"},
		// Do not auto-pair before opening CJK/smart brackets/quotes or general fullwidth symbols.
		{name: "no-autopair-before-fullwidth-open-paren", lang: "markdown", init: "|（a）", typ: "(", want: "(|（a）"},
		{name: "no-autopair-before-cjk-open-corner", lang: "go", init: "|「a」", typ: `"`, want: `"|「a」`},
		{name: "no-autopair-before-smart-open-double-quote", lang: "markdown", init: "|“a”", typ: "(", want: "(|“a”"},
		{name: "no-autopair-before-smart-open-single-quote", lang: "markdown", init: "|‘a’", typ: "(", want: "(|‘a’"},
		{name: "no-autopair-before-fullwidth-hash", lang: "markdown", init: "|＃a", typ: "(", want: "(|＃a"},
		{name: "no-autopair-before-fullwidth-quote", lang: "markdown", init: "|＂a", typ: "(", want: "(|＂a"},
		// Latin contractions and trailing word characters still do not auto-pair.
		{name: "latin-contraction", lang: "python", init: "don|", typ: `'`, want: "don'|"},
		{name: "latin-contraction-before-ascii-apostrophe", lang: "python", init: "don|'t", typ: `'`, want: "don'|'t"},
		{name: "latin-contraction-before-curly-apostrophe", lang: "python", init: "don|’t", typ: `'`, want: "don'|’t"},
		{name: "latin-double-quote", lang: "go", init: "word|", typ: `"`, want: `word"|`},
		// Do not auto-pair immediately before another Han character.
		{name: "before-han-char", lang: "go", init: "中|文", typ: `"`, want: `中"|文`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ct := newEditorTest(t, tc.lang, tc.init)
			ct.typ(tc.typ)
			ct.want(tc.want)
		})
	}
}

func TestCodeEditorNewline(t *testing.T) {
	ct := newEditorTest(t, "go", "func main() {|}")
	ct.key(0, ui.KeyEnter)
	ct.want("func main() {\n\t|\n}")
	ct.typ("x")
	ct.key(0, ui.KeyEnter)
	ct.want("func main() {\n\tx\n\t|\n}")
	// A line comment goes on.
	ct = newEditorTest(t, "go", "\t// a comment|")
	ct.key(0, ui.KeyEnter)
	ct.want("\t// a comment\n\t// |")
	// Python indents after a colon, with spaces.
	ct = newEditorTest(t, "python", "def f():|")
	ct.key(0, ui.KeyEnter)
	ct.want("def f():\n    |")
}

func TestCodeEditorNewlineNoExtendCommentsAtEnd(t *testing.T) {
	for _, tc := range []struct {
		name, lang, input, want string
	}{
		{"go", "go", "\t// done|", "\t// done\n\t|"},
		{"python", "python", "    # done|", "    # done\n    |"},
		{"lua", "lua", "-- done|", "-- done\n|"},
		{"trailing spaces", "go", "// done|  ", "// done\n|  "},
		{"selected tail", "go", "\t// done[ with more]", "\t// done\n\t|"},
		{"split line comment", "go", "\t// call(|)", "\t// call(\n\t// |)"},
		{"split trailing comment", "python", "if x: # note|more", "if x: # note\n    # |more"},
		{"trailing comment at end", "go", "\tif x { // done|", "\tif x { // done\n\t\t|"},
		{"code between braces", "go", "func main() {|}", "func main() {\n\t|\n}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ct := newEditorTest(t, tc.lang, tc.input)
			ct.st.NoExtendCommentsAtEnd = true
			ct.tt.Frame()
			ct.key(0, ui.KeyEnter)
			ct.want(tc.want)
		})
	}
}

func TestCodeEditorNewlineNoExtendCommentsAtEndMultipleCarets(t *testing.T) {
	const input = "\t// first|\n\t// cal|l()\n\tif x {|}"
	const want = "\t// first\n\t|\n\t// cal\n\t// |l()\n\tif x {\n\t\t|\n\t}"
	ct := newEditorTest(t, "go", input)
	ct.st.NoExtendCommentsAtEnd = true
	ct.tt.Frame()
	ct.st.Run(Newline)
	ct.want(want)
	ct.st.Run(Undo)
	ct.want(input)
	ct.st.Run(Redo)
	ct.want(want)
}

func TestCodeEditorNewlineKeepsClosersInLineComments(t *testing.T) {
	for _, tc := range []struct {
		name, lang, input, want string
	}{
		{"go parentheses", "go", "// call(|)", "// call(\n// |)"},
		{"indented go braces", "go", "\t// values{|}", "\t// values{\n\t// |}"},
		{"python parentheses", "python", "# call(|)", "# call(\n# |)"},
		{"trailing go parentheses", "go", "x := 1 // call(|)", "x := 1 // call(\n// |)"},
		{"trailing python parentheses", "python", "x = 1 # call(|)", "x = 1 # call(\n# |)"},
		{"after a block comment", "go", "/* note */ // call(|)", "/* note */ // call(\n// |)"},
		{"after a string", "go", "x := \"//\" // call(|)", "x := \"//\" // call(\n// |)"},
		{"trailing lua parentheses", "lua", "local x = 1 -- call(|)", "local x = 1 -- call(\n-- |)"},
		{"trailing comment after an opening brace", "go", "\tif x { // note|more", "\tif x { // note\n\t\t// |more"},
		{"trailing comment after a python colon", "python", "if x: # note|more", "if x: # note\n    # |more"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ct := newEditorTest(t, tc.lang, tc.input)
			ct.key(0, ui.KeyEnter)
			ct.want(tc.want)
		})
	}
}

func TestCodeEditorNewlineInsideOtherComments(t *testing.T) {
	for _, tc := range []struct {
		name, lang, input, want string
	}{
		{"trailing comment at its end", "go", "x := 1 // call|", "x := 1 // call\n|"},
		{"block comment", "go", "x := 1 /* call|) */", "x := 1 /* call\n|) */"},
		{"line marker in a block comment", "go", "/*// call|) */", "/*// call\n|) */"},
		{"url in a block comment", "go", "/* https://example.com| more */", "/* https://example.com\n| more */"},
		{"line marker in a multiline block comment", "go", "/*\nhttps://example.com| more\n*/", "/*\nhttps://example.com\n| more\n*/"},
		{"line marker in a string", "go", "x := \"// call|)\"", "x := \"// call\n|)\""},
		{"line marker in a string between brackets", "go", "s := \"a // b(|)\"", "s := \"a // b(\n\t|\n)\""},
		{"line marker in a multiline string", "javascript", "const x = `foo\nbar // call|)`", "const x = `foo\nbar // call\n|)`"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ct := newEditorTest(t, tc.lang, tc.input)
			ct.key(0, ui.KeyEnter)
			ct.want(tc.want)
		})
	}
}

type wrappedHighlighter struct{ inner Highlighter }

func (h *wrappedHighlighter) Edit(old, new Snapshot, changes []Change) {
	h.inner.Edit(old, new, changes)
}
func (h *wrappedHighlighter) Highlight(last int, budget time.Duration) bool {
	return h.inner.Highlight(last, budget)
}
func (h *wrappedHighlighter) Tokens(i int, text string, dst []Token) ([]Token, bool) {
	return h.inner.Tokens(i, text, dst)
}

// splitCommentHighlighter splits a single block comment into two adjacent
// TokenComment runs ("/*" and the rest), as a parser highlighter may.
type splitCommentHighlighter struct{}

func (splitCommentHighlighter) Edit(Snapshot, Snapshot, []Change) {}
func (splitCommentHighlighter) Highlight(int, time.Duration) bool { return true }
func (splitCommentHighlighter) Tokens(_ int, text string, dst []Token) ([]Token, bool) {
	if strings.HasPrefix(text, "/*") && len(text) > 2 {
		dst = append(dst, Token{End: 2, Kind: TokenComment}, Token{End: len(text), Kind: TokenComment})
		return dst, true
	}
	if len(text) > 0 {
		dst = append(dst, Token{End: len(text), Kind: TokenText})
	}
	return dst, true
}

func TestCodeEditorNewlineWithHighlighterFunc(t *testing.T) {
	type mode struct {
		name string
		wrap func(Tokenizer) HighlighterFunc
	}
	modes := []mode{
		{
			name: "NewTokenHighlighter",
			wrap: func(tok Tokenizer) HighlighterFunc {
				return func(snap Snapshot, _ func()) Highlighter {
					return NewTokenHighlighter(tok, snap)
				}
			},
		},
		{
			name: "custom Highlighter",
			wrap: func(tok Tokenizer) HighlighterFunc {
				return func(snap Snapshot, _ func()) Highlighter {
					return &wrappedHighlighter{inner: NewTokenHighlighter(tok, snap)}
				}
			},
		},
	}
	cases := []struct {
		name, lang, input, want string
	}{
		{"line marker in a block comment", "go", "/*// call|) */", "/*// call\n|) */"},
		{"url in a block comment", "go", "/* https://example.com| more */", "/* https://example.com\n| more */"},
		{"url in a multiline block comment", "go", "/*\nhttps://example.com| more\n*/", "/*\nhttps://example.com\n| more\n*/"},
		{"block comment", "go", "x := 1 /* call|) */", "x := 1 /* call\n|) */"},
		{"trailing line comment", "go", "x := 1 // call(|)", "x := 1 // call(\n// |)"},
		{"trailing line comment with second marker", "go", "\tif x { // a // b|c", "\tif x { // a // b\n\t\t// |c"},
		{"trailing line comment after block comment", "go", "/* note */ // call(|)", "/* note */ // call(\n// |)"},
		{"trailing line comment after string", "go", "x := \"//\" // call(|)", "x := \"//\" // call(\n// |)"},
		{"caret between slashes", "go", "x := 1 /|/a", "x := 1 /\n|/a"},
		{"line marker in a string", "go", "x := \"// call|)\"", "x := \"// call\n|)\""},
		{"lua trailing line comment", "lua", "local x = 1 -- call(|)", "local x = 1 -- call(\n-- |)"},
	}
	for _, m := range modes {
		t.Run(m.name, func(t *testing.T) {
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					lang := *LanguageNamed(tc.lang)
					lang.Tokenizer = m.wrap(lang.Tokenizer)
					plain, sels := parseCarets(tc.input)
					st := &State{Buffer: NewBuffer(plain)}
					st.Buffer.SetLanguage(&lang)
					ct := &editorTest{t: t, st: st}
					ct.tt = newTester(func() {
						focus(View(st).Style(fillStyle))
					}, 600, 400)
					if len(sels) > 0 {
						st.SetSelections(sels...)
					}
					ct.tt.Frame()
					ct.key(0, ui.KeyEnter)
					ct.want(tc.want)
				})
			}
			// Lua block comments use [[ and ]], which parseCarets reserves for selections.
			t.Run("lua block comment with line marker", func(t *testing.T) {
				lang := *LanguageNamed("lua")
				lang.Tokenizer = m.wrap(lang.Tokenizer)
				const before = "local x = 1 --[[ -- call"
				st := &State{Buffer: NewBuffer(before + ") ]]")}
				st.Buffer.SetLanguage(&lang)
				tt := newTester(func() {
					focus(View(st).Style(fillStyle))
				}, 600, 400)
				st.Select(len(before), len(before))
				tt.Frame()
				tt.Key(0, ui.KeyEnter)
				if got, want := st.Buffer.String(), before+"\n) ]]"; got != want {
					t.Fatalf("got %q, want %q", got, want)
				}
			})
		})
	}
	// Adjacent comment tokens from a custom highlighter are merged before
	// checking whether the comment begins with LineComment.
	t.Run("split block comment tokens", func(t *testing.T) {
		lang := *LanguageNamed("go")
		lang.Tokenizer = HighlighterFunc(func(Snapshot, func()) Highlighter {
			return splitCommentHighlighter{}
		})
		plain, sels := parseCarets("/*// call|) */")
		st := &State{Buffer: NewBuffer(plain)}
		st.Buffer.SetLanguage(&lang)
		ct := &editorTest{t: t, st: st}
		ct.tt = newTester(func() {
			focus(View(st).Style(fillStyle))
		}, 600, 400)
		st.SetSelections(sels...)
		ct.tt.Frame()
		ct.key(0, ui.KeyEnter)
		ct.want("/*// call\n|) */")
	})
	// Block comment immediately followed by a line comment (no space) still
	// continues the line comment with NewTokenHighlighter.
	t.Run("block comment touching line comment", func(t *testing.T) {
		lang := *LanguageNamed("go")
		tok := lang.Tokenizer
		lang.Tokenizer = HighlighterFunc(func(snap Snapshot, _ func()) Highlighter {
			return NewTokenHighlighter(tok, snap)
		})
		plain, sels := parseCarets("/* note */// call(|)")
		st := &State{Buffer: NewBuffer(plain)}
		st.Buffer.SetLanguage(&lang)
		ct := &editorTest{t: t, st: st}
		ct.tt = newTester(func() {
			focus(View(st).Style(fillStyle))
		}, 600, 400)
		st.SetSelections(sels...)
		ct.tt.Frame()
		ct.key(0, ui.KeyEnter)
		ct.want("/* note */// call(\n// |)")
	})
}

// TestCodeEditorOutdent checks that typing what closes a block outdents
// its line, as Zed's auto-indent on input does.
func TestCodeEditorOutdent(t *testing.T) {
	ct := newEditorTest(t, "go", "func main() {\n\tif x {\n\t\ty()\n\t\t|")
	ct.typ("}")
	ct.want("func main() {\n\tif x {\n\t\ty()\n\t}|")
	// Undo takes the bracket back with its outdent.
	ct.key(ui.Cmd, ui.KeyZ)
	ct.want("func main() {\n\tif x {\n\t\ty()\n\t\t|")
	// Not after other text, nor inside a string.
	ct = newEditorTest(t, "go", "func main() {\n\t\tx|")
	ct.typ("}")
	ct.want("func main() {\n\t\tx}|")
	ct = newEditorTest(t, "go", "f(`\n\t\t|")
	ct.typ("}")
	ct.want("f(`\n\t\t}|")
	// Each caret outdents its line.
	ct = newEditorTest(t, "go", "{\n\t{\n\t\t|\n\t\t|")
	ct.typ("}")
	ct.want("{\n\t{\n\t}|\n}|")
	// Words of the language's DecreaseIndent.
	ct = newEditorTest(t, "shell", "if x; then\n  echo\n  |")
	ct.typ("fi")
	ct.want("if x; then\n  echo\nfi|")
	ct = newEditorTest(t, "ruby", "if x\n  y\n  |")
	ct.typ("else")
	ct.want("if x\n  y\nelse|")
	ct.typ("\n  z\n  end")
	ct.want("if x\n  y\nelse\n  z\nend|")
}

// TestCodeEditorScrollbar checks that the scroll bar of a text shorter
// than the editor, which scrolls past its end, takes the pointer: an
// arrow over it, and dragging it scrolls rather than selects.
func TestCodeEditorScrollbar(t *testing.T) {
	ct := newEditorTest(t, "go", "|package main\n\nfunc main() {}\n")
	x := float32(600 - scrollbarWidth/2)
	ct.tt.Move(300, 5)
	if c := ct.tt.Cursor(); c != style.CursorText {
		t.Fatalf("cursor over the text %v, want the I-beam", c)
	}
	ct.tt.Move(x, 5)
	if c := ct.tt.Cursor(); c != style.CursorDefault {
		t.Fatalf("cursor over the scroll bar %v, want the arrow", c)
	}
	ct.tt.Press(x, 5)
	ct.tt.Move(x, 300)
	ct.tt.Release(x, 300)
	if ct.st.ed.scrollY <= 0 {
		t.Fatal("dragging the scroll bar did not scroll")
	}
	ct.want("|package main\n\nfunc main() {}\n")
	// The horizontal one shows for a line running under the vertical one.
	ct = newEditorTest(t, "", "|"+strings.Repeat("x", 200))
	y := float32(400 - scrollbarWidth/2)
	ct.tt.Move(300, y)
	if c := ct.tt.Cursor(); c != style.CursorDefault {
		t.Fatalf("cursor over the horizontal scroll bar %v, want the arrow", c)
	}
	ct.tt.Press(300, y)
	ct.tt.Move(500, y)
	ct.tt.Release(500, y)
	if ct.st.ed.scrollX <= 0 {
		t.Fatal("dragging the horizontal scroll bar did not scroll")
	}
	ct.want("|" + strings.Repeat("x", 200))
}

// A State's Scrollbar styles the editor's bar: its width and thumb, and
// the thumb's rest, hover and drag colors, as a scroll container's.
func TestCodeEditorScrollbarStyle(t *testing.T) {
	ct := newEditorTest(t, "go", "|"+strings.Repeat("line\n", 200))
	thumb, hover, active := style.RGB(240, 20, 30), style.RGB(20, 240, 30), style.RGB(20, 30, 240)
	ct.st.Scrollbar = ScrollbarStyle{TrackWidth: 20, ThumbWidth: 8, Thumb: thumb, Hover: hover, Active: active}
	ct.tt.Move(300, 200)
	ct.tt.Frame()
	if got := ct.st.ed.barWidth(); got != 20 {
		t.Fatalf("the bar is %v DIPs wide, want 20", got)
	}
	if got := ct.st.ed.trackWidth(); got != 20 {
		t.Fatalf("the bar takes %v DIPs of the text, want 20", got)
	}
	pixel := func(x, y float32) style.Color {
		img := ct.tt.Image()
		s := float32(img.Bounds().Dx()) / 600
		c := img.RGBAAt(int(x*s), int(y*s))
		return style.RGBA(c.R, c.G, c.B, float32(c.A)/255)
	}
	// The 20 DIP bar is at x 580 to 600; the 8 DIP thumb is centered in
	// it, x 586 to 594, from y 2 to 26.
	if got := pixel(590, 10); got != thumb {
		t.Errorf("the thumb is %v, want %v", got, thumb)
	}
	ct.tt.Move(590, 200)
	ct.tt.Frame()
	if got := pixel(590, 10); got != hover {
		t.Errorf("the hovered thumb is %v, want %v", got, hover)
	}
	ct.tt.Press(590, 10)
	ct.tt.Frame()
	if got := pixel(590, 10); got != active {
		t.Errorf("the dragged thumb is %v, want %v", got, active)
	}
	ct.tt.Release(590, 10)
}

// A track under the marks of changes leaves them showing: the editor
// paints the track, then the marks, then the thumb.
func TestCodeEditorScrollbarTrackUnderMarks(t *testing.T) {
	var old, nw strings.Builder
	for i := range 200 {
		line := fmt.Sprintf("line %d\n", i)
		old.WriteString(line)
		if i == 150 {
			line = "changed\n"
		}
		nw.WriteString(line)
	}
	st := &State{Buffer: NewBuffer(nw.String()), DiffBase: NewBuffer(old.String())}
	track := style.RGB(0, 0, 255)
	st.Scrollbar = ScrollbarStyle{TrackWidth: 14, ThumbWidth: 10, Track: track}
	tt := newTester(func() { View(st).Style(fillStyle) }, 800, 500)
	tt.SetScale(1)
	tt.Frame()
	ed := st.ed
	img := tt.Image()
	span := float32(ed.scrollMax()) + ed.viewH
	y := int(float32(ed.view.heights.top(150))/span*500) + 1
	// The change's mark is the first 3 DIPs of the 14 DIP bar.
	if got := img.RGBAAt(800-14+1, y); style.RGBA(got.R, got.G, got.B, float32(got.A)/255) == track {
		t.Fatalf("the track covers the change's mark at y %d", y)
	}
	// Below the change, the track shows.
	if got := img.RGBAAt(800-14+1, 400); style.RGBA(got.R, got.G, got.B, float32(got.A)/255) != track {
		t.Errorf("the track at y 400 is %v, want %v", got, track)
	}
}

// NoScrollbarCarets removes the caret marks alone, leaving the thumb and
// diagnostics. The default keeps the carets' overview on the vertical bar.
func TestCodeEditorNoScrollbarCarets(t *testing.T) {
	ct := newEditorTest(t, "", "|"+strings.Repeat("line\n", 200))
	ct.tt.SetScale(1)
	ct.st.Scrollbar = ScrollbarStyle{TrackWidth: 14, ThumbWidth: 10}
	ct.st.SetDiagnostics(ct.st.Buffer.Version(), []Diagnostic{{Start: ct.st.Buffer.Offset(Pos{Line: 150}), Severity: SeverityError}})
	ct.st.KeepScrollbars = true
	ct.tt.Move(-10, -10)
	ct.tt.Frame()

	span := float32(ct.st.ed.scrollMax()) + ct.st.ed.viewH
	y := func(line int) int {
		return int(float32(ct.st.ed.view.heights.top(line)) / span * 400)
	}
	pixel := func(x, y int) style.Color {
		c := ct.tt.Image().RGBAAt(x, y)
		return style.RGBA(c.R, c.G, c.B, float32(c.A)/255)
	}
	thumbY := int(ct.st.ed.barIn(ui.Rect{W: 600, H: 400}, false).thumbRect().Y) + 10
	thumb := pixel(595, thumbY)
	if thumb.A == 0 {
		t.Fatal("the kept scrollbar has no thumb")
	}
	barPixels := func() []uint32 {
		img := ct.tt.Image()
		var px []uint32
		for y := range 400 {
			for x := 586; x < 600; x++ {
				c := img.RGBAAt(x, y)
				px = append(px, uint32(c.R)<<24|uint32(c.G)<<16|uint32(c.B)<<8|uint32(c.A))
			}
		}
		return px
	}
	withCarets := barPixels()
	ct.st.NoScrollbarCarets = true
	ct.tt.Frame()
	withoutCarets := barPixels()
	if slices.Equal(withCarets, withoutCarets) {
		t.Fatal("NoScrollbarCarets did not remove the caret mark")
	}
	for row, col := 0, 0; row < 400; row++ {
		if row == y(0) || row == y(0)+1 || row == y(150) || row == y(150)+1 {
			continue
		}
		for col = range 14 {
			if got, want := withoutCarets[row*14+col], withCarets[row*14+col]; got != want {
				t.Fatalf("NoScrollbarCarets changed other scrollbar pixels at %d,%d: %#x, want %#x", row, col+586, got, want)
			}
		}
	}
	if got := pixel(595, thumbY); got != thumb {
		t.Fatalf("NoScrollbarCarets changed the thumb: %v, want %v", got, thumb)
	}
	if got, want := pixel(599, y(150)+1), ct.st.ed.theme.Error; got != want {
		t.Errorf("NoScrollbarCarets changed the diagnostic mark: %v, want %v", got, want)
	}
}

// The diff viewer's sides, which have no NoScrollbarCarets, keep the
// carets' marks.
func TestDiffViewScrollbarCarets(t *testing.T) {
	d := &DiffState{Old: NewBuffer("a"), New: NewBuffer("b")}
	for _, old := range []bool{false, true} {
		if d.sideOptions(old).noScrollbarCarets {
			t.Errorf("the diff viewer's side (old %v) hides the carets' marks", old)
		}
	}
}

// TestCodeEditorAutoscroll checks that a selection dragged past the
// text's right or left edge scrolls the editor that way.
func TestCodeEditorAutoscroll(t *testing.T) {
	ct := newEditorTest(t, "", "|"+strings.Repeat("x", 200))
	ct.tt.Press(300, 5)
	ct.tt.Move(650, 5)
	ct.tt.Advance(time.Second)
	right := ct.st.ed.scrollX
	if right <= 0 {
		t.Fatal("dragging past the right edge did not scroll")
	}
	if sel := ct.st.Selections()[0]; sel.Head <= sel.Anchor {
		t.Fatalf("selection %+v, want it to grow to the right", sel)
	}
	ct.tt.Move(5, 5)
	ct.tt.Advance(time.Second)
	ct.tt.Release(5, 5)
	if ct.st.ed.scrollX >= right {
		t.Fatal("dragging over the gutter did not scroll back")
	}
}

// TestCodeEditorScrollbarOnHover checks that the scroll bar's thumb
// shows while the pointer is over the editor, as a scroll container's
// does, and not otherwise, and over no track.
func TestCodeEditorScrollbarOnHover(t *testing.T) {
	ct := newEditorTest(t, "go", "|package main\n\nfunc main() {}\n")
	thumb := func() bool {
		img := ct.tt.Image()
		s := img.Bounds().Dx() / 600
		x, y := (600-scrollbarWidth/2)*s, 5*s
		return img.RGBAAt(x, y) != img.RGBAAt(x-scrollbarWidth*s, y)
	}
	ct.tt.Frame()
	if thumb() {
		t.Fatal("the thumb shows with the pointer away")
	}
	ct.tt.Move(300, 200)
	ct.tt.Frame()
	if !thumb() {
		t.Fatal("the thumb doesn't show with the pointer over the editor")
	}
	ct.tt.Move(-10, -10)
	ct.tt.Frame()
	if thumb() {
		t.Fatal("the thumb stayed as the pointer left")
	}
	// Over the bar, the thumb and no track: below the thumb, the bar is
	// the editor's background.
	x := float32(600 - scrollbarWidth/2)
	ct.tt.Move(x, 5)
	ct.tt.Frame()
	img := ct.tt.Image()
	s := img.Bounds().Dx() / 600
	if img.RGBAAt(int(x)*s, 390*s) != img.RGBAAt((int(x)-scrollbarWidth)*s, 390*s) {
		t.Error("the bar shows a track under its thumb")
	}
}

// TestCodeEditorKeepScrollbars checks that KeepScrollbars shows the
// thumb with the pointer away, as it shows on hover, and that
// NoScrollbars shows no bar, takes no press on it and leaves its room to
// the text, while the wheel still scrolls.
func TestCodeEditorKeepScrollbars(t *testing.T) {
	ct := newEditorTest(t, "go", "|package main\n\nfunc main() {}\n")
	bar := func() []uint32 {
		img := ct.tt.Image()
		s := img.Bounds().Dx() / 600
		var px []uint32
		for y := 0; y < 400*s; y++ {
			for x := (600 - scrollbarWidth) * s; x < 600*s; x++ {
				c := img.RGBAAt(x, y)
				px = append(px, uint32(c.R)<<24|uint32(c.G)<<16|uint32(c.B)<<8|uint32(c.A))
			}
		}
		return px
	}
	ct.tt.Move(-10, -10)
	ct.tt.Frame()
	none := bar()
	ct.st.KeepScrollbars = true
	ct.tt.Frame()
	away := bar()
	if slices.Equal(away, none) {
		t.Fatal("a kept thumb doesn't show with the pointer away")
	}
	ct.tt.Move(300, 200)
	ct.tt.Frame()
	if hovered := bar(); !slices.Equal(away, hovered) {
		t.Fatal("a kept thumb looks otherwise with the pointer away than on hover")
	}
	ct.st.KeepScrollbars = false
	ct.st.NoScrollbars = true
	ct.tt.Frame()
	if v, h := ct.st.ed.scrollbars(); v || h || ct.st.ed.trackWidth() != 0 {
		t.Fatalf("NoScrollbars: bars %v %v, room %v", v, h, ct.st.ed.trackWidth())
	}
	if !slices.Equal(bar(), none) {
		t.Fatal("NoScrollbars painted a bar on hover")
	}
	x := float32(600 - scrollbarWidth/2)
	ct.tt.Move(x, 5)
	if c := ct.tt.Cursor(); c != style.CursorText {
		t.Fatalf("cursor where the bar was %v, want the I-beam", c)
	}
	ct.tt.Press(x, 5)
	ct.tt.Move(x, 300)
	ct.tt.Release(x, 300)
	if ct.st.ScrollY() != 0 {
		t.Fatal("dragging where the bar was scrolled")
	}
	ct.tt.Scroll(300, 200, 0, 20)
	ct.tt.Frame()
	if ct.st.ScrollY() != 20 {
		t.Fatalf("the wheel scrolled to %v without bars, want 20", ct.st.ScrollY())
	}
	if ct.st.ViewportHeight() != 400 {
		t.Fatalf("ViewportHeight %v, want 400", ct.st.ViewportHeight())
	}
}

// TestCodeEditorScrollbarMaxLengthRatioAndPreference verifies that
// MaxLengthRatio caps the editor's scrollbar thumb with accurate drag
// roundtrip, and that AlwaysShowScrollbars shows the thumb with the pointer
// away unless NoScrollbars hides it.
func TestCodeEditorScrollbarMaxLengthRatioAndPreference(t *testing.T) {
	b := scrollbar{
		Box: ui.Rect{W: 100, H: 204}, View: 200, Content: 210,
		Style: ScrollbarStyle{MinLength: 24, MaxLengthRatio: 0.4},
	}
	if start, length := b.Thumb(); start != 2 || length != 80 {
		t.Fatalf("capped editor thumb: start=%v length=%v, want 2, 80", start, length)
	}
	b.Offset = 5
	start, _ := b.Thumb()
	if got := b.OffsetAt(start); got < 4.99 || got > 5.01 {
		t.Errorf("editor capped OffsetAt(Thumb()) = %v, want 5", got)
	}

	ct := newEditorTest(t, "go", "|package main\n\nfunc main() {}\n")
	bar := func() []uint32 {
		img := ct.tt.Image()
		s := img.Bounds().Dx() / 600
		var px []uint32
		for y := 0; y < 400*s; y++ {
			for x := (600 - scrollbarWidth) * s; x < 600*s; x++ {
				c := img.RGBAAt(x, y)
				px = append(px, uint32(c.R)<<24|uint32(c.G)<<16|uint32(c.B)<<8|uint32(c.A))
			}
		}
		return px
	}
	ct.tt.Move(-10, -10)
	ct.tt.Frame()
	none := bar()
	ct.tt.SetPreferences(ui.Preferences{AlwaysShowScrollbars: true})
	ct.tt.Frame()
	if slices.Equal(bar(), none) {
		t.Fatal("AlwaysShowScrollbars did not show the editor's thumb with pointer away")
	}
	ct.st.NoScrollbars = true
	ct.tt.Frame()
	if !slices.Equal(bar(), none) {
		t.Fatal("NoScrollbars painted a bar under AlwaysShowScrollbars")
	}
}

func TestCodeEditorMultiCursor(t *testing.T) {
	ct := newEditorTest(t, "go", "foo := 1\nbar := foo\nfoo++")
	ct.st.Select(0, 0)
	// Select next occurrence: the word, then each next.
	ct.key(ui.Cmd, ui.KeyD)
	ct.want("[foo] := 1\nbar := foo\nfoo++")
	ct.key(ui.Cmd, ui.KeyD)
	ct.key(ui.Cmd, ui.KeyD)
	ct.want("[foo] := 1\nbar := [foo]\n[foo]++")
	ct.typ("x")
	ct.want("x| := 1\nbar := x|\nx|++")
	ct.key(0, ui.KeyEscape)
	ct.want("x := 1\nbar := x\nx|++")
	// Add carets below, and type at each.
	ct = newEditorTest(t, "", "|ab\ncd\nef")
	ct.key(ui.Cmd|ui.Alt, ui.KeyDown)
	ct.key(ui.Cmd|ui.Alt, ui.KeyDown)
	ct.typ("-")
	ct.want("-|ab\n-|cd\n-|ef")
	// Going back up takes the last added away.
	ct.key(ui.Cmd|ui.Alt, ui.KeyUp)
	ct.want("-|ab\n-|cd\n-ef")
	// Select all occurrences.
	ct = newEditorTest(t, "", "a b a c |a")
	ct.key(ui.Cmd|ui.Shift, ui.KeyL)
	ct.want("[a] b [a] c [a]")
}

// A columnar selection (Alt+Shift drag) goes on as the wheel scrolls the
// view under the held pointer, to the lines that come under it.
func TestCodeEditorColumnSelectWheel(t *testing.T) {
	ct := newEditorTest(t, "", strings.Repeat("abcdefghij\n", 200))
	ed := &ct.st.ed
	lh := ed.view.lineHeight
	x0, x1 := ed.textX+ed.view.charWidth*2, ed.textX+ed.view.charWidth*5
	ed.input(InputEvent{Kind: InputPointerDown, X: x0, Y: lh / 2, Mods: ui.Alt | ui.Shift, Clicks: 1})
	ed.input(InputEvent{Kind: InputPointerMove, X: x1, Y: lh*3 + lh/2})
	if n := len(ed.sels); n != 4 {
		t.Fatalf("dragged over 4 lines, selected %d", n)
	}
	ed.input(InputEvent{Kind: InputScroll, DY: lh * 2})
	ed.input(InputEvent{Kind: InputPointerUp, X: x1, Y: lh*3 + lh/2})
	if n := len(ed.sels); n != 6 {
		t.Fatalf("after scrolling 2 lines, %d selected, want 6", n)
	}
	for _, s := range ed.sels {
		if s.end()-s.start() != 3 {
			t.Fatalf("selection %+v isn't the 3 columns dragged over", s)
		}
	}
}

func TestCodeEditorLines(t *testing.T) {
	ct := newEditorTest(t, "go", "one\ntw|o\nthree")
	ct.key(ui.Alt, ui.KeyUp)
	ct.want("tw|o\none\nthree")
	ct.key(ui.Alt, ui.KeyDown)
	ct.key(ui.Alt, ui.KeyDown)
	ct.want("one\nthree\ntw|o")
	ct.key(ui.Alt|ui.Shift, ui.KeyUp)
	ct.want("one\nthree\ntw|o\ntwo")
	// Deleting a line keeps the caret's column, as Zed's.
	ct.key(ui.Cmd|ui.Shift, ui.KeyK)
	ct.want("one\nthree\ntw|o")
	ct.key(ui.Ctrl, ui.KeyJ)
	ct.want("one\nthree\ntw|o")
	ct = newEditorTest(t, "go", "a|\n  b\nc")
	ct.key(ui.Ctrl, ui.KeyJ)
	ct.want("a |b\nc")
	// Toggle comments at the least indentation, and back.
	ct = newEditorTest(t, "go", "\tif x {\n\t\t[y()\n\t}]")
	ct.key(ui.Cmd, ui.KeySlash)
	if got := ct.st.Buffer.String(); got != "\tif x {\n\t// \ty()\n\t// }" {
		t.Fatalf("commented %q", got)
	}
	ct.key(ui.Cmd, ui.KeySlash)
	if got := ct.st.Buffer.String(); got != "\tif x {\n\t\ty()\n\t}" {
		t.Fatalf("uncommented %q", got)
	}
	// Indent and outdent.
	ct = newEditorTest(t, "python", "[a\nb]")
	ct.key(ui.Cmd, ui.KeyBracketRight)
	ct.want("[    a\n    b]")
	ct.key(ui.Cmd, ui.KeyBracketLeft)
	ct.want("[a\nb]")
}

// The caret blinks by the frames' time, and shows again as it moves.
func TestCodeEditorCaretBlinks(t *testing.T) {
	ct := newEditorTest(t, "", "hello|")
	tt := ct.tt
	ct.key(0, ui.KeyLeft)
	shown := bytes.Clone(tt.Image().Pix)
	tt.Advance(blinkInterval)
	if bytes.Equal(tt.Image().Pix, shown) {
		t.Fatal("the caret still shows a blink on")
	}
	ct.key(0, ui.KeyRight)
	ct.key(0, ui.KeyLeft)
	if !bytes.Equal(tt.Image().Pix, shown) {
		t.Error("the caret does not show as it moved")
	}
}

func TestCodeEditorUndo(t *testing.T) {
	ct := newEditorTest(t, "", "|")
	ct.typ("abc")
	// Typing in a row is one step.
	ct.key(ui.Cmd, ui.KeyZ)
	ct.want("|")
	ct.key(ui.Cmd|ui.Shift, ui.KeyZ)
	ct.want("abc|")
	// A pause makes another.
	time.Sleep(groupTimeout + 50*time.Millisecond)
	ct.typ("d")
	ct.key(ui.Cmd, ui.KeyZ)
	ct.want("abc|")
	// Undo puts the selections back.
	ct = newEditorTest(t, "", "x [hello] y")
	ct.typ("b")
	ct.want("x b| y")
	ct.key(ui.Cmd, ui.KeyZ)
	ct.want("x [hello] y")
}

func TestCodeEditorClipboard(t *testing.T) {
	ct := newEditorTest(t, "", "one\ntw|o\nthree")
	// Copying a caret alone copies its line, which pastes above a line.
	ct.key(ui.Cmd, ui.KeyC)
	if got := ct.tt.Clipboard(); got != "two\n" {
		t.Fatalf("copied %q", got)
	}
	ct.st.Select(1, 1)
	ct.key(ui.Cmd, ui.KeyV)
	ct.want("two\no|ne\ntwo\nthree")
	// Cut of several selections pastes back piece by piece.
	ct = newEditorTest(t, "", "[a] [b] [c]")
	ct.key(ui.Cmd, ui.KeyX)
	ct.want("| | |")
	ct.key(ui.Cmd, ui.KeyV)
	ct.want("a| b| c|")
	// Pasting text from elsewhere.
	ct.tt.SetClipboard("zz")
	ct.key(ui.Cmd, ui.KeyV)
	ct.want("azz| bzz| czz|")
	// Pasting what was just copied over the selection still copied puts
	// the caret after it, and pasting again pastes it again.
	ct = newEditorTest(t, "", "say [hello] there")
	ct.key(ui.Cmd, ui.KeyC)
	ct.key(ui.Cmd, ui.KeyV)
	ct.want("say hello| there")
	ct.key(ui.Cmd, ui.KeyV)
	ct.want("say hellohello| there")
	// As does typing over a selection the character typed.
	ct = newEditorTest(t, "", "a[b]c")
	ct.typ("b")
	ct.want("ab|c")
}

func TestCodeEditorMultiCursorPaste(t *testing.T) {
	oldClip := lastClip
	t.Cleanup(func() { lastClip = oldClip })

	for _, tc := range []struct {
		name string
		init string
		clip string
		want string
	}{
		{name: "carets", init: "a|\nb|", clip: "1\n2", want: "a1|\nb2|"},
		{name: "selections", init: "[a]\n[b]", clip: "1\n2", want: "1|\n2|"},
		{name: "adjacent-selections", init: "[ab][ab]", clip: "x\ny", want: "x|y|"},
		{name: "trailing-newline", init: "a|\nb|", clip: "1\n2\n", want: "a1|\nb2|"},
		{name: "single-line-trailing-newline", init: "a|\nb|", clip: "1\n", want: "a1\n|\nb1\n|"},
		{name: "mismatched-line-count", init: "a|\nb|", clip: "1\n2\n3", want: "a1\n2\n3|\nb1\n2\n3|"},
		{name: "trailing-blank-line", init: "[a]\n[b]", clip: "1\n\n", want: "1|\n|"},
		{name: "trailing-blank-line-mismatch", init: "a|\nb|\nc|", clip: "1\n\n", want: "a1\n\n|\nb1\n\n|\nc1\n\n|"},
		{name: "two-blank-lines", init: "[a]\n[b]", clip: "\n\n", want: "|\n|"},
		{name: "single-newline", init: "a|\nb|", clip: "\n", want: "a\n|\nb\n|"},
		{name: "crlf", init: "a|\nb|", clip: "1\r\n2\r\n", want: "a1|\nb2|"},
		{name: "cr", init: "a|\nb|", clip: "1\r2\r", want: "a1|\nb2|"},
		{name: "single-cursor-trailing-newline", init: "a|", clip: "1\n", want: "a1\n|"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lastClip = clipboard{}
			ct := newEditorTest(t, "", tc.init)
			ct.tt.SetClipboard(tc.clip)
			ct.key(ui.Cmd, ui.KeyV)
			ct.want(tc.want)
		})
	}

	t.Run("insert-keeps-full-text", func(t *testing.T) {
		lastClip = clipboard{}
		ct := newEditorTest(t, "", "a|\nb|")
		ct.st.Insert("1\n2")
		ct.tt.Frame()
		ct.want("a1\n2|\nb1\n2|")
	})

	t.Run("single-cursor-cr-preserved", func(t *testing.T) {
		lastClip = clipboard{}
		ct := newEditorTest(t, "", "|")
		ct.tt.SetClipboard("one\rtwo")
		ct.key(ui.Cmd, ui.KeyV)
		if got := written(t, ct.st.Buffer); got != "one\rtwo" {
			t.Fatalf("written %q, want %q", got, "one\rtwo")
		}
	})

	t.Run("internal-multiline-selection", func(t *testing.T) {
		src := newEditorTest(t, "", "[one\ntwo\n]")
		src.key(ui.Cmd, ui.KeyC)
		dst := newEditorTest(t, "", "a|\nb|")
		dst.tt.SetClipboard(src.tt.Clipboard())
		dst.key(ui.Cmd, ui.KeyV)
		dst.want("aone|\nbtwo|")
	})

	t.Run("preserve-lastclip-whole-line-single-to-multi", func(t *testing.T) {
		src := newEditorTest(t, "", "o|ne\ntwo")
		src.key(ui.Cmd, ui.KeyC)
		dst := newEditorTest(t, "", "a|\nb|")
		dst.tt.SetClipboard(src.tt.Clipboard())
		dst.key(ui.Cmd, ui.KeyV)
		dst.want("one\na|\none\nb|")
	})

	t.Run("preserve-lastclip-whole-line-multi-to-multi", func(t *testing.T) {
		src := newEditorTest(t, "", "o|ne\nt|wo")
		src.key(ui.Cmd, ui.KeyC)
		dst := newEditorTest(t, "", "a|\nb|")
		dst.tt.SetClipboard(src.tt.Clipboard())
		dst.key(ui.Cmd, ui.KeyV)
		dst.want("one\na|\ntwo\nb|")
	})

	t.Run("preserve-lastclip-multiline-pieces", func(t *testing.T) {
		src := newEditorTest(t, "", "[a\nb] [c\nd]")
		src.key(ui.Cmd, ui.KeyC)
		dst := newEditorTest(t, "", "x|\ny|")
		dst.tt.SetClipboard(src.tt.Clipboard())
		dst.key(ui.Cmd, ui.KeyV)
		dst.want("xa\nb|\nyc\nd|")
	})

	t.Run("selection-of-copied-text", func(t *testing.T) {
		// A whole line copied, then the same text copied as a selection,
		// pastes inline: the clipboard is what was copied last.
		ct := newEditorTest(t, "", "o|ne\ntwo")
		ct.key(ui.Cmd, ui.KeyC)
		ct.st.Select(0, 4) // "one\n"
		ct.key(ui.Cmd, ui.KeyC)
		dst := newEditorTest(t, "", "a|b")
		dst.tt.SetClipboard(ct.tt.Clipboard())
		dst.key(ui.Cmd, ui.KeyV)
		dst.want("aone\n|b")
	})

	t.Run("other-text-of-same-length", func(t *testing.T) {
		// Text from elsewhere as long as what was copied pastes as itself.
		src := newEditorTest(t, "", "o|ne\ntwo")
		src.key(ui.Cmd, ui.KeyC)
		dst := newEditorTest(t, "", "a|b")
		dst.tt.SetClipboard("six\n")
		dst.key(ui.Cmd, ui.KeyV)
		dst.want("asix\n|b")
	})

	t.Run("large-whole-line", func(t *testing.T) {
		big := strings.Repeat("x", 2<<20)
		src := newEditorTest(t, "", "|"+big)
		src.key(ui.Cmd, ui.KeyC)
		if got := src.tt.Clipboard(); got != big+"\n" {
			t.Fatalf("clipboard len = %d, want %d", len(got), len(big)+1)
		}
		dst := newEditorTest(t, "", "a|b")
		dst.tt.SetClipboard(src.tt.Clipboard())
		dst.key(ui.Cmd, ui.KeyV)
		if got, want := written(t, dst.st.Buffer), big+"\nab"; got != want {
			t.Fatalf("pasted %d bytes, want the line above: %d", len(got), len(want))
		}
	})
}

func TestCodeEditorComposition(t *testing.T) {
	ct := newEditorTest(t, "", "a|b\nc|d")
	ct.tt.Compose("に", 1)
	ct.want("aに|b\ncに|d")
	ct.tt.Compose("にほ", 2)
	ct.want("aにほ|b\ncにほ|d")
	ct.tt.Type("日本")
	ct.want("a日本|b\nc日本|d")
	ct.key(ui.Cmd, ui.KeyZ)
	ct.want("a|b\nc|d")
}

// A composition the input method cancels leaves no step behind: the
// first Cmd+Z takes back the edit before it.
func TestCodeEditorCompositionCancelLeavesNoUndoStep(t *testing.T) {
	ct := newEditorTest(t, "", "|")
	ct.typ("a")
	ct.tt.Compose("に", 1)
	ct.tt.Compose("", 0)
	ct.want("a|")
	ct.key(ui.Cmd, ui.KeyZ)
	ct.want("|")

	// Over a selection, the composition took the text away, which Undo
	// puts back.
	ct = newEditorTest(t, "", "a[bc]|\nd|")
	ct.tt.Compose("に", 1)
	ct.tt.Compose("", 0)
	ct.want("a|\nd|")
	ct.key(ui.Cmd, ui.KeyZ)
	ct.want("a[bc]\nd|")

	// A committed composition's step lets go of the text it found.
	ct = newEditorTest(t, "", "a|")
	ct.tt.Compose("に", 1)
	ct.tt.Type("日")
	ct.want("a日|")
	if u := ct.st.Buffer.undo; len(u) != 1 || !u[0].before.Same(rope.Text{}) || !u[0].beforeEnds.Same(rope.Text{}) {
		t.Fatalf("a committed composition keeps the text it found: %d steps", len(u))
	}
	ct.key(ui.Cmd, ui.KeyZ)
	ct.want("a|")
}

// Enter while an input method composes is its own, as choosing a
// candidate: the editor breaks no line and leaves the composition to the
// input method, which commits it (#1815).
func TestCodeEditorComposingEnter(t *testing.T) {
	ct := newEditorTest(t, "", "a|b")
	ct.tt.Compose("に", 1)
	ct.key(0, ui.KeyEnter)
	ct.want("aに|b")
	if _, marked := ct.st.ed.MarkedRange(); !marked {
		t.Fatal("Enter ended the composition")
	}
	ct.tt.Type("に")
	ct.key(0, ui.KeyEnter)
	ct.want("aに\n|b")
}

func TestCodeEditorComposingState(t *testing.T) {
	var zero State
	if zero.Composing() {
		t.Fatal("zero State must not report Composing")
	}
	if s, e, ok := zero.MarkedRange(); ok || s != 0 || e != 0 {
		t.Fatalf("zero State MarkedRange = (%d, %d, %v), want (0, 0, false)", s, e, ok)
	}

	ct := newEditorTest(t, "", "中文|!")
	if ct.st.Composing() {
		t.Fatal("expected Composing false before IME composition")
	}
	if _, _, ok := ct.st.MarkedRange(); ok {
		t.Fatal("expected MarkedRange ok=false before IME composition")
	}

	ct.tt.Compose("nihao", 5)
	if !ct.st.Composing() {
		t.Fatal("expected Composing true while composing")
	}
	wantStart := len("中文")
	wantEnd := wantStart + len("nihao")
	if s, e, ok := ct.st.MarkedRange(); !ok || s != wantStart || e != wantEnd {
		t.Fatalf("MarkedRange = (%d, %d, %v), want (%d, %d, true)", s, e, ok, wantStart, wantEnd)
	}

	// Updating preedit updates the byte range.
	ct.tt.Compose("你好", 2)
	wantEnd = wantStart + len("你好")
	if s, e, ok := ct.st.MarkedRange(); !ok || s != wantStart || e != wantEnd {
		t.Fatalf("updated MarkedRange = (%d, %d, %v), want (%d, %d, true)", s, e, ok, wantStart, wantEnd)
	}

	// Committing clears composing state.
	ct.tt.Type("你好")
	if ct.st.Composing() {
		t.Fatal("expected Composing false after commit")
	}
	if _, _, ok := ct.st.MarkedRange(); ok {
		t.Fatal("expected MarkedRange ok=false after commit")
	}

	// Cancelling composition (empty marked text) also clears composing state.
	ct.tt.Compose("abc", 3)
	if !ct.st.Composing() {
		t.Fatal("expected Composing true for second composition")
	}
	ct.tt.Compose("", 0)
	if ct.st.Composing() {
		t.Fatal("expected Composing false after cancel")
	}
}

func TestCodeEditorFind(t *testing.T) {
	ct := newEditorTest(t, "", "|cat Cat cat dog")
	ct.st.Find("cat")
	ct.tt.Frame()
	if n, cur := ct.st.FindMatches(); n != 3 || cur != 0 {
		t.Fatalf("matches %d, %d", n, cur)
	}
	ct.st.ed.find.caseSens = true
	ct.st.ed.find.stale = true
	if n, _ := ct.st.FindMatches(); n != 2 {
		t.Fatalf("case-sensitive matches %d", n)
	}
	ct.st.ed.find.replace = "cow"
	ct.st.ed.find.replaceAll(&ct.st.ed)
	if got := ct.st.Buffer.String(); got != "cow Cat cow dog" {
		t.Fatalf("replaced %q", got)
	}
	ct.st.ed.find.regex, ct.st.ed.find.query, ct.st.ed.find.replace, ct.st.ed.find.stale = true, `c(\w+)`, "<$1>", true
	ct.st.ed.find.replaceAll(&ct.st.ed)
	if got := ct.st.Buffer.String(); got != "<ow> Cat <ow> dog" {
		t.Fatalf("replaced with a regular expression %q", got)
	}
}

func TestCodeEditorFindQuery(t *testing.T) {
	ct := newEditorTest(t, "", "|cat Cat catalog dog")
	if got := ct.st.FindQuery(); got != (FindQuery{}) {
		t.Fatalf("initial FindQuery = %+v, want zero", got)
	}

	q := FindQuery{Text: "cat", CaseSensitive: true, WholeWord: true}
	ct.st.SetFindQuery(q)
	if got := ct.st.FindQuery(); got != q {
		t.Fatalf("FindQuery = %+v, want %+v", got, q)
	}
	if ct.st.ed.find.open {
		t.Fatal("SetFindQuery opened the find bar")
	}
	if sel := ct.st.Selection(); sel != (Selection{Anchor: 0, Head: 0}) {
		t.Fatalf("SetFindQuery moved selection to %+v", sel)
	}

	// FindNext runs with the bar closed and honors the options.
	if !ct.st.Run(FindNext) {
		t.Fatal("FindNext found no match")
	}
	if got := ct.st.SelectedText(); got != "cat" || ct.st.Selection() != (Selection{Anchor: 0, Head: 3}) {
		t.Fatalf("FindNext selected %q at %+v, want \"cat\" at [0,3]", got, ct.st.Selection())
	}
	// Wrapping around skips "Cat" (case) and "catalog" (whole word).
	if !ct.st.Run(FindNext) || ct.st.Selection() != (Selection{Anchor: 0, Head: 3}) {
		t.Fatalf("second FindNext selected %+v, want wrap to [0,3]", ct.st.Selection())
	}
	if ct.st.ed.find.open {
		t.Fatal("FindNext opened the find bar")
	}

	// Regexp option works with the bar closed too.
	ct.st.SetFindQuery(FindQuery{Text: `c\w+g`, Regexp: true})
	if !ct.st.Run(FindNext) || ct.st.SelectedText() != "catalog" {
		t.Fatalf("regexp FindNext selected %q, want \"catalog\"", ct.st.SelectedText())
	}

	// SetFindQuery while the bar is open refreshes matches without moving the
	// selection, even when the previous query had no matches (pending scrollTo).
	ct.st.Select(0, 0)
	ct.st.Find("missing")
	ct.tt.Frame()
	ct.st.SetFindQuery(FindQuery{Text: "dog"})
	ct.tt.Frame()
	if n, _ := ct.st.FindMatches(); n != 1 {
		t.Fatalf("FindMatches after SetFindQuery = %d, want 1", n)
	}
	if sel := ct.st.Selection(); sel != (Selection{Anchor: 0, Head: 0}) {
		t.Fatalf("SetFindQuery with open bar moved selection to %+v", sel)
	}

	// UseSelectionForFind updates Text while keeping options, and can seed another State.
	ct.st.Select(4, 7) // "Cat"
	ct.st.SetFindQuery(FindQuery{Text: "dog", CaseSensitive: true})
	ct.st.Run(UseSelectionForFind)
	want := FindQuery{Text: "Cat", CaseSensitive: true}
	if got := ct.st.FindQuery(); got != want {
		t.Fatalf("FindQuery after UseSelectionForFind = %+v, want %+v", got, want)
	}
	other := newEditorTest(t, "", "|cat Cat")
	other.st.SetFindQuery(ct.st.FindQuery())
	if !other.st.Run(FindNext) || other.st.SelectedText() != "Cat" {
		t.Fatalf("shared FindQuery in second State selected %q, want \"Cat\"", other.st.SelectedText())
	}
	if other.st.ed.find.open {
		t.Fatal("shared FindNext opened the find bar")
	}
}

func TestCodeEditorFold(t *testing.T) {
	ct := newEditorTest(t, "go", "func a() {\n\tx()\n\ty()\n}\nfunc b() {}")
	h := &ct.st.ed.view.heights
	before := h.total()
	ct.st.Fold(0)
	ct.tt.Frame()
	if got := ct.st.Folded(); len(got) != 1 || got[0] != 0 {
		t.Fatalf("folded %v", got)
	}
	if h.total() != before-2*float64(ct.st.ed.view.lineHeight) {
		t.Fatalf("folded height %v of %v", h.total(), before)
	}
	// Moving down skips what the fold hides.
	ct.st.Select(0, 0)
	ct.key(0, ui.KeyDown)
	if p := ct.st.CursorPos(); p.Line != 3 {
		t.Fatalf("caret went to line %d", p.Line)
	}
	ct.run(UnfoldAll)
	if h.total() != before {
		t.Fatalf("unfolded height %v of %v", h.total(), before)
	}
}

func TestCodeEditorNoFolding(t *testing.T) {
	ct := newEditorTest(t, "", "|one\n  two\nthree")
	ct.st.Bindings = []Binding{{Key: ui.KeyF2, Command: Fold}}
	ct.st.NoFolding = true
	ct.tt.Frame()
	ct.key(0, ui.KeyF2)
	if got := ct.st.Folded(); len(got) != 0 {
		t.Fatalf("Fold with NoFolding folded %v", got)
	}
	ct.key(ui.Cmd, ui.KeyK)
	ct.key(ui.Cmd, ui.Key0)
	if got := ct.st.Folded(); len(got) != 0 {
		t.Fatalf("Fold All with NoFolding folded %v", got)
	}
	if ct.st.Run(Fold) {
		t.Fatal("Fold ran with NoFolding")
	}
	// Every command that folds, but none that unfolds.
	for cmd := Fold; cmd <= FoldLevel9; cmd++ {
		ct.st.Run(SelectAll)
		ct.st.Run(cmd)
		if got := ct.st.Folded(); len(got) != 0 {
			t.Fatalf("%v with NoFolding folded %v", cmd, got)
		}
	}
	ct.st.SetSelections(Selection{})
	for _, cmd := range []Command{Unfold, ToggleFold, UnfoldAll, UnfoldRecursive} {
		ct.st.Fold(0)
		if got := ct.st.Folded(); !slices.Equal(got, []int{0}) {
			t.Fatalf("State.Fold with NoFolding folded %v, want [0]", got)
		}
		if !ct.st.Run(cmd) || len(ct.st.Folded()) != 0 {
			t.Fatalf("%v with NoFolding left %v folded", cmd, ct.st.Folded())
		}
	}
	ct.st.NoFolding = false
	ct.tt.Frame()
	ct.key(ui.Cmd, ui.KeyK)
	ct.key(ui.Cmd, ui.Key0)
	if got := ct.st.Folded(); !slices.Equal(got, []int{0}) {
		t.Fatalf("Fold All folded %v, want [0]", got)
	}
}

// TestCodeEditorCJKWords moves and deletes by words in Chinese and
// Japanese: a character at a time, as they have no spaces (#668).
func TestCodeEditorCJKWords(t *testing.T) {
	ct := newEditorTest(t, "", "|Go语言 今日は")
	for _, want := range []string{"Go|语言 今日は", "Go语|言 今日は", "Go语言| 今日は", "Go语言 今|日は", "Go语言 今日|は", "Go语言 今日は|"} {
		ct.run(MoveWordRight)
		ct.want(want)
	}
	ct.run(MoveWordLeft)
	ct.want("Go语言 今日|は")
	ct.run(DeleteWordLeft)
	ct.want("Go语言 今|は")
	ct = newEditorTest(t, "", "我们去公园散步|")
	ct.run(DeleteWordLeft)
	ct.want("我们去公园散|")
	ct.run(MoveSubwordLeft)
	ct.want("我们去公园|散")
}

func TestCJKWordAt(t *testing.T) {
	r := rope.TextOf(rope.Build("say 我们，ok"))
	for _, c := range []struct{ off, a, z int }{
		{0, 0, 3}, {4, 4, 7}, {5, 4, 7}, {7, 7, 10}, {10, 7, 10}, {13, 13, 15},
	} {
		if a, z := wordAt(r, c.off, ""); a != c.a || z != c.z {
			t.Errorf("wordAt(%d) = %d, %d, want %d, %d", c.off, a, z, c.a, c.z)
		}
	}
}

func TestCodeEditorFoldImports(t *testing.T) {
	for _, tc := range []struct {
		lang, text string
		want       []fold
	}{
		// A block in brackets alone folds by them, as before.
		{"go", "package main\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n\nfunc main() {}", []fold{{2, 4}}},
		// Several, to the closing line of the last.
		{"go", "package main\n\nimport \"fmt\"\nimport (\n\t\"os\"\n)\n\nfunc main() {}", []fold{{2, 5}}},
		// One import alone does not fold.
		{"go", "package main\n\nimport \"fmt\"\n\nfunc main() {}", nil},
		// A run of them, a long one in it, and blank lines between.
		{"typescript", "// x\nimport a from './a'\nimport {\n  b,\n  c,\n} from './b'\n\nimport './d'\n\nconst e = a", []fold{{1, 7}}},
		{"python", "\"\"\"Doc.\"\"\"\nimport os\nfrom x import (\n    a,\n)\nimport sys\n\nprint(os)", []fold{{1, 5}}},
		{"rust", "use std::io;\npub use crate::x;\n\nfn main() {}", []fold{{0, 1}}},
		{"c", "#include <stdio.h>\n#include \"x.h\"\n\nint main() {}", []fold{{0, 1}}},
		{"java", "package a;\n\nimport a.B;\nimport a.C;\n\nclass D {}", []fold{{2, 3}}},
		// Not the lines of a docstring.
		{"python", "\"\"\"\nfrom here on\nimport this\n\"\"\"\nimport os\nimport sys\n", []fold{{4, 5}}},
		{"go", "// import a\n// import b\npackage main\n", nil},
		// None in a language without imports.
		{"markdown", "import a\nimport b\n", nil},
	} {
		ct := newEditorTest(t, tc.lang, tc.text)
		ct.st.FoldImports()
		if got := ct.st.ed.folds; !slices.Equal(got, tc.want) {
			t.Errorf("%s: folds %v, want %v", tc.lang, got, tc.want)
		}
	}
	// The gutter marks the run's first line, not the others.
	ct := newEditorTest(t, "javascript", "import a from 'a'\nimport b from 'b'\nimport c from 'c'\n\nf(a, b, c)")
	if !ct.st.ed.foldable(0) || ct.st.ed.foldable(1) {
		t.Errorf("foldable %v %v, want the first line only", ct.st.ed.foldable(0), ct.st.ed.foldable(1))
	}
}

// TestSelectSmallerAfterEdit checks that the selections Select Larger grew
// move with the text edited since, as the carets do: Select Smaller takes
// them back to where their text went, not to where it was.
func TestSelectSmallerAfterEdit(t *testing.T) {
	// Typed over the word selected: the caret is after the letter, not
	// between its bytes, where the next letter typed would break it.
	ct := newEditorTest(t, "", "a|b cd")
	ct.run(SelectLarger)
	ct.want("[ab] cd")
	ct.typ("é")
	ct.run(SelectSmaller)
	ct.want("é| cd")
	ct.typ("z")
	ct.want("éz| cd")
	// The text is shorter than the caret was far.
	ct = newEditorTest(t, "", "abc|def")
	ct.run(SelectLarger)
	ct.want("[abcdef]")
	ct.typ("x")
	ct.run(SelectSmaller)
	ct.want("x|")
	// An edit of the app's before the selection.
	ct = newEditorTest(t, "", "one two thr|ee")
	ct.run(SelectLarger)
	ct.want("one two [three]")
	ct.st.Buffer.Edit(Edit{Start: 0, End: 4})
	ct.run(SelectSmaller)
	ct.want("two thr|ee")
}

// TestDragFollowsEdits checks that a drag goes on from where its start
// went with the text edited since the press, as under a reply that
// streams in, and that the carets an Alt drag keeps go with it too.
func TestDragFollowsEdits(t *testing.T) {
	ct := newEditorTest(t, "", "aé\nxyz")
	ct.tt.Press(300, 5) // past the end of the first line
	ct.want("aé|\nxyz")
	ct.st.Buffer.Edit(Edit{Start: 0, End: 1})
	ct.tt.Move(0, 5)
	ct.want("[é]\nxyz")
	ct.tt.Release(0, 5)

	ct = newEditorTest(t, "", "aé|\nxyz")
	y := 5 + ct.st.ed.view.lineHeight
	// The editor takes these itself: a Tester's press holds no modifier.
	ct.st.ed.input(InputEvent{Kind: InputPointerDown, X: 300, Y: y, Clicks: 1, Mods: ui.Alt})
	ct.want("aé|\nxyz|")
	ct.st.Buffer.Edit(Edit{Start: 0, End: 1})
	ct.st.ed.input(InputEvent{Kind: InputPointerMove, Y: y, Mods: ui.Alt})
	ct.want("é|\n[xyz]")
}

func TestCodeEditorWords(t *testing.T) {
	ct := newEditorTest(t, "", "|fooBar_baz qux")
	ct.run(MoveSubwordRight)
	ct.want("foo|Bar_baz qux")
	ct.run(MoveSubwordRight)
	ct.want("fooBar|_baz qux")
	ct.run(MoveWordRight)
	ct.want("fooBar_baz| qux")
	ct.run(MoveWordLeft)
	ct.want("|fooBar_baz qux")
	// Selecting larger: the word, the string, its quotes, the brackets.
	ct = newEditorTest(t, "go", `f(x, "a b|c")`)
	ct.run(SelectLarger)
	ct.want(`f(x, "a [bc]")`)
	ct.run(SelectLarger)
	ct.want(`f(x, "[a bc]")`)
	ct.run(SelectLarger)
	ct.want(`f(x, ["a bc"])`)
	ct.run(SelectLarger)
	ct.want(`f([x, "a bc"])`)
	ct.run(SelectSmaller)
	ct.want(`f(x, ["a bc"])`)
	// A selection of a pair grows to the pair around it, and a caret
	// after a pair selects that pair, as Zed does.
	ct = newEditorTest(t, "go", `g(f[(x)])`)
	ct.run(SelectLarger)
	ct.want(`g([f(x)])`)
	ct.run(SelectLarger)
	ct.want(`g[(f(x))]`)
	ct = newEditorTest(t, "go", `g(f(x)|)`)
	ct.run(SelectLarger)
	ct.want(`g(f[(x)])`)
	// Moving to the bracket goes to the same side of the other one.
	ct = newEditorTest(t, "go", `g(f(x)|)`)
	ct.run(MoveToBracket)
	ct.want(`g(f|(x))`)
	ct.run(MoveToBracket)
	ct.want(`g(f(x)|)`)
	ct = newEditorTest(t, "go", `g(f(|x))`)
	ct.run(MoveToBracket)
	ct.want(`g(f(x|))`)
	ct.run(MoveToBracket)
	ct.want(`g(f(|x))`)
	// Case conversions.
	ct = newEditorTest(t, "", "[fooBarBaz]")
	ct.run(SnakeCase)
	ct.want("[foo_bar_baz]")
	ct.run(KebabCase)
	ct.want("[foo-bar-baz]")
	ct.run(PascalCase)
	ct.want("[FooBarBaz]")
}

func TestCodeEditorBracketsFar(t *testing.T) {
	// 70 KB in 71 lines: past the 64 KB bound, within the 1000 lines.
	far := strings.Repeat(strings.Repeat("x", 1000)+"\n", 70)
	for _, text := range []string{"f(\n" + far + "|)", "f(|\n" + far + ")", "f(\n" + far + ")|"} {
		ct := newEditorTest(t, "go", text)
		at := ct.st.Selections()[0].Head
		ct.run(MoveToBracket)
		if got := ct.st.Selections()[0].Head; got != at {
			t.Errorf("caret at %d moved to %d", at, got)
		}
	}
}

// Two editors of one buffer follow each other's edits.
func TestCodeEditorSharedBuffer(t *testing.T) {
	buf := NewBuffer("hello world")
	a, b := &State{Buffer: buf}, &State{Buffer: buf}
	tt := newTester(func() {
		ui.Row().Style(fillStyle).Children(func() {
			focus(View(a).Style(style.Grow(1)))
			View(b).Style(style.Grow(1))
		})
	}, 800, 300)
	b.Select(6, 11)
	a.Select(0, 0)
	tt.Frame()
	tt.Type("¡")
	if got := buf.String(); got != "¡hello world" {
		t.Fatalf("text %q", got)
	}
	if s := b.Selection(); s.Start() != 8 || s.End() != 13 {
		t.Fatalf("other editor's selection %+v", s)
	}
}

func TestCodeEditorGutterDigits(t *testing.T) {
	st := &State{Buffer: NewBuffer("")}
	tt := newTester(func() {
		View(st).Style(fillStyle)
	}, 600, 400)
	textOrigin := func(lines int) float32 {
		st.Buffer.Set(strings.Repeat("x\n", lines-1) + "x")
		tt.Frame()
		return st.ed.textX
	}

	before := textOrigin(999)
	if after := textOrigin(1_000); after <= before {
		t.Errorf("with the default gutter, text origin at 1,000 lines = %v, want greater than %v", after, before)
	}

	st.GutterDigits = 5
	before = textOrigin(999)
	for _, lines := range []int{1_000, 99_999} {
		if after := textOrigin(lines); after != before {
			t.Errorf("with five gutter digits, text origin at %d lines = %v, want %v", lines, after, before)
		}
	}
	if after := textOrigin(100_000); after <= before {
		t.Errorf("with five gutter digits, text origin at 100,000 lines = %v, want greater than %v", after, before)
	}

	// One and two digits make the gutter narrower than the default's three,
	// one digit's narrower still, and it grows as the lines need more.
	origin := func(digits, lines int) float32 {
		st.GutterDigits = digits
		return textOrigin(lines)
	}
	three, two, one := origin(0, 9), origin(2, 9), origin(1, 9)
	if !(one < two && two < three) {
		t.Errorf("text origin with 1, 2 and the default 3 digits at 9 lines = %v, %v, %v, want increasing", one, two, three)
	}
	if got := origin(3, 9); got != three {
		t.Errorf("text origin with three gutter digits = %v, want the default's %v", got, three)
	}
	if got := origin(1, 10); got != two {
		t.Errorf("with one gutter digit, text origin at 10 lines = %v, want two digits' %v", got, two)
	}
}

// GutterPadding moves the text's origin without widening the gutter itself.
func TestCodeEditorGutterPadding(t *testing.T) {
	ct := newEditorTest(t, "", "first\nsecond\nthird")
	st, ed := ct.st, &ct.st.ed
	if got := st.TextX() - ed.gutterW; got != 4 {
		t.Fatalf("default gutter padding = %v, want 4", got)
	}
	gutterWidth := ed.gutterW
	clickedLine := -1
	st.OnGutterClick = func(line int) { clickedLine = line }
	st.GutterPadding = 16
	ct.tt.Frame()
	if got := st.TextX() - ed.gutterW; got != 16 {
		t.Fatalf("configured gutter padding = %v, want 16", got)
	}
	if ed.gutterW != gutterWidth {
		t.Fatalf("gutter width = %v, want unchanged %v", ed.gutterW, gutterWidth)
	}
	caret, ok := st.Rect(st.Buffer.Offset(Pos{Line: 1}))
	if !ok || caret.X != st.TextX() {
		t.Fatalf("line starts at %+v, want text origin %v", caret, st.TextX())
	}

	ct.tt.ClickAt(ed.gutterW-4, ed.r.Y+st.ed.view.lineHeight*1.5)
	if clickedLine != 1 {
		t.Fatalf("gutter click line = %d, want 1", clickedLine)
	}
	ct.tt.ClickAt(st.TextX()+1, ed.r.Y+st.ed.view.lineHeight*1.5)
	if got := st.CursorPos(); got.Line != 1 || got.Col != 0 {
		t.Fatalf("text click caret = %+v, want line 1 column 0", got)
	}

	st.GutterPadding = -1
	ct.tt.Frame()
	if st.TextX() != ed.gutterW {
		t.Fatalf("negative gutter padding: origin = %v, want the gutter's edge %v", st.TextX(), ed.gutterW)
	}

	st.GutterPadding = 0
	st.LineNumbers = LineNumbersOff
	st.NoFolding = true
	ct.tt.Frame()
	if ed.gutterW != 0 || st.TextX() != 8 {
		t.Fatalf("without a gutter, origin = %v and gutter = %v, want 8 and 0", st.TextX(), ed.gutterW)
	}
}

// A double click selects the word under it and a triple click its line,
// on a backend that does not count clicks.
func TestCodeEditorMultiClick(t *testing.T) {
	ct := newEditorTest(t, "", "|select customers from orders\nx")
	ed := &ct.st.ed
	x, y := ed.textX+ed.view.charWidth*10, float32(ed.rowTop(0))+ed.view.lineHeight/2
	ct.tt.ClickAt(x, y)
	ct.tt.ClickAt(x, y)
	ct.tt.Frame()
	ct.want("select [customers] from orders\nx")
	ct.tt.ClickAt(x, y)
	ct.tt.Frame()
	ct.want("[select customers from orders\n]x")
}

// Soft wraps of long lines are measured a few lines a frame, as the
// budget allows, rather than all at once, and every frame measures some.
func TestCodeEditorWrapLongLines(t *testing.T) {
	ct := newEditorTest(t, "", strings.Repeat(strings.Repeat("word ", 20_000)+"\n", 10))
	ct.st.SoftWrap = true
	ct.tt.Frame()
	v := &ct.st.ed.view
	// Measure again, as after a resize, with a budget spent from the start.
	v.setWrap(true, v.wrapWidth-10)
	if v.measureWraps(0, -1) {
		t.Fatal("measured all the long lines at once")
	}
	for calls := 2; !v.measureWraps(0, -1); calls++ {
		if calls > v.text.LineCount() {
			t.Fatalf("lines not all measured after %d calls", calls)
		}
	}
}

// contextSpaced shapes as Core Text does text in Chinese, the app's
// language, in ways a character shaped alone does not show: it leaves a
// quarter of an em between Han and Latin letters, given to the advance of
// the one before as penAdvances does, and CJK punctuation that ends a
// text takes half its width. on tells whether it does.
func contextSpaced(on func(*text.System) bool) func(*text.System, text.Params) *text.Layout {
	han := func(r rune) bool { return r >= 0x4e00 && r <= 0x9fff }
	latin := func(r rune) bool { return r < 0x80 && (unicode.IsLetter(r) || unicode.IsDigit(r)) }
	return func(sys *text.System, p text.Params) *text.Layout {
		l := sys.Shape(p)
		if !on(sys) {
			return l
		}
		out := *l
		out.Lines = slices.Clone(l.Lines)
		out.Width = 0
		room := p.Style.FontSize() / 4
		for li := range out.Lines {
			line := &out.Lines[li]
			gs := slices.Clone(line.Glyphs)
			shift := float32(0)
			for k := range gs {
				g := &gs[k]
				g.X += shift
				r := l.Runes[g.Cluster]
				if k+1 < len(gs) {
					if next := l.Runes[gs[k+1].Cluster]; han(r) && latin(next) || latin(r) && han(next) {
						g.Advance += room
						shift += room
					}
				} else if strings.ContainsRune("，。、；：！？", r) {
					g.Advance /= 2
					shift -= g.Advance
				}
			}
			line.Glyphs = gs
			line.Width += shift
			out.Width = max(out.Width, line.X+line.Width)
		}
		return &out
	}
}

// useShaper shapes the editors' text with shape until the test ends.
func useShaper(t *testing.T, shape func(*text.System, text.Params) *text.Layout) {
	old := shapeText
	shapeText = shape
	t.Cleanup(func() { shapeText = old })
}

// checkRowsFit fails when a row of a line of v, shaped as it is painted,
// is wider than the editor.
func checkRowsFit(t *testing.T, v *view) {
	t.Helper()
	for n := range v.text.LineCount() {
		l := v.line(n)
		for ri := range l.rows {
			r := &l.rows[ri]
			for pi := range r.pieces {
				p := &r.pieces[pi]
				if end := r.indent + p.x + v.piece(l, p).Width; end > v.wrapWidth+1e-3 {
					t.Errorf("at %v: row %d of line %d, %q, ends at %v", v.wrapWidth, ri, n, l.disp[r.from:r.to], end)
				}
			}
		}
	}
}

// chineseText is Chinese text of #1576: Han characters alone, prose with
// punctuation, Han and Latin letters mixed, and those indented.
const chineseText = "城城城城城城城城城城城城城城城城城城城城城城城城城城城城城城城城城城城城城城城城城城城城城城城城城城城城\n" +
	"这是一段用于测试软换行的中文文本，每一行都含有若干标点符号。逗号、顿号和句号在中文排版中占一个全角字宽；分号与冒号：同样如此。标点越多，行尾超出编辑器右边界的部分就越明显，最后几个字会被裁掉。\n" +
	"城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a\n" +
	"    城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a城a"

// The room the text engine leaves between characters in context, as Core
// Text does between Han and Latin letters and around CJK punctuation in
// Chinese text, which no character shaped alone has, keeps wrapped rows
// within the editor (#1576).
func TestCodeEditorWrapContextSpacing(t *testing.T) {
	useShaper(t, contextSpaced(func(*text.System) bool { return true }))
	ct := newEditorTest(t, "", chineseText)
	ct.st.SoftWrap = true
	v := &ct.st.ed.view
	for w := 300; w <= 600; w += 23 {
		ct.tt.SetSize(w, 400)
		ct.tt.Frame()
		if len(v.line(2).rows) < 2 {
			t.Fatalf("at %v: line 2 is not wrapped", v.wrapWidth)
		}
		checkRowsFit(t, v)
	}
}

// Closing punctuation does not start a row, nor opening punctuation end
// one: the row ends a character earlier (kinsoku).
func TestCodeEditorWrapKinsoku(t *testing.T) {
	ct := newEditorTest(t, "", strings.Repeat("城", 200))
	ct.st.SoftWrap = true
	ct.tt.Frame()
	v := &ct.st.ed.view
	l := v.line(0)
	if len(l.rows) < 2 {
		t.Fatal("not wrapped")
	}
	n := utf8.RuneCountInString(l.disp[:l.rows[0].to]) // Han characters a row holds
	// Punctuation is narrower than a Han character in some fonts (as
	// Windows' fallback for 「), so it is put a few places around the
	// first break: at one of them a row would otherwise end before the
	// closing punctuation, or after the opening one.
	for _, c := range []struct {
		punct string
		// moved tells that the break was moved for the punctuation, from
		// what the second row starts with.
		moved func(second string) bool
	}{
		{"，", func(s string) bool { return strings.HasPrefix(s, "城，") }},
		{"。」", func(s string) bool { return strings.HasPrefix(s, "城。」") }},
		{"「", func(s string) bool { return strings.HasPrefix(s, "「城") }},
		{",", func(s string) bool { return strings.HasPrefix(s, "城,") }},
	} {
		seen := false
		for k := n - 3; k <= n+1; k++ {
			src := strings.Repeat("城", k) + c.punct + "城城城"
			ct.st.Buffer = NewBuffer(src)
			ct.tt.Frame()
			l := v.line(0)
			if len(l.rows) < 2 {
				continue
			}
			for ri, r := range l.rows {
				row := l.disp[r.from:r.to]
				first, _ := utf8.DecodeRuneInString(row)
				last, _ := utf8.DecodeLastRuneInString(row)
				if ri > 0 && (closing(first) || first == ',') || ri < len(l.rows)-1 && opening(last) {
					t.Errorf("%q: row %d is %q", src, ri, row)
				}
			}
			if c.moved(l.disp[l.rows[1].from:]) {
				seen = true
			}
		}
		if !seen {
			t.Errorf("%q: no break was moved for it", c.punct)
		}
	}
	const prose = "这是一段用于测试软换行的中文文本，每一行都含有若干标点符号。逗号、顿号和句号在中文排版中占一个全角字宽；分号与冒号：同样如此。“引号”与（括号）、《书名号》和【方括号】也不例外！"
	ct.st.Buffer = NewBuffer(prose)
	for w := 200; w <= 600; w += 7 {
		ct.tt.SetSize(w, 400)
		ct.tt.Frame()
		l := v.line(0)
		for ri, r := range l.rows {
			row := l.disp[r.from:r.to]
			first, _ := utf8.DecodeRuneInString(row)
			last, _ := utf8.DecodeLastRuneInString(row)
			if ri > 0 && closing(first) || ri < len(l.rows)-1 && opening(last) {
				t.Errorf("at %v: row %d is %q", v.wrapWidth, ri, row)
			}
		}
	}
}

// Tokens whose style is bold or italic are shaped in those faces, and
// carets and hits find the same places across the runs of faces, on one
// row and on a line wrapped into rows measured before they are shaped.
func TestCodeEditorTokenFaces(t *testing.T) {
	const line = "plain **strong** and *emph* téxt"
	ct := newEditorTest(t, "markdown", line)
	v := &ct.st.ed.view
	l := v.line(0)
	if len(l.faces) == 0 {
		t.Fatalf("no faces for %q: %+v", line, l.toks)
	}
	lay := v.piece(l, &l.rows[0].pieces[0])
	spans := text.DecodeSpans(lay.Params.Spans)
	face := func(rune int) (weight int, italic bool) {
		for _, sp := range spans {
			if rune < sp.End {
				return sp.Weight, sp.Italic
			}
		}
		return 0, false
	}
	runeOf := func(sub string) int { return utf8.RuneCountInString(line[:strings.Index(line, sub)]) }
	for _, c := range []struct {
		sub    string
		weight int
		italic bool
	}{{"plain", 0, false}, {"strong", 700, false}, {"and", 0, false}, {"emph", 0, true}, {"téxt", 0, false}} {
		if w, it := face(runeOf(c.sub)); w != c.weight || it != c.italic {
			t.Errorf("%q: weight %d, italic %v; want %d, %v", c.sub, w, it, c.weight, c.italic)
		}
	}
	plain := newEditorTest(t, "", line)
	pv := &plain.st.ed.view
	pl := pv.line(0)
	if s := pv.piece(pl, &pl.rows[0].pieces[0]).Params.Spans; len(pl.faces) != 0 || s != "" {
		t.Errorf("plain text has faces %+v, spans %q", pl.faces, s)
	}

	check := func(v *view, l *lineLayout) {
		t.Helper()
		for ri := range l.rows {
			r := &l.rows[ri]
			prev := float32(-1)
			for d := r.from; d < r.to; d++ {
				if !utf8.RuneStart(l.disp[d]) {
					continue
				}
				x := v.xOf(l, r, d)
				if x <= prev {
					t.Fatalf("row %d: x of %d is %v, after %v", ri, d, x, prev)
				}
				prev = x
				if got := v.dispAt(l, r, x+0.5); got != d {
					t.Fatalf("row %d: hit at x %v of %d is %d", ri, x, d, got)
				}
			}
			if w := v.xOf(l, r, r.to) - r.indent; math.Abs(float64(w-r.width)) > 1 {
				t.Errorf("row %d: shaped %v wide, measured %v", ri, w, r.width)
			}
		}
	}
	check(v, l)

	ct.st.SoftWrap = true
	ct.tt.Frame()
	v.setWrap(true, v.runsWidth(line, nil, 0, len(line))/2)
	l = v.line(0)
	if len(l.rows) < 2 {
		t.Fatalf("%d rows, want the line wrapped", len(l.rows))
	}
	check(v, l)
}

// Finding a match left of the view shows the whole of it, not its end at
// the left edge: the caret alone, at a match's end, would hide the start.
func TestFindRevealsTheWholeMatchSideways(t *testing.T) {
	long := strings.Repeat("x", 300) + " closeDate " + strings.Repeat("y", 300)
	text := long + "\n" + "needle closeDate tail\n"
	for _, fit := range []bool{false, true} {
		st := &State{Buffer: NewBuffer(text), FitContent: fit}
		tt := newTester(func() {
			if fit {
				ui.ScrollView().Style(fillStyle).Children(func() { View(st).Style(style.NoShrink(true)) })
				return
			}
			View(st).Style(fillStyle)
		}, 600, 400)
		tt.Frame()
		ed := &st.ed
		// The user scrolled right, into the long first line.
		ed.scrollX = 4000
		tt.Frame()
		tt.Frame()
		st.Find("closeDate")
		tt.Frame()
		tt.Frame()
		i := strings.Index(text, "closeDate")
		r, ok := ed.caretRect(i)
		if !ok {
			t.Fatalf("FitContent %v: the match has no rectangle", fit)
		}
		if r.X < ed.scrollX {
			t.Fatalf("FitContent %v: the match starts at %v, left of the view from %v", fit, r.X, ed.scrollX)
		}
		end, ok := ed.caretRect(i + len("closeDate"))
		if !ok {
			t.Fatalf("FitContent %v: the match's end has no rectangle", fit)
		}
		if end.X > ed.scrollX+ed.r.W-ed.textX {
			t.Fatalf("FitContent %v: the match ends at %v, right of the view from %v wide", fit, end.X, ed.r.W)
		}
	}
}

// TestCodeEditorNoScrollbarsCancelsDrag checks that hiding the bars while
// a thumb is dragged lets the drag go: the pointer's moves scroll no
// more.
func TestCodeEditorNoScrollbarsCancelsDrag(t *testing.T) {
	ct := newEditorTest(t, "", "|"+strings.Repeat("line\n", 200))
	x := float32(600 - scrollbarWidth/2)
	ct.tt.Move(x, 5)
	ct.tt.Press(x, 5)
	ct.tt.Move(x, 50)
	if ct.st.ScrollY() <= 0 {
		t.Fatal("dragging the thumb did not scroll")
	}
	ct.st.NoScrollbars = true
	ct.tt.Frame()
	before := ct.st.ScrollY()
	ct.tt.Move(x, 300)
	if ct.st.ed.scrollbar.active || ct.st.ScrollY() != before {
		t.Fatalf("hidden bars kept the drag: active %v, scrolled from %v to %v", ct.st.ed.scrollbar.active, before, ct.st.ScrollY())
	}
	ct.tt.Release(x, 300)
}

// The zero heights measures as empty before anything marks it changed.
func TestHeightsZeroValue(t *testing.T) {
	var h heights
	if got := h.total(); got != 0 {
		t.Fatalf("total of the zero heights = %v, want 0", got)
	}
	if got := h.lineAt(10); got != 0 {
		t.Fatalf("lineAt of the zero heights = %d, want 0", got)
	}
}

// A caret alone cuts its line even when it is the last, which has no newline
// of its own: the line goes, and the caret lands at the end of the one above.
func TestCodeEditorCutLastLine(t *testing.T) {
	ct := newEditorTest(t, "", "one\ntw|o")
	ct.key(ui.Cmd, ui.KeyX)
	ct.want("one|")
	if got := ct.tt.Clipboard(); got != "two\n" {
		t.Errorf("cut %q", got)
	}
	// An empty last line goes too, rather than cutting nothing.
	ct = newEditorTest(t, "", "one\n|")
	ct.key(ui.Cmd, ui.KeyX)
	ct.want("one|")
	// The only line is emptied, with nothing above to take.
	ct = newEditorTest(t, "", "o|ne")
	ct.key(ui.Cmd, ui.KeyX)
	ct.want("|")
	// A line in the middle still takes its own newline.
	ct = newEditorTest(t, "", "one\nt|wo\nthree")
	ct.key(ui.Cmd, ui.KeyX)
	ct.want("one\n|three")
}

// Comment toggling on blank lines has nothing to uncomment, so it comments.
func TestCodeEditorToggleCommentBlankLine(t *testing.T) {
	ct := newEditorTest(t, "sql", "select 1;\n|")
	ct.key(ui.Cmd, ui.KeySlash)
	if got := ct.st.Buffer.String(); got != "select 1;\n-- " {
		t.Fatalf("a blank line gave %q", got)
	}
	ct.key(ui.Cmd, ui.KeySlash)
	if got := ct.st.Buffer.String(); got != "select 1;\n" {
		t.Errorf("toggled back to %q", got)
	}
}

// Text without a language of its own, as the editor's, is shaped in the
// app's language: when it changes, the rows are measured and shaped
// again, in the spacing of the new one.
func TestCodeEditorWrapLanguageChange(t *testing.T) {
	useShaper(t, contextSpaced(func(sys *text.System) bool { return sys.Language() == "zh-Hans" }))
	ct := newEditorTest(t, "", strings.Repeat("城a", 80))
	t.Cleanup(func() { ct.tt.SetLocale("") })
	ct.st.SoftWrap = true
	ct.tt.Frame()
	v := &ct.st.ed.view
	before := len(v.line(0).rows)
	ct.tt.SetLocale("zh-Hans")
	ct.tt.Frame()
	if after := len(v.line(0).rows); after <= before {
		t.Errorf("in Chinese, the line takes %d rows, as many as before (%d)", after, before)
	}
	checkRowsFit(t, v)
}

// An editor as high as its lines, in a scroll view, shows its caret as it
// takes the focus, not its first line.
func TestFitContentFocusRevealsCaret(t *testing.T) {
	st := &State{Buffer: NewBuffer(strings.Repeat("line\n", 300)), FitContent: true}
	tt := newTester(func() {
		ui.ScrollView().Style(fillStyle).Children(func() {
			ui.Box().Style(style.Height(400), style.NoShrink(true))
			View(st).Style(style.NoShrink(true))
		})
	}, 600, 400)
	tt.Frame()
	st.Select(200*5, 200*5)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if !st.Focused() {
		t.Fatal("Tab didn't focus the editor")
	}
	lh := st.ed.view.lineHeight
	// Where the caret's line shows in the window.
	top := st.ed.root.Bounds().Y + float32(st.LineTop(200))
	if top < 0 || top+lh > 400 {
		t.Fatalf("focused, the caret's line shows at %v, out of the window", top)
	}
}

// The window theme's ScrollbarStyle sets the width of the editor's bar
// where its own Scrollbar does not.
func TestCodeEditorScrollbarThemeWidth(t *testing.T) {
	st := &State{Buffer: NewBuffer(strings.Repeat("line\n", 200))}
	ui.NewTester(func() {
		th := *ui.LightTheme()
		th.ScrollbarStyle.TrackWidth = 16
		ui.Current().SetTheme(&th)
		View(st).Style(style.Grow(1))
	}, 600, 400)
	if got := st.ed.barWidth(); got != 16 {
		t.Fatalf("the bar is %v DIPs wide, want the theme's 16", got)
	}
}
