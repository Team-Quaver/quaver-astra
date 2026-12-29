package ui

import (
	"fmt"
	"image"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/internal/i18nlink"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/raster"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/internal/uihook"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
)

// Tester runs a view without a window, for tests: it lays out and paints
// frames as a window would, and clicks, types and presses keys as a user
// does.
type Tester struct {
	e    *engine
	h    *testHost
	now  time.Time
	from int
	// writesFrom is the first of ownedWrites that are this Tester's,
	// staticFrom of staticEffects, storeFrom of storeWrites, and
	// disposedFrom of disposedMemos.
	writesFrom, staticFrom, storeFrom, disposedFrom int
	// held are the modifier keys held for the pointer's events
	// (HoldModifiers).
	held Modifiers
	// blurred had the focus as the window lost it (SetFocused).
	blurred nodeID
	// ptr and pressure are the pointer's device and its pressure
	// (UsePointer).
	ptr      PointerType
	pressure float32
}

// testHost is a Tester's window.
type testHost struct {
	// remakes counts what the view's Dynamics make anew (Remakes).
	remakes *remakeLog
	// text is the window's text system, set before it starts, or one of
	// the Testers' (useTesterText).
	text   *text.System
	asked  bool
	last   *scene.Scene
	cursor style.CursorShape
	input  platform.TextInputState
	// inputCalls counts the host's setTextInput calls.
	inputCalls int
	access     *platform.AccessTree
	// told are the texts the access trees announced.
	told []string
	// alerts are the texts the access trees read out at once.
	alerts []string
	// posted is what Context.Post sent, from any goroutine, under mu.
	mu     sync.Mutex
	posted []func()
	clip   testClipboard
	// opened are the URLs links opened, openErr what opening a file fails
	// with (FailOpenURL).
	opened  []string
	openErr error
	clock   time.Time
	// menu is the system's menu showing, and chosen what gets its choice
	// (Tester.Menu); native says the host has the system's menus.
	menu   *platform.Menu
	chosen func(int)
	menuAt Point
	native bool
	// plat is what the window does of the platform features.
	plat testPlatform
	// hz is the display's refresh rate (0 untold), and frameRate what
	// the window told it last (Painter.AnimationFrameRate).
	hz, frameRate float32
	// lang is the interface's language (Tester.SetLocale).
	lang string
	// touch is what the window shows as a touch screen's (EditMenu);
	// fingers has the window follow fingers from the start, as a phone's,
	// and stack is the system's stack of screens it shows a Router's
	// pages in (Router.SystemStack), nil for none.
	touch   testTouch
	fingers bool
	stack   platform.StackSurface
	// damage draws the frames presented in part, to compare with them
	// whole (MYGO_CHECK_DAMAGE).
	damage *damageCheck
}

func (h *testHost) requestFrame()     { h.asked = true }
func (h *testHost) framePath() string { return "drawn in memory" }
func (h *testHost) present(s *scene.Scene) {
	h.last = s
	if checkDamage {
		if h.damage == nil {
			h.damage = new(damageCheck)
		}
		h.damage.present(s)
	}
}
func (h *testHost) setCursor(c style.CursorShape) { h.cursor = c }
func (h *testHost) setTextInput(t platform.TextInputState) {
	h.inputCalls++
	h.input = t
}
func (h *testHost) heard(said []string) { h.told = append(h.told, said...) }
func (h *testHost) updateAccessibility(t *platform.AccessTree) {
	h.access, h.told = t, append(h.told, t.Announcements...)
	h.alerts = append(h.alerts, t.Alerts...)
}
func (h *testHost) post(fn func()) {
	h.mu.Lock()
	h.posted = append(h.posted, fn)
	h.mu.Unlock()
}

// takePosted returns what was posted, and forgets it.
func (h *testHost) takePosted() []func() {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.posted
	h.posted = nil
	return p
}

// pending reports whether functions were posted for the next frame.
func (h *testHost) pending() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.posted) > 0
}
func (h *testHost) clipboard() clipboard    { return &h.clip }
func (h *testHost) now() time.Time          { return h.clock }
func (h *testHost) wakeAt(time.Time) func() { return nil }

func (h *testHost) popupMenu(m *platform.Menu, x, y float32, chosen func(int)) bool {
	if !h.native {
		return false
	}
	h.menu, h.chosen, h.menuAt = m, chosen, Point{x, y}
	return true
}

// testClipboard is a Tester's clipboard: its text, and the formats
// beside it last written (Clipboard.SetData).
type testClipboard struct {
	text string
	data transfer.Data
	// err is what writes fail with (FailClipboard).
	err error
	// reading runs as the text is read, as a system's clipboard can run
	// the loop while it reads.
	reading func()
}

func (c *testClipboard) ReadText() string {
	if c.reading != nil {
		c.reading()
	}
	return c.text
}
func (c *testClipboard) WriteText(s string) {
	if c.err == nil {
		c.text, c.data = s, transfer.Data{}
	}
}

func (c *testClipboard) Formats() []transfer.Format {
	if f := c.data.Formats(); len(f) > 0 {
		return f
	}
	if c.text != "" {
		return []transfer.Format{transfer.Text}
	}
	return nil
}

