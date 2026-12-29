package ui

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"weak"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// Menu is a menu being built, by the function given to ContextMenu,
// PopoverMenu, Element.Menu, MenuButton or PopoverMenuButton. The function
// runs each time the menu opens, reading the app's state as it is then;
// its items show in the order it adds them, and what they do is their
// OnClick. A menu drawn in the window follows the signals the function
// reads with Get while it shows: the function runs again as they change,
// and the rows of the items at the top that stay the same are kept, with
// what their Content holds, as a field filtering the items after it. The
// system's menus do not change as they show:
//
//	row.ContextMenu(func(m *ui.Menu) {
//		m.Item("Open").Shortcut(ui.Cmd, ui.KeyO).OnClick(app.open)
//		m.Item("Pinned").Checked(app.pinned.Peek()).OnClick(app.togglePin)
//		m.Separator()
//		m.Submenu("Move to", func(m *ui.Menu) {
//			for _, f := range folders {
//				m.Item(f).OnClick(func() { app.move(f) })
//			}
//		})
//		m.Item("Delete…").Danger().Disabled(app.locked.Peek()).OnClick(app.confirmDelete)
//	})
type Menu struct {
	items []*MenuItem
	// maxWidth is the widest the menu is drawn (MaxWidth), set when
	// maxSet, 0 for no limit.
	maxWidth float32
	maxSet   bool
	// style is the app's look of the panel drawn, over the theme's
	// (Style); styled says it has one.
	style  style.Attr
	styled bool
	// itemStyle styles the rows of its items over the theme's look
	// (ItemStyle, PopoverMenuButtonOptions.Item), when itemStyled;
	// sepStyle its separators (SeparatorStyle,
	// PopoverMenuButtonOptions.Separator), when sepStyled.
	itemStyle  style.Attr
	itemStyled bool
	sepStyle   style.Attr
	sepStyled  bool
	// e and owner are the window and the element the menu opened on, for
	// EditItems.
	e     *engine
	owner nodeID
}

// MenuItem is an item of a Menu. Its methods set it up and return it, for
// chaining.
type MenuItem struct {
	label, subtitle, trailing, tooltip string
	kind                               platform.MenuItemType
	checked, disabled, danger          bool
	mods                               Modifiers
	key                                Key
	onClick                            func()
	sub                                *Menu
	icon                               *platform.MenuIcon
	iconColor                          style.Color
	content                            func(MenuItemContent)
	id                                 string
	onHighlight                        func(on bool)
	// command is the editing command the item does (EditItems).
	command string
}

func (m *Menu) add(label string, kind platform.MenuItemType) *MenuItem {
	it := &MenuItem{label: label, kind: kind}
	m.items = append(m.items, it)
	return it
}

// Item adds an item showing label.
func (m *Menu) Item(label string) *MenuItem { return m.add(label, platform.MenuItemNormal) }

// Separator adds a line between groups of items.
func (m *Menu) Separator() { m.add("", platform.MenuItemSeparator) }

// Submenu adds an item showing label that opens a submenu, which build
// fills.
func (m *Menu) Submenu(label string, build func(m *Menu)) *MenuItem {
	it := m.add(label, platform.MenuItemSubmenu)
	it.sub = &Menu{e: m.e, owner: m.owner, style: m.style, styled: m.styled, itemStyle: m.itemStyle, itemStyled: m.itemStyled, sepStyle: m.sepStyle, sepStyled: m.sepStyled}
	build(it.sub)
	return it
}

// MaxWidth keeps the menu, as drawn in the window, at most w DIPs wide:
// labels too long for it end with an ellipsis. Its submenus take it,
// unless they set their own (0 for none). The system's menus take no
// width from it.
func (m *Menu) MaxWidth(w float32) *Menu {
	m.maxWidth, m.maxSet = w, true
	return m
}

// panelStyle styles the panel of m and of its submenus with st, under the
// styles they were given.
func (m *Menu) panelStyle(st style.Attr) {
	if m == nil {
		return
	}
	m.style, m.styled = style.Of(st, m.style), true
	for _, it := range m.items {
		it.sub.panelStyle(st)
	}
}

// item styles the rows of m's items, and of its submenus', with st over
// the theme's look, under the styles they were given.
func (m *Menu) item(st style.Attr) {
	if m == nil {
		return
	}
	m.itemStyle, m.itemStyled = style.Of(st, m.itemStyle), true
	for _, it := range m.items {
		it.sub.item(st)
	}
}

// separator styles the separators of m, and of its submenus, with st
// over the theme's look, under the styles they were given.
func (m *Menu) separator(st style.Attr) {
	if m == nil {
		return
	}
	m.sepStyle, m.sepStyled = style.Of(st, m.sepStyle), true
	for _, it := range m.items {
		it.sub.separator(st)
	}
}

// Style styles the panel of the menu as drawn in the window, over the
// theme's look, and those of its submenus made after it: a radius,
// colors, or the motion it shows and goes with (Animate, Enter and Exit;
// without them it shows and goes at once). The system's menus take no
// style from it.
//
//	m.Style(s.Radius(12), ui.Animate(&ui.Transition{Animation: ui.Snappy}), s.Enter(s.Opacity(0), s.Y(-4)))
func (m *Menu) Style(attrs ...style.Attr) *Menu {
	m.style, m.styled = style.Of(m.style, style.Of(attrs...)), true
	return m
}

// ItemStyle styles the row of each item of the menu as drawn in the
// window, over the theme's look and under the highlight, and those of
// its submenus made after it: a slimmer row, or other corners. The row
// keeps its content. The system's menus take no style from it.
//
//	m.ItemStyle(s.Padding(2, 8), s.Radius(6))
func (m *Menu) ItemStyle(attrs ...style.Attr) *Menu {
	m.itemStyle, m.itemStyled = style.Of(m.itemStyle, style.Of(attrs...)), true
	return m
}

// SeparatorStyle styles the line of each separator of the menu as drawn
// in the window, over the theme's look (1 DIP high in the Border color,
// with a margin of 4 above and below), and those of its submenus made
// after it: its color, or a margin setting it in from the panel's edges.
// The system's menus take no style from it.
//
//	m.SeparatorStyle(s.Margin(4, 8))
func (m *Menu) SeparatorStyle(attrs ...style.Attr) *Menu {
	m.sepStyle, m.sepStyled = style.Of(m.sepStyle, style.Of(attrs...)), true
	return m
}

// OnClick runs fn when the item is chosen, after the menu closed.
func (it *MenuItem) OnClick(fn func()) *MenuItem {
	it.onClick = fn
	return it
}

// Disabled grays the item out when d is true: it cannot be chosen.
func (it *MenuItem) Disabled(d bool) *MenuItem {
	it.disabled = d
	return it
}

// Checked shows a check mark by the item when on is true, as for a setting
// that choosing the item toggles.
func (it *MenuItem) Checked(on bool) *MenuItem {
	if it.sub == nil {
		it.kind, it.checked = platform.MenuItemCheckbox, on
	}
	return it
}

// Radio shows the item as one of a group choosing one setting, chosen
// when on is true.
func (it *MenuItem) Radio(on bool) *MenuItem {
	if it.sub == nil {
		it.kind, it.checked = platform.MenuItemRadio, on
	}
	return it
}

// Shortcut shows a key with modifiers by the item, as the shortcut doing
// the same, which the view handles itself (ui.Shortcut).
func (it *MenuItem) Shortcut(mods Modifiers, key Key) *MenuItem {
	it.mods, it.key = mods, key
	return it
}

// Subtitle shows s under the item's label, smaller.
func (it *MenuItem) Subtitle(s string) *MenuItem {
	it.subtitle = s
	return it
}

// Trailing shows s at the end of the item, before its shortcut, as a
// value beside a name. The system's menus show the label alone.
func (it *MenuItem) Trailing(s string) *MenuItem {
	it.trailing = s
	return it
}

// Danger shows the item in the theme's Danger color, as one that deletes
// or discards, in the menus drawn in the window: highlighted, in the
// Danger color where that is legible on the highlight, else in the
// highlight's text color.
func (it *MenuItem) Danger() *MenuItem {
	it.danger = true
	return it
}

