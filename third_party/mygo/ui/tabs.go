package ui

import (
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// choiceLooks are the looks of tabs and segmented controls, under the
// app's.
type choiceLooks struct{ tabList, tab, segmented, segment style.Attr }

var choiceLooksMade *choiceLooks

func choiceLooksOf() *choiceLooks {
	return looks(&choiceLooksMade, func() *choiceLooks {
		return &choiceLooks{
			tabList: style.Of(style.Direction(style.Horizontal), style.Align(style.Stretch), style.Gap(4), style.NoShrink(true)),
			tab: style.Of(
				style.Direction(style.Horizontal), style.Align(style.Center), style.Padding(8, 12), themedRadius(6), style.NoShrink(true),
				style.TextColor(style.Palette.TextMuted),
				style.Hover(style.TextColor(style.Palette.Text)),
				style.Checked(style.TextColor(style.Palette.Text), style.FontWeight(style.Semibold)),
			),
			segmented: style.Of(
				style.Direction(style.Horizontal), style.Align(style.Stretch), style.Padding(2), style.Gap(2), themedRadius(6), style.NoShrink(true),
				style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
			),
			segment: style.Of(
				style.Direction(style.Horizontal), style.Align(style.Center), style.Justify(style.Center), style.Padding(4, 12), themedRadius(4),
				style.NoShrink(true),
				style.Hover(style.Background(style.Palette.SurfaceHover)),
				style.Pressed(style.Background(style.Palette.SurfacePressed)),
				style.Checked(style.Background(style.LightDark(style.Palette.Background, style.Palette.SurfacePressed)),
					style.Shadow(style.BoxShadow{Y: 1, Blur: 2, Color: style.RGBA(0, 0, 0, 0.12)})),
			),
		}
	})
}

// ChoiceElement is a row of choices, of which one is chosen: Tabs and
// Segmented. Choice returns the element of a choice, to disable it or
// style it.
type ChoiceElement struct {
	Element
	items []Element
}

// Choice returns the element of choice i.
func (ch *ChoiceElement) Choice(i int) Element {
	if i < 0 || i >= len(ch.items) {
		return Element{}
	}
	return ch.items[i]
}

// Tabs returns a row of tabs showing labels, of which selected is the
// index of the one chosen. A click chooses a tab, as do the arrows, Home
// and End while one has the keyboard focus, which follows the choice,
// past the tabs disabled. Show the chosen tab's content with TabPanels:
//
//	tab := ui.NewSignal(0)
//	ui.Tabs(tab, "General", "Appearance", "Advanced")
//	ui.TabPanels(tab, app.general, app.appearance, app.advanced)
//
// Assistive technology sees a tab list, whose tab chosen is checked.
func Tabs(selected *Signal[int], labels ...string) *ChoiceElement {
	c := cur()
	l := choiceLooksOf()
	ch := choices(c, selected, labels, l.tabList, l.tab, RoleTabList, RoleTab)
	e := c.e
	for _, tab := range ch.items {
		id := tab.id
		// The line under the tab chosen.
		tab.Draw(func(p *Painter, r Rect) {
			if e.n(id).state&stateChecked != 0 {
				p.Fill(Rect{r.X + 6, r.Y + r.H - 2, r.W - 12, 2}, style.Palette.Accent, 1)
			}
		})
	}
	return ch
}

// TabPanels shows panels[i] for the index i that selected holds, as the
// content of Tabs: when the choice changes, the elements of the panel
// shown go and those of the one chosen are made.
func TabPanels(selected Reader[int], panels ...func()) Element {
	el := Column().baseStyle(style.Grow(1), style.MinWidth(0), style.MinHeight(0)).Role(RoleTabPanel)
	el.Children(func() {
		Dynamic(func() {
			i := selected.Get()
			if i >= 0 && i < len(panels) {
				reactive.Untrack(func() struct{} { panels[i](); return struct{}{} })
			}
		})
	})
	return el
}

// Segmented returns a segmented control showing labels, of which selected
// is the index of the one chosen, as a switch between views: a click
// chooses a segment, as do the arrows while it has the focus. Assistive
// technology sees a radio group; name it with Label. FillEqually makes it
// as wide as its parent, its segments sharing the width.
//
//	ui.Segmented(app.view, "List", "Grid").Label("View")
func Segmented(selected *Signal[int], labels ...string) *ChoiceElement {
	c := cur()
	l := choiceLooksOf()
	return choices(c, selected, labels, l.segmented, l.segment, RoleRadioGroup, RoleRadio)
}

// FillEqually makes a Segmented as wide as its parent's content, and
// shares the width equally among its segments.
func (ch *ChoiceElement) FillEqually() *ChoiceElement {
	ch.Style(style.Width(style.Fill))
	for _, s := range ch.items {
		// From no width, so that they share it all equally.
		s.Style(style.Width(0), style.Grow(1), style.MaxLines(1))
	}
	return ch
}

// choices makes a row of choices, labeled labels.
func choices(c *Context, selected *Signal[int], labels []string, rowStyle, itemStyle style.Attr, role, itemRole AccessRole) *ChoiceElement {
	cb := newChoiceBase(c, selected, role, itemRole)
	row := cb.row.baseStyle(rowStyle)
	ch := &ChoiceElement{Element: row}
	row.Children(func() {
		for _, label := range labels {
			item := cb.item().baseStyle(itemStyle).Label(label)
			item.Children(func() { Text(label).Style(style.SingleLine(true)) })
		}
	})
	ch.items = cb.items
	return ch
}

// choiceBase is a row of choices without a look, of which one is chosen:
// a click chooses one, the arrows the one before or after, round, Home
// and End the first and last, past those disabled, and the focus
// follows. A choice's index is its place among the choices in the row,
// which follows them as a For makes them, moves them and takes them away.
type choiceBase struct {
	c        *Context
	selected *Signal[int]
	sel      *Selector[int]
	row      Element
	// items are the choices, in the order of the row once sorted says
	// so; places wakes what read a choice's place as the places change.
	items    []Element
	sorted   bool
	places   *reactive.Signal[int]
	itemRole AccessRole
	// What tabs that move and close set (TabsParts.Reorder, OnClose), so
	// that those that do neither link none of it: reorder moves a tab,
	// made makes each tab drag, and closeAt closes the tab at an index,
	// from the keyboard or not.
	reorder func(from, to int)
	made    func(tab Element)
	closeAt func(i int, keys bool)
}

func newChoiceBase(c *Context, selected *Signal[int], role, itemRole AccessRole) *choiceBase {
	cb := &choiceBase{c: c, selected: selected, sel: NewSelector[int](selected), itemRole: itemRole, sorted: true}
	// The choices' bindings read it, and what makes and moves them
	// writes it, as they are made.
	cb.places = reactive.NewSignal(0).OwnedWrite()
	// One stop of Tab, on the choice, as WAI-ARIA's tabs and radio
	// groups are: the arrows move among them.
	cb.row = c.add(kindBox).baseStyle(style.Direction(style.Horizontal), style.Align(style.Center), style.NoShrink(true)).Role(role).FocusGroup(Horizontal | Vertical)
	e := c.e
	// A For inside the row tells it of its rows (rowsPlaced).
	e.x(cb.row.id).widget = cb
	if rowsPlaced == nil {
		rowsPlaced = (*engine).choicesPlaced
	}
	cb.row.OnKey(func(k KeyEvent) bool {
		if k.Mods != 0 {
			return false
		}
		cb.sort()
		at := -1
		for i, it := range cb.items {
			if it.id == e.focused {
				at = i
			}
		}
		if at < 0 {
			return false
		}
		switch e.lineKey(cb.row.id, k.Key) {
		case KeyRight, KeyDown:
			cb.choose(at+1, 1, true)
		case KeyLeft, KeyUp:
			cb.choose(at-1, -1, true)
		case KeyHome:
			cb.choose(0, 1, true)
		case KeyEnd:
			cb.choose(len(cb.items)-1, -1, true)
		case KeyDelete, KeyBackspace:
			if cb.closeAt == nil {
				return false
			}
			cb.closeAt(at, true)
		default:
			return false
		}
		return true
	})
	return cb
}

// item makes a choice, in the current parent: its index is its place
// among the choices in the row.
func (cb *choiceBase) item() Element {
	e := cb.c.e
	item := here().add(kindBox).baseStyle(keptRow.get()).Focusable().Role(cb.itemRole)
	id := item.id
	cb.items = append(cb.items, item)
	if !cb.last(id) {
		// Made before others, whose places it moves.
		cb.moved()
	}
	OnCleanup(cb.moved)
	item.Checked(func() bool { return cb.sel.Is(cb.place(id)) })
	item.OnClick(func() { cb.choose(cb.index(id), 1, false) })
	if cb.itemRole == RoleRadio {
		// A segmented control's: segments, to assistive technology too,
		// as AppKit's subrole AXSegment says.
		e.x(id).states |= accessSegment
	}
	if cb.made != nil {
		cb.made(item)
	}
	return item
}

// last reports whether nothing comes after id in the row.
func (cb *choiceBase) last(id nodeID) bool {
	e := cb.c.e
	for p := id; p != 0 && p != cb.row.id; p = e.n(p).parent {
		if e.n(p).next != 0 {
			return false
		}
	}
	return true
}

// moved says the choices' places may have changed: one came before
// others, went, or a For moved its rows.
func (cb *choiceBase) moved() {
	if cb.row.node() == 0 {
		return
	}
	cb.sorted = false
	cb.places.Set(cb.places.Peek() + 1)
}

// choicesPlaced tells the row of choices a For is in, if it is in one,
// that its rows came, went or moved (rowsPlaced).
func (e *engine) choicesPlaced(id nodeID) {
	for p := id; p != 0; p = e.n(p).parent {
		if x := e.ext[p]; x != nil {
			if cb, ok := x.widget.(*choiceBase); ok {
				cb.moved()
				return
			}
		}
	}
}

// sort puts the choices in the order of the row, without those gone or
// going.
func (cb *choiceBase) sort() {
	if cb.sorted {
		return
	}
	cb.sorted = true
	e := cb.c.e
	made := make(map[nodeID]Element, len(cb.items))
	for _, it := range cb.items {
		if it.node() != 0 {
			made[it.id] = it
		}
	}
	items := make([]Element, 0, len(made))
	var walk func(nodeID)
	walk = func(p nodeID) {
		for c := e.n(p).first; c != 0; c = e.n(c).next {
			n := e.n(c)
			if n.flags&(flagRemoved|flagExiting) != 0 {
				continue
			}
			if it, ok := made[c]; ok {
				items = append(items, it)
			} else if n.first != 0 {
				walk(c)
			}
		}
	}
	if cb.row.node() != 0 {
		walk(cb.row.id)
	}
	cb.items = items
}

// index returns the place of the choice id among the choices, -1 for one
// gone.
func (cb *choiceBase) index(id nodeID) int {
	cb.sort()
	for i, it := range cb.items {
		if it.id == id {
			return i
		}
	}
	return -1
}

// place is index for a binding, which runs again as the places change.
func (cb *choiceBase) place(id nodeID) int {
	cb.places.Get()
	return cb.index(id)
}

// choose chooses choice i, or the first after it by by that is not
// disabled, round.
func (cb *choiceBase) choose(i, by int, keys bool) {
	e := cb.c.e
	cb.sort()
	n := len(cb.items)
	for range n {
		i = (i%n + n) % n
		if cb.items[i].node() != 0 && e.n(cb.items[i].id).flags&flagDisabled == 0 {
			setByUser(e, cb.row.id, cb.selected, i)
			if keys {
				e.setFocus(cb.items[i].id, true)
			}
			return
		}
		i += by
	}
}

// TabsParts are the parts of tabs without a look (TabsBase): List, the
// row of tabs, and the tabs, which Tab makes in it.
type TabsParts struct {
	// List is the row holding the tabs.
	List Element
	cb   *choiceBase
}

// TabsBase returns tabs without a look, of which selected is the index of
// the one chosen: List is their row, in which Tab makes each tab, in
// order, which the app styles and fills. A click chooses a tab, as do the
// arrows, Home and End while one has the keyboard focus, which follows
// the choice, past the tabs disabled. Assistive technology sees a tab
// list, whose tab chosen is checked; its Checked style shows it. Show the
// chosen tab's content with TabPanels. A tab's index is its place among
// the tabs in List, which a For making them keeps right as its items
// come, go and move; Reorder lets the user drag the tabs to other places,
// and OnClose close them. Tabs is TabsBase with the theme's look.
//
//	tabs := ui.TabsBase(tab)
//	tabs.List.Style(s.Direction(s.Horizontal), s.Gap(2)).Children(func() {
//		for _, name := range []string{"Code", "Issues"} {
//			tabs.Tab().Label(name).Style(tabStyle).Children(func() { ui.Text(name) })
//		}
//	})
func TabsBase(selected *Signal[int]) *TabsParts {
	cb := newChoiceBase(cur(), selected, RoleTabList, RoleTab)
	return &TabsParts{List: cb.row, cb: cb}
}

// Tab makes a tab, in List's children: its index is its place among the
// tabs there, 0 for the first.
func (t *TabsParts) Tab() Element { return t.cb.item() }

// SegmentedParts are the parts of a segmented control without a look
// (SegmentedBase): Group, the row of segments, and the segments, which
// Segment makes in it.
type SegmentedParts struct {
	// Group is the row holding the segments.
	Group Element
	cb    *choiceBase
}

// SegmentedBase returns a segmented control without a look, of which
// selected is the index of the segment chosen: Group is its row, in which
// Segment makes each segment, in order, which the app styles and fills. A
// click chooses a segment, as do the arrows while one has the focus.
// Assistive technology sees a radio group, which Label names, whose
// segment chosen is checked; its Checked style shows it. Segmented is
// SegmentedBase with the theme's look.
func SegmentedBase(selected *Signal[int]) *SegmentedParts {
	cb := newChoiceBase(cur(), selected, RoleRadioGroup, RoleRadio)
	return &SegmentedParts{Group: cb.row, cb: cb}
}

// Segment makes a segment, in Group's children: its index is its place
// among the segments there, 0 for the first.
func (s *SegmentedParts) Segment() Element { return s.cb.item() }
