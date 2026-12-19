package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"

	"github.com/egoist/mygo/style"
)

// keysClient is the TextClient of an element taking text itself, as a
// terminal: it hears the text typed and composes nothing.
type keysClient struct{}

func (keysClient) InsertText(string, bool, int, int)   {}
func (keysClient) Compose(string, int, bool, int, int) {}
func (keysClient) EndComposition()                     {}
func (keysClient) TextInputState() TextInputState      { return TextInputState{Caret: Rect{W: 1, H: 16}} }

// TestTextClientTakenKeysType checks that a key that types, which the
// OnKey of an element taking text itself (TextClient) takes, is reported
// unhandled to the platform, whose input method then brings its text
// (#2569), while its other keys, and the keys an element without a
// TextClient takes, are handled.
func TestTextClientTakenKeysType(t *testing.T) {
	text := NewSignal(true)
	tt := NewTester(func() {
		Show(text.Get, func() {
			Box().Style(style.Width(100), style.Height(40)).TextClient(keysClient{}).
				OnKey(func(KeyEvent) bool { return true }).Focus()
		}, func() {
			Box().Style(style.Width(100), style.Height(40)).Focusable().
				OnKey(func(KeyEvent) bool { return true }).Focus()
		})
	}, 200, 100)
	handled := func(mods Modifiers, key Key) bool {
		var h bool
		tt.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key(key), PhysicalKey: platform.Key(key),
			Mods: platform.Modifiers(mods), Handled: &h})
		return h
	}
	for _, c := range []struct {
		mods Modifiers
		key  Key
		want bool
	}{{0, KeyJ, false}, {Alt, KeyF, false}, {Shift, Key1, false}, {0, KeySpace, false},
		{Ctrl, KeyC, true}, {Cmd, KeyJ, true}, {0, KeyEnter, true}, {0, KeyLeft, true}} {
		if got := handled(c.mods, c.key); got != c.want {
			t.Errorf("TextClient: key %v with %v handled %v, want %v", c.key, c.mods, got, c.want)
		}
	}
	text.Set(false)
	tt.Frame()
	if !handled(0, KeyJ) {
		t.Error("a key an element without a TextClient takes is not handled")
	}
}
