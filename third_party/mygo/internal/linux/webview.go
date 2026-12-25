//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"cmp"
	"math"
	"slices"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/platform"
)

// A web view in a window of native UI (platform.Surface.NewWebView) is a
// window of this package without a GtkWindow of its own: win is its
// host's, and its WebKitWebView is in a clip (a MyGoWidget, which clips
// what it draws to the corners of the content's hole) placed in a
// GtkFixed under the surface's widget. The first web view puts an overlay
// where the surface's offload was: an empty box sizes it, the fixed and
// then the surface's widget are its overlays, and the surface leaves the
// offload, which would take the pointer the holes let through. The
// surface's frames are transparent where the content shows a web view
// (holes), so that what the content paints after it shows over the page,
// and the widget does not contain the points where a page takes the
// pointer (webViewAt), which GTK then gives to the page under it.
//
// A page the content shows scaled has its view at the size it shows, and
// WebKit zooms the page by the scale (pageScale), so that it lays out in
// as many CSS pixels and only looks smaller or larger.

var (
	cbWebViewScroll, cbWebViewKey ptr

	// clipViews finds web views by their clip.
	clipViews = map[ptr]*window{}
)

func initWebViewCallbacks() {
	// The wheel and the touchpad over a web view with ScrollToContainer
	// scroll the content around it, as over the content itself, and never
	// reach WebKit: a legacy controller of the view takes them in the
	// capture phase.
	cbWebViewScroll = purego.NewCallback(func(controller, event, data ptr) bool {
		w := theBackend.window(data)
		if w == nil || w.host == nil || w.host.closed || w.host.surface == nil || gdkEventGetEventType(event) != gdkScroll {
			return false
		}
		s := w.host.surface
		sx, sy := surfacePoint(event)
		x, y := w.host.toWidget(s.area, sx, sy)
		s.send(s.scrollEvent(event, x, y))
		return true
	})
	// A key the page leaves unhandled, which WebKit forwards to the view's
	// parent, the clip, once its web process said so. The content takes it
	// as if the web view's element had the focus. Tab moves the keyboard
	// (clipFocus), a modifier key on its own is no key of the content's,
	// and the shortcut of a menu item with a role, as Edit › Copy's, runs
	// the item.
	cbWebViewKey = purego.NewCallback(func(controller ptr, keyval, keycode, state uint32, data ptr) bool {
		w := theBackend.window(data)
		if w == nil || w.host == nil || w.host.closed || w.host.surface == nil {
			return false
		}
		if w.host.roleKey(keyval, keycode, state) {
			return true
		}
		k, physical, mods := keyvalKey(keyval), physicalKey(keycode), gdkMods(state)
		if k == platform.KeyTab || modifierKeyval(keyval) != 0 || k == platform.KeyUnknown && !platform.KeyByPosition(k, physical, mods) {
			return false
		}
		w.host.surface.send(platform.SurfaceEvent{Kind: platform.WebViewKey, Key: k, PhysicalKey: physical, Mods: mods, WebView: w})
		return true
	})
}

func (s *surface) NewWebView(o *platform.WindowOptions, h platform.WindowHandler) (platform.WebView, error) {
	if err := webKit(); err != nil {
		return nil, err
	}
	host := s.w
	b := host.b
	if s.layers == 0 {
		s.makeLayers()
	}
	b.nextID++
	v := &window{b: b, id: b.nextID, h: h, opts: o, win: host.win, host: host}
	b.webViews[v.id] = v
	v.createWebView()
	data := ptr(v.id)
	v.clip = newWidget()
	gtkWidgetSetLayoutManager(v.clip, gtkBinLayoutNew())
	gtkWidgetSetParent(v.web, v.clip)
	clipViews[v.clip] = v
	keys := gtkEventControllerKeyNew()
	connect(keys, "key-pressed", cbWebViewKey, data)
	gtkWidgetAddController(v.clip, keys)
	if o.ScrollToContainer {
		scroll := gtkEventControllerLegacyNew()
		gtkEventControllerSetPropagationPhase(scroll, 1) // GTK_PHASE_CAPTURE
		connect(scroll, "event", cbWebViewScroll, data)
		gtkWidgetAddController(v.web, scroll)
	}
	gtkWidgetSetVisible(v.clip, false) // hidden until placed
	gtkFixedPut(s.web, v.clip, 0, 0)
	gObjectUnref(v.clip) // the fixed holds it
	b.byWebView[v.web] = v
	host.webViews = append(host.webViews, v)
	return v, nil
}

