//go:build windows && (amd64 || arm64)

package windows

import "unsafe"

// A window without a caption, frameless or with a hidden title bar, has no
// border at the top: frameCalcSize gives the top to the client area, where
// the webview's or the surface's window answers HTCLIENT. The top edge is an
// invisible window (WS_EX_NOREDIRECTIONBITMAP) above them, as tall as the
// resize border, along the top: across the whole width of a frameless
// window, and up to the window controls of a hidden title bar. It answers
// HTTOP, and HTTOPLEFT and HTTOPRIGHT near the corners, and hands presses
// to the window, which then resizes from its top edge as one with a caption
// does. Below it, a drag region of the page or of native UI still moves the
// window, as below the top border of other apps' frameless windows.
//
// On Windows 11 the left, right and bottom borders stay, which Windows draws
// invisible outside the window and which resize it. On Windows 10 they go
// to the client area too (frameCalcSize), as DWM draws a visible line along
// their inner edge that nothing covers otherwise, and side edges, windows
// like the top edge half as wide as those borders were (frameInset/2),
// so that content against the edge, like a scrollbar, stays clickable,
// take their place along the left, the right and the bottom. They answer
// the system's hit test above the content, whatever window shows it:
// WebView2's, of another process, never lets the window answer for it.

// resizeCornerSize is how far from a corner the edges resize the corner,
// as Chromium's frames do.
const resizeCornerSize = 16

// The side edges of a window on Windows 10, in window.sideEdges.
const (
	edgeLeft = iota
	edgeRight
	edgeBottom
)

// newEdges creates the edges of a window without a caption: the top edge,
// and the side edges on Windows 10. Create them only once the window can
// be resized. Flyouts never have them.
func (w *window) newEdges() {
	if w.topEdge != 0 || !w.captionless() || w.opts.Flyout != nil || !w.IsResizable() {
		return
	}
	w.topEdge = w.newEdge()
	if w.topEdge == 0 || windows11() {
		return
	}
	for i := range w.sideEdges {
		w.sideEdges[i] = w.newEdge()
	}
}

func (w *window) newEdge() uintptr {
	e := createWindow(wsExLayered|wsExNoRedirect, captionClass, "", wsChild|wsClipSiblings, 0, 0, 0, 0, w.hwnd)
	if e == 0 {
		return 0
	}
	// A layered window shows, and takes the mouse, once it has attributes;
	// this one has no pixels to show.
	procSetLayeredWindowAttributes.Call(e, 0, 255, lwaAlpha)
	w.b.edges[e] = w
	return e
}

// layoutEdges puts the edges along the window's sides, above the webview or
// the surface, the top one up to the window controls, or hides them while
// nothing resizes the window. It runs when the window changes size, state
// or DPI, when the webview appears, and when the window controls change.
func (w *window) layoutEdges() {
	if w.topEdge == 0 || w.IsMinimized() {
		return
	}
	dpi := dpiOf(w.hwnd)
	var r rect
	procGetClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r)))
	width, controls := r.Right, int32(0)
	if w.caption != nil {
		if n := int32(len(w.shownButtons())); n > 0 {
			width -= toPx(captionButtonWidth, dpi) * n
			controls = toPx(w.titleBarHeight(), dpi)
		}
	}
	show := uintptr(swpShowWindow)
	if w.fullScreen || w.IsMaximized() || !w.hasStyle(wsThickFrame) {
		show = swpHideWindow
	}
	// HWND_TOP (0): above the webview's window and the surface's.
	procSetWindowPos.Call(w.topEdge, 0, 0, 0, uintptr(max(width, 0)), uintptr(resizeBorder(dpi)), swpNoActivate|show)
	if w.sideEdges[0] == 0 {
		return
	}
	// The edges take half of the band, not all of it: the other half stays
	// clickable for content against the edge, like a scrollbar, which full
	// width edges would partly cover.
	b := w.frameInset / 2
	if b <= 0 {
		show = swpHideWindow
	}
	// The right edge starts below the window controls, which keep the
	// pixels at the right of the close button.
	for i, place := range [3]rect{
		edgeLeft:   {0, 0, b, r.Bottom},
		edgeRight:  {r.Right - b, controls, b, r.Bottom - controls},
		edgeBottom: {0, r.Bottom - b, r.Right, b},
	} {
		procSetWindowPos.Call(w.sideEdges[i], 0, uintptr(place.Left), uintptr(place.Top), uintptr(max(place.Right, 0)), uintptr(max(place.Bottom, 0)), swpNoActivate|show)
	}
}

