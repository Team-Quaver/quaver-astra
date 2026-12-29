package ui

import (
	"image"
	"time"

	"github.com/egoist/mygo/internal/raster"
	"github.com/egoist/mygo/internal/scene"
)

// Render draws a frame of view in a window of width×height DIPs at scale
// device pixels per DIP, without a window, on the CPU: for snapshots, and
// for what an app rasterizes once, as letters it blurs. Call it outside
// a window's frame, as before the window opens: it draws a frame of its
// own with the text system the windows share. The view uses the signals'
// graph, as the windows' views do: call it where they run, on the main
// thread once a window shows. RenderDraw draws on any goroutine.
func Render(view func(), width, height int, scale float32) *image.RGBA {
	h := &testHost{native: true, clock: time.Now()}
	e := newEngine(h)
	defer e.close()
	e.width, e.height, e.scale = float32(width), float32(height), scale
	e.mount(view)
	e.frame(h.clock)
	return rasterize(h.last)
}

// RenderDraw draws with draw, as Element.Draw does, in a frame of
// width×height DIPs at scale device pixels per DIP, without a window, on
// the CPU, and returns its pixels: what an app sends elsewhere as its
// windows show, as video frames to a network output, drawn by the
// function a window's element draws with.
//
// It makes no view and uses no signals, in a text system of its own, so
// it may run on any goroutine, several at once, while windows draw on the
// main thread. draw reads what it draws from values it is given, not
// from signals the windows write, and can't reach Current.
//
//	img := ui.RenderDraw(1920, 1080, 1, func(p *ui.Painter, r ui.Rect) {
//		drawScoreboard(p, r, score)
//	})
func RenderDraw(width, height int, scale float32, draw func(p *Painter, r Rect)) *image.RGBA {
	if width <= 0 || height <= 0 {
		return image.NewRGBA(image.Rect(0, 0, 0, 0))
	}
	if scale == 0 {
		scale = 1
	}
	e := newEngine(&testHost{native: true, clock: time.Now()})
	e.text = takeTesterText()
	defer leaveTesterText(e.text)
	e.width, e.height, e.scale = float32(width), float32(height), scale
	e.x(e.root).moreOf().draw = draw
	e.layout()
	e.paint()
	// The scene's glyphs are in the text system's atlases: it goes back
	// once they are drawn.
	return rasterize(e.prev)
}

// rasterize draws s on the CPU.
func rasterize(s *scene.Scene) *image.RGBA {
	if s == nil {
		return image.NewRGBA(image.Rect(0, 0, 0, 0))
	}
	var img raster.Image
	img.Resize(s.Width, s.Height)
	raster.Render(&img, s)
	return &image.RGBA{Pix: img.RGBA(), Stride: 4 * img.W, Rect: image.Rect(0, 0, img.W, img.H)}
}