// Tooltip shows s as the pointer or the keys rest on the item, as
// Element.Tooltip does, to say what it does, or why a disabled item
// cannot be chosen: the menus drawn in the window show it on every
// platform, the system's on macOS and Linux; assistive technology reads
// it as part of the item's description.
func (it *MenuItem) Tooltip(s string) *MenuItem {
	it.tooltip = s
	return it
}

// MenuIcon is the image of a menu item, as mygo.NewMenuIcon makes it of a
// PNG image, and mygo.NewMenuIconSVG of an SVG document.
type MenuIcon interface {
	PlatformMenuIcon() *platform.MenuIcon
}

// Icon shows an image before the item's label, one mygo.NewMenuIcon or
// mygo.NewMenuIconSVG made: make each once, not as the menu builds, and
// give it to the items that show it. A template image takes the color of
// the item's text, or its IconColor in the menus drawn in the window; one
// in its own colors keeps them. nil shows none. The system's menus show
// it as package mygo's items do (see mygo.NewMenuIcon), and browsers'
// show none; the menus drawn in the window show it on every platform, 16
// DIPs wide, the items without one of a menu where some have one lined
// up with them.
//
//	m.Item("Archive").Icon(archiveIcon).OnClick(app.archive)
func (it *MenuItem) Icon(icon MenuIcon) *MenuItem {
	it.icon = nil
	if icon != nil {
		it.icon = icon.PlatformMenuIcon()
	}
	if it.icon != nil && menuIconBitmap == nil {
		menuIconBitmap = decodeMenuIcon
	}
	return it
}

// IconColor draws the item's template icon (Icon) in c rather than in the
// color of its text, as a red trash can by Delete. While the item is
// highlighted, its icon takes the highlight's text color, as its label
// does. Only the menus drawn in the window show it: the system's tint
// template icons themselves.
//
//	m.Item("Delete").Icon(trashIcon).IconColor(s.Palette.Danger).OnClick(app.delete)
func (it *MenuItem) IconColor(c style.Color) *MenuItem {
	it.iconColor = c
	return it
}

// ID gives the item an identity of its own: in a menu drawn in the window
// it keys the item's row (Element.Key), and the highlight stays on the
// item of that ID as a combobox's options are made anew. Give the items
// of a menu different IDs; "" is none.
func (it *MenuItem) ID(id string) *MenuItem {
	it.id = id
	return it
}

// OnHighlight runs fn with true as the item takes the highlight of a menu
// drawn in the window, the pointer or the keys moving onto it, and with
// false as it loses it, another item taking it or the menu closing, also
// as the item is chosen, before its OnClick: the app can show what goes
// with the item the user is on, as a preview of a theme. The system's
// menus tell no highlight.
//
//	for _, th := range themes {
//		m.Item(th.Name).
//			OnHighlight(func(on bool) { app.preview(th, on) }).
//			OnClick(func() { app.setTheme(th) })
//	}
func (it *MenuItem) OnHighlight(fn func(on bool)) *MenuItem {
	it.onHighlight = fn
	return it
}

// Content makes what the item shows in place of its label and subtitle in
// the menus drawn in the window: fn makes the children of a column
// between the item's mark and icon and its Trailing text and shortcut,
// once as the menu opens, and again only as its row is made anew (Menu). Text in it takes the color of the item's label,
// which changes with the highlight; content tells it too. The item keeps
// its label: assistive technology reads it as the item's name, the
// letters typed go to it, and the system's menus show it, without the
// content.
//
//	m.Item("Download").Trailing("40%").Content(func(x ui.MenuItemContent) {
//		ui.Text("Download")
//		ui.ProgressBar(app.progress)
//	})
//
// The content is part of the item: a press on it chooses the item.
func (it *MenuItem) Content(fn func(content MenuItemContent)) *MenuItem {
	it.content = fn
	return it
}

// MenuItemContent is what an item's Content makes its content with.
type MenuItemContent struct {
	// Highlighted reads true while the pointer or the keys are on the
	// item.
	Highlighted Reader[bool]
	// Disabled is set when the item cannot be chosen.
	Disabled bool
}

// choosable reports whether the keys and the pointer stop at the item.
func (it *MenuItem) choosable() bool {
	return it.kind != platform.MenuItemSeparator && !it.disabled
}

// reached reports whether the keys and the pointer move onto the item in
// a drawn menu: one that cannot be chosen only where
// menusReachUnavailable.
func (it *MenuItem) reached() bool {
	return it.choosable() || it.kind != platform.MenuItemSeparator && menusReachUnavailable
}

// platformMenu returns the menu as the system's menus take it, its items
// numbered in byID.
func (m *Menu) platformMenu(byID *[]*MenuItem) *platform.Menu {
	pm := &platform.Menu{}
	for _, it := range m.items {
		*byID = append(*byID, it)
		p := &platform.MenuItem{
			ID: len(*byID), Type: it.kind, Label: it.label, Subtitle: it.subtitle,
			Enabled: !it.disabled, Visible: true, Checked: it.checked, ToolTip: it.tooltip,
			Accelerator: accelerator(it.mods, it.key), Icon: it.icon,
		}
		if it.sub != nil {
			p.Submenu = it.sub.platformMenu(byID)
		}
		pm.Items = append(pm.Items, p)
	}
	return pm
}

// MenuPresentation is how a window shows the menus of ContextMenu and
// Element.Menu.
type MenuPresentation uint8

const (
	// SystemMenus shows them as the system's menus, where the platform
	// has them.
	SystemMenus MenuPresentation = iota
	// PopoverMenus draws them in the window, as PopoverMenu does.
	PopoverMenus
)

// SetMenuPresentation sets how the window shows the menus of ContextMenu
// and Element.Menu. A menu drawn for them closes as the system's come
// back.
func (c *Context) SetMenuPresentation(p MenuPresentation) {
	e := c.e
	e.drawnMenus = p == PopoverMenus
	if t, _ := e.menuOpen.(*menuTrigger); t != nil && !t.drawn && !e.drawnMenus {
		t.close()
	}
}

// PopoverMenuOpen reports whether an element's menu shows drawn in the
// window: a PopoverMenu, a PopoverMenuButton's, or a ContextMenu's or
// Menu's while the window draws its menus, whichever element it is of.
// The menus the system shows do not count, nor those of MenuBase and
// ContextMenuBase, which have a signal of the app's. A binding, memo or
// effect reading it runs again as it changes: an app showing controls on
// the row under the pointer keeps them there until the menu opened from
// the row closes. Whether one button's menu shows is its
// PopoverMenuButtonOptions.Open.
func (c *Context) PopoverMenuOpen() bool {
	readWindowValue(&c.e.menuSig)
	t, _ := c.e.menuOpen.(*menuTrigger)
	return t != nil && t.dm != nil
}

// ContextMenu gives the element a context menu, which build fills as it
// opens. It opens where the element is clicked with the secondary button,
// or Control-clicked on macOS, and below the element for the menu key or
// Shift+F10 while it or an element inside it has the focus. The innermost
// element with a context menu takes the click. The system shows it, unless
// the window draws its menus (SetMenuPresentation) or the platform has no
// menus of its own.
func (el Element) ContextMenu(build func(m *Menu)) Element {
	return el.menuTrigger(build, false, false)
}

// PopoverMenu gives the element a context menu drawn in the window, with
// the theme's look, as ContextMenu does while the window draws its menus.
func (el Element) PopoverMenu(build func(m *Menu)) Element {
	return el.menuTrigger(build, true, false)
}

// Menu makes the element a menu button: a click, or Enter, Space, Up or
// Down while it has the focus, opens a menu below it that build fills.
// The system shows it, unless the window draws its menus.
func (el Element) Menu(build func(m *Menu)) Element {
	return el.menuTrigger(build, false, true)
}

// PopoverMenuButton makes the element a menu button whose menu is drawn
// in the window, as Menu does while the window draws its menus. Its
// options, at most one, place the menu elsewhere by the button, let the
// app open and close it, and style its panel and rows: the menu of a ⋯
// button at the window's end lines up with the button's end, and closes
// from an event of the app's:
//
//	more.PopoverMenuButton(build, ui.PopoverMenuButtonOptions{
//		Placement: ui.Placement{Align: s.End}, Open: app.moreOpen,
//	})
func (el Element) PopoverMenuButton(build func(m *Menu), options ...PopoverMenuButtonOptions) Element {
	if len(options) > 1 {
		panic("ui: PopoverMenuButton takes at most one PopoverMenuButtonOptions")
	}
	if len(options) == 0 {
		return el.menuTrigger(build, true, true)
	}
	return el.popoverMenuTrigger(build, &options[0])
}

