package main

import (
	"image"
	"image/color"
	"testing"
)

func TestResizeEnlargeEdgeSampling(t *testing.T) {
	// A 2x2 image with a bright top-left pixel and dark neighbors. Enlarging
	// to 4x4 puts the top-left destination pixel at (fx, fy) = (-0.25, -0.25).
	// Truncating toward zero instead of flooring yields negative bilinear
	// weights and overshoots (0, 0), whereas all four clamped neighbors of
	// (-1, -1) are (0, 0) itself.
	src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	tl := color.NRGBA{R: 200, G: 100, B: 50, A: 255}
	dark := color.NRGBA{R: 0, G: 0, B: 0, A: 255}
	src.SetNRGBA(0, 0, tl)
	src.SetNRGBA(1, 0, dark)
	src.SetNRGBA(0, 1, dark)
	src.SetNRGBA(1, 1, dark)

	dst := resize(src, 4)
	if got := dst.NRGBAAt(0, 0); got != tl {
		t.Fatalf("top-left pixel after enlarging = %+v, want %+v", got, tl)
	}
	// The bottom-right corner sits beyond the last source center, so its
	// clamped samples are all (1, 1).
	if got := dst.NRGBAAt(3, 3); got != dark {
		t.Fatalf("bottom-right pixel after enlarging = %+v, want %+v", got, dark)
	}
	// Verify all edge pixels stay within the source channel bounds.
	for y := range 4 {
		for x := range 4 {
			c := dst.NRGBAAt(x, y)
			if c.R > tl.R || c.G > tl.G || c.B > tl.B || c.A != 255 {
				t.Fatalf("pixel (%d, %d) = %+v, out of range for %+v..%+v", x, y, c, dark, tl)
			}
		}
	}
}
