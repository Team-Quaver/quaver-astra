package ui

import (
	"math"
	"testing"
	"time"
)

// Tests of animated values and springs ported from before 1.0
// (docs/rfc/pre-1.0-tests/motion.md).

// A spring set a new target between frames goes on from where its path
// is at the time of the change, not at the last frame's, and keeps its
// velocity from there.
func TestSpringRetargetKeepsVelocityBetweenFrames(t *testing.T) {
	tt, x := animatedTester(func() *Animated { return NewAnimated(0, Smooth) })
	x.Set(100)
	advance(tt, 120*time.Millisecond)
	if x.Peek() <= 0 || x.Velocity() <= 0 {
		t.Fatalf("the spring did not go: %v at %v/s", x.Peek(), x.Velocity())
	}
	// 30 ms after the last frame drawn: the old path is sampled at the
	// interruption's time before the new target is taken.
	expected := x.tr
	tt.now = tt.now.Add(30 * time.Millisecond)
	tt.h.clock = tt.now
	expected.advance(tt.now)
	x.Set(-50)
	closeFloat(t, x.Peek(), float32(expected.value[0]))
	closeFloat(t, x.Velocity(), float32(expected.velocity[0]))
	at := x.Peek()
	tt.Frame()
	if x.Peek() < at {
		t.Fatal("the new target took the forward momentum")
	}
	tt.Advance(5 * time.Second)
	closeFloat(t, x.Peek(), -50)
	closeFloat(t, x.Velocity(), 0)
	resting(t, tt)
}

// A window none of which shows draws no frames for what moves: a spring
// set off out of sight asks for none, sets off as some of the window
// shows, and moves on in the frames after.
func TestSpringSchedulingWhileOccluded(t *testing.T) {
	tt, x := animatedTester(func() *Animated { return NewAnimated(0, Smooth) })
	tt.SetWindowHidden(true)
	tt.Frame()
	x.Set(100)
	tt.Frame()
	if tt.FrameRequested() {
		t.Fatal("a spring out of sight kept asking for frames")
	}
	tt.SetWindowHidden(false)
	if !tt.FrameRequested() {
		t.Fatal("shown again, the spring asks for no frame")
	}
	tt.Frame()
	if !tt.FrameRequested() {
		t.Fatal("the spring did not go on once the window showed")
	}
	at := x.Peek()
	tt.Advance(100 * time.Millisecond)
	if x.Peek() <= at || !tt.FrameRequested() {
		t.Fatalf("the spring did not move on after the window showed: %v, was %v", x.Peek(), at)
	}
	tt.Advance(5 * time.Second)
	if x.Peek() != 100 {
		t.Fatalf("at rest at %v", x.Peek())
	}
	resting(t, tt)
}

// A spring's Duration and Bounce make its physics as SwiftUI's do; a
// physical spring takes Stiffness and Damping; mixed or out of range
// options panic; a bouncy spring overshoots, a smooth one does not.
func TestSpringDurationAndBounce(t *testing.T) {
	m, k, c, _ := SpringOptions{}.physics()
	w := 2 * math.Pi / 0.5
	if m != 1 || math.Abs(k-w*w) > 1e-9 || math.Abs(c-2*w) > 1e-9 {
		t.Fatalf("the default spring: %v %v %v", m, k, c)
	}
	_, k, c, _ = SpringOptions{Duration: 250 * time.Millisecond, Bounce: 0.3}.physics()
	w = 2 * math.Pi / 0.25
	if math.Abs(k-w*w) > 1e-9 || math.Abs(c-2*0.7*w) > 1e-9 {
		t.Fatalf("a bouncy spring: %v %v", k, c)
	}
	_, _, c, _ = SpringOptions{Bounce: -0.5}.physics()
	if w := 2 * math.Pi / 0.5; math.Abs(c-2*2*w) > 1e-9 {
		t.Fatalf("an overdamped spring: %v", c)
	}
	m, k, c, _ = SpringOptions{Stiffness: 300}.physics()
	if m != 1 || k != 300 || c != 26 {
		t.Fatalf("a physical spring: %v %v %v", m, k, c)
	}
	for _, o := range []SpringOptions{
		{Duration: time.Second, Stiffness: 100},
		{Bounce: 0.2, Damping: 10},
		{Bounce: 1},
		{Bounce: -1},
		{Duration: -time.Second},
		{Precision: math.NaN()},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%+v accepted", o)
				}
			}()
			o.physics()
		}()
	}
	for _, a := range []struct {
		Animation
		over bool
	}{{Smooth, false}, {Bouncy, true}} {
		at := time.Unix(0, 0)
		var tr track
		tr.jump([]float64{0}, at)
		tr.to([]float64{100}, a.Animation, at)
		most := 0.0
		for i := 1; i <= 120; i++ {
			tr.advance(at.Add(time.Duration(i) * time.Second / 60))
			most = max(most, tr.value[0])
		}
		if (most > 100.01) != a.over || tr.moving {
			t.Errorf("a spring of %v went as far as %v, moving %v", a.Spring.Bounce, most, tr.moving)
		}
	}
}

// Without animations (Context.DisableAnimations), a value set goes to
// its target at once, even one that moves nothing and plays with less
// motion, and what moves already goes to its target at once too.
func TestAnimatedDisableAnimations(t *testing.T) {
	var c *Context
	var fade, move *Animated
	tt := NewTester(func() {
		c = Current()
		fade = NewAnimated(0, Animation{Duration: 100 * time.Millisecond, Ease: Linear, NonMotion: true})
		move = NewAnimated(0, Smooth)
	}, 100, 100)
	move.Set(100)
	tt.Frame()
	tt.e.handle(func() {
		c.DisableAnimations()
		fade.Set(1)
	})
	closeFloat(t, fade.Peek(), 1)
	tt.Frame()
	closeFloat(t, move.Peek(), 100)
	resting(t, tt)
	// The next change animates.
	fade.Set(0)
	tt.Frame()
	if fade.Peek() == 0 || !tt.Animating() {
		t.Fatalf("with animations again, the fade is at %v", fade.Peek())
	}
}

// CubicBezier eases as CSS's cubic-bezier() does, and refuses control
// points whose x is outside 0 and 1.
func TestCubicBezier(t *testing.T) {
	ease := CubicBezier(0.25, 0.1, 0.25, 1) // CSS's ease
	for _, c := range []struct{ x, y float32 }{{0, 0}, {1, 1}, {0.25, 0.4085}, {0.5, 0.8024}, {0.75, 0.9604}} {
		if y := ease(c.x); math.Abs(float64(y-c.y)) > 1e-3 {
			t.Errorf("ease(%v) = %v, not %v", c.x, y, c.y)
		}
	}
	linear := CubicBezier(0, 0, 1, 1)
	for x := float32(0); x <= 1; x += 0.1 {
		if y := linear(x); math.Abs(float64(y-x)) > 1e-4 {
			t.Errorf("linear(%v) = %v", x, y)
		}
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("x2 of 2 accepted")
			}
		}()
		CubicBezier(0, 0, 2, 1)
	}()
}
