package ui

import (
	"image"
	"time"

	"github.com/egoist/mygo/internal/raster"
)

// Render draws a frame of view in a window of width×height DIPs at scale
// device pixels per DIP, without a window, on the CPU: for snapshots, and
// for what an app rasterizes once, as letters it blurs. Call it outside
// a window's frame, as before the window opens: it draws a frame of its
// own with the text system the windows share.
func Render(view func(), width, height int, scale float32) *image.RGBA {
	h := &testHost{native: true, clock: time.Now()}
	e := newEngine(h)
	defer e.close()
	e.width, e.height, e.scale = float32(width), float32(height), scale
	e.mount(view)
	e.frame(h.clock)
	s := h.last
	if s == nil {
		return image.NewRGBA(image.Rect(0, 0, 0, 0))
	}
	var img raster.Image
	img.Resize(s.Width, s.Height)
	raster.Render(&img, s)
	return &image.RGBA{Pix: img.RGBA(), Stride: 4 * img.W, Rect: image.Rect(0, 0, img.W, img.H)}
}
