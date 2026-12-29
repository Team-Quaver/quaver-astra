//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"bytes"
	"image"
	_ "image/jpeg" // icons
	_ "image/png"
	"math"
	"slices"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/platform"
)

// GdkToplevelState's edges the window manager lets resize, and the other
// states windows track, by their old names.
const (
	stateIconified       = gdkStateMinimized
	stateMaximized       = gdkStateMaximized
	stateFullscreen      = gdkStateFullscreen
	stateAbove           = gdkStateAbove
	stateFocused         = gdkStateFocused
	stateTiled           = gdkStateTiled
	stateTopResizable    = 1 << 9
	stateRightResizable  = 1 << 11
	stateBottomResizable = 1 << 13
	stateLeftResizable   = 1 << 15
)

type window struct {
	schemeRequests schemeRequests
	b              *Backend
	id             int
	h              platform.WindowHandler
	opts           *platform.WindowOptions

	// win is the GtkWindow, or the GtkPopover of a flyout (popover).
	win     ptr
	popover bool
	box     ptr // GtkBox holding the menu bar and the content
	web     ptr // WebKitWebView
	ucm     ptr // WebKitUserContentManager
	menubar ptr
	// shortcuts is the GtkShortcutController of the menus' accelerators
	// (menu.go).
	shortcuts ptr
	// roleShortcuts are the shortcuts of items with a role in a window of
	// native UI, which the content's keys go before, and roleKeys their
	// keys and modifiers (menu.go). menuSpec is the menu the bar shows.
	roleShortcuts ptr
	roleKeys      map[[2]uint32]ptr
	// rolePlaces are the same actions by the place of their key on a US
	// keyboard and their modifiers, for a layout that types no US key.
	rolePlaces map[rolePlace]ptr
	menuSpec   *platform.Menu
	// menuKeys reveals a menu bar that hides; revealed are the popovers
	// of its menus whose closing hides it again.
	menuKeys ptr
	revealed map[ptr]bool
	owner    int
	ownMenu  bool
	// autoHideMenu shows the menu bar only while its menus are open;
	// altAlone is an Alt press no other key or click has joined.
	autoHideMenu, altAlone bool
	// surface shows the content MyGo draws, in place of the web view.
	surface *surface
	// webViews are the web views under the surface (webview.go), and host
	// the window whose surface a web view is under; accessParent is the
	// node of the content its page's accessible is in.
	webViews     []*window
	host         *window
	accessParent ptr
	// clip is the box a web view under a surface is in, which cuts it to
	// its corners (webview.go).
	clip ptr
	// pageScale is how much the content scales a web view's page, which
	// WebKit zooms by over the page's own zoom, and corners the radii,
	// in its allocation's DIPs, its drawing is cut to (webview.go).
	pageScale float64
	// scaleZoom is the zoom a scale change nudged a web view's page by
	// (cbSurfaceScale), to be restored once the page has repainted at
	// the new scale; 0 when no nudge is in flight.
	scaleZoom float64
	corners   [4]float64
	// controls are the title buttons over the page of a window with a
	// hidden title bar (titlebar.go), in an overlay with the web view.
	controls *windowControls
	// csd tells that GTK decorates a frameless window or one with a hidden
	// title bar itself, with an empty title bar: it draws the shadow and
	// the border, and resizes the window at its edges (see useCSD).
	csd bool
	// asked are the sizes asked for since requested was, the last the
	// one it asks for (setBounds, laidOut).
	asked [][2]int32
	// untitled tells that the window's size is its content's, asked for
	// before GTK made the title bar it may decorate it with as it realizes
	// it (titleBox), whose height the window then gets too.
	untitled bool

	// flyout is how a flyout (WindowOptions.Flyout) was placed last, at
	// flyoutSize, once placed is set. dismissing tells that it asks
	// whether to close; hidingUs that the backend hides its popover.
	flyout                       platform.Flyout
	flyoutSize                   platform.Size
	placed, dismissing, hidingUs bool
	// keyboard tells that a flyout's popover was said to have the
	// keyboard (keyboardMoved).
	keyboard bool
	// layer tells that a panel is a layer surface (layer.go), put at
	// layerAt, or centered by the compositor without it.
	layer   bool
	layerAt *platform.Point
	// overlay tells that the layer surface is an always-on-top window
	// (initOverlay), which never takes the keyboard by itself. layerWaits
	// tells that it showed inactive or blurred and takes the keyboard at
	// the first press. layerRestore tells that Blur set keyboardNone on an
	// active layer surface and restores keyboardOnDemand once the
	// compositor drops focus (layerBlurred).
	overlay      bool
	layerWaits   bool
	layerRestore bool

	// grantPending holds the web view's navigations until WebKit's network
	// process knows of its page, after the page took a web process
	// (pagegrant.go).
	grantPending bool

	closed       bool
	programmatic bool
	movable      bool
	minimizable  bool
	maximizable  bool
	motifSet     bool
	keepAbove    bool
	skipTaskbar  bool
	sticky       bool
	// noUserTime tells that the X window maps without the keyboard
	// (mapsInactive), until it shows with it.
	noUserTime bool
	// ignoreMouse passes pointer events through the window to whatever is
	// beneath it (SetIgnoreMouseEvents), and inputRegion through all of
	// it but its rectangles, in DIPs from the top-left corner of the
	// content (SetInputRegion), nil for none; ignoreMouse wins.
	ignoreMouse bool
	inputRegion []platform.Rect
	// tlsRetry is the page to load again once WebKit finished its load
	// that failed with a certificate the app allowed, or was canceled
	// with a connection whose certificate does not verify (auth.go).
	// Another load in between forgets it. canceledLoads counts the latter
	// until a page commits.
	tlsRetry      string
	canceledLoads int
	// icon is the window's own icon, nil for the app's.
	icon []byte

	// x, y are where the window's frame is, as X11 last told or the app
	// last asked; Wayland tells no positions. width and height are the
	// size GTK gave the window, as its surface's layout last told.
	x, y          int32
	width, height int32
	// requested holds bounds set with SetBounds until the window has them:
	// GTK and the window manager resize and move asynchronously.
	// requestFrame is the window manager's frame they were asked for with,
	// and requestInside tells that the size asked for is the one inside
	// it (as with SetContentBounds). previous is the size the window had
	// then, which reports sent before still carry.
	requested     *platform.Rect
	requestFrame  extents
	requestInside bool
	// placeAgain tells that requested holds where a window shown again
	// was, which an X window manager may not keep: GDK sets the size hints
	// anew without the position before it maps the window, and x11Mapped
	// adds the position back only after the map. movedAgain tells that
	// the window, mapped elsewhere, was asked to move there once more, and
	// placedAt where the window manager had placed it (shownElsewhere).
	placeAgain, movedAgain bool
	placedAt               [][2]int32
	// moveSerial is the serial of the move SetBounds asked the X server
	// for last (askMove), and answered tells that an X configure notify
	// came after the window manager took it: once the window has the size
	// asked for, where it is then is the window manager's choice, which a
	// window manager that places windows itself (Sway centers floating
	// X11 windows) makes elsewhere than asked (placedByWM).
	moveSerial uint64
	answered   bool
	// relayout tells that the window asks for its default size again once
	// GTK has laid it out.
	relayout bool
	previous [2]int32
	// framed tells that the window manager framed the window that shows,
	// and frame is its frame as last seen, once seenFrame is set (see
	// frameExtents). X11 only.
	framed, seenFrame bool
	frame             extents
	state             uint32
	minW, minH        int32
	maxW, maxH        int32
	aspect            float64

	// captureMuted tells, by platform.CaptureKind, the capture that
	// SetCaptureState muted, until it stops, which SetAudioMuted mutes
	// again. WebKit's own changes, which may be SetAudioMuted's on their
	// way, don't change it.
	captureMuted [3]bool

	// dragged holds the paths of the files dragged over the page, dropped
	// those of the files dropped on it, for DroppedFiles; draggedDrop is
	// the GdkDrop dragged was read from.
	dragged, dropped []string
	draggedDrop      ptr

	// The last button press on the window's content, in its surface's
	// coordinates, used for moving the window and placing context menus.
	press struct {
		button     uint32
		x, y       float64
		time       uint32
		device     ptr
		event      ptr // a reference
		hasPressed bool
	}

	// dragPending holds whether a window drag was requested with the last
	// press and waits for the pointer to move; see StartDrag.
	dragPending bool
	// layerMove is the move or resize of a layer surface by the pointer,
	// while its button stays down (moveLayer).
	layerMove *layerMove

	// cursor is the resize cursor shown over an edge of a frameless
	// window, and the page's cursor it replaced.
	cursor struct {
		on    bool
		edge  int32
		shown ptr
		saved ptr // a reference
	}
}

func (b *Backend) window(data ptr) *window {
	w := b.windows[int(data)]
	if w == nil {
		w = b.webViews[int(data)]
	}
	if w == nil || w.closed {
		return nil
	}
	return w
}

// windowCSS clears the background of transparent windows, and the
// popovers of flyouts of their own: their content draws all of them.
const windowCSS = `window.mygo-transparent, window.mygo-transparent > contents { background: none; box-shadow: none; }
popover.mygo-flyout, popover.mygo-flyout > contents { background: none; padding: 0; margin: 0; border: none; box-shadow: none; border-radius: 0; }
popover.mygo-flyout > arrow { background: none; border: none; }`

// windowShapeCSS squares the corners of transparent windows, whose content
// draws its own shape. It is a sheet of its own, at the user's priority:
// themes and the user's gtk.css (KDE's kde_window_geometry.css is one) set
// the border-radius of every window, rounding the top corners of a window
// that draws its own square ones, and rules at the application's priority
// lose to them.
const windowShapeCSS = `window.mygo-transparent, window.mygo-transparent > contents { border-radius: 0; }`

