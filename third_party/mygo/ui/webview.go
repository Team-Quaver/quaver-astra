package ui

import (
	"slices"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/surface"
	"github.com/egoist/mygo/internal/viewhost"
	"github.com/egoist/mygo/style"
)

// NativeWebView is a web view a window made for its content to show,
// as *mygo.WebView, of mygo.Window.NewWebView.
type NativeWebView = surface.WebView

// WebView shows a web view, made with mygo.Window.NewWebView, in the
// element's content box. A web view has no size of its own: the element
// stretches across its container (AlignSelf Stretch), and takes the room
// along it with Grow or a size:
//
//	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
//		sidebar()
//		ui.WebView(app.docs).Style(s.Grow(1))
//	})
//
// The web view shows while its element is in the window and not hidden,
// and hides, keeping its page, while it is not: a Show switching tabs
// shows the web view of the tab shown. The element paints a hole through
// the window's content (the web view is under it, the system's own view),
// as rounded as its Radius and cut by the scroll containers around it, so
// that what paints after it shows over the page: its children, popovers,
// menus, dialogs, tooltips and toasts. The page takes the pointer where it
// shows and nothing painted over it takes it, and the keyboard once
// clicked, focused (mygo.WebView.Focus) or tabbed into: Tab stops at the
// element. The keys the page leaves unhandled come to native UI as if the
// element had the focus, which the OnKey handlers around it and the
// shortcuts see. Its background and border paint around the page, which
// its opacity fades, and assistive technology finds the page inside it.
// The window learns where it shows only in the frames that moved boxes.
//
// The element paints the hole with Draw: an app's Draw on it replaces it.
// To close a *mygo.WebView as its element goes, destroy it in OnCleanup:
//
//	v, _ := win.NewWebView(mygo.WebViewOptions{})
//	ui.OnCleanup(func() { v.Destroy() })
//	ui.WebView(v)
//
// A Tester, having no window, shows a TestWebView in its place.
func WebView(v NativeWebView) Element {
	c := here()
	el := c.add(kindBox).baseStyle(style.AlignSelf(style.Stretch))
	if v != nil {
		c.e.webs().show(el.id, v)
	}
	return el
}

// NativeView shows a view of the platform, a value of a native module's
// interface that embeds native.View (an NSView on macOS), in the element's
// content box, as WebView shows a web view: it has no size of its own and
// takes its size from layout, it is cut to the element's Radius, and what
// paints after it shows over it, its children first. Make the view once,
// outside the view function, and show it from there:
//
//	ui.NativeView(app.player).Style(fill).Children(func() {
//		ui.Text(caption).Style(caption)
//	})
//
// The view takes the pointer where it shows, and the keyboard once
// clicked or tabbed into, as any view of the platform. A view whose
// element is not in the window hides and keeps its state; one closed
// leaves the window. Where views of the platform cannot show, as in
// browsers, the element shows nothing.
//
// v is nil where the module has no implementation, its constructor having
// returned errors.ErrUnsupported: the element is then a plain box, which
// paints its background and children, so a view can show something else
// in the view's place.
func NativeView(v PlatformView) Element {
	c := cur()
	var h uintptr
	if v != nil {
		h = v.NativeView()
	}
	el := c.add(kindBox).baseStyle(style.AlignSelf(style.Stretch))
	if h == 0 {
		return el // no implementation, or closed
	}
	w := c.e.webs()
	var pv *platformView
	for _, p := range w.views {
		// One gone may have had the address of a view made since.
		if p.h == h && !p.gone {
			pv = p
			break
		}
	}
	if pv == nil {
		pv = &platformView{h: h, w: w}
		w.views = append(w.views, pv)
	}
	w.show(el.id, pv)
	return el
}

// PlatformView is a view of the platform, which NativeView shows: a value
// of a native module's interface that embeds native.View.
type PlatformView interface {
	// NativeView returns the view, an NSView* on macOS, or 0 once it is
	// closed. On Windows it is content DirectComposition shows (what
	// IDCompositionVisual::SetContent takes: an IDXGISwapChain1 made with
	// CreateSwapChainForComposition, which is scaled to the element, or an
	// IDCompositionSurface), which the window holds a reference to while
	// it shows it; the app draws it. A swap chain the app resizes is
	// scaled again in the next frame, which Element.Repaint asks for.
	NativeView() uintptr
}

