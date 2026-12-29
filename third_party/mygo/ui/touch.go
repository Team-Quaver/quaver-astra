package ui

import (
	"math"
	"runtime"
	"slices"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// A finger on a touch screen presses what it touches, as a mouse does,
// until it moves. Then it pans what scrolls under it along the way it went,
// as UIKit's scroll views and Android's do, and the press ends without a
// click; or, for what follows the pointer that way (a slider, an element
// with OnPointer), drags it. Past the content's ends the content follows
// less and less far, and goes back as the finger lifts (overscrollKind).
// Lifted while it moves, it flings the content on, which slows down as
// the system's scroll views do: as UIKit's decelerates on iOS
// (UIScrollView.DecelerationRate.normal), along OverScroller's spline on
// Android (touch_spline.go). Held still it long-presses.
//
// Desktops send no touches: a window has fingers (engine.touch) only
// where the platform has touch screens (touch_mobile.go sets newTouch),
// or once a Tester's finger lands, for apps of desktops not to link this.

// overscroll is how content goes past its ends under a finger.
type overscroll uint8

const (
	// overscrollNone stops it at them, as in browsers, whose pages have
	// their own.
	overscrollNone overscroll = iota
	// overscrollBounce has it follow the finger less and less far, and
	// spring back, as iOS's scroll views.
	overscrollBounce
	// overscrollStretch does so over a shorter way, as Android's content
	// yields at its edges.
	overscrollStretch
)

// overscrollKind is the overscroll of the system's scroll views; tests set
// it.
var overscrollKind = func() overscroll {
	switch runtime.GOOS {
	case "ios":
		return overscrollBounce
	case "android":
		return overscrollStretch
	}
	return overscrollNone
}()

const (
	// touchHistory is how many of a finger's last samples tell its speed,
	// over touchHorizon at most; a finger that went touchStopped without
	// moving stopped. Android's VelocityTracker's.
	touchHistory = 20
	touchHorizon = 100 * time.Millisecond
	touchStopped = 40 * time.Millisecond
	// touchSlop is how far a finger moves, in DIPs, before it pans rather
	// than presses: UIKit's and Android's touch slop, about a millimeter,
	// where the system tells none (fingers.slop).
	touchSlop = 8
	// flingDecay is how much of its speed a fling keeps each millisecond,
	// UIKit's normal deceleration; flingStop the speed, in DIPs a second,
	// under which it stops. Android's flings follow a spline instead
	// (androidSpline).
	flingDecay = 0.998
	flingStop  = 20
	// pressDelay is how long a finger on what scrolls waits before it
	// presses, Android's tap timeout: a drag that starts sooner scrolls,
	// pressing nothing, as UIKit's scroll views delay their content's
	// touches.
	pressDelay = 100 * time.Millisecond
	// longPressDelay is how long a finger stays before it long-presses, as
	// UIKit's long press recognizer, where the system tells none
	// (fingers.longPressDelay).
	longPressDelay = 500 * time.Millisecond
	// springOmega is how fast overscrolled content springs back, in
	// radians a second: critically damped, about half a second, as a
	// UIScrollView's bounce.
	springOmega = 14.14
	// bounceSpeed is the fastest content hits an end, in DIPs a second.
	bounceSpeed = 4000
	// indicatorHold is how long scroll indicators show after the content
	// last moved, and indicatorFade how long they take to go.
	indicatorHold = 700 * time.Millisecond
	indicatorFade = 250 * time.Millisecond
	// touchReach is how far from a finger's center, in DIPs, it takes what
	// it nearly touches: fingers are wide, and a small button narrower, as
	// UIKit's hit test and Android's touch delegates allow for.
	touchReach = 14
	// edgeReach is how far from the left edge a finger starts iOS's swipe
	// back, and swipeThrow how fast, in DIPs a second, a swipe goes back
	// however far it went.
	edgeReach  = 24
	swipeThrow = 500
	// refreshPull is how far a finger pulls content past its top, as it
	// shows, to refresh; refreshing, the content rests that far down.
	// Android's indicator comes as far instead (swipeRefreshPull,
	// refreshDistance).
	refreshPull = 60
)

// touchExt is what an element does with fingers beyond the pointer's
// presses (nodeExt.touch).
type touchExt struct {
	onLongPress func()
	// drags is the way its OnPointer follows a finger (DragAxis);
	// onPinch hears two fingers pinch (OnPinch).
	drags panAxes
	// dragWhere says where it follows one whichever way (DragWhere).
	dragWhere func(x, y float32) bool
	// dragAxis says DragAxis gave drags, which a mouse then follows too.
	dragAxis        bool
	alwaysBounce    bool
	keyboardDismiss bool
	onPinch         func(Pinch)
	// refreshing and onRefresh are a pull to refresh's (PullToRefresh).
	refreshing *Signal[bool]
	onRefresh  func()
}

// touchOf returns what id does with fingers, made on first use.
func (e *engine) touchOf(id nodeID) *touchExt {
	x := e.x(id)
	if x.more.touch == nil {
		x.moreOf().touch = &touchExt{}
	}
	return x.more.touch
}

// DragAxis says the element's OnPointer follows the pointer along axes:
// s.Horizontal, s.Vertical, or, with both or no axis, along both axes.
// On a touch screen a finger moving along a claimed axis on it, or on an
// element inside it that takes presses, moves it rather than what scrolls
// around it, and one moving across an unclaimed axis scrolls that. An
// OnPointer that claims no axis at all gives both to what scrolls around
// it, whatever the element's shape (#4416). A mouse pressing an element
// inside it moves it too, once it goes along a claimed axis, unless that
// element follows the pointer itself, as a slider or text to select: the
// element then hears no click.
func (el Element) DragAxis(axes ...style.Axis) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		if e.dragAround == nil {
			e.dragAround = e.mouseDragAround
		}
		t := e.touchOf(id)
		t.dragAxis = true
		t.drags = dragPanAxes(axes)
	}
	return el
}

// dragPanAxes returns the axes of DragAxis as panAxes: panX for
// s.Horizontal, panY for s.Vertical, or panX|panY for both or none.
func dragPanAxes(axes []style.Axis) panAxes {
	var p panAxes
	for _, a := range axes {
		switch a {
		case style.Horizontal:
			p |= panX
		case style.Vertical:
			p |= panY
		}
	}
	if p == 0 {
		p = panX | panY
	}
	return p
}

// DragWhere says where in the element its OnPointer follows a finger on a
// touch screen: where fn reports true for a finger landing at (x, y) in its
// box, as PointerEvent's X and Y, the element takes the finger at once and
// follows it whichever way it goes. Elsewhere a finger pans what scrolls
// there, the element itself with OnScroll or what is around it, as over a
// text, but along the axes DragAxis claims. So a widget that draws all of
// itself scrolls under a finger, and still has one drag the thumb of its
// scroll bar:
//
//	ui.Box().OnPointer(v.pointer).OnScroll(v.scroll).DragWhere(v.onThumb)
//
// fn runs as a finger lands, on the main thread, and only tests. A mouse and
// a pen drag all of the element, as without it.
func (el Element) DragWhere(fn func(x, y float32) bool) Element {
	if id := el.node(); id != 0 {
		el.c.e.touchOf(id).dragWhere = fn
	}
	return el
}

// OnLongPress runs fn when a finger holds the element still for half a
// second, on a touch screen, or as long as the system's long press takes
// where the user sets it (Android's): the press then clicks nothing as it
// lifts.
func (el Element) OnLongPress(fn func()) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		e.touchOf(id).onLongPress = fn
		e.n(id).flags |= flagClickable
	}
	return el
}

// AlwaysBounce lets a finger pull a scroll container or List past its ends
// along the axes it scrolls even when the content fits. It bounces on iOS
// and stretches on Android. It has no effect on systems without overscroll.
func (el Element) AlwaysBounce() Element {
	if id := el.node(); id != 0 && overscrollKind != overscrollNone {
		el.c.e.touchOf(id).alwaysBounce = true
	}
	return el
}

// KeyboardDismiss clears focus and dismisses the software keyboard when a
// finger begins panning inside the element.
func (el Element) KeyboardDismiss() Element {
	if id := el.node(); id != 0 {
		el.c.e.touchOf(id).keyboardDismiss = true
	}
	return el
}

// PullToRefresh lets a finger pull a scroll container's content past its
// top to refresh it, as with iOS's UIRefreshControl and Android's swipe to
// refresh: an indicator shows, spinning while refreshing is true. A pull
// far enough sets refreshing and runs fn, which fetches what is new and
// sets refreshing to false once it has it (from another goroutine with
// Context.Post), which sends the indicator away. Setting it to true shows
// the indicator.
//
//	ui.ScrollView().PullToRefresh(app.refreshing, func() {
//		go func() {
//			items := fetch()
//			c.Post(func() { app.items.Set(items); app.refreshing.Set(false) })
//		}()
//	})
func (el Element) PullToRefresh(refreshing *Signal[bool], fn func()) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	t := e.touchOf(id)
	t.refreshing, t.onRefresh = refreshing, fn
	first := true
	bindBool(refreshing, func(bool) {
		if first {
			first = false
			return
		}
		if e.touch != nil && e.n(id).flags&flagRemoved == 0 {
			e.touch.settle(id)
		}
	})
	return el
}

// fingers is what fingers do in a window: the engine's toucher.
type fingers struct {
	e  *engine
	t  touchPan
	fl fling
	// over is what fingers took past their ends, and what shows scroll
	// indicators, by container; bouncing are those springing back, caught
	// those a finger caught as they did.
	over     map[nodeID]*overState
	bouncing []nodeID
	caught   []nodeID
	stepAt   time.Time
	// cancels are the press delay's and the long press's timers.
	pressTimer, holdTimer func()
	// backOn is what the surface was last told of the back.
	backOn, backTold bool
	// titleScrollY is what the surface was last told of the page's scroll.
	titleScrollY    float64
	titleScrollTold bool
	// tx is the handles and the edit menu of the text a finger edits
	// (touch_text.go).
	tx touchText
	// back is Router's back-swipe handler, registered by Router.View so
	// apps without a Router do not link it (router_swipe.go).
	back backSwiper
}

