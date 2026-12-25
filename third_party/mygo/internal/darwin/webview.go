//go:build darwin && !ios

package darwin

import (
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo/internal/platform"
)

// A web view in a window of native UI (platform.Surface.NewWebView) is a
// window of this package without an NSWindow of its own: win is its
// host's, which its sheets and panels use, and its MyGoWebView sits in a
// clip view, a subview of the host's content view under the surface. The
// surface's frames are transparent where the content shows the web view
// (holes), so what the content paints after it shows over the page, and
// its hitTest: lets the pointer through to the page there; the web view
// takes no mouse moves where the content painted over it. Its delegate is
// the web view's alone, never the NSWindow's, so it hears only of its
// page.
//
// A web view the content does not show is out of the window: its clip
// view leaves the host's content view, and comes back under the surface
// as the content places it again. WebKit frees a page's graphics and
// caches only once its view leaves the window (pageWillLeaveWindow); a
// hidden view still in it keeps them (#3381). Safari keeps its background
// tabs out of the window so, and NSTabView the views of its tabs not
// chosen.
//
// Between the clip view and the web view, a pane at the web view's frame
// cuts it to the corners of the content's hole. A transform of the
// content scaling the page scales the pane's bounds: the web view keeps
// its size, which the page lays out at, and shows scaled, as AppKit draws
// and finds the pointer in views of scaled bounds.

// nsViewMinYMargin is NSViewMinYMargin: the margin below a view grows,
// which keeps its distance to the top of an unflipped superview.
const nsViewMinYMargin = 8

func (s *surface) NewWebView(o *platform.WindowOptions, h platform.WindowHandler) (platform.WebView, error) {
	if !webViewBuilt {
		return nil, errBuiltWithoutWebView
	}
	host := s.w
	b := host.b
	v := &window{b: b, h: h, opts: o, win: host.win, host: host, downloads: map[id][2]string{}}
	withPool(func() {
		v.delegate = alloc("MyGoWindowDelegate")
		v.createWebView(NSRect{})
		send(v.web, "setAutoresizingMask:", 0)
		v.clip = msgInitRect(send(class("MyGoClipView"), "alloc"), sel("initWithFrame:"), NSRect{})
		send(v.clip, "setWantsLayer:", 1)
		send(send(v.clip, "layer"), "setMasksToBounds:", 1)
		send(v.clip, "setAutoresizingMask:", nsViewMinYMargin)
		v.pane = msgInitRect(send(class("MyGoClipView"), "alloc"), sel("initWithFrame:"), NSRect{})
		send(v.pane, "setWantsLayer:", 1)
		send(send(v.pane, "layer"), "setMasksToBounds:", 1)
		if o.BackgroundColor != nil && !o.Transparent {
			v.clipBackground(*o.BackgroundColor)
		}
		send(v.pane, "addSubview:", uintptr(v.web))
		send(v.clip, "addSubview:", uintptr(v.pane))
		// A page as tall as its content, which the native UI scrolls:
		// WebKit would paint all of it, which takes hundreds of MB for a
		// long one (#3344). It paints what shows instead, as it has a web
		// view that grows to fit its content do (_setMinimumLayoutWidth:).
		if o.ScrollToContainer && respondsTo(v.web, spiSetClipsToVisibleRect) {
			send(v.web, spiSetClipsToVisibleRect, 1)
			v.clipsToVisible = true
		}
	})
	b.byDelegate[v.delegate] = v
	b.byWebView[v.web] = v
	host.webViews = append(host.webViews, v)
	return v, nil
}

