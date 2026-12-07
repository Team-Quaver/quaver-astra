package ui

import (
	"bytes"
	"image"
	"testing"

	"github.com/egoist/mygo/style"
)

// placeholderTest is the view of the placeholder color tests: a target
// input (or area, or a plain text in its place) with a placeholder, a
// neighbor input with its own, and a label, on a dark theme whose
// TextMuted is blue.
type placeholderTest struct {
	hint, value *Signal[string]
	tint        *Signal[style.Color]
	area        bool
	textOnly    *Signal[bool]
}

func placeholderTheme() *Theme {
	theme := LightTheme()
	theme.Background = style.RGB(20, 25, 35)
	theme.Text, theme.TextMuted = style.RGB(225, 230, 235), style.RGB(95, 145, 205)
	return theme
}

func newPlaceholderTester(p *placeholderTest) *Tester {
	if p.hint == nil {
		p.hint = NewSignal("")
	}
	if p.value == nil {
		p.value = NewSignal("")
	}
	if p.tint == nil {
		p.tint = NewSignal(style.Color{})
	}
	if p.textOnly == nil {
		p.textOnly = NewSignal(false)
	}
	neighbor := NewSignal("")
	return NewTester(func() {
		Current().SetTheme(placeholderTheme())
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(8), style.Gap(8), style.Align(style.Start), style.FontSize(18),
			style.TextColor(style.Palette.Text)).Children(func() {
			look := func() style.Attr {
				return style.Of(style.Width(200), style.Height(30), style.NoShrink(true), style.PlaceholderColor(p.tint.Get()))
			}
			Show(p.textOnly, func() {
				Text("Plain target text").Label("target input").Style(style.Dynamic(look))
			}, func() {
				if p.area {
					in := TextAreaBase(p.value)
					in.Label("target input").Style(style.Dynamic(look))
					Effect(func() { in.Placeholder(p.hint.Get()) })
				} else {
					in := TextInputBase(p.value)
					in.Label("target input").Style(style.Dynamic(look))
					Effect(func() { in.Placeholder(p.hint.Get()) })
				}
			})
			TextInputBase(neighbor).Placeholder("Neighbor placeholder").Label("neighbor input").Style(style.Width(200), style.Height(30), style.NoShrink(true))
			Text("Ordinary label").Label("ordinary label").Style(style.Width(200), style.Height(30), style.NoShrink(true))
		})
	}, 240, 140)
}

// region returns the pixels of the element labeled s.
func region(t *testing.T, tt *Tester, s string) []byte {
	t.Helper()
	r := box(t, tt, s)
	img := tt.Image()
	var pixels []byte
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		a, b := img.PixOffset(int(r.X), y), img.PixOffset(int(r.X+r.W), y)
		pixels = append(pixels, img.Pix[a:b]...)
	}
	return pixels
}

var placeholderRed = style.RGB(240, 40, 80)

// Without PlaceholderColor, a placeholder paints in the theme's TextMuted.
func TestPlaceholderColorDefaultMatchesExplicitThemeTextMuted(t *testing.T) {
	for _, area := range []bool{false, true} {
		plain := &placeholderTest{hint: NewSignal("Placeholder sample"), area: area}
		explicit := &placeholderTest{hint: NewSignal("Placeholder sample"), area: area, tint: NewSignal(placeholderTheme().TextMuted)}
		before, after := newPlaceholderTester(plain), newPlaceholderTester(explicit)
		if !bytes.Equal(before.Image().Pix, after.Image().Pix) {
			t.Fatalf("area %v: the default placeholder color is not the theme's TextMuted", area)
		}
		plain.hint.Set("")
		before.Frame()
		if bytes.Equal(before.Image().Pix, after.Image().Pix) {
			t.Fatalf("area %v: no placeholder painted to compare", area)
		}
	}
}

// PlaceholderColor changes the target's placeholder alone.
func TestPlaceholderColorOverrideChangesOnlyTargetPlaceholder(t *testing.T) {
	p := &placeholderTest{hint: NewSignal("Placeholder sample")}
	tt := newPlaceholderTester(p)
	img := tt.Image()
	before := &image.RGBA{Pix: bytes.Clone(img.Pix), Stride: img.Stride, Rect: img.Rect}
	target := box(t, tt, "target input")
	neighbor, label := region(t, tt, "neighbor input"), region(t, tt, "ordinary label")
	p.tint.Set(placeholderRed)
	tt.Frame()
	after := tt.Image()
	changed := 0
	for y := range after.Rect.Dy() {
		for x := range after.Rect.Dx() {
			if before.RGBAAt(x, y) == after.RGBAAt(x, y) {
				continue
			}
			changed++
			if !target.Contains(Point{float32(x) + .5, float32(y) + .5}) {
				t.Fatalf("the placeholder's color changed a pixel outside its input at (%d,%d)", x, y)
			}
		}
	}
	if changed == 0 {
		t.Fatal("PlaceholderColor changed nothing")
	}
	if !bytes.Equal(neighbor, region(t, tt, "neighbor input")) || !bytes.Equal(label, region(t, tt, "ordinary label")) {
		t.Fatal("the placeholder's color reached another input or a label")
	}
}

