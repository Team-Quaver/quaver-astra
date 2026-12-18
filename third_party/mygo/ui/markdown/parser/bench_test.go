package parser

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

func llm(b *testing.B) string {
	data, err := os.ReadFile("testdata/llm.md")
	if err != nil {
		b.Fatal(err)
	}
	return string(data)
}

// inlinesAll parses the inlines of every block, as showing them does.
func inlinesAll(d *Document) {
	for i := range d.Len() {
		d.Inlines(i)
	}
}

// BenchmarkParse parses the 50 KB answer whole, inlines included.
func BenchmarkParse(b *testing.B) {
	src := llm(b)
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	for b.Loop() {
		inlinesAll(Parse(src))
	}
}

// BenchmarkParseTable parses a GFM table with eight columns and a
// thousand body rows, including their inline content.
func BenchmarkParseTable(b *testing.B) {
	src := "|" + strings.Repeat(" Column |", 8) + "\n" +
		"|" + strings.Repeat(" --- |", 8) + "\n" +
		strings.Repeat("|"+strings.Repeat(" Cell |", 8)+"\n", 1000)
	b.SetBytes(int64(len(src)))
	b.ReportAllocs()
	for b.Loop() {
		inlinesAll(Parse(src))
	}
}

// BenchmarkPathological parses the inputs of TestLinearTime, which
// counts the parser's steps; this times them.
func BenchmarkPathological(b *testing.B) {
	srcs := make([]string, len(pathological))
	for i, c := range pathological {
		srcs[i] = c.src(5000)
	}
	b.ReportAllocs()
	for b.Loop() {
		for i, c := range pathological {
			d := New(c.ext)
			d.Set(srcs[i])
			inlinesAll(d)
		}
	}
}

// benchStream streams the answer in chunks of n bytes, with healing, the
// inlines of the tail parsed after each, as a frame shows them; it
// reports the time per chunk.
func benchStream(b *testing.B, n int) {
	src := llm(b)
	b.ReportAllocs()
	chunks := 0
	for b.Loop() {
		d := New(Default)
		d.SetStreaming(true)
		for i := 0; i < len(src); i += n {
			d.Append(src[i:min(i+n, len(src))])
			inlinesAll(d)
			chunks++
		}
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(chunks), "ns/chunk")
}

func BenchmarkStream4(b *testing.B)  { benchStream(b, 4) }
func BenchmarkStream64(b *testing.B) { benchStream(b, 64) }

// BenchmarkEdit types a character in the middle of the answer and takes
// it back, as an editor's preview.
func BenchmarkEdit(b *testing.B) {
	src := llm(b)
	d := Parse(src)
	inlinesAll(d)
	mid := len(src) / 2
	for mid < len(src) && src[mid] != ' ' {
		mid++
	}
	b.ReportAllocs()
	for b.Loop() {
		d.Edit(mid, mid, "x")
		inlinesAll(d)
		d.Edit(mid, mid+1, "")
		inlinesAll(d)
	}
}

// BenchmarkEditTable changes one cell in a live preview. The table
// reparses as a block, but the other cells keep their inline content.
func BenchmarkEditTable(b *testing.B) {
	for _, rows := range []int{10, 100, 1000} {
		b.Run(strconv.Itoa(rows), func(b *testing.B) {
			const header = "| Name | Value | Type | Status |\n| --- | --- | --- | --- |\n"
			const row = "| Item | 123 | **number** | active |\n"
			d := Parse(header + strings.Repeat(row, rows))
			inlinesAll(d)
			at := len(header) + rows/2*len(row) + strings.Index(row, "123")
			b.ReportAllocs()
			for b.Loop() {
				d.Edit(at, at+1, "4")
				inlinesAll(d)
				d.Edit(at, at+1, "1")
				inlinesAll(d)
			}
		})
	}
}