// EmbedView puts a view of a native module under the surface, which places
// it as it places web views.
func (s *surface) EmbedView(view uintptr) (platform.WebView, error) {
	host := s.w
	if host.closed {
		return nil, errors.New("darwin: the window is closed")
	}
	// It has no page to tell of: its handler is its host's, which hears
	// nothing from it.
	v := &window{b: host.b, h: host.h, opts: &platform.WindowOptions{}, win: host.win, host: host, foreign: true, web: id(view)}
	withPool(func() {
		retain(v.web)
		send(v.web, "removeFromSuperview")
		send(v.web, "setAutoresizingMask:", 0)
		v.clip = msgInitRect(send(class("MyGoClipView"), "alloc"), sel("initWithFrame:"), NSRect{})
		send(v.clip, "setWantsLayer:", 1)
		send(send(v.clip, "layer"), "setMasksToBounds:", 1)
		send(v.clip, "setAutoresizingMask:", nsViewMinYMargin)
		v.pane = msgInitRect(send(class("MyGoClipView"), "alloc"), sel("initWithFrame:"), NSRect{})
		send(v.pane, "setWantsLayer:", 1)
		send(send(v.pane, "layer"), "setMasksToBounds:", 1)
		send(v.pane, "addSubview:", uintptr(v.web))
		send(v.clip, "addSubview:", uintptr(v.pane))
	})
	host.webViews = append(host.webViews, v)
	return v, nil
}

// nsWindowBelow is NSWindowBelow, for addSubview:positioned:relativeTo:.
const nsWindowBelow = ^uintptr(0)

// clipBackground fills the pane with c until the page paints, inside the
// page's corners.
func (w *window) clipBackground(c platform.Color) {
	send(send(w.pane, "layer"), "setBackgroundColor:", uintptr(send(nsColor(c), "CGColor")))
}

// PlaceWebViews shows the window's web views where the content shows
// them, in its paint order under the surface, and takes the others out of
// the window.
func (s *surface) PlaceWebViews(views []platform.WebViewPlacement) {
	host := s.w
	if host.closed {
		return
	}
	s.placed = append(s.placed[:0], views...)
	height := msgRect(host.view, sel("bounds")).Size.Height
	shown := make([]*window, 0, len(views))
	withPool(func() {
		for _, p := range views {
			v, ok := p.WebView.(*window)
			if !ok || v.host != host || v.closed {
				continue
			}
			if v.foreign && send(v.web, "superview") != v.pane {
				// A view of a native module that another window showed
				// since: back to this one.
				send(v.pane, "addSubview:", uintptr(v.web))
			}
			c, f := p.Clip, p.Frame
			pw, ph := p.Size()
			msgSetRect(v.clip, sel("setFrame:"), NSRect{Origin: NSPoint{c.X, height - c.Y - c.H}, Size: NSSize{c.W, c.H}})
			// The clip view is flipped, and so is the pane, whose bounds
			// are the page's size, scaled to its frame.
			msgSetRect(v.pane, sel("setFrame:"), NSRect{Origin: NSPoint{f.X - c.X, f.Y - c.Y}, Size: NSSize{f.W, f.H}})
			msgSetSize(v.pane, sel("setBoundsSize:"), NSSize{pw, ph})
			msgSetRect(v.web, sel("setFrame:"), NSRect{Size: NSSize{pw, ph}})
			v.roundPane(p.Radii, pw, ph)
			// The placement's opacity fades the page itself, over what is
			// behind the window too, as a flyout over a parent left live.
			// The layer's own opacity is a 32-bit float, which a double's
			// low half reads as none at all: the view's alpha takes a
			// CGFloat, and fades what is inside it, the page with it.
			msgSetFloat(v.clip, sel("setAlphaValue:"), p.Opacity)
			if send(v.clip, "superview") == 0 {
				// Back in the window, which tells WebKit, and waits for
				// the page's layers (viewDidMoveToWindow): stackWebViews
				// puts it in its place among the others.
				send(host.view, "addSubview:positioned:relativeTo:", uintptr(v.clip), nsWindowBelow, uintptr(s.view))
			}
			if v.clipsToVisible {
				// In the window, where WebKit takes what it prepares.
				v.prepare(c, f, pw, ph)
			}
			shown = append(shown, v)
		}
		for _, v := range host.webViews {
			if !slices.Contains(shown, v) && send(v.clip, "superview") != 0 {
				if v.hasKeyboard() {
					// A hidden view keeps no keyboard: it goes back to the
					// content.
					send(host.win, "makeFirstResponder:", uintptr(s.view))
				}
				// The clip view is the web view's, which keeps it.
				send(v.clip, "removeFromSuperview")
			}
		}
		s.stackWebViews(shown)
		if len(s.glassShown) > 0 {
			s.stackGlass(s.glassShown, true)
		}
	})
}

