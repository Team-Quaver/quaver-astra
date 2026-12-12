package ui

import (
	"image"
)

// countPixels counts the pixels of img in r that match, and the most in
// one row.
func countPixels(img *image.RGBA, r Rect, scale float32, match func(r, g, b uint8) bool) (n, widest int) {
	box := image.Rect(int(r.X*scale), int(r.Y*scale), int((r.X+r.W)*scale), int((r.Y+r.H)*scale))
	for y := box.Min.Y; y < box.Max.Y; y++ {
		row := 0
		for x := box.Min.X; x < box.Max.X; x++ {
			if c := img.RGBAAt(x, y); match(c.R, c.G, c.B) {
				n++
				row++
			}
		}
		widest = max(widest, row)
	}
	return n, widest
}

// isRed and isWhite tell pixels of red and of white.
func isRed(r, g, b uint8) bool { return r > 200 && g < 80 && b < 80 }

// absDiff returns how far apart two channels are.
func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func isWhite(r, g, b uint8) bool { return r > 230 && g > 230 && b > 230 }
