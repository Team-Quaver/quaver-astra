package style

import "testing"

// Over paints a color over another as the renderers blend them: over an
// opaque base, the pre-1.0 ui.Color.Over's mix; over a translucent one,
// as opaque as the two together.
func TestOver(t *testing.T) {
	white, black := RGB(255, 255, 255), RGB(0, 0, 0)
	for _, c := range []struct {
		name      string
		got, want Color
	}{
		{"opaque over anything", RGB(10, 20, 30).Over(white), RGB(10, 20, 30)},
		{"half black over white", RGBA(0, 0, 0, 0.5).Over(white), RGB(127, 127, 127)},
		{"as the pre-1.0 Over", RGBA(0, 0, 0, 0.06).Over(RGB(240, 240, 240)), oldOver(RGBA(0, 0, 0, 0.06), RGB(240, 240, 240))},
		{"as the pre-1.0 Over, colored", RGBA(0, 122, 255, 0.3).Over(RGB(30, 30, 32)), oldOver(RGBA(0, 122, 255, 0.3), RGB(30, 30, 32))},
		{"transparent over a color", Transparent.Over(RGB(1, 2, 3)), RGB(1, 2, 3)},
		{"a color over transparent", RGBA(200, 100, 50, 0.5).Over(Transparent), RGBA(200, 100, 50, 0.5)},
		{"nothing over nothing", Transparent.Over(Transparent), Transparent},
		// Half over half: 0.75 opaque, the top weighing two thirds.
		{"translucent over translucent", RGBA(255, 0, 0, 0.5).Over(RGBA(0, 0, 255, 0.5)), Color{R: 170, G: 0, B: 85, A: 192, set: true}},
		{"black over white is black", black.Over(white), black},
	} {
		if c.got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, c.got, c.want)
		}
	}
}

// A color of LightDark composites on each side, into a pair, as Mix's
// does: its own channels are unset, and it painted as black over both.
func TestOverLightDark(t *testing.T) {
	light, dark := Hex("#f5f5f5"), Hex("#1c1c1e")
	surface := LightDark(light, dark)
	tint := RGBA(0, 122, 255, 0.2)
	for _, c := range []struct {
		name        string
		got         Color
		light, dark Color
	}{
		{"over a pair", tint.Over(surface), tint.Over(light), tint.Over(dark)},
		{"a pair over", LightDark(RGBA(0, 0, 0, 0.1), RGBA(255, 255, 255, 0.1)).Over(RGB(128, 128, 128)),
			RGBA(0, 0, 0, 0.1).Over(RGB(128, 128, 128)), RGBA(255, 255, 255, 0.1).Over(RGB(128, 128, 128))},
	} {
		l, d, ok := c.got.Pair()
		if !ok || l != c.light || d != c.dark {
			t.Errorf("%s: %v / %v (a pair: %v), want %v / %v", c.name, l, d, ok, c.light, c.dark)
		}
	}
}

// oldOver is the pre-1.0 ui.Color.Over, for an opaque base.
func oldOver(c, base Color) Color {
	o := c.Mix(base, 1-float32(c.A)/255)
	o.A = base.A
	return o
}
