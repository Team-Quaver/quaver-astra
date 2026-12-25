package ui

import (
	"bytes"
	"testing"

	"github.com/egoist/mygo/internal/raster"
	"github.com/egoist/mygo/style"
)

// The window's CPU renderer draws text an element's pose moves by a
// fraction of a pixel at the nearest whole pixel, as it draws text at
// rest, rather than resampling it every frame of a transition (#2237): the
// renderers fold the poses that only move (scene.FoldTranslations), and
// that renderer snaps them (raster.Renderer.Snap).
func TestCPUWindowSnapsMovingText(t *testing.T) {
	draw := func(x float32) []byte {
		tt := NewTester(func() {
			Column().Style(style.X(x), style.Opacity(0.5)).Children(func() {
				Text("moving text, a pixel at a time")
				Text("and its second line")
			})
		}, 300, 80)
		tt.SetScale(2)
		tt.Frame()
		r := raster.Renderer{Snap: true}
		r.Render(tt.scene())
		return bytes.Clone(r.Image.Pix)
	}
	at := draw(10)
	if got := draw(10.1); !bytes.Equal(got, at) {
		t.Error("text moved by 0.2 pixels isn't drawn where it is at rest, 10 DIPs in")
	}
	if got := draw(10.5); bytes.Equal(got, at) {
		t.Error("text moved by a whole pixel is drawn where it was")
	}
}
