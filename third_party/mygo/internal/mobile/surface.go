package mobile

import (
	"math"
	"runtime"
	"strconv"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/mobile/wire"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/transfer"
)

// surface is the drawing area of a window of native UI: a CAMetalLayer the
// Metal renderer draws into on iOS, an ANativeWindow an EGL context draws
// into on Android, which the host made (CreateWindow, SurfaceChanged).
// Frames come at the display's refreshes the content asks for
// (RequestFrame, Frame). A finger is the pointer while it touches the
// screen, and there is no pointer once it lifts (SurfaceEvent.Touch).
type surface struct {
	w      *window
	handle uintptr
	// width and height are the native surface's size, as the host last
	// told of it (SurfaceChanged).
	width, height float64
	// refresh is how many times a second the display refreshes.
	refresh float64

	pending bool // a frame asked of the host
	gone    bool
	// deferred is a frame the app in the background did not draw.
	deferred bool
	cursor   platform.Cursor
	// mouseButton is the button of a mouse that went down, clicks counts
	// its quick presses, mouseClicks the last one's.
	mouseButton int
	clicks      platform.ClickCounter
	mouseClicks int
	// mods is the modifier keys held at the last finger's, mouse's or
	// wheel's event, which what send sends of it tells.
	mods platform.Modifiers

	// The fingers on the screen, by the host's numbers: the first is the
	// pointer, two pinch.
	primary   int
	touching  bool
	fingers   map[int][2]float64
	pinchDist float64
	// pinchAngle is the line between two fingers, once pinchTurning.
	pinchAngle   float64
	pinchTurning bool
	// lastTap is where and when the last tap ended, for double taps.
	lastTapX, lastTapY, lastTapTime float64
	taps                            int

	text     platform.TextInputState
	textSent wire.SetTextInput
	// textSerial counts the inputs that took the keyboard.
	textSerial int
	marked     string
	access     *platform.AccessTree
	accessOn   bool
}

// renewsOnResize tells that the content makes its GPU renderer's surface
// anew on the native surface as its size changes, on Android, as
// GLSurfaceView and Flutter make their EGL surfaces: the driver takes the
// buffers' size and rotation (the transform hint) as an EGL surface is
// made, and one made before the screen rotated draws the next frame at the
// old size or rotation, which the system drops (#2219). The host holds the
// window's draw back until the frame on the new one (FirstFrame).
var renewsOnResize = runtime.GOOS == "android"

func newSurface(w *window) *surface {
	return &surface{w: w, refresh: 60, fingers: map[int][2]float64{}}
}

func (s *surface) send(ev platform.SurfaceEvent) bool {
	if s.gone {
		return false
	}
	switch ev.Kind {
	case platform.PointerMove, platform.PointerDown, platform.PointerUp, platform.PointerScroll, platform.PointerZoom:
		ev.Mods = s.mods
	}
	return s.w.h.SurfaceEvent(ev)
}

// resized tells the content the window's new size, or that its insets
// changed, which moves what it lays out inside them.
func (s *surface) resized(size, insets bool) {
	if size {
		s.send(platform.SurfaceEvent{Kind: platform.SurfaceResize})
	}
	if size || insets {
		s.RequestFrame()
	}
}

func (s *surface) closed() {
	s.gone = true
}

func (s *surface) themeChanged() { s.RequestFrame() }

// lowMemory has the content let go of what it can make again.
func (s *surface) lowMemory() { s.send(platform.SurfaceEvent{Kind: platform.SurfaceLowMemory}) }

// back hands Android's back to the content: Escape, which closes a menu
// or a dialog, then the Back key, as a mouse's back button, which a
// Router takes to go back. It reports whether the content took either.
func (s *surface) back() bool {
	for _, k := range []platform.Key{platform.KeyEscape, platform.KeyBack} {
		taken := s.send(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: k})
		s.send(platform.SurfaceEvent{Kind: platform.KeyReleased, Key: k})
		if taken {
			return true
		}
	}
	return false
}

// Native is the CAMetalLayer of iOS, the ANativeWindow of Android.
func (s *surface) Native() platform.SurfaceNative {
	if mapsSchemes { // Android
		return platform.SurfaceNative{Window: s.handle}
	}
	return platform.SurfaceNative{Layer: s.handle}
}

func (s *surface) Size() (float64, float64, float64) { return s.w.width, s.w.height, s.w.scale }

// Insets are those of the system's bars, the cutout and the keyboard: the
// content lays out above the keyboard while it shows.
func (s *surface) Insets() platform.Insets {
	in := s.w.insets
	in.Bottom = max(in.Bottom, s.w.keyboard)
	return in
}

// Reserved is what iOS keeps of the window: the iPhone Duo's fold and
// camera, and the edge of its bars in a column. Android reports none.
func (s *surface) Reserved() platform.Reserved { return s.w.reserved }

