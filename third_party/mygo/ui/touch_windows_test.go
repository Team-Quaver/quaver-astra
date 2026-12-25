//go:build windows

package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TestFingerEnablesTouch checks that a window on Windows follows fingers
// from the first that lands (touchOnDemand), and not before: a mouse
// leaves it a desktop's.
func TestFingerEnablesTouch(t *testing.T) {
	val := NewSignal(20.0)
	tt := NewTester(func() {
		StepSlider(val, 0, 100, 10).Label("Level").Style(style.Width(240))
	}, 300, 200)
	if tt.e.touch != nil {
		t.Fatal("a new window follows fingers before any landed")
	}
	info, _ := tt.AccessByRole(RoleSlider, "Level")
	r := info.Bounds
	x, y := float64(r.X+20), float64(r.Y+r.H/2)
	tt.send(platform.SurfaceEvent{Kind: platform.PointerMove, X: x, Y: y, Pointer: platform.PointerMouse})
	if tt.e.touch != nil {
		t.Fatal("the mouse made the window follow fingers")
	}
	tt.send(platform.SurfaceEvent{Kind: platform.PointerMove, X: x, Y: y, Touch: true, Pointer: platform.PointerTouch})
	tt.send(platform.SurfaceEvent{Kind: platform.PointerDown, X: x, Y: y, Clicks: 1, Touch: true, Pointer: platform.PointerTouch})
	if tt.e.touch == nil {
		t.Fatal("the window does not follow the finger that landed")
	}
	if tt.e.pressed == 0 {
		t.Fatal("the finger's press did not reach the slider")
	}
	end := float64(r.X + r.W - 10)
	tt.send(platform.SurfaceEvent{Kind: platform.PointerMove, X: end, Y: y, Touch: true, Pointer: platform.PointerTouch})
	tt.send(platform.SurfaceEvent{Kind: platform.PointerUp, X: end, Y: y, Clicks: 1, Touch: true, Pointer: platform.PointerTouch})
	tt.send(platform.SurfaceEvent{Kind: platform.PointerLeave, Touch: true})
	if val.Peek() < 90 {
		t.Errorf("the finger scrubbed the slider to %v, want near 100", val.Peek())
	}
}
