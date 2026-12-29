package ui

import "github.com/egoist/mygo/style"

// ComboboxParts are the parts of a combobox without a look (ComboboxBase).
// Build the options for its Input with either Popup or Inline and Item.
type ComboboxParts struct {
	// Input is the text input, whose text the options follow: style it,
	// and name it with Label.
	Input *TextInputElement
	c     *Context
	e     *engine
	text  *Signal[string]
	open  *Signal[bool]
	typed *Signal[bool]
	// hi is the option highlighted, 0 for none, and sel what the options
	// read it through, so that moving it runs two of their bindings.
	hi  *Signal[nodeID]
	sel *Selector[nodeID]
	// items are the options showing, and the value each chooses; count
	// is how many, and changes counts their coming and going, for the
	// highlight to follow them: as many others as went may come at once.
	items   map[nodeID]string
	count   *Signal[int]
	changes *Signal[int]
	// empties counts the Empty rows the panel makes, which it shows
	// without options.
	empties *Signal[int]
	// virt, when set, is a virtualized option list inside the panel
	// (ComboboxParts.Items).
	virt comboVirtual
	// first highlights the first option as the user types, for Enter to
	// choose (Combobox's); start is where the highlight goes as the
	// options next show: 1 the first, -1 the last, 0 none.
	first  bool
	inline *Signal[bool]
	start  int
	l      layer
	panel  nodeID
	// rest is where the pointer was as the options showed, or as a key or
	// what was typed last moved the highlight: it moves the highlight once
	// it moves from there, rather than as the options scroll or change
	// under it.
	rest stillPointer
	// seen is the text already handled by the watcher, setText or Close.
	seen string
	// For the widgets built on it: chose runs as an option is chosen, in
	// place of setting the text to it; has reports whether there are
	// options to show, which the panel shows only then; current is the
	// value whose option is highlighted as they show for a click or Down;
	// left runs as the input loses the focus; selectAll selects the text
	// as a click shows the options, for typing to replace.
	chose     func(v string)
	has       func() bool
	current   func() string
	left      func()
	selectAll bool
}

// ComboboxBase returns a combobox without a look: a text input editing
// text, whose popup of options, made with Popup and Item, shows below it
// as the user types in it, clicks it or presses Down. The input keeps the
// focus while the options show: what is typed highlights the first, Up
// and Down another, Enter or a click chooses it, which sets text to its
// value and runs its OnClick. Escape or losing focus closes the popup.
// Use Inline for options that stay in the layout, as in a search panel.
// An option completing only part of the text, as a query's
// key whose values follow, shows the options for what comes next with
// Suggest in its OnClick. While the options are closed, the input's
// OnTextKey hears Up and Down before they show them, as a search field
// going through its history.
//
//	cb := ui.ComboboxBase(query)
//	cb.Input.Label("Font").Style(fieldStyle)
//	cb.Popup(func(panel ui.Element) {
//		panel.Style(panelStyle)
//		ui.For(func() []string { return match(fonts, cb.Filter()) }, key, func(f string) {
//			cb.Item(f).Style(optionStyle).Children(func() { ui.Text(f) })
//		})
//	})
//
// The option highlighted is Checked, for its Checked style. Assistive
// technology sees a combo box, expanded while the options show, and a
// list box of options, and reads the option highlighted as the focus is
// on it (its active descendant), as ARIA's combobox pattern; tell it with
// AutoComplete when the options are those matching what was typed.
// Combobox, Autocomplete and TokenField are built on it.
func ComboboxBase(text *Signal[string]) *ComboboxParts {
	c := cur()
	cb := newCombobox(c, text, TextInputBase(text))
	cb.first = true
	cb.anchorTo(cb.Input.Element)
	return cb
}

