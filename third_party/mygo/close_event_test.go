//go:build !js

package mygo

import (
	"slices"
	"testing"
)

// CloseEvent.Quitting tells the closes of a quit from those of the window
// alone, so that an app hides its window in one OnClose listener and still
// quits. TestEndSession checks it when the OS ends the session.
func TestCloseEventQuitting(t *testing.T) {
	w, fw := testWindow(t, WindowOptions{})
	var got []bool
	w.OnClose(func(e *CloseEvent) {
		got = append(got, e.Quitting)
		if !e.Quitting {
			e.PreventDefault()
		}
	})
	expect := func(what string, want ...bool) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Errorf("%s: Quitting %v, want %v", what, got, want)
		}
		got = nil
	}

	if onMainValue(fw.H.ShouldClose) {
		t.Error("the user's close was not prevented")
	}
	expect("closed by the user", false)
	w.Close()
	expect("Window.Close", false)

	// Once a quit is canceled, closes are the window's own again.
	off := w.OnClose(func(e *CloseEvent) { e.PreventDefault() })
	if onMainValue(fb.QuitRequested) {
		t.Fatal("the quit was not canceled")
	}
	expect("a canceled quit", true)
	off()
	w.Close()
	expect("Window.Close after a canceled quit", false)

	// The quit closes the window; a listener cancels it after that, for
	// the tests that follow.
	defer App.OnWillQuit(func(e *QuitEvent) { e.PreventDefault() })()
	onMainValue(fb.QuitRequested)
	expect("a quit", true)
	if !w.IsDestroyed() {
		t.Error("the quit left the window open")
	}
}
