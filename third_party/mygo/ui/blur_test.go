package ui

import (
	"bytes"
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
				// A transition, which links the code that blurs.
				sized(10, 10, style.Of(style.Background(gBlue), Animate(&Transition{})))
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
