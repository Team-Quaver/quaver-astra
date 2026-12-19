//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import "github.com/egoist/mygo/internal/platform"

// An input region (SetInputRegion) lets the pointer through a window but
// where its rectangles are, as a desktop pet's window lets clicks through
// to the windows under it but on its character: the window's input shape
// is the region (applyInputShape), which X11's SHAPE extension and
// Wayland's input region of the surface (wl_surface_set_input_region) put
// in place of the window's own. The X server and the compositor then hand
// a press outside it to what is beneath, another app's window too, as
// they would were the window not there.

// shapeInputRegion is (*window).shapeInputRegion once the app set an
// input region, for applyInputShape, which every app has, to call.
var shapeInputRegion func(w *window, win ptr)

func (w *window) SetInputRegion(region []platform.Rect) {
	shapeInputRegion = (*window).shapeInputRegion
	w.inputRegion = region
	w.applyInputShape()
}

// shapeInputRegion gives the window's GdkSurface surface the input region
// of its rectangles, where the content is in it.
func (w *window) shapeInputRegion(surface ptr) {
	x, y := w.contentInSurface()
	region := cairoRegionCreateRectangle(&gdkRectangle{})
	for _, r := range w.inputRegion {
		cairoRegionUnionRectangle(region, &gdkRectangle{X: x + int32(r.X), Y: y + int32(r.Y), Width: int32(r.Width), Height: int32(r.Height)})
	}
	gdkSurfaceSetInputRegion(surface, region)
	cairoRegionDestroy(region)
}

// contentInSurface returns where the content is in the window's
// GdkSurface, which holds the menu bar, and the shadow GTK draws around a
// window it decorates itself.
func (w *window) contentInSurface() (x, y int32) {
	n := gtkWidgetGetNative(w.win)
	c := w.contentWidget()
	if n == 0 || c == 0 {
		return 0, w.contentInsets().top
	}
	var tx, ty float64
	gtkNativeGetSurfaceTransform(n, &tx, &ty)
	var p graphenePoint
	if !gtkWidgetComputePoint(c, n, &graphenePoint{}, &p) {
		return int32(tx), int32(ty) + w.contentInsets().top
	}
	return int32(float64(p.X) + tx), int32(float64(p.Y) + ty)
}
