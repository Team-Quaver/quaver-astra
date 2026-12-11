package ui

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// flingRecorder is a window whose content takes the scrolling of a finger
// itself, recording how far it went along each axis, so a test can follow
// a whole fling without the content's ends.
func flingRecorder(t *testing.T, density float32) (*fingers, *[2]float64) {
	t.Helper()
	var el Element
	tt := NewTester(func() {
		el = Box().Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 200, 200)
	tt.SetScale(density)
	tt.e.enableTouch()
	var went [2]float64
	tt.e.x(el.id).onScroll = func(dx, dy float32) bool {
		went[0] += float64(dx)
		went[1] += float64(dy)
		return true
	}
	return tt.e.touch.(*fingers), &went
}

// flingAndroid flings the recorder's content at vx, vy pixels a second, as
// a lifted finger does on Android, and runs it to its end a frame at a time.
func flingAndroid(t *testing.T, f *fingers, vx, vy, density float32) {
	t.Helper()
	vx, vy = vx/density, vy/density
	now := f.now()
	f.fl = fling{on: true, x: 100, y: 100, vx: vx, vy: vy, at: now,
		spline: [2]splineAxis{androidSpline(vx, density), androidSpline(vy, density)}}
	for range 1000 {
		now = now.Add(16 * time.Millisecond)
		if !f.flingStep(now) {
			return
		}
	}
	t.Fatal("the fling did not end")
}

// On Android a fling goes as far as OverScroller's: the distances of
// #2928, from AOSP's spline at 440 dpi, in the whole pixels OverScroller
// keeps of them.
func TestFlingAndroidDistance(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	const density = 2.75
	for _, c := range []struct{ v, px float64 }{
		{500, 27}, {1000, 92}, {2000, 307}, {3000, 621}, {5000, 1508}, {8000, 3412}, {-2000, -307},
	} {
		f, went := flingRecorder(t, density)
		flingAndroid(t, f, 0, float32(c.v), density)
		if px := went[1] * density; math.Abs(px-c.px) > 1e-3 || went[0] != 0 {
			t.Errorf("flung at %v px/s: went %v px, %v across, want %v px", c.v, px, went[0], c.px)
		}
	}
	// The same speed in DIPs goes the same DIPs at any density: the
	// coefficient counts the screen's pixels an inch.
	a, _ := flingRecorder(t, 1)
	flingAndroid(t, a, 0, 500, 1)
	b, went := flingRecorder(t, 4)
	flingAndroid(t, b, 0, 2000, 4)
	if math.Abs(went[1]-58) > 1 {
		t.Errorf("500 DIPs a second at 4x went %v DIPs, want 58", went[1])
	}
}

// As OverScroller, each axis follows its own spline: a diagonal fling goes
// as far along each as a fling along it alone.
func TestFlingAndroidAxes(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	f, went := flingRecorder(t, 2.75)
	flingAndroid(t, f, 1000, -3000, 2.75)
	if x, y := went[0]*2.75, went[1]*2.75; math.Abs(x-92) > 1e-3 || math.Abs(y+621) > 1e-3 {
		t.Errorf("flung at 1000, -3000 px/s: went %v, %v px, want 92, -621", x, y)
	}
}

// Along the way it follows the spline's table: past 85% of its distance
// at half its time, and slowing down to nothing.
func TestFlingAndroidCurve(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	f, went := flingRecorder(t, 2.75)
	start := f.now()
	s := androidSpline(2000/2.75, 2.75)
	f.fl = fling{on: true, x: 100, y: 100, vy: 2000 / 2.75, at: start, spline: [2]splineAxis{{}, s}}
	if s.duration != 439*time.Millisecond {
		t.Errorf("2000 px/s lasts %v, want OverScroller's 439ms", s.duration)
	}
	last := float32(math.Inf(1))
	for _, c := range []struct {
		at   time.Duration
		part float64
	}{{s.duration / 4, 0.5838}, {s.duration / 2, 0.8584}, {s.duration * 3 / 4, 0.9711}} {
		if !f.flingStep(start.Add(c.at)) {
			t.Fatalf("ended at %v", c.at)
		}
		if part := went[1] / float64(s.distance); math.Abs(part-c.part) > 1e-3 {
			t.Errorf("at %v it went %v of its way, want %v", c.at, part, c.part)
		}
		if f.fl.vy <= 0 || f.fl.vy >= last {
			t.Errorf("at %v its speed is %v, after %v", c.at, f.fl.vy, last)
		}
		last = f.fl.vy
	}
	if f.flingStep(start.Add(s.duration)) || f.fl.vy != 0 || math.Abs(went[1]-float64(s.distance)) > 1e-4 {
		t.Errorf("at its end: on %v, speed %v, went %v of %v", f.fl.on, f.fl.vy, went[1], s.distance)
	}
}

// swipe drags a finger up the window n times by step DIPs, a frame apart,
// and lifts it, returning how far sv had scrolled as it lifted.
func swipe(tt *Tester, sv Element, step float32, n int) float32 {
	y := float32(1900)
	tt.FingerDown(Point{100, y})
	for range n {
		tt.Advance(16 * time.Millisecond)
		y -= step
		tt.FingerMove(Point{100, y})
	}
	at, _ := scrollOf(tt, sv)
	tt.FingerUp(Point{100, y})
	return at
}

// A finger lifted on Android flings the content along the spline of the
// speed it went at, no slower than ViewConfiguration's minimum fling
// velocity and no faster than its maximum.
func TestFlingAndroidFinger(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	for _, step := range []float32{1, 16, 80, 600} {
		var sv Element
		tt := NewTester(tallScroller(&sv, 1e5), 200, 2000)
		tt.SetScale(2.75)
		at := swipe(tt, sv, step, min(20, int(1800/step)))
		// The fling's way along the screen, set as the finger lifted.
		way := tt.e.touch.(*fingers).fl.spline[1].distance
		for range 1000 {
			tt.Advance(16 * time.Millisecond)
		}
		end, _ := scrollOf(tt, sv)
		switch {
		case step == 1:
			if way != 0 || end != at {
				t.Errorf("a finger slower than the minimum flung %v, %v far", way, end-at)
			}
		case step == 600:
			if want := androidSpline(androidMaxFling, 2.75).distance; way != want {
				t.Errorf("a finger faster than the maximum flung %v far, want %v", way, want)
			}
		case way <= androidSpline(androidMinFling, 2.75).distance:
			t.Errorf("a %v DIPs a frame swipe flung %v far", step, way)
		}
		if abs32(end-at-way) > 0.01 || tt.FingersMoving() {
			t.Errorf("a %v DIPs a frame swipe went %v, want %v (moving %v)", step, end-at, way, tt.FingersMoving())
		}
	}
}

// Flung into its end on Android, content stretches there at the speed it
// had, and settles back.
func TestFlingAndroidIntoEnd(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	var sv Element
	tt := NewTester(tallScroller(&sv, 2400), 200, 2000)
	tt.SetScale(2.75)
	swipe(tt, sv, 60, 5)
	stretched := false
	for range 200 {
		tt.Advance(16 * time.Millisecond)
		if o := tt.e.touch.(*fingers).overOf(sv.id); o != nil && o.over[1] > 0 {
			stretched = true
		}
	}
	if y, _ := scrollOf(tt, sv); !stretched || y != 400 || tt.FingersMoving() {
		t.Errorf("flung into the end: at %v, stretched %v, moving %v", y, stretched, tt.FingersMoving())
	}
	if o := tt.e.touch.(*fingers).overOf(sv.id); o != nil && o.over != ([2]float32{}) {
		t.Errorf("settled stretched by %v", o.over)
	}
}

// iOS keeps UIKit's deceleration: a speed decaying by flingDecay a
// millisecond.
func TestFlingIOSDecays(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	f, went := flingRecorder(t, 3)
	start := f.now()
	const v = 1000.0
	f.fl = fling{on: true, x: 100, y: 100, vy: v, at: start}
	if !f.flingStep(start.Add(100 * time.Millisecond)) {
		t.Fatal("the fling ended")
	}
	want := v * (1 - math.Pow(flingDecay, 100)) / -math.Log(flingDecay) / 1000
	if math.Abs(went[1]-want) > 1e-3 {
		t.Errorf("in 100ms it went %v, want %v", went[1], want)
	}
}
