package ui

import (
	"slices"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
)

// AutoFocus gives the element the keyboard focus as the frame that first
// shows it lays out, as the first field of a dialog, and scrolls the
// scroll containers around it to show it, unless options say
// PreventScroll. An element hidden or disabled then is left alone.
//
//	ui.Dialog(open, func(panel ui.Element) {
//		ui.TextInput(name).Label("Name").AutoFocus()
//	})
func (el Element) AutoFocus(options ...FocusOptions) Element {
	if len(options) > 1 {
		panic("ui: AutoFocus takes at most one FocusOptions")
	}
	if id := el.node(); id != 0 {
		e := el.c.e
		e.beforeLayout = append(e.beforeLayout, func() {
			if el.node() == 0 || !e.shown(id) || e.disabledIn(id, 0) || e.inert(id) {
				return
			}
			el.Focus(options...)
		})
		e.wake()
	}
	return el
}

// TabStop makes the element take the focus, and sets whether Tab and
// Shift+Tab stop at it, as they do at a Focusable element. One that is no
// tab stop is HTML's tabindex="-1": it takes the focus from a press, from
// Focus and AutoFocus, and from assistive technology, while Tab passes
// over it, on to what is inside it and after it: a container that takes
// the focus to hold its keys, as a card or a dialog's panel, without
// coming before its own controls.
//
//	ui.Column().TabStop(false).OnKey(cardKeys).Children(card)
func (el Element) TabStop(stop bool) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		e.n(id).flags |= flagFocusable
		e.hitDirty = true
		e.x(id).noTab = !stop
		if !stop {
			e.skipTab = e.skipsTab
		}
	}
	return el
}

// FocusGroup makes the elements inside the element that take the focus
// one stop of Tab, as the controls of a toolbar, a radio group or a tab
// list are: Tab moves the focus into the group, to the element of it that
// had it last, else the radio button or tab chosen, else the first (in a
// group of role RoleRadioGroup or RoleTabList, to the one Checked first;
// in a toolbar, never to the one chosen), and on out of it; the arrows
// that o names move it among them, round from the last to the first,
// and Home and End to the first and the last. Horizontal is Left and
// Right (which swap right to left), Vertical Up and Down,
// Horizontal|Vertical all four. An element inside that takes those keys
// itself, as a slider or a text input does, keeps them. Groups inside a
// group are part of it.
//
//	ui.Row().Role(ui.RoleToolbar).Label("Format").FocusGroup(ui.Horizontal).Children(func() {
//		ui.Button("Bold").OnClick(bold)
//		ui.Button("Italic").OnClick(italic)
//	})
func (el Element) FocusGroup(o Orientation) Element {
	if id := el.node(); id != 0 {
		e := el.c.e
		e.x(id).moreOf().group = o
		if e.groupKeys == nil {
			e.skipTab = e.skipsTab
			e.groupKeys = e.focusGroupKey
			e.focusMoved = append(e.focusMoved, func(_, to nodeID) {
				if g := e.focusGroupOf(to); g != 0 {
					e.x(g).moreOf().stop = to
				}
			})
		}
	}
	return el
}

// focusGroupOf returns the outermost focus group id is in, 0 for none.
func (e *engine) focusGroupOf(id nodeID) nodeID {
	g := nodeID(0)
	for p := id; p != 0; p = e.n(p).parent {
		if x := e.ext[p]; x != nil && x.more.group != 0 && p != id {
			g = p
		}
	}
	return g
}

// groupMembers returns the elements of the focus group g that take the
// focus, in tree order: those shown, enabled and not ignoring input.
func (e *engine) groupMembers(g nodeID) []nodeID {
	var items []nodeID
	var walk func(nodeID)
	walk = func(id nodeID) {
		n := e.n(id)
		if n.flags&(flagHidden|flagExiting|flagDisabled) != 0 || e.style(id).Invisible {
			return
		}
		if x := e.ext[id]; x != nil && x.ignore {
			return
		}
		if id != g && n.flags&(flagFocusable|flagTextInput) != 0 {
			items = append(items, id)
		}
		e.eachChildInOrder(id, walk)
	}
	walk(g)
	return items
}