// newCombobox makes a combobox of the input in, which edits text.
func newCombobox(c *Context, text *Signal[string], in *TextInputElement) *ComboboxParts {
	e := c.e
	cb := &ComboboxParts{
		Input: in, c: c, e: e, text: text,
		// Inline opens and closes the panel as it is built and removed.
		open: NewSignal(false).OwnedWrite(), typed: NewSignal(false).OwnedWrite(), inline: NewSignal(false).OwnedWrite(),
		// The box writes these as options are made and highlighted.
		hi: NewSignal[nodeID](0).OwnedWrite(), items: map[nodeID]string{}, count: NewSignal(0).OwnedWrite(),
		changes: NewSignal(0).OwnedWrite(), empties: NewSignal(0).OwnedWrite(),
	}
	cb.sel = NewSelector[nodeID](cb.hi)
	cb.l = layer{flags: layerOutside | layerEscape | layerKeepFocus, place: Placement{Offset: 4}, dismiss: cb.Close}
	in.Role(RoleComboBox)
	expands(in.Element, func() bool { return cb.shows() && !cb.blank() })
	id := in.id
	// Close can run between two writes in one handler. Compare with the
	// text it saw, even if the second write restores the previous value.
	cb.seen = text.Peek()
	WatchFunc(text.Get, func(v, _ string) {
		if v == cb.seen {
			return
		}
		cb.seen = v
		if e.focused != id || in.ed.readOnly {
			return
		}
		cb.start = 0
		if cb.first {
			cb.start = 1
		}
		cb.rest.hold(e.pointer)
		cb.typed.Set(true)
		if !cb.open.Peek() {
			cb.open.Set(true)
		} else {
			cb.highlight(cb.start)
		}
	}, nil)
	// The highlight follows the options as they come and go.
	Watch(cb.changes.Get, func(int, int) {
		if cb.start != 0 {
			cb.highlight(cb.start)
		} else if cb.virt != nil {
			cb.virt.syncHighlight()
		} else if h := cb.hi.Peek(); h != 0 {
			if _, ok := cb.items[h]; !ok {
				cb.hi.Set(0)
			}
		}
	})
	// Assistive technology reads the option highlighted, as the input's
	// active descendant.
	r := e.relOf(id)
	Effect(func() {
		h := cb.hi.Get()
		if e.n(id).flags&flagRemoved != 0 {
			return
		}
		r.active = Element{}
		if h != 0 {
			r.active = Element{c: c, id: h, gen: e.n(h).gen}
		}
		e.mark(id, dirtyAccess)
	})
	in.OnClick(func() {
		if !cb.open.Peek() && !in.ed.readOnly {
			cb.SetOpen(true)
			if cb.selectAll {
				in.ed.setSelection(0, in.ed.n())
			}
		}
	})
	in.OnFocus(func(on bool) {
		if !on {
			if !cb.inline.Peek() {
				cb.Close()
			}
			if cb.left != nil {
				cb.left()
			}
		}
	})
	in.ed.keys = cb.key
	return cb
}

// shows reports whether the options show: open, with options to show.
func (cb *ComboboxParts) shows() bool {
	return cb.open.Get() && (cb.has == nil || cb.has())
}

// blank reports whether the popup has nothing to show, neither options
// nor a row saying there are none (Empty): it hides, the options still
// made as the text changes.
func (cb *ComboboxParts) blank() bool {
	return !cb.inline.Get() && cb.has == nil && cb.count.Get() == 0 && cb.empties.Get() == 0
}

// anchorTo shows the options below el, at least as wide.
func (cb *ComboboxParts) anchorTo(el Element) { cb.l.anchor = el.id }

// Popup makes the options while they show: fn gets their panel, to
// style, and makes them with Item, as the text changes too (For,
// Dynamic). place places them, below the input by default, at least as
// wide as it.
func (cb *ComboboxParts) Popup(fn func(panel Element), place ...Placement) {
	if len(place) > 0 {
		cb.l.place = place[0]
	}
	cb.c.showLayer(cb.shows, &cb.l, func(panel Element) {
		panel.baseStyle(style.MinWidth(cb.e.n(cb.l.anchor).w)).Hidden(cb.blank)
		cb.fillPanel(panel, fn)
	})
}