// prepare tells WebKit the part of the page it paints, of the web view w
// whose page of pw by ph shows at f, cut to c (preparedRect). The clip
// view moving the page tells WebKit nothing: the web view's frame in it
// stays.
func (w *window) prepare(c, f platform.RectF, pw, ph float64) {
	if r, ok := preparedRect(c, f, pw, ph); ok {
		msgSetRect(w.web, sel("prepareContentInRect:"), r)
	}
}

// preparedRect returns the part of a page of pw by ph, showing at f cut
// to c, that WebKit paints, in the page's units, top down: what shows,
// and as much again above and below, which scrolling brings in before
// WebKit could paint it, as NSScrollView prepares an overdraw
// (prepareContentInRect:); and false when none of it shows.
func preparedRect(c, f platform.RectF, pw, ph float64) (NSRect, bool) {
	if f.W <= 0 || f.H <= 0 {
		return NSRect{}, false
	}
	x0, x1 := max(0, c.X-f.X), min(f.W, c.X+c.W-f.X)
	y0, y1 := max(0, c.Y-f.Y), min(f.H, c.Y+c.H-f.Y)
	if x1 <= x0 || y1 <= y0 {
		return NSRect{}, false
	}
	y0, y1 = max(0, y0-c.H), min(f.H, y1+c.H)
	sx, sy := pw/f.W, ph/f.H
	return NSRect{Origin: NSPoint{x0 * sx, y0 * sy}, Size: NSSize{(x1 - x0) * sx, (y1 - y0) * sy}}, true
}

var (
	paneOnce        sync.Once
	msgPointToLayer func(obj id, sel objc.SEL, p NSPoint) NSPoint
	cgPathCreate    func() uintptr
	cgPathMoveTo    func(path, transform uintptr, x, y float64)
	cgPathArcTo     func(path, transform uintptr, x1, y1, x2, y2, radius float64)
	cgPathClose     func(path uintptr)
	cgPathRelease   func(path uintptr)
)

// roundPane cuts the pane of the web view w, its bounds width by height,
// to corners of radii, in its bounds' units, from the top-left clockwise,
// as continuous as the content's when they are the same.
func (w *window) roundPane(radii [4]float64, width, height float64) {
	paneOnce.Do(func() {
		purego.RegisterFunc(&msgPointToLayer, msgSendAddr)
		purego.RegisterLibFunc(&cgPathCreate, libCG, "CGPathCreateMutable")
		purego.RegisterLibFunc(&cgPathMoveTo, libCG, "CGPathMoveToPoint")
		purego.RegisterLibFunc(&cgPathArcTo, libCG, "CGPathAddArcToPoint")
		purego.RegisterLibFunc(&cgPathClose, libCG, "CGPathCloseSubpath")
		purego.RegisterLibFunc(&cgPathRelease, libCG, "CGPathRelease")
	})
	layer := send(w.pane, "layer")
	if radii == [4]float64{} {
		msgSetFloat(layer, sel("setCornerRadius:"), 0)
		w.unmask(layer)
		return
	}
	// The pane's corners in its layer, which AppKit scales and flips as
	// it does: by the layer's own transform, or its sublayers'.
	toLayer := func(x, y float64) NSPoint { return msgPointToLayer(w.pane, sel("convertPointToLayer:"), NSPoint{x, y}) }
	corners := [4]NSPoint{toLayer(0, 0), toLayer(width, 0), toLayer(width, height), toLayer(0, height)}
	k := math.Abs(corners[1].X-corners[0].X) / width // the layer's units per the bounds'
	same, r := true, 0.0
	for _, v := range radii {
		if v > 0 && r > 0 && v != r {
			same = false
		}
		r = max(r, v)
	}
	if same {
		// kCALayerMinXMinYCorner and the others, for the corners whose
		// radius is not 0, by where they are in the layer.
		var mask uint
		for i, v := range radii {
			if v <= 0 {
				continue
			}
			p, o := corners[i], corners[(i+2)%4]
			bit := uint(1)
			if p.X > o.X {
				bit <<= 1
			}
			if p.Y > o.Y {
				bit <<= 2
			}
			mask |= bit
		}
		w.unmask(layer)
		msgSetFloat(layer, sel("setCornerRadius:"), r*k)
		send(layer, "setCornerCurve:", uintptr(nsString("continuous")))
		send(layer, "setMaskedCorners:", uintptr(mask))
		return
	}
	// Corners of different radii, circular: a mask of their path, at the
	// layer's bounds, which may not start at 0, 0.
	msgSetFloat(layer, sel("setCornerRadius:"), 0)
	b := msgRect(layer, sel("bounds"))
	for i := range corners {
		corners[i].X -= b.Origin.X
		corners[i].Y -= b.Origin.Y
	}
	path := cgPathCreate()
	mid := func(a, b NSPoint) NSPoint { return NSPoint{(a.X + b.X) / 2, (a.Y + b.Y) / 2} }
	start := mid(corners[3], corners[0])
	cgPathMoveTo(path, 0, start.X, start.Y)
	for i := range 4 {
		p, next := corners[i], mid(corners[i], corners[(i+1)%4])
		cgPathArcTo(path, 0, p.X, p.Y, next.X, next.Y, radii[i]*k)
	}
	cgPathClose(path)
	send(class("CATransaction"), "begin")
	send(class("CATransaction"), "setDisableActions:", 1)
	if w.mask == 0 {
		w.mask = send(send(class("CAShapeLayer"), "alloc"), "init")
		send(layer, "setMask:", uintptr(w.mask))
	}
	msgSetRect(w.mask, sel("setFrame:"), b)
	send(w.mask, "setPath:", path)
	send(class("CATransaction"), "commit")
	cgPathRelease(path)
}

