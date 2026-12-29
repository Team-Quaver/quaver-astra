package mobile

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestZoomableInScroll(t *testing.T) {
	z := ui.NewSignal(Zoom{Scale: 2})
	scroll := ui.NewScrollState()
	tt := ui.NewTester(func() {
		ui.ScrollView().TrackScroll(scroll).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Zoomable(z, ZoomOptions{}, func() {}).Style(style.Width(style.Fill), style.Height(400), style.NoShrink(true))
			ui.Box().Style(style.Width(style.Fill), style.Height(600), style.NoShrink(true))
		})
	}, 200, 400)
	defer tt.Close()

	swipe(tt, ui.Point{X: 100, Y: 300}, ui.Point{X: 100, Y: 200})
	if v := z.Peek(); v.Y > -50 {
		t.Errorf("a finger going up dragged the content to %+v", v)
	}
	if scroll.Y() != 0 {
		t.Errorf("dragging the zoomed content scrolled %v", scroll.Y())
	}

	z.Set(Zoom{})
	scroll.ScrollTo(0, 0)
	tt.Frame()
	swipe(tt, ui.Point{X: 100, Y: 300}, ui.Point{X: 100, Y: 200})
	if scroll.Y() <= 0 {
		t.Errorf("a swipe over the unzoomed content scrolled %v", scroll.Y())
	}
	if v := z.Peek(); v != (Zoom{}) {
		t.Errorf("a swipe over the unzoomed content moved it to %+v", v)
	}
}
