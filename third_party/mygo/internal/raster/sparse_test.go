package raster

import (
	"bytes"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/egoist/mygo/internal/scene"
)

// TestTransformedMasksSkipEmptyPixelsExactly draws large masks that are
// mostly empty, as a layer of spilled paths holds those of long thin
// wires, through transforms that scale them down and up, turn, flip and
// move them off the pixel grid, under a clip: skipping the pixels that
// sample none of their ink (inkCells, atlasEmpty) draws every pixel as
// drawing all of them does, ink at their edges and corners too.
func TestTransformedMasksSkipEmptyPixelsExactly(t *testing.T) {
	const mw, mh = 300, 200
	rnd := rand.New(rand.NewPCG(3433, 1))
	a := scene.NewAtlas(1, 1024, 1024)
	var glyphs []scene.Glyph
	for k := range 3 {
		mask := make([]byte, mw*mh)
		ink := func(x, y int, v byte) {
			if x >= 0 && y >= 0 && x < mw && y < mh {
				mask[y*mw+x] = v
			}
		}
		// A thin curve across it, dots, and ink on its edges and corners.
		for i := range 600 {
			f := float64(i) / 600
			x, y := int(80+f*120), int(mh/2+float64(mh/4)*math.Sin(f*5+float64(k)))
			ink(x, y, 255)
			ink(x, y+1, 90)
		}
		for range 40 {
			ink(rnd.IntN(mw), rnd.IntN(mh), byte(1+rnd.IntN(255)))
		}
		for _, p := range [][2]int{{0, 0}, {mw - 1, 0}, {0, mh - 1}, {mw - 1, mh - 1}, {0, 77}, {150, mh - 1}, {mw - 1, 40}, {200, 0}} {
			ink(p[0], p[1], 200)
		}
		x, y, ok := a.AllocTransient(mw, mh)
		if !ok {
			t.Fatal("no room for a mask")
		}
		a.Put(x, y, mw, mh, mask, mw)
		glyphs = append(glyphs, scene.Glyph{X: float32(20 + k*7), Y: float32(10 + k*5), W: mw, H: mh, U: uint16(x), V: uint16(y), UW: mw, VH: mh,
			Color: scene.Color{R: 20, G: 60, B: 230, A: 220}})
	}
	turn := func(deg, s float64, x, y float32) scene.Affine {
		sin, cos := math.Sincos(deg * math.Pi / 180)
		return scene.Matrix(float32(cos*s), float32(sin*s), float32(-sin*s), float32(cos*s), x, y)
	}
	xfs := []scene.Affine{
		scene.Matrix(0.5, 0, 0, 0.5, 13.3, 7.7),
		scene.Matrix(0.21, 0, 0, 0.21, 100.5, 80.25),
		scene.Matrix(2.7, 0, 0, 2.7, -150.4, -90.6),
		scene.Matrix(1, 0, 0, 1, 0.37, 0.61),
		scene.Matrix(-0.8, 0, 0, 0.6, 380.2, 20.1),
		turn(30, 0.7, 120, -20),
		turn(-71, 1.3, 60, 300),
		scene.Matrix(0.6, 0.2, 0.4, 0.5, 30, 15),
	}
	for range 60 {
		// And at random, off the grid by fractions of a pixel.
		k, deg := 0.3+2*rnd.Float64(), 360*rnd.Float64()*float64(rnd.IntN(2))
		m := turn(deg, k, 0, 0)
		// The masks' middle to near the scene's.
		cx, cy := m.Point(180, 115)
		xfs = append(xfs, turn(deg, k, 210-cx+float32(40*rnd.Float64()), 165-cy+float32(40*rnd.Float64())))
	}
	for _, xf := range xfs {
		s := &scene.Scene{Width: 420, Height: 330, MaskAtlas: a, Glyphs: glyphs}
		s.Ops = []scene.Op{
			{Kind: scene.OpFill, Rect: scene.Rect{W: 420, H: 330}, Color: scene.Color{R: 255, G: 255, B: 255, A: 255}},
			{Kind: scene.OpPushClip, Rect: scene.Rect{X: 30.5, Y: 20.5, W: 300, H: 250}, Radii: scene.Uniform(30)},
			{Kind: scene.OpGlyphs, Start: 0, End: int32(len(glyphs)), Transform: xf},
			{Kind: scene.OpPopClip},
		}
		draw := func(skip bool) *Image {
			defer func(was bool) { skipEmptyInk = was }(skipEmptyInk)
			skipEmptyInk = skip
			img := NewImage(s.Width, s.Height)
			Render(img, s)
			return img
		}
		want, got := draw(false), draw(true)
		if !bytes.Equal(got.Pix, want.Pix) {
			for i := range got.Pix {
				if got.Pix[i] != want.Pix[i] {
					p := i / 4
					t.Fatalf("through %v, (%d, %d) is %v, not %v", xf, p%s.Width, p/s.Width, got.Pix[p*4:p*4+4], want.Pix[p*4:p*4+4])
				}
			}
		}
		inked := 0
		for i := 3; i < len(want.Pix); i += 4 {
			if want.Pix[i-1] < 250 {
				inked++
			}
		}
		if inked == 0 {
			t.Errorf("through %v, no ink shows", xf)
		}
	}
}
