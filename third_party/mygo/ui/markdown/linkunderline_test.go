package markdown

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestMarkdownLinkUnderlineAtRest(t *testing.T) {
	for _, s := range []float32{1, 2} {
		var plain, hovered int
		var prose [3]int
		for _, on := range []bool{false, true} {
			o := &Options{Theme: &Theme{Text: themeBlue, Link: asideRed, LinkUnderline: on}}
			tt := ui.NewTester(func() { View("Read [your guide](x:guide) first.", o) }, 300, 80)
			tt.SetScale(s)
			line, ok := tt.Find("Read your guide first.")
			if !ok {
				t.Fatalf("no line in %q", tt.Texts())
			}
			x, w := line.X+textX("Read "), textX("your guide")
			rest := tt.Image()
			tt.MoveTo(ui.Point{X: x + w/2, Y: line.Y + line.H/2})
			hover := tt.Image()
			tt.MoveTo(ui.Point{X: 0, Y: 79})
			tt.Key(0, ui.KeyTab)
			focused := false
			for _, a := range tt.AccessAll() {
				if a.Role == ui.RoleLink && a.Focused {
					focused = true
				}
			}
			if !focused {
				t.Fatal("Tab missed the link")
			}
			focus := tt.Image()
			// Count only the link's color below the letters, excluding the focus ring.
			under := ui.Rect{X: x, Y: line.Y + line.H*0.75, W: w, H: line.H * 0.5}
			r := tintedPixels(rest, under, s, asideRed)
			h := tintedPixels(hover, under, s, asideRed)
			f := tintedPixels(focus, under, s, asideRed)
			under.X, under.W = line.X, textX("Read your guide first.")
			if !on {
				plain, hovered = r, h
			}
			for i, img := range []*image.RGBA{rest, hover, focus} {
				// Compare like states so the focus ring cancels out.
				n := tintedPixels(img, under, s, themeBlue)
				if !on {
					prose[i] = n
				} else if n != prose[i] {
					t.Errorf("scale %v, LinkUnderline %v: underline changed the surrounding prose", s, on)
				}
			}
			want := plain
			if on {
				want = hovered
			}
			if plain >= hovered || r != want || f != want || h != hovered {
				t.Errorf("scale %v, LinkUnderline %v: %d pixels at rest, %d hovered, %d focused", s, on, r, h, f)
			}
		}
	}
}
