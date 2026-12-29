package ui

import (
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// toggleLooks are the looks of toggles, radio buttons and check box
// groups, under the app's, made as the first is.
type toggleLooks struct {
	toggle, toggleBase, radio, radioBase, dot, dotOn, group, checks style.Attr
}

var toggleLooksMade *toggleLooks

func toggleLooksOf() *toggleLooks {
	return looks(&toggleLooksMade, func() *toggleLooks {
		return &toggleLooks{
			toggle: style.Of(buttonStyle.get(),
				style.NoShrink(true), style.NoWrap(true),
				style.Checked(style.Background(style.Palette.SurfacePressed))),
			toggleBase: style.Of(style.Direction(style.Horizontal), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)),
			radioBase:  style.Of(style.Direction(style.Horizontal), style.Align(style.Center), style.NoShrink(true)),
			radio:      style.Of(style.Direction(style.Horizontal), style.Align(style.Center), style.NoShrink(true), style.Gap(8), style.Cursor(style.CursorDefault)),
			dot: style.Of(
				style.Width(16), style.Height(16), style.Radius(8), style.NoShrink(true),
				style.Background(style.Palette.Background), style.BorderWidth(1), style.BorderColor(style.Palette.BorderStrong),
				style.GroupHover(style.BorderColor(style.Palette.Accent)),
			),
			dotOn:  style.Of(style.Background(style.Palette.Accent), style.BorderColor(style.Transparent), style.GroupHover(style.BorderColor(style.Transparent))),
			group:  style.Of(style.Gap(8), style.NoShrink(true)),
			checks: style.Of(style.Gap(8), style.Padding(0, 0, 0, 24)),
		}
	})
}

// ToggleBase returns a toggle button without a look: a row that turns on
// over when clicked, or with Space or Enter while it has the focus, and
// that assistive technology sees as a toggle button, pressed while on
// holds true. Toggle is ToggleBase with the theme's look; give it
// children and style attributes of your own.
func ToggleBase(on *Signal[bool]) Element {
	return toggleBase(cur(), on)
}

func toggleBase(c *Context, on *Signal[bool]) Element {
	el := c.add(kindBox).baseStyle(toggleLooksOf().toggleBase).Focusable().Role(RoleToggleButton).Checked(on)
	e, id := c.e, el.id
	el.OnClick(func() { setByUser(e, id, on, !on.Peek()) })
	return el
}

// Toggle returns a button that stays pressed while on holds true, as Bold
// in an editor's toolbar: a click presses it or lets it go, as do Space
// and Enter while it has the focus. Give it other content, such as an
// icon, with Children and an empty label, and name it with Label:
//
//	ui.Toggle(app.bold, "").Label("Bold").Children(func() { ui.Icon(boldIcon) })
//
// It shows its Checked style while pressed.
func Toggle(on *Signal[bool], label string) Element {
	c := cur()
	el := toggleBase(c, on).baseStyle(toggleLooksOf().toggle)
	if label != "" {
		el.Label(label).Children(func() { Text(label) })
	}
	return el
}

// ToggleGroup returns a row of the toggles and buttons that fn makes,
// drawn joined as the segments of one control, as Bold, Italic and
// Underline. They are one stop of Tab, among which the arrows move the
// focus, round, and Home and End to the first and the last; Tab comes
// back to the one it left. Name the group with Label.
//
//	ui.ToggleGroup(func() {
//		ui.Toggle(app.bold, "B").Label("Bold")
//		ui.Toggle(app.italic, "I").Label("Italic")
//	}).Label("Style")
//
// FillEqually stretches it across its parent, its members sharing the
// width equally, as a Segmented's.
func ToggleGroup(fn func()) *ChoiceElement {
	c := cur()
	e := c.e
	cl := choiceLooksOf()
	el := c.add(kindBox).baseStyle(cl.segmented).Role(RoleGroup)
	id := el.id
	el.Children(fn)
	// The toggles and buttons fn made take the look of segments, but
	// for those the app styled, those hidden too, which may show later.
	tl := toggleLooksOf()
	toggle, button := e.styles.styleID(tl.toggle), e.styles.styleID(buttonStyle.get())
	segment := e.styles.styleID(cl.segment)
	e.eachIn(id, func(n nodeID) {
		nd := e.n(n)
		if n == id || nd.base != toggle && nd.base != button {
			return
		}
		// Segments, to assistive technology too, as AppKit's subrole
		// AXSegment says.
		e.x(n).states |= platform.AccessSegment
		if nd.app == 0 {
			e.setBase(n, segment)
		}
	})
	ch := &ChoiceElement{Element: el}
	for _, m := range e.roveIn(id, roveStop) {
		ch.items = append(ch.items, Element{c: c, id: m, gen: e.n(m).gen})
	}
	el.OnKey(func(k KeyEvent) bool { return e.groupKey(id, k, false) })
	return ch
}

