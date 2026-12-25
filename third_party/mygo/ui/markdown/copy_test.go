package markdown

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// rvView makes a View of src and returns its tester and its state.
func rvView(t *testing.T, src string, o *Options) (*ui.Tester, *viewState) {
	t.Helper()
	var v *ViewElement
	tt := ui.NewTester(func() { v = View(src, o) }, 700, 3000)
	tt.Frame()
	return tt, v.st
}

// rvParaText returns the text of block i: a paragraph, a heading or a
// cell.
func rvParaText(t *testing.T, st *viewState, i int) string {
	t.Helper()
	var b strings.Builder
	for _, sp := range rvRow(t, st, i).para.spans {
		b.WriteString(sp.Text)
	}
	return b.String()
}

// rvRow returns the row showing block i.
func rvRow(t *testing.T, st *viewState, i int) *blockRow {
	t.Helper()
	for _, n := range st.elems {
		if n.row.i == i && n.row.pass == st.pass {
			return n.row
		}
	}
	t.Fatalf("no text of block %d", i)
	return nil
}

// rvElemOf returns the element of the first text of block i that the
// view noted for copying.
func rvElemOf(t *testing.T, st *viewState, i int) ui.Element {
	t.Helper()
	var els []ui.Element
	for _, n := range st.elems {
		if inf, ok := st.elem(n.el.ID()); ok && inf.block == i && inf.line <= 0 {
			els = append(els, n.el)
		}
	}
	if len(els) == 0 {
		t.Fatalf("no element of block %d among %d", i, len(st.elems))
	}
	return els[0]
}

// rvPart returns a selected part of el's text.
func rvPart(el ui.Element, text string, from, to int) ui.SelectedText {
	return ui.SelectedText{Element: el, Text: text, Start: from, End: to}
}

// textX returns the x of the end of prefix in a paragraph of a view, in
// the default theme's font, spaces at its end included: a DIP past it is
// in the first half of the character after it.
func textX(prefix string) float32 {
	var x float32
	ui.NewTester(func() {
		c := ui.Current()
		th := DefaultTheme(c.Theme())
		s := style.Of(style.Font(th.Font), style.FontSize(th.FontSize))
		x = c.ShapeText(prefix+"x", s, 0).Width - c.ShapeText("x", s, 0).Width
	}, 10, 10)
	return x
}

// TestViewSelectsAcrossBlocks drags from a paragraph into the next: the
// selection holds the end of the first and the start of the second, as
// one selection of the view's.
func TestViewSelectsAcrossBlocks(t *testing.T) {
	const src = "First paragraph here.\n\nSecond paragraph there.\n"
	var v *ViewElement
	tt := ui.NewTester(func() { v = View(src, nil) }, 600, 400)
	a, _ := tt.Find("First paragraph here.")
	b, _ := tt.Find("Second paragraph there.")
	from := ui.Point{X: a.X + textX("First ") + 1, Y: a.Y + a.H/2}
	to := ui.Point{X: b.X + textX("Second") + 1, Y: b.Y + b.H/2}
	tt.Drag(from, to)
	tt.Frame()
	parts := v.SelectedTexts()
	if len(parts) != 2 || parts[0].Text != "First paragraph here." || parts[1].Text != "Second paragraph there." {
		t.Fatalf("selected %+v, want parts of both paragraphs", parts)
	}
	if got := runeSlice(parts[0].Text, parts[0].Start, parts[0].End); got != "paragraph here." {
		t.Errorf("selected %q of the first paragraph", got)
	}
	if got := runeSlice(parts[1].Text, parts[1].Start, parts[1].End); got != "Second" {
		t.Errorf("selected %q of the second paragraph", got)
	}
	tt.Key(ui.Cmd, ui.KeyC)
	if got, want := tt.Clipboard(), "paragraph here.\n\nSecond"; got != want {
		t.Errorf("copied %q, want %q", got, want)
	}
}

