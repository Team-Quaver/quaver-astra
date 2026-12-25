package gpu

import (
	"testing"

	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/scene"
)

// TestPanesBatches checks the batches of a window of two panes, as #4134
// measured one: the labels of a scrolled list's rows, in clips reaching out
// of the list's, draw within the frame's scissor rectangle, each layer of
// a composer's shadow in four strips around it, not eight, and the whole
// in well under 100 draw calls (a driver of Adreno GPUs takes some 65 MB
// more from its 100th draw call in a pass on).
func TestPanesBatches(t *testing.T) {
	s := gputest.PanesScene()
	frame := Scissor{Right: int32(s.Width), Bottom: int32(s.Height)}
	for _, classes := range []bool{true, false} {
		b := Builder{Classes: classes}
		b.Build(s, func(*scene.Image) uintptr { return 1 })
		shadows := 0
		for _, bt := range b.Batches {
			for _, in := range b.Instances[bt.Start : bt.Start+bt.Count] {
				switch in.Params[0] {
				case 1:
					shadows++
				case 2:
					if bt.Scissor != frame {
						t.Errorf("classes %v: a glyph at %v drew within %v", classes, in.Rect, bt.Scissor)
					}
				}
			}
		}
		if shadows != 4*4 {
			t.Errorf("classes %v: 4 shadows drew %d strips, want 16", classes, shadows)
		}
		if len(b.Batches) > 60 {
			t.Errorf("classes %v: %d instances in %d batches, want 60 at most", classes, len(b.Instances), len(b.Batches))
		}
		t.Logf("classes %v: %d instances in %d batches", classes, len(b.Instances), len(b.Batches))
		b.Release()
	}
}
