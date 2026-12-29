package ui

import (
	"errors"
	"slices"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/transfer"
)

// inputExt is what fewer elements do with input than every element does:
// where they take the pointer, what they hear of presses beside them and
// of the focus leaving, and the input they observe.
type inputExt struct {
	// pass lets the pointer through the element (PassThrough); hit says
	// where in its box it takes it (HitTest).
	pass bool
	hit  func(x, y float32, r Rect) bool
	// onLeave runs as the focus leaves it (OnFocusLeave); pressOut and
	// pressIn as the pointer goes down outside or inside it
	// (OnPressOutside, OnPressInside); observe sees the input coming to it
	// (ObserveInput).
	onLeave           func()
	pressOut, pressIn func()
	observe           func(InputEvent)
}

// inputState is what the features of input and focus beyond the
// engine's own keep of the window (engine.inputs).
type inputState struct {
	// focusBinds are the bindings of FocusBind, by signal; leaving counts
	// the elements with OnFocusLeave.
	focusBinds map[any]any
	leaving    int
	// leaveWatched and observeText say the window's watchers of
	// OnFocusLeave and ObserveInput are there: made once, they stay.
	// observeText also sees edits from native text clients.
	leaveWatched bool
	observeText  func(nodeID, InputEvent)
	// keys are the keys held once the view asks (KeysDown); pressers are
	// the elements told of presses (OnPressOutside, OnPressInside),
	// observing counts those observing input (ObserveInput).
	keys         *Signal[[]Key]
	pressers     []nodeID
	pressWatched bool
	observing    int
	// overlayList is the overlays' shortcuts (OverlayShortcut).
	overlayList *[]*overlayShortcut
	// owners are told, by element, whether the focus is theirs as it
	// moves (followFocusOwned).
	owners map[nodeID]func(bool)
}

// more returns the window's inputState, made on first use.
func (e *engine) more() *inputState {
	st, _ := e.inputs.(*inputState)
	if st == nil {
		st = &inputState{}
		e.inputs = st
	}
	return st
}

// inputTaker is an element's inputExt as hit testing reaches it.
type inputTaker interface {
	takes(p Point, r Rect) bool
}

// inputOf returns the inputExt of id, made on first use.
func (e *engine) inputOf(id nodeID) *inputExt {
	x := e.x(id)
	in, _ := x.more.in.(*inputExt)
	if in == nil {
		in = &inputExt{}
		x.moreOf().in = in
	}
	return in
}

// inputExtOf returns the inputExt of id, nil for none.
func (e *engine) inputExtOf(id nodeID) *inputExt {
	if x := e.ext[id]; x != nil {
		in, _ := x.more.in.(*inputExt)
		return in
	}
	return nil
}

// takes reports whether the element takes the pointer at p, in its box r.
func (in *inputExt) takes(p Point, r Rect) bool {
	if in.pass {
		return false
	}
	return in.hit == nil || in.hit(p.X, p.Y, r)
}

// watch has fn see each of the surface's events before the engine
// handles it.
func (e *engine) watch(fn func(ev *platform.SurfaceEvent)) {
	e.watchers = append(e.watchers, fn)
}

// runAfterEvent runs what the watchers left to run once the event was
// handled (afterEvent).
func (e *engine) runAfterEvent() {
	run := e.afterEvent
	e.afterEvent = nil
	for _, fn := range run {
		e.handle(fn)
	}
}

// PassThrough lets the pointer through the element to what is under it
// while v is true: it takes no press, hover or cursor, while the elements
// inside it take the pointer as they would. The keyboard still reaches
// it. IgnoreInput lets the pointer and the keyboard through what is
// inside it too. Given a function, signal or memo, it follows it, as a
// layer that lets the pointer through while it closes:
//
//	ui.Box().Style(overlay).PassThrough(true).Children(func() {
//		ui.Button("Close").OnClick(close) // still takes the press
//	})
//	ui.Box().Style(layer).PassThrough(func() bool { return !open.Get() })
func (el Element) PassThrough[V BoolValue](v V) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		bindBool(v, func(on bool) {
			if el.node() == 0 {
				return
			}
			in := e.inputExtOf(id)
			if in == nil && !on || in != nil && in.pass == on {
				return
			}
			e.inputOf(id).pass = on
			if e.n(id).laid {
				e.rehover()
			} else {
				// One just made is under the pointer once it laid out,
				// as the frame rehovers: not in the body making it, where
				// a tooltip showing at once would write in an owned scope.
				e.moved++
			}
		})
	}
	return el
}

