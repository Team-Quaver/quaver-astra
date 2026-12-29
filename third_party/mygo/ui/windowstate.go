package ui

import (
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// WindowActive reports whether the window is drawn as active: the window
// the user's input goes to, as native apps draw it, while it or one of its
// flyouts has the keyboard (and always as mygo.Window.SetActiveAppearance
// keeps it). It is read as a signal is, and changes as the window does.
// The built-in widgets fade their accent to the theme's InactiveAccent in
// a window that is not, as AppKit's turn gray, and show no focus ring; a
// view of its own shows which window has the user's input with it:
//
//	active := c.WindowActive()
//	ui.Text("●").Style(s.Dynamic(func() s.Attr {
//		if active.Get() {
//			return s.TextColor(s.Palette.Accent)
//		}
//		return s.TextColor(s.Palette.TextMuted)
//	}))
func (c *Context) WindowActive() Reader[bool] {
	e := c.e
	if a, ok := e.activeSig.(*reactive.Signal[bool]); ok {
		return a
	}
	a := reactive.NewSignal(!e.inactive)
	e.activeSig = a
	return a
}

// accentFaded runs fn with true while the window draws id's theme with
// its accent faded (drawnTheme: a window not drawn as active, in a theme
// whose InactiveAccent is not its Accent), and with false as it draws it
// in its accent again: a primary button is drawn as a plain one then, as
// AppKit's default button is.
func accentFaded(c *Context, id nodeID, fn func(off bool)) {
	e := c.e
	active := c.WindowActive()
	was := false
	Effect(func() {
		readChanges(&e.themeSig)
		t := e.lit
		if e.themed {
			if s := e.scopedTheme(id); s != nil {
				t = s
			}
		}
		off := !active.Get() && t != nil && t.InactiveAccent.IsSet() && t.Resolve(t.InactiveAccent) != t.Resolve(t.Accent)
		if off != was && e.n(id).flags&flagRemoved == 0 {
			was = off
			fn(off)
		}
	})
}

// setActive draws the window active or not: the theme in its accent or in
// its InactiveAccent, and WindowActive's signal.
func (e *engine) setActive(on bool) {
	if e.inactive == !on {
		return
	}
	e.inactive = !on
	e.dims = nil
	if e.lit != nil {
		e.setTheme(e.lit)
	}
	if e.themed || e.focused != 0 && e.focusVisible {
		// The Themed's elements, which setTheme may not have marked, and
		// the focus ring, which a part of the element with the focus may
		// paint.
		e.markAll(dirtyPaint)
	}
	if a, ok := e.activeSig.(*reactive.Signal[bool]); ok {
		e.handle(func() { a.Set(on) })
	}
}

// drawnTheme returns the theme the window draws t as: t while it is drawn
// active, else its copy with the accent faded to InactiveAccent.
func (e *engine) drawnTheme(t *Theme) *Theme {
	if !e.inactive || !t.InactiveAccent.IsSet() {
		return t
	}
	if e.dim != nil && e.dimOf == t {
		return e.dim
	}
	d := dimmed(t)
	e.dim, e.dimOf = d, t
	return d
}

// drawnScoped returns the theme a Themed's elements draw t as: t while the
// window is drawn active, else its copy in its InactiveAccent, made once
// per theme until the window is drawn active again.
func (e *engine) drawnScoped(t *Theme) *Theme {
	if !e.inactive || !t.InactiveAccent.IsSet() {
		return t
	}
	if t == e.lit {
		return e.drawnTheme(t)
	}
	if d, ok := e.dims[t]; ok {
		return d
	}
	d := dimmed(t)
	if e.dims == nil {
		e.dims = map[*Theme]*Theme{}
	}
	e.dims[t] = d
	return d
}

// dimmed returns a copy of t with its accent faded to its InactiveAccent.
func dimmed(t *Theme) *Theme {
	d := *t
	a := t.Resolve(t.InactiveAccent)
	d.Accent, d.AccentHover, d.AccentPressed = a, a, a
	d.Selection = withAlpha(a, t.Resolve(t.Selection).A)
	return &d
}

// withAlpha returns c with the alpha a.
func withAlpha(c style.Color, a uint8) style.Color {
	c.A = a
	return c
}

// WindowHidden reports whether nothing of the window shows on screen, as
// the web's document.hidden: it is minimized, hidden, on another space or
// desktop, or covered by other windows, as far as the system tells. It is
// read as a signal is, and changes as the window hides and shows, frames
// or not: a minimized window draws none. A view that shows a clock, a
// price or what plays stops working while it is hidden, and refreshes as
// it shows again:
//
//	hidden := c.WindowHidden()
//	ui.Effect(func() { ticker.SetPaused(hidden.Get()) })
func (c *Context) WindowHidden() Reader[bool] {
	e := c.e
	if s, ok := e.hiddenSig.(*reactive.Signal[bool]); ok {
		return s
	}
	h, ok := e.host.(windowStateHost)
	s := reactive.NewSignal(ok && h.occluded())
	e.hiddenSig = s
	// As the surface tells the window hides and shows; and as the keyboard
	// leaves it out of sight, as a window ordered out by Window.Hide does
	// on macOS, where AppKit may tell its occlusion no more, or comes to
	// it, which shows it.
	e.watch(func(ev *platform.SurfaceEvent) {
		var hidden bool
		switch ev.Kind {
		case platform.SurfaceHidden, platform.SurfaceShown:
			hidden = ev.Kind == platform.SurfaceHidden
		case platform.SurfaceBlur:
			if !ok || !h.occluded() {
				return
			}
			hidden = true
		case platform.SurfaceFocus:
		default:
			return
		}
		e.handle(func() { s.Set(hidden) })
	})
	return s
}

// Region returns the user's regional formats (mygo.App.Region): the
// locale of the formats, the first day of the week and the hour cycle,
// which dates and times follow. It is read as a signal is, and changes as
// the system's settings do.
func (c *Context) Region() Reader[i18n.Region] {
	e := c.e
	if r, ok := e.regionSig.(*reactive.Signal[i18n.Region]); ok {
		return r
	}
	h, ok := e.host.(windowStateHost)
	var now i18n.Region
	if ok {
		now = h.region()
	}
	r := reactive.NewSignal(now)
	e.regionSig = r
	if ok {
		e.regionChanged = func() { e.handle(func() { r.Set(h.region()) }) }
	}
	return r
}

// windowStateHost is the side of a window's host that tells whether
// nothing of the window shows, and the user's regional formats.
type windowStateHost interface {
	occluded() bool
	region() i18n.Region
}

// occluded reports whether nothing of the window shows: never before its
// first frame reached the surface.
func (h *windowHost) occluded() bool {
	if !h.shown {
		return false
	}
	s, ok := h.conn.Surface.(platform.OccludableSurface)
	return ok && s.Occluded()
}

func (h *windowHost) region() i18n.Region {
	if h.conn.Region == nil {
		return i18n.Region{}
	}
	return h.conn.Region()
}

// activeChanged draws the window active or not, as the system says.
func (h *windowHost) activeChanged() {
	e, on := h.e, h.conn.Active == nil || h.conn.Active()
	if !on && !e.unfocused {
		// It never had the keyboard, whose leaving would have told
		// (platform.SurfaceBlur): its caret goes as it would then.
		e.unfocused = true
		e.updateTextInput()
		if e.activeFn != nil {
			e.activeFn(false)
		}
	}
	e.setActive(on)
}

func (h *testHost) occluded() bool      { return h.plat.hidden }
func (h *testHost) region() i18n.Region { return h.plat.region }

// SetWindowActive draws the window active or not, as the system does as
// the keyboard goes to it and leaves it (Context.WindowActive).
func (t *Tester) SetWindowActive(on bool) {
	t.e.setActive(on)
	t.Frame()
}

// SetWindowHidden hides the window or shows it again, as a window is
// minimized or covered (Context.WindowHidden).
func (t *Tester) SetWindowHidden(hidden bool) {
	t.h.plat.hidden = hidden
	k := platform.SurfaceShown
	if hidden {
		k = platform.SurfaceHidden
	}
	t.send(platform.SurfaceEvent{Kind: k})
}

// SetRegion sets the user's regional formats (Context.Region), which
// dates and times follow, as a window does when the system's change. The
// zero Region, a Tester's to begin with, has the controls use those CLDR
// gives the window's language.
func (t *Tester) SetRegion(r i18n.Region) {
	t.h.plat.region = r
	if fn := t.e.regionChanged; fn != nil {
		fn()
	}
	t.Frame()
}