func (b *Backend) NewWindow(o *platform.WindowOptions, h platform.WindowHandler) (platform.Window, error) {
	if !o.Surface {
		if err := webKit(); err != nil {
			return nil, err
		}
	}
	styleOnce(windowCSS)
	styleOnceAt(windowShapeCSS, priorityUser)
	b.nextID++
	w := &window{
		b: b, id: b.nextID, h: h, opts: o, autoHideMenu: o.AutoHideMenu,
		movable: o.Movable, minimizable: o.Minimizable, maximizable: o.Maximizable,
	}
	w.x, w.y = int32(o.X), int32(o.Y)
	data := ptr(w.id)

	w.box = gtkBoxNew(1, 0) // vertical
	// GTK makes a window whose child has no natural size, as the web view,
	// 200x200 by nature, and one the user cannot resize never smaller than
	// its natural size.
	gtkWidgetSetSizeRequest(w.box, 1, 1)
	if o.Flyout != nil && o.Flyout.Tray == nil {
		w.newPopover()
	} else {
		w.newToplevel()
	}
	if w.hiddenTitleBar() && !o.HideWindowButtons {
		w.newControls()
	}
	if o.Surface {
		w.createSurface()
	} else {
		w.createWebView()
	}
	content := w.contentWidget()
	gtkWidgetSetVexpand(content, true)
	gtkWidgetSetHexpand(content, true)
	if w.controls != nil {
		gtkOverlaySetChild(w.controls.overlay, content)
	} else {
		gtkBoxAppend(w.box, content)
	}
	if b.appMenu != nil && w.hasAppMenu() {
		w.installMenu(b.appMenu)
	}
	if !w.popover {
		// GTK sizes the window inside the window manager's frame, with the
		// menu bar.
		width, height := int32(o.Width), int32(o.Height)
		if o.UseContentSize {
			in := w.contentInsets()
			width, height = width+in.left+in.right, height+in.top+in.bottom
			w.untitled = true
		} else {
			f := w.frameExtents()
			width, height = width-f.left-f.right, height-f.top-f.bottom
		}
		width, height = max(width, 1), max(height, 1)
		gtkWindowSetDefaultSize(w.win, width, height)
		w.width, w.height = width, height
		if w.layer {
			w.sizeLayer(width, height)
		}
		connect(w.win, "close-request", cbCloseRequest, data)
		connect(w.win, "notify::is-active", cbActive, data)
	}
	connect(w.win, "destroy", cbDestroy, data)
	connectAfter(w.win, "realize", cbWindowRealize, data)
	connectAfter(w.win, "map", cbWindowMap, data)

	b.windows[w.id] = w
	if w.web != 0 {
		b.byWebView[w.web] = w
	}
	if o.Flyout != nil {
		w.initFlyout()
	}
	if o.Panel {
		w.initPanel()
	}
	// A layer surface is never full screen, though a state saved by an
	// earlier version may say so (stateChanged).
	if o.FullScreen && !w.layer {
		gtkWindowFullscreen(w.win)
	} else if o.Maximized {
		gtkWindowMaximize(w.win)
	}
	return w, nil
}

// newToplevel makes the window a GtkWindow.
func (w *window) newToplevel() {
	o := w.opts
	w.win = gtkWindowNew()
	gtkWindowSetChild(w.win, w.box)
	gtkWindowSetTitle(w.win, textCS(o.Title))
	if o.Panel {
		w.initLayer() // before anything realizes the window
	} else if overlayWindow(o) {
		w.initOverlay()
	}
	gtkWindowSetResizable(w.win, o.Resizable)
	gtkWindowSetDeletable(w.win, o.Closable)
	if w.undecorated() {
		if w.useCSD() {
			w.decorate()
		} else {
			gtkWindowSetDecorated(w.win, false)
		}
	}
	w.keepAbove = o.AlwaysOnTop
	w.skipTaskbar = o.SkipTaskbar
	if o.Opacity > 0 && o.Opacity < 1 {
		gtkWidgetSetOpacity(w.win, o.Opacity)
	}
	w.minW, w.minH = int32(o.MinSize.Width), int32(o.MinSize.Height)
	w.maxW, w.maxH = int32(o.MaxSize.Width), int32(o.MaxSize.Height)
	w.applyGeometry()
	if o.Transparent {
		gtkWidgetAddCSSClass(w.win, cs("mygo-transparent"))
	}
	if p, ok := o.Parent.(*window); ok && p != nil {
		gtkWindowSetTransientFor(w.win, p.toplevel().win)
		if o.Modal {
			gtkWindowSetModal(w.win, true)
		}
	}
}

// exportableWindow returns the GtkWindow of w (or its nearest open
// ancestor) that GTK's portal-backed dialogs can export via xdg-foreign
// on Wayland (zxdg_exporter_v2.export_toplevel requires an xdg_toplevel
// surface). A flyout's GtkPopover is not a GtkWindow, and a
// wlr-layer-shell surface (w.layer) has the layer role instead of
// xdg_toplevel, so exporting it triggers a fatal Wayland protocol error.
// Returns 0 when w is nil, closed, or has no open ordinary toplevel
// ancestor.
func (w *window) exportableWindow() ptr {
	for cur, seen := w, 0; cur != nil && !cur.closed && seen < 16; seen++ {
		if !cur.popover && !cur.layer {
			return cur.win
		}
		if cur.opts == nil {
			return 0
		}
		p, ok := cur.opts.Parent.(*window)
		if !ok || p == cur {
			return 0
		}
		cur = p
	}
	return 0
}

// isActive reports whether the window has the keyboard: a GtkWindow
// active, or a flyout's popover said to have it.
func (w *window) isActive() bool {
	if w.popover {
		return w.keyboard && gtkWidgetGetVisible(w.win)
	}
	return gtkWindowIsActive(w.win)
}

// toplevel returns the window, or the window a flyout's popover is in.
func (w *window) toplevel() *window {
	for w.popover {
		p, ok := w.opts.Parent.(*window)
		if !ok || p == nil {
			break
		}
		w = p
	}
	return w
}

// applyGeometry gives the window its minimum size, as the size request of
// GtkWindow, and its maximum size and aspect ratio, which GTK 4 has no
// API for: they bound the size GTK computes for the window
// (computeSize), and X11's window managers have them in the size hints
// (xSetSizeHints).
func (w *window) applyGeometry() {
	if w.popover {
		return
	}
	minW, minH, _, _ := w.limits()
	if minW <= 0 {
		minW = -1
	}
	if minH <= 0 {
		minH = -1
	}
	if !w.layer {
		gtkWidgetSetSizeRequest(w.win, minW, minH)
	}
	w.applyX11Hints(true)
	if w.realized() && (w.minW > 0 || w.minH > 0 || w.maxW > 0 || w.maxH > 0 || w.aspect > 0) {
		// GTK 4.22 keeps a shown window's size when its size request
		// grows: computeSize grows it.
		gtkWidgetQueueResize(w.win)
	}
}

// limits returns the window's minimum and maximum sizes, 0 where it has
// none, which a window with ContentLimits has for its content, below its
// bars, as GTK 3 had for every window.
func (w *window) limits() (minW, minH, maxW, maxH int32) {
	minW, minH, maxW, maxH = w.minW, w.minH, w.maxW, w.maxH
	if w.opts.ContentLimits {
		in := w.contentInsets()
		grow := func(v, by int32) int32 {
			if v > 0 {
				return v + by
			}
			return v
		}
		minW, maxW = grow(minW, in.left+in.right), grow(maxW, in.left+in.right)
		minH, maxH = grow(minH, in.top+in.bottom), grow(maxH, in.top+in.bottom)
	}
	return minW, minH, maxW, maxH
}

// insetsChanged keeps the limits of a window's content (ContentLimits) as
// its bars come and go.
func (w *window) insetsChanged() {
	if w.opts.ContentLimits && (w.minW > 0 || w.minH > 0 || w.maxW > 0 || w.maxH > 0) {
		w.applyGeometry()
	}
}

// realized reports whether GTK made the window's surface.
func (w *window) realized() bool { return gtkWidgetGetRealized(w.win) }

func (w *window) cleanup() {
	if w.closed {
		return
	}
	w.closeWebViews()
	w.endLayerMove()
	w.closed = true
	w.schemeRequests.close()
	delete(w.b.windows, w.id)
	w.leaveFlyout()
	w.b.flyouts = slices.DeleteFunc(w.b.flyouts, func(x *window) bool { return x == w })
	delete(w.b.byWebView, w.web)
	dropOwner(w.owner)
	w.shortcuts, w.roleShortcuts = 0, 0
	if w.surface != nil {
		w.surface.destroy()
	}
	if w.ucm != 0 {
		webkitUserContentManagerUnregisterHandler(w.ucm, cs("mygo"), nil)
		webkitUserContentManagerRemoveAllScripts(w.ucm)
		gObjectUnref(w.ucm)
	}
	w.forgetPress()
	if w.draggedDrop != 0 {
		gObjectUnref(w.draggedDrop)
		w.draggedDrop = 0
	}
	w.releaseCursor()
}

// forgetPress drops the last press's event.
func (w *window) forgetPress() {
	if w.press.event != 0 {
		gdkEventUnref(w.press.event)
		w.press.event = 0
	}
}

func (w *window) Handle() uintptr        { return w.win }
func (w *window) WebViewHandle() uintptr { return w.web }

func (w *window) SetTitle(title string) {
	if w.popover {
		w.opts.Title = title
		return
	}
	gtkWindowSetTitle(w.win, textCS(title))
}

func (w *window) Title() string {
	if w.popover {
		return w.opts.Title
	}
	return goStr(gtkWindowGetTitle(w.win))
}

// The core marks the title of an edited document; GTK shows no file.
func (w *window) SetRepresentedFile(string) {}
func (w *window) SetDocumentEdited(bool)    {}

// extents are the widths of the edges around a rectangle.
type extents struct{ left, top, right, bottom int32 }

// grow returns r with the extents around it.
func (e extents) grow(r platform.Rect) platform.Rect {
	return platform.Rect{
		X: r.X - int(e.left), Y: r.Y - int(e.top),
		Width: r.Width + int(e.left+e.right), Height: r.Height + int(e.top+e.bottom),
	}
}

// shrink returns r without the extents around its inside.
func (e extents) shrink(r platform.Rect) platform.Rect {
	return platform.Rect{
		X: r.X + int(e.left), Y: r.Y + int(e.top),
		Width: r.Width - int(e.left+e.right), Height: r.Height - int(e.top+e.bottom),
	}
}

// frameExtents returns the extents of the frame a reparenting window
// manager puts around the window on X11, title bar and borders
// (_NET_FRAME_EXTENTS): GTK sizes the window inside it, and the window
// manager puts the frame where the window is moved (NorthWest gravity).
// They are known once the window manager framed the window that shows.
// Until then the window expects the frame it had last, or the one seen
// last around a decorated window in its normal state that the user can
// resize or not as this one, or none. Wayland tells no positions, and its
// compositors' decorations have no say in GTK's sizes.
func (w *window) frameExtents() extents {
	if !w.b.onX11 || w.popover {
		return extents{}
	}
	resizable := 0
	if gtkWindowGetResizable(w.win) {
		resizable = 1
	}
	if id := w.xid(); id != 0 && w.framed && gtkWidgetGetMapped(w.win) {
		if f, ok := xFrameExtents(id); ok {
			w.frame, w.seenFrame = f, true
			const special = stateMaximized | stateFullscreen | stateTiled | stateIconified
			if !w.undecorated() && w.state&special == 0 {
				w.b.frames[resizable] = f
			}
			return f
		}
	}
	switch {
	case w.seenFrame:
		return w.frame
	case w.undecorated():
		return extents{}
	}
	return w.b.frames[resizable]
}