// Inline builds the options in the current layout, as below a search
// field. Style the panel and fill it with Item and Empty as for Popup.
// The first available option is highlighted initially and after typing.
// Choosing an option or leaving the field keeps the panel in place.
// Escape is left to the enclosing dialog.
func (cb *ComboboxParts) Inline(fn func(panel Element)) Element {
	cb.inline.Set(true)
	cb.start = 1
	cb.open.Set(true)
	panel := here().add(kindBox).KeepFocus()
	panel.Children(func() { cb.fillPanel(panel, fn) })
	OnCleanup(func() {
		cb.inline.Set(false)
		cb.Close()
	})
	return panel
}

func (cb *ComboboxParts) fillPanel(panel Element, fn func(Element)) {
	cb.panel = panel.id
	cb.rest.hold(cb.e.pointer)
	cb.virt = nil
	panel.Role(RoleListBox).control()
	// The input controls the options, for assistive technology.
	if cb.Input.node() != 0 {
		cb.e.x(cb.Input.id).accOf().controls = []Element{panel}
		cb.e.mark(cb.Input.id, dirtyAccess)
	}
	fn(panel)
	cb.highlight(cb.start)
	if h := cb.hi.Peek(); h != 0 && !cb.inline.Peek() {
		cb.e.revealOpened(h)
	}
	OnCleanup(func() {
		cb.panel = 0
		cb.virt = nil
		cb.hi.Set(0)
		cb.syncCount()
		if cb.Input.node() != 0 {
			if in := cb.e.ext[cb.Input.id]; in != nil && in.acc != &emptyAcc {
				in.acc.controls = nil
			}
			cb.e.mark(cb.Input.id, dirtyAccess)
		}
	})
}

func (cb *ComboboxParts) syncCount() {
	n := len(cb.items)
	if cb.virt != nil {
		n += cb.virt.count()
	}
	cb.count.Set(n)
}

// Item returns an option choosing value, which the app styles and fills:
// Checked while it is highlighted, by the pointer moving onto it or by Up
// and Down. Choosing it, by a click or Enter, closes a popup, sets
// the text to value, and runs its OnClick.
func (cb *ComboboxParts) Item(value string) Element {
	c := here()
	e := cb.e
	el := c.add(kindBox).baseStyle(rowBase.get()).Role(RoleOption)
	id := el.id
	e.x(id).keepFocus = true
	cb.items[id] = value
	cb.syncCount()
	cb.changes.Set(cb.changes.Peek() + 1)
	OnCleanup(func() {
		delete(cb.items, id)
		cb.syncCount()
		cb.changes.Set(cb.changes.Peek() + 1)
	})
	el.Checked(func() bool { return cb.sel.Is(id) })
	el.OnHover(func(in bool) {
		if in && cb.rest.moved(e.pointer) && e.n(id).flags&flagDisabled == 0 {
			cb.start = 0
			cb.hi.Set(id)
		}
	})
	el.OnClick(func() {})
	e.x(id).moreOf().choose = func() { cb.choose(id) }
	return el
}

// Empty makes what the options' panel shows while it has no options, as
// a row saying that nothing matches. Call it in Popup or Inline.
// Assistive technology reads its text out as it shows, as the focus
// stays in the input.
//
//	cb.Empty(func() { ui.Text("No fonts match").Style(muted) })
func (cb *ComboboxParts) Empty(fn func()) {
	c := here()
	cb.empties.Set(cb.empties.Peek() + 1)
	OnCleanup(func() { cb.empties.Set(cb.empties.Peek() - 1) })
	Show(func() bool { return cb.count.Get() == 0 }, func() {
		box := c.add(kindBox)
		box.Children(fn)
		if text := c.e.innerText(box.id); text != "" {
			c.Announce(text)
		}
	})
}

// choose chooses option id. The popup closes and the text becomes its
// value, before its OnClick runs. An input that became read-only with the
// options open keeps its text.
func (cb *ComboboxParts) choose(id nodeID) {
	v, ok := cb.items[id]
	if !ok {
		return
	}
	cb.chooseValue(v)
}

func (cb *ComboboxParts) chooseValue(v string) {
	cb.Close()
	if cb.Input.ed.readOnly {
		return
	}
	if cb.chose != nil {
		cb.chose(v)
	} else {
		cb.setText(v)
	}
}

