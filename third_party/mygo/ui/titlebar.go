package ui

import (
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
)

// TitleBar is the room the window controls take in a window with a
// hidden title bar, in DIPs: Height from the top edge, Left and Right from
// the side edges, and Bottom below the top edge: on macOS the bottom edge
// of the traffic lights, and Height on Linux and Windows, where the
// controls fill the band. ControlsLeft is how far from the left edge the
// controls on the left start, as the traffic lights' close button on
// macOS, and ControlsRight how far from the right edge those on the right
// end, 0 where they reach it, as on Windows: the room before them, part of
// Left and Right. On macOS, where Left ends at the zoom button, a sidebar
// under the traffic lights Left + ControlsLeft wide leaves as much room
// after them as before.
type TitleBar struct {
	Height, Left, Right, Bottom float32
	ControlsLeft, ControlsRight float32
}

// TitleBar returns the room the window controls take in a window with a
// hidden title bar (mygo.WindowOptions.TitleBarStyle), whose view draws
// the title bar under them: the traffic lights on macOS, the window
// buttons on Linux and Windows. It is zero in other windows and in full
// screen, where the controls hide, and changes as they do. Keep clear of
// the controls, and let the title bar drag the window:
//
//	bar := c.TitleBar()
//	ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
//		b := bar.Get()
//		return s.Of(s.Height(max(b.Height, 32)), s.Padding(0, b.Right, 0, b.Left))
//	}))
func (c *Context) TitleBar() Reader[TitleBar] {
	e := c.e
	if bar, ok := e.bar.(*reactive.Signal[TitleBar]); ok {
		return bar
	}
	var now TitleBar
	h, ok := e.host.(titleBarHost)
	if ok {
		now = e.titleBar(h)
	}
	bar := reactive.NewSignal(now)
	e.bar = bar
	if ok {
		h.watchTitleBar(func() { e.handle(func() { bar.Set(e.titleBar(h)) }) })
	}
	return bar
}

// titleBarHost is the side of a window's host that tells the room its
// controls take.
type titleBarHost interface {
	titleBar() TitleBar
	// watchTitleBar has fn run when titleBar changes.
	watchTitleBar(fn func())
}

func (h *windowHost) titleBar() TitleBar {
	if h.conn.TitleBar == nil {
		return TitleBar{}
	}
	t := h.conn.TitleBar()
	return TitleBar{Height: float32(t.Height), Left: float32(t.Left), Right: float32(t.Right), Bottom: float32(t.Bottom),
		ControlsLeft: float32(t.ControlsLeft), ControlsRight: float32(t.ControlsRight)}
}

func (h *windowHost) watchTitleBar(fn func()) { h.conn.TitleBarChanged = fn }

// windowControlHost is the side of a window's host that moves and
// maximizes the window for a title bar the view draws.
type windowControlHost interface {
	startDrag()
	titleBarDoubleClicked()
}

func (h *windowHost) startDrag() {
	if h.conn.StartDrag != nil {
		h.conn.StartDrag()
	}
}

func (h *windowHost) titleBarDoubleClicked() {
	if h.conn.TitleBarDoubleClicked != nil {
		h.conn.TitleBarDoubleClicked()
	}
}

// DragWindow makes the element a handle that moves the window, such as
// the title bar of a window with a hidden one: a press on it, or on what
// it holds that takes no press of its own, moves the window, and a double
// click does what one on the system's title bar does, as maximizing the
// window (OnWindowDoubleClick changes that). A finger landing on it moves
// the window too, unless what it is in scrolls. The keyboard focus stays
// where it is, as with a press on the system's title bar.
func (el Element) DragWindow() Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		e.n(id).flags |= flagDragWindow
		e.hitDirty = true
		e.windowControls()
	}
	return el
}

// OnWindowDoubleClick runs fn for a double click on the element, a
// DragWindow handle, which then no longer does what the system's title
// bar does: the view does what a double click there means to it, as a
// sidebar starting something new. The handle still moves the window.
func (el Element) OnWindowDoubleClick(fn func()) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		w := e.windowControls()
		if w.doubles == nil {
			w.doubles = map[nodeID]doubleClick{}
		}
		w.doubles[id] = doubleClick{e.n(id).gen, fn}
	}
	return el
}

