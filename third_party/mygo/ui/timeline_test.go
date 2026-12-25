package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// timelineTester makes a timeline of o with build in a view, and plays it
// from the Tester's first frame on, so that advance moves its playhead by
// as much (unless o says Paused).
func timelineTester(o TimelineOptions, build func(tl *Timeline)) (*Tester, *Timeline) {
	var tl *Timeline
	paused := o.Paused
	o.Paused = true
	tt := NewTester(func() {
		tl = NewTimeline(o)
		build(tl)
	}, 100, 100)
	if !paused {
		tl.Play()
	}
	return tt, tl
}

func linearTween(from, to float32, d time.Duration) Tween {
	return Tween{From: from, To: to, Duration: d, Ease: Linear}
}

func TestTimelinePlaysTweensOneAfterTheOther(t *testing.T) {
	var x, y *Memo[float32]
	tt, tl := timelineTester(TimelineOptions{}, func(tl *Timeline) {
		x = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
		y = tl.Tween(linearTween(-50, 50, 300*time.Millisecond))
	})
	if tl.Duration() != 700*time.Millisecond {
		t.Fatalf("Duration = %v, want 700ms", tl.Duration())
	}
	closeFloat(t, x.Peek(), 0)
	closeFloat(t, y.Peek(), -50)
	advance(tt, 200*time.Millisecond)
	closeFloat(t, x.Peek(), 50)
	closeFloat(t, y.Peek(), -50)
	advance(tt, 200*time.Millisecond)
	closeFloat(t, x.Peek(), 100)
	closeFloat(t, y.Peek(), -50) // the second starts where the first ends
	advance(tt, 150*time.Millisecond)
	closeFloat(t, x.Peek(), 100)
	closeFloat(t, y.Peek(), 0)
}

func TestTimelinePlacesTweens(t *testing.T) {
	var after, overlap, with, abs *Memo[float32]
	tt, _ := timelineTester(TimelineOptions{}, func(tl *Timeline) {
		after = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
		// 250ms to 450ms: 150ms before the one before it ends.
		with = tl.Tween(linearTween(0, 100, 200*time.Millisecond), AfterPrevious(-150*time.Millisecond))
		// 550ms to 750ms: 100ms after the one before it ends.
		overlap = tl.Tween(linearTween(0, 100, 200*time.Millisecond), AfterPrevious(100*time.Millisecond))
		// 550ms to 950ms: where the one before it starts.
		abs = tl.Tween(linearTween(0, 100, 400*time.Millisecond), WithPrevious(0))
	})
	advance(tt, 250*time.Millisecond)
	closeFloat(t, after.Peek(), 62.5)
	closeFloat(t, with.Peek(), 0)
	advance(tt, 100*time.Millisecond) // 350ms
	closeFloat(t, with.Peek(), 50)
	advance(tt, 100*time.Millisecond) // 450ms
	closeFloat(t, with.Peek(), 100)
	closeFloat(t, overlap.Peek(), 0)
	advance(tt, 200*time.Millisecond) // 650ms
	closeFloat(t, overlap.Peek(), 50)
	closeFloat(t, abs.Peek(), 25)
	advance(tt, 100*time.Millisecond) // 750ms
	closeFloat(t, overlap.Peek(), 100)
	closeFloat(t, abs.Peek(), 50)
}

func TestTimelineAbsolutePlacementAndLabels(t *testing.T) {
	var abs, a, b, cv *Memo[float32]
	tt, tl := timelineTester(TimelineOptions{}, func(tl *Timeline) {
		abs = tl.Tween(linearTween(0, 100, 200*time.Millisecond), AtTime(200*time.Millisecond))
		a = tl.Tween(linearTween(0, 100, 200*time.Millisecond))
		tl.Label("intro") // where a ends, at 600ms
		b = tl.Tween(linearTween(0, 100, 200*time.Millisecond), AtLabel("intro", 0))
		tl.Label("far", AtTime(1000*time.Millisecond))
		cv = tl.Tween(linearTween(0, 100, 200*time.Millisecond), AtLabel("far", 100*time.Millisecond))
	})
	if tl.Duration() != 1300*time.Millisecond {
		t.Fatalf("Duration = %v, want 1.3s", tl.Duration())
	}
	advance(tt, 100*time.Millisecond)
	closeFloat(t, abs.Peek(), 0) // it has not started yet
	advance(tt, 200*time.Millisecond)
	closeFloat(t, abs.Peek(), 50)
	closeFloat(t, a.Peek(), 0)
	advance(tt, 300*time.Millisecond) // 600ms
	closeFloat(t, a.Peek(), 100)
	closeFloat(t, b.Peek(), 0)
	advance(tt, 100*time.Millisecond) // 700ms
	closeFloat(t, b.Peek(), 50)
	advance(tt, 500*time.Millisecond) // 1.2s, 100ms into cv
	closeFloat(t, cv.Peek(), 50)
	func() {
		defer func() {
			if recover() == nil {
				t.Error("a tween placed at a label never marked")
			}
		}()
		tl.Tween(linearTween(0, 1, time.Second), AtLabel("nowhere", 0))
	}()
}

