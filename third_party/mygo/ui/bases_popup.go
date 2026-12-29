package ui

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// popupBase is a popup of items the app makes, opening and closing with
// open: MenuBase's, ContextMenuBase's and SelectBase's. Its items take the
// focus, which is their highlight: the pointer moving onto one, and the
// keys, move it.
type popupBase struct {
	c    *Context
	e    *engine
	open *Signal[bool]
	l    layer
	// items are those of the popup showing, in their order, and what
	// choosing each does besides its OnClick; unsorted says one was made
	// after the popup opened, as a Show's, to put in its place. panel is
	// the popup's panel once made, while it shows.
	items    []popupItem
	unsorted bool
	panel    nodeID
	// start is the item the focus goes to as the popup opens: 1 for the
	// first, -1 for the last, 0 for the chosen one (chosen) or none.
	start  int
	chosen func(id nodeID) bool
	// trigger is the element opening it, 0 for none.
	trigger nodeID
	// rest is where the pointer was as the popup opened or a key last moved
	// the focus: it moves the focus once it moves from there, rather than
	// as what scrolls to the focus brings another item under it.
	rest    stillPointer
	typed   string
	typedAt time.Time
	// parent is the menu a submenu opens from, and sub the submenu open
	// from this one. last is where the pointer last was over the popup,
	// and aimCancel stops waiting for it to rest on an item it crossed
	// heading for the submenu (aim).
	parent, sub *popupBase
	last        Point
	aimCancel   func()
	// round makes Up and Down go round from one end to the other, as a
	// menu's do; a select's stop at its ends.
	round bool
	// tabMoves says Tab, closing the popup, moves on from its trigger, as
	// from a select's; a menu's gives the focus back to its button.
	tabMoves bool
	// stays keeps the popup open as an item is chosen, as a select
	// choosing several does.
	stays bool
	// groups are the groups of items made in the popup (MenuParts.Group),
	// which the keys take as one stop each.
	groups []nodeID
	// virt, when set, is a virtualized option list inside this popup
	// (SelectParts.Items): opening focus, keys, type-ahead and
	// press-drag-release run through it rather than mounted items alone.
	virt popupVirtual
	// madeFrom is the layer's from while a context menu is not open from
	// its target (ContextMenuBase), which it gets back as the menu closes.
	madeFrom    nodeID
	madeFromGen uint32
}

// stillPointer remembers where the pointer was as a popup opened or a
// key or typing last moved its highlight: the pointer takes the
// highlight back once it moves from there, rather than as options
// scroll or change under it.
type stillPointer struct {
	at     Point
	active bool
}

func (s *stillPointer) hold(p Point) { s.at, s.active = p, true }

func (s *stillPointer) moved(p Point) bool {
	if s.active && p == s.at {
		return false
	}
	s.active = false
	return true
}

type popupItem struct {
	id     nodeID
	choose func()
	// sub is the submenu the item opens, nil for an item chosen.
	sub *popupBase
}

func newPopup(c *Context, open *Signal[bool]) *popupBase {
	p := &popupBase{c: c, e: c.e, open: open}
	// A press outside closes it and goes on to what it is on, as a press
	// outside a menu did before 1.0.
	p.l = layer{flags: layerOutside | layerEscape, dismiss: func() { open.Set(false) }}
	return p
}

// trigger makes el open the popup below it: as the pointer goes down on
// it, a release on an item choosing the item, and for Enter, Space and
// Down, on the first item, or Up, on the last. A click from assistive
// technology opens and closes it, and so does a finger's tap, as on a
// menu button (menu.go): a finger that goes on to swipe pans what scrolls
// around el and opens nothing.
func (p *popupBase) triggeredBy(el Element) {
	e, id := p.e, el.id
	p.trigger, p.l.anchor = id, id
	expands(el, p.open.Get)
	el.OnClick(func() { p.toggle(1) })
	x := e.x(id)
	x.moreOf().onPointer, x.fingerPans = beforePointer(func(ev PointerEvent) {
		if ev.Kind != PointerPress || ev.Button != 0 || e.pressed != id || e.byFinger {
			return
		}
		// The popup takes the press: no click follows its release.
		e.pressed = 0
		e.setState(id, statePressed, false)
		p.toggle(0)
		if p.open.Peek() {
			e.menuRelease = p.releaseFrom(ev.Window)
		}
	}, x.more.onPointer), x.more.onPointer == nil || x.fingerPans
	el.OnKey(func(k KeyEvent) bool {
		if k.Mods != 0 || p.open.Peek() || e.clicksInside(id, k) {
			return false
		}
		switch k.Key {
		case KeyEnter, KeySpace, KeyDown:
			p.toggle(1)
		case KeyUp:
			p.toggle(-1)
		default:
			return false
		}
		return true
	})
}

// toggle opens the popup, with the focus going to start (popupBase.start),
// or closes it.
func (p *popupBase) toggle(start int) {
	if p.open.Peek() {
		p.open.Set(false)
		return
	}
	p.start = start
	p.open.Set(true)
}

