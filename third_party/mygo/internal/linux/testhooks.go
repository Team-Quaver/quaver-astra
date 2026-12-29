//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"bytes"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// The functions in this file drive native UI the way a user would, for the
// GUI tests in internal/e2e. They must run on the main thread.

// TestProgramName returns the name GLib has for the program, after which
// GTK names the class of its windows and WebKitGTK the directories of its
// pages' data.
func TestProgramName() string {
	var prgname func() ptr
	if !bind(libGLib, &prgname, "g_get_prgname") {
		return ""
	}
	return goStr(prgname())
}

// TestDesktopEntryID returns the file name of the desktop entry the desktop
// knows the app by.
func TestDesktopEntryID() string { return desktopEntryID() }

// TestSetProgramName names the program (g_set_prgname) before Run, as an
// app does that gives its windows the ID of its desktop entry. It loads
// GLib itself, since Run has not loaded it yet.
func TestSetProgramName(name string) error {
	g, err := open("libglib-2.0.so.0")
	if err != nil {
		return err
	}
	var set func(name *byte)
	if !bind(g, &set, "g_set_prgname") {
		return fmt.Errorf("no g_set_prgname")
	}
	set(cs(name))
	return nil
}

// The menus of the tests are the items MyGo built them of (ownerItems):
// GTK 4 builds its own widgets of their models.

// TestActivateMenuItem activates an item of a window's menu bar, found by
// the labels along its path, as a click does. plugins/automation's menu
// request chooses items with it too.
func TestActivateMenuItem(handle uintptr, path ...string) error {
	n, err := menuItemAt(handle, path)
	if err == nil && n.action != 0 {
		activateNative(n)
	}
	return err
}

// activateNative activates an item's action, as GTK does when it is
// chosen: the action does nothing while disabled.
func activateNative(n *nativeItem) {
	loadMenuTests()
	var target ptr
	if n.radio {
		target = gVariantNewString(cs("on"))
	}
	gActionActivate(n.action, target)
}

// menuItemAt finds an item of a window's menu bar by the labels along its
// path.
func menuItemAt(handle uintptr, path []string) (*nativeItem, error) {
	w := windowByHandle(handle)
	if w == nil || w.menubar == 0 {
		return nil, fmt.Errorf("mygo: window has no menu bar")
	}
	var parent *nativeItem
	for i, label := range path {
		n := findMenuItem(w.owner, parent, label)
		if n == nil {
			return nil, fmt.Errorf("mygo: no menu item %q", label)
		}
		if i == len(path)-1 {
			return n, nil
		}
		if n.sub == 0 {
			return nil, fmt.Errorf("mygo: menu %q has no submenu", label)
		}
		parent = n
	}
	return nil, fmt.Errorf("mygo: no menu item")
}

// findMenuItem returns the item of an owner's menu labeled label, under
// parent, or nil.
func findMenuItem(owner int, parent *nativeItem, label string) *nativeItem {
	for _, n := range ownerItems[owner] {
		if n.parent == parent && !n.sep && n.label == label {
			return n
		}
	}
	return nil
}

var (
	menuTestOnce                sync.Once
	gActionActivate             func(action, param ptr)
	gObjectAddWeakPointer       func(obj ptr, location ptr)
	gSignalLookup               func(name *byte, typ uintptr) uint32
	gSignalEmitv                func(params *gValue, signal uint32, detail uint32, ret *gValue)
	gtkWidgetObserveControllers func(widget ptr) ptr
	gtkGestureClickGetType      func() uintptr
)

func loadMenuTests() {
	menuTestOnce.Do(func() {
		mustBind(libGIO, &gActionActivate, "g_action_activate")
		mustBind(libGObject, &gObjectAddWeakPointer, "g_object_add_weak_pointer")
		mustBind(libGObject, &gSignalLookup, "g_signal_lookup")
		mustBind(libGObject, &gSignalEmitv, "g_signal_emitv")
		mustBind(libGTK, &gtkWidgetObserveControllers, "gtk_widget_observe_controllers")
		mustBind(libGTK, &gtkGestureClickGetType, "gtk_gesture_click_get_type")
		if gMalloc0 == nil { // bound with accessibility
			mustBind(libGLib, &gMalloc0, "g_malloc0")
		}
	})
}

// TestMenuItemShownEnabled reports whether the action of an item of a
// window's menu bar is enabled now, as GTK shows it, without making the
// edit items as the content can act on them first, as
// TestMenuItemEnabled does.
func TestMenuItemShownEnabled(handle uintptr, path ...string) (bool, error) {
	n, err := menuItemAt(handle, path)
	if err != nil {
		return false, err
	}
	return n.visible && (n.action == 0 || gActionGetEnabled(n.action)), nil
}

// TestPressMenuBar emits pressed on the click gesture a window's menu bar
// sees presses with in the capture phase, as a press of the bar does,
// with its arguments (one press, at 2, 3), and reports whether there was
// one.
func TestPressMenuBar(handle uintptr) bool {
	w := windowByHandle(handle)
	if w == nil || w.menubar == 0 {
		return false
	}
	loadMenuTests()
	list := gtkWidgetObserveControllers(w.menubar)
	defer gObjectUnref(list)
	items, release := listModel(list)
	defer release()
	click := gtkGestureClickGetType()
	for _, c := range items {
		if !gTypeCheckInstanceIsA(c, click) || gtkEventControllerGetPropagationPhase(c) != 1 { // GTK_PHASE_CAPTURE
			continue
		}
		params := [4]gValue{
			{typ: click, data: [2]uint64{uint64(c)}},
			{typ: gTypeInt, data: [2]uint64{1}},
			{typ: gTypeDouble, data: [2]uint64{math.Float64bits(2)}},
			{typ: gTypeDouble, data: [2]uint64{math.Float64bits(3)}},
		}
		gSignalEmitv(&params[0], gSignalLookup(cs("pressed"), click), 0, nil)
		return true
	}
	return false
}

// TestWatchMenuItem watches the action and the submenu of an item of a
// window's menu bar, and returns a function that reports how many of them
// are alive still: none once the menu is gone.
func TestWatchMenuItem(handle uintptr, path ...string) (alive func() int, err error) {
	n, err := menuItemAt(handle, path)
	if err != nil {
		return nil, err
	}
	loadMenuTests()
	var locations []ptr
	for _, obj := range []ptr{n.action, n.sub} {
		if obj == 0 {
			continue
		}
		loc := gMalloc0(8) // GLib clears it as obj is finalized
		*at[ptr](loc, 0) = obj
		gObjectAddWeakPointer(obj, loc)
		locations = append(locations, loc)
	}
	return func() int {
		alive := 0
		for _, loc := range locations {
			if field[ptr](loc, 0) != 0 {
				alive++
			}
		}
		return alive
	}, nil
}

// TestConnectedFuncs returns how many Go functions are connected to
// signals (connectFunc, connectInt), which GLib forgets with the objects.
func TestConnectedFuncs() int {
	handlers.mu.Lock()
	defer handlers.mu.Unlock()
	return len(handlers.m)
}

// TestMenuItemEnabled reports whether an item of a window's menu bar,
// found as TestActivateMenuItem finds it, is enabled as its menu opens.
func TestMenuItemEnabled(handle uintptr, path ...string) (bool, error) {
	n, err := menuItemAt(handle, path)
	if err != nil {
		return false, err
	}
	windowByHandle(handle).enableEditItems()
	return n.visible && (n.action == 0 || gActionGetEnabled(n.action)), nil
}

// TestMenuItemIcon reports the size, in points, of the icon an item of a
// window's menu bar shows, 0 by 0 for none, and whether the item is
// checked: GTK shows an icon in a square of the theme's size for menus.
func TestMenuItemIcon(handle uintptr, path ...string) (width, height int, checked bool, err error) {
	n, err := menuItemAt(handle, path)
	if err != nil {
		return 0, 0, false, err
	}

	switch {
	case n.radio:
		state := gActionGetState(n.action)
		checked = goStr(gVariantGetString(state, nil)) == "on"
		gVariantUnref(state)
	case n.check:
		state := gActionGetState(n.action)
		checked = gVariantGetBoolean(state)
		gVariantUnref(state)
	}
	if image := menuItemImage(windowByHandle(handle).menubar, n.label); image != 0 {
		var minimum, w, h int32
		gtkWidgetMeasure(image, gtkOrientationHorizontal, -1, &minimum, &w, nil, nil)
		gtkWidgetMeasure(image, gtkOrientationVertical, -1, &minimum, &h, nil, nil)
		width, height = int(w), int(h)
	}
	return width, height, checked, nil
}

