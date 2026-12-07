package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// A notch of a mouse wheel scrolls as far as the platform says, in DIPs,
// gliding there over wheelDuration rather than jumping.
func TestWheelNotchGlides(t *testing.T) {
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(200), style.Height(100)).Children(func() {
			Box().Style(style.Height(2000), style.Width(style.Fill))
		})
	}, 200, 100)
	tt.Frame()
	notch := func() {
		tt.e.event(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 50, Y: 50, DY: 40})
	}
	notch()
	tt.Advance(wheelDuration / 3)
	mid := tt.e.x(sv.id).scrollY
	if mid <= 0 || mid >= 40 {
		t.Fatalf("a third of the way through the glide, it scrolled %v of 40", mid)
	}
	tt.Advance(wheelDuration)
	if got := tt.e.x(sv.id).scrollY; got != 40 {
		t.Fatalf("a notch of 40 DIPs scrolled %v", got)
	}
	// Two notches in a row go twice as far.
	notch()
	tt.Advance(time.Millisecond)
	notch()
	tt.Advance(2 * wheelDuration)
	if got := tt.e.x(sv.id).scrollY; got != 120 {
		t.Fatalf("two more notches scrolled to %v, want 120", got)
	}
	if tt.FrameRequested() {
		t.Error("the glide asks for frames once it ended")
	}
}

// A glide lands where its notches go exactly, however many frames it
// takes: its steps do not add up their rounding.
func TestWheelLandsExactly(t *testing.T) {
	s := NewScrollState()
	tt := wheelView(s)
	p := Point{100, 100}
	tt.MoveTo(p)
	for _, to := range []float32{100, 200, 300} {
		wheelNotch(tt, p, 100)
		for range 30 {
			tt.Frame()
		}
		if s.Y() != to {
			t.Fatalf("a notch glided to %v, want %v", s.Y(), to)
		}
	}
}