// popup shows the popup while open is true: a panel of role, which fn
// styles and fills.
func (p *popupBase) popup(role AccessRole, fn func(panel Element), place []Placement) {
	if len(place) > 0 {
		p.l.place = place[0]
	}
	e := p.e
	p.c.showLayer(p.open.Get, &p.l, func(panel Element) {
		p.items, p.unsorted, p.virt = p.items[:0], false, nil
		p.typed, p.last = "", e.pointer
		p.rest.hold(e.pointer)
		panel.Role(role).Focusable().OnKey(p.key)
		if trig := p.trigger; trig != 0 && (p.parent != nil || role == RoleMenu) {
			// A submenu is named to assistive technology by its item,
			// and a menu button's menu by the button, as ARIA's menu
			// button pattern has it, unless the app names it.
			panel.access(func(n *platform.AccessNode) {
				if n.Label == "" && e.n(trig).flags&flagRemoved == 0 {
					n.Label = e.accessName(trig)
				}
			})
		}
		fn(panel)
		p.panel = panel.id
		OnCleanup(func() {
			p.stopAim()
			p.panel = 0
			p.virt = nil
			if p.l.byFrom {
				p.l.from, p.l.fromGen, p.l.byFrom = p.madeFrom, p.madeFromGen, false
			}
			if p.parent != nil && p.parent.sub == p {
				p.parent.sub = nil
			}
		})
		if p.virt != nil {
			if p.start != 0 || p.parent == nil {
				e.setFocus(panel.id, p.start != 0)
			}
			p.virt.openFocus(p.start)
			p.start = 0
			return
		}
		to := nodeID(0)
		if p.chosen != nil {
			// The first chosen, in the order they show.
			for _, it := range p.items {
				if p.chosen(it.id) {
					to = it.id
					break
				}
			}
		}
		if to != 0 && e.n(to).flags&flagDisabled != 0 {
			// The choice can't be chosen: the first that can takes the
			// focus.
			to = p.edge(1)
		}
		switch {
		case to != 0:
		case p.start > 0:
			to = p.edge(1)
		case p.start < 0:
			to = p.edge(-1)
		}
		if to == 0 {
			to = panel.id
		}
		if p.start != 0 || p.parent == nil {
			// A submenu the pointer opened leaves the keys to its parent.
			e.setFocus(to, p.start != 0)
			if to != panel.id {
				e.revealOpened(to)
			}
		}
		p.start = 0
	})
}

// revealOpened scrolls a popup to id, the item it opens on, in the
// middle of what the popup shows, once the frame has laid it out: its
// size and what scrolls in it are not known as its items are made.
func (e *engine) revealOpened(id nodeID) {
	gen := e.n(id).gen
	e.beforeLayout = append(e.beforeLayout, func() {
		if e.alive(id, gen) {
			// All the room beside it as its pad centers it.
			e.revealRect(id, e.shownBox(id), max(e.width, e.height))
		}
	})
}

// root returns the menu the submenus open from.
func (p *popupBase) root() *popupBase {
	for p.parent != nil {
		p = p.parent
	}
	return p
}

// closeAll closes the popup and the menus it opened from, the focus
// going back to where it was as the first opened.
func (p *popupBase) closeAll() {
	r, e := p.root(), p.e
	if r != p && r.l.root != 0 && e.focused != 0 && !e.within(e.focused, r.l.root) {
		// As the root closes, the focus is in it, and goes back.
		e.setFocus(r.l.root, false)
	}
	r.open.Set(false)
}

// openSub opens the submenu sub of an item, closing another open; keys
// says the keys opened it, on its first item.
func (p *popupBase) openSub(sub *popupBase, keys bool) {
	p.stopAim()
	if p.sub != nil && p.sub != sub {
		p.sub.open.Set(false)
	}
	p.sub = sub
	if sub.open.Peek() {
		if keys {
			sub.sort() // its items as they are now, made or gone since
			if to := sub.edge(1); to != 0 {
				sub.rest.hold(p.e.pointer)
				p.e.setFocus(to, true)
			}
		}
		return
	}
	sub.start = 0
	if keys {
		sub.start = 1
	}
	// Beside its item at the end lines start from: to the left in
	// right-to-left text, as drawn menus' submenus.
	sub.l.place.Side = SideRight
	if p.e.rtlAt(sub.trigger) {
		sub.l.place.Side = SideLeft
	}
	sub.open.Set(true)
}