// contentInsets returns where the content is inside the window GTK sizes:
// below the menu bar, which GTK gives its natural height. That holds
// before GTK lays out a menu bar that just showed or went, unlike where
// it has the content.
func (w *window) contentInsets() extents {
	var in extents
	for _, bar := range [2]ptr{w.titleBox(), w.menubar} {
		if bar != 0 && gtkWidgetGetVisible(bar) {
			var minimum, natural int32
			gtkWidgetMeasure(bar, 1, -1, &minimum, &natural, nil, nil) // GTK_ORIENTATION_VERTICAL
			in.top += natural
		}
	}
	return in
}

// titleBox returns the title bar GTK decorates the window with, client
// side, while it shows one: on Wayland, where the compositor leaves it to
// GTK, which makes it as it realizes the window. GTK 4 counts it in the
// window's size, which GTK 3 did not.
func (w *window) titleBox() ptr {
	if w.popover {
		return 0
	}
	for c := gtkWidgetGetFirstChild(w.win); c != 0; c = gtkWidgetGetNextSibling(c) {
		if c != w.box && gtkWidgetHasCSSClass(c, cs("titlebar")) && gtkWidgetGetChildVisible(c) {
			return c
		}
	}
	return 0
}

// SetBounds asks for the bounds of the window manager's frame: GTK sizes
// the window inside it, and on X11 the window manager moves the frame.
func (w *window) SetBounds(r platform.Rect) {
	switch {
	case w.popover:
		return // its anchor places it
	case w.layer:
		w.setLayerBounds(r)
		return
	}
	w.setBounds(r, false)
}

func (w *window) SetContentBounds(r platform.Rect) {
	r = w.contentInsets().grow(r)
	switch {
	case w.popover:
		return
	case w.layer:
		w.setLayerBounds(r) // no frame around it
		return
	}
	w.setBounds(w.frameExtents().grow(r), true)
}

// setBounds asks for the bounds of the frame, for the size inside it when
// inside is set: a frame other than expected keeps that size (see
// xConfigured).
func (w *window) setBounds(r platform.Rect, inside bool) {
	f := w.frameExtents()
	width, height := w.constrain(int32(r.Width)-f.left-f.right, int32(r.Height)-f.top-f.bottom)
	r.Width, r.Height = int(width+f.left+f.right), int(height+f.top+f.bottom)
	w.x, w.y = int32(r.X), int32(r.Y)
	if !gtkWidgetGetMapped(w.win) {
		// GTK takes the size as the window shows, and X11 the position as
		// it realizes (applyX11Hints).
		gtkWindowSetDefaultSize(w.win, width, height)
		w.width, w.height = width, height
		w.untitled = inside && !w.realized()
		if id := w.xid(); id != 0 {
			xMove(id, int32(r.X), int32(r.Y))
		}
		return
	}
	if w.requested == nil {
		w.previous = [2]int32{w.width, w.height}
		w.asked = w.asked[:0]
	}
	w.placeAgain = false
	w.asked = append(w.asked, [2]int32{width, height})
	w.requested, w.requestFrame, w.requestInside = &r, f, inside
	// A window that shows takes a new default size, which GTK asks the
	// window manager for. GTK 4 lays a window out first after it shows,
	// at the size it showed at, and loses a size asked for before: the
	// window asks again then (laidOut).
	gtkWindowSetDefaultSize(w.win, width, height)
	w.relayout = gtkWidgetGetWidth(w.win) == 0
	if id := w.xid(); id != 0 {
		w.askMove(id, int32(r.X), int32(r.Y))
	}
	if width == w.width && height == w.height && (!w.b.onX11 || w.atRequested()) {
		w.requested = nil // there already
	}
}

// constrain returns the size GTK gives the window when asked for one:
// within its minimum and maximum sizes, and no smaller than its content, or
// than the content's natural size when the user cannot resize the window.
func (w *window) constrain(width, height int32) (int32, int32) {
	var minW, natW, minH, natH int32
	gtkWidgetMeasure(w.box, 0, -1, &minW, &natW, nil, nil)
	gtkWidgetMeasure(w.box, 1, -1, &minH, &natH, nil, nil)
	if !w.popover && !gtkWindowGetResizable(w.win) {
		minW, minH = natW, natH
	}
	leastW, leastH, maxW, maxH := w.limits()
	if maxW > 0 {
		width = min(width, maxW)
	}
	if maxH > 0 {
		height = min(height, maxH)
	}
	return max(width, leastW, minW), max(height, leastH, minH)
}

// Bounds returns the bounds of the window manager's frame, which are the
// window's own without one. Wayland tells no position: a window is where
// it was asked to be.
func (w *window) Bounds() platform.Rect {
	if w.layer {
		return w.layerBounds()
	}
	if w.popover {
		return w.popoverBounds()
	}
	if w.requested != nil {
		return *w.requested
	}
	width, height := w.size()
	f := w.frameExtents()
	x, y := w.x, w.y
	if id := w.xid(); id != 0 && gtkWidgetGetMapped(w.win) {
		if ox, oy, ok := xOrigin(id); ok {
			x, y = ox-f.left, oy-f.top
		}
	}
	return platform.Rect{X: int(x), Y: int(y), Width: int(width + f.left + f.right), Height: int(height + f.top + f.bottom)}
}

// size returns the size GTK gives the window, or was asked to give it,
// without the shadow it draws around a window it decorates.
func (w *window) size() (width, height int32) {
	if r := w.requested; r != nil {
		f := w.requestFrame
		return int32(r.Width) - f.left - f.right, int32(r.Height) - f.top - f.bottom
	}
	if w.popover {
		return int32(w.flyoutSize.Width), int32(w.flyoutSize.Height)
	}
	if gtkWidgetGetMapped(w.win) {
		if width, height = gtkWidgetGetWidth(w.win), gtkWidgetGetHeight(w.win); width > 0 {
			return width, height
		}
	}
	return w.width, w.height
}

// ContentBounds returns where the content is: below the menu bar, inside
// the window manager's frame.
func (w *window) ContentBounds() platform.Rect {
	f := w.requestFrame
	if w.requested == nil {
		f = w.frameExtents()
	}
	return w.contentInsets().shrink(f.shrink(w.Bounds()))
}

func (w *window) SetMinimumSize(s platform.Size) {
	w.minW, w.minH = int32(s.Width), int32(s.Height)
	w.applyGeometry()
	w.keepLimits()
}

func (w *window) SetMaximumSize(s platform.Size) {
	w.maxW, w.maxH = int32(s.Width), int32(s.Height)
	w.applyGeometry()
	w.keepLimits()
}

// keepLimits asks for a size within the window's limits when the window
// shows outside them, keeping its top-left corner, as on macOS and
// Windows: GTK 4 loses the size it grows a window to for its size request
// when that comes before the window's first layout, which setBounds asks
// for again (laidOut). A window maximized, tiled or in full screen keeps
// its size.
func (w *window) keepLimits() {
	if w.popover || w.layer || !gtkWidgetGetMapped(w.win) || w.state&(stateMaximized|stateFullscreen|stateTiled) != 0 {
		return
	}
	// Bounds are those asked for while the window does not have them yet.
	b, f := w.Bounds(), w.frameExtents()
	width, height := int32(b.Width)-f.left-f.right, int32(b.Height)-f.top-f.bottom
	if cw, ch := w.constrain(width, height); cw == width && ch == height {
		return
	}
	w.setBounds(b, w.requested != nil && w.requestInside)
}

func (w *window) SetAspectRatio(ratio float64) {
	w.aspect = ratio
	w.applyGeometry()
}

// unboundSizes has GTK size windows as they were asked to be, larger than
// the work area too: GTK 4 gives a window no more than the bounds GDK
// hands its compute-size signal (gtk_window_compute_default_size), the
// work area on X11 and what the compositor suggests on Wayland, which
// GTK 3 and the other platforms leave to the window manager. An emission
// hook runs before GTK's handler, which the window connects as it
// realizes, before any of the backend's: it lifts the bounds of the
// backend's windows. Other windows (GTK's dialogs) keep them, and every
// window its natural size within them, as the backend's have a default
// size.
func unboundSizes() {
	var lookup func(name *byte, itype ptr) uint32
	var addHook func(signal, detail uint32, hook, data, destroy ptr) uint64
	var toplevelType func() ptr
	var interfaceRef func(itype ptr) ptr
	if !bind(libGObject, &lookup, "g_signal_lookup") || !bind(libGObject, &addHook, "g_signal_add_emission_hook") ||
		!bind(libGObject, &interfaceRef, "g_type_default_interface_ref") || !bind(libGDK, &toplevelType, "gdk_toplevel_get_type") {
		return
	}
	// The interface makes its signals as it initializes, which no surface
	// may have had it do yet. The reference is kept.
	interfaceRef(toplevelType())
	signal := lookup(cs("compute-size"), toplevelType())
	if signal == 0 {
		return
	}
	hook := purego.NewCallback(func(hint ptr, n uint32, params, data ptr) bool {
		// GValues of 24 bytes: the toplevel, then the GdkToplevelSize,
		// each after its GType.
		surface, size := field[ptr](params, 8), field[ptr](params, 24+8)
		if surface == 0 || size == 0 || theBackend == nil {
			return true
		}
		for _, w := range theBackend.windows {
			if !w.closed && !w.popover && w.gdkSurface() == surface {
				*at[int32](size, 0), *at[int32](size, 4) = math.MaxInt32, math.MaxInt32
				break
			}
		}
		return true
	})
	addHook(signal, 0, hook, 0, 0)
}

// computeSize bounds the size GTK computed for the window by its minimum
// size, which GTK 4.22 keeps a shown window from growing to, and its
// maximum size and aspect ratio, which GTK 4 does not know. GdkToplevelSize, which
// GDK hands its compute-size signal, has no getter of the size: its
// fields are bounds_width, bounds_height, width, height, min_width,
// min_height, then the shadow (is_valid, left, right, top, bottom).
func (w *window) computeSize(size ptr) {
	minW, minH, maxW, maxH := w.limits()
	if minW <= 0 && minH <= 0 && maxW <= 0 && maxH <= 0 && w.aspect <= 0 {
		return
	}
	if w.state&(stateMaximized|stateFullscreen|stateTiled) != 0 {
		return
	}
	sw, sh := field[int32](size, 8), field[int32](size, 12)
	var shadowW, shadowH int32
	if field[int32](size, 24) != 0 {
		shadowW = field[int32](size, 28) + field[int32](size, 32)
		shadowH = field[int32](size, 36) + field[int32](size, 40)
	}
	width, height := sw-shadowW, sh-shadowH
	if maxW > 0 {
		width = min(width, maxW)
	}
	if maxH > 0 {
		height = min(height, maxH)
	}
	if w.aspect > 0 {
		if float64(width)/float64(max(height, 1)) > w.aspect {
			width = int32(float64(height)*w.aspect + 0.5)
		} else {
			height = int32(float64(width)/w.aspect + 0.5)
		}
	}
	width, height = max(width, minW, 1), max(height, minH, 1)
	if width+shadowW != sw || height+shadowH != sh {
		gdkToplevelSizeSetSize(size, width+shadowW, height+shadowH)
	}
}

