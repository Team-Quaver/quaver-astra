package markdown

import (
	"reflect"
	"strings"
	"testing"
)

func TestHTML(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"", ""},
		{"Hello\nworld", "<p>Hello world</p>"},
		{"One\n\nTwo", "<p>One</p><p>Two</p>"},
		{"### Added\n\n- One\n- Two", "<h3>Added</h3><ul><li>One</li><li>Two</li></ul>"},
		{"## 1.2.0 ##", "<h2>1.2.0</h2>"},
		{"#hashtag", "<p>#hashtag</p>"},
		{"Fixes:\n- one\n- two", "<p>Fixes:</p><ul><li>one</li><li>two</li></ul>"},
		{"1. one\n2. two", "<ol><li>one</li><li>two</li></ol>"},
		{"We shipped\n2. things", "<p>We shipped 2. things</p>"},
		{"We shipped\n10. things", "<p>We shipped 10. things</p>"},
		{"Released in\n1999. That was great.", "<p>Released in 1999. That was great.</p>"},
		{"Steps:\n1. first\n2. second", "<p>Steps:</p><ol><li>first</li><li>second</li></ol>"},
		{"Steps:\n1) first\n2) second", "<p>Steps:</p><ol><li>first</li><li>second</li></ol>"},
		{"- a\n  - b\n  - c\n- d", "<ul><li>a<ul><li>b</li><li>c</li></ul></li><li>d</li></ul>"},
		{"1. a\n  - b", "<ol><li>a<ul><li>b</li></ul></li></ol>"},
		{"- a long\nitem\n- b", "<ul><li>a long item</li><li>b</li></ul>"},
		{"- a\n\n  more\n- b", "<ul><li>a<br>more</li><li>b</li></ul>"},
		{"- a\n\nAfter", "<ul><li>a</li></ul><p>After</p>"},
		{"- a\n* b", "<ul><li>a</li><li>b</li></ul>"},
		{"- a\n1. b", "<ul><li>a</li></ul><ol><li>b</li></ol>"},
		{"> quoted\n> text", "<blockquote><p>quoted text</p></blockquote>"},
		{"---", "<hr>"},
		{"- - -", "<hr>"},
		{"```\n<b>code</b>\n\n  x\n```\nafter", "<pre><code>&lt;b&gt;code&lt;/b&gt;\n\n  x</code></pre><p>after</p>"},
		{"**bold** and *em* and _em_ and __bold__", "<p><strong>bold</strong> and <em>em</em> and <em>em</em> and <strong>bold</strong></p>"},
		{"snake_case_name and 2 * 3 * 4", "<p>snake_case_name and 2 * 3 * 4</p>"},
		{"**bold *em* bold**", "<p><strong>bold <em>em</em> bold</strong></p>"},
		{"`a *b* <c>` and ``x ` y``", "<p><code>a *b* &lt;c&gt;</code> and <code>x ` y</code></p>"},
		{`\*not em\*`, "<p>*not em*</p>"},
		{"[docs](https://example.com/a?b=1&c=2 \"Title\")", `<p><a href="https://example.com/a?b=1&amp;c=2">docs</a></p>`},
		{"[**bold** link](https://example.com)", `<p><a href="https://example.com"><strong>bold</strong> link</a></p>`},
		{"[bad](javascript:alert(1))", "<p>bad)</p>"},
		{"[rel](/path)", "<p>rel</p>"},
		{"![logo](https://example.com/logo.png)", `<p><img src="https://example.com/logo.png" alt="logo"></p>`},
		{"<https://example.com> <b>hi</b>", `<p><a href="https://example.com">https://example.com</a> &lt;b&gt;hi&lt;/b&gt;</p>`},
		{"See https://example.com/x_(y). Or (https://example.com).", `<p>See <a href="https://example.com/x_(y)">https://example.com/x_(y)</a>. Or (<a href="https://example.com">https://example.com</a>).</p>`},
		{"<script>alert(1)</script>", "<p>&lt;script&gt;alert(1)&lt;/script&gt;</p>"},
		{`<img src=x onerror="alert(1)">`, "<p>&lt;img src=x onerror=&#34;alert(1)&#34;&gt;</p>"},
		{"[x](https://a\"onmouseover=\"alert(1))", `<p><a href="https://a&#34;onmouseover=&#34;alert(1">x</a>)</p>`},
		{"Café — ünïcode", "<p>Café — ünïcode</p>"},
		{"a\r\nb", "<p>a b</p>"},
		{"**unclosed", "<p>**unclosed</p>"},
		{"[unclosed](https://x", "<p>[unclosed](<a href=\"https://x\">https://x</a></p>"},
	} {
		if got := HTML(Parse(tc.in)); got != tc.want {
			t.Errorf("HTML(Parse(%q))\n got %s\nwant %s", tc.in, got, tc.want)
		}
	}
}