// hovered follows the pointer onto item it: it takes the focus and, if
// it has one, opens its submenu, closing the one open from another item;
// unless the pointer heads across it for that submenu, which then stays
// open until the pointer rests on it for menuAimGrace.
func (p *popupBase) hovered(it popupItem) {
	e := p.e
	from := p.last
	p.last = e.pointer
	if pp := p.parent; pp != nil {
		// The pointer reached the submenu it headed for.
		pp.stopAim()
	}
	if s := p.sub; s != nil && s.open.Peek() && s.trigger != it.id && s.l.root != 0 &&
		towardSubmenu(e.absRect(s.l.root), from, e.pointer) {
		p.stopAim()
		id := it.id
		p.aimCancel = e.schedule(menuAimGrace, func() {
			p.aimCancel = nil
			if h := e.hovered; h != 0 && e.within(h, id) && p.l.open {
				p.hovered(it)
			}
		})
		return
	}
	p.stopAim()
	if s := p.sub; s != nil && s.trigger != it.id {
		s.open.Set(false)
		p.sub = nil
	}
	if e.focused != it.id {
		e.setFocus(it.id, false)
	}
	if it.sub != nil {
		p.openSub(it.sub, false)
	}
}

// stopAim stops waiting for the pointer to rest on an item it crossed.
func (p *popupBase) stopAim() {
	if p.aimCancel != nil {
		p.aimCancel()
		p.aimCancel = nil
	}
}

// item makes an item of the popup, of role: the pointer moving onto it
// and the keys give it the focus, and choosing it closes the popup and
// runs choose, then its OnClick; an item opening a submenu opens it. It
// may be made as the popup opens or after, as a Show or a For in it
// makes it, and leaves the popup's items as it goes.
func (p *popupBase) item(role AccessRole, choose func()) Element {
	c := here()
	el := c.add(kindBox).baseStyle(rowBase.get()).Focusable().Role(role).OnClick(func() {})
	id := el.id
	e := p.e
	if p.panel != 0 {
		// Made after the popup opened: its place among the others is
		// found as the keys next move.
		p.unsorted = true
	}
	p.items = append(p.items, popupItem{id: id, choose: choose})
	OnCleanup(func() {
		if i := p.indexOf(id); i >= 0 {
			p.items = append(p.items[:i], p.items[i+1:]...)
		}
	})
	// What choosing it does, before its OnClick (engine.click).
	e.x(id).moreOf().choose = func() {
		i := p.indexOf(id)
		if i < 0 {
			return
		}
		if sub := p.items[i].sub; sub != nil {
			p.openSub(sub, e.focusVisible)
			return
		}
		choose := p.items[i].choose
		if x := e.ext[id]; x != nil && x.keepOpen {
			// It leaves the menu open, on it (Element.KeepOpen).
			if choose != nil {
				choose()
			}
			return
		}
		if !p.stays {
			p.closeAll()
		}
		if choose != nil {
			choose()
		}
	}
	el.OnHover(func(in bool) {
		if i := p.indexOf(id); in && i >= 0 && p.rest.moved(e.pointer) && e.n(id).flags&flagDisabled == 0 {
			p.hovered(p.items[i])
		}
	})
	return el
}

// indexOf returns the place of the item id among the popup's items, -1
// for none.
func (p *popupBase) indexOf(id nodeID) int {
	for i, it := range p.items {
		if it.id == id {
			return i
		}
	}
	return -1
}

// sort puts the items made after the others in their places, in the
// order the popup shows them.
func (p *popupBase) sort() {
	if !p.unsorted || p.panel == 0 {
		return
	}
	p.unsorted = false
	e := p.e
	at := map[nodeID]int{}
	var walk func(id nodeID)
	walk = func(id nodeID) {
		at[id] = len(at)
		for c := e.n(id).first; c != 0; c = e.n(c).next {
			walk(c)
		}
	}
	walk(p.panel)
	slices.SortStableFunc(p.items, func(a, b popupItem) int { return at[a.id] - at[b.id] })
}

// step returns the item after the one at i by dir, past those disabled,
// 0 for none.
func (p *popupBase) step(i, dir int) nodeID {
	for i += dir; i >= 0 && i < len(p.items); i += dir {
		if id := p.items[i].id; p.e.n(id).flags&flagDisabled == 0 {
			return id
		}
	}
	return 0
}

// edge returns where the keys enter the popup's items: the first that
// can be chosen for dir 1, the last for -1, or a group's item checked
// (stops), 0 for none.
func (p *popupBase) edge(dir int) nodeID {
	if len(p.groups) == 0 {
		if dir > 0 {
			return p.step(-1, 1)
		}
		return p.step(len(p.items), -1)
	}
	stops := p.stops()
	if len(stops) == 0 {
		return 0
	}
	if dir > 0 {
		return p.items[stops[0]].id
	}
	return p.items[stops[len(stops)-1]].id
}

// groupOf returns the group (MenuParts.Group) holding the item id, 0
// for none.
func (p *popupBase) groupOf(id nodeID) nodeID {
	g := nodeID(0)
	for a := p.e.n(id).parent; a != 0 && a != p.panel; a = p.e.n(a).parent {
		if slices.Contains(p.groups, a) {
			// The outermost: a group in a group takes its items.
			g = a
		}
	}
	return g
}

