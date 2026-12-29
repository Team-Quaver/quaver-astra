package raster

import (
	"bytes"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/egoist/mygo/internal/scene"
)

func TestAxisRectCoverageMatchesDistance(t *testing.T) {
	rng := rand.New(rand.NewPCG(21, 33))
	partial := 0
	for i := range 240000 {
		f := func() float32 { return rng.Float32()*128 - 64 }
		r := scene.Rect{X: f(), Y: f(), W: float32(1+rng.IntN(1600)) / 64, H: float32(1+rng.IntN(1600)) / 64}
		sx, sy := 0.2+float32(rng.IntN(450))/128, 0.2+float32(rng.IntN(450))/128
		if i&1 != 0 {
			sx = -sx
		}
		if i&2 != 0 {
			sy = -sy
		}
		m := scene.Matrix(sx, 0, 0, sy, f(), f())
		inv, ok := m.Inverse()
		if !ok {
			t.Fatal("singular test matrix")
		}
		s := newShape(r, [4]float32{})
		c := newTransformedCover(&s, m, inv)
		if c.axisReach == 0 {
			t.Fatal("expected the rectangle path")
		}
		lx, ly := r.X+r.W*rng.Float32(), r.Y+r.H*rng.Float32()
		switch i % 4 {
		case 0:
			lx = r.X
		case 1:
			lx = r.X + r.W
		case 2:
			ly = r.Y
		case 3:
			ly = r.Y + r.H
		}
		x, y := m.Point(lx, ly)
		x += float32(rng.IntN(17)-8) / 8
		y += float32(rng.IntN(17)-8) / 8
		if i%3 == 0 {
			x, y = math.Nextafter32(x, float32(math.Inf(1))), math.Nextafter32(y, float32(math.Inf(-1)))
		}
		lx, ly = inv.Point(x, y)
		want := transformedCoverage(&s, m, inv, x, y)
		if got := c.axisRectCoverage(x, y, lx, ly); got != want {
			t.Fatalf("sample %d at (%g,%g): coverage %g, want %g", i, x, y, got, want)
		}
		if want > 0 && want < 1 {
			partial++
		}
	}
	if partial < 10000 {
		t.Fatalf("test exercised only %d partial samples", partial)
	}
}

func TestAxisRectCoverageLeavesOtherShapesAlone(t *testing.T) {
	rect := scene.Rect{X: 3.25, Y: 5.5, W: 40, H: 28}
	translate := scene.Translation(3.5, 7.25)
	for _, tc := range []struct {
		name string
		s    shape
		m    scene.Affine
	}{
		{"rotation", newShape(rect, [4]float32{}), scene.Rotation(18)},
		{"shear", newShape(rect, [4]float32{}), scene.Matrix(1, .25, .1, 1, 0, 0)},
		{"perspective", newShape(rect, [4]float32{}), scene.Projective(1, 0, 0, 1, 0, 0, .002, 0)},
		{"round", newShape(rect, scene.Uniform(3)), translate},
		{"continuous", newShape(rect, scene.Uniform(-3)), translate},
		{"tiny", newShape(scene.Rect{W: 5e-6, H: 3}, [4]float32{}), translate},
		{"extreme", newShape(scene.Rect{X: 1 << 25, W: 30, H: 40}, [4]float32{}), translate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inv, ok := tc.m.Inverse()
			if !ok {
				t.Fatal("singular test matrix")
			}
			c := newTransformedCover(&tc.s, tc.m, inv)
			if c.axisReach != 0 {
				t.Fatal("should use the existing distance path")
			}
		})
	}
}

func TestAxisRectCoverageWithClip(t *testing.T) {
	const w, h = 96, 70
	m := scene.Matrix(-1.31, 0, 0, .81, 80.375, 9.125)
	a := &scene.Scene{Width: w, Height: h, Clear: scene.Color{R: 43, A: 255}}
	imgIdx := a.AddImage(imagePixelsFixture(23, 17))
	a.Ops = []scene.Op{
		{Kind: scene.OpPushClip, Rect: scene.Rect{X: 3.125, Y: 12.5, W: 74, H: 40}, Radii: scene.Uniform(5)},
		{Kind: scene.OpFill, Rect: scene.Rect{X: 6.25, Y: 2.5, W: 45.5, H: 55.25}, Color: scene.Color{G: 71, A: 128}, Transform: m},
		{Kind: scene.OpImage, Rect: scene.Rect{X: 11, Y: 13, W: 17, H: 18}, Src: scene.Rect{W: 23, H: 17}, ImageIdx: imgIdx, Pixelated: true, Transform: m},
		{Kind: scene.OpPopClip},
	}
	before := generalTransforms
	defer func() { generalTransforms = before }()
	generalTransforms = false
	got := NewImage(w, h)
	Render(got, a)
	generalTransforms = true
	want := NewImage(w, h)
	Render(want, a)
	if !bytes.Equal(got.Pix, want.Pix) {
		t.Fatal("scaled or flipped drawing differed from the original pixels")
	}
}