// menuItemImage returns the image GTK shows beside the label of an item
// of a menu, under widget, or 0 for none.
func menuItemImage(widget ptr, label string) ptr {
	loadMenuIcons()
	button := gTypeFromName(cs("GtkModelButton"))
	if button == 0 {
		return 0
	}
	text := strings.ReplaceAll(label, "_", "__")
	var found ptr
	var walk func(w ptr)
	walk = func(w ptr) {
		if found != 0 {
			return
		}
		if gTypeCheckInstanceIsA(w, button) {
			var p ptr
			gObjectGetPtr(w, cs("text"), unsafe.Pointer(&p), 0)
			if takeStr(p) == text {
				for c := gtkWidgetGetFirstChild(w); c != 0; c = gtkWidgetGetNextSibling(c) {
					if gTypeCheckInstanceIsA(c, gtkImageGetType()) && gtkWidgetGetVisible(c) {
						found = c
					}
				}
				if found == 0 {
					found = 1 // the item, without an image
				}
				return
			}
		}
		for c := gtkWidgetGetFirstChild(w); c != 0; c = gtkWidgetGetNextSibling(c) {
			walk(c)
		}
	}
	walk(widget)
	if found == 1 {
		return 0
	}
	return found
}

func windowByHandle(handle uintptr) *window {
	for _, w := range theBackend.windows {
		if w.win == handle {
			return w
		}
	}
	return nil
}

// TestMenuBarState reports whether a window shows its menu bar, and whether
// a menu of the bar is open.
func TestMenuBarState(handle uintptr) (shown, open bool) {
	w := windowByHandle(handle)
	if w == nil || w.menubar == 0 {
		return false, false
	}
	loadMenus()
	return gtkWidgetGetVisible(w.menubar), menuBarOpen(w.menubar)
}

// TestCloseMenuBar closes the menus of a window's menu bar, as Escape does.
func TestCloseMenuBar(handle uintptr) {
	w := windowByHandle(handle)
	if w == nil || w.menubar == 0 {
		return
	}
	for i := gtkWidgetGetFirstChild(w.menubar); i != 0; i = gtkWidgetGetNextSibling(i) {
		if p := menuBarPopover(i); p != 0 && gtkWidgetGetVisible(p) {
			gtkPopoverPopdown(p)
		}
	}
}

// TestActivateAccelerator presses a window's shortcut, as its keys do, and
// reports whether a menu item took it.
func TestActivateAccelerator(handle uintptr, acc string) bool {
	w := windowByHandle(handle)
	key, mods, ok := gtkAccelerator(acc)
	if w == nil || !ok {
		return false
	}
	name := takeStr(gtkAcceleratorName(key, mods))
	for _, n := range ownerItems[w.owner] {
		if n.accel == name && n.key != 0 {
			return shortcutActivated(n.key)
		}
	}
	return false
}

// TestDismissPopups closes the context menus being shown, as if the user
// pressed Escape, and reports how many there were.
func TestDismissPopups() int {
	for _, m := range theBackend.popups {
		gtkPopoverPopdown(m)
	}
	return len(theBackend.popups)
}

// TestSetDroppedFiles makes paths the files of the next drop on a window's
// page, as if they had been dragged there.
func TestSetDroppedFiles(handle uintptr, paths []string) {
	for _, w := range theBackend.windows {
		if w.win == handle {
			w.dropped = paths
		}
	}
}

// TestDefaultURLHandler returns the id of the application GLib opens URLs
// of scheme with, as xdg-open and GTK apps do.
func TestDefaultURLHandler(scheme string) string {
	info := gAppInfoGetDefaultForURIScheme(cs(scheme))
	if info == 0 {
		return ""
	}
	defer gObjectUnref(info)
	return goStr(gAppInfoGetID(info))
}

// xtest holds the functions of the XTEST extension, which fake input like
// a keyboard or mouse would, and XSync, which waits for the X server to
// make the events.
var xtest struct {
	key    func(dpy ptr, keycode uint32, press bool, delay uint64) int32
	button func(dpy ptr, button uint32, press bool, delay uint64) int32
	motion func(dpy ptr, screen int32, x, y int32, delay uint64) int32
	sync   func(dpy ptr, discard bool) int32

	queued func(dpy ptr, mode int32) int32
}

// loadXTest binds the XTEST extension and returns the X display, or 0
// without an X server.
func loadXTest() ptr {
	if !xlib.ok {
		return 0
	}
	if xtest.key == nil {
		lib, err := open("libXtst.so.6")
		x, xerr := open("libX11.so.6")
		if err != nil || xerr != nil || !bind(lib, &xtest.button, "XTestFakeButtonEvent") ||
			!bind(lib, &xtest.motion, "XTestFakeMotionEvent") || !bind(x, &xtest.sync, "XSync") ||
			!bind(x, &xtest.queued, "XEventsQueued") || !bind(lib, &xtest.key, "XTestFakeKeyEvent") {
			xtest.key = nil
			return 0
		}
	}
	return xlib.dpy
}

// sent waits for the X server to have made the events of the input faked
// on dpy. The server makes them as it handles the requests, before it
// replies to XSync's, and Xlib reads them into the app's queue, ahead of
// the reply: GDK handles them next, on the main thread, after the hook
// returns. TestInputPending tells when it did.
func sent(dpy ptr) { xtest.sync(dpy, false) }

// TestInputPending reports whether the app has events it has yet to
// handle: once it reports false after a hook faked input through XTEST,
// the app handled that input, as a window's content does on the main
// thread when GDK hands it an event. GDK leaves out a last motion, which
// it holds until the window's next frame to merge it with the next ones.
// The events wait in Xlib's queue, then in the GdkDisplay's, which GDK
// handles one at a time: a GQueue, queued_events, right after the
// display's GObject (gdkdisplayprivate.h), whose length is after its head
// and tail.
func TestInputPending() bool {
	dpy := loadXTest()
	if dpy == 0 {
		return false
	}
	const queuedAfterReading = 1
	if xtest.queued(dpy, queuedAfterReading) > 0 {
		return true
	}
	return field[uint32](gdkDisplayGetDefault(), 24+16) > 0
}

// TestPressKeys presses keys, X keysym names such as "Control_L", together
// and releases them, through the XTEST extension like a keyboard would. It
// reports false without an X server.
func TestPressKeys(names ...string) bool {
	dpy := loadXTest()
	if dpy == 0 {
		return false
	}
	var codes []uint32
	for _, n := range names {
		codes = append(codes, uint32(xlib.keysymToKeycode(dpy, xlib.stringToKeysym(cs(n)))))
	}
	for _, c := range codes {
		xtest.key(dpy, c, true, 0)
	}
	for i := len(codes) - 1; i >= 0; i-- {
		xtest.key(dpy, codes[i], false, 0)
	}
	sent(dpy)
	return true
}

// TestHoldKey presses the key of X keysym name and holds it, or releases
// it, through the XTEST extension: held, the X server's auto-repeat
// presses it again until it is released. It reports false without an X
// server, or without that key in the keyboard's layout.
func TestHoldKey(name string, press bool) bool {
	dpy := loadXTest()
	if dpy == 0 {
		return false
	}
	code := xlib.keysymToKeycode(dpy, xlib.stringToKeysym(cs(name)))
	if code == 0 {
		return false // the keyboard's layout has no such key, for now
	}
	xtest.key(dpy, uint32(code), press, 0)
	sent(dpy)
	if press {
		testHeld[name] = true
	} else {
		delete(testHeld, name)
	}
	return true
}

