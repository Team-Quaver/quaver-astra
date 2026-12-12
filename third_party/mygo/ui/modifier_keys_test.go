package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// Only the element with the focus gets the modifier keys, and those
// around it observing.
func TestModifierKeyFocus(t *testing.T) {
	var handled, observed, outside []KeyCode
	box := style.Of(style.Width(50), style.Height(50))
	tt := NewTester(func() {
		Box().Style(box).OnKey(func(k KeyEvent) bool {
			outside = append(outside, k.Code)
			return false
		})
		Box().ObserveInput(func(ev InputEvent) {
			if ev.Kind == InputKeyDown {
				observed = append(observed, ev.Code)
			}
		}).Children(func() {
			Box().Style(box).Focusable().AutoFocus().OnKey(func(k KeyEvent) bool {
				handled = append(handled, k.Code)
				return false
			})
		})
	}, 200, 200)
	tt.CodeDown(Shift, CodeShiftLeft)
	if len(handled) != 1 || handled[0] != CodeShiftLeft {
		t.Errorf("the focus got %v", handled)
	}
	if len(observed) != 1 || observed[0] != CodeShiftLeft {
		t.Errorf("around the focus: %v", observed)
	}
	if len(outside) != 0 {
		t.Errorf("an element without the focus got %v", outside)
	}
}

// Keys of a name carry their position too.
func TestInputEventCode(t *testing.T) {
	var got []KeyEvent
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(100)).Focusable().AutoFocus().
			OnKey(func(k KeyEvent) bool { got = append(got, k); return false }).
			OnKeyUp(func(k KeyEvent) bool { got = append(got, k); return false })
	}, 200, 200)
	tt.send(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.KeyEnter, Code: platform.CodeNumpadEnter})
	tt.send(platform.SurfaceEvent{Kind: platform.KeyReleased, Key: platform.KeyEnter, Code: platform.CodeNumpadEnter})
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	for _, k := range got {
		if k.Key != KeyEnter || k.Code != CodeNumpadEnter {
			t.Errorf("%+v", k)
		}
	}
}

// Modifier keys leave the window's handling alone: a shortcut still runs
// with the modifier its key brings, and a focused text input's text stays.
func TestModifierKeysKeepShortcuts(t *testing.T) {
	saved := 0
	text := NewSignal("ab")
	tt := NewTester(func() {
		TextInput(text).AutoFocus()
		Shortcut(Ctrl, KeyS, func() { saved++ })
	}, 200, 200)
	tt.CodeDown(Ctrl, CodeControlLeft)
	tt.Key(Ctrl, KeyS)
	tt.CodeUp(0, CodeControlLeft)
	tt.CodeDown(Shift, CodeShiftLeft)
	tt.CodeUp(0, CodeShiftLeft)
	tt.Frame()
	if saved != 1 {
		t.Errorf("the shortcut ran %d times", saved)
	}
	if text.Peek() != "ab" {
		t.Errorf("the text is %q", text.Peek())
	}
}

// The held keys' releases, made up by a backend, tell the position too.
func TestHeldKeysLiftCode(t *testing.T) {
	var h platform.HeldKeys
	var sent []platform.SurfaceEvent
	send := func(ev platform.SurfaceEvent) bool {
		h.Track(ev)
		sent = append(sent, ev)
		return true
	}
	send(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key5, Code: platform.CodeNumpad5})
	h.Lift(platform.Key5, platform.KeyUnknown, 0, send)
	if last := sent[len(sent)-1]; last.Kind != platform.KeyReleased || last.Code != platform.CodeNumpad5 {
		t.Errorf("released %+v", last)
	}
}
