//go:build darwin && !ios

package darwin

import (
	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo/internal/platform"
)

// A flyout with Flyout.Popover shows its web view or surface in an
// NSPopover, which draws the system's material and arrow, and animates.
// AppKit places it against the anchor: the arrow points at the anchor's
// middle, on the side the flyout asks for, which AppKit flips where the
// screen has no room. The popover makes its window as it shows: w.win is
// that window while it shows. AppKit gives a popover that shows the
// keyboard, focusable or not, while its parent stays the key window, which
// the popover's window says it is too. A focusable flyout's popover is
// transient: it asks the delegate (popoverShouldClose:) before it closes on
// a click elsewhere or on its anchor, as WindowHandler.ShouldClose decides.

const (
	popoverBehaviorApplicationDefined = 0
	popoverBehaviorTransient          = 1
)

// holdPopover keeps a transient popover open as a window is modal to it,
// as an application-defined one, until it hides: refusing AppKit's close
// instead left it open for good, as AppKit then no longer closed it on
// clicks elsewhere, and ate the clicks on its tray icon (#1055, as #1050).
// Making it transient again once it shows does not have AppKit close it
// on clicks elsewhere either: held (popoverHeld), the clicks elsewhere
// close it as they close other focusable flyouts (closeHeldPopovers).
func (w *window) holdPopover() {
	if w.popover == 0 || w.closed || !w.flyout.Focusable || w.popoverHeld {
		return
	}
	w.popoverHeld = true
	send(w.popover, "setBehavior:", popoverBehaviorApplicationDefined)
	w.b.watchOutsideClicks()
}

// closeHeldPopovers closes the popovers held open (holdPopover) that no
// window is modal to anymore, for a press in another window, in the app
// (win), or outside it (0), unless on a popover's tray icon, whose click
// toggles it.
func (b *Backend) closeHeldPopovers(win id) {
	var open []*window
	for _, w := range b.byNSWindow {
		if !w.popoverHeld || w.closed || w.win == win || !sendBool(w.popover, "isShown") || w.modalChild() != nil {
			continue
		}
		if t, ok := w.flyout.Tray.(*tray); ok && (t.pressed() || win != 0 && t.button != 0 && send(t.button, "window") == win) {
			continue
		}
		open = append(open, w)
	}
	for _, w := range open {
		if !w.closed && w.h.ShouldClose() {
			w.Close()
		}
	}
}

func (w *window) createPopover(content NSRect) {
	w.delegate = alloc("MyGoWindowDelegate")
	w.createContent(content)
	w.popover = w.b.takePopover()
	view := w.view
	if w.opts.BackgroundColor != nil {
		// The content view's background reaches the window's bounds, and
		// its safe area keeps the content out of the arrow, which takes
		// the color too (hasFullSizeContent, macOS 14).
		w.popoverBackground = msgInitRect(send(class("NSView"), "alloc"), sel("initWithFrame:"), NSRect{Size: content.Size})
		send(w.popoverBackground, "setWantsLayer:", 1)
		send(w.popoverBackground, "setAutoresizingMask:", nsViewWidthHeightSizable)
		w.setPopoverBackground(*w.opts.BackgroundColor)
		send(w.popoverBackground, "addSubview:", uintptr(w.view))
		constrainToSafeArea(w.view, w.popoverBackground)
		view = w.popoverBackground
	} else {
		send(w.view, "setAutoresizingMask:", nsViewWidthHeightSizable)
	}
	w.popoverController = alloc("NSViewController")
	send(w.popoverController, "setView:", uintptr(view))
	send(w.popover, "setContentViewController:", uintptr(w.popoverController))
	if respondsTo(w.popover, "setHasFullSizeContent:") {
		// A reused popover must not keep the previous flyout's setting.
		send(w.popover, "setHasFullSizeContent:", boolArg(w.popoverBackground != 0))
	}
	msgSetSize(w.popover, sel("setContentSize:"), content.Size)
	behavior := uintptr(popoverBehaviorApplicationDefined)
	if w.flyout.Focusable {
		behavior = popoverBehaviorTransient
	}
	send(w.popover, "setBehavior:", behavior)
	send(w.popover, "setDelegate:", uintptr(w.delegate))
	w.register()
}

