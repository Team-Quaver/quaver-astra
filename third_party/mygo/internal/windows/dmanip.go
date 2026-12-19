//go:build windows && (amd64 || arm64)

package windows

import (
	"math"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo/internal/platform"
)

// A precision touchpad scrolls native UI through DirectManipulation, as it
// does Edge and Chrome, Firefox and WinUI: the content moves as far as the
// fingers do, and on by the system's own inertia once they leave. Windows
// makes wheel messages of a touchpad's scrolling only for windows that do
// not take it so, and those scroll as far as a mouse wheel's notches, far
// more than the fingers moved (#2511, #3201). The surface's window has a
// viewport of DirectManipulation, which nothing shows: each touchpad
// contact goes to it (DM_POINTERHITTEST), and the moves of its content
// come back as scrolling, by pixels, and as zoom for a pinch, as
// Chromium's DirectManipulationHelper does. The wheel messages stay for
// mice, for touchpads over the page of a web view, which take them, and
// where DirectManipulation is missing.

var (
	clsidDirectManipulationManager        = guid("54e211b6-3650-4f75-8334-fa359598e1c5")
	iidDirectManipulationManager          = guid("fbf5d3b4-70c7-4163-9322-5a6f660d6fbc")
	iidDirectManipulationUpdateManager    = guid("b0ae62fd-be34-46e7-9caa-d361facbb9cc")
	iidDirectManipulationViewport         = guid("28b85a3d-60a0-48bd-9ba1-5ce8d9ea3a6d")
	iidDirectManipulationViewportHandler  = guid("952121da-d69f-45f9-b0f9-f23944321a6d")
	iidDirectManipulationInteractionEvent = guid("e43f45b8-42b4-403e-b1f2-273b8f510830")

	dmOnce sync.Once
	// dmVtbl and dmInteractionVtbl are the two interfaces of dmHandler,
	// whose callbacks are made once.
	dmVtbl            [6]uintptr
	dmInteractionVtbl [4]uintptr
	dmHandlers        = map[uintptr]*dmHandler{}
	// dmZoomToRect calls IDirectManipulationViewport::ZoomToRect, which
	// takes floats.
	dmZoomToRect func(viewport uintptr, left, top, right, bottom float32, animate int32) uintptr
)

const (
	// wmPointerHitTest is DM_POINTERHITTEST: a contact begins over a
	// window DirectManipulation is active for.
	wmPointerHitTest = 0x0250
	// ptTouchpad is PT_TOUCHPAD.
	ptTouchpad = 5

	// IDirectManipulationManager's methods.
	dmManagerActivate         = 3
	dmManagerDeactivate       = 4
	dmManagerGetUpdateManager = 7
	dmManagerCreateViewport   = 8
	// IDirectManipulationUpdateManager::Update.
	dmUpdate = 5
	// IDirectManipulationViewport's methods.
	dmViewportEnable                = 3
	dmViewportSetContact            = 5
	dmViewportSetViewportRect       = 12
	dmViewportZoomToRect            = 13
	dmViewportSetViewportOptions    = 19
	dmViewportActivateConfiguration = 22
	dmViewportAddEventHandler       = 25
	dmViewportRemoveEventHandler    = 26
	dmViewportStop                  = 29
	dmViewportAbandon               = 30
	// IDirectManipulationContent::GetContentTransform.
	dmContentGetContentTransform = 9

	// DIRECTMANIPULATION_CONFIGURATION: interaction, translation on
	// both axes with inertia and rails, and scaling, as Chromium's.
	dmConfiguration = 0x1 | 0x2 | 0x4 | 0x20 | 0x100 | 0x200 | 0x10
	// DIRECTMANIPULATION_VIEWPORT_OPTIONS_MANUALUPDATE: the viewport
	// moves when asked to (Update), at the display's refreshes.
	dmManualUpdate = 0x2

	// DIRECTMANIPULATION_STATUS.
	dmRunning = 3
	dmInertia = 4
	dmReady   = 5

	// DIRECTMANIPULATION_INTERACTION_TYPE.
	dmInteractionBegin = 0
	dmInteractionEnd   = 100
)

