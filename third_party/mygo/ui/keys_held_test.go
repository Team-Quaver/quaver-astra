package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// A cheat sheet sees the keys held in the window while its search field
// has the focus and takes them, and while an element that takes every
// key does, without taking them from either; they go up as they are let
// go of, and all at once as the window loses the keyboard.
func TestKeysHeldWhateverHasTheFocus(t *testing.T) {
	var taken []Key
	game := NewSignal(false)
	var c *Context
	tt := NewTester(func() {
		c = Current()
		Show(game, func() {
			Box().Label("game").Style(style.Width(40), style.Height(40)).Focusable().AutoFocus().OnKey(func(k KeyEvent) bool {
				taken = append(taken, k.Key)
				return true
			})
		}, func() {
			SearchField(NewSignal("")).Label("Search").Style(style.Width(160)).AutoFocus()
		})
		Show(func() bool { return c.KeyDown(KeyK) }, func() { Text("K lit") })
	}, 300, 100)
	held := func() []Key { return c.KeysDown() }
	if !tt.Focused("Search") {
		t.Fatal("the search field has no focus")
	}
	tt.KeyPress(0, KeyK)
	if !tt.HasText("K lit") || !slices.Equal(held(), []Key{KeyK}) {
		t.Fatalf("K held in the search field: %v", held())
	}
	// The field takes Left; it is held all the same, after K.
	tt.KeyPress(0, KeyLeft)
	if !slices.Equal(held(), []Key{KeyK, KeyLeft}) {
		t.Errorf("K and Left held: %v", held())
	}
	tt.KeyRelease(0, KeyK)
	if tt.HasText("K lit") || !slices.Equal(held(), []Key{KeyLeft}) {
		t.Errorf("K let go of: %v", held())
	}
	tt.KeyRelease(0, KeyLeft)
	if held() != nil {
		t.Errorf("nothing held: %v", held())
	}

	game.Set(true)
	tt.Frame()
	if !tt.Focused("game") {
		t.Fatal("the game view has no focus")
	}
	tt.KeyPress(0, KeyW)
	tt.KeyPress(0, KeyW) // auto-repeat
	if !slices.Equal(held(), []Key{KeyW}) || !slices.Equal(taken, []Key{KeyW, KeyW}) {
		t.Errorf("W held, the element taking it: held %v, taken %v", held(), taken)
	}
	tt.KeyPress(0, KeyD)
	tt.SetFocused(false)
	if held() != nil {
		t.Errorf("the window losing the keyboard kept %v held", held())
	}
	tt.SetFocused(true)
	tt.KeyRelease(0, KeyW) // let go of while away
	if held() != nil {
		t.Errorf("a key let go of with nothing held: %v", held())
	}
}

// A key pressed with Ctrl on a layout that types no US key for it, as S
// on a Cyrillic layout, is held as shortcuts take it, by its position,
// and goes up by its position though the release names no key.
func TestKeysHeldByPosition(t *testing.T) {
	var c *Context
	tt := NewTester(func() { c = Current() }, 100, 100)
	c.KeysDown() // from now on
	held := func() []Key { return c.KeysDown() }
	tt.send(platform.SurfaceEvent{Kind: platform.KeyPressed, PhysicalKey: platform.KeyS, Mods: platform.ModCtrl})
	if !slices.Equal(held(), []Key{KeyS}) {
		t.Fatalf("Ctrl and the key at S: %v", held())
	}
	tt.send(platform.SurfaceEvent{Kind: platform.KeyReleased, PhysicalKey: platform.KeyS})
	if held() != nil {
		t.Errorf("let go of: %v", held())
	}
	// A key typed with no shortcut modifier is held by the key it is,
	// and goes up by its position, whatever the release calls it.
	tt.send(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.KeyY, PhysicalKey: platform.KeyZ})
	if !slices.Equal(held(), []Key{KeyY}) {
		t.Fatalf("Y at Z on a German layout: %v", held())
	}
	tt.send(platform.SurfaceEvent{Kind: platform.KeyReleased, Key: platform.KeyUnknown, PhysicalKey: platform.KeyZ})
	if held() != nil {
		t.Errorf("let go of by position: %v", held())
	}
	// A key no shortcut names is not held.
	tt.send(platform.SurfaceEvent{Kind: platform.KeyPressed, PhysicalKey: platform.KeyQ})
	if held() != nil {
		t.Errorf("a key of no name typed: %v", held())
	}
}

// Keys let go of ask for a frame only for a view that reads the keys
// held.
func TestKeysHeldFrames(t *testing.T) {
	read := NewSignal(false)
	tt := NewTester(func() {
		c := Current()
		Text("Hello")
		Show(read, func() {
			Text(func() string {
				if c.KeyDown(KeyA) {
					return "A"
				}
				return ""
			})
		})
	}, 100, 100)
	events := []platform.SurfaceEvent{
		{Kind: platform.KeyPressed, Key: platform.KeyA},
		{Kind: platform.KeyReleased, Key: platform.KeyA},
		{Kind: platform.KeyPressed, Key: platform.KeyB},
		{Kind: platform.SurfaceBlur},
	}
	for _, ev := range events {
		tt.e.event(ev)
		if ev.Kind != platform.KeyPressed && tt.FrameRequested() {
			t.Errorf("%v, nothing reading the keys: asked for a frame", ev.Kind)
		}
		tt.Frame()
	}
	read.Set(true)
	tt.Frame()
	for _, ev := range events[:2] {
		tt.e.event(ev)
		if !tt.FrameRequested() {
			t.Errorf("%v, the view reading the keys: asked for no frame", ev.Kind)
		}
		tt.Frame()
	}
}