// stops returns the places among the items of those Up and Down stop
// at: each that can be chosen in no group, and of each group its item
// checked, else its first.
func (p *popupBase) stops() []int {
	var stops []int
	prev, first := nodeID(0), true
	for i, it := range p.items {
		if p.e.n(it.id).flags&flagDisabled != 0 {
			continue
		}
		g := p.groupOf(it.id)
		switch {
		case g == 0 || first || g != prev:
			stops = append(stops, i)
		case p.e.n(it.id).state&stateChecked != 0 && p.e.n(p.items[stops[len(stops)-1]].id).state&stateChecked == 0:
			stops[len(stops)-1] = i
		}
		prev, first = g, false
	}
	return stops
}

// groupKey moves the focus of a popup with groups (MenuParts.Group): for
// Up, Down, Home, End, Page Up and Page Down among its stops, and for
// Left and Right, as the line runs, within the group of the item at at,
// round. It returns where to, and whether it took the key.
func (p *popupBase) groupKey(key Key, at int) (nodeID, bool) {
	stops := p.stops()
	n := len(stops)
	// The stop of the item at at: its own, or its group's.
	s, g := -1, nodeID(0)
	if at >= 0 {
		g = p.groupOf(p.items[at].id)
		s = slices.IndexFunc(stops, func(i int) bool { return i == at || g != 0 && p.groupOf(p.items[i].id) == g })
	}
	stop := func(i int) (nodeID, bool) {
		if n == 0 {
			return 0, true
		}
		return p.items[stops[(i%n+n)%n]].id, true
	}
	switch key {
	case KeyDown:
		return stop(s + 1) // from none, the first
	case KeyUp:
		return stop(max(s, 0) - 1) // from none, the last
	case KeyHome, KeyPageUp:
		return stop(0)
	case KeyEnd, KeyPageDown:
		return stop(n - 1)
	case KeyLeft, KeyRight:
		if g == 0 {
			return 0, false
		}
		var in []int
		for i, it := range p.items {
			if p.e.n(it.id).flags&flagDisabled == 0 && p.groupOf(it.id) == g {
				in = append(in, i)
			}
		}
		j, d, k := slices.Index(in, at), 1, len(in)
		if key == KeyLeft {
			d = -1
		}
		return p.items[in[((j+d)%k+k)%k]].id, true
	}
	return 0, false
}

// at returns the place of the item with the focus, -1 for none.
func (p *popupBase) at() int {
	for i, it := range p.items {
		if p.e.focused != 0 && p.e.within(p.e.focused, it.id) {
			return i
		}
	}
	return -1
}

// key handles the keys of the popup: Up and Down move the focus among its
// items, Home and End to the ends, letters to the item whose label starts
// with them; Tab closes it.
func (p *popupBase) key(k KeyEvent) bool {
	if k.Mods&^Shift != 0 {
		return false
	}
	if p.virt != nil {
		if k.Key == KeyTab {
			p.closeAll()
			return !p.tabMoves
		}
		return p.virt.key(k)
	}
	e := p.e
	p.sort()
	at := p.at()
	to := nodeID(0)
	if k.Key == KeyLeft || k.Key == KeyRight {
		k.Key = e.lineKey(p.panel, k.Key)
	}
	if len(p.groups) > 0 {
		if to, ok := p.groupKey(k.Key, at); ok {
			if to != 0 {
				p.rest.hold(e.pointer)
				e.setFocus(to, true)
				e.reveal(to)
			}
			return true
		}
	}
	switch k.Key {
	case KeyDown:
		if to = p.step(at, 1); to == 0 && (at < 0 || p.round) {
			to = p.step(-1, 1)
		}
	case KeyUp:
		if at < 0 {
			at = len(p.items)
		}
		if to = p.step(at, -1); to == 0 && p.round {
			to = p.step(len(p.items), -1)
		}
	case KeyHome, KeyPageUp:
		to = p.step(-1, 1)
	case KeyEnd, KeyPageDown:
		to = p.step(len(p.items), -1)
	case KeyTab:
		p.closeAll()
		// A select's moves on from the trigger, the focus back on it.
		return !p.tabMoves
	case KeyRight, KeyEnter, KeySpace:
		// An item opening a submenu opens it, on its first item: right to
		// left, Left does, as the submenu opens on the left.
		if at >= 0 && p.items[at].sub != nil && k.Mods == 0 {
			p.openSub(p.items[at].sub, true)
			return true
		}
		return k.Key == KeyRight
	case KeyLeft:
		// A submenu closes, the focus back on its item.
		if p.parent != nil {
			p.open.Set(false)
		}
		return true
	default:
		r := keyRune(k.Key)
		if r == 0 || k.Mods != 0 {
			return false
		}
		to = p.typeAhead(r, at)
		if to == 0 {
			return true
		}
	}
	if to != 0 {
		p.rest.hold(e.pointer)
		e.setFocus(to, true)
		e.reveal(to)
	}
	return true
}