// overState is what a container shows past its ends: raw is how far the
// finger went past them, over how far the content shows (rubber-banded),
// v how fast it springs back, on each axis, 0 across and 1 down.
type overState struct {
	gen       uint32
	raw, over [2]float32
	v         [2]float32
	// shown is the over that last painted where content stretches
	// rather than moves (overscrollStretch).
	shown     [2]float32
	barsUntil time.Time
	// fired says a pull refreshed, as the finger lifted; thrown that a
	// fling took it past its ends, not a finger, which shows no pull to
	// refresh's indicator.
	fired, thrown bool
	// layer caches the container's unstretched content in a temporary GPU
	// canvas while Android's overscroll stretch is active, so stretch
	// frames composite one transformed quad instead of re-rasterizing
	// clip masks under a changing non-uniform scale every frame.
	layer *stretchLayer
	// swipe is how Android's pull to refresh indicator moves and looks
	// (touch_swiperefresh.go).
	swipe swipeState
}

// stretchLayer is a temporary GPU layer caching a scroll container's
// unstretched interior while Android's overscroll stretch is active.
type stretchLayer struct {
	img     *scene.Image
	x0, y0  float32
	w, h    int
	scale   float32
	sx, sy  float32
	theme   *Theme
	atlases [2]uint64
	drawn   bool
	// fleeting is effectState.fleeting.
	fleeting bool
	// apart says the container holds what no layer can show (a native
	// hole or backdrop effect), so stretch falls back to painting flat.
	apart bool
}

func (l *stretchLayer) drop() {
	if l != nil && l.img != nil {
		l.img.Transient = true
		l.img = nil
	}
}

// touchPan is the finger on the screen.
type touchPan struct {
	down    bool
	panning bool
	// swallow drops what the finger does: it went down to stop a fling,
	// or long-pressed, which takes no tap. caught says it stopped a fling:
	// past the slop it pans as any finger does.
	swallow, caught bool
	// waiting is a press held back until pressDelay passed, on what
	// scrolls, with its clicks.
	waiting bool
	clicks  int
	x0, y0  float32 // where it went down
	lx, ly  float32 // where it was last
	// target is what the finger pans, and axes the way it locked to.
	target nodeID
	axes   panAxes
	// swipeTarget is the Android pull to refresh at its top when the
	// finger landed, until the finger scrolls the content.
	swipeTarget nodeID
	// holds is the element waiting for a long press.
	holds nodeID
	// grabs says it landed where what it pressed follows it whichever way
	// it goes (DragWhere).
	grabs bool
	// taker is the pressed element that took the finger past the slop:
	// it keeps it until the finger lifts, whichever way it goes on.
	taker nodeID
	// edge says it swipes back from the screen's edge, and edgeRTL
	// whether it started from the right edge.
	edge, edgeRTL bool
	// lifted says it long-pressed what drags a value (Element.Drag): its
	// moves drag it as the pointer's do.
	lifted bool
	// selecting says it long-pressed a word of a text input or a text that
	// can be selected, whose press it holds: its moves extend the selection.
	selecting bool
	// aimX and aimY are how far from the finger what it took is.
	aimX, aimY float32
	samples    [touchHistory]touchSample
	n          int
	// hostTimed tells that samples hold the host's times of the events
	// (SurfaceEvent.TouchTime), not the window clock's.
	hostTimed bool
}

type touchSample struct {
	t    time.Time
	x, y float32
}

// fling is content going on after a finger lifted as it panned.
type fling struct {
	on     bool
	target nodeID
	x, y   float32
	vx, vy float32 // DIPs a second
	at     time.Time
	// spline is each axis's way along OverScroller's spline from at, on
	// Android; iOS's flings decay instead.
	spline [2]splineAxis
}

// enableTouch has the window follow fingers.
func (e *engine) enableTouch() {
	if e.touch == nil {
		e.touch = newFingers(e)
		if routerSwipes != nil {
			// A Router may be in the view already.
			routerSwipes(e)
		}
		// What fingers show paints, and what they tell, in the next frame.
		e.mark(e.root, dirtyPaint)
	}
}

func newFingers(e *engine) toucher {
	f := &fingers{e: e, over: map[nodeID]*overState{}}
	e.on(platform.SurfaceScrollToTop, func(platform.SurfaceEvent) bool { f.scrollToTop(); return false })
	e.on(platform.SurfaceScrollsAt, func(ev platform.SurfaceEvent) bool {
		return f.takesVerticalDrag(float32(ev.X), float32(ev.Y), float32(ev.DY))
	})
	e.afterFrame(f.tellBack)
	e.afterFrame(f.tellTitleScroll)
	return f
}

func (f *fingers) setBackSwiper(s backSwiper) bool {
	if f.back != nil {
		return false
	}
	f.back = s
	return true
}

func (f *fingers) clearBackSwipe() {
	if f.back != nil {
		f.back.clear()
	}
}

func (f *fingers) resetTitleScroll() { f.titleScrollTold = false }

// surface reads the insets of a phone's surface.
func (f *fingers) surface(s platform.Surface) {
	if in, ok := s.(platform.InsetSurface); ok {
		f.e.setInsets(in.Insets())
	}
	if r, ok := s.(platform.ReservedSurface); ok {
		f.e.setReserved(r.Reserved())
	}
}

// lowMemory lets go of the text shaped, which the next frames shape again.
func (f *fingers) lowMemory() {
	for id, o := range f.over {
		if o.layer != nil {
			if o.layer.drawn && f.overOf(id) != nil {
				f.e.forgetPaint(id)
			}
			o.layer.drop()
			o.layer = nil
		}
	}
	f.e.text.Forget()
}

// slop is how far a finger moves, in DIPs, before it pans rather than
// presses: the system's (Android's ViewConfiguration), else touchSlop.
func (f *fingers) slop() float32 {
	if s := f.e.touchCfg.Slop; s > 0 {
		return float32(s)
	}
	return touchSlop
}

// pagingSlop is how far a finger moves across before what drags across
// over a list, as a pager, takes it: the system's, else twice the slop, as
// Android's paging touch slop.
func (f *fingers) pagingSlop() float32 {
	if s := f.e.touchCfg.PagingSlop; s > 0 {
		return float32(s)
	}
	return 2 * f.slop()
}

// pagesOver reports whether a finger at x, y going across by dx is on
// what drags across only (DragAxis(s.Horizontal)), as a pager's pages,
// inside what scrolls down.
func (f *fingers) pagesOver(x, y, dx float32) bool {
	d := f.dragAlong(x, y, panX, dx)
	if d == 0 || f.e.ext[d].more.touch.drags&panY != 0 {
		return false
	}
	id, _ := f.panTarget(x, y, panY)
	return id != 0
}

// longPressDelay is how long a finger stays before it long-presses: the
// system's, which Android's users set in its accessibility settings,
// else longPressDelay.
func (f *fingers) longPressDelay() time.Duration {
	if ms := f.e.touchCfg.LongPress; ms > 0 {
		return time.Duration(ms) * time.Millisecond
	}
	return longPressDelay
}

// now is the time of the window's clock.
func (f *fingers) now() time.Time { return f.e.clock() }

