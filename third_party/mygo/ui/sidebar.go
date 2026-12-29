package ui

import (
	"strings"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// sidebarLooks are the looks of the widgets of this file, under the app's, made
// as the first is.
type sidebarLooks struct{ sidebarStyle, sectionStyle, sectionHead, itemStyle, itemChosenFocused, itemChosen, badgeStyle style.Attr }

var sidebarLooksMade *sidebarLooks

func sidebarLooksOf() *sidebarLooks {
	return looks(&sidebarLooksMade, func() *sidebarLooks {
		return &sidebarLooks{
			sidebarStyle: style.Of(style.Overflow(style.Scroll), style.Padding(10), style.Gap(2), style.Background(style.Palette.Surface), style.NoShrink(true)),
			sectionStyle: style.Of(style.Gap(2), style.NoShrink(true)),
			sectionHead:  style.Of(style.Direction(style.Horizontal), style.Align(style.Center), style.Padding(4, 8), themedRadius(6), style.NoShrink(true)),
			itemStyle: style.Of(style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(8), style.Padding(6, 8), themedRadius(6), style.NoShrink(true),
				style.NoWrap(true), style.Hover(style.Background(style.Palette.SurfaceHover))),
			// An item chosen: in the accent while the sidebar has the focus, in
			// gray otherwise, as AppKit's.
			itemChosenFocused: style.Of(style.Background(style.Palette.Accent), style.TextColor(style.Palette.AccentText),
				style.Hover(style.Background(style.Palette.Accent))),
			itemChosen: style.Of(style.Background(style.Palette.SurfacePressed), style.Hover(style.Background(style.Palette.SurfacePressed))),
			badgeStyle: style.Of(style.Padding(0, 6), style.Radius(999), style.Background(style.Palette.Text.Alpha(0.1)), style.NoShrink(true), style.NoWrap(true)),
		}
	})
}

// sidebarState is a sidebar's: the ID of its item chosen, whether it has
// the focus, and what was typed of an item's first letters, when.
type sidebarState struct {
	e *engine
	// id is the sidebar's element, whose OnChange its choices run.
	id       nodeID
	selected *Signal[string]
	sel      *Selector[string]
	focused  *Signal[bool]
	typed    string
	typedAt  time.Time
}

func (s *sidebarState) describe(n *platform.AccessNode) { n.States |= platform.AccessSelectable }

// activeNode is the item chosen, which has the focus for assistive
// technology while the sidebar has it, as a list's row chosen does.
func (s *sidebarState) activeNode() nodeID {
	var at nodeID
	sel := s.selected.Peek()
	s.e.eachShown(s.id, func(n nodeID) {
		if x := s.e.ext[n]; at == 0 && x != nil {
			if it, ok := x.widget.(*sidebarItem); ok && it.sb == s && it.id == sel {
				at = n
			}
		}
	})
	return at
}

// sidebarItem is an item's: its ID, its label and how deep it is.
type sidebarItem struct {
	id, label string
	level     int
	sb        *sidebarState
}

// accessFocus chooses the item, assistive technology focusing it, as the
// keys would: its sidebar takes the focus for it.
func (it *sidebarItem) accessFocus(e *engine, id nodeID) bool {
	if it.sb == nil || e.disabledIn(id, 0) {
		return false
	}
	for p := e.n(id).parent; p != 0; p = e.n(p).parent {
		if x := e.ext[p]; x != nil && x.widget == it.sb {
			e.setFocus(p, true)
			break
		}
	}
	e.handle(func() { setByUser(e, it.sb.id, it.sb.selected, it.id) })
	e.reveal(id)
	return true
}

func (it *sidebarItem) describe(n *platform.AccessNode) {
	n.Level = it.level
	if it.sb != nil {
		// Chosen among the others, focusing it choosing it (accessFocus).
		n.States |= platform.AccessSelectable | platform.AccessFocusable
	}
}

// sidebarSection is a section's header: whether it is open, nil for
// always.
type sidebarSection struct{ open *Signal[bool] }

// sidebarSectionRow is the row holding a section's header beside its
// action (SidebarSectionOptions.Action).
type sidebarSectionRow struct{}

// isSectionHead says a widget is a section's header, or the row holding it.
func isSectionHead(w any) bool {
	switch w.(type) {
	case *sidebarSection, sidebarSectionRow:
		return true
	}
	return false
}

func (s *sidebarSection) describe(n *platform.AccessNode) {
	n.Level = 1
	if s.open != nil {
		n.States |= platform.AccessExpandable
		if s.open.Peek() {
			n.States |= platform.AccessExpanded
		}
	}
}

// Sidebar returns a sidebar of the sections and the items that fn makes
// (SidebarSection, SidebarItem), as Finder's and Mail's, scrolling when
// they do not fit: a click chooses an item, whose ID selected holds, and
// while the sidebar has the focus, Up and Down choose among its items, as
// do Home, End and typing the first letters of an item. It is one stop of
// Tab. Give it a width:
//
//	ui.Sidebar(app.mailbox, func() {
//		ui.SidebarSection("Mailboxes", app.mailboxesOpen, func() {
//			ui.SidebarItem("inbox", inboxIcon, "Inbox").Children(func() {
//				ui.Badge("12")
//			})
//			ui.SidebarItem("sent", sentIcon, "Sent")
//		})
//	}).Style(s.Width(220))
//
// Choosing an item changes two items' looks: the one chosen and the one
// it leaves. Assistive technology sees a tree, whose sections hold their
// items.
func Sidebar(selected *Signal[string], fn func()) Element {
	c := cur()
	e := c.e
	el := c.add(kindBox).baseStyle(sidebarLooksOf().sidebarStyle).Focusable().Role(RoleTree)
	st := &sidebarState{e: e, id: el.id, selected: selected, sel: NewSelector[string](selected), focused: NewSignal(false)}
	e.x(el.id).widget = st
	el.OnFocus(func(on bool) { st.focused.Set(on) })
	el.OnKey(func(k KeyEvent) bool { return st.key(e, el.id, k) })
	el.Children(fn)
	return el
}

type sidebarEntry struct {
	node     nodeID
	item     *sidebarItem
	disabled bool
}

// items returns the items of the sidebar shown, in order.
func (s *sidebarState) items(e *engine, id nodeID) []sidebarEntry {
	var out []sidebarEntry
	var walk func(nodeID, bool)
	walk = func(n nodeID, disabled bool) {
		f := e.n(n).flags
		if f&(flagHidden|flagExiting) != 0 {
			return
		}
		disabled = disabled || f&flagDisabled != 0
		if x := e.ext[n]; x != nil {
			if it, ok := x.widget.(*sidebarItem); ok && it.sb == s {
				out = append(out, sidebarEntry{node: n, item: it, disabled: disabled})
			}
		}
		e.eachChildInOrder(n, func(c nodeID) { walk(c, disabled) })
	}
	walk(id, e.disabledIn(id, 0))
	return out
}

// key chooses among the items with the arrows, Home, End and the first
// letters of an item, and leaves the sidebar with Tab.
func (s *sidebarState) key(e *engine, id nodeID, k KeyEvent) bool {
	if k.Key == KeyTab && k.Mods&^Shift == 0 {
		e.focusPast(id, k.Mods&Shift != 0)
		return true
	}
	if k.Mods&^Shift != 0 {
		return false
	}
	items := s.items(e, id)
	at := -1
	for i, it := range items {
		if it.item.id == s.selected.Peek() {
			at = i
		}
	}
	nextEnabled := func(from, step int) int {
		for i := from; i >= 0 && i < len(items); i += step {
			if !items[i].disabled {
				return i
			}
		}
		return -1
	}
	to := -1
	switch k.Key {
	case KeyDown:
		to = nextEnabled(at+1, 1)
	case KeyUp:
		if at < 0 {
			to = nextEnabled(0, 1)
		} else {
			to = nextEnabled(at-1, -1)
		}
	case KeyHome:
		to = nextEnabled(0, 1)
	case KeyEnd:
		to = nextEnabled(len(items)-1, -1)
	default:
		// A letter a shortcut of the window takes is the shortcut's.
		ch := keyLetter(k.Key)
		if ch == 0 || len(items) == 0 || e.shortcutTakes(k) {
			return false
		}
		now := e.clock()
		if now.Sub(s.typedAt) > typePause {
			s.typed = ""
		}
		s.typed += string(ch)
		s.typedAt = now
		// From the item after the one chosen, round to it: the same letter
		// again goes to the next item starting with it.
		typed, start := s.typed, at
		if strings.Count(typed, typed[:1]) == len(typed) {
			typed = typed[:1]
		} else if at >= 0 {
			start = at - 1
		}
		for d := 1; d <= len(items); d++ {
			j := (start + d + len(items)) % len(items)
			if !items[j].disabled && strings.HasPrefix(strings.ToLower(items[j].item.label), typed) {
				to = j
				break
			}
		}
	}
	if to >= 0 && to < len(items) {
		setByUser(e, id, s.selected, items[to].item.id)
		e.reveal(items[to].node)
	} else if (k.Key == KeyDown || k.Key == KeyUp) && at >= 0 && !items[at].disabled {
		e.reveal(items[at].node)
	}
	return true
}

// keyLetter returns the letter or digit a key types, lowercase, 0 for
// other keys.
func keyLetter(k Key) rune {
	switch {
	case k >= KeyA && k <= KeyZ:
		return 'a' + rune(k-KeyA)
	case k >= Key0 && k <= Key9:
		return '0' + rune(k-Key0)
	}
	return 0
}

// sectionArrow is the arrow of a SidebarSection's title, which shows as
// the pointer rests on the title.
var sectionArrow = &lazyStyle{make: func() style.Attr {
	return style.Of(style.Width(16), style.Height(16), style.NoShrink(true), style.Opacity(0),
		style.GroupHover(style.Opacity(1)))
}}

// SidebarSection returns a section of a Sidebar under title (a string, or
// a function, signal or memo giving one), holding the items fn makes while
// open is true, as Finder's: a click on the title shows and hides them, as
// does its arrow, which shows as the pointer rests on the title. A nil open
// keeps the section open.
func SidebarSection[V StringValue](title V, open *Signal[bool], fn func()) Element {
	return SidebarSectionWith(title, open, SidebarSectionOptions{}, fn)
}

// SidebarSectionOptions are what a SidebarSectionWith adds to a
// SidebarSection.
type SidebarSectionOptions struct {
	// Action, when set, is a small button at the end of the title, as
	// the + by which Mail adds a mailbox to a section.
	Action *SidebarAction
}

// SidebarAction is a button on a SidebarSection's title: Icon drawn,
// named Label for assistive technology and its tooltip. A click on it
// runs OnClick, and leaves the section as it was.
type SidebarAction struct {
	Icon    *SVG
	Label   string
	OnClick func()
}

// SidebarSectionWith is SidebarSection with options, as a button on
// its title.
func SidebarSectionWith[V StringValue](title V, open *Signal[bool], o SidebarSectionOptions, fn func()) Element {
	c := cur()
	e := c.e
	st := sidebarLooksOf().sectionStyle
	if e.n(c.parent).first != 0 {
		st = style.Of(st, style.Padding(12, 0, 0, 0))
	}
	sec := c.add(kindBox).baseStyle(st)
	sec.Children(func() {
		var head Element
		if a := o.Action; a != nil {
			// Beside the title, not in it: a tree item reads as one, so a
			// button in it would be lost to assistive technology, and its
			// click would fold the section.
			row := Row().Style(style.Align(style.Center), style.NoShrink(true))
			// The items under it count it as their section's header.
			e.x(row.node()).widget = sidebarSectionRow{}
			row.Children(func() {
				head = c.add(kindBox).baseStyle(sidebarLooksOf().sectionHead).Style(style.Grow(1)).Role(RoleTreeItem).Label(title)
				Box().Style(style.Width(18), style.Height(18), style.Margin(0, 4, 0, 0), style.Radius(4), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true),
					style.Hover(style.Background(style.Palette.SurfaceHover)), style.Pressed(style.Background(style.Palette.SurfacePressed))).
					Role(RoleButton).Label(a.Label).Tooltip(a.Label).OnClick(func() {
					if a.OnClick != nil {
						a.OnClick()
					}
				}).Children(func() {
					if a.Icon != nil {
						Icon(a.Icon).Style(style.Width(14), style.Height(14), style.TextColor(style.Palette.TextMuted))
					}
				})
			})
		} else {
			head = c.add(kindBox).baseStyle(sidebarLooksOf().sectionHead).Role(RoleTreeItem).Label(title)
		}
		e.x(head.id).widget = &sidebarSection{open: open}
		head.Children(func() {
			Text(title).Style(style.FontSize(func() float32 { return max(head.fontSize()-1, 1) }), style.FontWeight(style.Semibold),
				style.TextColor(style.Palette.TextMuted), style.Grow(1), style.SingleLine(true))
			if open != nil {
				// Shown while the title is hovered: a group style, which
				// no binding runs for.
				arrow := c.add(kindBox).baseStyle(sectionArrow.get())
				arrow.Draw(func(p *Painter, r Rect) {
					dir := chevronRight
					if open.Peek() {
						dir = chevronDown
					}
					p.Icon(navIcon(e.along(arrow.id, dir)), Rect{r.X + 2, r.Y + 2, r.W - 4, r.H - 4}, style.Palette.TextMuted)
				})
				Effect(func() { open.Get(); arrow.Repaint() })
			}
		})
		if open == nil {
			fn()
			return
		}
		head.Group()
		head.OnClick(func() { open.Set(!open.Peek()) })
		Effect(func() { open.Get(); e.mark(head.id, dirtyAccess) })
		Show(open, fn)
	})
	return sec
}