func TestViewCopySelection(t *testing.T) {
	src := "# Title\n\nFirst **para**.\n\n- one\n- two\n\n| a | b |\n|---|---|\n| 1 | 2 |\n"
	tt := ui.NewTester(func() { View(src, nil) }, 600, 800)
	r, _ := tt.Find("First para.")
	tt.ClickAt(ui.Point{X: r.X + 2, Y: r.Y + r.H/2})
	tt.Command("selectAll")
	tt.Command("copy")
	want := "Title\n\nFirst para.\n\none\ntwo\n\na\tb\n1\t2"
	if got := tt.Clipboard(); got != want {
		t.Errorf("copied %q, want %q", got, want)
	}
	d := tt.ClipboardData()
	if html, err := d.Read(transfer.HTML); err != nil || !strings.Contains(string(html), "<strong>para</strong>") {
		t.Errorf("copied as HTML %q (%v)", html, err)
	}
	if md, err := d.Read(transfer.Markdown); err != nil || string(md) != strings.TrimSuffix(src, "\n") {
		t.Errorf("copied Markdown %q (%v)", md, err)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
	if got := tt.Clipboard(); got != strings.TrimSuffix(src, "\n") {
		t.Errorf("copied as Markdown %q, want %q", got, src)
	}
}

// TestViewCopyAsMarkdownMenu copies the selection as Markdown with the
// context menu's item, beside the text's Copy and Select All.
func TestViewCopyAsMarkdownMenu(t *testing.T) {
	const src = "Some **bold** text.\n\n- one\n- two\n"
	tt := ui.NewTester(func() { View(src, nil) }, 600, 400)
	r, _ := tt.Find("Some bold text.")
	tt.ClickAt(ui.Point{X: r.X + 2, Y: r.Y + r.H/2})
	tt.Key(ui.Cmd, ui.KeyA)
	tt.RightClickAt(ui.Point{X: r.X + 2, Y: r.Y + r.H/2})
	if menu := tt.Menu(); !slices.Contains(menu, "Copy") || !slices.Contains(menu, "Select All") || !slices.Contains(menu, "Copy as Markdown") {
		t.Fatalf("context menu %q", menu)
	}
	if err := tt.ChooseMenuItem("Copy as Markdown"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got, want := tt.Clipboard(), strings.TrimSuffix(src, "\n"); got != want {
		t.Errorf("copied as Markdown %q, want %q", got, want)
	}
}

// The view keeps its edit commands. An action can use the selection's
// Markdown directly, without copying it to the clipboard.
func TestViewMenu(t *testing.T) {
	const src = "Some **bold** words.\n\nA second paragraph."
	var quoted string
	tt := ui.NewTester(func() {
		View(src, &Options{Menu: func(m *ui.Menu, selection string) {
			if selection != "" {
				m.Separator()
				m.Item("Quote").OnClick(func() { quoted = selection })
			}
		}})
	}, 600, 400)
	tt.SetClipboard("unchanged")
	if err := tt.RightClick("A second paragraph."); err != nil {
		t.Fatal(err)
	}
	menu := tt.Menu()
	if !slices.Contains(menu, "Copy") || !slices.Contains(menu, "Select All") || menu[len(menu)-1] != "Copy as Markdown" {
		t.Fatalf("menu without a selection: %q", menu)
	}
	tt.CloseMenu()
	a, _ := tt.Find("Some bold words.")
	b, _ := tt.Find("A second paragraph.")
	from := ui.Point{X: a.X + textX("Some ") + 1, Y: a.Y + a.H/2}
	to := ui.Point{X: b.X + textX("A second") + 1, Y: b.Y + b.H/2}
	tt.Drag(from, to)
	tt.RightClickAt(ui.Point{X: b.X + 3, Y: b.Y + b.H/2})
	if got, want := tt.Menu(), append(menu, "-", "Quote"); !slices.Equal(got, want) {
		t.Fatalf("menu %q, want %q", got, want)
	}
	if err := tt.ChooseMenuItem("Quote"); err != nil {
		t.Fatal(err)
	}
	if quoted != "**bold** words.\n\nA second" || tt.Clipboard() != "unchanged" {
		t.Fatalf("quoted %q, clipboard %q", quoted, tt.Clipboard())
	}
}

func TestViewMenuShared(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Column().Selectable().ContextMenu(func(m *ui.Menu) { m.Item("Outer") }).Children(func() {
			View("Shared text.", &Options{
				ShareSelection: true,
				Menu:           func(*ui.Menu, string) { t.Error("shared view built its own menu") },
			})
		})
	}, 600, 400)
	if err := tt.RightClick("Shared text."); err != nil {
		t.Fatal(err)
	}
	if got := tt.Menu(); !slices.Equal(got, []string{"Outer"}) {
		t.Fatalf("shared menu %q", got)
	}
}