// HitTest sets where in its box the element takes the pointer: where fn
// reports true for the pointer at (x, y), in the coordinates Draw paints
// in, r being its box as Draw gets it. Elsewhere the pointer reaches what
// is under it, as with PassThrough, so that a pie's segment, a map's
// region or a ring takes a press, the hover and the cursor only where it
// paints, as SVG's pointer-events: visiblePainted. The elements inside it
// take the pointer as they would; fn runs as the pointer moves and
// presses, on the main thread, and only tests:
//
//	ring := func(r ui.Rect) *ui.Path {
//		cx, cy := r.X+r.W/2, r.Y+r.H/2
//		return new(ui.Path).Circle(cx, cy, r.W/2).Circle(cx, cy, r.W/2-12).FillRule(ui.EvenOdd)
//	}
//	ui.Box().Style(s.Width(120), s.Height(120)).
//		Draw(func(p *ui.Painter, r ui.Rect) { p.FillPath(ring(r), accent) }).
//		HitTest(func(x, y float32, r ui.Rect) bool { return ring(r).Contains(x, y) }).
//		OnClick(choose)
func (el Element) HitTest(fn func(x, y float32, r Rect) bool) Element {
	if id := el.node(); id != 0 {
		el.c.e.inputOf(id).hit = fn
		el.c.e.hasCustomHit = true
		el.c.e.hitDirty = true
	}
	return el
}

// OnPressOutside runs fn as the pointer goes down outside the element:
// on neither it, nor what it holds, nor the overlays attached to it or to
// elements inside it (a popover of one of its buttons), nor, for an
// element of an overlay, the element the overlay is attached to. The
// press goes on to what is under the pointer. A popover of one's own
// closes so:
//
//	ui.Overlay(func() {
//		ui.Column().Style(panel).OnPressOutside(func() { open.Set(false) }).Children(content)
//	})
//
// A press made before the element showed, as the one opening it, is not
// outside it. fn runs once the press went to what is under the pointer:
// the focus is already on what it pressed, and a popover it closed is
// closing.
func (el Element) OnPressOutside(fn func()) Element {
	if id := el.node(); id != 0 {
		el.c.e.inputOf(id).pressOut = fn
		el.c.e.watchPresses(id)
	}
	return el
}

// OnPressInside runs fn as the pointer goes down on the element, inside
// it, or in an overlay attached to it, as OnPressOutside tells one
// outside it, without the element taking the pointer: what is pressed
// takes it as it would, and has the focus as fn runs.
func (el Element) OnPressInside(fn func()) Element {
	if id := el.node(); id != 0 {
		el.c.e.inputOf(id).pressIn = fn
		el.c.e.watchPresses(id)
	}
	return el
}

// watchPresses has the window tell id of each press, before it goes to
// what is under the pointer.
func (e *engine) watchPresses(id nodeID) {
	if slices.Contains(e.more().pressers, id) {
		return
	}
	e.more().pressers = append(e.more().pressers, id)
	reactive.OnCleanup(func() {
		e.more().pressers = slices.DeleteFunc(e.more().pressers, func(o nodeID) bool { return o == id })
	})
	if len(e.more().pressers) > 1 || e.more().pressWatched {
		return
	}
	e.more().pressWatched = true
	e.watch(func(ev *platform.SurfaceEvent) {
		if ev.Kind != platform.PointerDown || len(e.more().pressers) == 0 {
			return
		}
		at := e.pressHit(Point{float32(ev.X), float32(ev.Y)})
		var run []func()
		for _, id := range e.more().pressers {
			x := e.inputExtOf(id)
			if x == nil || !e.shown(id) {
				continue
			}
			in := e.leadsTo(at, id) || e.anchoredIn(id, at)
			if in && x.pressIn != nil {
				run = append(run, x.pressIn)
			}
			if !in && x.pressOut != nil {
				run = append(run, x.pressOut)
			}
		}
		// They run once the press went to what is under the pointer,
		// the focus moved to it, as before 1.0.
		e.afterEvent = append(e.afterEvent, run...)
	})
}

