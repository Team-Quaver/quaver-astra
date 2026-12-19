//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/egoist/mygo/internal/platform"
)

// gtk4-layer-shell makes panels surfaces of the wlr-layer-shell protocol
// on Wayland compositors that speak it (Sway, Hyprland, KDE Plasma,
// COSMIC…), as launchers there do (Ulauncher, Walker, anyrun), and
// overlays too (overlayWindow), as on-screen displays there are: above
// other windows, full-screen ones too, on the output where they are put,
// out of the taskbar. Wayland lets other windows do none of that. The
// library is optional: without it, or where the compositor does not speak
// the protocol (GNOME), a panel or an overlay is a window as others.
var (
	layerOnce      sync.Once
	layerSupported bool
	// layerLib is gtk4-layer-shell, loaded before GTK (preloadLayerShell).
	layerLib ptr

	gtkLayerIsSupported              func() bool
	gtkLayerInitForWindow            func(w ptr)
	gtkLayerSetNamespace             func(w ptr, namespace *byte)
	gtkLayerSetLayer                 func(w ptr, layer int32)
	gtkLayerSetAnchor                func(w ptr, edge int32, anchor bool)
	gtkLayerSetMargin                func(w ptr, edge int32, margin int32)
	gtkLayerSetMonitor               func(w ptr, monitor ptr)
	gtkLayerSetKeyboardMode          func(w ptr, mode int32)
	gtkLayerSetExclusiveZone         func(w ptr, zone int32)
	gtkLayerSetKeyboardInteractivity func(w ptr, v bool) // never set: gtk4-layer-shell has modes
)

// preloadLayerShell loads gtk4-layer-shell before GTK, on Wayland, where
// it is installed: it stands in for some functions of libwayland-client,
// and must come before it to. Where it is not, panels and overlays are
// windows as others.
func preloadLayerShell() {
	if os.Getenv("WAYLAND_DISPLAY") == "" && os.Getenv("XDG_SESSION_TYPE") != "wayland" {
		return
	}
	if backend := os.Getenv("GDK_BACKEND"); backend != "" && !strings.HasPrefix(backend, "wayland") && !strings.Contains(backend, "*") {
		return
	}
	layerLib, _ = open("libgtk4-layer-shell.so.0")
}

const (
	layerOverlay = 3 // GTK_LAYER_SHELL_LAYER_OVERLAY

	edgeLeft = 0 // GtkLayerShellEdge
	edgeTop  = 2

	keyboardNone      = 0 // GtkLayerShellKeyboardMode
	keyboardExclusive = 1
	keyboardOnDemand  = 2
)

// loadLayerShell loads gtk-layer-shell once, and reports whether panels
// and overlays can be layer surfaces.
func loadLayerShell() bool {
	layerOnce.Do(func() {
		lib := layerLib
		if lib == 0 {
			return
		}
		ok := bind(lib, &gtkLayerIsSupported, "gtk_layer_is_supported") &&
			bind(lib, &gtkLayerInitForWindow, "gtk_layer_init_for_window") &&
			bind(lib, &gtkLayerSetNamespace, "gtk_layer_set_namespace") &&
			bind(lib, &gtkLayerSetLayer, "gtk_layer_set_layer") &&
			bind(lib, &gtkLayerSetAnchor, "gtk_layer_set_anchor") &&
			bind(lib, &gtkLayerSetMargin, "gtk_layer_set_margin") &&
			bind(lib, &gtkLayerSetMonitor, "gtk_layer_set_monitor") &&
			bind(lib, &gtkLayerSetExclusiveZone, "gtk_layer_set_exclusive_zone") &&
			bind(lib, &gtkLayerSetKeyboardMode, "gtk_layer_set_keyboard_mode")
		layerSupported = ok && gtkLayerIsSupported()
	})
	return layerSupported
}

// initLayer makes a new panel a layer surface where it can be one, before
// GTK realizes it, and reports whether it did. Without a position, the
// compositor centers it on the output it chooses, the one the user is on.
func (w *window) initLayer() bool {
	if w.b.onX11 || !loadLayerShell() {
		return false
	}
	gtkLayerInitForWindow(w.win)
	// The namespace tells compositors' rules which surfaces are the app's.
	name := w.b.name
	if name == "" {
		name = filepath.Base(os.Args[0])
	}
	gtkLayerSetNamespace(w.win, cs(name))
	gtkLayerSetLayer(w.win, layerOverlay)
	w.layer = true
	w.layerKeyboard(true)
	if !w.opts.Center {
		w.placeLayer(w.opts.X, w.opts.Y)
	}
	return true
}