// groupEntry returns the element of the focus group g Tab moves the focus
// to: in a radio group or a tab list, the one checked first; in a
// toolbar, the one that had it last or the first; in another group, the
// one that had it last, the radio button or tab chosen (not a check box
// or a toggle that is on), or the first. One Tab does not stop at
// (TabStop(false)) is never it.
func (e *engine) groupEntry(g nodeID) nodeID {
	members := e.groupMembers(g)
	members = slices.DeleteFunc(members, func(id nodeID) bool { return e.ext[id] != nil && e.ext[id].noTab })
	if len(members) == 0 {
		return 0
	}
	x := e.ext[g]
	chooses := x.role == platform.RoleRadioGroup || x.role == platform.RoleTabList
	checked := nodeID(0)
	for _, m := range members {
		if e.n(m).state&stateChecked != 0 && (chooses || e.chosen(m)) {
			checked = m
			break
		}
	}
	if x.more.stop != 0 && slices.Contains(members, x.more.stop) && (checked == 0 || !chooses) {
		return x.more.stop
	}
	if checked != 0 && x.role != platform.RoleToolbar {
		return checked
	}
	return members[0]
}

// chosen reports whether id is a radio button or a tab, whose being
// checked makes it where Tab enters its group.
func (e *engine) chosen(id nodeID) bool {
	x := e.ext[id]
	return x != nil && (x.role == platform.RoleRadio || x.role == platform.RoleTab)
}

// focusGroupKey moves the focus among the elements of the focused one's
// group with an arrow, Home or End, and reports whether it did.
func (e *engine) focusGroupKey(k KeyEvent) bool {
	g := e.focusGroupOf(e.focused)
	if g == 0 || k.Mods != 0 {
		return false
	}
	o := e.ext[g].more.group
	members := e.groupMembers(g)
	at := slices.Index(members, e.focused)
	n := len(members)
	if at < 0 || n == 0 {
		return false
	}
	to := -1
	switch key := e.lineKey(g, k.Key); {
	case key == KeyRight && o&Horizontal != 0, key == KeyDown && o&Vertical != 0:
		to = (at + 1) % n
	case key == KeyLeft && o&Horizontal != 0, key == KeyUp && o&Vertical != 0:
		to = (at - 1 + n) % n
	case key == KeyHome:
		to = 0
	case key == KeyEnd:
		to = n - 1
	default:
		return false
	}
	target := members[to]
	targetGen := e.n(target).gen
	e.setFocus(target, true)
	if e.focused == target && e.alive(target, targetGen) {
		e.reveal(target)
	}
	return true
}

