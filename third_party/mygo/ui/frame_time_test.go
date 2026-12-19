package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

func TestWindowHostFrameTimeStepsByHostClock(t *testing.T) {
	var h windowHost
	base := time.Unix(1000, 0)
	step := 1.0 / 120.0

	// First frame anchors at now.
	t0 := h.frameTime(10.0, base)
	if !t0.Equal(base) {
		t.Fatalf("t0 = %v, want %v", t0, base)
	}

	// Second frame wakes up 2 ms late on the CPU, but the display link
	// timestamp advanced by exactly 1/120 s.
	t1 := h.frameTime(10.0+step, base.Add(10*time.Millisecond))
	want1 := base.Add(time.Duration(step * float64(time.Second)))
	if diff := t1.Sub(want1); diff < -time.Microsecond || diff > time.Microsecond {
		t.Fatalf("t1 = %v, want %v (diff %v)", t1, want1, diff)
	}

	// Third frame wakes up 2 ms early on the CPU; step stays uniform.
	t2 := h.frameTime(10.0+2*step, base.Add(14*time.Millisecond))
	want2 := base.Add(time.Duration(2 * step * float64(time.Second)))
	if diff := t2.Sub(want2); diff < -time.Microsecond || diff > time.Microsecond {
		t.Fatalf("t2 = %v, want %v (diff %v)", t2, want2, diff)
	}

	// After a 200 ms drift / pause, frameTime re-anchors to now.
	afterPause := base.Add(500 * time.Millisecond)
	t3 := h.frameTime(10.0+0.1, afterPause)
	if !t3.Equal(afterPause) {
		t.Fatalf("after pause t3 = %v, want %v", t3, afterPause)
	}
}

// TestHeldFrameDrawsAtTheDisplayTime checks that a frame the display
// timed, which waits for the GPU renderer to be able to draw it, draws at
// the display's time, as the frames before it, rather than at Go's clock.
func TestHeldFrameDrawsAtTheDisplayTime(t *testing.T) {
	var g *waitingGPU
	newGPU = func(platform.SurfaceNative) (gpuRenderer, error) {
		g = &waitingGPU{ready: true}
		return g, nil
	}
	t.Cleanup(func() { newGPU = newGPURenderer })
	var times []time.Time
	s := &pacedSurface{}
	h, frame, _ := pacedHost(t, s, func() {
		Text("Hello")
		OnFrame(func(f Frame) bool { times = append(times, f.Now); return true })
	})
	t.Setenv("MYGO_GPU", "")
	s.h = h
	var posted []func()
	h.conn.Post = func(fn func()) { posted = append(posted, fn) }
	frame()
	const step = 1.0 / 120
	paced := func(k int) {
		h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame, Paced: true, FrameTime: 10 + float64(k)*step})
	}
	paced(0)
	paced(1)
	g.ready = false
	paced(2) // waits for the renderer
	g.ready = true
	g.wake()
	for _, fn := range posted {
		fn()
	}
	if len(times) < 3 {
		t.Fatalf("%d frames ran the loop, want 3 or more", len(times))
	}
	times = times[len(times)-3:]
	for k, at := range times {
		want := times[0].Add(time.Duration(float64(k) * step * float64(time.Second)))
		if d := at.Sub(want); d < -time.Microsecond || d > time.Microsecond {
			t.Errorf("frame %d at %v from the first, want %v", k, at.Sub(times[0]), want.Sub(times[0]))
		}
	}
}