func TestTimelineEase(t *testing.T) {
	var linear, squared, plain *Memo[float32]
	tt, _ := timelineTester(TimelineOptions{}, func(tl *Timeline) {
		linear = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
		squared = tl.Tween(Tween{From: 0, To: 100, Duration: 400 * time.Millisecond, Ease: func(t float32) float32 { return t * t }}, AtTime(0))
		plain = tl.Tween(Tween{From: 0, To: 100, Duration: 400 * time.Millisecond}, AtTime(0))
	})
	advance(tt, 200*time.Millisecond)
	closeFloat(t, linear.Peek(), 50)
	closeFloat(t, squared.Peek(), 25)             // the ease, not the time, shapes it
	closeFloat(t, plain.Peek(), 100*EaseOut(0.5)) // no Ease eases out, as an Animation
}

func TestTimelineTimeProgressAndSettled(t *testing.T) {
	arrivals := 0
	var tl *Timeline
	tt := NewTester(func() {
		tl = NewTimeline(TimelineOptions{Paused: true})
		tl.Tween(linearTween(0, 100, 400*time.Millisecond))
		Watch(tl.Settled, func(done, was bool) {
			if done && !was {
				arrivals++
			}
		})
	}, 100, 100)
	if tl.head.Peek() != 0 || tl.done.Peek() || tl.Playing() {
		t.Fatal("a paused timeline plays")
	}
	resting(t, tt)
	tl.Play()
	advance(tt, 100*time.Millisecond)
	if tl.head.Peek() != 100*time.Millisecond || Untrack(tl.Progress) != 0.25 {
		t.Fatalf("100ms in: %v, %v", tl.head.Peek(), Untrack(tl.Progress))
	}
	advance(tt, 500*time.Millisecond) // past the end
	if tl.head.Peek() != 400*time.Millisecond || Untrack(tl.Progress) != 1 || !tl.done.Peek() || arrivals != 1 {
		t.Fatalf("past the end: %v, %v, settled %v, %d arrivals", tl.head.Peek(), Untrack(tl.Progress), tl.done.Peek(), arrivals)
	}
	resting(t, tt)
	// Play plays it over once it rests at its end.
	tl.Play()
	advance(tt, 100*time.Millisecond)
	if tl.head.Peek() != 100*time.Millisecond || tl.done.Peek() {
		t.Fatalf("played over: %v", tl.head.Peek())
	}
	advance(tt, 300*time.Millisecond)
	if arrivals != 2 {
		t.Fatalf("%d arrivals, want 2", arrivals)
	}
}

func TestTimelinePauseAndResume(t *testing.T) {
	var x *Memo[float32]
	tt, tl := timelineTester(TimelineOptions{}, func(tl *Timeline) {
		x = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
	})
	advance(tt, 100*time.Millisecond)
	closeFloat(t, x.Peek(), 25)
	tl.Pause()
	tt.Frame()
	closeFloat(t, x.Peek(), 25)
	resting(t, tt) // a paused timeline asks for no frames
	advance(tt, 100*time.Millisecond)
	closeFloat(t, x.Peek(), 25) // time passes and nothing moves
	tl.Play()
	advance(tt, 100*time.Millisecond)
	closeFloat(t, x.Peek(), 50) // it goes on where it was held
}

