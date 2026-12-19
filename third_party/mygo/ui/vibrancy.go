package ui

import (
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
)

// Vibrancy reports whether the window shows its material
// (mygo.WindowOptions.Vibrancy) wherever the view draws no background: on
// macOS, and on Windows 11 22H2 and later in a window made with one.
// Elsewhere, what the view leaves transparent shows no material: draw a
// background there instead. It is read as a signal is, and changes as
// mygo.Window.SetVibrancy changes the material. The root draws the theme's
// background unless its style says otherwise:
//
//	vibrant := c.Vibrancy()
//	c.Root().Style(s.Dynamic(func() s.Attr {
//		if vibrant.Get() {
//			return s.Background(s.Transparent)
//		}
//		return s.Attr{}
//	}))
func (c *Context) Vibrancy() Reader[bool] {
	e := c.e
	if m, ok := e.material.(*reactive.Signal[bool]); ok {
		return m
	}
	h, ok := e.host.(materialHost)
	m := reactive.NewSignal(ok && h.vibrancy())
	e.material = m
	if ok {
		h.watchMaterial(e.materialChanged)
	}
	return m
}

// materialChanged looks again whether the window shows its material, once
// a view asked (Vibrancy).
func (e *engine) materialChanged() {
	m, ok := e.material.(*reactive.Signal[bool])
	if !ok {
		return
	}
	h, ok := e.host.(materialHost)
	e.handle(func() { m.Set(ok && h.vibrancy()) })
}

// Root returns the window's root element, which fills it and holds the
// view: its style paints the theme's background and text color, which
// Style merges over, as a window over its material leaving its background
// transparent.
func (c *Context) Root() Element {
	e := c.e
	return Element{c: e.ctx, id: e.root, gen: e.n(e.root).gen}
}

// materialHost is the side of a window's host that tells whether it shows
// a material.
type materialHost interface {
	vibrancy() bool
	// watchMaterial has fn run when the material may have changed.
	watchMaterial(fn func())
}

func (h *windowHost) vibrancy() bool {
	s, ok := h.conn.Surface.(platform.MaterialSurface)
	return ok && s.ShowsMaterial()
}

// watchMaterial looks again at the material as the window is invalidated,
// as mygo.Window.SetVibrancy does.
func (h *windowHost) watchMaterial(fn func()) {
	e := h.e
	h.conn.Changed = func() {
		fn()
		e.wake()
	}
}

func (h *testHost) vibrancy() bool       { return h.plat.material }
func (h *testHost) watchMaterial(func()) {}

// SetVibrancy says whether the window shows its material where the view
// draws no background (Context.Vibrancy), as a window made with one does.
func (t *Tester) SetVibrancy(on bool) {
	t.h.plat.material = on
	t.e.materialChanged()
	t.Frame()
}
