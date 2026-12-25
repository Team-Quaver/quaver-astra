package text

import (
	"strconv"
	"testing"
)

// BenchmarkVisualStopsLongLine computes the visual caret stops of one very
// long line, as opening a minified or generated file does. Fixed advances
// keep the fixture independent of installed fonts; shaping and setup are not
// timed, and the stops cache is dropped every iteration, as an edit does.
func BenchmarkVisualStopsLongLine(b *testing.B) {
	const runes = 200_000
	l := &Layout{Runes: make([]rune, runes), Lines: []Line{{Start: 0, End: runes, Width: runes * 8, Height: 20}}}
	for i := range l.Runes {
		l.Runes[i] = 'a'
	}
	line := &l.Lines[0]
	line.Glyphs = make([]Glyph, runes)
	for i := range line.Glyphs {
		line.Glyphs[i] = Glyph{X: float32(i) * 8, Advance: 8, Cluster: i, Runes: 1}
	}
	b.ReportAllocs()
	for b.Loop() {
		if line.caret != nil {
			line.caret.stops = nil
		}
		stops := l.visualStops(0)
		if len(stops) != 2*runes {
			b.Fatalf("got %d stops, want %d", len(stops), 2*runes)
		}
	}
}

// BenchmarkCaretSearch measures warm hit testing and visual navigation,
// with the shaped stop table already built.
func BenchmarkCaretSearch(b *testing.B) {
	for _, n := range []int{8, 32, 8192} {
		l := &Layout{Runes: make([]rune, n), Lines: []Line{{Start: 0, End: n, Width: float32(n * 8), Height: 20}}}
		line := &l.Lines[0]
		line.Glyphs = make([]Glyph, n)
		for i := range n {
			l.Runes[i] = 'a'
			line.Glyphs[i] = Glyph{X: float32(i * 8), Advance: 8, Cluster: i, Runes: 1}
		}
		l.visualStops(0)
		p := CaretPosition{Index: n / 2}
		b.Run(strconv.Itoa(n)+"/Hit", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				l.PositionAt(float32(n/2*8), 10)
			}
		})
		b.Run(strconv.Itoa(n)+"/Move", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				l.MoveCaret(p, 1)
			}
		})
	}
}