// pointer handles a pointer event of a finger.
func (f *fingers) pointer(ev *platform.SurfaceEvent) bool {
	e := f.e
	t := &f.t
	f.aim(ev)
	x, y := float32(ev.X), float32(ev.Y)
	switch ev.Kind {
	case platform.PointerDown:
		f.stopTimers()
		*t = touchPan{down: true, x0: x, y0: y, lx: x, ly: y, aimX: t.aimX, aimY: t.aimY}
		t.sample(f.now(), ev.TouchTime, x, y)
		if h := f.handleAt(x, y); h != handleNone {
			// A text handle takes the finger before what is under it;
			// the edit menu goes while it drags.
			f.holdHandle(h)
			return true
		}
		if overscrollKind == overscrollStretch {
			if id, _ := f.panTarget(x, y, panY); id != 0 && f.pulls(id) && f.atStart(id, panY) {
				t.swipeTarget = id
			}
		}
		f.textDown()
		f.catchBounces()
		if f.fl.on {
			// A finger stops content flinging, and taps nothing.
			f.fl.on = false
			t.swallow, t.caught = true, true
			return true
		}
		t.clicks = max(ev.Clicks, 1)
		presses := f.pressedAt(x, y)
		if t.grabs = f.dragsWhere(presses, x, y); t.grabs {
			// It drags from here: held still, it chooses no word.
			f.pressNow()
			return true
		}
		if t.holds = f.longPressTarget(x, y); t.holds != 0 {
			f.holdTimer = e.schedule(f.longPressDelay(), f.longPress)
		}
		if f.overScroller(x, y) {
			t.waiting = true
			if f.scrollsItself(presses) {
				// An editor waits for the finger to lift: its press moves the
				// caret and takes the focus, for which a phone shows its
				// keyboard, and a finger may rest before it scrolls.
				return true
			}
			f.pressTimer = e.schedule(pressDelay, func() {
				f.pressTimer = nil
				if t.down && t.waiting {
					t.waiting = false
					f.pressNow()
				}
			})
			return true
		}
		return false
	case platform.PointerMove:
		if !t.down {
			return false
		}
		if f.tx.held != handleNone {
			f.dragHandle(x, y)
			return true
		}
		if t.lifted || t.taker != 0 && t.taker == e.pressed {
			return false
		}
		if t.selecting {
			// The press it holds follows, the magnifier over it; the menu
			// comes back as it lifts.
			t.lx, t.ly = x, y
			f.hideEditMenu()
			e.ptr = PointerTouch
			e.pointerMoved(Point{x, y}, e.mods)
			f.magnify(x, y)
			return true
		}
		if t.swallow {
			if !t.caught || math.Hypot(float64(x-t.x0), float64(y-t.y0)) < float64(f.slop()) {
				return true
			}
			t.swallow, t.caught = false, false
		}
		if t.edge {
			t.sample(f.now(), ev.TouchTime, x, y)
			t.lx, t.ly = x, y
			if e.width > 0 && f.back != nil {
				d := x - t.x0
				if t.edgeRTL {
					d = -d
				}
				f.back.to(d / e.width)
			}
			return true
		}
		if !t.panning {
			dx, dy := x-t.x0, y-t.y0
			if math.Hypot(float64(dx), float64(dy)) < float64(f.slop()) {
				return t.waiting || t.grabs
			}
			f.stopHold()
			axis := panY
			if abs32(dx) > abs32(dy) {
				axis = panX
			}
			if axis == panX && f.startEdgeSwipe(dx) {
				t.sample(f.now(), ev.TouchTime, x, y)
				t.lx, t.ly = x, y
				if e.width > 0 && f.back != nil {
					d := dx
					if t.edgeRTL {
						d = -d
					}
					f.back.to(d / e.width)
				}
				return true
			}
			if t.grabs && e.pressed != 0 {
				t.taker = e.pressed
				return false
			}
			if axis == panX && f.pagesOver(t.x0, t.y0, dx) && (abs32(dx) <= f.pagingSlop() || abs32(dx) <= 2*abs32(dy)) {
				// What drags across over a list takes a finger, as
				// ViewPager does, past the paging slop and going twice as
				// far across as down: else the list scrolls.
				if abs32(dy) < f.slop() {
					return t.waiting
				}
				axis = panY
			}
			toward := dy
			if axis == panX {
				toward = dx
			}
			if d := f.dragAlong(t.x0, t.y0, axis, toward); d != 0 && d != e.pressed {
				// What drags that way around what the finger pressed
				// takes it, as a row a finger swipes aside.
				if t.waiting {
					t.waiting = false
					f.stopTimers()
				} else {
					f.cancelPress()
				}
				f.pressOn(d)
				t.taker = d
				return false
			}
			if f.dragsPress(axis) {
				t.taker = e.pressed
				return false
			}
			t.panning = true
			if t.waiting {
				t.waiting = false // it never pressed
				f.stopTimers()
				f.unhover()
			} else {
				f.cancelPress()
			}
			t.target, t.axes = f.panTarget(t.x0, t.y0, axis)
			f.dismissKeyboardOnPan(t.x0, t.y0)
			// From where it went down, past the slop: the content does
			// not jump.
			t.lx, t.ly = x, y
		}
		dx, dy := t.lx-x, t.ly-y
		t.lx, t.ly = x, y
		t.sample(f.now(), ev.TouchTime, x, y)
		f.pan(t.target, t.axes, t.x0, t.y0, dx, dy, false)
		return true
	case platform.PointerUp, platform.PointerCancel:
		if !t.down {
			return false
		}
		if f.tx.held != handleNone {
			t.down = false
			f.releaseHandle()
			return true
		}
		if ev.Canceled || ev.Kind == platform.PointerCancel {
			f.cancel()
			return true
		}
		was := *t
		t.down, t.waiting, t.holds, t.lifted, t.selecting = false, false, 0, false, false
		f.stopTimers()
		f.releaseCaught(&was)
		if was.selecting {
			// It ends the press without a click, and the menu shows over
			// what it chose.
			t.lx, t.ly = x, y
			f.cancelPress()
			f.touchSurface(func(s platform.TouchSurface) { s.HideMagnifier() })
			if e.focused != 0 {
				f.wordChosen(e.focused)
			}
			return true
		}
		if was.lifted {
			if g := e.gesture; g != nil && g.dragging() {
				// It drops what it drags, as the pointer's release does.
				return false
			}
			// Held and let go where it was: no click, but the menu
			// of what it held, as iOS's long press shows it.
			f.cancelPress()
			if xe := e.ext[was.holds]; xe != nil && xe.more.onMenu != nil {
				e.contextMenu(was.holds, Point{x, y}, false)
			}
			return true
		}
		if was.swallow {
			return true
		}
		if was.edge {
			t.lift(f.now(), ev.TouchTime, x, y)
			vx, _ := t.velocity()
			// The finger's speed: velocity is the content's way.
			f.endEdgeSwipe(was, x, -vx)
			return true
		}
		if was.waiting || was.grabs && was.taker == 0 {
			// A tap is where the finger landed, however it wavered since: an
			// editor would select what it went over.
			ev.X, ev.Y = float64(t.x0), float64(t.y0)
		}
		if was.waiting || !was.panning {
			if was.grabs {
				// Leave the release to the window, without a text tap.
				return false
			}
			tap := f.tx.tap
			if was.waiting {
				// A tap quicker than the delay: it presses, and lets go.
				f.pressNow()
			}
			// Release and click synchronously, then inspect this tap's
			// press target and focus before any queued touch event can
			// overwrite them.
			pressed, countAt := e.pressed, e.countAt
			e.pointerUp(Point{float32(ev.X), float32(ev.Y)}, ev.Button, ev.Canceled, Modifiers(ev.Mods))
			e.pointerIn = false
			e.setHover(0)
			if !e.closed && !e.closing {
				e.handle(func() { f.textTapped(tap, pressed, countAt) })
			}
			return true
		}
		t.lift(f.now(), ev.TouchTime, x, y)
		vx, vy := t.velocity()
		if was.axes&panX == 0 {
			vx = 0
		}
		if was.axes&panY == 0 {
			vy = 0
		}
		if o := f.overOf(was.target); o != nil && o.raw != ([2]float32{}) {
			if tx := e.ext[was.target]; tx != nil && tx.more.touch != nil && tx.more.touch.refreshing != nil &&
				(overscrollKind != overscrollStretch || was.swipeTarget == was.target) &&
				-o.over[1] >= refreshDistance() && !tx.more.touch.refreshing.Peek() {
				o.fired = true
				f.haptic("light")
				r := tx.more.touch
				e.handle(func() {
					r.refreshing.Set(true)
					if r.onRefresh != nil {
						r.onRefresh()
					}
				})
			}
			// The content moves slower than the finger, on the band.
			f.startBounce(was.target, vx*o.bandSlope(0, f.e, was.target), vy*o.bandSlope(1, f.e, was.target))
		} else if e.snap != nil && e.snap.lifted(was.target, vx, vy) {
			// It snaps paged: it glides to its next place, not flung on.
		} else if vx, vy, ok := flingSpeed(vx, vy, e.touchCfg); ok {
			// Reduce motion keeps the fling: momentum the user threw is
			// no decoration, as UIKit's and Android's lists fling on.
			f.fl = fling{on: true, target: was.target, x: was.x0, y: was.y0, vx: vx, vy: vy, at: f.now()}
			if overscrollKind == overscrollStretch {
				f.fl.spline = [2]splineAxis{androidSpline(vx, e.scale), androidSpline(vy, e.scale)}
			}
			f.stepAt = f.now()
			e.fingersMove = true
			e.wake()
		}
		return true
	}
	return false
}

// aim moves a finger to what it nearly touches: a finger going down on
// nothing takes the nearest thing that takes presses within touchReach,
// and stays that far from where it is until it lifts.
func (f *fingers) aim(ev *platform.SurfaceEvent) {
	t := &f.t
	switch {
	case ev.Kind == platform.PointerDown:
		t.aimX, t.aimY = f.nearestPressable(float32(ev.X), float32(ev.Y))
	case !t.down && ev.Kind != platform.PointerUp:
		t.aimX, t.aimY = 0, 0
	}
	ev.X += float64(t.aimX)
	ev.Y += float64(t.aimY)
}

// pressableOffsets are the 16 ring sample points around a touch point at
// touchReach/2 and touchReach, precomputed to avoid math.Sincos on each tap.
var pressableOffsets = func() [16][2]float32 {
	var out [16][2]float32
	k := 0
	for _, r := range [...]float32{touchReach / 2, touchReach} {
		for i := range 8 {
			sin, cos := math.Sincos(float64(i) * math.Pi / 4)
			out[k] = [2]float32{r * float32(cos), r * float32(sin)}
			k++
		}
	}
	return out
}()

// nearestPressable returns how far from x, y the nearest thing that takes
// presses is, within touchReach: nothing when something under it does.
func (f *fingers) nearestPressable(x, y float32) (dx, dy float32) {
	e := f.e
	takes := func(px, py float32) bool {
		id := e.hit(Point{px, py})
		return id != 0 && e.n(id).flags&flagDisabled == 0 && e.n(id).flags&(flagClickable|flagFocusable|flagTextInput) != 0
	}
	if takes(x, y) || f.overScroller(x, y) {
		return 0, 0
	}
	for _, o := range pressableOffsets {
		if takes(x+o[0], y+o[1]) {
			return o[0], o[1]
		}
	}
	return 0, 0
}

// stopTimers stops the press delay's and the long press's timers.
func (f *fingers) stopTimers() {
	if f.pressTimer != nil {
		f.pressTimer()
		f.pressTimer = nil
	}
	f.stopHold()
}

func (f *fingers) stopHold() {
	f.t.holds = 0
	if f.holdTimer != nil {
		f.holdTimer()
		f.holdTimer = nil
	}
}

