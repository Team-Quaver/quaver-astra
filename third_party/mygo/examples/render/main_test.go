package main

import (
	"testing"

	"github.com/egoist/mygo/plugins/render"
)

// The promo's scenes draw where they should.
func TestPromo(t *testing.T) {
	comp := promo(newPluck())
	bg := [4]uint8{ink.R, ink.G, ink.B, 255}
	for _, c := range []struct {
		frame int
		x, y  int
		drawn bool
	}{
		{0, 960, 540, false},  // the title, not in yet
		{30, 960, 500, true},  // the title
		{100, 960, 540, true}, // the card
		{179, 960, 480, true}, // the outro
	} {
		img, err := render.Still(comp, c.frame, render.Options{Renderer: render.CPU})
		if err != nil {
			t.Fatal(err)
		}
		changed := false
		for dy := -40; dy <= 40 && !changed; dy++ {
			for dx := -200; dx <= 200; dx += 4 {
				i := img.PixOffset(c.x+dx, c.y+dy)
				if [4]uint8(img.Pix[i:i+4]) != bg {
					changed = true
					break
				}
			}
		}
		if changed != c.drawn {
			t.Errorf("frame %d: something drawn %v, want %v", c.frame, changed, c.drawn)
		}
	}
}