func (w *window) SetResizable(v bool) {
	if w.popover {
		return
	}
	if !v {
		// Keep the size it has or was given (see SetBounds).
		width, height := w.size()
		gtkWindowSetDefaultSize(w.win, width, height)
	}
	gtkWindowSetResizable(w.win, v)
	w.applyX11MotifFunctions()
	if w.controls != nil {
		w.layoutControls() // with a maximize button or without
	}
}

func (w *window) IsResizable() bool { return !w.popover && gtkWindowGetResizable(w.win) }

func (w *window) SetMovable(v bool) {
	if w.popover {
		return
	}
	w.movable = v
	if !v {
		w.dragPending = false
		if w.layerMove != nil && w.layerMove.edge < 0 {
			w.layerMove = nil
		}
	}
	w.applyX11MotifFunctions()
}

func (w *window) IsMovable() bool { return !w.popover && w.movable }

func (w *window) SetMinimizable(v bool) {
	if w.popover {
		return
	}
	w.minimizable = v
	w.applyX11MotifFunctions()
	if w.controls != nil {
		w.layoutControls() // with a minimize button or without
	}
}

func (w *window) IsMinimizable() bool { return !w.popover && w.minimizable }

func (w *window) SetMaximizable(v bool) {
	if w.popover {
		return
	}
	w.maximizable = v
	w.applyX11MotifFunctions()
	if w.controls != nil {
		w.layoutControls() // with a maximize button or without
	}
}

func (w *window) IsMaximizable() bool { return w.IsResizable() && w.maximizable }

func (w *window) SetClosable(v bool) {
	if w.popover {
		return
	}
	gtkWindowSetDeletable(w.win, v)
	w.applyX11MotifFunctions()
	if w.controls != nil {
		w.layoutControls() // with a close button or without
	}
}

func (w *window) IsClosable() bool { return w.popover || gtkWindowGetDeletable(w.win) }

// SetAlwaysOnTop keeps the window above others on X11
// (_NET_WM_STATE_ABOVE): GTK 4 has no API for it, and Wayland no protocol
// but the layer shell's, which overlays are on (initOverlay).
func (w *window) SetAlwaysOnTop(v bool) {
	if w.overlay || w.popover {
		// gtk-layer-shell turns no layer surface back into a window: it
		// stays above.
		return
	}
	w.keepAbove = v
	if id := w.xid(); id != 0 {
		xSetState(id, gtkWidgetGetMapped(w.win), "_NET_WM_STATE_ABOVE", v)
	}
}

// IsAlwaysOnTop reports the requested state: only some window managers
// reflect it in the window state. An overlay on a layer surface is above
// for good.
func (w *window) IsAlwaysOnTop() bool { return w.overlay || w.keepAbove || w.state&stateAbove != 0 }

func (w *window) Show() {
	if w.opts.Flyout != nil {
		w.showFlyout(w.flyout.Focusable)
		return
	}
	if !w.opts.Focusable {
		w.ShowInactive()
		return
	}
	if w.layer {
		w.layerKeyboard(true)
	}
	w.enterFlyout()
	w.willShow()
	w.mapsActive()
	gtkWindowPresent(w.win)
}

// ShowInactive shows the window without giving it the keyboard: on X11
// its input hint says so as it maps, and Wayland compositors give a
// window the keyboard as they please.
func (w *window) ShowInactive() {
	if w.opts.Flyout != nil {
		w.showFlyout(false)
		return
	}
	if w.layer {
		w.layerKeyboard(false)
	}
	w.enterFlyout()
	w.willShow()
	w.mapsInactive()
	gtkWidgetSetVisible(w.win, true)
}

// mapsInactive has the window manager leave the keyboard where it is as
// the X window maps: a _NET_WM_USER_TIME of 0 tells it that no input of
// the user's showed the window (EWMH), which GDK keeps as it maps the
// window. GDK sets the input hint of WM_HINTS to true then, which a
// window manager reads with the map, so the hint can't say it.
func (w *window) mapsInactive() {
	if !w.b.onX11 || w.popover || gtkWidgetGetVisible(w.win) {
		return
	}
	gtkWidgetRealize(w.win)
	if s := w.gdkSurface(); s != 0 {
		xlib.setUserTime(s, 0)
		w.noUserTime = true
	}
}

// mapsActive undoes mapsInactive before the window shows with the
// keyboard: the window manager gives a window none whose user time is 0.
func (w *window) mapsActive() {
	if !w.noUserTime {
		return
	}
	w.noUserTime = false
	if s := w.gdkSurface(); s != 0 && w.b.onX11 {
		xlib.setUserTime(s, xlib.serverTime(s))
	}
}

// willShow makes Bounds report where GTK asks for a window about to show
// until the window manager put it there.
func (w *window) willShow() {
	if gtkWidgetGetVisible(w.win) {
		return
	}
	w.framed = false // until the window manager frames it again
	if !w.b.windowManager(w.win) {
		return
	}
	if w.requested == nil {
		b := w.Bounds() // what GTK asks for, while the window does not show
		// The size it was made with, or had, unless it was made with
		// that of its frame.
		inside := w.opts.UseContentSize || w.seenFrame
		w.requested, w.requestFrame, w.requestInside = &b, w.frameExtents(), inside
		w.previous = [2]int32{w.width, w.height}
		w.asked = w.asked[:0]
	}
	w.placeAgain, w.movedAgain = true, false
}

func (w *window) Hide() {
	if w.opts.Flyout != nil {
		w.hideFlyout()
		return
	}
	w.layerRestore = false
	gtkWidgetSetVisible(w.win, false)
	w.leaveFlyout()
}

func (w *window) IsVisible() bool { return gtkWidgetGetVisible(w.win) }

func (w *window) Focus() {
	if w.host != nil {
		if !w.closed {
			gtkWidgetGrabFocus(w.web)
		}
		return
	}
	if w.opts.Flyout != nil {
		// A popover takes the keyboard only by its grab, as it shows.
		w.showFlyout(w.flyout.Focusable)
		return
	}
	if !w.opts.Focusable {
		return
	}
	w.enterFlyout()
	w.b.dismissFlyouts(w)
	if w.layer {
		w.layerKeyboard(true)
	}
	w.willShow() // presenting shows a hidden window
	w.presentFocused()
}

// presentFocused shows the window and gives it the keyboard. On X11 GTK
// asks for the focus at the time of the latest input it saw, which the X
// server ignores once a focus change came after it, as a popover's grab
// ending is: the server's time now has it taken.
func (w *window) presentFocused() {
	w.mapsActive()
	if s := w.gdkSurface(); s != 0 && w.b.onX11 && xlib.ok && gtkWidgetGetVisible(w.win) {
		gtkWindowPresentWithTime(w.win, xlib.serverTime(s))
		return
	}
	gtkWindowPresent(w.win)
}

func (w *window) Blur() {
	if w.layer {
		w.layerBlur()
	}
}
func (w *window) IsFocused() bool {
	if !w.opts.Focusable {
		return false
	}
	if w.popover {
		return gtkWidgetGetVisible(w.win) && gtkPopoverGetAutohide(w.win)
	}
	return gtkWindowIsActive(w.win)
}

// CornerRadius is 0: the window manager draws the corners, and GTK does
// not tell their radius.
func (w *window) CornerRadius() float64 { return 0 }

func (w *window) Minimize() {
	if !w.popover {
		gtkWindowMinimize(w.win)
	}
}

func (w *window) IsMinimized() bool { return w.state&stateIconified != 0 }

func (w *window) Maximize() {
	if !w.popover {
		gtkWindowMaximize(w.win)
	}
}

func (w *window) Unmaximize() {
	if !w.popover {
		gtkWindowUnmaximize(w.win)
	}
}

func (w *window) IsMaximized() bool { return !w.popover && gtkWindowIsMaximized(w.win) }

func (w *window) Restore() {
	if !w.popover {
		gtkWindowUnminimize(w.win)
	}
}

func (w *window) SetFullScreen(v bool) {
	switch {
	case w.popover:
	case v:
		gtkWindowFullscreen(w.win)
	default:
		gtkWindowUnfullscreen(w.win)
	}
}

func (w *window) IsFullScreen() bool { return w.state&stateFullscreen != 0 }

func (w *window) SetProgressBar(state string, value float64) {
	l := &w.b.launcher
	l.showing = state != ""
	l.progress = value
	if state == "indeterminate" {
		l.progress = 1
	}
	w.b.updateLauncherEntry()
}

// FlashFrame asks for the user's attention on X11 (the urgency hint).
// Wayland has none of it for windows.
func (w *window) FlashFrame(flash bool) { w.setUrgent(flash) }

func (w *window) setUrgent(v bool) {
	if s := w.gdkSurface(); s != 0 && w.b.onX11 && !w.popover {
		xlib.setUrgency(s, v)
	}
}

// SetSkipTaskbar keeps the window out of the taskbar on X11: Wayland has
// no protocol for it but the layer shell's.
func (w *window) SetSkipTaskbar(v bool) {
	w.skipTaskbar = v
	if s := w.gdkSurface(); s != 0 && w.b.onX11 && !w.popover {
		xlib.setSkipTaskbar(s, v)
	}
}

// SetVisibleOnAllWorkspaces puts the window on every workspace on X11
// (_NET_WM_DESKTOP 0xFFFFFFFF, sticky), or back on the current one.
func (w *window) SetVisibleOnAllWorkspaces(v bool) {
	w.sticky = v
	s := w.gdkSurface()
	if s == 0 || !w.b.onX11 || w.popover {
		return
	}
	if v {
		xlib.moveToDesktop(s, 0xFFFFFFFF)
	} else {
		xlib.moveToCurrent(s)
	}
	xSetState(w.xid(), gtkWidgetGetMapped(w.win), "_NET_WM_STATE_STICKY", v)
}

// SetIcon gives the window its own icon, or the app's again for nil.
func (w *window) SetIcon(png []byte) error {
	if png != nil {
		if _, _, err := image.Decode(bytes.NewReader(png)); err != nil {
			return err
		}
	}
	w.icon = png
	w.applyIcon()
	return nil
}