// makeLayers puts the surface's widget over a GtkFixed holding the web
// views, in an overlay where its offload was.
func (s *surface) makeLayers() {
	parent := gtkWidgetGetParent(s.offload)
	focused := gtkWidgetHasFocus(s.area)
	s.layers = gtkOverlayNew()
	gtkWidgetSetVexpand(s.layers, true)
	gtkWidgetSetHexpand(s.layers, true)
	// The overlay's size is the box's: the fixed would ask for room for
	// its web views.
	gtkOverlaySetChild(s.layers, gtkBoxNew(1, 0))
	s.web = gtkFixedNew()
	gtkOverlayAddOverlay(s.layers, s.web)
	gtkOverlaySetClipOverlay(s.layers, s.web, true)
	gObjectRef(s.area)
	gtkGraphicsOffloadSetChild(s.offload, 0)
	gtkOverlayAddOverlay(s.layers, s.area)
	gObjectUnref(s.area)
	switch {
	case parent == 0:
	case parent == s.w.box:
		gtkBoxInsertChildAfter(parent, s.layers, s.offload)
		gtkBoxRemove(parent, s.offload)
	default: // the overlay of a hidden title bar's controls
		gtkOverlaySetChild(parent, s.layers)
	}
	s.offload = 0
	if s.cursor != platform.CursorDefault {
		s.SetCursor(s.cursor) // on the overlay
	}
	if focused {
		gtkWidgetGrabFocus(s.area)
	}
}

// PlaceWebViews shows the window's web views where the content shows
// them, in its paint order under the surface, and hides the others.
func (s *surface) PlaceWebViews(views []platform.WebViewPlacement) {
	host := s.w
	if host.closed || s.layers == 0 {
		return
	}
	s.placed = append(s.placed[:0], views...)
	if s.snapshotting {
		// A frame drawn in the snapshot, as GTK paints, which forgets
		// what changes in its widgets then: they change after.
		if !s.placeLater {
			s.placeLater = true
			gIdleAddFull(0, cbPlaceLater, ptr(host.id), 0)
		}
		return
	}
	s.placeLater = false
	s.placeWebViews()
}

// placeWebViews moves the web views where the last placements put them.
func (s *surface) placeWebViews() {
	host := s.w
	if host.closed {
		return
	}
	shown := make([]*window, 0, len(s.placed))
	for i := range s.placed {
		p := &s.placed[i]
		v, ok := p.WebView.(*window)
		if !ok || v.host != host || v.closed {
			continue
		}
		f := p.Frame
		x, y := math.Round(f.X), math.Round(f.Y)
		width, height := int32(math.Round(f.X+f.W)-x), int32(math.Round(f.Y+f.H)-y)
		gtkFixedMove(s.web, v.clip, x, y)
		gtkWidgetSetSizeRequest(v.clip, width, height)
		// The placement's opacity fades the page itself, over what is
		// behind the window too, as a flyout over a parent left live.
		gtkWidgetSetOpacity(v.clip, p.Opacity)
		v.present(p, width)
		if !gtkWidgetGetVisible(v.clip) {
			gtkWidgetSetVisible(v.clip, true)
		}
		shown = append(shown, v)
	}
	// The views in the content's paint order: GTK draws the fixed's
	// children in theirs.
	for i := 1; i < len(shown); i++ {
		gtkWidgetInsertAfter(shown[i].clip, s.web, shown[i-1].clip)
	}
	for _, v := range host.webViews {
		if !slices.Contains(shown, v) && gtkWidgetGetVisible(v.clip) {
			if gtkWidgetHasFocus(v.web) {
				// A hidden view keeps no keyboard: it goes back to the
				// content.
				gtkWidgetGrabFocus(s.area)
			}
			gtkWidgetSetVisible(v.clip, false)
		}
	}
	// The pointer goes where the new holes are.
	gtkWidgetQueueDraw(s.area)
}

// present zooms the page of the web view w by the scale its placement p
// shows it at, width wide, and clips its drawing to p's corners.
func (w *window) present(p *platform.WebViewPlacement, width int32) {
	scale := 1.0
	if sx, _ := p.Scale(); math.Abs(sx-1) > 1e-6 && width > 0 {
		// WebKit lays the page out at the view's width over its zoom: at
		// the page's own, whatever whole pixels the view has.
		pw, _ := p.Size()
		scale = float64(width) / pw
	}
	if old := cmp.Or(w.pageScale, 1); scale != old {
		// A new zoom repaints the page too: a nudge in flight
		// (nudgeZoom) has nothing left to restore.
		zoom := w.zoomLevel()
		w.scaleZoom = 0
		webkitWebViewSetZoomLevel(w.web, zoom/old*scale)
		w.pageScale = scale
	}
	var corners [4]float64
	for i, r := range p.Radii {
		corners[i] = r * scale
	}
	if corners != w.corners {
		w.corners = corners
		gtkWidgetQueueDraw(w.clip)
	}
}