// webHost is the side of a window's host that shows web views and views
// of the platform under its surface.
type webHost interface {
	// webViewOf returns the native side of v in the window, nil when it
	// is of another window or destroyed.
	webViewOf(v NativeWebView) platform.WebView
	// embedView puts the view of the platform h under the surface,
	// returning what stands for it there, or nil where it cannot; gone
	// runs once the view is closed or released.
	embedView(h uintptr, gone func()) platform.WebView
	// placeWebViews shows the web views where the last frame shows them.
	placeWebViews(list []platform.WebViewPlacement)
}

func (h *windowHost) webViewOf(v NativeWebView) platform.WebView { return v.SurfaceWebView(h.conn) }

func (h *windowHost) embedView(view uintptr, gone func()) platform.WebView {
	if viewhost.Embed == nil {
		return nil
	}
	return viewhost.Embed(h.conn.Surface, view, gone)
}

func (h *windowHost) placeWebViews(list []platform.WebViewPlacement) {
	if h.conn.PlaceWebViews != nil {
		h.conn.PlaceWebViews(list)
	} else {
		h.conn.Surface.PlaceWebViews(list)
	}
}

// webViews are the elements of a window showing web views and views of
// the platform, and where the last frame showed them.
type webViews struct {
	e     *engine
	elems []*webElem
	// views are the views of the platform NativeView showed.
	views []*platformView
	// moved is the engine's count of moves the placements were made at,
	// and dirty says they must be made again all the same.
	moved uint32
	dirty bool
	// placed is what the window was last told.
	placed []platform.WebViewPlacement
	shown  []*webElem
}

// webElem is an element showing a web view.
type webElem struct {
	id  nodeID
	gen uint32
	v   NativeWebView
	// native is the web view's native side, as the last placement found
	// it; opacity how opaque the hole painted it.
	native             platform.WebView
	opacity            float32
	contentW, contentH int32
	// faded says an element around it, or it, faded out whole in the
	// frame that painted it last, which painted no hole.
	faded bool
}

// fader hears of an element faded out whole, which paints nothing of
// what is inside it: the window's web views (webViews), once it has
// any.
type fader interface{ fadedOut(id nodeID) }

// fadedOut has the web views in id, faded out whole, placed where they
// are at an opacity of none, for the host to fade their pages away by.
func (w *webViews) fadedOut(id nodeID) {
	e := w.e
	for _, we := range w.elems {
		if we.faded || !e.alive(we.id, we.gen) {
			continue
		}
		for a := we.id; a != 0; a = e.n(a).parent {
			if a == id {
				we.faded, we.opacity, w.dirty = true, 0, true
				break
			}
		}
	}
}

// webs returns the window's web views, making their hooks the first time.
func (e *engine) webs() *webViews {
	if w, ok := e.web.(*webViews); ok {
		return w
	}
	w := &webViews{e: e, dirty: true}
	e.web = w
	e.afterFrame(w.place)
	e.on(platform.WebViewPress, w.press)
	e.on(platform.WebViewKey, w.key)
	e.on(platform.WebViewTabOut, w.tabOut)
	return w
}

// show makes the element id show v.
func (w *webViews) show(id nodeID, v NativeWebView) {
	e := w.e
	we := &webElem{id: id, gen: e.n(id).gen, v: v, opacity: 1}
	w.elems = append(w.elems, we)
	w.dirty = true
	// Tab stops at it to give its page the keyboard, which shows its own
	// focus.
	e.n(id).flags |= flagFocusable
	x := e.x(id)
	x.widget = we
	x.role = platform.RoleGroup
	x.moreOf().draw = func(p *Painter, r Rect) { w.hole(p, we, r) }
	x.moreOf().onTabIn = func(back bool) {
		if n := w.native(we); n != nil {
			n.TabInto(back)
		}
	}
	x.accOf().accessIn = func(t *platform.AccessTree, parent int) { w.access(we, t, parent) }
	x.moreOf().gone = func() {
		w.elems = slices.DeleteFunc(w.elems, func(o *webElem) bool { return o == we })
		w.dirty = true
		e.wake()
	}
	e.mark(id, dirtyPaint)
}

