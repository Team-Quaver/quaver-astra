//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"slices"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/platform"
)

// A flyout of a tray icon has no parent, which a popover needs, and the
// tray tells no clicks nor where its icon is: it is an undecorated
// toplevel window over the others, of the utility type on X11, in the
// middle of the primary display's work area where the platform lets apps
// place windows, which a focusable one closes as it loses the keyboard.
//
// Any other flyout (WindowOptions.Flyout) is a GtkPopover of its parent's
// content, as GTK's menus are: an xdg_popup on Wayland, which the
// compositor places with its positioner and which follows the parent by
// itself, and an override-redirect window on X11, which GDK places the same
// way, flipping, sliding and resizing it to stay on the monitor. Its CSS
// takes the popover's own background, arrow and shadow away: the content
// draws all of the flyout. A focusable flyout is a popover that hides by
// itself (autohide): it grabs the input, and closes as GtkMenu does, on a
// press outside it or when the compositor dismisses it. Other flyouts never
// take the keyboard.
//
// A window modal to a flyout is transient for the flyout's window: while it
// shows, the flyout does not hide by itself (enterFlyout, leaveFlyout).

var cbPopoverClosed ptr

// GtkPositionType of a popover's side.
var popoverSides = [...]int32{
	platform.SideBottom: 3, // GTK_POS_BOTTOM
	platform.SideTop:    2, // GTK_POS_TOP
	platform.SideRight:  1, // GTK_POS_RIGHT
	platform.SideLeft:   0, // GTK_POS_LEFT
}

// newPopover makes the window a flyout's GtkPopover, whose parent is the
// parent window's box.
func (w *window) newPopover() {
	w.popover = true
	w.win = gtkPopoverNew()
	gtkPopoverSetChild(w.win, w.box)
	gtkPopoverSetHasArrow(w.win, false)
	gtkWidgetAddCSSClass(w.win, cs("mygo-flyout"))
	gtkPopoverSetAutohide(w.win, w.opts.Flyout.Focusable)
	if p, ok := w.opts.Parent.(*window); ok && p != nil && !p.closed {
		gtkWidgetSetParent(w.win, p.box)
	}
	connect(w.win, "closed", cbPopoverClosed, ptr(w.id))
}

// initFlyout places a new flyout, before it shows.
func (w *window) initFlyout() {
	w.PlaceFlyout(*w.opts.Flyout, platform.Size{Width: w.opts.Width, Height: w.opts.Height})
}

// PlaceFlyout places a flyout next to its anchor, with the popover's
// positioner, which GTK applies again as it shows. A tray's goes in the
// middle of the primary display's work area where windows have positions.
func (w *window) PlaceFlyout(f platform.Flyout, size platform.Size) {
	if w.closed || w.opts.Flyout == nil {
		return
	}
	if f.Tray != nil {
		w.flyout, w.flyoutSize, w.placed = f, size, true
		r := platform.Centered(size, platform.PrimaryWorkArea(screen{}.Displays()))
		w.SetBounds(r) // Wayland compositors place it themselves
		return
	}
	p, ok := w.opts.Parent.(*window)
	if !ok || p.closed {
		return
	}
	w.flyout, w.flyoutSize, w.placed = f, size, true
	w.setAutohide(f.Focusable && w.modalChild() == nil)
	gtkWidgetSetSizeRequest(w.box, int32(max(size.Width, 1)), int32(max(size.Height, 1)))
	// The anchor, from the parent's content to its box.
	var at graphenePoint
	gtkWidgetComputePoint(p.contentWidget(), p.box, &graphenePoint{float32(f.Anchor.X), float32(f.Anchor.Y)}, &at)
	r := gdkRectangle{X: int32(at.X), Y: int32(at.Y), Width: int32(max(f.Anchor.Width, 1)), Height: int32(max(f.Anchor.Height, 1))}
	gtkPopoverSetPointingTo(w.win, &r)
	side := f.Side
	if int(side) >= len(popoverSides) {
		side = platform.SideBottom
	}
	gtkPopoverSetPosition(w.win, popoverSides[side])
	// The popover lines up with the anchor by its alignment across the
	// side it goes to: its start, middle or end with the anchor's.
	align := [...]int32{platform.AlignStart: 1, platform.AlignCenter: 3, platform.AlignEnd: 2}[min(int(f.Align), 2)]
	if side == platform.SideBottom || side == platform.SideTop {
		gtkWidgetSetHalign(w.win, align)
		gtkWidgetSetValign(w.win, 0) // GTK_ALIGN_FILL
	} else {
		gtkWidgetSetValign(w.win, align)
		gtkWidgetSetHalign(w.win, 0)
	}
	var dx, dy int32
	switch side {
	case platform.SideBottom:
		dy = int32(f.Gap)
	case platform.SideTop:
		dy = -int32(f.Gap)
	case platform.SideRight:
		dx = int32(f.Gap)
	case platform.SideLeft:
		dx = -int32(f.Gap)
	}
	gtkPopoverSetOffset(w.win, dx, dy)
	if gtkWidgetGetVisible(w.win) {
		gtkPopoverPresent(w.win)
	}
}