func TestTimelineSeekHoldsThePlayhead(t *testing.T) {
	var x *Memo[float32]
	tt, tl := timelineTester(TimelineOptions{}, func(tl *Timeline) {
		x = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
	})
	advance(tt, 100*time.Millisecond)
	closeFloat(t, x.Peek(), 25)
	// A seek puts the playhead where the scrubber asks at once, and holds
	// it there, asking for no frames.
	tl.Seek(300 * time.Millisecond)
	closeFloat(t, x.Peek(), 75)
	tt.Frame()
	resting(t, tt)
	advance(tt, 200*time.Millisecond)
	closeFloat(t, x.Peek(), 75)
	tl.Play()
	advance(tt, 50*time.Millisecond)
	closeFloat(t, x.Peek(), 87.5)
	tl.SeekProgress(0.25)
	closeFloat(t, x.Peek(), 25)
	tl.Play()
	advance(tt, 100*time.Millisecond)
	closeFloat(t, x.Peek(), 50)
}

// A seek to the end shows the end, also of a timeline that repeats, whose
// next play starts at that time; Play and Reverse go on from there.
func TestTimelineSeekToTheEnd(t *testing.T) {
	for _, o := range []TimelineOptions{
		{Repeat: 1},
		{Repeat: RepeatForever},
		{Repeat: RepeatForever, Delay: 50 * time.Millisecond},
		{Repeat: 1, Alternate: true},
		{Repeat: 1, RepeatDelay: 100 * time.Millisecond},
	} {
		var x *Memo[float32]
		tt, tl := timelineTester(o, func(tl *Timeline) {
			x = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
		})
		tl.SeekProgress(1)
		tl.Pause()
		tt.Frame()
		if x.Peek() != 100 || tl.Progress() != 1 || tl.Settled() {
			t.Errorf("%+v sought to its end: %v, progress %v, settled %v; want 100, 1, false", o, x.Peek(), tl.Progress(), tl.Settled())
		}
		tl.Reverse()
		closeFloat(t, x.Peek(), 100)
		advance(tt, 100*time.Millisecond)
		closeFloat(t, x.Peek(), 75)
		if o.Alternate || o.RepeatDelay != 0 {
			continue
		}
		tl.Seek(tl.Duration())
		tl.Play()
		advance(tt, 100*time.Millisecond)
		closeFloat(t, x.Peek(), 25)
	}
	// Play plays again from the end, also one that played back before.
	var x *Memo[float32]
	tt, tl := timelineTester(TimelineOptions{}, func(tl *Timeline) {
		x = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
	})
	tl.Reverse()
	tl.Seek(tl.Duration())
	tl.Play()
	advance(tt, 100*time.Millisecond)
	closeFloat(t, x.Peek(), 25)
}

func TestTimelineReverse(t *testing.T) {
	var x *Memo[float32]
	tt, tl := timelineTester(TimelineOptions{}, func(tl *Timeline) {
		x = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
	})
	advance(tt, 100*time.Millisecond)
	closeFloat(t, x.Peek(), 25)
	tl.Reverse()
	closeFloat(t, x.Peek(), 25) // it turns where the playhead is, without a jump
	advance(tt, 50*time.Millisecond)
	closeFloat(t, x.Peek(), 12.5)
	advance(tt, 100*time.Millisecond)
	closeFloat(t, x.Peek(), 0) // it comes to rest at its start
	if !tl.done.Peek() {
		t.Fatal("a timeline played back to its start is not settled")
	}
	resting(t, tt)
	tl.Play()
	advance(tt, 100*time.Millisecond)
	closeFloat(t, x.Peek(), 25) // and plays forward again from there
}

// A timeline that came to rest at its end plays back from it, as a panel
// that opened closes; one at its start has nothing to play back.
func TestTimelineReversesFromItsEnd(t *testing.T) {
	var x *Memo[float32]
	tt, tl := timelineTester(TimelineOptions{}, func(tl *Timeline) {
		x = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
	})
	advance(tt, 400*time.Millisecond)
	closeFloat(t, x.Peek(), 100)
	advance(tt, time.Second) // time at rest is not time it plays
	tl.Reverse()
	if !tt.FrameRequested() {
		t.Fatal("a timeline playing back asks for no frames")
	}
	advance(tt, 100*time.Millisecond)
	closeFloat(t, x.Peek(), 75)

	tt, tl = timelineTester(TimelineOptions{Paused: true}, func(tl *Timeline) {
		x = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
	})
	tl.Reverse()
	tt.Frame()
	closeFloat(t, x.Peek(), 0)
	if !tl.done.Peek() {
		t.Fatal("reversed at its start, the timeline is not settled")
	}
	resting(t, tt)
}

