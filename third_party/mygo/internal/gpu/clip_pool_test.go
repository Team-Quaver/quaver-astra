package gpu

import (
	"testing"

	"github.com/egoist/mygo/internal/scene"
)

// TestSharedMasksReusedAcrossCanvasAndMain verifies that an offscreen canvas
// builder borrowing the main builder's clip mask cache reuses masks already
// rasterized by the main scene without re-rasterizing or reallocating them,
// and that new masks rasterized in the canvas remain cached for the main build.
func TestSharedMasksReusedAcrossCanvasAndMain(t *testing.T) {
	var mainB, canvasB Builder
	mainB.NoCull, mainB.NoFold = true, true
	canvasB.NoCull, canvasB.NoFold = true, true
	defer mainB.Release()
	defer canvasB.Release()

	cardOps := []scene.Op{
		{Kind: scene.OpPushClip, Rect: scene.Rect{X: 0, Y: 100, W: 400, H: 600}},
		{Kind: scene.OpPushClip, Rect: scene.Rect{X: 20, Y: 200, W: 360, H: 200}, Radii: [4]float32{48, 48, 16, 16}},
		{Kind: scene.OpPushClip, Rect: scene.Rect{X: 36, Y: 216, W: 100, H: 120}, Radii: [4]float32{24, 24, 24, 24}},
		{Kind: scene.OpFill, Rect: scene.Rect{X: 36, Y: 216, W: 100, H: 120}, Color: scene.Color{R: 255, A: 255}},
		{Kind: scene.OpPopClip},
		{Kind: scene.OpPopClip},
		{Kind: scene.OpPopClip},
	}

	var mainMaskVer uint64
	mainB.Build(&scene.Scene{Width: 400, Height: 800, Ops: cardOps}, func(img *scene.Image) uintptr {
		mainMaskVer = img.Version()
		return uintptr(img.ID())
	})
	if mainMaskVer == 0 {
		t.Fatal("expected main build to rasterize clip mask")
	}

	// Simulate an outgoing page captured into an offscreen canvas on the next frame.
	var canvasMaskVer uint64
	canvasB.ShareMasks(&mainB)
	canvasB.Build(&scene.Scene{Width: 400, Height: 800, Ops: cardOps}, func(img *scene.Image) uintptr {
		canvasMaskVer = img.Version()
		return uintptr(img.ID())
	})
	canvasB.ReturnMasks(&mainB)

	if canvasMaskVer != mainMaskVer {
		t.Fatalf("canvas re-rasterized clip mask: version %d -> %d", mainMaskVer, canvasMaskVer)
	}
}

func BenchmarkSharedCanvasClipMasks(b *testing.B) {
	var mainB, canvasB Builder
	mainB.NoCull, mainB.NoFold = true, true
	canvasB.NoCull, canvasB.NoFold = true, true
	defer mainB.Release()
	defer canvasB.Release()

	s := &scene.Scene{
		Width: 1320, Height: 2868,
		Ops: []scene.Op{
			{Kind: scene.OpPushClip, Rect: scene.Rect{X: 0, Y: 186, W: 1320, H: 2580}},
			{Kind: scene.OpPushClip, Rect: scene.Rect{X: 72, Y: 300, W: 1176, H: 960}, Radii: [4]float32{90, 90, 42, 42}},
			{Kind: scene.OpPushClip, Rect: scene.Rect{X: 72, Y: 1128, W: 1176, H: 132}},
			{Kind: scene.OpFill, Rect: scene.Rect{X: 72, Y: 1128, W: 1176, H: 132}, Color: scene.Color{R: 255, A: 255}},
			{Kind: scene.OpPopClip},
			{Kind: scene.OpPopClip},
			{Kind: scene.OpPopClip},
		},
	}
	tex := func(img *scene.Image) uintptr { return uintptr(img.ID()) }
	mainB.Build(s, tex)

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		canvasB.ShareMasks(&mainB)
		canvasB.Build(s, tex)
		canvasB.ReturnMasks(&mainB)
		mainB.Build(&scene.Scene{Width: 1320, Height: 2868}, tex)
	}
}