// testHeld holds the X keysym names of the keys TestHoldKey holds. It keeps
// them itself rather than ask the server, whose keys down may be a person's
// on a desktop.
var testHeld = map[string]bool{}

// testLockKeys are the keys that lock a modifier for the keys after them, by
// the modifier's bit in the X state, as the keyboard layouts X servers start
// with have them.
var testLockKeys = []struct {
	mask uint32
	key  string
}{
	{0x02, "Caps_Lock"}, // LockMask
	{0x10, "Num_Lock"},  // Mod2Mask
}

// TestKeyboard is what the X server keeps of a keyboard from one test to the
// next, as all of a package's tests share it.
type TestKeyboard struct {
	Locks uint32 // the bits of testLockKeys on
	Held  string // the keys TestHoldKey holds, sorted
}

func (k TestKeyboard) String() string {
	var on []string
	for _, l := range testLockKeys {
		if k.Locks&l.mask != 0 {
			on = append(on, l.key)
		}
	}
	if len(on) == 0 {
		on = append(on, "no lock key")
	}
	s := strings.Join(on, " and ") + " on"
	if k.Held != "" {
		s += ", holding " + k.Held
	}
	return s
}

// TestKeyboardState returns the keyboard's state, and false without an X
// server.
func TestKeyboardState() (TestKeyboard, bool) {
	dpy := loadXTest()
	if dpy == 0 {
		return TestKeyboard{}, false
	}
	var root, child uint64
	var rootX, rootY, winX, winY int32
	var mask uint32
	xlib.queryPointer(dpy, xlib.root, &root, &child, &rootX, &rootY, &winX, &winY, &mask)
	k := TestKeyboard{Held: strings.Join(slices.Sorted(maps.Keys(testHeld)), " ")}
	for _, l := range testLockKeys {
		k.Locks |= mask & l.mask
	}
	return k, true
}

// TestRestoreKeyboard puts the keyboard back in state k, which held no key
// that it doesn't hold now, pressing the lock keys that differ.
func TestRestoreKeyboard(k TestKeyboard) {
	held := strings.Fields(k.Held)
	for name := range testHeld {
		if !slices.Contains(held, name) {
			TestHoldKey(name, false)
		}
	}
	now, ok := TestKeyboardState()
	if !ok {
		return
	}
	for _, l := range testLockKeys {
		if (now.Locks^k.Locks)&l.mask != 0 {
			TestHoldKey(l.key, true)
			TestHoldKey(l.key, false)
		}
	}
}

// TestMovePointer moves the pointer to a point of the screen through the
// XTEST extension like a mouse would. It reports false without an X server.
func TestMovePointer(x, y int) bool {
	dpy := loadXTest()
	if dpy == 0 {
		return false
	}
	xtest.motion(dpy, -1, int32(x), int32(y), 0) // -1: the pointer's screen
	sent(dpy)
	return true
}

// TestPressButton presses or releases the first mouse button the same way.
func TestPressButton(press bool) bool { return pressButton(1, press) }

// pressButton presses or releases a mouse button, 1 the primary, 3 the
// secondary.
func pressButton(button uint32, press bool) bool {
	dpy := loadXTest()
	if dpy == 0 {
		return false
	}
	xtest.button(dpy, button, press, 0)
	sent(dpy)
	return true
}

// TestPopups returns the labels of the items of the context menus being
// shown, "-" for separators.
func TestPopups() [][]string {
	var menus [][]string
	for _, owner := range theBackend.popupOwners {
		labels := []string{}
		for _, n := range ownerItems[owner] {
			if n.parent != nil {
				continue
			}
			label := n.label
			if n.sep {
				label = "-"
			}
			labels = append(labels, label)
		}
		menus = append(menus, labels)
	}
	return menus
}

// popupItem returns the item labeled label of a context menu being shown,
// and its popover.
func popupItem(label string) (*nativeItem, ptr) {
	for i, owner := range theBackend.popupOwners {
		if n := findMenuItem(owner, nil, label); n != nil {
			return n, theBackend.popups[i]
		}
	}
	return nil, 0
}

// TestPopupItemEnabled reports whether the item labeled label of a context
// menu being shown is enabled, and whether there is one.
func TestPopupItemEnabled(label string) (enabled, ok bool) {
	n, _ := popupItem(label)
	if n == nil {
		return false, false
	}
	return n.action == 0 || gActionGetEnabled(n.action), true
}

// TestChoosePopupItem chooses the item labeled label of a context menu
// being shown, and closes the menu, and reports whether it has one.
func TestChoosePopupItem(label string) bool {
	n, popover := popupItem(label)
	if n == nil {
		return false
	}
	if n.action != 0 {
		activateNative(n)
	}
	gtkPopoverPopdown(popover)
	return true
}

// TestResizeCursor returns the name of the resize cursor a frameless
// window shows over an edge of its page, or "".
func TestResizeCursor(handle uintptr) string {
	for _, w := range theBackend.windows {
		if w.win == handle && w.cursor.on {
			return resizeEdges[w.cursor.edge].cursor
		}
	}
	return ""
}

// TestNotifyActive has GTK tell again that the window is active or not
// (notify::is-active), as GDK does on X11 when a popover's grab takes X's
// focus from the window and gives it back.
func TestNotifyActive(handle uintptr) {
	var notify func(obj ptr, name *byte)
	if !bind(libGObject, &notify, "g_object_notify") {
		return
	}
	for _, w := range theBackend.windows {
		if w.win == handle && !w.popover && !w.closed {
			notify(w.win, cs("is-active"))
		}
	}
}

// TestUsePortalShortcuts makes global shortcuts bind through the XDG desktop
// portal, as on Wayland, and reports whether the desktop offers it.
func TestUsePortalShortcuts(on bool) bool {
	portalShortcutsOnly = on
	return !on || portalVersion(shortcutsPortal) != 0
}

// descendants calls f with each widget under widget, depth first.
func descendants(widget ptr, f func(ptr)) {
	for c := gtkWidgetGetFirstChild(widget); c != 0; c = gtkWidgetGetNextSibling(c) {
		f(c)
		descendants(c, f)
	}
}

var gtkButtonGetType func() uintptr

// buttonsOf returns the title buttons under widget, GtkWindowControls'
// buttons, in order, with their names: "minimize", "maximize" or "close".
func buttonsOf(widget ptr) (names []string, buttons []ptr) {
	if gtkButtonGetType == nil {
		mustBind(libGTK, &gtkButtonGetType, "gtk_button_get_type")
	}
	buttonType := gtkButtonGetType()
	descendants(widget, func(c ptr) {
		if !gtkWidgetGetVisible(c) || !gTypeCheckInstanceIsA(c, buttonType) {
			return
		}
		for _, name := range []string{"minimize", "maximize", "close"} {
			if gtkWidgetHasCSSClass(c, cs(name)) {
				names, buttons = append(names, name), append(buttons, c)
			}
		}
	})
	return names, buttons
}

// titleButtons returns the title buttons shown over the content of a
// window with a hidden title bar, in order across its bars.
func titleButtons(w *window) (names []string, buttons []ptr) {
	if w == nil || w.controls == nil {
		return nil, nil
	}
	for _, bar := range w.controls.bars {
		if bar != 0 {
			n, b := buttonsOf(bar)
			names, buttons = append(names, n...), append(buttons, b...)
		}
	}
	return names, buttons
}

// TestTitleButtons returns the names of the title buttons over the page of
// a window with a hidden title bar.
func TestTitleButtons(handle uintptr) []string {
	names, _ := titleButtons(windowByHandle(handle))
	return names
}

// TestPressTitleButton clicks one of them.
func TestPressTitleButton(handle uintptr, name string) bool {
	loadMenus() // gtk_widget_activate
	names, buttons := titleButtons(windowByHandle(handle))
	for i, n := range names {
		if n == name {
			return gtkWidgetActivate(buttons[i])
		}
	}
	return false
}

