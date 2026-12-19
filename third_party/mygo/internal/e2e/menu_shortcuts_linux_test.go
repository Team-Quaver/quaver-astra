//go:build linux && !android

package e2e

import (
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/linux"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The shortcuts of the app's menu items work in a window of native UI:
// before the content, which gets the rest. The roles' keys, as Edit ›
// Copy's Ctrl+C, go to the content first, as a terminal's Ctrl+C.
func TestNativeMenuShortcutsLinux(t *testing.T) {
	var settings, split, copied, typed int
	prev := mygo.App.Menu()
	defer mygo.App.SetMenu(prev)
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Label: "App", Submenu: []*mygo.MenuItem{
			{Label: "Settings", Accelerator: "Ctrl+,", Click: func(*mygo.MenuItem, *mygo.Window) { settings++ }},
			{Label: "Split", Accelerator: "Alt+Shift+=", Click: func(*mygo.MenuItem, *mygo.Window) { split++ }},
		}},
		{Role: mygo.RoleEditMenu},
	}))
	w := newWindow(t, mygo.WindowOptions{Width: 300, Height: 200, Content: ui.View(func() {
		ui.Shortcut(ui.Ctrl, ui.KeyC, func() { copied++ })
		ui.Shortcut(ui.Ctrl, ui.KeyComma, func() { typed++ })
		ui.Text("shortcuts")
	})})
	// A click gives the window the keyboard, which needs no window manager.
	if !click(w, 50, 50) {
		t.Skip("click automation unavailable")
	}
	counts := func() (s, p, c, ty int) {
		mygo.RunOnMain(func() { s, p, c, ty = settings, split, copied, typed })
		return
	}
	if !pressKeys("Control_L", "comma") {
		t.Skip("no X server to press keys with")
	}
	eventually(t, "Ctrl+, to run Settings", func() bool { s, _, _, _ := counts(); return s == 1 })
	pressKeys("Alt_L", "Shift_L", "equal")
	eventually(t, "Alt+Shift+= to run Split", func() bool { _, p, _, _ := counts(); return p == 1 })
	pressKeys("Control_L", "c")
	eventually(t, "the content's Ctrl+C", func() bool { _, _, c, _ := counts(); return c == 1 })
	if _, _, _, ty := counts(); ty != 0 {
		t.Errorf("Ctrl+, reached the content %d times", ty)
	}
}

// An edit role's item, made insensitive when its menu opened with nothing
// of the native UI to act on, takes its shortcut again in a page of the
// window: GTK drops the shortcut of an insensitive item.
func TestWebViewEditShortcutLinux(t *testing.T) {
	prev := mygo.App.Menu()
	defer mygo.App.SetMenu(prev)
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{{Label: "Edit", Submenu: []*mygo.MenuItem{
		{Role: mygo.RoleSelectAll, Accelerator: "Ctrl+Shift+Y"},
	}}}))
	view := ui.NewSignal[*mygo.WebView](nil)
	var frames atomic.Int32
	w := newWindow(t, mygo.WindowOptions{Width: 400, Height: 300, Content: ui.View(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Draw(countFrames(&frames)).Children(func() {
			ui.Text("native")
			webViewSlot(view, style.Grow(1))
		})
	})})
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })
	v, err := w.NewWebView(mygo.WebViewOptions{})
	if err != nil {
		t.Fatal(err)
	}
	mygo.RunOnMain(func() { view.Set(v) })
	v.Page().LoadHTML(`<textarea id=t>MyGo</textarea><script>window.ready = true</script>`, "")
	waitForPage(t, v.Page(), "window.ready")
	if !click(w, 20, 8) {
		t.Skip("click automation unavailable")
	}
	if on, err := menuItemEnabled(w, "Edit", "Select All"); err != nil || on {
		t.Fatalf("nothing focused: Edit > Select All enabled = %v (%v), want false", on, err)
	}
	if !pressKeys("Tab") {
		t.Skip("no X server to press keys with")
	}
	eventually(t, "Tab into the page", func() bool {
		id, _ := mygo.EvalAs[string](v.Page(), "document.hasFocus() && document.activeElement ? document.activeElement.id : ''")
		return id == "t"
	})
	if _, err := v.Page().Eval("document.getElementById('t').setSelectionRange(0, 0)"); err != nil {
		t.Fatal(err)
	}
	pressKeys("Control_L", "Shift_L", "y")
	eventually(t, "Ctrl+Shift+Y to select the page's text", func() bool {
		n, _ := mygo.EvalAs[int](v.Page(), "document.getElementById('t').selectionEnd - document.getElementById('t').selectionStart")
		return n == 4
	})
}

