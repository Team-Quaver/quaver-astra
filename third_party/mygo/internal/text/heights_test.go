package text

import (
	"runtime"
	"testing"
)

// TestHeights gives a font's cap height and x-height from the system's
// text engine: between its baseline and its ascent, the x below the
// capitals, and the font's own rather than the estimates where the engine
// knows them.
func TestHeights(t *testing.T) {
	s := Shared()
	style := Style{Size: 20}
	capHeight, xHeight := s.Heights(style)
	ascent, _, _ := s.Metrics(style)
	if xHeight <= 0 || xHeight >= capHeight || capHeight >= ascent {
		t.Errorf("x-height %v and cap height %v are not 0 < x < cap < ascent %v", xHeight, capHeight, ascent)
	}
	if _, stub := s.eng.(*stubEngine); stub || runtime.GOOS == "android" || runtime.GOOS == "js" {
		return
	}
	if f := s.font(style); f == nil || f.CapHeight <= 0 || f.XHeight <= 0 {
		t.Errorf("the engine gives no heights of the system's font: %+v", f)
	}
}

// TestHeightsEstimated estimates the heights a font doesn't give, as a
// typical Latin font's, and keeps those it gives.
func TestHeightsEstimated(t *testing.T) {
	style := Style{Size: 20}
	for _, f := range []*Font{nil, {Size: 20, Ascent: 16, Descent: 4}} {
		if c, x := fontHeights(f, style); c != 14 || x != 10 {
			t.Errorf("estimated heights of %+v are %v and %v, want 14 and 10", f, c, x)
		}
	}
	f := &Font{Size: 20, Ascent: 19, Descent: 5, CapHeight: 14.5, XHeight: 10.5}
	if c, x := fontHeights(f, style); c != 14.5 || x != 10.5 {
		t.Errorf("heights of %+v are %v and %v", f, c, x)
	}
}
