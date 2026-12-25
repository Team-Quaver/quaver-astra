//go:build darwin && !ios

package darwin

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

func testPNG(t *testing.T, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(0, 0, c)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// testTray is a tray on a button of its own, without a status item in the
// menu bar.
func testTray(t *testing.T) (*Backend, *tray) {
	t.Helper()
	load()
	registerMenuTarget()
	b := New()
	var button id
	withPool(func() {
		button = retain(msgInitRect(send(class("NSButton"), "alloc"), sel("initWithFrame:"), NSRect{Size: NSSize{Width: 40, Height: 22}}))
	})
	tr := &tray{b: b, button: button, owner: newOwner()}
	b.trays[button] = tr
	t.Cleanup(func() {
		tr.SetMenu(nil)
		delete(b.trays, button)
		release(button)
	})
	return b, tr
}

func itemTitle0(menu id) string { return goString(send(send(menu, "itemAtIndex:", 0), "title")) }

// TestTrayMenuBuiltAsItOpens checks that a tray's menu has items only while
// it shows: built from the menu set last, with the updates made while it
// was closed, as AppKit is about to show it, and freed once it closed.
func TestTrayMenuBuiltAsItOpens(t *testing.T) {
	b, tr := testTray(t)
	tr.SetMenu(&platform.Menu{Items: []*platform.MenuItem{
		{ID: 2001, Label: "Idle", Visible: true, Enabled: true, KeepOpen: true},
		{ID: 2002, Label: "Group", Visible: true, Enabled: true, Submenu: &platform.Menu{Items: []*platform.MenuItem{
			{ID: 2003, Label: "Node A", Badge: "99 ms", Visible: true, Enabled: true},
		}}},
	}})
	menu := tr.nsMenu
	if menu == 0 {
		t.Fatal("the status item has no menu")
	}
	b.UpdateMenuItem(&platform.MenuItem{ID: 2003, Label: "Node A", Badge: "18 ms", Visible: true, Enabled: true})
	if n := sendInt(menu, "numberOfItems"); n != 0 || len(itemsByID[2001])+len(itemsByID[2003]) != 0 {
		t.Fatalf("a closed menu has %d items", n)
	}

	delegate := send(menu, "delegate")
	send(delegate, "menuNeedsUpdate:", uintptr(menu))
	if n := sendInt(menu, "numberOfItems"); n != 2 {
		t.Fatalf("the menu opened with %d items, want 2", n)
	}
	sub := send(send(menu, "itemAtIndex:", 1), "submenu")
	if got := itemTitle0(sub); got != "Node A\t18 ms" {
		t.Fatalf("the submenu's item is %q, want the update made while closed", got)
	}

	// While it shows, updates reach its items, and a new menu waits for
	// the next opening.
	b.UpdateMenuItem(&platform.MenuItem{ID: 2001, Label: "Live", Visible: true, Enabled: true, KeepOpen: true})
	if got := goString(send(send(send(menu, "itemAtIndex:", 0), "view"), "accessibilityLabel")); got != "Live" {
		t.Fatalf("the open menu's item is %q, want Live", got)
	}
	first := send(menu, "itemAtIndex:", 0)
	tr.SetMenu(&platform.Menu{Items: []*platform.MenuItem{{ID: 2004, Label: "Next", Visible: true, Enabled: true}}})
	if send(menu, "itemAtIndex:", 0) != first {
		t.Fatal("SetMenu replaced the items of the menu that shows")
	}

	send(delegate, "menuDidClose:", uintptr(menu))
	drainMainQueue()
	if n := sendInt(menu, "numberOfItems"); n != 0 || len(itemsByID[2001]) != 0 {
		t.Fatalf("a closed menu kept %d items", n)
	}
	send(delegate, "menuNeedsUpdate:", uintptr(menu))
	if got := itemTitle0(menu); got != "Next" {
		t.Fatalf("the menu opened again with %q, want Next", got)
	}
	// Opened again before the items of its closing are freed, it keeps
	// them.
	send(delegate, "menuDidClose:", uintptr(menu))
	send(delegate, "menuNeedsUpdate:", uintptr(menu))
	drainMainQueue()
	if n := sendInt(menu, "numberOfItems"); n != 1 {
		t.Fatalf("the menu opened again has %d items, want 1", n)
	}

	tr.SetMenu(nil)
	if tr.nsMenu != 0 || len(itemsByID[2004]) != 0 || trayMenus[menu] != nil {
		t.Fatal("SetMenu(nil) left the menu")
	}
}

// TestTraySettersSkipSameValues checks that setting the image, title or
// tooltip the tray shows does nothing, and that changes still apply.
func TestTraySettersSkipSameValues(t *testing.T) {
	_, tr := testTray(t)
	red := testPNG(t, color.NRGBA{R: 255, A: 255})
	blue := testPNG(t, color.NRGBA{B: 255, A: 255})
	if err := tr.SetImage(red, true); err != nil {
		t.Fatal(err)
	}
	img := send(tr.button, "image")
	if err := tr.SetImage(bytes.Clone(red), true); err != nil || send(tr.button, "image") != img {
		t.Fatal("the same image replaced the NSImage")
	}
	if err := tr.SetImage(red, false); err != nil || send(tr.button, "image") == img {
		t.Fatal("a change of template kept the NSImage")
	}
	// The tray keeps a copy: the caller may reuse its slice.
	buf := bytes.Clone(red)
	_ = tr.SetImage(buf, true)
	img = send(tr.button, "image")
	copy(buf, blue)
	if _ = tr.SetImage(blue, true); send(tr.button, "image") == img {
		t.Fatal("a new image was skipped")
	}

	tr.SetTitle("12 KB/s")
	if got := goString(send(tr.button, "title")); got != "12 KB/s" {
		t.Fatalf("title = %q", got)
	}
	tr.SetTitleMonospaced(true)
	tr.SetTitle("12 KB/s")
	if got := goString(send(tr.button, "title")); got != "12 KB/s" {
		t.Fatalf("monospaced title = %q, want %q", got, "12 KB/s")
	}
	tr.SetToolTip("Connected")
	tr.SetToolTip("Connected")
	if got := goString(send(tr.button, "toolTip")); got != "Connected" {
		t.Fatalf("toolTip = %q", got)
	}
}

func TestTrayImageSizeAccessibilityAndFileDropView(t *testing.T) {
	_, tr := testTray(t)
	red := testPNG(t, color.NRGBA{R: 255, A: 255})

	// Explicit logical sizing sets exact NSImage point dimensions and caches
	// identical calls, while differing dimensions replace the image.
	if err := tr.SetImageSize(red, false, 64, 22); err != nil {
		t.Fatalf("SetImageSize: %v", err)
	}
	img := send(tr.button, "image")
	if img == 0 {
		t.Fatal("button has no NSImage after SetImageSize")
	}
	if sz := msgSize(img, sel("size")); sz.Width != 64 || sz.Height != 22 {
		t.Fatalf("NSImage size = %+v, want {64 22}", sz)
	}
	if err := tr.SetImageSize(bytes.Clone(red), false, 64, 22); err != nil || send(tr.button, "image") != img {
		t.Fatal("same sized image replaced NSImage")
	}
	if err := tr.SetImageSize(red, false, 32, 20); err != nil || send(tr.button, "image") == img {
		t.Fatal("changed logical size kept old NSImage")
	}
	if sz := msgSize(send(tr.button, "image"), sel("size")); sz.Width != 32 || sz.Height != 20 {
		t.Fatalf("resized NSImage size = %+v, want {32 20}", sz)
	}
	if err := tr.SetImageSize(nil, false, 18, 18); err != nil {
		t.Fatalf("SetImageSize clear: %v", err)
	}
	if send(tr.button, "image") != 0 {
		t.Fatal("empty png did not clear NSImage")
	}

	// Accessibility label applies to the button.
	tr.SetAccessibilityLabel("Upload shelf")
	if got := goString(send(tr.button, "accessibilityLabel")); got != "Upload shelf" {
		t.Fatalf("accessibilityLabel = %q, want %q", got, "Upload shelf")
	}

	// File drop adds an NSView subview only when enabled, preserves the
	// button's own ObjC class, tracks button resizing, and cleans up on disable.
	LinkTrayFileDrop()
	origClass := tr.button.Class()
	if tr.dropView != 0 {
		t.Fatal("dropView created before SetFileDropEnabled(true)")
	}
	tr.SetFileDropEnabled(true)
	t.Cleanup(func() { tr.SetFileDropEnabled(false) })
	if tr.button.Class() != origClass {
		t.Fatalf("button class changed from %v to %v", origClass, tr.button.Class())
	}
	if tr.dropView == 0 {
		t.Fatal("dropView not created on SetFileDropEnabled(true)")
	}
	if send(tr.dropView, "superview") != tr.button {
		t.Fatal("dropView is not a subview of tray button")
	}
	// Resizing the button resizes the drop subview via autoresizing mask.
	msgSetSize(tr.button, sel("setFrameSize:"), NSSize{Width: 88, Height: 22})
	if frame := msgRect(tr.dropView, sel("frame")); frame.Size.Width != 88 || frame.Size.Height != 22 {
		t.Fatalf("dropView frame after button resize = %+v, want 88x22", frame)
	}
	if !sendBool(tr.dropView, "acceptsFirstMouse:", 0) {
		t.Fatal("dropView acceptsFirstMouse: = false, want true")
	}

	tr.SetFileDropEnabled(false)
	if tr.dropView != 0 || len(trayDropViews) != 0 {
		t.Fatalf("dropView not cleaned up on disable: dropView=%v map=%d", tr.dropView, len(trayDropViews))
	}
}

// trayOpenHandler is a tray's handler that runs willOpen as its menu opens.
type trayOpenHandler struct {
	platform.TrayHandler
	opens    int
	willOpen func()
}

func (h *trayOpenHandler) MenuWillOpen() {
	h.opens++
	if h.willOpen != nil {
		h.willOpen()
	}
}

// TestTrayMenuMadeAsItOpens checks that the app is told as a tray's menu
// opens, before it is built, so that the menu it sets then is the one that
// shows, and that a menu it takes away then is not built.
func TestTrayMenuMadeAsItOpens(t *testing.T) {
	_, tr := testTray(t)
	h := &trayOpenHandler{}
	tr.h = h
	tr.SetMenu(&platform.Menu{Items: []*platform.MenuItem{{ID: 2101, Label: "Stale", Visible: true, Enabled: true}}})
	menu := tr.nsMenu
	h.willOpen = func() {
		tr.SetMenu(&platform.Menu{Items: []*platform.MenuItem{{ID: 2102, Label: "Fresh", Visible: true, Enabled: true}}})
	}
	delegate := send(menu, "delegate")
	send(delegate, "menuNeedsUpdate:", uintptr(menu))
	if got := itemTitle0(menu); h.opens != 1 || got != "Fresh" {
		t.Fatalf("the menu opened with %q after %d MenuWillOpen, want Fresh after 1", got, h.opens)
	}
	send(delegate, "menuDidClose:", uintptr(menu))
	drainMainQueue()

	retain(menu)
	defer release(menu)
	h.willOpen = func() { tr.SetMenu(nil) }
	send(delegate, "menuNeedsUpdate:", uintptr(menu))
	if n := sendInt(menu, "numberOfItems"); h.opens != 2 || n != 0 {
		t.Fatalf("a menu taken away as it opened has %d items", n)
	}
}
