package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// An element taking text itself (HandleInput and TextCaret), as a
// terminal, keeps the keys that type: they are not Handled, so that macOS
// still has the input method type their text (#2569). A key it acts on
// that types nothing, as Control+C or Left, is.
func TestTextViewKeysNotHandled(t *testing.T) {
	tt := coreNewTester(func(c *context) {
		coreBox(c).Focusable().AutoFocus().Size(200, 100).HandleInput(func(ev InputEvent) bool {
			return ev.Kind == InputKeyDown || ev.Kind == InputText
		}).TextCaret(Rect{W: 1, H: 10})
	}, 300, 100)
	tt.Frame()
	for _, c := range []struct {
		mods platform.Modifiers
		key  platform.Key
		want bool
	}{
		{0, platform.KeyA, false},
		{platform.ModShift, platform.KeyA, false},
		{platform.ModAlt, platform.KeyX, false},
		{0, platform.KeySpace, false},
		{0, platform.Key1, false},
		{platform.ModCtrl, platform.KeyC, true},
		{0, platform.KeyLeft, true},
		{0, platform.KeyEnter, true},
	} {
		handled := false
		tt.send(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: c.key, PhysicalKey: c.key, Mods: c.mods, Handled: &handled})
		tt.send(platform.SurfaceEvent{Kind: platform.KeyReleased, Key: c.key, PhysicalKey: c.key, Mods: c.mods})
		if handled != c.want {
			t.Errorf("key %v with %v: handled %v, want %v", c.key, c.mods, handled, c.want)
		}
	}
}

func TestDisabledFocusedHandlerDoesNotTakeKeys(t *testing.T) {
	disabled := false
	keys := 0
	var rt *engine
	tt := coreNewTester(func(c *context) {
		rt = c.rt
		coreBox(c).Focusable().AutoFocus().Disabled(disabled).Size(200, 100).TextCaret(Rect{W: 1, H: 10}).HandleInput(func(ev InputEvent) bool {
			if ev.Kind == InputKeyDown {
				keys++
			}
			return true
		})
	}, 300, 100)
	tt.Key(0, KeyA)
	if keys != 1 {
		t.Fatalf("enabled handler received %d keys, want 1", keys)
	}
	disabled = true
	tt.Frame()
	tt.Key(0, KeyA)
	if keys != 1 {
		t.Errorf("disabled handler received a key: %d total", keys)
	}
	if rt.focusTakesText() || rt.ime.state.Active {
		t.Error("disabled handler still activates text input")
	}
}

// An element taking keys without text (no TextCaret) acts on the letters
// it takes: they are Handled, and type nothing.
func TestKeyViewKeysHandled(t *testing.T) {
	tt := coreNewTester(func(c *context) {
		coreBox(c).Focusable().AutoFocus().Size(200, 100).HandleInput(func(ev InputEvent) bool {
			return ev.Kind == InputKeyDown
		})
	}, 300, 100)
	tt.Frame()
	handled := false
	tt.send(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.KeyA, PhysicalKey: platform.KeyA, Handled: &handled})
	tt.send(platform.SurfaceEvent{Kind: platform.KeyReleased, Key: platform.KeyA, PhysicalKey: platform.KeyA})
	if !handled {
		t.Error("A taken by an element taking no text: not handled")
	}
}