// onScreen returns where (x, y), in DIPs, of widget in a window is on the
// X screen, in its pixels, and false off X11.
func onScreen(w *window, widget ptr, x, y float64) (int, int, bool) {
	laidOut(w)
	id := w.xid()
	if id == 0 || widget == 0 {
		return 0, 0, false
	}
	ox, oy, ok := xOriginPixels(id)
	if !ok {
		return 0, 0, false
	}
	var p graphenePoint
	if !gtkWidgetComputePoint(widget, w.win, &graphenePoint{float32(x), float32(y)}, &p) {
		return 0, 0, false
	}
	var tx, ty float64
	gtkNativeGetSurfaceTransform(w.win, &tx, &ty)
	scale := float64(max(gdkSurfaceGetScaleFactor(w.gdkSurface()), 1))
	return int(ox) + int((float64(p.X)+tx)*scale), int(oy) + int((float64(p.Y)+ty)*scale), true
}

// laidOut runs the main loop until GTK has laid out a window that shows:
// GTK 4 does as its frame clock ticks after the window shows, where GTK 3
// did at once, and input before reaches no widget.
func laidOut(w *window) {
	for !w.closed && gtkWidgetGetMapped(w.win) && gtkWidgetGetWidth(w.win) == 0 {
		gMainContextIteration(0, true)
	}
}

// TestClickSurface clicks (x, y), in DIPs, in a window showing native UI,
// through the XTEST extension like a mouse would. It reports false for a
// window showing a web page, and without an X server.
func TestClickSurface(handle uintptr, x, y float64) bool {
	return clickSurface(handle, x, y, 1)
}

// TestMiddleClickSurface clicks (x, y), in DIPs, in a window showing
// native UI with the middle mouse button, through XTEST.
func TestMiddleClickSurface(handle uintptr, x, y float64) bool {
	return clickSurface(handle, x, y, 2)
}

func clickSurface(handle uintptr, x, y float64, button uint32) bool {
	w := windowByHandle(handle)
	if w == nil || w.surface == nil {
		return false
	}
	sx, sy, ok := onScreen(w, w.contentWidget(), x, y)
	if !ok || !TestMovePointer(sx, sy) {
		return false
	}
	return pressButton(button, true) && pressButton(button, false)
}

// TestClickPage clicks (x, y), in DIPs, in the page of a window's web
// view, through XTEST, as a user clicks it.
func TestClickPage(handle uintptr, x, y float64) bool {
	return clickPage(handle, x, y, 1)
}

// TestRightClickPage clicks (x, y) in a window's page with the secondary
// button, as TestClickPage does with the primary.
func TestRightClickPage(handle uintptr, x, y float64) bool {
	return clickPage(handle, x, y, 3)
}

func clickPage(handle uintptr, x, y float64, button uint32) bool {
	w := windowByHandle(handle)
	if w == nil || w.surface != nil || w.web == 0 {
		return false
	}
	sx, sy, ok := onScreen(w, w.web, x, y)
	if !ok || !TestMovePointer(sx, sy) {
		return false
	}
	return pressButton(button, true) && pressButton(button, false)
}

// TestSideButton clicks a mouse's back or forward button (buttons 8 and
// 9) in a window showing native UI, through XTEST.
func TestSideButton(handle uintptr, back bool) bool {
	button := uint32(9)
	if back {
		button = 8
	}
	return clickSurface(handle, 20, 20, button)
}

// TestDragSurface presses the primary button at the first of points, in
// DIPs, in a window showing native UI, moves the pointer through the
// others, and releases it at the last, through XTEST.
func TestDragSurface(handle uintptr, points [][2]float64) bool {
	w := windowByHandle(handle)
	if w == nil || w.surface == nil || len(points) < 2 {
		return false
	}
	move := func(p [2]float64) bool {
		x, y, ok := onScreen(w, w.contentWidget(), p[0], p[1])
		return ok && TestMovePointer(x, y)
	}
	if !move(points[0]) || !pressButton(1, true) {
		return false
	}
	for _, p := range points[1:] {
		move(p)
	}
	return pressButton(1, false)
}

// TestRightClickSurface clicks (x, y) with the secondary button, as
// TestClickSurface does with the primary.
func TestRightClickSurface(handle uintptr, x, y float64) bool {
	return clickSurface(handle, x, y, 3)
}

// TestWheelSurface turns a mouse's wheel a notch down at (x, y), in DIPs,
// in a window showing native UI, through XTEST (button 5), over whatever
// shows there: the content, or a web view's page.
func TestWheelSurface(handle uintptr, x, y float64) bool {
	return clickSurface(handle, x, y, 5)
}

// TestHasRecentItem reports whether the shared recent files list holds the
// file at path, as App.AddRecentDocument put it there.
func TestHasRecentItem(path string) bool {
	return gtkRecentManagerHasItem(gtkRecentManagerGetDefault(), cs(fileURI(path)))
}

// TestWindowTitle returns the title GTK gives a window.
func TestWindowTitle(handle uintptr) string { return goStr(gtkWindowGetTitle(handle)) }

// TestPinchSurface pinches a touchpad at (x, y), in DIPs, in a window
// showing native UI, from 1 to scale: the begin, update and end of GDK's
// pinch, which only Wayland makes and GTK 4 cannot be handed, go to the
// content as GDK's own do.
func TestPinchSurface(handle uintptr, x, y, scale float64) bool {
	w := windowByHandle(handle)
	if w == nil || w.surface == nil {
		return false
	}
	for i, at := range []float64{1, scale, scale} {
		phase := 1 // update
		switch i {
		case 0:
			phase = 0 // begin
		case 2:
			phase = 2 // end
		}
		w.surface.pinchAt(phase, x, y, at, 0)
	}
	return true
}

// pageOf returns the window whose handle is handle, or with webView 0 or
// more, its web view of that index.
func pageOf(handle uintptr, webView int) *window {
	w := windowByHandle(handle)
	if w == nil || webView < 0 {
		return w
	}
	if webView >= len(w.webViews) {
		return nil
	}
	return w.webViews[webView]
}

// TestPageGestures reports whether a swipe navigates and a pinch magnifies
// the page of a window, or with webView 0 or more, of its web view of that
// index: the web view's enable-back-forward-navigation-gestures setting,
// and whether its zoom gesture takes events. ok is false without that page.
func TestPageGestures(handle uintptr, webView int) (swipe, pinch, ok bool) {
	w := pageOf(handle, webView)
	if w == nil || w.web == 0 {
		return false, false, false
	}
	var phase func(c ptr) int32
	g := zoomGesture(w.web)
	if g == 0 || !bind(libGTK, &phase, "gtk_event_controller_get_propagation_phase") {
		return false, false, false
	}
	var on int32 // gboolean
	gObjectGetPtr(webkitWebViewGetSettings(w.web), cs("enable-back-forward-navigation-gestures"), unsafe.Pointer(&on), 0)
	return on != 0, phase(g) != 0, true // GTK_PHASE_NONE
}

// TestPinchPage would pinch a touchpad over a page: GTK 4 takes no events
// but the display's, so it reports false.
func TestPinchPage(handle uintptr, webView int, x, y float64, scales []float64) bool { return false }

// lastTray returns the tray icon made last, nil for none.
func lastTray() *tray {
	var last *tray
	for _, t := range trays.byID {
		if last == nil || t.id > last.id {
			last = t
		}
	}
	return last
}

// TestActivateTray activates the tray icon made last, as a panel does when
// its icon is double-clicked (Activate). It reports false when the icon
// answers no activation: no click has anywhere to go.
func TestActivateTray() bool {
	t := lastTray()
	if t == nil || !t.activatable {
		return false
	}
	t.h.Clicked()
	return true
}

// TrayPixmap is an image the tray icon gives the panel (IconPixmap): its
// size and its ARGB32 pixels in network byte order.
type TrayPixmap struct {
	Width, Height int
	ARGB          []byte
}

// TestTrayPixmaps returns the images the tray icon made last gives the
// panel.
func TestTrayPixmaps() []TrayPixmap {
	t := lastTray()
	if t == nil {
		return nil
	}
	out := make([]TrayPixmap, len(t.pixmaps))
	for i, p := range t.pixmaps {
		out[i] = TrayPixmap{int(p.w), int(p.h), p.argb}
	}
	return out
}