// roveKind says how a group is one stop of Tab (roveIn): not at all, at
// the member it stops at last, or at its radio button chosen.
type roveKind uint8

const (
	roveNone roveKind = iota
	roveStop
	roveChosen
)

// roveIn makes the members of the group id one stop of Tab, the first
// the one Tab stops at until rove moves it. Its members are the elements
// inside it that take the focus (a radio group's, its radio buttons
// alone), those that come later too, and those disabled or hidden, which
// may take it later; it returns those there as it is made.
func (e *engine) roveIn(id nodeID, how roveKind) []nodeID {
	e.skipTab = e.skipsTab
	e.x(id).moreOf().rove = how
	var members []nodeID
	e.eachIn(id, func(n nodeID) {
		if n != id && e.n(n).flags&(flagFocusable|flagTextInput) != 0 {
			members = append(members, n)
		}
	})
	return members
}

// roveOf returns the outermost group inside which id is one stop of Tab
// with the others (roveIn), 0 for none.
func (e *engine) roveOf(id nodeID) nodeID {
	g := nodeID(0)
	for p := e.n(id).parent; p != 0; p = e.n(p).parent {
		if x := e.ext[p]; x != nil && x.more.rove != roveNone && (x.more.rove != roveChosen || e.isRadio(id)) {
			g = p
		}
	}
	return g
}

// isRadio reports whether id is a radio button, a Radio, a RadioBase or
// an element of its role: a member of the radio group around it, as
// another control there is not.
func (e *engine) isRadio(id nodeID) bool {
	x := e.ext[id]
	if x == nil {
		return false
	}
	_, ok := x.widget.(radioOn)
	return ok || x.role == RoleRadio
}

// rove makes at the member of the group id that Tab stops at.
func (e *engine) rove(id, at nodeID) { e.x(id).moreOf().stop = at }

// groupKey moves the focus among the members of the group id as the
// arrows ask, round, and Home and End to the ends; choose clicks the
// member it moves to, as a radio group chooses. It reports whether it
// took the key.
func (e *engine) groupKey(id nodeID, k KeyEvent, choose bool) bool {
	if k.Mods != 0 {
		return false
	}
	items := e.roving(id)
	at := -1
	for i, n := range items {
		if e.within(e.focused, n) {
			at = i
		}
	}
	if at < 0 {
		return false
	}
	n := len(items)
	var to int
	switch key := e.lineKey(id, k.Key); key {
	case KeyRight, KeyDown, KeyLeft, KeyUp:
		by := 1
		if key == KeyLeft || key == KeyUp {
			by = -1
		}
		to = at + by
		if to < 0 || to >= n {
			if e.inToolbar(id) {
				// Past its ends, a group in a toolbar leaves the arrows
				// to it.
				return false
			}
			to = (to + n) % n
		}
	case KeyHome:
		to = 0
	case KeyEnd:
		to = n - 1
	default:
		return false
	}
	e.setFocus(items[to], true)
	e.reveal(items[to])
	if choose {
		e.activate(items[to])
	} else {
		e.rove(id, items[to])
	}
	return true
}