// PopoverMenuButtonOptions are how a menu button whose menu is drawn in
// the window (PopoverMenuButton) shows it. The zero options show it below
// the button, lined up with its start, opened and closed by the user
// alone, with the theme's look.
type PopoverMenuButtonOptions struct {
	// Placement places the menu by the button as a Popover's panel is
	// placed: Side SideTop puts it above, SideRight after it, and Align
	// s.End lines it up with the button's end. Where the window has no
	// room, it goes to the other side. The zero Placement is below,
	// lined up with the start, 4 DIPs from the button.
	Placement Placement
	// Open, when set, is whether the menu shows, as MenuBase's open: the
	// button sets it as the user opens and closes the menu, and the app
	// opens the menu by setting it to true, or closes it by setting it to
	// false, as when what it acts on goes away in the background. A menu
	// the app opens takes the focus, with no item highlighted, and gives
	// it back as it closes. A disabled button opens none, setting it back
	// to false.
	Open *Signal[bool]
	// Panel styles the panel of the menu and of its submenus over the
	// theme's look, as Menu.Style does: an app's own surface, radius or
	// shadow.
	Panel style.Attr
	// Item styles the row of each item of the menu and of its submenus
	// over the theme's look, under the highlight, as Menu.ItemStyle
	// does: a slimmer row, or other corners. The row keeps its content.
	Item style.Attr
	// Separator styles the line of each separator of the menu and of its
	// submenus over the theme's look, as Menu.SeparatorStyle does: its
	// color, or a margin setting it in from the panel's edges.
	Separator style.Attr
}

// popoverMenuTrigger is PopoverMenuButton with options, linked only by
// apps passing them.
func (el Element) popoverMenuTrigger(build func(m *Menu), o *PopoverMenuButtonOptions) Element {
	if el.node() == 0 {
		return el
	}
	opts := *o
	if opts.Placement.Offset == 0 {
		opts.Placement.Offset = 4
	}
	t := el.menuTriggerWith(build, true, true, opts.Open)
	t.opts = &opts
	if opts.Open == nil {
		return el
	}
	e := el.c.e
	Watch(opts.Open.Get, func(on, _ bool) {
		switch {
		case on && t.dm == nil:
			if e.disabledIn(el.id, 0) {
				opts.Open.Set(false)
				return
			}
			t.show(Point{}, false)
		case !on && t.dm != nil:
			t.close()
		}
	})
	return el
}

// MenuButton returns a button showing label that opens a menu below it,
// which build fills (Element.Menu).
func MenuButton(label string, build func(m *Menu)) Element {
	return menuButton(label).Menu(build)
}

// PopoverMenuButton returns a button showing label that opens a menu
// drawn in the window below it (Element.PopoverMenuButton), with its
// options, at most one.
func PopoverMenuButton(label string, build func(m *Menu), options ...PopoverMenuButtonOptions) Element {
	return menuButton(label).PopoverMenuButton(build, options...)
}

// menuButton returns the button of a MenuButton, showing label and an
// arrow.
func menuButton(label string) Element {
	c := here()
	b := buttonBase(c).baseStyle(buttonStyle.get()).Label(label)
	b.Children(func() {
		if label != "" {
			Text(label).baseStyle(style.NoWrap(true), style.MaxLines(1))
		}
		dropArrow(c)
	})
	return b
}

// menuTrigger is an element opening a menu: its context menu, or the menu
// of a menu button.
type menuTrigger struct {
	el     Element
	build  func(m *Menu)
	drawn  bool
	button bool
	open   *Signal[bool]
	dm     *drawnMenu
	// opts are a PopoverMenuButton's options, nil for none.
	opts *PopoverMenuButtonOptions
}

func (el Element) menuTrigger(build func(m *Menu), drawn, button bool) Element {
	el.menuTriggerWith(build, drawn, button, nil)
	return el
}

// menuTriggerWith makes el open the menu, with open as whether it shows
// (a new signal for nil), and returns it (nil if el was not made).
func (el Element) menuTriggerWith(build func(m *Menu), drawn, button bool, open *Signal[bool]) *menuTrigger {
	id := el.node()
	if id == 0 {
		return nil
	}
	e := el.c.e
	if open == nil {
		open = NewSignal(false)
	}
	t := &menuTrigger{el: el, build: build, drawn: drawn, button: button, open: open}
	reactive.OnCleanup(t.close)
	if !button {
		x := e.x(id)
		x.moreOf().onMenu = t.openAt
		if e.n(id).kind == kindRun {
			// Its paragraph opens it where its words are (RichText),
			// built to tell whether it has items, then again as it shows:
			// an empty one leaves the menu around the text.
			x.runOf().menu = func(p Point, keys bool) bool {
				m := &Menu{e: e, owner: id}
				Untrack(func() struct{} { t.build(m); return struct{}{} })
				if len(m.items) == 0 {
					return false
				}
				t.openAt(p, keys)
				return true
			}
		}
		return t
	}
	el.Focusable()
	if x := e.x(id); x.role == 0 || x.role == RoleButton {
		x.role = RoleMenuButton
	}
	if x := e.x(id); x.widget == nil {
		// What a toolbar's overflow menu opens as a submenu.
		x.widget = t
	}
	expands(el, t.open.Get)
	// The pointer opens the menu as it goes down, and the item it is
	// released on is chosen; a click, Enter and assistive technology's
	// press toggle it. A finger taps it instead, as Android's views click
	// as it lifts within the slop: one that goes on to swipe pans what
	// scrolls around it and opens nothing.
	el.OnClick(func() { t.toggle(true) })
	x := e.x(id)
	prev := x.more.onPointer
	x.fingerPans = prev == nil || x.fingerPans
	x.moreOf().onPointer = func(ev PointerEvent) {
		if ev.Kind == PointerPress && ev.Button == 0 && e.pressed == id && !e.byFinger {
			// The menu takes the press: no click follows its release.
			e.pressed = 0
			e.setState(id, statePressed, false)
			t.toggle(false)
			if t.dm != nil {
				e.menuRelease = t.dm.releaseFrom(ev.Window)
			}
		}
		if prev != nil {
			prev(ev)
		}
	}
	el.OnKey(func(k KeyEvent) bool {
		switch {
		case k.Mods != 0 || e.clicksInside(id, k):
			return false
		case k.Key == KeyEnter || k.Key == KeySpace || k.Key == KeyDown:
			t.toggle(true)
		case k.Key == KeyUp:
			if !t.open.Peek() {
				t.show(Point{}, true)
				if t.dm != nil {
					t.dm.setHi(t.dm.step(len(t.dm.m.items), -1), true)
				}
			}
		default:
			return false
		}
		return true
	})
	return t
}

// toggle opens a menu button's menu, or closes it.
func (t *menuTrigger) toggle(keys bool) {
	if t.open.Peek() {
		t.close()
		return
	}
	t.show(Point{}, keys)
}

// openAt opens a context menu at p.
func (t *menuTrigger) openAt(p Point, keys bool) {
	t.close()
	t.show(p, keys)
}