// TestTrayID returns the ID of the tray icon made last, its
// StatusNotifierItem Id.
func TestTrayID() string {
	if t := lastTray(); t != nil {
		return t.name
	}
	return ""
}

// Decorations are what TestDecorations reports.
type Decorations struct {
	// CSD tells that GTK decorates the window itself (useCSD).
	CSD bool
	// Room is the room its decorations take around the window's content,
	// left, top, right and bottom: the shadow and the border, where GTK
	// resizes the window. Content is the size of the page or the native
	// UI, below a menu bar.
	Room    [4]int
	Content [2]int
	// OnX11 tells the display.
	OnX11 bool
}

// TestDecorations reports how GTK decorates a window.
func TestDecorations(handle uintptr) Decorations {
	d := Decorations{OnX11: theBackend.onX11}
	w := windowByHandle(handle)
	if w == nil {
		return d
	}
	surface := w.gdkSurface()
	if surface == 0 {
		return d
	}
	var tx, ty float64
	gtkNativeGetSurfaceTransform(w.win, &tx, &ty)
	var box, content grapheneRect
	gtkWidgetComputeBounds(w.box, w.win, &box)
	gtkWidgetComputeBounds(w.contentWidget(), w.contentWidget(), &content)
	sw, sh := float64(gdkSurfaceGetWidth(surface)), float64(gdkSurfaceGetHeight(surface))
	left, top := tx+float64(box.X), ty+float64(box.Y)
	d.CSD = w.csd
	d.Room = [4]int{int(left), int(top), int(sw - left - float64(box.Width)), int(sh - top - float64(box.Height))}
	d.Content = [2]int{int(content.Width), int(content.Height)}
	return d
}

// pageMenu returns the context menu WebKitGTK shows over a page of ours, a
// GtkPopoverMenu of a web view, or 0.
func pageMenu() ptr {
	var popoverMenuType func() uintptr
	if !bind(libGTK, &popoverMenuType, "gtk_popover_menu_get_type") {
		return 0
	}
	for web := range theBackend.byWebView {
		for c := gtkWidgetGetFirstChild(web); c != 0; c = gtkWidgetGetNextSibling(c) {
			if gTypeCheckInstanceIsA(c, popoverMenuType()) && gtkWidgetGetVisible(c) {
				return c
			}
		}
	}
	return 0
}

// pageMenuItem is an item of a page's context menu, from its model.
type pageMenuItem struct {
	label, action string
	target        ptr // GVariant, or 0
	sep           bool
}

// pageMenuItems returns the items of a popover menu's model, "-" between
// its sections.
func pageMenuItems(menu ptr) []pageMenuItem {
	var getModel func(p ptr) ptr
	var nItems func(m ptr) int32
	var attr func(m ptr, i int32, name *byte, typ ptr) ptr
	var link func(m ptr, i int32, name *byte) ptr
	var variantType func(s *byte) ptr
	if !bind(libGTK, &getModel, "gtk_popover_menu_get_menu_model") || !bind(libGIO, &nItems, "g_menu_model_get_n_items") ||
		!bind(libGIO, &attr, "g_menu_model_get_item_attribute_value") || !bind(libGIO, &link, "g_menu_model_get_item_link") ||
		!bind(libGLib, &variantType, "g_variant_type_checked_") {
		return nil
	}
	str := func(m ptr, i int32, name string) string {
		v := attr(m, i, cs(name), variantType(cs("s")))
		if v == 0 {
			return ""
		}
		defer gVariantUnref(v)
		return goStr(gVariantGetString(v, nil))
	}
	var items []pageMenuItem
	var walk func(m ptr)
	walk = func(m ptr) {
		for i := range nItems(m) {
			if section := link(m, i, cs("section")); section != 0 {
				if len(items) > 0 && !items[len(items)-1].sep {
					items = append(items, pageMenuItem{label: "-", sep: true})
				}
				walk(section)
				gObjectUnref(section)
				continue
			}
			items = append(items, pageMenuItem{label: withoutMnemonic(str(m, i, "label")), action: str(m, i, "action"),
				target: attr(m, i, cs("target"), 0)})
		}
	}
	walk(getModel(menu))
	for len(items) > 0 && items[len(items)-1].sep {
		items = items[:len(items)-1]
	}
	return items
}

// TestPageMenu returns the labels of the items of the context menu shown
// over a page, without their mnemonics' underscores, "-" for separators,
// and false when none is shown.
func TestPageMenu() ([]string, bool) {
	menu := pageMenu()
	if menu == 0 {
		return nil, false
	}
	labels := []string{}
	for _, it := range pageMenuItems(menu) {
		labels = append(labels, it.label)
	}
	return labels, true
}

// TestChoosePageMenuItem chooses the item labeled label (without its
// mnemonic) of the context menu shown over a page, which closes it, and
// reports whether it has one.
func TestChoosePageMenuItem(label string) bool {
	menu := pageMenu()
	if menu == 0 {
		return false
	}
	var activate func(w ptr, name *byte, target ptr) bool
	if !bind(libGTK, &activate, "gtk_widget_activate_action_variant") {
		return false
	}
	for _, it := range pageMenuItems(menu) {
		if !it.sep && it.label == label && it.action != "" {
			activate(menu, cs(it.action), it.target)
			gtkPopoverPopdown(menu)
			return true
		}
	}
	return false
}

// TestDismissPageMenu closes the context menu shown over a page, if one is.
func TestDismissPageMenu() {
	if menu := pageMenu(); menu != 0 {
		gtkPopoverPopdown(menu)
	}
}

// TestBackgroundThrottlingOff reports whether the page of a window, or of
// its first web view, has every background throttling feature WebKitGTK
// has turned off, and how many it has.
func TestBackgroundThrottlingOff(handle uintptr, webView bool) (off bool, features int) {
	w := windowByHandle(handle)
	if w == nil {
		return false, 0
	}
	web := w.web
	if webView {
		if len(w.webViews) == 0 {
			return false, 0
		}
		web = w.webViews[0].web
	}
	if web == 0 {
		return false, 0
	}
	var enabled func(settings, f ptr) bool
	if !bind(libWebKit, &enabled, "webkit_settings_get_feature_enabled") {
		return false, 0
	}
	settings := webkitWebViewGetSettings(web)
	off = true
	eachWebKitFeature(backgroundFeatures[:], func(f ptr) {
		features++
		off = off && !enabled(settings, f)
	})
	return off, features
}

// TestHighRefreshRate reports whether the page of a window, or of its web
// view at index webView (or the window's own page when webView < 0), has
// WebKitGTK's PreferPageRenderingUpdatesNear60FPS feature turned off, and
// whether WebKitGTK exposes that feature.
func TestHighRefreshRate(handle uintptr, webView int) (enabled, supported bool) {
	w := windowByHandle(handle)
	if w == nil {
		return false, false
	}
	web := w.web
	if webView >= 0 {
		if webView >= len(w.webViews) {
			return false, false
		}
		web = w.webViews[webView].web
	}
	if web == 0 {
		return false, false
	}
	var isEnabled func(settings, f ptr) bool
	if !bind(libWebKit, &isEnabled, "webkit_settings_get_feature_enabled") {
		return false, false
	}
	settings := webkitWebViewGetSettings(web)
	eachWebKitFeature([]string{highRefreshRateFeature}, func(f ptr) {
		supported = true
		enabled = !isEnabled(settings, f)
	})
	return enabled, supported
}

// TestMockCaptureDevices turns on a window's MediaStream and WebKit's
// mock camera and microphone, which getUserMedia() captures without
// devices, for the pages it loads from then on.
func TestMockCaptureDevices(handle uintptr) bool {
	w := windowByHandle(handle)
	if w == nil || w.web == 0 {
		return false
	}
	settings := webkitWebViewGetSettings(w.web)
	gObjectSetBool(settings, cs("enable-media-stream"), true, 0)
	gObjectSetBool(settings, cs("enable-mock-capture-devices"), true, 0)
	return true
}