// unmask takes away the mask of the pane's layer.
func (w *window) unmask(layer id) {
	if w.mask != 0 {
		send(layer, "setMask:", 0)
		release(w.mask)
		w.mask = 0
	}
}

// stackWebViews puts the clip views of the web views shown in the order
// the content painted them, under the surface, unless they are.
func (s *surface) stackWebViews(shown []*window) {
	if len(shown) < 2 {
		return
	}
	subviews := send(s.w.view, "subviews")
	n := sendInt(subviews, "count")
	at := 0
	for i := range n {
		if at < len(shown) && send(subviews, "objectAtIndex:", uintptr(i)) == shown[at].clip {
			at++
		}
	}
	if at == len(shown) {
		return
	}
	// Moving a view out of its superview takes the keyboard from it: the
	// first responder goes back to it.
	first := send(s.w.win, "firstResponder")
	for _, v := range shown {
		retain(v.clip)
		send(v.clip, "removeFromSuperview")
		send(s.w.view, "addSubview:positioned:relativeTo:", uintptr(v.clip), nsWindowBelow, uintptr(s.view))
		release(v.clip)
	}
	if first != 0 && first != send(s.w.win, "firstResponder") {
		send(s.w.win, "makeFirstResponder:", uintptr(first))
	}
}

// webViewAt returns the web view that takes the pointer at x, y in the
// surface: the last placed, as the content painted it over the others,
// whose placement takes it.
func (s *surface) webViewAt(x, y float64) *window {
	for i := len(s.placed) - 1; i >= 0; i-- {
		if p := &s.placed[i]; p.At(x, y) {
			if v, ok := p.WebView.(*window); ok && !v.closed {
				return v
			}
		}
	}
	return nil
}

// covered reports whether the content painted over the web view w where
// the mouse event ev happened, or does not show it there.
func (w *window) covered(ev id) bool {
	s := w.host.surface
	if s == nil {
		return false
	}
	x, y := s.location(ev)
	return s.webViewAt(x, y) != w
}

// top returns the window that shows w: its host for a web view.
func (w *window) top() *window {
	if w.host != nil {
		return w.host
	}
	return w
}

// hasKeyboard reports whether the web view, or a view in it, is the first
// responder of its window.
func (w *window) hasKeyboard() bool {
	r := send(w.win, "firstResponder")
	return r != 0 && sendBool(r, "isKindOfClass:", uintptr(class("NSView"))) &&
		sendBool(r, "isDescendantOf:", uintptr(w.web))
}