// TestViewUnselectableMarkers keeps lists' markers, footnotes' numbers
// and code blocks' languages out of the selection.
func TestViewUnselectableMarkers(t *testing.T) {
	const src = "1. one\n2. two\n\n- three\n\nA claim.[^1]\n\n```go\nx := 1\n```\n\n[^1]: First.\n"
	tt := ui.NewTester(func() { View(src, nil) }, 600, 800)
	r, _ := tt.Find("one")
	tt.ClickAt(ui.Point{X: r.X + 2, Y: r.Y + r.H/2})
	tt.Command("selectAll")
	tt.Command("copy")
	if got, want := tt.Clipboard(), "one\ntwo\n\nthree\n\nA claim.[1]\n\nx := 1\n\nFirst."; got != want {
		t.Errorf("copied %q, want %q", got, want)
	}
}

func TestViewCopyMarkdownPartial(t *testing.T) {
	src := "Some **bold text**"
	tt := ui.NewTester(func() { View(src, nil) }, 600, 400)
	r, _ := tt.Find("Some bold text")
	// Drag from inside "bold" past the end.
	y := r.Y + r.H/2
	tt.Drag(ui.Point{X: r.X + textX("Some bo") + 1, Y: y}, ui.Point{X: r.X + r.W - 2, Y: y})
	tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
	got := tt.Clipboard()
	if !strings.HasPrefix(got, "**") || !strings.HasSuffix(got, "text**") || strings.Contains(got, "Some") {
		t.Errorf("copied as Markdown %q, want the end of the strong text, completed", got)
	}
}

// A selection starting or ending with a space inside emphasis copies as
// Markdown with the space outside the delimiters, which open and close
// nothing next to it: "**bold **" shows its asterisks.
func TestViewCopyMarkdownSpaceInEmphasis(t *testing.T) {
	for _, c := range []struct {
		src  string
		a, z int
		want string
	}{
		{"Some **bold text** here", 5, 10, "**bold** "},
		{"Some **bold text** here", 9, 14, " **text**"},
		{"Some *very important* point", 4, 10, " *very* "},
		{"Some ~~old text~~ here", 5, 9, "~~old~~ "},
		{"Some *a **b c** d* here", 7, 9, "***b*** "},
		{"Some **bold text** here", 9, 10, " "},
		{"Some `a b` here", 5, 7, "`a `"},
		{"Some [the guide](u) here", 5, 9, "[the ](u)"},
	} {
		_, st := rvView(t, c.src, nil)
		text := rvParaText(t, st, 1)
		part := rvPart(rvElemOf(t, st, 1), text, c.a, c.z)
		if got := st.copyMarkdown([]ui.SelectedText{part}); got != c.want {
			t.Errorf("%q, %q selected: copied as Markdown %q, want %q", c.src, runeSlice(text, c.a, c.z), got, c.want)
		}
	}
}

// copyOne returns the Markdown of the runes [from, to) of block i's text.
func copyOne(t *testing.T, src string, i, from, to int) (got, text string) {
	t.Helper()
	_, st := rvView(t, src, nil)
	text = rvParaText(t, st, i)
	return st.copyMarkdown([]ui.SelectedText{rvPart(rvElemOf(t, st, i), text, from, to)}), text
}

// A selection ending right before emphasis copies no stray closer.
func TestCopyMarkdownEndBeforeEmphasis(t *testing.T) {
	got, text := copyOne(t, "foo *bar* baz", 1, 0, 4) // "foo "
	if text != "foo bar baz" {
		t.Fatalf("text %q", text)
	}
	if got != "foo " {
		t.Errorf("copied %q, want %q", got, "foo ")
	}
}

// The same, through a real drag.
func TestCopyMarkdownEndBeforeEmphasisDrag(t *testing.T) {
	src := "foo *bar* baz"
	for dx := float32(10); dx < 40; dx += 0.5 {
		tt, _ := rvView(t, src, nil)
		r, _ := tt.Find("foo bar baz")
		y := r.Y + r.H/2
		tt.Drag(ui.Point{X: r.X + 0.5, Y: y}, ui.Point{X: r.X + dx, Y: y})
		tt.Command("copy")
		if tt.Clipboard() != "foo " {
			continue
		}
		tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
		if got := tt.Clipboard(); got != "foo " {
			t.Errorf("dragged over %q, copied as Markdown %q", "foo ", got)
		}
		return
	}
	t.Fatal("never selected \"foo \"")
}