// TitleBarStyle is how GTK styles the title buttons of a header bar.
type TitleBarStyle struct {
	// Button is the size of what a title button draws, in DIPs: GTK 4's
	// buttons fill the bar's height and draw their round image, whose
	// border box this is.
	Button [2]int
}

// buttonFace returns the size of the image of a title button: what it
// draws.
func buttonFace(button ptr) [2]int {
	for c := gtkWidgetGetFirstChild(button); c != 0; c = gtkWidgetGetNextSibling(c) {
		var r grapheneRect
		if gtkWidgetComputeBounds(c, c, &r) {
			return [2]int{int(r.Width), int(r.Height)}
		}
	}
	return [2]int{}
}

// TestTitleBarStyle makes the window controls of a header bar with a close
// button, as GTK's own title bars have, in a window it never shows, and
// returns how the style providers style them.
func TestTitleBarStyle() TitleBarStyle {
	var allocate func(w ptr, width, height, baseline int32, transform ptr)
	mustBind(libGTK, &allocate, "gtk_widget_allocate")
	// GtkWindowControls makes its buttons once in a window.
	win := gtkWindowNew()
	defer gtkWindowDestroy(win)
	bar := gtkHeaderBarNew()
	gtkHeaderBarSetDecorationLayout(bar, cs(":close"))
	gtkWindowSetTitlebar(win, bar)
	var minimum, width, height int32
	gtkWidgetMeasure(bar, gtkOrientationHorizontal, -1, &minimum, &width, nil, nil)
	gtkWidgetMeasure(bar, gtkOrientationVertical, width, &minimum, &height, nil, nil)
	allocate(bar, width, height, -1, 0)
	var s TitleBarStyle
	if _, buttons := buttonsOf(bar); len(buttons) > 0 {
		s.Button = buttonFace(buttons[0])
	}
	return s
}

// TestTitleButtonSizes returns the sizes of what the title buttons over the
// page of a window with a hidden title bar draw, in DIPs, as
// TitleBarStyle.Button.
func TestTitleButtonSizes(handle uintptr) [][2]int {
	_, buttons := titleButtons(windowByHandle(handle))
	sizes := make([][2]int, len(buttons))
	for i, b := range buttons {
		sizes[i] = buttonFace(b)
	}
	return sizes
}

// TestTitleButtonBoxes returns the sizes of the title buttons over the
// page of a window with a hidden title bar, in DIPs, inside their CSS
// margins: their border boxes, 0 by 0 until GTK lays them out.
func TestTitleButtonBoxes(handle uintptr) [][2]int {
	_, buttons := titleButtons(windowByHandle(handle))
	sizes := make([][2]int, len(buttons))
	for i, b := range buttons {
		var r grapheneRect
		gtkWidgetComputeBounds(b, b, &r)
		sizes[i] = [2]int{int(r.Width), int(r.Height)}
	}
	return sizes
}

// TestX11Selection reads the CLIPBOARD selection as an X client apart from
// GTK does, such as Klipper: its targets, and the bytes of target. GTK 4
// reads only the targets that are MIME types. It is called off the main
// thread, which answers; ok is false off X11.
func TestX11Selection(target string) (targets []string, value []byte, ok bool) {
	return testX11Selection("CLIPBOARD", target)
}

// TestX11Primary reads PRIMARY with a separate X11 connection.
func TestX11Primary() (value []byte, ok bool) {
	_, value, ok = testX11Selection("PRIMARY", "UTF8_STRING")
	return value, ok
}

func testX11Selection(selection, target string) (targets []string, value []byte, ok bool) {
	if !xlib.ok {
		return nil, nil, false
	}
	lib, err := open("libX11.so.6")
	if err != nil {
		return nil, nil, false
	}
	var (
		openDisplay   func(name *byte) ptr
		closeDisplay  func(dpy ptr) int32
		createWindow  func(dpy ptr, parent uint64, x, y int32, w, h, border uint32, borderPixel, background uint64) uint64
		destroyWindow func(dpy ptr, w uint64) int32
		internAtom    func(dpy ptr, name *byte, onlyIfExists bool) uint64
		atomName      func(dpy ptr, atom uint64) ptr
		convert       func(dpy ptr, selection, target, property, requestor, time uint64) int32
		nextEvent     func(dpy ptr, event unsafe.Pointer) int32
		defaultRoot   func(dpy ptr) uint64
		getProperty   func(dpy ptr, w, prop uint64, offset, length int64, del bool, reqType uint64, actualType *uint64, actualFormat *int32, nitems, after *uint64, data *ptr) int32
		free          func(p ptr) int32
	)
	if !bind(lib, &openDisplay, "XOpenDisplay") || !bind(lib, &closeDisplay, "XCloseDisplay") ||
		!bind(lib, &createWindow, "XCreateSimpleWindow") || !bind(lib, &destroyWindow, "XDestroyWindow") ||
		!bind(lib, &internAtom, "XInternAtom") || !bind(lib, &atomName, "XGetAtomName") ||
		!bind(lib, &convert, "XConvertSelection") || !bind(lib, &nextEvent, "XNextEvent") ||
		!bind(lib, &defaultRoot, "XDefaultRootWindow") || !bind(lib, &getProperty, "XGetWindowProperty") ||
		!bind(lib, &free, "XFree") {
		return nil, nil, false
	}
	dpy := openDisplay(nil)
	if dpy == 0 {
		return nil, nil, false
	}
	defer closeDisplay(dpy)
	win := createWindow(dpy, defaultRoot(dpy), 0, 0, 1, 1, 0, 0, 0)
	defer destroyWindow(dpy, win)
	sel, prop := internAtom(dpy, cs(selection), false), internAtom(dpy, cs("MYGO_SELECTION"), false)
	// get converts the selection to a target and returns the property's
	// format and items, false where the owner refused.
	get := func(t uint64) (format int32, data []byte, n uint64, ok bool) {
		convert(dpy, sel, t, prop, win, 0) // CurrentTime
		var event [24]uint64               // XEvent
		for {
			nextEvent(dpy, unsafe.Pointer(&event[0]))
			if int32(event[0]) == 31 { // SelectionNotify
				break
			}
		}
		if event[7] == 0 { // XSelectionEvent.property
			return 0, nil, 0, false
		}
		var typ, after uint64
		var p ptr
		getProperty(dpy, win, prop, 0, 1<<24, true, 0, &typ, &format, &n, &after, &p)
		if p == 0 {
			return format, nil, 0, true
		}
		defer free(p)
		size := n
		if format == 32 {
			size *= 8 // Xlib's 32-bit items are longs
		} else if format == 16 {
			size *= 2
		}
		return format, bytes.Clone(unsafe.Slice(at[byte](p, 0), size)), n, true
	}
	_, atoms, n, ok := get(internAtom(dpy, cs("TARGETS"), false))
	if !ok {
		return nil, nil, true
	}
	for i := range n {
		if name := atomName(dpy, *(*uint64)(unsafe.Pointer(&atoms[i*8]))); name != 0 {
			targets = append(targets, goStr(name))
			free(name)
		}
	}
	if slices.Contains(targets, target) {
		_, value, _, _ = get(internAtom(dpy, cs(target), false))
	}
	return targets, value, true
}

// X11Hints are what a window's X window tells the window manager, as its
// properties are on the server.
type X11Hints struct {
	// OK is false off X11 or before the window is realized.
	OK bool
	// States are the atoms of _NET_WM_STATE.
	States []string
	// Protocols are the atoms of WM_PROTOCOLS.
	Protocols []string
	// Desktop is _NET_WM_DESKTOP, -1 without it.
	Desktop int64
	// Input is the input hint of WM_HINTS, and HasInput whether it has one.
	Input, HasInput bool
	// UserTime is _NET_WM_USER_TIME, on the window that has it, -1 without.
	UserTime int64
	// MaxSize is WM_NORMAL_HINTS' maximum size, in the screen's pixels,
	// zero without one; Aspect its minimum and maximum aspect ratios.
	MaxSize [2]int
	Aspect  [4]int
	// MotifFunctions is the functions word of _MOTIF_WM_HINTS, and
	// HasMotifFunctions whether MWM_HINTS_FUNCTIONS is set.
	MotifFunctions    uint64
	HasMotifFunctions bool
	// Scale is xScale, the screen's pixels in one of GDK's.
	Scale int
}

