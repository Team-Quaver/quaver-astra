package richtext

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// sample is a text of every kind of paragraph and run.
func sample() Text {
	bold := Attributes{Weight: 700}
	return TextOf(
		Paragraph{Style: ParagraphStyle{Heading: 1}, Runs: []Run{{Text: "Trip"}}},
		Paragraph{Runs: []Run{{Text: "Land at "}, {Text: "10:40", Attributes: bold}, {Text: " near the "},
			{Text: "castle", Attributes: Attributes{Link: "https://x.org/a"}}, {Text: ", "}, {Text: "slowly", Attributes: Attributes{Italic: true}}, {Text: "."}}},
		Paragraph{Style: ParagraphStyle{List: Tasks, Checked: true}, Runs: []Run{{Text: "Passport"}}},
		Paragraph{Style: ParagraphStyle{List: Tasks}, Runs: []Run{{Text: "Adapter"}}},
		Paragraph{Style: ParagraphStyle{List: Numbers}, Runs: []Run{{Text: "One"}}},
		Paragraph{Style: ParagraphStyle{List: Numbers, Indent: 1}, Runs: []Run{{Text: "Inner"}}},
		Paragraph{Style: ParagraphStyle{List: Numbers}, Runs: []Run{{Text: "Two"}}},
		Paragraph{Style: ParagraphStyle{Quote: true}, Runs: []Run{{Text: "A quote"}}},
		Paragraph{Style: ParagraphStyle{CodeBlock: true}, Runs: []Run{{Text: "a := 1"}}},
		Paragraph{Style: ParagraphStyle{CodeBlock: true}, Runs: []Run{{Text: "b := 2"}}},
		Paragraph{Style: ParagraphStyle{Align: AlignCenter}, Runs: []Run{{Text: "mid", Attributes: Attributes{Underline: true, Strikethrough: true}}, {Text: " and "}, {Text: "x()", Attributes: Attributes{Code: true}}}},
	)
}

func TestMarkdown(t *testing.T) {
	want := strings.Join([]string{
		"# Trip",
		"",
		"Land at **10:40** near the [castle](https://x.org/a), *slowly*.",
		"",
		"- [x] Passport",
		"- [ ] Adapter",
		"1. One",
		"    1. Inner",
		"2. Two",
		"",
		"> A quote",
		"",
		"```",
		"a := 1",
		"b := 2",
		"```",
		"",
		"~~<u>mid</u>~~ and `x()`",
	}, "\n")
	if got := sample().Markdown(); got != want {
		t.Fatalf("Markdown:\n%s\nwant:\n%s", got, want)
	}
	// What Markdown would read as a block is escaped in a body paragraph.
	if got := NewText("# not a heading").Markdown(); got != `\# not a heading` {
		t.Fatalf("%q", got)
	}
}

func TestHTMLRoundTrip(t *testing.T) {
	in := sample()
	html := in.HTML()
	out := ParseHTML(html)
	if out.String() != in.String() {
		t.Fatalf("text %q, want %q\nHTML %s", out.String(), in.String(), html)
	}
	if got, want := runsOf(out), runsOf(in); got != want {
		t.Fatalf("runs %q, want %q", got, want)
	}
	for start, p := range in.Paragraphs() {
		if got := out.ParagraphStyleAt(start); got != p.Style {
			t.Fatalf("paragraph at %d: %+v, want %+v", start, got, p.Style)
		}
	}
}

func TestParseForeignHTML(t *testing.T) {
	// As Google Docs copies: a bold wrapper made normal, spans styled.
	gdocs := `<meta charset="utf-8"><b style="font-weight:normal;" id="docs-internal-guid-1"><p dir="ltr"><span style="font-size:11pt;font-family:Arial;font-weight:700;">Bold</span><span style="font-size:11pt;"> and </span><span style="font-style:italic;">italic</span></p><ul><li><p><span>item</span></p></li></ul></b>`
	got := ParseHTML(gdocs)
	if s := got.String(); s != "Bold and italic\nitem" {
		t.Fatalf("text %q", s)
	}
	if r := runsOf(got.Slice(0, 15)); r != "*Bold*| and |_italic_" {
		t.Fatalf("runs %q", r)
	}
	if got.ParagraphStyleAt(17).List != Bullets {
		t.Fatalf("not a list: %+v", got.ParagraphStyleAt(17))
	}
	// Whitespace collapses; scripts and styles are left out.
	got = ParseHTML("<style>p{}</style><p>  a \n  b  </p><script>x()</script><p>c<br>d</p>")
	if s := got.String(); s != "a b\nc"+string(LineSeparator)+"d" {
		t.Fatalf("text %q", s)
	}
	if s := got.PlainText(); s != "a b\nc\nd" {
		t.Fatalf("plain text %q", s)
	}
}