// popoverBounds returns where a flyout is on the screen: on X11 where its
// surface is, and from its anchor elsewhere.
func (w *window) popoverBounds() platform.Rect {
	width, height := int(gtkWidgetGetWidth(w.box)), int(gtkWidgetGetHeight(w.box))
	if width <= 1 {
		width, height = w.flyoutSize.Width, w.flyoutSize.Height
	}
	if p, ok := w.opts.Parent.(*window); ok && !p.closed {
		x, y := p.contentOrigin()
		if s := w.gdkSurface(); s != 0 && gtkWidgetGetMapped(w.win) && w.b.onX11 {
			if id := uint64(w.b.x11ID(s)); id != 0 {
				if ox, oy, ok := xOrigin(id); ok {
					return platform.Rect{X: int(ox), Y: int(oy), Width: width, Height: height}
				}
			}
		}
		r, _, _ := w.flyout.Place(platform.Rect{X: x + w.flyout.Anchor.X, Y: y + w.flyout.Anchor.Y,
			Width: w.flyout.Anchor.Width, Height: w.flyout.Anchor.Height},
			platform.Size{Width: width, Height: height}, platform.WorkAreaFor(platform.Rect{X: x, Y: y}, screen{}.Displays()))
		return r
	}
	return platform.Rect{Width: width, Height: height}
}

// contentOrigin returns where the window's content is on the screen, which
// X11 alone tells.
func (w *window) contentOrigin() (x, y int) {
	b := w.ContentBounds()
	return b.X, b.Y
}

// showFlyout shows a flyout, which takes the keyboard when grab is set.
func (w *window) showFlyout(grab bool) {
	if w.trayFlyout() {
		w.willShow()
		if grab {
			w.mapsActive()
			gtkWindowPresent(w.win)
		} else {
			w.mapsInactive()
			gtkWidgetSetVisible(w.win, true)
		}
		return
	}
	if gtkWidgetGetVisible(w.win) {
		return
	}
	w.b.flyouts = append(w.b.flyouts, w)
	gtkPopoverSetAutohide(w.win, grab && w.flyout.Focusable && w.modalChild() == nil)
	gtkPopoverPopup(w.win)
	w.keyboardMoved()
	if w.b.onX11 {
		followParents()
	}
}

// keyboardMoved tells the window whether a flyout's popover has the
// keyboard, which GTK grabs for one that hides by itself: a popover has
// no focus of its own, which GtkWindow's is-active would tell. As the
// popover loses it, the window it is in, still active, has it again.
func (w *window) keyboardMoved() {
	has := !w.closed && w.IsFocused()
	if has == w.keyboard {
		return
	}
	w.keyboard = has
	if has {
		w.h.Focused()
		return
	}
	w.h.Blurred()
	top := w
	for top != nil && top.popover {
		top, _ = top.opts.Parent.(*window)
	}
	if top != nil && !top.closed && gtkWindowIsActive(top.win) {
		top.h.Focused()
	}
}

// flyoutHasKeyboard reports whether a flyout's popover in the window has
// the keyboard (keyboardMoved), which the window has again as it hides.
func (w *window) flyoutHasKeyboard() bool {
	for _, f := range w.b.flyouts {
		if f.popover && !f.closed && f.isActive() && f.toplevel() == w {
			return true
		}
	}
	return false
}

var (
	cbPresentFlyouts ptr
	// flyoutsMoving tells that cbPresentFlyouts is to run.
	flyoutsMoving bool
)

// followParents has the flyouts placed again as a window moves, on X11,
// where GDK moves a popup with its parent but leaves it where it was next
// to it, off the work area too, rather than flipping it to the other
// side as it does when the popup shows: from an idle callback, once GDK
// knows the window's new place.
func followParents() {
	if cbPresentFlyouts == 0 {
		cbPresentFlyouts = purego.NewCallback(func(ptr) int32 {
			flyoutsMoving = false
			for _, f := range theBackend.flyouts {
				if !f.closed && !f.trayFlyout() && gtkWidgetGetVisible(f.win) {
					// GTK lays a popover out again only as it resizes.
					gtkWidgetQueueResize(f.win)
					gtkPopoverPresent(f.win)
				}
			}
			return 0 // G_SOURCE_REMOVE
		})
		xConfigureSeen = func(window uint64) {
			b := theBackend

			if flyoutsMoving || len(b.flyouts) == 0 {
				return
			}
			for _, f := range b.flyouts {
				if s := f.gdkSurface(); s != 0 && uint64(b.x11ID(s)) == window {
					return // a flyout placed
				}
			}
			flyoutsMoving = true
			gIdleAddFull(0, cbPresentFlyouts, 0, 0)
		}
	}
	hookXEvents()
}

