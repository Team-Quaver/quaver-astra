package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestAccessibilityOnTellsAtOnce checks that the first request of
// assistive technology gets the tree of the frame shown, not an empty
// one until the next frame: the platform returns the elements it was
// told as the request returns.
func TestAccessibilityOnTellsAtOnce(t *testing.T) {
	tt := NewTester(func() { Button("Verify") }, 240, 80)
	defer tt.Close()
	tt.h.access = nil
	tt.e.event(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	if tt.h.access == nil {
		t.Fatal("no tree told before the next frame")
	}
	found := false
	for _, n := range tt.h.access.Nodes {
		found = found || n.Label == "Verify"
	}
	if !found {
		t.Fatalf("the tree told has no button: %+v", tt.h.access.Nodes)
	}
}