func (s *surface) RequestFrame() {
	if s.pending || s.gone {
		return
	}
	if s.w.b.background {
		s.deferred = true
		return
	}
	s.pending = true
	s.w.b.call(&wire.RequestFrame{ID: s.w.id}, nil)
}

func (s *surface) RefreshRate() float64 { return s.refresh }

// frame draws the frame the content asked for, at a refresh. Frames
// following each other come at the display's refreshes (Paced), as macOS's
// display link's do: one the GPU renderer cannot draw yet, as the drawable
// it fetches for the last is not free until the display lets one go, waits
// for it off the main thread and draws once it is (FrameNow), rather than
// block Go's main thread most of a refresh, while the fingers that move
// meanwhile wait for it.
func (s *surface) frame(at float64) {
	s.pending = false
	s.draw(true, at)
}

// FrameNow draws a frame at once, for one a refresh left to draw until the
// renderer had a drawable (platform.PacedSurface).
func (s *surface) FrameNow() { s.draw(false, 0) }

var _ platform.PacedSurface = (*surface)(nil)

// FrameAhead: on mobile, a frame request crosses the wire to the UI thread
// before Choreographer or CADisplayLink schedules the next refresh, so the
// content requests its next frame as it starts one while animating
// (platform.FrameAheadSurface). pending, and the host's own flag, coalesce
// the request the frame's end makes.
func (s *surface) FrameAhead() bool { return true }

var _ platform.FrameAheadSurface = (*surface)(nil)

// draw sends the content a frame, paced or not, unless there is nothing
// to draw on.
func (s *surface) draw(paced bool, at float64) {
	if s.gone || s.handle == 0 || s.w.width == 0 {
		return
	}
	// The GPU is not ours in the background, and iOS ends apps that use it
	// there. The content draws again as the app comes back (surfaces asks).
	if s.w.b.background {
		s.deferred = true
		return
	}
	s.send(platform.SurfaceEvent{Kind: platform.SurfaceFrame, Paced: paced, FrameTime: at})
	if s.text.Active {
		s.syncText()
	}
}

// foreground draws the frame the background held back.
func (s *surface) foreground() {
	if s.deferred {
		s.deferred = false
		s.RequestFrame()
	}
}

// SetFrameRate has the host's display link tick fps times a second while
// frames follow each other, or at the display's rate for 0
// (platform.FrameRateSurface): on a ProMotion display, the display then
// refreshes as often, and a drawing asking for fewer frames
// (Painter.AnimationFrameRate) wakes the app no more often than it draws.
// Android's Choreographer ticks at the display's rate whatever it is told.
func (s *surface) SetFrameRate(fps float64) {
	if s.gone {
		return
	}
	s.w.b.call(&wire.SetFrameRate{ID: s.w.id, FPS: fps}, nil)
}

var _ platform.FrameRateSurface = (*surface)(nil)

// PresentPixels has nothing to show frames drawn in memory on: phones
// draw with their GPUs.
func (s *surface) PresentPixels([]byte, int, int, int) {}

// CaptureKeys has nothing to do: the hosts give the keys of a hardware
// keyboard to the content first, and an app has no menus with shortcuts
// on a phone. What the system keeps (an iPad's Cmd+Tab and Globe keys,
// Android's Home) never reaches the app.
func (s *surface) CaptureKeys(on bool) {}

// SetCursor shows a mouse's or a trackpad's pointer, on an iPad or a Chromebook.
func (s *surface) SetCursor(c platform.Cursor) {
	if c == s.cursor {
		return
	}
	s.cursor = c
	name := "default"
	switch c {
	case platform.CursorPointer:
		name = "pointer"
	case platform.CursorText, platform.CursorVerticalText:
		name = "text"
	case platform.CursorMove:
		name = "move"
	case platform.CursorResizeEW, platform.CursorResizeE, platform.CursorResizeW, platform.CursorResizeColumn:
		name = "resizeX"
	case platform.CursorResizeNS, platform.CursorResizeN, platform.CursorResizeS, platform.CursorResizeRow:
		name = "resizeY"
	case platform.CursorGrab:
		name = "grab"
	case platform.CursorGrabbing:
		name = "grabbing"
	case platform.CursorCrosshair:
		name = "crosshair"
	case platform.CursorNotAllowed:
		name = "notAllowed"
	case platform.CursorNone:
		name = "none"
	}
	s.w.b.call(&wire.SetCursor{ID: s.w.id, Cursor: name}, nil)
}

// SetBackground tells the host the color the content's frames fill the
// window with, which the system's bars around it take on Android (its
// toolbar, its bottom navigation), for the screen to be of one color.
func (s *surface) SetBackground(c platform.Color) {
	if c == s.w.bg {
		return
	}
	s.w.bg = c
	s.w.b.call(&wire.SetBackground{ID: s.w.id, Color: rgba(c)}, nil)
}

