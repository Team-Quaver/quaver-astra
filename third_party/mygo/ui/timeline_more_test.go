package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// Tests of timelines ported from before 1.0 (docs/rfc/pre-1.0-tests/motion.md).

func TestTimelineAbsolutePlacement(t *testing.T) {
	var abs, delayed *Memo[float32]
	tt, tl := timelineTester(TimelineOptions{}, func(tl *Timeline) {
		abs = tl.Tween(linearTween(0, 100, 200*time.Millisecond), AtTime(200*time.Millisecond))
		// Placed at 500ms, after the 200ms to 400ms of the one before it.
		delayed = tl.Tween(linearTween(10, 20, 200*time.Millisecond), AtTime(500*time.Millisecond))
	})
	if tl.Duration() != 700*time.Millisecond {
		t.Fatalf("Duration = %v, want 700ms", tl.Duration())
	}
	closeFloat(t, abs.Peek(), 0)
	closeFloat(t, delayed.Peek(), 10)
	advance(tt, 100*time.Millisecond)
	closeFloat(t, abs.Peek(), 0) // it has not started yet
	advance(tt, 200*time.Millisecond)
	closeFloat(t, abs.Peek(), 50)
	closeFloat(t, delayed.Peek(), 10)
	advance(tt, 200*time.Millisecond) // 500ms
	closeFloat(t, abs.Peek(), 100)
	closeFloat(t, delayed.Peek(), 10) // the delay is over at 500ms
	advance(tt, 100*time.Millisecond)
	closeFloat(t, delayed.Peek(), 15)
}

func TestTimelinePlacesRelativeToThePrevious(t *testing.T) {
	var first, overlap, with *Memo[float32]
	tt, tl := timelineTester(TimelineOptions{}, func(tl *Timeline) {
		first = tl.Tween(linearTween(0, 100, 400*time.Millisecond), AtTime(100*time.Millisecond))
		// 300ms to 500ms: a negative offset overlaps the one before it.
		overlap = tl.Tween(linearTween(0, 100, 200*time.Millisecond), AfterPrevious(-200*time.Millisecond))
		// 400ms to 600ms: 100ms after the one before it starts.
		with = tl.Tween(linearTween(0, 100, 200*time.Millisecond), WithPrevious(100*time.Millisecond))
	})
	if tl.Duration() != 600*time.Millisecond {
		t.Fatalf("Duration = %v, want 600ms", tl.Duration())
	}
	advance(tt, 400*time.Millisecond)
	closeFloat(t, first.Peek(), 75)
	closeFloat(t, overlap.Peek(), 50)
	closeFloat(t, with.Peek(), 0)
	advance(tt, 100*time.Millisecond) // 500ms
	closeFloat(t, overlap.Peek(), 100)
	closeFloat(t, with.Peek(), 50)
}

// A tween that takes no time is at its To from the frame it is placed in,
// and the timeline rests there.
func TestTimelinePlaysOnceAtOnce(t *testing.T) {
	var x *Memo[float32]
	tt, tl := timelineTester(TimelineOptions{}, func(tl *Timeline) {
		x = tl.Tween(Tween{From: 0, To: 100, Ease: Linear})
	})
	tt.Frame()
	closeFloat(t, x.Peek(), 100)
	if !tl.done.Peek() {
		t.Fatal("a timeline of one instant tween is not settled")
	}
	resting(t, tt)
}

// An instant tween at the very end of a timeline is where it ends: the
// playhead comes to rest on the time it is placed at.
func TestTimelineEndsATweenThatTakesNoTime(t *testing.T) {
	var x, last *Memo[float32]
	tt, tl := timelineTester(TimelineOptions{}, func(tl *Timeline) {
		x = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
		last = tl.Tween(Tween{From: 0, To: 1, Ease: Linear})
	})
	closeFloat(t, last.Peek(), 0) // its time has not come yet
	advance(tt, 400*time.Millisecond)
	closeFloat(t, x.Peek(), 100)
	closeFloat(t, last.Peek(), 1)
	if !tl.done.Peek() {
		t.Fatal("the timeline is not settled")
	}
	resting(t, tt)
}

// A timeline with no tweens has nothing to play: it rests after its first
// frame.
func TestTimelineWithoutTweensStops(t *testing.T) {
	tt, tl := timelineTester(TimelineOptions{}, func(*Timeline) {})
	tt.Frame()
	if !tl.done.Peek() {
		t.Fatal("a timeline with no tweens never came to rest")
	}
	resting(t, tt)
}

