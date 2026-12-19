package style

import (
	"math"
	"testing"
)

var wideGreen = Oklch(0.85, 0.3, 145)

func TestOklchInsideSRGBHasNoWideColor(t *testing.T) {
	g := Oklch(0.6, 0, 0)
	if g.wide.ok() || g.A != 255 || g.R != g.G || g.G != g.B {
		t.Errorf("gray = %+v", g)
	}
	if got := Oklch(1, 0.2, 30); got != RGB(255, 255, 255) {
		t.Errorf("white = %+v", got)
	}
}

func TestOklchOutsideSRGBKeepsWideColor(t *testing.T) {
	r, g, b, ok := wideGreen.Wide()
	if !ok {
		t.Fatal("vivid green has no wide color")
	}
	out := func(v float32) bool { return v < 0 || v > 1 }
	if !out(r) && !out(g) && !out(b) {
		t.Errorf("wide = %v %v %v, want a component outside 0 to 1", r, g, b)
	}
	if wideGreen.G <= wideGreen.R || wideGreen.G <= wideGreen.B {
		t.Errorf("sRGB fallback = %+v", wideGreen)
	}
	if wideGreen.SRGB().wide.ok() {
		t.Error("SRGB keeps the wide color")
	}
	// Display P3's red is outside sRGB; its white is not.
	if _, _, _, ok := P3(1, 0, 0).Wide(); !ok {
		t.Error("P3 red has no wide color")
	}
	if w := P3(1, 1, 1); w != RGB(255, 255, 255) {
		t.Errorf("P3 white = %+v", w)
	}
}

func TestOklchOddInput(t *testing.T) {
	c := Oklch(0.85, 0.3, 145).Alpha(0.5)
	if !c.wide.ok() || c.A != 128 {
		t.Errorf("alpha: %+v", c)
	}
	nan, inf := float32(math.NaN()), float32(math.Inf(1))
	if n := Oklch(nan, 0.3, 145); n.wide.ok() || n != RGB(0, 0, 0) {
		t.Errorf("NaN lightness = %+v", n)
	}
	// A negative chroma is 0, as in CSS: a gray, not the opposite hue.
	if g := Oklch(0.7, -0.1, 30); g.wide.ok() || g.R != g.G || g.G != g.B {
		t.Errorf("negative chroma = %+v, want a gray", g)
	}
	// An infinite chroma is the most vivid color of the hue; an infinite
	// hue is a color.
	if c := Oklch(0.5, inf, 30); !c.wide.ok() {
		t.Errorf("infinite chroma = %+v, want a wide color", c)
	}
	if c := Oklch(0.5, 0.2, inf); c.A != 255 {
		t.Errorf("infinite hue = %+v", c)
	}
}

func TestMixWide(t *testing.T) {
	white := RGB(255, 255, 255)
	// Halfway to white, the green is inside sRGB: its R, G and B are the
	// mix of the wide color, as a wide gamut draws it, and it has none.
	m := wideGreen.Mix(white, 0.5)
	wr, wg, wb := wideGreen.extended()
	want := func(v float32) uint8 { return uint8(max(0, min((v+1)/2, 1))*255 + 0.5) }
	if m.wide.ok() || m.R != want(wr) || m.G != want(wg) || m.B != want(wb) {
		t.Errorf("Mix(white, 0.5) = %+v, want %d %d %d without a wide color", m, want(wr), want(wg), want(wb))
	}
	if !wideGreen.Mix(RGB(0, 0, 0), 0.1).wide.ok() {
		t.Error("a mix outside sRGB drops the wide color")
	}
	// The ends are the colors mixed.
	if got := wideGreen.Mix(white, 0); got != wideGreen {
		t.Errorf("Mix(o, 0) = %+v, want %+v", got, wideGreen)
	}
	if got := white.Mix(wideGreen, 0); got != white {
		t.Errorf("an sRGB color mixed 0 of the way to a wide one = %+v", got)
	}
	if RGB(1, 2, 3).Mix(RGB(4, 5, 6), 0.5).wide.ok() {
		t.Error("Mix of sRGB colors has a wide color")
	}
	p := mixPremultiplied(Transparent, wideGreen, 0.5, false)
	if !p.wide.ok() || p.A != 128 || p.SRGB() != wideGreen.SRGB().Alpha(0.5) {
		t.Errorf("fading in from transparent = %+v, want %+v", p, wideGreen.Alpha(0.5))
	}
	if got := mixPremultiplied(wideGreen, wideGreen, 0.3, false); got != wideGreen {
		t.Errorf("a color mixed with itself = %+v", got)
	}
}

