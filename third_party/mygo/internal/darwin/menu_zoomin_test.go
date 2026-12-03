//go:build darwin && !ios

package darwin

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestZoomInTwinShortcut checks that the hidden Cmd+= twin of a "Zoom In"
// item takes Cmd+= only while the item has its role's shortcut, Cmd+Plus:
// built with another shortcut, or given another or none later, it leaves
// Cmd+= to the command the app gives it (#2620).
func TestZoomInTwinShortcut(t *testing.T) {
	load()
	registerMenuTarget()
	// NSMenu sends an item's action through the application.
	withPool(func() { send(class("NSApplication"), "sharedApplication") })
	b := &Backend{}
	zoom := func(acc string) *platform.MenuItem {
		return &platform.MenuItem{ID: 1, Label: "Zoom In", Role: "zoomIn", Accelerator: acc, Visible: true, Enabled: true}
	}
	other := &platform.MenuItem{ID: 2, Label: "Other", Accelerator: "CmdOrCtrl+=", Visible: true, Enabled: true}

	// chosen reports the title of the item menu chooses for Command and
	// chars ("Zoom In" for the item and its twin), or "" for none. Each item
	// gets an action that empties an array of its own.
	chosen := func(menu id, chars string) string {
		var title string
		withPool(func() {
			n := sendInt(menu, "numberOfItems")
			targets := make([]id, n)
			for i := range n {
				item := send(menu, "itemAtIndex:", uintptr(i))
				targets[i] = autorelease(send(send(class("NSMutableArray"), "alloc"), "init"))
				send(targets[i], "addObject:", uintptr(nsString("x")))
				send(item, "setAction:", uintptr(sel("removeAllObjects")))
				send(item, "setTarget:", uintptr(targets[i]))
			}
			ev := msgKeyEvent(class("NSEvent"), sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:"),
				10 /* NSEventTypeKeyDown */, NSPoint{}, 1<<20 /* Command */, 0, 0, 0, nsString(chars), nsString(chars), false, 0)
			sendBool(menu, "performKeyEquivalent:", uintptr(ev))
			for i, target := range targets {
				if sendInt(target, "count") == 0 {
					title = goString(send(send(menu, "itemAtIndex:", uintptr(i)), "title"))
				}
			}
		})
		return title
	}
	build := func(acc string) (id, int) {
		var menu id
		owner := newOwner()
		withPool(func() {
			menu = retain(b.buildMenu(&platform.Menu{Items: []*platform.MenuItem{zoom(acc), other}}, "", owner))
		})
		return menu, owner
	}
	check := func(menu id, chars, want, when string) {
		t.Helper()
		if got := chosen(menu, chars); got != want {
			t.Errorf("%s: Command-%s chose %q, want %q", when, chars, got, want)
		}
	}

	menu, owner := build("CmdOrCtrl+Plus")
	check(menu, "=", "Zoom In", "built with Cmd+Plus")
	check(menu, "+", "Zoom In", "built with Cmd+Plus")

	b.UpdateMenuItem(zoom("CmdOrCtrl+J"))
	check(menu, "=", "Other", "given Cmd+J")
	check(menu, "j", "Zoom In", "given Cmd+J")

	b.UpdateMenuItem(zoom(""))
	check(menu, "=", "Other", "shortcut cleared")

	b.UpdateMenuItem(zoom("CmdOrCtrl+Plus"))
	check(menu, "=", "Zoom In", "given Cmd+Plus again")
	release(menu)
	dropOwner(owner)

	menu, owner = build("CmdOrCtrl+J")
	check(menu, "=", "Other", "built with Cmd+J")
	check(menu, "j", "Zoom In", "built with Cmd+J")
	release(menu)
	dropOwner(owner)
}