func (s *surface) UpdateAccessibility(tree *platform.AccessTree) {
	old := s.access
	s.access = tree
	if !s.accessOn {
		return
	}
	layout := old == nil || len(old.Nodes) != len(tree.Nodes) || old.Focus != tree.Focus
	changed := layout
	for i := range tree.Nodes {
		if layout {
			break
		}
		a, b := &old.Nodes[i], &tree.Nodes[i]
		layout = a.ID != b.ID || a.Bounds != b.Bounds
		changed = changed || layout || a.Label != b.Label || a.Value != b.Value || a.States != b.States ||
			a.Now != b.Now || a.Min != b.Min || a.Max != b.Max || a.Actions != b.Actions || a.Description != b.Description
	}
	if changed {
		s.w.b.call(&wire.AccessibilityChanged{ID: s.w.id, Focus: int(tree.Focus), Layout: layout}, nil)
	}
	for _, a := range tree.Announcements {
		s.w.b.call(&wire.Announce{Text: a}, nil)
	}
	for _, a := range tree.Alerts {
		s.w.b.call(&wire.Announce{Text: a, Interrupt: true}, nil)
	}
}

func (s *surface) Haptic(kind string) { s.w.b.Haptic(kind) }

func (s *surface) SetPictureInPicture(player uintptr, frame platform.RectF, auto bool, h platform.PictureInPictureHandler) {
	b := s.w.b
	if b.pips == nil {
		b.pips = map[uintptr]platform.PictureInPictureHandler{}
	}
	b.pips[player] = h
	b.call(&wire.PictureInPicture{ID: s.w.id, Player: int(player), X: frame.X, Y: frame.Y, Width: frame.W, Height: frame.H, Auto: auto}, nil)
}

func (s *surface) ReleasePictureInPicture(player uintptr) {
	delete(s.w.b.pips, player)
	// It waits: the engine releases player next, and the host may not
	// have taken it yet from a PictureInPicture before this in the queue.
	s.w.b.call(&wire.ReleasePictureInPicture{Player: int(player)}, nil)
}

func (s *surface) TogglePictureInPicture(player uintptr) {
	s.w.b.call(&wire.TogglePictureInPicture{Player: int(player)}, nil)
}

func (s *surface) PictureInPictureRestored(player uintptr) {
	s.w.b.call(&wire.PictureInPictureRestored{Player: int(player)}, nil)
}

func (s *surface) ShowEditMenu(x, y float64, actions []string) {
	s.w.b.call(&wire.ShowMenu{ID: s.w.id, X: x, Y: y, Actions: actions}, nil)
}

func (s *surface) HideEditMenu() { s.w.b.call(&wire.HideMenu{ID: s.w.id}, nil) }

func (s *surface) SetBackAvailable(on bool) {
	s.w.b.call(&wire.SetBackAvailable{ID: s.w.id, On: on}, nil)
}

// CanStack: a window of its own scene, or one a surface holds, is in no stack.
func (s *surface) CanStack() bool { return !s.w.opts.OwnScene && s.w.parent == nil }

// StackMoves: UIKit's navigation controller moves its screens; Android's apps
// move their pages themselves.
func (s *surface) StackMoves() bool { return runtime.GOOS == "ios" }

func (s *surface) SetStack(screens []platform.StackScreen) {
	c := wire.SetStack{ID: s.w.id, Titles: make([]string, len(screens)), Keys: make([]string, len(screens)),
		HideTabs: make([]bool, len(screens)), PreventPop: make([]bool, len(screens))}
	for i, sc := range screens {
		c.Titles[i], c.Keys[i] = sc.Title, strconv.FormatUint(sc.Key, 10)
		c.HideTabs[i] = sc.HideTabs
		c.PreventPop[i] = sc.PreventPop
	}
	if !s.w.placed {
		s.w.stack = &c // told again once the window has a place
	}
	s.w.b.call(&c, &wire.SetStackReply{})
}

func (s *surface) StackShown() { s.w.b.call(&wire.StackShown{ID: s.w.id}, nil) }

// TitleScrolls is true on iOS, whose navigation bar collapses its large
// title as the page scrolls under it.
func (s *surface) TitleScrolls() bool { return runtime.GOOS == "ios" }

func (s *surface) SetTitleScroll(y float64) {
	s.w.b.call(&wire.SetTitleScroll{ID: s.w.id, Y: y}, nil)
}

func (s *surface) ShowMagnifier(x, y float64) {
	s.w.b.call(&wire.ShowMagnifier{ID: s.w.id, X: x, Y: y}, nil)
}

func (s *surface) HideMagnifier() { s.w.b.call(&wire.HideMagnifier{ID: s.w.id}, nil) }