// FocusBind binds which of a set of elements has the focus to a signal:
// each element bound to it is bound with its own value, and the element
// whose value the signal holds takes the focus, as soon as it shows if it
// does not yet, while the focus moving into one of them (a press, Tab)
// sets the signal to its value, and out of all of them to the zero
// value. Setting the zero value takes the focus away from them. The
// signal holds the focus wanted: one set to an element not shown waits
// for it. The elements take the focus (Focusable); give each its own
// value.
//
//	type field int
//	const (
//		none field = iota
//		name
//		email
//	)
//	focus := ui.NewSignal(name)
//	ui.TextInput(app.name).Label("Name").FocusBind(focus, name)
//	ui.TextInput(app.email).Label("Email").FocusBind(focus, email)
//	ui.Button("Next").OnClick(func() { focus.Set(email) })
func (el Element) FocusBind[T comparable](sig *Signal[T], value T) Element {
	id := el.node()
	if id == 0 || sig == nil {
		return el
	}
	e := el.c.e
	e.n(id).flags |= flagFocusable
	e.hitDirty = true
	b := focusBindingOf(e, sig)
	for _, m := range b.members {
		// One a Dynamic making its elements anew replaces is still bound
		// until the run went through: this element takes its place.
		if m.value == value && m.el.node() != 0 && !e.replaced(m.el.node()) {
			panic("ui: FocusBind value bound twice to one signal")
		}
	}
	b.members = append(b.members, focusMember[T]{value, el})
	reactive.OnCleanup(func() {
		b.members = slices.DeleteFunc(b.members, func(m focusMember[T]) bool { return m.el == el })
		if len(b.members) == 0 {
			// The last of its elements went: the signal, which holds the
			// focus wanted, binds the next ones anew. Unless a request
			// waits for its element, a value that was this element's was
			// where the focus was, which none of them has now: it is the
			// zero value. Another value is a target the handler that
			// took the element away just set, for elements to come.
			b.owner.Dispose()
			delete(e.more().focusBinds, sig)
			var zero T
			if !b.pending && value != zero && sig.Peek() == value {
				e.handle(func() {
					if sig.Peek() == value {
						sig.Set(zero)
					}
				})
			}
		}
	})
	if b.pending {
		b.request()
	}
	return el
}

// focusBinding follows a signal FocusBind binds the focus to, while
// elements are bound to it.
type focusBinding[T comparable] struct {
	e   *engine
	sig *Signal[T]
	// owner owns the watch of the signal: the window's, not that of the
	// first element bound, which may go before the others.
	owner   *reactive.Owner
	members []focusMember[T]
	// pending says the signal holds a value whose element did not take
	// the focus yet, as it does not show; setting says the binding sets
	// the signal, which then asks nothing.
	pending, setting bool
}

type focusMember[T comparable] struct {
	value T
	el    Element
}

// focusBinder is a focusBinding of any type, as the window tells them
// of the focus moving and of frames.
type focusBinder interface {
	moved(to nodeID)
	retry()
}

// focusBindingOf returns the binding of sig in the window, made with its
// watch on first use.
func focusBindingOf[T comparable](e *engine, sig *Signal[T]) *focusBinding[T] {
	st := e.more()
	if b, ok := st.focusBinds[sig].(*focusBinding[T]); ok {
		return b
	}
	b := &focusBinding[T]{e: e, sig: sig}
	if st.focusBinds == nil {
		st.focusBinds = map[any]any{}
		// Once for the window: the bindings there are at the time.
		e.focusMoved = append(e.focusMoved, func(_, to nodeID) {
			for _, b := range st.focusBinds {
				b.(focusBinder).moved(to)
			}
		})
		// One waiting for its element to show tries again after the frames.
		e.afterFrame(func() {
			for _, b := range st.focusBinds {
				b.(focusBinder).retry()
			}
		})
	}
	st.focusBinds[sig] = b
	e.owner.Run(func() { b.owner = reactive.NewOwner() })
	var zero T
	b.owner.Run(func() { b.watch(zero) })
	return b
}

// watch follows the signal: the element of its value takes the focus.
func (b *focusBinding[T]) watch(zero T) {
	e := b.e
	reactive.NewWatch(b.sig.Get, func(v, _ T) {
		if b.setting {
			return
		}
		b.pending = v != zero
		if v == zero {
			if b.memberOf(e.focused) != nil {
				e.setFocus(0, false)
			}
			return
		}
		b.request()
	}, func(a, c T) bool { return a == c })
}

// retry asks again for the focus a request waits with.
func (b *focusBinding[T]) retry() {
	if b.pending {
		b.request()
	}
}

// memberOf returns the member whose element is id or holds it.
func (b *focusBinding[T]) memberOf(id nodeID) *focusMember[T] {
	for ; id != 0; id = b.e.n(id).parent {
		for i := range b.members {
			if b.members[i].el.node() == id {
				return &b.members[i]
			}
		}
	}
	return nil
}