// show builds the menu and shows it: the system's, or drawn.
func (t *menuTrigger) show(p Point, keys bool) {
	el := t.el
	id := el.node()
	if id == 0 {
		return
	}
	e := el.c.e
	// The menu is built following what build reads: a menu drawn in the
	// window shows its items anew as that changes (update), as a filter
	// typed in a field of an item's content leaves fewer items after it.
	// follow goes with the menu; the system's menus, which do not change
	// as they show, go on without it.
	follow := reactive.NewRoot()
	var m *Menu
	var dm *drawnMenu
	follow.Run(func() {
		reactive.NewWatch(func() *Menu {
			defer el.c.enter()()
			m := &Menu{e: e, owner: id}
			t.build(m)
			return m
		}, func(next, _ *Menu) {
			defer el.c.enter()()
			if m == nil {
				m = next
				return
			}
			if dm != nil && dm.l.open {
				dm.update(t.dress(next))
			}
		}, nil)
	})
	// m is nil when build held, reading an async value that has not landed.
	if m == nil || len(m.items) == 0 {
		follow.Dispose()
		// Nothing to show: an Open the app set says so.
		if t.open.Peek() {
			t.open.Set(false)
		}
		return
	}
	r := e.shownBox(id)
	rtl := e.rtlAt(id)
	if t.button {
		p = Point{r.X, r.Y + r.H}
		if rtl {
			// Its top right corner, at the button's.
			p.X = r.X + r.W
		}
	}
	drawn := t.drawn || e.drawnMenus
	if drawn && !t.drawn && inspectorBuilt {
		if i := e.layerIndex(id); i >= 0 && e.layers[i].flags&layerWindow != 0 {
			// The inspector's fields keep the system's menus.
			drawn = false
		}
	}
	if !drawn {
		if e.tips != nil {
			e.tips.opened(id)
		}
		var byID []*MenuItem
		pm := m.platformMenu(&byID)
		pm.RightToLeft = rtl
		at := e.windowPoint(p)
		if e.host.popupMenu(pm, at.X, at.Y, func(n int) {
			if n >= 1 && n <= len(byID) && byID[n-1].onClick != nil && !byID[n-1].disabled {
				e.handle(byID[n-1].onClick)
			}
		}) {
			follow.Dispose()
			return
		}
	}
	if o, _ := e.menuOpen.(*menuTrigger); o != nil && o != t {
		// One drawn menu at a time: another opening closes it.
		o.close()
	}
	e.menuOpen = t
	dm = &drawnMenu{c: el.c, m: m, closed: func() {
		follow.Dispose()
		t.dm = nil
		if o, _ := e.menuOpen.(*menuTrigger); o == t {
			e.menuOpen = nil
		}
		t.open.Set(false)
		e.changed(e.menuSig)
	}}
	// A press outside closes it and goes on to what it is on: a
	// right-click elsewhere opens the menu there, a press on a button
	// presses it.
	dm.l = layer{flags: layerOutside | layerEscape}
	if t.button {
		dm.trigger = id
		dm.l.anchor, dm.l.place = id, Placement{Offset: 4}
		if o := t.opts; o != nil {
			dm.l.place = o.Placement
		}
		t.dress(m)
	} else {
		// At the point, going with the element it opened on.
		dm.l.at = Rect{p.X, p.Y, 0, 0}
		dm.l.from, dm.l.fromGen, dm.l.byFrom = id, e.n(id).gen, true
	}
	t.dm = dm
	t.open.Set(true)
	dm.show(keys)
	e.changed(e.menuSig)
	if !t.button && !keys && e.pressed == 0 {
		// A context menu the pointer opened: releasing the button on an
		// item chooses it.
		e.menuRelease = dm.releaseFrom(p)
	}
}

// dress gives m the look of a PopoverMenuButton's options, and returns it.
func (t *menuTrigger) dress(m *Menu) *Menu {
	o := t.opts
	if !t.button || o == nil {
		return m
	}
	if o.Panel != (style.Attr{}) {
		m.style, m.styled = style.Of(o.Panel, m.style), true
		for _, it := range m.items {
			it.sub.panelStyle(o.Panel)
		}
	}
	if o.Item != (style.Attr{}) {
		m.item(o.Item)
	}
	if o.Separator != (style.Attr{}) {
		m.separator(o.Separator)
	}
	return m
}

// showsSelection reports whether the selection of id shows: while it has
// the focus in a window with the keyboard, and while a menu drawn in the
// window, opened as it had the focus, takes the keys, as a system's menu
// leaves the focus where it is.
func (e *engine) showsSelection(id nodeID) bool {
	if e.unfocused || id == 0 {
		return false
	}
	if e.focused == id {
		return true
	}
	t, _ := e.menuOpen.(*menuTrigger)
	return t != nil && t.dm != nil && t.dm.l.ret == id && e.alive(id, t.dm.l.retGen)
}

// close closes the drawn menu showing.
func (t *menuTrigger) close() {
	if t.dm != nil {
		t.dm.close()
	}
}

// menuPanelStyle is the look of a menu's panel without scrolling of its
// own, for panels whose inner list scrolls (virtualized select/combobox
// popups). menuStyle adds Overflow Scroll for panels whose rows are all
// direct children.
func menuPanelStyle() style.Attr {
	return style.Of(
		style.Padding(4), themedRadius(8), style.MinWidth(160),
		style.Background(style.Palette.Background), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
		style.Shadow(style.BoxShadow{Y: 6, Blur: 20, Color: style.RGBA(0, 0, 0, 0.16)}),
	)
}

// menuStyle is the look of a menu drawn in the window, menuRowStyle of
// its items, and menuHiStyle of the item highlighted.
func menuStyle() style.Attr {
	return style.Of(menuPanelStyle(), style.Overflow(style.Scroll))
}

// menuRowStyle is the look of a menu's item. One that cannot be chosen
// is in TextMuted (rowsIn), not faded as a disabled element, which would
// leave it near 2:1 on the panel.
func menuRowStyle() style.Attr {
	return style.Of(
		style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(8), style.Padding(4, 8), style.MinHeight(24), themedRadius(5),
	)
}

// menuSeparatorStyle is the look of a menu's separator: a line between
// its groups of items.
func menuSeparatorStyle() style.Attr {
	return style.Of(style.Height(1), style.Margin(4, 0), style.NoShrink(true), style.Background(style.Palette.Border))
}

func menuHiStyle() style.Attr {
	return style.Of(style.Background(style.Palette.MenuHighlight), style.TextColor(style.Palette.MenuHighlightText))
}

// mutedStyle is the look of secondary text, as a menu item's subtitle,
// trailing text and shortcut, which take the highlight's text color on
// it.
func mutedStyle() style.Attr { return style.TextColor(style.Palette.TextMuted) }

// typePause is how long after a letter typed in a menu the next one adds
// to it, rather than starting anew.
const typePause = time.Second

// drawnMenu is a menu drawn in the window, in a layer: a context menu,
// a menu button's, or a submenu.
type drawnMenu struct {
	c *Context
	m *Menu
	l layer
	// hi is the item highlighted, -1 for none, and rows the items' rows (0
	// for separators).
	hi    *Signal[int]
	rows  []nodeID
	panel Element
	// parent is the menu a submenu opened from, sub the submenu open, from
	// the item subOf.
	parent, sub *drawnMenu
	subOf       int
	// subAt is the item whose submenu shows, -1 for none, which its row
	// reads expanded by; name is a submenu's, its item's label.
	subAt *Signal[int]
	name  string
	// trigger is the menu button a root menu opened from, which names
	// it when it has no name of its own, as ARIA's menu button pattern.
	trigger nodeID
	typed   string
	typedAt time.Time
	// sel follows hi for the rows. made are the nodes of the items' rows
	// and separators, in order, each with the owner of what it binds;
	// marks and icons say whether the rows have room for a mark and for
	// an icon, which every row lines up with.
	sel          *Selector[int]
	made         []menuRow
	marks, icons bool
	// closed runs once the menu closed, chose with the item chosen.
	closed func()
	chose  func(it *MenuItem)
	// last is where the pointer was as it last moved over the menu, and
	// aimed the item it is on while it heads for the submenu open from
	// another (aiming), which takes the highlight once it rests there
	// (aimCancel stops that), -1 for none.
	last      Point
	aimed     int
	aimCancel func()
	// rest is where the pointer was as the menu opened, updated or a key
	// last moved the highlight, which it takes back once it moves from
	// there, rather than as the menu scrolls or changes under it.
	rest stillPointer
}

// menuAimGrace is how long the pointer heading for a submenu across the
// items of the menu holding it keeps the submenu open after its last move
// toward it, as in macOS's menus and Radix's.
const menuAimGrace = 300 * time.Millisecond

// menuDragSlop is how far the pointer moves from where it pressed before
// releasing it on an item chooses the item.
const menuDragSlop = 4

// show opens the menu, with the first item highlighted for the keyboard.
func (dm *drawnMenu) show(keys bool) {
	c := dm.c
	if dm.hi == nil {
		dm.hi, dm.subAt = NewSignal(-1), NewSignal(-1)
	}
	dm.l.dismiss = dm.close
	dm.aimed = -1
	dm.rest.hold(c.e.pointer)
	c.pushLayer(&dm.l, func(panel Element) {
		dm.panel = panel
		dm.build()
	})
	switch {
	case keys:
		dm.setHi(dm.step(-1, 1), true)
	case dm.hi.Peek() >= 0:
		dm.setHi(dm.hi.Peek(), true)
	case dm.parent == nil:
		// A submenu the pointer opened leaves the keys to its parent.
		c.e.setFocus(dm.panel.id, false)
	}
}