func (s *surface) StartDataDrag(platform.DragRequest) {}
func (s *surface) CancelDataDrag()                    {}
func (s *surface) SetDropFormats([]transfer.Format)   {}

// NewWebView makes a web view the host holds under the surface, hidden until
// PlaceWebViews shows it.
func (s *surface) NewWebView(o *platform.WindowOptions, h platform.WindowHandler) (platform.WebView, error) {
	return s.w.b.makeWindow(o, h, s.w, "", "")
}

// NewPluginView makes a view of a plugin's native code, under the surface as a
// web view is (platform.PluginViewSurface).
func (s *surface) NewPluginView(viewType string, args []byte, h platform.WindowHandler) (platform.WebView, error) {
	o := &platform.WindowOptions{}
	return s.w.b.makeWindow(o, h, s.w, viewType, string(args))
}

// EmbedView shows a view of a native module's under the surface, as a
// plugin's view is (platform.ViewSurface): the host finds it by its
// handle, among the objects of the modules' Swift or Kotlin. It has no
// page to tell of: its handler is its host's, which hears nothing from it.
func (s *surface) EmbedView(view uintptr) (platform.WebView, error) {
	return s.w.b.makeWindow(&platform.WindowOptions{}, s.w.h, s.w, nativeViewType, strconv.FormatUint(uint64(view), 10))
}

// nativeViewType is the type of plugin view of a native module's view.
const nativeViewType = "mygo.native"

// PlaceWebViews shows the views the surface holds where the content shows
// them; the frames are transparent there, and the host routes fingers to them
// but where the content painted over them.
func (s *surface) PlaceWebViews(views []platform.WebViewPlacement) {
	var w wire.Writer
	for _, p := range views {
		v, ok := p.WebView.(*window)
		if !ok || v.closed {
			continue
		}
		w.Int(v.id)
		for _, r := range []platform.RectF{p.Frame, p.Clip} {
			w.Float(r.X)
			w.Float(r.Y)
			w.Float(r.W)
			w.Float(r.H)
		}
		w.Int(len(p.Covers))
		for _, r := range p.Covers {
			w.Float(r.X)
			w.Float(r.Y)
			w.Float(r.W)
			w.Float(r.H)
		}
	}
	s.w.b.call(&wire.PlaceViews{ID: s.w.id, Places: w.Buf}, nil)
}

// FirstFrame tells the host that there's something to show: Android holds its
// splash until then, rather than showing a surface with nothing on it.
func (s *surface) FirstFrame() { s.w.b.call(&wire.FirstFrame{ID: s.w.id}, nil) }

// touch turns a finger, a pen or a mouse into pointer events: the first
// finger is the pointer, a second pinches, and a tap soon after another
// near it counts as a double tap.
func (s *surface) touch(e *wire.TouchEvent) {
	s.mods = platform.Modifiers(e.Mods)
	if e.Kind != "touch" {
		s.mouse(e)
		return
	}
	switch e.Phase {
	case "down":
		s.fingers[e.Pointer] = [2]float64{e.X, e.Y}
		if len(s.fingers) == 4 && s.w.devTools {
			// Four fingers open the inspector, as F12 does: a phone has no such
			// key, and the system and games keep fewer fingers to themselves.
			s.send(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.KeyF12})
			s.send(platform.SurfaceEvent{Kind: platform.KeyReleased, Key: platform.KeyF12})
			return
		}
		if len(s.fingers) == 2 {
			s.pinchDist = s.spread()
			if s.touching {
				// Pinching, not pressing: the press ends without a click.
				s.cancel()
			}
			return
		}
		if len(s.fingers) > 1 {
			return
		}
		s.primary, s.touching = e.Pointer, true
		if e.Time-s.lastTapTime < 0.3 && math.Hypot(e.X-s.lastTapX, e.Y-s.lastTapY) < 24 {
			s.taps++
		} else {
			s.taps = 1
		}
		s.send(platform.SurfaceEvent{Kind: platform.PointerMove, X: e.X, Y: e.Y, Touch: true, Pointer: platform.PointerTouch, Time: e.Time * 1000})
		s.send(platform.SurfaceEvent{Kind: platform.PointerDown, X: e.X, Y: e.Y, Clicks: s.taps, Touch: true, Pointer: platform.PointerTouch, TouchTime: e.Time, Time: e.Time * 1000})
	case "move":
		if _, ok := s.fingers[e.Pointer]; !ok {
			return
		}
		s.fingers[e.Pointer] = [2]float64{e.X, e.Y}
		if len(s.fingers) == 2 {
			d := s.spread()
			if s.pinchDist > 0 && d > 0 {
				cx, cy := s.center()
				s.send(platform.SurfaceEvent{Kind: platform.PointerMove, X: cx, Y: cy, Touch: true, Pointer: platform.PointerTouch, Time: e.Time * 1000})
				s.send(platform.SurfaceEvent{Kind: platform.PointerZoom, X: cx, Y: cy, Scale: d / s.pinchDist, Touch: true})
			}
			s.pinchDist = d
			return
		}
		if s.touching && e.Pointer == s.primary {
			s.send(platform.SurfaceEvent{Kind: platform.PointerMove, X: e.X, Y: e.Y, Touch: true, Pointer: platform.PointerTouch, TouchTime: e.Time, Time: e.Time * 1000})
		}
	case "up", "cancel":
		delete(s.fingers, e.Pointer)
		if len(s.fingers) < 2 {
			s.pinchDist = 0
		} else if len(s.fingers) == 2 {
			s.pinchDist = s.spread() // from where the two left are now
		}
		if !s.touching || e.Pointer != s.primary {
			return
		}
		s.touching = false
		if e.Phase == "cancel" {
			s.cancel()
			return
		}
		s.send(platform.SurfaceEvent{Kind: platform.PointerUp, X: e.X, Y: e.Y, Clicks: s.taps, Touch: true, Pointer: platform.PointerTouch, TouchTime: e.Time, Time: e.Time * 1000})
		s.send(platform.SurfaceEvent{Kind: platform.PointerLeave, Touch: true})
		s.lastTapX, s.lastTapY, s.lastTapTime = e.X, e.Y, e.Time
	}
}