// inToolbar reports whether id is inside a Toolbar.
func (e *engine) inToolbar(id nodeID) bool {
	for a := e.n(id).parent; a != 0; a = e.n(a).parent {
		if x := e.ext[a]; x != nil && x.role == RoleToolbar {
			return true
		}
	}
	return false
}

// radioOn is the widget of a radio button: whether it is the one chosen.
type radioOn struct{ on *Memo[bool] }

// RadioBase returns a radio button without a look: a row that chooses
// value into selected when clicked, or with Space or Enter while it has
// the focus, and that assistive technology sees as a radio button, on
// while selected holds value. Radio is RadioBase with the theme's look;
// give it children and style attributes of your own, whose s.Checked shows
// while it is on.
func RadioBase[T comparable](selected *Signal[T], value T) Element {
	el, _ := radioBase(cur(), selected, value)
	return el
}

func radioBase[T comparable](c *Context, selected *Signal[T], value T) (Element, *Memo[bool]) {
	on := NewMemo(func() bool { return selected.Get() == value })
	el := c.add(kindBox).baseStyle(toggleLooksOf().radioBase).Focusable().Role(RoleRadio).Checked(on)
	e, id := c.e, el.id
	el.OnClick(func() { setByUser(e, id, selected, value) })
	c.e.x(el.id).widget = radioOn{on}
	return el, on
}

// Radio returns a radio button that chooses value into selected, with a
// label. Put the choices in a RadioGroup, which makes them one stop of
// Tab that the arrows choose among.
func Radio[T comparable](selected *Signal[T], value T, label string) Element {
	c := cur()
	l := toggleLooksOf()
	el, on := radioBase(c, selected, value)
	// The dot lights up as the pointer comes over the radio button, its
	// label too, and rings its focus.
	el.baseStyle(l.radio).Group().FocusRing(false)
	id := el.id
	el.Children(func() {
		dot := c.add(kindBox).baseStyle(l.dot)
		dot.Style(style.Dynamic(func() style.Attr {
			if on.Get() {
				return l.dotOn
			}
			return style.Attr{}
		}))
		// The dot inside, drawn as the style changes repaint it.
		dot.Draw(func(p *Painter, r Rect) {
			if on.Peek() {
				const d = 6
				p.Fill(Rect{r.X + (r.W-d)/2, r.Y + (r.H-d)/2, d, d}, style.Palette.AccentText, d/2)
			}
			p.partRing(id, r, 8)
		})
		Effect(func() { el.FocusVisible(); dot.Repaint() })
		if label != "" {
			// The radio button's baseline is its label's.
			c.e.x(Text(label).id).baseline = true
		}
	})
	if label != "" {
		el.Label(label)
	}
	return el
}

// RadioGroup returns a column of the radio buttons that fn makes (Radio,
// RadioBase), which are one stop of Tab: Tab goes to the one chosen, or
// the first while none is, and the arrows choose among them, round, as
// do Home and End. Another control among them, as a button beside a
// choice, is a stop of Tab of its own, which the arrows pass over; a
// choice of your own that is no RadioBase needs Role(RoleRadio).
// Assistive technology sees a radio group; name it with Label. Make it a
// row with s.Direction(s.Horizontal).
//
//	size := ui.NewSignal("Medium")
//	ui.RadioGroup(func() {
//		for _, s := range []string{"Small", "Medium", "Large"} {
//			ui.Radio(size, s, s)
//		}
//	}).Label("Size")
func RadioGroup(fn func()) Element {
	c := cur()
	e := c.e
	el := c.add(kindBox).baseStyle(toggleLooksOf().group).Role(RoleRadioGroup).control()
	id := el.id
	el.Children(fn)
	// Tab stops at the one chosen, among the radio buttons there as Tab
	// comes, those a For or a Show makes later too.
	e.roveIn(id, roveChosen)
	el.OnKey(func(k KeyEvent) bool { return e.groupKey(id, k, true) })
	return el
}