// build makes the menu's panel and rows.
func (dm *drawnMenu) build() {
	panel := dm.panel
	var width style.Attr
	if w := dm.maxWidth(); w > 0 {
		width = style.MaxWidth(w)
	}
	panel.baseStyle(menuStyle(), width, dm.m.style).OnKey(dm.key).OnPointerMove(func(float32, float32) { dm.moved() })
	panel.Role(RoleMenu).Focusable()
	if name := dm.name; name != "" {
		// A submenu is named by its item.
		panel.access(func(n *platform.AccessNode) {
			if n.Label == "" {
				n.Label = name
			}
		})
	} else if t := dm.trigger; t != 0 {
		// A menu button's menu is named by the button.
		e, gen := dm.c.e, dm.c.e.n(t).gen
		panel.access(func(n *platform.AccessNode) {
			if n.Label == "" && e.n(t).gen == gen {
				n.Label = e.accessName(t)
			}
		})
	}
	dm.sel = NewSelector[int](dm.hi)
	reactive.OnCleanup(func() {
		for _, r := range dm.made {
			r.owner.Dispose()
		}
		dm.made = nil
	})
	dm.buildRows(0)
}

// maxWidth is the widest the menu is drawn: its MaxWidth, or that of the
// menu it opened from.
func (dm *drawnMenu) maxWidth() float32 {
	for d := dm; d != nil; d = d.parent {
		if d.m.maxSet {
			return d.m.maxWidth
		}
	}
	return 0
}

// setMenu shows the items of m in place of those showing, with item hi
// highlighted, as a combobox's options follow what is typed.
func (dm *drawnMenu) setMenu(m *Menu, hi int) {
	dm.removeRows(0)
	if old := dm.hi.Peek(); hi < 0 && old >= 0 && old < len(dm.m.items) && dm.m.items[old].id != "" {
		// The highlight stays on the item of its ID.
		id := dm.m.items[old].id
		for i, it := range m.items {
			if it.id == id && it.choosable() {
				hi = i
			}
		}
	}
	dm.tell(dm.hi.Peek(), false)
	dm.m = m
	dm.rest.hold(dm.c.e.pointer)
	dm.hi.Set(hi)
	dm.tell(hi, true)
	dm.buildRows(0)
	if hi >= 0 {
		dm.setHi(hi, true)
	}
}

// update shows the items of m, the menu's build run again as what it
// read changed, as a filter typed in a field of an item's content leaves
// fewer items after it. The rows of the items at the top that did not
// change stay, with what their content holds (the field, its text and
// its focus); those after them are made anew. The highlight stays on its
// item where it stayed, else goes to the item of its ID, or to the item
// now in its place; and the focus, on a row made anew, goes with it.
func (dm *drawnMenu) update(m *Menu) {
	if len(m.items) == 0 {
		// Nothing left to show.
		dm.close()
		return
	}
	old := dm.m
	// The menu keeps the look it opened with, as its panel does: its
	// styles and its width.
	m.maxWidth, m.maxSet, m.style, m.styled = old.maxWidth, old.maxSet, old.style, old.styled
	m.itemStyle, m.itemStyled, m.sepStyle, m.sepStyled = old.itemStyle, old.itemStyled, old.sepStyle, old.sepStyled
	k := 0
	if marks, icons := menuRoom(m); marks == dm.marks && icons == dm.icons {
		for k < len(old.items) && k < len(m.items) && sameMenuItem(old.items[k], m.items[k]) {
			k++
		}
	}
	if dm.sub != nil {
		if dm.subOf < k {
			dm.sub.update(m.items[dm.subOf].sub)
		} else {
			dm.sub.close()
		}
	}
	e := dm.c.e
	refocus := false
	for _, r := range dm.made[min(k, len(dm.made)):] {
		refocus = refocus || e.focused != 0 && e.inside(e.focused, r.id)
	}
	hi := dm.hi.Peek()
	to := hi
	if hi >= k {
		to = -1
		switch {
		case hi < len(old.items) && old.items[hi].id != "":
			for i := k; i < len(m.items); i++ {
				if m.items[i].id == old.items[hi].id && m.items[i].reached() {
					to = i
				}
			}
		case hi < len(m.items) && m.items[hi].reached():
			to = hi
		}
	}
	if to != hi {
		dm.tell(hi, false)
	}
	if k < len(old.items) || k < len(m.items) {
		dm.rest.hold(e.pointer)
	}
	dm.removeRows(k)
	dm.m = m
	dm.buildRows(k)
	if to != hi {
		dm.hi.Set(to)
		dm.tell(to, true)
	}
	if refocus {
		if to >= 0 && dm.rows[to] != 0 {
			e.setFocus(dm.rows[to], e.focusVisible)
		} else {
			e.setFocus(dm.panel.id, false)
		}
	}
}

// sameMenuItem reports whether items a and b show alike: a row made for
// a stays for b. What they do is read from the menu as it runs, and an
// item's Content is part of the window, following its own state.
func sameMenuItem(a, b *MenuItem) bool {
	return a.label == b.label && a.subtitle == b.subtitle && a.trailing == b.trailing && a.tooltip == b.tooltip &&
		a.kind == b.kind && a.checked == b.checked && a.disabled == b.disabled && a.danger == b.danger &&
		a.mods == b.mods && a.key == b.key && a.iconColor == b.iconColor && a.id == b.id && a.command == b.command &&
		(a.sub == nil) == (b.sub == nil) && (a.content == nil) == (b.content == nil) &&
		(a.icon == b.icon || a.icon != nil && b.icon != nil && a.icon.Template == b.icon.Template && bytes.Equal(a.icon.PNG, b.icon.PNG))
}

// menuRoom reports whether the rows of m have room for a mark, some
// item being a checkbox or a radio, and for an icon, some item having one.
func menuRoom(m *Menu) (marks, icons bool) {
	for _, it := range m.items {
		marks = marks || it.kind == platform.MenuItemCheckbox || it.kind == platform.MenuItemRadio
		icons = icons || it.icon != nil
	}
	return marks, icons
}

// menuRow is the node of a menu's item or separator, with the owner of
// what it binds.
type menuRow struct {
	id    nodeID
	owner *reactive.Owner
}

// removeRows removes the rows of the items from the from-th on.
func (dm *drawnMenu) removeRows(from int) {
	e := dm.c.e
	for i := len(dm.made) - 1; i >= from; i-- {
		r := dm.made[i]
		r.owner.Dispose()
		if g := e.n(r.id); g.flags&flagRemoved == 0 {
			e.remove(r.id)
		}
	}
	dm.made = dm.made[:min(from, len(dm.made))]
	dm.rows = dm.rows[:min(from, len(dm.rows))]
}

// buildRows makes the rows of the menu's items from the from-th on, after
// those there are.
func (dm *drawnMenu) buildRows(from int) {
	dm.marks, dm.icons = menuRoom(dm.m)
	for i := from; i < len(dm.m.items); i++ {
		r := menuRow{owner: reactive.NewRoot()}
		r.owner.Run(func() { dm.c.in(dm.panel.id, 0, func() { r.id = dm.rowIn(i, dm.m.items[i]) }) })
		dm.made = append(dm.made, r)
		row := r.id
		if dm.m.items[i].kind == platform.MenuItemSeparator {
			row = 0
		}
		dm.rows = append(dm.rows, row)
	}
}