func TestCopyPaste(t *testing.T) {
	doc := NewDocument(sample())
	tt, _ := richTester(t, doc)
	doc.SetSelection(5, 18) // "Land at 10:40"
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyC)
	d := tt.ClipboardData()
	for _, f := range []transfer.Format{Format, transfer.HTML, transfer.Text} {
		if _, err := d.Read(f); err != nil {
			t.Fatalf("no %s copied", f)
		}
	}
	if text, _ := d.Read(transfer.Text); string(text) != "Land at 10:40" {
		t.Fatalf("plain text %q", text)
	}
	doc.SetSelection(0, 0)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyV)
	if got := doc.Text().Slice(0, 13); runsOf(got) != "Land at |*10:40*" {
		t.Fatalf("pasted %q", runsOf(got))
	}
	// One step of undo takes the paste back.
	tt.Key(ui.Cmd, ui.KeyZ)
	if !doc.Text().Equal(sample()) {
		t.Fatalf("undo made %q", doc.Text().String())
	}
	// HTML from another app pastes its formats; Paste and Match Style
	// pastes its text in the typing attributes.
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.HTML, []byte("<b>hi</b>")), transfer.Bytes(transfer.Text, []byte("hi")))))
	doc.SetSelection(0, 0)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyV)
	if got := runsOf(doc.Text().Slice(0, 2)); got != "*hi*" {
		t.Fatalf("pasted HTML %q", got)
	}
	tt.Key(ui.Cmd|ui.Shift|ui.Alt, ui.KeyV)
	if got := runsOf(doc.Text().Slice(0, 4)); got != "*hihi*" {
		t.Fatalf("pasted matching the style %q", got)
	}
}

func TestJSON(t *testing.T) {
	in := sample()
	b, err := in.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var out Text
	if err := out.UnmarshalJSON(b); err != nil {
		t.Fatal(err)
	}
	if !out.Equal(in) {
		t.Fatalf("%q, want %q", runsOf(out), runsOf(in))
	}
}

func TestParseRTF(t *testing.T) {
	// As TextEdit copies: a font table, bold, italic, a link, a list.
	rtf := `{\rtf1\ansi\ansicpg1252\cocoartf2822
{\fonttbl\f0\fswiss\fcharset0 Helvetica;}
{\colortbl;\red255\green255\blue255;}
\pard\tx560\pardirnatural\partightenfactor0
\f0\fs24 \cf0 Plain \b bold\b0  and \i italic\i0 , caf\'e9 \u8364 ? {\field{\*\fldinst{HYPERLINK "https://go.dev"}}{\fldrslt site}} end.\
\pard\qc centered\
\pard\tx220\li720\fi-720\pardirnatural\partightenfactor0
\ls1\ilvl0{\listtext	\uc0舦 	}one\
{\listtext	\uc0舦 	}two\
}`
	got := ParseRTF([]byte(rtf))
	if s := got.String(); s != "Plain bold and italic, café € site end.\ncentered\none\ntwo" {
		t.Fatalf("text %q", s)
	}
	first, _ := got.ParagraphRange(0)
	if r := runsOf(got.Slice(first, 39)); r != "Plain |*bold*| and |_italic_|, café € |[site]| end." {
		t.Fatalf("runs %q", r)
	}
	if st := got.ParagraphStyleAt(45); st.Align != AlignCenter {
		t.Fatalf("centered: %+v", st)
	}
	if st := got.ParagraphStyleAt(got.Len()); st.List != Bullets {
		t.Fatalf("list: %+v", st)
	}
}

