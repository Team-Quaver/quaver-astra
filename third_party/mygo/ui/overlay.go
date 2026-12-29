package ui

import (
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// Overlay makes the elements fn makes above the window's content, for as
// long as the component calling it lasts: inside a Show, while it shows.
// They are placed with Position Absolute in the window, and the pointer
// goes through the overlay where they are not:
//
//	ui.Show(offline, func() {
//		ui.Overlay(func() {
//			ui.Text("Offline").Style(s.Position(s.Absolute), s.Top(12), s.Right(12))
//		})
//	})
func Overlay(fn func()) {
	c := cur()
	l := &layer{flags: layerFill}
	c.showLayer(func() bool { return true }, l, func(Element) { fn() })
}

// popoverStyle is the look of a popover's panel. The looks of overlays
// are functions, not variables, which apps without overlays would make as
// they start.
func popoverStyle() style.Attr {
	return style.Of(
		style.Padding(4), style.Gap(4), themedRadius(8), style.MinWidth(120),
		style.Background(style.Palette.Background), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
		style.Shadow(style.BoxShadow{Y: 6, Blur: 20, Color: style.RGBA(0, 0, 0, 0.18)}),
	)
}

// Popover shows a panel beside anchor while open is true, below it unless
// place says otherwise: fn gets the panel, to style (Element.Style merges
// over its look), and makes its content. A press outside the panel or
// Escape sets open to false; the press goes on to what is under the
// pointer, as with the web's popovers, but one on the anchor does not
// close it, so that an anchor toggling open closes it. Setting open back
// to true as it goes false keeps the popover as it was, as for Dialog.
// Where there is no room on its side, the panel goes to the other side,
// and it follows the anchor as the window lays out and scrolls.
//
//	more := ui.Button("More ▾").OnClick(func() { open.Set(!open.Peek()) })
//	ui.Popover(more, open, func(panel ui.Element) {
//		ui.Button("Rename").OnClick(func() { open.Set(false); renaming.Set(true) })
//	})
//
// Tab goes through the panel's elements after the anchor, and as it
// closes with the focus in it, the focus goes back to the element that
// had it as it opened. The panel's elements are made each time it opens
// and go as it closes.
func Popover(anchor Element, open *Signal[bool], fn func(panel Element), place ...Placement) {
	c := cur()
	if len(place) == 0 || place[0].Offset == 0 {
		// 4 DIPs from the anchor by default; the rest as given.
		var p Placement
		if len(place) > 0 {
			p = place[0]
		}
		p.Offset = 4
		place = []Placement{p}
	}
	popoverBase(c, anchor, open, func(panel Element) {
		panel.baseStyle(popoverStyle())
		fn(panel)
	}, place)
}

// PopoverBase shows a panel without a look beside anchor while open is
// true, as Popover does: fn gets the panel, to style, and makes its
// content. A press outside the panel and the anchor, or Escape, sets open
// to false; Tab goes through the panel after the anchor, and the focus
// goes back as it closes. place places it, below the anchor at its start
// unless it says otherwise; where there is no room on its side, the panel
// goes to the other side. Popover is PopoverBase with the theme's look:
//
//	ui.PopoverBase(more, open, func(panel ui.Element) {
//		panel.Style(s.Padding(12), s.Radius(12), s.Background(s.Palette.Surface))
//		ui.Text("Shared with 3 people")
//	}, ui.Placement{Side: ui.SideRight, Offset: 8})
func PopoverBase(anchor Element, open *Signal[bool], fn func(panel Element), place ...Placement) {
	popoverBase(cur(), anchor, open, fn, place)
}

func popoverBase(c *Context, anchor Element, open *Signal[bool], fn func(panel Element), place []Placement) {
	held, dismiss := refusable(func() { open.Set(false) })
	l := &layer{flags: layerOutside | layerEscape, anchor: anchor.node(), dismiss: dismiss}
	if len(place) > 0 {
		l.place = place[0]
	}
	expands(anchor, open.Get)
	c.showLayer(func() bool { return open.Get() || held() }, l, func(panel Element) {
		panel.Role(RolePopup)
		fn(panel)
	})
}

// AttachTo makes the elements fn makes in a panel beside target, for as
// long as the component calling it lasts: inside a Show, while it shows.
// The panel has no look and no behavior of its own, as an Overlay's
// elements: it is placed as place says (below target, at its start,
// unless it says otherwise), goes to the other side where there is no
// room on its side, moves along to stay in the window, and follows target
// as the window lays out and scrolls. The pointer goes through the
// overlay where it is not. Popover and Tooltip are made of it, with what
// opens and closes them:
//
//	ui.Show(app.unread, func() {
//		ui.AttachTo(inbox, ui.Placement{Side: ui.SideRight, Offset: 6}, func(panel ui.Element) {
//			ui.Text("New mail").Style(s.Padding(4, 8), s.Radius(6), s.Background(s.Palette.Accent))
//		})
//	})
func AttachTo(target Element, place Placement, fn func(panel Element)) {
	c := cur()
	l := &layer{anchor: target.node(), place: place}
	c.showLayer(func() bool { return true }, l, fn)
}

// expands tells assistive technology that el opens a popup, expanded
// while open reports true.
func expands(el Element, open func() bool) {
	id := el.node()
	if id == 0 {
		return
	}
	e := el.c.e
	bindBool(open, func(on bool) {
		if e.n(id).flags&flagRemoved != 0 {
			return
		}
		x := e.x(id)
		x.states &^= platform.AccessExpanded
		if on {
			x.states |= platform.AccessExpanded
		}
		e.mark(id, dirtyAccess)
	})
}

// backdropStyle is the look of a dialog's backdrop, and dialogStyle of
// its panel; backdropBase is a DialogBase's backdrop, which centers its
// panel.
func backdropStyle() style.Attr {
	return style.Of(style.Align(style.Center), style.Justify(style.Center), style.Padding(dialogMargin), style.Background(style.RGBA(0, 0, 0, 0.4)))
}

func backdropBase() style.Attr {
	return style.Of(style.Align(style.Center), style.Justify(style.Center))
}

// dialogStyle's sizes are scaled by the theme's Spacing, the least width
// too: least is dialogLeast, or less in a narrow window.
func dialogStyle(least float32) style.Attr {
	return style.Of(
		style.MinWidth(least), style.MaxWidth(560), style.Padding(20), style.Gap(12), style.Radius(12),
		style.Background(style.Palette.Background), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
		style.Shadow(style.BoxShadow{Y: 12, Blur: 40, Color: style.RGBA(0, 0, 0, 0.25)}),
	)
}

// dialogLeast is the least width of a dialog's panel, and dialogMargin
// the backdrop's padding around it.
const dialogLeast, dialogMargin = 280, 24

// Dialog shows a panel over the dimmed window while open is true: fn gets
// the panel, to style, and makes its content. The panel is 280 to 560
// DIPs wide. A Width the app gives it, not one of its content
// (MaxContent, Fit), takes the place of the 560, wider included; a width
// under 280 still gets 280, unless the app gives it a MinWidth too, and a
// MaxWidth the app gives it bounds the width. The 280 and the 560 scale
// with the theme's Spacing, and in a window too narrow for the 280 the
// panel gets less, to stay inside it. A press outside the panel or Escape
// sets open to false; an app that must keep it open, as while work it
// shows goes on, sets open back to true as it sees it go false, and the
// dialog stays as it was, its content and the focus kept:
//
//	ui.Watch(open.Get, func(on, _ bool) {
//		if !on && app.busy.Peek() {
//			open.Set(true)
//		}
//	})
//
// A dialog keeps the keyboard: as it opens the focus goes to its first
// element that takes it, unless one of its elements took it (Focus), Tab
// goes round its elements, and the window's shortcuts made outside it
// wait. What is behind it takes no input, and assistive technology sees
// only the dialog. As it closes, the focus goes back to the element that
// had it as it opened.
//
//	ui.Dialog(renaming, func(panel ui.Element) {
//		ui.Text("Rename").Style(s.FontWeight(s.Bold))
//		ui.TextInput(name).OnSubmit(func() { renaming.Set(false) })
//	})
func Dialog(open *Signal[bool], fn func(panel Element)) {
	c := cur()
	dialog(c, open, layerModal|layerFill|layerOutside|layerEscape, true, func(back, panel Element) {
		panel.Role(RoleDialog)
		fn(panel)
	})
}

// DialogBase shows a dialog without a look while open is true, as Dialog
// does: a backdrop over the window, which takes the pointer, holding a
// panel, which fn gets with it, to style, and fills. The backdrop centers
// the panel, unless its style places it otherwise (its Align and
// Justify, as a sheet at the bottom), and fades in and out with the
// panel when the panel's style comes and goes with a Transition (Enter,
// Exit). A press on the backdrop or Escape sets open to false, which the
// app refuses as for Dialog, setting it back to true. It keeps
// the keyboard as Dialog does, and assistive technology sees only the
// dialog. fn runs each time it opens, making the panel's content anew,
// which goes as it closes. Dialog is DialogBase with the theme's look: a
// dimmed backdrop centering a panel.
//
//	ui.DialogBase(open, func(backdrop, panel ui.Element) {
//		backdrop.Style(s.Justify(s.End), s.Background(s.RGBA(0, 0, 0, 0.3)))
//		panel.Style(s.Padding(16), s.Background(s.Palette.Background), s.Radius(16))
//		ui.Text("Share")
//	})
func DialogBase(open *Signal[bool], fn func(backdrop, panel Element)) {
	c := cur()
	dialog(c, open, layerModal|layerFill|layerOutside|layerEscape, false, func(back, panel Element) {
		panel.Role(RoleDialog)
		fn(back, panel)
	})
}

// DialogFor shows a Dialog for each value item holds but its zero
// value, as the item being edited: fn gets the value and the panel, and
// makes the content from the value, which it keeps as the dialog closes.
// A press outside the panel or Escape sets item to its zero value, and
// setting it so closes the dialog; setting it back to the value as it
// sees the zero value, as for Dialog, keeps the dialog as it was. Another value while it shows closes
// the dialog and opens one for the new value. A pointer, an ID or an
// index item is nil, "" or 0 while nothing shows.
//
//	editing := ui.NewSignal[*Contact](nil)
//	ui.DialogFor(editing, func(c *Contact, panel ui.Element) {
//		ui.Text("Edit " + c.Name).Style(s.FontWeight(s.Bold))
//		ui.Button("Done").OnClick(func() { editing.Set(nil) })
//	})
//	ui.Button("Edit").OnClick(func() { editing.Set(contact) })
func DialogFor[T comparable](item *Signal[T], fn func(v T, panel Element)) {
	c := cur()
	var zero, shown T
	held, dismiss := refusable(func() { item.Set(zero) })
	l := &layer{flags: layerModal | layerFill | layerOutside | layerEscape, dismiss: dismiss}
	if c.parent != 0 {
		from := c.e.kept(c.parent)
		l.from, l.fromGen = from, c.e.n(from).gen
	}
	reactive.NewWatch(func() T {
		if v := item.Get(); v != zero || !held() {
			return v
		}
		return shown
	}, func(v, _ T) {
		shown = v
		if v == zero {
			return
		}
		c.pushLayer(l, dialogPanel(c, l, true, func(back, panel Element) {
			panel.Role(RoleDialog)
			fn(v, panel)
		}))
		reactive.OnCleanup(func() { c.e.popLayer(l) })
	}, func(a, b T) bool { return a == b })
}

// dialog shows a modal layer: a backdrop over the window, centering a
// panel that fn fills, with the theme's look when look is set.
func dialog(c *Context, open *Signal[bool], flags layerFlags, look bool, fn func(back, panel Element)) {
	held, dismiss := refusable(func() { open.Set(false) })
	l := &layer{flags: flags, dismiss: dismiss}
	c.showLayer(func() bool { return open.Get() || held() }, l, dialogPanel(c, l, look, fn))
}

// refusable returns the dismiss of a dialog or popover, which runs close
// as Escape or a press outside closes it, and held, which the layer
// shows while it is true too: as close's write runs the app's effects,
// held keeps the layer, so that one refusing the dismissal, a Watch
// setting open back to true, keeps it as it was, its elements and their
// state, rather than closing it and making it anew. The layer closes once
// no effect wrote the value back.
func refusable(close func()) (held func() bool, dismiss func()) {
	h := reactive.NewSignal(false)
	return h.Get, func() {
		h.Set(true)
		defer h.Set(false)
		close()
		// The effects of the write run now, while the layer holds.
		reactive.Flush()
	}
}

// dialogPanel makes a dialog's layer, l, under back: a backdrop centering
// a panel that fn fills, with the theme's look when look is set.
func dialogPanel(c *Context, l *layer, look bool, fn func(back, panel Element)) func(back Element) {
	return func(back Element) {
		panel := c.add(kindBox)
		backdrop := backdropBase
		if look {
			backdrop = backdropStyle
			reactive.Bind(func() float32 {
				// Within the room the window leaves inside the backdrop's
				// padding, both scaled by the theme's Spacing.
				w := c.Size().Get().Width
				c.Theme()
				return max(0, min(dialogLeast, w/c.e.spacingOf(panel.id)-2*dialogMargin))
			}, func(least float32) { panel.baseStyle(dialogStyle(least)) })
		}
		back.baseStyle(backdrop())
		l.panel = panel.id
		panel.Children(func() { fn(back, panel) })
		if m := c.e.motion; m != nil {
			// The backdrop fades in and out as the panel comes and goes.
			if fade, ok := m.fadeWith(c.e.style(panel.id)); ok {
				back.baseStyle(backdrop(), fade)
			}
		}
	}
}

// AlertButton is a button of an AlertDialog: its label, whether it does
// what cannot be undone, and what it does.
type AlertButton struct {
	Label string
	// Destructive shows the label in the theme's Danger color, and keeps
	// the button from being the default.
	Destructive bool
	OnClick     func()
}

// AlertDialog asks about something important over the window while open
// is true: a title, a message and buttons, the last that is not
// Destructive being the default, in the accent color, with the focus,
// which Enter clicks; with none that is not, the alert holds the focus,
// and Enter clicks none. A click on a button runs its OnClick and closes
// the alert; Escape closes it choosing no button. A press outside it
// does nothing. It keeps inside a narrow window, its buttons wrapping onto
// more lines and a label too long for it cut short.
//
//	ui.AlertDialog(asking, "Move “Notes” to the Trash?", "You can put it back from the Trash.",
//		ui.AlertButton{Label: "Cancel"},
//		ui.AlertButton{Label: "Move to Trash", OnClick: app.trash})
func AlertDialog[T, M StringValue](open *Signal[bool], title T, message M, buttons ...AlertButton) {
	c := cur()
	def := -1
	for i, b := range buttons {
		if !b.Destructive {
			def = i
		}
	}
	dialog(c, open, layerModal|layerFill|layerEscape|layerSwallow, true, func(back, panel Element) {
		size := c.Size()
		panel.Role(RoleAlertDialog).Label(title).Style(style.Dynamic(func() style.Attr {
			// Within the room the window leaves inside the backdrop's
			// padding, its least width too.
			room := max(size.Get().Width-48, 0)
			return style.Of(style.MinWidth(min(280, room)), style.MaxWidth(min(420, room)))
		}))
		bindString(message, func(s string) {
			if x := c.e.x(panel.id); s != "" || x.acc != &emptyAcc {
				x.accOf().desc = s
			}
			c.e.mark(panel.id, dirtyAccess)
		})
		if def < 0 && len(buttons) > 0 {
			// No default: the alert holds the focus, which would go to
			// its first button, so that Enter clicks none; as a page
			// holds it, without a ring and out of Tab's way.
			panel.TabStop(false).FocusRing(false)
			c.e.setFocus(panel.id, false)
		}
		Text(title).Style(style.FontWeight(style.Bold), style.FontSize(c.Theme().FontSize+2))
		if m, ok := any(message).(string); !ok || m != "" {
			// Hidden while it says nothing.
			msg := Text(message).Style(style.TextColor(style.Palette.TextMuted))
			if !ok {
				bindString(message, func(s string) { msg.Hidden(s == "") })
			}
		}
		Row().Style(style.Gap(8), style.Wrap(true), style.Justify(style.End), style.Padding(8, 0, 0, 0)).Children(func() {
			for i, b := range buttons {
				var el Element
				if i == def {
					el = PrimaryButton(b.Label)
				} else {
					el = Button(b.Label)
				}
				el.Style(style.MaxWidth(style.Fill))
				if b.Destructive {
					el.Style(style.TextColor(style.Palette.Danger))
				}
				el.OnClick(func() {
					open.Set(false)
					if b.OnClick != nil {
						b.OnClick()
					}
				})
				if i == def {
					c.e.setFocus(el.id, c.e.focusVisible)
				}
			}
		})
	})
}