// A transparent PlaceholderColor is one: it hides the placeholder.
func TestPlaceholderColorTransparentIsAnExplicitOverride(t *testing.T) {
	transparent := newPlaceholderTester(&placeholderTest{hint: NewSignal("Placeholder sample"), tint: NewSignal(style.Transparent)})
	empty := newPlaceholderTester(&placeholderTest{})
	ordinary := newPlaceholderTester(&placeholderTest{hint: NewSignal("Placeholder sample")})
	if !bytes.Equal(transparent.Image().Pix, empty.Image().Pix) {
		t.Fatal("a transparent PlaceholderColor fell back to the theme's")
	}
	if bytes.Equal(transparent.Image().Pix, ordinary.Image().Pix) {
		t.Fatal("a transparent PlaceholderColor painted as the default")
	}
}

// A PlaceholderColor taken off the style goes back to the default, and
// stays there.
func TestPlaceholderColorRemovalResetsTheSameKeyNextFrame(t *testing.T) {
	p := &placeholderTest{hint: NewSignal("Placeholder sample"), tint: NewSignal(placeholderRed)}
	tt := newPlaceholderTester(p)
	def := newPlaceholderTester(&placeholderTest{hint: NewSignal("Placeholder sample")}).Image()
	if bytes.Equal(tt.Image().Pix, def.Pix) {
		t.Fatal("no color to take off")
	}
	p.tint.Set(style.Color{})
	tt.Frame()
	if !bytes.Equal(tt.Image().Pix, def.Pix) {
		t.Fatal("the color taken off stays")
	}
	tt.Frame()
	if !bytes.Equal(tt.Image().Pix, def.Pix) {
		t.Fatal("the default changed in a later frame")
	}
}

// PlaceholderColor paints the placeholder alone: not the text, nor what
// an input method composes.
func TestPlaceholderColorDoesNotChangeEnteredTextOrIMEComposition(t *testing.T) {
	plain := newPlaceholderTester(&placeholderTest{hint: NewSignal("Placeholder sample"), value: NewSignal("Entered text")})
	colored := newPlaceholderTester(&placeholderTest{hint: NewSignal("Placeholder sample"), value: NewSignal("Entered text"), tint: NewSignal(placeholderRed)})
	if !bytes.Equal(plain.Image().Pix, colored.Image().Pix) {
		t.Fatal("PlaceholderColor changed the text")
	}
	pp := &placeholderTest{hint: NewSignal("Placeholder sample")}
	cp := &placeholderTest{hint: NewSignal("Placeholder sample"), tint: NewSignal(placeholderRed)}
	plain, colored = newPlaceholderTester(pp), newPlaceholderTester(cp)
	for _, tt := range []*Tester{plain, colored} {
		if err := tt.Click("target input"); err != nil {
			t.Fatal(err)
		}
		tt.Compose("preedit", 3)
		tt.Advance(blinkInterval)
	}
	if pp.value.Peek() != "" || cp.value.Peek() != "" {
		t.Fatal("the composition was committed")
	}
	if !bytes.Equal(plain.Image().Pix, colored.Image().Pix) {
		t.Fatal("PlaceholderColor changed what an input method composes")
	}
}

// A plain text with an input's PlaceholderColor paints as one without it,
// and the input in its place again as one without it.
func TestPlaceholderColorIgnoresNonEditableText(t *testing.T) {
	p := &placeholderTest{hint: NewSignal("Placeholder sample"), tint: NewSignal(placeholderRed)}
	tt := newPlaceholderTester(p)
	p.textOnly.Set(true)
	tt.Frame()
	plainText := newPlaceholderTester(&placeholderTest{textOnly: NewSignal(true)})
	if !bytes.Equal(tt.Image().Pix, plainText.Image().Pix) {
		t.Fatal("PlaceholderColor changed a plain Text")
	}
	p.textOnly.Set(false)
	p.tint.Set(style.Color{})
	tt.Frame()
	plainInput := newPlaceholderTester(&placeholderTest{hint: NewSignal("Placeholder sample")})
	if !bytes.Equal(tt.Image().Pix, plainInput.Image().Pix) {
		t.Fatal("the input made again kept the color")
	}
}

// One window's PlaceholderColor is not another's.
func TestPlaceholderColorStaysWithinItsWindow(t *testing.T) {
	plain := newPlaceholderTester(&placeholderTest{hint: NewSignal("Placeholder sample")})
	before := bytes.Clone(plain.Image().Pix)
	cp := &placeholderTest{hint: NewSignal("Placeholder sample"), tint: NewSignal(placeholderRed)}
	colored := newPlaceholderTester(cp)
	if bytes.Equal(plain.Image().Pix, colored.Image().Pix) {
		t.Fatal("the two windows paint the same")
	}
	plain.Frame()
	colored.Frame()
	if !bytes.Equal(before, plain.Image().Pix) {
		t.Fatal("another window's PlaceholderColor changed this one")
	}
	cp.tint.Set(style.Color{})
	colored.Frame()
	if !bytes.Equal(before, colored.Image().Pix) {
		t.Fatal("the other window did not go back to its default")
	}
}