// native returns the native side of we's web view in the window.
func (w *webViews) native(we *webElem) platform.WebView {
	h, ok := w.e.host.(webHost)
	if !ok {
		return nil
	}
	if pv, ok := we.v.(*platformView); ok {
		return pv.embed(h)
	}
	return h.webViewOf(we.v)
}

// pageNodeID marks the IDs of the nodes standing for pages in the
// accessibility tree, apart from their elements'.
const pageNodeID = 1 << 62

// access adds the node of we's page, which the platform's elements of the
// page are inside, under the node at parent.
func (w *webViews) access(we *webElem, t *platform.AccessTree, parent int) {
	n := w.native(we)
	if n == nil {
		return
	}
	t.Nodes = append(t.Nodes, platform.AccessNode{
		ID: uint64(we.id) | pageNodeID, Parent: parent, Role: platform.RoleGroup, WebView: n,
		Bounds: rectF(w.e.contentBox(we.id)),
	})
}

// hole paints the hole showing we's web view: the element's content box,
// rounded as its border's inner edge less its padding.
func (w *webViews) hole(p *Painter, we *webElem, r Rect) {
	e := w.e
	l, t, rr, bb := e.style(we.id).edges()
	b := Rect{r.X + l, r.Y + t, r.W - l - rr, r.H - t - bb}
	if b.W <= 0 || b.H <= 0 {
		return
	}
	// At the painter's opacity, which add gives it.
	p.add(scene.Op{Kind: scene.OpHole, Rect: p.snap(b), Radii: e.holeRadii(we.id, r, p.scale), Continuous: continuousCorners})
	// Nothing over the page is opaque (Painter.covered).
	p.addHole(p.s.Ops[len(p.s.Ops)-1])
	we.faded = false
	if p.copying {
		// A copy, as the one a drag paints under the pointer, tells
		// nothing of the page, which stays where the element is.
		return
	}
	// Where a background was painted under it, opaque or through, the
	// hole's partial erase blends the page with it; where none was, as in
	// a transparent window, the page itself fades.
	fade := p.opacity
	if fade < 1 && w.paintedUnder(we.id) {
		fade = 1
	}
	if fade != we.opacity {
		we.opacity = fade
		w.dirty = true
	}
}

// paintedUnder reports whether the window, or an element around id,
// painted a background, opaque or through, under all of id's content box.
func (w *webViews) paintedUnder(id nodeID) bool {
	e := w.e
	if e.theme.Resolve(e.style(e.root).Background).A > 0 {
		return true
	}
	r := e.contentBox(id)
	for a := e.n(id).parent; a != 0; a = e.n(a).parent {
		if e.n(a).kind == kindGroup || e.theme.Resolve(e.style(a).Background).A == 0 {
			continue
		}
		if b := e.absRect(a); r.X >= b.X && r.Y >= b.Y && r.X+r.W <= b.X+b.W && r.Y+r.H <= b.Y+b.H {
			return true
		}
	}
	return false
}

// holeRadii returns the radii of the corners of the hole in id's content
// box, in pixels at scale pixels per DIP: its border's inner edge less its
// padding.
func (e *engine) holeRadii(id nodeID, r Rect, scale float32) [4]float32 {
	st := e.style(id)
	box := scene.Rect{X: round(r.X * scale), Y: round(r.Y * scale), W: round(r.W * scale), H: round(r.H * scale)}
	l, t, rr, b := st.edges()
	in := [4]float32{t * scale, rr * scale, b * scale, l * scale}
	_, radii := scene.InnerRadii(box, scene.Corners(box, scene.Uniform(st.Radius*scale), continuousCorners), in)
	for i := range radii {
		radii[i] = abs32(radii[i])
	}
	return radii
}