// overlayWindow tells whether a window is one that floats above what the
// user watches, as subtitles, a desktop pet or a timer: always on top, out
// of the taskbar, without a frame, and nobody's child. Under Wayland,
// which ignores keep-above, initOverlay makes it a layer surface.
func overlayWindow(o *platform.WindowOptions) bool {
	return o.AlwaysOnTop && o.SkipTaskbar && o.Frameless && !o.Panel && o.Flyout == nil && o.Parent == nil
}

// initOverlay makes a new always-on-top window a layer surface where it can
// be one, before GTK realizes it, and reports whether it did: on the
// overlay layer, above full-screen windows too, where the window's bounds
// put it on its output, whatever the desktop's panels reserve, and taking
// the keyboard only when clicked.
func (w *window) initOverlay() bool {
	w.overlay = true
	if !w.initLayer() {
		w.overlay = false
		return false
	}
	gtkLayerSetExclusiveZone(w.win, -1)
	return true
}

// layerKeyboard asks for the keyboard of a layer surface as it shows,
// or not, as ShowInactive shows it (layerMode).
func (w *window) layerKeyboard(take bool) {
	old := gtkLayerSetKeyboardMode == nil
	var mode int32
	mode, w.layerWaits = layerMode(w.opts.Focusable, take, w.overlay, old, w.b.onKWin)
	if old {
		gtkLayerSetKeyboardInteractivity(w.win, mode == keyboardExclusive)
	} else {
		gtkLayerSetKeyboardMode(w.win, mode)
	}
}

// layerMode is the keyboard mode a layer surface asks for as it shows, and
// whether it waits for the first press on it to take the keyboard
// (layerPressed). A non-focusable window never requests the keyboard.
// Compositors give the keyboard to a surface that asks for
// it alone (exclusive), and Sway takes it back from a surface that goes from
// one to the other: a panel keeps the keyboard while it shows, as launchers
// do, which blurs it only as it hides. An overlay never asks for it: it
// takes it on demand, so that the app under it keeps the keyboard. Sway
// gives the keyboard to a surface on demand at a press on it, and only if it
// was on demand already, but KWin activates it as it maps, and as it goes on
// demand: on KWin, one that shows inactive takes none until the first press
// on it. Before gtk-layer-shell 0.6, which has no mode on demand, a panel
// that shows inactive asks for the keyboard alone at the first press on it,
// which every compositor gives it then, and an overlay never takes it.
func layerMode(focusable, take, overlay, old, kwin bool) (mode int32, waits bool) {
	switch {
	case !focusable:
		return keyboardNone, false
	case old && overlay:
		return keyboardNone, false
	case old && take:
		return keyboardExclusive, false
	case old, !take && kwin:
		return keyboardNone, true
	case overlay, !take:
		return keyboardOnDemand, false
	default:
		return keyboardExclusive, false
	}
}

// layerPressed lets a layer surface shown inactive take the keyboard, as a
// press on any other window gives it, once the user presses on it.
func (w *window) layerPressed() {
	if !w.opts.Focusable || !w.layerWaits {
		return
	}
	w.layerWaits = false
	switch {
	case gtkLayerSetKeyboardMode != nil:
		gtkLayerSetKeyboardMode(w.win, keyboardOnDemand)
	case !w.overlay:
		gtkLayerSetKeyboardInteractivity(w.win, true)
	}
}

// placeLayer puts a layer surface's top-left corner at x, y, on the output
// there, with margins from that output's top and left edges.
func (w *window) placeLayer(x, y int) {
	m := monitorAt(x, y)
	var g gdkRectangle
	gdkMonitorGetGeometry(m, &g)
	gtkLayerSetMonitor(w.win, m)
	gtkLayerSetAnchor(w.win, edgeTop, true)
	gtkLayerSetAnchor(w.win, edgeLeft, true)
	gtkLayerSetMargin(w.win, edgeTop, int32(y)-g.Y)
	gtkLayerSetMargin(w.win, edgeLeft, int32(x)-g.X)
	w.layerAt = &platform.Point{X: x, Y: y}
}