// applyIcon runs when either icon changes and when GTK realizes the window.
func (w *window) applyIcon() {
	if w.popover || w.layer {
		return
	}
	png := cmpBytes(w.icon, w.b.dockIcon)
	if w.b.onWayland {
		if s := w.gdkSurface(); s != 0 {
			setWaylandIcon(s, png)
		}
	} else if id := w.xid(); id != 0 {
		var img image.Image
		if png != nil {
			img, _, _ = image.Decode(bytes.NewReader(png))
		}
		xSetIcon(id, img)
	}
}

// GTK 4.20 and later send the icon over xdg-toplevel-icon-v1 when available.
// An empty list restores the icon from the desktop entry.
func setWaylandIcon(s ptr, png []byte) {
	if png == nil {
		gdkToplevelSetIconList(s, 0)
		return
	}
	pix, w, h := iconPixbuf(png, 256)
	if pix == 0 {
		return
	}
	texture := gdkTextureNewForPixbuf(pix)
	gObjectUnref(pix)
	// A non-square buffer is a protocol error. Center the image on
	// transparent pixels, with the stride of the whole square.
	if w != h {
		side := max(w, h)
		stride := uintptr(side * 4)
		x, y := (side-w)/2, (side-h)/2
		pixels := make([]byte, (side*side+x)*4) // allow a full stride on the last row
		gdkTextureDownload(texture, unsafe.Pointer(&pixels[(y*side+x)*4]), stride)
		gObjectUnref(texture)
		data := bytesOf(pixels[:side*side*4])
		texture = gdkMemoryTextureNew(side, side, 0, data, stride) // premultiplied BGRA
		gBytesUnref(data)
	}
	list := gListAppend(0, texture)
	gdkToplevelSetIconList(s, list)
	gListFree(list)
	gObjectUnref(texture)
}

// applyX11Hints gives the X window its type, position and size hints
// as GDK realizes it; hintsOnly sets only the size hints again.
// GDK sets its own states, input hint and size hints anew as the window
// maps, which x11Mapped follows.
func (w *window) applyX11Hints(hintsOnly bool) {
	id := w.xid()
	if id == 0 || w.popover {
		return
	}
	o := w.opts
	position := !o.Center && !w.layer
	_, _, maxW, maxH := w.limits()
	xSetSizeHints(id, maxW, maxH, w.aspect, position, !gtkWindowGetResizable(w.win))
	if hintsOnly {
		return
	}
	s := w.gdkSurface()
	if o.Panel || w.trayFlyout() {
		xSetWindowType(id, "_NET_WM_WINDOW_TYPE_UTILITY")
		xlib.setSkipPager(s, true)
	}
	if w.skipTaskbar {
		xlib.setSkipTaskbar(s, true)
	}
	if !w.takesKeyboard() {
		xSetInput(id, false)
		xDropProtocol(id, "WM_TAKE_FOCUS")
	}
	w.applyX11MotifFunctions()
	if o.Center {
		w.Center()
	} else if position {
		xMove(id, w.x, w.y)
	}
}

// takesKeyboard tells that the window manager may give the window the
// keyboard: WM_HINTS' input hint.
func (w *window) takesKeyboard() bool {
	return w.opts.Focusable && !(w.trayFlyout() && !w.opts.Flyout.Focusable)
}

// onAllWorkspaces tells that the window shows on every workspace.
func (w *window) onAllWorkspaces() bool { return w.sticky || w.opts.Panel }

// x11Mapped gives the X window what GDK took as it mapped it. GDK sets
// _NET_WM_STATE from the state it knows, which has none of keeping above
// or of every workspace until the window manager tells it, deletes
// _NET_WM_DESKTOP likewise, sets the input hint to true and the size
// hints to its own. A window manager reads them as it takes the
// MapRequest that GDK's map sent: the states go to the server before any
// call that waits on it, so that they reach it right behind the map, and
// as the messages a window manager takes once it manages the window, from
// the root window it reads after the MapRequest.
func (w *window) x11Mapped(id uint64) {
	known := gdkToplevelGetState(w.gdkSurface())
	above, sticky := w.keepAbove, w.onAllWorkspaces()
	var add []uint64
	if above && known&gdkStateAbove == 0 {
		add = append(add, xatom("_NET_WM_STATE_ABOVE"))
	}
	if sticky && known&gdkStateSticky == 0 {
		add = append(add, xatom("_NET_WM_STATE_STICKY"))
	}
	xAppendAtoms(id, "_NET_WM_STATE", "ATOM", add...)
	if sticky {
		xlib.errorTrapPush(xlib.display)
		all := uint64(0xFFFFFFFF)
		xlib.changeProperty(xlib.dpy, id, xatom("_NET_WM_DESKTOP"), xatom("CARDINAL"), 32, 0, unsafe.Pointer(&all), 1) // PropModeReplace
		xlib.errorTrapPopIgn(xlib.display)
	}
	xlib.flush(xlib.dpy)
	if above != (known&gdkStateAbove != 0) {
		xSetState(id, true, "_NET_WM_STATE_ABOVE", above)
		if !above {
			xSetState(id, false, "_NET_WM_STATE_ABOVE", false) // which GDK wrote
		}
	}
	if sticky != (known&gdkStateSticky != 0) {
		xSetState(id, true, "_NET_WM_STATE_STICKY", sticky)
		if sticky {
			xlib.moveToDesktop(w.gdkSurface(), 0xFFFFFFFF)
		} else {
			// What GDK wrote from the state it knew.
			xSetState(id, false, "_NET_WM_STATE_STICKY", false)
			xSetAtoms(id, "_NET_WM_DESKTOP", "CARDINAL", nil)
			xlib.moveToCurrent(w.gdkSurface())
		}
	}
	if !w.takesKeyboard() {
		xSetInput(id, false)
		xDropProtocol(id, "WM_TAKE_FOCUS")
	}
	w.applyX11MotifFunctions()
	w.applyX11Hints(true)
}

// keepX11Input sets again the input hint of a window that never takes the
// keyboard, which GDK sets to true each time it sets WM_HINTS, as the
// window's urgency changes.
func (w *window) keepX11Input() {
	if id := w.xid(); id != 0 && !w.popover && !w.closed && !w.takesKeyboard() {
		xSetInput(id, false)
	}
}

// keepX11Protocols removes WM_TAKE_FOCUS from WM_PROTOCOLS for a window
// that never takes the keyboard, if GDK writes WM_PROTOCOLS anew.
func (w *window) keepX11Protocols() {
	if id := w.xid(); id != 0 && !w.popover && !w.closed && !w.takesKeyboard() {
		xDropProtocol(id, "WM_TAKE_FOCUS")
	}
}

// keepX11SizeHints adds the maximum size and aspect ratio again to the
// WM_NORMAL_HINTS GDK sets anew each time it lays the window out and as
// its scale changes, without them: the window manager bounds an
// interactive resize by them. Hints that have them are left as they are.
func (w *window) keepX11SizeHints() {
	if w.popover || w.closed || w.xid() == 0 {
		return
	}
	if _, _, maxW, maxH := w.limits(); maxW > 0 || maxH > 0 || w.aspect > 0 {
		w.applyX11Hints(true)
	}
}

func cmpBytes(a, b []byte) []byte {
	if a != nil {
		return a
	}
	return b
}

func (w *window) DroppedFiles() []string {
	paths := w.dropped
	w.dropped = nil
	return paths
}

// Center centers the window in the primary display's work area on X11.
// Wayland compositors place windows themselves.
func (w *window) Center() {
	switch {
	case w.layer:
		w.centerLayer()
		return
	case w.popover:
		return
	}
	b := w.Bounds()
	area := platform.PrimaryWorkArea(screen{}.Displays())
	x, y := area.X+(area.Width-b.Width)/2, area.Y+(area.Height-b.Height)/2
	w.x, w.y = int32(x), int32(y)
	if w.requested != nil {
		// Bounds that GTK has not confirmed yet move with it.
		w.requested.X, w.requested.Y = x, y
		if id := w.xid(); id != 0 && !w.placeAgain {
			w.askMove(id, int32(x), int32(y))
			return
		}
	}
	if id := w.xid(); id != 0 {
		xMove(id, int32(x), int32(y))
	}
}

func (w *window) SetBackgroundColor(c platform.Color) {
	if w.web != 0 {
		webkitWebViewSetBackgroundColor(w.web, &gdkRGBA{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255, float32(c.A) / 255})
	}
}

func (w *window) SetOpacity(v float64)            { gtkWidgetSetOpacity(w.win, v) }
func (w *window) Opacity() float64                { return gtkWidgetGetOpacity(w.win) }
func (w *window) SetContentProtection(bool)       {}
func (w *window) SetVibrancy(string)              {}
func (w *window) SetVibrancyTint(*platform.Color) {}
func (w *window) SetActiveAppearance(bool)        {}

func (w *window) IgnoresMouseEvents() bool { return w.ignoreMouse }

func (w *window) SetIgnoreMouseEvents(v bool) {
	changed := w.ignoreMouse != v
	w.ignoreMouse = v
	w.applyInputShape()
	// GTK can defer the new input region until the next frame. An idle
	// layer surface may otherwise never commit the change.
	if changed && w.layer && !w.closed {
		gtkWidgetQueueDraw(w.win)
	}
}

// shapesInput tells that the window has an input shape of MyGo's.
func (w *window) shapesInput() bool { return w.ignoreMouse || w.inputRegion != nil }

// applyInputShape gives the window's surface an input region, which passes
// the pointer through to what is beneath outside it: an empty one to
// ignore the mouse, the input region's rectangles, or the window's own,
// without the shadow GTK draws around a window it decorates. A window not
// realized yet gets it as it realizes, and again as it maps. GTK gives a
// window it decorates itself an input region of its own as its size
// changes: the surface's layout, after GTK's, shapes it again (laidOut),
// as it does the region where the content moved in the window, as under a
// menu bar that shows.
func (w *window) applyInputShape() {
	if w.closed {
		return
	}
	s := w.gdkSurface()
	if s == 0 {
		return
	}
	loadRegions()
	switch {
	case w.ignoreMouse:
		region := cairoRegionCreateRectangle(&gdkRectangle{})
		gdkSurfaceSetInputRegion(s, region)
		cairoRegionDestroy(region)
	case w.inputRegion != nil:
		shapeInputRegion(w, s)
	case w.csd && !w.popover:
		// GTK's own: the window, and its shadow as far as it resizes.
		var x, y float64
		gtkNativeGetSurfaceTransform(w.win, &x, &y)
		const handle = 12 // GTK's RESIZE_HANDLE_SIZE
		ex, ey := min(int32(x), handle), min(int32(y), handle)
		if w.state&(stateMaximized|stateFullscreen|stateTiled) != 0 {
			ex, ey = 0, 0
		}
		r := gdkRectangle{X: int32(x) - ex, Y: int32(y) - ey,
			Width: gtkWidgetGetWidth(w.win) + 2*ex, Height: gtkWidgetGetHeight(w.win) + 2*ey}
		region := cairoRegionCreateRectangle(&r)
		gdkSurfaceSetInputRegion(s, region)
		cairoRegionDestroy(region)
	default:
		gdkSurfaceSetInputRegion(s, 0)
	}
}

