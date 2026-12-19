//go:build darwin && !ios

package metal

import (
	"testing"

	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/scene"
)

// A linear gradient clip moving across its gradient draws as the CPU
// renderer draws it, through the one-dimensional mask it keeps.
func TestMovingGradientClipMatchesCPU(t *testing.T) {
	r, err := newRenderer()
	if err != nil {
		unavailable(t, err)
	}
	defer r.Release()
	const size = 96
	s := &scene.Scene{Width: size, Height: size, Clear: scene.Color{A: 255}, Ops: []scene.Op{
		{Kind: scene.OpPushClip, Rect: scene.Rect{X: 5, Y: 4, W: 83, H: 84}},
		{Kind: scene.OpPushClip, Rect: scene.Rect{X: 8.25, Y: 8.5, W: 64, H: 64},
			Paint: scene.PaintLinear, Gradient: [4]float32{16, 8.5, 16, 72.5}, Color2: scene.Color{A: 255}},
		{Kind: scene.OpFill, Rect: scene.Rect{W: size, H: size}, Color: scene.Color{R: 255, G: 255, B: 255, A: 255}},
		{Kind: scene.OpPopClip}, {Kind: scene.OpPopClip},
	}}
	for _, move := range []scene.Affine{
		{},
		scene.Translation(0.375, 0),
		scene.Translation(7.125, 0),
		scene.Translation(-6.5, 0.375),
	} {
		s.Ops[1].Transform = move
		pix, err := r.renderOffscreen(s)
		if err != nil {
			t.Fatal(err)
		}
		gputest.Compare(t, "moving-gradient-clip", pix, size*4, s)
	}
}
