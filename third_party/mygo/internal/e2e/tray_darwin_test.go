//go:build darwin && !ios

package e2e

import (
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/darwin"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/ui"
)

// TestTrayPopoverToggle opens a focusable popover from a tray icon's click,
// as examples/menubar-flyout does, and closes it with a click on the icon,
// which does not open it again, or elsewhere, each time it opens, with
// clicks the window server delivers as the user's (#1050). macOS 26 asks
// the popover's delegate on the release; where AppKit asks on the press,
// as the reporter's macOS does, a press on the icon closes it too, which
// the test asks as AppKit would, with the button held over the icon.
func TestTrayPopoverToggle(t *testing.T) {
	tray, err := mygo.NewTray(mygo.TrayOptions{Icon: squarePNG(), ToolTip: "popover"})
	if err != nil {
		t.Skip("no tray: ", err)
	}
	defer tray.Destroy()
	waitTrayLaidOut(tray)
	elsewhere := newWindow(t, mygo.WindowOptions{Width: 300, Height: 200})
	waitOnScreen(elsewhere)

	var panel *mygo.Window // main thread only
	var shown atomic.Pointer[mygo.Window]
	// asked counts the popover's asks to close (OnClose), as AppKit's
	// popoverShouldClose: asks for a click elsewhere or on the icon.
	var clicks, opened, asked, closed atomic.Int32
	toggle := func() {
		if panel != nil {
			panel.Close()
			return
		}
		win := mygo.NewFlyout(mygo.FlyoutOptions{Tray: tray, Placement: mygo.PlacementBottom, Gap: 4, Width: 200, Height: 120,
			Focusable: true, Shadow: true, Popover: true, Content: ui.View(func() {})})
		panel = win
		shown.Store(win)
		opened.Add(1)
		win.OnClose(func(*mygo.CloseEvent) { asked.Add(1) })
		win.OnClosed(func() {
			if panel == win {
				panel = nil
			}
			closed.Add(1)
		})
	}
	tray.OnClick(func() {
		clicks.Add(1)
		toggle()
	})

	buttons := func() (downs, ups int) {
		mygo.RunOnMain(func() { downs, ups = darwin.TestMouseButtons() })
		return downs, ups
	}
	buttons() // counting from here
	// post presses or releases the button at (x, y) on screen, and waits for
	// the app to handle it: the event monitor counts it, but for a release
	// the icon's button took tracking its press, which clicks it.
	post := func(x, y float64, down bool) {
		t.Helper()
		d, u := buttons()
		k := clicks.Load()
		var ok bool
		mygo.RunOnMain(func() { ok = darwin.TestPostMouse(x, y, down) })
		if !ok {
			t.Skip("this process may not post events (Accessibility)")
		}
		eventually(t, "the app took the button's event", func() bool {
			downs, ups := buttons()
			return down && downs > d || !down && (ups > u || clicks.Load() > k)
		})
		mygo.RunOnMain(func() {}) // after the event, and what it posted
	}
	click := func(x, y float64) {
		t.Helper()
		post(x, y, true)
		post(x, y, false)
	}
	icon := func() (x, y float64) {
		b := tray.Bounds()
		return float64(b.X) + float64(b.Width)/2, float64(b.Y) + float64(b.Height)/2
	}
	clickIcon := func() { click(icon()) }
	clickElsewhere := func() {
		b := elsewhere.ContentBounds()
		click(float64(b.X)+float64(b.Width)/2, float64(b.Y)+float64(b.Height)/2)
	}
	open := func() {
		t.Helper()
		n := opened.Load()
		clickIcon()
		eventually(t, "the icon's click opened the popover", func() bool { return opened.Load() > n && shown.Load().IsVisible() })
	}
	// state says what the app took of the button's events and the
	// popover's since the counts given, for a close that never came: once
	// in a week of CI a click on the icon neither clicked it nor had AppKit
	// close the popover (#2459).
	state := func(d, u int, k, a int32) string {
		downs, ups := buttons()
		var visible bool
		if w := shown.Load(); w != nil {
			visible = w.IsVisible()
		}
		return fmt.Sprintf("presses %d, releases %d, icon clicks %d, asks to close %d; the popover shows: %v",
			downs-d, ups-u, clicks.Load()-k, asked.Load()-a, visible)
	}
	// closes closes the open popover with close, and checks that it stays
	// closed once the app handled what close did.
	closes := func(what string, close func()) {
		t.Helper()
		n, c := opened.Load(), closed.Load()
		d, u := buttons()
		k, a := clicks.Load(), asked.Load()
		close()
		if !wait.Poll(func() bool { return closed.Load() > c }) {
			t.Fatalf("the popover closed by %s never happened (waited %v): %s", what, wait.Guard, state(d, u, k, a))
		}
		mygo.RunOnMain(func() {}) // after what the close posted
		if opened.Load() != n || shown.Load().IsVisible() {
			t.Fatalf("%s opened the popover again", what)
		}
	}
	for range 2 {
		open()
		closes("a click elsewhere", clickElsewhere)
		open()
		closes("a click on the icon", clickIcon)
		open()
		closes("a click elsewhere after the icon's", clickElsewhere)
	}

	// A press on the icon, which the button tracks here, as AppKit asks
	// where it closes the popover on presses.
	open()
	c := closed.Load()
	x, y := icon()
	post(x, y, true)
	var ok bool
	mygo.RunOnMain(func() { ok = darwin.TestClosePopover(shown.Load().NativeHandle()) })
	if !ok {
		t.Fatal("the flyout shows no popover")
	}
	eventually(t, "the popover closed by a press on the icon", func() bool { return closed.Load() > c })
	// The button, which AppKit leaves the press to here, clicks as it is
	// released: the popover opens again.
	post(x, y, false)
	mygo.RunOnMain(func() {
		if panel != nil {
			panel.Close()
		}
	})
	open()
	closes("a click elsewhere after a press on the icon", clickElsewhere)
}