// SetWindowButtonsTheme does nothing: GTK's title buttons follow the
// theme, which is the application's.
func (w *window) SetWindowButtonsTheme(string) {}

// StartDrag begins moving the window with the last button press. On an
// undecorated window the compositor takes the pointer once the move
// starts, so the move waits until the pointer moves, keeping a second
// press free to reach the page as a double click. Decorated windows
// observe no motion on the page, so they move at once.
func (w *window) StartDrag() {
	if !w.press.hasPressed || !w.IsMovable() || w.state&stateFullscreen != 0 {
		return
	}
	if !w.undecorated() {
		w.beginMove()
		return
	}
	w.dragPending = true
}

// beginMove has the window manager move the window with the pointer from
// the last press.
func (w *window) beginMove() {
	if !w.IsMovable() {
		return
	}
	s := w.gdkSurface()
	if s == 0 {
		return
	}
	gdkToplevelBeginMove(s, w.press.device, int32(w.press.button), w.press.x, w.press.y, w.press.time)
}

// checkDragStart starts a pending window drag once the pointer moves past
// the drag threshold with the button still down, and reports whether the
// pointer moves a layer surface, whose motion is not the page's. x and y
// are the pointer's in the surface, state the event's modifiers.
func (w *window) checkDragStart(x, y float64, state uint32) bool {
	if !w.dragPending {
		return false
	}
	if !w.IsMovable() || state&(1<<8) == 0 { // GDK_BUTTON1_MASK
		// The button went up without the pointer moving, or moving was disabled.
		w.dragPending = false
		return false
	}
	const dragThreshold = 8 // pixels, as GTK's
	dx, dy := x-w.press.x, y-w.press.y
	if dx*dx+dy*dy < dragThreshold*dragThreshold {
		return false
	}
	w.dragPending = false
	if w.layer {
		// The compositor moves toplevels only: a layer surface follows the
		// pointer itself.
		w.startLayerMove(-1, x, y)
		w.applyLayerMove(int(math.Round(x-w.press.x)), int(math.Round(y-w.press.y)))
		return true
	}
	w.beginMove()
	return false
}

// GTK gives windows without decorations no resize edges, so the outer
// pixels of the page resize frameless windows, as in Electron. Those GTK
// decorates itself (useCSD) resize at its edges, around the page.
const (
	resizeInset  = 5  // pixels of the page along the edges
	resizeCorner = 16 // pixels along the edges from a corner that resize it
)

// resizeEdges are the GdkSurfaceEdge values, with their cursors and the
// states in which the window manager lets them resize the window.
var resizeEdges = [8]struct {
	cursor string
	states uint32
}{
	{"nw-resize", stateTopResizable | stateLeftResizable},
	{"n-resize", stateTopResizable},
	{"ne-resize", stateTopResizable | stateRightResizable},
	{"w-resize", stateLeftResizable},
	{"e-resize", stateRightResizable},
	{"sw-resize", stateBottomResizable | stateLeftResizable},
	{"s-resize", stateBottomResizable},
	{"se-resize", stateBottomResizable | stateRightResizable},
}

// resizeEdge returns the GdkSurfaceEdge a pointer at x, y on the page, in
// the page's coordinates, would resize, or -1.
func (w *window) resizeEdge(x, y float64) int32 {
	if !w.undecorated() || w.csd || w.popover || w.state&(stateMaximized|stateFullscreen) != 0 ||
		!gtkWindowGetResizable(w.win) {
		return -1
	}
	page := w.contentWidget()
	width, height := float64(gtkWidgetGetWidth(page)), float64(gtkWidgetGetHeight(page))
	var origin graphenePoint
	gtkWidgetComputePoint(page, w.win, &graphenePoint{}, &origin)
	atTop := origin.Y == 0 // no menu bar above the page
	top, bottom := atTop && y < resizeInset, y >= height-resizeInset
	left, right := x < resizeInset, x >= width-resizeInset
	if !top && !bottom && !left && !right {
		return -1
	}
	// Near a corner, the edges resize the corner.
	top = top || (left || right) && atTop && y < resizeCorner
	bottom = bottom || (left || right) && y >= height-resizeCorner
	left = left || (top || bottom) && x < resizeCorner
	right = right || (top || bottom) && x >= width-resizeCorner
	var edge int32
	switch {
	case top && left:
		edge = 0
	case top && right:
		edge = 2
	case bottom && left:
		edge = 5
	case bottom && right:
		edge = 7
	case top:
		edge = 1
	case bottom:
		edge = 6
	case left:
		edge = 3
	default:
		edge = 4
	}
	// Tiled windows resize at the edges the window manager allows, as
	// with GTK's own decorations.
	const resizable = stateTopResizable | stateRightResizable | stateBottomResizable | stateLeftResizable
	if need := resizeEdges[edge].states; w.state&resizable != 0 && w.state&need != need ||
		w.state&resizable == 0 && w.state&stateTiled != 0 {
		return -1
	}
	return edge
}

// edgeTakesPointer reports whether a pointer move at a frameless window's
// edge belongs to the window manager's resize rather than the page.
//
// It does while no button is held, so that the edge cursor shows and a
// press there resizes the window. While a button is held, the press began
// on the page and owns the pointer: its moves must reach the page even at
// the very edge, or a slider dragged to a border freezes before its end.
// GDK's state mask holds the buttons in bits 8 to 12 (GDK_BUTTON1_MASK
// on).
func edgeTakesPointer(edge int32, state uint32) bool {
	if edge < 0 {
		return false
	}
	const buttons = 1<<8 | 1<<9 | 1<<10 | 1<<11 | 1<<12
	return state&buttons == 0
}

// showResizeCursor shows the cursor of a resize edge over the page, or
// the page's own cursor again for -1.
func (w *window) showResizeCursor(edge int32) {
	c := &w.cursor
	if edge < 0 && !c.on {
		return
	}
	page := w.contentWidget()
	current := gtkWidgetGetCursor(page)
	if edge < 0 {
		if c.on && current == c.shown {
			gtkWidgetSetCursor(page, c.saved)
		}
		w.releaseCursor()
		return
	}
	if !c.on || current != c.shown {
		// The pointer comes onto an edge, or WebKit changed the cursor.
		w.releaseCursor()
		if current != 0 {
			gObjectRef(current)
		}
		c.on, c.edge, c.saved = true, -1, current
	}
	if c.edge != edge {
		cursor := gdkCursorNewFromName(cs(resizeEdges[edge].cursor), 0)
		gtkWidgetSetCursor(page, cursor)
		if cursor != 0 {
			gObjectUnref(cursor) // the widget holds it
		}
		c.edge, c.shown = edge, cursor
	}
}

// pointerCrossed shows the cursor of the resize edge of a frameless window
// the pointer enters its content on, at x, y in the widget of the motion
// controller that saw it enter, or the content's own cursor again as it
// leaves (entered false), on an edge or not. The cursor follows the
// pointer's motion over the edges (edgeEvent), but a compositor need send
// no motion with the pointer's enter or leave: KWin sends none until the
// pointer moves again, which left the arrow on an edge the pointer came
// onto, and the resize cursor of the edge it left by on the page as it
// came back. Grabs' crossings count too: the edge under the pointer once
// one ends is where it is.
func (w *window) pointerCrossed(controller ptr, entered bool, x, y float64) {
	if w.host != nil || !w.undecorated() {
		return
	}
	edge := int32(-1)
	if entered {
		page := w.contentWidget()
		if widget := gtkEventControllerGetWidget(controller); widget != 0 && widget != page {
			var out graphenePoint
			if gtkWidgetComputePoint(widget, page, &graphenePoint{float32(x), float32(y)}, &out) {
				x, y = float64(out.X), float64(out.Y)
			}
		}
		edge = w.resizeEdge(x, y)
	}
	w.showResizeCursor(edge)
}

// releaseCursor forgets the page's cursor kept to restore.
func (w *window) releaseCursor() {
	if w.cursor.saved != 0 {
		gObjectUnref(w.cursor.saved)
	}
	w.cursor.on, w.cursor.edge, w.cursor.shown, w.cursor.saved = false, -1, 0, 0
}

// hiddenTitleBar reports a TitleBarStyle that hides the title bar (not a
// frameless window's, which has no buttons either).
func (w *window) hiddenTitleBar() bool {
	o := w.opts
	return !o.Frameless && (o.TitleBarStyle == "hidden" || o.TitleBarStyle == "hiddenInset")
}

// undecorated reports a window without the window manager's decorations,
// whose page's outer pixels resize it unless GTK decorates it (useCSD).
func (w *window) undecorated() bool { return w.opts.Frameless || w.hiddenTitleBar() }

// useCSD reports whether GTK decorates an undecorated window itself, as it
// does the windows of GNOME's apps: its client-side decorations, with an
// empty title bar, draw the shadow and the border around the page, and
// resize the window at its edges, where they are. That is on Wayland,
// whose compositors leave windows that decorate themselves without either.
// GTK sizes the window without them, so that the page keeps the size asked
// for, and drops them while the window is maximized or in full screen.
//
// Not decorated:
//   - Windows without a shadow (DisableShadow), as before.
//   - Transparent windows: the decorations would outline the window's
//     rectangle around a page that shows its own shape.
//   - Flyouts and panels: popovers take no decorations, a panel on Wayland
//     is a layer surface, which the compositor sizes and puts without
//     them, and both have a look of their own (Flyout.Shadow).
//   - Overlays on a layer surface (initOverlay), which the compositor puts
//     without them too, and resizes through no edges of GTK's: the page's
//     edges resize them (moveLayer).
//   - A hidden title bar where the compositor prefers server-side
//     decorations (Hyprland, Sway, xfwl4, labwc): it keeps what the
//     compositor draws, decided before GTK's first window hears whether
//     the compositor tiles or stacks windows (compositorTiles).
//   - X11, where Mutter puts its shadow around opaque undecorated windows
//     as it composites, and where a window that decorates itself has its
//     shadow inside its X window, which Bounds, SetBounds and the frame
//     extents of the window manager (frameExtents) do not count.
func (w *window) useCSD() bool {
	o := w.opts
	return !w.b.onX11 && o.HasShadow && !o.Transparent && o.Flyout == nil && !o.Panel && !w.layer &&
		!(w.hiddenTitleBar() && w.b.prefersServerDecorations())
}

