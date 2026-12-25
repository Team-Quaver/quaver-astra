package mobile

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/mobile/wire"
	"github.com/egoist/mygo/internal/platform"
)

// TestHardwareKeyPlaces: a hardware keyboard's key comes with its place, as
// on the desktop, for the shortcuts of a layout that types no US key there,
// or of a key Shift makes type another, and for games' keys. One without a
// US key, as a modifier, comes by its place alone.
func TestHardwareKeyPlaces(t *testing.T) {
	b, h := startBackend(t)
	w, wh := surfaceWindow(t, b, h)
	was := evdevKeys
	t.Cleanup(func() { evdevKeys = was })
	const (
		down, up       = platform.KeyPressed, platform.KeyReleased
		rawDown, rawUp = platform.RawKeyPressed, platform.RawKeyReleased
		ctrl, shift    = platform.ModCtrl, platform.ModShift
	)
	for _, tc := range []struct {
		what          string
		name          string
		hid, evdev    int
		mods          platform.Modifiers
		kind          platform.SurfaceEventKind
		key, physical platform.Key
		code          platform.KeyCode
	}{
		{"c", "c", 0x06, 46, 0, down, platform.KeyC, platform.KeyC, platform.CodeKeyC},
		{"Ctrl with Cyrillic es at C", "с", 0x06, 46, ctrl, down, platform.KeyUnknown, platform.KeyC, platform.CodeKeyC},
		{"its release", "с", 0x06, 46, 0, up, platform.KeyUnknown, platform.KeyC, platform.CodeKeyC},
		{"Cyrillic es typed", "с", 0x06, 46, 0, rawDown, platform.KeyUnknown, platform.KeyC, platform.CodeKeyC},
		{"q of AZERTY at A", "q", 0x04, 30, 0, down, platform.KeyQ, platform.KeyA, platform.CodeKeyA},
		{"Ctrl+Shift+1", "!", 0x1E, 2, ctrl | shift, down, platform.KeyUnknown, platform.Key1, platform.CodeDigit1},
		{"Ctrl+Shift+=", "+", 0x2E, 13, ctrl | shift, down, platform.KeyUnknown, platform.KeyEqual, platform.CodeEqual},
		{"Enter", "Enter", 0x28, 28, 0, down, platform.KeyEnter, platform.KeyUnknown, platform.CodeEnter},
		{"F5", "F5", 0x3E, 63, 0, down, platform.KeyF5, platform.KeyUnknown, platform.CodeF5},
		{"F12's release", "F12", 0x45, 88, 0, up, platform.KeyF12, platform.KeyUnknown, platform.CodeF12},
		{"Shift", "", 0xE1, 42, shift, rawDown, platform.KeyUnknown, platform.KeyUnknown, platform.CodeShiftLeft},
		{"Shift's release", "", 0xE1, 42, 0, rawUp, platform.KeyUnknown, platform.KeyUnknown, platform.CodeShiftLeft},
		{"no place", "a", 0, 0, 0, down, platform.KeyA, platform.KeyA, platform.CodeUnknown},
	} {
		for _, evdev := range []bool{false, true} {
			evdevKeys = evdev
			code := tc.hid
			if evdev {
				code = tc.evdev
			}
			wh.mu.Lock()
			before := len(wh.events)
			wh.mu.Unlock()
			h.onUI(func() {
				deliver(encodeEvent(func(wr *wire.Writer) {
					wr.Uvarint(wire.EventKey)
					wr.Int(w.id)
					wr.Bool(tc.kind == down || tc.kind == rawDown)
					wr.String(tc.name)
					wr.String("")
					wr.Int(int(tc.mods))
					wr.Bool(false)
					wr.Int(code)
				}), true)
			})
			wh.mu.Lock()
			events := slices.Clone(wh.events[before:])
			wh.mu.Unlock()
			// The modifiers held are told of too, as one goes down or up.
			if modifier := tc.code == platform.CodeShiftLeft; modifier {
				if len(events) != 2 || events[0].Kind != platform.ModifiersChanged || events[0].Mods != tc.mods {
					t.Errorf("%s, evdev %v: got %+v, want the modifiers held first", tc.what, evdev, events)
				}
			} else if len(events) != 1 {
				t.Errorf("%s, evdev %v: got %d events, want 1", tc.what, evdev, len(events))
			}
			if len(events) == 0 {
				continue
			}
			got := events[len(events)-1]
			if got.Kind != tc.kind || got.Key != tc.key || got.PhysicalKey != tc.physical || got.Code != tc.code || got.Mods != tc.mods {
				t.Errorf("%s, evdev %v: %v of key %v at %v, code %v, mods %v; want %v of %v at %v, %v, %v", tc.what, evdev,
					got.Kind, got.Key, got.PhysicalKey, got.Code, got.Mods, tc.kind, tc.key, tc.physical, tc.code, tc.mods)
			}
		}
	}
}
