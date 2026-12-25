package richtext

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// longText returns n paragraphs of formatted text: a heading every
// fiftieth, items of lists, and runs of bold, italic and links.
func longText(n int) Text {
	paras := make([]Paragraph, n)
	for i := range paras {
		st := ParagraphStyle{}
		switch {
		case i%50 == 0:
			st.Heading = 2
		case i%7 == 3:
			st.List = Bullets
		}
		paras[i] = Paragraph{Style: st, Runs: []Run{
			{Text: fmt.Sprintf("Paragraph %d has ", i)},
			{Text: "bold words", Attributes: Attributes{Weight: 700}},
			{Text: ", an "},
			{Text: "italic one", Attributes: Attributes{Italic: true}},
			{Text: " and "},
			{Text: "a link", Attributes: Attributes{Link: "https://example.com"}},
			{Text: " in a line long enough to wrap in a narrow window."},
		}}
	}
	return TextOf(paras...)
}

// benchParagraphs are the sizes of the documents of the benchmarks.
var benchParagraphs = []int{1000, 10000, 100000}

// BenchmarkTypeFrame types a character in the middle of a document and
// draws the frame that shows it, as typing does.
func BenchmarkTypeFrame(b *testing.B) {
	for _, n := range benchParagraphs {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			doc := NewDocument(longText(n))
			tt := benchTester(doc)
			mid := doc.Text().Len() / 2
			doc.SetSelection(mid, mid)
			tt.Frame()
			b.ReportAllocs()
			for b.Loop() {
				tt.Type("x")
			}
		})
	}
}

// BenchmarkReplace replaces a rune in the middle of a document's text,
// the edit a keystroke makes, without drawing.
func BenchmarkReplace(b *testing.B) {
	for _, n := range benchParagraphs {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			t := longText(n)
			mid := t.Len() / 2
			b.ReportAllocs()
			for b.Loop() {
				t = t.ReplaceString(mid, mid+1, "y", Attributes{Weight: 700})
			}
		})
	}
}

// BenchmarkFormat makes a thousand runes bold in the middle of a document.
func BenchmarkFormat(b *testing.B) {
	for _, n := range benchParagraphs {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			t := longText(n)
			mid := t.Len() / 2
			on := false
			b.ReportAllocs()
			for b.Loop() {
				on = !on
				t = t.Format(mid, mid+1000, func(a *Attributes) { a.Italic = on })
			}
		})
	}
}

// BenchmarkScrollFrame scrolls a long document by a wheel's step a frame.
func BenchmarkScrollFrame(b *testing.B) {
	doc := NewDocument(longText(100000))
	tt := benchTester(doc)
	tt.Frame()
	b.ReportAllocs()
	for b.Loop() {
		tt.Scroll(ui.Point{X: 500, Y: 400}, 0, 120)
	}
}

// shortParagraphs returns n short paragraphs, as a note's lines or a
// list's items are, many to a chunk of the text: their words run plain,
// bold and plain, with a multi-byte rune in each.
func shortParagraphs(n int) Text {
	paras := make([]Paragraph, n)
	for i := range paras {
		paras[i] = Paragraph{Runs: []Run{
			{Text: fmt.Sprintf("Line %d — ", i)},
			{Text: "bold", Attributes: Attributes{Weight: 700}},
			{Text: "."},
		}}
	}
	return TextOf(paras...)
}

// benchShort are the sizes of the documents of short paragraphs.
var benchShort = []int{100, 300, 1000, 3000}

// BenchmarkParagraphs walks the paragraphs of a document of short ones,
// as saving or searching it does.
func BenchmarkParagraphs(b *testing.B) {
	for _, n := range benchShort {
		t := shortParagraphs(n)
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				for range t.Paragraphs() {
				}
			}
		})
	}
}

// BenchmarkRuns walks the runs of the whole of a document of short
// paragraphs, as copying it does.
func BenchmarkRuns(b *testing.B) {
	for _, n := range benchShort {
		t := shortParagraphs(n)
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				for range t.Runs(0, t.Len()) {
				}
			}
		})
	}
}