// anchoredIn reports whether at is the element, or inside the element,
// that the overlay holding id is attached to: a press on a popover's
// button is not outside the popover.
func (e *engine) anchoredIn(id, at nodeID) bool {
	a := e.anchorOf(e.topOf(id))
	return a != 0 && e.within(at, a)
}

// InputKind is the kind of an InputEvent.
type InputKind uint8

// Kinds of input.
const (
	// InputKeyDown and InputKeyUp report a key with the modifiers held;
	// Repeat marks the auto-repeat of a key held down.
	InputKeyDown InputKind = iota + 1
	InputKeyUp
	// InputText is text typed, or committed by an input method.
	InputText
	// InputCompose is the composition of an input method, with its caret
	// at rune Caret; an empty Text ends it.
	InputCompose
	// InputCommand is an edit command of the menus, as Copy of the Edit
	// menu: "copy", "cut", "paste", "selectAll", "undo", "redo"…
	InputCommand
	// InputPointerDown and InputPointerUp report Button pressed or
	// released at X, Y, with Clicks the count of quick presses.
	InputPointerDown
	InputPointerUp
)

// InputEvent is input that comes to an element or to one inside it, as
// ObserveInput sees it.
type InputEvent struct {
	Kind InputKind
	Key  Key
	// Physical is the key by its place on the keyboard (KeyEvent's), and
	// Code by its position with the sides of the modifiers told apart.
	Physical Key
	Code     KeyCode
	Mods     Modifiers
	Repeat   bool
	// Text of InputText, InputCompose and InputCommand, and Caret the
	// rune of an InputCompose's caret.
	Text  string
	Caret int
	// X and Y locate the pointer in the observing element's box.
	X, Y   float32
	Button int
	Clicks int
	// Pointer is the device of a press or a release, and Pressure how
	// hard it presses, as PointerEvent's.
	Pointer  PointerType
	Pressure float32
	// Canceled says that an InputPointerUp ends a press whose release
	// will not come: the system took it, or the window lost the keyboard.
	Canceled bool
}

// ObserveInput has fn see the input that comes to the element or to an
// element inside it, without taking it, as an ancestor listening to the
// keydown events that bubble up to it from the focus: keys pressed and
// released (with Repeat), text typed and composed, and the edit commands
// of the menus while the element or one inside it has the keyboard
// focus, and the pointer pressed and released over it. fn runs on the
// main thread before the element the input goes to gets it (the capture
// phase of UI Events), the outermost of the elements observing first,
// with X and Y in its own box; the input then goes on as it would
// without fn, to the focused element, shortcuts, Tab and the rest. It
// does not see the input of the overlays the element opens, which are
// not inside it. A disabled element observes nothing.
//
// It is for a region that reacts to any input in it, as a demo that stops
// playing at the first key pressed in it, or a panel that closes a hint
// as soon as one of its fields is typed in:
//
//	ui.Column().ObserveInput(func(ev ui.InputEvent) {
//		if ev.Kind == ui.InputKeyDown || ev.Kind == ui.InputPointerDown {
//			playing.Set(false)
//		}
//	}).Children(demo)
func (el Element) ObserveInput(fn func(InputEvent)) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	e.inputOf(id).observe = fn
	st := e.more()
	st.observing++
	reactive.OnCleanup(func() { st.observing-- })
	if st.observeText == nil {
		st.observeText = func(id nodeID, in InputEvent) { observeInput(e, id, in, Point{}) }
		e.watch(e.observeEvent)
	}
	return el
}

