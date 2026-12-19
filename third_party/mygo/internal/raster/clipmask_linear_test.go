package raster

import (
	"image"
	"testing"

	"github.com/egoist/mygo/internal/scene"
)

// Compare the fast mask to the general renderer as the rectangle moves,
// including at fractional pixels, clipped by a stationary ancestor.
func TestMovingLinearClipMask(t *testing.T) {
	area := image.Rect(-2, -3, 81, 61)
	parent := scene.ClipShape{Rect: scene.Rect{X: .25, Y: 1.75, W: 74.5, H: 54.5}}
	mask := scene.ClipShape{
		Rect:     scene.Rect{X: 3.25, Y: 4.25, W: 69.5, H: 51.5},
		Paint:    scene.PaintLinearStops,
		Gradient: [4]float32{23, 4.25, 23, 55.75},
		Stops: []scene.Stop{
			{At: 0, Color: scene.Color{}},
			{At: 0.12, Color: scene.Color{A: 255}},
			{At: 0.88, Color: scene.Color{A: 255}},
			{At: 1, Color: scene.Color{}},
		},
	}
	horizontal := mask
	horizontal.Paint = scene.PaintOklab
	horizontal.Gradient = [4]float32{3.25, 13, 72.75, 13}
	horizontal.Color2 = scene.Color{A: 255}
	for _, tc := range []struct {
		name   string
		shapes []scene.ClipShape
	}{
		{"vertical", []scene.ClipShape{parent, mask}},
		{"horizontal", []scene.ClipShape{parent, horizontal}},
		{"nested gradients", []scene.ClipShape{parent, mask, horizontal}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fast := scene.NewImageRGBA(area.Dx(), area.Dy(), make([]byte, 4*area.Dx()*area.Dy()))
			general := scene.NewImageRGBA(area.Dx(), area.Dy(), make([]byte, len(fast.Pix)))
			for _, p := range [][2]float32{{0, 0}, {3, 4}, {-2.75, 5.375}, {23.125, -7.5}} {
				for i := 1; i < len(tc.shapes); i++ {
					tc.shapes[i].Transform = scene.Translation(p[0], p[1])
				}
				if !linearClipMask(fast, tc.shapes, area) {
					t.Fatal("the translated axis-aligned mask did not take the fast path")
				}
				rasterClipMask(general, tc.shapes, area)
				for i := 3; i < len(fast.Pix); i += 4 {
					delta := int(fast.Pix[i]) - int(general.Pix[i])
					if delta < -1 || delta > 1 {
						n := i / 4
						t.Fatalf("translation %v, pixel %v: alpha %d, want %d", p, image.Pt(area.Min.X+n%area.Dx(), area.Min.Y+n/area.Dx()), fast.Pix[i], general.Pix[i])
					}
				}
			}
		})
	}
}
