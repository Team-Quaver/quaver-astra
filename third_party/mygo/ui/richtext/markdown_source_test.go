package richtext

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestMarkdownGivesSourceBack reads Markdown the editor would show as it
// is and writes it back: what was written comes back as written, a code
// fence's info string, inline HTML and lines in a paragraph included,
// with no backslash Markdown doesn't need (#3097).
func TestMarkdownGivesSourceBack(t *testing.T) {
	for _, src := range []string{
		// The issue's: a chat composer's prompt of paths and identifiers.
		"**bold** `a*b*c` *x* [link](https://example.com) a_b_c\n@src/main.go",
		"2*3 = 6, foo_bar_baz, <div>, 1. not a list?",
		"fix src/app_test.go TODO*",
		"- a\n- b\n\n```go\nfunc main() {}\n```",
		// Code fences: the info string whole, tildes when it has a
		// backtick, blocks of other languages apart.
		"```go title=main.go\npackage main\n```",
		"~~~py `x`\nprint()\n~~~",
		"```go\na\n```\n\n```py\nb\n```",
		// A fence longer than any backtick (or tilde) run inside.
		"````\na```b\n````",
		"`````\na````b\n`````",
		"~~~go`x\na~~b\n~~~",
		"- item\n\n  ```sh\n  ls\n  ```",
		// Lines in a paragraph, an item, a quotation.
		"one\ntwo\nthree",
		"- item one\n  continued\n- two",
		"1. first\n   more",
		"> quoted\n> more",
		"**bold\nacross** lines",
		"a\n\\- not an item\n\\# nor a heading",
		// Inline HTML the editor doesn't show is text, kept as written.
		"press <kbd>Ctrl</kbd> and <!-- a comment --> <span class=\"x\">this</span>",
		"a <u>b</u> c",
		// URLs, and what needs no escape.
		"see https://example.com/a_b, www.example.org and me@example.com",
		"C:\\Users\\me and a\\b",
		"a [b] c (d) ~ e & f # g",
		"#tag +1 -2 =3",
	} {
		if got := ParseMarkdown(src).Markdown(); got != src {
			t.Errorf("%q\nwritten %q", src, got)
		}
	}
}

// TestMarkdownStillEscapes writes text that would read as Markdown, so
// that it reads back as the same text.
func TestMarkdownStillEscapes(t *testing.T) {
	for _, s := range []string{
		"*not italic*", "_nor this_", "**nor bold**", "~~nor struck~~", "`not code`",
		"[not](a link)", "<u>not underlined</u>", "<br>", "<em>",
		"&amp; stays", "a\\*b", "trailing\\", "- not an item", "1. not a list", "# not a heading",
		"> not a quotation", "---", "```", "[ ] not a task", "a  \u2028b",
	} {
		for _, st := range []ParagraphStyle{{}, {List: Bullets}, {Quote: true}, {Heading: 2}} {
			want := TextOf(Paragraph{Style: st, Runs: []Run{{Text: s}}})
			md := want.Markdown()
			if got := ParseMarkdown(md); dump(got) != dump(want) {
				t.Errorf("%q in %+v written %q reads\n%s", s, st, md, dump(got))
			}
		}
	}
}

// TestMarkdownLineBreaks reads a soft line break as a line separator in
// a paragraph, which Markdown writes as a new line where it reads back
// so, and keeps as the character where it wouldn't.
func TestMarkdownLineBreaks(t *testing.T) {
	p := func(st ParagraphStyle, s string) Paragraph { return Paragraph{Style: st, Runs: []Run{{Text: s}}} }
	for _, c := range []struct {
		src  string
		want Text
	}{
		{"a\nb", TextOf(p(ParagraphStyle{}, "a\u2028b"))},
		// A heading's line breaks are spaces, as it shows on one line.
		{"a\nb\n===", TextOf(p(ParagraphStyle{Heading: 1}, "a b"))},
		// <br> and the end of its line break once.
		{"a<br>\nb", TextOf(p(ParagraphStyle{}, "a"), p(ParagraphStyle{}, "b"))},
		{"a<BR/>\nb", TextOf(p(ParagraphStyle{}, "a"), p(ParagraphStyle{}, "b"))},
		{"a <x\ny> b", TextOf(p(ParagraphStyle{}, "a <x\u2028y> b"))},
	} {
		if got := ParseMarkdown(c.src); dump(got) != dump(c.want) {
			t.Errorf("%q reads\n%s want\n%s", c.src, dump(got), dump(c.want))
		}
	}
	for _, want := range []Text{
		TextOf(p(ParagraphStyle{}, "a\u2028")),
		TextOf(p(ParagraphStyle{}, "\u2028a")),
		TextOf(p(ParagraphStyle{}, "a\u2028\u2028b")),
		TextOf(p(ParagraphStyle{}, "a \u2028 b")),
		TextOf(p(ParagraphStyle{}, "a\u2028    b")),
		TextOf(p(ParagraphStyle{}, "a\u2028b"), p(ParagraphStyle{Heading: 1}, "c\u2028d")),
		TextOf(Paragraph{Runs: []Run{{Text: "a\u2028b", Attributes: Attributes{Code: true}}, {Text: "\u2028c"}}}),
	} {
		md := want.Markdown()
		if got := ParseMarkdown(md); dump(got) != dump(want) {
			t.Errorf("%q reads\n%s want\n%s", md, dump(got), dump(want))
		}
	}
}

// TestLineSeparatorBreaksLine shows a paragraph's line separator as a line
// break in the editor.
func TestLineSeparatorBreaksLine(t *testing.T) {
	doc := NewDocument(ParseMarkdown("one\ntwo"))
	_, ed := chunkTester(t, doc, false)
	if lines := linesOf((*ed).view(0, (*ed).width).t); len(lines) != 2 {
		t.Errorf("lines %v, want 2", lines)
	}
}

// TestCodeInfo keeps a block of code's info string through HTML, JSON,
// the editor's ``` shortcut, and away when the paragraph is no code.
func TestCodeInfo(t *testing.T) {
	code := ParseMarkdown("```go\nx := 1\n```")
	html := code.HTML()
	if !strings.Contains(html, `<pre><code class="language-go">x := 1</code></pre>`) {
		t.Errorf("HTML %s", html)
	}
	if got := ParseHTML(html); dump(got) != dump(code) {
		t.Errorf("HTML reads\n%s want\n%s", dump(got), dump(code))
	}
	if st := ParseHTML(`<pre class="lang-rust">fn</pre>`).ParagraphStyleAt(0); st.CodeInfo != "rust" {
		t.Errorf("lang- class reads %+v", st)
	}
	data, err := code.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var back Text
	if err := back.UnmarshalJSON(data); err != nil || dump(back) != dump(code) {
		t.Errorf("JSON %s reads\n%s", data, dump(back))
	}
	if st := code.FormatParagraphs(0, 0, func(s *ParagraphStyle) { s.CodeBlock = false }).ParagraphStyleAt(0); st.CodeInfo != "" {
		t.Errorf("no longer code, the paragraph keeps %q", st.CodeInfo)
	}

	doc := NewDocument(Text{})
	tt, _ := richTester(t, doc)
	tt.Type("```go")
	tt.Key(0, ui.KeyEnter)
	tt.Type("x")
	tt.Key(0, ui.KeyEnter)
	tt.Type("y")
	if got, want := doc.Text().Markdown(), "```go\nx\ny\n```"; got != want {
		t.Errorf("typed %q, want %q", got, want)
	}
}