func (c *testClipboard) ReadData(formats []transfer.Format) (transfer.Data, error) {
	if len(c.data.Formats()) == 0 {
		if c.text == "" {
			return transfer.Data{}, nil
		}
		return transfer.TextData(c.text), nil
	}
	return c.data, nil
}

func (c *testClipboard) WriteData(d transfer.Data, concealed bool, released func()) error {
	if c.err != nil {
		return c.err
	}
	c.data = d.Snapshot()
	c.text = ""
	if b, err := d.Read(transfer.Text); err == nil {
		c.text = string(b)
	}
	return nil
}

// untrackedReads are the reads reported (UntrackedRead) while Testers
// ran, ownedWrites the writes reported (WriteInOwnedScope), and
// staticEffects the Watches and Effects that read nothing
// (reportStatic).
var untrackedReads, ownedWrites, staticEffects, storeWrites []string

// watchGraph has the graph report to the Testers.
func watchGraph() {
	reactive.UntrackedRead = reportUntracked
	reactive.WriteInOwnedScope = reportOwnedWrite
	reactive.StoreWrittenOutside = reportStoreWrite
	if reactive.DisposedMemoDiagnostics {
		reactive.DisposedRead = reportDisposedRead
		reactive.DisposedDepended = reportDisposedDepended
	}
	reportStatic = reportStaticEffect
}

// treeHook sets uihook.Tree once.
var treeHook sync.Once

// NewTester makes view in a window of width×height DIPs, and lays out and
// paints its first frame.
func NewTester(view func(), width, height float32) *Tester {
	return newTester(nil, view, width, height, TesterOptions{})
}

// newTesterWith is NewTester with setup changing the window's host first.
func newTesterWith(setup func(h *testHost), view func(), width, height float32) *Tester {
	return newTester(setup, view, width, height, TesterOptions{})
}

// newTester makes every Tester: setup changes the window's host first, and
// o are the window's settings from the first frame (NewTesterWith).
func newTester(setup func(h *testHost), view func(), width, height float32, o TesterOptions) *Tester {
	watchGraph()
	treeHook.Do(func() {
		// The module's own tests read the nodes the backends get.
		uihook.Tree = func(t any) *platform.AccessTree { return t.(*Tester).accessTree() }
	})
	// The language of the Tester before, which the app's catalogs said.
	i18nlink.TesterLocale.Store(nil)
	lastLanguage = ""
	h := &testHost{native: true}
	if setup != nil {
		setup(h)
	}
	e := newEngine(h)
	if h.text != nil {
		e.text = h.text
	} else {
		// A text system of its own, as cold as a new app's, whatever the
		// tests before drew (testerTexts).
		useTesterText(e)
	}
	if o.FontRendering != (FontRendering{}) {
		r := o.FontRendering
		e.text.SetFontRendering(r.Antialias, r.Hinting, r.Subpixels, r.HintMetrics)
	}
	if h.fingers {
		e.enableTouch()
	}
	e.setSize(width, height, e.scale)
	if inspectorBuilt {
		h.remakes = newRemakeLog(e)
		h.remakes.record = true
	}
	t := &Tester{e: e, h: h, now: time.Unix(1_000_000, 0), from: len(untrackedReads), writesFrom: len(ownedWrites), staticFrom: len(staticEffects), storeFrom: len(storeWrites)}
	if reactive.DisposedMemoDiagnostics {
		t.disposedFrom = len(disposedMemos)
		disposedFrom = t.disposedFrom
	}
	if !o.Now.IsZero() {
		t.now = o.Now
	}
	h.clock = t.now
	if o.Preferences != (Preferences{}) {
		e.setPreferences(o.Preferences)
	}
	if o.Dark {
		e.systemDark, e.systemDarkSet = true, true
		e.setTheme(darkTheme)
	}
	if o.ReduceMotion {
		e.reduceMotion = true
	}
	mountTester(e, view)
	t.Frame()
	if checkAccess || checkAccessWhole {
		// Read from the start, so that each tree told is checked.
		t.UseScreenReader()
		t.Frame()
	}
	return t
}

// mountTester runs a Tester's view, for its first frame.
func mountTester(e *engine, view func()) {
	defer testerBusy()()
	e.mount(view)
}

// reportUntracked notes where a signal was read outside any binding.
func reportUntracked() {
	if at := untrackedAt(); at != "" {
		untrackedReads = append(untrackedReads, at)
	}
}

// reportStaticEffect notes where a Watch or Effect was made whose first
// run read no signal.
func reportStaticEffect(string) {
	if at := untrackedAt(); at != "" {
		staticEffects = append(staticEffects, at)
	}
}

// reportStoreWrite notes where an Update found its store written
// outside Update.
func reportStoreWrite() {
	if at := untrackedAt(); at != "" {
		storeWrites = append(storeWrites, at)
	}
}

// reportOwnedWrite notes where a signal was written in an owned scope.
func reportOwnedWrite() {
	if at := untrackedAt(); at != "" {
		ownedWrites = append(ownedWrites, at)
	}
}

