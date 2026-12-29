//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"encoding/binary"
	"image"
	"image/draw"
	"os"
	"unsafe"

	"github.com/ebitengine/purego"
)

// GTK 4 dropped what X11 alone has, and Wayland has not: positions,
// keeping a window above others or out of the taskbar, the hints of
// windows' types, global key grabs. On X11, xlib does those through Xlib
// beside GDK, on GDK's own connection (gdk_x11_display_get_xdisplay) and
// the X windows of its surfaces (gdk_x11_surface_get_xid), with the
// window manager's conventions (EWMH). GDK's X11 display reports every X
// event it reads through its xevent signal, which hotkeys and windows'
// moves come through, in place of GTK 3's event filters. On Wayland none
// of it loads.
var xlib struct {
	ok      bool
	lib     ptr    // libX11
	display ptr    // the GdkDisplay
	dpy     ptr    // its Display
	root    uint64 // the root window
	screen  ptr    // its GdkX11Screen

	stringToKeysym       func(name *byte) uint64
	keysymToKeycode      func(dpy ptr, keysym uint64) uint8
	grabKey              func(dpy ptr, keycode int32, modifiers uint32, window uint64, ownerEvents bool, pointerMode, keyboardMode int32) int32
	ungrabKey            func(dpy ptr, keycode int32, modifiers uint32, window uint64) int32
	defaultRoot          func(dpy ptr) uint64
	flush                func(dpy ptr) int32
	moveWindow           func(dpy ptr, w uint64, x, y int32) int32
	nextRequest          func(dpy ptr) uint64
	translateCoordinates func(dpy ptr, src, dst uint64, x, y int32, dx, dy *int32, child *uint64) bool
	getGeometry          func(dpy ptr, d uint64, root *uint64, x, y *int32, width, height, border, depth *uint32) int32
	getWindowProperty    func(dpy ptr, w, prop uint64, offset, length int64, del bool, reqType uint64, actualType *uint64, actualFormat *int32, nitems, after *uint64, data *ptr) int32
	changeProperty       func(dpy ptr, w, prop, typ uint64, format, mode int32, data unsafe.Pointer, n int32) int32
	deleteProperty       func(dpy ptr, w, prop uint64) int32
	sendEvent            func(dpy ptr, w uint64, propagate bool, mask int64, event unsafe.Pointer) int32
	queryPointer         func(dpy ptr, w uint64, root, child *uint64, rootX, rootY, winX, winY *int32, mask *uint32) bool
	free                 func(p ptr) int32
	getWMNormalHints     func(dpy ptr, w uint64, hints unsafe.Pointer, supplied *int64) int32
	setWMNormalHints     func(dpy ptr, w uint64, hints unsafe.Pointer)
	getWMHints           func(dpy ptr, w uint64) ptr
	setWMHints           func(dpy ptr, w uint64, hints ptr) int32

	xdisplay        func(display ptr) ptr
	getScreen       func(display ptr) ptr
	wmName          func(screen ptr) ptr
	errorTrapPush   func(display ptr)
	errorTrapPop    func(display ptr) int32
	errorTrapPopIgn func(display ptr)
	atom            func(display ptr, name *byte) uint64
	setSkipTaskbar  func(surface ptr, v bool)
	setSkipPager    func(surface ptr, v bool)
	setUrgency      func(surface ptr, v bool)
	moveToDesktop   func(surface ptr, desktop uint32)
	moveToCurrent   func(surface ptr)
	monitorWorkarea func(monitor ptr, r *gdkRectangle)
	primaryMonitor  func(display ptr) ptr
	serverTime      func(surface ptr) uint32
	setUserTime     func(surface ptr, time uint32)
}

var cbXEvent ptr