// A tween added while the timeline plays shows what its own time says,
// the playhead going on without a jump.
func TestTimelineFollowsAChangedDefinition(t *testing.T) {
	var x *Memo[float32]
	tt, tl := timelineTester(TimelineOptions{}, func(tl *Timeline) {
		x = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
	})
	advance(tt, 300*time.Millisecond)
	closeFloat(t, x.Peek(), 75)
	var y *Memo[float32]
	tt.e.handle(func() { y = tl.Tween(linearTween(0, 10, 200*time.Millisecond)) })
	closeFloat(t, x.Peek(), 75)
	closeFloat(t, y.Peek(), 0)
	advance(tt, 150*time.Millisecond)
	closeFloat(t, x.Peek(), 100)
	closeFloat(t, y.Peek(), 2.5)
}

// A timeline that rested at its end, and grows longer, goes on from where
// its playhead is rather than resting where the old one ended: frames
// something else asked for while it rested are not time it played.
func TestTimelinePlaysOnADefinitionThatGoesOn(t *testing.T) {
	var x *Memo[float32]
	tt, tl := timelineTester(TimelineOptions{}, func(tl *Timeline) {
		x = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
	})
	advance(tt, 400*time.Millisecond)
	closeFloat(t, x.Peek(), 100)
	resting(t, tt)
	var long *Memo[float32]
	tt.e.handle(func() { long = tl.Tween(linearTween(0, 100, 800*time.Millisecond), AtTime(0)) })
	if tl.done.Peek() {
		t.Fatal("a timeline that goes on is settled")
	}
	closeFloat(t, long.Peek(), 50)
	if !tt.FrameRequested() {
		t.Fatal("a timeline that goes on asks for no frames")
	}
	advance(tt, 200*time.Millisecond)
	closeFloat(t, long.Peek(), 75)
}

func TestTimelineGoesOnAfterFramesAtRest(t *testing.T) {
	var x *Memo[float32]
	tt, tl := timelineTester(TimelineOptions{}, func(tl *Timeline) {
		x = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
	})
	advance(tt, 400*time.Millisecond)
	closeFloat(t, x.Peek(), 100)
	tt.Advance(time.Second) // a frame something else asked for
	var long *Memo[float32]
	tt.e.handle(func() { long = tl.Tween(linearTween(0, 100, 800*time.Millisecond), AtTime(0)) })
	closeFloat(t, long.Peek(), 50)
	advance(tt, 200*time.Millisecond)
	closeFloat(t, long.Peek(), 75)
}

// A paused timeline asks for no frames: let go after a while with none,
// it plays on from where it was held, not by the time that went by.
func TestTimelinePausedTimeIsNotPlayedTime(t *testing.T) {
	var x *Memo[float32]
	tt, tl := timelineTester(TimelineOptions{}, func(tl *Timeline) {
		x = tl.Tween(linearTween(0, 100, time.Second))
	})
	advance(tt, 250*time.Millisecond)
	closeFloat(t, x.Peek(), 25)
	tl.Pause()
	tt.Frame()
	closeFloat(t, x.Peek(), 25)
	resting(t, tt)
	// Five seconds with no frames at all, as for a paused timeline in a
	// window that needs no drawing.
	tt.now = tt.now.Add(5 * time.Second)
	tt.h.clock = tt.now
	tl.Play()
	closeFloat(t, x.Peek(), 25)
	advance(tt, 100*time.Millisecond)
	closeFloat(t, x.Peek(), 35)
}

// A seek holds the playhead and asks for no frames: let go after a while
// with none, the timeline plays on from where it held.
func TestTimelineLetsASeekGoWhereItHeld(t *testing.T) {
	var x *Memo[float32]
	tt, tl := timelineTester(TimelineOptions{}, func(tl *Timeline) {
		x = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
	})
	tl.Seek(100 * time.Millisecond)
	tt.Frame()
	closeFloat(t, x.Peek(), 25)
	resting(t, tt)
	tt.now = tt.now.Add(5 * time.Second)
	tt.h.clock = tt.now
	tl.Play()
	closeFloat(t, x.Peek(), 25)
	advance(tt, 100*time.Millisecond)
	closeFloat(t, x.Peek(), 50)
}

// A part of the duration, or a time, sought as the timeline is made, is
// where it shows from its first frame, resting there.
func TestTimelineStartsWhereItIsAsked(t *testing.T) {
	var x *Memo[float32]
	tt, _ := timelineTester(TimelineOptions{Paused: true}, func(tl *Timeline) {
		x = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
		tl.SeekProgress(0.25)
	})
	closeFloat(t, x.Peek(), 25)
	resting(t, tt)

	tt, _ = timelineTester(TimelineOptions{Paused: true}, func(tl *Timeline) {
		x = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
		tl.Seek(100 * time.Millisecond)
	})
	closeFloat(t, x.Peek(), 25)
	resting(t, tt)
}