// cancel ends a finger the system took away: what it held goes back, and
// it clicks nothing, throws nothing and refreshes nothing.
func (f *fingers) cancel() {
	was := f.t
	f.t = touchPan{}
	f.stopTimers()
	if was.edge && f.back != nil {
		f.back.giveUp()
	}
	f.releaseCaught(&was)
	if was.panning && f.overOf(was.target) != nil {
		f.startBounce(was.target, 0, 0)
	}
	if was.selecting {
		// The selection stays as the finger left it.
		f.t.lx, f.t.ly = was.lx, was.ly
		f.touchSurface(func(s platform.TouchSurface) { s.HideMagnifier() })
	}
	if !was.waiting {
		f.cancelPress()
	}
	f.e.wake()
}

// releaseCaught sends on what the finger stopped as it landed, but what it
// went on to pan, whose lift does.
func (f *fingers) releaseCaught(was *touchPan) {
	for _, id := range f.caught {
		if o := f.overOf(id); o != nil && (!was.panning || id != was.target) && (o.raw != ([2]float32{}) || o.over != ([2]float32{})) {
			f.startBounce(id, 0, 0)
		}
	}
	f.caught = f.caught[:0]
}

// follows reports whether id follows a finger itself, as a slider or an
// element given OnPointer does. A text that only selects does not: a
// finger pans over it, and held on it chooses a word, as before 1.0.
//
// Nor does an editor that scrolls what it draws itself (scrollsItself), or
// what says where it follows one (DragWhere, which dragsWhere asks as the
// finger lands), unless it says which way its OnPointer does (DragAxis).
func (f *fingers) follows(id nodeID) bool {
	xe := f.e.ext[id]
	if xe == nil || xe.more.onPointer == nil || xe.fingerPans {
		return false
	}
	t := xe.more.touch
	return t != nil && t.drags != 0 || !f.scrollsItself(id) && (t == nil || t.dragWhere == nil)
}

// pressedAt returns the element that a finger pressing at x, y presses, as
// pointerDown finds it, 0 for none.
func (f *fingers) pressedAt(x, y float32) nodeID {
	e := f.e
	id := e.hit(Point{x, y})
	if e.disabledIn(id, 0) {
		return 0
	}
	for id != 0 && e.n(id).flags&(flagClickable|flagFocusable|flagTextInput) == 0 {
		id = e.n(id).parent
	}
	return id
}

// dragsWhere reports whether id follows a finger landing at x, y whichever
// way it goes (DragWhere).
func (f *fingers) dragsWhere(id nodeID, x, y float32) bool {
	e := f.e
	xe := e.ext[id]
	if xe == nil || xe.more.onPointer == nil || xe.more.touch == nil || xe.more.touch.dragWhere == nil {
		return false
	}
	r, p := e.absRect(id), e.unpose(id, Point{x, y})
	fn, on := xe.more.touch.dragWhere, false
	e.handle(func() { on = fn(p.X-r.X, p.Y-r.Y) })
	return on
}

// handlesScroll reports whether id handles scrolling itself via OnScroll,
// rather than through a scroll container or virtual list.
func (f *fingers) handlesScroll(id nodeID) bool {
	xe := f.e.ext[id]
	return xe != nil && xe.scroll.appScroll && virtualList(xe) == nil
}

// scrollsItself reports whether id is an editor that scrolls what it
// draws in its OnScroll, as the code editor and a terminal.
func (f *fingers) scrollsItself(id nodeID) bool {
	return f.handlesScroll(id) && f.e.n(id).flags&flagTextInput != 0
}

// overScroller reports whether a finger at x, y is on what scrolls, whose
// press waits for pressDelay, rather than on what follows it itself, as a
// slider, which it presses at once.
func (f *fingers) overScroller(x, y float32) bool {
	e := f.e
	for id := e.pressHit(Point{x, y}); id != 0; id = e.n(id).parent {
		if f.scrollsItself(id) && e.n(id).flags&flagDisabled == 0 {
			return true
		}
		if f.follows(id) && e.n(id).flags&flagDisabled == 0 {
			return false
		}
		if f.handlesScroll(id) && e.n(id).flags&flagDisabled == 0 {
			return true
		}
		if v, h := f.scrollsAlong(id); v || h {
			return true
		}
	}
	return false
}

// scrollsAlong reports whether id scrolls down and across: it scrolls that
// way and its content overflows, or it allows a pull even when it fits.
func (f *fingers) scrollsAlong(id nodeID) (v, h bool) {
	e := f.e
	n, xe := e.n(id), e.ext[id]
	if n.kind == kindGroup || xe == nil {
		return false, false
	}
	bounce := overscrollKind != overscrollNone && xe.more.touch != nil && xe.more.touch.alwaysBounce
	pull := bounce || xe.more.touch != nil && xe.more.touch.refreshing != nil
	if vl := virtualList(xe); vl != nil {
		_, content, view := vl.bar()
		return content > view+0.5 || pull, false
	}
	sx, sy := e.style(id).scrolls()
	v = sy && (xe.scroll.contentH > n.h+0.5 || pull)
	h = sx && (xe.scroll.contentW > n.w+0.5 || bounce)
	return v, h
}

func (f *fingers) dismissKeyboardOnPan(x, y float32) {
	e := f.e
	if e.focused == 0 && e.textInput == 0 {
		return
	}
	for id := e.aroundDisabled(e.deepHit(Point{x, y})); id != 0; id = e.n(id).parent {
		if xe := e.ext[id]; xe != nil && xe.more.touch != nil && xe.more.touch.keyboardDismiss {
			e.ctx.Blur()
			return
		}
	}
}

// pressNow presses where a finger waited.
func (f *fingers) pressNow() {
	e, t := f.e, &f.t
	p := Point{t.x0, t.y0}
	e.ptr = PointerTouch
	e.pointerMoved(p, e.mods)
	e.pointerDown(p, 0, max(t.clicks, 1), e.mods)
}

// sample adds where the finger is: at the host's time of the event when
// it gives one, which phones do, so that events it queued and delivers
// together don't read as a fast fling, else at now. Samples of the two
// clocks never mix.
func (t *touchPan) sample(now time.Time, hostTime float64, x, y float32) {
	hostTimed := hostTime > 0
	if hostTimed {
		now = time.Unix(0, int64(hostTime*float64(time.Second)))
	}
	if hostTimed != t.hostTimed {
		t.n, t.hostTimed = 0, hostTimed
	}
	copy(t.samples[1:], t.samples[:len(t.samples)-1])
	t.samples[0] = touchSample{now, x, y}
	t.n = min(t.n+1, len(t.samples))
}

// lift adds where the finger lifted, as sample does, for velocity: but
// as Android's VelocityTracker leaves out ACTION_UP, which tells where
// the last move was, a lift where the finger last was adds no sample. It
// tells instead that the finger stopped, if it came over touchStopped
// after the last move by the host's times; by the window's clock, which
// moves by frames and is too coarse for that, over touchHorizon.
func (t *touchPan) lift(now time.Time, hostTime float64, x, y float32) {
	if t.n == 0 || t.samples[0].x != x || t.samples[0].y != y || (hostTime > 0) != t.hostTimed {
		t.sample(now, hostTime, x, y)
		return
	}
	stopped := touchHorizon
	if hostTime > 0 {
		now, stopped = time.Unix(0, int64(hostTime*float64(time.Second))), touchStopped
	}
	if now.Sub(t.samples[0].t) > stopped {
		t.n = 0
	}
}

// velocity is the finger's speed as its last samples tell, in DIPs a
// second the content moves: against the finger. As Android's
// VelocityTracker, it fits a quadratic to the samples of the last
// touchHorizon by least squares (LSQ2), a line to two, and none before a
// gap of touchStopped, where the finger stopped.
func (t *touchPan) velocity() (float32, float32) {
	if t.n < 2 {
		return 0, 0
	}
	var ts [touchHistory]float64
	var xs, ys [touchHistory]float64
	last := t.samples[0].t
	m := 0
	for i := 0; i < t.n; i++ {
		s := t.samples[i]
		if last.Sub(s.t) > touchHorizon {
			break
		}
		ts[m], xs[m], ys[m] = s.t.Sub(last).Seconds(), float64(s.x), float64(s.y)
		m++
	}
	vx, okx := lsqSlope(ts[:m], xs[:m])
	vy, oky := lsqSlope(ts[:m], ys[:m])
	if !okx || !oky {
		return 0, 0
	}
	return -float32(vx), -float32(vy)
}

// lsqSlope is the slope at 0 of the polynomial of degree 2, or 1 for two
// points, closest to the points t, x by least squares, as Android's
// LeastSquaresVelocityTrackerStrategy solves it without weights: false
// for fewer than two points or no single fit.
func lsqSlope(t, x []float64) (float64, bool) {
	n := len(t)
	if n < 2 {
		return 0, false
	}
	if n == 2 {
		if t[0] == t[1] {
			return 0, false
		}
		return (x[0] - x[1]) / (t[0] - t[1]), true
	}
	// The normal equations of x = b0 + b1·t + b2·t², solved by Cramer's
	// rule: t is in seconds, within a tenth of one, which keeps them well
	// conditioned in float64.
	var s [5]float64
	var r [3]float64
	for i := range n {
		p := 1.0
		for k := range 5 {
			s[k] += p
			if k < 3 {
				r[k] += p * x[i]
			}
			p *= t[i]
		}
	}
	det3 := func(a, b, c [3]float64) float64 {
		return a[0]*(b[1]*c[2]-b[2]*c[1]) - a[1]*(b[0]*c[2]-b[2]*c[0]) + a[2]*(b[0]*c[1]-b[1]*c[0])
	}
	r0, r1, r2 := [3]float64{s[0], s[1], s[2]}, [3]float64{s[1], s[2], s[3]}, [3]float64{s[2], s[3], s[4]}
	d := det3(r0, r1, r2)
	if math.Abs(d) <= 1e-9*s[0]*s[2]*s[4] {
		// The points are at too few times for a quadratic: a line.
		d1 := s[0]*s[2] - s[1]*s[1]
		if math.Abs(d1) <= 1e-9*s[0]*s[2] {
			return 0, false
		}
		return (s[0]*r[1] - s[1]*r[0]) / d1, true
	}
	// b1: the column of t replaced by r.
	b1 := det3([3]float64{s[0], r[0], s[2]}, [3]float64{s[1], r[1], s[3]}, [3]float64{s[2], r[2], s[4]})
	return b1 / d, true
}

