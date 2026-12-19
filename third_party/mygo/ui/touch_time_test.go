package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

// A fling goes as fast as the host's times of the touches say, which
// phones give: touches it queued and delivers together don't read as a
// fast fling. Without them the window's clock times the touches, and the
// two clocks' samples never mix.
func TestTouchFlingUsesHostTimes(t *testing.T) {
	for _, c := range []struct {
		name    string
		times   [4]float64
		arrival time.Duration
		want    float32
	}{
		// The release where the last move was adds no sample, as
		// Android's VelocityTracker leaves ACTION_UP out.
		{"queued movement", [4]float64{1, 1.04, 1.08, 1.09}, time.Millisecond, 40 / 0.08},
		// Lifted over 40 ms after the last move, the finger had stopped.
		{"stopped before the release", [4]float64{1, 1.04, 1.08, 1.125}, time.Millisecond, 0},
		{"just before the release", [4]float64{1, 1.04, 1.08, 1.115}, time.Millisecond, 40 / 0.08},
		{"still before the release", [4]float64{1, 1.04, 1.08, 1.25}, time.Millisecond, 0},
		// The window's clock moves by its frames: it flings, as before.
		{"no host clock", [4]float64{}, 30 * time.Millisecond, -1},
		{"no time of the release", [4]float64{1, 1.04, 1.08, 0}, time.Millisecond, 0},
		{"host times after a start without", [4]float64{0, 1.04, 1.08, 1.09}, time.Millisecond, 20 / 0.04},
	} {
		t.Run(c.name, func(t *testing.T) {
			var sv Element
			tt := NewTester(tallScroller(&sv, 1000), 200, 200)
			tt.e.enableTouch()
			touch := func(kind platform.SurfaceEventKind, y, at float64) {
				tt.Advance(c.arrival)
				tt.e.event(platform.SurfaceEvent{Kind: kind, X: 100, Y: y, Clicks: 1, Touch: true, TouchTime: at})
			}
			tt.e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: 100, Y: 150, Touch: true})
			touch(platform.PointerDown, 150, c.times[0])
			touch(platform.PointerMove, 130, c.times[1])
			touch(platform.PointerMove, 110, c.times[2])
			if y, _ := scrollOf(tt, sv); y != 20 {
				t.Fatalf("the drag scrolled by %v, want 20", y)
			}
			touch(platform.PointerUp, 110, c.times[3])
			f := tt.e.touch.(*fingers)
			if c.want < 0 {
				if !f.fl.on || f.fl.vy <= 0 {
					t.Fatalf("flinging %v at %.1f DIPs/s, want a fling down the content", f.fl.on, f.fl.vy)
				}
				return
			}
			if f.fl.on != (c.want > 0) || abs32(f.fl.vy-c.want) > 1 {
				t.Fatalf("flinging %v at %.1f DIPs/s, want %.1f", f.fl.on, f.fl.vy, c.want)
			}
		})
	}
}

// A finger's speed is the slope, at its last sample, of the quadratic
// closest to its samples of the last 100 ms, as Android's VelocityTracker
// (LSQ2) takes it: a finger slowing down flings as fast as it last went,
// not as fast as it went on average, and samples older than 100 ms count
// for nothing.
func TestTouchVelocityLSQ2(t *testing.T) {
	var p touchPan
	// y = 2000·s - 8000·s², down the screen, a sample each 8 ms: its
	// speed at s is 2000 - 16000·s.
	const end = 0.2
	for i := 0; i <= 25; i++ {
		s := float64(i) * 0.008
		// Long before, it went the other way: too old to count.
		y := 2000*s - 8000*s*s
		if s < end-0.1-0.008 {
			y = -5000 * s
		}
		p.sample(time.Time{}, 1+s, 100, float32(y))
	}
	p.lift(time.Time{}, 1+end+0.005, 100, p.samples[0].y)
	_, vy := p.velocity()
	// The content goes against the finger.
	if want := -(2000 - 16000*end); abs32(vy-float32(want)) > 1 {
		t.Errorf("speed %v DIPs/s, want %v", vy, want)
	}
}