// CheckboxGroup returns a check box over the check boxes that fn makes,
// indented below it, as a list of permissions: it is checked while they
// all are and mixed while some are, and a click, or Space while it has
// the focus, checks them all, or none while they all are. Assistive
// technology sees a check box, mixed while some are checked, named
// label, over a group of the others.
//
//	ui.CheckboxGroup("Notifications", func() {
//		ui.Checkbox(app.mail, "Mail")
//		ui.Checkbox(app.calendar, "Calendar")
//	})
func CheckboxGroup(label string, fn func()) Element {
	c := cur()
	e := c.e
	l := toggleLooksOf()
	g := c.add(kindBox).baseStyle(l.group)
	g.Children(func() {
		head := c.add(kindBox).baseStyle(style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(8), style.Cursor(style.CursorDefault)).
			Focusable().Role(RoleCheckBox).control().Label(label).Group().FocusRing(false)
		var box Element
		head.Children(func() {
			box = c.add(kindBox).baseStyle(checkBoxStyle.get())
			Text(label)
		})
		list := c.add(kindBox).baseStyle(l.checks).Role(RoleGroup).Label(label)
		// The check boxes in it tell it as they come and go, those a For
		// or a Show makes later too (checkboxMade).
		cg := &checkGroup{list: list, members: reactive.NewSignal(0).OwnedWrite()}
		e.x(list.id).widget = cg
		if checkboxMade == nil {
			checkboxMade = (*engine).checkboxJoined
		}
		list.Children(fn)
		boxes := func() []*Signal[bool] {
			var boxes []*Signal[bool]
			e.eachShown(list.id, func(n nodeID) {
				if x := e.ext[n]; x != nil && x.role == RoleCheckBox {
					if b, ok := x.widget.(*Signal[bool]); ok {
						boxes = append(boxes, b)
					}
				}
			})
			return boxes
		}
		// 0 none checked, 1 all, 2 some.
		state := NewMemo(func() int {
			cg.members.Get()
			boxes := boxes()
			on := 0
			for _, b := range boxes {
				if b.Get() {
					on++
				}
			}
			switch {
			case on == 0:
				return 0
			case on == len(boxes):
				return 1
			}
			return 2
		})
		head.Checked(func() bool { return state.Get() == 1 })
		box.Style(style.Dynamic(func() style.Attr {
			if state.Get() != 0 {
				return checkedBoxStyle.get()
			}
			return style.Attr{}
		}))
		hid := head.id
		box.Draw(func(p *Painter, r Rect) {
			if s := state.Peek(); s != 0 {
				paintCheck(p, r, s == 2)
			}
			p.partRing(hid, r, 4)
		})
		Effect(func() { head.FocusVisible(); box.Repaint() })
		e.x(hid).accOf().access = func(n *platform.AccessNode) {
			if state.Peek() == 2 {
				n.States |= platform.AccessMixed
			}
		}
		Watch(state.Get, func(_, _ int) {
			box.Repaint()
			e.mark(hid, dirtyAccess)
		})
		head.OnClick(func() {
			all := state.Peek() != 1
			changed := false
			for _, b := range boxes() {
				changed = changed || b.Peek() != all
				b.Set(all)
			}
			if changed {
				// The group's OnChange; its boxes' run for their own
				// clicks.
				e.userChanged(g.id)
			}
		})
	})
	return g
}

// checkGroup is the list of a CheckboxGroup: members wakes its state as
// check boxes join it and leave.
type checkGroup struct {
	list    Element
	members *reactive.Signal[int]
}

func (g *checkGroup) moved() {
	if g.list.node() == 0 {
		return
	}
	g.members.Set(g.members.Peek() + 1)
}

// checkboxMade hears a Checkbox made, set by the first CheckboxGroup, so
// that apps without one link none of it.
var checkboxMade func(e *engine, id nodeID)

// checkboxJoined tells the CheckboxGroups the check box id is in, each
// of those nested too, which all check it, that it came, and again as it
// goes.
func (e *engine) checkboxJoined(id nodeID) {
	for p := e.n(id).parent; p != 0; p = e.n(p).parent {
		if x := e.ext[p]; x != nil {
			if g, ok := x.widget.(*checkGroup); ok {
				g.moved()
				OnCleanup(g.moved)
			}
		}
	}
}
