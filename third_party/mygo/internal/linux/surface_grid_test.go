//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"math"
	"testing"
)

// TestGridOffset checks that the frame moves onto the device pixels of
// the surface (#3137): under the 14×12 shadow of a floating window that
// decorates itself, at 105% the widget's origin is 14.7×12.6 device
// pixels into the surface, and GTK would resample a frame drawn there.
func TestGridOffset(t *testing.T) {
	for _, c := range []struct{ origin, scale float64 }{
		{14, 1.05}, {12, 1.05}, {23, 1.25}, {0, 1.05}, {10, 1}, {13, 2}, {7, 1.5}, {33.5, 1.1},
	} {
		d := float64(gridOffset(c.origin, c.scale))
		device := (c.origin + d) * c.scale
		if math.Abs(device-math.Round(device)) > 1e-4 {
			t.Errorf("origin %g at scale %g moved by %g lands at %g device pixels", c.origin, c.scale, d, device)
		}
		if math.Abs(d*c.scale) > 0.5+1e-6 {
			t.Errorf("origin %g at scale %g moved by %g device pixels", c.origin, c.scale, d*c.scale)
		}
		if c.origin*c.scale == math.Round(c.origin*c.scale) && d != 0 {
			t.Errorf("origin %g on the grid at scale %g moved by %g", c.origin, c.scale, d)
		}
	}
}
