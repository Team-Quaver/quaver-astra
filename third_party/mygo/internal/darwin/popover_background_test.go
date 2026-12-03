//go:build darwin && !ios

package darwin

import "testing"

// TestPopoverBackgroundHidesMaterial checks that an opaque popover
// background is not reported as a material, so native UI draws its own.
func TestPopoverBackgroundHidesMaterial(t *testing.T) {
	s := &surface{w: &window{popover: 1}}
	if !s.ShowsMaterial() {
		t.Error("a popover shows its material")
	}
	s.w.popoverBackground = 2
	if s.ShowsMaterial() {
		t.Error("an opaque popover background still shows a material")
	}
	s.w.effect = 3
	if !s.ShowsMaterial() {
		t.Error("a material beside the popover background is not reported")
	}
}