// typeAhead returns the item whose label starts with the letters typed,
// as a drawn menu goes to it (drawnMenu.typeAhead).
func (p *popupBase) typeAhead(r rune, at int) nodeID {
	now := p.e.clock()
	if now.Sub(p.typedAt) > typePause {
		p.typed = ""
	}
	p.typedAt = now
	s := string(r)
	from := max(at, 0)
	if strings.Trim(p.typed, s) == "" {
		p.typed += s
		from++
	} else {
		p.typed += s
		s = p.typed
	}
	n := len(p.items)
	for k := range n {
		it := p.items[(from+k)%n]
		label := p.e.x(it.id).label
		if label == "" {
			label = p.e.innerText(it.id)
		}
		if p.e.n(it.id).flags&flagDisabled == 0 && strings.HasPrefix(strings.ToLower(label), s) {
			return it.id
		}
	}
	return 0
}

// releaseFrom returns what releasing the pointer's button pressed at from
// does, as it opened the popup: released on an item after moving, it
// chooses the item.
func (p *popupBase) releaseFrom(from Point) func(Point) {
	return func(at Point) {
		if !p.l.open || abs32(at.X-from.X) < menuDragSlop && abs32(at.Y-from.Y) < menuDragSlop {
			return
		}
		e := p.e
		h := e.hit(at)
		if p.virt != nil && h != 0 {
			if id := p.virt.releaseHit(h); id != 0 {
				e.activate(id)
				return
			}
		}
		for m := p; m != nil; m = m.sub {
			for _, it := range m.items {
				if h != 0 && e.within(h, it.id) {
					if it.sub == nil {
						e.activate(it.id)
					}
					return
				}
			}
		}
	}
}

// MenuParts are the parts of a menu without a look (MenuBase,
// Element.MenuBase, ContextMenuBase): its Trigger, and its popup, which
// Popup makes with its items.
type MenuParts struct {
	// Trigger is the menu button opening it, or the element whose context
	// menu it is.
	Trigger Element
	p       *popupBase
}

// MenuBase returns a menu button without a look, whose menu shows while
// open is true: Trigger is a button opening it as the pointer goes down
// on it, releasing the pointer on an item choosing the item, or for
// Enter, Space or Down on its first item, Up on its last; Popup makes the
// menu, with Item, CheckItem, RadioItem and Separator:
//
//	m := ui.MenuBase(open)
//	m.Trigger.Label("More").Children(func() { ui.Icon(dots) })
//	m.Popup(func(panel ui.Element) {
//		panel.Style(s.Padding(4), s.Radius(8), s.Background(s.Palette.Background))
//		m.Item().Style(itemStyle).OnClick(app.duplicate).Children(func() { ui.Text("Duplicate") })
//	})
//
// The menu takes the focus as it opens, and gives it back as it closes;
// the item with the focus is the one highlighted, which the Focused style
// shows: the pointer moving onto an item gives it the focus, and Up,
// Down, Home, End and the first letters of an item's label move it.
// Enter, Space or a click choose an item, which closes the menu and runs
// its OnClick; Escape, Tab and a press outside close it. Assistive
// technology sees a menu button, expanded while the menu shows, and a
// menu of items. PopoverMenuButton draws a Menu with the theme's look.
// Element.MenuBase attaches one to an element the app made, as a
// SplitButton's Arrow.
func MenuBase(open *Signal[bool]) *MenuParts {
	c := cur()
	return menuBase(buttonBase(c).Role(RoleMenuButton), open)
}

// MenuBase makes the element a menu button without a look, as the
// package's MenuBase does, keeping its own look: it opens the menu that
// Popup makes below it, as a menu button does, and takes the focus and
// the keys of one. It is for an element the app made, as the arrow of a
// split button, whose menu's rows and panel the app styles and fills:
//
//	save := ui.SplitButton("Save")
//	m := save.Arrow.MenuBase(open)
//	m.Popup(func(panel ui.Element) {
//		panel.Style(panelStyle)
//		m.Item().Style(itemStyle).OnClick(app.saveAs).Children(func() { ui.Text("Save As…") })
//	})
func (el Element) MenuBase(open *Signal[bool]) *MenuParts {
	return menuBase(el, open)
}

// menuBase makes trigger open a menu of role Menu, showing while open is
// true, with no look of its own.
func menuBase(trigger Element, open *Signal[bool]) *MenuParts {
	id := trigger.node()
	if id == 0 {
		return &MenuParts{Trigger: trigger}
	}
	c := trigger.c
	p := newPopup(c, open)
	p.round = true
	trigger.Focusable()
	if x := c.e.x(id); x.role == 0 || x.role == RoleButton {
		x.role = RoleMenuButton
	}
	p.triggeredBy(trigger)
	p.l.place = Placement{Offset: 4}
	return &MenuParts{Trigger: trigger, p: p}
}