// loadXlib binds Xlib and GDK's X11 functions, on GDK's X11 display, and
// reports whether they are all there.
func loadXlib(display ptr) bool {
	x := &xlib
	lib, err := open("libX11.so.6")
	if err != nil {
		return false
	}
	ok := bind(lib, &x.stringToKeysym, "XStringToKeysym") &&
		bind(lib, &x.keysymToKeycode, "XKeysymToKeycode") &&
		bind(lib, &x.grabKey, "XGrabKey") &&
		bind(lib, &x.ungrabKey, "XUngrabKey") &&
		bind(lib, &x.defaultRoot, "XDefaultRootWindow") &&
		bind(lib, &x.flush, "XFlush") &&
		bind(lib, &x.moveWindow, "XMoveWindow") &&
		bind(lib, &x.nextRequest, "XNextRequest") &&
		bind(lib, &x.translateCoordinates, "XTranslateCoordinates") &&
		bind(lib, &x.getGeometry, "XGetGeometry") &&
		bind(lib, &x.getWindowProperty, "XGetWindowProperty") &&
		bind(lib, &x.changeProperty, "XChangeProperty") &&
		bind(lib, &x.deleteProperty, "XDeleteProperty") &&
		bind(lib, &x.sendEvent, "XSendEvent") &&
		bind(lib, &x.queryPointer, "XQueryPointer") &&
		bind(lib, &x.free, "XFree") &&
		bind(lib, &x.getWMNormalHints, "XGetWMNormalHints") &&
		bind(lib, &x.setWMNormalHints, "XSetWMNormalHints") &&
		bind(lib, &x.getWMHints, "XGetWMHints") &&
		bind(lib, &x.setWMHints, "XSetWMHints") &&
		bind(libGDK, &x.xdisplay, "gdk_x11_display_get_xdisplay") &&
		bind(libGDK, &x.getScreen, "gdk_x11_display_get_screen") &&
		bind(libGDK, &x.wmName, "gdk_x11_screen_get_window_manager_name") &&
		bind(libGDK, &x.errorTrapPush, "gdk_x11_display_error_trap_push") &&
		bind(libGDK, &x.errorTrapPop, "gdk_x11_display_error_trap_pop") &&
		bind(libGDK, &x.errorTrapPopIgn, "gdk_x11_display_error_trap_pop_ignored") &&
		bind(libGDK, &x.atom, "gdk_x11_get_xatom_by_name_for_display") &&
		bind(libGDK, &x.setSkipTaskbar, "gdk_x11_surface_set_skip_taskbar_hint") &&
		bind(libGDK, &x.setSkipPager, "gdk_x11_surface_set_skip_pager_hint") &&
		bind(libGDK, &x.setUrgency, "gdk_x11_surface_set_urgency_hint") &&
		bind(libGDK, &x.moveToDesktop, "gdk_x11_surface_move_to_desktop") &&
		bind(libGDK, &x.moveToCurrent, "gdk_x11_surface_move_to_current_desktop") &&
		bind(libGDK, &x.monitorWorkarea, "gdk_x11_monitor_get_workarea") &&
		bind(libGDK, &x.primaryMonitor, "gdk_x11_display_get_primary_monitor") &&
		bind(libGDK, &x.serverTime, "gdk_x11_get_server_time") &&
		bind(libGDK, &x.setUserTime, "gdk_x11_surface_set_user_time")
	if !ok {
		return false
	}
	x.lib, x.display, x.dpy = lib, display, x.xdisplay(display)
	x.root = x.defaultRoot(x.dpy)
	x.screen = x.getScreen(display)
	x.ok = true
	cbXEvent = purego.NewCallback(xevent)
	connect(display, "xevent", cbXEvent, 0)
	// Before every handler of xevent, GDK's own clipboard's among them:
	// the requests of the concealed clipboard's hint, which GDK refuses.
	cbXEventHook = purego.NewCallback(func(hint ptr, n uint32, params, data ptr) bool {
		// The second GValue, after the display: the XEvent.
		ev := field[ptr](params, 24+8)
		if ev == 0 {
			return true
		}
		switch field[int32](ev, 0) {
		case xSelectionRequest:
			if x11ServeConcealed(ev) {
				*at[int32](ev, 0) = 0 // answered: no event GDK handles
			}
		case xConfigureNotify:
			if xConfigureSeen != nil {
				xConfigureSeen(field[uint64](ev, xeWindow))
			}
		}
		return true
	})
	return true
}

var (
	cbXEventHook ptr
	xEventHooked bool
	// xConfigureSeen sees the window of each ConfigureNotify, from the first
	// flyout on (followParents).
	xConfigureSeen func(window uint64)
)

