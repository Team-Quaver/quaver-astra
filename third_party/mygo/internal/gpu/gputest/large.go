package gputest

import (
	"testing"

	"github.com/egoist/mygo/internal/scene"
)

// LargeImage checks that an image of 4×h pixels, taller than a
// renderer's textures can be, shows scaled down to fit (#3343): its top
// half red and its bottom half blue, in an 8×8 frame, as it first comes,
// as its pixels change and as its size does. render draws a scene and
// returns its pixels, as Compare takes them, in rows of 8.
func LargeImage(t testing.TB, h int, render func(*scene.Scene) []byte) {
	t.Helper()
	const red, blue = 2, 0 // BGRA
	pix := make([]byte, 4*4*(h+1))
	paint := func(top, bottom int) {
		for i := 0; i < 4*4*h; i += 4 {
			c := bottom
			if i < 4*4*h/2 {
				c = top
			}
			pix[i], pix[i+1], pix[i+2], pix[i+3] = 0, 0, 0, 255
			pix[i+[]int{0, 2}[c]] = 255 // RGBA
		}
		copy(pix[4*4*h:], pix[4*4*(h-1):4*4*h])
	}
	paint(0, 1)
	img := scene.NewImageRGBA(4, h, pix[:4*4*h])
	s := &scene.Scene{Width: 8, Height: 8, Scale: 1, Clear: scene.Color{A: 255}, Images: []*scene.Image{img}}
	s.Ops = []scene.Op{{Kind: scene.OpImage, Rect: scene.Rect{W: 8, H: 8}, ImageIdx: 1, Src: scene.Rect{W: 4, H: float32(h)}, Opacity: 1}}
	check := func(what string, topBlue bool) {
		t.Helper()
		out := render(s)
		top, bottom := out[4*4:4*4+4], out[4*(7*8+4):4*(7*8+4)+4]
		if topBlue {
			top, bottom = bottom, top
		}
		if top[red] < 200 || top[blue] > 50 || bottom[blue] < 200 || bottom[red] > 50 {
			t.Fatalf("%s, %d pixels tall: the top draws %v, the bottom %v", what, h, out[4*4:4*4+4], out[4*(7*8+4):4*(7*8+4)+4])
		}
	}
	check("new", false)
	paint(1, 0)
	img.Changed()
	check("changed", true)
	img.Resize(4, h+1) // onto the row pix holds below
	s.Ops[0].Src.H++
	check("resized", true)
}