// TestRTFListTable checks that the list tables TextEdit writes before the
// text make no paragraph an item: only the paragraphs that say \\ls are.
func TestRTFListTable(t *testing.T) {
	rtf := `{\rtf1\ansi\ansicpg1252\cocoartf2908
{\fonttbl\f0\froman\fcharset0 Times-Roman;}
{\*\listtable{\list\listtemplateid1\listhybrid{\listlevel\levelnfc23\levelnfcn23\leveljc0\leveljcn0\levelfollow0\levelstartat0\levelspace360\levelindent0{\*\levelmarker \{disc\}}{\leveltext\leveltemplateid1\'01\uc0\u8226 ;}{\levelnumbers;}\fi-360\li720\lin720 }{\listname ;}\listid1}}
{\*\listoverridetable{\listoverride\listid1\listoverridecount0\ls1}}
\pard\pardeftab720\sa240\partightenfactor0
\f0\fs24 \cf0 Title\
\pard\tx220\tx720\pardeftab720\li720\fi-720\partightenfactor0
\ls1\ilvl0\cf0 {\listtext	\uc0\u8226 	}item\
}`
	var got []string
	for _, p := range ParseRTF([]byte(rtf)).Paragraphs() {
		got = append(got, fmt.Sprintf("%d:%s", p.Style.List, plainOf(p)))
	}
	if want := "0:Title|1:item"; strings.Join(got, "|") != want {
		t.Errorf("got %q, want %q", strings.Join(got, "|"), want)
	}
}

// TestMarkdownEscapes checks that what Markdown would read as more than
// text stays text: block starts in items and headings, a heading's
// closing #s, indentation, entities, images and backticks in code.
func TestMarkdownEscapes(t *testing.T) {
	para := func(st ParagraphStyle, runs ...Run) Paragraph { return Paragraph{Style: st, Runs: runs} }
	for _, c := range []struct {
		text Text
		want string
	}{
		{TextOf(para(ParagraphStyle{List: Bullets}, Run{Text: "# not a heading"})), `- \# not a heading`},
		{TextOf(para(ParagraphStyle{List: Numbers}, Run{Text: "> x"})), `1. \> x`},
		{TextOf(para(ParagraphStyle{Heading: 2}, Run{Text: "Issue #"})), `## Issue \#`},
		{NewText("---"), `\---`},
		{NewText("-"), `\-`},
		{NewText("    indented"), `&#32;&#32;&#32;&#32;indented`},
		{NewText("Tom &amp; Jerry & co"), `Tom \&amp; Jerry & co`},
		{TextOf(para(ParagraphStyle{}, Run{Text: "x!"}, Run{Text: "y", Attributes: Attributes{Link: "http://e"}})), `x\![y](http://e)`},
		{TextOf(para(ParagraphStyle{}, Run{Text: "a``b", Attributes: Attributes{Code: true}})), "```a``b```"},
		{TextOf(para(ParagraphStyle{}, Run{Text: "`x", Attributes: Attributes{Code: true}})), "`` `x ``"},
		// Delimiters that cannot open or close where they are.
		{TextOf(para(ParagraphStyle{}, Run{Text: "foo.", Attributes: Attributes{Weight: 700}}, Run{Text: "bar"})), "<strong>foo.</strong>bar"},
		{TextOf(para(ParagraphStyle{}, Run{Text: "x"}, Run{Text: "(y)", Attributes: Attributes{Italic: true}})), "x<em>(y)</em>"},
		{TextOf(para(ParagraphStyle{}, Run{Text: "foo.", Attributes: Attributes{Weight: 700}}, Run{Text: " bar"})), "**foo.** bar"},
	} {
		if got := c.text.Markdown(); got != c.want {
			t.Errorf("%q: got %q, want %q", c.text.String(), got, c.want)
		}
	}
}