// constrainToSafeArea pins view to the safe area of parent, whose layout
// guide NSPopover keeps clear of the arrow when hasFullSizeContent is set.
func constrainToSafeArea(view, parent id) {
	send(view, "setTranslatesAutoresizingMaskIntoConstraints:", 0)
	guide := send(parent, "safeAreaLayoutGuide")
	for _, anchor := range []string{"topAnchor", "bottomAnchor", "leftAnchor", "rightAnchor"} {
		c := send(send(view, anchor), "constraintEqualToAnchor:", uintptr(send(guide, anchor)))
		send(c, "setActive:", boolArg(true))
	}
}

func (w *window) setPopoverBackground(c platform.Color) {
	send(send(w.popoverBackground, "layer"), "setBackgroundColor:", uintptr(send(nsColor(c), "CGColor")))
}

// fitPopoverContent sizes the popover's content, so that the area the
// content keeps is the size asked for. The content view of a popover with
// a background reaches the popover's bounds, and its safe area keeps the
// content out of the arrow, which the content view reaches into: the
// arrow's region is measured and added to the size asked for, as the
// region is known only once the popover shows.
func (w *window) fitPopoverContent(size platform.Size) {
	want := NSSize{float64(size.Width), float64(size.Height)}
	if w.popoverBackground != 0 {
		// The popover's frame lays out the content view, which sets the
		// safe area that keeps the content out of the arrow.
		if w.win != 0 {
			send(send(w.win, "contentView"), "layoutSubtreeIfNeeded")
		}
		send(w.popoverBackground, "layoutSubtreeIfNeeded")
		cur := msgSize(w.popover, sel("contentSize"))
		safe := msgRect(w.popoverBackground, sel("safeAreaRect")).Size
		if safe.Width > 0 && safe.Height > 0 {
			want.Width += cur.Width - safe.Width
			want.Height += cur.Height - safe.Height
		}
	}
	if want == msgSize(w.popover, sel("contentSize")) {
		return
	}
	msgSetSize(w.popover, sel("setContentSize:"), want)
}

// popoverAnchor returns the view the popover shows from, the anchor in it
// and the edge of it the popover goes to: the parent's content view, which
// is not flipped, or the button of a tray's status item. view is 0 when
// there is none.
func (w *window) popoverAnchor() (view id, r NSRect, edge uint) {
	// NSRectEdge
	edge = map[platform.Side]uint{platform.SideBottom: 1, platform.SideTop: 3, platform.SideRight: 2, platform.SideLeft: 0}[w.flyout.Side]
	if t, ok := w.flyout.Tray.(*tray); ok {
		if t.item == 0 || !t.Visible() || send(t.button, "window") == 0 {
			return 0, r, edge
		}
		return t.button, msgRect(t.button, sel("bounds")), edge
	}
	a, p := w.flyout.Anchor, w.parent
	if p == nil || p.closed || p.view == 0 {
		return 0, r, edge
	}
	h := msgRect(p.view, sel("bounds")).Size.Height
	r = NSRect{
		Origin: NSPoint{float64(a.X), h - float64(a.Y) - float64(max(a.Height, 1))},
		Size:   NSSize{float64(max(a.Width, 1)), float64(max(a.Height, 1))},
	}
	return p.view, r, edge
}