// dragsPress reports whether the pressed element takes a finger drag along axis.
func (f *fingers) dragsPress(axis panAxes) bool {
	p := f.e.pressed
	if p == 0 {
		return false
	}
	return f.drags(p, f.t.x0, f.t.y0, axis)
}

// drags reports whether id takes a finger drag along axis rather than panning:
// claimed axes win; unclaimed ones yield when an ancestor scrolls along axis.
func (f *fingers) drags(id nodeID, x, y float32, axis panAxes) bool {
	e := f.e
	if !f.follows(id) {
		return false
	}
	if xe := e.ext[id]; xe.more.touch != nil && xe.more.touch.drags != 0 {
		return xe.more.touch.drags&axis != 0
	}
	if target, _ := f.panTarget(x, y, axis); target != 0 {
		return false
	}
	for a := e.n(id).parent; a != 0; a = e.n(a).parent {
		if f.handlesScroll(a) && e.n(a).flags&flagDisabled == 0 {
			return false
		}
	}
	return true
}

// dragAlong returns the innermost element around what is under x, y whose
// OnPointer follows a finger along axis (DragAxis), unless something
// inside it scrolls that way: but for content at its start that the
// finger moves toward (toward > 0), which hands the finger on, as a
// sheet's list scrolled to its top lets a finger going down drag the
// sheet. When what the finger pressed already moved away from x, y within
// the slop (as a divider or column edge), start from it instead; keep
// pressHit while it stays inside e.pressed so an intermediate scroll
// container is not skipped.
func (f *fingers) dragAlong(x, y float32, axis panAxes, toward float32) nodeID {
	e := f.e
	start := e.pressHit(Point{x, y})
	if e.pressed != 0 && !e.within(start, e.pressed) {
		start = e.pressed
	}
	for id := start; id != 0; id = e.n(id).parent {
		if e.disabledIn(id, 0) {
			return 0
		}
		if xe := e.ext[id]; xe != nil && xe.more.touch != nil && xe.more.touch.drags&axis != 0 && xe.more.onPointer != nil {
			return id
		}
		if v, h := f.scrollsAlong(id); axis == panY && v || axis == panX && h {
			if toward <= 0 || f.pulls(id) || !f.atStart(id, axis) {
				return 0
			}
		}
	}
	return 0
}

// mouseDragAround has what drags (DragAxis) around the element a mouse
// pressed take its press, as it does a finger's, once the pointer at p went
// past the slop its way: a press goes to the innermost element that takes
// it alone, as a list's row that clicks, which a row to swipe aside holds.
func (e *engine) mouseDragAround(p Point) {
	dx, dy := p.X-e.pressAt.X, p.Y-e.pressAt.Y
	if e.pressBy == PointerTouch || math.Hypot(float64(dx), float64(dy)) < touchSlop {
		return
	}
	e.pressSettled = true
	if e.pressButton != 0 {
		return
	}
	if xe := e.ext[e.pressed]; e.n(e.pressed).flags&flagTextInput != 0 ||
		xe != nil && (xe.fingerPans || xe.more.onPointer != nil && xe.onClick == nil && xe.role != RoleButton) {
		// It selects its text, or follows the pointer itself. A button's
		// OnPointer only hears its press, as Material's ink.
		return
	}
	axis, toward := panY, dy
	if abs32(dx) > abs32(dy) {
		axis, toward = panX, dx
	}
	at := e.pressAt
	id := (&fingers{e: e}).dragAlong(at.X, at.Y, axis, toward)
	if id == 0 || id == e.pressed || !e.ext[id].more.touch.dragAxis {
		return
	}
	if g := e.gesture; g != nil {
		for in := e.pressed; in != 0 && in != id; in = e.n(in).parent {
			if g.lifts(in) {
				return // a value to drag, which starts farther on
			}
		}
	}
	e.cancelPress(p)
	e.pressed = id
	e.setState(id, statePressed, true)
	e.pointerTo(id, PointerPress, at, 0, 1)
}

// takesVerticalDrag reports whether a finger dragging vertically at x, y
// in direction dy (> 0 down, < 0 up) should be taken by the content rather
// than an enclosing native sheet: a vertically scrollable container that
// can scroll that way (not at its top when dragging down, unless it pulls
// to refresh) or a vertically draggable control.
func (f *fingers) takesVerticalDrag(x, y, dy float32) bool {
	e := f.e
	if f.dragsWhere(f.pressedAt(x, y), x, y) {
		return true
	}
	// A disabled control takes no drag; the container around it may.
	for id := e.aroundDisabled(e.deepHit(Point{x, y})); id != 0; id = e.n(id).parent {
		if f.scrollsItself(id) {
			return true
		}
		if f.follows(id) {
			if f.drags(id, x, y, panY) {
				return true
			}
		} else if f.handlesScroll(id) {
			return true
		}
		if v, _ := f.scrollsAlong(id); v {
			if dy <= 0 || f.pulls(id) || !f.atStart(id, panY) {
				return true
			}
		}
	}
	return false
}

// atStart reports whether the content of the scroll container id is at
// its start along axis.
func (f *fingers) atStart(id nodeID, axis panAxes) bool {
	xe := f.e.ext[id]
	if xe == nil {
		return true
	}
	if vl := virtualList(xe); vl != nil {
		if axis == panX {
			return true
		}
		off, _, _ := vl.bar()
		return off <= 0
	}
	if axis == panX {
		return xe.scroll.scrollX <= 0
	}
	return xe.scroll.scrollY <= 0
}

// pressOn has the finger press id, from where it went down.
func (f *fingers) pressOn(id nodeID) {
	e, t := f.e, &f.t
	p := Point{t.x0, t.y0}
	e.ptr, e.pointer, e.pointerIn = PointerTouch, p, true
	e.pressed, e.pressButton = id, 0
	e.pressAt, e.pressBy = p, PointerTouch
	e.setState(id, statePressed, true)
	e.pointerTo(id, PointerPress, p, 0, 1)
}

// cancelPress ends the press of a finger that pans, without a click.
func (f *fingers) cancelPress() {
	e := f.e
	// Nor does the focus move, even where it pressed nothing.
	e.liftFocus.on = false
	if e.pressed != 0 {
		e.pointerUp(Point{f.t.lx, f.t.ly}, 0, true, e.mods)
	} else if e.gesture != nil {
		// What drags is not pressed anymore, or takes no presses.
		e.gesture.release(e.pointer, true)
	}
	f.unhover()
}

// unhover has the finger hover nothing as it pans: what scrolls to where
// it went down would light up, row after row, until it lifts.
func (f *fingers) unhover() {
	f.e.pointerIn = false
	f.e.setHover(0)
}

// panTarget returns the innermost scroll container under x, y that scrolls
// along axis, which the finger keeps until it lifts, and the axes it pans:
// along axis, or both where the container scrolls both ways. It returns 0
// when there is none.
func (f *fingers) panTarget(x, y float32, axis panAxes) (nodeID, panAxes) {
	e := f.e
	// A pan over a disabled element scrolls what is around it.
	for id := e.aroundDisabled(e.deepHit(Point{x, y})); id != 0; id = e.n(id).parent {
		v, h := f.scrollsAlong(id)
		switch {
		case v && h:
			return id, panX | panY
		case v && axis == panY:
			return id, panY
		case h && axis == panX:
			return id, panX
		}
	}
	return 0, axis
}

// overOf returns what target shows past its ends, nil for nothing.
func (f *fingers) overOf(id nodeID) *overState {
	o := f.over[id]
	if o == nil {
		return nil
	}
	if int(id) >= len(f.e.nodes) || f.e.n(id).gen != o.gen || f.e.n(id).flags&flagRemoved != 0 {
		if o.layer != nil {
			o.layer.drop()
			o.layer = nil
		}
		delete(f.over, id)
		return nil
	}
	return o
}

// state returns what id shows past its ends, made on first use.
func (f *fingers) state(id nodeID) *overState {
	if o := f.overOf(id); o != nil {
		return o
	}
	o := &overState{gen: f.e.n(id).gen}
	f.over[id] = o
	return o
}

// pan scrolls by dx, dy what a finger at x, y moves: the innermost element
// handling scrolls itself takes it, as a text area, or else the container
// the finger locked to, and past its ends its overscroll. It reports
// whether something moved.
func (f *fingers) pan(target nodeID, axes panAxes, x, y, dx, dy float32, momentum bool) bool {
	e := f.e
	if target != 0 && int(target) < len(e.nodes) && e.disabledIn(target, 0) {
		return false // disabled since the pan began
	}
	// What is in the container the finger locked to is asked first of its
	// way alone, and has what strays from it only if it took that: no finger
	// goes straight, and an editor as high as its lines, which scrolls
	// sideways, would keep one going down the page.
	sx, sy := float32(0), float32(0)
	if target != 0 && axes&panX == 0 {
		dx, sx = 0, dx
	}
	if target != 0 && axes&panY == 0 {
		dy, sy = 0, dy
	}
	for id := e.aroundDisabled(e.deepHit(Point{x, y})); id != 0 && id != target; id = e.n(id).parent {
		if xe := e.ext[id]; xe != nil && xe.scroll.onScroll != nil && virtualList(xe) == nil {
			fn := xe.scroll.onScroll
			takes := func(dx, dy float32) (took bool) {
				// What OnScroll hears: a finger's moves, as a touchpad's.
				e.wheel = ScrollEvent{X: x, Y: y, DX: dx, DY: dy, Precise: true, Momentum: momentum, Mods: e.mods}
				e.handle(func() { took = fn(dx, dy) })
				return took
			}
			if takes(dx, dy) {
				if dy != 0 {
					// Scrolling a child also rules out a pull on its parent.
					f.t.swipeTarget = 0
				}
				if sx != 0 || sy != 0 {
					takes(sx, sy)
				}
				return true
			}
		}
	}
	if target == 0 || int(target) >= len(e.nodes) || e.n(target).flags&flagRemoved != 0 {
		return false
	}
	moved := false
	if dx != 0 && f.panAxis(target, 0, dx, momentum) {
		moved = true
	}
	if dy != 0 && f.panAxis(target, 1, dy, momentum) {
		moved = true
	}
	if moved {
		f.state(target).barsUntil = f.now().Add(indicatorHold)
		e.fingersMove = true
		e.wake()
	}
	return moved
}