// TestCodecsSanitize checks what pasted documents may not bring: styles
// out of range, links that run scripts, sizes that aren't, pictures too
// large to decode, and another app's copy taken for this one's.
func TestCodecsSanitize(t *testing.T) {
	at, ok := decodeClip([]byte(`{"paragraphs":[{"style":{"list":1,"indent":-1,"heading":99},"runs":[{"text":"x","attributes":{"link":" javascript:alert(1)"}}]}]}`))
	if !ok {
		t.Fatal("not decoded")
	}
	if st := at.ParagraphStyleAt(0); st.Indent != 0 || st.Heading != 6 {
		t.Errorf("style %+v", st)
	}
	_ = at.HTML()
	_ = at.Markdown()
	for _, src := range []string{`<a href=" javascript:alert(1)">x</a>`, "<a href=\"java\tscript:alert(1)\">x</a>", `<a href="VBScript:x">x</a>`} {
		if l := ParseHTML(src).AttributesAt(0).Link; l != "" {
			t.Errorf("%s: link %q", src, l)
		}
	}
	if l := ParseRTF([]byte(`{\rtf1{\field{\*\fldinst HYPERLINK "javascript:alert(1)"}{\fldrslt x}}}`)).AttributesAt(0).Link; l != "" {
		t.Errorf("RTF link %q", l)
	}
	if h := TextOf(Paragraph{Runs: []Run{{Text: "x", Attributes: Attributes{Link: "javascript:alert(1)"}}}}).HTML(); strings.Contains(h, "javascript") {
		t.Errorf("HTML %s", h)
	}
	img := ParseHTML(`<img src="x.png" width="NaN" height="-Inf">`)
	if a := img.AttributesAt(0).Attachment; a == nil || a.Width != 0 || a.Height != 0 {
		t.Errorf("attachment %+v", a)
	} else if _, err := img.MarshalJSON(); err != nil {
		t.Error(err)
	}
	// Another app's copy with the name of this one's is its own text.
	clipboardData(NewText("my old copy"))
	if got, _ := decodeClip([]byte(`{"copy":"1","paragraphs":[{"runs":[{"text":"theirs"}]}]}`)); got.String() != "theirs" {
		t.Errorf("pasted %q", got.String())
	}
}

// TestHTMLQuotes checks that quoted lists, headings and code stay quoted
// through HTML.
func TestHTMLQuotes(t *testing.T) {
	in := TextOf(
		Paragraph{Style: ParagraphStyle{Quote: true, Heading: 2}, Runs: []Run{{Text: "QH"}}},
		Paragraph{Style: ParagraphStyle{Quote: true, List: Bullets}, Runs: []Run{{Text: "item"}}},
		Paragraph{Style: ParagraphStyle{Quote: true, CodeBlock: true}, Runs: []Run{{Text: "code"}}},
		Paragraph{Runs: []Run{{Text: "after"}}},
	)
	out := ParseHTML(in.HTML())
	i := 0
	for _, p := range out.Paragraphs() {
		want := i < 3
		i++
		if p.Style.Quote != want {
			t.Errorf("paragraph %d %v: quote %v (%s)", i, p.Runs, p.Style.Quote, in.HTML())
		}
	}
}

// TestRTFWordPad checks what WordPad and Word write: lists of \pntext,
// table cells, hidden text, non-breaking hyphens and links to bookmarks.
func TestRTFWordPad(t *testing.T) {
	at := ParseRTF([]byte(`{\rtf1{\pntext\f1\'B7\tab}{\*\pn\pnlvlblt{\pntxtb\'B7}}one\par{\pntext 1.\tab}{\*\pn\pnlvlbody}first\par
e\_mail vis{\v hid}ible\par alpha\cell beta\cell\row {\field{\*\fldinst HYPERLINK \\l "top"}{\fldrslt up}}\par}`))
	var got []string
	for _, p := range at.Paragraphs() {
		got = append(got, fmt.Sprintf("%d:%s", p.Style.List, plainOf(p)))
	}
	want := []string{"1:one", "2:first", "0:e‑mail visible", "0:alpha\tbeta\t", "0:up"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", got, want)
	}
	if l := at.AttributesAt(at.Len() - 1).Link; l != "#top" {
		t.Errorf("link %q", l)
	}
}