// observeEvent tells the elements observing input of ev, the outermost
// first.
func (e *engine) observeEvent(ev *platform.SurfaceEvent) {
	if e.more().observing == 0 {
		return
	}
	in := InputEvent{Key: Key(ev.Key), Physical: Key(ev.PhysicalKey), Code: KeyCode(ev.Code), Mods: Modifiers(ev.Mods),
		Repeat: ev.Repeat, Text: ev.Text, Caret: ev.Caret, Button: ev.Button, Clicks: ev.Clicks}
	var at nodeID
	p := Point{float32(ev.X), float32(ev.Y)}
	switch ev.Kind {
	case platform.KeyPressed, platform.RawKeyPressed:
		in.Kind, at = InputKeyDown, e.focused
	case platform.KeyReleased, platform.RawKeyReleased:
		in.Kind, at = InputKeyUp, e.focused
	case platform.TextInput:
		in.Kind, at = InputText, e.focused
	case platform.TextComposition:
		in.Kind, at = InputCompose, e.focused
	case platform.SurfaceCommand:
		in.Kind, at = InputCommand, e.focused
	case platform.PointerCancel, platform.SurfaceBlur:
		// The press held ends (engine.endPress), as a release that is
		// Canceled, of the button pressed, where the pointer is.
		if e.pressed == 0 {
			return
		}
		in.Kind, in.Canceled = InputPointerUp, true
		in.Button, in.Clicks, in.Mods = e.pressButton, 1, e.mods
		p = e.pointer
		at = e.pressHit(p)
	case platform.PointerDown, platform.PointerUp:
		in.Kind = InputPointerDown
		if ev.Kind == platform.PointerUp {
			in.Kind, in.Canceled = InputPointerUp, ev.Canceled
		}
		in.Pointer, in.Pressure = pointerOf(ev, ev.Kind == platform.PointerDown)
		// A press and a release are seen over where the pointer is, as
		// the elements under it are, not those around the element
		// pressed.
		at = e.pressHit(p)
	default:
		return
	}
	observeInput(e, at, in, p)
}

func observeInput(e *engine, at nodeID, in InputEvent, p Point) {
	type observer struct {
		id  nodeID
		gen uint32
		fn  func(InputEvent)
	}
	var chain []observer
	for id := at; id != 0; id = e.n(id).parent {
		if e.n(id).flags&flagDisabled != 0 {
			chain = chain[:0] // what is in a disabled element observes nothing
			continue
		}
		if x := e.inputExtOf(id); x != nil && x.observe != nil {
			chain = append(chain, observer{id, e.n(id).gen, x.observe})
		}
	}
	for _, ob := range slices.Backward(chain) {
		// One an outer observer took away sees nothing more.
		if !e.alive(ob.id, ob.gen) {
			continue
		}
		o := in
		if o.Kind >= InputPointerDown {
			r := e.absRect(ob.id)
			q := e.unpose(ob.id, p)
			o.X, o.Y = q.X-r.X, q.Y-r.Y
		}
		e.handle(func() { ob.fn(o) })
	}
}

// KeyDown reports whether key is held down in the window, whichever
// element has the focus and whether or not one took the key, without
// taking it from them: a cheat sheet of shortcuts lights the keys held
// while its search field has the focus. A binding reading it follows the
// keys held. The window lets go of every key as it loses the keyboard.
// The keys are known from the first time the view asks, on.
//
//	ui.Text("⇧").Style(s.Dynamic(func() s.Attr {
//		if c.KeyDown(ui.KeyShift) {
//			return lit
//		}
//		return s.Attr{}
//	}))
func (c *Context) KeyDown(key Key) bool {
	return key != KeyUnknown && slices.Contains(c.KeysDown(), key)
}

// KeysDown returns the keys held down in the window, as KeyDown tells
// them, in the order they were pressed; nil while none is.
func (c *Context) KeysDown() []Key {
	e := c.e
	st := e.more()
	if st.keys == nil {
		st.keys = e.heldKeys()
	}
	return st.keys.Get()
}

// heldKeys follows the keys held down, from now on: as shortcuts take
// them, by their position for a chord of a key the layout types no US
// key for, as S on a Cyrillic layout, and let go of by their position.
func (e *engine) heldKeys() *Signal[[]Key] {
	held := NewSignalFunc[[]Key](nil, slices.Equal)
	// down are the keys held, each with its position, KeyUnknown where
	// the platform tells none.
	type down struct{ key, physical Key }
	var keys []down
	index := func(key, physical Key) int {
		for i, h := range keys {
			if h.physical != KeyUnknown && physical != KeyUnknown {
				if h.physical == physical {
					return i
				}
			} else if h.key == key {
				return i
			}
		}
		return -1
	}
	changed := func() {
		var ks []Key
		for _, h := range keys {
			if !slices.Contains(ks, h.key) {
				ks = append(ks, h.key)
			}
		}
		e.handle(func() { held.Set(ks) })
	}
	e.watch(func(ev *platform.SurfaceEvent) {
		key, physical := Key(ev.Key), Key(ev.PhysicalKey)
		switch ev.Kind {
		case platform.KeyPressed:
			if platform.KeyByPosition(ev.Key, ev.PhysicalKey, ev.Mods) {
				key = physical
			}
			if key != KeyUnknown && index(key, physical) < 0 {
				keys = append(keys, down{key, physical})
				changed()
			}
		case platform.KeyReleased:
			if i := index(key, physical); i >= 0 {
				keys = slices.Delete(keys, i, i+1)
				changed()
			}
		case platform.SurfaceBlur:
			if len(keys) > 0 {
				keys = keys[:0]
				changed()
			}
		}
	})
	return held
}