// forgetEdges drops the edges of a window being destroyed, which Windows
// destroys with it.
func (w *window) forgetEdges() {
	delete(w.b.edges, w.topEdge)
	for _, e := range w.sideEdges {
		delete(w.b.edges, e)
	}
}

// edgeMessage handles a message of one of the window's edges, e; ok false
// lets DefWindowProc run.
func (w *window) edgeMessage(e uintptr, m uint32, wp, lp uintptr) (uintptr, bool) {
	switch m {
	case wmNCHitTest:
		pt := point{getXParam(lp), getYParam(lp)}
		procScreenToClient.Call(w.hwnd, uintptr(unsafe.Pointer(&pt)))
		var edge, client rect
		procGetClientRect.Call(e, uintptr(unsafe.Pointer(&edge)))
		procGetClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&client)))
		corner := toPx(resizeCornerSize, dpiOf(w.hwnd))
		for side, s := range w.sideEdges {
			if s == e {
				return sideEdgeHit(side, pt.X, pt.Y, client.Right, client.Bottom, corner), true
			}
		}
		return topEdgeHit(pt.X, edge.Right, client.Right, corner), true
	case wmNCLButtonDown, wmNCLButtonDblClk:
		// The window resizes from its edge, or a double click on the top
		// one stretches it to the height of the screen, as from a caption.
		r, _, _ := procSendMessageW.Call(w.hwnd, uintptr(m), wp, lp)
		return r, true
	}
	return 0, false
}

// topEdgeHit returns the hit-test code at x, in pixels from the left of
// the window's client area, on a top edge edgeWidth pixels wide in a
// client area clientWidth wide: the corner within corner pixels of the
// left, or of the right where the edge reaches it (no window controls
// there), and the top elsewhere.
func topEdgeHit(x, edgeWidth, clientWidth, corner int32) uintptr {
	switch {
	case x < corner:
		return htTopLeft
	case edgeWidth >= clientWidth && x >= clientWidth-corner:
		return htTopRight
	}
	return htTop
}

// sideEdgeHit returns the hit-test code at x, y, in pixels from the
// top-left of a client area width by height, on a side edge: the corner
// within corner pixels of the ends of the edge, the side elsewhere.
func sideEdgeHit(side int, x, y, width, height, corner int32) uintptr {
	switch side {
	case edgeLeft:
		switch {
		case y < corner:
			return htTopLeft
		case y >= height-corner:
			return htBottomLeft
		}
		return htLeft
	case edgeRight:
		switch {
		case y < corner:
			return htTopRight
		case y >= height-corner:
			return htBottomRight
		}
		return htRight
	}
	switch {
	case x < corner:
		return htBottomLeft
	case x >= width-corner:
		return htBottomRight
	}
	return htBottom
}

// resizeBorder is the height of the band along the top edge that resizes the
// window: the thickness of its sizing frame, as above a caption.
func resizeBorder(dpi int) int32 {
	if has(procGetSystemMetricsForDpi) {
		frame, _, _ := procGetSystemMetricsForDpi.Call(smCyFrame, uintptr(dpi))
		padding, _, _ := procGetSystemMetricsForDpi.Call(smCxPaddedBorder, uintptr(dpi))
		if frame+padding > 0 {
			return int32(frame + padding)
		}
	}
	return toPx(8, dpi)
}