// dmGesture is what the fingers on a touchpad do, as DirectManipulation
// moves its viewport's content.
type dmGesture uint8

const (
	dmIdle   dmGesture = iota
	dmScroll           // the fingers move
	dmFling            // they left, and the content goes on by inertia
	dmPinch
)

// dmTracker turns the transforms of a viewport's content into scrolling
// and zoom, as Chromium's DirectManipulationEventHandler does: a gesture
// whose scale stays 1 scrolls, and goes on as momentum once the fingers
// leave; one that scales is a pinch to its end. A scroll of the fingers
// has its phases as Chromium gives them: it begins with the first move
// and ends as the fingers leave, into the inertia or not, or as it turns
// into a pinch.
type dmTracker struct {
	gesture dmGesture
	// held tells that a scroll of the fingers began (ScrollBegan) and
	// has not ended.
	held bool
	// scale, x and y are the content's last transform, in pixels; a
	// gesture's end puts the content back where it was.
	scale, x, y float32
}

func newDMTracker() dmTracker { return dmTracker{scale: 1} }

// status takes a change of the viewport's status, and reports whether the
// content moved and goes back to where it was, and whether a scroll of
// the fingers ended (ScrollEnded) as they left.
func (t *dmTracker) status(current, previous int32) (reset, ended bool) {
	if current == previous {
		return false, false
	}
	switch current {
	case dmInertia:
		// Only a scroll goes on by inertia: the rest of a pinch the
		// fingers left quickly is a pinch still.
		if previous == dmRunning && t.gesture == dmScroll {
			t.gesture = dmFling
		}
	case dmRunning:
		if previous == dmInertia {
			t.gesture = dmIdle // fingers stopped the inertia: a new gesture
		}
	case dmReady:
		reset = t.scale != 1 || t.x != 0 || t.y != 0
		t.scale, t.x, t.y = 1, 0, 0
		t.gesture = dmIdle
	}
	if current != dmRunning && t.held {
		t.held, ended = false, true
	}
	return reset, ended
}

// content takes the content's transform (its scale and its offset in
// pixels), and returns the gesture it makes, with how far the content
// moved since the last and by what it scaled. phase is a scroll's
// (ScrollBegan or ScrollMoved; none for its inertia), or ScrollEnded for
// a pinch that a scroll turned into: the scroll ends before it.
func (t *dmTracker) content(scale, x, y float32) (g dmGesture, phase platform.ScrollPhase, dx, dy, ratio float32) {
	if scale == 0 || dmSame(scale, t.scale) && x == t.x && y == t.y {
		return dmIdle, platform.ScrollNoPhase, 0, 0, 1
	}
	// DirectManipulation may take a slow pinch for a scroll at first: a
	// scroll may turn into a pinch, never the other way.
	if dmSame(scale, 1) {
		if t.gesture == dmIdle {
			t.gesture = dmScroll
		}
	} else {
		t.gesture = dmPinch
	}
	switch {
	case t.gesture == dmScroll && t.held:
		phase = platform.ScrollMoved
	case t.gesture == dmScroll:
		t.held, phase = true, platform.ScrollBegan
	case t.gesture == dmPinch && t.held:
		t.held, phase = false, platform.ScrollEnded
	}
	g, dx, dy, ratio = t.gesture, x-t.x, y-t.y, scale/t.scale
	t.scale, t.x, t.y = scale, x, y
	return g, phase, dx, dy, ratio
}

// dmSame tells whether two scales differ by no more than rounding.
func dmSame(a, b float32) bool {
	const epsilon = 0.00001
	return math.Abs(float64(a-b)) < epsilon*math.Max(math.Max(math.Abs(float64(a)), math.Abs(float64(b))), epsilon)
}

// dmHandler is the IDirectManipulationViewportEventHandler and the
// IDirectManipulationInteractionEventHandler of a surface's viewport.
type dmHandler struct {
	vtbl        *[6]uintptr
	interaction *[4]uintptr
	refs        int32
	d           *dmViewport
}

