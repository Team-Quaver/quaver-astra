package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

// streamingRow is a list of one row whose paragraph grows as tokens
// stream in, in a column as wide as the row (width), as a chat's reply.
func streamingRow(width style.Attr, text *Signal[string]) func() {
	return func() {
		List([]int{0}, self, func(int, ListRow) {
			Column().Style(width, style.MinWidth(0)).Children(func() {
				Text(text.Get).Style(style.FontSize(14), style.LineHeight(1.72)).Selectable()
			})
		}).Style(style.Width(style.Fill), style.Height(style.Fill))
	}
}

func streamedText(tokens int) string {
	var b strings.Builder
	b.WriteString("Start")
	for i := range tokens {
		fmt.Fprintf(&b, " token-%02d 中文片段", i)
	}
	return b.String()
}

// TestListRowTextLaidOutOnce: a row of a List is as wide as the list, so
// a change of the text in it lays the text out once, at that width, as
// before 1.0: not also at its widest and narrowest to size the row, which
// takes the list's width whatever its content's.
func TestListRowTextLaidOutOnce(t *testing.T) {
	for _, fill := range []bool{true, false} {
		w := style.Width(980)
		if fill {
			w = style.Width(style.Fill)
		}
		t.Run(fmt.Sprint("fill=", fill), func(t *testing.T) {
			base := streamedText(40)
			text := NewSignal(base)
			tt := NewTester(streamingRow(w, text), 1040, 667)
			defer tt.Close()
			for i := range 4 {
				made := tt.e.text.LayoutsMade()
				text.Set(fmt.Sprintf("%s #%02d", base, i))
				tt.Frame()
				if n := tt.e.text.LayoutsMade() - made; n != 1 {
					t.Errorf("append %d: the text was laid out %d times, want 1", i, n)
				}
			}
			r, ok := tt.Find(text.Peek())
			switch {
			case !ok:
				t.Fatal("the text is not shown")
			case fill && r.W < 1000, !fill && r.W != 980:
				t.Errorf("the text is %v wide", r.W)
			}
		})
	}
}

// BenchmarkListStreamingTail measures a change of a paragraph streaming
// into a List's row (#3159), with the text layouts it makes.
func BenchmarkListStreamingTail(b *testing.B) {
	for _, tc := range []struct {
		name  string
		width style.Attr
	}{{"WidthFill", style.Width(style.Fill)}, {"WidthFixed980", style.Width(980)}} {
		b.Run(tc.name, func(b *testing.B) {
			for _, tokens := range []int{20, 80, 160} {
				b.Run(fmt.Sprintf("N=%d", tokens), func(b *testing.B) {
					base := streamedText(tokens)
					text := NewSignal(base)
					tt := NewTester(streamingRow(tc.width, text), 1040, 667)
					b.Cleanup(tt.Close)
					var variants [64]string
					for i := range variants {
						variants[i] = fmt.Sprintf("%s #%02d", base, i)
					}
					made := tt.e.text.LayoutsMade()
					b.ReportAllocs()
					for i := 0; b.Loop(); i++ {
						text.Set(variants[i%len(variants)])
						tt.Frame()
					}
					b.ReportMetric(float64(tt.e.text.LayoutsMade()-made)/float64(b.N), "layouts/op")
				})
			}
		})
	}
}
