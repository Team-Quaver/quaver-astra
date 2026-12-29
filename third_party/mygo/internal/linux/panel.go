//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import "unsafe"

// _MOTIF_WM_HINTS functions: what the window manager lets the user do to
// a window on X11.
const (
	mwmFuncResize   = 1 << 1
	mwmFuncMove     = 1 << 2
	mwmFuncMinimize = 1 << 3
	mwmFuncMaximize = 1 << 4
	mwmFuncClose    = 1 << 5
	mwmFuncStandard = mwmFuncResize | mwmFuncMove | mwmFuncMinimize | mwmFuncMaximize | mwmFuncClose
)

// initPanel makes a new window a panel (WindowOptions.Panel), before it
// shows, as launchers make theirs (Albert, Ulauncher): on Wayland a layer
// surface where the compositor has the protocol (initLayer), and on X11 a
// utility window on every workspace, out of the pager, which the window
// manager neither minimizes nor maximizes (applyX11Hints). The options
// keep it above other windows and out of the taskbar.
func (w *window) initPanel() {}

// motifFunctions returns the _MOTIF_WM_HINTS functions bitmask for the
// window's current capabilities.
func (w *window) motifFunctions() uint64 {
	var funcs uint64
	if w.IsResizable() {
		funcs |= mwmFuncResize
	}
	if w.IsMovable() {
		funcs |= mwmFuncMove
	}
	if w.IsMinimizable() {
		funcs |= mwmFuncMinimize
	}
	if w.IsMaximizable() {
		funcs |= mwmFuncMaximize
	}
	if w.IsClosable() {
		funcs |= mwmFuncClose
	}
	return funcs
}

// applyX11MotifFunctions updates _MOTIF_WM_HINTS on X11 when any window
// capability is disabled, or once the hint has been written so re-enabling
// capabilities restores them.
func (w *window) applyX11MotifFunctions() {
	if w.popover || w.closed || !w.b.onX11 {
		return
	}
	funcs := w.motifFunctions()
	if funcs == mwmFuncStandard && !w.motifSet {
		return
	}
	w.motifSet = true
	if id := w.xid(); id != 0 {
		xSetMotifFunctions(id, funcs)
	}
}

// keepX11MotifFunctions restores the _MOTIF_WM_HINTS functions word if GDK
// overwrites the property (for example when decorations or deletable change).
func (w *window) keepX11MotifFunctions() {
	if !w.motifSet || w.popover || w.closed || !w.b.onX11 {
		return
	}
	if id := w.xid(); id != 0 {
		xSetMotifFunctions(id, w.motifFunctions())
	}
}

// xSetMotifFunctions sets the functions of a window's _MOTIF_WM_HINTS,
// keeping the decorations GDK set there.
func xSetMotifFunctions(id uint64, functions uint64) {
	const flagFunctions = 1 << 0
	hints := xCardinals(id, "_MOTIF_WM_HINTS")
	if len(hints) >= 5 && hints[0]&flagFunctions != 0 && hints[1] == functions {
		return
	}
	if len(hints) < 5 {
		hints = append(hints, make([]uint64, 5-len(hints))...)
	}
	hints[0] |= flagFunctions
	hints[1] = functions
	xlib.errorTrapPush(xlib.display)
	defer xlib.errorTrapPop(xlib.display)
	a := xatom("_MOTIF_WM_HINTS")
	xlib.changeProperty(xlib.dpy, id, a, a, 32, 0, unsafe.Pointer(&hints[0]), 5)
	xlib.flush(xlib.dpy)
}