// A selection inside text with an entity maps to its source.
func TestCopyMarkdownEntity(t *testing.T) {
	got, text := copyOne(t, "Tom &amp; Jerry *ran* home", 1, 6, 11) // "Jerry"
	if text != "Tom & Jerry ran home" {
		t.Fatalf("text %q", text)
	}
	if got != "Jerry" {
		t.Errorf("copied %q, want %q", got, "Jerry")
	}
}

// Part of a mention written with an entity copies as that part of its
// source, as text does.
func TestCopyMarkdownMentionEntity(t *testing.T) {
	got, text := copyOne(t, "Thanks &#64;octocat now", 1, 8, 12)
	if text != "Thanks @octocat now" {
		t.Fatalf("text %q", text)
	}
	if got != "octo" {
		t.Errorf("copied %q, want %q", got, "octo")
	}
}

// A paragraph selected to its end copies only its line, when a block
// follows without a blank line.
func TestCopyMarkdownParagraphEnd(t *testing.T) {
	_, st := rvView(t, "para\n- item\n", nil)
	text := rvParaText(t, st, 1)
	if got := st.copyMarkdown([]ui.SelectedText{rvPart(rvElemOf(t, st, 1), text, 0, len(text))}); got != "para" {
		t.Errorf("copied %q, want %q", got, "para")
	}
}

// Lines 1-32 of a 40-line code block selected copy those lines alone.
func TestCopyMarkdownCodeChunk(t *testing.T) {
	var lines []string
	for i := range 40 {
		lines = append(lines, "line"+itoa(i))
	}
	src := "```\n" + strings.Join(lines, "\n") + "\n```\n"
	_, st := rvView(t, src, nil)
	chunk := strings.Join(lines[:32], "\n")
	got := st.copyMarkdown([]ui.SelectedText{rvPart(rvElemOf(t, st, 1), chunk, 6, len([]rune(chunk)))}) // from line 1
	if want := strings.Join(lines[1:32], "\n"); got != want {
		t.Errorf("copied %d lines, want 31: %q", strings.Count(got, "\n")+1, got)
	}
}

// A selection from a code block into what follows it, or into one from
// what is before it, copies as Markdown with both of its fences: with one
// alone, the text after it would read as code.
func TestCopyMarkdownCodeAcrossBlocks(t *testing.T) {
	const fenced = "one **b**\n\n```go\nx := 1\ny := 2\n```\n\ntwo **s**"
	for _, c := range []struct {
		name, src  string
		start, end int // in the code's text, or -1 for the paragraph
		want       string
	}{
		{"from its start", fenced, 0, -1, "```go\nx := 1\ny := 2\n```\n\ntwo **s**"},
		{"from its first line", fenced, 5, -1, "```go\n1\ny := 2\n```\n\ntwo **s**"},
		{"from its second line", fenced, 7, -1, "```go\ny := 2\n```\n\ntwo **s**"},
		{"to its end", fenced, -1, 13, "one **b**\n\n```go\nx := 1\ny := 2\n```"},
		{"to its first line", fenced, -1, 6, "one **b**\n\n```go\nx := 1\n```"},
		{"in a quote, from its second line", "one\n\n> ~~~\n> ab\n> cd\n> ~~~\n\ntwo", 3, -1, "> ~~~\n> cd\n> ~~~\n\ntwo"},
		{"in a quote, to its first line", "one\n\n> ~~~\n> ab\n> cd\n> ~~~\n\ntwo", -1, 2, "one\n\n> ~~~\n> ab\n> ~~~"},
		{"in a list, from its second line", "one\n\n- ```\n  ab\n  cd\n  ```\n\ntwo", 3, -1, "- ```\n  cd\n  ```\n\ntwo"},
		{"in a list, to its end", "one\n\n- ```\n  ab\n  cd\n  ```\n\ntwo", -1, 5, "one\n\n- ```\n  ab\n  cd\n  ```"},
		{"indented, from its start", "one\n\n    ab\n    cd\n\ntwo", 0, -1, "    ab\n    cd\n\ntwo"},
		{"indented, from its second line", "one\n\n    ab\n    cd\n\ntwo", 3, -1, "    cd\n\ntwo"},
		{"indented in a list, from its second line", "one\n\n-     ab\n      cd\n\ntwo", 3, -1, "-     cd\n\ntwo"},
		{"indented, to its first line", "one\n\n    ab\n    cd\n\ntwo", -1, 2, "one\n\n    ab"},
		{"closed by its quote's end", "one\n\n> ```\n> ab\n> cd\n\ntwo", -1, 2, "one\n\n> ```\n> ab"},
		{"still open", "one\n\n```\nab\ncd", -1, 5, "one\n\n```\nab\ncd"},
	} {
		_, st := rvView(t, c.src, nil)
		code, first, last := 0, 0, 0
		for i := 1; i < st.doc.Len(); i++ {
			switch st.doc.Block(i).Kind {
			case parser.CodeBlock:
				code = i
			case parser.Paragraph:
				if first == 0 {
					first = i
				}
				last = i
			}
		}
		var lines []string
		for k := range st.doc.LineCount(code) {
			line, _ := st.doc.Line(code, k)
			lines = append(lines, line)
		}
		text := strings.Join(lines, "\n")
		whole := func(i int) ui.SelectedText {
			para := rvParaText(t, st, i)
			return rvPart(rvElemOf(t, st, i), para, 0, len(para))
		}
		el := rvElemOf(t, st, code)
		parts := []ui.SelectedText{whole(first), rvPart(el, text, 0, c.end)}
		if c.start >= 0 {
			parts = []ui.SelectedText{rvPart(el, text, c.start, len(text)), whole(last)}
		}
		if got := st.copyMarkdown(parts); got != c.want {
			t.Errorf("%s: copied %q, want %q", c.name, got, c.want)
		}
	}
}

