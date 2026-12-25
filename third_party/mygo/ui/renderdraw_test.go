package ui

import (
	"bytes"
	"image"
	"image/color"
	"sync"
	"testing"

	"github.com/egoist/mygo/style"
)

// scoreboard draws what a video output shows: shapes, a gradient, paths,
// an image and text, plain and rich, shaped in the painter's text system.
func scoreboard(bmp *Bitmap) func(p *Painter, r Rect) {
	return func(p *Painter, r Rect) {
		p.Fill(r, style.RGB(16, 24, 40), 0)
		p.FillGradient(Rect{X: 8, Y: 8, W: r.W - 16, H: 40}, LinearGradient{From: style.RGB(255, 0, 0), To: style.RGB(0, 0, 255), Angle: 90}, 8)
		p.Shadow(Rect{X: 20, Y: 60, W: 80, H: 40}, 6, 0, 2, 8, 0, style.RGBA(0, 0, 0, 0.5))
		p.Border(Rect{X: 20, Y: 60, W: 80, H: 40}, style.RGB(255, 255, 255), 2, 6)
		path := new(Path).MoveTo(120, 60).LineTo(180, 100).QuadTo(150, 120, 120, 100).Close()
		p.FillPath(path, style.RGB(0, 200, 120))
		p.StrokePath(path, 2, style.RGB(255, 255, 0))
		p.Image(bmp, Rect{X: 200, Y: 60, W: 32, H: 32}, FillBox)
		p.Text(p.ShapeText("Home 3 – 1 Away", style.Of(style.FontSize(18), style.FontWeight(style.Bold)), 0), 20, 120, style.RGB(255, 255, 255))
		l := p.ShapeRichText([]Span{{Text: "Goal "}, {Text: "72′", Style: style.FontWeight(style.Bold)}}, style.FontSize(14), r.W-40)
		p.Text(l, 20, 150, style.RGB(220, 220, 220))
	}
}

func testBitmap() *Bitmap {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for i := range img.Pix {
		img.Pix[i] = uint8(i * 13)
	}
	return NewBitmap(img)
}

// RenderDraw draws what a window's element drawing with the same function
// shows, at the scale asked for.
func TestRenderDrawMatchesAWindow(t *testing.T) {
	draw := scoreboard(testBitmap())
	for _, scale := range []float32{1, 2} {
		img := RenderDraw(320, 180, scale, draw)
		if w, h := img.Bounds().Dx(), img.Bounds().Dy(); w != int(320*scale) || h != int(180*scale) {
			t.Fatalf("scale %v: %d×%d", scale, w, h)
		}
		tt := NewTester(func() {
			Box().Style(style.Of(style.Width(style.Fill), style.Height(style.Fill))).Draw(draw)
		}, 320, 180)
		tt.SetScale(scale)
		tt.Frame()
		want := tt.Image()
		if !bytes.Equal(img.Pix, want.Pix) {
			t.Errorf("scale %v: RenderDraw's pixels differ from a window's", scale)
		}
		if c := img.RGBAAt(2, int(178*scale)); c != (color.RGBA{16, 24, 40, 255}) {
			t.Errorf("scale %v: background %v", scale, c)
		}
	}
	if img := RenderDraw(0, 10, 1, draw); img.Bounds().Dx() != 0 {
		t.Error("an empty frame has pixels")
	}
}

// RenderDraw runs on several goroutines at once, while a window draws on
// its own, each frame as the others (#3363). Under -race, it shares
// nothing unguarded with them.
func TestRenderDrawConcurrently(t *testing.T) {
	draw := scoreboard(testBitmap())
	want := RenderDraw(320, 180, 1, draw)
	n := NewSignal(0)
	tt := NewTester(func() {
		Column().Children(func() {
			Textf("frame %d", n)
			Box().Style(style.Of(style.Width(320), style.Height(180))).Draw(draw)
		})
	}, 400, 300)
	var wg sync.WaitGroup
	errs := make(chan string, 64)
	for range 8 {
		wg.Go(func() {
			for range 10 {
				if img := RenderDraw(320, 180, 1, draw); !bytes.Equal(img.Pix, want.Pix) {
					errs <- "a frame drawn beside others differs"
					return
				}
			}
		})
	}
	for i := range 20 {
		n.Set(i)
		tt.Frame()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
}