// ShortcutRepeated reports whether the key the shortcut running took
// (Shortcut, OverlayShortcut) came as the auto-repeat of a key held down,
// as the web's KeyboardEvent.repeat: an action that steps while the key
// is held takes every key, a toggle the press alone.
//
//	ui.Shortcut(0, ui.KeyT, func() {
//		if !ui.Current().ShortcutRepeated() {
//			panel.Set(!panel.Peek())
//		}
//	})
//
// It is false outside a shortcut's function.
func (c *Context) ShortcutRepeated() bool { return c.e.repeat }

// OpenURLThen opens url in the system's browser, as OpenURL does, and
// done, unless nil, gets what came of it a moment later, on the main
// thread as a handler: an error when no app could open it.
//
//	ui.Current().OpenURLThen(link, func(err error) {
//		if err != nil {
//			failed.Set(link)
//		}
//	})
func (c *Context) OpenURLThen(url string, done func(err error)) {
	e := c.e
	o, ok := e.host.(urlThenOpener)
	if !ok || url == "" {
		if done != nil {
			err := errNoOpener
			e.host.post(func() { e.handle(func() { done(err) }) })
		}
		return
	}
	var then func(error)
	if done != nil {
		then = func(err error) { e.handle(func() { done(err) }) }
	}
	o.openURLThen(url, then)
}

// urlThenOpener is a host that opens URLs and tells what came of it: a
// window's, or a Tester's.
type urlThenOpener interface {
	openURLThen(url string, done func(error))
}

// errNoOpener is what opening a URL comes to where nothing opens URLs.
var errNoOpener = errors.New("ui: the window opens no URLs")

func (h *windowHost) openURLThen(url string, done func(error)) {
	if h.conn.OpenURL == nil {
		if done != nil {
			h.post(func() { done(errNoOpener) })
		}
		return
	}
	h.conn.OpenURL(url, done)
}

// WriteClipboardThen puts text on the clipboard as WriteClipboard does,
// and done, unless nil, gets what came of it a moment later, on the main
// thread as a handler, as navigator.clipboard's writeText resolves or
// rejects: an error when the text did not get there, as when a browser
// refuses a write the user did not act for. A copy button says "Copied"
// or "Failed" with it:
//
//	ui.Button("Copy").OnClick(func() {
//		ui.Current().WriteClipboardThen(link, func(err error) { copied.Set(err == nil) })
//	})
func (c *Context) WriteClipboardThen(text string, done func(err error)) {
	e := c.e
	cb := e.host.clipboard()
	if done == nil {
		if cb != nil {
			cb.WriteText(text)
		}
		return
	}
	then := func(err error) { e.handle(func() { done(err) }) }
	if later, ok := cb.(platform.LaterClipboard); ok {
		later.WriteTextThen(text, then)
		return
	}
	err := errNoClipboard
	if d, ok := cb.(dataClipboard); ok {
		err = d.WriteData(transfer.TextData(text), false, nil)
	} else if cb != nil {
		cb.WriteText(text)
		err = nil
	}
	e.host.post(func() { then(err) })
}

// errNoClipboard is what writing the clipboard of a window without one
// comes to.
var errNoClipboard = errors.New("ui: the window has no clipboard")

// overlayShortcut is a key an overlay's element takes (OverlayShortcut).
type overlayShortcut struct {
	el   Element
	mods Modifiers
	key  Key
	fn   func()
}