// dmViewport is a surface's viewport of DirectManipulation.
type dmViewport struct {
	s                         *surface
	manager, update, viewport uintptr
	handler                   *dmHandler
	cookie                    uint32
	tracker                   dmTracker
	// width and height are the viewport's, the surface's size in pixels.
	width, height int32
	// at is where on the surface the contact began, in pixels: the
	// pointer, which a touchpad's scrolling does not move.
	at point
	// interacting tells that a contact is on the touchpad, and moving that
	// the viewport runs, by the fingers or by inertia: the viewport is
	// updated at the display's refreshes meanwhile (tick).
	interacting, moving bool
	// sent counts the scroll and zoom events sent, for tests.
	sent    int
	stop    chan struct{}
	pending atomic.Bool
}

func initDM() {
	handler := func(this uintptr) *dmHandler { return dmHandlers[this] }
	// The interaction interface is the handler's second word.
	second := func(this uintptr) uintptr { return this - unsafe.Sizeof(uintptr(0)) }
	query := func(h *dmHandler, riid, out uintptr) uintptr {
		switch *(*GUID)(native(riid)) {
		case iidIUnknown, iidDirectManipulationViewportHandler:
			*(*uintptr)(native(out)) = uintptr(unsafe.Pointer(h))
		case iidDirectManipulationInteractionEvent:
			*(*uintptr)(native(out)) = uintptr(unsafe.Pointer(&h.interaction))
		default:
			*(*uintptr)(native(out)) = 0
			return eNoInterface
		}
		h.refs++
		return sOK
	}
	addRef := func(h *dmHandler) uintptr {
		h.refs++
		return uintptr(h.refs)
	}
	dmVtbl = [6]uintptr{
		syscall.NewCallback(func(this, riid, out uintptr) uintptr { return query(handler(this), riid, out) }),
		syscall.NewCallback(func(this uintptr) uintptr { return addRef(handler(this)) }),
		syscall.NewCallback(func(this uintptr) uintptr { return handler(this).release() }),
		// OnViewportStatusChanged(viewport, current, previous)
		syscall.NewCallback(func(this, viewport, current, previous uintptr) uintptr {
			if h := handler(this); h != nil && h.d != nil {
				h.d.statusChanged(int32(uint32(current)), int32(uint32(previous)))
			}
			return sOK
		}),
		// OnViewportUpdated(viewport)
		syscall.NewCallback(func(this, viewport uintptr) uintptr { return sOK }),
		// OnContentUpdated(viewport, content)
		syscall.NewCallback(func(this, viewport, content uintptr) uintptr {
			if h := handler(this); h != nil && h.d != nil && content != 0 {
				h.d.contentUpdated(content)
			}
			return sOK
		}),
	}
	dmInteractionVtbl = [4]uintptr{
		syscall.NewCallback(func(this, riid, out uintptr) uintptr {
			return query(handler(second(this)), riid, out)
		}),
		syscall.NewCallback(func(this uintptr) uintptr { return addRef(handler(second(this))) }),
		syscall.NewCallback(func(this uintptr) uintptr { return handler(second(this)).release() }),
		// OnInteraction(viewport, interaction)
		syscall.NewCallback(func(this, viewport, interaction uintptr) uintptr {
			if h := handler(second(this)); h != nil && h.d != nil {
				switch int32(uint32(interaction)) {
				case dmInteractionBegin:
					h.d.interacting = true
				case dmInteractionEnd:
					h.d.interacting = false
				}
				h.d.tick()
			}
			return sOK
		}),
	}
}

