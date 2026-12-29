//go:build windows

package e2e

import (
	"testing"

	"github.com/egoist/mygo"
	win "github.com/egoist/mygo/internal/windows"
	"github.com/egoist/mygo/ui"
)

// Alt+F4 recorded as a shortcut does not ask the window to close, and does
// again once nothing records.
func TestShortcutRecorderKeepsAltF4(t *testing.T) {
	var shortcut *ui.Signal[ui.KeyShortcut]
	var recording bool
	var closes int
	w := newWindow(t, mygo.WindowOptions{Width: 300, Height: 200, Content: ui.View(func() {
		shortcut = ui.NewSignal(ui.KeyShortcut{})
		ui.ShortcutRecorder(shortcut).Label("Shortcut").OnRecording(func(on bool) { recording = on })
	})})
	w.OnClose(func(e *mygo.CloseEvent) {
		closes++
		e.PreventDefault()
	})
	eventually(t, "the window shown", w.IsVisible)
	const vkTab, vkReturn, vkMenu, vkF4 = 0x09, 0x0D, 0x12, 0x73
	key := func(vk byte, mods ...byte) {
		mygo.RunOnMain(func() { win.TestSurfaceKey(w.NativeHandle(), vk, mods...) })
	}
	read := func() (on bool, s ui.KeyShortcut, n int) {
		mygo.RunOnMain(func() { on, s, n = recording, shortcut.Peek(), closes })
		return
	}
	key(vkTab)
	key(vkReturn)
	eventually(t, "the recorder records", func() bool { on, _, _ := read(); return on })
	key(vkF4, vkMenu)
	if on, s, n := read(); on || s != (ui.KeyShortcut{Mods: ui.Alt, Key: ui.KeyF4}) || n != 0 {
		t.Errorf("recording %v, recorded %q, asked to close %d times; want false, Alt+F4, never", on, s, n)
	}
	key(vkF4, vkMenu)
	eventually(t, "Alt+F4 asks to close", func() bool { _, _, n := read(); return n > 0 })
}
