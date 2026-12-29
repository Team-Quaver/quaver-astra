package gpu

import (
	"image"
	"math/rand"
	"testing"

	"github.com/egoist/mygo/internal/raster"
	"github.com/egoist/mygo/internal/scene"
)

// TestScrollingMaskedClipReusesMask verifies that a masked clip stack moving
// by integer pixel offsets (such as a rounded card with nested rounded clips
// scrolling across a viewport) rasterizes its mask once and reuses it across
// subsequent frames by shifting the mask origin.
func TestScrollingMaskedClipReusesMask(t *testing.T) {
	b := Builder{NoCull: true, NoFold: true}
	defer b.Release()

	buildAt := func(y float32) (ver uint64, clipRect [4]float32) {
		ops := []scene.Op{
			// Stationary integer viewport clip (hardware scissor).
			{Kind: scene.OpPushClip, Rect: scene.Rect{X: 0, Y: 100, W: 400, H: 600}},
			// Scrolling rounded card.
			{Kind: scene.OpPushClip, Rect: scene.Rect{X: 20, Y: y, W: 360, H: 200}, Radii: [4]float32{28, 28, 28, 28}},
			// Nested rounded clip touching card corner bounds.
			{Kind: scene.OpPushClip, Rect: scene.Rect{X: 36, Y: y + 16, W: 100, H: 120}, Radii: [4]float32{48, 48, 16, 16}},
			{Kind: scene.OpFill, Rect: scene.Rect{X: 36, Y: y + 16, W: 100, H: 120}, Color: scene.Color{R: 255, A: 255}},
			{Kind: scene.OpPopClip},
			{Kind: scene.OpPopClip},
			{Kind: scene.OpPopClip},
		}
		var maskImg *scene.Image
		b.Build(&scene.Scene{Width: 400, Height: 800, Ops: ops}, func(img *scene.Image) uintptr {
			maskImg = img
			return uintptr(img.ID())
		})
		if maskImg == nil {
			t.Fatalf("y=%v: expected a clip mask", y)
		}
		if len(b.Instances) != 1 {
			t.Fatalf("y=%v: got %d instances, want 1", y, len(b.Instances))
		}
		return maskImg.Version(), b.Instances[0].Clip
	}

	// Start partially clipped at the bottom of the viewport (y=620, viewport ends at 700),
	// then scroll up through the viewport to near the top edge (y=90).
	v0, r0 := buildAt(620)
	for _, y := range []float32{580, 513, 400, 260, 120, 90} {
		v, r := buildAt(y)
		if v != v0 {
			t.Fatalf("y=%v: clip mask re-rasterized (version %d -> %d)", y, v0, v)
		}
		wantY := r0[1] + (y - 620)
		if r[0] != r0[0] || r[1] != wantY || r[2] != r0[2] || r[3] != r0[3] {
			t.Fatalf("y=%v: mask rect %v, want [%v %v %v %v]", y, r, r0[0], wantY, r0[2], r0[3])
		}
	}
}