// ContextMenuBase returns the context menu of target without a look,
// showing while open is true: it opens where target is clicked with the
// secondary button, or Control-clicked on macOS, releasing the button on
// an item after moving choosing it, and below target's top for the menu
// key or Shift+F10, on its first item. Make it with Popup, as MenuBase's.
func ContextMenuBase(target Element, open *Signal[bool]) *MenuParts {
	c := cur()
	p := newPopup(c, open)
	p.round = true
	m := &MenuParts{Trigger: target, p: p}
	id := target.node()
	if id == 0 {
		return m
	}
	e := c.e
	e.x(id).moreOf().onMenu = func(at Point, keys bool) {
		p.l.at = Rect{at.X, at.Y, 0, 0}
		// Opened from target, as a drawn context menu is (menu.go): it
		// keeps target's tip away while it shows, and goes with it.
		if !p.l.byFrom {
			p.madeFrom, p.madeFromGen = p.l.from, p.l.fromGen
		}
		p.l.from, p.l.fromGen, p.l.byFrom = id, e.n(id).gen, true
		if open.Peek() {
			// Open already: it moves to where it was asked.
			e.mark(p.l.root, dirtyLayout)
			return
		}
		p.start = 0
		if keys {
			p.start = 1
		}
		open.Set(true)
		if !keys && e.pressed == 0 {
			e.menuRelease = p.releaseFrom(at)
		}
	}
	return m
}

// Popup makes the menu while it shows: fn gets its panel, to style, and
// makes its items. place places it, below the menu button by default,
// and at the pointer for a context menu.
func (m *MenuParts) Popup(fn func(panel Element), place ...Placement) {
	if p := m.live(); p != nil {
		p.popup(RoleMenu, fn, place)
	}
}

// live returns the popup of m, nil for a menu of an element that was not
// in a window.
func (m *MenuParts) live() *popupBase {
	if m == nil {
		return nil
	}
	return m.p
}

// Item returns an item of the menu, which the app styles and fills: its
// OnClick runs as it is chosen, after the menu closed. Disabled keeps it
// from being chosen, and the keys pass it by.
func (m *MenuParts) Item() Element {
	if p := m.live(); p != nil {
		return p.item(RoleMenuItem, nil)
	}
	return Element{}
}

// CheckItem returns an item turning checked on and off as it is chosen,
// checked for its Checked style and to assistive technology while
// checked is true.
func (m *MenuParts) CheckItem(checked *Signal[bool]) Element {
	if p := m.live(); p != nil {
		return p.item(RoleMenuItemCheckBox, func() { checked.Set(!checked.Peek()) }).Checked(checked)
	}
	return Element{}
}

// Separator returns a line between groups of items, which the app
// styles.
func (m *MenuParts) Separator() Element {
	if m.live() == nil {
		return Element{}
	}
	return Box().Role(RoleSeparator)
}

// Close closes the menu.
func (m *MenuParts) Close() {
	if p := m.live(); p != nil {
		p.open.Set(false)
	}
}

// Group makes a group of the items fn makes in the menu, a row that fn
// gets to style and name: the keys take it as one item, Up and Down
// moving onto it at its item checked, else its first, and Left and
// Right move among its items, round from the last to the first, the
// other way round right to left, instead of opening and closing
// submenus. Its items show, take the pointer and are chosen as the
// others are; a row of radio items that KeepOpen, as a theme's Light,
// Dark and System, switches it without closing the menu:
//
//	m.Group(func(row ui.Element) {
//		row.Label("Theme").Style(s.Gap(4))
//		for _, th := range []string{"Light", "Dark", "System"} {
//			m.RadioItem(app.theme, th).KeepOpen().Style(itemStyle).Children(func() { ui.Text(th) })
//		}
//	})
//
// Assistive technology sees a group, named by its Label, of the items in
// it, which it counts on their own. It returns the group.
func (m *MenuParts) Group(fn func(row Element)) Element {
	p := m.live()
	if p == nil {
		return Element{}
	}
	g := Row().Role(RoleGroup)
	id := g.id
	p.groups = append(p.groups, id)
	OnCleanup(func() { p.groups = slices.DeleteFunc(p.groups, func(x nodeID) bool { return x == id }) })
	g.Children(func() { fn(g) })
	return g
}

// KeepOpen keeps the menu open as the element, an item of a menu
// (MenuParts' Item, CheckItem and RadioItem), is chosen: by the pointer,
// Enter or Space, its OnClick runs and it keeps the focus, which is its
// highlight, as a check box item flipping a setting one may flip again,
// or a radio item of a Group switching the theme while the menu shows
// it.
func (el Element) KeepOpen() Element {
	if id := el.node(); id != 0 {
		el.c.e.x(id).keepOpen = true
	}
	return el
}