// cancel ends the finger's press without a click: it lets go far outside
// what it pressed.
func (s *surface) cancel() {
	s.touching = false
	s.send(platform.SurfaceEvent{Kind: platform.PointerUp, X: -1e6, Y: -1e6, Touch: true, Pointer: platform.PointerTouch, Canceled: true})
	s.send(platform.SurfaceEvent{Kind: platform.PointerLeave, Touch: true})
	s.taps = 0
}

// spread is how far apart two fingers are. Map order would swap them, so
// they go by their numbers.
func (s *surface) spread() float64 {
	a, b, ok := s.twoFingers()
	if !ok {
		return 0
	}
	return math.Hypot(a[0]-b[0], a[1]-b[1])
}

func (s *surface) twoFingers() (a, b [2]float64, ok bool) {
	lo, hi := -1, -1
	for id := range s.fingers {
		switch {
		case lo < 0 || id < lo:
			lo, hi = id, lo
		case hi < 0 || id < hi:
			hi = id
		}
	}
	if lo < 0 || hi < 0 {
		return a, b, false
	}
	return s.fingers[lo], s.fingers[hi], true
}

// turned is how far two fingers turned since it was last asked, in radians
// clockwise, the way the shorter way round.
func (s *surface) turned() float64 {
	a, b, ok := s.twoFingers()
	if !ok {
		return 0
	}
	angle := math.Atan2(b[1]-a[1], b[0]-a[0])
	d := angle - s.pinchAngle
	first := !s.pinchTurning
	s.pinchAngle, s.pinchTurning = angle, true
	if first {
		return 0
	}
	for d > math.Pi {
		d -= 2 * math.Pi
	}
	for d < -math.Pi {
		d += 2 * math.Pi
	}
	return d
}

func (s *surface) center() (float64, float64) {
	var x, y float64
	for _, f := range s.fingers {
		x += f[0]
		y += f[1]
	}
	n := float64(len(s.fingers))
	return x / n, y / n
}

// mouse handles a mouse's or a trackpad's pointer, as on an iPad with one,
// which hovers.
func (s *surface) mouse(e *wire.TouchEvent) {
	button := 0
	switch {
	case e.Buttons&2 != 0:
		button = 1
	case e.Buttons&4 != 0:
		button = 2
	}
	// A pen (Apple Pencil) is a pointer of its own, with its pressure, as on
	// the desktop: what draws can tell it from a finger and a mouse.
	pointer, pressure, pressureKnown, double := platform.PointerMouse, 0.0, false, platform.DefaultDoubleClick
	if e.Kind == "pen" {
		pointer, pressure, pressureKnown = platform.PointerPen, e.Pressure, true
		// Taps land further apart than clicks.
		double.DX, double.DY = platform.TouchSlop, platform.TouchSlop
	}
	switch e.Phase {
	case "down":
		s.mouseButton, s.mouseClicks = button, s.clicks.Press(button, e.X, e.Y, uint32(int64(e.Time*1000)), double)
		s.send(platform.SurfaceEvent{Kind: platform.PointerDown, X: e.X, Y: e.Y, Button: button, Clicks: s.mouseClicks, Pointer: pointer, Pressure: pressure,
			PressureKnown: pressureKnown, Time: e.Time * 1000, TiltX: e.TiltX, TiltY: e.TiltY, Twist: e.Twist})
	case "up":
		// The one that went down: a release tells of none held any more.
		s.send(platform.SurfaceEvent{Kind: platform.PointerUp, X: e.X, Y: e.Y, Button: s.mouseButton, Clicks: s.mouseClicks, Pointer: pointer,
			Time: e.Time * 1000, TiltX: e.TiltX, TiltY: e.TiltY, Twist: e.Twist})
	case "cancel":
		s.send(platform.SurfaceEvent{Kind: platform.PointerLeave})
	default:
		s.send(platform.SurfaceEvent{Kind: platform.PointerMove, X: e.X, Y: e.Y, Pointer: pointer, Pressure: pressure,
			PressureKnown: pressureKnown, Time: e.Time * 1000, TiltX: e.TiltX, TiltY: e.TiltY, Twist: e.Twist})
	}
}