// TestParseHTMLLineBreaks checks that a <br> breaks a line as browsers
// break it, with a LineSeparator in its paragraph: the last content of a
// block adds no line after it.
func TestParseHTMLLineBreaks(t *testing.T) {
	for _, c := range []struct{ html, want string }{
		{"<p>a</p><p></p><p>b</p>", "a\n\nb"},
		{"<p>a</p><p><br></p><p>b</p>", "a\n\nb"},
		{"<p><br></p><p>z</p>", "\nz"},
		{"<p>a<br></p><p>z</p>", "a\nz"},
		{"<p>a<br><br></p><p>z</p>", "a\u2028\nz"},
		{"<p>a<br>b</p>", "a\u2028b"},
		{"<p>a<br><br>b</p>", "a\u2028\u2028b"},
		{"<p><b>a<br></b> </p><p>z</p>", "a\nz"},
		{"<p>a<br></p><p></p><p>z</p>", "a\n\nz"},
		{"<div>a</div><div><br></div><div>b</div>", "a\n\nb"},
		{"<div>a<br></div><div>z</div>", "a\nz"},
		{"<div>a<br><p>b</p></div>", "a\nb"},
		{"<ul><li>a<br></li><li>b</li></ul>", "a\nb"},
		{"<h1>a<br></h1><p>z</p>", "a\nz"},
		{"<h2><br></h2><p>z</p>", "\nz"},
		{"<blockquote><p><br></p></blockquote><p>z</p>", "\nz"},
		{"a<br>b<br>", "a\u2028b"},
		{"<p>a <br>  b</p>", "a\u2028b"},
	} {
		if got := ParseHTML(c.html).String(); got != c.want {
			t.Errorf("%s: %q, want %q", c.html, got, c.want)
		}
	}
}

// TestHTMLBlankParagraphs checks that blank paragraphs come back from
// HTML as many as they were, not one more each time.
func TestHTMLBlankParagraphs(t *testing.T) {
	blank := Paragraph{}
	a := Paragraph{Runs: []Run{{Text: "a"}}}
	b := Paragraph{Runs: []Run{{Text: "b"}}}
	code := Paragraph{Style: ParagraphStyle{CodeBlock: true}}
	x := Paragraph{Style: ParagraphStyle{CodeBlock: true}, Runs: []Run{{Text: "x"}}}
	task := Paragraph{Style: ParagraphStyle{List: Tasks}}
	for _, in := range []Text{
		TextOf(a, blank, b),
		TextOf(a, blank, blank, blank, b),
		TextOf(blank, a),
		TextOf(a, Paragraph{Style: ParagraphStyle{Heading: 2}}, b),
		TextOf(a, Paragraph{Style: ParagraphStyle{Quote: true}}, b),
		TextOf(a, code, b),
		TextOf(x, code, b),
		TextOf(a, x, code),
		TextOf(code),
		TextOf(Paragraph{Style: ParagraphStyle{Heading: 1}, Runs: []Run{{Text: "a"}}}, task),
		TextOf(a, task),
		TextOf(a, b, Paragraph{Style: ParagraphStyle{List: Bullets}}),
		TextOf(a, Paragraph{Style: ParagraphStyle{List: Numbers}}),
		TextOf(a, Paragraph{Style: ParagraphStyle{List: Tasks, Checked: true, Indent: 1}}),
		TextOf(Paragraph{Style: ParagraphStyle{List: Bullets}, Runs: []Run{{Text: "a"}}}, Paragraph{Style: ParagraphStyle{List: Bullets}},
			Paragraph{Style: ParagraphStyle{List: Bullets}, Runs: []Run{{Text: "b"}}}),
	} {
		html := in.HTML()
		out := ParseHTML(html)
		if !out.Equal(in) {
			t.Errorf("%s: %q, want %q", html, out.String(), in.String())
		}
		if again := ParseHTML(out.HTML()); !again.Equal(in) {
			t.Errorf("%s again: %q, want %q", html, again.String(), in.String())
		}
	}
}