// untrackedAt returns where the app read a signal outside any binding, or
// wrote one where writes are reported:
// the first caller outside internal/reactive and package ui, or in the
// tests of package ui.
func untrackedAt() string {
	pcs := make([]uintptr, 16)
	n := runtime.Callers(4, pcs)
	frames := runtime.CallersFrames(pcs[:n])
	for {
		f, more := frames.Next()
		if !strings.Contains(f.Function, "internal/reactive.") && (!strings.Contains(f.Function, "mygo/ui.") || strings.HasSuffix(f.File, "_test.go")) {
			return fmt.Sprintf("%s:%d", f.File, f.Line)
		}
		if !more {
			return ""
		}
	}
}

// Untracked returns where the view read signals, or the window's values
// read like them (Context's Theme, Preferences, Zoom, Modifiers and
// Direction), in a component's body, outside any binding, since the
// Tester was made: reads that happen once and never update.
func (t *Tester) Untracked() []string { return untrackedReads[t.from:] }

// OwnedWrites returns where the view wrote signals while a component's
// body, a memo, an effect or a binding ran, since the Tester was made:
// writes that belong in an event handler or a Watch's apply
// (Signal.OwnedWrite for the few that do not).
func (t *Tester) OwnedWrites() []string { return ownedWrites[t.writesFrom:] }

// StoreWrites returns where a store's Update found, since the Tester was
// made, that a part of the store a view reads had changed outside
// Update: written through a pointer or a slice that Get, Peek or Select
// handed out, which told no one. Solid 2 reports these as
// STORE_WRITE_OUTSIDE_SETTER.
func (t *Tester) StoreWrites() []string { return storeWrites[t.storeFrom:] }

// StaticEffects returns where the view made a Watch or an Effect whose
// first run read no signal, since the Tester was made: it depends on
// nothing, so it never runs again. It is what a compute that returns
// early on a plain Go value before reading any signal does
// (if !dragging { return }; x := pos.Get()).
func (t *Tester) StaticEffects() []string { return staticEffects[t.staticFrom:] }

// Remakes returns what the Dynamics and DynamicOns of the view made since
// the Tester was made, in order: one Remake for each that ran, each frame
// that laid out what it made, with where it was called, why it ran, and
// the nodes made (with a list's rows, mounted as the frame lays out),
// those of what showed that went at once and those that play their Exit.
// A remake throws away what showed, its state and sizes with it; one
// that happens where nothing changed, as for a key equal by identity
// alone (RemakeSameKey), is what a test budgets:
//
//	n := len(tt.Remakes())
//	settle()
//	tt.Frame()
//	for _, r := range tt.Remakes()[n:] {
//		if r.Remade() {
//			t.Errorf("%s made %d nodes anew (%s)", r.At, r.Made, r.Cause)
//		}
//	}
//
// Builds without the inspector (mygo_noinspector) count none: it returns
// nil.
func (t *Tester) Remakes() []Remake {
	l := t.h.remakes
	if l == nil {
		return nil
	}
	return l.runs[:len(l.runs):len(l.runs)]
}

// Frame runs what was posted, moves the clock on by 16 ms, runs the
// timers due by then, and lays out and paints a frame. Every step of a
// Tester that sends input or changes the window (Click, MoveTo, Press,
// Release, Key, Type, Resize…) ends with one, so each moves the clock
// on by 16 ms: a drag of five moves takes 80 ms, which a velocity
// measured from it reflects.
func (t *Tester) Frame() { t.frameAt(t.now.Add(refresh)) }

// refresh is the time between a Tester's frames.
const refresh = 16 * time.Millisecond

// frameAt runs what was posted, moves the clock on to at, runs the
// timers due by then, and lays out and paints a frame.
func (t *Tester) frameAt(at time.Time) {
	defer testerBusy()()
	for p := t.h.takePosted(); len(p) > 0; p = t.h.takePosted() {
		for _, fn := range p {
			t.e.handle(fn)
		}
	}
	t.now = at
	t.h.clock = t.now
	t.e.runTimers(t.now)
	// What asked for a frame before it is done by it: asked tells only
	// whether the frame asked for another (FrameRequested).
	t.h.asked = false
	t.e.frame(t.now)
}

// Advance moves the Tester's clock on by d, running the frames due
// meanwhile at their times: one each refresh (16 ms) while something
// moves or asks for a frame, and one as a timer comes due (After,
// Painter.RepaintAfter). It ends with a frame at d, which moves the
// clock on by 16 ms more (Frame). An animation of 200 ms is a quarter of
// the way after Advance(34 * time.Millisecond), and done after another
// Advance(200 * time.Millisecond). It is the way to wait in tests, which
// never wait on the wall clock.
func (t *Tester) Advance(d time.Duration) {
	end := t.now.Add(max(d, 0))
	for {
		at, ok := t.due()
		if !ok || at.After(end) {
			break
		}
		t.frameAt(at)
	}
	t.now = end
	t.Frame()
}

// Now returns the Tester's clock: the time Context.Now gives the view
// and its handlers, and timers (Context.After) run by, which only the
// Tester's steps move. It starts at TesterOptions.Now, by default
// time.Unix(1_000_000, 0), decades away from time.Now: a test that hands
// code a time hands it tt.Now(), never time.Now(), whose difference with
// the Tester's would be decades.
func (t *Tester) Now() time.Time { return t.now }

