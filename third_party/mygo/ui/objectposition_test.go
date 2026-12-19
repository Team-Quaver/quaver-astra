package ui

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/style"
)

// ObjectPosition places an Image's picture where Fit crops it or leaves
// room around it, as before 1.0: a picture twice as wide as high, left
// half red and right half blue, covering a square shows its left half at
// x 0, its right half at x 1, and its middle by default; contained in a
// wide box, it sits at its left or right edge.
func TestObjectPosition(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 20, 10))
	for y := range 10 {
		for x := range 20 {
			c := color.RGBA{255, 0, 0, 255}
			if x >= 10 {
				c = color.RGBA{0, 0, 255, 255}
			}
			src.SetRGBA(x, y, c)
		}
	}
	bmp := NewBitmap(src)
	shot := func(fit Fit, w float32, pos ...float32) *image.RGBA {
		return NewTester(func() {
			Box().Style(style.Width(80), style.Height(40), style.Background(gWhite)).Children(func() {
				img := Image(bmp).Fit(fit)
				img.Style(style.Width(w), style.Height(40), style.NoShrink(true))
				if pos != nil {
					img.ObjectPosition(pos[0], pos[1])
				}
			})
		}, 80, 40).Image()
	}
	blue := func(c color.RGBA) bool { return c.B > 200 && c.R < 40 }
	if img := shot(Cover, 40); !redPx(img.RGBAAt(5, 20)) || !blue(img.RGBAAt(35, 20)) {
		t.Errorf("covered, in the middle: %v and %v, want red then blue", img.RGBAAt(5, 20), img.RGBAAt(35, 20))
	}
	if img := shot(Cover, 40, 0, 0.5); !redPx(img.RGBAAt(5, 20)) || !redPx(img.RGBAAt(35, 20)) {
		t.Errorf("covered, at 0: %v and %v, want its left half, red", img.RGBAAt(5, 20), img.RGBAAt(35, 20))
	}
	if img := shot(Cover, 40, 1, 0.5); !blue(img.RGBAAt(5, 20)) || !blue(img.RGBAAt(35, 20)) {
		t.Errorf("covered, at 1: %v and %v, want its right half, blue", img.RGBAAt(5, 20), img.RGBAAt(35, 20))
	}
	// Contained in a square, 40×20, with room above and below it.
	if img := shot(Contain, 40, 0.5, 0); !redPx(img.RGBAAt(5, 5)) || !whitePx(img.RGBAAt(5, 38)) {
		t.Errorf("contained, at the top: %v and %v, want red then white", img.RGBAAt(5, 5), img.RGBAAt(5, 38))
	}
	if img := shot(Contain, 40, 0.5, 1); !whitePx(img.RGBAAt(5, 2)) || !redPx(img.RGBAAt(5, 35)) {
		t.Errorf("contained, at the bottom: %v and %v, want white then red", img.RGBAAt(5, 2), img.RGBAAt(5, 35))
	}
}