// What is under a list item, a paragraph after its first, a block of code
// or a heading, stays in the item through HTML, both ways: a browser's or
// GitHub's item of several paragraphs pastes as one item, not one each.
func TestHTMLUnderItem(t *testing.T) {
	p := func(st ParagraphStyle, s string) Paragraph {
		para := Paragraph{Style: st}
		if s != "" {
			para.Runs = []Run{{Text: s}}
		}
		return para
	}
	item := ParagraphStyle{List: Bullets}
	num := ParagraphStyle{List: Numbers}
	under := ParagraphStyle{Indent: 1}
	for _, in := range []Text{
		TextOf(p(item, "a"), p(under, "b"), p(item, "c")),
		TextOf(p(num, "a"), p(under, "b"), p(num, "c")),
		TextOf(p(ParagraphStyle{List: Tasks}, "a"), p(under, "b")),
		TextOf(p(item, "a"), p(ParagraphStyle{List: Numbers, Indent: 1}, "x"), p(ParagraphStyle{Indent: 2}, "y"), p(under, "b")),
		TextOf(p(item, "a"), p(ParagraphStyle{Indent: 1, CodeBlock: true}, "x := 1"), p(ParagraphStyle{Indent: 1, CodeBlock: true}, "y")),
		TextOf(p(item, "a"), p(ParagraphStyle{Indent: 1, Heading: 2}, "h")),
		TextOf(p(ParagraphStyle{List: Bullets, Quote: true}, "a"), p(ParagraphStyle{Indent: 1, Quote: true}, "b")),
		TextOf(p(num, "a"), p(ParagraphStyle{Indent: 1, Quote: true}, "q"), p(ParagraphStyle{Quote: true}, "r")),
		TextOf(p(item, "a"), p(ParagraphStyle{List: Bullets, Indent: 1, Quote: true}, "b")),
		TextOf(p(item, ""), p(ParagraphStyle{Indent: 1, CodeBlock: true}, "x")),
		TextOf(p(item, ""), p(ParagraphStyle{List: Bullets, Indent: 1}, "x"), p(under, "b")),
		TextOf(p(ParagraphStyle{List: Bullets, Indent: 1}, "x"), p(under, "b")),
		TextOf(p(item, "a"), p(ParagraphStyle{Indent: 1, CodeBlock: true}, "x := 1"), p(ParagraphStyle{CodeBlock: true}, "y")),
	} {
		html := in.HTML()
		if got := ParseHTML(html); dump(got) != dump(in) {
			t.Errorf("%s reads\n%s want\n%s", html, dump(got), dump(in))
		}
	}
	for html, want := range map[string]Text{
		"<ol><li><p>a</p><p>b</p></li><li><p>c</p></li></ol>": TextOf(p(num, "a"), p(under, "b"), p(num, "c")),
		"<ul><li>a<p>b</p></li><li>c</li></ul>":               TextOf(p(item, "a"), p(under, "b"), p(item, "c")),
		"<ul><li><p>a</p><pre><code>x</code></pre></li></ul>": TextOf(p(item, "a"), p(ParagraphStyle{Indent: 1, CodeBlock: true}, "x")),
		"<ul><li>a<ul><li>x</li></ul>tail</li></ul>":          TextOf(p(item, "a"), p(ParagraphStyle{List: Bullets, Indent: 1}, "x"), p(under, "tail")),
		"<ul><li><ul><li>x</li></ul><p>tail</p></li></ul>":    TextOf(p(ParagraphStyle{List: Bullets, Indent: 1}, "x"), p(under, "tail")),
		"<ul><li><p>a</p></li></ul><p>out</p>":                TextOf(p(item, "a"), p(ParagraphStyle{}, "out")),
	} {
		if got := ParseHTML(html); dump(got) != dump(want) {
			t.Errorf("%s reads\n%s want\n%s", html, dump(got), dump(want))
		}
	}
}