// due returns when the next frame is due: the next refresh if one was
// asked for, else the first timer's time.
func (t *Tester) due() (time.Time, bool) {
	if t.h.asked || t.h.pending() {
		return t.now.Add(refresh), true
	}
	var at time.Time
	for _, tm := range t.e.timers {
		if at.IsZero() || tm.at.Before(at) {
			at = tm.at
		}
	}
	if at.IsZero() {
		return at, false
	}
	if at.Before(t.now) {
		at = t.now
	}
	return at, true
}

// Resize changes the window's size.
func (t *Tester) Resize(width, height float32) {
	_, _, s := t.e.windowSize()
	t.e.setSize(width, height, s)
	t.Frame()
}

// Stats returns the counts of the work the window did.
func (t *Tester) Stats() Stats {
	s := t.e.stats
	s.Bindings = reactive.ReadStats().Effects
	return s
}

// find returns the first node whose label or text is s, as findAll
// orders them.
func (t *Tester) find(s string) nodeID {
	var found nodeID
	t.walkLabeled(s, func(id nodeID) bool { found = id; return true })
	return found
}

// findAll returns the nodes whose label or text is s: those of the
// layers on top first, each in tree order.
func (t *Tester) findAll(s string) []nodeID {
	var out []nodeID
	t.walkLabeled(s, func(id nodeID) bool { out = append(out, id); return false })
	return out
}

// walkLabeled calls fn with each node shown whose label or text is s,
// those of the layers on top first, each in tree order, until fn
// returns true.
func (t *Tester) walkLabeled(s string, fn func(nodeID) bool) {
	e := t.e
	var walk func(nodeID) bool
	walk = func(id nodeID) bool {
		n := e.n(id)
		if n.flags&(flagHidden|flagExiting) != 0 && !e.runShown(id) {
			return false
		}
		if x := e.ext[id]; x != nil && x.label == s || (n.kind == kindText || n.kind == kindRun) && e.texts[id] == s ||
			n.kind == kindRun && x != nil && x.more.run != nil && x.more.run.spans && runSpansMatch(x.more.run.list, s) {
			if fn(id) {
				return true
			}
		}
		for c := n.first; c != 0; c = e.n(c).next {
			if walk(c) {
				return true
			}
		}
		return false
	}
	// The layers on top first: what shows above is what a user reaches.
	for i := len(e.layers) - 1; i >= 0; i-- {
		if walk(e.layers[i].root) {
			return
		}
	}
	walk(e.root)
}

func runSpansMatch(spans []Span, want string) bool {
	if len(spans) == 0 {
		return want == ""
	}
	for _, sp := range spans {
		if !strings.HasPrefix(want, sp.Text) {
			return false
		}
		want = want[len(sp.Text):]
	}
	return want == ""
}

// Find returns the box of the element labeled or showing s, in the
// window's DIPs, as it shows: moved, scaled and turned by the poses and
// transitions of it and its ancestors (a Draggable's offset, an Enter
// on its way), as Element.Bounds has it. With several, it is the first
// of the layers on top (a dialog, a toast), else the first in tree
// order.
func (t *Tester) Find(s string) (Rect, bool) {
	id := t.find(s)
	if id == 0 {
		return Rect{}, false
	}
	return t.e.windowRect(t.e.shownBox(id)), true
}

// Click clicks the middle of the element labeled or showing s, as it
// shows (Find). Of several, it clicks the one a user means: the first,
// in Find's order, that takes clicks (a button, a row with OnClick, a
// field, or what is inside one, as a button's text) and that a click at
// its middle reaches, nothing covering it; else the first that takes no
// clicks and that nothing taking clicks covers, as a text. So a button
// is clicked rather than a toast showing the same words. It returns an
// error, sending nothing, when no element shows s or every one is
// covered; ClickAt clicks a point whatever is there.
func (t *Tester) Click(s string) error {
	id, err := t.clickTarget(s)
	if err != nil {
		return err
	}
	t.ClickAt(t.e.windowRect(t.e.shownBox(id)).Center())
	return nil
}

// clickTarget returns the element Click clicks for s.
func (t *Tester) clickTarget(s string) (nodeID, error) {
	e := t.e
	ids := t.findAll(s)
	if len(ids) == 0 {
		return 0, fmt.Errorf("ui: no element labeled %q among %q", s, t.Texts())
	}
	var plain nodeID
	for _, id := range ids {
		r := e.shownBox(id)
		if !t.reachable(r) {
			continue
		}
		if taken, own := t.pageTakes(id, r); taken {
			// A web view takes the press, whatever is over it.
			if own {
				return id, nil
			}
			continue
		}
		if _, under := e.hitUnder(r.Center()); under != 0 {
			if bar, _, _ := e.barAt(under, r.Center()); bar != 0 {
				// A scroll bar that shows takes the press.
				continue
			}
		}
		h := e.hit(r.Center())
		e.hitScroller = 0
		want, got := e.pressTarget(id), e.pressTarget(h)
		if e.n(id).kind == kindRun && h != 0 && h == e.paraOf(e.n(id).parent) {
			// A run of a RichText: its paragraph takes the press, for it.
			got = want
		}
		if want != 0 && got == want {
			return id, nil
		}
		if want == 0 && got == 0 && plain == 0 {
			plain = id
		}
	}
	if plain != 0 {
		return plain, nil
	}
	return 0, fmt.Errorf("ui: no element labeled %q takes a click at its middle: another or a scroll bar covers it, it has no size, or it is outside the window", s)
}

