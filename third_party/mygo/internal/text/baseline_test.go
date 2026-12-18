package text

import "testing"

// A baseline moved by whole pixels, which are not exact in DIPs at most
// scales, moves by as many pixels, from the middle of one too.
func TestBaselineMovedByWholePixels(t *testing.T) {
	s := newSystem()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range []engine{s.engine(), &stubEngine{}} {
		for _, scale := range []float32{1, 1.25, 1.5, 1.75, 2, 3} {
			for quarters := range 400 {
				y := float32(quarters) / 4
				for px := range 64 {
					moved := y - float32(px)/scale
					if got, want := e.baseline(moved*scale), e.baseline(y*scale)-float32(px); got != want {
						t.Fatalf("%T at scale %v: baseline %v moved up by %d pixels is at %v, want %v", e, scale, y, px, got, want)
					}
				}
			}
		}
	}
}
