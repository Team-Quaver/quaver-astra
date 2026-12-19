package ui

import (
	"bytes"
	"image/color"
	"testing"

	"github.com/egoist/mygo/style"
)

// A Style.Blur that goes back to none paints what is inside the element
// into the window again, rather than copy what it painted into the
// layer.
func TestStyleBlurToNone(t *testing.T) {
	blur := NewSignal[float32](8)
	view := func(b func() float32) func() {
		return func() {
			Column().Style(style.Background(gWhite), style.Padding(10)).Children(func() {
				Box().Style(style.Dynamic(func() style.Attr { return style.Of(style.Background(gRed), style.Padding(4), style.Blur(b())) })).Children(func() {
					Text("hello")
				})
			})
		}
	}
	tt := NewTester(view(blur.Get), 200, 100)
	if n := tt.Stats().Layers; n == 0 {
		t.Fatalf("the blur drew no layer")
	}
	blur.Set(0)
	tt.Frame()
	fresh := NewTester(view(func() float32 { return 0 }), 200, 100)
	if !bytes.Equal(tt.Image().Pix, fresh.Image().Pix) {
		t.Errorf("the element unblurred differs from one never blurred")
	}
	// And blurred again, then not, with the text changing in between.
	blur.Set(4)
	tt.Frame()
	blur.Set(0)
	tt.Frame()
	if !bytes.Equal(tt.Image().Pix, fresh.Image().Pix) {
		t.Errorf("the element unblurred again differs from one never blurred")
	}
}

// A Style.Blur blurs in a window without transitions, lists or anything
// else that animates, as one with them, and links no motion engine
// (#3181).
func TestStyleBlurWithoutTransitions(t *testing.T) {
	probe := func(animated bool) (*Tester, color.RGBA) {
		t.Helper()
		tt := NewTester(func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(gWhite), style.Padding(60)).Children(func() {
				Box().Style(style.Width(40), style.Height(40), style.Background(gRed), style.Blur(8))
				if animated {
					Box().Style(style.Width(10), style.Height(10), Animate(&Transition{Animation: Snappy, Opacity: true}))
				}
			})
		}, 300, 300)
		tt.Frame()
		// 5 DIPs outside the box, which only its blur reaches.
		return tt, tt.Image().RGBAAt(55, 80)
	}
	tt, plain := probe(false)
	if tt.e.motion != nil {
		t.Errorf("a blur linked the motion engine")
	}
	if n := tt.Stats().Layers; n == 0 {
		t.Errorf("the blur drew no layer")
	}
	if plain.G == 255 {
		t.Errorf("5 DIPs outside the blurred box is %v, not blurred", plain)
	}
	if _, animated := probe(true); plain != animated {
		t.Errorf("outside the blurred box is %v, and %v with a transition in the window", plain, animated)
	}
}
