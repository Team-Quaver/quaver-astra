//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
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
	w.b.ensureRelPointer(0)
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

// setLayerKeyboardMode applies a wlr-layer-shell keyboard interactivity mode.
func (w *window) setLayerKeyboardMode(mode int32, old bool) {
	if old {
		gtkLayerSetKeyboardInteractivity(w.win, mode == keyboardExclusive)
	} else {
		gtkLayerSetKeyboardMode(w.win, mode)
	}
}

// layerKeyboard asks for the keyboard of a layer surface as it shows,
// or not, as ShowInactive shows it (layerMode).
func (w *window) layerKeyboard(take bool) {
	old := gtkLayerSetKeyboardMode == nil
	var mode int32
	mode, w.layerWaits = layerMode(w.opts.Focusable, take, w.overlay, old, w.b.onKWin)
	w.layerRestore = false
	w.setLayerKeyboardMode(mode, old)
}

// layerBlur releases keyboard focus from a layer surface without hiding it
// (layerBlurMode).
func (w *window) layerBlur() {
	if w.closed || !w.opts.Focusable {
		return
	}
	old := gtkLayerSetKeyboardMode == nil
	active := gtkWidgetGetMapped(w.win) && gtkWindowIsActive(w.win)
	var mode int32
	mode, w.layerWaits, w.layerRestore = layerBlurMode(w.opts.Focusable, active, w.overlay, old, w.b.onKWin)
	w.setLayerKeyboardMode(mode, old)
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

// layerBlurMode returns the keyboard mode a layer surface sets on Blur,
// whether it waits for the next press to take the keyboard (layerPressed),
// and whether it restores keyboardOnDemand once the compositor drops keyboard
// focus (layerBlurred). A non-focusable surface stays keyboardNone. On KWin
// and before gtk-layer-shell 0.6, Blur drops to keyboardNone and waits for
// the next press to restore focusability (on KWin, switching to
// keyboardOnDemand activates the surface immediately). On other compositors,
// an active layer surface may already be in keyboardOnDemand (after a click
// or on an overlay), so Blur drops to keyboardNone until keyboard leave
// (cbActive), and layerBlurred then restores keyboardOnDemand so a single
// click can focus it again; an inactive surface moves to keyboardOnDemand.
func layerBlurMode(focusable, active, overlay, old, kwin bool) (mode int32, waits, restore bool) {
	switch {
	case !focusable:
		return keyboardNone, false, false
	case old && overlay:
		return keyboardNone, false, false
	case old, kwin:
		return keyboardNone, true, false
	case active:
		return keyboardNone, false, true
	default:
		return keyboardOnDemand, false, false
	}
}

// layerBlurred restores on-demand keyboard interactivity once the compositor
// has released keyboard focus from a blurred layer surface.
func (w *window) layerBlurred() {
	if !w.layerRestore || !w.opts.Focusable || w.closed {
		return
	}
	w.layerRestore = false
	if gtkLayerSetKeyboardMode != nil {
		gtkLayerSetKeyboardMode(w.win, keyboardOnDemand)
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
	if m != 0 {
		gdkMonitorGetGeometry(m, &g)
		gtkLayerSetMonitor(w.win, m)
	}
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
	edge     int32           // the GdkWindowEdge resized, or -1 to move
	start    platform.Rect   // the bounds as the button pressed
	area     platform.Rect   // the work area of its output, which a resize stays in
	monitors []platform.Rect // outputs' geometries, clamping unclipped relative deltas
	pressX   float64         // global pointer position at button press
	pressY   float64
	cursorX  float64 // tracked global pointer position from relative motion
	cursorY  float64
	rel      bool // zwp_relative_pointer_v1 has delivered motion for this gesture
}

// startLayerMove starts moving a layer surface after the pointer, or
// resizing it from an edge (a GdkWindowEdge, or -1 to move). sx and sy are
// the pointer's current surface-local coordinates before the surface moves.
func (w *window) startLayerMove(edge int32, sx, sy float64) {
	w.endLayerMove()
	if w.b != nil {
		w.b.ensureRelPointer(w.press.device)
	}
	start := w.layerBounds()
	m := &layerMove{
		edge:     edge,
		start:    start,
		monitors: monitorRects(),
		pressX:   float64(start.X) + w.press.x,
		pressY:   float64(start.Y) + w.press.y,
		cursorX:  float64(start.X) + sx,
		cursorY:  float64(start.Y) + sy,
	}
	if edge >= 0 {
		m.area = w.layerArea(start)
	}
	w.layerMove = m
	if w.b != nil {
		w.b.layerMoving = w
	}
}

// endLayerMove clears an active move or resize of a layer surface.
func (w *window) endLayerMove() {
	w.layerMove = nil
	if w.b != nil && w.b.layerMoving == w {
		w.b.layerMoving = nil
	}
}

// layerArea returns the work area of the output a layer surface is on,
// which the compositor does not keep a surface it resizes in, as it does
// a toplevel.
func (w *window) layerArea(r platform.Rect) platform.Rect {
	var m ptr
	if s := w.gdkSurface(); s != 0 && gtkWidgetGetMapped(w.win) {
		m = gdkDisplayGetMonitorAtSurface(gdkDisplayGetDefault(), s)
	}
	if m == 0 {
		m = monitorAt(r.X+r.Width/2, r.Y+r.Height/2)
	}
	if m == 0 {
		return platform.Rect{}
	}
	g := workArea(m)
	return platform.Rect{X: int(g.X), Y: int(g.Y), Width: int(g.Width), Height: int(g.Height)}
}

// bounds returns the target bounds for a pointer displacement of (dx, dy)
// since the button press.
func (m *layerMove) bounds(dx, dy int, constrain func(int32, int32) (int32, int32)) platform.Rect {
	if m.edge < 0 {
		r := m.start
		r.X += dx
		r.Y += dy
		return r
	}
	return layerResize(m.start, m.edge, dx, dy, m.area, constrain)
}

// advanceRelative advances the tracked pointer by a relative delta (dx, dy)
// in logical compositor coordinates, clamping at the outputs' edges, and
// returns the resulting bounds.
func (m *layerMove) advanceRelative(dx, dy float64, constrain func(int32, int32) (int32, int32)) platform.Rect {
	m.rel = true
	m.cursorX, m.cursorY = clampPointToRects(m.cursorX+dx, m.cursorY+dy, m.monitors)
	return m.bounds(int(math.Round(m.cursorX-m.pressX)), int(math.Round(m.cursorY-m.pressY)), constrain)
}

// advanceLocal computes bounds from surface-local pointer coordinates when
// relative motion has not driven this gesture, reporting whether it did.
func (m *layerMove) advanceLocal(now platform.Rect, pressX, pressY, x, y float64, constrain func(int32, int32) (int32, int32)) (platform.Rect, bool) {
	if m.rel {
		return now, false
	}
	dx := now.X - m.start.X + int(math.Round(x-pressX))
	dy := now.Y - m.start.Y + int(math.Round(y-pressY))
	return m.bounds(dx, dy, constrain), true
}

// applyLayerRect moves and/or resizes a layer surface to r.
func (w *window) applyLayerRect(r platform.Rect) {
	m := w.layerMove
	if m == nil {
		return
	}
	now := w.layerBounds()
	if r.X != now.X || r.Y != now.Y {
		w.placeLayer(r.X, r.Y)
		w.h.Moved() // Wayland tells no window where it is: the move does
		if w.closed || w.layerMove == nil {
			return
		}
	}
	if m.edge >= 0 && (r.Width != now.Width || r.Height != now.Height) {
		w.sizeLayer(int32(r.Width), int32(r.Height))
	}
}

// applyLayerMove updates a layer surface's bounds for a pointer displacement
// of (dx, dy) since the button press.
func (w *window) applyLayerMove(dx, dy int) {
	if m := w.layerMove; m != nil {
		w.applyLayerRect(m.bounds(dx, dy, w.constrain))
	}
}

// relativeLayerMove advances an active layer move or resize by a relative
// pointer delta (dx, dy) in logical compositor coordinates. Because relative
// motion is independent of the surface's origin, it works uniformly on
// compositors whose button grab keeps the initial surface origin (Sway) and
// those that rebase surface-local coordinates asynchronously after
// set_margin commits (Hyprland, KWin, labwc).
func (w *window) relativeLayerMove(dx, dy float64) {
	if m := w.layerMove; m != nil {
		w.applyLayerRect(m.advanceRelative(dx, dy, w.constrain))
	}
}

// moveLayer moves or resizes a layer surface after the pointer while the
// button stays down, and reports whether it still does. When relative
// pointer events drive the gesture, wl_pointer.motion only checks that the
// button is still held and consumes the event. Without relative motion
// (absolute pointers on compositors that rebase surface-local coordinates,
// or compositors without zwp_relative_pointer_manager_v1), it falls back to
// surface-local coordinates.
func (w *window) moveLayer(x, y float64, state uint32) bool {
	if state&(1<<8) == 0 { // GDK_BUTTON1_MASK
		w.endLayerMove()
		return false
	}
	m := w.layerMove
	if m == nil {
		return false
	}
	if r, ok := m.advanceLocal(w.layerBounds(), w.press.x, w.press.y, x, y, w.constrain); ok {
		w.applyLayerRect(r)
	}
	return true
}

// clampPointToRects returns the point in rects closest to (x, y), or
// (x, y) unchanged when rects has no non-empty rectangle. That mirrors the
// compositor's output-layout cursor clamping so pushing a pointer into a
// screen edge does not accumulate unclipped relative motion past the edge.
func clampPointToRects(x, y float64, rects []platform.Rect) (float64, float64) {
	bestX, bestY, bestDist := x, y, math.MaxFloat64
	found := false
	for _, r := range rects {
		if r.Width <= 0 || r.Height <= 0 {
			continue
		}
		cx := min(max(x, float64(r.X)), float64(r.X+r.Width))
		cy := min(max(y, float64(r.Y)), float64(r.Y+r.Height))
		if cx == x && cy == y {
			return x, y
		}
		dx, dy := cx-x, cy-y
		if d := dx*dx + dy*dy; !found || d < bestDist {
			bestX, bestY, bestDist, found = cx, cy, d, true
		}
	}
	return bestX, bestY
}

// Wayland zwp_relative_pointer_manager_v1 / zwp_relative_pointer_v1 bindings,
// loaded lazily only when a layer surface is used.
type wlMessage struct {
	name      *byte
	signature *byte
	types     *ptr
}

type wlInterface struct {
	name        *byte
	version     int32
	methodCount int32
	methods     *wlMessage
	eventCount  int32
	events      *wlMessage
}

var (
	wlNameRelMgr   = []byte("zwp_relative_pointer_manager_v1\x00")
	wlNameRelPtr   = []byte("zwp_relative_pointer_v1\x00")
	wlMsgDestroy   = []byte("destroy\x00")
	wlMsgGetRelPtr = []byte("get_relative_pointer\x00")
	wlMsgRelMotion = []byte("relative_motion\x00")
	wlSigEmpty     = []byte("\x00")
	wlSigNO        = []byte("no\x00")
	wlSigUUFFFF    = []byte("uuffff\x00")

	wlRelTypes        [8]ptr
	wlRelMgrRequests  [2]wlMessage
	wlRelMgrInterface wlInterface
	wlRelPtrRequests  [1]wlMessage
	wlRelPtrEvents    [1]wlMessage
	wlRelPtrInterface wlInterface

	relPtrOnce   sync.Once
	relPtrReady  bool
	relPtrMgr    ptr // zwp_relative_pointer_manager_v1
	relPtrObj    ptr // zwp_relative_pointer_v1
	relPtrDevice ptr // wl_pointer currently bound to relPtrObj

	cbWLRegistry  ptr
	cbWLRelMotion ptr

	symGdkWaylandDisplayGetWlDisplay ptr
	symGdkWaylandDeviceGetWlPointer  ptr

	wlRegistryInterface         ptr
	symWlDisplayCreateQueue     ptr
	symWlDisplayRoundtripQueue  ptr
	symWlEventQueueDestroy      ptr
	symWlProxyCreateWrapper     ptr
	symWlProxyWrapperDestroy    ptr
	symWlProxySetQueue          ptr
	symWlProxyDestroy           ptr
	symWlProxyAddDispatcher     ptr
	symWlProxyMarshalArrayFlags ptr
)

func wlSym(lib ptr, dst *ptr, name string) bool {
	s, err := purego.Dlsym(lib, name)
	if err != nil || s == 0 {
		return false
	}
	*dst = s
	return true
}

func wlMarshal(p ptr, opcode uint32, iface ptr, version, flags uint32, args *uint64) ptr {
	r, _, _ := purego.SyscallN(symWlProxyMarshalArrayFlags, p, ptr(opcode), iface, ptr(version), ptr(flags), ptr(unsafe.Pointer(args)))
	return r
}

// initRelPointer binds libwayland-client and zwp_relative_pointer_manager_v1
// once on the main thread, on a temporary queue so GTK's default queue is
// not dispatched re-entrantly.
func (b *Backend) initRelPointer() {
	relPtrOnce.Do(func() {
		if b == nil || !b.onWayland {
			return
		}
		if !wlSym(libGDK, &symGdkWaylandDisplayGetWlDisplay, "gdk_wayland_display_get_wl_display") ||
			!wlSym(libGDK, &symGdkWaylandDeviceGetWlPointer, "gdk_wayland_device_get_wl_pointer") {
			return
		}
		libWL, err := open("libwayland-client.so.0")
		if err != nil {
			return
		}
		var wlPtrIface ptr
		if !wlSym(libWL, &wlPtrIface, "wl_pointer_interface") ||
			!wlSym(libWL, &wlRegistryInterface, "wl_registry_interface") ||
			!wlSym(libWL, &symWlDisplayCreateQueue, "wl_display_create_queue") ||
			!wlSym(libWL, &symWlDisplayRoundtripQueue, "wl_display_roundtrip_queue") ||
			!wlSym(libWL, &symWlEventQueueDestroy, "wl_event_queue_destroy") ||
			!wlSym(libWL, &symWlProxyCreateWrapper, "wl_proxy_create_wrapper") ||
			!wlSym(libWL, &symWlProxyWrapperDestroy, "wl_proxy_wrapper_destroy") ||
			!wlSym(libWL, &symWlProxySetQueue, "wl_proxy_set_queue") ||
			!wlSym(libWL, &symWlProxyDestroy, "wl_proxy_destroy") ||
			!wlSym(libWL, &symWlProxyAddDispatcher, "wl_proxy_add_dispatcher") ||
			!wlSym(libWL, &symWlProxyMarshalArrayFlags, "wl_proxy_marshal_array_flags") {
			return
		}

		wlRelTypes[6] = uintptr(unsafe.Pointer(&wlRelPtrInterface))
		wlRelTypes[7] = wlPtrIface
		wlRelMgrRequests = [2]wlMessage{
			{&wlMsgDestroy[0], &wlSigEmpty[0], &wlRelTypes[0]},
			{&wlMsgGetRelPtr[0], &wlSigNO[0], &wlRelTypes[6]},
		}
		wlRelMgrInterface = wlInterface{
			name:        &wlNameRelMgr[0],
			version:     1,
			methodCount: 2,
			methods:     &wlRelMgrRequests[0],
		}
		wlRelPtrRequests = [1]wlMessage{
			{&wlMsgDestroy[0], &wlSigEmpty[0], &wlRelTypes[0]},
		}
		wlRelPtrEvents = [1]wlMessage{
			{&wlMsgRelMotion[0], &wlSigUUFFFF[0], &wlRelTypes[0]},
		}
		wlRelPtrInterface = wlInterface{
			name:        &wlNameRelPtr[0],
			version:     1,
			methodCount: 1,
			methods:     &wlRelPtrRequests[0],
			eventCount:  1,
			events:      &wlRelPtrEvents[0],
		}

		cbWLRegistry = purego.NewCallback(func(dispData, target ptr, opcode uint32, msg, args ptr) int32 {
			if opcode != 0 || relPtrMgr != 0 { // WL_REGISTRY_GLOBAL
				return 0
			}
			name := uint32(*at[uint64](args, 0))
			if goStr(*at[ptr](args, 8)) != "zwp_relative_pointer_manager_v1" {
				return 0
			}
			bindArgs := [4]uint64{
				uint64(name),
				uint64(uintptr(unsafe.Pointer(&wlNameRelMgr[0]))),
				1,
				0,
			}
			relPtrMgr = wlMarshal(target, 0, uintptr(unsafe.Pointer(&wlRelMgrInterface)), 1, 0, &bindArgs[0])
			return 0
		})
		cbWLRelMotion = purego.NewCallback(func(dispData, target ptr, opcode uint32, msg, args ptr) int32 {
			if opcode != 0 { // ZWP_RELATIVE_POINTER_V1_RELATIVE_MOTION
				return 0
			}
			if theBackend != nil && theBackend.layerMoving != nil {
				dx := float64(int32(*at[uint64](args, 16))) / 256
				dy := float64(int32(*at[uint64](args, 24))) / 256
				theBackend.layerMoving.relativeLayerMove(dx, dy)
			}
			return 0
		})

		display := gdkDisplayGetDefault()
		if display == 0 {
			return
		}
		wlDisplay, _, _ := purego.SyscallN(symGdkWaylandDisplayGetWlDisplay, display)
		if wlDisplay == 0 {
			return
		}
		queue, _, _ := purego.SyscallN(symWlDisplayCreateQueue, wlDisplay)
		if queue == 0 {
			return
		}
		wrapper, _, _ := purego.SyscallN(symWlProxyCreateWrapper, wlDisplay)
		if wrapper == 0 {
			purego.SyscallN(symWlEventQueueDestroy, queue)
			return
		}
		purego.SyscallN(symWlProxySetQueue, wrapper, queue)
		getRegArgs := [1]uint64{0}
		reg := wlMarshal(wrapper, 1 /*WL_DISPLAY_GET_REGISTRY*/, wlRegistryInterface, 1, 0, &getRegArgs[0])
		if reg != 0 {
			purego.SyscallN(symWlProxyAddDispatcher, reg, cbWLRegistry, 0, 0)
			purego.SyscallN(symWlDisplayRoundtripQueue, wlDisplay, queue)
			if relPtrMgr != 0 {
				purego.SyscallN(symWlProxySetQueue, relPtrMgr, 0) // default queue, dispatched by GTK
			}
			purego.SyscallN(symWlProxyDestroy, reg)
		}
		purego.SyscallN(symWlProxyWrapperDestroy, wrapper)
		purego.SyscallN(symWlEventQueueDestroy, queue)
		relPtrReady = relPtrMgr != 0
	})
}

// ensureRelPointer ensures a zwp_relative_pointer_v1 listener is attached to
// the wl_pointer of device (or the default seat's pointer when device is 0).
func (b *Backend) ensureRelPointer(device ptr) {
	b.initRelPointer()
	if !relPtrReady {
		return
	}
	var wp ptr
	if device != 0 {
		wp, _, _ = purego.SyscallN(symGdkWaylandDeviceGetWlPointer, device)
	}
	if wp == 0 {
		if d := gdkDisplayGetDefault(); d != 0 {
			if seat := gdkDisplayGetDefaultSeat(d); seat != 0 {
				if p := gdkSeatGetPointer(seat); p != 0 {
					wp, _, _ = purego.SyscallN(symGdkWaylandDeviceGetWlPointer, p)
				}
			}
		}
	}
	if wp == 0 || wp == relPtrDevice {
		return
	}
	if relPtrObj != 0 {
		wlMarshal(relPtrObj, 0 /*destroy*/, 0, 1, 1 /*WL_MARSHAL_FLAG_DESTROY*/, nil)
		relPtrObj = 0
		relPtrDevice = 0
	}
	getArgs := [2]uint64{0, uint64(wp)}
	obj := wlMarshal(relPtrMgr, 1 /*get_relative_pointer*/, uintptr(unsafe.Pointer(&wlRelPtrInterface)), 1, 0, &getArgs[0])
	if obj == 0 {
		return
	}
	purego.SyscallN(symWlProxyAddDispatcher, obj, cbWLRelMotion, 0, 0)
	relPtrObj = obj
	relPtrDevice = wp
}

// layerResize returns the bounds of a layer surface resized from an edge
// (a GdkWindowEdge) by dx, dy since the press, when it had the bounds
// start. The opposite edges stay where they were, and the edges it moves
// stop at the work area's, as window managers stop a toplevel's, unless
// they were past them already: the surface shrinks no edge to keep in it.
// constrain applies the window's minimum and maximum sizes, which win.
func layerResize(start platform.Rect, edge int32, dx, dy int, area platform.Rect, constrain func(width, height int32) (int32, int32)) platform.Rect {
	// GdkWindowEdge: NORTH_WEST 0, NORTH 1, NORTH_EAST 2, WEST 3,
	// EAST 4, SOUTH_WEST 5, SOUTH 6, SOUTH_EAST 7.
	west, east := edge == 0 || edge == 3 || edge == 5, edge == 2 || edge == 4 || edge == 7
	north, south := edge <= 2, edge >= 5
	r := start
	// The farthest an edge goes is the work area's edge, or where it was.
	limit := func(size, room int) int {
		if area.Width <= 0 || area.Height <= 0 {
			return size
		}
		return min(size, max(room, 0))
	}
	switch {
	case west:
		r.Width = limit(r.Width-dx, max(start.X+start.Width-area.X, start.Width))
	case east:
		r.Width = limit(r.Width+dx, max(area.X+area.Width-start.X, start.Width))
	}
	switch {
	case north:
		r.Height = limit(r.Height-dy, max(start.Y+start.Height-area.Y, start.Height))
	case south:
		r.Height = limit(r.Height+dy, max(area.Y+area.Height-start.Y, start.Height))
	}
	width, height := constrain(int32(r.Width), int32(r.Height))
	r.Width, r.Height = int(width), int(height)
	if west {
		r.X = start.X + start.Width - r.Width
	}
	if north {
		r.Y = start.Y + start.Height - r.Height
	}
	return r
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