func (w *window) showPopover() {
	view, r, edge := w.popoverAnchor()
	if view == 0 || sendBool(w.popover, "isShown") {
		return
	}
	w.popoverClosing = false
	if w.popoverHeld {
		w.popoverHeld = false
		send(w.popover, "setBehavior:", popoverBehaviorTransient)
	}
	// A status item's contrast appearance can differ from the app's theme.
	// Give the whole popover (including its arrow) the content's appearance.
	send(w.popover, "setAppearance:", uintptr(send(w.b.app, "effectiveAppearance")))
	if w.flyout.Tray != nil {
		// The popover of a menu bar app takes the keyboard of an app the
		// user did not activate, as AppKit's own status items' do.
		send(w.b.app, "activateIgnoringOtherApps:", 1)
	}
	w.fitPopoverContent(w.flyoutSize)
	w.withTrayOnScreen(func(moved bool) {
		if moved {
			// AppKit places an animated popover again as its animation
			// ends, when the item is back off the screen.
			send(w.popover, "setAnimates:", 0)
			defer send(w.popover, "setAnimates:", 1)
		}
		msgRectIDUint(w.popover, sel("showRelativeToRect:ofView:preferredEdge:"), r, view, edge)
		w.adoptPopoverWindow()
		// The arrow's region is known now that the popover shows: the content
		// keeps the size asked for.
		w.fitPopoverContent(w.flyoutSize)
	})
	w.highlightTray(true)
}

// withTrayOnScreen calls place, which has AppKit place the popover, with the
// window of the tray icon it shows from on its screen, and puts the window
// back after. A menu bar that hides itself, as over a full-screen app, slides
// its items' windows off the top of the screen, and AppKit places the popover
// of a view on no screen at a side of a screen, far from the icon. moved
// reports whether the window was off the screen.
func (w *window) withTrayOnScreen(place func(moved bool)) {
	var win id
	if t, ok := w.flyout.Tray.(*tray); ok && t.item != 0 {
		win = send(t.button, "window")
	}
	if win == 0 {
		place(false)
		return
	}
	var screens []NSRect
	withPool(func() {
		for _, s := range arrayItems(send(class("NSScreen"), "screens")) {
			screens = append(screens, msgRect(s, sel("frame")))
		}
	})
	frame := msgRect(win, sel("frame"))
	over := aboveScreen(frame, screens)
	if over == 0 {
		place(false)
		return
	}
	msgSetPoint(win, sel("setFrameOrigin:"), NSPoint{X: frame.Origin.X, Y: frame.Origin.Y - over})
	defer msgSetPoint(win, sel("setFrameOrigin:"), frame.Origin)
	place(true)
}

// aboveScreen returns how far a menu bar item's window reaches over the top
// of the screen whose menu bar it is in, at most its height, once that menu
// bar hid; 0 while it shows. The window may then be in another screen, one
// above its own.
func aboveScreen(item NSRect, screens []NSRect) float64 {
	middle, top := item.Origin.X+item.Size.Width/2, item.Origin.Y+item.Size.Height
	for _, s := range screens {
		if middle < s.Origin.X || middle >= s.Origin.X+s.Size.Width {
			continue
		}
		if over := top - (s.Origin.Y + s.Size.Height); over > 0 && over <= item.Size.Height {
			return over
		}
	}
	return 0
}

// highlightTray highlights the tray icon a popover shows from while it
// shows, as AppKit's status items are while their menus show.
func (w *window) highlightTray(on bool) {
	if t, ok := w.flyout.Tray.(*tray); ok && t.item != 0 {
		send(t.button, "highlight:", boolArg(on))
	}
}

// adoptPopoverWindow makes the window the popover shows in the flyout's.
// The flyout's delegate is the popover's, not that window's, so it hears
// the window's occlusion changes (windowDidChangeOcclusionState:) from the
// notification center instead, until it forgets the window: package ui
// holds the frames asked for while the flyout is hidden (holdFrame), and
// draws them once the surface tells it shows (SurfaceShown), as for
// MyGo's own windows (#2053).
func (w *window) adoptPopoverWindow() {
	win := send(w.view, "window")
	if win == 0 || win == w.win {
		return
	}
	w.forgetPopoverWindow()
	w.win = win
	w.b.byNSWindow[win] = w
	if w.surface != nil {
		send(win, "makeFirstResponder:", uintptr(w.surface.view))
		send(send(class("NSNotificationCenter"), "defaultCenter"), "addObserver:selector:name:object:", uintptr(w.delegate),
			uintptr(sel("windowDidChangeOcclusionState:")), uintptr(nsString(occlusionNotification)), uintptr(win))
		w.tellPopoverOcclusion()
	}
}

const occlusionNotification = "NSWindowDidChangeOcclusionStateNotification"

