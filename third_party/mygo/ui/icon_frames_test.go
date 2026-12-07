package ui

import (
	"bytes"
	"testing"

	"github.com/egoist/mygo/style"
)

// An icon shown in one frame keeps its picture in the next, whose new
// icon takes the room in the atlas the first frame's masks had for it
// alone: the frame after one that drew such masks paints anew.
func TestIconKeepsItsMask(t *testing.T) {
	svg := func(shape string) *SVG {
		return MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">` + shape + `</svg>`))
	}
	plus, ring := svg(`<path d="M12 3v18M3 12h18"/>`), svg(`<circle cx="12" cy="12" r="8"/>`)
	more := NewSignal(false)
	tt := NewTester(func() {
		Row().Style(style.Gap(8), style.Padding(8)).Children(func() {
			Icon(plus).Label("plus").Style(style.Width(24), style.Height(24))
			Show(more, func() { Icon(ring).Style(style.Width(24), style.Height(24)) })
		})
	}, 200, 60)
	r := box(t, tt, "plus")
	pixels := func() []byte {
		img := tt.Image()
		var b []byte
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			o := img.PixOffset(int(r.X), y)
			b = append(b, img.Pix[o:o+int(r.W)*4]...)
		}
		return b
	}
	first := pixels()
	more.Set(true)
	tt.Frame()
	if !bytes.Equal(pixels(), first) {
		t.Error("the icon changed when another showed")
	}
	tt.Frame()
	if !bytes.Equal(pixels(), first) {
		t.Error("the icon changed in the frame after")
	}
}
