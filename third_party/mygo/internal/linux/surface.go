//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"image"
	"log"
	"math"
	"sync"
	"unicode/utf8"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/platform"
)

// The surface of a window that shows content MyGo draws itself is a
// widget of MyGo's own type (MyGoWidget, a GtkWidget whose snapshot,
// size_allocate, contains and focus are this package's), in place of the
// web view. Each frame is a GdkTexture the widget's snapshot appends: a
// GdkMemoryTexture of the pixels drawn in memory (PresentPixels,
// PresentDamage), or a GdkDmabufTexture of the DMA-BUF a GPU renderer drew
// (PresentDMABUF), which GTK composites with its own renderer, or hands
// the compositor as a subsurface where it can: the widget is in a
// GtkGraphicsOffload. GTK says which pixels a frame changed from the
// texture's update region, which the damage of each frame sets.
//
// Frames come from a tick callback of the widget, in the update phase of
// GTK's frame clock, before it lays out and paints the window, as long as
// the content asks for them (RequestFrame): GTK paces its clock by the
// compositor's frame callbacks on Wayland and by the monitor's refresh
// elsewhere. A paint that finds no frame of the widget's size, as when
// the window is resized, draws one in the snapshot itself.
//
// GTK paints, and its frame clock ticks for, only a window that shows: the
// first frame of a window made hidden is drawn while it is hidden, from an
// idle callback (drawHidden), which makes it ready to show
// (OnReadyToShow).
//
// Input comes from event controllers: a GtkEventControllerLegacy takes the
// buttons, the motion, the wheel, the keys, the touches and the touchpad's
// pinches as GDK gives them; a GtkEventControllerMotion the pointer
// entering and leaving, and a GtkEventControllerFocus the keyboard's
// focus. Keys go through a GtkIMContext while a text input has the focus.

var (
	surfaceOnce sync.Once

	gTypeRegisterStaticSimple    func(parent ptr, name *byte, classSize uint32, classInit ptr, instanceSize uint32, instanceInit ptr, flags int32) ptr
	gTypeQuery                   func(t ptr, q *gTypeQueryInfo)
	gObjectNewWithProperties     func(t ptr, n uint32, names, values ptr) ptr
	gtkWidgetGetType             func() ptr
	gtkWidgetSetLayoutManager    func(w, lm ptr)
	gtkBinLayoutNew              func() ptr
	gtkSnapshotAppendTexture     func(s, texture ptr, r *grapheneRect)
	gtkSnapshotPushRoundedClip   func(s ptr, r *gskRoundedRect)
	gtkSnapshotPop               func(s ptr)
	gtkGraphicsOffloadNew        func(child ptr) ptr
	gtkGraphicsOffloadSetChild   func(o, child ptr)
	gtkIMMulticontextNew         func() ptr
	gtkIMContextSetClientWidget  func(im, w ptr)
	gtkIMContextFilterKeypress   func(im, event ptr) bool
	gtkIMContextFocusIn          func(im ptr)
	gtkIMContextFocusOut         func(im ptr)
	gtkIMContextReset            func(im ptr)
	gtkIMContextSetCursorLoc     func(im ptr, r *gdkRectangle)
	gtkIMContextGetPreedit       func(im ptr, str *ptr, attrs *ptr, cursor *int32)
	gdkTouchEventGetEmulating    func(e ptr) bool
	gdkDisplayGetDmabufFormats   func(d ptr) ptr
	gdkDmabufFormatsGetNFormats  func(f ptr) uintptr
	gdkDmabufFormatsGetFormat    func(f ptr, i uintptr, fourcc *uint32, modifier *uint64)
	gdkDmabufBuilderNew          func() ptr
	gdkDmabufBuilderSetDisplay   func(b, d ptr)
	gdkDmabufBuilderSetWidth     func(b ptr, v uint32)
	gdkDmabufBuilderSetHeight    func(b ptr, v uint32)
	gdkDmabufBuilderSetFourcc    func(b ptr, v uint32)
	gdkDmabufBuilderSetModifier  func(b ptr, v uint64)
	gdkDmabufBuilderSetPremult   func(b ptr, v bool)
	gdkDmabufBuilderSetNPlanes   func(b ptr, n uint32)
	gdkDmabufBuilderSetFD        func(b ptr, plane uint32, fd int32)
	gdkDmabufBuilderSetStride    func(b ptr, plane, stride uint32)
	gdkDmabufBuilderSetOffset    func(b ptr, plane, offset uint32)
	gdkDmabufBuilderSetUpdateTex func(b, t ptr)
	gdkDmabufBuilderSetUpdateReg func(b, region ptr)
	gdkDmabufBuilderBuild        func(b, destroy, data ptr, gerr *ptr) ptr
	// GdkMemoryTextureBuilder came in GTK 4.16: without, frames drawn in
	// memory change all of the widget.
	gdkMemoryBuilderNew          func() ptr
	gdkMemoryBuilderSetBytes     func(b, bytes ptr)
	gdkMemoryBuilderSetStride    func(b ptr, stride uintptr)
	gdkMemoryBuilderSetWidth     func(b ptr, v int32)
	gdkMemoryBuilderSetHeight    func(b ptr, v int32)
	gdkMemoryBuilderSetFormat    func(b ptr, format int32)
	gdkMemoryBuilderSetUpdateTex func(b, t ptr)
	gdkMemoryBuilderSetUpdateReg func(b, region ptr)
	gdkMemoryBuilderBuild        func(b ptr) ptr
	cairoRegionCreate            func() ptr
	cairoRegionCreateRectangle   func(r *gdkRectangle) ptr
	cairoRegionUnionRectangle    func(region ptr, r *gdkRectangle) int32
	cairoRegionDestroy           func(region ptr)

	// widgetType is MyGoWidget; parentSnapshot, parentSizeAllocate,
	// parentFocus and parentDispose are GtkWidget's own, which it chains
	// up to.
	widgetType                                                     ptr
	parentSnapshot, parentSizeAllocate, parentFocus, parentDispose ptr
	cbWidgetDispose                                                ptr

	cbWidgetClassInit, cbWidgetSnapshot, cbWidgetAllocate, cbWidgetContains   ptr
	cbWidgetFocus, cbSurfaceEvent, cbSurfaceEnter, cbSurfaceLeave             ptr
	cbSurfaceFocusIn, cbSurfaceFocusOut, cbSurfaceRealize                     ptr
	cbSurfaceUnrealize, cbSurfaceTick, cbDrawHidden, cbPlaceLater, cbIMCommit ptr
	cbIMPreedit, cbIMPreeditEnd, cbDMABUFRelease, cbDMABUFReleased            ptr
	cbFrameRelease                                                            ptr
	surfaceCursors                                                            = map[platform.Cursor]ptr{}
)

// gTypeQueryInfo is GTypeQuery.
type gTypeQueryInfo struct {
	typ                 ptr
	name                ptr
	classSize, instSize uint32
}

// gskRoundedRect is GskRoundedRect: its bounds, and the width and height
// of its corners from the top left clockwise.
type gskRoundedRect struct {
	bounds  grapheneRect
	corners [4][2]float32
}

// Offsets in GtkWidgetClass of the functions MyGoWidget overrides, the
// first of its GObjectClass.
const (
	classDispose      = 40
	classSizeAllocate = 200
	classFocus        = 256
	classSnapshot     = 320
	classContains     = 328
)

