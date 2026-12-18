package text

import "testing"

// An exact line keeps its height when a run is in a taller font, as a
// fallback's, and keeps its baseline where the style's own font puts it;
// a minimum line grows to the taller font (#2016).
func TestExactLineHeight(t *testing.T) {
	ui := &Font{Size: 15, Ascent: 16.19, Descent: 3.76}
	tall := &Font{Size: 15, Ascent: 28.56, Descent: 8.94} // Noto Nastaliq Urdu
	text := []rune("ab")
	sl := shapedLine{end: 2, runs: []shapedRun{
		{font: ui, end: 1, glyphs: []Glyph{{Font: ui, Advance: 8, Cluster: 0}}},
		{font: tall, start: 1, end: 2, glyphs: []Glyph{{Font: tall, X: 8, Advance: 8, Cluster: 1}}},
	}}
	lay := func(style Style, spans []Span) Line {
		var y float32
		var buf []int
		return line(Params{Style: style}, text, sl, 0, false, metricsOf(ui, style), &y, nil, &buf, spans)
	}
	near := func(a, b float32) bool { return a-b < 1e-3 && b-a < 1e-3 }

	exact := Style{Size: 15, LineHeight: 20.0 / 15, ExactLineHeight: true}
	l := lay(exact, nil)
	if !near(l.Height, 20) {
		t.Errorf("an exact line 20 high with a taller fallback is %v high", l.Height)
	}
	if want := (20-16.19-3.76)/2 + 16.19; !near(l.Baseline, float32(want)) {
		t.Errorf("exact line's baseline at %v, want %v from the style's font", l.Baseline, want)
	}

	// Smaller than the style's font's ascent and descent: still its own
	// height, as CSS's line-height, the font's box centred on it (its ink
	// reaches past the line by half the difference on each side).
	small := Style{Size: 15, LineHeight: 1, ExactLineHeight: true}
	l = lay(small, nil)
	if !near(l.Height, 15) {
		t.Errorf("an exact line 15 high in a font 19.95 high is %v high", l.Height)
	}
	if want := (15-16.19-3.76)/2 + 16.19; !near(l.Baseline, float32(want)) {
		t.Errorf("tight exact line's baseline at %v, want %v", l.Baseline, want)
	}

	// An inline object still grows an exact line, by what it adds.
	obj := []Span{{End: 1}, {End: 2, ObjectWidth: 8, ObjectHeight: 26.19}}
	if l := lay(exact, obj); !near(l.Height, 30) {
		t.Errorf("an exact line 20 high with an object 10 above the ascent is %v high, want 30", l.Height)
	}

	// On a tight exact line an object stands inside the line, growing it
	// by what it reaches past the part of the font's box the line holds;
	// one within that part leaves it 15 high.
	for _, c := range []struct{ object, height float32 }{{26.19, 26.19 + 1.285}, {14, 14 + 1.285}, {10, 15}} {
		obj := []Span{{End: 1}, {End: 2, ObjectWidth: 8, ObjectHeight: c.object}}
		l := lay(small, obj)
		if !near(l.Height, c.height) {
			t.Errorf("a tight exact line with an object %v high is %v high, want %v", c.object, l.Height, c.height)
		}
		if top := l.Baseline - c.object; top < l.Y-1e-3 {
			t.Errorf("an object %v high on a tight exact line starts at %v, above the line at %v", c.object, top, l.Y)
		}
	}

	minimum := Style{Size: 15, LineHeight: 20.0 / 15}
	if l := lay(minimum, nil); !near(l.Height, 37.5) {
		t.Errorf("a minimum line 20 high with a 37.5 fallback is %v high", l.Height)
	}
}
