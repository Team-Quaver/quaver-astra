package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// frameStep is how far a Tester's frame moves its clock.
const frameStep = 16 * time.Millisecond

// advance moves tt's clock on by d exactly, ending with a frame.
func advance(tt *Tester, d time.Duration) { tt.Advance(d - frameStep) }

// resting fails unless nothing asks for another frame.
func resting(t *testing.T, tt *Tester) {
	t.Helper()
	if tt.Animating() || tt.FrameRequested() {
		t.Fatal("kept asking for frames")
	}
}

func s(v float32) style.Length { return style.Px(v) }

// A loop runs once a frame while it runs, told the frame's time and the
// time since it last ran; what it sets shows in the same frame; it stops
// as it says, and starts again; the window asks for frames only while
// one runs.
func TestFrameLoop(t *testing.T) {
	angle := NewSignal(float32(0))
	var deltas []time.Duration
	var l *FrameLoop
	var shown []string
	tt := NewTester(func() {
		l = OnFrame(func(f Frame) bool {
			deltas = append(deltas, f.Delta)
			if f.Now != Current().Now() {
				t.Errorf("a loop told %v, the window's time is %v", f.Now, Current().Now())
			}
			angle.Set(angle.Peek() + 90*float32(f.Delta.Seconds()))
			return angle.Peek() < 90
		})
		Textf("%.0f°", angle)
	}, 100, 100)
	if len(deltas) != 1 || deltas[0] != frameStep || !tt.HasText("1°") {
		t.Fatalf("the first frame: %v, %v", deltas, tt.Texts())
	}
	advance(tt, 500*time.Millisecond)
	shown = tt.Texts()
	var since time.Duration
	for _, d := range deltas[1:] {
		since += d
	}
	// A frame each refresh, told the time since the last.
	if len(deltas) < 30 || deltas[1] != frameStep || since != 500*time.Millisecond || shown[0] != "46°" || !tt.FrameRequested() {
		t.Fatalf("after 500ms: %v, %v", deltas, shown)
	}
	tt.Advance(time.Second)
	if l.Running() || !tt.HasText("91°") {
		t.Fatalf("past 90°, the loop runs %v: %v", l.Running(), tt.Texts())
	}
	resting(t, tt)
	n := len(deltas)
	tt.Advance(time.Second)
	if len(deltas) != n {
		t.Fatal("a stopped loop ran")
	}
	angle.Set(0)
	l.Start()
	if !tt.FrameRequested() {
		t.Fatal("a loop started asks for no frame")
	}
	n = len(deltas)
	advance(tt, 100*time.Millisecond)
	if deltas[n] != frameStep {
		t.Fatalf("the first frame after Start: %v", deltas[n])
	}
	l.Stop()
	tt.Frame()
	resting(t, tt)
}

// Loops run in one batch: a binding reading what two loops set runs once
// a frame.
func TestFrameLoopsBatch(t *testing.T) {
	a, b := NewSignal(0), NewSignal(0)
	runs := 0
	tt := NewTester(func() {
		OnFrame(func(Frame) bool { a.Update(func(n int) int { return n + 1 }); return true })
		OnFrame(func(Frame) bool { b.Update(func(n int) int { return n + 1 }); return true })
		Effect(func() { a.Get(); b.Get(); runs++ })
	}, 100, 100)
	runs = 0
	tt.Frame()
	tt.Frame()
	if runs != 2 {
		t.Fatalf("over 2 frames, the binding ran %d times", runs)
	}
}

// A loop goes with its component, and starts no more.
func TestFrameLoopGoesWithItsComponent(t *testing.T) {
	shown := NewSignal(true)
	var l *FrameLoop
	runs := 0
	tt := NewTester(func() {
		Show(shown.Get, func() {
			l = OnFrame(func(Frame) bool { runs++; return true })
		})
	}, 100, 100)
	shown.Set(false)
	tt.Frame()
	n := runs
	tt.Frame()
	l.Start()
	tt.Frame()
	if runs != n || l.Running() {
		t.Fatal("a loop whose branch went runs")
	}
	resting(t, tt)
	func() {
		defer func() {
			if recover() == nil {
				t.Error("a loop made outside a window")
			}
		}()
		OnFrame(func(Frame) bool { return false })
	}()
}

// A Recorder's frames run the loops at the video's times.
func TestRecorderRunsFrameLoops(t *testing.T) {
	var times []time.Duration
	var start time.Time
	r := NewRecorder(func() {
		OnFrame(func(f Frame) bool {
			if start.IsZero() {
				start = f.Now.Add(-f.Delta)
			}
			times = append(times, f.Now.Sub(start))
			return len(times) < 3
		})
	}, RecorderOptions{Width: 10, Height: 10})
	defer r.Close()
	for i := range 4 {
		r.Frame(time.Duration(i)*time.Second/30, nil)
	}
	if len(times) != 3 || r.Animating() {
		t.Fatalf("the loop ran at %v, animating %v", times, r.Animating())
	}
}