// rowIn makes the row of item i, it, or its separator, and returns it.
func (dm *drawnMenu) rowIn(i int, it *MenuItem) nodeID {
	c, e := dm.c, dm.c.e
	sel, marks, icons := dm.sel, dm.marks, dm.icons
	if it.kind == platform.MenuItemSeparator {
		sepStyle := menuSeparatorStyle()
		if dm.m.sepStyled {
			sepStyle = style.Of(sepStyle, dm.m.sepStyle)
		}
		return c.add(kindBox).baseStyle(sepStyle).Role(RoleSeparator).id
	}
	rowStyle := menuRowStyle()
	if dm.m.itemStyled {
		rowStyle = style.Of(rowStyle, dm.m.itemStyle)
	}
	row := c.add(kindBox).baseStyle(rowStyle).Role(dm.role(it)).Label(it.label)
	if it.id != "" {
		row.Key(it.id)
	}
	row.Focusable().FocusRing(false)
	x := e.x(row.id)
	// Assistive technology reads the subtitle, the trailing text and
	// the tooltip, a line each, as the item's description.
	var lines []string
	for _, s := range []string{it.subtitle, it.trailing, it.tooltip} {
		if s != "" {
			lines = append(lines, s)
		}
	}
	desc := strings.Join(lines, "\n")
	if it.tooltip != "" {
		// The tip shows as the pointer or the keys rest on the item,
		// one that cannot be chosen too, to say why.
		row.Tooltip(it.tooltip)
		if desc != it.tooltip {
			row.access(func(n *platform.AccessNode) { n.Description = desc })
		}
	} else if desc != "" {
		x.accOf().desc = desc
	}
	if it.checked {
		row.Checked(true)
	}
	if it.disabled {
		// Unavailable, not Disabled: it stays under the pointer for
		// its tip.
		row.AccessDisabled(true)
	}
	// What assistive technology reads of the system's menus: the
	// shortcut, and an item opening a submenu, expanded while it
	// shows.
	row.KeyShortcuts(it.mods, it.key)
	if it.sub != nil {
		x.states |= platform.AccessExpandable
		expands(row, func() bool { return dm.subAt.Get() == i })
	}
	var own style.Attr
	switch {
	case it.disabled:
		// TextMuted is the look of an item that cannot run.
		own = style.TextColor(style.Palette.TextMuted)
	case it.danger:
		own = style.TextColor(style.Palette.Danger)
	}
	row.Style(style.Dynamic(func() style.Attr {
		if sel.Is(i) && it.disabled {
			// Reached by the keys where menusReachUnavailable.
			return style.Of(style.Background(style.Palette.SurfaceHover), style.TextColor(style.Palette.TextMuted))
		}
		if sel.Is(i) {
			// Red where it is legible on the highlight, else the
			// highlight's text color, as red on the default blue is not.
			if t := c.Theme(); it.danger && legibleOn(t.Resolve(t.Danger), t.Resolve(style.Palette.MenuHighlight), t.Resolve(style.Palette.MenuHighlightText)) {
				return style.Of(menuHiStyle(), style.TextColor(style.Palette.Danger))
			}
			return menuHiStyle()
		}
		return own
	}))
	muted := func() style.Attr {
		// A pale highlight keeps the subtitle, the trailing text, the
		// keys and the submenu's arrow muted, as they are on the other
		// rows; on a saturated one TextMuted all but disappears, and
		// they take the highlight's text.
		if t := c.Theme(); sel.Is(i) && !it.disabled && !mutedLegibleOn(t.Resolve(t.TextMuted), t.Resolve(style.Palette.MenuHighlight), t.Resolve(style.Palette.MenuHighlightText)) {
			return style.TextColor(style.Palette.MenuHighlightText)
		}
		return mutedStyle()
	}
	row.OnHover(func(in bool) {
		if in && dm.rest.moved(c.e.pointer) {
			dm.pointerAt(i)
		}
	})
	row.OnClick(func() { dm.activate(i, false) })
	row.Children(func() {
		if marks {
			mark := ""
			switch {
			case it.checked && it.kind == platform.MenuItemRadio:
				mark = "•"
			case it.checked:
				mark = "✓"
			}
			Text(mark).Style(style.Width(12), style.NoShrink(true))
		}
		if icons {
			dm.icon(it, sel, i)
		}
		Column().Style(style.Grow(1)).Children(func() {
			if it.content != nil {
				it.content(MenuItemContent{Highlighted: NewMemo(func() bool { return sel.Is(i) }), Disabled: it.disabled})
				return
			}
			lst := style.Attr{}
			if dm.maxWidth() > 0 {
				lst = style.SingleLine(true)
			}
			Text(it.label).Style(lst)
			if it.subtitle != "" {
				size := dm.c.Theme().FontSize - 1
				Text(it.subtitle).Style(style.Dynamic(func() style.Attr { return style.Of(muted(), lst, style.FontSize(size)) }))
			}
		})
		if it.trailing != "" {
			Text(it.trailing).Style(style.Dynamic(muted))
		}
		if s := shortcutText(it.mods, it.key); s != "" {
			Text(s).Style(style.Dynamic(muted))
		}
		if it.sub != nil {
			Text("›").Style(style.Dynamic(muted))
		}
	})
	return row.id
}

// icon makes the icon of an item, or the room of one in a menu where
// others have one.
func (dm *drawnMenu) icon(it *MenuItem, sel *Selector[int], i int) {
	box := Box().baseStyle(style.Width(16), style.Height(16), style.NoShrink(true))
	if it.icon == nil || menuIconBitmap == nil {
		return
	}
	e := dm.c.e
	id := box.id
	switch {
	case it.disabled && !it.icon.Template:
		// A template takes the muted text color of a disabled item, and
		// an image in its own colors fades.
		box.Style(style.Opacity(0.4))
	case it.disabled:
	case it.iconColor.IsSet():
		box.Style(style.Dynamic(func() style.Attr {
			if sel.Is(i) {
				return style.Attr{}
			}
			return style.TextColor(it.iconColor)
		}))
	}
	ic := it.icon
	box.Draw(func(p *Painter, r Rect) {
		b := menuIconBitmap(ic)
		if b == nil {
			return
		}
		var o ImageOptions
		if ic.Template {
			o.Tint = e.textStyleOf(id).color
		}
		w, h := float32(b.w), float32(b.h)
		p.ImageRegion(b, Rect{0, 0, w, h}, fitIn(r, w, h, Contain), o)
	})
}

// menuIconBitmap decodes a menu item's icon for the menus drawn in the
// window, set by MenuItem.Icon: apps without icons link no PNG decoder.
var menuIconBitmap func(ic *platform.MenuIcon) *Bitmap

// menuIcons are the icons decoded, by their image, for as long as it
// lasts.
var menuIcons struct {
	sync.Mutex
	m map[weak.Pointer[platform.MenuIcon]]*Bitmap
}

// decodeMenuIcon decodes an icon: a template image white with the
// image's alpha, which ImageRegion tints, and others in their own colors.
func decodeMenuIcon(ic *platform.MenuIcon) *Bitmap {
	k := weak.Make(ic)
	menuIcons.Lock()
	defer menuIcons.Unlock()
	if b, ok := menuIcons.m[k]; ok {
		return b
	}
	var b *Bitmap
	if img, err := png.Decode(bytes.NewReader(ic.PNG)); err == nil {
		if ic.Template {
			r := img.Bounds()
			out := image.NewNRGBA(r)
			i := 0
			for y := r.Min.Y; y < r.Max.Y; y++ {
				for x := r.Min.X; x < r.Max.X; x++ {
					_, _, _, a := img.At(x, y).RGBA()
					out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = 255, 255, 255, uint8(a>>8)
					i += 4
				}
			}
			img = out
		}
		b = NewBitmap(img)
	}
	if menuIcons.m == nil {
		menuIcons.m = map[weak.Pointer[platform.MenuIcon]]*Bitmap{}
	}
	menuIcons.m[k] = b
	runtime.AddCleanup(ic, func(k weak.Pointer[platform.MenuIcon]) {
		menuIcons.Lock()
		delete(menuIcons.m, k)
		menuIcons.Unlock()
	}, k)
	return b
}

// role returns the role of an item's row.
func (dm *drawnMenu) role(it *MenuItem) AccessRole {
	switch {
	case it.kind == platform.MenuItemCheckbox:
		return RoleMenuItemCheckBox
	case it.kind == platform.MenuItemRadio:
		return RoleMenuItemRadio
	}
	return RoleMenuItem
}

// root returns the menu the submenus open from.
func (dm *drawnMenu) root() *drawnMenu {
	for dm.parent != nil {
		dm = dm.parent
	}
	return dm
}

// step returns the item a key moving from item from by dir goes to,
// round, skipping those it cannot choose; from -1 starts at an end.
func (dm *drawnMenu) step(from, dir int) int {
	n := len(dm.m.items)
	if n == 0 {
		return -1
	}
	i := from
	for range n {
		switch {
		case i < 0 && dir > 0:
			i = 0
		case i < 0 || i >= n:
			i = n - 1
		default:
			i = (i + dir + n) % n
		}
		if dm.m.items[i].reached() {
			return i
		}
	}
	return -1
}

