package ui

import (
	"math"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
)

// The zooms SetZoom takes; others are clamped to them.
const (
	minZoom = 0.25
	maxZoom = 5
)

// zoomState is a zoomed window's: the content's zoom, and the window's own
// size, scale and insets, in its DIPs.
type zoomState struct {
	z           float32
	w, h, scale float32
	insets      platform.Insets
}

// Size is the size of a window's content, in DIPs (Context.Size).
type Size struct{ Width, Height float32 }

// windowSignal keeps the concrete signals and their setters out of apps
// that never read the window's size or scale.
type windowSignal[T any] interface {
	Reader[T]
	Set(T)
}

// Size returns the size of the window's content, in its DIPs. It is read
// as a signal is, and changes as the window resizes or the content zooms:
//
//	size := c.Size()
//	ui.Text(func() string {
//		if size.Get().Width < 600 {
//			return "narrow"
//		}
//		return "wide"
//	})
func (c *Context) Size() Reader[Size] {
	e := c.e
	if e.sizeSig == nil {
		e.sizeSig = reactive.NewSignal(Size{e.width, e.height})
	}
	return e.sizeSig
}

// Scale returns the number of device pixels per DIP of the window. It
// changes when the window moves to a display of a different scale.
// SetZoom leaves it unchanged. For the pixels per DIP of the content,
// multiply Scale().Get() by Zoom() in a binding, memo or effect.
func (c *Context) Scale() Reader[float32] {
	e := c.e
	if e.scaleSig == nil {
		_, _, scale := e.windowSize()
		e.scaleSig = reactive.NewSignal(scale)
	}
	return e.scaleSig
}

// SetZoom zooms the window's content by z, as a browser zooms a page: the
// view is laid out in a window 1/z its size and shown z times larger,
// drawn at the screen's resolution times z, so that text, icons, vectors
// and images stay as sharp as at that size natively, not a picture of the
// window scaled up. 1 shows the content at its size; the zoom stays until
// set again, and is clamped to between 0.25 and 5.
//
// What the view sees is zoomed: Size, TitleBar, SafeArea, Bounds and every
// length are in the content's DIPs, z of them to the window's. The pointer,
// text input, input methods, accessibility, context menus, drags, web views
// and the window's drag regions follow it. The window's own sizes are not
// zoomed: mygo's Window.SetContentSize and ContentSize are in the window's
// DIPs, z times the content's.
//
//	c := ui.Current()
//	ui.Shortcut(ui.Cmd, ui.KeyEqual, func() { c.SetZoom(c.Zoom() * 1.25) })
//	ui.Shortcut(ui.Cmd, ui.KeyMinus, func() { c.SetZoom(c.Zoom() / 1.25) })
//	ui.Shortcut(ui.Cmd, ui.Key0, func() { c.SetZoom(1) })
func (c *Context) SetZoom(z float32) { c.e.setZoom(z) }

// Zoom returns the zoom SetZoom set, 1 for none. A binding, memo or effect
// reading it runs again when it changes.
func (c *Context) Zoom() float32 {
	readWindowValue(&c.e.zoomSig)
	return c.e.zoomFactor()
}

// zoomFactor is the content's zoom, 1 for none.
func (e *engine) zoomFactor() float32 {
	if e.zoom == nil {
		return 1
	}
	return e.zoom.z
}

// zoomed reports whether the content is zoomed.
func (e *engine) zoomed() bool { return e.zoom != nil && e.zoom.z != 1 }

func (e *engine) setZoom(z float32) {
	if math.IsNaN(float64(z)) || z <= 0 {
		z = 1
	}
	z = min(max(z, minZoom), maxZoom)
	if z == e.zoomFactor() {
		return
	}
	if e.zoom == nil {
		// Until now the engine's size was the window's.
		e.zoom = &zoomState{z: 1, w: e.width, h: e.height, scale: e.scale, insets: e.insets}
	}
	zs := e.zoom
	zs.z = z
	e.hitDirty = true
	e.changed(e.zoomSig)
	e.setSize(zs.w, zs.h, zs.scale)
	e.setInsets(zs.insets)
	e.setReserved(e.reserved)
	if bar, ok := e.bar.(*reactive.Signal[TitleBar]); ok {
		if h, ok := e.host.(titleBarHost); ok {
			e.handle(func() { bar.Set(e.titleBar(h)) })
		}
	}
	// What the window places by the content's boxes, as web views, is
	// placed anew though nothing moved in the content.
	e.moved++
	e.markAll(dirtyPaint)
	e.wake()
}

// setSize sets the size of the window, in its DIPs, and how many device
// pixels one is: the content's, zoomed.
func (e *engine) setSize(w, h, scale float32) {
	windowScale := scale
	if zs := e.zoom; zs != nil {
		zs.w, zs.h, zs.scale = w, h, scale
		if z := zs.z; z != 1 {
			w, h, scale = w/z, h/z, scale*z
		}
	}
	if scale != e.scale {
		e.scale = scale
		e.markAll(dirtyPaint)
	}
	if w == e.width && h == e.height && (e.scaleSig == nil || e.scaleSig.Peek() == windowScale) {
		return
	}
	e.width, e.height = w, h
	// A move between displays can change both values. Publish them together.
	if e.sizeSig != nil || e.scaleSig != nil {
		e.handle(func() {
			if e.sizeSig != nil {
				e.sizeSig.Set(Size{w, h})
			}
			if e.scaleSig != nil {
				e.scaleSig.Set(windowScale)
			}
		})
	}
}

