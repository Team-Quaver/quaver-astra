package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// A gradient is a value, as before 1.0: the one value fills an element
// (GradientFill) and a rectangle a Draw paints (FillGradient) alike.
func TestGradientValue(t *testing.T) {
	g := LinearGradient{From: gRed, To: gBlue, Angle: 90}
	tt := NewTester(func() {
		Row().Children(func() {
			sized(60, 40, GradientFill(g))
			Box().Style(style.Width(60), style.Height(40)).Draw(func(p *Painter, r Rect) {
				p.FillGradient(r, g, 0)
			})
		})
	}, 120, 40)
	img := tt.Image()
	for _, x := range []int{2, 30, 57} {
		if a, b := img.RGBAAt(x, 20), img.RGBAAt(60+x, 20); a != b {
			t.Errorf("at %d across: the element %v, the drawing %v, want the same", x, a, b)
		}
	}
	if c := img.RGBAAt(2, 20); !redPx(c) {
		t.Errorf("the left edge: %v, want red", c)
	}
}

// Styles switching between gradients of stops compare them as the values
// given, which hold slices that == would panic on.
func TestGradientValuesSwitch(t *testing.T) {
	red := GradientFill(LinearGradient{Stops: []GradientStop{{gRed, 0}, {gRed, 1}}})
	blue := GradientFill(LinearGradient{Stops: []GradientStop{{gBlue, 0}, {gBlue, 1}}})
	on := NewSignal(true)
	tt := NewTester(func() {
		Box().Style(style.Width(40), style.Height(40), style.Dynamic(func() style.Attr {
			if on.Get() {
				return red
			}
			return blue
		}))
	}, 40, 40)
	if c := tt.Image().RGBAAt(20, 20); !redPx(c) {
		t.Errorf("first: %v, want red", c)
	}
	on.Set(false)
	tt.Frame()
	if c := tt.Image().RGBAAt(20, 20); c.B < 200 || c.R > 40 {
		t.Errorf("switched: %v, want blue", c)
	}
}
