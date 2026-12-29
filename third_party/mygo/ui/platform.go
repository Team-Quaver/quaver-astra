package ui

import (
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/surface"
)

// What connects native UI to its window and the platform beyond drawing
// and input: web views and views of the platform under the surface
// (webview.go), the system's glass (nativeglass.go), title bars drawn by
// the view (titlebar.go), files and data dragged in and out (drop.go,
// data_drag.go, dragdrop.go), fingers (touches.go) and plugins/automation
// (automation.go). Each feature reaches the engine through the hooks below,
// set by its constructor (WebView, DragWindow, OnFileDrop, …), and the
// window through a small interface of its own that the window's host and a
// Tester's implement: apps that don't use a feature link none of it.

// on has the engine pass the surface's events of kind to fn, which reports
// what the content reports of them (WindowHandler.SurfaceEvent).
func (e *engine) on(kind platform.SurfaceEventKind, fn func(platform.SurfaceEvent) bool) {
	if e.events == nil {
		e.events = map[platform.SurfaceEventKind]func(platform.SurfaceEvent) bool{}
	}
	e.events[kind] = fn
}

// afterFrame has the engine run fn after each frame it presents.
func (e *engine) afterFrame(fn func()) { e.framed = append(e.framed, fn) }

// inspectorAttach gives a window whose developer tools are on its
// inspector (inspector.go): nil in builds without it (mygo_noinspector).
var inspectorAttach func(h *windowHost)

// surfaceConn returns the window's connection, which the features that
// need more of the window than the engine's host reach.
func (h *windowHost) surfaceConn() *surface.Conn { return h.conn }

// point returns the position of a surface event.
func evPoint(ev platform.SurfaceEvent) Point { return Point{float32(ev.X), float32(ev.Y)} }

// clipOf returns what shows of id's box in the window: the window cut by
// the boxes of the ancestors that clip what they hold.
func (e *engine) clipOf(id nodeID) Rect {
	clip := Rect{0, 0, e.width, e.height}
	for p := e.n(id).parent; p != 0; p = e.n(p).parent {
		if e.n(p).kind == kindGroup {
			continue
		}
		if st := e.style(p); st.clips() {
			clip = clip.Intersect(st.clipTo(e.absRect(p)))
		}
	}
	return clip
}

// shownClip is clipOf as the poses of the ancestors show their boxes: what
// cuts id's shownBox. Flying, id is only cut by the window.
func (e *engine) shownClip(id nodeID) Rect {
	clip := Rect{0, 0, e.width, e.height}
	for p := id; !e.n(p).lifted; {
		if p = e.n(p).parent; p == 0 {
			break
		}
		if e.n(p).kind == kindGroup {
			continue
		}
		if st := e.style(p); st.clips() {
			clip = clip.Intersect(e.posedRect(p, st.clipTo(e.absRect(p))))
		}
	}
	return clip
}

// contentBox returns id's box in the window less its border and padding.
func (e *engine) contentBox(id nodeID) Rect {
	r := e.absRect(id)
	l, t, rr, b := e.style(id).edges()
	return Rect{r.X + l, r.Y + t, max(r.W-l-rr, 0), max(r.H-t-b, 0)}
}

// takesPointer reports whether id takes the pointer, as the hit test
// finds it.
func (e *engine) takesPointer(id nodeID) bool {
	n := e.n(id)
	if n.kind == kindGroup {
		return false
	}
	if n.flags&(flagClickable|flagHovers|flagFocusable|flagTextInput|flagDragWindow) != 0 {
		return true
	}
	x := e.ext[id]
	return x != nil && x.scroll.onScroll != nil
}