// panAxis moves id along an axis, 0 across and 1 down: what its
// overscroll takes back first, then its content, and the rest into its
// overscroll, as a finger does. A fling's rest becomes a spring's speed
// instead (step).
func (f *fingers) panAxis(id nodeID, axis int, d float32, momentum bool) bool {
	e := f.e
	o := f.state(id)
	if raw := o.raw[axis]; raw != 0 {
		if n := raw + d; n*raw > 0 {
			o.raw[axis] = n
			f.setOver(id, o, axis)
			return true
		} else {
			d = n
			o.raw[axis] = 0
			f.setOver(id, o, axis)
		}
	}
	xe := e.x(id)
	went := float32(0)
	if vl := virtualList(xe); vl != nil {
		if axis == 1 {
			off, _, _ := vl.bar()
			fn := xe.scroll.onScroll
			e.handle(func() { fn(0, d) })
			off2, _, _ := vl.bar()
			went = float32(off2 - off)
		}
	} else {
		x0, y0 := xe.scroll.scrollX, xe.scroll.scrollY
		if axis == 0 {
			e.scrollBy(id, d, 0)
			went = xe.scroll.scrollX - x0
		} else {
			e.scrollBy(id, 0, d)
			went = xe.scroll.scrollY - y0
		}
	}
	if axis == 1 && went != 0 {
		f.t.swipeTarget = 0
	}
	if went != 0 && e.snap != nil {
		// It rests at the nearest place once the finger and its fling
		// settle.
		e.snap.scrolled(id)
	}
	left := d - went
	if abs32(left) < 1e-3 || momentum || !f.canOverscroll(id, axis) {
		return went != 0
	}
	if axis == 1 && left < 0 && f.t.swipeTarget != id && f.swipes(id) {
		// Scrolling back to the top stops there, as a fling does.
		return went != 0
	}
	o.raw[axis] = left
	o.thrown = false
	f.setOver(id, o, axis)
	return true
}

// canOverscroll reports whether a finger takes id past its ends along
// axis.
func (f *fingers) canOverscroll(id nodeID, axis int) bool {
	if overscrollKind == overscrollNone {
		return false
	}
	v, h := f.scrollsAlong(id)
	if axis == 0 {
		return h
	}
	return v
}

// pulls reports whether id has a pull to refresh.
func (f *fingers) pulls(id nodeID) bool {
	xe := f.e.ext[id]
	return xe != nil && xe.more.touch != nil && xe.more.touch.refreshing != nil
}

// bandDim is the length the rubber band of id's overscroll stretches over
// along axis: the view's, a quarter of it for Android's stretch.
func (f *fingers) bandDim(id nodeID, axis int) float32 {
	n := f.e.n(id)
	dim := n.w
	if axis == 1 {
		dim = n.h
	}
	if overscrollKind == overscrollStretch && !f.pulls(id) {
		dim *= 0.25
	}
	return dim
}

// setOver shows the overscroll for how far the finger went past the end:
// less and less far, as on a rubber band.
func (f *fingers) setOver(id nodeID, o *overState, axis int) {
	if axis == 1 && o.raw[1] <= 0 && f.swipes(id) {
		// Android's pull to refresh indicator follows the finger at
		// SwipeRefreshLayout's rate, on no band.
		o.over[1] = o.raw[1] * swipeDragRate
		f.swipeArm(o)
	} else {
		o.over[axis] = rubberband(o.raw[axis], f.bandDim(id, axis))
	}
	f.showOver(id, o)
}

// showOver moves what id holds to where its overscroll shows; on
// Android, it stretches it where it is (stretch), and a pull to
// refresh's indicator comes down over it.
func (f *fingers) showOver(id nodeID, o *overState) {
	e := f.e
	if overscrollKind == overscrollStretch {
		if o.shown == o.over {
			return
		}
		was := o.shown
		o.shown = o.over
		if f.pulls(id) && was[1] <= 0 && o.over[1] <= 0 && was[0] == 0 && o.over[0] == 0 {
			// The indicator alone moves.
			e.mark(id, dirtyPaint)
			return
		}
		active := o.over != ([2]float32{}) && (!f.pulls(id) || o.over[0] != 0 || o.over[1] > 0)
		if !active {
			if o.layer != nil {
				if o.layer.drawn {
					e.forgetPaint(id)
				}
				o.layer.drop()
				o.layer = nil
			}
			e.mark(id, dirtyPaint)
			return
		}
		if o.layer != nil && o.layer.apart {
			// Fallback without a stretch layer: what it holds paints stretched anew.
			e.markTree(id, dirtyPaint)
			return
		}
		// Only the scroll container's own stretched layer quad needs to update;
		// children inside the layer only repaint when a descendant marks dirtyPaint.
		e.mark(id, dirtyRedraw)
		return
	}
	xe := e.x(id)
	if xe.scroll.overX == o.over[0] && xe.scroll.overY == o.over[1] {
		return
	}
	sc := xe.scrollOf()
	sc.overX, sc.overY = o.over[0], o.over[1]
	e.moved++
	e.mark(id, dirtyPaint|dirtyAccess)
}

// rubberband is how far content shows past its end for a finger d past
// it, on a band dim long: UIKit's (1 - 1/(d·c/dim + 1))·dim.
func rubberband(d, dim float32) float32 {
	if dim <= 0 {
		return 0
	}
	const c = 0.55
	a := abs32(d)
	r := (1 - 1/(a*c/dim+1)) * dim
	if d < 0 {
		return -r
	}
	return r
}

// bandSlope is how far the content moves for each DIP the finger does,
// past the end along axis.
func (o *overState) bandSlope(axis int, e *engine, id nodeID) float32 {
	n := e.n(id)
	dim := n.w
	if axis == 1 {
		dim = n.h
	}
	if dim <= 0 {
		return 0
	}
	const c = 0.55
	k := abs32(o.raw[axis])*c/dim + 1
	return 1 / (k * k)
}

// rawFor is how far a finger goes past the end to show over, setOver's
// inverse, for a finger that catches content on its way back.
func (f *fingers) rawFor(id nodeID, axis int, over float32) float32 {
	if axis == 1 && over <= 0 && f.swipes(id) {
		return over / swipeDragRate
	}
	dim := f.bandDim(id, axis)
	a := abs32(over)
	if dim <= 0 || a >= dim*0.999 {
		return over
	}
	const c = 0.55
	r := dim / c * (1/(1-a/dim) - 1)
	if over < 0 {
		return -r
	}
	return r
}

// startBounce has overscrolled content spring back to its ends from where
// it shows, at a speed in DIPs a second.
func (f *fingers) startBounce(id nodeID, vx, vy float32) {
	e := f.e
	o := f.state(id)
	o.raw = [2]float32{}
	// Android's pull to refresh indicator eases where it goes, as
	// SwipeRefreshLayout's, rather than springing.
	eases := f.swipes(id) && f.swipeLet(id, o)
	if eases {
		vy = 0
	}
	limit := float32(bounceSpeed)
	if overscrollKind == overscrollStretch {
		limit /= 2
	}
	o.v = [2]float32{max(-limit, min(vx, limit)), max(-limit, min(vy, limit))}
	if e.reduceMotion {
		o.over, o.v = [2]float32{0, f.refreshHold(id)}, [2]float32{}
		if eases {
			f.swipeDone(id, o)
		}
		f.showOver(id, o)
		return
	}
	if slices.Contains(f.bouncing, id) {
		e.fingersMove = true
		e.wake()
		return
	}
	if len(f.bouncing) == 0 && !f.fl.on {
		f.stepAt = f.now()
	}
	f.bouncing = append(f.bouncing, id)
	e.fingersMove = true
	e.wake()
}

func (f *fingers) holds(id nodeID) bool { return f.t.down && f.t.panning && f.t.target == id }

// settle springs id back to where it rests, as its pull to refresh ends or
// starts.
func (f *fingers) settle(id nodeID) {
	if o := f.overOf(id); o != nil && o.fired {
		// The finger's own pull: the lift springs it already.
		o.fired = false
		return
	}
	if f.t.down && f.t.panning && f.t.target == id {
		return
	}
	f.startBounce(id, 0, 0)
}

// refreshHold is where id's content rests down past its top: while it
// refreshes, as far as a pull to refresh.
func (f *fingers) refreshHold(id nodeID) float32 {
	if xe := f.e.ext[id]; xe != nil && xe.more.touch != nil && xe.more.touch.refreshing != nil && xe.more.touch.refreshing.Peek() {
		return -refreshDistance()
	}
	return 0
}

// catchBounces has a finger going down hold what springs back where it
// shows.
func (f *fingers) catchBounces() {
	kept := f.bouncing[:0]
	for _, id := range f.bouncing {
		if o := f.overOf(id); o != nil {
			if o.swipe.ease != swipeStill && f.t.swipeTarget != id {
				// Let the indicator finish moving. This finger can't pull it.
				kept = append(kept, id)
				continue
			}
			for axis := range o.over {
				o.raw[axis] = f.rawFor(id, axis, o.over[axis])
			}
			o.v = [2]float32{}
			o.thrown = false
			o.swipe.ease = swipeStill
			f.caught = append(f.caught, id)
		}
	}
	f.bouncing = kept
}