// hookXEvents has cbXEventHook see each X event before xevent's handlers,
// from the first concealed clipboard or flyout on, on X11.
func hookXEvents() {
	if !xlib.ok || xEventHooked {
		return
	}
	var lookup func(name *byte, itype ptr) uint32
	var addHook func(signal, detail uint32, hook, data, destroy ptr) uint64
	if !bind(libGObject, &lookup, "g_signal_lookup") || !bind(libGObject, &addHook, "g_signal_add_emission_hook") {
		return
	}
	// G_OBJECT_TYPE: the instance's class's type.
	if signal := lookup(cs("xevent"), field[ptr](field[ptr](xlib.display, 0), 0)); signal != 0 {
		addHook(signal, 0, cbXEventHook, 0, 0)
		xEventHooked = true
	}
}

// windowManager reports whether a window manager runs, which frames and
// places windows.
func xWindowManager() bool {
	return xlib.ok && goStr(xlib.wmName(xlib.screen)) != "unknown"
}

// XEvent types and the offsets of their fields on 64-bit systems: type,
// serial, send_event, display, then the window.
const (
	xKeyPress           = 2
	xConfigureNotify    = 22
	xPropertyNotify     = 28
	xSelectionRequest   = 30
	xSelectionNotify    = 31
	xClientMessageEvent = 33

	xeSerial    = 8
	xeSendEvent = 16
	xeWindow    = 32 // XAnyEvent's window; XConfigureEvent's event
)

// xevent sees each X event GDK reads, before GDK: hotkeys' presses, which
// it takes, and the windows' configure notifies, which tell where the
// window manager put them, synthetic ones too, and their property
// notifies, which tell their frames.
func xevent(display, ev, data ptr) bool {
	b := theBackend
	switch field[int32](ev, 0) {
	case xKeyPress:
		// XKeyEvent: state and keycode follow the time.
		state := field[uint32](ev, 80) & (shiftMask | controlMask | mod1Mask | mod4Mask)
		keycode := uint8(field[uint32](ev, 84))
		for id, g := range b.grabs {
			if g.keycode == keycode && g.mods == state {
				b.h.HotkeyPressed(id)
				return true
			}
		}
	case xConfigureNotify:
		// XConfigureEvent: event 32, window 40, x 48, y 52, width 56,
		// height 60.
		if w := b.windowOfXID(field[uint64](ev, 40)); w != nil {
			w.xConfigured(field[int32](ev, xeSendEvent) != 0, field[uint64](ev, xeSerial))
		}
	case xPropertyNotify:
		// XPropertyEvent: window 32, atom 40.
		atom := field[uint64](ev, 40)
		if atom != xatom("_NET_FRAME_EXTENTS") && atom != xatom("WM_NORMAL_HINTS") && atom != xatom("WM_HINTS") && atom != xatom("WM_PROTOCOLS") && atom != xatom("_MOTIF_WM_HINTS") {
			break
		}
		w := b.windowOfXID(field[uint64](ev, xeWindow))
		switch {
		case w == nil:
		case atom == xatom("_NET_FRAME_EXTENTS"):
			w.xConfigured(true, 0)
		case atom == xatom("WM_NORMAL_HINTS"):
			w.keepX11SizeHints() // GDK set them anew
		case atom == xatom("WM_HINTS"):
			w.keepX11Input()
		case atom == xatom("WM_PROTOCOLS"):
			w.keepX11Protocols()
		case atom == xatom("_MOTIF_WM_HINTS"):
			w.keepX11MotifFunctions()
		}
	case xClientMessageEvent:
		// XClientMessageEvent: window 32, message_type 40, format 48,
		// data.l[0] 56. Drop WM_TAKE_FOCUS for windows that never take
		// keyboard focus so GDK never answers it with XSetInputFocus.
		if field[uint64](ev, 40) == xatom("WM_PROTOCOLS") &&
			field[int32](ev, 48) == 32 &&
			field[uint64](ev, 56) == xatom("WM_TAKE_FOCUS") {
			if w := b.windowOfXID(field[uint64](ev, xeWindow)); w != nil && !w.takesKeyboard() {
				return true
			}
		}
	}
	return false
}

