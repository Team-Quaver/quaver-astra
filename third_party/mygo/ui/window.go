package ui

import (
	"log"
	"os"
	"time"
	"weak"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/raster"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/surface"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// Content is a user interface for a window, the value of
// mygo.WindowOptions.Content. Make it with View.
type Content struct {
	view func()
}

// View returns the content of a window made by view, for
// mygo.WindowOptions.Content:
//
//	mygo.NewWindow(mygo.WindowOptions{Title: "Counter", Content: ui.View(counter)})
//
// view runs once per window, on the main thread, as the window opens: what
// it makes lasts as long as the window, and changes as the signals it
// binds do.
func View(view func()) *Content { return &Content{view: view} }

// RegisterFont adds a TrueType or OpenType font, or collection, that text
// can use as s.Font family. An empty family keeps the font's own name.
// Text reads data in place for as long as the app runs: don't change it
// afterwards.
func RegisterFont(data []byte, family string) error {
	return text.RegisterAppFont(data, family)
}

// A FontFamily is a font family text can use, as FontFamilies lists it.
type FontFamily struct {
	// Name is the family as s.Font and Theme.Font take it.
	Name string
	// Monospaced is whether its regular font gives every character the
	// same advance, as a terminal's or a code editor's font setting
	// offers.
	Monospaced bool
	// Registered is whether the app registered it with RegisterFont, under
	// Name: the name it gave, or the font's own when it gave none.
	Registered bool
}

// FontFamilies lists the font families text can use, as a font setting
// offers them: the app's registered ones first, then the system's, each
// once, sorted without regard to case. A font registered under a name the
// app gave is listed under that name alone. Browsers do not tell what
// fonts they have: there the list holds the registered families alone,
// and a family is Monospaced once its font has loaded.
//
// The first call asks the system for its families, which takes a while
// with many fonts installed (tens of milliseconds on a Mac with hundreds),
// without holding up the windows' text; later calls reuse that list, until
// RegisterFont, so fonts installed while the app runs show after a
// restart. It is safe from any goroutine.
func FontFamilies() []FontFamily {
	families := text.Shared().FontFamilies()
	out := make([]FontFamily, len(families))
	for i, f := range families {
		out[i] = FontFamily(f)
	}
	return out
}

// gpuRenderer draws scenes on the GPU.
type gpuRenderer interface {
	Render(s *scene.Scene) error
	Release()
}

// invalidator is a GPU renderer that draws only what changed into a target
// a resize makes anew: Invalidate has the next frame draw whole.
type invalidator interface{ Invalidate() }

// deferringRenderer is a GPU renderer whose frame may draw nothing while
// the toolkit holds every buffer it draws into (Linux's): Deferred
// reports whether the last did, and the renderer asks the surface for a
// frame as one is let go, in which the scene renders again.
type deferringRenderer interface{ Deferred() bool }

// skippingRenderer is a GPU renderer that paces the frames following each
// other only as it presents one (Direct3D's): a frame that renders
// nothing, as one in which a frame loop changed nothing, tells it
// (SkipFrame) for the next to wait for the display's refresh all the same.
type skippingRenderer interface{ SkipFrame() }

// renewableRenderer is a GPU renderer that outlives the surface's native
// objects (Android's).
type renewableRenderer interface {
	gpuRenderer
	Detach()
	Attach(n platform.SurfaceNative) error
}

// enableAccessibility, where the platform has it, links the bridge of its
// surfaces to assistive technology, which apps without native UI do not
// carry: Linux's desktops set it (access_linux.go).
var enableAccessibility func()

// newGPU makes the GPU renderer of a surface; tests replace it.
var newGPU = newGPURenderer

// prepareGPU, where the platform has it, reports whether what the GPU
// renderers need, that is slow to make, is made: where it is not, it makes
// it off the main thread, and ready, unless nil, runs once it is, or failed
// to be, on any goroutine. It is called on the main thread, with the
// surface the renderer would draw on. Windows sets it: the first
// D3D11CreateDevice of a process takes up to a second on some drivers
// (#2688). So does Linux, where the Vulkan instance is made on the main
// thread, after GTK's own, and the device off it (#2965).
var prepareGPU func(s platform.Surface, ready func()) bool

// AttachContent connects the content to a window; package mygo calls it.
func (v *Content) AttachContent(conn *surface.Conn) {
	surface.Current = currentConn
	h := &windowHost{conn: conn}
	windowOpened(h)
	e := newEngine(h)
	e.accessPace, e.accessLater = accessPace, h.later
	h.e = e
	conn.Event = h.event
	conn.ThemeChanged = func() {
		h.uiFont()
		// The text system is every window's: the first told of a new font
		// changes it, and all lay out their text anew.
		if gen := e.text.Generation(); gen != h.textGen {
			h.textGen = gen
			e.shapeAnew()
		}
		h.preferences()
		e.systemTheme()
	}
	conn.Changed = func() {
		h.direction()
		e.wake()
	}
	conn.Handle = e.handle
	conn.LocaleChanged = func() {
		e.setLanguage(h.locale())
		if fn := e.localeChanged; fn != nil {
			e.handle(fn)
		}
		if fn := e.regionChanged; fn != nil {
			fn()
		}
		h.direction()
	}
	conn.ActiveChanged = h.activeChanged
	conn.Capture = h.capture
	conn.Detach = h.detach
	if enableAccessibility != nil {
		enableAccessibility()
	}
	e.corners = conn.ContentCorners
	e.escape = conn.Escape
	if conn.ContentSize != nil && conn.FitWidth != nil {
		h.fitContent()
	}
	h.uiFont()
	h.preferences()
	h.activeChanged()
	e.text.SetLanguage(h.locale())
	h.textGen = e.text.Generation()
	h.direction()
	h.watchFonts()
	go text.Shared().Preload()
	if h.preparesGPU() {
		prepareGPU(conn.Surface, nil)
	}
	e.systemTheme()
	h.size()
	h.automate()
	// Before the inspector, which reports signals used off the main thread
	// from then on: a Recorder's frame may be under way elsewhere.
	if conn.PostMain != nil && conn.IsMainThread != nil && windowsMain.Load() == nil {
		useMain(&graphHost{post: conn.PostMain, isMain: conn.IsMainThread})
	}
	if inspectorBuilt && inspectorAttach != nil {
		inspectorAttach(h)
	}
	// The view runs once NewWindow returned, which it may use (#1053): as
	// the window's first event comes, as its first frame does, or on the
	// main loop's next turn, whichever is first.
	h.view = v.view
	if conn.Post != nil {
		conn.Post(h.mount)
	}
	h.requestFrame()
}

// systemTheme follows the system's appearance, unless the app set a theme:
// the default themes, as the desktop's preferences have them
// (WithPreferences), or the app's (SetThemes). A window asks the system;
// elsewhere, as in a Tester, it is what SetDark recorded, or the current
// theme's while nothing was recorded.
func (e *engine) systemTheme() {
	h, ok := e.host.(*windowHost)
	if ok && h.conn.IsDark != nil {
		e.systemDark = h.conn.IsDark()
	}
	if e.themeSet {
		return
	}
	if ok && h.conn.IsDark != nil {
		e.applySystemTheme(h.conn.IsDark())
		return
	}
	dark := e.theme.Dark
	if e.systemDarkSet {
		dark = e.systemDark
	}
	e.applySystemTheme(dark)
}

// applySystemTheme sets the theme the desktop's dark preference dark
// asks for: the default themes, as the desktop's preferences have them
// (WithPreferences), or the app's (SetThemes).
func (e *engine) applySystemTheme(dark bool) {
	light, darkT := lightTheme, darkTheme
	if e.themes[0] != nil {
		light, darkT = e.themes[0], e.themes[1]
	}
	t := light
	if dark {
		t = darkT
	}
	if e.themes[0] == nil {
		t = e.followed(t)
	}
	e.setTheme(t)
}

// followed returns the default theme t as the desktop's preferences have
// it, the same theme as long as they do not change.
func (e *engine) followed(t *Theme) *Theme {
	p := e.preferences()
	if p.Accent == (style.Color{}) && !p.HighContrast && (p.TextScale == 0 || p.TextScale == 1) {
		return t
	}
	if e.follows.from == t && e.follows.prefs == p {
		return e.follows.to
	}
	e.follows.from, e.follows.prefs, e.follows.to = t, p, t.WithPreferences(p)
	return e.follows.to
}

// platformPreferences returns the desktop's settings as the content takes
// them.
func platformPreferences(p platform.Preferences) Preferences {
	pr := Preferences{
		ReduceMotion: p.ReduceMotion, ReduceTransparency: p.ReduceTransparency, HighContrast: p.HighContrast,
		AlwaysShowScrollbars: p.AlwaysShowScrollbars,
		TextScale:            float32(p.TextScale), Pointer: PointerAccuracy(p.Pointer), AnyPointer: PointerAccuracy(p.AnyPointer),
		NoHover: p.NoHover, NoAnyHover: p.NoAnyHover,
	}
	if p.Accent.A > 0 {
		pr.Accent = style.RGB(p.Accent.R, p.Accent.G, p.Accent.B)
	}
	if pr.TextScale <= 0 {
		pr.TextScale = 1
	}
	return pr
}

// The themes a window follows the system's appearance with.
var lightTheme, darkTheme = LightTheme(), DarkTheme()

// currentConn returns the connection of the window whose view is being
// made or whose handlers run, and nil outside them, or in a Tester
// (surface.Current, for mygo.CurrentWindow).
func currentConn() *surface.Conn {
	if top == &outside {
		return nil
	}
	if h, ok := top.e.host.(*windowHost); ok {
		return h.conn
	}
	return nil
}

// windowHost presents frames on a window's surface, with a GPU renderer
// when the platform has one and in memory otherwise.
type windowHost struct {
	conn *surface.Conn
	e    *engine
	// textGen is the text system's generation as the window last looked
	// for a change of the interface font.
	textGen uint64
	// clock is a test's time, time.Now when nil.
	clock func() time.Time
	gpu   gpuRenderer
	// gpuTried tells that a frame tried to make the GPU renderer, and
	// gpuSince when the renderer was made; after a failure, retryAt is when
	// one tries again, and backoff how long the next failure waits.
	gpuTried bool
	gpuSince time.Time
	// onGPU tells that the first frame's renderer drew on a GPU, and
	// degraded that one drawing in software took its place since, which
	// tries for the GPU again from time to time.
	onGPU, degraded bool
	// parked is the GPU renderer kept while the surface has no native
	// objects to draw into, since SurfaceRenew (renewableRenderer): the
	// next makeGPU attaches it to the new ones; renewed tells the next
	// frame to tell the surface it is the first on them.
	parked  renewableRenderer
	renewed bool
	// gpuWaiting tells that frames draw in memory while what the GPU
	// renderer needs is made off the main thread (prepareGPU), and
	// gpuAsked that a frame asked for it, which one does once.
	gpuWaiting, gpuAsked bool
	retryAt              time.Time
	backoff              time.Duration
	soft                 raster.Renderer
	last                 *scene.Scene
	// framing tells that the surface asked for the frame being drawn;
	// unshown that a frame was built outside one (a capture,
	// plugins/automation's Settle), which the next shows; deferred that
	// the GPU renderer drew nothing of the last (deferringRenderer),
	// which the next draws, and presents counts the frames presented.
	framing  bool
	unshown  bool
	deferred bool
	presents uint
	// held tells that a frame the surface asked for waited, as nothing
	// of the window shows (holds), and inputDue that input came since
	// the last frame, which draws all the same.
	held, inputDue bool
	shown          bool
	detached       bool
	// timers are the runtime's timers of after not fired yet, which
	// detach stops.
	timers map[*hostTimer]struct{}
	// view is the view to make, until the window first needs it (mount).
	view func()
	bg   scene.Color
	// told is what accelerated last told the frame being painted, and
	// toldAsked that a frame asked (Painter.Accelerated); rechecking that
	// it rechecks after each frame.
	told, toldAsked, rechecking bool
	// wide tells that the GPU renderer draws the colors of scenes outside
	// the sRGB gamut (see wideHold), until wideUntil.
	wide      bool
	wideUntil time.Time
	// wait is what the window's paced frames wait on (displaywait.go),
	// and frameAt the time the display asked for the frame drawn once it
	// could take it.
	wait    *displayWait
	frameAt time.Time
	// frameClock0 is the host's time of the frame that anchored its
	// display's clock to Go's at frameOrigin, and lastFrameAt the time of
	// the last frame mapped (frameTime).
	frameClock0              float64
	frameOrigin, lastFrameAt time.Time
	// lastPresent is when the last frame was presented, and idleTimer
	// runs idle once frames stop, at idleAt when idleArmed.
	lastPresent time.Time
	idleTimer   *time.Timer
	idleAt      time.Time
	idleArmed   bool
	// Activity watermarks so styles, shaped text and shared glyph atlases
	// can rest once they go quiet even while small repaints keep
	// presenting frames.
	treeGen         uint64
	treeAt          time.Time
	treeRest        bool
	stylesRest      bool
	styleSweeps     uint64
	styleGrown      int
	styleGrownAt    time.Time
	layoutsMade     uint64
	shapeAt         time.Time
	shapingRest     bool
	atlasRetry      bool
	atlasRetryFrame uint64
}

// frameIdle is how long after the last frame the host frees the frame
// drawn in memory, as large as the window, the GPU renderer what its
// frames took (TrimIdle), and the surface gives back what its frames took
// (platform.IdleSurface). The next frame draws whole.
const frameIdle = 2 * time.Second

// idleTrimmer is a GPU renderer that gives back what its frames took, its
// textures and buffers, once the window is idle (Direct3D 11's): Metal's
// and Vulkan's trim themselves.
type idleTrimmer interface{ TrimIdle() }

// armIdle has idle run d from now, unless it runs sooner already.
func (h *windowHost) armIdle(d time.Duration) {
	if h.conn.Post == nil {
		return
	}
	at := h.now().Add(d)
	if h.idleArmed && !h.idleAt.After(at) {
		return
	}
	h.idleAt, h.idleArmed = at, true
	if h.idleTimer == nil {
		w := weak.Make(h)
		h.idleTimer = time.AfterFunc(d, func() {
			if h := w.Value(); h != nil {
				h.conn.Post(h.idle)
			}
		})
	} else {
		h.idleTimer.Reset(d)
	}
}

// tidyLater has the engine tidy what it let go of out of sight (tidy)
// once the window is idle.
func (h *windowHost) tidyLater() { h.armIdle(frameIdle) }

// noteActivity records when the window's tree, style table or text
// shaping last changed, so idle can rest them once they go quiet even
// while small repaints keep presenting frames.
func (h *windowHost) noteActivity(now time.Time) {
	e := h.e
	if e.treeGen != h.treeGen {
		h.treeGen = e.treeGen
		h.treeAt = now
		h.treeRest = true
		h.stylesRest = true
		h.atlasRetry = false
	}
	if e.styles.sweeps != h.styleSweeps {
		h.styleSweeps = e.styles.sweeps
		if e.styles.compactable() {
			h.stylesRest = true
		}
	}
	if e.styles.grown != h.styleGrown {
		h.styleGrown = e.styles.grown
		h.styleGrownAt = now
	}
	if e.text != nil {
		if m := e.text.LayoutsMade(); m != h.layoutsMade {
			h.layoutsMade = m
			h.shapeAt = now
			h.shapingRest = true
		}
	}
}

// stylesRested records that restStyles ran at now.
func (h *windowHost) stylesRested(now time.Time) {
	h.stylesRest = false
	h.styleSweeps = h.e.styles.sweeps
	h.styleGrown = h.e.styles.grown
	h.styleGrownAt = now
}

// textRested records that ReleaseShaping and TrimAtlases ran at now; if an
// atlas stayed oversized because recent frames' glyphs have not yet aged
// out, it schedules one retry once KeptGlyphFrames have elapsed.
func (h *windowHost) textRested(now time.Time) {
	t := h.e.text
	h.shapingRest = false
	h.layoutsMade = t.LayoutsMade()
	h.shapeAt = now
	if t.AtlasOversized() {
		h.atlasRetry = true
		h.atlasRetryFrame = t.Frames() + text.KeptGlyphFrames
	} else {
		h.atlasRetry = false
	}
}

// sharedTextInFrame reports whether any window sharing h's text system is
// currently mid-frame (possible through a nested event loop): glyphs must
// not move while a frame still uses their coordinates.
func (h *windowHost) sharedTextInFrame() bool {
	if h.e.text == nil {
		return false
	}
	for _, c := range current {
		if c.e != nil && c.e.inFrame && c.e.text == h.e.text {
			return true
		}
	}
	return false
}

// restActive rests the parts that do not need a quiet window (styles,
// shaped text and oversized shared glyph atlases) once their own activity
// has been quiet for frameIdle, while frames keep presenting. Frame
// buffers (soft, GPU TrimIdle, IdleSurface) wait for a quiet window.
func (h *windowHost) restActive(now time.Time) {
	e := h.e
	treeQuiet := !h.treeAt.IsZero() && now.Sub(h.treeAt) >= frameIdle
	if len(e.retired) == 0 && (h.stylesRest && treeQuiet || e.styles.grown > 0 && !h.styleGrownAt.IsZero() && now.Sub(h.styleGrownAt) >= frameIdle) {
		if e.restStyles() {
			h.stylesRested(now)
		}
	}
	if e.text == nil || h.sharedTextInFrame() {
		return
	}
	shapingQuiet := h.shapingRest && !h.shapeAt.IsZero() && now.Sub(h.shapeAt) >= frameIdle
	if shapingQuiet || h.shapingRest && h.treeRest && treeQuiet {
		e.text.ReleaseShaping()
		h.shapingRest = false
		h.layoutsMade = e.text.LayoutsMade()
		h.shapeAt = now
	}
	if h.treeRest && treeQuiet || shapingQuiet {
		if treeQuiet {
			h.treeRest = false
		}
		e.text.TrimAtlases()
		if e.text.AtlasOversized() {
			h.atlasRetry = true
			h.atlasRetryFrame = e.text.Frames() + text.KeptGlyphFrames
		} else {
			h.atlasRetry = false
		}
	} else if h.atlasRetry && e.text.Frames() >= h.atlasRetryFrame {
		h.atlasRetry = false
		e.text.TrimAtlases()
	}
}

// idle runs on the main thread after frames stop: it frees the frame drawn
// in memory, what text shaped lately keeps and what the GPU renderer's
// frames took, and has the surface give back memory, once the window is idle for
// frameIdle. A frame since rearms it, still resting styles, shaped text and
// oversized glyph atlases once they have been quiet for frameIdle.
func (h *windowHost) idle() {
	h.idleArmed = false
	if h.detached {
		return
	}
	now := h.now()
	h.noteActivity(now)
	if !h.lastPresent.IsZero() {
		if since := now.Sub(h.lastPresent); since < frameIdle {
			h.restActive(now)
			h.armIdle(frameIdle - since)
			return
		}
	}
	// A nested event loop can run idle during another window's frame.
	// Don't move glyphs while that frame still uses their coordinates.
	if h.sharedTextInFrame() {
		h.armIdle(frameIdle)
		return
	}
	h.e.tidy()
	if h.e.restStyles() {
		h.stylesRested(now)
	}
	h.soft.Release()
	if h.e.text != nil {
		h.e.text.ReleaseShaping()
		h.e.text.TrimAtlases()
		h.textRested(now)
	}
	h.treeRest = false
	if r, ok := h.gpu.(idleTrimmer); ok {
		r.TrimIdle()
	}
	if s, ok := h.conn.Surface.(platform.IdleSurface); ok {
		s.Idle()
	}
}

// direction lays the window out in the direction of the app's language,
// or the one MYGO_DIRECTION asks for (package mygo tells).
func (h *windowHost) direction() {
	if h.conn.RightToLeft != nil {
		h.e.setDirection(h.conn.RightToLeft())
	}
}

func (h *windowHost) locale() string {
	if h.conn.Locale != nil {
		return h.conn.Locale()
	}
	return ""
}

// preferences reads the desktop's settings that the content follows:
// whether it asks for less motion, transparency, more contrast.
func (h *windowHost) preferences() {
	if h.conn.Preferences != nil {
		pr := h.conn.Preferences()
		h.e.touchCfg = pr.Touch
		h.e.setPreferences(platformPreferences(pr))
	}
}

func (h *windowHost) uiFont() {
	sys := text.Shared()
	if h.conn.UIFont != nil {
		sys.SetUIFamily(h.conn.UIFont())
	}
	if h.conn.FontRendering != nil {
		r := h.conn.FontRendering()
		sys.SetFontRendering(r.Antialias, r.Hinting, r.Subpixels, r.HintMetrics)
	}
}

// size reads the surface's size into the engine.
func (h *windowHost) size() {
	w, ht, s := h.conn.Surface.Size()
	if s <= 0 {
		s = 1
	}
	e := h.e
	e.setSize(float32(w), float32(ht), float32(s))
	if e.touch != nil {
		e.touch.surface(h.conn.Surface)
	}
}

func (h *windowHost) requestFrame() {
	if !h.detached {
		h.conn.Surface.RequestFrame()
	}
}

func (h *windowHost) post(fn func()) {
	if h.conn.Post != nil {
		h.conn.Post(fn)
	}
}

func (h *windowHost) primarySelection() primarySelectionSurface {
	s, _ := h.conn.Surface.(primarySelectionSurface)
	return s
}

func (h *windowHost) clipboard() clipboard {
	if h.conn.Clipboard == nil {
		return nil
	}
	return h.conn.Clipboard
}

func (h *windowHost) now() time.Time {
	if h.clock != nil {
		return h.clock()
	}
	return time.Now()
}

// wakeAt runs the engine's timers due at t, on the main thread.
func (h *windowHost) wakeAt(t time.Time) (stop func()) {
	return h.after(time.Until(t), func() { h.e.runTimers(time.Now()) })
}

// later runs fn on the main thread once d passed, unless the content was
// detached meanwhile.
func (h *windowHost) later(d time.Duration, fn func()) { h.after(d, fn) }

// hostTimer pairs a runtime timer with the main-thread callback it runs:
// stop and detach clear fn so a stopped timer sitting as a zombie in Go's
// timer heap keeps neither the host nor the callback's state alive.
type hostTimer struct {
	rt *time.Timer
	fn func()
}

// after runs fn on the main thread once d passed, unless the content was
// detached meanwhile, and returns a function stopping it. The runtime
// holds the timer until it fires or is swept: weak references and clearing
// fn ensure a stopped timer keeps neither the window nor fn alive (#3376).
func (h *windowHost) after(d time.Duration, fn func()) (stop func()) {
	t := &hostTimer{fn: fn}
	w := weak.Make(h)
	t.rt = time.AfterFunc(d, func() {
		if h := w.Value(); h != nil {
			h.post(func() {
				cb := t.fn
				t.fn = nil
				delete(h.timers, t)
				if cb != nil && !h.detached {
					cb()
				}
			})
		}
	})
	if h.timers == nil {
		h.timers = map[*hostTimer]struct{}{}
	}
	h.timers[t] = struct{}{}
	return func() {
		t.rt.Stop()
		t.fn = nil
		delete(h.timers, t)
	}
}

func (h *windowHost) popupMenu(m *platform.Menu, x, y float32, chosen func(int)) bool {
	if h.conn.PopupMenu == nil {
		return false
	}
	h.conn.PopupMenu(m, float64(x), float64(y), chosen)
	return true
}

func (h *windowHost) setCursor(c style.CursorShape) {
	// The style's cursors are the platform's after 0, not set.
	pc := platform.CursorDefault
	if c != 0 {
		pc = platform.Cursor(c - 1)
	}
	h.conn.Surface.SetCursor(pc)
}

func (h *windowHost) setTextInput(t platform.TextInputState) { h.conn.Surface.SetTextInput(t) }

func (h *windowHost) updateAccessibility(t *platform.AccessTree) {
	h.conn.Surface.UpdateAccessibility(t)
}

// prepareAccess makes the tree the window tells its platform's: the
// engine compares it, so prepared, with the one told last.
func (h *windowHost) prepareAccess(t *platform.AccessTree) { platformChoice(t) }

// event handles an event of the surface.
func (h *windowHost) event(ev platform.SurfaceEvent) bool {
	if h.detached {
		return false
	}
	h.mount()
	e := h.e
	switch ev.Kind {
	case platform.SurfaceRenew, platform.SurfaceLowMemory:
		if ev.Kind == platform.SurfaceLowMemory && e.touch != nil {
			// What the next frames shape again: phones tell.
			e.touch.lowMemory()
		}
		if r, ok := h.gpu.(renewableRenderer); ok && ev.Kind == platform.SurfaceRenew {
			// Kept, for the surface's new native objects (#2055).
			r.Detach()
			h.releaseParked()
			h.parked = r
		} else if h.gpu != nil {
			h.gpu.Release()
		}
		h.gpu = nil
		h.gpuTried, h.retryAt = false, time.Time{}
		e.markAll(dirtyPaint)
		if ev.Kind == platform.SurfaceLowMemory {
			// What the next frame paints again, as all of it repaints: the
			// software frame buffer, the scenes and what they hold, the
			// SVGs drawn and what painting paths reuses.
			h.releaseParked()
			h.soft.Release()
			h.last = nil
			e.cur, e.prev = &scene.Scene{}, &scene.Scene{}
			e.pictures, e.picturesBy = nil, nil
			e.paths = nil
		} else {
			h.renewed = true
			e.prev.Reset(0, 0, scene.Color{})
		}
		h.requestFrame()
		return false
	case platform.SurfaceFocus, platform.SurfaceBlur:
		// Showing a window can fire focus or blur synchronously before
		// the first frame. Focus changes only update activity and input
		// state, so handle them directly without forcing eager layout
		// and paint.
		return e.event(ev)
	case platform.SurfaceHidden, platform.SurfaceShown:
		if ev.Kind == platform.SurfaceHidden {
			// Input that came before, as the click or key that hid the
			// window, draws as it shows again, as what changes out of
			// sight does: a frame drawn now would only take a drawable
			// as large as the window, which nobody sees (#3342).
			h.inputDue = false
		}
		h.tellOccluded()
		if ev.Kind == platform.SurfaceHidden {
			// What was removed while it showed, which no frame freed
			// yet, is freed once idle.
			h.e.askTidy()
		}
		if ev.Kind == platform.SurfaceShown && h.held && !h.occluded() {
			// What changed out of sight draws now.
			h.held = false
			h.requestFrame()
		}
	case platform.SurfaceResize:
		if r, ok := h.gpu.(invalidator); ok {
			r.Invalidate()
		}
		h.size()
		e.wake()
		return false
	case platform.SurfaceFrame:
		// At the display's time for the frame, where the host gives one;
		// a frame that waits for the display draws at it too (frameAt).
		at := time.Now()
		if ev.FrameTime > 0 {
			at = h.frameTime(ev.FrameTime, at)
		}
		if ev.Paced && h.waitDisplay(at) {
			return true
		}
		h.drawsNow()
		if !h.frameAt.IsZero() {
			// Drawn once the display could take it (waitDisplay): at the
			// time it asked for the frame. One held as well draws at the
			// time it does.
			at, h.frameAt = h.frameAt, time.Time{}
		}
		if h.holds() {
			h.held = true
			return false
		}
		h.held, h.inputDue = false, false
		h.framing = true
		defer func() { h.framing = false }()
		h.size()
		again, n := h.deferred, h.presents
		if (h.unshown || again) && e.atlasesMoved() {
			// Another window may have repacked the shared atlases while
			// this frame waited to show. Its glyphs have moved.
			e.markAll(dirtyPaint)
		}
		e.frame(at)
		if (h.unshown || again && h.presents == n) && h.last != nil {
			h.present(h.last)
		} else if h.presents == n && e.asked && h.last != nil {
			h.skipped()
		}
		return false
	}
	if h.last == nil && !e.inFrame && !e.closed {
		// Input before the first frame, as a click on a window as it
		// shows: the view is laid out and painted first, for the event
		// to find what it lands on. The frame shows as the surface asks.
		h.size()
		e.frame(time.Now())
	}
	switch ev.Kind {
	case platform.SurfaceHidden, platform.SurfaceShown, platform.SurfaceCommandEnabled:
	default:
		// Input, and assistive technology turning on, which reads what
		// the window shows now: the frame after it draws, out of sight
		// or not.
		h.inputDue = true
		if h.held {
			h.held = false
			h.requestFrame()
		}
	}
	took := e.event(ev)
	return took
}

// frameTime maps hostTime, the time the host's display shows a frame at
// (SurfaceEvent.FrameTime), in seconds of its monotonic clock, to Go's
// clock, so that flings and animations step by the display's refreshes
// rather than by when Go happens to wake up: anchored at now on the first
// frame, and again whenever the two drift more than 50 ms apart, as after
// a frame that ran late. Frames never go back in time.
func (h *windowHost) frameTime(hostTime float64, now time.Time) time.Time {
	t := h.frameOrigin.Add(time.Duration((hostTime - h.frameClock0) * float64(time.Second)))
	if d := t.Sub(now); h.frameClock0 == 0 || hostTime < h.frameClock0 || d > 50*time.Millisecond || d < -50*time.Millisecond {
		h.frameClock0, h.frameOrigin, t = hostTime, now, now
	}
	if t.Before(h.lastFrameAt) {
		t = h.lastFrameAt
	}
	h.lastFrameAt = t
	return t
}

// holds reports whether the frame the surface asks for waits until some
// of the window shows: nothing of it does, as browsers draw nothing for
// windows out of sight and as Apple asks of Mac apps, rather than frames
// nobody sees. One still draws after input, as keys typed into a key
// window another app's covers, and as assistive technology turns on;
// and none waits before the window's first frame reached its surface
// (occluded). What waits draws as the window shows (SurfaceShown), and
// a capture or plugins/automation's Settle builds it at once.
func (h *windowHost) holds() bool {
	return !h.inputDue && !h.e.inFrame && h.occluded()
}

// present shows a scene.
func (h *windowHost) present(s *scene.Scene) {
	if h.detached {
		return
	}
	h.last = s
	if s.Width <= 0 || s.Height <= 0 {
		return
	}
	if s.Background != h.bg {
		h.bg = s.Background
		if b, ok := h.conn.Surface.(platform.BackgroundSurface); ok {
			b.SetBackground(platform.Color(s.Background))
		}
	}
	if !h.framing {
		h.unshown = true
		h.requestFrame()
		return
	}
	h.unshown = false
	now := h.now()
	h.lastPresent = now
	h.noteActivity(now)
	h.armIdle(frameIdle)
	due := !h.retryAt.IsZero() && !time.Now().Before(h.retryAt)
	switch {
	case h.waitGPU():
		// Drawn in memory, and shown, while the device is made.
	case !h.gpuTried || h.gpu == nil && due:
		h.makeGPU()
	case due && h.degraded:
		// Drawing in software since the GPU went away: is it back?
		h.gpu.Release()
		h.gpu = nil
		h.makeGPU()
	}
	defer h.ready()
	if w := wideOn.Load(); w != nil {
		w.host(h, s)
	}
	h.presents++
	h.deferred = false
	if h.render(s) {
		if h.soft.Image.Pix != nil {
			h.soft.Release()
		}
		if d, ok := h.gpu.(deferringRenderer); ok {
			h.deferred = d.Deferred()
		}
		return
	}
	// Moving layers on whole pixels: copied, not resampled, every frame.
	h.soft.Snap = true
	damage := h.soft.Render(s)
	m := &h.soft.Image
	if d, ok := h.conn.Surface.(platform.DamageSurface); ok {
		d.PresentDamage(m.Pix, m.Stride, m.W, m.H, damage)
	} else {
		h.conn.Surface.PresentPixels(m.Pix, m.Stride, m.W, m.H)
	}
	h.refreshPresented()
}

// skipped paces the frame following one that changed nothing and so
// presented nothing, as a frame loop's that changes nothing it shows, as
// one presented is paced: on a surface whose frames come as soon as asked
// for (platform.ImmediateFrameSurface), as Windows', they would otherwise
// follow each other as fast as the main thread runs them (#3359).
func (h *windowHost) skipped() {
	if h.gpu != nil {
		if r, ok := h.gpu.(skippingRenderer); ok {
			r.SkipFrame()
		}
		return
	}
	h.refreshPresented()
}

// ready tells the surface and the window that the first frame reached it.
func (h *windowHost) ready() {
	if h.shown && !h.renewed {
		return
	}
	first := !h.shown
	h.shown, h.renewed = true, false
	if f, ok := h.conn.Surface.(platform.FirstFrameSurface); ok {
		// Android's host holds the window's first draw back for it, on
		// the surface's new native objects too.
		f.FirstFrame()
	}
	if first && h.conn.Ready != nil && h.conn.Post != nil {
		h.conn.Post(h.conn.Ready)
	}
}

// preparesGPU reports whether what the GPU renderer needs is made off the
// main thread (prepareGPU).
func (h *windowHost) preparesGPU() bool {
	return prepareGPU != nil && h.conn.Post != nil && os.Getenv("MYGO_GPU") != "0" &&
		h.conn.Surface.Native() != (platform.SurfaceNative{})
}

// waitGPU reports whether the frame draws in memory while what the GPU
// renderer needs is made off the main thread, as it may be for the first
// frame, which then shows the window at once.
func (h *windowHost) waitGPU() bool {
	if h.gpuWaiting || h.gpuAsked {
		return h.gpuWaiting
	}
	h.gpuAsked = true
	if !h.preparesGPU() {
		return false
	}
	if n := h.conn.Surface.Native(); n == (platform.SurfaceNative{}) || n.Composed ||
		prepareGPU(h.conn.Surface, func() { h.conn.Post(h.gpuReady) }) {
		return false
	}
	h.gpuWaiting = true
	return true
}

// gpuReady draws the window again once what its GPU renderer needs is
// made.
func (h *windowHost) gpuReady() {
	h.gpuWaiting = false
	if h.detached {
		return
	}
	h.e.markAll(dirtyPaint)
}

// wideRenderer is a GPU renderer that can draw the colors of scenes
// outside the sRGB gamut (Metal's).
type wideRenderer interface {
	// SetWide has the frames drawn from now on show those colors, into
	// drawables of a wide gamut, or their nearest sRGB ones, and reports
	// whether they do.
	SetWide(on bool) bool
}

// A window whose screen shows more than sRGB, as a Mac's Display P3
// screen, draws the colors of style.Oklch and style.P3 outside the sRGB
// gamut once a frame has some, on the GPU, whose drawables then hold
// float16 components, and goes on for wideHold after the last frame with
// some: a blinking caret or a color in transition does not switch the
// drawables back and forth. The CPU draws sRGB colors. A window on an
// sRGB screen draws the nearest sRGB colors, as it would show anyway.
const wideHold = 2 * time.Second

// useWide has the GPU renderer draw the colors of s outside the sRGB gamut
// when the window shows them (see wideHold), and reports whether it does.
// (A function, not a method, which the type descriptors of every app
// would list: wideFuncs.host calls it.)
func useWide(h *windowHost, s *scene.Scene, now time.Time) bool {
	w, ok := h.gpu.(wideRenderer)
	if !ok {
		return false
	}
	if len(s.Wide) > 0 {
		h.wideUntil = now.Add(wideHold)
	}
	if on := now.Before(h.wideUntil) && screenWide(h); on != h.wide {
		h.wide = w.SetWide(on)
	}
	return h.wide
}

// screenWide reports whether the window's screen shows more than sRGB.
func screenWide(h *windowHost) bool {
	w, ok := h.conn.Surface.(platform.WideGamutSurface)
	return ok && w.WideGamut()
}

// render draws s with the GPU renderer and reports whether it did. One
// that fails gives way to another made at once, in case the GPU is back
// already, or another, or Windows' software rasterizer, can draw; when
// that fails too, frames are drawn in memory until a later try. A frame
// the GPU did not finish in time is the exception: the driver is wedged,
// so it is drawn in memory and the GPU left alone until the wait is over.
func (h *windowHost) render(s *scene.Scene) bool {
	for try := 0; h.gpu != nil; try++ {
		g := h.gpu
		err := g.Render(s)
		if err == nil {
			return true
		}
		log.Printf("mygo: drawing without the GPU: %v", err)
		g.Release()
		h.gpu = nil
		if time.Since(h.gpuSince) > time.Minute {
			h.backoff = 0 // it worked for a while: the waits start over
		}
		if t, ok := g.(interface{ TimedOut() bool }); ok && t.TimedOut() || try > 0 {
			// A frame submitted now would wait the same timeout through,
			// and the window would show nothing all the while.
			h.retryLater()
			return false
		}
		h.makeGPU()
	}
	return false
}

// retryLater has a frame try the GPU again after a wait, longer after
// each failure.
func (h *windowHost) retryLater() {
	h.backoff = min(max(2*h.backoff, time.Second), 30*time.Second)
	h.retryAt = time.Now().Add(h.backoff)
}

// makeGPU makes the surface's GPU renderer: for the first frame, after one
// failed, and when the wait after a failure is over. Where the first frame
// cannot have one, the window draws in memory for good, and where it had a
// GPU, a renderer drawing in software in its place tries for the GPU
// again from time to time.
func (h *windowHost) makeGPU() {
	retry := h.gpuTried
	h.gpuTried, h.retryAt = true, time.Time{}
	n := h.conn.Surface.Native()
	if os.Getenv("MYGO_GPU") == "0" || n == (platform.SurfaceNative{}) {
		return
	}
	var err error
	r := h.attachParked(n)
	if r == nil {
		r, err = newGPU(n)
	}
	if err != nil {
		log.Printf("mygo: drawing without the GPU: %v", err)
		if retry {
			// Where the first frame had one, the GPU may come back.
			h.retryLater()
		}
		return
	}
	switch {
	case r == nil:
		return
	case !retry:
		h.onGPU = !software(r)
	case h.onGPU && software(r):
		if !h.degraded {
			log.Print("mygo: drawing in software until the GPU is back")
		}
		h.degraded = true
		h.retryLater()
	default:
		if h.degraded {
			log.Print("mygo: drawing with the GPU again")
		}
		h.degraded = false
	}
	h.gpu, h.gpuSince = r, time.Now()
	h.wide = false // the renderer draws sRGB until told otherwise
	h.tellOccluded()
	if p, ok := r.(interface{ SetPost(func(func())) }); ok && h.conn.Post != nil {
		p.SetPost(h.conn.Post)
	}
}

// attachParked returns the renderer kept since SurfaceRenew, drawing
// into the surface's new native objects n, and nil when there is none or
// it cannot: then it is released, and a new one made.
func (h *windowHost) attachParked(n platform.SurfaceNative) gpuRenderer {
	r := h.parked
	if r == nil {
		return nil
	}
	h.parked = nil
	if err := r.Attach(n); err != nil {
		log.Printf("mygo: making the GPU renderer again: %v", err)
		r.Release()
		return nil
	}
	if i, ok := r.(invalidator); ok {
		// What it drew went with the old native objects.
		i.Invalidate()
	}
	return r
}

// releaseParked releases the renderer kept since SurfaceRenew.
func (h *windowHost) releaseParked() {
	if h.parked != nil {
		h.parked.Release()
		h.parked = nil
	}
}

// occludedRenderer is a GPU renderer that gives back the memory of its
// frames sooner while nothing of the window shows (Metal's, whose
// drawables are each as large as the window): SetOccluded tells it.
type occludedRenderer interface{ SetOccluded(bool) }

// tellOccluded tells the GPU renderer whether nothing of the window shows,
// as the surface sends SurfaceHidden and SurfaceShown, and as it is made.
func (h *windowHost) tellOccluded() {
	if r, ok := h.gpu.(occludedRenderer); ok {
		r.SetOccluded(h.occluded())
	}
}

// mount makes the view, the first time.
func (h *windowHost) mount() {
	if v := h.view; v != nil && !h.detached {
		h.view = nil
		h.e.mount(v)
	}
}

// capture renders the last frame in memory.
func (h *windowHost) capture() (int, int, []byte) {
	h.mount()
	if h.last != nil && (h.e.atlasesMoved() || h.e.atlasesWritten()) {
		// Another window made room in the glyph atlases since the last
		// frame painted, so its glyphs are elsewhere now (#1920), or drew
		// in them, maybe over the masks the frame drew for the first time
		// (#750). A capture is rare: paint the frame again.
		h.e.markAll(dirtyPaint)
	}
	if h.last == nil || h.e.dirty() {
		h.e.frame(time.Now())
	}
	s := h.last
	if s == nil {
		return 0, 0, nil
	}
	var img raster.Image
	img.Resize(s.Width, s.Height)
	raster.Render(&img, s)
	return img.W, img.H, img.RGBA()
}

// detach lets go of everything once the window closed.
func (h *windowHost) detach() {
	h.detached = true
	defer windowClosed(h)
	h.e.close()
	for t := range h.timers {
		t.rt.Stop()
		t.fn = nil
	}
	h.timers = nil
	if h.idleTimer != nil {
		h.idleTimer.Stop()
		h.idleTimer = nil
	}
	h.soft.Release()
	if h.gpu != nil {
		h.gpu.Release()
		h.gpu = nil
	}
	h.releaseParked()
	h.view = nil
	h.last = nil
}

// close disposes the window's components and drops its nodes.
func (e *engine) close() {
	if e.closed {
		return
	}
	if e.inFrame || e.handling > 0 {
		// Closed from the frame's own work, or an event's: it ends first.
		e.closing = true
		return
	}
	e.closing = false
	e.closed = true
	if reactive.DisposedMemoDiagnostics && reactive.DisposedDepended != nil {
		defer reactive.DeferDisposedReports()()
	}
	if d, ok := e.gesture.(*dragger); ok {
		// A drag the window started is given up with it.
		d.escape()
	}
	if e.owner != nil {
		e.stopLanguage()
		e.owner.Dispose()
	}
	// What the layers opened from handlers made.
	for _, l := range e.layers {
		l.open = false
		if l.owner != nil {
			l.owner.Dispose()
		}
	}
	e.layers = nil
	e.stopTimers()
	if e.loops != nil {
		// Loops made outside a component (in a handler) belong to none,
		// which would stop them: they stop for good with the window.
		e.loops.dispose()
		e.loops = nil
	}
	if t, ok := e.tracks.(*scrollTracks); ok {
		t.unbind()
	}
	e.tracks = nil
	// What the app may still hold of the window, its Context, an
	// element, a ScrollState or a FrameLoop, holds no more than the
	// engine itself (#3374): the style table of a window open long grows
	// to megabytes.
	e.nodes, e.texts, e.tcache, e.ext, e.inks = nil, nil, nil, nil, nil
	e.keys, e.clips, e.free, e.retired, e.freeExt, e.dirSigs = nil, nil, nil, nil, nil, nil
	e.forScratch = forScratch{}
	e.pictures, e.picturesBy = nil, nil
	e.styles = styleTable{}
	e.painter = Painter{}
	e.cur, e.prev = &scene.Scene{}, &scene.Scene{}
	reactive.Trim()
}

// framePath tells how the window drew its last frame, for
// MYGO_FRAME_STATS: on the GPU, with what its renderer says of the frame,
// or on the CPU.
func (h *windowHost) framePath() string {
	if h.gpu == nil {
		return "drawn on the CPU"
	}
	if f, ok := h.gpu.(interface{ FrameInfo() string }); ok {
		return "drawn on the GPU: " + f.FrameInfo()
	}
	return "drawn on the GPU"
}