func loadSurface() {
	surfaceOnce.Do(func() {
		t, o := libGTK, libGObject
		mustBind(o, &gTypeRegisterStaticSimple, "g_type_register_static_simple")
		mustBind(o, &gTypeQuery, "g_type_query")
		mustBind(o, &gObjectNewWithProperties, "g_object_new_with_properties")
		mustBind(t, &gtkWidgetGetType, "gtk_widget_get_type")
		mustBind(t, &gtkWidgetSetLayoutManager, "gtk_widget_set_layout_manager")
		mustBind(t, &gtkBinLayoutNew, "gtk_bin_layout_new")
		mustBind(t, &gtkSnapshotAppendTexture, "gtk_snapshot_append_texture")
		mustBind(t, &gtkSnapshotPushRoundedClip, "gtk_snapshot_push_rounded_clip")
		mustBind(t, &gtkSnapshotPop, "gtk_snapshot_pop")
		mustBind(t, &gtkGraphicsOffloadNew, "gtk_graphics_offload_new")
		mustBind(t, &gtkGraphicsOffloadSetChild, "gtk_graphics_offload_set_child")
		mustBind(t, &gtkIMMulticontextNew, "gtk_im_multicontext_new")
		mustBind(t, &gtkIMContextSetClientWidget, "gtk_im_context_set_client_widget")
		mustBind(t, &gtkIMContextFilterKeypress, "gtk_im_context_filter_keypress")
		mustBind(t, &gtkIMContextFocusIn, "gtk_im_context_focus_in")
		mustBind(t, &gtkIMContextFocusOut, "gtk_im_context_focus_out")
		mustBind(t, &gtkIMContextReset, "gtk_im_context_reset")
		mustBind(t, &gtkIMContextSetCursorLoc, "gtk_im_context_set_cursor_location")
		mustBind(t, &gtkIMContextGetPreedit, "gtk_im_context_get_preedit_string")
		mustBind(t, &gdkTouchEventGetEmulating, "gdk_touch_event_get_emulating_pointer")
		mustBind(t, &gdkDisplayGetDmabufFormats, "gdk_display_get_dmabuf_formats")
		mustBind(t, &gdkDmabufFormatsGetNFormats, "gdk_dmabuf_formats_get_n_formats")
		mustBind(t, &gdkDmabufFormatsGetFormat, "gdk_dmabuf_formats_get_format")
		mustBind(t, &gdkDmabufBuilderNew, "gdk_dmabuf_texture_builder_new")
		mustBind(t, &gdkDmabufBuilderSetDisplay, "gdk_dmabuf_texture_builder_set_display")
		mustBind(t, &gdkDmabufBuilderSetWidth, "gdk_dmabuf_texture_builder_set_width")
		mustBind(t, &gdkDmabufBuilderSetHeight, "gdk_dmabuf_texture_builder_set_height")
		mustBind(t, &gdkDmabufBuilderSetFourcc, "gdk_dmabuf_texture_builder_set_fourcc")
		mustBind(t, &gdkDmabufBuilderSetModifier, "gdk_dmabuf_texture_builder_set_modifier")
		mustBind(t, &gdkDmabufBuilderSetPremult, "gdk_dmabuf_texture_builder_set_premultiplied")
		mustBind(t, &gdkDmabufBuilderSetNPlanes, "gdk_dmabuf_texture_builder_set_n_planes")
		mustBind(t, &gdkDmabufBuilderSetFD, "gdk_dmabuf_texture_builder_set_fd")
		mustBind(t, &gdkDmabufBuilderSetStride, "gdk_dmabuf_texture_builder_set_stride")
		mustBind(t, &gdkDmabufBuilderSetOffset, "gdk_dmabuf_texture_builder_set_offset")
		mustBind(t, &gdkDmabufBuilderSetUpdateTex, "gdk_dmabuf_texture_builder_set_update_texture")
		mustBind(t, &gdkDmabufBuilderSetUpdateReg, "gdk_dmabuf_texture_builder_set_update_region")
		mustBind(t, &gdkDmabufBuilderBuild, "gdk_dmabuf_texture_builder_build")
		if !bind(t, &gdkMemoryBuilderNew, "gdk_memory_texture_builder_new") ||
			!bind(t, &gdkMemoryBuilderSetBytes, "gdk_memory_texture_builder_set_bytes") ||
			!bind(t, &gdkMemoryBuilderSetStride, "gdk_memory_texture_builder_set_stride") ||
			!bind(t, &gdkMemoryBuilderSetWidth, "gdk_memory_texture_builder_set_width") ||
			!bind(t, &gdkMemoryBuilderSetHeight, "gdk_memory_texture_builder_set_height") ||
			!bind(t, &gdkMemoryBuilderSetFormat, "gdk_memory_texture_builder_set_format") ||
			!bind(t, &gdkMemoryBuilderSetUpdateTex, "gdk_memory_texture_builder_set_update_texture") ||
			!bind(t, &gdkMemoryBuilderSetUpdateReg, "gdk_memory_texture_builder_set_update_region") ||
			!bind(t, &gdkMemoryBuilderBuild, "gdk_memory_texture_builder_build") {
			gdkMemoryBuilderNew = nil
		}
		loadRegions()
		var q gTypeQueryInfo
		gTypeQuery(gtkWidgetGetType(), &q)
		widgetType = gTypeRegisterStaticSimple(gtkWidgetGetType(), cs("MyGoWidget"), q.classSize, cbWidgetClassInit, q.instSize, 0, 0)
		implementSurfaceAccess(widgetType)
	})
}

var regionsOnce sync.Once

// loadRegions binds cairo's regions, which GDK takes for input regions and
// textures' updates.
func loadRegions() {
	regionsOnce.Do(func() {
		c := libCairo
		mustBind(c, &cairoRegionCreate, "cairo_region_create")
		mustBind(c, &cairoRegionCreateRectangle, "cairo_region_create_rectangle")
		mustBind(c, &cairoRegionUnionRectangle, "cairo_region_union_rectangle")
		mustBind(c, &cairoRegionDestroy, "cairo_region_destroy")
	})
}

// newWidget returns a new MyGoWidget, which the surface and the clips of
// web views (webview.go) are.
func newWidget() ptr {
	loadSurface()
	return gObjectRefSink(gObjectNewWithProperties(widgetType, 0, 0, 0))
}

type surface struct {
	clientComposition platform.InputComposition
	w                 *window
	area              ptr // the MyGoWidget
	offload           ptr // the GtkGraphicsOffload holding it, until web views come
	im                ptr // GtkIMContext
	cursor            platform.Cursor
	gesture           scrollGesture
	// kinetic is the coasting after the fingers left a touchpad on
	// Wayland, which scrolls as coastEvent does where it lifted.
	kinetic    kinetic
	coastEvent platform.SurfaceEvent
	// texture is the frame the widget shows, width×height device pixels,
	// and opaque that its pixels have no alpha.
	primaryBoard, primaryOffer ptr    // our last PRIMARY provider, held to check ownership
	primaryText                string // the text offered by primaryOffer
	texture                    ptr
	width, height              int
	// tick is the tick callback drawing frames, while one is asked for
	// (RequestFrame); again tells that another was asked for while it drew
	// one, ticking that it draws one, and snapshotting that the snapshot
	// does.
	tick                            uint32
	again, ticking, snapshotting    bool
	allocatedWidth, allocatedHeight int32
	// drawn tells that the content's first frame reached the surface
	// (FirstFrame), and hiddenFrame that the first frame of a window
	// hidden, which GTK never paints, waits for its idle callback
	// (drawHidden).
	drawn, hiddenFrame bool
	// placeLater tells that the web views move once GTK painted, as a
	// frame drawn in the snapshot placed them (PlaceWebViews).
	placeLater bool
	// frames holds the buffers of the frames drawn in memory GTK shows.
	frames *framePool
	// failed tells that a DMA-BUF could not be shown, which is logged once.
	failed bool

	// held are the keys the content got pressed and not yet released,
	// whose releases the input method may take (keyEvent).
	held platform.HeldKeys
	// pressing is the key press the content handles now, which Tab into a
	// web view hands the page (TabInto).
	pressing ptr
	// pinch is the scale of the touchpad's pinch in progress at its last
	// event, from 1 as it began.
	pinch float64
	// touch follows the fingers on the area; touched tells that GDK
	// gave it touches, which the mouse GTK made of them must not repeat.
	touch   platform.TouchGesture
	touched bool
	// points numbers the fingers, for the views that follow each.
	points touchPoints

	focused   bool // the focus controller has entered the area
	textInput bool
	// imFocusIn 记录 GTK IM context 是否已实际收到 FocusIn（区别于 imFocused 的期望态）。
	imFocusIn bool
	caret     platform.RectF
	input     platform.TextInputState
	// down are the keys held, which tell a press's auto-repeat.
	down keysDown
	// lastPointer is the last press of the first button, or the motion
	// while it is held, which a data drag starts from (StartDataDrag).
	lastPointer  ptr
	clicks       platform.ClickCounter
	dragSource   ptr
	dragRequest  *platform.DragRequest
	dragError    error
	dragCanceled bool
	dragEscaped  bool
	dropTarget   ptr
	dataDrop     *gtkDataDrop
	// layers is the overlay of the area over web, the GtkFixed of the
	// web views under it, and placed where the content shows them
	// (webview.go), once the window has some.
	layers, web ptr
	placed      []platform.WebViewPlacement
	// access is what assistive technology sees of the content, from the
	// first time it asks (surface_access.go).
	access *accessTree

	// capture gives the content every key pressed first (CaptureKeys).
	capture bool
}

func (w *window) createSurface() {
	loadSurface()
	data := ptr(w.id)
	s := &surface{w: w}
	s.im = gtkIMMulticontextNew()
	s.area = newWidget()
	gtkWidgetSetFocusable(s.area, true)
	s.offload = gtkGraphicsOffloadNew(s.area)
	gObjectUnref(s.area) // the offload holds it
	legacy := gtkEventControllerLegacyNew()
	connect(legacy, "event", cbSurfaceEvent, data)
	gtkWidgetAddController(s.area, legacy)
	motion := gtkEventControllerMotionNew()
	connect(motion, "enter", cbSurfaceEnter, data)
	connect(motion, "leave", cbSurfaceLeave, data)
	gtkWidgetAddController(s.area, motion)
	focus := gtkEventControllerFocusNew()
	connect(focus, "enter", cbSurfaceFocusIn, data)
	connect(focus, "leave", cbSurfaceFocusOut, data)
	gtkWidgetAddController(s.area, focus)
	connect(s.area, "realize", cbSurfaceRealize, data)
	connect(s.area, "unrealize", cbSurfaceUnrealize, data)
	connect(s.im, "commit", cbIMCommit, data)
	connect(s.im, "preedit-changed", cbIMPreedit, data)
	connect(s.im, "preedit-end", cbIMPreeditEnd, data)
	s.connectSystem(data)
	w.surface = s
}

// contentWidget returns the widget showing the window's content: the web
// view or the surface, in the overlay over its web views once it has
// some.
func (w *window) contentWidget() ptr {
	if s := w.surface; s != nil {
		switch {
		case s.layers != 0:
			return s.layers
		case s.offload != 0:
			return s.offload
		}
		return s.area
	}
	return w.web
}

func (s *surface) destroy() {
	s.clearPrimarySelection()
	s.cancelPendingDrop()
	s.CancelDataDrag()
	s.setLastPointer(0)
	gtkIMContextSetClientWidget(s.im, 0)
	gObjectUnref(s.im)
	s.im = 0
	if s.texture != 0 {
		gObjectUnref(s.texture)
		s.texture = 0
	}
	if s.frames != nil {
		s.frames.close()
	}
}

// setLastPointer keeps event, a reference of it, as the last press or
// motion of the first button, 0 for none.
func (s *surface) setLastPointer(event ptr) {
	if s.lastPointer != 0 {
		gdkEventUnref(s.lastPointer)
	}
	s.lastPointer = 0
	if event != 0 {
		s.lastPointer = gdkEventRef(event)
	}
}

