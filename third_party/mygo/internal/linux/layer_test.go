//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestOverlayWindow makes a layer surface of a frameless window above
// others and out of the taskbar, and of no window with a frame, a parent or
// a role of its own.
func TestOverlayWindow(t *testing.T) {
	overlay := func() platform.WindowOptions {
		return platform.WindowOptions{AlwaysOnTop: true, SkipTaskbar: true, Frameless: true}
	}
	if o := overlay(); !overlayWindow(&o) {
		t.Error("a frameless always-on-top window out of the taskbar is no overlay")
	}
	for name, change := range map[string]func(*platform.WindowOptions){
		"not on top":     func(o *platform.WindowOptions) { o.AlwaysOnTop = false },
		"in the taskbar": func(o *platform.WindowOptions) { o.SkipTaskbar = false },
		"with a frame":   func(o *platform.WindowOptions) { o.Frameless = false },
		"a panel":        func(o *platform.WindowOptions) { o.Panel = true },
		"a flyout":       func(o *platform.WindowOptions) { o.Flyout = &platform.Flyout{} },
		"a child":        func(o *platform.WindowOptions) { o.Parent = &window{} },
	} {
		o := overlay()
		change(&o)
		if overlayWindow(&o) {
			t.Errorf("%s: an overlay", name)
		}
	}
}

// TestLayerMode asks for the keyboard of a layer surface alone as Show
// shows a panel, on demand for an overlay, and, as ShowInactive shows one,
// for none on KWin until the first press, which activates a surface on
// demand as it maps, but on demand elsewhere, where only a press on a
// surface already on demand gives it the keyboard.
func TestLayerMode(t *testing.T) {
	for _, c := range []struct {
		focusable, take, overlay, old, kwin bool
		mode                                int32
		waits                               bool
	}{
		{focusable: true, take: true, mode: keyboardExclusive},
		{focusable: true, take: true, kwin: true, mode: keyboardExclusive},
		{focusable: true, take: true, overlay: true, mode: keyboardOnDemand},
		{focusable: true, take: true, overlay: true, kwin: true, mode: keyboardOnDemand},
		{focusable: true, mode: keyboardOnDemand},
		{focusable: true, overlay: true, mode: keyboardOnDemand},
		{focusable: true, kwin: true, mode: keyboardNone, waits: true},
		{focusable: true, overlay: true, kwin: true, mode: keyboardNone, waits: true},
		// Before gtk-layer-shell 0.6: interactive or not.
		{focusable: true, take: true, old: true, mode: keyboardExclusive},
		{focusable: true, old: true, mode: keyboardNone, waits: true},
		{focusable: true, old: true, kwin: true, mode: keyboardNone, waits: true},
		{focusable: true, take: true, overlay: true, old: true, mode: keyboardNone},
		{focusable: true, overlay: true, old: true, mode: keyboardNone},
		// Non-focusable layer surfaces never request the keyboard.
		{focusable: false, take: true, mode: keyboardNone},
		{focusable: false, take: true, overlay: true, mode: keyboardNone},
		{focusable: false, take: true, kwin: true, mode: keyboardNone},
		{focusable: false, take: true, old: true, mode: keyboardNone},
		{focusable: false, overlay: true, kwin: true, mode: keyboardNone},
	} {
		mode, waits := layerMode(c.focusable, c.take, c.overlay, c.old, c.kwin)
		if mode != c.mode || waits != c.waits {
			t.Errorf("layerMode(focusable %v, take %v, overlay %v, old %v, kwin %v) = %d, %v, want %d, %v", c.focusable, c.take, c.overlay, c.old, c.kwin, mode, waits, c.mode, c.waits)
		}
	}
}

// TestLayerResize stops the edges of a layer surface that the pointer
// resizes at the work area's, as window managers stop a toplevel's, keeps
// the opposite edges where they were, shrinks no edge that was past the
// work area's already, and lets the window's minimum size win.
func TestLayerResize(t *testing.T) {
	area := platform.Rect{X: 0, Y: 0, Width: 1920, Height: 1036}
	free := func(width, height int32) (int32, int32) { return width, height }
	least := func(width, height int32) (int32, int32) { return max(width, 100), max(height, 100) }
	start := platform.Rect{X: 200, Y: 200, Width: 400, Height: 300}
	const (
		northWest, north, east, south, southEast = 0, 1, 4, 6, 7
	)
	for _, c := range []struct {
		name      string
		start     platform.Rect
		edge      int32
		dx, dy    int
		area      platform.Rect
		constrain func(int32, int32) (int32, int32)
		want      platform.Rect
	}{
		{"inside", start, southEast, 50, 60, area, free, platform.Rect{X: 200, Y: 200, Width: 450, Height: 360}},
		{"bottom edge past the work area", start, south, 0, 879, area, free, platform.Rect{X: 200, Y: 200, Width: 400, Height: 836}},
		{"top-left corner past the screen's", start, northWest, -205, -205, area, free, platform.Rect{X: 0, Y: 0, Width: 600, Height: 500}},
		{"right edge past the work area", start, east, 2000, 0, area, free, platform.Rect{X: 200, Y: 200, Width: 1720, Height: 300}},
		{"another output", platform.Rect{X: 2120, Y: 200, Width: 400, Height: 300}, east, 2000, 0, platform.Rect{X: 1920, Width: 1280, Height: 1024}, free, platform.Rect{X: 2120, Y: 200, Width: 1080, Height: 300}},
		{"past the edge already", platform.Rect{X: 200, Y: 900, Width: 400, Height: 300}, south, 0, 50, area, free, platform.Rect{X: 200, Y: 900, Width: 400, Height: 300}},
		{"shrinking past the edge", platform.Rect{X: 200, Y: 900, Width: 400, Height: 300}, south, 0, -50, area, free, platform.Rect{X: 200, Y: 900, Width: 400, Height: 250}},
		{"minimum size", start, north, 0, 500, area, least, platform.Rect{X: 200, Y: 400, Width: 400, Height: 100}},
		{"no work area", start, south, 0, 2000, platform.Rect{}, free, platform.Rect{X: 200, Y: 200, Width: 400, Height: 2300}},
	} {
		if got := layerResize(c.start, c.edge, c.dx, c.dy, c.area, c.constrain); got != c.want {
			t.Errorf("%s: layerResize = %v, want %v", c.name, got, c.want)
		}
	}
}