// TestTrayPopoverHiddenMenuBar shows a popover from a tray icon in a menu bar
// that hid itself, which slides the icon off the top of the screen, and
// resizes it there: it stays centered on the icon rather than go to a side of
// a screen.
func TestTrayPopoverHiddenMenuBar(t *testing.T) {
	tray, err := mygo.NewTray(mygo.TrayOptions{Icon: squarePNG(), ToolTip: "popover"})
	if err != nil {
		t.Skip("no tray: ", err)
	}
	defer tray.Destroy()
	waitTrayLaidOut(tray)
	fl := mygo.NewFlyout(mygo.FlyoutOptions{Tray: tray, Placement: mygo.PlacementBottom, Width: 40, Height: 120, Hidden: true, Popover: true,
		Content: ui.View(func() {})})
	defer fl.Destroy()
	var restore func()
	mygo.RunOnMain(func() { restore = darwin.TestHideTrayItems() })
	if restore == nil {
		t.Skip("the icon is in no menu bar")
	}
	defer mygo.RunOnMain(restore)
	icon := tray.Bounds()
	centered := func(height int) func() bool {
		return func() bool {
			b := fl.Bounds()
			off := b.X + b.Width/2 - (icon.X + icon.Width/2)
			return b.Height >= height && b.Height < height+40 && off >= -2 && off <= 2
		}
	}
	fl.Show()
	eventually(t, "the popover shown centered on the icon", centered(120))
	fl.SetSize(40, 200)
	eventually(t, "the popover resized centered on the icon", centered(200))
}

// TestTrayMonospacedTitle keeps a tray item's width as the letters of its
// title change, the title keeping its length (#225): with only its digits
// at one width, "M" is wider than "B", and a rate that changes units
// resizes the item, which shifts its icon and the items beside it.
func TestTrayMonospacedTitle(t *testing.T) {
	width := func(mono bool, title string) int {
		t.Helper()
		tray, err := mygo.NewTray(mygo.TrayOptions{Title: title, MonospacedTitle: mono})
		if err != nil {
			t.Skip("no tray: ", err)
		}
		defer tray.Destroy()
		waitTrayLaidOut(tray)
		return tray.Bounds().Width
	}
	const busy, idle = "↓999M ↑999M", "↓\u2007\u20070B ↑\u2007\u20070B"
	if a, b := width(true, busy), width(true, idle); a == 0 || a != b {
		t.Errorf("monospaced, the item is %d wide with %q and %d with %q, want one width", a, busy, b, idle)
	}
	// What the test rests on: the system's font draws these at two widths.
	if a, b := width(false, busy), width(false, idle); a == b {
		t.Errorf("in the system's font the item is %d wide with both titles: they tell nothing", a)
	}
}