// Surface returns the surface of a window created with
// WindowOptions.Surface.
func (w *window) Surface() platform.Surface {
	if w.surface == nil {
		return nil
	}
	return w.surface
}

// Native gives the surface's widget, and the surface as the presenter of
// DMA-BUFs: the formats it shows are asked for only by a renderer that
// draws into them, as GDK learns them by loading OpenGL and Vulkan, which
// an app drawing on the CPU has no need of. A renderer finding none draws
// in memory.
func (s *surface) Native() platform.SurfaceNative {
	return platform.SurfaceNative{Widget: s.area, DMABUF: s}
}

func (s *surface) Size() (float64, float64, float64) {
	w, h := gtkWidgetGetWidth(s.area), gtkWidgetGetHeight(s.area)
	switch {
	case w != 0 || h != 0:
	case gtkWidgetGetMapped(s.area) && (s.allocatedWidth != 0 || s.allocatedHeight != 0):
		// Moved under the overlay of web views (makeLayers), until GTK
		// lays it out again: the size it had, which it gets back without
		// a resize to tell.
		w, h = s.allocatedWidth, s.allocatedHeight
	default:
		// Not laid out yet, as in a window hidden, or one that just
		// showed, which GTK 4 lays out at its next frame: the size it
		// shows at.
		ww, wh := s.w.size()
		in := s.w.contentInsets()
		w, h = max(ww-in.left-in.right, 0), max(wh-in.top-in.bottom, 0)
	}
	return float64(w), float64(h), s.scale()
}

// scale returns how many device pixels a DIP of the surface is, which GDK
// may tell in fractions.
func (s *surface) scale() float64 {
	if surf := widgetSurface(s.area); surf != 0 {
		if scale := gdkSurfaceGetScale(surf); scale > 0 {
			return scale
		}
	}
	return float64(max(gtkWidgetGetScaleFactor(s.area), 1))
}

// devicePixels returns the size of the frames the surface shows now, in
// device pixels, as package ui draws them.
func (s *surface) devicePixels() (int, int) {
	w, h, scale := s.Size()
	return platform.FramePixels(float32(w), float32(h), float32(scale))
}

func (s *surface) RequestFrame() {
	if s.w.closed {
		return
	}
	if !s.drawn && !s.hiddenFrame && !s.w.IsVisible() {
		s.hiddenFrame = true
		gIdleAddFull(0, cbDrawHidden, ptr(s.w.id), 0)
	}
	s.again = true
	if s.tick == 0 {
		s.tick = gtkWidgetAddTickCallback(s.area, cbSurfaceTick, ptr(s.w.id), 0)
	}
}

// FirstFrame tells that the content's first frame reached the surface
// (platform.FirstFrameSurface).
func (s *surface) FirstFrame() { s.drawn = true }

var (
	_ platform.FirstFrameSurface = (*surface)(nil)
	_ platform.DamageSurface     = (*surface)(nil)
	_ platform.OccludableSurface = (*surface)(nil)
	_ platform.WideGamutSurface  = (*surface)(nil)
	_ platform.DMABUFPresenter   = (*surface)(nil)
)

