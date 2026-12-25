package richtext

import (
	"strings"
	"testing"
)

// TestHTMLKeepsSpaces checks that the spaces HTML leaves out, at the ends of
// a line and after another one, are written as no-break ones, across runs
// too, and that a paste keeps them.
func TestHTMLKeepsSpaces(t *testing.T) {
	bold := Attributes{Weight: 700}
	sep := string(LineSeparator)
	for _, c := range []struct {
		name string
		p    Paragraph
		want string
	}{
		{"one between words", Paragraph{Runs: []Run{{Text: "a b "}, {Text: "c", Attributes: bold}}}, "<p>a b <b>c</b></p>"},
		{"indent", Paragraph{Runs: []Run{{Text: "  a"}}}, "<p>\u00a0 a</p>"},
		{"double", Paragraph{Runs: []Run{{Text: "a  b"}}}, "<p>a\u00a0 b</p>"},
		{"across runs", Paragraph{Runs: []Run{{Text: "a "}, {Text: " b", Attributes: bold}}}, "<p>a\u00a0<b> b</b></p>"},
		{"around a line break", Paragraph{Runs: []Run{{Text: "a" + sep + "  b"}}}, "<p>a<br>\u00a0 b</p>"},
		{"task", Paragraph{Style: ParagraphStyle{List: Tasks}, Runs: []Run{{Text: " a"}}}, "<ul><li><input type=\"checkbox\" disabled> \u00a0a</li></ul>"},
		{"code block", Paragraph{Style: ParagraphStyle{CodeBlock: true}, Runs: []Run{{Text: "  a  b"}}}, "<pre><code>  a  b</code></pre>"},
	} {
		in := TextOf(c.p)
		if got := strings.TrimPrefix(in.HTML(), `<meta charset="utf-8">`); got != c.want {
			t.Errorf("%s: HTML %q, want %q", c.name, got, c.want)
		}
		if got := ParseHTML(in.HTML()); dump(got) != dump(in) {
			t.Errorf("%s: reads back\n%s want\n%s", c.name, dump(got), dump(in))
		}
	}
	// What is copied ends with its space, for the text it is pasted before.
	if got := TextOf(Paragraph{Runs: []Run{{Text: "a "}}}).HTML(); !strings.HasSuffix(got, "<p>a\u00a0</p>") {
		t.Errorf("a trailing space is written as %q", got)
	}
	// Bytes that are no text stay where they are.
	if got := TextOf(Paragraph{Runs: []Run{{Text: "\xff  a"}}}).HTML(); !strings.HasSuffix(got, "<p>\xff\u00a0 a</p>") {
		t.Errorf("after an invalid byte, spaces are written as %q", got)
	}
}

// TestParseHTMLBlankParagraphs checks that a no-break space alone, as Word
// writes an empty paragraph or cell, reads as nothing.
func TestParseHTMLBlankParagraphs(t *testing.T) {
	for _, src := range []string{
		"<p>a</p><p>&nbsp;</p><p>b</p>",
		"<p>a</p><p><b>&nbsp;</b><i>&nbsp;</i></p><p>b</p>",
		"<p>a</p><table><tr><td>&nbsp;</td><td>&nbsp;</td></tr></table><p>b</p>",
	} {
		if got := ParseHTML(src).String(); got != "a\n\nb" {
			t.Errorf("%s reads %q", src, got)
		}
	}
}