// The key of an item with a role that the content leaves, as Save's
// Ctrl+S in a window that does nothing with it, runs the item. The window
// is no document's, so the roles do nothing but run their items.
func TestNativeRoleShortcutsLinux(t *testing.T) {
	var settings, saved, savedAs int
	prev := mygo.App.Menu()
	defer mygo.App.SetMenu(prev)
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Label: "File", Submenu: []*mygo.MenuItem{
			{Label: "Settings", Accelerator: "Ctrl+,", Click: func(*mygo.MenuItem, *mygo.Window) { settings++ }},
			{Role: mygo.RoleSave, Accelerator: "Ctrl+S", Click: func(*mygo.MenuItem, *mygo.Window) { saved++ }},
			{Role: mygo.RoleSaveAs, Accelerator: "Ctrl+Shift+S", Click: func(*mygo.MenuItem, *mygo.Window) { savedAs++ }},
		}},
	}))
	w := newWindow(t, mygo.WindowOptions{Width: 300, Height: 200, Content: ui.View(func() {
		ui.Text("roles")
	})})
	if !click(w, 50, 50) {
		t.Skip("click automation unavailable")
	}
	counts := func() (s, sv, as int) {
		mygo.RunOnMain(func() { s, sv, as = settings, saved, savedAs })
		return
	}
	if !pressKeys("Control_L", "s") {
		t.Skip("no X server to press keys with")
	}
	pressKeys("Control_L", "Shift_L", "s")
	// An item without a role, pressed after them, tells they were handled.
	pressKeys("Control_L", "comma")
	eventually(t, "Ctrl+, to run Settings", func() bool { s, _, _ := counts(); return s == 1 })
	if _, sv, as := counts(); sv != 1 || as != 1 {
		t.Errorf("Ctrl+S ran Save %d times and Ctrl+Shift+S ran Save As %d times, want once each", sv, as)
	}
}

// Ctrl+V in a text field pastes once: the field takes the key, so Edit ›
// Paste, whose key it is too, is not run after it.
func TestNativeFieldPastesOnceLinux(t *testing.T) {
	preserveClipboard(t)
	prev := mygo.App.Menu()
	defer mygo.App.SetMenu(prev)
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{{Role: mygo.RoleEditMenu}}))
	mygo.RunOnMain(func() { mygo.Clipboard.WriteText("X") })
	value := ui.NewSignal("")
	w := newWindow(t, mygo.WindowOptions{Width: 300, Height: 200, Content: ui.View(func() {
		ui.TextInput(value).Focus()
	})})
	if !click(w, 50, 20) {
		t.Skip("click automation unavailable")
	}
	read := func() (v string) {
		mygo.RunOnMain(func() { v = value.Peek() })
		return
	}
	if !pressKeys("Control_L", "v") {
		t.Skip("no X server to press keys with")
	}
	// A key typed after it comes after Edit › Paste's paste, had it run.
	pressKeys("b")
	eventually(t, "Ctrl+V and b", func() bool { return len(read()) > 1 })
	if got := read(); got != "Xb" {
		t.Errorf("after Ctrl+V and b the field has %q, want %q", got, "Xb")
	}
}

// A key typed while a paste reads the clipboard, which runs the main loop
// until another app answered, comes after the text pasted, as it was typed
// after Ctrl+V.
func TestNativeFieldTypesAfterPasteLinux(t *testing.T) {
	preserveClipboard(t)
	mygo.RunOnMain(func() { mygo.Clipboard.WriteText("X") })
	value := ui.NewSignal("")
	w := newWindow(t, mygo.WindowOptions{Width: 300, Height: 200, Content: ui.View(func() {
		ui.TextInput(value).Focus()
	})})
	if !click(w, 50, 20) {
		t.Skip("click automation unavailable")
	}
	read := func() (v string) {
		mygo.RunOnMain(func() { v = value.Peek() })
		return
	}
	// The read waits on until b was pressed, as a slow owner keeps it.
	var stop func()
	mygo.RunOnMain(func() { stop = linux.TestHoldClipboardRead() })
	t.Cleanup(func() { mygo.RunOnMain(stop) })
	if !pressKeys("Control_L", "v") {
		t.Skip("no X server to press keys with")
	}
	pressKeys("b")
	eventually(t, "Ctrl+V and b", func() bool { return len(read()) > 1 })
	if got := read(); got != "Xb" {
		t.Errorf("after Ctrl+V and b the field has %q, want %q", got, "Xb")
	}
}