// windowOfXID returns the window whose surface is the X window id.
func (b *Backend) windowOfXID(id uint64) *window {
	for _, w := range b.windows {
		if !w.closed && w.xid() == id {
			return w
		}
	}
	return nil
}

var xatoms = map[string]uint64{}

// xatom returns the atom of a name, interned on GDK's display.
func xatom(name string) uint64 {
	a, ok := xatoms[name]
	if !ok {
		a = xlib.atom(xlib.display, cs(name))
		xatoms[name] = a
	}
	return a
}

// xid returns the X window of a window, 0 before it is realized or off X11.
func (w *window) xid() uint64 {
	if !w.b.onX11 {
		return 0
	}
	s := w.gdkSurface()
	if s == 0 {
		return 0
	}
	return uint64(w.b.x11ID(s))
}

// xScale returns how many of the X screen's pixels a pixel of GDK's is.
// X11 has one scale for the whole screen (GDK_SCALE, or the desktop's
// Gdk/WindowScalingFactor), which GDK gives each monitor: positions,
// frames and size hints in X's own calls are in the screen's pixels, and
// GDK's and the app's in GDK's, as GTK 3's gtk_window_move and
// gtk_window_get_position took and gave them.
func xScale() int32 {
	if m := primaryMonitor(); m != 0 {
		return max(gdkMonitorGetScaleFactor(m), 1)
	}
	return 1
}

// defaultXftDPI is 96 DPI in GtkSettings:gtk-xft-dpi's units (1024 * dpi).
const defaultXftDPI = 96 * 1024

// normalizedX11DPI returns the gtk-xft-dpi value to apply when GTK 4's X11
// backend has a fixed surface scale > 1 from GDK_SCALE, and reports whether
// gtk-xft-dpi needs updating.
//
// When GDK_SCALE is set on X11, GDK marks the screen's surface scale as fixed
// (fixed_surface_scale) and skips replacing Xft/DPI with Gdk/UnscaledDPI; it
// also reads Xft.dpi from X resources without dividing by the scale. Because
// GTK 4 scales CSS pixels by the surface scale on top of gtk-xft-dpi and
// removed GTK 3's GDK_DPI_SCALE, any desktop DPI above 96 (such as KDE
// Wayland's 168 DPI for 1.75x XWayland clients, or 192 DPI on a 2x X11
// desktop) is applied a second time on top of GDK_SCALE, inflating native GTK
// widgets such as GtkPopoverMenu (#4851). Dividing by scale with a 96-DPI
// floor undoes the double scaling, preserves 96-DPI displays scaled up with
// GDK_SCALE, and keeps intentional text scaling above the surface scale
// (such as 240 DPI at scale 2 -> 120 DPI).
func normalizedX11DPI(dpi, scale int32, fixedScale bool) (int32, bool) {
	if !fixedScale || scale <= 1 || dpi <= defaultXftDPI {
		return dpi, false
	}
	return max(dpi/scale, defaultXftDPI), true
}

// normalizeX11DPI adjusts GtkSettings:gtk-xft-dpi on X11 when GDK_SCALE > 1
// prevents GTK 4 from applying Gdk/UnscaledDPI (#4851).
func normalizeX11DPI(settings ptr) {
	_, fixed := os.LookupEnv("GDK_SCALE")
	if !fixed || settings == 0 {
		return
	}
	var dpi int32
	gObjectGetPtr(settings, cs("gtk-xft-dpi"), unsafe.Pointer(&dpi), 0)
	if want, ok := normalizedX11DPI(dpi, xScale(), fixed); ok {
		gObjectSetInt(settings, cs("gtk-xft-dpi"), want, 0)
	}
}

// xOrigin returns where X has a window's top-left corner, on the root, in
// GDK's pixels.
func xOrigin(id uint64) (x, y int32, ok bool) {
	x, y, ok = xOriginPixels(id)
	s := xScale()
	return x / s, y / s, ok
}

// xOriginPixels returns where X has a window's top-left corner, on the
// root, in the screen's pixels.
func xOriginPixels(id uint64) (x, y int32, ok bool) {
	var child uint64
	ok = xlib.translateCoordinates(xlib.dpy, id, xlib.root, 0, 0, &x, &y, &child)
	return x, y, ok
}

