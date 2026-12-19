package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/pacing"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// uncapped has frames uncapped (MYGO_UNCAPPED) for the rest of the test.
func uncapped(t *testing.T) {
	before := pacing.Uncapped
	pacing.Uncapped = true
	t.Cleanup(func() { pacing.Uncapped = before })
}

// TestUncappedFramesInMemoryWaitForNoRefresh checks that, uncapped, a paced
// frame drawn in memory on a surface that shows such frames at once, as
// Windows' does, draws at once, rather than wait for the display's next
// refresh as TestFramesInMemoryWaitForTheRefresh's do: nothing waits for
// the display, off the main thread or on it.
func TestUncappedFramesInMemoryWaitForNoRefresh(t *testing.T) {
	uncapped(t)
	s := &refreshSurface{refresh: make(chan struct{})}
	h, frame, paced := pacedHost(t, s, nil)
	s.h = h
	posted := 0
	h.conn.Post = func(func()) { posted++ }
	frame()
	for i := range 3 {
		paced()
		if s.pixels != i+2 || h.wait != nil || posted != 0 {
			t.Fatalf("paced frame %d: %d frames, refresh awaited %v, %d posted", i, s.pixels, h.wait != nil, posted)
		}
	}
	// Paced, they wait for the refresh.
	pacing.Uncapped = false
	t.Cleanup(func() { close(s.refresh) })
	paced()
	paced()
	if s.pixels != 5 || h.wait == nil || !h.wait.waiting {
		t.Fatalf("paced: %d frames, waiting %v", s.pixels, h.wait != nil && h.wait.waiting)
	}
}

// TestUncappedFramesComeAtOnce checks that, uncapped, every surface's
// frames come as soon as asked for, and that a drawing asking for fewer
// frames (Painter.AnimationFrameRate) keeps its pace with a timer rather
// than ask for a frame at the end of each, which would come at once: as
// TestAnimationFrameRate checks its rates. 1.0 paces such drawings with
// timers on every surface, uncapped or not.
func TestUncappedFramesComeAtOnce(t *testing.T) {
	uncapped(t)
	s := &pacedSurface{}
	h, frame, _ := pacedHost(t, s, func() {
		Box().Style(style.Width(100), style.Height(20)).Draw(func(p *Painter, r Rect) {
			p.AnimationFrameRate(30)
		})
	})
	s.h = h
	h.conn.Post = func(func()) {}
	frame()
	h.e.markAll(dirtyPaint)
	asked := s.asked
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame, Paced: true})
	if s.asked != asked {
		t.Fatalf("a drawing at 30 frames a second asked for %d frames at once", s.asked-asked)
	}
	if len(h.e.timers) == 0 {
		t.Fatal("no timer keeps the drawing's pace")
	}
	h.e.runTimers(time.Now().Add(time.Second))
	if s.asked != asked+1 {
		t.Fatalf("the drawing's timer asked for %d frames, want 1", s.asked-asked)
	}
}

// TestUncappedIdleAsksNoFrame checks that uncapped frames never come while
// nothing changes: a frame asks for the next only while something moves,
// once each frame, and none once it stops, so that an idle window draws
// nothing, uncapped or not.
func TestUncappedIdleAsksNoFrame(t *testing.T) {
	uncapped(t)
	moving := true
	s := &refreshSurface{}
	h, _, _ := pacedHost(t, s, func() {
		Box().Style(style.Width(100), style.Height(20)).Draw(func(p *Painter, r Rect) {
			if moving {
				p.AnimationFrame()
			}
			p.Fill(Rect{r.X, r.Y, 2, r.H}, style.RGB(0, 0, 255), 0)
		})
	})
	s.h = h
	h.conn.Post = func(func()) {}
	frame := func() { h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame, Paced: true}) }
	for i := range 6 {
		asked := s.asked
		frame()
		if s.asked != asked+1 {
			t.Fatalf("frame %d of an animation asked for %d frames, want 1", i, s.asked-asked)
		}
	}
	moving = false
	asked := s.asked
	frame() // the frame the last asked for, which moves nothing
	frame() // as a resize's or a late tick's
	if s.asked != asked {
		t.Fatalf("frames once nothing moves asked for %d more", s.asked-asked)
	}
	if s.pixels != 7 {
		t.Fatalf("%d frames drawn, want 7", s.pixels)
	}
}

// TestUncappedFrameRate checks the line MYGO_FRAME_STATS logs uncapped:
// how many frames came a second, once they followed each other for a
// second, counted anew after a pause or a frame as long.
func TestUncappedFrameRate(t *testing.T) {
	var logged []string
	defer func(f func(...any)) { frameLog = f }(frameLog)
	frameLog = func(v ...any) { logged = append(logged, v[0].(string)) }
	f := newFrameStats(time.Hour)
	at := time.Unix(1000, 0)
	// 2 ms frames, back to back: 500 a second.
	for range 499 {
		f.rate(at, at.Add(2*time.Millisecond))
		at = at.Add(2 * time.Millisecond)
	}
	if len(logged) != 0 {
		t.Fatalf("logged before a second: %q", logged)
	}
	f.rate(at, at.Add(2*time.Millisecond))
	at = at.Add(2 * time.Millisecond)
	if len(logged) != 1 || !strings.Contains(logged[0], "500 frames a second, uncapped: 2.00 ms a frame") {
		t.Fatalf("after a second: %q", logged)
	}
	// An idle second counts for nothing: the count starts anew.
	at = at.Add(time.Second)
	for range 99 {
		f.rate(at, at.Add(10*time.Millisecond))
		at = at.Add(10 * time.Millisecond)
	}
	if len(logged) != 1 {
		t.Fatalf("the pause counted: %q", logged)
	}
	f.rate(at, at.Add(10*time.Millisecond))
	at = at.Add(10 * time.Millisecond)
	if len(logged) != 2 || !strings.Contains(logged[1], "100 frames a second") {
		t.Fatalf("after the pause: %q", logged)
	}
	// A frame that took 2 s, as a present that waited on the system, is a
	// pause too: the second it ends in counts the frames after it only,
	// not a few frames a second.
	for range 50 {
		f.rate(at, at.Add(10*time.Millisecond))
		at = at.Add(10 * time.Millisecond)
	}
	f.rate(at, at.Add(2*time.Second))
	at = at.Add(2 * time.Second)
	if len(logged) != 2 {
		t.Fatalf("the long frame counted: %q", logged)
	}
	for range 1000 {
		f.rate(at, at.Add(time.Millisecond))
		at = at.Add(time.Millisecond)
	}
	if len(logged) != 3 || !strings.Contains(logged[2], "1000 frames a second") {
		t.Fatalf("after the long frame: %q", logged)
	}
}
