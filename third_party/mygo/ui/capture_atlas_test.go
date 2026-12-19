package ui

import (
	"bytes"
	"testing"

	sty "github.com/egoist/mygo/style"
)

// A capture of a window shows what it shows, though another window drew
// a frame since: windows share the atlases of glyphs and masks, where the
// masks a frame draws for the first time, as a moving gauge's, last that
// frame only (#750).
func TestCaptureAfterAnotherWindowDrew(t *testing.T) {
	wedge := func(angle float32) func(o *heldHost) {
		return func(o *heldHost) {
			Box().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Draw(func(p *Painter, r Rect) {
				var path Path
				path.MoveTo(40, 80)
				path.LineTo(120, 80)
				path.LineTo(40, 80-angle)
				path.Close()
				p.FillPath(&path, sty.RGB(20, 60, 230))
			})
		}
	}
	a := newHeldHost(t, false, wedge(50))
	b := newHeldHost(t, false, wedge(70))
	a.frame()
	_, _, want := a.capture()
	b.frame()
	if _, _, got := a.capture(); !bytes.Equal(got, want) {
		t.Fatal("the capture shows the masks another window drew since")
	}
}
