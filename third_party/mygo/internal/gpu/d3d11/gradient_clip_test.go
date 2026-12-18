//go:build windows

package d3d11

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/scene"
)

func TestMovingGradientClipMatchesCPU(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const size = 96
	target, err := NewFrames(size, size)
	if err != nil {
		t.Skip("no Direct3D 11:", err)
	}
	defer target.Release()
	s := &scene.Scene{Width: size, Height: size, Clear: scene.Color{A: 255}, Ops: []scene.Op{
		{Kind: scene.OpPushClip, Rect: scene.Rect{X: 5, Y: 4, W: 83, H: 84}},
		{Kind: scene.OpPushClip, Rect: scene.Rect{X: 8.25, Y: 8.5, W: 64, H: 64},
			Paint: scene.PaintLinear, Gradient: [4]float32{16, 8.5, 16, 72.5}, Color2: scene.Color{A: 255}},
		{Kind: scene.OpFill, Rect: scene.Rect{W: size, H: size}, Color: scene.Color{R: 255, G: 255, B: 255, A: 255}},
		{Kind: scene.OpPopClip}, {Kind: scene.OpPopClip},
	}}
	pixels := make([]byte, size*size*4)
	for _, move := range []scene.Affine{
		scene.Translation(0.375, 0),
		scene.Translation(7.125, 0),
		scene.Translation(-6.5, 0.375),
	} {
		s.Ops[1].Transform = move
		if err := target.Draw(s); err != nil {
			t.Fatal(err)
		}
		if err := target.Read(pixels, size, size); err != nil {
			t.Fatal(err)
		}
		gputest.Compare(t, "moving-gradient-clip", pixels, size*4, s)
	}
}