func TestTimelineRepeatAndAlternate(t *testing.T) {
	var x *Memo[float32]
	tt, _ := timelineTester(TimelineOptions{Repeat: 1}, func(tl *Timeline) {
		x = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
	})
	advance(tt, 200*time.Millisecond)
	closeFloat(t, x.Peek(), 50)
	advance(tt, 200*time.Millisecond) // it plays again from the start
	closeFloat(t, x.Peek(), 0)
	advance(tt, 200*time.Millisecond)
	closeFloat(t, x.Peek(), 50)
	advance(tt, 200*time.Millisecond) // two plays, and it rests at the end
	closeFloat(t, x.Peek(), 100)
	resting(t, tt)

	var tl *Timeline
	tt, tl = timelineTester(TimelineOptions{Repeat: 1, Alternate: true}, func(tl *Timeline) {
		x = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
	})
	advance(tt, 200*time.Millisecond)
	closeFloat(t, x.Peek(), 50)
	advance(tt, 200*time.Millisecond) // the second play goes backward
	closeFloat(t, x.Peek(), 100)
	advance(tt, 200*time.Millisecond)
	closeFloat(t, x.Peek(), 50)
	advance(tt, 200*time.Millisecond) // two plays, and it rests where it began
	closeFloat(t, x.Peek(), 0)
	if tl.head.Peek() != 0 {
		t.Fatalf("Time = %v, want 0 at the end of an alternated timeline", tl.head.Peek())
	}
	resting(t, tt)
}

func TestTimelineRepeatForeverAndDelays(t *testing.T) {
	var x *Memo[float32]
	tt, tl := timelineTester(TimelineOptions{Repeat: RepeatForever, Delay: 100 * time.Millisecond, RepeatDelay: 100 * time.Millisecond},
		func(tl *Timeline) { x = tl.Tween(linearTween(0, 100, 400*time.Millisecond)) })
	advance(tt, 100*time.Millisecond)
	closeFloat(t, x.Peek(), 0) // its Delay
	advance(tt, 100*time.Millisecond)
	closeFloat(t, x.Peek(), 25)
	advance(tt, 350*time.Millisecond) // 450ms of play: between plays
	closeFloat(t, x.Peek(), 100)
	advance(tt, 100*time.Millisecond) // 50ms into the second play
	closeFloat(t, x.Peek(), 12.5)
	for range 20 {
		advance(tt, 200*time.Millisecond)
	}
	if tl.done.Peek() || !tt.Animating() {
		t.Fatal("a timeline that repeats for ever stopped")
	}
}

func TestTimelineStagger(t *testing.T) {
	var v [3]*Memo[float32]
	tt, tl := timelineTester(TimelineOptions{}, func(tl *Timeline) {
		tl.Label("rows", AtTime(0))
		for i := range v {
			v[i] = tl.Tween(linearTween(0, 1, 100*time.Millisecond), AtLabel("rows", time.Duration(i)*50*time.Millisecond))
		}
	})
	if tl.Duration() != 200*time.Millisecond {
		t.Fatalf("Duration = %v, want 200ms", tl.Duration())
	}
	advance(tt, 75*time.Millisecond)
	closeFloat(t, v[0].Peek(), 0.75)
	closeFloat(t, v[1].Peek(), 0.25)
	closeFloat(t, v[2].Peek(), 0)
	advance(tt, 50*time.Millisecond) // 125ms
	closeFloat(t, v[0].Peek(), 1)
	closeFloat(t, v[1].Peek(), 0.75)
	closeFloat(t, v[2].Peek(), 0.25)
	advance(tt, 100*time.Millisecond) // past the end
	for i := range v {
		closeFloat(t, v[i].Peek(), 1)
	}
	resting(t, tt)
}