// Clipboard JSON omits paragraph IDs, while saving the same document
// keeps them. Encoding one representation must not change the others.
func TestCopySelectionFormats(t *testing.T) {
	att := &Attachment{Name: "icon", Width: 12, Height: 8}
	src := TextOf(Paragraph{Style: ParagraphStyle{ID: "keep"}, Runs: []Run{
		{Text: "中文\u2028next", Attributes: Attributes{Italic: true}},
		{Text: "\uFFFC", Attributes: Attributes{Attachment: att}},
	}}, Paragraph{})
	before, err := src.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	data := clipboardData(src)
	for format, want := range map[transfer.Format]string{transfer.HTML: src.HTML(), transfer.Text: src.PlainText()} {
		got, err := data.Read(format)
		if err != nil || string(got) != want {
			t.Errorf("%s: got %q, %v, want %q", format, got, err, want)
		}
	}
	raw, err := data.Read(Format)
	if err != nil {
		t.Fatal(err)
	}
	var other Text
	if err := other.UnmarshalJSON(raw); err != nil {
		t.Fatal(err)
	}
	if other.ParagraphStyleAt(0).ID != "" || other.String() != src.String() {
		t.Fatal("unexpected clipboard text or paragraph ID")
	}
	if same, ok := decodeClip(raw); !ok || same.AttributesAt(7).Attachment != att {
		t.Fatal("lost the original attachment")
	}
	after, err := src.MarshalJSON()
	if err != nil || string(after) != string(before) || src.ParagraphStyleAt(0).ID != "keep" {
		t.Fatal("copy changed the source")
	}
}

// Cutting across paragraph boundaries must preserve the clipboard
// snapshot through undo, redo and subsequent changes to the source.
func TestCutSelectionSnapshot(t *testing.T) {
	src := TextOf(
		Paragraph{Runs: []Run{{Text: "abc"}}},
		Paragraph{Runs: []Run{{Text: "中\u2028文", Attributes: Attributes{Italic: true}}}},
		Paragraph{Runs: []Run{{Text: "xyz"}}},
	)
	doc := NewDocument(src)
	tt, _ := richTester(t, doc)
	doc.SetSelection(1, src.Len()-1)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyX)
	if doc.Text().String() != "az" {
		t.Fatal("unexpected cut result")
	}
	data := tt.ClipboardData()
	doc.Undo()
	if !doc.Text().Equal(src) {
		t.Fatal("undo did not restore source")
	}
	doc.Redo()
	if doc.Text().String() != "az" {
		t.Fatal("redo did not restore cut")
	}
	doc.SetText(src.Format(0, src.Len(), func(a *Attributes) { a.Italic = false }))
	raw, err := data.Read(Format)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := decodeClip(raw)
	if !ok || got.String() != "bc\n中\u2028文\nxy" || !got.AttributesAt(3).Italic {
		t.Fatalf("clipboard changed: %q", got.String())
	}
	if text, err := data.Read(transfer.Text); err != nil || string(text) != "bc\n中\n文\nxy" {
		t.Fatalf("plain text %q: %v", text, err)
	}
}