// pressed tells the content of the window that a button went down on the
// web view w, which takes the press.
func (w *window) pressed(ev id, button int) {
	if s := w.host.surface; s != nil && !w.host.closed {
		x, y := s.location(ev)
		s.send(platform.SurfaceEvent{Kind: platform.WebViewPress, X: x, Y: y, Button: button, Mods: eventMods(ev)})
	}
}

// TabInto gives the web view the keyboard as the window's key view loop
// does, which tells WebKit to focus the page's first element, or its last
// going back: the web view follows the surface in the loop, or precedes
// it.
func (w *window) TabInto(back bool) {
	s := w.host.surface
	if w.closed || s == nil {
		return
	}
	withPool(func() {
		if back {
			send(w.web, "setNextKeyView:", uintptr(s.view))
			send(w.win, "selectKeyViewPrecedingView:", uintptr(s.view))
		} else {
			send(s.view, "setNextKeyView:", uintptr(w.web))
			send(w.win, "selectKeyViewFollowingView:", uintptr(s.view))
		}
	})
}

// tabOut gives the content the keyboard back as Tab leaves the page of the
// web view w past its last element, or Shift+Tab past its first.
func (w *window) tabOut(back bool) {
	s := w.host.surface
	if s == nil || w.host.closed {
		return
	}
	send(w.win, "makeFirstResponder:", uintptr(s.view))
	ev := platform.SurfaceEvent{Kind: platform.WebViewTabOut, Key: platform.KeyTab, WebView: w}
	if back {
		ev.Mods = platform.ModShift
	}
	s.send(ev)
}

// webViewOf returns the web view that is view or holds it.
func webViewOf(view id) *window {
	for v := view; v != 0; v = send(v, "superview") {
		if w := theBackend.byWebView[v]; w != nil {
			return w
		}
	}
	return nil
}

// closeWebView closes a web view: by Close, or as its window closes.
func (w *window) closeWebView() {
	if w.closed {
		return
	}
	w.closed = true
	b := w.b
	withPool(func() {
		if w.hasKeyboard() && w.host.surface != nil {
			send(w.win, "makeFirstResponder:", uintptr(w.host.surface.view))
		}
		if w.foreign {
			send(w.web, "removeFromSuperview")
			send(w.clip, "removeFromSuperview")
			release(w.web)
			release(w.mask)
			release(w.pane)
			release(w.clip)
			return
		}
		w.stopObserving()
		send(w.ucc, "removeScriptMessageHandlerForName:", uintptr(nsString("mygo")))
		if w.opts.PictureInPicture {
			send(w.ucc, "removeScriptMessageHandlerForName:", uintptr(nsString(pipHandler)))
		}
		send(w.ucc, "removeAllUserScripts")
		send(w.web, "stopLoading")
		send(w.web, "setNavigationDelegate:", 0)
		send(w.web, "setUIDelegate:", 0)
		send(w.clip, "removeFromSuperview")
		delete(b.byDelegate, w.delegate)
		delete(b.byWebView, w.web)
		release(w.lastMouseDown)
		w.lastMouseDown = 0
		w.mouseOrder.close()
		release(w.ucc)
		release(w.web)
		release(w.mask)
		release(w.pane)
		release(w.clip)
		// WebKit may still hold the delegate as the page goes.
		autorelease(w.delegate)
	})
	h := w.host
	h.webViews = slices.DeleteFunc(h.webViews, func(v *window) bool { return v == w })
	if s := h.surface; s != nil {
		s.placed = slices.DeleteFunc(s.placed, func(p platform.WebViewPlacement) bool { return p.WebView == platform.WebView(w) })
	}
}

// closeWebViews closes the web views of a window that closes.
func (w *window) closeWebViews() {
	for len(w.webViews) > 0 {
		w.webViews[len(w.webViews)-1].closeWebView()
	}
}

var (
	exitOnce     sync.Once
	msgExitEvent func(cls id, sel objc.SEL, typ uint, loc NSPoint, flags uint, ts float64, wn int, ctx id, en, tn int, data uintptr) id
)

