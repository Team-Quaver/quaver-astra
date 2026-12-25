package ui

import (
	"slices"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

// FontRendering is how text is rasterized and laid out where the system's
// text stack does not know the desktop's settings (Pango on Linux), as a
// window takes them from the desktop. The zero value is GTK 4's automatic
// rendering (grayscale antialiasing, slight hinting, unhinted metrics);
// other engines ignore it.
type FontRendering struct {
	// Antialias is "none", "gray" or "subpixel"; "" leaves it to the
	// default.
	Antialias string
	// Hinting is "none", "slight", "medium" or "full"; "" leaves it to
	// the default.
	Hinting string
	// Subpixels is the order of the screen's subpixels: "rgb", "bgr",
	// "vrgb" or "vbgr"; "" leaves it to the default.
	Subpixels string
	// HintMetrics fits font metrics to whole pixels and puts glyphs on
	// whole pixels, as GTK 4's manual font rendering with
	// gtk-hint-font-metrics does (and GTK 3 did).
	HintMetrics bool
}

// TesterOptions are the window's settings a Tester starts with, from the
// first frame (NewTesterWith).
type TesterOptions struct {
	// Preferences are the desktop's settings that controls follow
	// (SetPreferences).
	Preferences Preferences
	// Dark starts in the dark appearance (SetDark).
	Dark bool
	// ReduceMotion starts with the desktop asking for less motion
	// (SetReduceMotion), as Preferences.ReduceMotion does: either asks.
	ReduceMotion bool
	// Now is the time the Tester's clock starts at: the same in every
	// run, so that a drawing that reads the time (Painter.Now,
	// Context.Now) draws the same pixels. The zero time starts it where
	// NewTester does. The clock moves only with the Tester's frames, never
	// with the wall clock: each Frame moves it on by 16 ms, and with it
	// every step that ends with one (Click, Key, Type, MoveTo, Resize,
	// SetDark…), whose handler runs at the time before its frame;
	// Advance(d) moves it on by d and one frame more. The first frame
	// (NewTester, NewTesterWith) moves it on by 16 ms as well.
	Now time.Time
	// FontRendering sets how text is rasterized and laid out on Linux
	// (Pango), as a window takes those settings from the desktop, before
	// the first frame. The zero value leaves GTK 4's automatic rendering.
	FontRendering FontRendering
}

// NewTesterWith makes view in a window of width×height DIPs, as NewTester
// does, with the window's settings of o from the first frame, which the
// view's first run sees:
//
//	tt := ui.NewTesterWith(view, 400, 300, ui.TesterOptions{Dark: true})
func NewTesterWith(view func(), width, height float32, o TesterOptions) *Tester {
	return newTester(nil, view, width, height, o)
}

// pev sends a pointer event of the mouse, or of the device UsePointer
// set, with its pressure.
func (t *Tester) pev(ev platform.SurfaceEvent) bool {
	if !ev.Touch {
		ev.Pointer, ev.Pressure = platform.PointerKind(t.ptr), float64(t.pressure)
	}
	return t.e.event(ev)
}

// UsePointer has the pointer's presses and moves from now on come from
// the device pointer, pressing with pressure, from 0 to 1, as a pen's,
// which a system tells: 0 is a mouse's, which tells none. The Tester
// starts with UsePointer(PointerMouse, 0). Calling it between moves while
// the pointer presses changes the pressure, as a pen pressing harder
// does:
//
//	tt.UsePointer(ui.PointerPen, 0.2)
//	tt.PressButton(p, 0, 1)
//	tt.UsePointer(ui.PointerPen, 0.9)
//	tt.MoveTo(p) // the pen presses harder where it stands
func (t *Tester) UsePointer(pointer PointerType, pressure float32) {
	t.ptr, t.pressure = pointer, pressure
}

// FailClipboard makes the view's writes of text to the clipboard from now
// on fail with err, copying nothing, as a browser refuses them without
// the user acting (Context.WriteClipboardThen); nil lets them through
// again.
func (t *Tester) FailClipboard(err error) { t.h.clip.err = err }

// WebViewAt returns the web view (WebView) that takes the pointer at p,
// as the window shows it: where the last frame showed it and painted
// nothing over it that takes the pointer; nil for none.
func (t *Tester) WebViewAt(p Point) NativeWebView {
	if w := t.webViewAt(p); w != nil {
		return w.v
	}
	return nil
}

// webViewAt returns the element showing the web view that takes the
// pointer at p, in the window's DIPs, nil for none.
func (t *Tester) webViewAt(p Point) *webElem {
	w, ok := t.e.web.(*webViews)
	if !ok {
		return nil
	}
	for i, pl := range slices.Backward(w.placed) {
		if i < len(w.shown) && pl.At(float64(p.X), float64(p.Y)) {
			return w.shown[i]
		}
	}
	return nil
}

// pageTakes reports whether a web view takes a press at the middle of
// r, a box of id's, as the system gives it the pointer before the
// window, and whether it is id's own, or one it holds or is in.
func (t *Tester) pageTakes(id nodeID, r Rect) (taken, own bool) {
	w := t.webViewAt(t.e.windowPoint(r.Center()))
	if w == nil {
		return false, false
	}
	return true, t.e.inside(id, w.id) || t.e.inside(w.id, id)
}

// openURLThen notes a URL OpenURLThen opened, and tells done what
// FailOpenURL says, at the next frame.
func (h *testHost) openURLThen(url string, done func(error)) {
	h.opened = append(h.opened, url)
	if done != nil {
		err := h.openErr
		h.post(func() { done(err) })
	}
}

// Timers returns how many timers are set (Context.After) and have neither
// run nor been cancelled: what a component sets, it cancels as it goes.
func (t *Tester) Timers() int { return len(t.e.timers) }

// NextTimer returns how long, on the Tester's clock, until the first of
// the timers set (Timers) is due, and false when none is set: what to
// Advance by for it to run.
func (t *Tester) NextTimer() (time.Duration, bool) {
	if len(t.e.timers) == 0 {
		return 0, false
	}
	first := t.e.timers[0].at
	for _, x := range t.e.timers[1:] {
		if x.at.Before(first) {
			first = x.at
		}
	}
	return max(first.Sub(t.now), 0), true
}