// reachable reports whether the middle of r, a box of the content, is in
// the window, where the pointer reaches it.
func (t *Tester) reachable(r Rect) bool {
	c := r.Center()
	return r.W > 0 && r.H > 0 && c.X >= 0 && c.Y >= 0 && c.X < t.e.width && c.Y < t.e.height
}

// rightClickTarget returns the element labeled or showing s a right-click
// at its middle opens the context menu of: its own, or the one around it
// (menuOwner), which nothing over it takes, not another inside it. A
// control without one, as a list's row, opens the menu of the content it
// holds there (#1414), unless that content takes presses of its own.
// Where no menu opens, the right-click reaches what Click would.
func (t *Tester) rightClickTarget(s string) (nodeID, error) {
	e := t.e
	ids := t.findAll(s)
	if len(ids) == 0 {
		return 0, fmt.Errorf("ui: no element labeled %q among %q", s, t.Texts())
	}
	for _, id := range ids {
		r := e.shownBox(id)
		if !t.reachable(r) {
			continue
		}
		if taken, own := t.pageTakes(id, r); taken {
			if own {
				return id, nil
			}
			continue
		}
		d := e.deepHit(r.Center())
		e.hitScroller = 0
		want, got := e.menuOwner(id), e.menuOwner(d)
		if e.n(id).kind == kindRun && got != 0 && got == e.menuOwner(e.paraOf(e.n(id).parent)) {
			// A run of a RichText: its paragraph opens the run's menu
			// where its words are.
			got = want
		}
		switch {
		case got == 0 && want == 0:
			if c, err := t.clickTarget(s); err == nil && c == id {
				return id, nil
			}
		case got == want:
			return id, nil
		case want == 0 && e.inside(d, id) && e.pressTarget(d) == e.pressTarget(id):
			return id, nil
		}
	}
	return 0, fmt.Errorf("ui: no element labeled %q opens its own menu at its middle: another covers it, it has no size, or it is outside the window", s)
}

// menuOwner returns the innermost of id and the elements around it with
// a context menu, which a right-click on id opens, 0 for none.
func (e *engine) menuOwner(id nodeID) nodeID {
	for ; id != 0; id = e.n(id).parent {
		if e.n(id).flags&flagDisabled != 0 {
			return 0
		}
		if x := e.ext[id]; x != nil && x.more.onMenu != nil {
			return id
		}
	}
	return 0
}

// pressTarget returns what a press on id goes to: the innermost of it
// and its ancestors that takes presses or the focus, 0 for none.
func (e *engine) pressTarget(id nodeID) nodeID {
	for ; id != 0; id = e.n(id).parent {
		if e.n(id).flags&(flagClickable|flagFocusable|flagTextInput) != 0 {
			return id
		}
	}
	return 0
}

// ClickAt presses and releases the pointer at p.
func (t *Tester) ClickAt(p Point) {
	m := platform.Modifiers(t.held)
	t.pev(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(p.X), Y: float64(p.Y), Mods: m})
	t.pev(platform.SurfaceEvent{Kind: platform.PointerDown, X: float64(p.X), Y: float64(p.Y), Clicks: 1, Mods: m})
	t.pev(platform.SurfaceEvent{Kind: platform.PointerUp, X: float64(p.X), Y: float64(p.Y), Mods: m})
	t.Frame()
}

// Hover moves the pointer over the element labeled or showing s.
func (t *Tester) Hover(s string) error {
	r, ok := t.Find(s)
	if !ok {
		return fmt.Errorf("ui: no element labeled %q", s)
	}
	t.MoveTo(r.Center())
	return nil
}

// MoveTo moves the pointer to p.
func (t *Tester) MoveTo(p Point) {
	t.pev(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(p.X), Y: float64(p.Y), Mods: platform.Modifiers(t.held)})
	t.Frame()
}

// PressButton presses the pointer's button at p without letting go, as a
// drag begins, with the modifiers HoldModifiers holds: button 0 is the
// primary one, 1 the secondary; clicks counts the presses of a double or
// triple click. ReleaseButton lets go.
func (t *Tester) PressButton(p Point, button, clicks int) {
	m := platform.Modifiers(t.held)
	t.pev(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(p.X), Y: float64(p.Y), Mods: m})
	t.pev(platform.SurfaceEvent{Kind: platform.PointerDown, X: float64(p.X), Y: float64(p.Y), Button: button, Clicks: max(clicks, 1), Mods: m})
	t.Frame()
}

// ReleaseButton lets go of the pointer's button at p.
func (t *Tester) ReleaseButton(p Point, button int) {
	m := platform.Modifiers(t.held)
	t.pev(platform.SurfaceEvent{Kind: platform.PointerUp, X: float64(p.X), Y: float64(p.Y), Button: button, Mods: m})
	t.Frame()
}

