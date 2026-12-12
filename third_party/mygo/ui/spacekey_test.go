package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestSpaceHoldsAButtonDown: Space presses the button with the focus
// (Pressed) and clicks it as it goes up, once however long it is held;
// Enter clicks as it goes down. The focus leaving the button, the window
// losing the keyboard or the button disabled while Space is held lets go
// of it without a click.
func TestSpaceHoldsAButtonDown(t *testing.T) {
	pressed, clicks := false, 0
	disabled := NewSignal(false)
	tt := NewTester(func() {
		Column().Children(func() {
			ButtonBase().Label("Save").Disabled(disabled).
				OnPress(func(down bool) { pressed = down }).
				OnClick(func() { clicks++ })
			ButtonBase().Label("Other").OnClick(func() {})
		})
	}, 200, 100)
	key := func(kind platform.SurfaceEventKind, key Key, repeat bool) {
		tt.e.event(platform.SurfaceEvent{Kind: kind, Key: platform.Key(key), Repeat: repeat})
		tt.Frame()
	}
	down := func(k Key) { key(platform.KeyPressed, k, false) }
	up := func(k Key) { key(platform.KeyReleased, k, false) }
	tt.Key(0, KeyTab)
	if !tt.Focused("Save") {
		t.Fatal("Tab does not focus the button")
	}
	down(KeySpace)
	if !pressed || clicks != 0 {
		t.Fatalf("Space held: pressed %v, %d clicks; want pressed, no click", pressed, clicks)
	}
	key(platform.KeyPressed, KeySpace, true)
	key(platform.KeyPressed, KeySpace, true)
	if !pressed || clicks != 0 {
		t.Fatalf("Space repeating: pressed %v, %d clicks; want pressed, no click", pressed, clicks)
	}
	up(KeySpace)
	if pressed || clicks != 1 {
		t.Fatalf("Space up: pressed %v, %d clicks; want released, one click", pressed, clicks)
	}

	down(KeyEnter)
	if pressed || clicks != 2 {
		t.Fatalf("Enter held: pressed %v, %d clicks; want no press, a click", pressed, clicks)
	}
	up(KeyEnter)

	// Tab away while Space is held: no click as it goes up, even back
	// on the button.
	down(KeySpace)
	tt.Key(0, KeyTab)
	if pressed || !tt.Focused("Other") {
		t.Fatalf("after Tab: pressed %v, Other focused %v", pressed, tt.Focused("Other"))
	}
	tt.Key(Shift, KeyTab)
	up(KeySpace)
	if pressed || clicks != 2 {
		t.Fatalf("Space up after the focus left: pressed %v, %d clicks; want 2", pressed, clicks)
	}

	// The window loses the keyboard while Space is held.
	down(KeySpace)
	tt.send(platform.SurfaceEvent{Kind: platform.SurfaceBlur})
	tt.send(platform.SurfaceEvent{Kind: platform.SurfaceFocus})
	up(KeySpace)
	if pressed || clicks != 2 {
		t.Fatalf("Space up after the window lost the keyboard: pressed %v, %d clicks; want 2", pressed, clicks)
	}

	// Disabled while held.
	down(KeySpace)
	disabled.Set(true)
	tt.Frame()
	if pressed {
		t.Fatal("a disabled button stays pressed")
	}
	up(KeySpace)
	if clicks != 2 {
		t.Fatalf("Space up on a disabled button clicked it: %d clicks", clicks)
	}
}
