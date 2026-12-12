package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/scene"
)

// firstGlyphAlpha returns the alpha of the first glyph the last frame
// painted.
func firstGlyphAlpha(tt *Tester) uint8 {
	s := tt.scene()
	for _, op := range s.Ops {
		if op.Kind == scene.OpGlyphs && op.End > op.Start {
			return s.Glyphs[op.Start].Color.A
		}
	}
	return 0
}

// A content transition's frames only paint: the text rolls on without a
// binding running, a node measured or a text shaped, and once it is over
// no more frames are asked for.
func TestContentTransitionOnlyPaints(t *testing.T) {
	value := NewSignal("1")
	tt := NewTester(func() {
		Text(value).ContentTransition(ContentTransition{Numeric: true, Animation: lin100})
	}, 200, 60)
	value.Set("2")
	tt.Frame()
	if !tt.Animating() || !tt.FrameRequested() {
		t.Fatal("the change asks for no frames")
	}
	before, stats := firstGlyphAlpha(tt), tt.Stats()
	tt.Advance(50 * time.Millisecond)
	d := diff(tt.Stats(), stats)
	if d.Bindings != 0 || d.Measured != 0 || d.Shaped != 0 || d.Painted == 0 {
		t.Errorf("rolling ran %d bindings, measured %d, shaped %d, painted %d", d.Bindings, d.Measured, d.Shaped, d.Painted)
	}
	if !tt.Animating() {
		t.Error("halfway, it asks for no more frames")
	}
	if after := firstGlyphAlpha(tt); after == before {
		t.Error("repainted, the text did not move on")
	}
	tt.Advance(100 * time.Millisecond)
	rest(tt)
	if tt.Animating() || tt.FrameRequested() {
		t.Error("over, it asks for more frames")
	}
}