// HoldModifiers holds the modifier keys mods, on their own, for the
// pointer's events after it, until HoldModifiers(0).
func (t *Tester) HoldModifiers(mods Modifiers) {
	t.held = mods
	t.e.event(platform.SurfaceEvent{Kind: platform.ModifiersChanged, Mods: platform.Modifiers(mods)})
	t.Frame()
}

// Drag presses at from, moves to to and releases there.
func (t *Tester) Drag(from, to Point) {
	m := platform.Modifiers(t.held)
	t.pev(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(from.X), Y: float64(from.Y), Mods: m})
	t.pev(platform.SurfaceEvent{Kind: platform.PointerDown, X: float64(from.X), Y: float64(from.Y), Clicks: 1, Mods: m})
	t.pev(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(to.X), Y: float64(to.Y), Mods: m})
	t.pev(platform.SurfaceEvent{Kind: platform.PointerUp, X: float64(to.X), Y: float64(to.Y), Mods: m})
	t.Frame()
}

// Scroll scrolls by (dx, dy) DIPs at p, the pointer moved there first.
func (t *Tester) Scroll(p Point, dx, dy float32) {
	// The pointer is where it scrolls, as a real one would have moved
	// there first.
	if e := t.e; !e.pointerIn || e.pointer != p {
		t.pev(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(p.X), Y: float64(p.Y), Mods: platform.Modifiers(t.held)})
	}
	t.e.event(platform.SurfaceEvent{Kind: platform.PointerScroll, X: float64(p.X), Y: float64(p.Y), DX: float64(dx), DY: float64(dy), Precise: true, Mods: platform.Modifiers(t.held)})
	t.Frame()
}

// SendScroll scrolls at p as the platform tells ev: by ev.DX and ev.DY,
// with its Precise, Momentum, Phase and Mods (its X and Y are p's), the
// pointer moved there first. A test plays a touchpad's gesture with it,
// ScrollBegan to ScrollEnded, and the momentum after.
func (t *Tester) SendScroll(p Point, ev ScrollEvent) {
	if e := t.e; !e.pointerIn || e.pointer != p {
		t.pev(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(p.X), Y: float64(p.Y), Mods: platform.Modifiers(ev.Mods)})
	}
	t.e.event(platform.SurfaceEvent{Kind: platform.PointerScroll, X: float64(p.X), Y: float64(p.Y), DX: float64(ev.DX), DY: float64(ev.DY),
		Precise: ev.Precise, Momentum: ev.Momentum, Phase: platform.ScrollPhase(ev.Phase), Mods: platform.Modifiers(ev.Mods)})
	t.Frame()
}

// Key presses key with mods and lets go of it. While an input method
// composes in the focus, a key without Ctrl or Super is the input
// method's, as each platform's filter has it (Compose).
func (t *Tester) Key(mods Modifiers, key Key) {
	if !t.composingKey(mods) {
		t.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key(key), Mods: platform.Modifiers(mods)})
		t.e.event(platform.SurfaceEvent{Kind: platform.KeyReleased, Key: platform.Key(key), Mods: platform.Modifiers(mods)})
	}
	t.Frame()
}

// composingKey reports whether a key pressed with mods goes to the input
// method rather than to the content, as the focused client of text input
// composes: the Tester's stand-in for the filter of each platform's input
// method (macOS's keyDown: withholding the key while there is marked
// text, GTK's input method filter, IMM32's VK_PROCESSKEY, a browser's
// isComposing), so that Compose then Key shows what users get. As on
// macOS, chords with Ctrl or Super go to the content, and the composition
// stays as it is.
func (t *Tester) composingKey(mods Modifiers) bool {
	in := t.h.input
	if !in.Active || in.NoInputMethod || in.Client == nil || platform.Modifiers(mods)&(platform.ModCtrl|platform.ModSuper) != 0 {
		return false
	}
	_, marked := in.Client.MarkedRange()
	return marked
}

// Type types s into the element with the focus, as an input method
// would.
func (t *Tester) Type(s string) {
	t.e.event(platform.SurfaceEvent{Kind: platform.TextInput, Text: s})
	t.Frame()
}

// Focus gives the focus to the element labeled or showing s.
func (t *Tester) Focus(s string) error {
	id := t.find(s)
	if id == 0 {
		return fmt.Errorf("ui: no element labeled %q", s)
	}
	for id != 0 && t.e.n(id).flags&(flagFocusable|flagTextInput) == 0 {
		id = t.e.n(id).parent
	}
	if id == 0 {
		return fmt.Errorf("ui: %q does not take the focus", s)
	}
	t.e.setFocus(id, true)
	t.Frame()
	return nil
}

// RightClick clicks the middle of the element labeled or showing s with
// the secondary button, as to open its context menu: its own, or, on an
// element without one, as a list's row, that of the content it holds
// there. It returns an error, sending nothing, when the click would open
// another element's menu, as one over it or inside it with a menu of its
// own, or the element is outside the window.
func (t *Tester) RightClick(s string) error {
	id, err := t.rightClickTarget(s)
	if err != nil {
		return err
	}
	t.RightClickAt(t.e.windowRect(t.e.shownBox(id)).Center())
	return nil
}

