package ui

import "time"

// fitter measures the content of a window that takes its content's size
// (mygo.FlyoutOptions.FitContent, surface.Conn.ContentSize) after each
// frame that laid anything out, and tells the window when that size
// changed: the window resizes, and the frame that follows lays the content
// out at its size, as a browser lays out a popup at the size of its
// page's content.
type fitter struct {
	e *engine
	// widths returns the bounds of the window's width, in its DIPs, 0 for
	// none; tell hears the size.
	widths func() (min, max float64)
	tell   func(width, height float64)
	// told is the size last told, in the window's DIPs, and before the
	// one told before it; laid is the window's size the last frame was
	// laid out at; moved the engine's count of moves it measured at.
	told, before, laid [2]float32
	moved              uint32
}

// fitContent has the engine tell the window the size its content takes.
func (h *windowHost) fitContent() {
	e := h.e
	none := [2]float32{-1, -1}
	f := &fitter{e: e, widths: h.conn.FitWidth, tell: h.conn.ContentSize, told: none, before: none, moved: ^uint32(0)}
	e.afterFrame(f.measure)
	h.conn.Fit = func() bool {
		h.mount()
		// None before the first frame: the view lays out as the window
		// first draws.
		if h.detached || e.inFrame || h.last == nil || !e.asked && !e.dirty() {
			return false
		}
		h.framing = true
		defer func() { h.framing = false }()
		h.size()
		e.frame(time.Now())
		return true
	}
}

// measure measures the size the frame's content takes, told in the
// window's DIPs (a zoom's times the content's): its max-content width, within the window's bounds, and its height
// at that width, as an html element of width: fit-content and height:
// auto. Elements placed absolutely, as overlays, take none of it, nor do
// the layers above the view.
//
// A frame laid out at the size it last told, which measures the size it
// told before that, holds: content that follows the window's size would
// have it resize back and forth.
func (f *fitter) measure() {
	e := f.e
	if f.moved == e.moved {
		return
	}
	f.moved = e.moved
	lo, hi := f.widths()
	if e.zoomed() {
		// The window's bounds, in the content's DIPs.
		z := float64(e.zoom.z)
		lo, hi = lo/z, hi/z
	}
	root := e.style(e.root)
	l, t, r, b := root.edges()
	cw, _ := e.content(e.root, root, inf, inf, false)
	w := max(cw+l+r, float32(lo))
	if hi > 0 {
		w = min(w, float32(hi))
	}
	_, ch := e.content(e.root, root, max(w-l-r, 0), inf, false)
	h := ch + t + b
	resized := f.laid != [2]float32{e.width, e.height}
	f.laid = [2]float32{e.width, e.height}
	// In the window's DIPs, which a zoom changes though the content
	// measures the same.
	z := e.zoomFactor()
	m := [2]float32{w * z, h * z}
	if m == f.told || resized && m == f.before {
		return
	}
	f.before, f.told = f.told, m
	f.tell(float64(m[0]), float64(m[1]))
}