// setText sets the input's text, which opens nothing, the caret at its
// end: a read-only input takes it too, as a value the app sets.
func (cb *ComboboxParts) setText(v string) {
	cb.seen = v
	ed := cb.Input.ed
	ro := ed.readOnly
	ed.readOnly = false
	ed.replaceAll(v)
	ed.readOnly = ro
}

// Open reports whether the options show, and a binding reading it
// follows it.
func (cb *ComboboxParts) Open() bool { return cb.open.Get() }

// SetOpen shows or closes the popup. Shown so, the options are all there to
// choose from, not filtered by the text (Filtering).
func (cb *ComboboxParts) SetOpen(on bool) {
	if on == cb.open.Peek() {
		return
	}
	if !on {
		cb.Close()
		return
	}
	cb.typed.Set(false)
	cb.open.Set(true)
}

// Suggest shows the options for the text, as typing it does: filtered by
// it (Filter returns it), the first highlighted for Enter. Call it from an
// option's OnClick for a choice that leaves more to type, as a query's
// key whose values follow, for the options of what comes next:
//
//	cb.Item("status:").OnClick(cb.Suggest)
func (cb *ComboboxParts) Suggest() {
	cb.start = 0
	if cb.first {
		cb.start = 1
	}
	cb.rest.hold(cb.e.pointer)
	cb.typed.Set(true)
	if !cb.open.Peek() {
		cb.open.Set(true)
	} else {
		cb.highlight(cb.start)
	}
}

// Close ends filtering and closes the popup, including after setting the
// text in the same handler. An inline panel stays open.
func (cb *ComboboxParts) Close() {
	cb.seen = cb.text.Peek()
	cb.start = 0
	cb.typed.Set(false)
	if !cb.inline.Peek() {
		cb.open.Set(false)
	}
}

// Filtering reports whether the text is what the user typed since the
// options showed, which they should match; not when they showed for a
// click or Down, which show them all. A binding reading it follows it.
func (cb *ComboboxParts) Filtering() bool { return cb.typed.Get() }

// Filter returns the text the options match: what was typed while
// Filtering, "" otherwise. A binding reading it follows it.
func (cb *ComboboxParts) Filter() string {
	if !cb.typed.Get() {
		return ""
	}
	return cb.text.Get()
}

// Highlighted returns the value of the option highlighted, and whether
// one is. A binding reading it follows it.
func (cb *ComboboxParts) Highlighted() (string, bool) {
	if cb.virt != nil {
		return cb.virt.highlighted()
	}
	h := cb.hi.Get()
	v, ok := cb.items[h]
	return v, ok && h != 0
}

// options returns the options showing, in their order.
func (cb *ComboboxParts) options() []nodeID {
	if cb.panel == 0 || len(cb.items) == 0 {
		return nil
	}
	// The panel's children, not the panel: hidden while it had nothing
	// to show (blank), it shows again only once its binding reads the
	// options just made, after the highlight looks for them.
	var ids []nodeID
	e := cb.e
	for c := e.n(cb.panel).first; c != 0; c = e.n(c).next {
		e.eachShown(c, func(id nodeID) {
			if _, ok := cb.items[id]; ok && e.n(id).flags&flagDisabled == 0 {
				ids = append(ids, id)
			}
		})
	}
	return ids
}

// highlight highlights the first option (at 1), the last (-1), or none.
func (cb *ComboboxParts) highlight(at int) {
	if cb.virt != nil {
		cb.virt.highlight(at)
		return
	}
	ids := cb.options()
	h := nodeID(0)
	switch {
	case len(ids) == 0:
	case at >= 0 && cb.current != nil && !cb.typed.Peek():
		// The current value's option, as they show for a click or Down.
		cur := cb.current()
		for _, id := range ids {
			if cb.items[id] == cur {
				h = id
			}
		}
		if h == 0 && at > 0 {
			h = ids[0]
		}
	case at > 0:
		h = ids[0]
	case at < 0:
		h = ids[len(ids)-1]
	}
	cb.hi.Set(h)
	if h != 0 {
		cb.e.reveal(h)
	}
}

