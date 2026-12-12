package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestAccessMixed: any element, as a toggle drawn its own way, tells
// assistive technology it is partly on, as Mixed did before 1.0.
func TestAccessMixed(t *testing.T) {
	mixed := NewSignal(true)
	tt := NewTester(func() {
		Box().Role(RoleToggleButton).Label("Bold").Focusable().AccessMixed(mixed)
	}, 200, 100)
	tt.Frame()
	n, ok := accessNodeOf(tt, "Bold")
	if !ok || n.States&platform.AccessMixed == 0 {
		t.Fatalf("Bold reads %+v (found %v), want mixed", n, ok)
	}
	handle(func() { mixed.Set(false) })
	tt.Frame()
	if n, _ := accessNodeOf(tt, "Bold"); n.States&platform.AccessMixed != 0 {
		t.Fatalf("Bold reads %+v once not mixed", n)
	}
}
