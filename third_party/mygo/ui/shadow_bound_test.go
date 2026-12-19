package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// A function of a list of shadows binds them all, as many as it gives,
// as before 1.0 an element stacked its Shadow and InsetShadow calls
// anew each frame: a red shadow left of the box and a blue one right of
// it, then the blue one alone, then none.
func TestShadowBindsList(t *testing.T) {
	both := []style.BoxShadow{{X: -10, Color: gRed}, {X: 10, Color: gBlue}}
	which := NewSignal(2)
	tt := NewTester(func() {
		Box().Style(style.Width(120), style.Height(120), style.Background(gWhite), style.Padding(30)).Children(func() {
			sized(60, 60, style.Of(style.Background(gWhite), style.Shadow(func() []style.BoxShadow {
				switch which.Get() {
				case 2:
					return both
				case 1:
					return both[1:]
				}
				return nil
			})))
		})
	}, 120, 120)
	img := tt.Image()
	if c := img.RGBAAt(25, 60); !redPx(c) {
		t.Errorf("two shadows, left of the box: %v, want the first", c)
	}
	if c := img.RGBAAt(95, 60); c.B < 200 || c.R > 40 {
		t.Errorf("two shadows, right of the box: %v, want the second", c)
	}
	which.Set(1)
	tt.Frame()
	img = tt.Image()
	if c := img.RGBAAt(25, 60); !whitePx(c) {
		t.Errorf("the blue shadow alone, left of the box: %v, want white", c)
	}
	if c := img.RGBAAt(95, 60); c.B < 200 || c.R > 40 {
		t.Errorf("the blue shadow alone, right of the box: %v, want blue", c)
	}
	which.Set(0)
	tt.Frame()
	img = tt.Image()
	if c := img.RGBAAt(95, 60); !whitePx(c) {
		t.Errorf("no shadows, right of the box: %v, want white", c)
	}
}

// A constant list is as many shadows given one by one.
func TestShadowList(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(style.Width(120), style.Height(120), style.Background(gWhite), style.Padding(30)).Children(func() {
			sized(60, 60, style.Of(style.Background(gWhite), style.Shadow([]style.BoxShadow{
				{X: -10, Color: gRed}, {X: 10, Color: gBlue},
			})))
		})
	}, 120, 120)
	img := tt.Image()
	if c := img.RGBAAt(25, 60); !redPx(c) {
		t.Errorf("left of the box: %v, want the first shadow", c)
	}
	if c := img.RGBAAt(95, 60); c.B < 200 || c.R > 40 {
		t.Errorf("right of the box: %v, want the second shadow", c)
	}
}