// decorate has GTK decorate the window itself, before it is realized, with
// a title bar that never shows: GtkWindow lays out and draws no title bar
// that is not visible, and keeps its decorations. GTK 4 then tells a
// Wayland compositor that speaks org_kde_kwin_server_decoration that the
// window decorates itself.
func (w *window) decorate() {
	bar := gtkBoxNew(0, 0)
	gtkWidgetSetVisible(bar, false)
	gtkWindowSetTitlebar(w.win, bar)
	w.csd = true
}

// The shadow comes with the window (useCSD): GTK styles the decorations
// of a window that shows once, so that a style taking them away later
// changes nothing until the window is hidden and shown again, and then
// leaves the page smaller.
func (w *window) SetHasShadow(bool) {}

// HasShadow reports whether the window manager decorates the window, or GTK
// draws a shadow around it.
func (w *window) HasShadow() bool { return !w.undecorated() || w.csd }

func (w *window) TitleBarDoubleClicked() {
	if w.IsMaximized() {
		w.Unmaximize()
	} else if w.IsMaximizable() {
		w.Maximize()
	}
}

func (w *window) Close() {
	if w.host != nil {
		w.closeWebView()
		return
	}
	if w.closed {
		return
	}
	if s := w.surface; s != nil && s.drawing() {
		// The surface is drawing a frame of the window: destroy it after,
		// before the next events (G_PRIORITY_HIGH).
		gIdleAddFull(-100, cbCloseLater, ptr(w.id), 0)
		return
	}
	if w.popover {
		w.closePopover()
		return
	}
	gtkWindowDestroy(w.win)
}

// pressed takes note of a button press on the window's content, at x, y in
// its surface, for StartDrag and context menus.
func (w *window) pressed(event ptr, x, y float64) {
	w.layerPressed()
	w.altAlone = false
	w.press.time = gdkEventGetTime(event)
	w.press.button = gdkButtonEventGetButton(event)
	w.press.device = gdkEventGetDevice(event)
	w.press.x, w.press.y = x, y
	w.press.hasPressed = true
	w.endLayerMove()
	if w.layer && w.b != nil {
		w.b.ensureRelPointer(w.press.device)
	}
	w.forgetPress()
	w.press.event = gdkEventRef(event)
}

// surfacePoint returns where an event is in its surface.
func surfacePoint(event ptr) (x, y float64) {
	if gdkEventGetPosition(event, &x, &y) && !math.IsNaN(x) && !math.IsNaN(y) {
		return x, y
	}
	// GDK makes the wheel's clicks on X11 without a place: where the
	// pointer is (the seat's, the event's device being the mouse).
	x, y = 0, 0
	if surf := gdkEventGetSurface(event); surf != 0 {
		if p := gdkSeatGetPointer(gdkDisplayGetDefaultSeat(gdkSurfaceGetDisplay(surf))); p != 0 {
			gdkSurfaceGetDevicePosition(surf, p, &x, &y, nil)
		}
	}
	return x, y
}

// toWidget converts a point of the surface a widget is in to the widget's
// coordinates.
func (w *window) toWidget(widget ptr, x, y float64) (float64, float64) {
	n := gtkWidgetGetNative(widget)
	if n == 0 {
		return x, y
	}
	var tx, ty float64
	gtkNativeGetSurfaceTransform(n, &tx, &ty)
	var out graphenePoint
	if !gtkWidgetComputePoint(n, widget, &graphenePoint{float32(x - tx), float32(y - ty)}, &out) {
		return x, y
	}
	return float64(out.X), float64(out.Y)
}

// GDK 4's event types.
const (
	gdkMotionNotify  = 1
	gdkButtonPress   = 2
	gdkButtonRelease = 3
	gdkKeyPress      = 4
	gdkKeyRelease    = 5
	gdkEnterNotify   = 6
	gdkLeaveNotify   = 7
	gdkDragEnter     = 11
	gdkDragLeave     = 12
	gdkDragMotion    = 13
	gdkDropStart     = 14
	gdkScroll        = 15
	gdkGrabBroken    = 16
	gdkTouchBegin    = 17
	gdkTouchUpdate   = 18
	gdkTouchEnd      = 19
	gdkTouchCancel   = 20
	gdkTouchpadPinch = 22
)

// webEvent sees the events of a window's web view before WebKit, in the
// capture phase: presses, which StartDrag and context menus take, and
// which the edges of a frameless window take to resize it, the pointer's
// motion over those edges, and the files dragged over the page, which
// DroppedFiles returns once they drop. It reports whether it took the
// event from WebKit.
func (w *window) webEvent(event ptr) bool {
	typ := gdkEventGetEventType(event)
	switch typ {
	case gdkDragEnter, gdkDragMotion:
		w.readDraggedFiles(gdkDNDEventGetDrop(event))
		return false
	case gdkDropStart:
		w.dropped, w.dragged = w.dragged, nil
		return false
	case gdkButtonPress, gdkMotionNotify:
		return w.edgeEvent(event, typ)
	case gdkButtonRelease:
		return w.edgeRelease(event)
	case gdkGrabBroken:
		w.dragPending = false
		w.endLayerMove()
		return false
	}
	return false
}

// edgeRelease finishes an active layer move or resize when button 1 goes up,
// reporting whether the release belongs to an edge resize whose press
// edgeEvent took from the content.
func (w *window) edgeRelease(event ptr) bool {
	if w.host != nil || gdkButtonEventGetButton(event) != 1 {
		return false
	}
	w.dragPending = false
	if w.layerMove == nil {
		return false
	}
	resizing := w.layerMove.edge >= 0
	w.endLayerMove()
	return resizing
}

// edgeEvent sees a press or the pointer's motion over the window's content
// (typ gdkButtonPress or gdkMotionNotify), before the page or the surface:
// it takes note of presses, which StartDrag and context menus take, and
// the edges of a frameless window take them to resize it, showing their
// cursor as the pointer moves over them. It reports whether it took the
// event.
func (w *window) edgeEvent(event ptr, typ int32) bool {
	sx, sy := surfacePoint(event)
	if w.host != nil {
		if typ == gdkButtonPress {
			hx, hy := w.host.toWidget(w.host.contentWidget(), sx, sy)
			w.webViewPressed(hx, hy, gdkButtonEventGetButton(event), gdkMods(gdkEventGetModifierState(event)))
			// A web view's page drags the window it is in (StartDrag).
			w.top().pressed(event, sx, sy)
		}
		return false
	}
	px, py := w.toWidget(w.contentWidget(), sx, sy)
	if typ == gdkMotionNotify {
		state := gdkEventGetModifierState(event)
		if w.layerMove != nil && w.moveLayer(sx, sy, state) {
			return true
		}
		if w.checkDragStart(sx, sy, state) {
			return true
		}
		// The edges resize the window while no button is held; while one
		// is, the press began on the page and owns the pointer, whose
		// moves must reach the page even at the very edge (edgeTakesPointer).
		edge := int32(-1)
		if w.undecorated() {
			if e := w.resizeEdge(px, py); edgeTakesPointer(e, state) {
				edge = e
				w.showResizeCursor(e)
			} else {
				w.showResizeCursor(-1)
			}
		}
		return edge >= 0
	}
	w.pressed(event, sx, sy)
	if edge := w.resizeEdge(px, py); edge >= 0 {
		switch {
		case w.press.button != 1:
		case w.layer:
			// As a move: the compositor resizes toplevels only.
			w.startLayerMove(edge, sx, sy)
		default:
			if s := w.gdkSurface(); s != 0 {
				gdkToplevelBeginResize(s, edge, w.press.device, int32(w.press.button), sx, sy, w.press.time)
			}
		}
		return true // the edges are not the content's
	}
	return false
}

// readDraggedFiles reads the paths of the files dragged over the page from
// the drop, once for each drag: WebKit takes the drop itself.
func (w *window) readDraggedFiles(drop ptr) {
	if drop == 0 || drop == w.draggedDrop {
		return
	}
	if w.draggedDrop != 0 {
		gObjectUnref(w.draggedDrop)
	}
	w.draggedDrop = gObjectRef(drop)
	w.dragged = nil
	// A drag of the app's that native UI didn't begin is a page's, maybe an
	// iframe's, which can name any file.
	if drag := gdkDropGetDrag(drop); drag != 0 && dragSources[drag] == nil {
		return
	}
	if !gdkContentFormatsContainMimeType(gdkDropGetFormats(drop), cs("text/uri-list")) {
		return
	}
	readDrop(drop, "text/uri-list", func(data []byte) {
		if !w.closed && w.draggedDrop == drop {
			w.dragged = uriListPaths(data)
		}
	})
}

// Signal handlers of windows. data carries the window id.
var (
	cbCloseRequest, cbDestroy, cbActive, cbSurfaceLayout, cbToplevelState ptr
	cbComputeSize, cbDecorationLayout, cbCloseLater, cbWebEvent           ptr
	cbWindowRealize, cbWindowMap, cbSurfaceScale, cbScaleZoom             ptr
)

func field[T any](p ptr, offset uintptr) T { return *at[T](p, offset) }

// at returns a pointer to the T at offset of the memory of p.
func at[T any](p ptr, offset uintptr) *T {
	return (*T)(unsafe.Add(*(*unsafe.Pointer)(unsafe.Pointer(&p)), offset))
}

