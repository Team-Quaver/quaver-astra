//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import "unsafe"

// _MOTIF_WM_HINTS functions: what the window manager lets the user do to
// a panel.
const (
	mwmFuncResize = 1 << 1
	mwmFuncMove   = 1 << 2
	mwmFuncClose  = 1 << 5
)

// initPanel makes a new window a panel (WindowOptions.Panel), before it
// shows, as launchers make theirs (Albert, Ulauncher): on Wayland a layer
// surface where the compositor has the protocol (initLayer), and on X11 a
// utility window on every workspace, out of the pager, which the window
// manager neither minimizes nor maximizes (applyX11Hints). The options
// keep it above other windows and out of the taskbar.
func (w *window) initPanel() {}

// xSetMotifFunctions sets the functions of a window's _MOTIF_WM_HINTS,
// keeping the decorations GDK set there.
func xSetMotifFunctions(id uint64, functions uint64) {
	const flagFunctions = 1 << 0
	hints := xCardinals(id, "_MOTIF_WM_HINTS")
	if len(hints) < 5 {
		hints = append(hints, make([]uint64, 5-len(hints))...)
	}
	hints[0] |= flagFunctions
	hints[1] = functions
	xlib.errorTrapPush(xlib.display)
	defer xlib.errorTrapPop(xlib.display)
	a := xatom("_MOTIF_WM_HINTS")
	xlib.changeProperty(xlib.dpy, id, a, a, 32, 0, unsafe.Pointer(&hints[0]), 5)
}