// keys maps the names the hosts give a hardware keyboard's keys.
var keys = map[string]platform.Key{
	"Enter": platform.KeyEnter, "Escape": platform.KeyEscape, "Backspace": platform.KeyBackspace, "Tab": platform.KeyTab,
	"Space": platform.KeySpace, "Delete": platform.KeyDelete, "Home": platform.KeyHome, "End": platform.KeyEnd,
	"PageUp": platform.KeyPageUp, "PageDown": platform.KeyPageDown, "ArrowLeft": platform.KeyLeft,
	"ArrowRight": platform.KeyRight, "ArrowUp": platform.KeyUp, "ArrowDown": platform.KeyDown,
	"F1": platform.KeyF1, "F2": platform.KeyF2, "F3": platform.KeyF3, "F4": platform.KeyF4, "F5": platform.KeyF5,
	"F6": platform.KeyF6, "F7": platform.KeyF7, "F8": platform.KeyF8, "F9": platform.KeyF9, "F10": platform.KeyF10,
	"F11": platform.KeyF11, "F12": platform.KeyF12,
}

func keyOf(name string) platform.Key {
	if k, ok := keys[name]; ok {
		return k
	}
	if r, n := utf8.DecodeRuneInString(name); n == len(name) {
		return platform.KeyForRune(r)
	}
	return platform.KeyUnknown
}

// evdevKeys says the host tells keys by Linux's evdev codes, as Android's
// scan codes are, rather than USB HID usages, as iOS's are.
var evdevKeys = runtime.GOOS == "android"

// codeOf returns the key at the place code the host gave.
func codeOf(code int) platform.KeyCode {
	switch {
	case code <= 0 || code > math.MaxUint16:
		return platform.CodeUnknown
	case evdevKeys:
		return platform.KeyCodeForEvdev(uint16(code))
	}
	return platform.KeyCode(code)
}

// hardwareKey sends a hardware keyboard's key as the desktop's backends do, and
// reports whether the content took it: one shortcuts have no name for, as a
// modifier or a letter of a Cyrillic layout, by its place.
func (s *surface) hardwareKey(e *wire.KeyEvent) bool {
	k, code, mods := keyOf(e.Key), codeOf(e.Code), platform.Modifiers(e.Mods)
	physical := platform.KeyForCode(code)
	if code == platform.CodeUnknown {
		physical = k // as one a test or a remote control injects
	}
	kind, raw := platform.KeyPressed, platform.RawKeyPressed
	if !e.Down {
		kind, raw = platform.KeyReleased, platform.RawKeyReleased
	}
	if code >= platform.CodeControlLeft && code <= platform.CodeSuperRight {
		s.send(platform.SurfaceEvent{Kind: platform.ModifiersChanged, Mods: mods})
	}
	// A letter's release is sent whatever the modifiers held now, so that
	// one pressed as a chord is let go of even after Ctrl was.
	if k == platform.KeyUnknown && code != platform.CodeUnknown && !platform.KeyByPosition(k, physical, mods) &&
		(e.Down || physical == platform.KeyUnknown) {
		kind = raw
	}
	return s.send(platform.SurfaceEvent{Kind: kind, Key: k, PhysicalKey: physical, Code: code, Mods: mods, Repeat: e.Repeated})
}

