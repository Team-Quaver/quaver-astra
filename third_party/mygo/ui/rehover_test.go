package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// Elements made already ignoring input cannot be under the pointer:
// making them is no hit test of their own; the frame rehovers once for
// them all (#3302). A frame that moved nothing asks for no new one.
func TestIgnoreInputMadeHoversOnce(t *testing.T) {
	show := NewSignal(false)
	tt := NewTester(func() {
		Column().Children(func() {
			Show(show, func() {
				for range 12 {
					Box().Style(style.Height(20)).IgnoreInput(true)
				}
			})
		})
	}, 300, 500)
	tt.MoveTo(Point{50, 50})
	before := tt.Stats().Hovers
	show.Set(true)
	tt.Frame()
	if d := tt.Stats().Hovers - before; d > 1 {
		t.Errorf("mounting 12 rows ignoring input made %d hit tests, want at most the frame's", d)
	}
	tt.Frame()
	before = tt.Stats().Hovers
	tt.Frame()
	if d := tt.Stats().Hovers - before; d != 0 {
		t.Errorf("a frame that moved nothing made %d hit tests, want none", d)
	}
}

// A frame that moved what is under the pointer, as a pose sliding, finds
// it once, before painting, not once more after presenting (#3302).
func TestMovingFrameHoversOnce(t *testing.T) {
	var x *Animated
	tt := NewTester(func() {
		x = NewAnimated(0, Snappy)
		Box().Style(style.Width(100), style.Height(100), LivePose(AnimatedPose{X: x}))
	}, 300, 300)
	tt.MoveTo(Point{50, 50})
	x.Set(150)
	for i := range 5 {
		before := tt.Stats().Hovers
		tt.Frame()
		if d := tt.Stats().Hovers - before; d != 1 {
			t.Fatalf("frame %d of the slide made %d hit tests, want 1", i, d)
		}
	}
}

// What stops taking the pointer where nothing moves, as an element
// turning invisible, is no longer hovered after the frame shows it.
func TestInvisibleUnderPointerUnhovers(t *testing.T) {
	inv := NewSignal(false)
	var in bool
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(100), style.Invisible(inv)).OnHover(func(h bool) { in = h })
	}, 300, 300)
	tt.MoveTo(Point{50, 50})
	if !in {
		t.Fatal("not hovered under the pointer")
	}
	inv.Set(true)
	tt.Frame()
	if in {
		t.Error("still hovered after it turned invisible under a still pointer")
	}
}