// leave tells the page of the web view w that the pointer left it, as it
// went onto what the content painted over the page: an exit outside the
// view, which WebKit takes as a move there, unhovering what was under the
// pointer.
func (w *window) leave(ev id) {
	exitOnce.Do(func() { purego.RegisterFunc(&msgExitEvent, msgSendAddr) })
	const typeMouseExited = 9 // NSEventTypeMouseExited
	exit := msgExitEvent(class("NSEvent"), sel("enterExitEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:trackingNumber:userData:"),
		typeMouseExited, NSPoint{X: -1e5, Y: -1e5}, 0, msgFloat(ev, sel("timestamp")), sendInt(w.win, "windowNumber"), 0, 0, 0, 0)
	mouseEventSuper(w.web, sel("mouseExited:"), exit)
}

// webViewMethods are the overrides of MyGoWebView for web views in a
// window of native UI: a press tells the content, which closes its
// popovers, and the mouse moving where the content painted over the page
// is the content's alone, which sets the cursor there; the page hears
// that it left.
func webViewMethods() []objc.MethodDef {
	press := func(button int) func(id, objc.SEL, id) {
		return func(self id, cmd objc.SEL, ev id) {
			if w := theBackend.byWebView[self]; w != nil && w.host != nil {
				w.pressed(ev, button)
			}
			mouseEventSuper(self, cmd, ev)
		}
	}
	moved := func(order bool) func(id, objc.SEL, id) {
		return func(self id, cmd objc.SEL, ev id) {
			if w := theBackend.byWebView[self]; w != nil && w.host != nil {
				if w.covered(ev) {
					if w.pointerIn {
						w.pointerIn = false
						w.leave(ev)
					}
					return
				}
				w.pointerIn = true
			}
			if order {
				mouseEventSuper(self, cmd, ev)
				return
			}
			sendSuper(self, "MyGoWebView", cmd, uintptr(ev))
		}
	}
	exited := func(self id, cmd objc.SEL, ev id) {
		if w := theBackend.byWebView[self]; w != nil {
			w.pointerIn = false
		}
		mouseEventSuper(self, cmd, ev)
	}
	return []objc.MethodDef{
		// An embedded page follows its host window's activation policy.
		method("acceptsFirstMouse:", func(self id, _ objc.SEL, ev id) bool {
			w := theBackend.byWebView[self]
			if w == nil {
				return true
			}
			if w.host != nil {
				w = w.host
			}
			return !w.opts.ConsumeActivationClick
		}),
		method("scrollWheel:", func(self id, cmd objc.SEL, ev id) {
			w := theBackend.byWebView[self]
			if w == nil || w.host == nil || w.host.surface == nil || w.opts == nil || !w.opts.ScrollToContainer {
				sendSuper(self, "MyGoWebView", cmd, uintptr(ev))
				return
			}
			scrollWheel(w.host.surface, ev)
		}),
		method("rightMouseDown:", press(1)),
		method("otherMouseDown:", press(2)),
		method("mouseMoved:", moved(true)),
		method("mouseEntered:", moved(true)),
		method("mouseExited:", exited),
		method("cursorUpdate:", moved(false)),
		// The content resizes a web view as its window resizes, frame by
		// frame: told of the window's live resize, WebKit would show the
		// page's scrollers throughout it, at the page's last width.
		method("viewWillStartLiveResize", func(self id, cmd objc.SEL) {
			if w := theBackend.byWebView[self]; w == nil || w.host == nil {
				sendSuper(self, "MyGoWebView", cmd)
			}
		}),
		method("viewDidEndLiveResize", func(self id, cmd objc.SEL) {
			if w := theBackend.byWebView[self]; w == nil || w.host == nil {
				sendSuper(self, "MyGoWebView", cmd)
			}
		}),
		method("accessibilityParent", func(self id, cmd objc.SEL) id {
			if w := theBackend.byWebView[self]; w != nil && w.accessParent != 0 {
				return w.accessParent
			}
			return sendSuper(self, "MyGoWebView", cmd)
		}),
	}
}