// xSize returns an X window's size, from the server.
func xSize(id uint64) (width, height int32) {
	var root uint64
	var x, y int32
	var w, h, border, depth uint32
	xlib.getGeometry(xlib.dpy, id, &root, &x, &y, &w, &h, &border, &depth)
	return int32(w), int32(h)
}

// xCardinals returns a property of 32-bit items (CARDINAL, ATOM), which
// Xlib returns in longs.
func xCardinals(id uint64, prop string) []uint64 {
	var typ, n, after uint64
	var format int32
	var data ptr
	xlib.errorTrapPush(xlib.display)
	status := xlib.getWindowProperty(xlib.dpy, id, xatom(prop), 0, 1024, false, 0, &typ, &format, &n, &after, &data)
	xlib.errorTrapPop(xlib.display)
	if status != 0 || data == 0 {
		return nil
	}
	defer xlib.free(data)
	if format != 32 {
		return nil
	}
	return append([]uint64(nil), unsafe.Slice(at[uint64](data, 0), n)...)
}

// xFrameExtents returns the frame the window manager put around an X window
// (_NET_FRAME_EXTENTS), in GDK's pixels, and whether it said.
func xFrameExtents(id uint64) (extents, bool) {
	v := xCardinals(id, "_NET_FRAME_EXTENTS")
	if len(v) != 4 {
		return extents{}, false
	}
	s := xScale()
	return extents{left: int32(v[0]) / s, right: int32(v[1]) / s, top: int32(v[2]) / s, bottom: int32(v[3]) / s}, true
}

// xMove moves an X window to (x, y), in GDK's pixels: the window manager
// puts its frame there (NorthWest gravity), or the window itself without
// one. It returns the serial of the request: the events X sends after it
// took the request carry that serial or a later one.
func xMove(id uint64, x, y int32) (serial uint64) {
	s := xScale()
	serial = xlib.nextRequest(xlib.dpy)
	xlib.moveWindow(xlib.dpy, id, x*s, y*s)
	xlib.flush(xlib.dpy)
	return serial
}

// xClientMessage sends the root window a client message about a window,
// as EWMH has window managers take requests of mapped windows.
func xClientMessage(id uint64, typ string, data ...uint64) {
	// XClientMessageEvent: type, serial, send_event, display, window,
	// message_type 40, format 48, then five longs from 56.
	var ev [24]uint64 // sizeof(XEvent) is 192
	b := unsafe.Pointer(&ev[0])
	*(*int32)(b) = xClientMessageEvent
	*(*int32)(unsafe.Add(b, xeSendEvent)) = 1
	*(*ptr)(unsafe.Add(b, 24)) = xlib.dpy
	*(*uint64)(unsafe.Add(b, xeWindow)) = id
	*(*uint64)(unsafe.Add(b, 40)) = xatom(typ)
	*(*int32)(unsafe.Add(b, 48)) = 32
	for i, d := range data {
		*(*uint64)(unsafe.Add(b, 56+8*uintptr(i))) = d
	}
	const substructure = 1<<19 | 1<<20 // SubstructureNotifyMask | SubstructureRedirectMask
	xlib.sendEvent(xlib.dpy, xlib.root, false, substructure, b)
	xlib.flush(xlib.dpy)
}

// xSetState adds a state of EWMH's to a window, or removes it: through the
// window manager once the window is mapped, in _NET_WM_STATE before.
func xSetState(id uint64, mapped bool, state string, on bool) {
	if mapped {
		action := uint64(0) // _NET_WM_STATE_REMOVE
		if on {
			action = 1 // _NET_WM_STATE_ADD
		}
		xClientMessage(id, "_NET_WM_STATE", action, xatom(state), 0, 1)
		return
	}
	states := xCardinals(id, "_NET_WM_STATE")
	a := xatom(state)
	out := states[:0]
	for _, s := range states {
		if s != a {
			out = append(out, s)
		}
	}
	if on {
		out = append(out, a)
	}
	xSetAtoms(id, "_NET_WM_STATE", "ATOM", out)
}