// place tells the window where the frame shows its web views, in the
// order they paint, unless it is where the last frame showed them. Only
// frames that moved boxes make the placements again.
func (w *webViews) place() {
	e := w.e
	if len(w.views) > 0 {
		w.views = slices.DeleteFunc(w.views, func(p *platformView) bool { return p.gone })
	}
	if !w.dirty && w.moved == e.moved {
		// Nothing moved; a web view destroyed, given to another window,
		// or whose swap chain resized since makes placement run again.
		for _, we := range w.shown {
			n := w.native(we)
			if n != we.native {
				w.dirty = true
				break
			}
			if cs, ok := n.(platform.ContentSizeWebView); ok {
				if cw, ch := cs.ContentSize(); cw != we.contentW || ch != we.contentH {
					w.dirty = true
					break
				}
			}
		}
		if !w.dirty {
			return
		}
	}
	w.dirty, w.moved = false, e.moved
	h, ok := e.host.(webHost)
	if !ok {
		return
	}
	elems := slices.Clone(w.elems)
	slices.SortStableFunc(elems, func(a, b *webElem) int {
		switch {
		case a.id == b.id:
			return 0
		case e.paintsBefore(a.id, b.id):
			return -1
		}
		return 1
	})
	var list []platform.WebViewPlacement
	var shown []*webElem
	contentChanged := false
	for _, we := range elems {
		if !e.alive(we.id, we.gen) || !e.shown(we.id) || !e.n(we.id).painted && !we.faded {
			continue
		}
		n := w.native(we)
		we.native = n
		if n == nil {
			continue
		}
		if cs, ok := n.(platform.ContentSizeWebView); ok {
			if cw, ch := cs.ContentSize(); cw != we.contentW || ch != we.contentH {
				we.contentW, we.contentH = cw, ch
				contentChanged = true
			}
		}
		b := e.contentBox(we.id)
		clip := e.clipOf(we.id).Intersect(b)
		if b.Empty() || clip.Empty() {
			continue
		}
		// In a posed element, as a panel scaled by half, the page shows
		// where the poses move and scale its box, laid out at its own
		// size: a picture of it, as the platform shows it.
		lw, lh := b.W, b.H
		posed := func(r Rect) Rect { return r }
		if lb, sb := e.absRect(we.id), e.shownBox(we.id); lb != sb && lb.W > 0 && lb.H > 0 {
			sx, sy := sb.W/lb.W, sb.H/lb.H
			posed = func(r Rect) Rect { return Rect{sb.X + (r.X-lb.X)*sx, sb.Y + (r.Y-lb.Y)*sy, r.W * sx, r.H * sy} }
		}
		covers := e.covers(we.id, clip)
		for i, c := range covers {
			covers[i] = rectF(posed(Rect{float32(c.X), float32(c.Y), float32(c.W), float32(c.H)}))
		}
		b, clip = posed(b), posed(clip)
		// On whole pixels, as the hole is.
		s := e.scale
		px := func(r Rect) Rect {
			return Rect{round(r.X*s) / s, round(r.Y*s) / s, round((r.X+r.W)*s)/s - round(r.X*s)/s, round((r.Y+r.H)*s)/s - round(r.Y*s)/s}
		}
		b, clip = px(b), px(clip)
		p := platform.WebViewPlacement{WebView: n, Frame: rectF(b), Clip: rectF(clip),
			Width: float64(lw), Height: float64(lh), Opacity: float64(we.opacity)}
		for i, r := range e.holeRadii(we.id, e.absRect(we.id), s) {
			p.Radii[i] = float64(r / s)
		}
		p.Covers = covers
		list = append(list, p)
		shown = append(shown, we)
	}
	w.shown = shown
	e.windowWebViews(list)
	if !contentChanged && slices.EqualFunc(list, w.placed, samePlacement) {
		return
	}
	w.placed = list
	h.placeWebViews(list)
}

// samePlacement reports whether a and b place a web view alike.
func samePlacement(a, b platform.WebViewPlacement) bool {
	return a.WebView == b.WebView && a.Frame == b.Frame && a.Clip == b.Clip && a.Width == b.Width &&
		a.Height == b.Height && a.Radii == b.Radii && a.Opacity == b.Opacity && slices.Equal(a.Covers, b.Covers)
}

