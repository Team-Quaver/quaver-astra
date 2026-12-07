//go:build !js

package mygo

import "testing"

func TestWindowDisableFocus(t *testing.T) {
	w, fw := testWindow(t, WindowOptions{DisableFocus: true, Hidden: true})
	if fw.Opts.Focusable {
		t.Fatal("DisableFocus window was created with Focusable=true")
	}

	var focused int
	w.OnFocus(func() { focused++ })

	w.Show()
	if !w.IsVisible() {
		t.Fatal("DisableFocus window did not become visible after Show")
	}
	if w.IsFocused() {
		t.Fatal("DisableFocus window became focused after Show")
	}

	w.Focus()
	if w.IsFocused() {
		t.Fatal("DisableFocus window became focused after Focus")
	}
	if focused != 0 {
		t.Fatalf("OnFocus fired %d times for DisableFocus window, want 0", focused)
	}

	// Normal windows remain focusable by default.
	normal, fn := testWindow(t, WindowOptions{Hidden: true})
	if !fn.Opts.Focusable {
		t.Fatal("default window was created with Focusable=false")
	}
	normal.Show()
	if !normal.IsFocused() {
		t.Fatal("default window did not become focused after Show")
	}
}