func initWindowCallbacks() {
	initGTK4Callbacks()
	initWebCallbacks()
	unboundSizes()
	b := func() *Backend { return theBackend }
	cbCloseRequest = purego.NewCallback(func(win, data ptr) bool {
		if w := b().window(data); w != nil {
			return !w.h.ShouldClose()
		}
		return false
	})
	cbDestroy = purego.NewCallback(func(widget, data ptr) {
		if w := b().window(data); w != nil {
			w.cleanup()
			w.h.Closed()
		}
	})
	cbWindowRealize = purego.NewCallback(func(widget, data ptr) {
		w := b().window(data)
		if w == nil {
			return
		}
		if s := w.gdkSurface(); s != 0 && !w.popover {
			connectAfter(s, "layout", cbSurfaceLayout, data)
			connect(s, "notify::state", cbToplevelState, data)
			connectAfter(s, "compute-size", cbComputeSize, data)
			w.watchCapabilities(s)
		}
		if s := w.gdkSurface(); s != 0 && (w.surface != nil || w.web != 0) {
			connect(s, "notify::scale", cbSurfaceScale, data)
		}
		if w.untitled {
			w.untitled = false
			if t := w.titleBox(); t != 0 && gtkWidgetGetVisible(t) {
				var minimum, natural int32
				gtkWidgetMeasure(t, 1, -1, &minimum, &natural, nil, nil) // GTK_ORIENTATION_VERTICAL
				w.height += natural
				gtkWindowSetDefaultSize(w.win, w.width, w.height)
			}
		}
		w.insetsChanged() // the title bar GTK just made
		w.applyX11Hints(false)
		if w.icon != nil || w.b.dockIcon != nil {
			w.applyIcon()
		}
		if w.shapesInput() {
			w.applyInputShape()
		}
	})
	cbSurfaceScale = purego.NewCallback(func(surface, pspec, data ptr) {
		w := b().window(data)
		if w == nil || w.closed {
			return
		}
		if w.surface != nil {
			w.surface.scaleChanged()
			for _, v := range w.webViews {
				v.nudgeZoom()
			}
			return
		}
		w.nudgeZoom()
	})
	// cbScaleZoom restores the zoom nudgeZoom changed once the page has
	// painted at it, unless the zoom moved on in the meantime.
	cbScaleZoom = purego.NewCallback(func(data ptr) int32 {
		if w := b().window(data); w != nil && !w.closed && w.web != 0 && w.scaleZoom != 0 {
			if webkitWebViewGetZoomLevel(w.web) == w.scaleZoom*1.001 {
				webkitWebViewSetZoomLevel(w.web, w.scaleZoom)
			}
			w.scaleZoom = 0
		}
		return 0 // G_SOURCE_REMOVE
	})
	cbWindowMap = purego.NewCallback(func(widget, data ptr) {
		w := b().window(data)
		if w == nil {
			return
		}
		if id := w.xid(); id != 0 && !w.popover {
			w.x11Mapped(id)
		}
		if w.shapesInput() {
			w.applyInputShape()
		}
	})
	cbSurfaceLayout = purego.NewCallback(func(surface ptr, width, height int32, data ptr) {
		if w := b().window(data); w != nil {
			// GDK set its size hints anew as it computed the size: the
			// maximum size goes back before the window manager resizes
			// the window again.
			w.keepX11SizeHints()
			w.laidOut()
		}
	})
	cbComputeSize = purego.NewCallback(func(toplevel, size, data ptr) {
		if w := b().window(data); w != nil {
			w.computeSize(size)
		}
	})
	cbToplevelState = purego.NewCallback(func(toplevel, pspec, data ptr) {
		if w := b().window(data); w != nil {
			w.stateChanged(gdkToplevelGetState(toplevel))
		}
	})
	cbActive = purego.NewCallback(func(win, pspec, data ptr) {
		w := b().window(data)
		if w == nil || !w.takesKeyboard() {
			return
		}
		if gtkWindowIsActive(w.win) {
			// The keyboard stays with a flyout's popover that has it:
			// on X11 its grab takes X's focus from the window and gives
			// it back, which GDK tells as the window active again.
			if w.flyoutHasKeyboard() {
				return
			}
			w.h.Focused()
			return
		}
		w.altAlone = false
		w.layerBlurred()
		w.h.Blurred()
		if w.trayFlyout() && w.flyout.Focusable && w.modalChild() == nil {
			w.dismissFlyout(false)
		}
	})
	cbCloseLater = purego.NewCallback(func(data ptr) int32 {
		if w := b().window(data); w != nil {
			w.Close()
		}
		return 0 // G_SOURCE_REMOVE
	})
	// The desktop's button layout changed: every window's title buttons
	// follow it.
	cbDecorationLayout = purego.NewCallback(func(settings, pspec, data ptr) {
		for _, w := range b().windows {
			if w.controls != nil && !w.closed {
				w.layoutControls()
			}
		}
		// Theme.WindowButtons too.
		theBackend.h.ThemeChanged()
	})
	cbWebEvent = purego.NewCallback(func(controller, event, data ptr) bool {
		if w := b().window(data); w != nil {
			return w.webEvent(event)
		}
		return false
	})
}

// laidOut takes the size GTK gave the window as its surface's layout
// changed: the size it was asked for once it has it.
func (w *window) laidOut() {
	if w.relayout {
		// The first layout took the size the window showed at, which GTK
		// keeps as its default size: the bounds asked for since, again.
		w.relayout = false
		if r := w.requested; r != nil && gtkWidgetGetWidth(w.win) > 0 {
			again, inside := *r, w.requestInside
			w.requested = nil
			w.setBounds(again, inside)
		}
	}
	width, height := gtkWidgetGetWidth(w.win), gtkWidgetGetHeight(w.win)
	resized := width != w.width || height != w.height
	w.width, w.height = width, height
	if r := w.requested; r != nil {
		f := w.requestFrame
		rw, rh := int32(r.Width)-f.left-f.right, int32(r.Height)-f.top-f.bottom
		switch {
		case width == rw && height == rh:
			switch {
			case !w.b.onX11 || w.atRequested():
				w.requested = nil
			case w.placedByWM():
				w.requested = nil
				w.xMoved()
			}
		case width == w.previous[0] && height == w.previous[1]:
			// A layout from before the window manager took the request.
		case len(w.asked) > 1 && slices.Contains(w.asked[:len(w.asked)-1], [2]int32{width, height}):
			// A size asked for before the last, which GTK keeps as its
			// default size as it lays the window out: the last again.
			gtkWindowSetDefaultSize(w.win, rw, rh)
		default:
			w.requested = nil // the window manager, or the user, chose it
		}
	}
	if w.shapesInput() || w.csd {
		w.applyInputShape()
	}
	if resized {
		w.h.Resized()
	}
}

// atRequested reports whether the window is where it was asked to be on
// X11, its frame around it.
func (w *window) atRequested() bool {
	r := w.requested
	if r == nil {
		return true
	}
	id := w.xid()
	if id == 0 {
		return false
	}
	x, y, ok := xOrigin(id)
	f := w.frameExtents()
	return ok && x-f.left == int32(r.X) && y-f.top == int32(r.Y)
}

// shownElsewhere takes the window manager's placing at x, y (its client's
// origin) of a window shown again elsewhere than it was: the window is
// asked once to move back, a move the window manager takes from a mapped
// window. Until the window gets there, places the window manager gave it
// before are its placing still; a place it never had is the user's, and
// Bounds tells where the window is rather than where it never got.
func (w *window) shownElsewhere(x, y int32) {
	at := [2]int32{x, y}
	switch {
	case !w.movedAgain:
		w.movedAgain = true
		w.placedAt = append(w.placedAt[:0], at)
		if id := w.xid(); id != 0 {
			xMove(id, int32(w.requested.X), int32(w.requested.Y))
		}
	case slices.Contains(w.placedAt, at):
	case len(w.placedAt) < 2:
		w.placedAt = append(w.placedAt, at)
	default:
		w.requested, w.placeAgain = nil, false
	}
}

// askMove asks X to move the window to (x, y) for the bounds requested
// holds, and notes the request's serial (see moveSerial).
func (w *window) askMove(id uint64, x, y int32) {
	w.moveSerial, w.answered = xMove(id, x, y), false
}

// placedByWM reports whether the window manager placed a window that has
// the size SetBounds asked for where it is, elsewhere than asked: it
// answered the move, and a window manager that takes the move takes it
// at the latest with the size, which X asks it for after the move.
// Bounds then tells where the window is, as GTK 3 and Chromium take the
// window manager's configure notify for the window's bounds.
func (w *window) placedByWM() bool {
	return w.b.onX11 && w.answered && !w.placeAgain
}

// xConfigured takes an X11 configure notify of the window, the window
// manager's own (synthetic) once it framed and moved the window, or a
// change of its frame; serial is the notify's, 0 for a frame's change.
func (w *window) xConfigured(synthetic bool, serial uint64) {
	if synthetic {
		w.framed = true
	}
	if serial != 0 && w.moveSerial != 0 && serial >= w.moveSerial {
		w.answered = true
	}
	if r := w.requested; r != nil {
		f := w.frameExtents()
		if old := w.requestFrame; f != old {
			// The window manager framed the window otherwise than
			// expected as it placed it. It positions the frame, so the
			// bounds grow with the frame around the size asked for
			// inside it, or the window is asked for the size inside the
			// frame again.
			if w.requestInside {
				r.Width += int(f.left + f.right - old.left - old.right)
				r.Height += int(f.top + f.bottom - old.top - old.bottom)
				w.requestFrame = f
			} else {
				rw, rh := w.constrain(int32(r.Width)-f.left-f.right, int32(r.Height)-f.top-f.bottom)
				r.Width, r.Height = int(rw+f.left+f.right), int(rh+f.top+f.bottom)
				w.requestFrame, w.previous = f, [2]int32{w.width, w.height}
				gtkWindowSetDefaultSize(w.win, rw, rh)
			}
		}
		rw, rh := w.size()
		switch at := w.atRequested(); {
		case at && w.width == rw && w.height == rh:
			w.requested = nil
		case at:
			w.placeAgain = false
		case synthetic && w.placeAgain:
			if id := w.xid(); id != 0 {
				if x, y, ok := xOrigin(id); ok {
					w.shownElsewhere(x, y)
				}
			}
		case w.width == rw && w.height == rh && w.placedByWM():
			// Moved alone: a size GTK lays the window out at comes in
			// laidOut.
			w.requested = nil
		}
	}
	if w.requested != nil {
		return
	}
	w.xMoved()
}

// xMoved takes where X has the window, which no request holds: a move
// tells it.
func (w *window) xMoved() {
	b := w.Bounds()
	if int32(b.X) != w.x || int32(b.Y) != w.y {
		w.x, w.y = int32(b.X), int32(b.Y)
		w.h.Moved()
	}
}

// stateChanged takes the window's new GdkToplevelState.
func (w *window) stateChanged(state uint32) {
	// gtk4-layer-shell (1.1 and later) tells GTK that every layer surface
	// is full screen. Panels and overlays never are: their bounds are
	// their normal bounds, which StateKey saves.
	if w.layer {
		state &^= stateFullscreen
	}
	changed := state ^ w.state
	w.state = state
	if changed&stateIconified != 0 {
		if state&stateIconified != 0 {
			w.h.Minimized()
		} else {
			w.h.Restored()
		}
	}
	if changed&(stateIconified|gdkStateSuspended) != 0 {
		// Nothing of a minimized or suspended window shows
		// (Surface.Occluded).
		if s := w.surface; s != nil {
			kind := platform.SurfaceShown
			if state&(stateIconified|gdkStateSuspended) != 0 {
				kind = platform.SurfaceHidden
			}
			s.send(platform.SurfaceEvent{Kind: kind})
		}
	}
	if changed&stateMaximized != 0 {
		if state&stateMaximized != 0 {
			w.h.Maximized()
		} else {
			w.h.Unmaximized()
		}
	}
	if changed&stateFullscreen != 0 {
		if state&stateFullscreen != 0 {
			w.h.EnteredFullScreen()
		} else {
			w.h.LeftFullScreen()
		}
		if w.menubar != 0 {
			gtkWidgetSetVisible(w.menubar, !w.menuHides())
		}
		if w.controls != nil {
			w.fullScreenChanged()
		}
	}
}