func TestTimelineRestart(t *testing.T) {
	var x *Memo[float32]
	tt, tl := timelineTester(TimelineOptions{}, func(tl *Timeline) {
		x = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
	})
	advance(tt, 300*time.Millisecond)
	closeFloat(t, x.Peek(), 75)
	tl.Restart()
	closeFloat(t, x.Peek(), 0) // it plays again from the start
	advance(tt, 200*time.Millisecond)
	closeFloat(t, x.Peek(), 50)
}

// With less motion, a timeline is at once where it rests, unless it moves
// nothing; a seek still puts its playhead; a reversed one rests at its
// start.
func TestTimelineLessMotion(t *testing.T) {
	var x, fade *Memo[float32]
	var tl, fades *Timeline
	tt := newTesterWith(nil, func() {
		Current().e.reduceMotion = true
		tl = NewTimeline(TimelineOptions{})
		x = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
		fades = NewTimeline(TimelineOptions{NonMotion: true})
		fade = fades.Tween(linearTween(0, 1, 400*time.Millisecond))
	}, 100, 100)
	closeFloat(t, x.Peek(), 100)
	if !tl.done.Peek() || fade.Peek() >= 1 {
		t.Fatalf("with less motion: %v settled %v, the fade at %v", x.Peek(), tl.done.Peek(), fade.Peek())
	}
	tl.Seek(100 * time.Millisecond)
	closeFloat(t, x.Peek(), 25)
	tl.Reverse()
	closeFloat(t, x.Peek(), 0)
	tt.Advance(time.Second)
	closeFloat(t, fade.Peek(), 1)
	resting(t, tt)
	tl.Restart()
	closeFloat(t, x.Peek(), 100)
	resting(t, tt)
}

// A timeline goes with its component.
func TestTimelineGoesWithItsComponent(t *testing.T) {
	shown := NewSignal(true)
	var tl *Timeline
	tt := NewTester(func() {
		Show(shown.Get, func() {
			tl = NewTimeline(TimelineOptions{Repeat: RepeatForever})
			x := tl.Tween(linearTween(0, 1, time.Second))
			Box().Style(style.Dynamic(func() style.Attr { return style.Of(style.Width(s(10+10*x.Get())), style.Height(s(10))) }))
		})
	}, 100, 100)
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("the timeline does not play")
	}
	shown.Set(false)
	tt.Frame()
	resting(t, tt)
	tl.Play()
	if tt.Animating() {
		t.Fatal("a timeline whose branch went plays")
	}
}

// A frame of a timeline runs the bindings of the tweens that moved: one
// that rests at its end, or has not started, runs none.
func TestTimelineBudget(t *testing.T) {
	var x, later *Memo[float32]
	tt, tl := timelineTester(TimelineOptions{Paused: true}, func(tl *Timeline) {
		x = tl.Tween(linearTween(0, 100, 100*time.Millisecond))
		later = tl.Tween(linearTween(0, 100, 100*time.Millisecond), AtTime(time.Second))
	})
	var runs [2]int
	Untrack(func() int {
		reactiveBindForTest(x, &runs[0])
		reactiveBindForTest(later, &runs[1])
		return 0
	})
	tl.Play()
	for range 3 {
		tt.Frame()
	}
	if runs != [2]int{4, 1} {
		t.Fatalf("three frames in, the bindings ran %v times", runs)
	}
	advance(tt, 100*time.Millisecond) // x rests at its end
	at := runs
	advance(tt, 100*time.Millisecond)
	if runs != at || runs[1] != 1 {
		t.Fatalf("x at its end, the bindings ran %v times, then %v", at, runs)
	}
}

// reactiveBindForTest counts the runs of a binding reading m.
func reactiveBindForTest(m *Memo[float32], runs *int) {
	Effect(func() {
		m.Get()
		*runs++
	})
}

func TestTimelinePanics(t *testing.T) {
	for i, fn := range []func(){
		func() { NewTimeline(TimelineOptions{Repeat: -2}) },
		func() { NewTimeline(TimelineOptions{Delay: -1}) },
		func() { NewTimeline(TimelineOptions{}).Tween(Tween{Duration: -1}) },
		func() { NewTimeline(TimelineOptions{}).Tween(Tween{}, AtTime(0), AtTime(1)) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%d: accepted", i)
				}
			}()
			NewTester(fn, 100, 100)
		}()
	}
}