// A block of math selected with other text copies as Markdown with both
// of its delimiters, as code does with its fences; part of one alone
// copies without them.
func TestCopyMarkdownMathAcrossBlocks(t *testing.T) {
	const own, same = "$$\na+b\nc+d\n$$", "$$a+b\nc+d$$"
	for _, c := range []struct {
		name, math string
		start, end int // in the math's text
		with       string
		want       string
	}{
		{"from its start", own, 0, 7, "after", own + "\n\ntwo"},
		{"from its first line", own, 1, 7, "after", "$$\n+b\nc+d\n$$\n\ntwo"},
		{"from its second line", own, 4, 7, "after", "$$\nc+d\n$$\n\ntwo"},
		{"to its first line", own, 0, 2, "before", "one\n\n$$\na+\n$$"},
		{"to its end", own, 0, 7, "before", "one\n\n" + own},
		{"brackets, from its second line", "\\[\na+b\nc+d\n\\]", 4, 7, "after", "\\[\nc+d\n\\]\n\ntwo"},
		{"on its lines, from the first", same, 1, 7, "after", "$$+b\nc+d$$\n\ntwo"},
		{"on its lines, from the second", same, 4, 7, "after", "$$c+d$$\n\ntwo"},
		{"on its lines, to the first", same, 0, 2, "before", "one\n\n$$a+$$"},
		{"in a quote, from its second line", "> $$\n> a+b\n> c+d\n> $$", 4, 7, "after", "> $$\n> c+d\n> $$\n\ntwo"},
		{"in a quote, to its first line", "> $$\n> a+b\n> c+d\n> $$", 0, 3, "before", "one\n\n> $$\n> a+b\n> $$"},
		{"in a list, from its second line", "- $$\n  a+b\n  c+d\n  $$", 4, 7, "after", "- $$\n  c+d\n  $$\n\ntwo"},
		{"alone, whole", own, 0, 7, "", own},
		{"alone, its start", own, 0, 5, "", "a+b\nc"},
		{"alone, its end", own, 2, 7, "", "b\nc+d"},
	} {
		_, st := rvView(t, "one\n\n"+c.math+"\n\ntwo", nil)
		math, last := 0, 0
		for i := 1; i < st.doc.Len(); i++ {
			switch st.doc.Block(i).Kind {
			case parser.MathBlock:
				math = i
			case parser.Paragraph:
				last = i
			}
		}
		parts := []ui.SelectedText{rvPart(rvElemOf(t, st, math), "a+b\nc+d", c.start, c.end)}
		switch c.with {
		case "before":
			parts = append([]ui.SelectedText{rvPart(rvElemOf(t, st, 1), "one", 0, 3)}, parts...)
		case "after":
			parts = append(parts, rvPart(rvElemOf(t, st, last), "two", 0, 3))
		}
		if got := st.copyMarkdown(parts); got != c.want {
			t.Errorf("%s: copied %q, want %q", c.name, got, c.want)
		}
	}
}