// setHi highlights item i; keys says the keyboard moved it, which then
// takes the focus there and scrolls it into view.
func (dm *drawnMenu) setHi(i int, keys bool) {
	if old := dm.hi.Peek(); old != i {
		dm.hi.Set(i)
		dm.tell(old, false)
		dm.tell(i, true)
	}
	if keys && dm.sub != nil && dm.subOf != i {
		// The keys leaving the item of the submenu open close it.
		dm.sub.close()
	}
	dm.stopAim()
	if i < 0 || i >= len(dm.rows) || dm.rows[i] == 0 {
		return
	}
	e := dm.c.e
	// The keys show the focus, as its tip shows for them; the highlight
	// is its ring.
	e.setFocus(dm.rows[i], keys)
	if keys {
		dm.rest.hold(e.pointer)
		e.reveal(dm.rows[i])
	}
}

// tell runs the OnHighlight of item i, if any.
func (dm *drawnMenu) tell(i int, on bool) {
	if i >= 0 && i < len(dm.m.items) {
		if fn := dm.m.items[i].onHighlight; fn != nil {
			fn(on)
		}
	}
}

// pointerAt follows the pointer onto item i: unless it heads for the
// submenu open from another item (aiming), which keeps it open and the
// highlight where it is until the pointer rests on i for menuAimGrace.
func (dm *drawnMenu) pointerAt(i int) {
	if dm.parent != nil {
		// The pointer reached the submenu it headed for.
		dm.parent.stopAim()
	}
	if dm.sub != nil && dm.subOf != i && dm.aiming() {
		dm.aim(i)
		return
	}
	dm.followPointer(i)
}

// followPointer moves the highlight onto item i, under the pointer.
func (dm *drawnMenu) followPointer(i int) {
	dm.stopAim()
	dm.last = dm.c.e.pointer
	it := dm.m.items[i]
	if dm.sub != nil && dm.subOf != i {
		dm.sub.close()
	}
	if !it.reached() {
		// One the keys skip highlights nothing; its tip still shows.
		dm.setHi(-1, false)
		dm.c.e.setFocus(dm.panel.id, false)
		return
	}
	dm.setHi(i, false)
	if it.sub != nil && it.choosable() {
		dm.openSub(i, false)
	}
}

// moved follows the pointer moving over the menu: an item it aimed past
// takes the highlight as soon as it moves elsewhere than toward the
// submenu, and later as it goes on toward it.
func (dm *drawnMenu) moved() {
	p := dm.c.e.pointer
	if p == dm.last {
		return
	}
	if i := dm.aimed; i >= 0 {
		if dm.aiming() {
			dm.aim(i)
			return
		}
		dm.followPointer(i)
		return
	}
	dm.last = p
}

// aiming reports whether the pointer, moving from where it last was to
// where it is, heads for the submenu open: it is in the triangle from
// where it was to the corners of the submenu's near edge.
func (dm *drawnMenu) aiming() bool {
	e := dm.c.e
	if dm.sub == nil || dm.sub.panel.id == 0 || !dm.sub.l.open {
		return false
	}
	return towardSubmenu(e.absRect(dm.sub.panel.id), dm.last, e.pointer)
}

// aim keeps the highlight where it is while the pointer heads across item
// i for the submenu, for menuAimGrace after this move.
func (dm *drawnMenu) aim(i int) {
	dm.stopAim()
	dm.aimed, dm.last = i, dm.c.e.pointer
	dm.aimCancel = dm.c.e.schedule(menuAimGrace, func() {
		dm.aimCancel = nil
		if dm.aimed == i && dm.l.open {
			dm.followPointer(i)
		}
	})
}

// stopAim forgets the item the pointer aimed past.
func (dm *drawnMenu) stopAim() {
	dm.aimed = -1
	if dm.aimCancel != nil {
		dm.aimCancel()
		dm.aimCancel = nil
	}
}

// towardSubmenu reports whether the pointer, moving from from to to,
// heads for the submenu whose panel is r: to lies in the triangle from
// from to the corners of the panel's edge facing it.
func towardSubmenu(r Rect, from, to Point) bool {
	var edge float32
	switch {
	case from.X < r.X:
		edge = r.X // opened to the right
	case from.X > r.X+r.W:
		edge = r.X + r.W // opened to the left
	default:
		return false // over it, or above or below it
	}
	if (to.X-from.X)*(edge-from.X) <= 0 {
		return false // not toward it
	}
	// On the same side of each of the triangle's sides as its third corner.
	side := func(a, b, p Point) float32 { return (b.X-a.X)*(p.Y-a.Y) - (b.Y-a.Y)*(p.X-a.X) }
	top, bottom := Point{edge, r.Y}, Point{edge, r.Y + r.H}
	d1, d2, d3 := side(from, top, to), side(top, bottom, to), side(bottom, from, to)
	neg := d1 < 0 || d2 < 0 || d3 < 0
	pos := d1 > 0 || d2 > 0 || d3 > 0
	return !(neg && pos)
}

// releaseFrom returns what releasing the pointer's button pressed at from
// does, as it opened the menu: released on an item after moving, it
// chooses the item, as the press, drag and release of the system's menus.
func (dm *drawnMenu) releaseFrom(from Point) func(p Point) {
	return func(p Point) {
		if !dm.l.open || abs32(p.X-from.X) < menuDragSlop && abs32(p.Y-from.Y) < menuDragSlop {
			return
		}
		e := dm.c.e
		h := e.hit(p)
		for m := dm; m != nil; m = m.sub {
			for i, r := range m.rows {
				if r != 0 && h != 0 && e.within(h, r) {
					if it := m.m.items[i]; it.sub == nil {
						m.activate(i, false)
					}
					return
				}
			}
		}
	}
}

// activate chooses item i, or opens its submenu.
func (dm *drawnMenu) activate(i int, keys bool) {
	if i < 0 || i >= len(dm.m.items) {
		return
	}
	it := dm.m.items[i]
	if !it.choosable() {
		return
	}
	if it.sub != nil {
		dm.setHi(i, keys)
		dm.openSub(i, keys)
		return
	}
	root := dm.root()
	dm.tell(i, false)
	dm.hi.Set(-1)
	root.close()
	if it.onClick != nil {
		it.onClick()
	}
	if root.chose != nil {
		root.chose(it)
	}
}

// openSub opens the submenu of item i beside it.
func (dm *drawnMenu) openSub(i int, keys bool) {
	if dm.sub != nil && dm.subOf == i {
		if keys {
			dm.sub.setHi(dm.sub.step(-1, 1), true)
		}
		return
	}
	if dm.sub != nil {
		dm.sub.close()
	}
	sub := &drawnMenu{c: dm.c, m: dm.m.items[i].sub, parent: dm, name: dm.m.items[i].label}
	// At the end of the line: on the left, right to left, as the arrows
	// that open and close it follow.
	side := SideRight
	if dm.c.e.rtlAt(dm.rows[i]) {
		side = SideLeft
	}
	sub.l = layer{flags: layerOutside | layerEscape, anchor: dm.rows[i],
		place: Placement{Side: side, Offset: 2}}
	dm.sub, dm.subOf = sub, i
	dm.subAt.Set(i)
	sub.closed = func() {
		if dm.sub == sub {
			dm.sub = nil
			dm.subAt.Set(-1)
		}
	}
	sub.show(keys)
}

// close closes the menu and its submenus; the focus goes back to where it
// was as it opened.
func (dm *drawnMenu) close() {
	if !dm.l.open {
		return
	}
	if dm.sub != nil {
		dm.sub.close()
	}
	dm.stopAim()
	if hi := dm.hi.Peek(); hi >= 0 {
		dm.hi.Set(-1)
		dm.tell(hi, false)
	}
	dm.c.e.popLayer(&dm.l)
	if dm.closed != nil {
		dm.closed()
	}
}