// key takes the input's keys for the options: Down and Up show them, or
// move the highlight, Enter chooses the one highlighted, Escape closes
// them. A read-only input shows none, and keeps its keys.
func (cb *ComboboxParts) key(k KeyEvent) bool {
	if k.Mods != 0 {
		return false
	}
	open := cb.open.Peek()
	if !open && cb.Input.ed.readOnly {
		return false
	}
	switch k.Key {
	case KeyDown, KeyUp:
		dir := 1
		if k.Key == KeyUp {
			dir = -1
		}
		if open && (!cb.shows() || cb.blank()) {
			// The popup has nothing to show: as closed.
			cb.Close()
			open = false
		}
		if !open {
			// The app's OnTextKey hears them first, as a search field
			// going through its history while the options are closed.
			if cb.Input.ed.appKey(k) {
				return true
			}
			cb.start = dir
			cb.typed.Set(false)
			cb.open.Set(true)
			return true
		}
		cb.start = 0
		cb.rest.hold(cb.e.pointer)
		if cb.virt != nil {
			cb.virt.step(dir)
			return true
		}
		ids := cb.options()
		if len(ids) == 0 {
			return true
		}
		at := -1
		for i, id := range ids {
			if id == cb.hi.Peek() {
				at = i
			}
		}
		switch {
		case at < 0 && dir > 0:
			at = 0
		case at < 0:
			at = len(ids) - 1
		default:
			at = min(max(at+dir, 0), len(ids)-1)
		}
		cb.hi.Set(ids[at])
		cb.e.reveal(ids[at])
		return true
	case KeyEnter:
		if cb.virt != nil {
			if open && cb.virt.activate() {
				return true
			}
			return false
		}
		if _, ok := cb.items[cb.hi.Peek()]; open && ok {
			cb.e.activate(cb.hi.Peek())
			return true
		}
	case KeyEscape:
		if open && !cb.inline.Peek() {
			// It closes the options, and goes on to what holds the input
			// (a dialog closing) when none showed: the popup was open
			// with nothing to show (shows, blank).
			showed := cb.shows() && !cb.blank()
			cb.Close()
			return showed
		}
	}
	return false
}

// comboLooks are the looks of the options of Combobox, Autocomplete and
// TokenField.
type comboLooks struct{ panel, option style.Attr }

var comboLooksMade *comboLooks

func comboLooksOf() *comboLooks {
	return looks(&comboLooksMade, func() *comboLooks {
		hi := menuHiStyle()
		return &comboLooks{
			panel:  style.Of(menuPanelStyle(), style.MaxHeight(280)),
			option: style.Of(menuRowStyle(), style.Checked(hi)),
		}
	})
}

// themedOptions makes the options of cb with the theme's look: those
// that options returns, which it follows. Lists above
// virtualOptionThreshold virtualize their rows via cb.Items.
func (cb *ComboboxParts) themedOptions(options func() []string) {
	// The popup, its expanded state and the rows share the same options.
	// Reopening computes them again even if the source is a plain slice.
	items := NewMemoFunc(func() []string {
		if !cb.open.Get() {
			return nil
		}
		return options()
	}, nil)
	l := comboLooksOf()
	cb.Popup(func(panel Element) {
		minW := style.MinWidth(cb.e.n(cb.l.anchor).w)
		virt := len(items.Peek()) > virtualOptionThreshold
		isVirt := NewMemo(func() bool {
			if len(items.Get()) > virtualOptionThreshold {
				virt = true
			}
			return virt
		})
		Effect(func() {
			if isVirt.Get() {
				panel.baseStyle(l.panel, minW)
			} else {
				panel.baseStyle(l.panel, style.Overflow(style.Scroll), minW)
			}
		})
		Show(isVirt.Get, func() {
			cb.Items(items, func(o string, item Element) {
				item.Label(o).baseStyle(l.option).Children(func() {
					Text(o).Style(style.SingleLine(true))
				})
			})
		}, func() {
			For(items, func(s string) string { return s }, func(o string) {
				cb.Item(o).Label(o).baseStyle(l.option).Children(func() {
					Text(o).Style(style.SingleLine(true))
				})
			})
		})
	})
	// The options show only while there are some.
	cb.has = func() bool { return len(items.Get()) > 0 }
}
