//go:build darwin && !ios

package e2e

import (
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/darwin"
)

// TestCornerRadius reads the corners macOS rounds windows with: a titled window's the system's, larger with
// TitleBarHiddenInset's toolbar than without (26 and 16 on macOS 26), or its CornerRadius given one, which the
// system then draws; a frameless one's its CornerRadius, or the system's without one.
func TestCornerRadius(t *testing.T) {
	plain := newWindow(t, mygo.WindowOptions{Width: 300, Height: 200, TitleBarStyle: mygo.TitleBarHidden})
	inset := newWindow(t, mygo.WindowOptions{Width: 300, Height: 200, TitleBarStyle: mygo.TitleBarHiddenInset})
	rp, ri := plain.CornerRadius(), inset.CornerRadius()
	if rp <= 0 || ri < rp {
		t.Errorf("titled: %v without a toolbar, %v with one; want both rounded, the toolbar's larger", rp, ri)
	}
	t.Logf("corners: %v without a toolbar, %v with one", rp, ri)
	own := newWindow(t, mygo.WindowOptions{Width: 300, Height: 200, TitleBarStyle: mygo.TitleBarHiddenInset, CornerRadius: 12})
	want := 12.0
	if darwin.TestAppStore {
		want = ri // AppKit keeps the same corners as the other inset window.
	}
	if r := own.CornerRadius(); r != want {
		t.Errorf("titled with CornerRadius 12: %v, want %v", r, want)
	}
	// Only a titled window given a radius has the classes that override
	// AppKit's private methods: its window class always, its theme frame's
	// where AppKit asks the frame for its corners (not on macOS 26.7).
	for _, c := range []struct {
		w     *mygo.Window
		yours bool
	}{{plain, false}, {inset, false}, {own, !darwin.TestAppStore}} {
		var window, frame string
		var asked bool
		mygo.RunOnMain(func() { window, frame, asked = darwin.TestWindowClasses(c.w.NativeHandle()) })
		if got := strings.HasPrefix(window, "MyGoCorners"); got != c.yours {
			t.Errorf("window %s: corner class %v, want %v", window, got, c.yours)
		}
		if got, want := strings.HasPrefix(frame, "MyGoCorners"), c.yours && asked; got != want {
			t.Errorf("window %s with theme frame %s (asked for corners: %v): corner frame %v, want %v", window, frame, asked, got, want)
		}
		if c.yours && !asked {
			t.Logf("theme frame %s has no corners to override: the system's are drawn", frame)
		}
	}
	rounded := newWindow(t, mygo.WindowOptions{Width: 300, Height: 200, Frameless: true, CornerRadius: 12})
	if r := rounded.CornerRadius(); r != 12 {
		t.Errorf("frameless with CornerRadius 12: %v", r)
	}
	plainFrameless := newWindow(t, mygo.WindowOptions{Width: 300, Height: 200, Frameless: true})
	if r := plainFrameless.CornerRadius(); r != rp { // titled under its hidden title bar: the system's corners
		t.Errorf("frameless without CornerRadius: %v, want the system's %v", r, rp)
	}
}