// TestTrayKeepsPosition destroys a tray icon with an ID and checks that the
// place the user dragged it to with ⌘ stays in the app's defaults: AppKit
// deletes it as it removes the status item and again as it frees it, so an
// app that destroys its icon as it quits found it back at the left (#2348).
func TestTrayKeepsPosition(t *testing.T) {
	const name = "e2e.position"
	mygo.RunOnMain(func() { darwin.TestSetStatusItemPosition(name, 321) })
	defer mygo.RunOnMain(func() { darwin.TestSetStatusItemPosition(name, -1) })
	tray, err := mygo.NewTray(mygo.TrayOptions{ID: name, Icon: squarePNG()})
	if err != nil {
		t.Skip("no tray: ", err)
	}
	waitTrayLaidOut(tray)
	tray.Destroy()
	var pos int
	var ok bool
	mygo.RunOnMain(func() { pos, ok = darwin.TestStatusItemPosition(name) })
	if !ok {
		t.Fatal("destroying the tray deleted its saved position")
	}
	if pos != 321 {
		t.Errorf("saved position = %d after Destroy, want 321", pos)
	}
}

// TestTrayRemovable checks that TrayOptions.Removable sets
// NSStatusItemBehaviorRemovalAllowed (without TerminationOnRemoval), that
// SetVisible updates Visible and fires OnVisibleChange via KVO, and that
// Destroy detaches the observer cleanly while keeping saved visibility.
func TestTrayRemovable(t *testing.T) {
	const name = "e2e.removable"
	mygo.RunOnMain(func() { darwin.TestClearStatusItemVisible(name) })
	defer mygo.RunOnMain(func() { darwin.TestClearStatusItemVisible(name) })

	tray, err := mygo.NewTray(mygo.TrayOptions{ID: name, Icon: squarePNG(), Removable: true})
	if err != nil {
		t.Skip("no tray: ", err)
	}
	waitTrayLaidOut(tray)

	var behavior uintptr
	var ok bool
	mygo.RunOnMain(func() { behavior, ok = darwin.TestStatusItemBehavior(name) })
	if !ok {
		tray.Destroy()
		t.Fatal("tray item not found in backend")
	}
	const removalAllowed uintptr = 1 << 1
	const terminationOnRemoval uintptr = 1 << 2
	if behavior&removalAllowed == 0 {
		tray.Destroy()
		t.Fatalf("status item behavior = %#x, missing NSStatusItemBehaviorRemovalAllowed (%#x)", behavior, removalAllowed)
	}
	if behavior&terminationOnRemoval != 0 {
		tray.Destroy()
		t.Fatalf("status item behavior = %#x, must not set NSStatusItemBehaviorTerminationOnRemoval", behavior)
	}
	if !tray.Visible() {
		tray.Destroy()
		t.Fatal("Visible() = false on a fresh removable tray")
	}

	changes := make(chan bool, 4)
	off := tray.OnVisibleChange(func(visible bool) { changes <- visible })
	defer off()

	tray.SetVisible(false)
	if got := <-changes; got {
		tray.Destroy()
		t.Fatalf("OnVisibleChange = %v after SetVisible(false), want false", got)
	}
	if tray.Visible() {
		tray.Destroy()
		t.Fatal("Visible() = true after SetVisible(false)")
	}

	tray.SetVisible(true)
	if got := <-changes; !got {
		tray.Destroy()
		t.Fatalf("OnVisibleChange = %v after SetVisible(true), want true", got)
	}
	if !tray.Visible() {
		tray.Destroy()
		t.Fatal("Visible() = false after SetVisible(true)")
	}

	// Hide, destroy, and verify recreating with the same ID remembers it.
	tray.SetVisible(false)
	<-changes
	tray.Destroy()

	again, err := mygo.NewTray(mygo.TrayOptions{ID: name, Icon: squarePNG(), Removable: true})
	if err != nil {
		t.Fatalf("recreate tray: %v", err)
	}
	defer again.Destroy()
	if again.Visible() {
		t.Fatal("recreated tray with same ID should preserve hidden visibility across Destroy")
	}
	again.SetVisible(true)
	if !again.Visible() {
		t.Fatal("SetVisible(true) did not restore hidden tray")
	}
}