// xAppendAtoms adds 32-bit items to a property of type typ, without
// waiting on the server: what a window manager reads as it takes a window
// that maps must reach the server with the map.
func xAppendAtoms(id uint64, prop, typ string, items ...uint64) {
	if len(items) == 0 {
		return
	}
	const propModeAppend = 2
	xlib.errorTrapPush(xlib.display)
	xlib.changeProperty(xlib.dpy, id, xatom(prop), xatom(typ), 32, propModeAppend, unsafe.Pointer(&items[0]), int32(len(items)))
	xlib.errorTrapPopIgn(xlib.display)
}

// xSetAtoms sets a property of 32-bit items, of type typ, deleting it when
// there are none.
func xSetAtoms(id uint64, prop, typ string, items []uint64) {
	xlib.errorTrapPush(xlib.display)
	defer xlib.errorTrapPop(xlib.display)
	if len(items) == 0 {
		xlib.deleteProperty(xlib.dpy, id, xatom(prop))
		return
	}
	const propModeReplace = 0
	xlib.changeProperty(xlib.dpy, id, xatom(prop), xatom(typ), 32, propModeReplace, unsafe.Pointer(&items[0]), int32(len(items)))
}

// xSetWindowType sets the window's type (_NET_WM_WINDOW_TYPE), as
// _NET_WM_WINDOW_TYPE_UTILITY, before it maps.
func xSetWindowType(id uint64, types ...string) {
	atoms := make([]uint64, len(types))
	for i, t := range types {
		atoms[i] = xatom(t)
	}
	xSetAtoms(id, "_NET_WM_WINDOW_TYPE", "ATOM", atoms)
}

// xWMHints is XWMHints, with its flags.
type xWMHints struct {
	flags                  int64
	input                  int32
	initialState           int32
	iconPixmap, iconWindow uint64
	iconX, iconY           int32
	iconMask, windowGroup  uint64
}

// xInputHint is the flag of XWMHints' input.
const xInputHint = 1 << 0

// xSetInput sets the input hint of WM_HINTS, which tells the window
// manager whether to give a window the keyboard, keeping GDK's other hints,
// unless it already says so. GDK sets the hint to true each time it sets
// WM_HINTS: as the window maps, and as its urgency changes.
func xSetInput(id uint64, input bool) {
	hints := xWMHints{}
	xlib.errorTrapPush(xlib.display)
	defer xlib.errorTrapPop(xlib.display)
	if p := xlib.getWMHints(xlib.dpy, id); p != 0 {
		hints = field[xWMHints](p, 0)
		xlib.free(p)
	}
	v := int32(0)
	if input {
		v = 1
	}
	if hints.flags&xInputHint != 0 && hints.input == v {
		return
	}
	hints.flags |= xInputHint
	hints.input = v
	xlib.setWMHints(xlib.dpy, id, ptr(unsafe.Pointer(&hints)))
}

// xDropProtocol removes protocol from WM_PROTOCOLS when present, keeping
// the remaining protocols intact. Under ICCCM §4.1.7, a window with
// WM_HINTS.input=False and WM_TAKE_FOCUS present advertises the Globally
// Active model rather than No Input, so window managers such as Openbox
// send WM_TAKE_FOCUS on click and GDK answers with XSetInputFocus.
func xDropProtocol(id uint64, protocol string) {
	filtered, changed := withoutAtom(xCardinals(id, "WM_PROTOCOLS"), xatom(protocol))
	if !changed {
		return
	}
	xSetAtoms(id, "WM_PROTOCOLS", "ATOM", filtered)
}

func withoutAtom(atoms []uint64, drop uint64) ([]uint64, bool) {
	if drop == 0 {
		return atoms, false
	}
	var out []uint64
	changed := false
	for i, a := range atoms {
		if a == drop {
			if !changed {
				out = append(out, atoms[:i]...)
				changed = true
			}
			continue
		}
		if changed {
			out = append(out, a)
		}
	}
	if !changed {
		return atoms, false
	}
	return out, true
}

// xSizeHints is XSizeHints.
type xSizeHints struct {
	flags                          int64
	x, y, width, height            int32
	minWidth, minHeight            int32
	maxWidth, maxHeight            int32
	widthInc, heightInc            int32
	minAspectX, minAspectY         int32
	maxAspectX, maxAspectY         int32
	baseWidth, baseHeight, gravity int32
}

