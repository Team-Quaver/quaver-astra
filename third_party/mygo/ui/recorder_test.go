package ui

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// TestRecorderSize makes frames of the size asked for, whatever the
// scale makes of it in DIPs.
func TestRecorderSize(t *testing.T) {
	for _, c := range []struct {
		w, h  int
		scale float32
	}{{1920, 1080, 1}, {1920, 1080, 2}, {1920, 1080, 1.5}, {1080, 1920, 3}, {1001, 777, 1.25}, {7, 3, 2.5}} {
		r := NewRecorder(func() { Box().Style(style.Width(style.Fill), style.Height(style.Fill)) }, RecorderOptions{Width: c.w, Height: c.h, Scale: c.scale})
		s := r.Frame(0, nil)
		if s.Width != c.w || s.Height != c.h {
			t.Errorf("%d×%d at scale %v: a frame of %d×%d", c.w, c.h, c.scale, s.Width, s.Height)
		}
		if w, h := r.Size(); w != c.w || h != c.h {
			t.Errorf("%d×%d at scale %v: Size %d×%d", c.w, c.h, c.scale, w, h)
		}
		r.Close()
	}
}

// TestRecorderClock moves what the view animates with the times of the
// frames, however fast they are made, and runs the view once.
func TestRecorderClock(t *testing.T) {
	runs := 0
	show := NewSignal(false)
	var box Element
	r := NewRecorder(func() {
		runs++
		box = Box().Style(style.Dynamic(func() style.Attr {
			s := style.Of(style.Width(10), style.Height(10), style.Background(style.RGB(0, 0, 0)), style.Opacity(0),
				Animate(&Transition{Animation: Animation{Duration: time.Second, Ease: Linear}}))
			if show.Get() {
				s = style.Of(s, style.Opacity(1))
			}
			return s
		}))
	}, RecorderOptions{Width: 100, Height: 100})
	defer r.Close()
	r.Frame(0, nil)
	start := r.Now()
	r.Frame(time.Second/30, func() { show.Set(true) })
	for i := 2; i <= 16; i++ {
		r.Frame(time.Duration(i)*time.Second/30, nil)
		if !r.Animating() {
			t.Fatalf("frame %d: nothing moves", i)
		}
	}
	if runs != 1 {
		t.Errorf("the view ran %d times", runs)
	}
	if d := r.Now().Sub(start); d != 16*time.Second/30 {
		t.Errorf("the view's clock is %v after 16 frames", d)
	}
	// Half a second after the target changed at frame 1.
	if o := fracV(r.e.paintStyle(box.id).Opacity); math.Abs(float64(o)-0.5) > 0.01 {
		t.Errorf("half way through a linear fade of a second: %v", o)
	}
	// A time earlier than the last frame's is that time.
	r.Frame(0, nil)
	if d := r.Now().Sub(start); d != 16*time.Second/30 {
		t.Errorf("the clock went back to %v", d)
	}
	// The same frames, made again.
	again := NewSignal(false)
	r2 := NewRecorder(func() {
		Box().Style(style.Dynamic(func() style.Attr {
			s := style.Of(style.Width(10), style.Height(10), style.Background(style.RGB(0, 0, 0)), style.Opacity(0),
				Animate(&Transition{Animation: Animation{Duration: time.Second, Ease: Linear}}))
			if again.Get() {
				s = style.Of(s, style.Opacity(1))
			}
			return s
		}))
	}, RecorderOptions{Width: 100, Height: 100})
	defer r2.Close()
	r2.Frame(0, nil)
	r2.Frame(time.Second/30, func() { again.Set(true) })
	r2.Frame(16*time.Second/30, nil)
	if a, b := fracV(r.e.paintStyle(box.id).Opacity), fracV(r2.e.paintStyle(r2.e.n(r2.e.root).first).Opacity); a != b {
		t.Errorf("made again, the frame shows %v, not %v", b, a)
	}
}

// TestRecorderSettles runs what the view posts and its timers due at the
// frame's time, within the frame.
func TestRecorderSettles(t *testing.T) {
	label := NewSignal("before")
	r := NewRecorder(func() {
		c := cur()
		Textf("%s", label)
		c.After(0, func() { label.Set("after") })
	}, RecorderOptions{Width: 100, Height: 50})
	defer r.Close()
	r.Frame(0, nil)
	if label.Peek() != "after" || r.e.texts[r.e.n(r.e.root).first] != "after" {
		t.Errorf("the frame shows %q", r.e.texts[r.e.n(r.e.root).first])
	}
	// A frame that changes nothing paints nothing.
	before := r.Stats()
	r.Frame(time.Second, nil)
	if s := r.Stats(); s.Painted != before.Painted || s.Measured != before.Measured {
		t.Errorf("a still frame painted %d nodes and measured %d", s.Painted-before.Painted, s.Measured-before.Measured)
	}
}