// windowControls is what the window's title bar drawn by the view needs.
type windowControls struct {
	doubles map[nodeID]doubleClick
}

type doubleClick struct {
	gen uint32
	fn  func()
}

// windowControls returns the window's, making its hooks the first time.
func (e *engine) windowControls() *windowControls {
	if w, ok := e.winCtl.(*windowControls); ok {
		return w
	}
	w := &windowControls{}
	e.winCtl = w
	e.dragWin = func(id nodeID, clicks int) {
		if clicks == 2 {
			if d, ok := w.doubles[id]; ok && d.gen == e.n(id).gen {
				e.handle(d.fn)
				return
			}
		}
		h, ok := e.host.(windowControlHost)
		switch {
		case !ok:
		case clicks == 2:
			h.titleBarDoubleClicked()
		default:
			h.startDrag()
		}
	}
	e.on(platform.DragRegionAt, func(ev platform.SurfaceEvent) bool { return e.dragRegionAt(evPoint(ev)) })
	return w
}

// dragRegionAt reports whether a finger landing at p moves the window, as
// a press of the first button does there: the innermost element under it
// that takes presses is a DragWindow handle and nothing else, and nothing
// around it scrolls, as a sidebar that is a drag region does, which the
// finger scrolls instead.
func (e *engine) dragRegionAt(p Point) bool {
	drag := false
	for id := e.pressHit(p); id != 0; id = e.n(id).parent {
		n := e.n(id)
		if x := e.ext[id]; x != nil {
			sx, sy := e.style(id).scrolls()
			if sy && x.scroll.contentH > n.h || sx && x.scroll.contentW > n.w {
				return false
			}
			if x.scroll.virt != nil {
				if _, content, view := x.scroll.virt.bar(); content > view {
					return false
				}
			}
		}
		if !drag && n.flags&(flagClickable|flagFocusable|flagTextInput|flagDragWindow) != 0 {
			if n.flags&(flagClickable|flagFocusable|flagTextInput|flagDragWindow) != flagDragWindow || n.flags&flagDisabled != 0 {
				return false
			}
			drag = true
		}
	}
	return drag
}

// MaximizeButton marks the element as the window's maximize button, which
// the view draws in a window with a hidden title bar without the system's
// (mygo.WindowOptions.HideWindowButtons): on Windows 11, holding the
// pointer over it shows the snap layouts, as over the system's. It takes
// the pointer as any element does, and the view maximizes the window when
// it is clicked (mygo.Window.Maximize). The last element marked counts;
// elsewhere it does nothing.
func (el Element) MaximizeButton() Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	m, _ := e.maxBtn.(*maximizeButton)
	if m == nil {
		m = &maximizeButton{}
		e.maxBtn = m
		e.afterFrame(func() { m.place(e) })
	}
	m.id, m.gen = id, e.n(id).gen
	e.wake()
	return el
}

// maximizeButton is where the view shows the window's maximize button.
type maximizeButton struct {
	id   nodeID
	gen  uint32
	last Rect
}

// maximizeHost is the side of a window's host that makes the view's
// maximize button the system's for the pointer.
type maximizeHost interface{ setMaximizeButton(r Rect) }

func (h *windowHost) setMaximizeButton(r Rect) {
	if s, ok := h.conn.Surface.(platform.MaximizeButtonSurface); ok {
		s.SetMaximizeButton(rectF(r))
	}
}

// place tells the window where the button shows, when it moved.
func (m *maximizeButton) place(e *engine) {
	var r Rect
	if e.alive(m.id, m.gen) && e.shown(m.id) {
		r = e.absRect(m.id).Intersect(e.clipOf(m.id))
		if r.Empty() {
			r = Rect{}
		}
	}
	r = e.windowRect(r)
	if r == m.last {
		return
	}
	m.last = r
	if h, ok := e.host.(maximizeHost); ok {
		h.setMaximizeButton(r)
	}
}