func (w *window) forgetPopoverWindow() {
	if w.win == 0 {
		return
	}
	if w.surface != nil {
		send(send(class("NSNotificationCenter"), "defaultCenter"), "removeObserver:name:object:", uintptr(w.delegate),
			uintptr(nsString(occlusionNotification)), uintptr(w.win))
	}
	delete(w.b.byNSWindow, w.win)
	w.win = 0
	// Without its window the flyout shows nothing (surface.visible).
	w.tellPopoverOcclusion()
}

// tellPopoverOcclusion tells a popover flyout's surface whether some of it
// shows, as its window's occlusion changes, as the popover shows
// (popoverDidShow:), in case AppKit tells nothing of its window's
// occlusion, and as the flyout forgets its window: only when that changed
// since it last told (popoverShown), as each of these may tell the same.
func (w *window) tellPopoverOcclusion() {
	if w.surface == nil {
		return
	}
	if kind, ok := occlusionChange(&w.popoverShown, w.surface.visible()); ok {
		w.surface.send(platform.SurfaceEvent{Kind: kind})
	}
}

// occlusionChange returns the event that tells a surface last told shown
// or hidden (shown) that it is visible or not now, and records it; ok is
// false when it was told so already.
func occlusionChange(shown *bool, visible bool) (kind platform.SurfaceEventKind, ok bool) {
	if *shown == visible {
		return 0, false
	}
	*shown = visible
	if visible {
		return platform.SurfaceShown, true
	}
	return platform.SurfaceHidden, true
}

// placePopover moves a popover that shows to the anchor, at the size.
func (w *window) placePopover() {
	if !sendBool(w.popover, "isShown") {
		return
	}
	w.withTrayOnScreen(func(bool) { w.fitPopoverContent(w.flyoutSize) })
	if _, r, _ := w.popoverAnchor(); w.flyout.Tray == nil {
		msgSetRect(w.popover, sel("setPositioningRect:"), r)
	}
}

// hidePopover closes the popover, which shows again with Show, and gives
// the keyboard it had back to the parent.
func (w *window) hidePopover() {
	if !sendBool(w.popover, "isShown") {
		return
	}
	key := w.win != 0 && sendBool(w.win, "isKeyWindow")
	w.popoverClosing = true
	send(w.popover, "close")
	if p := w.parent; key && p != nil && !p.closed && sendBool(p.win, "isVisible") {
		send(p.win, "makeKeyWindow")
	}
}

// closePopover destroys the flyout, at once.
func (w *window) closePopover() {
	send(w.popover, "setAnimates:", 0)
	w.hidePopover()
	w.cleanup()
	w.h.Closed()
}

func (w *window) cleanupPopover() {
	w.forgetPopoverWindow()
	p := w.popover
	w.popover = 0
	// A popover that Hide closes with its animation still shows (isShown),
	// and tells it closed (popoverDidClose:) only as the animation ends,
	// which can be after the flyout is gone.
	closing := w.popoverClosing || sendBool(p, "isShown")
	w.b.givePopover(p, closing)
	if sendBool(p, "isShown") {
		w.highlightTray(false)
		send(p, "setAnimates:", 0)
		send(p, "close")
	}
	send(p, "setContentViewController:", 0)
	release(w.popoverController)
	w.popoverController = 0
	if w.popoverBackground != 0 {
		// The content leaves the background, which is released with it.
		send(w.view, "removeFromSuperview")
		release(w.popoverBackground)
		w.popoverBackground = 0
	}
}

// takePopover returns an NSPopover for a flyout to show in: one a closed
// flyout gave back (givePopover), or a new one.
func (b *Backend) takePopover() id {
	if n := len(b.sparePopovers); n > 0 {
		p := b.sparePopovers[n-1]
		b.sparePopovers = b.sparePopovers[:n-1]
		send(p, "setAnimates:", 1) // closePopover turned it off
		return p
	}
	return alloc("NSPopover")
}