// drawHidden draws the content's first frame in a window hidden, which GTK
// neither paints nor ticks the frame clock of: the window is then ready to
// show, and shows the frame as it does. Realizing the window, without
// showing it, gives the surface its scale.
func (s *surface) drawHidden() {
	s.hiddenFrame = false
	if s.drawn || s.w.closed || s.w.IsVisible() {
		return
	}
	if !s.w.popover {
		gtkWidgetRealize(s.w.win)
	}
	s.again = false
	s.send(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	if !s.w.closed && !s.again && s.tick != 0 {
		gtkWidgetRemoveTickCallback(s.area, s.tick)
		s.tick = 0
	}
}

// drawing tells that the surface draws a frame: in its tick callback or
// its snapshot.
func (s *surface) drawing() bool { return s.ticking || s.snapshotting }

// allocated takes the size GTK gave the widget.
func (s *surface) allocated(width, height int32) {
	if width == s.allocatedWidth && height == s.allocatedHeight {
		return
	}
	s.allocatedWidth, s.allocatedHeight = width, height
	s.send(platform.SurfaceEvent{Kind: platform.SurfaceResize})
}

// scaleChanged takes a new scale of the window's surface.
func (s *surface) scaleChanged() {
	s.send(platform.SurfaceEvent{Kind: platform.SurfaceResize})
	gtkWidgetQueueDraw(s.area)
}

// snapshot appends the frame to the widget's snapshot: one drawn now, in
// the snapshot, when the last is of another size than the widget.
func (s *surface) snapshot(snap ptr) {
	if s.w.closed {
		return
	}
	scale := s.scale()
	if pw, ph := s.devicePixels(); (s.texture == 0 || s.width != pw || s.height != ph) && pw > 0 && ph > 0 && !s.drawing() {
		s.again, s.snapshotting = false, true
		s.send(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
		s.snapshotting = false
		if !s.w.closed && !s.again && s.tick != 0 {
			gtkWidgetRemoveTickCallback(s.area, s.tick)
			s.tick = 0
		}
	}
	if s.texture == 0 {
		return
	}
	r := grapheneRect{Width: float32(float64(s.width) / scale), Height: float32(float64(s.height) / scale)}
	r.X, r.Y = s.pixelGridOffset(scale)
	gtkSnapshotAppendTexture(snap, s.texture, &r)
}

// pixelGridOffset returns how far to move the frame, within half a
// device pixel, for its pixels to land on the surface's: at a fractional
// scale the widget's origin can fall between them, as it does under the
// shadow GTK draws around a floating window that decorates itself, and GTK
// would then resample the frame, blurring it (#3137). GTK 4.24's
// gtk_snapshot_set_snap with GSK_RECT_SNAP_ROUND rounds the texture's
// edges the same way.
func (s *surface) pixelGridOffset(scale float64) (dx, dy float32) {
	n := gtkWidgetGetNative(s.area)
	if n == 0 {
		return 0, 0
	}
	var tx, ty float64
	gtkNativeGetSurfaceTransform(n, &tx, &ty)
	var o graphenePoint
	if !gtkWidgetComputePoint(s.area, n, &graphenePoint{}, &o) {
		return 0, 0
	}
	return gridOffset(tx+float64(o.X), scale), gridOffset(ty+float64(o.Y), scale)
}

// gridOffset returns the logical distance from origin, a coordinate in a
// surface of the given scale, to the nearest device pixel's edge.
func gridOffset(origin, scale float64) float32 {
	device := origin * scale
	return float32((math.Round(device) - device) / scale)
}

// show makes texture, whose reference it takes, the frame the widget
// shows, which it paints next.
func (s *surface) show(texture ptr, width, height int) {
	if s.texture != 0 {
		gObjectUnref(s.texture)
	}
	s.texture, s.width, s.height = texture, width, height
	if !s.snapshotting {
		gtkWidgetQueueDraw(s.area)
	}
}

// region returns a cairo region of rectangles, 0 for nil.
func region(rects []image.Rectangle) ptr {
	if rects == nil {
		return 0
	}
	r := cairoRegionCreate()
	for _, d := range rects {
		cairoRegionUnionRectangle(r, &gdkRectangle{X: int32(d.Min.X), Y: int32(d.Min.Y), Width: int32(d.Dx()), Height: int32(d.Dy())})
	}
	return r
}

// memoryFormat returns the GdkMemoryFormat of the content's frames drawn
// in memory, premultiplied BGRA: without alpha in an opaque window that
// shows no web view under the content (B8G8R8X8, which GTK need not
// blend).
func (s *surface) memoryFormat() int32 {
	const premultipliedBGRA, opaqueBGRX = 0, 29
	if s.w.opts.Transparent || s.layers != 0 {
		return premultipliedBGRA
	}
	return opaqueBGRX
}

func (s *surface) PresentPixels(pix []byte, stride, width, height int) {
	s.PresentDamage(pix, stride, width, height, nil)
}

// PresentDamage shows a frame drawn in memory that changed the last one
// only within damage, which GTK repaints, and tells the compositor of,
// alone (GTK 4.16).
func (s *surface) PresentDamage(pix []byte, stride, width, height int, damage []image.Rectangle) {
	if len(pix) < stride*height || width <= 0 || height <= 0 || s.w.closed {
		return
	}
	if s.frames == nil {
		s.frames = &framePool{
			alloc: func(n int) unsafe.Pointer { return gMalloc(uintptr(n)) },
			free:  func(p unsafe.Pointer) { gFree(ptr(p)) },
		}
	}
	buf := s.frames.present(pix, stride, width, height, damage)
	bytes := gBytesNewWithFreeFunc(buf.mem, uintptr(stride*height), cbFrameRelease, buf.key)
	defer gBytesUnref(bytes)
	format := s.memoryFormat()
	if gdkMemoryBuilderNew == nil {
		s.show(gdkMemoryTextureNew(int32(width), int32(height), format, bytes, uintptr(stride)), width, height)
		return
	}
	b := gdkMemoryBuilderNew()
	defer gObjectUnref(b)
	gdkMemoryBuilderSetBytes(b, bytes)
	gdkMemoryBuilderSetStride(b, uintptr(stride))
	gdkMemoryBuilderSetWidth(b, int32(width))
	gdkMemoryBuilderSetHeight(b, int32(height))
	gdkMemoryBuilderSetFormat(b, format)
	if s.texture != 0 && damage != nil && s.width == width && s.height == height {
		gdkMemoryBuilderSetUpdateTex(b, s.texture)
		r := region(damage)
		gdkMemoryBuilderSetUpdateReg(b, r)
		cairoRegionDestroy(r)
	}
	s.show(gdkMemoryBuilderBuild(b), width, height)
}

// DisplayBackend reports the windowing system GTK opened ("wayland" or
// "x11"), so the Vulkan renderer enables the same surface instance
// extension as GTK and Mesa's device-select layer orders the GPUs
// identically for both.
func (s *surface) DisplayBackend() string {
	switch {
	case s.w.b.onWayland:
		return "wayland"
	case s.w.b.onX11:
		return "x11"
	default:
		return ""
	}
}

// DMABUFFormats returns the formats and modifiers of DMA-BUFs GTK shows:
// those its renderer imports, and the linear ones it maps.
func (s *surface) DMABUFFormats() []platform.DMABUFFormat {
	formats := gdkDisplayGetDmabufFormats(gtkWidgetGetDisplay(s.area))
	if formats == 0 {
		return nil
	}
	n := gdkDmabufFormatsGetNFormats(formats)
	out := make([]platform.DMABUFFormat, 0, n)
	for i := range n {
		var f platform.DMABUFFormat
		gdkDmabufFormatsGetFormat(formats, i, &f.Fourcc, &f.Modifier)
		out = append(out, f)
	}
	return out
}

// PresentDMABUF shows a DMA-BUF a GPU renderer drew as a GdkDmabufTexture,
// which GTK composites, or gives the compositor to scan out, without a
// copy. release runs on the main thread, from an idle callback, once GTK
// lets go of the texture: as it shows another and its renderer is done
// with this one, and as the compositor, which took it as a subsurface's
// buffer, released it. Where GTK refuses the buffer it reports false,
// and the renderer shows its frames in memory (PresentDamage).
func (s *surface) PresentDMABUF(buf platform.DMABUF, damage []image.Rectangle, release func()) bool {
	if s.w.closed {
		releaseLater(release)
		return true
	}
	if len(buf.Planes) == 0 {
		releaseLater(release)
		return false
	}
	b := gdkDmabufBuilderNew()
	defer gObjectUnref(b)
	gdkDmabufBuilderSetDisplay(b, gtkWidgetGetDisplay(s.area))
	gdkDmabufBuilderSetWidth(b, uint32(buf.Width))
	gdkDmabufBuilderSetHeight(b, uint32(buf.Height))
	gdkDmabufBuilderSetFourcc(b, buf.Fourcc)
	gdkDmabufBuilderSetModifier(b, buf.Modifier)
	gdkDmabufBuilderSetPremult(b, true)
	gdkDmabufBuilderSetNPlanes(b, uint32(len(buf.Planes)))
	for i, p := range buf.Planes {
		gdkDmabufBuilderSetFD(b, uint32(i), int32(p.FD))
		gdkDmabufBuilderSetStride(b, uint32(i), p.Stride)
		gdkDmabufBuilderSetOffset(b, uint32(i), p.Offset)
	}
	if s.texture != 0 && damage != nil && s.width == buf.Width && s.height == buf.Height {
		gdkDmabufBuilderSetUpdateTex(b, s.texture)
		r := region(damage)
		gdkDmabufBuilderSetUpdateReg(b, r)
		cairoRegionDestroy(r)
	}
	key := dmabufReleases.add(func(ptr, ptr) { release() })
	var gerr ptr
	texture := gdkDmabufBuilderBuild(b, cbDMABUFRelease, key, &gerr)
	if texture == 0 {
		if !s.failed {
			s.failed = true
			log.Printf("mygo: GTK shows no DMA-BUF of format %#x, modifier %#x: %s", buf.Fourcc, buf.Modifier, gErrorMessage(gerr))
		}
		if gerr != 0 {
			gErrorFree(gerr)
		}
		dmabufReleases.drop(key)
		releaseLater(release)
		return false
	}
	s.show(texture, buf.Width, buf.Height)
	return true
}

// dmabufReleases are the release functions of the DMA-BUFs shown, by the
// key their texture's destroy notification has; released those whose
// texture went, which an idle callback runs on the main thread.
var (
	dmabufReleases = &funcs{m: map[ptr]func(instance, v ptr){}}
	releasedMu     sync.Mutex
	released       []func()
)

// releaseLater runs release on the main thread from an idle callback, as
// GTK can let go of a texture in the middle of its own work, and on
// another thread.
func releaseLater(release func()) {
	releasedMu.Lock()
	first := len(released) == 0
	released = append(released, release)
	releasedMu.Unlock()
	if first {
		gIdleAddFull(0, cbDMABUFReleased, 0, 0)
	}
}

// gErrorMessage returns the message of a GError, "" for none.
func gErrorMessage(gerr ptr) string {
	if gerr == 0 {
		return ""
	}
	// GError: domain 0, code 4, message 8.
	return goStr(field[ptr](gerr, 8))
}

// mallocTrim is glibc's malloc_trim, which other C libraries lack.
var mallocTrim, _ = purego.Dlsym(purego.RTLD_DEFAULT, "malloc_trim")

// Idle gives the system back the memory that C code freed while drawing
// frames, which glibc keeps for later, and the spare buffers of frames
// drawn in memory (framePool), keeping the one GTK shows.
func (s *surface) Idle() {
	if s.frames != nil {
		s.frames.trim()
	}
	if mallocTrim != 0 {
		purego.SyscallN(mallocTrim, 0)
	}
}

// RefreshRate returns the refresh rate of the monitor showing the surface.
func (s *surface) RefreshRate() float64 {
	surf := widgetSurface(s.area)
	if s.w.closed || surf == 0 {
		return 0
	}
	m := gdkDisplayGetMonitorAtSurface(gdkSurfaceGetDisplay(surf), surf)
	if m == 0 {
		return 0
	}
	return float64(max(gdkMonitorGetRefreshRate(m), 0)) / 1000
}

// Occluded reports whether nothing of the window shows on screen: while it
// is minimized, or suspended, as a Wayland compositor tells of a window
// it shows nowhere.
func (s *surface) Occluded() bool { return s.w.state&(stateIconified|gdkStateSuspended) != 0 }

// WideGamut reports whether the window's screen shows colors outside the
// sRGB gamut, which GDK tells nothing of: it composites in sRGB.
func (s *surface) WideGamut() bool { return false }

var cursorNames = map[platform.Cursor]string{
	platform.CursorDefault: "default", platform.CursorPointer: "pointer", platform.CursorText: "text",
	platform.CursorMove: "move", platform.CursorResizeEW: "ew-resize", platform.CursorResizeNS: "ns-resize",
	platform.CursorResizeNWSE: "nwse-resize", platform.CursorResizeNESW: "nesw-resize",
	platform.CursorNotAllowed: "not-allowed", platform.CursorCrosshair: "crosshair",
	platform.CursorGrab: "grab", platform.CursorGrabbing: "grabbing",
	platform.CursorResizeN: "n-resize", platform.CursorResizeE: "e-resize", platform.CursorResizeS: "s-resize",
	platform.CursorResizeW: "w-resize", platform.CursorResizeColumn: "col-resize", platform.CursorResizeRow: "row-resize",
	platform.CursorVerticalText: "vertical-text", platform.CursorCopy: "copy", platform.CursorAlias: "alias",
	platform.CursorContextMenu: "context-menu", platform.CursorNone: "none",
	platform.CursorProgress: "progress", platform.CursorWait: "wait", platform.CursorHelp: "help", platform.CursorCell: "cell",
	platform.CursorZoomIn: "zoom-in", platform.CursorZoomOut: "zoom-out", platform.CursorAllScroll: "all-scroll",
	platform.CursorNoDrop: "no-drop",
}

// cursorFallbacks are the nearest cursors for those a cursor theme may
// lack.
var cursorFallbacks = map[platform.Cursor]string{
	platform.CursorProgress: "wait", platform.CursorCell: "crosshair",
	platform.CursorAllScroll: "move", platform.CursorNoDrop: "not-allowed",
}

// gdkCursor returns the GdkCursor of c, which the surfaces share.
func gdkCursor(c platform.Cursor) ptr {
	if cur, ok := surfaceCursors[c]; ok {
		return cur
	}
	name := cursorNames[c]
	if name == "" {
		name = "default"
	}
	var fallback ptr
	if f := cursorFallbacks[c]; f != "" {
		fallback = gdkCursorNewFromName(cs(f), 0)
	}
	cur := gdkCursorNewFromName(cs(name), fallback)
	if fallback != 0 {
		gObjectUnref(fallback) // the cursor holds it
	}
	surfaceCursors[c] = cur
	return cur
}

// CaptureKeys gives the content every key pressed in the window first:
// the shortcuts of the app's menu items, which take keys in the capture
// phase, before the content (installShortcuts), and Alt or F10 showing a
// menu bar that hides, let the keys go on to it. The rest of the window's
// keys are in the bubble phase, which a key the content took never
// reaches.
func (s *surface) CaptureKeys(on bool) { s.capture = on }

// SetCursor shows c over the content: on the widget showing it, which
// holds the web views too, whose pages show their own. The resize cursor
// of an edge of a frameless window shows over it until the pointer leaves
// the edge (showResizeCursor), which then shows c.
func (s *surface) SetCursor(c platform.Cursor) {
	s.cursor = c
	cur := gdkCursor(c)
	if wc := &s.w.cursor; wc.on {
		if wc.saved != 0 {
			gObjectUnref(wc.saved)
		}
		wc.saved = gObjectRef(cur)
		return
	}
	gtkWidgetSetCursor(s.w.contentWidget(), cur)
}

func (s *surface) focusIn() {
	// GTK can send enter before gtk_widget_has_focus becomes true.
	// SurfaceFocus can call SetTextInput to reactivate an editor
	// that lost the input method on blur.
	s.focused = true
	// 团队改动：IM context 的焦点由 updateIMFocus 对齐实际 GTK 焦点，
	// 不在这里直接下发 FocusIn（见 updateIMFocus）。
	s.updateIMFocus()
	s.send(platform.SurfaceEvent{Kind: platform.SurfaceFocus})
}

func (s *surface) focusOut() {
	s.focused = false
	gtkIMContextFocusOut(s.im)
	s.imFocusIn = false
	s.down.clear()
	s.send(platform.SurfaceEvent{Kind: platform.SurfaceBlur})
}

func (s *surface) SetTextInput(t platform.TextInputState) {
	active, caret := t.Active, t.Caret
	if s.textInput && (!active || s.input.Client != t.Client || t.NoInputMethod) {
		s.clientComposition.Reset()
		gtkIMContextReset(s.im)
	}
	// The input context has the focus while the area has it and a text
	// input takes text with input methods. Without input methods, it
	// loses it, as a Wayland compositor's input method grabs the keys
	// while it has it, and keys type the layout's characters (typed), as
	// winit's do. With no text input it loses it too: a Wayland compositor
	// then takes the keyboard as text input, and delivers a held key's
	// auto-repeat as a release and a press each, where it comes as presses
	// with no release between otherwise (keysDown tells a repeat by that).
	s.input = t
	s.textInput, s.caret = active, caret
	s.updateIMFocus()
	if active {
		r := gdkRectangle{X: int32(caret.X), Y: int32(caret.Y), Width: max(int32(caret.W), 1), Height: int32(caret.H + 0.5)}
		gtkIMContextSetCursorLoc(s.im, &r)
	}
}

// rawInput reports whether the focused element takes text with input
// methods off (NoInputMethod).
func (s *surface) rawInput() bool { return s.textInput && s.input.NoInputMethod }

// imFocused reports whether the input context takes the focus with the
// area: while the focused element takes text with input methods.
func (s *surface) imFocused() bool { return s.textInput && !s.input.NoInputMethod }

// updateIMFocus 对齐 GTK IM context 的实际焦点与「想要输入法 + area 持有焦点」。
// 原生 GtkPopoverMenu 收起后窗口的 GTK 焦点控件可能变成 NULL 且不再回到 s.area：
// 此时在窗口活动、无原生菜单浮层且焦点控件为 NULL（不抢别的控件焦点）的前提下把
// 焦点交还给 s.area。状态先写再下发命令，避免 GrabFocus / FocusIn 回调重入时重复下发。
//
// beta.18 起上游加了 s.focused（焦点控制器已 enter），因为 GTK 可能在
// gtk_widget_has_focus 变 true 之前就发 enter：只看 widget 焦点会让「编辑器先激活、
// 再首次 enter」的输入法拿不到焦点（TestInputMethodRefocus）。所以「area 持有焦点」
// 取控制器与 widget 两者之一；没有窗口（测试里的假 surface）时不碰 GTK 的窗口调用。
func (s *surface) updateIMFocus() {
	if s.w != nil && s.w.win != 0 && s.imFocused() && !gtkWidgetHasFocus(s.area) && gtkWindowGetFocus(s.w.win) == 0 && gtkWindowIsActive(s.w.win) && len(theBackend.popups) == 0 {
		gtkWidgetGrabFocus(s.area)
	}
	want := s.imFocused() && (s.focused || gtkWidgetHasFocus(s.area))
	if want && !s.imFocusIn {
		s.imFocusIn = true
		gtkIMContextFocusIn(s.im)
	} else if !want && s.imFocusIn {
		s.imFocusIn = false
		gtkIMContextFocusOut(s.im)
	}
}

// typed sends the text a key press types with input methods off: the
// character of its keyval, unless a modifier makes it a shortcut, as
// GtkIMContextSimple has it.
func (s *surface) typed(keyval, state uint32) {
	if gdkMods(state)&(platform.ModCtrl|platform.ModAlt|platform.ModSuper) != 0 {
		return
	}
	r := rune(gdkKeyvalToUnicode(keyval))
	if r < 0x20 || r == 0x7F {
		return
	}
	s.commit(string(r))
}

// commit sends text typed or committed by an input method.
func (s *surface) commit(text string) {
	if c := s.input.Client; c != nil {
		s.clientComposition.Replace(c, nil, text)
		return
	}
	if text != "" {
		s.send(platform.SurfaceEvent{Kind: platform.TextInput, Text: text})
	}
}

func (s *surface) send(ev platform.SurfaceEvent) bool {
	if ev.Kind == platform.PointerDown || ev.Kind == platform.SurfaceBlur {
		s.clientComposition.Reset()
	}
	if !s.held.Track(ev) {
		return false
	}
	if s.w.closed {
		return false
	}
	return s.w.h.SurfaceEvent(ev)
}

// point returns where an event is in the surface.
func (s *surface) point(event ptr) (float64, float64) {
	x, y := surfacePoint(event)
	return s.w.toWidget(s.area, x, y)
}

// event handles an event the legacy controller sees, reporting whether it
// stops there.
func (s *surface) event(event ptr) bool {
	switch typ := gdkEventGetEventType(event); typ {
	case gdkButtonPress, gdkButtonRelease:
		if typ == gdkButtonPress {
			// A press stops the coasting, as it does in GTK's views.
			s.kinetic.stop()
			if s.w.edgeEvent(event, typ) {
				return true
			}
		} else if s.w.edgeRelease(event) {
			return true
		}
		return s.buttonEvent(typ, event)
	case gdkMotionNotify:
		if s.w.edgeEvent(event, typ) {
			return true
		}
		s.motionEvent(event)
		return false
	case gdkScroll:
		x, y := s.point(event)
		s.send(s.scrollEvent(event, x, y))
		return true
	case gdkKeyPress, gdkKeyRelease:
		return s.keyEvent(typ, event)
	case gdkTouchBegin, gdkTouchUpdate, gdkTouchEnd, gdkTouchCancel:
		if typ == gdkTouchBegin {
			// A touch gives the keyboard as a press does, and stops the
			// coasting.
			s.kinetic.stop()
			s.w.layerPressed()
		}
		s.touchEvent(typ, event)
		return true
	case gdkTouchpadPinch:
		s.pinchEvent(event)
		return true
	case gdkGrabBroken:
		s.w.dragPending = false
		s.w.endLayerMove()
		s.grabBroken()
	}
	return false
}

// buttonEvent handles a button's press or release.
func (s *surface) buttonEvent(typ int32, event ptr) bool {
	if s.emulated(event) {
		return true
	}
	n, mods := gdkButtonEventGetButton(event), gdkMods(gdkEventGetModifierState(event))
	if n == 8 || n == 9 {
		// The side buttons go back and forward, as keys do.
		kind, k := platform.KeyPressed, platform.KeyBack
		if typ == gdkButtonRelease {
			kind = platform.KeyReleased
		}
		if n == 9 {
			k = platform.KeyForward
		}
		s.send(platform.SurfaceEvent{Kind: kind, Key: k, Mods: mods})
		return true
	}
	button, ok := map[uint32]int{1: 0, 2: 2, 3: 1}[n]
	if !ok {
		return true
	}
	kind := platform.PointerDown
	if typ == gdkButtonRelease {
		kind = platform.PointerUp
	} else if !gtkWidgetHasFocus(s.area) {
		gtkWidgetGrabFocus(s.area)
	}
	if kind == platform.PointerDown && button == 0 {
		s.setLastPointer(event)
	}
	x, y := s.point(event)
	pointer, pressure, pressureKnown := eventDevice(event)
	time, tiltX, tiltY, twist := pointerAxes(event, pointer)
	clicks := 0
	if kind == platform.PointerDown {
		clicks = s.clicks.Press(button, x, y, gdkEventGetTime(event), doubleClick())
	}
	s.send(platform.SurfaceEvent{Kind: kind, X: x, Y: y, Button: button, Clicks: clicks, Mods: mods, Pointer: pointer, Pressure: pressure,
		PressureKnown: pressureKnown, Time: time, TiltX: tiltX, TiltY: tiltY, Twist: twist})
	if kind == platform.PointerUp && button == 0 && s.dragRequest == nil {
		s.setLastPointer(0)
	}
	return true
}

// motionEvent handles the pointer's motion.
func (s *surface) motionEvent(event ptr) {
	if s.emulated(event) {
		return
	}
	state := gdkEventGetModifierState(event)
	if state&(1<<8) != 0 { // GDK_BUTTON1_MASK
		s.setLastPointer(event)
	}
	x, y := s.point(event)
	pointer, pressure, pressureKnown := eventDevice(event)
	time, tiltX, tiltY, twist := pointerAxes(event, pointer)
	s.send(platform.SurfaceEvent{Kind: platform.PointerMove, X: x, Y: y, Mods: gdkMods(state), Pointer: pointer, Pressure: pressure,
		PressureKnown: pressureKnown, Time: time, TiltX: tiltX, TiltY: tiltY, Twist: twist})
}

// grabBroken handles the pointer's grab of a press, implicit or not, gone
// to another surface, as a menu popping up, or ended as the window hid,
// whose release will not come here. The press ends with none
// (platform.PointerCancel), unless it starts a data drag (StartDataDrag),
// whose end ends it.
func (s *surface) grabBroken() {
	if s.dragRequest != nil {
		return
	}
	s.setLastPointer(0)
	s.send(platform.SurfaceEvent{Kind: platform.PointerCancel})
}

// pinchEvent handles a pinch of the touchpad (GDK reports them on
// Wayland; X11 has none), whose scale is from 1 as it began.
func (s *surface) pinchEvent(event ptr) {
	x, y := s.point(event)
	s.pinchAt(int(gdkTouchpadEventGetGesturePhase(event)), x, y, gdkTouchpadEventGetPinchScale(event), gdkMods(gdkEventGetModifierState(event)))
}

// pinchAt takes a step of a touchpad's pinch: phase is GdkTouchpadGesture
// Phase's, and scale the pinch's since it began.
func (s *surface) pinchAt(phase int, x, y, scale float64, mods platform.Modifiers) {
	switch phase {
	case 0: // begin
		s.pinch = 1
	case 1: // update
		if s.pinch > 0 && scale > 0 {
			s.send(platform.SurfaceEvent{Kind: platform.PointerZoom, X: x, Y: y, Scale: scale / s.pinch, Mods: mods})
		}
		s.pinch = scale
	default: // end, cancel
		s.pinch = 0
	}
}

// touchEvent gives a touch (gdkTouchBegin, Update, End, Cancel) to the
// surface's gesture and sends what it does.
func (s *surface) touchEvent(typ int32, event ptr) {
	s.touched = true
	seq, t := gdkEventGetEventSequence(event), gdkEventGetTime(event)
	x, y := s.point(event)
	mods, time := gdkMods(gdkEventGetModifierState(event)), float64(t)
	pressure, pressureKnown := eventPressure(event)
	first := typ == gdkTouchBegin && gdkTouchEventGetEmulating(event)
	// Each finger, for the views that follow each, besides what the
	// gesture makes of them. GDK tells no size of their contact: Width
	// and Height stay 0.
	finger := platform.SurfaceEvent{Kind: platform.TouchCancel}
	if first {
		for _, finger.ID = range s.points.reset() {
			s.send(finger)
		}
	}
	if kind, id, ok := s.points.event(typ, seq); ok {
		finger.Kind, finger.ID, finger.X, finger.Y = kind, id, x, y
		finger.Mods, finger.Pressure, finger.PressureKnown, finger.Time = mods, pressure, pressureKnown, time
		s.send(finger)
	}
	var evs []platform.SurfaceEvent
	switch typ {
	case gdkTouchBegin:
		if first {
			// The first finger of new touches: no other is down, whatever
			// ended unseen, as under a grab.
			s.touch.Reset()
		}
		evs = s.touch.Begin(seq, x, y, t)
	case gdkTouchUpdate:
		evs = s.touch.Move(seq, x, y)
	default:
		evs = s.touch.End(seq, x, y, t, typ == gdkTouchCancel)
	}
	for _, ev := range evs {
		ev.Mods = mods
		ev.Pointer, ev.Pressure, ev.PressureKnown, ev.Time = platform.PointerTouch, pressure, pressureKnown, time
		if ev.Kind == platform.PointerDown {
			if !gtkWidgetHasFocus(s.area) {
				gtkWidgetGrabFocus(s.area)
			}
			// Taps land further apart than clicks.
			dc := doubleClick()
			dc.DX, dc.DY = max(dc.DX, platform.TouchSlop), max(dc.DY, platform.TouchSlop)
			ev.Clicks = s.clicks.Press(ev.Button, ev.X, ev.Y, t, dc)
			// A menu the tap opens shows for it.
			s.w.forgetPress()
			s.w.press.event = gdkEventRef(event)
		}
		s.send(ev)
	}
}

// GDK's sources of devices, and its tools' types.
const (
	gdkAxisPressure = 5
	gdkAxisXTilt    = 6
	gdkAxisYTilt    = 7
	gdkAxisRotation = 10

	gdkSourcePen         = 1
	gdkSourceTouchscreen = 3
	gdkSourceTouchpad    = 4
	gdkToolPen           = 1
	gdkToolEraser        = 2
	gdkScrollUnitSurface = 1
)

// eventDevice returns the device of a button or motion event, and the
// pressure of its axes: a tablet's pen or eraser, or a touchscreen's
// finger GDK makes a mouse of, else a mouse or a touchpad, whose pressure
// the content leaves to Pointer Events' default.
func eventDevice(event ptr) (platform.PointerKind, float64, bool) {
	k := platform.PointerMouse
	if tool := gdkEventGetDeviceTool(event); tool != 0 {
		if t := gdkDeviceToolGetToolType(tool); t == gdkToolPen || t == gdkToolEraser {
			k = platform.PointerPen
		}
	}
	if d := gdkEventGetDevice(event); d != 0 && k == platform.PointerMouse {
		switch gdkDeviceGetSource(d) {
		case gdkSourcePen:
			k = platform.PointerPen
		case gdkSourceTouchscreen:
			k = platform.PointerTouch
		}
	}
	if k == platform.PointerMouse {
		return k, 0, false
	}
	p, ok := eventPressure(event)
	return k, p, ok
}

// pointerAxes returns the time of an event in milliseconds and, of a
// pen's, its angles as Pointer Events have them, of axes GDK scales: its
// tilt from -1 to 1, its rotation from 0 to 1.
func pointerAxes(event ptr, pointer platform.PointerKind) (time float64, tiltX, tiltY, twist int) {
	time = float64(gdkEventGetTime(event))
	if pointer != platform.PointerPen {
		return
	}
	var value float64
	if gdkEventGetAxis(event, gdkAxisXTilt, &value) {
		tiltX = axisTiltDegrees(value)
	}
	if gdkEventGetAxis(event, gdkAxisYTilt, &value) {
		tiltY = axisTiltDegrees(value)
	}
	if gdkEventGetAxis(event, gdkAxisRotation, &value) {
		twist = axisRotationDegrees(value)
	}
	return
}

func axisTiltDegrees(value float64) int {
	return max(-90, min(90, int(math.Round(value*90))))
}

func axisRotationDegrees(value float64) int {
	rotation := int(math.Round(value*360)) % 360
	if rotation < 0 {
		rotation += 360
	}
	return rotation
}

// eventPressure returns the pressure of an event's axes, which GDK
// scales from 0 to 1 (GDK_AXIS_PRESSURE), and whether the event carried it.
func eventPressure(event ptr) (float64, bool) {
	var v float64
	if !gdkEventGetAxis(event, gdkAxisPressure, &v) {
		return 0, false
	}
	return v, true
}

// emulated tells that a button or motion event is the mouse GDK makes of
// a finger, once the area has had touches of its own.
func (s *surface) emulated(event ptr) bool {
	if !s.touched {
		return false
	}
	d := gdkEventGetDevice(event)
	return d != 0 && gdkDeviceGetSource(d) == gdkSourceTouchscreen
}

// scrollEvent converts a GdkScrollEvent to the content's scroll at x, y.
// A wheel's notches scroll 50 DIPs each, and glide; a touchpad's scrolls
// (GDK's surface unit) by 2.5 times its pixels, precisely, as GTK's
// scrolled windows do (touchpadScale).
func scrollEvent(event ptr, x, y float64) platform.SurfaceEvent {
	ev := platform.SurfaceEvent{Kind: platform.PointerScroll, X: x, Y: y, Mods: gdkMods(gdkEventGetModifierState(event))}
	const step = 50
	var dx, dy float64
	gdkScrollEventGetDeltas(event, &dx, &dy)
	switch dir := gdkScrollEventGetDirection(event); dir {
	case 4: // smooth: a touchpad's, or on X11 one in the wheel's unit
		if gdkScrollEventGetUnit(event) == gdkScrollUnitSurface {
			ev.DX, ev.DY, ev.Precise = dx*touchpadScale, dy*touchpadScale, true
			break
		}
		ev.DX, ev.DY = dx*step, dy*step
		ev.Precise = !whole(dx) || !whole(dy)
	default:
		// A wheel: its deltas are its notches, ±1 each, or what a wheel
		// of high resolution turned of one (value120 / 120). They, not
		// the direction, are how far and which way it turned, as GTK's
		// own scroll controller reads them: on Wayland GDK gives a notch
		// to the right the direction left. A fraction of a notch follows
		// the wheel at once, as on Windows; notches glide.
		if dx == 0 && dy == 0 {
			switch dir {
			case 0:
				dy = -1
			case 1:
				dy = 1
			case 2:
				dx = -1
			case 3:
				dx = 1
			}
		}
		ev.DX, ev.DY = dx*step, dy*step
		ev.Precise = !whole(dx) || !whole(dy)
	}
	return ev
}

// scrollEvent is scrollEvent's for the surface, with the phase of a
// touchpad's gesture, which the content coasts after (coast).
func (s *surface) scrollEvent(event ptr, x, y float64) platform.SurfaceEvent {
	ev := scrollEvent(event, x, y)
	touchpad := touchpadGesture(event)
	ev.Phase = s.gesture.phase(touchpad, gdkScrollEventIsStop(event))
	s.coast(ev, touchpad, gdkEventGetTime(event))
	return ev
}

// coast follows a scroll for the coasting after the fingers lift from a
// touchpad on Wayland, which the compositor leaves to the client, as GTK
// coasts (kinetic): the content then scrolls on in Momentum scrolls, as
// the system sends them on macOS and Windows, from the tick callback.
// Any other scroll stops it, as the fingers scrolling again do.
func (s *surface) coast(ev platform.SurfaceEvent, touchpad bool, time uint32) {
	if !touchpad {
		s.kinetic.stop()
		return
	}
	switch ev.Phase {
	case platform.ScrollBegan:
		s.kinetic.begin()
		s.kinetic.move(ev.DX, ev.DY, time)
	case platform.ScrollMoved:
		s.kinetic.move(ev.DX, ev.DY, time)
	case platform.ScrollEnded:
		s.kinetic.move(0, 0, time)
		if s.kinetic.lift(s.frameTime()) {
			s.coastEvent = platform.SurfaceEvent{Kind: platform.PointerScroll, X: ev.X, Y: ev.Y,
				Precise: true, Momentum: true, Mods: ev.Mods}
			s.RequestFrame()
		}
	}
}

// coastStep scrolls the content as far as the coasting goes by the frame
// clock's time: it stops where nothing scrolls any more, as at the end of
// the content, and asks for the next frame while it goes on.
func (s *surface) coastStep(clock ptr) {
	if !s.kinetic.on {
		return
	}
	dx, dy, more := s.kinetic.step(gdkFrameClockGetFrameTime(clock))
	if dx != 0 || dy != 0 {
		ev := s.coastEvent
		ev.DX, ev.DY = dx, dy
		if !s.send(ev) {
			s.kinetic.stop()
			return
		}
	}
	if more {
		s.again = true
	}
}

// frameTime returns the time of the window's frame clock, in
// microseconds, or 0 before it has one.
func (s *surface) frameTime() int64 {
	if surf := widgetSurface(s.area); surf != 0 {
		if c := gdkSurfaceGetFrameClock(surf); c != 0 {
			return gdkFrameClockGetFrameTime(c)
		}
	}
	return 0
}

// touchpadGesture tells that a scroll event is of the fingers on a
// touchpad on Wayland, whose compositor tells as they lift (axis_stop,
// which GDK gives as a scroll that stops): X11 does not.
func touchpadGesture(event ptr) bool {
	if !theBackend.onWayland || gdkScrollEventGetDirection(event) != 4 {
		return false
	}
	d := gdkEventGetDevice(event)
	return d != 0 && gdkDeviceGetSource(d) == gdkSourceTouchpad
}

// scrollGesture follows the fingers' scrolling on a touchpad, as GTK's
// scroll controller does for its scroll-begin and scroll-end: the
// gesture begins with the first scroll and ends with the one that stops.
type scrollGesture struct{ on bool }

// phase returns the phase of a scroll, of the fingers on a touchpad or
// not, which stops or not.
func (g *scrollGesture) phase(touchpad, stop bool) platform.ScrollPhase {
	switch {
	case !touchpad:
		return platform.ScrollNoPhase
	case stop:
		if !g.on {
			return platform.ScrollNoPhase
		}
		g.on = false
		return platform.ScrollEnded
	case g.on:
		return platform.ScrollMoved
	}
	g.on = true
	return platform.ScrollBegan
}

// whole tells that a wheel's delta is whole notches.
func whole(d float64) bool { return d == float64(int64(d)) }

func gdkMods(state uint32) platform.Modifiers {
	var m platform.Modifiers
	if state&1 != 0 {
		m |= platform.ModShift
	}
	if state&(1<<2) != 0 {
		m |= platform.ModCtrl
	}
	if state&(1<<3) != 0 {
		m |= platform.ModAlt
	}
	if state&(1<<26|1<<28) != 0 {
		m |= platform.ModSuper
	}
	return m
}

// modifierKeyval is the modifier a GDK keyval presses: Shift_L/R, Control_L/R,
// Alt_L/R and Meta_L/R, Super_L/R and Hyper_L/R; 0 for other keys.
func modifierKeyval(keyval uint32) platform.Modifiers {
	switch keyval {
	case 0xffe1, 0xffe2:
		return platform.ModShift
	case 0xffe3, 0xffe4:
		return platform.ModCtrl
	case 0xffe9, 0xffea, 0xffe7, 0xffe8:
		return platform.ModAlt
	case 0xffeb, 0xffec, 0xffed, 0xffee:
		return platform.ModSuper
	}
	return 0
}

var gdkKeys = map[uint32]platform.Key{
	0xff0d: platform.KeyEnter, 0xff8d: platform.KeyEnter, 0xff1b: platform.KeyEscape, 0xff08: platform.KeyBackspace,
	0xff09: platform.KeyTab, 0xfe20: platform.KeyTab, 0x20: platform.KeySpace, 0xffff: platform.KeyDelete,
	0xff9f: platform.KeyDelete, 0xff63: platform.KeyInsert, 0xff50: platform.KeyHome, 0xff95: platform.KeyHome,
	0xff57: platform.KeyEnd, 0xff9c: platform.KeyEnd, 0xff55: platform.KeyPageUp, 0xff9a: platform.KeyPageUp,
	0xff56: platform.KeyPageDown, 0xff9b: platform.KeyPageDown, 0xff51: platform.KeyLeft, 0xff96: platform.KeyLeft,
	0xff52: platform.KeyUp, 0xff97: platform.KeyUp, 0xff53: platform.KeyRight, 0xff98: platform.KeyRight,
	0xff54: platform.KeyDown, 0xff99: platform.KeyDown, 0xff67: platform.KeyContextMenu,
	0x1008ff26: platform.KeyBack, 0x1008ff27: platform.KeyForward, // XF86Back, XF86Forward
}

func keyvalKey(keyval uint32) platform.Key {
	if k, ok := gdkKeys[keyval]; ok {
		return k
	}
	if keyval >= 0xffbe && keyval <= 0xffc9 {
		return platform.KeyF1 + platform.Key(keyval-0xffbe)
	}
	if r := gdkKeyvalToUnicode(keyval); r != 0 {
		return platform.KeyForRune(rune(r))
	}
	return platform.KeyUnknown
}

// physicalKey returns the key at the position of a hardware keycode, which
// X11 and Wayland give as the evdev code plus 8.
func physicalKey(keycode uint32) platform.Key {
	if keycode >= 8 {
		return platform.KeyForScancode(uint16(keycode - 8))
	}
	return platform.KeyUnknown
}

// keyCode returns the key by position of a hardware keycode, as
// physicalKey does, on any keyboard.
func keyCode(keycode uint32) platform.KeyCode {
	if keycode >= 8 {
		return platform.KeyCodeForEvdev(uint16(keycode - 8))
	}
	return platform.CodeUnknown
}

// keyEvent handles a GdkKeyEvent, and reports whether it stops there.
func (s *surface) keyEvent(typ int32, event ptr) bool {
	kind := platform.KeyPressed
	repeat := false
	keyval, keycode, state := gdkKeyEventGetKeyval(event), gdkKeyEventGetKeycode(event), gdkEventGetModifierState(event)
	if typ == gdkKeyRelease {
		kind = platform.KeyReleased
		s.down.release(uint16(keycode))
	} else {
		// Before the input method sees it, which may take the press
		// or the release.
		repeat = s.down.press(uint16(keycode))
		s.clientComposition.Reset()
		s.pressing = event
		defer func() { s.pressing = 0 }()
	}
	if s.rawInput() {
		if kind == platform.KeyPressed {
			defer s.typed(keyval, state)
		}
	} else if s.textInput && gtkIMContextFilterKeypress(s.im, event) {
		if kind == platform.KeyReleased {
			// The input method took the release of a key the content
			// got pressed, as the focus moved to a text input while
			// the key was held: the key goes up all the same. One it
			// hands back, as IBus and Fcitx do the keys they leave,
			// comes again, which held keeps from the content.
			s.held.Lift(keyvalKey(keyval), physicalKey(keycode), gdkMods(state), s.send)
		}
		return true
	}
	return s.key(kind, keyval, keycode, state, repeat)
}

// key sends a key's press or release, not taken by an input method, and
// reports whether the content took it.
func (s *surface) key(kind platform.SurfaceEventKind, keyval, keycode, state uint32, repeat bool) bool {
	// A modifier key on its own: the state is the one before the
	// event, so the key's own bit goes in or out, unless the same
	// modifier of the other side stays held.
	if bit := modifierKeyval(keyval); bit != 0 {
		mods := gdkMods(state)
		if kind == platform.KeyPressed || s.down.otherSideHeld(uint16(keycode)) {
			mods |= bit
		} else {
			mods &^= bit
		}
		s.send(platform.SurfaceEvent{Kind: platform.ModifiersChanged, Mods: mods})
		return s.rawKey(kind, keycode, mods, repeat)
	}
	k := keyvalKey(keyval)
	mods := gdkMods(state)
	physical := physicalKey(keycode)
	code := keyCode(keycode)
	// A key the layout types no US key for, as S on a Cyrillic layout,
	// still reaches shortcuts by its position.
	// A release is sent whatever the modifiers held now, so that a press
	// sent as a chord is let go of even after Ctrl was.
	if k == platform.KeyUnknown {
		switch {
		case kind == platform.KeyReleased && physical != platform.KeyUnknown:
			s.send(platform.SurfaceEvent{Kind: kind, PhysicalKey: physical, Code: code, Mods: mods})
			return false
		case !platform.KeyByPosition(k, physical, mods):
			return s.rawKey(kind, keycode, mods, repeat)
		}
	}
	taken := s.send(platform.SurfaceEvent{Kind: kind, Key: k, PhysicalKey: physical, Code: code, Mods: mods, Repeat: repeat})
	if !taken && kind == platform.KeyPressed && len(s.w.roleKeys) > 0 {
		// The key stops here, so the shortcuts of items with a role,
		// which are in the bubble phase, never see it: a key the content
		// leaves runs its item, as under a web view (cbWebViewKey).
		s.w.roleKey(keyval, keycode, state)
	}
	return true
}

// rawKey sends a key shortcuts have no name for, whose keyval tells nothing
// (a modifier, a lock key, one the layout types no US key for), by its
// position, and reports whether the content took it.
func (s *surface) rawKey(kind platform.SurfaceEventKind, keycode uint32, mods platform.Modifiers, repeat bool) bool {
	code := keyCode(keycode)
	if code == platform.CodeUnknown {
		return false
	}
	raw := platform.RawKeyPressed
	if kind == platform.KeyReleased {
		raw = platform.RawKeyReleased
	}
	return s.send(platform.SurfaceEvent{Kind: raw, PhysicalKey: physicalKey(keycode), Code: code, Mods: mods, Repeat: repeat})
}

func (b *Backend) surfaceOf(data ptr) *surface {
	if w := b.window(data); w != nil {
		return w.surface
	}
	return nil
}

// crossingIgnored tells that the pointer entering or leaving the widget of
// a controller came of a grab, which the content keeps its hover across.
func crossingIgnored(controller ptr) bool {
	ev := gtkEventControllerGetCurrentEvent(controller)
	if ev == 0 {
		return false
	}
	switch gdkEventGetEventType(ev) {
	case gdkEnterNotify, gdkLeaveNotify:
		return gdkCrossingEventGetMode(ev) != 0 // GDK_CROSSING_NORMAL
	}
	return false
}

// handleInput handles an input event of the content (fn) now, or after
// the synchronous read of the clipboard under way, in order with the rest
// (holdInput). The surface, once its window closed, takes none.
func (s *surface) handleInput(fn func()) {
	if !inputHeld() {
		fn()
		return
	}
	holdInput(func() {
		if !s.w.closed {
			fn()
		}
	})
}

// sendInput sends an input event as handleInput handles it.
func (s *surface) sendInput(ev platform.SurfaceEvent) { s.handleInput(func() { s.send(ev) }) }

// testSurfaceEvent, set by the tests, sees each event the content's
// controller gets, held or not.
var testSurfaceEvent func(event ptr)

func initSurfaceCallbacks() {
	b := func() *Backend { return theBackend }
	// MyGoWidget's class: GtkWidget's, with its functions.
	cbWidgetClassInit = purego.NewCallback(func(class, data ptr) {
		parentSnapshot = *slot(class, classSnapshot)
		parentSizeAllocate = *slot(class, classSizeAllocate)
		parentFocus = *slot(class, classFocus)
		parentDispose = *slot(class, classDispose)
		*slot(class, classDispose) = cbWidgetDispose
		*slot(class, classSnapshot) = cbWidgetSnapshot
		*slot(class, classSizeAllocate) = cbWidgetAllocate
		*slot(class, classContains) = cbWidgetContains
		*slot(class, classFocus) = cbWidgetFocus
	})
	// The clip of a web view going with its window, which GTK takes apart
	// before the window's destroy signal, closes the web view first: a
	// widget leaves no children as it goes.
	cbWidgetDispose = purego.NewCallback(func(object ptr) {
		if v := clipViews[object]; v != nil {
			v.closeWebView()
		}
		purego.SyscallN(parentDispose, object)
	})
	cbWidgetSnapshot = purego.NewCallback(func(widget, snapshot ptr) {
		if s := surfaceAreas[widget]; s != nil {
			s.snapshot(snapshot)
			return
		}
		if v := clipViews[widget]; v != nil {
			v.snapshotClip(widget, snapshot)
			return
		}
		purego.SyscallN(parentSnapshot, widget, snapshot)
	})
	cbWidgetAllocate = purego.NewCallback(func(widget ptr, width, height, baseline int32) {
		if parentSizeAllocate != 0 {
			purego.SyscallN(parentSizeAllocate, widget, uintptr(uint32(width)), uintptr(uint32(height)), uintptr(uint32(baseline)))
		}
		if s := surfaceAreas[widget]; s != nil {
			s.allocated(width, height)
		}
	})
	// The surface lets the pointer through to the web views where they
	// take it (webViewAt).
	cbWidgetContains = purego.NewCallback(func(widget ptr, x, y float64) bool {
		if x < 0 || y < 0 || x >= float64(gtkWidgetGetWidth(widget)) || y >= float64(gtkWidgetGetHeight(widget)) {
			return false
		}
		if s := surfaceAreas[widget]; s != nil && len(s.placed) > 0 {
			return s.webViewAt(x, y) == nil
		}
		return true
	})
	cbWidgetFocus = purego.NewCallback(func(widget ptr, direction int32) bool {
		if v := clipViews[widget]; v != nil {
			if handled, ok := v.clipFocus(direction); ok {
				return handled
			}
		}
		r, _, _ := purego.SyscallN(parentFocus, widget, uintptr(direction))
		return uint32(r) != 0
	})
	// The tick callback draws the frames asked for, before GTK paints, as
	// long as they are asked for.
	cbSurfaceTick = purego.NewCallback(func(widget, clock, data ptr) bool {
		s := b().surfaceOf(data)
		if s == nil || s.w.closed {
			if s != nil {
				s.tick = 0
			}
			return false
		}
		s.again, s.ticking = false, true
		s.coastStep(clock)
		s.send(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
		s.ticking = false
		if !s.again {
			s.tick = 0
		}
		return s.again
	})
	cbPlaceLater = purego.NewCallback(func(data ptr) int32 {
		if s := b().surfaceOf(data); s != nil && s.placeLater {
			s.placeLater = false
			s.placeWebViews()
		}
		return 0 // G_SOURCE_REMOVE
	})
	cbDrawHidden = purego.NewCallback(func(data ptr) int32 {
		if s := b().surfaceOf(data); s != nil {
			s.drawHidden()
		}
		return 0 // G_SOURCE_REMOVE
	})
	// A texture of a DMA-BUF went: its buffer's release runs on the main
	// thread, after.
	cbDMABUFRelease = purego.NewCallback(func(data ptr) {
		if fn := dmabufReleases.get(data); fn != nil {
			dmabufReleases.drop(data)
			releaseLater(func() { fn(0, 0) })
		}
	})
	// GTK let go of the buffer of a frame drawn in memory, on any thread.
	cbFrameRelease = purego.NewCallback(func(data ptr) { releaseFrame(data) })
	cbDMABUFReleased = purego.NewCallback(func(data ptr) int32 {
		releasedMu.Lock()
		fns := released
		released = nil
		releasedMu.Unlock()
		for _, fn := range fns {
			fn()
		}
		return 0 // G_SOURCE_REMOVE
	})
	cbSurfaceEvent = purego.NewCallback(func(controller, event, data ptr) bool {
		s := b().surfaceOf(data)
		if s == nil || s.w.closed {
			return false
		}
		if testSurfaceEvent != nil {
			testSurfaceEvent(event)
		}
		if inputHeld() {
			// Held, it is the content's: nothing else takes it after.
			event = gdkEventRef(event)
			holdInput(func() {
				defer gdkEventUnref(event)
				if !s.w.closed {
					s.event(event)
				}
			})
			return true
		}
		return s.event(event)
	})
	cbSurfaceEnter = purego.NewCallback(func(controller ptr, x, y float64, data ptr) {
		s := b().surfaceOf(data)
		if s == nil {
			return
		}
		s.w.pointerCrossed(controller, true, x, y)
		if !crossingIgnored(controller) {
			var mods platform.Modifiers
			if ev := gtkEventControllerGetCurrentEvent(controller); ev != 0 {
				mods = gdkMods(gdkEventGetModifierState(ev))
			}
			s.sendInput(platform.SurfaceEvent{Kind: platform.PointerMove, X: x, Y: y, Mods: mods})
		}
	})
	cbSurfaceLeave = purego.NewCallback(func(controller, data ptr) {
		s := b().surfaceOf(data)
		if s == nil {
			return
		}
		s.w.pointerCrossed(controller, false, 0, 0)
		if !crossingIgnored(controller) {
			s.sendInput(platform.SurfaceEvent{Kind: platform.PointerLeave})
		}
	})
	// Input methods let go of the widget before it goes, as GtkText has
	// them.
	cbSurfaceUnrealize = purego.NewCallback(func(widget, data ptr) {
		if s := b().surfaceOf(data); s != nil {
			gtkIMContextSetClientWidget(s.im, 0)
		}
	})
	cbSurfaceRealize = purego.NewCallback(func(widget, data ptr) {
		if s := b().surfaceOf(data); s != nil {
			gtkIMContextSetClientWidget(s.im, s.area)
		}
	})
	cbSurfaceFocusIn = purego.NewCallback(func(controller, data ptr) {
		if s := b().surfaceOf(data); s != nil {
			s.handleInput(s.focusIn)
		}
	})
	cbSurfaceFocusOut = purego.NewCallback(func(controller, data ptr) {
		if s := b().surfaceOf(data); s != nil {
			s.handleInput(s.focusOut)
		}
	})
	cbIMCommit = purego.NewCallback(func(im, str, data ptr) {
		if s := b().surfaceOf(data); s != nil {
			s.commit(goStr(str))
		}
	})
	cbIMPreedit = purego.NewCallback(func(im, data ptr) {
		s := b().surfaceOf(data)
		if s == nil {
			return
		}
		var str ptr
		var cursor int32
		gtkIMContextGetPreedit(s.im, &str, nil, &cursor)
		text := takeStr(str)
		if c := s.input.Client; c != nil {
			s.clientComposition.Reset()
			caret := platform.UTF16Len(string([]rune(text)[:min(int(cursor), len([]rune(text)))]))
			c.SetMarkedText(nil, text, platform.TextRange{Start: caret, End: caret})
			return
		}
		s.send(platform.SurfaceEvent{Kind: platform.TextComposition, Text: text, Caret: min(int(cursor), utf8.RuneCountInString(text))})
	})
	cbIMPreeditEnd = purego.NewCallback(func(im, data ptr) {
		if s := b().surfaceOf(data); s != nil {
			if c := s.input.Client; c != nil {
				s.clientComposition.End(c)
				return
			}
			s.send(platform.SurfaceEvent{Kind: platform.TextComposition})
		}
	})
}