// newDMViewport makes the surface's viewport, or returns nil where
// DirectManipulation is missing: touchpads then scroll by the wheel
// messages Windows makes of their moves.
func newDMViewport(s *surface) *dmViewport {
	dmOnce.Do(initDM)
	var manager uintptr
	if hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidDirectManipulationManager)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidDirectManipulationManager)), uintptr(unsafe.Pointer(&manager))); failed(hr) || manager == 0 {
		return nil
	}
	d := &dmViewport{s: s, manager: manager, tracker: newDMTracker()}
	ok := false
	defer func() {
		if !ok {
			d.close()
		}
	}()
	if hr := comCall(manager, dmManagerGetUpdateManager, uintptr(unsafe.Pointer(&iidDirectManipulationUpdateManager)), uintptr(unsafe.Pointer(&d.update))); failed(hr) || d.update == 0 {
		return nil
	}
	if hr := comCall(manager, dmManagerCreateViewport, 0, s.hwnd, uintptr(unsafe.Pointer(&iidDirectManipulationViewport)), uintptr(unsafe.Pointer(&d.viewport))); failed(hr) || d.viewport == 0 {
		return nil
	}
	if failed(comCall(d.viewport, dmViewportActivateConfiguration, dmConfiguration)) ||
		failed(comCall(d.viewport, dmViewportSetViewportOptions, dmManualUpdate)) {
		return nil
	}
	d.width, d.height = 1000, 1000 // until the surface has a size (resize)
	r := rect{Right: d.width, Bottom: d.height}
	if failed(comCall(d.viewport, dmViewportSetViewportRect, uintptr(unsafe.Pointer(&r)))) {
		return nil
	}
	h := &dmHandler{vtbl: &dmVtbl, interaction: &dmInteractionVtbl, refs: 1, d: d}
	dmHandlers[uintptr(unsafe.Pointer(h))] = h
	d.handler = h
	if failed(comCall(d.viewport, dmViewportAddEventHandler, s.hwnd, uintptr(unsafe.Pointer(h)), uintptr(unsafe.Pointer(&d.cookie)))) {
		d.cookie = 0
		return nil
	}
	if failed(comCall(manager, dmManagerActivate, s.hwnd)) {
		return nil
	}
	if failed(comCall(d.viewport, dmViewportEnable)) {
		comCall(manager, dmManagerDeactivate, s.hwnd)
		return nil
	}
	ok = true
	return d
}

// close lets go of the viewport, as its surface's window is destroyed.
func (d *dmViewport) close() {
	if d == nil {
		return
	}
	d.interacting, d.moving = false, false
	d.tick()
	if d.viewport != 0 {
		if d.cookie != 0 {
			comCall(d.viewport, dmViewportStop)
			comCall(d.viewport, dmViewportRemoveEventHandler, uintptr(d.cookie))
			d.cookie = 0
		}
		comCall(d.viewport, dmViewportAbandon)
		if d.manager != 0 {
			comCall(d.manager, dmManagerDeactivate, d.s.hwnd)
		}
	}
	if h := d.handler; h != nil {
		h.d = nil
		h.release() // newDMViewport's reference
		d.handler = nil
	}
	release(d.viewport)
	release(d.update)
	release(d.manager)
	d.viewport, d.update, d.manager = 0, 0, 0
}

// release lets go of a reference to h: once none is left, of h.
func (h *dmHandler) release() uintptr {
	if h.refs--; h.refs == 0 {
		delete(dmHandlers, uintptr(unsafe.Pointer(h)))
	}
	return uintptr(h.refs)
}

// resize gives the viewport the surface's size, in pixels.
func (d *dmViewport) resize(width, height int32) {
	if d == nil || d.viewport == 0 || width <= 0 || height <= 0 || width == d.width && height == d.height {
		return
	}
	d.width, d.height = width, height
	if failed(comCall(d.viewport, dmViewportStop)) {
		return
	}
	r := rect{Right: width, Bottom: height}
	comCall(d.viewport, dmViewportSetViewportRect, uintptr(unsafe.Pointer(&r)))
}

// hitTest takes DM_POINTERHITTEST: a touchpad's contact goes to the
// viewport, unless the page of a web view is under the pointer, which
// takes its wheel messages. Touch screens' fingers go on as WM_POINTER
// messages (pointerMessage).
func (d *dmViewport) hitTest(wp uintptr) {
	if d == nil || d.viewport == 0 || !has(procGetPointerType) {
		return
	}
	id := uint32(loword(wp))
	var kind uint32
	if r, _, _ := procGetPointerType.Call(uintptr(id), uintptr(unsafe.Pointer(&kind))); r == 0 || kind != ptTouchpad {
		return
	}
	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procScreenToClient.Call(d.s.hwnd, uintptr(unsafe.Pointer(&pt)))
	if s := d.s; s.layer != nil {
		if v := s.webViewAt(s.toDIP(pt.X), s.toDIP(pt.Y)); v != nil && !v.closed && !v.opts.ScrollToContainer {
			return
		}
	}
	d.at = pt
	comCall(d.viewport, dmViewportSetContact, uintptr(id))
}

