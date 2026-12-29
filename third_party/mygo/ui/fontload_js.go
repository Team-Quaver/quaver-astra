//go:build js

package ui

// watchFonts has the window lay out and draw its text anew whenever a
// face registered has loaded (RegisterFont), which browsers do in the
// background: its text was measured with other fonts until then. It stops
// as the window closes.
func (h *windowHost) watchFonts() {
	stop := h.e.text.WatchFonts(func() {
		h.post(func() {
			if !h.detached {
				h.e.shapeAnew()
			}
		})
	})
	detach := h.conn.Detach
	h.conn.Detach = func() {
		stop()
		detach()
	}
}