// tableText returns a table of n rows of three cells, or the same text as
// plain paragraphs.
func tableText(n int, table bool) Text {
	head := ParagraphStyle{Row: HeaderRow, Columns: "r--"}
	if !table {
		head = ParagraphStyle{}
	}
	paras := []Paragraph{{Style: head, Runs: []Run{{Text: "Time\tTalk\tNotes"}}}}
	for i := range n {
		st := ParagraphStyle{Row: BodyRow, Columns: "r--"}
		if !table {
			st = ParagraphStyle{}
		}
		paras = append(paras, Paragraph{Style: st, Runs: []Run{{Text: fmt.Sprintf("%d:%02d\tTalk number %d\tNotes on the talk, long enough to wrap in its column of the table", 9+i/60%12, i%60, i)}}})
	}
	return TextOf(paras...)
}

// BenchmarkTypeInTable types a character in the middle of a table and
// draws the frame that shows it, against the same text as paragraphs.
func BenchmarkTypeInTable(b *testing.B) {
	for _, n := range []int{20, 200, 2000} {
		for _, table := range []bool{false, true} {
			b.Run(fmt.Sprintf("rows=%d/table=%v", n, table), func(b *testing.B) {
				doc := NewDocument(tableText(n, table))
				tt := benchTester(doc)
				// A row its table's columns are measured from (measuredRows),
				// as typing grows its cell without end.
				mid := doc.Text().paraStart(min(n/2, 10)) + 3
				doc.SetSelection(mid, mid)
				tt.Frame()
				b.ReportAllocs()
				for b.Loop() {
					tt.Type("x")
				}
			})
		}
	}
}

// readsAsRuns returns a paragraph with every mark Markdown writes.
func readsAsRuns() []Run {
	bold := Attributes{Weight: 700}
	italic := Attributes{Italic: true}
	underlined := Attributes{Underline: true}
	strike := Attributes{Strikethrough: true}
	code := Attributes{Code: true}
	linked := Attributes{Link: "https://example.com"}
	attachment := &Attachment{Name: "a cat", URL: "cat.png"}
	var runs []Run
	for range 32 {
		runs = append(runs,
			Run{Text: "a é "},
			Run{Text: "bold", Attributes: bold},
			Run{Text: " "},
			Run{Text: "italic", Attributes: italic},
			Run{Text: " "},
			Run{Text: "under", Attributes: underlined},
			Run{Text: " "},
			Run{Text: "strike", Attributes: strike},
			Run{Text: " "},
			Run{Text: "code", Attributes: code},
			Run{Text: " "},
			Run{Text: "link", Attributes: linked},
			Run{Text: " "},
			Run{Text: string(ObjectReplacement), Attributes: Attributes{Attachment: attachment}},
			Run{Text: " "},
		)
	}
	runs = append(runs, Run{Text: "  "})
	return runs
}

// BenchmarkReadsAs measures reading a written paragraph back, which
// compares every rune and its marks.
func BenchmarkReadsAs(bench *testing.B) {
	runs := readsAsRuns()
	var builder strings.Builder
	writeMarkdownRuns(&builder, runs, inLine)
	markdown := builder.String()
	if !readsAs(markdown, runs) {
		bench.Fatal("Markdown does not read back")
	}
	bench.ReportAllocs()
	for bench.Loop() {
		if !readsAs(markdown, runs) {
			bench.Fatal("Markdown does not read back")
		}
	}
}

// benchMarkdown returns a Markdown document of roughly n blocks: headings,
// formatted paragraphs, lists, nested quotes, code blocks and tables.
func benchMarkdown(n int) string {
	var b strings.Builder
	for i := range n {
		switch i % 10 {
		case 0:
			fmt.Fprintf(&b, "## Section %d\n\n", i)
		case 3:
			fmt.Fprintf(&b, "- Item %d with **bold**, *italic*, `code` and [link](https://example.com/%d)\n\n", i, i)
		case 5:
			fmt.Fprintf(&b, "> > Quoted paragraph %d with ~~strike~~ and <u>underline</u>.\n\n", i)
		case 7:
			fmt.Fprintf(&b, "```go\nfunc f%d() int { return %d }\n```\n\n", i, i)
		case 9:
			fmt.Fprintf(&b, "| Col A | Col B |\n|---|---|\n| %d | **val %d** |\n\n", i, i)
		default:
			fmt.Fprintf(&b, "Paragraph %d has **bold words**, an *italic one*, `inline code` and [a link](https://example.com/%d) in a line long enough to wrap.\n\n", i, i)
		}
	}
	return b.String()
}