// key handles the keys of the menu.
func (dm *drawnMenu) key(k KeyEvent) bool {
	hi := dm.hi.Peek()
	mods := k.Mods &^ Shift
	if e := dm.c.e; e.focused != 0 && e.n(e.focused).flags&flagTextInput != 0 &&
		k.Key != KeyDown && k.Key != KeyUp && k.Key != KeyEscape && k.Key != KeyTab {
		// A field in an item's content takes the keys, Enter included:
		// Up and Down go back to the items, Escape and Tab close the menu.
		return false
	}
	switch {
	case mods != 0:
		return false
	case k.Key == KeyDown:
		dm.setHi(dm.step(hi, 1), true)
	case k.Key == KeyUp:
		dm.setHi(dm.step(hi, -1), true)
	case k.Key == KeyHome || k.Key == KeyPageUp:
		dm.setHi(dm.step(-1, 1), true)
	case k.Key == KeyEnd || k.Key == KeyPageDown:
		dm.setHi(dm.step(len(dm.m.items), -1), true)
	case dm.c.e.lineKey(dm.panel.id, k.Key) == KeyRight:
		if hi >= 0 && dm.m.items[hi].sub != nil {
			dm.activate(hi, true)
		}
	case dm.c.e.lineKey(dm.panel.id, k.Key) == KeyLeft:
		if dm.parent != nil {
			dm.close()
		}
	case k.Key == KeyEnter || k.Key == KeySpace && dm.typed == "":
		dm.activate(hi, true)
	case k.Key == KeyEscape:
		dm.close()
	case k.Key == KeyTab:
		dm.root().close()
	default:
		r := keyRune(k.Key)
		if r == 0 {
			return false
		}
		dm.typeAhead(r)
	}
	return true
}

// typeAhead goes to the item whose label starts with the letters typed:
// the same letter again goes to the next one starting with it, and other
// letters add up while typed within typePause of each other.
func (dm *drawnMenu) typeAhead(r rune) {
	now := dm.c.e.clock()
	if now.Sub(dm.typedAt) > typePause {
		dm.typed = ""
	}
	dm.typedAt = now
	from := dm.hi.Peek()
	s := string(r)
	if strings.Trim(dm.typed, s) == "" {
		// The same letter again: the next item starting with it.
		dm.typed += s
		from++
	} else {
		dm.typed += s
		s = dm.typed
	}
	n := len(dm.m.items)
	for k := range n {
		i := (max(from, 0) + k) % n
		it := dm.m.items[i]
		if it.reached() && strings.HasPrefix(strings.ToLower(it.label), s) {
			dm.setHi(i, true)
			return
		}
	}
}

// keyRune returns the letter or digit a key types, lower case, 0 for
// other keys.
func keyRune(k Key) rune {
	switch {
	case k >= KeyA && k <= KeyZ:
		return rune('a' + k - KeyA)
	case k >= Key0 && k <= Key9:
		return rune('0' + k - Key0)
	}
	return 0
}

// accelerator writes a key with modifiers as the system's menus take it.
func accelerator(mods Modifiers, key Key) string {
	name := keyName(key)
	if name == "" {
		return ""
	}
	var b strings.Builder
	for _, m := range []struct {
		mod  Modifiers
		name string
	}{{Super, "Super"}, {Ctrl, "Ctrl"}, {Alt, "Alt"}, {Shift, "Shift"}} {
		if mods&m.mod != 0 {
			b.WriteString(m.name)
			b.WriteByte('+')
		}
	}
	b.WriteString(name)
	return b.String()
}

// shortcutText writes a key with modifiers as a menu drawn in the window
// shows it: with the symbols of macOS there and in a browser on a Mac, as
// "⇧⌘K", and as "Ctrl+Shift+K" elsewhere.
func shortcutText(mods Modifiers, key Key) string {
	name := keyName(key)
	if name == "" {
		return ""
	}
	var b strings.Builder
	if platform.MacKeys || platform.MacBrowser {
		if platform.MacBrowser {
			// A browser on a Mac sends Command as Control and Control as
			// Super: write the keys pressed.
			ctrl, super := mods&Ctrl != 0, mods&Super != 0
			mods &^= Ctrl | Super
			if ctrl {
				mods |= Super
			}
			if super {
				mods |= Ctrl
			}
		}
		// In the order of macOS's menus, Super being Command.
		for _, m := range []struct {
			mod  Modifiers
			name string
		}{{Ctrl, "⌃"}, {Alt, "⌥"}, {Shift, "⇧"}, {Super, "⌘"}} {
			if mods&m.mod != 0 {
				b.WriteString(m.name)
			}
		}
		if sym, ok := macKeySymbols[key]; ok {
			name = sym
		}
		b.WriteString(name)
		return b.String()
	}
	super := "Super"
	if runtime.GOOS == "windows" {
		super = "Win"
	}
	for _, m := range []struct {
		mod  Modifiers
		name string
	}{{Super, super}, {Ctrl, "Ctrl"}, {Alt, "Alt"}, {Shift, "Shift"}} {
		if mods&m.mod != 0 {
			b.WriteString(m.name)
			b.WriteByte('+')
		}
	}
	b.WriteString(name)
	return b.String()
}

// macKeySymbols are the symbols macOS's menus write keys with.
var macKeySymbols = map[Key]string{
	KeyEnter: "↩", KeyEscape: "⎋", KeyBackspace: "⌫", KeyDelete: "⌦", KeyTab: "⇥",
	KeyLeft: "←", KeyRight: "→", KeyUp: "↑", KeyDown: "↓",
}

// keyName returns the name of a key in an accelerator.
func keyName(k Key) string {
	switch {
	case k >= KeyA && k <= KeyZ:
		return string(rune('A' + k - KeyA))
	case k >= Key0 && k <= Key9:
		return string(rune('0' + k - Key0))
	case k >= KeyF1 && k <= KeyF12:
		return "F" + strconv.Itoa(int(k-KeyF1)+1)
	}
	switch k {
	case KeyEnter:
		return "Enter"
	case KeyEscape:
		return "Escape"
	case KeyBackspace:
		return "Backspace"
	case KeyTab:
		return "Tab"
	case KeySpace:
		return "Space"
	case KeyDelete:
		return "Delete"
	case KeyInsert:
		return "Insert"
	case KeyHome:
		return "Home"
	case KeyEnd:
		return "End"
	case KeyPageUp:
		return "PageUp"
	case KeyPageDown:
		return "PageDown"
	case KeyLeft:
		return "Left"
	case KeyRight:
		return "Right"
	case KeyUp:
		return "Up"
	case KeyDown:
		return "Down"
	case KeyMinus:
		return "-"
	case KeyEqual:
		return "="
	case KeyComma:
		return ","
	case KeyPeriod:
		return "."
	case KeySlash:
		return "/"
	case KeySemicolon:
		return ";"
	case KeyQuote:
		return "'"
	case KeyBracketLeft:
		return "["
	case KeyBracketRight:
		return "]"
	case KeyBackslash:
		return `\`
	case KeyBackquote:
		return "`"
	}
	return ""
}

// legibleOn reports whether text in color fg is legible on bg: its
// contrast with bg is at least WCAG's 4.5:1, or that of the color text on
// bg takes, when that is less.
func legibleOn(fg, bg, text style.Color) bool {
	return contrastRatio(fg, bg) >= min(4.5, contrastRatio(text, bg))
}

// mutedLegibleOn reports whether muted text in color fg stays legible on
// bg: its contrast with bg is at least 3:1, the least WCAG asks of large
// text and of the parts of controls, or that of the color text on bg
// takes, when that is less. Muted text is held to less than text is:
// the themes' own TextMuted is near 4:1 on their SurfaceHover.
func mutedLegibleOn(fg, bg, text style.Color) bool {
	return contrastRatio(fg, bg) >= min(3, contrastRatio(text, bg))
}

// contrastRatio returns WCAG's contrast ratio of two opaque colors, from
// 1 to 21.
func contrastRatio(a, b style.Color) float64 {
	l1, l2 := relativeLuminance(a), relativeLuminance(b)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

// relativeLuminance returns WCAG's relative luminance of c, from 0 to 1.
func relativeLuminance(c style.Color) float64 {
	ch := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(c.R) + 0.7152*ch(c.G) + 0.0722*ch(c.B)
}

// menusReachUnavailable tells whether the keys and the pointer move onto a
// drawn menu's item that cannot be chosen, as Windows' menus do; macOS's
// and Linux's skip it, as Qt's styles for each do
// (SH_Menu_AllowActiveAndDisabled). Its tooltip shows under the pointer
// either way.
var menusReachUnavailable = runtime.GOOS == "windows"