// request gives the focus to the element of the value the signal holds,
// once it shows and takes it.
func (b *focusBinding[T]) request() {
	e := b.e
	want := b.sig.Peek()
	for _, m := range b.members {
		if m.value != want || e.replaced(m.el.node()) {
			continue
		}
		id := m.el.node()
		if id == 0 || !e.shown(id) || e.disabledIn(id, 0) || e.inert(id) {
			return
		}
		b.pending = false
		if !e.within(e.focused, id) {
			m.el.Focus()
		}
		return
	}
}

// moved sets the signal to the value of the element the focus moved
// into, the zero value outside them, unless a request waits.
func (b *focusBinding[T]) moved(to nodeID) {
	if b.pending {
		return
	}
	var v T
	if m := b.memberOf(to); m != nil {
		v = m.value
	}
	if v == b.sig.Peek() {
		return
	}
	b.setting = true
	b.e.handle(func() { b.sig.Set(v) })
	b.setting = false
}

// OnFocusLeave runs fn as the keyboard focus leaves the element: it was
// on the element or inside it, and moves outside it, or nowhere, as the
// window loses the keyboard. That is the web's focusout whose
// relatedTarget the element does not contain. The overlays attached to
// the element and to those inside it (Popover, AttachTo, menus), as a
// combobox's list or a button's popover, count as inside it, as does the
// element an overlay made inside it is attached to: a combobox closes as
// the focus leaves its field, not as it moves into its list.
//
//	ui.TextInput(query).OnFocusLeave(func() { open.Set(false) })
func (el Element) OnFocusLeave(fn func()) Element {
	id := el.node()
	if id == 0 {
		return el
	}
	e := el.c.e
	e.inputOf(id).onLeave = fn
	st := e.more()
	if !st.leaveWatched {
		st.leaveWatched = true
		e.focusMoved = append(e.focusMoved, func(from, to nodeID) {
			if !e.unfocused && st.leaving > 0 {
				// A window without the keyboard told its leaving as it lost it.
				e.focusLeft(from, to)
			}
		})
		e.watch(func(ev *platform.SurfaceEvent) {
			if ev.Kind == platform.SurfaceBlur && !e.unfocused && st.leaving > 0 {
				e.focusLeft(e.focused, 0)
			}
		})
	}
	st.leaving++
	reactive.OnCleanup(func() { st.leaving-- })
	return el
}

// focusLeft runs the OnFocusLeave handlers of the elements the focus
// left, moving from from to to.
func (e *engine) focusLeft(from, to nodeID) {
	if from == 0 || from == to {
		return
	}
	var left []func()
	e.overAnchors(from, func(a nodeID) {
		if x := e.inputExtOf(a); x != nil && x.onLeave != nil && !e.leadsTo(to, a) {
			left = append(left, x.onLeave)
		}
	})
	for _, fn := range left {
		e.handle(fn)
	}
}

// overAnchors calls fn with id and the elements around it, an overlay's
// elements going on to its anchor: a popover is where its anchor is.
func (e *engine) overAnchors(id nodeID, fn func(nodeID)) {
	for range 1000 { // against cycles of anchors
		if id == 0 || e.n(id).flags&flagRemoved != 0 {
			return
		}
		fn(id)
		next := e.n(id).parent
		if next == 0 {
			next = e.anchorOf(id)
		}
		id = next
	}
}

// anchorOf returns the element the layer whose root is id is attached
// to, 0 for none.
func (e *engine) anchorOf(root nodeID) nodeID {
	for _, l := range e.layers {
		if l.root == root && l.anchor != 0 && e.alive(l.anchor, l.anchorGen) {
			return l.anchor
		}
	}
	return 0
}