// centerLayer lets the compositor center a layer surface on its output.
func (w *window) centerLayer() {
	gtkLayerSetAnchor(w.win, edgeTop, false)
	gtkLayerSetAnchor(w.win, edgeLeft, false)
	w.layerAt = nil
}

// setLayerBounds places and sizes a layer surface.
func (w *window) setLayerBounds(r platform.Rect) {
	width, height := w.constrain(int32(r.Width), int32(r.Height))
	w.placeLayer(r.X, r.Y)
	w.sizeLayer(width, height)
}

// sizeLayer sizes a layer surface, which gtk-layer-shell sizes as the
// window asks to be, not by its default size.
func (w *window) sizeLayer(width, height int32) {
	gtkWidgetSetSizeRequest(w.win, width, height)
	gtkWindowSetDefaultSize(w.win, width, height)
}

// layerMove is a move of a layer surface by the pointer, or a resize from
// one of its edges, which the compositor does for toplevels only.
type layerMove struct {
	edge  int32         // the GdkWindowEdge resized, or -1 to move
	start platform.Rect // the bounds as the button pressed
}

// moveLayer moves or resizes a layer surface after the pointer while the
// button stays down, and reports whether it still does. The pointer's
// coordinates count from the surface, which moves under it: it has gone
// as far as the surface moved, and as the pointer moved in it since the
// press.
func (w *window) moveLayer(x, y float64, state uint32) bool {
	if state&(1<<8) == 0 { // GDK_BUTTON1_MASK
		w.layerMove = nil
		return false
	}
	m, now := w.layerMove, w.layerBounds()
	dx := now.X - m.start.X + int(math.Round(x-w.press.x))
	dy := now.Y - m.start.Y + int(math.Round(y-w.press.y))
	r := m.start
	if m.edge < 0 {
		r.X, r.Y = r.X+dx, r.Y+dy
	} else {
		// GdkWindowEdge: NORTH_WEST 0, NORTH 1, NORTH_EAST 2, WEST 3,
		// EAST 4, SOUTH_WEST 5, SOUTH 6, SOUTH_EAST 7.
		e := m.edge
		west, east := e == 0 || e == 3 || e == 5, e == 2 || e == 4 || e == 7
		north, south := e <= 2, e >= 5
		switch {
		case west:
			r.Width -= dx
		case east:
			r.Width += dx
		}
		switch {
		case north:
			r.Height -= dy
		case south:
			r.Height += dy
		}
		width, height := w.constrain(int32(r.Width), int32(r.Height))
		r.Width, r.Height = int(width), int(height)
		// The opposite edges stay where they were.
		if west {
			r.X = m.start.X + m.start.Width - r.Width
		}
		if north {
			r.Y = m.start.Y + m.start.Height - r.Height
		}
	}
	if r.X != now.X || r.Y != now.Y {
		w.placeLayer(r.X, r.Y)
		w.h.Moved() // Wayland tells no window where it is: the move does
	}
	if m.edge >= 0 && (r.Width != now.Width || r.Height != now.Height) {
		w.sizeLayer(int32(r.Width), int32(r.Height))
	}
	return true
}

// layerBounds returns where a layer surface is: where it was put, or the
// middle of its output, as the compositor centers it.
func (w *window) layerBounds() platform.Rect {
	width, height := w.size()
	r := platform.Rect{Width: int(width), Height: int(height)}
	if p := w.layerAt; p != nil {
		r.X, r.Y = p.X, p.Y
		return r
	}
	var m ptr
	if s := w.gdkSurface(); s != 0 && gtkWidgetGetMapped(w.win) {
		m = gdkDisplayGetMonitorAtSurface(gdkDisplayGetDefault(), s)
	}
	if m == 0 {
		m = primaryMonitor()
	}
	if m == 0 {
		return r
	}
	var g gdkRectangle
	gdkMonitorGetGeometry(m, &g)
	r.X, r.Y = int(g.X)+(int(g.Width)-r.Width)/2, int(g.Y)+(int(g.Height)-r.Height)/2
	return r
}