// A timeline playing backward from its start has played nothing to play
// back: it rests there, until it plays forward; sought to its end and
// reversed, it plays back from there.
func TestTimelineStartsReversedAtItsStart(t *testing.T) {
	var x *Memo[float32]
	tt, tl := timelineTester(TimelineOptions{Paused: true}, func(tl *Timeline) {
		x = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
		tl.Reverse()
	})
	closeFloat(t, x.Peek(), 0)
	resting(t, tt)
	tl.Play()
	advance(tt, 200*time.Millisecond)
	closeFloat(t, x.Peek(), 50)
	tl.Seek(tl.Duration())
	tl.Reverse()
	closeFloat(t, x.Peek(), 100)
	advance(tt, 100*time.Millisecond)
	closeFloat(t, x.Peek(), 75)
}

// Coming to rest again after a seek back into it is an arrival of its
// own.
func TestTimelineArrivesAgainAfterSeekingBack(t *testing.T) {
	arrivals := 0
	var x *Memo[float32]
	tt, tl := timelineTester(TimelineOptions{}, func(tl *Timeline) {
		x = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
		Watch(tl.Settled, func(done, was bool) {
			if done && !was {
				arrivals++
			}
		})
	})
	advance(tt, 400*time.Millisecond)
	closeFloat(t, x.Peek(), 100)
	if arrivals != 1 {
		t.Fatalf("%d arrivals at the end, want 1", arrivals)
	}
	tl.Seek(200 * time.Millisecond)
	tt.Frame()
	if Untrack(tl.Settled) {
		t.Fatal("settled while sought back")
	}
	tl.Play()
	advance(tt, 200*time.Millisecond)
	closeFloat(t, x.Peek(), 100)
	if arrivals != 2 {
		t.Fatalf("%d arrivals after coming to rest again, want 2", arrivals)
	}
}

// With less motion, a scrubber and a pause still move and hold the
// playhead: only the timeline playing on its own goes to rest at once.
func TestTimelineLessMotionKeepsDirectManipulation(t *testing.T) {
	var x *Memo[float32]
	var tl *Timeline
	tt := newTesterWith(nil, func() {
		Current().e.reduceMotion = true
		tl = NewTimeline(TimelineOptions{})
		x = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
	}, 100, 100)
	closeFloat(t, x.Peek(), 100)
	tl.Seek(100 * time.Millisecond)
	tt.Frame()
	closeFloat(t, x.Peek(), 25) // the scrubber moves it, even from where it rested
	tl.SeekProgress(0.5)
	tt.Frame()
	closeFloat(t, x.Peek(), 50)
	tl.Pause()
	tt.Advance(time.Second)
	closeFloat(t, x.Peek(), 50) // paused, it holds where the scrubber left it
	resting(t, tt)
	tl.Play()
	tt.Frame()
	closeFloat(t, x.Peek(), 100) // let go, it is at once where it comes to rest
	resting(t, tt)
}

// With less motion a timeline is at once where it would have come to
// rest: its start when it plays back to it, or alternates an even number
// of times, as keyframes are.
func TestTimelineLessMotionRestsWhereItWould(t *testing.T) {
	for _, tc := range []struct {
		name    string
		o       TimelineOptions
		reverse bool
		want    float32
	}{
		{"forward", TimelineOptions{}, false, 100},
		{"reversed", TimelineOptions{}, true, 0},
		{"alternating twice", TimelineOptions{Repeat: 1, Alternate: true}, false, 0},
		{"alternating three times", TimelineOptions{Repeat: 2, Alternate: true}, false, 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var x *Memo[float32]
			var tl *Timeline
			tt := NewTester(func() {
				tl = NewTimeline(tc.o)
				x = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
			}, 100, 100)
			tt.SetReduceMotion(true)
			if tc.reverse {
				tl.Reverse()
			}
			tt.Frame()
			closeFloat(t, x.Peek(), tc.want)
			closeFloat(t, Untrack(tl.Progress), tc.want/100)
			resting(t, tt)
		})
	}
}

