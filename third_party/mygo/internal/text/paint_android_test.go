package text

import "testing"

// countingPaint is Android's engine drawing glyphs without the host, and
// counting them.
type countingPaint struct {
	*paintEngine
	drawn int
}

func (e *countingPaint) glyph(*Font, uint32, float32, float32, Shade, bool) bitmap {
	e.drawn++
	return bitmap{w: 8, h: 8, pix: make([]byte, 64)}
}

// Text moving sideways within a pixel, as a page pushed in moves, draws a
// glyph the host drew once, at a whole pixel as a TextView draws it.
func TestPaintGlyphsAtWholePixels(t *testing.T) {
	s := newSystem()
	e := &countingPaint{paintEngine: newEngine().(*paintEngine)}
	s.eng = e
	f := &Font{Size: 16}
	for _, x := range []float32{10, 10.25, 10.5, 10.75} {
		s.Glyph(f, 1, 3, x, 0, false, true)
	}
	if e.drawn != 1 {
		t.Errorf("the host drew a glyph %d times within a pixel", e.drawn)
	}
}