// TestScrollingMaskedClipCoverage scrolls rounded cards holding rounded
// clips, at fractional positions, with continuous corners, and with the
// inner clip transformed, by whole pixels: inside the viewport, each
// frame's mask, reused or not, holds exactly the coverage of every clip
// rasterized anew where it is.
func TestScrollingMaskedClipCoverage(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	reused := 0
	for trial := range 60 {
		var b Builder
		b.NoCull, b.NoFold = true, true
		frac := float32(rng.Intn(4)) / 4
		if trial%3 == 0 {
			frac = float32(rng.Intn(1000)) / 1000
		}
		cont := rng.Intn(2) == 0
		r1 := float32(4 + rng.Intn(40))
		r2 := [4]float32{float32(rng.Intn(50)), float32(rng.Intn(50)), float32(rng.Intn(20)), float32(rng.Intn(20))}
		x := float32(10+rng.Intn(30)) + frac
		cw, ch := float32(200+rng.Intn(150)), float32(150+rng.Intn(150))
		var tr scene.Affine
		if trial%5 == 1 {
			tr = scene.Matrix(0.9, 0.2, -0.2, 0.9, 0, 0)
		}
		y := float32(650) + frac
		var last uint64
		for step := range 12 {
			inner := scene.Rect{X: x + 16.5, Y: y + 16.25, W: 100, H: 120}
			ops := []scene.Op{
				{Kind: scene.OpPushClip, Rect: scene.Rect{X: 0, Y: 100, W: 400, H: 600}},
				{Kind: scene.OpPushClip, Rect: scene.Rect{X: x, Y: y, W: cw, H: ch}, Radii: scene.Uniform(r1), Continuous: cont},
				{Kind: scene.OpPushClip, Rect: inner, Radii: r2, Continuous: cont},
				{Kind: scene.OpFill, Rect: inner, Color: scene.Color{R: 255, A: 255}},
				{Kind: scene.OpPopClip}, {Kind: scene.OpPopClip}, {Kind: scene.OpPopClip},
			}
			if tr.Set {
				m := tr
				m.X, m.Y = x+16, y+16
				ops[2].Rect, ops[2].Transform = scene.Rect{W: 100, H: 120}, m
				ops[3].Rect, ops[3].Transform = ops[2].Rect, m
			}
			y -= float32(1 + rng.Intn(80))
			var mask *scene.Image
			b.Build(&scene.Scene{Width: 400, Height: 800, Ops: ops}, func(img *scene.Image) uintptr {
				mask = img
				return uintptr(img.ID())
			})
			if mask == nil || len(b.Instances) != 1 || b.Instances[0].Transform1[3] != 1 {
				continue
			}
			if step > 0 && mask.Version() == last {
				reused++
			}
			last = mask.Version()
			c := b.Instances[0].Clip
			area := image.Rect(int(c[0]), int(c[1]), int(c[0]+c[2]), int(c[1]+c[3]))
			shapes := make([]scene.ClipShape, 3)
			for i := range shapes {
				shapes[i] = scene.ClipShapeOf(&ops[i], nil, nil)
			}
			in := image.Rect(0, 100, 400, 700).Intersect(area)
			want := raster.ClipMask(nil, shapes, in)
			for py := in.Min.Y; py < in.Max.Y; py++ {
				for px := in.Min.X; px < in.Max.X; px++ {
					got := mask.Pix[((py-area.Min.Y)*mask.W+px-area.Min.X)*4:][:4]
					w := want.Pix[((py-in.Min.Y)*want.W+px-in.Min.X)*4:][:4]
					if [4]byte(got) != [4]byte(w) {
						t.Fatalf("trial %d, step %d: pixel %d,%d covered %v, want %v", trial, step, px, py, got, w)
					}
				}
			}
		}
		b.Release()
	}
	if reused == 0 {
		t.Error("no mask was reused")
	}
}

func BenchmarkBuildScrollingMaskedClip(b *testing.B) {
	var builder Builder
	builder.NoCull = true
	builder.NoFold = true
	defer builder.Release()

	s := &scene.Scene{Width: 1320, Height: 2868}
	ops := make([]scene.Op, 7)
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		y := float32(300 + (i%60)*17)
		ops[0] = scene.Op{Kind: scene.OpPushClip, Rect: scene.Rect{X: 0, Y: 186, W: 1320, H: 2580}}
		ops[1] = scene.Op{Kind: scene.OpPushClip, Rect: scene.Rect{X: 72, Y: y, W: 1176, H: 600}, Radii: [4]float32{84, 84, 84, 84}}
		ops[2] = scene.Op{Kind: scene.OpPushClip, Rect: scene.Rect{X: 120, Y: y + 48, W: 400, H: 480}, Radii: [4]float32{156, 156, 48, 48}}
		ops[3] = scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: 120, Y: y + 48, W: 400, H: 480}, Color: scene.Color{R: 255, A: 255}}
		ops[4] = scene.Op{Kind: scene.OpPopClip}
		ops[5] = scene.Op{Kind: scene.OpPopClip}
		ops[6] = scene.Op{Kind: scene.OpPopClip}
		s.Ops = ops
		builder.Build(s, func(img *scene.Image) uintptr { return uintptr(img.ID()) })
	}
}