// grabbed reports a flyout that shows and grabs the input.
func (w *window) grabbed() bool {
	return w.popover && !w.closed && gtkWidgetGetVisible(w.win) && gtkPopoverGetAutohide(w.win)
}

// modalChild returns the window modal to w that shows, or nil.
func (w *window) modalChild() *window {
	for _, x := range w.b.windows {
		if x.opts.Modal && x.opts.Parent == platform.Window(w) && !x.closed && gtkWidgetGetVisible(x.win) {
			return x
		}
	}
	return nil
}

// flyoutParent returns the flyout w is modal to, or nil.
func (w *window) flyoutParent() *window {
	if p, ok := w.opts.Parent.(*window); ok && p != nil && w.opts.Modal && p.opts.Flyout != nil && !p.closed {
		return p
	}
	return nil
}

// enterFlyout keeps the popover w is modal to from hiding by itself as w
// takes the input.
func (w *window) enterFlyout() {
	if p := w.flyoutParent(); p != nil && p.popover {
		p.setAutohide(false)
	}
}

// setAutohide has the popover of a flyout hide by itself, grabbing the
// input, or not. GTK unrealizes a popover whose autohide changes, which
// one that shows then shows again, as GTK grabs the input as a popover
// shows.
func (w *window) setAutohide(v bool) {
	if gtkPopoverGetAutohide(w.win) == v {
		return
	}
	shown := gtkWidgetGetVisible(w.win)
	if shown {
		w.hidingUs = true
		gtkPopoverPopdown(w.win)
		w.hidingUs = false
	}
	gtkPopoverSetAutohide(w.win, v)
	if shown {
		gtkPopoverPopup(w.win)
	}
	w.keyboardMoved()
}

// leaveFlyout lets the popover w is modal to hide by itself again, once w
// no longer shows.
func (w *window) leaveFlyout() {
	p := w.flyoutParent()
	if p == nil || !p.popover || !p.flyout.Focusable || !gtkWidgetGetVisible(p.win) || p.modalChild() != nil {
		return
	}
	p.setAutohide(true)
}

// hideFlyout hides a flyout.
func (w *window) hideFlyout() {
	w.b.flyouts = slices.DeleteFunc(w.b.flyouts, func(x *window) bool { return x == w })
	if !w.popover {
		gtkWidgetSetVisible(w.win, false)
		return
	}
	w.hidingUs = true
	gtkPopoverPopdown(w.win)
	w.hidingUs = false
	w.keyboardMoved()
}

// closePopover destroys a flyout's popover, which its parent held.
func (w *window) closePopover() {
	w.hideFlyout()
	gtkWidgetUnparent(w.win)
	if !w.closed {
		// Unparenting dropped the last reference without a destroy signal.
		w.cleanup()
		w.h.Closed()
	}
}

// closePopupsAbove closes the flyouts above parent, the topmost first, as
// the user dismissing them, or hides those that stay.
func (b *Backend) closePopupsAbove(parent *window) {
	for len(b.flyouts) > 0 {
		top := b.flyouts[len(b.flyouts)-1]
		if top == parent {
			return
		}
		top.dismissFlyout(false)
		if !top.closed && gtkWidgetGetVisible(top.win) {
			top.hideFlyout()
		}
		b.flyouts = slices.DeleteFunc(b.flyouts, func(x *window) bool { return x == top })
	}
}

// dismissFlyouts closes the focusable flyouts that grab the input as
// another window takes the keyboard, which their grab keeps from it.
func (b *Backend) dismissFlyouts(focus *window) {
	for _, w := range b.windows {
		if w != focus && w.grabbed() {
			w.dismissFlyout(false)
		}
	}
}

// dismissFlyout closes a flyout the user dismissed, as the user closing
// it. One that stays, but lost its popover (it hid by itself), hides.
func (w *window) dismissFlyout(lost bool) {
	if w.closed || w.dismissing {
		return
	}
	w.dismissing = true
	defer func() { w.dismissing = false }()
	if w.h.ShouldClose() {
		w.Close()
	} else if lost {
		w.hideFlyout()
	}
}

func initFlyoutCallbacks() {
	b := func() *Backend { return theBackend }
	// The popover hid: by itself, as the user pressed outside it, unless
	// the backend hid it.
	cbPopoverClosed = purego.NewCallback(func(popover, data ptr) {
		w := b().window(data)
		if w == nil || w.hidingUs {
			return
		}
		w.keyboardMoved()
		w.b.flyouts = slices.DeleteFunc(w.b.flyouts, func(x *window) bool { return x == w })
		w.dismissFlyout(true)
	})
}

// trayFlyout reports a flyout of a tray icon.
func (w *window) trayFlyout() bool { return w.opts.Flyout != nil && w.opts.Flyout.Tray != nil }
