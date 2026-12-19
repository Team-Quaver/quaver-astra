package ui

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/style"
)

// A path filled with a linear gradient shows its first color at the start
// of the line and its last at its end, whichever way the line goes.
func TestFillPathGradient(t *testing.T) {
	for _, tc := range []struct {
		g          LinearGradient
		start, end [2]int
	}{
		{LinearGradient{From: style.RGB(255, 0, 0), To: style.RGB(0, 0, 255), Angle: 90}, [2]int{12, 50}, [2]int{88, 50}},
		{LinearGradient{Stops: []GradientStop{{style.RGB(255, 0, 0), 0}, {style.RGB(0, 0, 255), 1}}, Angle: 180}, [2]int{50, 12}, [2]int{50, 88}},
	} {
		tt := NewTester(func() {
			Box().Style(style.Width(100), style.Height(100)).Draw(func(p *Painter, r Rect) {
				var path Path
				path.MoveTo(r.X+10, r.Y+10).LineTo(r.X+90, r.Y+10).LineTo(r.X+90, r.Y+90).LineTo(r.X+10, r.Y+90).Close()
				p.FillPathGradient(&path, tc.g)
			})
		}, 100, 100)
		img := tt.Image()
		at := func(pt [2]int) (r, b uint8) {
			i := img.PixOffset(pt[0], pt[1])
			return img.Pix[i], img.Pix[i+2]
		}
		if r, b := at(tc.start); r < 200 || b > 60 {
			t.Errorf("%+v: the start is r %d b %d, want red", tc.g, r, b)
		}
		if r, b := at(tc.end); b < 200 || r > 60 {
			t.Errorf("%+v: the end is r %d b %d, want blue", tc.g, r, b)
		}
	}
}

// Render draws a view without a window, at the scale it is given.
func TestRender(t *testing.T) {
	img := Render(func() {
		c := cur()
		c.Root().Style(style.Background(style.Transparent))
		Box().Style(style.Width(10), style.Height(10), style.Background(style.RGB(255, 0, 0)))
	}, 20, 20, 2)
	if img.Bounds().Dx() != 40 {
		t.Fatalf("rendered %v", img.Bounds())
	}
	if i := img.PixOffset(5, 5); img.Pix[i] != 255 || img.Pix[i+3] != 255 {
		t.Errorf("the box is %v", img.Pix[i:i+4])
	}
	if i := img.PixOffset(30, 30); img.Pix[i+3] != 0 {
		t.Errorf("the transparent root is %v", img.Pix[i:i+4])
	}
}

// ImageRegion flips a part and tints it, as a sprite turned around or
// faded.
func TestImageRegionOptions(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	img.Set(1, 0, color.RGBA{0, 0, 255, 255})
	b := NewBitmap(img).Pixelated()
	tt := NewTester(func() {
		Box().Style(style.Width(40), style.Height(40)).Draw(func(p *Painter, r Rect) {
			p.ImageRegion(b, Rect{W: 2, H: 1}, Rect{X: 0, Y: 0, W: 20, H: 10}, ImageOptions{FlipX: true})
			p.ImageRegion(b, Rect{W: 2, H: 1}, Rect{X: 0, Y: 20, W: 20, H: 10}, ImageOptions{Tint: style.RGBA(0, 0, 0, 1)})
		})
	}, 40, 40)
	out := tt.Image()
	at := func(x, y int) color.RGBA {
		i := out.PixOffset(x, y)
		return color.RGBA{out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3]}
	}
	if c := at(3, 5); c.B < 200 || c.R > 50 {
		t.Errorf("flipped, the left is %v, want blue", c)
	}
	if c := at(3, 25); c.R > 30 || c.B > 30 {
		t.Errorf("tinted black, the left is %v", c)
	}
}