// accessTree encodes the content's accessible elements for the host,
// asking the content for them first if it was not giving them yet.
//
// Phone screen readers read the emitted nodes as a flat list of stops
// (VoiceOver's accessibilityElements, TalkBack's virtual children of the
// surface). Unnamed non-control containers add no stop of their own, and
// inside a named item, row, header, heading, link or tooltip whose label
// already speaks for its content, only interactive controls and elements
// with a value remain stops so a list row is not read whole and then
// again text by text (#4578).
func (s *surface) accessTree() []byte {
	if !s.accessOn {
		s.accessOn = true
		// The content gives its tree at once (UpdateAccessibility).
		s.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	}
	var w wire.Writer
	if s.access == nil {
		return w.Buf
	}
	nodes := s.access.Nodes
	covered := make([]bool, len(nodes))
	emitted := make([]int, len(nodes))
	for i := range nodes {
		n := &nodes[i]
		inCovered := false
		parent := 0
		if n.Parent >= 0 && n.Parent < i {
			inCovered = covered[n.Parent]
			parent = emitted[n.Parent]
		}
		value := n.Value
		// Now below Min is an unknown length (a Spinner, an indeterminate
		// progress): there is no percentage to read.
		if n.Role.Ranged() && value == "" && n.Max > n.Min && n.Now >= n.Min {
			value = strconv.Itoa(int(math.Round(100*(n.Now-n.Min)/(n.Max-n.Min)))) + "%"
		}
		named := n.Label != "" || value != "" || n.Description != ""
		control := accessControlRole(n.Role)
		interactive := control || n.States&platform.AccessFocusable != 0 ||
			n.Actions&^platform.ActionScrollIntoView != 0 || value != ""
		if !named && !control || inCovered && !interactive {
			covered[i] = inCovered
			emitted[i] = parent
			continue
		}
		covered[i] = inCovered || n.Label != "" && accessCoversContent(n.Role)
		emitted[i] = int(n.ID)
		w.Int(int(n.ID))
		w.Int(parent)
		w.Int(int(n.Role))
		w.String(n.Label)
		w.String(value)
		w.String(n.Description)
		w.Float(n.Bounds.X)
		w.Float(n.Bounds.Y)
		w.Float(n.Bounds.W)
		w.Float(n.Bounds.H)
		w.Int(int(n.States))
		w.Int(int(n.Actions))
		w.Int(n.Level)
	}
	return w.Buf
}

// accessControlRole reports whether nodes of role r are controls or status
// meters that stay screen-reader stops on their own even when disabled or
// empty, and inside a named row or item.
func accessControlRole(r platform.AccessRole) bool {
	switch r {
	case platform.RoleButton, platform.RoleLink, platform.RoleCheckBox, platform.RoleRadio,
		platform.RoleSwitch, platform.RoleSlider, platform.RoleProgress, platform.RoleTextField,
		platform.RolePopUpButton, platform.RoleTab, platform.RoleSplitter, platform.RoleTreeItem,
		platform.RoleMenuButton, platform.RoleToggleButton, platform.RoleComboBox, platform.RoleDisclosure,
		platform.RoleMeter, platform.RoleStepper, platform.RoleColorWell, platform.RoleMenuItem,
		platform.RoleMenuItemCheckBox, platform.RoleMenuItemRadio:
		return true
	}
	return false
}

// accessCoversContent reports whether a named node of role r already
// represents its passive descendants' text (rows, list items, cells,
// headers, headings, links, tooltips), so flattening the tree for phones
// does not read them twice.
func accessCoversContent(r platform.AccessRole) bool {
	switch r {
	case platform.RoleListItem, platform.RoleRow, platform.RoleCell,
		platform.RoleColumnHeader, platform.RoleRowHeader, platform.RoleHeading,
		platform.RoleLink, platform.RoleTooltip:
		return true
	}
	return false
}

// accessAction performs an assistive technology's action on an element.
func (s *surface) accessAction(node int, action string) bool {
	kinds := map[string]platform.AccessActionKind{
		"press": platform.AccessPress, "focus": platform.AccessFocus, "increment": platform.AccessIncrement,
		"decrement": platform.AccessDecrement, "scrollIntoView": platform.AccessScrollIntoView,
		"expand": platform.AccessExpand, "collapse": platform.AccessCollapse,
		"scrollUp": platform.AccessScrollUp, "scrollDown": platform.AccessScrollDown,
		"scrollLeft": platform.AccessScrollLeft, "scrollRight": platform.AccessScrollRight,
	}
	k, ok := kinds[action]
	if !ok {
		return false
	}
	did := s.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: uint64(node), Action: k})
	// Scrolling alone says whether it did anything: the screen reader
	// tells that an end is reached.
	return did || k < platform.AccessScrollUp
}