// TestX11Hints reads a window's X properties from the server.
func TestX11Hints(handle uintptr) X11Hints {
	w := windowByHandle(handle)
	if w == nil || !xlib.ok {
		return X11Hints{}
	}
	id := w.xid()
	if id == 0 {
		return X11Hints{}
	}
	var atomName func(dpy ptr, atom uint64) ptr
	if !bind(xlib.lib, &atomName, "XGetAtomName") {
		return X11Hints{}
	}
	h := X11Hints{OK: true, Desktop: -1, UserTime: -1, Scale: int(xScale())}
	for _, a := range xCardinals(id, "_NET_WM_STATE") {
		if p := atomName(xlib.dpy, a); p != 0 {
			h.States = append(h.States, goStr(p))
			xlib.free(p)
		}
	}
	for _, a := range xCardinals(id, "WM_PROTOCOLS") {
		if p := atomName(xlib.dpy, a); p != 0 {
			h.Protocols = append(h.Protocols, goStr(p))
			xlib.free(p)
		}
	}
	if d := xCardinals(id, "_NET_WM_DESKTOP"); len(d) == 1 {
		h.Desktop = int64(uint32(d[0]))
	}
	// GDK sets it on the window named by _NET_WM_USER_TIME_WINDOW when the
	// window manager supports it, and on the window itself otherwise.
	windows := []uint64{id}
	if v := xCardinals(id, "_NET_WM_USER_TIME_WINDOW"); len(v) == 1 {
		windows = []uint64{v[0], id}
	}
	for _, tw := range windows {
		if v := xCardinals(tw, "_NET_WM_USER_TIME"); len(v) == 1 {
			h.UserTime = int64(uint32(v[0]))
			break
		}
	}
	if p := xlib.getWMHints(xlib.dpy, id); p != 0 {
		hints := field[xWMHints](p, 0)
		xlib.free(p)
		h.HasInput, h.Input = hints.flags&xInputHint != 0, hints.input != 0
	}
	var size xSizeHints
	var supplied int64
	if xlib.getWMNormalHints(xlib.dpy, id, unsafe.Pointer(&size), &supplied) != 0 {
		if size.flags&xPMaxSize != 0 {
			h.MaxSize = [2]int{int(size.maxWidth), int(size.maxHeight)}
		}
		if size.flags&xPAspect != 0 {
			h.Aspect = [4]int{int(size.minAspectX), int(size.minAspectY), int(size.maxAspectX), int(size.maxAspectY)}
		}
	}
	if m := xCardinals(id, "_MOTIF_WM_HINTS"); len(m) >= 2 && m[0]&(1<<0) != 0 {
		h.HasMotifFunctions, h.MotifFunctions = true, m[1]
	}
	return h
}

// TestX11WindowID returns the X window ID of handle, or 0 off X11.
func TestX11WindowID(handle uintptr) uint64 {
	w := windowByHandle(handle)
	if w == nil || !xlib.ok {
		return 0
	}
	return w.xid()
}

// TestX11InputFocus returns the X window that currently holds the X11
// keyboard input focus (XGetInputFocus), or 0 off X11.
func TestX11InputFocus() uint64 {
	if !xlib.ok {
		return 0
	}
	var getFocus func(dpy ptr, focus *uint64, revertTo *int32) int32
	if !bind(xlib.lib, &getFocus, "XGetInputFocus") {
		return 0
	}
	var focus uint64
	var revertTo int32
	getFocus(xlib.dpy, &focus, &revertTo)
	return focus
}

// TestX11SetInputFocus gives the X11 keyboard input focus to handle's X
// window, for tests running on a bare X server without a window manager.
func TestX11SetInputFocus(handle uintptr) {
	w := windowByHandle(handle)
	if w == nil || !xlib.ok {
		return
	}
	id := w.xid()
	if id == 0 {
		return
	}
	var setFocus func(dpy ptr, focus uint64, revertTo int32, time uint64) int32
	if !bind(xlib.lib, &setFocus, "XSetInputFocus") {
		return
	}
	const revertToParent = 2
	xlib.errorTrapPush(xlib.display)
	setFocus(xlib.dpy, id, revertToParent, 0)
	xlib.flush(xlib.dpy)
	xlib.errorTrapPop(xlib.display)
}

// TestX11SendTakeFocus sends a WM_PROTOCOLS/WM_TAKE_FOCUS ClientMessage
// directly to handle's X window, as ICCCM window managers (such as Openbox)
// send when a Globally Active window is clicked.
func TestX11SendTakeFocus(handle uintptr) {
	w := windowByHandle(handle)
	if w == nil || !xlib.ok {
		return
	}
	id := w.xid()
	s := w.gdkSurface()
	if id == 0 || s == 0 {
		return
	}
	var ev [24]uint64
	b := unsafe.Pointer(&ev[0])
	*(*int32)(b) = xClientMessageEvent
	*(*int32)(unsafe.Add(b, xeSendEvent)) = 1
	*(*ptr)(unsafe.Add(b, 24)) = xlib.dpy
	*(*uint64)(unsafe.Add(b, xeWindow)) = id
	*(*uint64)(unsafe.Add(b, 40)) = xatom("WM_PROTOCOLS")
	*(*int32)(unsafe.Add(b, 48)) = 32
	*(*uint64)(unsafe.Add(b, 56)) = xatom("WM_TAKE_FOCUS")
	*(*uint64)(unsafe.Add(b, 64)) = uint64(xlib.serverTime(s))
	xlib.errorTrapPush(xlib.display)
	xlib.sendEvent(xlib.dpy, id, false, 0, b)
	xlib.flush(xlib.dpy)
	xlib.errorTrapPop(xlib.display)
}

// TestX11AddProtocol appends protocol to handle's WM_PROTOCOLS property,
// simulating GDK rewriting WM_PROTOCOLS anew.
func TestX11AddProtocol(handle uintptr, protocol string) {
	w := windowByHandle(handle)
	if w == nil || !xlib.ok {
		return
	}
	if id := w.xid(); id != 0 {
		xAppendAtoms(id, "WM_PROTOCOLS", "ATOM", xatom(protocol))
		xlib.flush(xlib.dpy)
	}
}

var gtkCriticals struct {
	n  atomic.Int32
	cb ptr
}

// TestGTKCriticals returns how many criticals GTK logged since it was first
// called of its calls of windows given another object, a popover: they
// log that GTK_IS_WINDOW failed, and do nothing.
func TestGTKCriticals() int {
	if gtkCriticals.cb == 0 {
		var setHandler func(domain *byte, levels uint32, fn, data ptr) uint32
		var defaultHandler func(domain ptr, level uint32, message, data ptr)
		if !bind(libGLib, &setHandler, "g_log_set_handler") || !bind(libGLib, &defaultHandler, "g_log_default_handler") {
			return 0
		}
		gtkCriticals.cb = purego.NewCallback(func(domain ptr, level uint32, message, data ptr) {
			if strings.Contains(goStr(message), "GTK_IS_WINDOW") {
				gtkCriticals.n.Add(1)
			}
			defaultHandler(domain, level, message, data)
		})
		const critical = 1 << 3 // G_LOG_LEVEL_CRITICAL
		setHandler(cs("Gtk"), critical, gtkCriticals.cb, 0)
	}
	return int(gtkCriticals.n.Load())
}

// TestModals returns how many waits on nested main loops Quit would end
// now (runModal).
func TestModals() int { return len(theBackend.modals) }

// TestEndModals ends the waits on nested main loops as Quit does, without
// quitting the app.
func TestEndModals() {
	for _, m := range slices.Clone(theBackend.modals) {
		m.dismiss()
	}
}