// A timeline repeating for ever has nowhere to rest: with less motion it
// holds at its end, and once motion is asked for again it plays on from
// where it was, while one that ends stays at its end.
func TestTimelineRepeatingForeverPlaysAgainAfterLessMotion(t *testing.T) {
	var loop, once *Memo[float32]
	var tl *Timeline
	tt := NewTester(func() {
		tl = NewTimeline(TimelineOptions{Repeat: RepeatForever})
		loop = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
		once = NewTimeline(TimelineOptions{}).Tween(linearTween(0, 100, 400*time.Millisecond))
	}, 100, 100)
	advance(tt, 100*time.Millisecond)
	tt.SetReduceMotion(true)
	tt.Frame()
	closeFloat(t, loop.Peek(), 100)
	closeFloat(t, once.Peek(), 100)
	resting(t, tt)
	tt.SetReduceMotion(false)
	advance(tt, 100*time.Millisecond)
	if !tt.Animating() || tl.done.Peek() {
		t.Fatalf("with motion again, the timeline repeating for ever is at %v, animating %v", loop.Peek(), tt.Animating())
	}
	// Less motion held its playhead at 132 ms (its first frame and the
	// frame that held it ran too), and 100 ms went by since: at 232 ms it
	// is at 58, where from its start again it would be at 25.
	closeFloat(t, loop.Peek(), 58)
	closeFloat(t, once.Peek(), 100)
}

// A timeline repeating for ever that less motion holds stays where Pause
// or Reverse left it once motion is asked for again, and the window
// closes with one still held.
func TestHeldTimelineRepeatingForeverPausedOrReversed(t *testing.T) {
	for _, tc := range []struct {
		name string
		act  func(*Timeline)
		want float32
	}{
		{"paused", (*Timeline).Pause, 100},
		{"reversed", (*Timeline).Reverse, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var x *Memo[float32]
			var tl *Timeline
			tt := NewTester(func() {
				tl = NewTimeline(TimelineOptions{Repeat: RepeatForever})
				x = tl.Tween(linearTween(0, 100, 400*time.Millisecond))
			}, 100, 100)
			advance(tt, 100*time.Millisecond)
			tt.SetReduceMotion(true)
			tt.Frame()
			tc.act(tl)
			tt.Frame()
			closeFloat(t, x.Peek(), tc.want)
			tt.SetReduceMotion(false)
			advance(tt, 100*time.Millisecond)
			closeFloat(t, x.Peek(), tc.want)
			resting(t, tt)

			var held *Timeline
			tt.e.handle(func() {
				held = NewTimeline(TimelineOptions{Repeat: RepeatForever})
				held.Tween(linearTween(0, 100, 400*time.Millisecond))
			})
			tt.SetReduceMotion(true)
			tt.Frame()
			if !held.done.Peek() {
				t.Fatal("less motion did not hold the timeline")
			}
			tt.Close()
			if !held.loop.gone {
				t.Fatal("the window closed and left the held timeline's loop")
			}
		})
	}
}

// Two timelines made by the same code are each their own: playing one
// over leaves the other as it was.
func TestTimelinesOfTwoElements(t *testing.T) {
	var tls [2]*Timeline
	var v [2]*Memo[float32]
	tt := NewTester(func() {
		for i := range tls {
			tls[i] = NewTimeline(TimelineOptions{Paused: true})
			v[i] = tls[i].Tween(linearTween(0, 100, 400*time.Millisecond))
			Box().Style(style.Dynamic(func() style.Attr { return style.Of(style.Width(s(10+v[i].Get())), style.Height(s(10))) }))
		}
	}, 300, 100)
	tls[0].Play()
	tls[1].Play()
	advance(tt, 200*time.Millisecond)
	tls[0].Restart()
	advance(tt, 100*time.Millisecond)
	closeFloat(t, v[0].Peek(), 25)
	closeFloat(t, v[1].Peek(), 75)
}

// A control that plays the timeline over runs between frames: the frame
// after the click shows it played again, and it goes on asking for
// frames.
func TestTimelineAppliesOptionsInTheFrameTheyChange(t *testing.T) {
	var x *Memo[float32]
	tt, _ := timelineTester(TimelineOptions{}, func(tl *Timeline) {
		x = tl.Tween(linearTween(0, 100, time.Second))
		Button("Restart").OnClick(tl.Restart)
	})
	advance(tt, time.Second)
	closeFloat(t, x.Peek(), 100)
	resting(t, tt)
	if err := tt.Click("Restart"); err != nil {
		t.Fatal(err)
	}
	if x.Peek() > 5 {
		t.Fatalf("the frame after the click shows %v, not the timeline played again", x.Peek())
	}
	if !tt.FrameRequested() {
		t.Fatal("played again, the timeline asks for no frames")
	}
	at := x.Peek()
	advance(tt, 200*time.Millisecond)
	closeFloat(t, x.Peek(), at+20)
}
