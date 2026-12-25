package ui

import "github.com/egoist/mygo/internal/text"

// openHosts are the windows of package ui open, from AttachContent until
// they detach. On the main thread.
var openHosts = map[*windowHost]struct{}{}

// windowOpened counts h among the windows open.
func windowOpened(h *windowHost) { openHosts[h] = struct{}{} }

// windowClosed takes h out of the windows open. Once none is left, the
// text system the windows share lets go of what it keeps for them to draw
// with (text.System.Release): its layouts, fonts and glyph atlases, which
// would otherwise stay as long as an app staying in the menu bar or the
// tray runs (#3375). Each window's renderer goes with the window already;
// the next window lays out and draws its text anew. It does so on the
// main loop's next turn, once the frame or the handler that closed the
// window ended, unless a window opened meanwhile.
func windowClosed(h *windowHost) {
	if _, ok := openHosts[h]; !ok {
		return
	}
	delete(openHosts, h)
	if len(openHosts) > 0 || h.conn.PostMain == nil {
		return
	}
	h.conn.PostMain(releaseSharedText)
}

// releaseSharedText has the shared text system let go of what it keeps
// for windows to draw with, unless a window is open.
func releaseSharedText() {
	if len(openHosts) == 0 {
		text.Shared().Release()
	}
}
