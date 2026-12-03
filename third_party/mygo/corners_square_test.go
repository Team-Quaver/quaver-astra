//go:build windows || linux

package mygo

import (
	"runtime"
	"testing"
)

// TestContentCorners: a transparent window the system keeps square, given a
// CornerRadius, has its content round its corners at the radius, square
// again while maximized or full screen and once the system rounds them;
// an opaque or radius-less one leaves its corners to the system. On Linux
// a transparent window with a hidden title bar is undecorated, a panel's
// too, and rounds its content as a frameless one does.
func TestContentCorners(t *testing.T) {
	for _, opts := range []WindowOptions{
		{Frameless: true, CornerRadius: 12},
		{Transparent: true, CornerRadius: 12},
		{Transparent: true, Frameless: true},
	} {
		w, _ := testWindow(t, opts)
		if f := w.contentCorners(); f != nil {
			t.Errorf("%+v: rounds its content", opts)
		}
	}
	w, _ := testWindow(t, WindowOptions{Transparent: true, Frameless: true, CornerRadius: 12})
	if w.contentCorners() == nil {
		t.Error("transparent frameless window: content not rounded")
	}

	hidden := WindowOptions{Transparent: true, TitleBarStyle: TitleBarHidden, HideWindowButtons: true, Panel: true, CornerRadius: 12}
	w, fw := testWindow(t, hidden)
	f := w.contentCorners()
	if runtime.GOOS != "linux" {
		if f != nil {
			t.Error("hidden title bar rounds its content outside Linux")
		}
		return
	}
	if f == nil {
		t.Fatal("transparent panel with a hidden title bar: content not rounded")
	}
	radius := func() (r float64) { onMain(func() { r = f() }); return }
	if r := radius(); r != 12 {
		t.Errorf("radius %v, want 12", r)
	}
	onMain(func() { fw.Maximize() })
	if r := radius(); r != 0 {
		t.Errorf("maximized: %v, want 0", r)
	}
	onMain(func() { fw.Unmaximize(); fw.SetFullScreen(true) })
	if r := radius(); r != 0 {
		t.Errorf("full screen: %v, want 0", r)
	}
	onMain(func() { fw.SetFullScreen(false) })
	if r := radius(); r != 12 {
		t.Errorf("restored: %v, want 12", r)
	}
	onMain(func() { fw.SetCornerRadius(8) })
	if r := radius(); r != 0 {
		t.Errorf("rounded by the system: %v, want 0", r)
	}
}
