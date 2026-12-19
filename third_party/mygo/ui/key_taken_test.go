package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// The surface hears whether the content took a key: a backend runs a
// menu's shortcut only for a key nothing took, so a field pasting on
// Ctrl+V does not paste again through Edit › Paste.
func TestKeyTakenReachesSurface(t *testing.T) {
	value := NewSignal("")
	shortcuts := 0
	tt := NewTester(func() {
		Shortcut(Ctrl, KeyK, func() { shortcuts++ })
		TextInput(value).Label("Field")
	}, 300, 100)
	key := func(mods Modifiers, k Key) bool {
		return tt.send(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key(k), PhysicalKey: platform.Key(k), Mods: platform.Modifiers(mods)})
	}
	if key(Ctrl, KeyJ) {
		t.Error("Ctrl+J, which nothing handles, was taken")
	}
	if !key(Ctrl, KeyK) || shortcuts != 1 {
		t.Errorf("Ctrl+K: taken false or shortcut ran %d times, want taken once", shortcuts)
	}
	if err := tt.Focus("Field"); err != nil {
		t.Fatal(err)
	}
	tt.SetClipboard("host.ts.net")
	if !key(Cmd, KeyV) {
		t.Error("Cmd+V (Ctrl+V), which the field pasted on, was not taken")
	}
	if got := value.Peek(); got != "host.ts.net" {
		t.Errorf("the field has %q, want %q", got, "host.ts.net")
	}
}