// paintsBefore reports whether a paints before b: the view before the
// layers, which paint in their order, a node before what is inside it,
// and siblings by their z-index, then in their order.
func (e *engine) paintsBefore(a, b nodeID) bool {
	if a == b {
		return false
	}
	path := func(id nodeID) []nodeID {
		var p []nodeID
		for ; id != 0; id = e.n(id).parent {
			p = append(p, id)
		}
		return p
	}
	pa, pb := path(a), path(b)
	ra, rb := pa[len(pa)-1], pb[len(pb)-1]
	if ra != rb {
		return e.rootIndex(ra) < e.rootIndex(rb)
	}
	// Down from the common root to where the paths part.
	i, j := len(pa)-1, len(pb)-1
	for i > 0 && j > 0 && pa[i-1] == pb[j-1] {
		i, j = i-1, j-1
	}
	if i == 0 {
		return true // a holds b
	}
	if j == 0 {
		return false
	}
	ca, cb := pa[i-1], pb[j-1]
	if e.zUsed {
		// Groups paint their children among their parent's: the
		// siblings ordered are the first elements down the paths.
		za, zb := ca, cb
		for k := i - 1; e.n(za).kind == kindGroup && k > 0; k-- {
			za = pa[k-1]
		}
		for k := j - 1; e.n(zb).kind == kindGroup && k > 0; k-- {
			zb = pb[k-1]
		}
		if ka, kb := e.zKey(za), e.zKey(zb); ka != kb {
			return ka < kb
		}
	}
	for c := e.n(ca).next; c != 0; c = e.n(c).next {
		if c == cb {
			return true
		}
	}
	return false
}

// rootIndex returns where a root paints: the view's 0, a layer's after it.
func (e *engine) rootIndex(root nodeID) int {
	if root == e.root {
		return 0
	}
	for i, l := range e.layers {
		if l.root == root {
			return i + 1
		}
	}
	return len(e.layers) + 1
}

// over calls fn with every node painted after id, with what clips it:
// what is inside id, the nodes after it and its ancestors, and the layers
// above its own.
func (e *engine) over(id nodeID, clip Rect, fn func(c nodeID, clip Rect)) {
	var walk func(c nodeID, clip Rect)
	walk = func(c nodeID, clip Rect) {
		n := e.n(c)
		if n.flags&(flagHidden|flagRemoved) != 0 || n.kind != kindGroup && !n.painted {
			return
		}
		fn(c, clip)
		if n.kind != kindGroup {
			if st := e.style(c); st.clips() {
				clip = clip.Intersect(st.clipTo(e.absRect(c)))
				if clip.Empty() {
					return
				}
			}
		}
		for k := n.first; k != 0; k = e.n(k).next {
			walk(k, clip)
		}
	}
	inner := clip
	if st := e.style(id); st.clips() {
		inner = inner.Intersect(st.clipTo(e.absRect(id)))
	}
	for k := e.n(id).first; k != 0; k = e.n(k).next {
		walk(k, inner)
	}
	root := id
	if !e.zUsed {
		for a := id; a != 0; a = e.n(a).parent {
			root = a
			for s := e.n(a).next; s != 0; s = e.n(s).next {
				walk(s, e.clipOf(s))
			}
		}
	} else {
		// Siblings paint by their z-index, groups flattened, then in
		// their order: those raised over a, and those as high after it.
		for a := id; ; {
			root = a
			p := e.n(a).parent
			for p != 0 && e.n(p).kind == kindGroup {
				p = e.n(p).parent
			}
			if p == 0 {
				break
			}
			k, passed := e.zKey(a), false
			var flat func(g nodeID)
			flat = func(g nodeID) {
				for s := e.n(g).first; s != 0; s = e.n(s).next {
					switch n := e.n(s); {
					case s == a:
						passed = true
					case n.kind == kindGroup:
						if n.flags&(flagHidden|flagRemoved) == 0 {
							flat(s)
						}
					case e.zKey(s) > k || passed && e.zKey(s) == k:
						walk(s, e.clipOf(s))
					}
				}
			}
			flat(p)
			a = p
		}
	}
	window := Rect{0, 0, e.width, e.height}
	for i := e.rootIndex(root); i < len(e.layers); i++ {
		walk(e.layers[i].root, window)
	}
}