// SidebarItem returns an item of a Sidebar choosing id, showing label (a
// string, or a function, signal or memo giving one) after icon, nil for
// none. Add to it with Children, as a Badge.
func SidebarItem[V StringValue](id string, icon *SVG, label V) Element {
	c := cur()
	e := c.e
	// Named by what it shows, as a Badge after its label.
	el := c.add(kindBox).baseStyle(sidebarLooksOf().itemStyle).Role(RoleTreeItem)
	it := &sidebarItem{id: id, level: 1}
	bindString(label, func(s string) {
		if el.node() != 0 {
			it.label = s
		}
	})
	e.x(el.id).widget = it
	sb, _ := widgetOf[*sidebarState](e, c.parent)
	for p := c.parent; p != 0; p = e.n(p).parent {
		if x := e.ext[p]; x != nil {
			if _, ok := x.widget.(*sidebarState); ok {
				break
			}
		}
		// The sections around it, by their headers.
		for k := e.n(p).first; k != 0; k = e.n(k).next {
			if x := e.ext[k]; x != nil {
				if isSectionHead(x.widget) {
					it.level++
					break
				}
			}
		}
	}
	it.sb = sb
	chosen := func() bool { return false }
	if sb != nil {
		chosen = func() bool { return sb.sel.Is(id) }
		el.OnClick(func() { setByUser(e, sb.id, sb.selected, id) })
		el.Checked(chosen)
		el.Style(style.Dynamic(func() style.Attr {
			if !sb.sel.Is(id) {
				return style.Attr{}
			}
			if sb.focused.Get() {
				return sidebarLooksOf().itemChosenFocused
			}
			return sidebarLooksOf().itemChosen
		}))
	}
	el.Children(func() {
		if icon != nil {
			Icon(icon).Style(style.Dynamic(func() style.Attr {
				if chosen() && sb.focused.Get() {
					return style.Of(style.Width(16), style.Height(16), style.TextColor(style.Palette.AccentText))
				}
				return style.Of(style.Width(16), style.Height(16), style.TextColor(style.Palette.Accent))
			}))
		}
		Text(label).Style(style.Grow(1), style.SingleLine(true))
	})
	return el
}

// Badge returns a short text in a pill, as a count of unread messages
// beside a sidebar's item: a string, or a function, signal or memo giving
// one.
func Badge[V StringValue](text V) Element {
	c := here()
	el := c.add(kindBox).baseStyle(sidebarLooksOf().badgeStyle)
	el.Children(func() {
		Text(text).Style(style.FontSize(func() float32 { return max(el.fontSize()-2, 1) }), style.SingleLine(true))
	})
	return el
}