// Submenu returns the parts of a submenu of the menu, which its Popup
// function makes: Trigger is an item of the menu that opens the submenu
// beside it, as the pointer moves onto it or clicks it, and for Right,
// Enter or Space while it has the focus, on its first item; Popup makes
// the submenu, with its items, as the menu's:
//
//	share := m.Submenu()
//	share.Trigger.Style(itemStyle).Children(func() { ui.Text("Share") })
//	share.Popup(func(panel ui.Element) {
//		panel.Style(panelStyle)
//		share.Item().Style(itemStyle).OnClick(app.mail).Children(func() { ui.Text("Mail") })
//	})
//
// Left or Escape close the submenu, the focus back on its item, and
// choosing one of its items closes every menu. The pointer crossing the
// menu's other items as it heads for the submenu keeps it open, as
// macOS's menus do. Assistive technology sees a menu item that expands,
// expanded while its submenu shows.
func (m *MenuParts) Submenu() *MenuParts {
	p := m.live()
	if p == nil {
		return &MenuParts{}
	}
	sp := newPopup(p.c, NewSignal(false))
	sp.parent, sp.round = p, true
	sp.l.flags = layerOutside | layerEscape
	sp.l.place = Placement{Side: SideRight, Offset: 2}
	trigger := p.item(RoleMenuItem, nil)
	p.items[p.indexOf(trigger.id)].sub = sp
	sp.trigger, sp.l.anchor = trigger.id, trigger.id
	// It expands, and expanded while its submenu shows, as assistive
	// technology reads the item of a submenu.
	p.e.x(trigger.id).states |= platform.AccessExpandable
	expands(trigger, sp.open.Get)
	return &MenuParts{Trigger: trigger, p: sp}
}

// RadioItem returns an item of a group choosing one value, setting
// selected to value as it is chosen, and checked while selected holds
// value.
func (m *MenuParts) RadioItem[T comparable](selected *Signal[T], value T) Element {
	if p := m.live(); p != nil {
		return p.item(RoleMenuItemRadio, func() { selected.Set(value) }).
			Checked(func() bool { return selected.Get() == value })
	}
	return Element{}
}

// SelectParts are the parts of a select without a look (SelectBase,
// SelectBaseMultiple): its Trigger, and its popup of options, which Popup
// makes with Item.
type SelectParts[T comparable] struct {
	// Trigger is the button showing the choice, which opens the options.
	Trigger  Element
	p        *popupBase
	selected *Signal[T]
	// many holds the values chosen of a select choosing several, nil for
	// one choosing one. order, when set by Items, iterates all logical
	// options in order for toggle when options are virtualized.
	many  *Signal[[]T]
	order func(add func(T))
	items map[nodeID]T
	// hi is the option with the focus, 0 for none.
	hi *Signal[nodeID]
	// isHi tells the options whether they have the focus, and none
	// whether no option has it, so that moving the highlight runs the
	// bindings of the two options it moves between, not of all of them.
	isHi *Selector[nodeID]
	none *Memo[bool]
}

// SelectBase returns a select without a look, choosing one value into
// selected: Trigger is a button opening its options below it as the
// pointer goes down on it, releasing the pointer on an option choosing
// it, as a finger taps it, or for Enter, Space, Up or Down; Popup makes
// the options with Item.
// Show the choice in the trigger, and name it with Label:
//
//	sel := ui.SelectBase(size)
//	sel.Trigger.Label("Size").Style(triggerStyle).Children(func() { ui.Text(size) })
//	sel.Popup(func(panel ui.Element) {
//		panel.Style(panelStyle)
//		for _, v := range []string{"S", "M", "L"} {
//			sel.Item(v).Label(v).Style(optionStyle).Children(func() { ui.Text(v) })
//		}
//	})
//
// The options take the focus as they open, on the one chosen, and give
// it back to the trigger as they close; the option with the focus is the
// one highlighted (the Focused style), and the one chosen is Checked.
// The pointer moving onto an option, Up, Down, Home, End and the first
// letters of an option's label move the focus; Enter, Space or a click
// choose the option, closing the options; Escape and a press outside
// close them, and Tab, which moves on from the trigger, choosing nothing.
// Assistive technology sees a pop-up button and a list box of
// options, the one chosen selected. Select is SelectBase with the theme's
// look.
func SelectBase[T comparable](selected *Signal[T]) *SelectParts[T] {
	return selectBase(cur(), selected, NewSignal(false))
}

// SelectBaseOpen is SelectBase whose options show while open is true, a
// signal the caller owns, as PopoverBase's: the select sets it as it
// opens and closes, and the caller may set it too, as typing on the
// closed trigger opens the options, or keep them a little longer as they
// close, to shrink them back into the trigger.
func SelectBaseOpen[T comparable](selected *Signal[T], open *Signal[bool]) *SelectParts[T] {
	return selectBase(cur(), selected, open)
}