// GitHub's release editor saves uploaded images as raw HTML <img> tags
// rather than Markdown. The parser used to escape the whole tag, so the
// update window showed markup where the screenshot should be. Only src
// and alt are read; other attributes are dropped and unsafe tags stay
// literal text.
func TestHTMLImage(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{
			"github upload",
			`<img width="1234" height="567" alt="screenshot" src="https://github.com/user-attachments/assets/abc" />`,
			`<p><img src="https://github.com/user-attachments/assets/abc" alt="screenshot"></p>`,
		},
		{
			"attributes across lines and entities",
			"<img\n width=\"100\"\n alt=\"a &amp; b\"\n src=\"https://example.com/a.png?x=1&amp;y=2\">",
			`<p><img src="https://example.com/a.png?x=1&amp;y=2" alt="a &amp; b"></p>`,
		},
		{
			"uppercase and single quotes",
			"<IMG SRC='https://example.com/a.png' ALT='logo'>",
			`<p><img src="https://example.com/a.png" alt="logo"></p>`,
		},
		{
			"alt with a closing bracket",
			`<img alt="a > b" src="https://example.com/a.png">`,
			`<p><img src="https://example.com/a.png" alt="a &gt; b"></p>`,
		},
		{
			"unknown attributes are dropped",
			`<img src="https://example.com/a.png" onerror="alert(1)">`,
			`<p><img src="https://example.com/a.png" alt=""></p>`,
		},
		{
			"two images",
			"<img src=\"https://example.com/a.png\">\n<img src=\"https://example.com/b.png\">",
			`<p><img src="https://example.com/a.png" alt=""> <img src="https://example.com/b.png" alt=""></p>`,
		},
		{
			"unsafe src stays text",
			`<img src="javascript:alert(1)" alt="x">`,
			"<p>&lt;img src=&#34;javascript:alert(1)&#34; alt=&#34;x&#34;&gt;</p>",
		},
		{
			"missing src stays text",
			`<img alt="x">`,
			"<p>&lt;img alt=&#34;x&#34;&gt;</p>",
		},
		{
			"unterminated stays text",
			`<img src="https://example.com/a.png`,
			"<p>&lt;img src=&#34;https://example.com/a.png</p>",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := HTML(Parse(tc.in)); got != tc.want {
				t.Errorf("HTML(Parse(%q))\n got %s\nwant %s", tc.in, got, tc.want)
			}
		})
	}
}

// Links nest the same way quotes do, and nested brackets rescan:
// 5000-deep link nesting and bracket floods flatten and bail
// instead of recursing and rescanning per level.
func TestDeepInlineNesting(t *testing.T) {
	nested := strings.Repeat("[", 5000) + "x" + strings.Repeat("](mailto:a)", 5000)
	if n := strings.Count(HTML(Parse(nested)), "<a "); n > 32 {
		t.Errorf("%d nested links kept, want at most 32", n)
	}
	if got := HTML(Parse(strings.Repeat("[", 5000) + "x")); !strings.Contains(got, strings.Repeat("[", 100)) {
		t.Errorf("bracket flood lost its text: %.40q", got)
	}
}

// Release notes come from the update feed, capped at 1 MiB: nesting
// deeper than a changelog ever goes must flatten, not recurse until
// the stack overflows (fatal, on the automatic check, every launch).
func TestDeepNesting(t *testing.T) {
	quote := HTML(Parse(strings.Repeat(">", 5000) + " x"))
	if n := strings.Count(quote, "<blockquote>"); n > 32 {
		t.Errorf("%d nested quotes kept, want at most 32", n)
	}
	var list strings.Builder
	for i := range 200 {
		list.WriteString(strings.Repeat("  ", i) + "- x\n")
	}
	if n := strings.Count(HTML(Parse(list.String())), "<ul>"); n > 32 {
		t.Errorf("%d nested lists kept, want at most 32", n)
	}
}

// A long paragraph collects its text in one builder, not a string grown
// per character: that was quadratic, and a 1 MiB paragraph in the feed
// froze the app for most of a minute.
func TestLongParagraph(t *testing.T) {
	src := strings.Repeat("a", 1<<16)
	var got []Block
	allocs := testing.AllocsPerRun(1, func() { got = Parse(src) })
	if allocs > 100 {
		t.Errorf("%v allocations for a paragraph of %d bytes, want at most 100", allocs, len(src))
	}
	if len(got) != 1 || len(got[0].Inlines) != 1 || got[0].Inlines[0].Text != src {
		t.Errorf("Parse of a long paragraph changed its text")
	}
}

func TestParse(t *testing.T) {
	got := Parse("## Fixed\n\n- A **bold [link](https://example.com)** fix\n  1. nested\n\n> `code`")
	want := []Block{
		{Kind: Heading, Level: 2, Inlines: []Inline{{Kind: Text, Text: "Fixed"}}},
		{Kind: List, Items: [][]Block{{
			{Kind: Paragraph, Inlines: []Inline{
				{Kind: Text, Text: "A "},
				{Kind: Strong, Children: []Inline{
					{Kind: Text, Text: "bold "},
					{Kind: Link, URL: "https://example.com", Children: []Inline{{Kind: Text, Text: "link"}}},
				}},
				{Kind: Text, Text: " fix"},
			}},
			{Kind: List, Ordered: true, Items: [][]Block{{{Kind: Paragraph, Inlines: []Inline{{Kind: Text, Text: "nested"}}}}}},
		}}},
		{Kind: Quote, Blocks: []Block{{Kind: Paragraph, Inlines: []Inline{{Kind: CodeSpan, Text: "code"}}}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Parse\n got %+v\nwant %+v", got, want)
	}
	if blocks := Parse(" \n\n"); len(blocks) != 0 {
		t.Errorf("Parse of blank notes = %+v, want none", blocks)
	}
}
