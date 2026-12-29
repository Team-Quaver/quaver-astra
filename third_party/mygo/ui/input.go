package ui

import (
	"cmp"
	"math"
	"runtime"
	"slices"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// macOS is set on macOS, where Control-click is a right-click.
const macOS = runtime.GOOS == "darwin"

// contextMenu opens the context menu of id or the innermost element
// around it with one at p, for the keyboard when keys is set, and reports
// whether there was one.
func (e *engine) contextMenu(id nodeID, p Point, keys bool) bool {
	for at := id; at != 0; at = e.n(at).parent {
		n := e.n(at)
		if n.flags&flagDisabled != 0 {
			return false
		}
		if x := e.ext[at]; x != nil && x.more.onMenu != nil {
			fn := x.more.onMenu
			if c, ok := x.widget.(*clientEditor); ok {
				if v := e.ext[c.viewer()]; v != nil && v.more.onMenu != nil {
					fn = v.more.onMenu
				}
			}
			e.handle(func() {
				if !keys && e.tips != nil {
					e.tips.menuAsked()
				}
				if !keys {
					// What a right-click chooses, as a row, before the
					// menu acting on it opens: none for a row whose item
					// went since it was placed (menuGone).
					e.menuGone = false
					for c := id; c != 0; c = e.n(c).parent {
						if x := e.ext[c]; x != nil && x.more.menuPress != nil {
							x.more.menuPress(id)
						}
					}
					if e.menuGone {
						e.menuGone = false
						return
					}
				}
				fn(p, keys)
			})
			return true
		}
	}
	return false
}

// KeyEvent is a key pressed. Key is what the layout names it, and Code
// where it is on the keyboard. A key with no name, as a modifier pressed
// on its own (Shift, Super), a lock key or one of the keypad's, comes by
// Code alone, Key KeyUnknown, to OnKey and OnKeyUp and nowhere else:
// taking it keeps it from the system, as Alt opening the menu bar.
type KeyEvent struct {
	Key  Key
	Code KeyCode
	// Physical is the key by its place on the keyboard, whatever the
	// layout, where the platform tells it: KeyW for the key in W's place,
	// as games read WASD. KeyUnknown where it does not.
	Physical Key
	Mods     Modifiers
	Repeat   bool
}

// PointerEvent is the pointer pressing, moving or releasing on an element.
type PointerEvent struct {
	Kind PointerEventKind
	// X and Y are where the pointer is, in the element's box; Window in the
	// window.
	X, Y   float32
	Window Point
	// Button is the button pressed or released: 0 the primary, 1 the
	// secondary, 2 the middle. The moves of a press tell the button
	// pressing, which is how a drag tells the primary button from the
	// others.
	Button int
	Clicks int
	Mods   Modifiers
	// Pointer is the device pressing or moving, as Pointer Events'
	// pointerType, and Pressure how hard it presses, from 0 to 1: a
	// pen's or a finger's where the system tells it, else, as for a
	// mouse, 0.5 while a button is down and 0 while none is. A pen's
	// pressure changing where it stands comes as a PointerMove: a
	// signature pad widens its stroke with it.
	Pointer  PointerType
	Pressure float32
	// Time is the sample's timestamp in milliseconds of the platform's
	// monotonic clock, including fractional milliseconds, or 0 where
	// unavailable, as of PointerCancel. It is not the time of day: compare
	// it with other samples of the same pointer.
	Time float64
	// TiltX and TiltY are pen angles in degrees, from -90 to 90,
	// positive toward the window's right and bottom. Twist is clockwise
	// rotation around the pen's axis, from 0 to 359 degrees. Each is 0
	// where the device does not tell it, and of PointerCancel.
	TiltX, TiltY, Twist int
}

// PointerEventKind is what the pointer did.
type PointerEventKind uint8

const (
	PointerPress PointerEventKind = iota + 1
	PointerMove
	PointerRelease
	PointerCancel
)

// shortcut is a key a component listens to while it lasts.
type shortcut struct {
	mods Modifiers
	key  Key
	fn   func()
	// at is the element it was made in, which a modal layer above holds
	// it in.
	at nodeID
	// when, unless nil, reports whether it takes the key now, as a
	// router's back only while it can go back: a key no shortcut takes
	// goes on, as Android's back leaves the app.
	when func() bool
	// router is the *Router whose back it is, which a gesture going back
	// takes the page of (router_swipe.go): an any, as a field of type
	// *Router would have every app link the Router's methods.
	router any
}

// Shortcut runs fn when key is pressed with mods, anywhere in the window,
// unless the element with the focus takes it, for as long as the component
// calling it lasts. A field taking text takes the keys that type, as J or
// Shift+J (FocusTakesText): Cmd+S runs in it, S types.
func Shortcut(mods Modifiers, key Key, fn func()) {
	shortcutWhen(here(), mods, key, nil, fn)
}

// shortcutWhen is Shortcut taking the key only while when reports true.
func shortcutWhen(c *Context, mods Modifiers, key Key, when func() bool, fn func()) *shortcut {
	if c.parent == 0 {
		panic(madeOutside())
	}
	e := c.e
	s := &shortcut{mods: mods, key: key, fn: fn, at: e.kept(c.parent), when: when}
	e.shortcuts = append(e.shortcuts, s)
	reactive.OnCleanup(func() {
		for i, o := range e.shortcuts {
			if o == s {
				e.shortcuts = append(e.shortcuts[:i], e.shortcuts[i+1:]...)
				return
			}
		}
	})
	return s
}

// takes reports whether the shortcut takes its key now.
func (s *shortcut) takes() bool {
	if s.when == nil {
		return true
	}
	on := false
	reactive.Untrack(func() struct{} { on = s.when(); return struct{}{} })
	return on
}

// shortcutTakes reports whether a shortcut of the window takes k now,
// which an element typing to choose leaves to it.
func (e *engine) shortcutTakes(k KeyEvent) bool {
	for _, s := range e.shortcuts {
		if s.key == k.Key && s.mods == k.Mods && !e.shortcutHeld(s.at) && s.takes() {
			return true
		}
	}
	return false
}

// handle runs an event handler: untracked, outside any owned scope, its
// changes batched.
func handle(fn func()) { reactive.Handle(fn) }

// byPosition names a key pressed with a shortcut modifier on a layout
// that types no US key for it, as Cmd+S on a Cyrillic or Georgian
// layout, by its place on the keyboard, as shortcuts take it, and its
// release by the same key, though the modifier went up first. Typing
// stays on the layout: a key pressed alone keeps no name.
func (e *engine) byPosition(ev *platform.SurfaceEvent) {
	k := Key(ev.PhysicalKey)
	i := slices.Index(e.byPos, k)
	switch ev.Kind {
	case platform.KeyPressed:
		if platform.KeyByPosition(ev.Key, ev.PhysicalKey, ev.Mods) {
			ev.Key = ev.PhysicalKey
			if i < 0 {
				e.byPos = append(e.byPos, k)
			}
		} else if i >= 0 && !ev.Repeat {
			// Pressed again without the modifier: its release ends that.
			e.byPos = slices.Delete(e.byPos, i, i+1)
		}
	case platform.KeyReleased:
		if i >= 0 && ev.Key == platform.KeyUnknown {
			ev.Key = ev.PhysicalKey
			e.byPos = slices.Delete(e.byPos, i, i+1)
		}
	case platform.SurfaceBlur:
		// Their releases go to the window that has the keyboard.
		e.byPos = e.byPos[:0]
	}
}

// hit returns the topmost node at p that takes the pointer, 0 for none.
func (e *engine) hit(p Point) nodeID {
	e.slopHit = 0
	if len(e.layers) > 0 {
		if h, took := e.hitLayers(p); took {
			return h
		}
	}
	if l, ok := e.matches.(lifter); ok {
		if h := l.hitLifted(e, e.root, p); h != 0 {
			return h
		}
	}
	if h := e.hitIn(e.root, p, 0, 0); h != 0 {
		return h
	}
	return e.slopHit
}

// slopAt returns the node hit finds at p where p is in its hit slop, past
// its box, 0 where hit finds another or none.
func (e *engine) slopAt(p Point) nodeID {
	if e.styles.slop == 0 {
		return 0
	}
	under := e.hitScroller
	h := e.hit(p)
	e.hitScroller = under
	if h != e.slopHit {
		return 0 // p is in h's box, which took it from slopHit's slop
	}
	return h
}

// offerSlop has id, whose box r does not hold p, take the pointer there
// if p is in its hit slop (s.HitSlop) and nothing else takes it: of those
// whose slops hold p, the one whose box is nearest. What is inside an
// element comes before it, as it does where both their boxes hold p.
func (e *engine) offerSlop(id nodeID, p Point, r Rect) {
	n := e.n(id)
	if e.slopHit != 0 || n.kind == kindRun ||
		n.flags&(flagClickable|flagHovers|flagFocusable|flagTextInput|flagDragWindow) == 0 {
		return
	}
	s := &e.style(id).HitSlop
	l, t, rr, b := max(s.Left, 0), max(s.Top, 0), max(s.Right, 0), max(s.Bottom, 0)
	if !(Rect{r.X - l, r.Y - t, r.W + l + rr, r.H + t + b}).Contains(p) || !e.takesAt(id, p, r) {
		return
	}
	dx, dy := max(r.X-p.X, p.X-r.X-r.W, 0), max(r.Y-p.Y, p.Y-r.Y-r.H, 0)
	e.slopHit, e.slopDist = id, dx*dx+dy*dy
}

// hitIn returns the topmost node at p in id's tree that takes the
// pointer, 0 for none. An element in whose hit slop p is, inside the one
// found, takes it for it, as a button does over its clickable row; while
// none is found, slopHit is the one nearest to p.
func (e *engine) hitIn(id nodeID, p Point, ox, oy float32) nodeID {
	n := e.n(id)
	if n.lifted && e.hitLift != id {
		return 0 // flying, it is found over its layer (lifter)
	}
	if n.flags&(flagHidden|flagRemoved|flagExiting) != 0 || len(e.inertRoots) > 0 && slices.Contains(e.inertRoots, id) {
		return 0
	}
	if x := e.ext[id]; x != nil && x.ignore {
		return 0
	}
	x, y := ox+n.x, oy+n.y
	if len(e.stickies) > 0 && e.isSticky(id) {
		dx, dy := e.stickyShift(id)
		x, y = x+dx, y+dy
	}
	if n.kind != kindGroup {
		var shows bool
		if p, shows = e.unposeAt(id, Rect{x, y, n.w, n.h}, p); !shows {
			return 0 // collapsed by its pose, it shows nothing to take a click
		}
		st := e.style(id)
		if st.Invisible {
			return 0
		}
		if st.ClipInset.IsSet() && insetHides(st, Rect{x, y, n.w, n.h}, p) {
			return 0 // what the clip hides takes no clicks
		}
		if cr, ok := e.visiblePart(id, Rect{x, y, n.w, n.h}); ok && !cr.Contains(p) {
			return 0
		}
	}
	in := n.kind != kindGroup && e.holds(id, Rect{x, y, n.w, n.h}, p)
	if n.kind == kindGroup {
		x, y = ox, oy
	} else if !in {
		if n.first == 0 || n.flags&(flagOverflows|flagPosed|flagMoving) == 0 {
			// Nothing in it reaches p, but for a slop.
			if d := e.styles.slop; d == 0 || !(Rect{x - d, y - d, n.w + 2*d, n.h + 2*d}).Contains(p) {
				return 0
			}
		}
		if st := e.style(id); st.clips() && !st.clipTo(Rect{x, y, n.w, n.h}).Contains(p) {
			// What is inside it, slops included, stops at its clip; its
			// own slop does not.
			if e.styles.slop > 0 {
				was, dist := e.slopHit, e.slopDist
				e.slopHit = 0
				e.offerSlop(id, p, Rect{x, y, n.w, n.h})
				e.nearerSlop(was, dist)
			}
			return 0
		}
	}
	cx, cy := x, y
	if xe := e.ext[id]; xe != nil {
		cx -= xe.scroll.scrollX + xe.scroll.overX
		cy -= xe.scroll.scrollY + xe.scroll.overY
	}
	if n.kind == kindGroup {
		cx, cy = ox, oy
	}
	if n.deferred {
		e.realize(id)
		n = e.n(id)
	}
	// Whether p is over a box inside it, which hitIn of the children
	// tells; an element taking presses takes those over what it holds
	// out of its box as well, as they bubble to it.
	outer := e.hitOver
	e.hitOver = false
	// Whose slop p is in, of those inside it: slopHit until it returns.
	slopHit, slopDist := e.slopHit, e.slopDist
	e.slopHit = 0
	if e.zUsed && n.kind != kindGroup && e.zOrdered(id) {
		// Those painted last first, groups flattened.
		base := e.zKids(id)
		for i := len(e.zBuf) - 1; i >= base; i-- {
			if h := e.hitIn(e.zBuf[i], p, cx, cy); h != 0 {
				e.zBuf = e.zBuf[:base]
				return h
			}
		}
		e.zBuf = e.zBuf[:base]
	} else if xe := e.ext[id]; xe != nil && xe.more.flow != nil && xe.more.flow.valid {
		fi := xe.more.flow
		coord := p.Y - cy
		if fi.row {
			coord = p.X - cx
		}
		a, b := flowRange(fi.spans, coord-e.styles.slop, math.Nextafter32(coord+e.styles.slop, float32(math.Inf(1))))
		for i := b - 1; i >= a; i-- {
			if h := e.hitIn(fi.spans[i].id, p, cx, cy); h != 0 {
				return h
			}
		}
	} else {
		for c := n.last; c != 0; c = e.n(c).prev {
			if h := e.hitIn(c, p, cx, cy); h != 0 {
				return h
			}
		}
	}
	box := Rect{x, y, n.w, n.h}
	// In its box, or on its posed words (in), or over a box of what it
	// holds out of its own (hitOver).
	over := in || n.kind != kindGroup && e.hitOver
	e.hitOver = outer || e.hitOver || over && e.takesAt(id, p, box)
	if over && n.flags&(flagClickable|flagHovers|flagFocusable|flagTextInput|flagDragWindow) != 0 && e.takesAt(id, p, box) {
		return cmp.Or(e.slopHit, id)
	}
	if in && e.ext[id] != nil {
		if e.ext[id].scroll.onScroll != nil && e.takesAt(id, p, Rect{x, y, n.w, n.h}) {
			return cmp.Or(e.slopHit, id)
		}
		if e.hitScroller == 0 && e.overflowing(id) {
			// The innermost scroll container at p, whose bars show, though
			// it takes no clicks.
			e.hitScroller = id
		}
	}
	if e.styles.slop > 0 {
		if !in && n.kind != kindGroup {
			e.offerSlop(id, p, box)
		}
		e.nearerSlop(slopHit, slopDist)
	}
	return 0
}

// nearerSlop puts back id, the element found before whose hit slop holds
// the point, dist away squared, unless the one found since is nearer:
// as near, the one over the other stays, which is found first.
func (e *engine) nearerSlop(id nodeID, dist float32) {
	if id != 0 && (e.slopHit == 0 || dist <= e.slopDist) {
		e.slopHit, e.slopDist = id, dist
	}
}

// holds reports whether p, under id's pose, is in id's box r, or, for
// a text, on the words of a run whose pose shows them out of it.
func (e *engine) holds(id nodeID, r Rect, p Point) bool {
	if r.Contains(p) {
		return true
	}
	n := e.n(id)
	return n.kind == kindText && n.flags&flagOverflows != 0 && e.inline != nil && e.inline.posedAt(id, p, r)
}

// targets returns the node at p and its ancestors, innermost first, in
// buf.
func (e *engine) chain(id nodeID, fn func(nodeID) bool) {
	for ; id != 0; id = e.n(id).parent {
		if fn(id) {
			return
		}
	}
}

// event handles an input event of the surface, and reports whether the
// content took it (for dragged files).
func (e *engine) event(ev platform.SurfaceEvent) bool {
	e.handling++
	defer func() {
		// A handler closed the window: it closes as the event ends.
		if e.handling--; e.handling == 0 && e.closing && !e.inFrame {
			e.close()
		}
	}()
	defer e.ctx.enter()()
	defer e.focusInput()
	if e.zoomed() {
		e.fromWindow(&ev)
	}
	if inspectorBuilt && e.insp != nil {
		if e.insp.event(&ev) {
			return false
		}
		defer e.insp.handled()
	}
	if ev.Kind == platform.KeyPressed || ev.Kind == platform.KeyReleased || ev.Kind == platform.SurfaceBlur {
		e.byPosition(&ev)
	}
	for _, w := range e.watchers {
		// What features see of the events first (keys held, ObserveInput,
		// presses outside elements).
		w(&ev)
	}
	if len(e.afterEvent) > 0 {
		defer e.runAfterEvent()
	}
	switch ev.Kind {
	case platform.PointerDown:
		e.byFinger = ev.Touch
	case platform.KeyPressed:
		e.byFinger = false
		fallthrough
	case platform.TextInput, platform.SurfaceCommand:
		if e.touch != nil {
			e.touch.typed()
		}
	}
	switch ev.Kind {
	case platform.PointerDown, platform.PointerUp, platform.PointerCancel, platform.KeyPressed, platform.KeyReleased,
		platform.RawKeyPressed, platform.TextInput, platform.TextComposition, platform.SurfaceCommand, platform.AccessAction:
		// What the user did is told assistive technology at once
		// (putOffAccess), as a box they checked.
		e.accessUrgent = true
		// It may have changed the focused editor's selection, which the
		// next frame offers as PRIMARY (updatePrimary).
		e.primaryStale = true
	case platform.PointerMove:
		// A drag selects.
		e.primaryStale = e.primaryStale || e.pressed != 0
	}
	if ev.Kind >= platform.PointerMove && ev.Kind <= platform.PointerUp {
		e.ptr, e.pressure = pointerOf(&ev, e.pressed != 0 || ev.Kind == platform.PointerDown)
		e.pointerTime, e.tiltX, e.tiltY, e.twist = ev.Time, ev.TiltX, ev.TiltY, ev.Twist
		e.lastTouch = ev.Touch
	}
	if ev.Touch && e.touch == nil && touchOnDemand != nil {
		touchOnDemand(e)
	}
	if ev.Touch && e.touch != nil && ev.Kind >= platform.PointerMove && ev.Kind <= platform.PointerLeave && e.touch.pointer(&ev) {
		// What a finger does beyond a press (touch.go): it pans, flings
		// and long-presses.
		return false
	}
	switch ev.Kind {
	case platform.PointerMove:
		e.pointerMoved(Point{float32(ev.X), float32(ev.Y)}, Modifiers(ev.Mods))
	case platform.PointerLeave:
		e.pointerIn = false
		e.setHover(0)
	case platform.PointerDown:
		e.pointerDown(Point{float32(ev.X), float32(ev.Y)}, ev.Button, ev.Clicks, Modifiers(ev.Mods))
	case platform.PointerUp:
		e.pointerUp(Point{float32(ev.X), float32(ev.Y)}, ev.Button, ev.Canceled, Modifiers(ev.Mods))
		if ev.Touch {
			// A finger has no hover: nothing stays under it as it lifts.
			e.pointerIn = false
			e.setHover(0)
		}
	case platform.PointerCancel:
		e.endPress()
	case platform.PointerScroll:
		e.setMods(Modifiers(ev.Mods))
		e.wheel = ScrollEvent{X: float32(ev.X), Y: float32(ev.Y), DX: float32(ev.DX), DY: float32(ev.DY),
			Precise: ev.Precise, Momentum: ev.Momentum, Phase: ScrollPhase(ev.Phase), Mods: Modifiers(ev.Mods)}
		took, sideways := e.scroll(Point{float32(ev.X), float32(ev.Y)}, float32(ev.DX), float32(ev.DY), ev.Precise)
		if ev.Swipe {
			// A touchpad's swipe between pages goes on where nothing took
			// it sideways, as over a list it scrolled down.
			return sideways
		}
		return took
	case platform.KeyPressed:
		took := e.key(KeyEvent{Key: Key(ev.Key), Code: KeyCode(ev.Code), Physical: Key(ev.PhysicalKey), Mods: Modifiers(ev.Mods), Repeat: ev.Repeat})
		if ev.Handled != nil {
			// A key that types, taken by an element taking text itself,
			// still goes to the input method (keyTypes).
			*ev.Handled = took && !e.keyTypes
		}
		// The backends hear whether the content took the key: a menu's
		// shortcut does not run for a key a field acted on (Ctrl+V on
		// Windows pastes once), nor Android's back close the app a
		// Router went back in.
		return took
	case platform.KeyReleased:
		took := Key(ev.Key) == KeySpace && e.spaceHeld != 0
		if took {
			e.spaceUp(true)
		}
		// What hears the keys let go of (KeyReleased) hears it too.
		if fn := e.events[ev.Kind]; fn != nil && fn(ev) {
			took = true
		}
		return took
	case platform.RawKeyPressed:
		return e.rawKey(KeyEvent{Code: KeyCode(ev.Code), Physical: Key(ev.PhysicalKey), Mods: Modifiers(ev.Mods), Repeat: ev.Repeat})
	case platform.ModifiersChanged:
		e.setMods(Modifiers(ev.Mods))
		// What the pointer is over hears of them, as a link shown while
		// Cmd is held.
		if e.pointerIn && e.pressed == 0 {
			e.track(e.pointer)
		}
		if d, ok := e.gesture.(*dragger); ok {
			d.reover()
		}
	case platform.TextInput:
		e.textEvent(ev)
	case platform.TextComposition:
		return e.compositionEvent(ev)
	case platform.SurfaceShown:
		if e.held {
			// What moves goes on from where the time puts it.
			e.held = false
			e.wake()
		}
	case platform.SurfaceBlur, platform.SurfaceFocus:
		on := ev.Kind == platform.SurfaceFocus
		if !on {
			// A button let go of elsewhere never comes back up here: the
			// press ends as one the system cancels.
			e.endPress()
			e.setHover(0)
			// Keys let go of elsewhere never come back up here.
			e.spaceUp(false)
			// The keys held go up elsewhere: Cmd+Tab away leaves no Cmd
			// held here.
			e.setMods(0)
		}
		e.unfocused = !on
		e.updateTextInput()
		if e.activeFn != nil {
			e.activeFn(on)
		}
	case platform.AccessibilityOn:
		e.access, e.live = true, nil
		e.retellAccess()
		if e.laidW > 0 && !e.dirty() {
			// The last frame shows what the window does: tell its tree at
			// once (platform.AccessibilityOn), as the platform returns
			// the elements it asked for after this, rather than none.
			e.tellAccess()
		}
	case platform.AccessAction:
		switch ev.Action {
		case platform.AccessScrollUp, platform.AccessScrollDown, platform.AccessScrollLeft, platform.AccessScrollRight:
			return e.accessScroll(ev)
		}
		e.accessAction(ev)
	case platform.SurfaceCommand, platform.SurfaceCommandEnabled:
		if fn := e.events[ev.Kind]; fn != nil {
			return fn(ev)
		}
		// With no editor in the window, a command goes to the shortcuts
		// of its key.
		return e.commandKey(ev.Text, ev.Kind == platform.SurfaceCommand, false)
	default:
		// What a feature the view uses handles (platform.go): files and
		// data dragged over, web views' keys, fingers.
		if fn := e.events[ev.Kind]; fn != nil && fn(ev) {
			return true
		}
		if ev.Kind == platform.SurfaceCommand || ev.Kind == platform.SurfaceCommandEnabled {
			return e.commandShortcut(ev.Text, ev.Kind == platform.SurfaceCommand)
		}
	}
	return false
}

// shortcutFor returns the shortcut taking key with mods now, nil for none.
func (e *engine) shortcutFor(mods Modifiers, key Key) *shortcut {
	for i := len(e.shortcuts) - 1; i >= 0; i-- {
		s := e.shortcuts[i]
		if s.key == key && s.mods == mods && !e.shortcutHeld(s.at) && s.takes() {
			return s
		}
	}
	return nil
}

// commandShortcut has an Edit menu's command that the focus does not take
// go to the shortcut of its key, if any, on a Mac, reporting whether one
// does (run false asks, for the menu to enable its item): the Edit menu
// takes Command+C and the others before the window sees the key, so a
// list's Cmd+C or a window's Cmd+V would otherwise be a disabled item,
// whose choice does nothing. An editable text input keeps its commands.
func (e *engine) commandShortcut(name string, run bool) bool {
	if !platform.MacKeys {
		return false
	}
	mods, key := Cmd, Key(0)
	switch name {
	case "copy":
		key = KeyC
	case "cut":
		key = KeyX
	case "paste":
		key = KeyV
	case "selectAll":
		key = KeyA
	case "undo":
		key = KeyZ
	case "redo":
		mods, key = Cmd|Shift, KeyZ
	default:
		return false
	}
	if f := e.focused; f != 0 && e.n(f).flags&flagTextInput != 0 {
		x := e.ext[f]
		if x == nil {
			return false
		}
		if ro, ok := x.widget.(interface{ isReadOnly() bool }); !ok || !ro.isReadOnly() {
			return false
		}
	}
	s := e.shortcutFor(mods, key)
	if s != nil && run {
		e.handle(s.fn)
	}
	return s != nil
}

// pointerMoved follows the pointer: hover, and a press's moves.
func (e *engine) pointerMoved(p Point, mods Modifiers) {
	e.pointer, e.pointerIn = p, true
	e.setMods(mods)
	if e.gesture != nil && e.gesture.move(p) {
		return
	}
	if e.barDrag.id != 0 {
		e.dragBar(p)
		return
	}
	if e.pressed != 0 {
		if e.dragAround != nil && !e.pressSettled {
			e.dragAround(p)
		}
		// The moves of a press tell the button pressing, as a slider
		// moves for the primary button's alone.
		e.pointerTo(e.pressed, PointerMove, p, e.pressButton, 0)
		e.pressHover(p)
		return
	}
	e.hoverAt(p)
	if e.tips != nil {
		e.tips.pointerMoved()
	}
	e.track(p)
	e.overBars(p)
}

// pressHover follows the pointer pressing an element: the elements it was
// over as the press began, as the row around a button, hover while it is
// over them, as in CSS, and no other, so that dragging over other
// elements does not light them up, and a button showing while its row
// hovers stays as it is pressed. The element pressed hovers on.
func (e *engine) pressHover(p Point) {
	if e.pressChain == nil {
		// As the press began: what is entered now changes as it moves.
		e.pressChain = append(e.pressBuf[:0], e.hoverChain...)
	}
	slop := e.slopAt(p)
	for _, r := range e.pressChain {
		if r.id == e.pressed || !e.alive(r.id, r.gen) {
			continue
		}
		in := e.absRect(r.id).Contains(e.unpose(r.id, p)) || e.within(slop, r.id)
		i := slices.Index(e.hoverChain, r)
		if in == (i >= 0) {
			continue
		}
		if in {
			e.hoverChain = append(e.hoverChain, r)
		} else {
			e.hoverChain = slices.Delete(e.hoverChain, i, i+1)
		}
		if e.n(r.id).state&stateDisabled == 0 {
			e.setState(r.id, stateHover, in)
		}
		if x := e.ext[r.id]; x != nil && x.more.onHover != nil {
			e.handle(func() { x.more.onHover(in) })
		}
	}
}

// hoverAt moves the hover to what is at p.
func (e *engine) hoverAt(p Point) {
	e.stats.Hovers++
	h, under := e.hitUnder(p)
	// Over a scroll container's room where nothing takes the pointer, h
	// is 0 and under the container: setHover would clear under only for
	// it to come back, marking the container's bars each time, which a
	// frame rehovering asks for frames for ever.
	e.moveHover(h)
	e.setUnder(under)
}

// hitUnder returns the node at p, as hit does, and the innermost node at
// p within the scroll containers p is over, which take no clicks but show
// their bars to the pointer (scrollbar.go).
func (e *engine) hitUnder(p Point) (hit, under nodeID) {
	e.hitScroller = 0
	h := e.hit(p)
	s := e.hitScroller
	e.hitScroller = 0
	if s == 0 || h == s {
		return h, h
	}
	for a := s; a != 0; a = e.n(a).parent {
		if a == h {
			return h, s
		}
	}
	if h == 0 {
		return h, s
	}
	return h, h
}

// setUnder moves what the pointer is over, for the scroll bars, to id:
// the scroll containers it entered or left paint anew. Those holding both
// the old node and the new one keep the pointer, and their bars as they
// are: moving between the controls of an overflowing container draws no
// frame for it.
func (e *engine) setUnder(id nodeID) {
	if id == e.under {
		return
	}
	old := e.under
	for _, c := range [2][2]nodeID{{old, id}, {id, old}} {
		for a := c[0]; a != 0; a = e.n(a).parent {
			if e.n(a).flags&flagRemoved != 0 {
				break
			}
			if c[1] != 0 && e.n(c[1]).flags&flagRemoved == 0 && e.within(c[1], a) {
				// a and every ancestor of it hold both.
				break
			}
			e.barsHover(a)
		}
	}
	e.under = id
}

// pointerTracker is a widget that follows the pointer over its element,
// not only while pressed, as a rich text does over its links: it returns
// the cursor there, 0 for its element's.
type pointerTracker interface {
	pointerOver(x, y float32) style.CursorShape
}

// track tells the hovered node's widget where the pointer is, if it
// follows it.
func (e *engine) track(p Point) {
	// The innermost element following the pointer's moves hears them.
	for id := e.hovered; id != 0; id = e.n(id).parent {
		if xe := e.ext[id]; xe != nil && xe.more.onMove != nil {
			r := e.absRect(id)
			at := e.unpose(id, p)
			fn := xe.more.onMove
			e.handle(func() { fn(at.X-r.X, at.Y-r.Y) })
			break
		}
	}
	// The innermost that follows it, as an editor whose rows the pointer
	// is over.
	var t pointerTracker
	// An element inside it that sets a cursor of its own, as an editor's
	// find bar does, shows that one: the tracker still hears the move.
	own := false
	id := e.hovered
	for ; id != 0 && t == nil; id = e.n(id).parent {
		if x := e.ext[id]; x != nil {
			t, _ = x.widget.(pointerTracker)
			if sc := x.selecting(); sc != nil {
				t = sc
			}
		}
		if t != nil {
			break
		}
		own = own || e.ownCursor(id) != 0
	}
	if t == nil {
		return
	}
	r := e.absRect(id)
	p = e.unpose(id, p)
	var c style.CursorShape
	e.handle(func() { c = t.pointerOver(p.X-r.X, p.Y-r.Y) })
	if c == 0 || own {
		e.updateCursor()
	} else if c != e.cursor {
		e.cursor = c
		e.host.setCursor(c)
	}
}

// rehover finds what is under the pointer after a frame moved things.
func (e *engine) rehover() {
	e.hoverMoved = e.moved
	e.hitDirty = false
	if e.pointerIn && e.pressed == 0 {
		e.hoverAt(e.pointer)
	}
	if e.hoverLost {
		// The hovered node went, the pointer elsewhere or pressing: what
		// held it is left.
		e.setHover(e.hovered)
	}
	if e.refileHover != nil {
		e.refileHover()
	}
}

// setHover moves the hover to id and its ancestors, and with none, the
// pointer is over no scroll container either.
func (e *engine) setHover(id nodeID) {
	if id == 0 {
		e.setUnder(0)
	}
	e.moveHover(id)
}

// moveHover moves the hover to id and its ancestors, leaving what the
// pointer is over for the scroll bars as it is.
func (e *engine) moveHover(id nodeID) {
	if id == e.hovered && !e.hoverLost {
		return
	}
	e.hovered, e.hoverLost = id, false
	// Leave what the pointer left, enter what it entered: the chains of
	// the nodes it was in, as entered, and is in now. A handler moving
	// the hover again makes its own chain.
	old := e.hoverChain
	next := e.hoverNext[:0]
	for a := id; a != 0; a = e.n(a).parent {
		next = append(next, movingRef{a, e.n(a).gen})
	}
	e.hoverChain, e.hoverNext = next, nil
	for _, r := range old {
		if !e.alive(r.id, r.gen) || hoverHas(next, r) {
			continue
		}
		e.setState(r.id, stateHover, false)
		if x := e.ext[r.id]; x != nil && x.more.onHover != nil {
			e.handle(func() { x.more.onHover(false) })
		}
	}
	for _, r := range next {
		if hoverHas(old, r) || !e.alive(r.id, r.gen) {
			continue
		}
		if e.n(r.id).state&stateDisabled == 0 {
			e.setState(r.id, stateHover, true)
		}
		if x := e.ext[r.id]; x != nil && x.more.onHover != nil {
			e.handle(func() { x.more.onHover(true) })
		}
	}
	if e.hoverNext == nil {
		e.hoverNext = old[:0]
	}
	if id == 0 && e.barOver != 0 {
		e.overBars(e.pointer)
	}
	e.updateCursor()
	if e.tips != nil {
		e.tips.update()
	}
	if e.cards != nil {
		e.cards.moved()
	}
}

// hoverHas reports whether the chain of the hover holds r.
func hoverHas(chain []movingRef, r movingRef) bool {
	return slices.Contains(chain, r)
}

// updateCursor shows the cursor of the innermost hovered node that sets
// one.
func (e *engine) updateCursor() {
	c := style.CursorDefault
	// Over a scroll bar, the arrow.
	e.chain(e.hovered, func(a nodeID) bool {
		if e.barOver != 0 {
			return true
		}
		if cur := e.ownCursor(a); cur != 0 {
			c = cur
			return true
		}
		return false
	})
	if c != e.cursor {
		e.cursor = c
		e.host.setCursor(c)
	}
}

// ownCursor is the cursor node a sets, 0 for its parent's.
func (e *engine) ownCursor(a nodeID) style.CursorShape {
	if cur := e.style(a).Cursor; cur != 0 {
		return cur
	}
	if x := e.ext[a]; x != nil && x.acc.props != nil {
		// What it tells, as being busy (access_props.go).
		return x.acc.props.cursor()
	}
	return 0
}

// noCount is what a press of no element pressed, as a scroll bar's, for
// the count of clicks in a row to start over (engine.countAt).
const noCount = ^nodeID(0)

// pointerDown presses the node under the pointer: focuses it, and tells
// it.
func (e *engine) pointerDown(p Point, button, clicks int, mods Modifiers) {
	e.pointer = p
	e.setMods(mods)
	// What the system counts of clicks in a row, as macOS by their time
	// and place, starts over on another element than the last press's.
	last := e.countAt
	e.countAt = noCount
	e.menuRelease = nil
	e.liftFocus.on = false
	if e.tips != nil {
		e.tips.pressed()
	}
	// A press outside the layers dismisses them, and a modal one or a
	// menu takes it.
	if e.pressOutside(p) {
		return
	}
	if button == 0 && e.barPress(p) {
		return
	}
	if e.gesture != nil {
		e.gesture.press(p, button)
	}
	id := e.hit(p)
	deep := e.pressHit(p)
	// The secondary button, or Control with the primary one on macOS,
	// opens the innermost context menu.
	if button == 1 || button == 0 && mods&Ctrl != 0 && macOS {
		if e.contextMenu(deep, p, false) {
			return
		}
	}
	if id != 0 {
		// A decoration over a control lets the press through to it.
		// Inside the control, a disabled subtree blocks the press.
		if !e.within(deep, id) {
			deep = id
		} else if e.disabledIn(deep, id) {
			id = 0
		}
	}
	// The innermost that takes presses, or the focus, unless it or what
	// holds it is disabled.
	var target nodeID
	e.chain(id, func(a nodeID) bool {
		n := e.n(a)
		if n.flags&flagDisabled != 0 {
			target = 0
			return true
		}
		if target == 0 && n.flags&(flagClickable|flagFocusable|flagTextInput|flagDragWindow) != 0 {
			target = a
		}
		return false
	})
	// A handle that moves the window (DragWindow) and takes nothing else
	// moves it, or does what a double click on a title bar does.
	if target != 0 && button == 0 && e.dragWin != nil && e.n(target).flags&(flagClickable|flagFocusable|flagTextInput|flagDragWindow) == flagDragWindow {
		e.dragWin(target, clicks)
		return
	}
	focus := target
	for focus != 0 && e.n(focus).flags&(flagFocusable|flagTextInput) == 0 {
		focus = e.n(focus).parent
	}
	// A press in a layer that keeps the focus, as a combobox's options,
	// or on what keeps it, leaves it where it is.
	keep := false
	if x := e.ext[target]; target != 0 && x != nil {
		keep = x.keepFocus
	}
	if !keep {
		// Or on what is inside an element that keeps it (KeepFocus).
		e.chain(deep, func(a nodeID) bool {
			x := e.ext[a]
			keep = x != nil && x.keepFocusIn
			return keep
		})
	}
	// The primary button's alone: the others, as one opening no context
	// menu or a middle click, leave it.
	if i := e.layerIndex(deep); button == 0 && !keep && (i < 0 || e.layers[i].flags&layerKeepFocus == 0) {
		if e.byFinger && e.focused != 0 && focus != e.focused && e.n(e.focused).flags&flagTextInput != 0 &&
			(focus == 0 || e.n(focus).flags&flagTextInput == 0) {
			// A finger takes the focus from a text input as it lifts in a
			// tap (pointerUp), and leaves it there as it pans or the
			// system takes it: the keyboard hiding would move what the
			// finger is on from under it, and the tap click nothing.
			var idGen uint32
			if focus != 0 {
				idGen = e.n(focus).gen
			}
			e.liftFocus.on = true
			e.liftFocus.id, e.liftFocus.gen = focus, idGen
			e.liftFocus.from, e.liftFocus.fromGen = e.focused, e.n(e.focused).gen
		} else {
			e.setFocus(focus, false)
		}
	}
	if target == 0 {
		return
	}
	if button == 2 && middlePaste != nil && middlePaste(e, target, focus, p, keep) {
		return
	}
	e.pressed, e.pressButton, e.pressMods = target, button, mods
	e.pressAt = p
	e.pressBy = e.ptr
	if e.byFinger {
		e.pressBy = PointerTouch
	}
	e.pressTaken, e.pressSettled = false, false
	if e.pressChain != nil {
		e.pressBuf = e.pressChain[:0]
	}
	e.pressChain = nil
	if button == 0 {
		e.setState(target, statePressed, true)
	}
	if clicks <= 1 || target != last && last != 0 {
		e.countBase = max(clicks-1, 0)
	}
	clicks = max(clicks-e.countBase, 0)
	e.countAt = target
	if button >= 0 && button < len(e.pressClicks) {
		e.pressClicks[button] = clicks
	}
	e.pointerTo(target, PointerPress, p, button, clicks)
}

// pointerTo tells id's pointer handler of an event.
func (e *engine) pointerTo(id nodeID, k PointerEventKind, p Point, button, clicks int) {
	x := e.ext[id]
	var fn func(PointerEvent)
	if x != nil {
		fn = x.more.onPointer
	}
	rp := e.virtualRowPointer(id)
	if fn == nil && rp == nil {
		return
	}
	r := e.absRect(id)
	at := e.unpose(id, p)
	ev := PointerEvent{Kind: k, X: at.X - r.X, Y: at.Y - r.Y, Window: p, Button: button, Clicks: clicks, Mods: e.mods,
		Pointer: e.ptr, Pressure: e.pressure, Time: e.pointerTime, TiltX: e.tiltX, TiltY: e.tiltY, Twist: e.twist}
	if k == PointerRelease || k == PointerCancel {
		ev.Pressure = 0
	}
	if k == PointerCancel {
		ev.Time, ev.TiltX, ev.TiltY, ev.Twist = 0, 0, 0, 0
	}
	e.handle(func() {
		if fn != nil {
			fn(ev)
		}
		if rp != nil {
			rp.rowPointer(id, ev)
		}
	})
}

// endPress ends the press held, whose release will not come, as the
// system taking it (Pointer Events' pointercancel) or the window losing
// the keyboard: what was pressed hears a PointerCancel of the button
// pressed and clicks nothing, a value dragged drops nowhere, and the
// next press starts anew.
func (e *engine) endPress() {
	e.liftFocus.on = false
	if e.pressed != 0 || e.gesture != nil || e.barDrag.id != 0 || e.menuRelease != nil {
		e.pointerUp(e.pointer, e.pressButton, true, e.mods)
	}
}

// pointerUp releases a press, clicking what it pressed if the pointer is
// still on it.
func (e *engine) pointerUp(p Point, button int, canceled bool, mods Modifiers) {
	if lf := e.liftFocus; lf.on {
		e.liftFocus.on = false
		if !canceled && e.focused == lf.from && e.alive(lf.from, lf.fromGen) {
			// Move focus before click on lift so composition commits and
			// OnFocus(false) precedes OnClick, matching mouse presses.
			id := lf.id
			if id != 0 && (!e.alive(id, lf.gen) || e.disabledIn(id, 0) || !e.shown(id) || e.inert(id) || e.invisible(id) || e.goingAway(id)) {
				id = 0
			}
			e.setFocus(id, false)
		}
	}
	if p != e.pointer && (e.pressed != 0 || e.gesture != nil || e.barDrag.id != 0) {
		// A release away from where the pointer last moved, as one the
		// system sent no moves before, moves the press there first: a
		// text selected from the press to the release, an element
		// dragged to it.
		e.pointerMoved(p, mods)
	}
	e.pointer = p
	e.setMods(mods)
	if canceled {
		// The menu waiting for the release chooses nothing.
		e.menuRelease = nil
	}
	if e.gesture != nil && e.gesture.release(p, canceled) {
		e.rehover()
		return
	}
	if d := e.barDrag.id; d != 0 {
		e.endBarDrag(d)
		e.rehover()
		e.overBars(p)
		return
	}
	id := e.pressed
	if id == 0 {
		if f := e.menuRelease; f != nil {
			e.menuRelease = nil
			e.handle(func() { f(p) })
			e.rehover()
		}
		return
	}
	e.pressed = 0
	e.pressBy = PointerMouse
	e.setState(id, statePressed, false)
	if e.n(id).flags&flagRemoved != 0 {
		return
	}
	kind := PointerRelease
	if canceled {
		kind = PointerCancel
	}
	clicks := 0
	if button >= 0 && button < len(e.pressClicks) {
		clicks = e.pressClicks[button]
	}
	e.pointerTo(id, kind, p, button, clicks)
	if !canceled && button == 0 && !e.pressTaken && (e.absRect(id).Contains(e.unpose(id, p)) || e.holdsAt(id, p)) {
		if x := e.ext[id]; x != nil && x.onClick != nil && !e.disabledIn(id, 0) && e.shown(id) {
			e.click(x, e.pressMods)
		}
	}
	e.rehover()
}

// holdsAt reports whether p is over what id holds out of its box, as a
// label out of its clickable row's, or in its hit slop, or that of what
// it holds: a release there clicks it, as one over what it holds in its
// box does.
func (e *engine) holdsAt(id nodeID, p Point) bool {
	if e.n(id).flags&(flagOverflows|flagPosed|flagMoving) == 0 {
		return e.within(e.slopAt(p), id)
	}
	h := e.hit(p)
	e.hitScroller = 0
	for ; h != 0; h = e.n(h).parent {
		if h == id {
			return true
		}
	}
	return false
}

// activate clicks id, as Space or Enter on it does.
func (e *engine) activate(id nodeID) bool {
	if e.disabledIn(id, 0) {
		return false
	}
	if x := e.ext[id]; x != nil && x.onClick != nil {
		e.click(x, 0)
		return true
	}
	return false
}

// spaceDown presses id, the button with the focus, as Space goes down,
// and reports whether it takes clicks: it clicks as Space goes up
// (spaceUp), once however long Space is held, as a browser's, GTK's and
// Windows' buttons do, unless the focus left it meanwhile (it was
// disabled, the window lost the keyboard). Enter clicks as it goes down.
func (e *engine) spaceDown(id nodeID, repeat bool) bool {
	if x := e.ext[id]; e.disabledIn(id, 0) || x == nil || x.onClick == nil {
		return false
	}
	if !repeat && e.spaceHeld == 0 {
		e.spaceHeld = id
		e.setState(id, statePressed, true)
	}
	return true
}

// spaceUp lets go of the button Space holds down, clicking it if click
// and it still has the focus.
func (e *engine) spaceUp(click bool) {
	id := e.spaceHeld
	if id == 0 {
		return
	}
	e.spaceHeld = 0
	if e.pressed != id {
		e.setState(id, statePressed, false)
	}
	if click && id == e.focused {
		e.activate(id)
	}
}

// click runs what clicking a node does: what choosing it does as an
// option of a popup (choose), then its OnClick, with the modifier keys
// mods held, which Modifiers returns meanwhile: those of a press, none
// for the keyboard or assistive technology.
func (e *engine) click(x *nodeExt, mods Modifiers) {
	was, wasClicking := e.clickMods, e.clicking
	e.clickMods, e.clicking = mods, true
	defer func() { e.clickMods, e.clicking = was, wasClicking }()
	if x.more.choose == nil {
		e.handle(x.onClick)
		return
	}
	choose, then := x.more.choose, x.onClick
	e.handle(func() {
		choose()
		then()
	})
}

// moveWithin moves stateFocusWithin, which FocusWithin and a group's
// GroupFocusWithin styles follow, to id, which has the focus, and its
// ancestors, as moveHover moves the hover: the nodes it leaves lose it.
func (e *engine) moveWithin(id nodeID) {
	old := e.withinChain
	next := e.withinNext[:0]
	for a := id; a != 0; a = e.n(a).parent {
		next = append(next, movingRef{a, e.n(a).gen})
	}
	e.withinChain, e.withinNext = next, nil
	for _, r := range old {
		if e.alive(r.id, r.gen) && !hoverHas(next, r) {
			e.setState(r.id, stateFocusWithin, false)
		}
	}
	for _, r := range next {
		if !hoverHas(old, r) {
			e.setState(r.id, stateFocusWithin, true)
		}
	}
	if e.withinNext == nil {
		e.withinNext = old[:0]
	}
}

// setFocus moves the keyboard focus to id (0 for none); keyboard says the
// keyboard moved it, which shows its ring.
func (e *engine) setFocus(id nodeID, keyboard bool) {
	// As the web's focus(): none for what a disabled, hidden or inert
	// element holds.
	if id != 0 && (e.disabledIn(id, 0) || !e.shown(id) || e.inert(id)) {
		return
	}
	if id != 0 {
		// The focus moved: an element held back does not take it back.
		e.focusAfter = nil
	}
	if id == e.focused {
		if keyboard != e.focusVisible && id != 0 {
			e.focusVisible = keyboard
			if e.n(id).state&stateFocused != 0 {
				e.setState(id, stateFocusVisible, keyboard)
				e.mark(id, dirtyPaint)
				if e.wakeFocus != nil {
					e.wakeFocus(id, id)
				}
			}
		}
		return
	}
	old := e.focused
	var oldGen, idGen uint32
	if old != 0 {
		oldGen = e.n(old).gen
	}
	if id != 0 {
		idGen = e.n(id).gen
	}
	if e.focusDepth == 0 {
		e.focusOrigin = old
	}
	e.focusDepth++
	defer func() {
		e.focusDepth--
		if e.focusDepth == 0 {
			e.focusOrigin = 0
		}
	}()
	e.focusSeq++
	seq := e.focusSeq
	e.focused, e.focusVisible = id, keyboard
	// The button Space holds down clicks no more as it goes up, though
	// the focus may come back before it does.
	e.spaceUp(false)
	if old != 0 && e.alive(old, oldGen) && e.n(old).state&stateFocused != 0 {
		e.setState(old, stateFocused|stateFocusVisible, false)
		e.mark(old, dirtyPaint)
		if x := e.ext[old]; x != nil {
			if ed, ok := x.widget.(textEditor); ok {
				e.handle(ed.blur)
			}
		}
		if e.alive(old, oldGen) && e.focused != old {
			if x := e.ext[old]; x != nil && x.more.onFocus != nil {
				e.handle(func() { x.more.onFocus(false) })
			}
		}
	}
	if e.focusSeq != seq {
		return
	}
	if id != 0 && (e.focused != id || !e.alive(id, idGen) || e.disabledIn(id, 0) || !e.shown(id) || e.inert(id)) {
		id = 0
		e.focused, e.focusVisible, e.focusLost = 0, false, false
	}
	if id != 0 {
		e.setState(id, stateFocused, true)
		e.setState(id, stateFocusVisible, e.focusVisible)
		e.mark(id, dirtyPaint)
		if x := e.ext[id]; x != nil && x.more.onFocus != nil {
			e.handle(func() { x.more.onFocus(true) })
		}
		if e.focusSeq != seq {
			return
		}
		if e.focused == id && e.alive(id, idGen) && (e.disabledIn(id, 0) || !e.shown(id) || e.inert(id)) {
			e.setFocus(0, false)
			return
		}
		if e.focused != id || !e.alive(id, idGen) {
			id = 0
			e.focused, e.focusVisible, e.focusLost = 0, false, false
		}
	}
	from := e.focusOrigin
	e.focusOrigin = id
	e.moveWithin(id)
	e.mark(e.root, dirtyAccess)
	if e.wakeFocus != nil {
		e.wakeFocus(from, id)
	}
	if e.tips != nil {
		e.tips.update()
	}
	for _, fn := range e.focusMoved {
		fn(from, id)
		if e.focusSeq != seq {
			return
		}
	}
}

// key handles a key: the focus and its ancestors, then shortcuts, then
// Tab and activation.
// rawKey gives a key no shortcut can name (KeyEvent) to the OnKey of the
// element with the focus, or of the innermost around it that takes it,
// and reports whether one did. It goes nowhere else in the window.
func (e *engine) rawKey(k KeyEvent) bool {
	e.setMods(k.Mods)
	took := false
	e.chain(e.focused, func(a nodeID) bool {
		if x := e.ext[a]; x != nil && x.more.onKey != nil {
			e.handle(func() { took = x.more.onKey(k) })
		}
		return took
	})
	return took
}

func (e *engine) key(k KeyEvent) bool {
	e.setMods(k.Mods)
	if k.Key == KeyEscape && e.gesture != nil && e.gesture.escape() {
		return true
	}
	if e.spatial != nil && e.spatial.key(k, true) {
		return true
	}
	took := false
	e.keyTypes = false
	e.chain(e.focused, func(a nodeID) bool {
		if x := e.ext[a]; x != nil && x.more.onKey != nil {
			e.handle(func() { took = x.more.onKey(k) })
			// An element taking text itself (TextClient), as a terminal,
			// takes the keys that type to wait for their text, which the
			// input method brings after them: kept to type, as a text
			// input keeps them. It drops the text of one it acted on.
			if took && a == e.focused && typingKey(k) {
				_, e.keyTypes = x.widget.(textClient)
			}
		}
		return took
	})
	if took {
		return true
	}
	// The arrows that move the focus by where the elements are
	// (SetSpatialFocus) or among a focus group's (FocusGroup), and the
	// keys of overlays (OverlayShortcut).
	if e.spatial != nil && e.spatial.key(k, false) || e.groupKeys != nil && e.groupKeys(k) || e.overlayKeys != nil && e.overlayKeys(k) {
		return true
	}
	// Escape closes the layer on top, the menu key or Shift+F10 opens the
	// context menu of the focus.
	if k.Key == KeyEscape && k.Mods == 0 && e.escapeLayer() {
		return true
	}
	if (k.Key == KeyContextMenu && k.Mods == 0 || k.Key == KeyF10 && k.Mods == Shift) && e.focused != 0 {
		if e.rowMenu != nil {
			// In a list, the row chosen takes it, with the menu below the
			// row, as a right-click on the row would.
			if m, at := e.rowMenu(e, e.focused); m != 0 && e.contextMenu(m, at, true) {
				return true
			}
		}
		// At the element's start: its right, right to left.
		r := e.absRect(e.focused)
		x := r.X
		if e.rtlAt(e.focused) {
			x += r.W
		}
		if e.contextMenu(e.focused, Point{x, r.Y + min(r.H, 32)}, true) {
			return true
		}
	}
	// A focused button takes Space and Enter before the window's
	// shortcuts, as a dialog's default button's Enter; a toggle takes
	// Space before them and Enter after, as a form's Enter submits.
	if (k.Key == KeySpace || k.Key == KeyEnter) && k.Mods == 0 && e.focused != 0 && !(k.Key == KeyEnter && e.isToggle(e.focused)) &&
		e.activateKey(k) {
		return true
	}
	if s := e.shortcutFor(k.Mods, k.Key); s != nil && !e.leavesToText(k) {
		e.repeat = k.Repeat
		e.handle(s.fn)
		e.repeat = false
		return true
	}
	// A text input pages with the keys it left to shortcuts, none taking
	// them. An interface, so that an app without text inputs links none.
	if ed, ok := e.editor().(interface{ unclaimedKey(KeyEvent) bool }); ok && ed.unclaimedKey(k) {
		return true
	}
	switch {
	case k.Key == KeyTab && k.Mods&^Shift == 0:
		e.moveFocus(k.Mods&Shift != 0)
		return true
	case (k.Key == KeySpace || k.Key == KeyEnter) && k.Mods == 0 && e.focused != 0:
		if e.activateKey(k) {
			return true
		}
	case k.Key == KeyEscape && (e.focused != 0 || k.Mods == 0 && e.escape != nil):
		// An Escape nothing took is the window's too: a flyout closes on
		// it (surface.Conn.Escape). The focus stays where it is, as in a
		// browser, and the next Tab goes on from it.
		if k.Mods == 0 && e.escape != nil && e.escape() {
			return true
		}
		// On a touch screen it is the system's back (Android's), which
		// goes on to the Back key: a window closing nothing is not taking
		// it. A remote's Back is too (SetSpatialFocus).
		return e.touch == nil && (e.spatial == nil || !e.spatial.on())
	}
	// What nothing took scrolls the container around the focus, or under
	// the pointer.
	return e.scrollKey(k)
}

// activateKey clicks the element with the focus for Space or Enter, and
// reports whether it took the key. A link takes Enter alone, as in a web
// page: Space scrolls, as elsewhere.
func (e *engine) activateKey(k KeyEvent) bool {
	id := e.focused
	if !e.keyClicks(id, k) {
		return false
	}
	// The keyboard presses it: its ring shows, and that of what its click
	// focuses (Focus), as a browser shows them after a key.
	e.setFocus(id, true)
	if k.Key == KeySpace {
		e.spaceDown(id, k.Repeat)
	} else {
		e.activate(id)
	}
	// A click by the keys hides the tip, as one by the pointer does.
	if e.tips != nil {
		e.tips.keyed(id)
	}
	return true
}

// keyClicks reports whether Space or Enter clicks the element id with the
// focus (activateKey).
func (e *engine) keyClicks(id nodeID, k KeyEvent) bool {
	x := e.ext[id]
	link := k.Key == KeySpace && x != nil && x.role == RoleLink
	return e.n(id).flags&flagTextInput == 0 && !link && x != nil && x.onClick != nil && !e.disabledIn(id, 0)
}

// clicksInside reports whether k clicks a control inside id that has the
// focus, as Enter a button in a list's row, which id leaves the key to. A
// toggle's Enter is not its own (isToggle).
func (e *engine) clicksInside(id nodeID, k KeyEvent) bool {
	return e.focused != id && e.focused != 0 && k.Mods == 0 &&
		(k.Key == KeySpace || k.Key == KeyEnter && !e.isToggle(e.focused)) && e.keyClicks(e.focused, k)
}

// isToggle reports whether id is a control Space toggles, as a check box,
// which leaves Enter to the window.
func (e *engine) isToggle(id nodeID) bool {
	x := e.ext[id]
	if x == nil {
		return false
	}
	switch x.role {
	case RoleCheckBox, RoleSwitch, RoleRadio, RoleToggleButton:
		return true
	}
	return false
}

// typingKey reports whether k is one that types a character, as a
// letter, a digit or a punctuation mark, with Shift or Option at most.
func typingKey(k KeyEvent) bool {
	if k.Mods&^(Shift|Alt) != 0 {
		return false
	}
	switch k.Key {
	case KeyUnknown, KeySpace, KeyMinus, KeyEqual, KeyComma, KeyPeriod, KeySlash, KeySemicolon, KeyQuote,
		KeyBracketLeft, KeyBracketRight, KeyBackslash, KeyBackquote:
		return true
	}
	return k.Key >= Key0 && k.Key <= Key9 || k.Key >= KeyA && k.Key <= KeyZ
}

// leavesToText reports whether k types and the focus takes text, which a
// shortcut of k leaves the key to: a field takes the keys that type
// before the shortcuts of the window and of its ancestors, as AppKit's
// text views and the web's fields do, else J moving down a list would
// never type in its filter. Alt types only as the Mac's Option, in a
// browser too; elsewhere Alt+F is a chord.
func (e *engine) leavesToText(k KeyEvent) bool {
	return typingKey(k) && (k.Mods&Alt == 0 || platform.MacKeys || platform.MacBrowser) && e.ctx.FocusTakesText()
}

// moveFocus moves the focus to the next node that takes it, in tree
// order, or the one before.
func (e *engine) moveFocus(back bool) {
	order := e.focusOrder()
	if len(order) == 0 {
		return
	}
	at := -1
	for i, id := range order {
		if id == e.focused {
			at = i
		}
	}
	switch {
	case at < 0 && back:
		at = len(order) - 1
	case at < 0:
		at = 0
	case back:
		at = (at - 1 + len(order)) % len(order)
	default:
		at = (at + 1) % len(order)
	}
	e.focusTab(order[at], back)
}

// focusTab moves focus to id as a Tab / Shift+Tab navigation, reveals it,
// and notifies its onTabIn hook if any.
func (e *engine) focusTab(id nodeID, back bool) {
	if id == 0 {
		e.setFocus(0, true)
		return
	}
	idGen := e.n(id).gen
	e.setFocus(id, true)
	if e.focused != id || !e.alive(id, idGen) {
		return
	}
	e.reveal(id)
	if x := e.ext[id]; x != nil && x.more.onTabIn != nil {
		x.more.onTabIn(back)
	}
}

// focusInput tells the window at once that the focus went to or left a
// text input, as a menu closing gives it back: keys typed before the next
// frame then reach the input method, which the frame would tell only as
// it ends.
func (e *engine) focusInput() {
	if e.inFrame || e.closed || e.closing || e.host == nil || e.textInput == e.focused {
		return
	}
	e.updateTextInput()
}

// reveal scrolls the scroll containers around id to show it: of a text
// input taking the focus, its caret, as an editor as high as its lines
// shows the line it is on rather than its last.
func (e *engine) reveal(id nodeID) {
	r, pad := e.shownBox(id), float32(0)
	if e.focused == id {
		// Room for its focus ring, which reaches past its box.
		pad = e.ringReach(id)
	}
	if e.focused == id && e.inline != nil {
		if run := e.inline.focusedRun(id); run != 0 {
			r = e.shownBox(run)
		}
	}
	if x := e.ext[id]; x != nil && e.focused == id && e.n(id).flags&flagTextInput != 0 {
		if ed, ok := x.widget.(textEditor); ok {
			var st platform.TextInputState
			e.handle(func() { st = ed.inputState() })
			if c := st.Caret; st.Active && c.H > 0 {
				// An input scrolls itself to its caret as it paints: a caret
				// it has yet to scroll to shows at the edge of its text's box.
				in := r
				if lay := e.absRect(id); lay.W > 0 && lay.H > 0 {
					kx, ky := in.W/lay.W, in.H/lay.H
					l, t, rr, b := e.style(id).edges()
					in = Rect{in.X + l*kx, in.Y + t*ky, max(in.W-(l+rr)*kx, 0), max(in.H-(t+b)*ky, 0)}
				}
				r, pad = Rect{float32(c.X), float32(c.Y), max(float32(c.W), 1), float32(c.H)}, 0
				r.X = max(in.X, min(r.X, in.X+in.W-r.W))
				r.Y = max(in.Y, min(r.Y, in.Y+in.H-r.H))
			}
		}
	}
	e.revealRect(id, r, pad)
}

// revealRect scrolls the scroll containers around id to show r, in
// window DIPs, with pad DIPs around it where the container has room for
// them beside r.
func (e *engine) revealRect(id nodeID, r Rect, pad float32) {
	for p := e.n(id).parent; p != 0; p = e.n(p).parent {
		x := e.ext[p]
		if pa, ok := x.virtual().(placesAlone); ok && pa.placesAlone() {
			// A Placer's element does not scroll: those around it do.
			continue
		}
		if x == nil || x.scroll.virt == nil && x.scroll.contentH == 0 && x.scroll.contentW == 0 {
			continue
		}
		// r is where id shows, posed: the container too, whose poses (a
		// popup growing in, say) scale what it scrolls by.
		box, k := e.shownScroll(p)
		// The pad gives way to r, which shows whole when it fits.
		px := min(pad*k, max((box.W-r.W)/2, 0))
		py := min(pad*k, max((box.H-r.H)/2, 0))
		if x.scroll.virt != nil {
			// A virtual container scrolls itself; where the row lands is
			// known once it has placed its rows again.
			x.scroll.virt.reveal((r.Y-py-box.Y)/k, (r.H+2*py)/k)
			if s, ok := x.scroll.virt.(sideRevealer); ok {
				s.revealX((r.X-px-box.X)/k, (r.W+2*px)/k)
			}
			return
		}
		var dx, dy float32
		if sx, sy := e.style(p).scrolls(); sx || sy {
			if sy {
				dy = intoView(r.Y-py, r.H+2*py, box.Y, box.H, 0)
			}
			if sx {
				dx = intoView(r.X-px, r.W+2*px, box.X, box.W, 0)
			}
		} else if x.scroll.contentH > 0 {
			// What scrolls itself by its content, as a text area.
			dy = intoView(r.Y-py, r.H+2*py, box.Y, box.H, 0)
		}
		if e.snap != nil && x.scroll.snap != nil {
			// A container that snaps lines up the place of what comes
			// into view.
			ox, oy := x.scroll.scrollX, x.scroll.scrollY
			_, _, mx, my, _ := e.scrollLimits(p)
			tx, ty := max(0, min(ox+dx/k, mx)), max(0, min(oy+dy/k, my))
			if sx, sy, ok := e.snap.reveal(p, id, tx, ty, nil); ok {
				r.X -= (sx - ox) * k
				r.Y -= (sy - oy) * k
				continue
			}
		}
		if dx != 0 || dy != 0 {
			ox, oy := x.scroll.scrollX, x.scroll.scrollY
			e.scrollBy(p, dx/k, dy/k)
			r.X -= (x.scroll.scrollX - ox) * k
			r.Y -= (x.scroll.scrollY - oy) * k
		}
	}
}

// scroll scrolls what is at p by the wheel, the innermost scroll
// container that can scroll that way, and reports whether a handler or a
// scroll container took it, and sideways whether a handler took it or a
// container moved sideways: a page scrolls on in a browser where nothing
// took it, and a touchpad's swipe between pages goes back on macOS where
// nothing took it sideways.
func (e *engine) scroll(p Point, dx, dy float32, precise bool) (took, sideways bool) {
	// Handlers hear the wheel as it turned; Shift turns it sideways for
	// the scroll containers, which move only for what handlers leave.
	hdx, hdy := dx, dy
	if e.mods&Shift != 0 && dx == 0 {
		dx, dy = dy, 0
	}
	// What is disabled takes none of it; what is around it does.
	hit := e.aroundDisabled(e.deepHit(p))
	// From the innermost element out, the first handler to take it: one
	// leaving it passes it on to the handlers around it, as an editor
	// scrolls under what it shows over its text. The scroll containers
	// move only where no handler took it, so that a handler around one,
	// as a canvas zooming with Ctrl and the wheel, hears it first.
	for id := hit; id != 0; id = e.n(id).parent {
		if x := e.ext[id]; x != nil && x.scroll.onScroll != nil && x.scroll.virt == nil {
			took := false
			fn := x.scroll.onScroll
			e.handle(func() { took = fn(hdx, hdy) })
			if took {
				return true, true
			}
		}
	}
	for id := hit; id != 0; id = e.n(id).parent {
		if x := e.ext[id]; x != nil && x.scroll.onScroll != nil && x.scroll.virt != nil {
			// A list, which scrolls its rows itself.
			if x.scroll.snap != nil && !precise && e.snap.notch(id, 0, hdy) {
				// One that snaps, to the next place it rests at.
				e.tipsScrolled(id)
				return true, false
			}
			if w, ok := x.scroll.virt.(wheeler); ok && !x.scroll.appScroll && !precise && !e.reduceMotion {
				// A wheel's notches glide, as in a scroll container; a
				// touchpad's small moves already follow the fingers.
				if gx, gy := w.notch(hdx, hdy); gx != 0 || gy != 0 {
					e.tipsScrolled(id)
					e.wheelScroll(id, gx, gy)
					return true, gx != 0
				}
				if tx, ty := e.wheelTurning(id, dx, dy); tx != 0 || ty != 0 {
					e.tipsScrolled(id)
					e.wheelScroll(id, tx, ty)
					return true, tx != 0
				}
			} else {
				off, _, _ := x.scroll.virt.bar()
				took := false
				fn := x.scroll.onScroll
				e.handle(func() { took = fn(hdx, hdy) })
				if took {
					e.tipsScrolled(id)
					if x.scroll.snap != nil && precise {
						e.snap.scrolled(id)
					}
					now, _, _ := x.scroll.virt.bar()
					return true, now == off
				}
			}
		}
		st := e.style(id)
		sx, sy := st.scrolls()
		if !sx && !sy {
			continue
		}
		x := e.x(id)
		n := e.n(id)
		var tx, ty float32
		if !precise && !e.reduceMotion {
			tx, ty = e.wheelTurning(id, dx, dy)
		}
		can := sy && (dy > 0 && x.scroll.scrollY < x.scroll.contentH-n.h || dy < 0 && x.scroll.scrollY > 0 || ty != 0) ||
			sx && (dx > 0 && x.scroll.scrollX < x.scroll.contentW-n.w || dx < 0 && x.scroll.scrollX > 0 || tx != 0)
		if can {
			e.tipsScrolled(id)
			if !sx {
				dx = 0
			}
			if !sy {
				dy = 0
			}
			if !precise && e.snap != nil && e.snap.notch(id, dx, dy) {
				// To the next place it rests at.
				return true, dx != 0
			}
			if !precise && !e.reduceMotion {
				// A wheel's notches glide, as browsers scroll them; a
				// touchpad's small moves already follow the fingers.
				e.wheelScroll(id, dx, dy)
				return true, dx != 0
			}
			ox := x.scroll.scrollX
			e.scrollBy(id, dx, dy)
			if e.snap != nil {
				e.snap.scrolled(id)
			}
			e.rehover()
			return true, x.scroll.scrollX != ox
		}
	}
	return false, false
}

// tipsScrolled tells the tooltips that the wheel or a touchpad scrolls
// container id.
func (e *engine) tipsScrolled(id nodeID) {
	if e.tips != nil {
		e.tips.scrolled(id)
	}
}

// hitAny returns the innermost node at p that shows there, whatever it
// takes; inert, those of inert elements too (inertRoots), as the
// inspector picks them.
func (e *engine) hitAny(id nodeID, p Point, ox, oy float32, inert bool) nodeID {
	n := e.n(id)
	if n.flags&(flagHidden|flagRemoved|flagExiting) != 0 || !inert && len(e.inertRoots) > 0 && slices.Contains(e.inertRoots, id) {
		return 0
	}
	if x := e.ext[id]; x != nil && x.ignore {
		return 0
	}
	x, y := ox+n.x, oy+n.y
	group := n.kind == kindGroup
	if group {
		x, y = ox, oy
	} else {
		if len(e.stickies) > 0 && e.isSticky(id) {
			dx, dy := e.stickyShift(id)
			x, y = x+dx, y+dy
		}
		var shows bool
		if p, shows = e.unposeAt(id, Rect{x, y, n.w, n.h}, p); !shows {
			return 0
		}
		st := e.style(id)
		if st.Invisible {
			return 0
		}
		if st.ClipInset.IsSet() && insetHides(st, Rect{x, y, n.w, n.h}, p) {
			return 0 // what the clip hides shows what is under it
		}
		if cr, ok := e.visiblePart(id, Rect{x, y, n.w, n.h}); ok && !cr.Contains(p) {
			return 0
		}
	}
	in := group || e.holds(id, Rect{x, y, n.w, n.h}, p)
	if !in {
		// Outside its box, what is inside it may reach p, as hitIn finds
		// it, unless it clips it.
		if n.first == 0 || n.flags&(flagOverflows|flagPosed|flagMoving) == 0 {
			return 0
		}
		if st := e.style(id); st.clips() && !st.clipTo(Rect{x, y, n.w, n.h}).Contains(p) {
			return 0
		}
	}
	cx, cy := x, y
	if xe := e.ext[id]; xe != nil && !group {
		cx -= xe.scroll.scrollX + xe.scroll.overX
		cy -= xe.scroll.scrollY + xe.scroll.overY
	}
	if e.zUsed && !group && e.zOrdered(id) {
		base := e.zKids(id)
		for i := len(e.zBuf) - 1; i >= base; i-- {
			if h := e.hitAny(e.zBuf[i], p, cx, cy, inert); h != 0 {
				e.zBuf = e.zBuf[:base]
				return h
			}
		}
		e.zBuf = e.zBuf[:base]
	} else {
		for c := n.last; c != 0; c = e.n(c).prev {
			if h := e.hitAny(c, p, cx, cy, inert); h != 0 {
				return h
			}
		}
	}
	if group || !in || !e.takesAt(id, p, Rect{x, y, n.w, n.h}) {
		return 0
	}
	return id
}

// scrollBy scrolls a scroll container by (dx, dy), within its content.
func (e *engine) scrollBy(id nodeID, dx, dy float32) {
	x := e.x(id)
	if !e.inFrame {
		// The wheel, a finger or the keyboard takes over.
		e.stopScroll(id)
	}
	n := e.n(id)
	sx := max(min(x.scroll.scrollX+dx, x.scroll.contentW-n.w), 0)
	sy := max(min(x.scroll.scrollY+dy, x.scroll.contentH-n.h), 0)
	if sx == x.scroll.scrollX && sy == x.scroll.scrollY {
		return
	}
	sc := x.scrollOf()
	sc.scrollX, sc.scrollY = sx, sy
	e.moved++
	e.flashBars(id)
	// What it holds moves: it paints anew, and its children where they
	// now are, as Painter.node sees that they moved. Nothing inside it is
	// marked, which would cost as much as it holds.
	e.mark(id, dirtyPaint|dirtyAccess)
}

// pointerOf returns the device of a pointer event and how hard it
// presses: a device telling no pressure, as a mouse, presses 0.5 while
// down, as Pointer Events have it.
func pointerOf(ev *platform.SurfaceEvent, down bool) (PointerType, float32) {
	pr := float32(min(max(ev.Pressure, 0), 1))
	if pr == 0 && !ev.PressureKnown && down && ev.Kind != platform.PointerUp {
		pr = 0.5
	}
	return PointerType(ev.Pointer), pr
}

// takesAt reports whether id takes the pointer at p, in its box r, as
// its PassThrough and HitTest say (inputmore.go): only where its hit
// test reports true, nowhere passing through.
func (e *engine) takesAt(id nodeID, p Point, r Rect) bool {
	x := e.ext[id]
	if x == nil || x.more.in == nil {
		return true
	}
	return x.more.in.takes(p, r)
}