func TestMixOklab(t *testing.T) {
	red, blue, yellow := RGB(255, 0, 0), RGB(0, 0, 255), RGB(255, 255, 0)
	d := func(a, b uint8) int { return max(int(a)-int(b), int(b)-int(a)) }
	is := func(c Color, r, g, b uint8) bool { return d(c.R, r) <= 1 && d(c.G, g) <= 1 && d(c.B, b) <= 1 }
	// CSS's color-mix(in oklab, red, blue), not sRGB's darker purple.
	if m := red.MixOklab(blue, 0.5); !is(m, 140, 83, 162) || m.A != 255 || m.wide.ok() {
		t.Errorf("red and blue = %+v, want 140 83 162", m)
	}
	// Yellow and blue meet in a blue, not in sRGB's gray.
	if m := yellow.MixOklab(blue, 0.5); !is(m, 108, 171, 199) {
		t.Errorf("yellow and blue = %+v, want 108 171 199", m)
	}
	// The ends are the colors mixed; alpha mixes as Mix's.
	if m := red.MixOklab(blue, 0); m != red {
		t.Errorf("MixOklab(o, 0) = %+v", m)
	}
	if m := red.MixOklab(blue, 1); m != blue {
		t.Errorf("MixOklab(o, 1) = %+v", m)
	}
	if m := red.Alpha(0).MixOklab(red, 0.5); m.A != 128 {
		t.Errorf("alpha halfway = %v", m.A)
	}
	// Premultiplied, as CSS's color-mix(in oklab, red 50%, transparent):
	// rgb(255 0 0 / 0.5), not darkened by Transparent's black.
	if m := red.MixOklab(Transparent, 0.5); m.R != 255 || m.G != 0 || m.B != 0 || m.A != 128 {
		t.Errorf("red and transparent = %+v, want 255 0 0 / 128", m)
	}
	if m := Transparent.MixOklab(blue, 0.25); m.R != 0 || m.G != 0 || m.B != 255 || m.A != 64 {
		t.Errorf("transparent and blue = %+v, want 0 0 255 / 64", m)
	}
	if m := Transparent.MixOklab(Transparent, 0.5); m != Transparent {
		t.Errorf("transparent and transparent = %+v", m)
	}
	// Between translucent colors, the one more opaque weighs more.
	if m := red.Alpha(0.25).MixOklab(blue, 0.5); m.A != 160 || m.B <= m.R {
		t.Errorf("translucent red and blue = %+v", m)
	}
	if m := wideGreen.MixOklab(wideGreen, 0.3); m != wideGreen {
		t.Errorf("a wide color mixed with itself = %+v", m)
	}
	if !wideGreen.MixOklab(RGB(0, 0, 0), 0.1).wide.ok() {
		t.Error("a mix outside sRGB drops the wide color")
	}
	if m := mixPremultiplied(Transparent, blue, 0.5, true); m.SRGB() != blue.Alpha(0.5) {
		t.Errorf("fading in from transparent in Oklab = %+v", m)
	}
}

// A color of LightDark mixes light with light and dark with dark, into a
// pair: it mixed as black, its own channels being unset, and showed one
// gray in both appearances.
func TestMixLightDark(t *testing.T) {
	red, blue, white := Hex("#ff0000"), Hex("#0000ff"), Hex("#ffffff")
	ld := LightDark(red, blue)
	for _, c := range []struct {
		name        string
		mix         Color
		light, dark Color
	}{
		{"Mix", ld.Mix(white, 0.5), red.Mix(white, 0.5), blue.Mix(white, 0.5)},
		{"Mix of the other", white.Mix(ld, 0.5), white.Mix(red, 0.5), white.Mix(blue, 0.5)},
		{"MixOklab", ld.MixOklab(white, 0.5), red.MixOklab(white, 0.5), blue.MixOklab(white, 0.5)},
		{"Mix of a pair faded", ld.Alpha(0.5).Mix(white, 0), red.Alpha(0.5), blue.Alpha(0.5)},
	} {
		light, dark, ok := c.mix.Pair()
		if !ok || light != c.light || dark != c.dark {
			t.Errorf("%s: %v / %v (a pair: %v), want %v / %v", c.name, light, dark, ok, c.light, c.dark)
		}
	}
}