// OverlayShortcut runs fn as key is pressed with exactly mods for the
// element, an overlay's, which gets the keys the focused element and
// those around it leave, wherever the focus is: the overlay on top
// first, so that Escape closes the one on top, and before the window's
// Shortcuts. It lasts as long as the element. An overlay of one's own
// closes with it, as Popover and Dialog do:
//
//	ui.Overlay(func() {
//		ui.Column().Style(panel).OverlayShortcut(0, ui.KeyEscape, func() { open.Set(false) }).Children(content)
//	})
//
// An inert element, which ignores input and is hidden from assistive
// technology (IgnoreInput and AccessHidden), or one inside it, gets none,
// nor does an inert popover close on Escape: an overlay an app still
// draws as it closes leaves the key to the one under it. A tooltip, which
// ignores input alone, still takes it.
func (el Element) OverlayShortcut(mods Modifiers, key Key, fn func()) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	s := &overlayShortcut{el, mods, key, fn}
	list := e.more().overlayList
	if list == nil {
		list = &[]*overlayShortcut{}
		e.more().overlayList = list
		e.overlayKeys = func(k KeyEvent) bool { return e.overlayKey(*list, k) }
	}
	*list = append(*list, s)
	reactive.OnCleanup(func() {
		*list = slices.DeleteFunc(*list, func(o *overlayShortcut) bool { return o == s })
	})
	return el
}

// overlayKey runs the overlay shortcut taking k, the one in the topmost
// layer first, and reports whether one did. A modal layer holds those
// below it, and Escape goes to a layer it closes above them first.
func (e *engine) overlayKey(list []*overlayShortcut, k KeyEvent) bool {
	best := e.overlayFor(list, k)
	if best == nil {
		return false
	}
	e.repeat = k.Repeat
	e.handle(best.fn)
	e.repeat = false
	return true
}

// overlayTakes reports whether an overlay's shortcut takes key, without
// modifiers, now.
func (e *engine) overlayTakes(key Key) bool {
	st, _ := e.inputs.(*inputState)
	return st != nil && st.overlayList != nil && e.overlayFor(*st.overlayList, KeyEvent{Key: key}) != nil
}

// overlayFor returns the overlay shortcut that takes k, or nil.
func (e *engine) overlayFor(list []*overlayShortcut, k KeyEvent) *overlayShortcut {
	floor := e.topModal()
	if k.Key == KeyEscape {
		for i := len(e.layers) - 1; i > floor; i-- {
			if e.layers[i].flags&layerEscape != 0 && e.layers[i].dismiss != nil && !e.inertTree(e.layers[i].root) {
				floor = i
				break
			}
		}
	}
	best, bestAt := (*overlayShortcut)(nil), floor-1
	for i := len(list) - 1; i >= 0; i-- {
		s := list[i]
		id := s.el.node()
		// An inert element, as an overlay still drawn as it closes, leaves
		// the key to the overlay under it.
		if id == 0 || s.key != k.Key || s.mods != k.Mods || !e.shown(id) || e.inertTree(id) {
			continue
		}
		if at := e.layerIndex(id); at > bestAt && at >= floor {
			best, bestAt = s, at
		}
	}
	return best
}

// Modal makes the element, made in an Overlay, a dialog's backdrop, as
// DialogBase's: while it shows, the focus moves into it, Tab goes round
// the elements inside it, the window's shortcuts made outside it wait,
// the pointer reaches nothing below it, and assistive technology sees it
// and what shows above it alone, as what is behind it is inert. As it
// goes, the focus goes back to the element that had it. Make the dialog
// inside it. Outside an overlay it does nothing.
//
//	ui.Show(open.Get, func() {
//		ui.Overlay(func() {
//			ui.Column().Style(backdrop).Modal().Children(dialogPanel)
//		})
//	})
func (el Element) Modal() Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	i := e.layerIndex(id)
	if i < 0 {
		return el
	}
	l := e.layers[i]
	if l.flags&layerModal != 0 {
		return el
	}
	l.modal, l.modalGen = id, e.n(id).gen
	if e.modalHidden(l) {
		// Hidden, it is modal once it shows (syncModal).
		return el
	}
	l.flags |= layerModal
	e.restack = true
	e.mark(e.root, dirtyAccess)
	e.wake()
	building := el.c.parent != 0 && e.within(el.c.parent, l.root)
	if !building && !e.within(e.focused, l.root) {
		// Made after its layer opened: the focus goes into it now, as a
		// layer opening modal moves it (pushLayer, which moves it for one
		// made as the layer opens).
		if to := e.firstFocusable(id); to != 0 {
			e.setFocus(to, e.focusVisible)
		} else {
			e.setFocus(0, false)
		}
	}
	return el
}