// focusOwned reports whether the keyboard focus is on id, inside it, or
// in a menu or popover opened from it or from an element inside it: a
// list keeps its accent while a menu opened from a row has the keys, as
// the platforms' lists do. A modal layer, as a dialog, takes the keys
// from it.
func (e *engine) focusOwned(id nodeID) bool {
	at := e.focused
	for range 1000 { // against cycles of anchors
		if at == 0 || e.n(at).flags&flagRemoved != 0 {
			return false
		}
		if at == id {
			return true
		}
		next := e.n(at).parent
		if next == 0 {
			for _, l := range e.layers {
				if l.root != at {
					continue
				}
				if l.flags&layerModal != 0 {
					return false
				}
				switch {
				case l.anchor != 0 && e.alive(l.anchor, l.anchorGen):
					next = l.anchor
				case l.from != 0 && e.alive(l.from, l.fromGen):
					next = l.from
				}
				break
			}
		}
		at = next
	}
	return false
}

// followFocusOwned tells fn whether the focus is id's (focusOwned) as it
// moves, for as long as the component calling it lasts.
func (e *engine) followFocusOwned(id nodeID, fn func(bool)) {
	st := e.more()
	if st.owners == nil {
		st.owners = map[nodeID]func(bool){}
		e.focusMoved = append(e.focusMoved, func(_, _ nodeID) {
			for id, fn := range st.owners {
				on := e.focusOwned(id)
				e.handle(func() { fn(on) })
			}
		})
	}
	st.owners[id] = fn
	reactive.OnCleanup(func() { delete(st.owners, id) })
}

// leadsTo reports whether id is target, inside it, or in an overlay
// attached to it or to an element inside it.
func (e *engine) leadsTo(id, target nodeID) bool {
	found := false
	e.overAnchors(id, func(a nodeID) {
		if a == target {
			found = true
		}
	})
	return found
}

// FocusTakesText reports whether the element with the keyboard focus
// takes text, typed or composed: a text input or a text area, or an
// editor of rich text or code, that is not read only. Shortcuts and
// OnShortcut of keys that type step aside while it is true; it is the
// guard of other handlers of such keys, as the web's (isContentEditable,
// an input or a textarea): a list's OnKey picking the row a letter
// starts leaves the letter to the filter field inside it.
//
//	list.OnKey(func(k ui.KeyEvent) bool {
//		return !ui.Current().FocusTakesText() && typeAhead(k)
//	})
//
// It is false while the window does not have the keyboard.
func (c *Context) FocusTakesText() bool {
	e := c.e
	if e.unfocused || e.focused == 0 || e.disabledIn(e.focused, 0) {
		return false
	}
	ed := e.editor()
	if ed == nil {
		return false
	}
	if t, ok := ed.(*textEdit); ok && t.readOnly {
		return false
	}
	active := false
	e.handle(func() { active = ed.inputState().Active })
	return active
}

// FocusSelectsText reports whether the element with the keyboard focus is
// text the user can select but not edit: a Selectable text or container,
// or a text input or an editor that is read only. A press on it leaves the
// focus there, and Copy and Select All are its own: an app that moves the
// focus after a click, as to the control nearest to it, leaves it where
// this is true. Unlike FocusTakesText, it does not ask whether the window
// has the keyboard.
func (c *Context) FocusSelectsText() bool {
	e := c.e
	if e.focused == 0 || e.disabledIn(e.focused, 0) {
		return false
	}
	if e.scopeOfText(e.focused) != nil {
		return true // a text of a Selectable container
	}
	switch cm := e.commanderOf(e.focused).(type) {
	case *selScope:
		return cm.made && !cm.off
	case *textNode:
		return cm.selectable
	case *textEdit:
		return cm.readOnly
	case TextInputOptions:
		return cm.ReadOnly()
	}
	return false
}

// FocusInOverlay reports whether the element with the keyboard focus is in
// an open overlay: a menu, a popover or a dialog, which gives the focus
// back as it closes. An app that moves the focus after a click, as to the
// control nearest to it, leaves it where this is true: the click may have
// opened what has it.
func (c *Context) FocusInOverlay() bool {
	return c.e.focused != 0 && c.e.layerIndex(c.e.focused) >= 0
}
