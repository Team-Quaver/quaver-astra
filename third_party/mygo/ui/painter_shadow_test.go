package ui

import (
	"image"
	"testing"

	"github.com/egoist/mygo/style"
)

// TestPainterShadowRadii checks that Painter.ShadowRadii and
// InsetShadowRadii paint the pixels an element's shadows paint for the
// same box, radii, border and shadows, at whole and fractional scales.
func TestPainterShadowRadii(t *testing.T) {
	white, red, blue := style.RGB(255, 255, 255), style.RGBA(255, 0, 0, 0.8), style.RGBA(0, 0, 255, 0.6)
	radii := [4]float32{4, 12, 24, 36}
	box := func(st style.Attr, draw func(p *Painter, r Rect)) func() {
		return func() {
			b := Box().Style(style.Margin(40), style.Width(120), style.Height(90), st)
			if draw != nil {
				b.Draw(draw)
			}
		}
	}
	same := func(name string, a, b *image.RGBA) {
		t.Helper()
		for y := a.Rect.Min.Y; y < a.Rect.Max.Y; y++ {
			for x := a.Rect.Min.X; x < a.Rect.Max.X; x++ {
				if ca, cb := a.RGBAAt(x, y), b.RGBAAt(x, y); ca != cb {
					t.Errorf("%s: (%d, %d) = %v, want the element's %v", name, x, y, cb, ca)
					return
				}
			}
		}
	}
	corners := style.Radius(radii[0], radii[1], radii[2], radii[3])
	for _, scale := range []float32{1, 1.5, 2} {
		render := func(v func()) *image.RGBA { return Render(v, 200, 170, scale) }
		// Corners of their own, an outer shadow under the box and an inner
		// one over it.
		element := render(box(style.Of(corners, style.Background(white),
			style.Shadow(style.BoxShadow{X: 6, Y: 8, Blur: 10, Spread: 2, Color: red}, style.BoxShadow{X: -3, Y: 4, Blur: 6, Spread: 3, Color: blue, Inset: true})), nil))
		painter := render(box(style.Attr{}, func(p *Painter, r Rect) {
			p.ShadowRadii(r, radii, 6, 8, 10, 2, red)
			p.FillRadii(r, radii, white)
			p.InsetShadowRadii(r, radii, 0, -3, 4, 6, 3, blue)
		}))
		same("ShadowRadii and InsetShadowRadii", element, painter)

		// Within a border, whole and fractional, its color transparent so
		// that only the shadow shows: inside the border's inner edge and
		// corners, as the element's.
		for _, bw := range []float32{1.5, 3} {
			element = render(box(style.Of(corners, style.Background(white), style.BorderWidth(bw), style.BorderColor(style.Transparent),
				style.Shadow(style.BoxShadow{X: -3, Y: 4, Blur: 6, Spread: 3, Color: blue, Inset: true})), nil))
			painter = render(box(style.Attr{}, func(p *Painter, r Rect) {
				p.FillRadii(r, radii, white)
				p.InsetShadowRadii(r, radii, bw, -3, 4, 6, 3, blue)
			}))
			same("InsetShadowRadii within a border", element, painter)
		}
	}

	// The corners are each its own: the shadow of the largest radius
	// everywhere, which Shadow alone paints, is another.
	one := Render(box(style.Attr{}, func(p *Painter, r Rect) { p.Shadow(r, radii[3], 6, 8, 10, 2, red) }), 200, 170, 1)
	four := Render(box(style.Attr{}, func(p *Painter, r Rect) { p.ShadowRadii(r, radii, 6, 8, 10, 2, red) }), 200, 170, 1)
	if c, d := one.RGBAAt(60, 40), four.RGBAAt(60, 40); c == d {
		t.Errorf("by the top left corner: %v with a radius of %v and with %v alike", c, radii[3], radii)
	}
}