// Part of a code span: its start maps past the span's backticks.
func TestCopyMarkdownInsideCodeSpan(t *testing.T) {
	got, text := copyOne(t, "x `hello world` y", 1, 8, 13) // "world"
	if got != "`world`" {
		t.Errorf("copied %q from %q, want %q", got, text, "`world`")
	}
}

// A backslash escape makes its text inexact.
func TestCopyMarkdownEscape(t *testing.T) {
	got, text := copyOne(t, "1\\. first thing *here*", 1, 3, 8) // "first"
	if got != "first" {
		t.Errorf("copied %q from %q, want %q", got, text, "first")
	}
}

// One cell selected whole copies it, without its row's pipes.
func TestCopyMarkdownTableCell(t *testing.T) {
	_, st := rvView(t, "| a | b |\n|---|---|\n| 1 | 2 |\n", nil)
	var cell int
	for i := 1; i < st.doc.Len(); i++ {
		if b := st.doc.Block(i); b.Kind == parser.TableCell && st.doc.Source()[b.Start:b.End] == "1" {
			cell = i
		}
	}
	if got := st.copyMarkdown([]ui.SelectedText{rvPart(rvElemOf(t, st, cell), "1", 0, 1)}); got != "1" {
		t.Errorf("copied %q, want %q", got, "1")
	}
}

// A code line with a tab partly taken by the list item's indentation.
func TestCopyMarkdownCodeTab(t *testing.T) {
	_, st := rvView(t, "- foo\n\n\t\tbar\n", nil)
	var code int
	for i := 1; i < st.doc.Len(); i++ {
		if st.doc.Block(i).Kind == parser.CodeBlock {
			code = i
		}
	}
	line, _ := st.doc.Line(code, 0)
	n := len([]rune(line))
	if got := st.copyMarkdown([]ui.SelectedText{rvPart(rvElemOf(t, st, code), line, n-3, n-1)}); got != "ba" { // "ba"
		t.Errorf("line %q: copied %q, want %q", line, got, "ba")
	}
}

// sharedView makes a document whose code block of Markdown a view
// sharing the selection shows, through Options.Code, and returns its
// tester and the states of the views, the outer's and the inner's.
func sharedView(t *testing.T) (*ui.Tester, *viewState, *viewState) {
	const src = "Intro\n\n```md\nRead [the guide](https://example.test/guide)\n```\n\nOutro"
	innerO := &Options{ShareSelection: true}
	var outer, inner *ViewElement
	outerO := &Options{Code: map[string]func(b *CodeBlockView){
		"md": func(b *CodeBlockView) { inner = View(b.Code, innerO) },
	}}
	tt := ui.NewTester(func() { outer = View(src, outerO) }, 400, 300)
	tt.Frame()
	if outer == nil || inner == nil {
		t.Fatal("the views were not made")
	}
	return tt, outer.st, inner.st
}

// A selection from a view sharing the selection into the view around it
// copies the inner view's part as its own Markdown.
func TestSharedViewCopyMarkdown(t *testing.T) {
	tt, _, _ := sharedView(t)
	from, ok := tt.Find("Read the guide")
	if !ok {
		t.Fatalf("no inner text in %q", tt.Texts())
	}
	to, ok := tt.Find("Outro")
	if !ok {
		t.Fatal("no outer text")
	}
	tt.Drag(ui.Point{X: from.X + 1, Y: from.Y + from.H/2}, ui.Point{X: to.X + to.W - 1, Y: to.Y + to.H/2})
	tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
	if got, want := tt.Clipboard(), "Read [the guide](https://example.test/guide)\n\nOutro"; got != want {
		t.Errorf("copied as Markdown %q, want %q", got, want)
	}
	tt.Command("copy")
	if got, want := tt.Clipboard(), "Read the guide\n\nOutro"; got != want {
		t.Errorf("copied %q, want %q", got, want)
	}
}

