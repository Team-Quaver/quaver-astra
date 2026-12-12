//go:build windows

package e2e

import (
	"testing"

	"github.com/egoist/mygo"
	win "github.com/egoist/mygo/internal/windows"
	"github.com/egoist/mygo/ui"
)

// A key a handler acts on types nothing, as on macOS and Linux: Windows
// follows Ctrl+Space with the WM_CHAR of a space, which would close the
// completions an editor's Ctrl+Space opened (#3435). A key nothing acts on
// still types, Ctrl+Space too, as in Windows' own fields.
func TestHandledKeyTypesNothing(t *testing.T) {
	value := ui.NewSignal("")
	focused, opened := false, 0
	w := newWindow(t, mygo.WindowOptions{Width: 300, Height: 200, Content: ui.View(func() {
		ui.TextInput(value).
			OnFocus(func(f bool) { focused = f }).
			OnShortcut(ui.Ctrl, ui.KeySpace, func() { opened++ }).
			Focus()
	})})
	eventually(t, "the field's focus", func() bool { return onMain(func() bool { return focused }) })
	const vkControl, vkSpace = 0x11, 0x20
	typing := func(vk byte, char rune, mods ...byte) {
		t.Helper()
		var ok bool
		mygo.RunOnMain(func() { ok = win.TestSurfaceTyping(w.NativeHandle(), vk, char, mods...) })
		if !ok {
			t.Fatal("no window of native UI to press keys in")
		}
	}
	typing('A', 'a')
	typing(vkSpace, ' ', vkControl)
	typing(vkSpace, ' ')
	typing('B', 'b')
	if got, n := onMain(value.Peek), onMain(func() int { return opened }); got != "a b" || n != 1 {
		t.Errorf("after a, Ctrl+Space, Space and b the field has %q and Ctrl+Space ran %d times, want %q and once", got, n, "a b")
	}
}