// BenchmarkParseMarkdown parses Markdown documents of varying sizes into Text.
func BenchmarkParseMarkdown(b *testing.B) {
	for _, n := range []int{100, 1000, 10000} {
		src := benchMarkdown(n)
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.SetBytes(int64(len(src)))
			b.ReportAllocs()
			for b.Loop() {
				if ParseMarkdown(src).Len() == 0 {
					b.Fatal("empty")
				}
			}
		})
	}
}

// benchTester shows an editor of doc in a window of 1000×800, with the
// focus.
func benchTester(doc *Document) *ui.Tester {
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { Editor(doc) })
	}, 1000, 800)
	tt.Focus("Rich text")
	return tt
}

// BenchmarkCopySelection includes slicing the selection and preparing
// all three clipboard representations, without system clipboard I/O.
func BenchmarkCopySelection(b *testing.B) {
	for _, n := range []int{1, 100, 1000} {
		doc := longText(n)
		b.Run(fmt.Sprintf("Styled/%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				clipboardData(doc.Slice(0, doc.Len()))
			}
		})
	}
}

// BenchmarkTextOf builds a document from styled paragraphs, as a
// paste from HTML does, and from a single run of plain pasted text.
func BenchmarkTextOf(b *testing.B) {
	for _, n := range []int{1, 100, 10000} {
		paras := make([]Paragraph, n)
		for i := range paras {
			paras[i].Runs = []Run{{Text: "项目 ", Attributes: Attributes{Weight: 700}}, {Text: fmt.Sprintf("%d is ready for review.", i)}}
		}
		plain := TextOf(paras...).String()
		b.Run(fmt.Sprintf("Styled/%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				TextOf(paras...)
			}
		})
		b.Run(fmt.Sprintf("Plain/%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				NewText(plain)
			}
		})
	}
}

// BenchmarkPasteParagraphs measures inserting clipboard text into an
// existing paragraph, without clipboard I/O or layout.
func BenchmarkPasteParagraphs(b *testing.B) {
	doc := NewText("[]")
	for _, n := range []int{1, 10000} {
		s := strings.Repeat("项目 123\n", n-1) + "end"
		rich := NewText(s)
		b.Run(fmt.Sprintf("Plain/%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				doc.ReplaceString(1, 1, s, Attributes{})
			}
		})
		b.Run(fmt.Sprintf("Rich/%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				doc.Replace(1, 1, rich)
			}
		})
	}
}

// styledParagraph returns a text of one paragraph of n alternating styled
// runs of one rune each.
func styledParagraph(n int) Text {
	bold := Attributes{Weight: 700}
	italic := Attributes{Italic: true}
	runs := make([]Run, n)
	for i := range runs {
		if i%2 == 0 {
			runs[i] = Run{Text: "a", Attributes: bold}
		} else {
			runs[i] = Run{Text: "b", Attributes: italic}
		}
	}
	return TextOf(Paragraph{Runs: runs})
}

// BenchmarkLongParagraphStyledEdit replaces a rune in the middle of a
// single paragraph of 50,000 styled runs.
func BenchmarkLongParagraphStyledEdit(b *testing.B) {
	base := styledParagraph(50_000)
	mid := base.Len() / 2
	b.ReportAllocs()
	for b.Loop() {
		t := base.ReplaceString(mid, mid+1, "x", Attributes{})
		if t.Len() != base.Len() {
			b.Fatalf("len %d, want %d", t.Len(), base.Len())
		}
	}
}

// BenchmarkAttributesAt looks up the attributes of a rune in the middle of
// a single paragraph of 50,000 styled runs.
func BenchmarkAttributesAt(b *testing.B) {
	t := styledParagraph(50_000)
	mid := t.Len() / 2
	b.ReportAllocs()
	var got Attributes
	for b.Loop() {
		got = t.AttributesAt(mid)
	}
	if got == (Attributes{}) {
		b.Fatal("empty attributes")
	}
}