// Flags of XSizeHints.
const (
	xUSPosition = 1 << 0
	xPPosition  = 1 << 2
	xPMaxSize   = 1 << 5
	xPAspect    = 1 << 7
)

// xSetSizeHints adds a window's maximum size, in GDK's pixels, and aspect
// ratio, and the position it asks for, to the WM_NORMAL_HINTS GDK sets,
// which have neither: GTK 4 has no API for them. GDK sets the hints anew,
// with its minimum size alone, each time it lays the window out and as
// its scale changes, so they are added again then (keepX11SizeHints); hints
// that already have them are left as they are.
// A window the user cannot resize keeps the maximum size GDK gives it,
// its size.
func xSetSizeHints(id uint64, maxW, maxH int32, aspect float64, position, fixed bool) {
	var hints xSizeHints
	var supplied int64
	xlib.errorTrapPush(xlib.display)
	defer xlib.errorTrapPop(xlib.display)
	xlib.getWMNormalHints(xlib.dpy, id, unsafe.Pointer(&hints), &supplied)
	if was := hints; withSizeHints(&hints, maxW, maxH, aspect, position, fixed, xScale()) == was {
		return
	}
	xlib.setWMNormalHints(xlib.dpy, id, unsafe.Pointer(&hints))
}

// withSizeHints gives hints, which GDK set, a maximum size, in GDK's
// pixels, of which one is scale of the screen's, an aspect ratio and the
// position flags, or none of them, and returns them. Fixed keeps GDK's
// maximum size, that of a window the user cannot resize.
func withSizeHints(hints *xSizeHints, maxW, maxH int32, aspect float64, position, fixed bool, scale int32) xSizeHints {
	hints.flags &^= xPAspect | xUSPosition | xPPosition
	hints.minAspectX, hints.minAspectY, hints.maxAspectX, hints.maxAspectY = 0, 0, 0, 0
	if !fixed {
		hints.flags &^= xPMaxSize
		hints.maxWidth, hints.maxHeight = 0, 0
	}
	if !fixed && (maxW > 0 || maxH > 0) {
		hints.flags |= xPMaxSize
		hints.maxWidth, hints.maxHeight = cmpOr(maxW*scale, 1<<15), cmpOr(maxH*scale, 1<<15)
	}
	if aspect > 0 {
		// A ratio of integers: thousandths.
		hints.flags |= xPAspect
		hints.minAspectX, hints.minAspectY = int32(aspect*1000+0.5), 1000
		hints.maxAspectX, hints.maxAspectY = hints.minAspectX, 1000
	}
	if position {
		hints.flags |= xUSPosition | xPPosition
	}
	return *hints
}

func cmpOr(v, or int32) int32 {
	if v > 0 {
		return v
	}
	return or
}

// xSetIcon sets a window's icon (_NET_WM_ICON) from a PNG, or removes it.
func xSetIcon(id uint64, img image.Image) {
	if img == nil {
		xSetAtoms(id, "_NET_WM_ICON", "CARDINAL", nil)
		return
	}
	r := img.Bounds()
	rgba := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(rgba, rgba.Bounds(), img, r.Min, draw.Src)
	data := make([]uint64, 2, 2+r.Dx()*r.Dy())
	data[0], data[1] = uint64(r.Dx()), uint64(r.Dy())
	for i := 0; i < len(rgba.Pix); i += 4 {
		p := rgba.Pix[i : i+4]
		data = append(data, uint64(binary.BigEndian.Uint32([]byte{p[3], p[0], p[1], p[2]}))) // ARGB
	}
	xSetAtoms(id, "_NET_WM_ICON", "CARDINAL", data)
}

// xPointer returns where the pointer is on the root window, in GDK's
// pixels.
func xPointer() (x, y int32, ok bool) {
	var root, child uint64
	var wx, wy int32
	var mask uint32
	ok = xlib.queryPointer(xlib.dpy, xlib.root, &root, &child, &x, &y, &wx, &wy, &mask)
	s := xScale()
	return x / s, y / s, ok
}