// A selection from or to the description an image shows in its place,
// before it loads or when it can't, copies as Markdown with the image.
func TestCopyMarkdownImageDescription(t *testing.T) {
	src := "before **bold**\n\n![a photo](x.png)\n![](y.png)\n\nafter **strong**\n\n- ![listed](z.png)\n"
	tt := ui.NewTester(func() { View(src, nil) }, 600, 400)
	at := func(text string, end bool) ui.Point {
		r, ok := tt.Find(text)
		if !ok {
			t.Fatalf("%q does not show", text)
		}
		if end {
			return ui.Point{X: r.X + r.W - 1, Y: r.Y + r.H/2}
		}
		return ui.Point{X: r.X + 1, Y: r.Y + r.H/2}
	}
	for _, c := range []struct{ from, to, want string }{
		{"a photo", "after strong", "![a photo](x.png)\n![](y.png)\n\nafter **strong**"},
		{"before bold", "a photo", "before **bold**\n\n![a photo](x.png)"},
		{"before bold", "after strong", "before **bold**\n\n![a photo](x.png)\n![](y.png)\n\nafter **strong**"},
		{"a photo", "a photo", "![a photo](x.png)"},
		{"Image", "Image", "![](y.png)"},
		{"Image", "after strong", "![](y.png)\n\nafter **strong**"},
		{"before bold", "listed", "before **bold**\n\n![a photo](x.png)\n![](y.png)\n\nafter **strong**\n\n- ![listed](z.png)"},
		{"listed", "listed", "- ![listed](z.png)"},
	} {
		tt.Drag(at(c.from, false), at(c.to, true))
		tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
		if got := tt.Clipboard(); got != c.want {
			t.Errorf("from %q to %q copied as Markdown %q, want %q", c.from, c.to, got, c.want)
		}
	}
}

// A selection containing the inner view whole, and one from the outer
// view's text into the middle of the inner's, whose link it completes.
func TestSharedViewCopyMarkdownParts(t *testing.T) {
	_, outer, inner := sharedView(t)
	if len(outer.nested) != 1 || outer.nested[0].st != inner {
		t.Fatalf("inner view not noted in the outer one")
	}
	part := func(st *viewState, block int, text string, from, to int) ui.SelectedText {
		return rvPart(rvElemOf(t, st, block), text, from, to)
	}
	intro := part(outer, 1, "Intro", 0, 5)
	outro := part(outer, outer.doc.Block(outer.nested[0].row.i).Next, "Outro", 0, 5)
	const read = "Read the guide"
	for _, c := range []struct {
		name  string
		parts []ui.SelectedText
		want  string
	}{
		{"whole", []ui.SelectedText{intro, part(inner, 1, read, 0, len(read)), outro},
			"Intro\n\nRead [the guide](https://example.test/guide)\n\nOutro"},
		{"into the inner view", []ui.SelectedText{intro, part(inner, 1, read, 0, 11)},
			"Intro\n\nRead [the gu](https://example.test/guide)"},
		{"from the inner view", []ui.SelectedText{part(inner, 1, read, 9, len(read)), outro},
			"[guide](https://example.test/guide)\n\nOutro"},
		{"within the inner view", []ui.SelectedText{part(inner, 1, read, 5, 8)},
			"[the](https://example.test/guide)"},
		{"the outer view's alone", []ui.SelectedText{intro, outro},
			"Intro\n\n```md\nRead [the guide](https://example.test/guide)\n```\n\nOutro"},
	} {
		if got := outer.copyMarkdown(c.parts); got != c.want {
			t.Errorf("%s: copied as Markdown %q, want %q", c.name, got, c.want)
		}
	}
}

// An alert selected from its title copies as Markdown with its marker,
// > [!TIP], rather than the title's text before a plain quote; its title
// alone copies as the marker's line.
func TestCopyMarkdownAlert(t *testing.T) {
	src := "> [!TIP]\n> alert paragraph one\n>\n> alert paragraph two\n"
	tt := ui.NewTester(func() { View(src, nil) }, 600, 400)
	title, _ := tt.Find("Tip")
	end, _ := tt.Find("alert paragraph two")
	tt.Drag(ui.Point{X: title.X + 1, Y: title.Y + title.H/2}, ui.Point{X: end.X + end.W - 1, Y: end.Y + end.H/2})
	tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
	if got, want := tt.Clipboard(), strings.TrimSuffix(src, "\n"); got != want {
		t.Errorf("copied as Markdown %q, want %q", got, want)
	}
	tt.Drag(ui.Point{X: title.X + 1, Y: title.Y + title.H/2}, ui.Point{X: title.X + title.W - 1, Y: title.Y + title.H/2})
	tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
	if got := tt.Clipboard(); got != "> [!TIP]" {
		t.Errorf("its title copied as Markdown %q, want %q", got, "> [!TIP]")
	}
}
