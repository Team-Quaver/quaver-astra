//go:build windows && (amd64 || arm64)

package windows

// TestDirectManipulation returns how many scroll and zoom events the
// DirectManipulation viewport of a window's surface sent, whether it is
// idle (no contact, no inertia), and whether the surface has a viewport.
// It must run on the main thread.
func TestDirectManipulation(hwnd uintptr) (events int, idle, ok bool) {
	w := theBackend.windows[hwnd]
	if w == nil || w.surface == nil || w.surface.dm == nil {
		return 0, false, false
	}
	d := w.surface.dm
	return d.sent, d.stop == nil, true
}

// TestDirectManipulationAnimate has the DirectManipulation viewport of a
// window's surface move its content by dy DIPs, animated, as its inertia
// does: its updates come as scrolling, through the callbacks, the updates
// at the display's refreshes and the reading of the content's transform
// that a precision touchpad's scrolling goes through, which no test can
// make. It must run on the main thread.
func TestDirectManipulationAnimate(hwnd uintptr, dy float64) bool {
	w := theBackend.windows[hwnd]
	if w == nil || w.surface == nil || w.surface.dm == nil {
		return false
	}
	w.surface.dm.zoomToRect(0, float32(dy*float64(w.surface.dpi())/96), true)
	return true
}