// tick moves on what fingers left going to now, and reports whether
// something still moves.
func (f *fingers) tick(now time.Time) bool {
	dt := float32(now.Sub(f.stepAt).Seconds())
	moving := false
	// Keep FrameAhead hosts (iOS CADisplayLink, Android Choreographer) armed
	// across consecutive VSyncs while a finger actively drags a page back,
	// pans a scroll view, or drags a text handle, so the next VSync draws
	// behind the touch instead of skipping a refresh waiting for an async
	// RequestFrame round-trip. VSyncs with no touch move return early without
	// painting.
	if f.back != nil && f.back.moving() {
		moving = true
	}
	if f.t.down && (f.t.edge || f.t.panning || f.tx.held != handleNone) {
		moving = true
	}
	if dt > 0 {
		f.stepAt = now
		if len(f.bouncing) > 0 {
			f.bounceStep(min(dt, 0.05), now)
		}
	}
	if f.flingStep(now) {
		moving = true
	}
	if len(f.bouncing) > 0 {
		moving = true
	}
	// Scroll indicators fading, and spinners of pulls to refresh.
	for id, o := range f.over {
		if f.overOf(id) == nil {
			continue
		}
		if !o.barsUntil.IsZero() {
			if now.Before(o.barsUntil.Add(indicatorFade)) {
				if !now.Before(o.barsUntil) {
					f.e.mark(id, dirtyPaint)
				}
				moving = true
			} else {
				o.barsUntil = time.Time{}
				f.e.mark(id, dirtyPaint)
			}
		}
		if o.over[1] < 0 && (f.refreshHold(id) != 0 || o.swipe.fading(now)) {
			f.e.mark(id, dirtyPaint)
			moving = true
		}
	}
	return moving
}

// bounceStep moves what springs back on by dt seconds, to now: critically
// damped, from where it shows at its speed; Android's pull to refresh
// indicator eases instead (swipeStep).
func (f *fingers) bounceStep(dt float32, now time.Time) {
	kept := f.bouncing[:0]
	for _, id := range f.bouncing {
		o := f.overOf(id)
		if o == nil {
			continue
		}
		going := false
		for axis := range o.over {
			if axis == 1 && o.swipe.ease != swipeStill {
				if f.swipeStep(id, o, now) {
					going = true
				}
				continue
			}
			to := float32(0)
			if axis == 1 {
				to = f.refreshHold(id)
			}
			x := o.over[axis] - to
			v := o.v[axis]
			if x == 0 && v == 0 {
				continue
			}
			const w = springOmega
			b := v + w*x
			k := float32(math.Exp(float64(-w * dt)))
			nx := (x + b*dt) * k
			nv := (b - w*(x+b*dt)) * k
			if abs32(nx) < 0.1 && abs32(nv) < 5 {
				o.over[axis], o.v[axis] = to, 0
				continue
			}
			o.over[axis], o.v[axis] = nx+to, nv
			going = true
		}
		f.showOver(id, o)
		if going {
			kept = append(kept, id)
		}
	}
	f.bouncing = kept
}

// flingStep moves flinging content on to now, slowing it down, and stops
// it once it is slow or can go no further, where a spring takes its speed.
// It reports whether it goes on.
func (f *fingers) flingStep(now time.Time) bool {
	fl := &f.fl
	if !fl.on {
		return false
	}
	var dx, dy float32
	ends := false
	if overscrollKind == overscrollStretch {
		dx, dy, ends = fl.splineStep(now)
		if dx == 0 && dy == 0 {
			fl.on = !ends
			return fl.on
		}
	} else {
		ms := float32(now.Sub(fl.at).Seconds() * 1000)
		if ms <= 0 {
			fl.at = now
			return true
		}
		// The distance of a speed decaying by flingDecay each millisecond.
		k := float32(math.Pow(flingDecay, float64(ms)))
		scale := (1 - k) / -float32(math.Log(flingDecay)) / 1000
		dx, dy = fl.vx*scale, fl.vy*scale
		if dx == 0 && dy == 0 {
			// Too soon after the last to move it: the time adds up to the
			// next frame.
			return true
		}
		fl.at = now
		fl.vx, fl.vy = fl.vx*k, fl.vy*k
		ends = math.Hypot(float64(fl.vx), float64(fl.vy)) < flingStop
	}
	axes := panAxes(0)
	if dx != 0 {
		axes |= panX
	}
	if dy != 0 {
		axes |= panY
	}
	if !f.pan(fl.target, axes, fl.x, fl.y, dx, dy, true) {
		fl.on = false
		if fl.target != 0 && !f.e.reduceMotion {
			vx, vy := float32(0), float32(0)
			if f.canOverscroll(fl.target, 0) {
				vx = fl.vx
			}
			// Only a finger pulls a pull to refresh: on Android momentum
			// stops at its top, as SwipeRefreshLayout takes no flings; on
			// iOS it bounces there as any scroll view, its indicator
			// hidden.
			if f.canOverscroll(fl.target, 1) && (fl.vy >= 0 || !f.pulls(fl.target) || overscrollKind != overscrollStretch) {
				vy = fl.vy
			}
			if vx != 0 || vy != 0 {
				f.startBounce(fl.target, vx, vy)
				f.state(fl.target).thrown = true
			}
		}
		return false
	}
	if ends {
		fl.on = false
		return false
	}
	return true
}

// longPressTarget returns the innermost element under x, y that a finger
// held still does something to: what asked (OnLongPress), a text input or
// a text that can be selected, whose word it chooses, a context menu.
func (f *fingers) longPressTarget(x, y float32) nodeID {
	e := f.e
	p := Point{x, y}
	find := func(start nodeID) nodeID {
		for id := start; id != 0; id = e.n(id).parent {
			n := e.n(id)
			if n.flags&flagDisabled != 0 {
				return 0
			}
			if n.kind == kindGroup {
				continue
			}
			xe := e.ext[id]
			if xe != nil && (xe.more.touch != nil && xe.more.touch.onLongPress != nil || xe.more.onMenu != nil) || n.flags&flagTextInput != 0 || e.selectsWord(id) {
				if e.disabledIn(id, 0) {
					return 0
				}
				return id
			}
			if g := e.gesture; g != nil && g.lifts(id) {
				if e.disabledIn(id, 0) {
					return 0
				}
				return id
			}
		}
		return 0
	}
	deep := e.pressHit(p)
	if id := find(deep); id != 0 {
		return id
	}
	// A non-interactive overlay over a control (as a DiffView's bars box
	// over its sides) lets the long press through to what hit finds.
	if hit := e.hit(p); hit != 0 && !e.within(deep, hit) {
		return find(hit)
	}
	return 0
}

// longPress is a finger held still for longPressDelay.
func (f *fingers) longPress() {
	e, t := f.e, &f.t
	f.holdTimer = nil
	id := t.holds
	t.holds = 0
	if id == 0 || !t.down || t.panning || e.n(id).flags&flagRemoved != 0 || e.disabledIn(id, 0) {
		return
	}
	f.haptic("medium")
	p := Point{t.lx, t.ly}
	xe := e.ext[id]
	if g := e.gesture; g != nil && g.lifts(id) && (xe == nil || xe.more.touch == nil || xe.more.touch.onLongPress == nil) {
		// It lifts what drags a value, as Android's ItemTouchHelper and
		// Flutter's ReorderableDelayedDragStartListener do: the finger
		// moving on drags it, which moving before scrolled.
		if t.waiting {
			t.waiting = false
			if f.pressTimer != nil {
				f.pressTimer()
				f.pressTimer = nil
			}
			f.pressNow()
		}
		g.lift()
		t.holds, t.lifted = id, true
		return
	}
	t.waiting = false
	if f.pressTimer != nil {
		f.pressTimer()
		f.pressTimer = nil
	}
	f.cancelPress()
	t.swallow = true
	switch {
	case xe != nil && xe.more.touch != nil && xe.more.touch.onLongPress != nil:
		e.handle(xe.more.touch.onLongPress)
	case e.n(id).flags&flagTextInput != 0:
		// A word chosen, as a double click does, with its handles and
		// the system's edit menu; the press goes on while the finger
		// stays down so moving extends the selection. Its two clicks
		// count there, whatever was pressed last: an editor that scrolls
		// itself was not pressed before.
		e.ptr = PointerTouch
		e.countAt, e.countBase = 0, 0
		e.pointerDown(p, 0, 2, e.mods)
		if e.pressed != 0 {
			t.selecting = true
		}
		f.wordChosen(id)
	case e.selectsWord(id):
		// The same in a text that can be selected, which takes the
		// focus, with its handles and the system's edit menu, and goes
		// on selecting while the finger stays down.
		e.ptr = PointerTouch
		e.pointerDown(p, 0, 2, e.mods)
		if e.pressed != 0 {
			t.selecting = true
		}
		if e.focused != 0 {
			f.wordChosen(e.focused)
		}
	default:
		// The context menu, as the secondary button does.
		e.contextMenu(id, p, false)
	}
	e.wake()
}

// haptic plays a feel of the system's, on a device that has them.
func (f *fingers) haptic(kind string) {
	if h, ok := f.e.host.(*windowHost); ok {
		if s, ok := h.conn.Surface.(platform.TouchSurface); ok {
			s.Haptic(kind)
		}
	}
}

