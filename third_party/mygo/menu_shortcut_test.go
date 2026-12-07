//go:build !js

package mygo

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestShortcutRecorderInWindow checks a shortcut recorder in a window:
// recording has the surface give the content every key first, and a
// shortcut an item of the window's menus has is refused, saying which.
func TestShortcutRecorderInWindow(t *testing.T) {
	value := ui.NewSignal(ui.KeyShortcut{})
	w, _, s := contentWindow(t, func() {
		ui.ShortcutRecorder(value).Label("Show launcher").Style(style.Width(300), style.Height(200))
	})
	w.SetMenu(NewMenu([]*MenuItem{{Label: "File", Submenu: []*MenuItem{
		{Label: "New Window", Accelerator: "CmdOrCtrl+Shift+N"},
		{Label: "Hidden", Accelerator: "CmdOrCtrl+Shift+H", Hidden: true},
	}}}))
	press := func(mods ui.Modifiers, key ui.Key) {
		onMain(func() {
			s.Send(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key(key), Mods: platform.Modifiers(mods)})
		})
	}
	onMain(func() {
		s.Send(platform.SurfaceEvent{Kind: platform.PointerDown, X: 150, Y: 100})
		s.Send(platform.SurfaceEvent{Kind: platform.PointerUp, X: 150, Y: 100})
	})
	if !s.CapturingKeys() {
		t.Fatal("recording did not have the surface give the content every key")
	}
	press(ui.Cmd|ui.Shift, ui.KeyN)
	if !value.Peek().IsZero() || !s.CapturingKeys() {
		t.Fatalf("the shortcut of New Window was recorded: %v", value.Peek())
	}
	// A hidden item's shortcut is free.
	press(ui.Cmd|ui.Shift, ui.KeyH)
	if got := value.Peek(); got != (ui.KeyShortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyH}) || s.CapturingKeys() {
		t.Fatalf("recorded %v, capturing %v", got, s.CapturingKeys())
	}
}