func (d *dmViewport) statusChanged(current, previous int32) {
	d.moving = current == dmRunning || current == dmInertia
	reset, ended := d.tracker.status(current, previous)
	if ended {
		d.scrollEnded()
	}
	if reset {
		d.zoomToRect(0, 0, false)
	}
	d.tick()
}

// scrollEnded tells the content that the fingers of a scroll left the
// touchpad, before the inertia if one follows.
func (d *dmViewport) scrollEnded() {
	s := d.s
	s.send(platform.SurfaceEvent{Kind: platform.PointerScroll, X: s.toDIP(d.at.X), Y: s.toDIP(d.at.Y), Precise: true, Phase: platform.ScrollEnded, Mods: mods()})
}

// zoomToRect moves the content so that the viewport shows it from (x, y),
// in pixels, at once or animated.
func (d *dmViewport) zoomToRect(x, y float32, animate bool) {
	if dmZoomToRect == nil {
		fn := *(*uintptr)(unsafe.Add(native(*(*uintptr)(native(d.viewport))), dmViewportZoomToRect*int(unsafe.Sizeof(uintptr(0)))))
		purego.RegisterFunc(&dmZoomToRect, fn)
	}
	var a int32
	if animate {
		a = 1
	}
	dmZoomToRect(d.viewport, x, y, x+float32(d.width), y+float32(d.height), a)
}

func (d *dmViewport) contentUpdated(content uintptr) {
	var m [6]float32
	if failed(comCall(content, dmContentGetContentTransform, uintptr(unsafe.Pointer(&m[0])), 6)) {
		return
	}
	g, phase, dx, dy, ratio := d.tracker.content(m[0], m[4], m[5])
	if g == dmIdle {
		return
	}
	d.sent++
	s := d.s
	x, y := s.toDIP(d.at.X), s.toDIP(d.at.Y)
	switch g {
	case dmScroll, dmFling:
		// The content follows the fingers: moving it down scrolls up.
		scale := 96 / float64(s.dpi())
		s.send(platform.SurfaceEvent{Kind: platform.PointerScroll, X: x, Y: y, DX: -float64(dx) * scale, DY: -float64(dy) * scale,
			Precise: true, Momentum: g == dmFling, Phase: phase, Mods: mods()})
	case dmPinch:
		if phase == platform.ScrollEnded {
			d.scrollEnded()
		}
		s.send(platform.SurfaceEvent{Kind: platform.PointerZoom, X: x, Y: y, Scale: float64(ratio), Mods: mods()})
	}
}

// tick updates the viewport at the display's refreshes while a contact is
// on the touchpad or the content moves, as Chromium does at its
// compositor's frames.
func (d *dmViewport) tick() {
	on := (d.interacting || d.moving) && d.update != 0
	if on == (d.stop != nil) {
		return
	}
	if !on {
		close(d.stop)
		d.stop = nil
		return
	}
	stop := make(chan struct{})
	d.stop = stop
	period := time.Second / 60
	if hz := d.s.RefreshRate(); hz >= 30 && hz <= 500 {
		period = time.Duration(float64(time.Second) / hz)
	}
	b := d.s.w.b
	go func() {
		t := time.NewTicker(period)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				if d.pending.CompareAndSwap(false, true) {
					b.post(d.updateNow)
				}
			}
		}
	}()
}

// updateNow moves the viewport's content to where the fingers and its
// inertia have it now, which calls back contentUpdated.
func (d *dmViewport) updateNow() {
	d.pending.Store(false)
	if d.stop != nil && d.update != 0 {
		comCall(d.update, dmUpdate, 0)
	}
}