// edgeSwipeRTL reports whether the back swipe starts from the right edge:
// the layout direction of the Router's stage (or the shortcut's element)
// that KeyBack goes back in, falling back to the window's direction.
func (f *fingers) edgeSwipeRTL() bool {
	if f.back != nil {
		if rtl, ok := f.back.edgeRTL(); ok {
			return rtl
		}
	}
	e := f.e
	for i := len(e.shortcuts) - 1; i >= 0; i-- {
		s := e.shortcuts[i]
		if s.key == KeyBack && s.mods == 0 && !e.shortcutHeld(s.at) && s.takes() {
			if s.at != 0 {
				return e.rtlAt(s.at)
			}
			break
		}
	}
	return e.rtl
}

// startEdgeSwipe starts iOS's swipe back from the screen's edge, the left
// one or right to left the right, where the content goes back: the page
// shown follows the finger, over the page before, where a Router's pages
// slide (router_swipe.go); the finger goes back as it lifts past half the
// window or quickly. A Router can leave the edge to the page
// (DisableEdgeSwipe) or to the system (SystemStack).
func (f *fingers) startEdgeSwipe(dx float32) bool {
	t, e := &f.t, f.e
	if overscrollKind != overscrollBounce || !e.takesKey(KeyBack) {
		return false
	}
	rtl := f.edgeSwipeRTL()
	if rtl {
		if t.x0 < e.width-edgeReach || dx >= 0 {
			return false
		}
	} else if t.x0 > edgeReach || dx <= 0 {
		return false
	}
	if f.back != nil && f.back.skipEdgeSwipe() {
		return false
	}
	if t.waiting {
		t.waiting = false // it never pressed
		f.stopTimers()
		f.unhover()
	} else {
		f.cancelPress()
	}
	t.edge, t.edgeRTL = true, rtl
	if f.back != nil {
		f.back.start()
	}
	return true
}

// endEdgeSwipe goes back if the swipe went far or fast enough, toward the
// side it went at speed, in DIPs a second; else the page slides back.
func (f *fingers) endEdgeSwipe(was touchPan, x, speed float32) {
	d := x - was.x0
	if was.edgeRTL {
		d, speed = -d, -speed
	}
	if d > f.e.width/2 || speed > swipeThrow {
		f.e.key(KeyEvent{Key: KeyBack})
	}
	// Going back took the page, unless something else took the key.
	if f.back != nil {
		f.back.giveUp()
	}
}

// takesKey reports whether a shortcut takes key, without modifiers, now.
func (e *engine) takesKey(key Key) bool {
	for _, s := range e.shortcuts {
		if s.key == key && s.mods == 0 && !e.shortcutHeld(s.at) && s.takes() {
			return true
		}
	}
	return false
}

// layerTakesBack reports whether an open layer takes the system's back:
// one Escape closes, above any modal one.
func (e *engine) layerTakesBack() bool {
	for i := len(e.layers) - 1; i >= 0; i-- {
		l := e.layers[i]
		if l.flags&layerEscape != 0 && l.dismiss != nil {
			return true
		}
		if l.flags&layerModal != 0 {
			break
		}
	}
	return false
}

// tellBack tells the system whether the content takes its back, after
// each frame: a layer Escape closes, or a shortcut of Back or Escape, as a
// Router's that can go back or an overlay's (OverlayShortcut) that closes
// it. Without, Android's back leaves the app.
func (f *fingers) tellBack() {
	e := f.e
	on := e.takesKey(KeyBack) || e.takesKey(KeyEscape) || e.overlayTakes(KeyBack) || e.overlayTakes(KeyEscape) || e.layerTakesBack()
	if f.backTold && on == f.backOn {
		return
	}
	f.backTold, f.backOn = true, on
	if h, ok := e.host.(*windowHost); ok {
		if s, ok := h.conn.Surface.(platform.TouchSurface); ok {
			s.SetBackAvailable(on)
		}
	}
}

// tellTitleScroll tells the system how far the page is scrolled, after each
// frame: what scrolls at the middle of the window, under any layers, as a
// dialog over the page is not what the title collapses with.
func (f *fingers) tellTitleScroll() {
	e := f.e
	surf := e.titleScrollSurface()
	if surf == nil {
		return
	}
	middle := Point{e.width / 2, e.height / 2}
	var off float64
	for id := e.hitAny(e.root, middle, 0, 0, false); id != 0; id = e.n(id).parent {
		v, _ := f.scrollsAlong(id)
		if !v {
			continue
		}
		if xe := e.ext[id]; xe != nil && virtualList(xe) != nil {
			o, _, _ := xe.scroll.virt.bar()
			off = float64(o)
		} else {
			xe := e.x(id)
			off = float64(xe.scroll.scrollY + xe.scroll.overY)
		}
		break
	}
	if f.titleScrollTold && math.Abs(off-f.titleScrollY) < 0.25 && (off != 0 || f.titleScrollY == 0) {
		return
	}
	f.titleScrollTold, f.titleScrollY = true, off
	surf.SetTitleScroll(off)
}

// scrollToTop sends what scrolls under the middle of the window back to
// its top, as a tap on iOS's status bar does: a fling that ends just there.
func (f *fingers) scrollToTop() {
	e := f.e
	x, y := e.width/2, e.height/2
	for id := e.deepHit(Point{x, y}); id != 0; id = e.n(id).parent {
		v, _ := f.scrollsAlong(id)
		if !v {
			continue
		}
		var off float32
		if xe := e.ext[id]; xe != nil && virtualList(xe) != nil {
			o, _, _ := xe.scroll.virt.bar()
			off = float32(o)
		} else {
			off = e.x(id).scroll.scrollY
		}
		if off <= 0 {
			continue
		}
		if e.reduceMotion {
			f.pan(id, panY, x, y, 0, -off, true)
			return
		}
		speed := off * -float32(math.Log(flingDecay)) * 1000
		f.fl = fling{on: true, target: id, x: x, y: y, vy: -speed - flingStop, at: f.now()}
		e.fingersMove = true
		e.wake()
		return
	}
}

// paint paints what fingers show of a container that clips, inside its
// clip: a pull to refresh's indicator.
func (f *fingers) paint(p *Painter, id nodeID, box Rect) {
	o := f.overOf(id)
	if o == nil || o.over[1] >= 0 || !f.pulls(id) {
		return
	}
	pulled := -o.over[1]
	spinning := f.refreshHold(id) != 0
	if o.thrown && !spinning {
		return
	}
	if overscrollKind == overscrollStretch {
		// Android's comes down over the content, on a disc.
		f.paintSwipe(p, o, box)
		return
	}
	alpha := min(pulled/refreshPull, 1)
	cx, cy := box.X+box.W/2, box.Y+pulled/2
	// Spokes, as UIActivityIndicatorView's: the brightest turns while it
	// spins, and they come one by one as the finger pulls.
	const spokes = 8
	lead := 0
	if spinning {
		lead = int(f.now().UnixMilli()/100) % spokes
	}
	c := p.e.theme.TextMuted
	for i := range spokes {
		a := alpha
		if spinning {
			a = 1 - float32((lead-i+spokes)%spokes)/spokes*0.85
		} else if float32(i)/spokes > pulled/refreshPull {
			continue
		}
		sin, cos := math.Sincos(float64(i)*2*math.Pi/spokes - math.Pi/2)
		s, co := float32(sin), float32(cos)
		p.Line(cx+co*5, cy+s*5, cx+co*10, cy+s*10, 2.5, c.Alpha(a))
	}
}

// stretchShare is how much of the distance content shows past its end it
// grows by, along the container, as Android's stretch.
const stretchShare = 0.5

// stretch returns the transform of what id holds, in its box, where
// Android's stretch shows: grown along the way the finger pulled it past
// its end, from the other end; nothing for a pull to refresh, whose
// indicator comes down over the content instead.
func (f *fingers) stretch(id nodeID, box Rect) (scene.Affine, bool) {
	if overscrollKind != overscrollStretch {
		return scene.Affine{}, false
	}
	o := f.overOf(id)
	if o == nil {
		return scene.Affine{}, false
	}
	over := o.over
	if f.pulls(id) && over[1] < 0 {
		over[1] = 0
	}
	if over == ([2]float32{}) || box.W <= 0 || box.H <= 0 {
		return scene.Affine{}, false
	}
	sx := 1 + abs32(over[0])/box.W*stretchShare
	sy := 1 + abs32(over[1])/box.H*stretchShare
	px, py := box.X, box.Y
	if over[0] > 0 {
		px += box.W
	}
	if over[1] > 0 {
		py += box.H
	}
	return scene.Translation(px, py).Mul(scene.Scaling(sx, sy)).Mul(scene.Translation(-px, -py)), true
}

// stretchLayer returns id's temporary overscroll stretch layer, creating
// it on first use while stretch is active.
func (f *fingers) stretchLayer(id nodeID) *stretchLayer {
	o := f.overOf(id)
	if o == nil {
		return nil
	}
	if o.layer == nil {
		o.layer = &stretchLayer{}
	}
	return o.layer
}

func (f *fingers) invalidateStretch(id nodeID) {
	if o := f.overOf(id); o != nil && o.layer != nil {
		o.layer.drawn = false
	}
}

func (f *fingers) paintStretched(p *Painter, id nodeID, st *cstyle, box, inner Rect, ox, oy, sx, sy float32, m scene.Affine, clips bool) bool {
	return p.paintStretchLayer(id, st, box, inner, ox, oy, sx, sy, m, f.stretchLayer(id), clips)
}

// bars returns how much the scroll indicators of id show, from 0 to 1:
// while it moves, and fading after.
func (f *fingers) bars(id nodeID) float32 {
	o := f.overOf(id)
	if o == nil || o.barsUntil.IsZero() {
		return 0
	}
	now := f.now()
	if now.Before(o.barsUntil) {
		return 1
	}
	return max(0, 1-float32(now.Sub(o.barsUntil))/float32(indicatorFade))
}

// panAxes are the ways a finger pans: panX across, panY down.
type panAxes uint8

const (
	panX panAxes = 1 << iota
	panY
)