// covers returns the boxes, within clip, of what paints over id and takes
// the pointer: there the pointer is the surface's, not the page's. Those
// inside a box already found add nothing.
func (e *engine) covers(id nodeID, clip Rect) []platform.RectF {
	var out []platform.RectF
	e.over(id, clip, func(c nodeID, cc Rect) {
		if !e.takesPointer(c) {
			return
		}
		r := e.absRect(c).Intersect(cc).Intersect(clip)
		if r.Empty() {
			return
		}
		f := rectF(r)
		for _, o := range out {
			if f.X >= o.X && f.Y >= o.Y && f.X+f.W <= o.X+o.W && f.Y+f.H <= o.Y+o.H {
				return
			}
		}
		out = append(out, f)
	})
	// The layers above take the pointer in their panels, and a modal one
	// everywhere.
	for i := e.rootIndex(e.topOf(id)); i < len(e.layers); i++ {
		l := e.layers[i]
		var r Rect
		switch {
		case l.flags&layerNoInput != 0:
			continue
		case l.flags&layerModal != 0:
			r = clip
		case l.panel != 0 && e.shown(l.panel):
			r = e.absRect(l.panel).Intersect(clip)
		}
		if !r.Empty() {
			out = append(out, rectF(r))
		}
	}
	return out
}

// elemOf returns the element showing the web view whose native side is n,
// as the last placement found it.
func (w *webViews) elemOf(n platform.WebView) *webElem {
	for _, we := range w.shown {
		if we.native == n && w.e.alive(we.id, we.gen) && w.native(we) == n {
			return we
		}
	}
	return nil
}

// press handles a press that went to a web view: the elements under it
// hover, the layers it is outside of close, and the focus goes to the web
// view's element, as its page has the keyboard, but nothing is pressed.
func (w *webViews) press(ev platform.SurfaceEvent) bool {
	e := w.e
	p := evPoint(ev)
	e.pointer, e.pointerIn = p, true
	e.setHover(e.hit(p))
	if e.pressOutside(p) {
		return false
	}
	if ev.Button != 0 {
		return false
	}
	for id := e.hit(p); id != 0; id = e.n(id).parent {
		if x := e.ext[id]; x != nil {
			if _, ok := x.widget.(*webElem); ok {
				e.setFocus(id, false)
				return false
			}
		}
	}
	return false
}

// key handles a key pressed in a page that the page left unhandled: the
// content takes it as if the element showing the web view had the focus,
// which it moves there, without showing it, as the page has the keyboard.
// The OnKey handlers around it and the shortcuts see it.
func (w *webViews) key(ev platform.SurfaceEvent) bool {
	if ev.Key == platform.KeyTab || ev.Key == platform.KeyUnknown {
		return false // the page's own, or no key
	}
	we := w.elemOf(ev.WebView)
	if we == nil {
		return false // no element shows it now
	}
	e := w.e
	e.setFocus(we.id, false)
	return e.key(KeyEvent{Key: Key(ev.Key), Code: KeyCode(ev.Code), Mods: Modifiers(ev.Mods), Repeat: ev.Repeat})
}

// tabOut moves the focus on from the element showing the web view whose
// page Tab left past its last element, or Shift+Tab past its first.
func (w *webViews) tabOut(ev platform.SurfaceEvent) bool {
	we := w.elemOf(ev.WebView)
	if we == nil {
		return false
	}
	e := w.e
	e.setFocus(we.id, false)
	e.moveFocus(ev.Mods&platform.ModShift != 0)
	return false
}

// platformView stands for a view of the platform in a window, which
// places it as it places web views: the surface hosts it (viewhost.Embed,
// which package native sets) the first time a frame shows it. It holds the
// view by its handle, not the Go value: a view the app lets go of is
// released, which tells the window (gone).
type platformView struct {
	h    uintptr
	w    *webViews
	n    platform.WebView
	gone bool
}

// SurfaceWebView is that of surface.WebView, which a platformView is only
// to be shown by an element: the window reaches it through its webHost.
func (p *platformView) SurfaceWebView(*surface.Conn) platform.WebView { return p.n }

// embed puts the view under the surface of h, the first time, and returns
// what stands for it there.
func (p *platformView) embed(h webHost) platform.WebView {
	if p.gone {
		return nil
	}
	if p.n == nil {
		p.n = h.embedView(p.h, p.leave)
	}
	return p.n
}

// leave takes the view out of the window, as it is closed or released.
func (p *platformView) leave() {
	p.gone = true
	if p.n != nil {
		p.n.Close()
		p.n = nil
	}
	p.w.dirty = true
	// The next frame, placing the views after it paints, lets it go.
	p.w.e.mark(p.w.e.root, dirtyPaint)
}
