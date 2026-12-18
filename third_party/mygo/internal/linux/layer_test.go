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