// SelectBaseMultiple is SelectBase choosing several values into selected,
// as the tags, statuses or people a list is filtered by: Enter, Space or a
// click on an option adds its value to selected, or takes it out, and the
// options stay open; Escape, Tab or a press outside close them. selected
// holds the values in the order of the options, those it held that are
// not among them after.
//
//	sel := ui.SelectBaseMultiple(labels)
//	sel.Trigger.Label("Labels").Style(triggerStyle).Children(func() {
//		ui.Text(func() string { return strings.Join(labels.Get(), ", ") })
//	})
//	sel.Popup(func(panel ui.Element) {
//		panel.Style(panelStyle)
//		for _, v := range []string{"Bug", "Docs", "Feature"} {
//			sel.Item(v).Label(v).Style(optionStyle).Children(func() { ui.Text(v) })
//		}
//	})
//
// Each option chosen is Checked, and the focus goes to the first of them
// as the options open. Assistive technology sees a list box choosing
// several (multiselectable), its options selected while chosen.
func SelectBaseMultiple[T comparable](selected *Signal[[]T]) *SelectParts[T] {
	s := selectBase[T](cur(), nil, NewSignal(false))
	s.many = selected
	s.p.stays = true
	s.p.chosen = func(id nodeID) bool {
		v, ok := s.items[id]
		return ok && slices.Contains(selected.Peek(), v)
	}
	return s
}

func selectBase[T comparable](c *Context, selected *Signal[T], open *Signal[bool]) *SelectParts[T] {
	p := newPopup(c, open)
	// A select's options take the press outside them that closes them,
	// as its backdrop did.
	p.l.flags |= layerSwallow
	p.tabMoves = true
	trigger := buttonBase(c).Role(RolePopUpButton)
	p.triggeredBy(trigger)
	p.l.place = Placement{Offset: 4}
	s := &SelectParts[T]{Trigger: trigger, p: p, selected: selected, items: map[nodeID]T{}, hi: NewSignal[nodeID](0).OwnedWrite()}
	s.isHi = NewSelector[nodeID](s.hi)
	s.none = NewMemo(func() bool { return s.hi.Get() == 0 })
	p.chosen = func(id nodeID) bool {
		v, ok := s.items[id]
		return ok && v == selected.Peek()
	}
	return s
}

// Popup makes the options while they show: fn gets their panel, to
// style, and makes them with Item. place places them, below the trigger
// by default, at least as wide as it.
func (s *SelectParts[T]) Popup(fn func(panel Element), place ...Placement) {
	e := s.p.e
	s.p.popup(RoleListBox, func(panel Element) {
		clear(s.items)
		s.hi.Set(0)
		panel.baseStyle(style.MinWidth(e.n(s.Trigger.id).w))
		if s.many != nil {
			e.x(panel.id).states |= platform.AccessMultiselectable
		}
		fn(panel)
	}, place)
}

// Item returns the option choosing value, which the app styles and
// fills, and names with Label: Checked while selected holds value.
// Assistive technology reads the option with the focus as selected, or
// the one chosen while none has it; of a select choosing several, those
// chosen.
func (s *SelectParts[T]) Item(value T) Element {
	if s.many != nil {
		return s.manyItem(value)
	}
	el := s.p.item(RoleOption, func() { setByUser(s.p.e, s.Trigger.id, s.selected, value) }).
		Checked(func() bool { return s.selected.Get() == value })
	id := el.id
	s.items[id] = value
	OnCleanup(func() {
		// Made in a For or Show of the popup, it goes before the popup.
		if v, ok := s.items[id]; ok && v == value {
			delete(s.items, id)
		}
	})
	el.OnFocus(func(in bool) {
		if in {
			s.hi.Set(id)
		} else if s.hi.Peek() == id {
			s.hi.Set(0)
		}
	})
	el.AccessSelected(func() bool {
		if s.none.Get() {
			return s.selected.Get() == value
		}
		return s.isHi.Is(id)
	})
	return el
}

// manyItem is Item of a select choosing several: choosing it adds value
// to those chosen, or takes it out.
func (s *SelectParts[T]) manyItem(value T) Element {
	chosen := func() bool { return slices.Contains(s.many.Get(), value) }
	el := s.p.item(RoleOption, func() { s.toggle(value) }).Checked(chosen)
	id := el.id
	s.items[id] = value
	OnCleanup(func() {
		if v, ok := s.items[id]; ok && v == value {
			delete(s.items, id)
		}
	})
	return el.AccessSelected(chosen)
}

// toggle adds value to the values chosen, or takes it out, keeping them
// in the order of the options, and those not among them after, each once.
func (s *SelectParts[T]) toggle(value T) {
	was := s.many.Peek()
	on := !slices.Contains(was, value)
	s.p.sort()
	in := make(map[T]bool, len(was)+1)
	for _, v := range was {
		in[v] = true
	}
	in[value] = on
	next := make([]T, 0, len(was)+1)
	add := func(v T) {
		if in[v] {
			next = append(next, v)
			in[v] = false // once
		}
	}
	if s.order != nil {
		s.order(add)
	} else {
		for _, it := range s.p.items {
			if v, ok := s.items[it.id]; ok {
				add(v)
			}
		}
	}
	for _, v := range was {
		add(v)
	}
	s.many.Set(next)
	s.p.e.userChanged(s.Trigger.id)
}

// Open reports whether the options show, and a binding reading it
// follows it.
func (s *SelectParts[T]) Open() bool { return s.p.open.Get() }

// Close closes the options.
func (s *SelectParts[T]) Close() { s.p.open.Set(false) }
