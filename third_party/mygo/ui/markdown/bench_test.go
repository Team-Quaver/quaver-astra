package markdown

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func llm(b *testing.B) string {
	data, err := os.ReadFile("parser/testdata/llm.md")
	if err != nil {
		b.Fatal(err)
	}
	return string(data)
}

var scroller = style.Of(style.Width(style.Fill), style.Height(style.Fill), style.Overflow(style.Scroll))

// BenchmarkViewSteady draws frames of the 50 KB answer shown whole, in a
// window of 800 by 1000, as nothing changes.
func BenchmarkViewSteady(b *testing.B) {
	src := llm(b)
	tt := ui.NewTester(func() {
		ui.Column().Style(scroller).Children(func() { View(src, nil) })
	}, 800, 1000)
	b.ReportAllocs()
	for b.Loop() {
		tt.Frame()
	}
}

// BenchmarkViewStream draws the frames of the 50 KB answer streaming in,
// 16 bytes a frame, as a chat follows a reply's end; it reports the time
// of a frame with its token.
func BenchmarkViewStream(b *testing.B) {
	src := llm(b)
	o := &Options{Reveal: &Reveal{Unit: AtOnce}}
	text := ui.NewSignal(src[:16])
	n := 16
	tt := ui.NewTester(func() {
		ui.Column().Style(scroller).Children(func() { Stream(text, false, o) })
	}, 800, 1000)
	b.ReportAllocs()
	for b.Loop() {
		n += 16
		if n > len(src) {
			n = 16
		}
		text.Set(src[:n])
		tt.Frame()
	}
}

// BenchmarkViewStreamTable appends one row per frame. The table grows
// by 40 rows before starting over, keeping the workload bounded.
func BenchmarkViewStreamTable(b *testing.B) {
	const head = "| ID | Service | Status | Latency | Region |\n|---|---|---|---|---|\n"
	const row = "| 1234 | orders-api | healthy | 24 ms | east |\n"
	const batch = 40
	for _, n := range []int{10, 500, 700} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			src := head + strings.Repeat(row, n+batch)
			start := len(head) + n*len(row)
			text := ui.NewSignal(src[:start])
			o := &Options{Reveal: &Reveal{Unit: AtOnce}}
			tt := ui.NewTester(func() {
				ui.Column().Style(scroller).Children(func() { Stream(text, false, o) })
			}, 800, 650)
			tt.Frame()
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				if i == batch {
					b.StopTimer()
					text.Set(src[:start])
					tt.Frame()
					i = 0
					b.StartTimer()
				}
				text.Set(src[:start+(i+1)*len(row)])
				tt.Frame()
			}
		})
	}
}