// RightClickAt presses and releases the secondary button at p.
func (t *Tester) RightClickAt(p Point) {
	m := platform.Modifiers(t.held)
	t.pev(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(p.X), Y: float64(p.Y), Mods: m})
	t.pev(platform.SurfaceEvent{Kind: platform.PointerDown, X: float64(p.X), Y: float64(p.Y), Button: 1, Clicks: 1, Mods: m})
	t.pev(platform.SurfaceEvent{Kind: platform.PointerUp, X: float64(p.X), Y: float64(p.Y), Button: 1, Mods: m})
	t.Frame()
}

// Focused reports whether an element labeled or showing s, or the one
// around it that takes the focus, has the keyboard focus: any of those
// so named, as a form's row whose label names its field the same.
func (t *Tester) Focused(s string) bool {
	focused := false
	t.walkLabeled(s, func(id nodeID) bool {
		focused = t.holdsFocus(id)
		return focused
	})
	return focused
}

// holdsFocus reports whether id, or the one around it that takes the
// focus, has the keyboard focus.
func (t *Tester) holdsFocus(id nodeID) bool {
	if t.e.n(id).kind == kindRun {
		// A link of a RichText: its paragraph has the focus, on it.
		p := t.e.paraOf(t.e.n(id).parent)
		if p == 0 || p != t.e.focused {
			return false
		}
		tn := t.e.textNode(p)
		return tn.fl >= 0 && tn.fl < len(tn.runs) && tn.runs[tn.fl] == id
	}
	for id != 0 && id != t.e.focused && t.e.n(id).flags&(flagFocusable|flagTextInput) == 0 {
		id = t.e.n(id).parent
	}
	return id != 0 && id == t.e.focused
}

// Menu returns the labels of the items of the system's menu showing, "-"
// for separators, or nil while none shows.
func (t *Tester) Menu() []string {
	if t.h.menu == nil {
		return nil
	}
	var out []string
	for _, it := range t.h.menu.Items {
		if it.Type == platform.MenuItemSeparator {
			out = append(out, "-")
		} else {
			out = append(out, it.Label)
		}
	}
	return out
}

// SystemMenu returns the system's menu showing, nil while none does.
func (t *Tester) SystemMenu() *platform.Menu { return t.h.menu }

// SetSystemMenus says whether the window has the system's menus: without
// them, as in browsers, menus are drawn in the window.
func (t *Tester) SetSystemMenus(on bool) { t.h.native = on }

// ChooseMenuItem chooses the item of the system's menu showing at path:
// its label, after those of the submenus it is in. The menu closes.
func (t *Tester) ChooseMenuItem(path ...string) error {
	m := t.h.menu
	if m == nil {
		return fmt.Errorf("ui: no menu shows")
	}
	for i, label := range path {
		var found *platform.MenuItem
		for _, it := range m.Items {
			if it.Label == label && it.Type != platform.MenuItemSeparator {
				found = it
				break
			}
		}
		switch {
		case found == nil:
			return fmt.Errorf("ui: no menu item %q", label)
		case !found.Enabled:
			return fmt.Errorf("ui: menu item %q is disabled", label)
		case i < len(path)-1:
			if found.Submenu == nil {
				return fmt.Errorf("ui: menu item %q has no submenu", label)
			}
			m = found.Submenu
		default:
			chosen := t.h.chosen
			t.h.menu, t.h.chosen = nil, nil
			chosen(found.ID)
			t.Frame()
		}
	}
	return nil
}

// CloseMenu closes the system's menu showing without a choice.
func (t *Tester) CloseMenu() {
	t.h.menu, t.h.chosen = nil, nil
	t.Frame()
}

// Close closes the Tester's window, as an app's closes: what its view
// and its layers made is disposed of, and the window stops following the
// app's language. A test closes its Tester as it ends,
// t.Cleanup(tt.Close), to free it at once, where the view holds on to
// something that lives on, as a signal of the app's. The Tester is not
// used after.
func (t *Tester) Close() {
	t.e.close()
	t.h.last = nil
	t.h.damage = nil
}

// Texts returns the texts the window shows and the labels of its
// elements (Element.Label), in tree order, an element's label before
// what it shows. A label naming an element by what it shows, as a
// button's, is its text alone. What a text input or text area holds,
// typed or set, is one text (a password's as its bullets), and its
// placeholder is none of them.
func (t *Tester) Texts() []string {
	var out []string
	e := t.e
	var walk func(nodeID)
	walk = func(id nodeID) {
		n := e.n(id)
		if n.flags&(flagHidden|flagExiting) != 0 {
			return
		}
		if x := e.ext[id]; x != nil {
			if x.label != "" && !t.labelShown(id, x) {
				out = append(out, x.label)
			}
			if ed, ok := x.widget.(*textEdit); ok {
				if s := ed.shown(); s != "" {
					out = append(out, s)
				}
			}
		}
		if n.kind == kindText {
			out = append(out, e.texts[id])
		}
		for c := n.first; c != 0; c = e.n(c).next {
			walk(c)
		}
	}
	walk(e.root)
	for _, l := range e.layers {
		walk(l.root)
	}
	return out
}