// unhandledKey gives the content a key that the page of the web view in
// the clip view clip left unhandled, and reports whether it did. WebKit
// sends such a key on up the responder chain, to the clip view: the
// surface, a sibling of the clip view, would never get it. Tab stays out
// of it, as WebKit moves the keyboard with it.
func unhandledKey(clip, ev id) bool {
	w := clipWebView(clip)
	if w == nil {
		return false
	}
	k := eventKey(ev)
	if k == platform.KeyTab {
		return false
	}
	w.host.surface.send(platform.SurfaceEvent{Kind: platform.WebViewKey, Key: k, PhysicalKey: physicalKey(ev), Mods: eventMods(ev), Repeat: sendBool(ev, "isARepeat"), WebView: w})
	return true
}

// unhandledCommand gives the content the key k of a command the page of
// the web view in the clip view clip left, and reports whether it did.
func unhandledCommand(clip id, k platform.Key) bool {
	w := clipWebView(clip)
	if w == nil {
		return false
	}
	w.host.surface.send(platform.SurfaceEvent{Kind: platform.WebViewKey, Key: k, WebView: w})
	return true
}

// clipWebView returns the web view in the clip view clip, or in the pane
// inside it, which is the web view's next responder, while its window
// shows native UI.
func clipWebView(clip id) *window {
	for _, v := range theBackend.byWebView {
		if v.clip == clip || v.pane == clip {
			if v.host == nil || v.host.closed || v.host.surface == nil {
				return nil
			}
			return v
		}
	}
	return nil
}

func registerClipViewClass() {
	classDef("MyGoClipView", "NSView", nil, []objc.MethodDef{
		method("isFlipped", func(self id, _ objc.SEL) bool { return true }),
		method("keyDown:", func(self id, cmd objc.SEL, ev id) {
			if !unhandledKey(self, ev) {
				sendSuper(self, "MyGoClipView", cmd, uintptr(ev))
			}
		}),
		// An Escape (or Cmd+.) the page left comes as the command it stands
		// for: WebKit sends the commands its web process does not know up
		// the responder chain first, and resends the key only if no
		// responder took the command, which a panel, as a flyout's, does.
		// NSView has no cancelOperation: of its own: a command no web view
		// takes goes on up the responder chain, as NSResponder's
		// doCommandBySelector: sends it.
		method("cancelOperation:", func(self id, cmd objc.SEL, sender id) {
			if !unhandledCommand(self, platform.KeyEscape) {
				if next := send(self, "nextResponder"); next != 0 {
					send(next, "doCommandBySelector:", uintptr(cmd))
				}
			}
		}),
		// Assistive technology finds the page in the element of the
		// content showing it, not beside the content.
		method("accessibilityChildren", func(self id, _ objc.SEL) id { return nsArray() }),
	})
}

// BridgeFetch reports whether the bridge posts its messages with fetch,
// through the handler of MyGo's schemes, rather than to the script message
// handler. WebKit before 622 (Safari 26, which older macOS gets with
// Safari's updates) turns the body of every script message into an
// Objective-C object with JavaScriptCore on the main thread, which
// registers that thread with the garbage collector of a VM in the app's
// process. The collector scans the stacks of the threads it knows from
// threads of its own, and when it catches the main thread running Go code,
// on a goroutine's stack outside the thread's, it reads a stack of a
// negative size and the app dies (#3131).
func (b *Backend) BridgeFetch() bool { return webViewBuilt && webKitConvertsWithJSC() }

var webKitConvertsWithJSC = sync.OnceValue(func() bool {
	if !webViewBuilt {
		return false
	}
	var v string
	withPool(func() {
		// Its bundle read from its path, which loads none of its code:
		// native UI's windows ask too, and an app whose windows all show it
		// never opens WebKit (openWebKit).
		bundle := send(class("NSBundle"), "bundleWithPath:", uintptr(nsString("/System/Library/Frameworks/WebKit.framework")))
		v = goString(send(send(bundle, "infoDictionary"), "objectForKey:", uintptr(nsString("CFBundleVersion"))))
	})
	return webKitBranch(v) < 622
})

// webKitBranch returns the branch of a WebKit bundle version, as 621 of
// 20621.3.11, whose leading digits tell the system it was built for; 0 for
// a version it does not read.
func webKitBranch(version string) int {
	major, _, _ := strings.Cut(version, ".")
	n, err := strconv.Atoi(major)
	if err != nil {
		return 0
	}
	return n % 1000
}