// handleSurface handles the events of surfaces, and reports whether op
// was one.
func (b *Backend) handleSurface(op uint64, r *wire.Reader, w *wire.Writer) bool {
	sf := func(id int) *surface {
		if win := b.windows[id]; win != nil {
			return win.s
		}
		return nil
	}
	switch op {
	case wire.EventPictureInPictureChanged:
		var e wire.PictureInPictureChangedEvent
		e.Decode(r)
		if h := b.pips[uintptr(e.Player)]; h != nil {
			h.PictureInPictureChanged(e.Active)
		}
	case wire.EventPictureInPictureRestore:
		var e wire.PictureInPictureRestoreEvent
		e.Decode(r)
		if h := b.pips[uintptr(e.Player)]; h != nil {
			h.PictureInPictureRestore()
		}
	case wire.EventFrame:
		var e wire.FrameEvent
		e.Decode(r)
		if s := sf(e.ID); s != nil {
			s.frame(e.Time)
		}
	case wire.EventSurfaceChanged:
		var e wire.SurfaceChangedEvent
		e.Decode(r)
		if s := sf(e.ID); s != nil {
			old := s.handle
			s.handle = uintptr(e.Handle)
			if e.Refresh > 0 {
				s.refresh = e.Refresh
			}
			resized := e.Width != s.width || e.Height != s.height
			s.width, s.height = e.Width, e.Height
			if old != 0 && (s.handle != old || resized && renewsOnResize) {
				s.send(platform.SurfaceEvent{Kind: platform.SurfaceRenew})
			}
			if s.handle != 0 {
				s.RequestFrame()
			}
		}
	case wire.EventSurfaceDestroyed:
		var e wire.SurfaceDestroyedEvent
		e.Decode(r)
		if s := sf(e.ID); s != nil && s.handle != 0 {
			s.handle = 0
			// The content lets go of what draws into the surface at once:
			// on Android its EGL surface, keeping the context for the next.
			s.send(platform.SurfaceEvent{Kind: platform.SurfaceRenew})
		}
	case wire.EventTouch:
		var e wire.TouchEvent
		e.Decode(r)
		if s := sf(e.ID); s != nil {
			s.touch(&e)
		}
	case wire.EventScroll:
		var e wire.ScrollEvent
		e.Decode(r)
		if s := sf(e.ID); s != nil {
			s.mods = platform.Modifiers(e.Mods)
			s.send(platform.SurfaceEvent{Kind: platform.PointerScroll, X: e.X, Y: e.Y, DX: e.DX, DY: e.DY,
				Precise: e.Precise, Momentum: e.Phase == "momentum"})
		}
	case wire.EventKey:
		var e wire.KeyEvent
		e.Decode(r)
		reply := wire.KeyReply{}
		if s := sf(e.ID); s != nil {
			reply.Handled = s.hardwareKey(&e)
		}
		reply.Encode(w)
	case wire.EventBackGesture:
		var e wire.BackGestureEvent
		e.Decode(r)
		if s := sf(e.ID); s != nil {
			s.send(platform.SurfaceEvent{Kind: platform.SurfaceBackGesture, Text: e.Phase, Scale: e.Progress})
		}
	case wire.EventStackPopped:
		var e wire.StackPoppedEvent
		e.Decode(r)
		if s := sf(e.ID); s != nil {
			s.send(platform.SurfaceEvent{Kind: platform.SurfaceStackPopped, To: e.Depth})
		}
	case wire.EventStackPopAttempt:
		var e wire.StackPopAttemptEvent
		e.Decode(r)
		if s := sf(e.ID); s != nil {
			key, _ := strconv.ParseUint(e.Key, 10, 64)
			s.send(platform.SurfaceEvent{Kind: platform.SurfaceStackPopAttempt, ID: key})
		}
	case wire.EventStatusBarTapped:
		if w := b.front(); w != nil && w.s != nil {
			w.s.send(platform.SurfaceEvent{Kind: platform.SurfaceScrollToTop})
		}
	case wire.EventViewPressed:
		var e wire.ViewPressedEvent
		e.Decode(r)
		if s := sf(e.ID); s != nil {
			s.send(platform.SurfaceEvent{Kind: platform.WebViewPress, X: e.X, Y: e.Y})
		}
	case wire.EventTextReplace, wire.EventTextMark, wire.EventTextUnmark, wire.EventTextDelete, wire.EventTextSelect,
		wire.EventTextCommand, wire.EventTextState, wire.EventTextRange, wire.EventTextBounds, wire.EventTextIndexAt, wire.EventTextInputEnded:
		b.textEvent(op, r, w)
	case wire.EventAccessibilityTree:
		var e wire.AccessibilityTreeEvent
		e.Decode(r)
		reply := wire.AccessibilityTreeReply{}
		if s := sf(e.ID); s != nil {
			reply.Nodes = s.accessTree()
		}
		reply.Encode(w)
	case wire.EventAccessibilityAction:
		var e wire.AccessibilityActionEvent
		e.Decode(r)
		reply := wire.AccessibilityActionReply{}
		if s := sf(e.ID); s != nil {
			reply.Handled = s.accessAction(e.Node, e.Action)
		}
		reply.Encode(w)
	case wire.EventScrollsAt:
		var e wire.ScrollsAtEvent
		e.Decode(r)
		reply := wire.ScrollsAtReply{}
		if s := sf(e.ID); s != nil {
			reply.Taken = s.send(platform.SurfaceEvent{Kind: platform.SurfaceScrollsAt, X: e.X, Y: e.Y, DY: e.DY})
		}
		reply.Encode(w)
	default:
		return false
	}
	return true
}