// givePopover keeps the NSPopover of a closed flyout for the next one to
// show in, instead of releasing it. On macOS 26 an NSPopover that has
// shown leaves its material's backdrop behind once it is released, a
// graphics surface a little larger than the popover (3.4 MB for one of
// 280×230), so an app that shows a new popover flyout at each click of
// its tray icon grew by that much at each. Reused, a popover keeps one
// backdrop: the app holds as many as it showed at once.
//
// A popover still closing becomes spare once it tells it closed, to
// spareDelegate (spareClosed): shown by another flyout before that, it
// showed nothing, and its late popoverDidClose: closed that flyout.
func (b *Backend) givePopover(p id, closing bool) {
	if b.spareDelegate == 0 {
		b.spareDelegate = alloc("MyGoWindowDelegate") // in no window: windowFor is nil
		b.closingPopovers = map[id]bool{}
	}
	send(p, "setDelegate:", uintptr(b.spareDelegate))
	if closing {
		b.closingPopovers[p] = true
		return
	}
	b.sparePopovers = append(b.sparePopovers, p)
}

// spareClosed makes a popover a closed flyout gave back while it was
// closing spare, as it tells it closed.
func (b *Backend) spareClosed(p id) {
	if b.closingPopovers[p] {
		delete(b.closingPopovers, p)
		b.sparePopovers = append(b.sparePopovers, p)
	}
}

func popoverDelegateMethods() []objc.MethodDef {
	b := func() *Backend { return theBackend }
	return []objc.MethodDef{
		// The user clicked elsewhere, in a transient popover, or on its
		// tray icon, the positioning view, whose click AppKit eats: the
		// icon's action never comes, so the click only closes it. AppKit
		// asks on the release (macOS 26) or on the press, and keeping it
		// open on a press on the icon kept it open for good, as it then no
		// longer closed on clicks elsewhere either (#1050).
		method("popoverShouldClose:", func(self id, _ objc.SEL, popover id) bool {
			if w := b().windowFor(self); w != nil {
				return w.h.ShouldClose()
			}
			return true
		}),
		// The popover's window shows, its opening animation over: what
		// waited for it draws, unless its occlusion told so already.
		method("popoverDidShow:", func(self id, _ objc.SEL, n id) {
			if w := b().windowFor(self); w != nil {
				// The arrow's region may be known only now.
				w.fitPopoverContent(w.flyoutSize)
				w.tellPopoverOcclusion()
			}
		}),
		method("popoverDidClose:", func(self id, _ objc.SEL, n id) {
			if self == b().spareDelegate {
				b().spareClosed(send(n, "object"))
				return
			}
			w := b().windowFor(self)
			if w == nil {
				return
			}
			w.highlightTray(false)
			w.forgetPopoverWindow()
			if w.popoverClosing {
				w.popoverClosing = false
				return
			}
			w.cleanup()
			w.h.Closed()
		}),
	}
}

// pressed reports whether the user is pressing the icon's button: the
// event being handled is a press on it, or a mouse button is down with the
// pointer over it, or over the copy of it the user last clicked (frame),
// as when the app hears of the press only after it made the app resign,
// or in a monitor of other apps' events, which the menu bar's are on
// recent macOS.
func (t *tray) pressed() bool {
	if t.item == 0 {
		return false
	}
	win := send(t.button, "window")
	if win == 0 {
		return false
	}
	if ev := send(t.b.app, "currentEvent"); ev != 0 && send(ev, "window") == win {
		switch sendInt(ev, "type") {
		case 1, 3: // NSEventTypeLeftMouseDown, RightMouseDown
			p := msgPointFromView(t.button, sel("convertPoint:fromView:"), msgPoint(ev, sel("locationInWindow")), 0)
			return inRect(p, msgRect(t.button, sel("bounds")))
		}
	}
	if send(class("NSEvent"), "pressedMouseButtons") == 0 {
		return false
	}
	return inRect(msgPoint(class("NSEvent"), sel("mouseLocation")), t.frame())
}

// inRect reports whether p is in r, its far edges excluded.
func inRect(p NSPoint, r NSRect) bool {
	return p.X >= r.Origin.X && p.Y >= r.Origin.Y && p.X < r.Origin.X+r.Size.Width && p.Y < r.Origin.Y+r.Size.Height
}