func TestRecorderClose(t *testing.T) {
	r := NewRecorder(func() { Text("x") }, RecorderOptions{Width: 50, Height: 50})
	r.Frame(0, nil)
	r.Close()
	r.Close()
	defer func() {
		if recover() == nil {
			t.Error("Frame after Close")
		}
	}()
	r.Frame(time.Second, nil)
}

// TestRecorderPostFromGoroutine makes frames while a goroutine posts to
// the view, which the frames run: what was posted is read under its lock
// (go test -race).
func TestRecorderPostFromGoroutine(t *testing.T) {
	const posts = 200
	n := NewSignal(0)
	var ctx *Context
	r := NewRecorder(func() {
		ctx = Current()
		Textf("%d", n)
	}, RecorderOptions{Width: 50, Height: 50})
	defer r.Close()
	go func() {
		for range posts {
			ctx.Post(func() { n.Set(n.Peek() + 1) })
		}
	}()
	for at := time.Duration(0); ; at += time.Millisecond {
		r.Frame(at, nil)
		var got int
		r.Do(func() { got = n.Peek() })
		if got == posts {
			break
		}
	}
}

// TestSpringProgress: a spring starts at 0, settles at 1 within its
// SettleTime, and a bouncy one overshoots.
func TestSpringProgress(t *testing.T) {
	for _, o := range []SpringOptions{Smooth.Spring, Snappy.Spring, Bouncy.Spring, {Stiffness: 100, Damping: 10}} {
		if p := o.Progress(0); p != 0 {
			t.Errorf("%+v starts at %v", o, p)
		}
		settle := o.SettleTime()
		if settle <= 0 || settle >= time.Minute {
			t.Errorf("%+v settles in %v", o, settle)
		}
		if p := o.Progress(settle); math.Abs(p-1) > 0.002 {
			t.Errorf("%+v is at %v once it settles", o, p)
		}
	}
	peak := 0.0
	for d := time.Duration(0); d < time.Second; d += 10 * time.Millisecond {
		peak = max(peak, Bouncy.Spring.Progress(d))
	}
	if peak <= 1.01 {
		t.Errorf("a bouncy spring does not overshoot: %v", peak)
	}
}

// TestRecorderDirection lays the view out right to left when its options
// say so, as a Tester's SetDirection does.
func TestRecorderDirection(t *testing.T) {
	for _, dir := range []Direction{LeftToRight, RightToLeft} {
		var first Element
		var read Direction
		r := NewRecorder(func() {
			read = Current().Direction()
			Row().Style(style.Width(style.Fill)).Children(func() {
				first = Box().Style(style.Width(10), style.Height(10))
				Box().Style(style.Width(10), style.Height(10))
			})
		}, RecorderOptions{Width: 100, Height: 50, Direction: dir})
		r.Frame(0, nil)
		var x float32
		r.Do(func() { x = first.Bounds().X })
		r.Close()
		if read != dir {
			t.Errorf("%v: the view read %v", dir, read)
		}
		if right := x > 50; right != (dir == RightToLeft) {
			t.Errorf("%v: the first box at x %v", dir, x)
		}
	}
}

// TestRecorderFrameRate tells the view the display's refresh rate it
// asks for: a drawing at 30 frames a second on a display of 50 refreshes
// paints at each of them (AnimationFrameRate rounds to whole refreshes).
func TestRecorderFrameRate(t *testing.T) {
	paints := 0
	r := NewRecorder(func() {
		Box().Style(style.Width(10), style.Height(10)).Draw(func(p *Painter, rc Rect) {
			paints++
			p.AnimationFrameRate(30)
		})
	}, RecorderOptions{Width: 100, Height: 50, FrameRate: 50})
	defer r.Close()
	for i := 0; i <= 10; i++ {
		r.Frame(time.Duration(i)*time.Second/50, nil)
	}
	if paints != 11 {
		t.Errorf("painted %d times in 11 frames of a 50 Hz display", paints)
	}
}