func TestMarshalClipJSONMatchesStdlib(t *testing.T) {
	// Guard against new fields being added to clip structs without updating marshalClipJSON.
	if got := reflect.TypeFor[clipText]().NumField(); got != 2 {
		t.Fatalf("clipText has %d fields, update marshalClipJSON", got)
	}
	if got := reflect.TypeFor[clipParagraph]().NumField(); got != 2 {
		t.Fatalf("clipParagraph has %d fields, update marshalClipJSON", got)
	}
	if got := reflect.TypeFor[clipRun]().NumField(); got != 3 {
		t.Fatalf("clipRun has %d fields, update appendClipRunJSON", got)
	}
	if got := reflect.TypeFor[ParagraphStyle]().NumField(); got != 12 {
		t.Fatalf("ParagraphStyle has %d fields, update appendParagraphStyleJSON", got)
	}
	if got := reflect.TypeFor[clipAttributes]().NumField(); got != 11 {
		t.Fatalf("clipAttributes has %d fields, update appendClipRunJSON", got)
	}
	if got := reflect.TypeFor[clipAttachment]().NumField(); got != 4 {
		t.Fatalf("clipAttachment has %d fields, update appendClipRunJSON", got)
	}

	paras := []Paragraph{
		{
			Style: ParagraphStyle{
				Heading: 2, List: Tasks, Checked: true, Indent: 3, Align: AlignCenter,
				Quote: true, QuoteDepth: 2, CodeBlock: true, CodeInfo: "go <main> & \"test\"",
				Row: HeaderRow, Columns: "lcr-", ID: "p-1",
			},
			Runs: []Run{
				{
					Text: "a\"b\\c<d>&e\bf\fg\th\x01i\u2028j\u2029\xff中文",
					Attributes: Attributes{
						Font: "Inter", Size: 1e-7, Weight: 700, Italic: true, Underline: true,
						Strikethrough: true, Code: true,
						Color:      style.RGBA(12, 34, 56, 0.5),
						Background: style.RGB(200, 210, 220),
						Link:       "https://example.com/?a=1&b=<2>",
						Tag:        "tag<1>",
					},
				},
				{
					Text: "\uFFFC",
					Attributes: Attributes{
						Attachment: &Attachment{Name: "pic\"1", URL: "https://x.test/a&b", Width: 12.25, Height: 1e21},
					},
				},
				{
					Text:       "cutoff",
					Attributes: Attributes{Size: 1e-6},
				},
			},
		},
		{Style: ParagraphStyle{ID: "empty"}},
	}

	buildRef := func(copyName string, dropID bool) []byte {
		c := clipText{Copy: copyName, Paragraphs: make([]clipParagraph, 0, len(paras))}
		for _, p := range paras {
			st := p.Style
			if dropID {
				st.ID = ""
			}
			cp := clipParagraph{Style: st, Runs: make([]clipRun, 0, len(p.Runs))}
			for _, r := range p.Runs {
				a := r.Attributes
				cr := clipRun{Text: newlines(r.Text), Attributes: clipAttributes{
					Font: a.Font, Size: a.Size, Weight: a.Weight, Italic: a.Italic, Underline: a.Underline,
					Strikethrough: a.Strikethrough, Code: a.Code, Link: a.Link, Tag: a.Tag,
				}}
				if a.Color.A > 0 {
					cr.Attributes.Color = cssColor(a.Color)
				}
				if a.Background.A > 0 {
					cr.Attributes.Background = cssColor(a.Background)
				}
				if at := a.Attachment; at != nil {
					w, h := at.size()
					cr.Attachment = &clipAttachment{Name: at.Name, URL: at.URL, Width: w, Height: h}
				}
				cp.Runs = append(cp.Runs, cr)
			}
			c.Paragraphs = append(c.Paragraphs, cp)
		}
		b, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}

	for _, tc := range []struct {
		name     string
		copyName string
		dropID   bool
	}{
		{"save", "", false},
		{"clipboard", "proc-1", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := marshalClipJSON(tc.copyName, slices.All(paras), len(paras), tc.dropID)
			if err != nil {
				t.Fatal(err)
			}
			want := buildRef(tc.copyName, tc.dropID)
			if string(got) != string(want) {
				t.Fatalf("mismatch:\ngot:  %s\nwant: %s", got, want)
			}
		})
	}

	for _, bad := range []float32{float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
		badParas := []Paragraph{{Runs: []Run{{Text: "x", Attributes: Attributes{Size: bad}}}}}
		if _, err := marshalClipJSON("", slices.All(badParas), len(badParas), false); err == nil {
			t.Fatalf("marshalClipJSON(Size=%v) succeeded, want error", bad)
		}
	}
}

func TestParseRTFSurrogates(t *testing.T) {
	if got := ParseRTF([]byte(`{\rtf1\u-10179?\u-8704?ok}`)).String(); got != "😀ok" {
		t.Fatalf("valid surrogate pair = %q, want %q", got, "😀ok")
	}
	if got := ParseRTF([]byte(`{\rtf1\u-10240?hello}`)).String(); got != "hello" {
		t.Fatalf("unpaired high surrogate before text = %q, want %q", got, "hello")
	}
	underlined := ParseRTF([]byte(`{\rtf1\u-10240?\ul hello}`))
	if got := underlined.String(); got != "hello" {
		t.Fatalf("unpaired high surrogate before \\ul = %q, want %q", got, "hello")
	}
	if !underlined.AttributesAt(0).Underline {
		t.Fatalf("expected Underline=true after unpaired high surrogate before \\ul")
	}
	if got := ParseRTF([]byte(`{\rtf1\u-10240?\u65?}`)).String(); got != "A" {
		t.Fatalf("unpaired high surrogate before \\u65 = %q, want %q", got, "A")
	}
	if got := ParseRTF([]byte(`{\rtf1\u-10240?\u-10179?\u-8704?}`)).String(); got != "😀" {
		t.Fatalf("unpaired high surrogate before valid pair = %q, want %q", got, "😀")
	}
}