// snapshotClip draws the web view of its clip, inside its corners.
func (w *window) snapshotClip(clip, snapshot ptr) {
	if w.corners == [4]float64{} {
		purego.SyscallN(parentSnapshot, clip, snapshot)
		return
	}
	r := gskRoundedRect{bounds: grapheneRect{Width: float32(gtkWidgetGetWidth(clip)), Height: float32(gtkWidgetGetHeight(clip))}}
	for i, c := range w.corners {
		r.corners[i] = [2]float32{float32(c), float32(c)}
	}
	gtkSnapshotPushRoundedClip(snapshot, &r)
	purego.SyscallN(parentSnapshot, clip, snapshot)
	gtkSnapshotPop(snapshot)
}

// clipFocus is the focus function of the clip of the web view w, which
// GTK calls as it moves the keyboard with Tab, as WebKit has it past the
// page's ends: the content takes the keyboard back, and GTK moving it
// into a page by itself, as a window shows, leaves it with the content.
// It reports whether the keyboard moved, and false for ok to leave the
// move to GTK.
func (w *window) clipFocus(direction int32) (moved, ok bool) {
	if w.host == nil || w.closed {
		return false, false
	}
	const tabForward, tabBackward = 0, 1 // GtkDirectionType
	switch {
	case gtkWidgetHasFocus(w.web):
		if direction == tabForward || direction == tabBackward {
			w.tabOut(direction == tabBackward)
			return true, true
		}
		return false, true
	case gtkWidgetGetFocusChild(w.web) != 0:
		return false, false // a dialog of WebKit's in the view has the keyboard
	}
	if s := w.host.surface; s != nil {
		gtkWidgetGrabFocus(s.area)
	}
	return true, true
}

// webViewAt returns the web view that takes the pointer at x, y in the
// surface.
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

// top returns the window that shows w: its host for a web view.
func (w *window) top() *window {
	if w.host != nil {
		return w.host
	}
	return w
}

// webViewPressed tells the content of the window that a button went down
// on the web view w, at x, y in the host's content, which takes the press.
func (w *window) webViewPressed(x, y float64, button uint32, mods platform.Modifiers) {
	s := w.host.surface
	if s == nil || w.host.closed {
		return
	}
	b, ok := map[uint32]int{1: 0, 2: 2, 3: 1}[button]
	if !ok {
		return
	}
	s.send(platform.SurfaceEvent{Kind: platform.WebViewPress, X: x, Y: y, Button: b, Mods: mods})
}

// focusedWebView returns the web view of w that has the keyboard, if one
// does.
func (w *window) focusedWebView() *window {
	for _, v := range w.webViews {
		if !v.closed && gtkWidgetHasFocus(v.web) {
			return v
		}
	}
	return nil
}

// TabInto gives the web view the keyboard. The Tab that moved it there
// goes to the page next, as WebKit sends on the keys a page leaves
// (gdk_display_put_event): the page, which let go of the element it had,
// focuses its first going forward, or its last going back.
func (w *window) TabInto(back bool) {
	s := w.host.surface
	if w.closed || s == nil {
		return
	}
	w.Eval("document.activeElement && document.activeElement.blur()")
	gtkWidgetGrabFocus(w.web)
	if ev := s.pressing; ev != 0 {
		switch gdkKeyEventGetKeyval(ev) {
		case 0xff09, 0xfe20, 0xff89: // GDK_KEY_Tab, ISO_Left_Tab, KP_Tab
			gdkDisplayPutEvent(gtkWidgetGetDisplay(w.web), ev)
		}
	}
}

// tabOut gives the content the keyboard back as Tab leaves the page of the
// web view w past its last element, or Shift+Tab past its first.
func (w *window) tabOut(back bool) {
	s := w.host.surface
	if s == nil || w.host.closed {
		return
	}
	gtkWidgetGrabFocus(s.area)
	ev := platform.SurfaceEvent{Kind: platform.WebViewTabOut, Key: platform.KeyTab, WebView: w}
	if back {
		ev.Mods = platform.ModShift
	}
	s.send(ev)
}

// closeWebView closes a web view: by Close, or as its window closes.
func (w *window) closeWebView() {
	if w.closed {
		return
	}
	w.closed = true
	w.schemeRequests.close()
	b := w.b
	delete(b.webViews, w.id)
	delete(b.byWebView, w.web)
	if gtkWidgetHasFocus(w.web) && w.host.surface != nil {
		gtkWidgetGrabFocus(w.host.surface.area)
	}
	webkitUserContentManagerUnregisterHandler(w.ucm, cs("mygo"), nil)
	webkitUserContentManagerRemoveAllScripts(w.ucm)
	delete(clipViews, w.clip)
	h := w.host
	gtkWidgetUnparent(w.web) // which destroys the view
	if s := h.surface; s != nil && s.web != 0 && gtkWidgetGetParent(w.clip) == s.web {
		gtkFixedRemove(s.web, w.clip) // unless it goes with the window
	}
	gObjectUnref(w.ucm)
	w.forgetPress()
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