// windowSize returns the size of the window, in its DIPs, and how many
// device pixels one is.
func (e *engine) windowSize() (w, h, scale float32) {
	if zs := e.zoom; zs != nil {
		return zs.w, zs.h, zs.scale
	}
	return e.width, e.height, e.scale
}

// pixels returns the size of the frame in device pixels: the window's,
// whose rounding a zoom keeps.
func (e *engine) pixels() (int, int) {
	w, h, s := e.width, e.height, e.scale
	if e.zoomed() {
		w, h, s = e.zoom.w, e.zoom.h, e.zoom.scale
	}
	return platform.FramePixels(w, h, s)
}

// fromWindow maps a surface event from the window's DIPs to the
// content's: its position, a finger's contact, and the distance a
// touchpad scrolls, which the content follows; a wheel's lines scroll as
// far as unzoomed.
func (e *engine) fromWindow(ev *platform.SurfaceEvent) {
	z := float64(e.zoom.z)
	ev.X, ev.Y = ev.X/z, ev.Y/z
	ev.Width, ev.Height = ev.Width/z, ev.Height/z
	if ev.Precise {
		ev.DX, ev.DY = ev.DX/z, ev.DY/z
	}
}

// toWindow maps a rectangle of the content to the window's DIPs.
func (e *engine) toWindow(r platform.RectF) platform.RectF {
	if !e.zoomed() {
		return r
	}
	z := float64(e.zoom.z)
	return platform.RectF{X: r.X * z, Y: r.Y * z, W: r.W * z, H: r.H * z}
}

// windowRect maps a rectangle of the content to the window's DIPs.
func (e *engine) windowRect(r Rect) Rect {
	if !e.zoomed() {
		return r
	}
	z := e.zoom.z
	return Rect{r.X * z, r.Y * z, r.W * z, r.H * z}
}

// windowPoint maps a point of the content to the window's DIPs.
func (e *engine) windowPoint(p Point) Point {
	if !e.zoomed() {
		return p
	}
	return Point{p.X * e.zoom.z, p.Y * e.zoom.z}
}

// titleBar returns the room the window controls take, in the content's
// DIPs.
func (e *engine) titleBar(h titleBarHost) TitleBar {
	b := h.titleBar()
	if e.zoomed() {
		z := e.zoom.z
		b = TitleBar{Height: b.Height / z, Left: b.Left / z, Right: b.Right / z, Bottom: b.Bottom / z}
	}
	return b
}

// contentInsets maps the window's insets to the content's DIPs.
func (e *engine) contentInsets(in platform.Insets) platform.Insets {
	if zs := e.zoom; zs != nil {
		zs.insets = in
		if zs.z != 1 {
			z := float64(zs.z)
			in = platform.Insets{Top: in.Top / z, Right: in.Right / z, Bottom: in.Bottom / z, Left: in.Left / z}
		}
	}
	return in
}

// windowAccess maps the boxes of an accessibility tree to the window's
// DIPs, in place.
func (e *engine) windowAccess(t *platform.AccessTree) *platform.AccessTree {
	if e.zoomed() && t != nil {
		for i := range t.Nodes {
			t.Nodes[i].Bounds = e.toWindow(t.Nodes[i].Bounds)
			t.Nodes[i].Visible = e.toWindow(t.Nodes[i].Visible)
			for j := range t.Nodes[i].LineBoxes {
				b := &t.Nodes[i].LineBoxes[j].Bounds
				*b = e.toWindow(*b)
			}
		}
	}
	return t
}

// windowInput maps where an input method shows its candidates to the
// window's DIPs.
func (e *engine) windowInput(s platform.TextInputState) platform.TextInputState {
	s.Caret = e.toWindow(s.Caret)
	return s
}

// windowWebViews maps where the frame shows its web views to the window's
// DIPs, in place.
func (e *engine) windowWebViews(list []platform.WebViewPlacement) {
	if !e.zoomed() {
		return
	}
	z := float64(e.zoom.z)
	for i := range list {
		p := &list[i]
		p.Frame, p.Clip = e.toWindow(p.Frame), e.toWindow(p.Clip)
		// The page lays out at the window's DIPs, unscaled by the zoom.
		p.Width, p.Height = p.Width*z, p.Height*z
		for j := range p.Radii {
			p.Radii[j] *= z
		}
		for j := range p.Covers {
			p.Covers[j] = e.toWindow(p.Covers[j])
		}
	}
}

// windowGlass maps where the frame shows the system's glass to the
// window's DIPs, in place.
func (e *engine) windowGlass(list []platform.GlassPlacement) {
	if !e.zoomed() {
		return
	}
	z := float64(e.zoom.z)
	for i := range list {
		p := &list[i]
		p.Frame, p.Clip = e.toWindow(p.Frame), e.toWindow(p.Clip)
		for j := range p.Radii {
			p.Radii[j] *= z
		}
		p.CornerRadius *= z
	}
}