// TestX11StuckOwner owns the CLIPBOARD selection as an X client apart from
// GTK, offering the target mime and never answering a request for it, as
// an app that hangs does. stop gives the selection up. ok is false off X11.
func TestX11StuckOwner(mime string) (stop func(), ok bool) {
	if !xlib.ok {
		return nil, false
	}
	var (
		openDisplay  func(name *byte) ptr
		closeDisplay func(dpy ptr) int32
		createWindow func(dpy ptr, parent uint64, x, y int32, w, h, border uint32, borderPixel, background uint64) uint64
		internAtom   func(dpy ptr, name *byte, onlyIfExists bool) uint64
		setOwner     func(dpy ptr, selection, owner, time uint64) int32
		pending      func(dpy ptr) int32
		nextEvent    func(dpy ptr, event unsafe.Pointer) int32
		change       func(dpy ptr, w, prop, typ uint64, format, mode int32, data unsafe.Pointer, n int32) int32
		send         func(dpy ptr, w uint64, propagate bool, mask int64, event unsafe.Pointer) int32
		flush        func(dpy ptr) int32
		defaultRoot  func(dpy ptr) uint64
	)
	l := xlib.lib
	if !bind(l, &openDisplay, "XOpenDisplay") || !bind(l, &closeDisplay, "XCloseDisplay") ||
		!bind(l, &createWindow, "XCreateSimpleWindow") || !bind(l, &internAtom, "XInternAtom") ||
		!bind(l, &setOwner, "XSetSelectionOwner") || !bind(l, &pending, "XPending") ||
		!bind(l, &nextEvent, "XNextEvent") || !bind(l, &change, "XChangeProperty") ||
		!bind(l, &send, "XSendEvent") || !bind(l, &flush, "XFlush") || !bind(l, &defaultRoot, "XDefaultRootWindow") {
		return nil, false
	}
	dpy := openDisplay(nil)
	if dpy == 0 {
		return nil, false
	}
	win := createWindow(dpy, defaultRoot(dpy), 0, 0, 1, 1, 0, 0, 0)
	atom := func(name string) uint64 { return internAtom(dpy, cs(name), false) }
	clipboard, targets, offered, atomType := atom("CLIPBOARD"), atom("TARGETS"), atom(mime), atom("ATOM")
	setOwner(dpy, clipboard, win, 0)
	flush(dpy)
	done, stopped := make(chan struct{}), make(chan struct{})
	// The connection is the goroutine's alone, which polls it: Xlib is
	// not made thread-safe for a wait another thread ends.
	go func() {
		defer close(stopped)
		defer closeDisplay(dpy)
		var ev [24]uint64 // XEvent
		for {
			select {
			case <-done:
				return
			default:
			}
			if pending(dpy) == 0 {
				time.Sleep(5 * time.Millisecond)
				continue
			}
			nextEvent(dpy, unsafe.Pointer(&ev[0]))
			// XSelectionRequestEvent: requestor 40, selection 48, target
			// 56, property 64, time 72.
			if int32(ev[0]) != xSelectionRequest || ev[7] != targets {
				continue // the data, never answered
			}
			requestor, property := ev[5], ev[8]
			list := []uint64{targets, offered}
			change(dpy, requestor, property, atomType, 32, 0, unsafe.Pointer(&list[0]), int32(len(list)))
			// XSelectionEvent: requestor 32, selection 40, target 48,
			// property 56, time 64.
			var reply [24]uint64
			reply[0] = xSelectionNotify
			reply[2] = 1 // send_event
			reply[3] = uint64(dpy)
			reply[4], reply[5], reply[6], reply[7], reply[8] = requestor, ev[6], targets, property, ev[9]
			send(dpy, requestor, false, 0, unsafe.Pointer(&reply[0]))
			flush(dpy)
		}
	}()
	return func() {
		close(done)
		<-stopped
	}, true
}

// TestHoldClipboardRead keeps the next synchronous read of the clipboard
// waiting, once its data came, until a key is pressed in a window of
// native UI, as a read of another app's clipboard does that answers
// slower than the user types on. stop ends the wait.
func TestHoldClipboardRead() (stop func()) {
	stopped := false
	testReadHeld = func() func() bool {
		pressed := false
		testSurfaceEvent = func(event ptr) {
			if gdkEventGetEventType(event) == gdkKeyPress {
				pressed = true
			}
		}
		return func() bool {
			if pressed || stopped {
				testSurfaceEvent = nil
			}
			return pressed || stopped
		}
	}
	return func() {
		stopped = true
		testReadHeld, testSurfaceEvent = nil, nil
	}
}

// TestAddUserCSS loads css at the user's priority, as GTK does the user's
// gtk.css, and returns a function that removes it.
func TestAddUserCSS(css string) (remove func()) {
	display := gdkDisplayGetDefault()
	provider := gtkCSSProviderNew()
	gtkCSSProviderLoadFromString(provider, cs(css))
	gtkStyleContextAddProviderForDisplay(display, provider, priorityUser)
	return func() {
		gtkStyleContextRemoveProviderForDisplay(display, provider)
		gObjectUnref(provider)
	}
}

// TestResolvedDark reports whether the window background GTK resolves is
// dark, and whether it resolves one.
func TestResolvedDark() (dark, ok bool) {
	if !bindThemeColors() {
		return false, false
	}
	return resolvedDark()
}

// hoverHooks are GTK's functions TestHoveredTitleButtonColor needs, which
// nothing else does.
var hoverHooks struct {
	setState   func(w ptr, flags int32, clear bool)
	unsetState func(w ptr, flags int32)
	color      func(w ptr, rgba *[4]float32)
}

// TestHoveredTitleButtonColor returns the color, as 8-bit RGBA, that the
// title button name over the page of a window with a hidden title bar
// takes while the pointer is over it, and false without that button.
func TestHoveredTitleButtonColor(handle uintptr, name string) ([4]uint8, bool) {
	if hoverHooks.color == nil {
		if !bind(libGTK, &hoverHooks.setState, "gtk_widget_set_state_flags") ||
			!bind(libGTK, &hoverHooks.unsetState, "gtk_widget_unset_state_flags") ||
			!bind(libGTK, &hoverHooks.color, "gtk_widget_get_color") {
			hoverHooks.color = nil
			return [4]uint8{}, false
		}
	}
	const prelight = 1 << 1 // GTK_STATE_FLAG_PRELIGHT, as under the pointer
	names, buttons := titleButtons(windowByHandle(handle))
	for i, n := range names {
		if n != name {
			continue
		}
		var c [4]float32
		hoverHooks.setState(buttons[i], prelight, false)
		hoverHooks.color(buttons[i], &c)
		hoverHooks.unsetState(buttons[i], prelight)
		var rgba [4]uint8
		for j, v := range c {
			rgba[j] = uint8(math.Round(float64(v) * 255))
		}
		return rgba, true
	}
	return [4]uint8{}, false
}

// TitleBarCompositor is what a hidden title bar's buttons depend on under
// a Wayland compositor (titlebar.go).
type TitleBarCompositor struct {
	// PrefersServer reports a compositor besides KWin that prefers
	// server-side decorations, and Tiles that it has shown no window of
	// the app a window menu or minimizing, so that hidden title bars have
	// no buttons.
	PrefersServer, Tiles bool
	// Capabilities are the window's GdkToplevelCapabilities, and Known
	// reports that GTK has them (GTK 4.20) and the window is mapped.
	Capabilities uint32
	Known        bool
	// Start and End are the window buttons of the desktop's layout.
	Start, End string
}

// TestTitleBarCompositor tells what the window's compositor decides of its
// hidden title bar's buttons.
func TestTitleBarCompositor(handle uintptr) TitleBarCompositor {
	w := windowByHandle(handle)
	b := w.b
	c := TitleBarCompositor{PrefersServer: b.prefersServerDecorations(), Tiles: b.compositorTiles()}
	c.Start, c.End = buttonLayout()
	if gdkToplevelGetCapabilities == nil {
		bind(libGDK, &gdkToplevelGetCapabilities, "gdk_toplevel_get_capabilities")
	}
	if s := w.gdkSurface(); s != 0 && gdkToplevelGetCapabilities != nil && gtkWidgetGetMapped(w.win) {
		c.Capabilities, c.Known = gdkToplevelGetCapabilities(s), true
	}
	return c
}
