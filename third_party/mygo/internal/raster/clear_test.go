package raster

import (
	"bytes"
	"image"
	"testing"

	"github.com/egoist/mygo/internal/scene"
)

func TestInitialOpaqueFillMatchesSeparateClear(t *testing.T) {
	const w, h = 101, 83
	root := scene.Op{Kind: scene.OpFill, Rect: scene.Rect{W: w, H: h}, Color: scene.Color{R: 11, G: 141, B: 229, A: 255}}
	later := scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: .25, Y: 2.5, W: 72.8, H: 69.2}, Color: scene.Color{R: 250, G: 91, B: 32, A: 73}, Radii: scene.Uniform(3)}
	for _, over := range []bool{false, true} {
		for _, area := range []image.Rectangle{image.Rect(0, 0, w, h), image.Rect(5, 9, 72, 48)} {
			for _, opacity := range []float32{0, 1, .5} {
				a, b := root, root
				a.Opacity, b.Opacity = opacity, opacity
				b.BorderPaint = true // Same solid fill, deliberately ineligible for fusion.
				s := scene.Scene{Width: w, Height: h, Clear: scene.Color{R: 25, G: 67, B: 109, A: 171}, Ops: []scene.Op{a, later}}
				ref := s
				ref.Ops = []scene.Op{b, later}
				if fullOpaqueFill(&a, w, h) != (opacity == 0 || opacity == 1) || fullOpaqueFill(&b, w, h) {
					t.Fatal("wrong eligibility")
				}
				got, want := NewImage(w, h), NewImage(w, h)
				for i := range got.Pix {
					got.Pix[i] = byte(i*131 + 111)
				}
				copy(want.Pix, got.Pix)
				var rr Renderer
				bounds := rr.opBounds(&s)
				for _, run := range []struct {
					dst   *Image
					scene *scene.Scene
				}{{got, &s}, {want, &ref}} {
					r := renderer{over: over}
					r.render(run.dst, run.scene, area, bounds, 0, len(s.Ops), nil, nil)
				}
				if !bytes.Equal(got.Pix, want.Pix) {
					t.Fatalf("different output for area %v, opacity %v, over %v", area, opacity, over)
				}
			}
		}
	}
}