// labelShown reports whether the label of id says no more than the
// element shows: the texts inside it, as a button's or a check box's
// label, or the placeholder of an input, which names it while it has
// none of its own.
func (t *Tester) labelShown(id nodeID, x *nodeExt) bool {
	if _, ok := x.widget.(*textEdit); ok && !x.named {
		return true
	}
	e := t.e
	var shown []string
	var walk func(nodeID)
	walk = func(id nodeID) {
		n := e.n(id)
		if n.flags&(flagHidden|flagExiting) != 0 {
			return
		}
		if n.kind == kindText && e.texts[id] != "" {
			shown = append(shown, e.texts[id])
		}
		for c := n.first; c != 0; c = e.n(c).next {
			walk(c)
		}
	}
	walk(id)
	return len(shown) > 0 && (x.label == strings.Join(shown, "") || x.label == strings.Join(shown, " "))
}

// HasText reports whether the window shows a text or a label containing
// s, as Texts lists them: "3 items" of "Deleted 3 items". HasExactText
// matches a whole one.
func (t *Tester) HasText(s string) bool {
	for _, x := range t.Texts() {
		if strings.Contains(x, s) {
			return true
		}
	}
	return false
}

// HasExactText reports whether the window shows a text or a label that
// is s, whole, as Texts lists them, which keeps a test that something
// went sound: "page /a" is not shown while "page /a/b" is.
func (t *Tester) HasExactText(s string) bool {
	return slices.Contains(t.Texts(), s)
}

// Checked reports whether the element labeled s is checked.
func (t *Tester) Checked(s string) bool {
	id := t.find(s)
	return id != 0 && t.e.n(id).state&stateChecked != 0
}

// accessTree returns what assistive technology reads of the window, as
// the backends get it: Tester.AccessAll is what tests outside ui read.
func (t *Tester) accessTree() *platform.AccessTree { return t.e.windowAccess(t.e.accessTree()) }

// UseScreenReader has the window read by a screen reader from now on, as
// a window is once assistive technology asks for its tree: the frames
// send it, with what the view announces (Announcements). What the view
// announced before is read by nobody.
func (t *Tester) UseScreenReader() {
	t.h.told = nil
	t.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
}

// Announcements returns what the view asked screen readers to read out
// (Context.Announce, a toast, the title of a page a Router shows), and
// forgets it. Once UseScreenReader is on it returns what a screen reader
// reads politely, in order: those, and what changed in a log or a
// status, each once.
func (t *Tester) Announcements() []string {
	told := t.h.told
	t.h.told = nil
	return told
}

// Alerts returns what alerts (RoleAlert) had screen readers read out at
// once since UseScreenReader, as they showed or changed, and forgets it.
func (t *Tester) Alerts() []string {
	told := t.h.alerts
	t.h.alerts = nil
	return told
}

// Scene returns the last frame's display list.
func (t *Tester) scene() *scene.Scene { return t.h.last }

// SetScale sets how many device pixels a DIP is, as on a Retina screen.
func (t *Tester) SetScale(s float32) {
	w, h, _ := t.e.windowSize()
	t.e.setSize(w, h, s)
	t.e.markAll(dirtyPaint)
	t.Frame()
}

// SetZoom zooms the content by z, as the view's Context.SetZoom does. The
// Tester's coordinates stay the window's: Find, ClickAt, MoveTo, Scroll,
// Access and TextInputState are in its DIPs, z times the view's.
func (t *Tester) SetZoom(z float32) {
	t.e.setZoom(z)
	t.Frame()
}

// Image renders the last frame on the CPU, as the GPU's renderers draw it,
// over the pages of the TestWebViews it shows (TestWebView.Page) as the
// window shows pages under its content. The page of any other web view is
// not in it: its element's hole shows what is behind the window.
func (t *Tester) Image() *image.RGBA {
	s := t.h.last
	if s == nil {
		return image.NewRGBA(image.Rect(0, 0, 0, 0))
	}
	var img raster.Image
	img.Resize(s.Width, s.Height)
	raster.Render(&img, s)
	out := &image.RGBA{Pix: img.RGBA(), Stride: 4 * img.W, Rect: image.Rect(0, 0, img.W, img.H)}
	t.drawPages(out, s)
	return out
}

// SetFocused gives the window the keyboard or takes it away, as when the
// user switches to another window: the element with the focus loses it,
// and has it again as the window does, and the modifiers HoldModifiers
// holds go up.
func (t *Tester) SetFocused(on bool) {
	e := t.e
	if on {
		e.event(platform.SurfaceEvent{Kind: platform.SurfaceFocus})
	} else {
		e.event(platform.SurfaceEvent{Kind: platform.SurfaceBlur})
	}
	if !on {
		t.held = 0 // let go of elsewhere
	}
	if !on && e.focused != 0 {
		t.blurred = e.focused
		e.setFocus(0, false)
	} else if on && t.blurred != 0 && e.n(t.blurred).flags&flagRemoved == 0 {
		e.setFocus(t.blurred, e.focusVisible)
		t.blurred = 0
	}
	t.Frame()
}
