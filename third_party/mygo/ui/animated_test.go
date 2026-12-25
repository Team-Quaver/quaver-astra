package ui

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

func closeFloat(t *testing.T, got, want float32) {
	t.Helper()
	if math.Abs(float64(got-want)) > 1e-3 {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// animatedTester makes x with mk in a view of a box following it, and
// returns the Tester, at rest after its first frame.
func animatedTester(mk func() *Animated) (*Tester, *Animated) {
	var x *Animated
	tt := NewTester(func() {
		x = mk()
		Box().Style(style.Dynamic(func() style.Attr { return style.Of(style.Width(s(40)), style.Height(s(40)), style.X(x.Get())) }))
	}, 300, 100)
	return tt, x
}

// A value moves to a target set after a Delay, along its curve, settles
// there and asks for no frames once it does; a Watch of Settled goes on
// once it arrived.
func TestAnimatedDelaySettledAndArrived(t *testing.T) {
	var x *Animated
	arrivals := 0
	tt := NewTester(func() {
		x = NewAnimated(0, Animation{Duration: 100 * time.Millisecond, Ease: Linear, Delay: 50 * time.Millisecond})
		Watch(x.Settled, func(rest, was bool) {
			if rest && !was {
				arrivals++
			}
		})
	}, 100, 100)
	if !x.Settled() || arrivals != 1 {
		t.Fatalf("a new value: settled %v, %d arrivals", x.Peek(), arrivals)
	}
	arrivals = 0
	x.Set(10)
	if x.Peek() != 0 || x.Peek() == x.Target() || untrackedSettled(x) {
		t.Fatalf("delayed, the value is %v, target %v", x.Peek(), x.Target())
	}
	if !tt.FrameRequested() || !tt.Animating() {
		t.Fatal("a value set off asks for no frames")
	}
	advance(tt, 40*time.Millisecond)
	closeFloat(t, x.Peek(), 0)
	advance(tt, 60*time.Millisecond)
	closeFloat(t, x.Peek(), 5)
	advance(tt, 60*time.Millisecond)
	if x.Peek() != 10 || !untrackedSettled(x) || arrivals != 1 {
		t.Fatalf("over, the value is %v, settled %v, %d arrivals", x.Peek(), untrackedSettled(x), arrivals)
	}
	if tt.Animating() || tt.FrameRequested() {
		t.Fatal("a settled value asks for frames")
	}
}

func untrackedSettled(x *Animated) bool { return x.rest.Peek() }

// A spring set a new target on the way keeps its velocity, from where its
// path is at the time of the change, and comes to rest at the new target.
func TestAnimatedSpringRetargetKeepsVelocity(t *testing.T) {
	tt, x := animatedTester(func() *Animated { return NewAnimated(0, Smooth) })
	x.Set(100)
	advance(tt, 120*time.Millisecond)
	if x.Peek() <= 0 || x.Velocity() <= 0 {
		t.Fatalf("the spring did not go: %v at %v/s", x.Peek(), x.Velocity())
	}
	v := x.Velocity()
	x.Set(-50)
	if x.Velocity() != v {
		t.Fatalf("a new target took the velocity: %v, was %v", x.Velocity(), v)
	}
	at := x.Peek()
	tt.Frame()
	if x.Peek() < at {
		t.Fatal("a new target stopped the value dead")
	}
	tt.Advance(5 * time.Second)
	if x.Peek() != -50 || x.Velocity() != 0 || tt.Animating() || tt.FrameRequested() {
		t.Fatalf("at rest: %v at %v/s, animating %v", x.Peek(), x.Velocity(), tt.Animating())
	}
}

// A spring taking over from a curve keeps the curve's velocity.
func TestAnimatedSpringTakesOverACurve(t *testing.T) {
	tt, x := animatedTester(func() *Animated { return NewAnimated(0, Animation{Duration: time.Second, Ease: Linear}) })
	x.Set(100)
	advance(tt, 500*time.Millisecond)
	closeFloat(t, x.Peek(), 50)
	if math.Abs(float64(x.Velocity()-100)) > 0.5 {
		t.Fatalf("the curve goes at %v/s, want 100", x.Velocity())
	}
	x.Animate(0, Snappy)
	closeFloat(t, x.Peek(), 50)
	tt.Frame()
	if x.Peek() <= 50 {
		t.Fatalf("the spring dropped the curve's velocity: %v", x.Peek())
	}
}

// A spring given a velocity sets off at it, here away from its target,
// and comes back.
func TestAnimatedSpringTakesAVelocity(t *testing.T) {
	tt, x := animatedTester(func() *Animated { return NewAnimated(0, Smooth) })
	x.Animate(100, Animation{Spring: SpringOptions{Velocity: -2000}})
	if v := x.Velocity(); v != -2000 {
		t.Fatalf("the spring starts at %v/s", v)
	}
	tt.Frame()
	if x.Peek() >= 0 {
		t.Fatalf("thrown away from its target, the value is %v", x.Peek())
	}
	tt.Advance(time.Second)
	if x.Peek() <= 50 {
		t.Fatalf("the spring did not head back: %v", x.Peek())
	}
}

// The jumps of a drag give the value their velocity, which the spring
// taking over keeps: let go, the value flies on before it comes back.
func TestAnimatedJumpHandsItsVelocityOn(t *testing.T) {
	tt, x := animatedTester(func() *Animated { return NewAnimated(0, Smooth) })
	for i := range 5 {
		tt.Frame()
		x.Jump(float32(10 * (i + 1)))
	}
	if x.Peek() != 50 || math.Abs(float64(x.Velocity())-10/frameStep.Seconds()) > 1e-3 {
		t.Fatalf("dragged, the value is %v at %v/s", x.Peek(), x.Velocity())
	}
	if tt.Animating() {
		t.Fatal("a value moved by hand asks for frames")
	}
	x.Set(0)
	tt.Frame()
	if x.Peek() <= 50 {
		t.Fatalf("let go, the value stopped dead: %v", x.Peek())
	}
	tt.Advance(5 * time.Second)
	if x.Peek() != 0 || !untrackedSettled(x) {
		t.Fatalf("the value did not come back: %v", x.Peek())
	}
	// Let go where it rests, still going: the spring brings it back.
	tt.Frame()
	x.Jump(10)
	tt.Frame()
	x.Jump(0)
	x.Set(0)
	tt.Frame()
	if x.Peek() >= 0 {
		t.Fatalf("let go at its target going left, the value is %v", x.Peek())
	}
	// Jumps long before give nothing.
	tt.Advance(5 * time.Second)
	x.Jump(10)
	tt.Advance(time.Second)
	x.Set(0)
	tt.Frame()
	if x.Peek() >= 10 {
		t.Fatalf("let go a second after the last jump, the value is %v", x.Peek())
	}
}

// AnimateTo and Spring follow their targets; the first is where they
// start.
func TestAnimateToFollowsItsTarget(t *testing.T) {
	open := NewSignal(false)
	var x, y *Animated
	tt := NewTester(func() {
		target := func() float32 {
			if open.Get() {
				return 100
			}
			return 0
		}
		x = AnimateTo(target, Animation{Duration: 100 * time.Millisecond, Ease: Linear})
		y = Spring(target, SpringOptions{Bounce: 0.2})
	}, 100, 100)
	if x.Peek() != 0 || y.Peek() != 0 || tt.Animating() {
		t.Fatal("the values do not start at their targets")
	}
	open.Set(true)
	advance(tt, 50*time.Millisecond)
	closeFloat(t, x.Peek(), 50)
	if y.Peek() <= 0 || y.Peek() >= 100 {
		t.Fatalf("halfway, the spring is at %v", y.Peek())
	}
	tt.Advance(5 * time.Second)
	if x.Peek() != 100 || y.Peek() != 100 || tt.Animating() {
		t.Fatalf("at rest at %v and %v", x.Peek(), y.Peek())
	}
}

// Keyframes play along their eases; Play plays them again from where the
// value is, without a jump; an alternating sequence ends where it starts.
func TestKeyframeTimingRestartAndAlternate(t *testing.T) {
	frames := []Keyframe{{At: 0, Value: 0}, {At: 100 * time.Millisecond, Value: 10}, {At: 300 * time.Millisecond, Value: 30, Ease: EaseIn}}
	var x *Animated
	var tt *Tester
	tt = NewTester(func() { x = Keyframes(frames) }, 100, 100)
	// The first frame is 16 ms in.
	advance(tt, 84*time.Millisecond)
	closeFloat(t, x.Peek(), 10)
	advance(tt, 100*time.Millisecond)
	closeFloat(t, x.Peek(), 12.5)
	advance(tt, 50*time.Millisecond)
	// Played again, from the value on the old path now.
	x.Play(frames)
	closeFloat(t, x.Peek(), 18.4375)
	advance(tt, 400*time.Millisecond)
	closeFloat(t, x.Peek(), 30)
	if tt.Animating() || tt.FrameRequested() || !untrackedSettled(x) {
		t.Fatal("a sequence played out asks for frames")
	}
	s := sequence{frames: frames, options: KeyframeOptions{Repeat: 1, Alternate: true}, start: time.Unix(0, 0)}
	v, done := s.sample(s.start.Add(500 * time.Millisecond))
	closeFloat(t, v, 10)
	if done {
		t.Fatal("alternate finished early")
	}
	v, done = s.sample(s.start.Add(600 * time.Millisecond))
	closeFloat(t, v, 0)
	if !done {
		t.Fatal("alternate did not finish at its first value")
	}
}

// Less motion, as it is asked for, takes what moves to its target at
// once, a sequence repeating for ever to its end, and asks for no frames;
// asked for no more, the sequence repeating for ever plays again, from
// its first frame, and what came to rest stays.
func TestAnimatedReducedMidFlightAndInfiniteSequences(t *testing.T) {
	var spring, eased, keyed *Animated
	tt := NewTester(func() {
		spring = NewAnimated(0, Smooth)
		eased = NewAnimated(0, Animation{Duration: time.Second})
		keyed = Keyframes([]Keyframe{{Value: 0}, {At: time.Second, Value: 20}}, KeyframeOptions{Repeat: RepeatForever})
	}, 100, 100)
	spring.Set(100)
	eased.Set(100)
	tt.Advance(200 * time.Millisecond)
	if spring.Peek() == 100 || eased.Peek() == 100 || keyed.Peek() == 20 {
		t.Fatal("motion completed before less motion")
	}
	tt.SetPreferences(Preferences{ReduceMotion: true})
	tt.Frame()
	closeFloat(t, spring.Peek(), 100)
	closeFloat(t, eased.Peek(), 100)
	closeFloat(t, keyed.Peek(), 20)
	if tt.Animating() || tt.FrameRequested() {
		t.Fatal("less motion left a frame loop running")
	}
	spring.Set(0)
	if spring.Peek() != 0 || tt.Animating() {
		t.Fatal("with less motion, a value moved")
	}
	tt.SetPreferences(Preferences{})  // and a frame
	advance(tt, 234*time.Millisecond) // 250 ms since
	closeFloat(t, keyed.Peek(), 5)
	if !tt.Animating() || untrackedSettled(keyed) {
		t.Fatal("with motion again, the sequence repeating for ever does not play")
	}
	closeFloat(t, spring.Peek(), 0)
	closeFloat(t, eased.Peek(), 100)
	// Asked for less motion again, it rests again; Animate takes it over,
	// and motion asked for again replays nothing.
	tt.SetPreferences(Preferences{ReduceMotion: true})
	tt.Frame()
	closeFloat(t, keyed.Peek(), 20)
	keyed.Animate(10, Smooth)
	tt.SetPreferences(Preferences{})
	tt.Frame()
	closeFloat(t, keyed.Peek(), 10)
	resting(t, tt)
}

// A loop that less motion holds does not play again once motion is asked
// for if its branch went or Stop stopped it meanwhile, and the window
// closes with loops still held, one made in a handler, which belongs to
// no component, among them.
func TestHeldLoopsThatWentOrStopped(t *testing.T) {
	shown := NewSignal(true)
	var gone, stopped *Animated
	tt := NewTester(func() {
		Show(shown.Get, func() { gone = Loop(400*time.Millisecond, Linear) })
		stopped = Loop(400*time.Millisecond, Linear)
	}, 100, 100)
	advance(tt, 84*time.Millisecond)
	tt.SetReduceMotion(true)
	tt.Frame()
	closeFloat(t, gone.Peek(), 1)
	shown.Set(false)
	tt.Frame()
	stopped.Stop()
	tt.SetReduceMotion(false)
	advance(tt, 100*time.Millisecond)
	if gone.Peek() != 1 || !untrackedSettled(gone) || stopped.Peek() != 1 || !untrackedSettled(stopped) {
		t.Fatalf("with motion again, the loop whose branch went is at %v (settled %v), the stopped one at %v (settled %v)",
			gone.Peek(), untrackedSettled(gone), stopped.Peek(), untrackedSettled(stopped))
	}
	resting(t, tt)

	var held *Animated
	tt.e.handle(func() { held = Loop(400*time.Millisecond, Linear) })
	tt.SetReduceMotion(true)
	tt.Frame()
	closeFloat(t, held.Peek(), 1)
	tt.Close()
	if !held.loop.gone {
		t.Fatal("the window closed and left the held loop")
	}
}

// What says it moves nothing still animates with less motion: a fade, a
// pulse; what moves goes at once.
func TestAnimatedNonMotionAnimatesWithLessMotion(t *testing.T) {
	a := Animation{Duration: 100 * time.Millisecond, Ease: Linear}
	fadeA := a
	fadeA.NonMotion = true
	frames := []Keyframe{{Value: 0}, {At: 100 * time.Millisecond, Value: 1}}
	var move, fade, pulse, still *Animated
	tt := newTesterWith(nil, func() {
		Current().e.reduceMotion = true
		move = NewAnimated(0, a)
		fade = NewAnimated(0, fadeA)
		pulse = Keyframes(frames, KeyframeOptions{NonMotion: true})
		still = Keyframes(frames)
	}, 100, 100)
	closeFloat(t, still.Peek(), 1)
	if pulse.Peek() <= 0 || pulse.Peek() >= 1 {
		t.Fatalf("16 ms in, the pulse is at %v", pulse.Peek())
	}
	move.Set(1)
	fade.Set(1)
	closeFloat(t, move.Peek(), 1)
	advance(tt, 50*time.Millisecond)
	closeFloat(t, fade.Peek(), 0.5)
	if untrackedSettled(fade) || !tt.Animating() {
		t.Fatal("a fade with less motion does not play")
	}
	tt.Advance(time.Second)
	closeFloat(t, fade.Peek(), 1)
	closeFloat(t, pulse.Peek(), 1)
	if !untrackedSettled(fade) || tt.Animating() || tt.FrameRequested() {
		t.Fatal("the fade did not settle")
	}
}

func TestAnimatedRejectsInvalidParameters(t *testing.T) {
	for i, fn := range []func(){
		func() { Spring(func() float32 { return 0 }, SpringOptions{Mass: -1}) },
		func() { Keyframes([]Keyframe{{At: time.Second}, {At: 2 * time.Second}}) },
		func() { Keyframes([]Keyframe{{}, {At: time.Second}, {At: time.Second}}) },
		func() { NewAnimated(float32(math.NaN()), Smooth) },
		func() { NewAnimated(0, Animation{Duration: -time.Second}) },
		func() { NewAnimated(0, Smooth).Set(float32(math.Inf(1))) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%d: invalid motion accepted", i)
				}
			}()
			NewTester(fn, 100, 100)
		}()
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("an animated value made outside a window")
			}
		}()
		NewAnimated(0, Smooth)
	}()
}

// Loop goes from 0 to 1 every period, for as long as it lasts, and rests
// with less motion; Stop stops it.
func TestLoop(t *testing.T) {
	var x *Animated
	tt := NewTester(func() { x = Loop(400*time.Millisecond, Linear) }, 100, 100)
	advance(tt, 84*time.Millisecond) // 100 ms in
	closeFloat(t, x.Peek(), 0.25)
	advance(tt, 400*time.Millisecond)
	closeFloat(t, x.Peek(), 0.25)
	if !tt.Animating() {
		t.Fatal("a loop stopped")
	}
	x.Stop()
	tt.Frame()
	if tt.Animating() || tt.FrameRequested() || x.Peek() != 0.25 {
		t.Fatalf("stopped, the loop is at %v, animating %v", x.Peek(), tt.Animating())
	}
}

// DisableAnimations has no hold on a sequence repeating for ever, which
// has no target to go to: a loop made in its frame plays, and one playing
// plays on, while a sequence that ends goes to its end at once.
func TestLoopWithoutAnimations(t *testing.T) {
	var made, ends *Animated
	tt := NewTester(func() {
		Current().DisableAnimations()
		made = Loop(400*time.Millisecond, Linear)
		ends = Keyframes([]Keyframe{{Value: 0}, {At: 400 * time.Millisecond, Value: 1}})
	}, 100, 100)
	closeFloat(t, ends.Peek(), 1)
	advance(tt, 84*time.Millisecond) // 100 ms in
	closeFloat(t, made.Peek(), 0.25)
	if !tt.Animating() {
		t.Fatal("a loop made without animations does not play")
	}

	var c *Context
	var running *Animated
	tt = NewTester(func() {
		c = Current()
		running = Loop(400*time.Millisecond, Linear)
	}, 100, 100)
	advance(tt, 84*time.Millisecond) // 100 ms in
	c.Post(c.DisableAnimations)
	tt.Frame()
	advance(tt, 84*time.Millisecond) // 200 ms in
	closeFloat(t, running.Peek(), 0.5)
	if !tt.Animating() {
		t.Fatal("DisableAnimations stopped a loop")
	}
}

// What repeats for ever rests while the page it was made in is hidden, as
// a Router keeps the pages left: the window asks for no more frames. It
// goes on once the page shows, at where the time puts it. What ends plays
// to its end, hidden or not.
func TestRepeatsRestWhileHidden(t *testing.T) {
	r := NewRouter("/turning")
	var x, once *Animated
	var tl *Timeline
	tt := NewTester(func() {
		r.View(func(p *Route) {
			if !p.Match("/turning") {
				Text("Still")
				return
			}
			Box().Children(func() {
				x = Loop(400*time.Millisecond, Linear)
				tl = NewTimeline(TimelineOptions{Repeat: RepeatForever})
				tl.Tween(Tween{To: 1, Duration: 400 * time.Millisecond, Ease: Linear})
				once = NewAnimated(0, Animation{Duration: 2 * time.Second, Ease: Linear})
			})
		})
	}, 100, 100)
	advance(tt, 84*time.Millisecond) // 100 ms in
	closeFloat(t, x.Peek(), 0.25)
	from, at := tt.Now(), tl.Time()
	once.Set(1)
	r.Push("/still")
	tt.Advance(time.Second)
	if !tt.Animating() || once.Settled() {
		t.Fatal("an animation that ends did not go on in a hidden page")
	}
	tt.Advance(2 * time.Second)
	if !once.Settled() {
		t.Fatal("an animation that ends did not get there in a hidden page")
	}
	resting(t, tt)
	r.Back()
	tt.Advance(time.Second)
	if !tt.Animating() || !tt.FrameRequested() {
		t.Fatal("what repeats rests in the page shown again")
	}
	since := tt.Now().Sub(from)
	turns := func(d time.Duration) float32 {
		return float32((d % (400 * time.Millisecond)).Seconds() / 0.4)
	}
	closeFloat(t, x.Peek(), turns(100*time.Millisecond+since))
	closeFloat(t, float32(tl.Time().Seconds()/0.4), turns(at+since))

	// What Reduce Motion held plays again as it ends: in a hidden page it
	// rests still.
	tt.SetReduceMotion(true)
	tt.Advance(100 * time.Millisecond)
	r.Push("/still")
	tt.Advance(time.Second)
	tt.SetReduceMotion(false)
	tt.Advance(time.Second)
	resting(t, tt)
	r.Back()
	tt.Advance(100 * time.Millisecond)
	if !tt.Animating() || x.Settled() || tl.Settled() {
		t.Fatal("what Reduce Motion held does not play in the page shown again")
	}
}

// An animated value goes with its component: a branch shown no more
// stops its frames.
func TestAnimatedGoesWithItsComponent(t *testing.T) {
	shown := NewSignal(true)
	var x *Animated
	tt := NewTester(func() {
		Show(shown.Get, func() {
			x = Loop(time.Second, Linear)
			Box().Style(style.Dynamic(func() style.Attr { return style.Opacity(x.Get()) }))
		})
	}, 100, 100)
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("the loop does not run")
	}
	shown.Set(false)
	tt.Frame()
	if tt.Animating() || tt.FrameRequested() {
		t.Fatal("a loop whose branch went still runs")
	}
	x.Play([]Keyframe{{Value: 0}, {At: time.Second, Value: 1}})
	if tt.Animating() {
		t.Fatal("a value whose branch went plays again")
	}
}

// A frame of an animated value runs the bindings that read it, and only
// those: the pose of one box among many paints that box and its
// ancestors, lays out nothing and makes nothing; at rest the window asks
// for no frames.
func TestAnimatedBudget(t *testing.T) {
	var x *Animated
	tt := NewTester(func() {
		x = NewAnimated(0, Animation{Duration: 200 * time.Millisecond, Ease: Linear})
		Column().Children(func() {
			for range 200 {
				Text("row")
			}
		})
		Box().Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Position(style.Absolute), style.Width(s(20)), style.Height(s(20)), style.Background(style.RGB(255, 0, 0)), style.X(x.Get()))
		}))
	}, 300, 4000)
	x.Set(100)
	frames := 0
	for !untrackedSettled(x) {
		before := tt.Stats()
		tt.Frame()
		frames++
		d := diff(tt.Stats(), before)
		if d.Bindings != 1 || d.Made != 0 || d.Measured != 0 || d.Arranged != 0 || d.Shaped != 0 || d.Painted > 2 {
			t.Fatalf("frame %d: %d bindings, %d made, %d measured, %d arranged, %d shaped, %d painted", frames, d.Bindings, d.Made, d.Measured, d.Arranged, d.Shaped, d.Painted)
		}
		if frames > 20 {
			t.Fatal("the value never settled")
		}
	}
	if tt.Animating() || tt.FrameRequested() {
		t.Fatal("at rest, the window asks for frames")
	}
	before := tt.Stats()
	tt.Advance(time.Second)
	if d := diff(tt.Stats(), before); d.Bindings != 0 || d.Painted != 0 || d.Measured != 0 {
		t.Fatalf("at rest, a frame ran %d bindings and painted %d nodes: %+v", d.Bindings, d.Painted, d)
	}
	if len(tt.Untracked()) > 0 {
		t.Fatalf("untracked reads: %v", tt.Untracked())
	}
}

// A Draw reads an animated value as it paints, and follows it by an
// Effect that repaints it.
func TestAnimatedInADraw(t *testing.T) {
	var x *Animated
	var seen []float32
	tt := NewTester(func() {
		x = NewAnimated(0, Animation{Duration: 100 * time.Millisecond, Ease: Linear})
		el := Box().Style(style.Width(s(100)), style.Height(s(10))).Draw(func(p *Painter, r Rect) {
			seen = append(seen, x.Peek())
			p.Fill(Rect{X: r.X, Y: r.Y, W: x.Peek(), H: r.H}, style.RGB(0, 0, 255), 0)
		})
		Effect(func() { x.Get(); el.Repaint() })
	}, 100, 10)
	seen = nil
	x.Set(100)
	advance(tt, 50*time.Millisecond)
	if len(seen) == 0 || seen[len(seen)-1] != 50 {
		t.Fatalf("50 ms in, the drawing painted %v", seen)
	}
	tt.Advance(time.Second)
	// A frame each refresh, each painting once, the value on its way.
	if !slices.IsSorted(seen) || len(slices.Compact(slices.Clone(seen))) != len(seen) || seen[len(seen)-1] != 100 {
		t.Fatalf("the drawing painted %v", seen)
	}
	if px := tt.Image().RGBAAt(99, 5); px.B != 255 {
		t.Fatalf("at rest, the bar shows %v", px)
	}
}

func TestInterruptedKeyframesRepeatTheirRange(t *testing.T) {
	frames := []Keyframe{{Value: 0}, {At: 100 * time.Millisecond, Value: 100}}
	s := sequence{frames: frames, options: KeyframeOptions{Repeat: RepeatForever, Alternate: true}, start: time.Unix(0, 0), from: 50}
	at := func(d time.Duration) float32 { v, _ := s.sample(s.start.Add(d)); return v }
	closeFloat(t, at(0), 50)
	closeFloat(t, at(50*time.Millisecond), 75)
	// Back to the first frame's value, not to where it was interrupted.
	closeFloat(t, at(199*time.Millisecond), 1)
	closeFloat(t, at(250*time.Millisecond), 50)
	s = sequence{frames: frames, options: KeyframeOptions{Repeat: 1}, start: time.Unix(0, 0), from: 50}
	closeFloat(t, at(150*time.Millisecond), 50)
	if _, done := s.sample(s.start.Add(199 * time.Millisecond)); done {
		t.Fatal("Repeat 1 played once")
	}
	if v, done := s.sample(s.start.Add(200 * time.Millisecond)); !done || v != 100 {
		t.Fatalf("Repeat 1 played on: %v, %v", v, done)
	}
	s = sequence{frames: frames, start: time.Unix(0, 0)}
	if _, done := s.sample(s.start.Add(100 * time.Millisecond)); !done {
		t.Fatal("no Repeat played twice")
	}

	// A Delay holds the first value.
	var x *Animated
	tt := NewTester(func() { x = Keyframes(frames, KeyframeOptions{Delay: 50 * time.Millisecond}) }, 100, 100)
	closeFloat(t, x.Peek(), 0)
	advance(tt, 84*time.Millisecond) // 100 ms in
	closeFloat(t, x.Peek(), 50)
	advance(tt, 100*time.Millisecond)
	if x.Peek() != 100 || !untrackedSettled(x) {
		t.Fatalf("over, the sequence is at %v", x.Peek())
	}
}

func TestKeyframeRepeatDelay(t *testing.T) {
	frames := []Keyframe{{Value: 0}, {At: 100 * time.Millisecond, Value: 100}}
	s := sequence{frames: frames, options: KeyframeOptions{Repeat: 1, RepeatDelay: 50 * time.Millisecond}, start: time.Unix(0, 0)}
	at := func(d time.Duration) (float32, bool) { return s.sample(s.start.Add(d)) }
	if v, _ := at(120 * time.Millisecond); v != 100 {
		t.Errorf("between plays, it holds %v", v)
	}
	if v, _ := at(200 * time.Millisecond); v != 50 {
		t.Errorf("playing again, %v", v)
	}
	if v, done := at(250 * time.Millisecond); v != 100 || !done {
		t.Errorf("over, %v %v", v, done)
	}
}

func TestKeyframesHoldWhileDelayed(t *testing.T) {
	// An easing need not start at zero, as one that jumps at once: a
	// delayed sequence holds the value it starts from all the same.
	jump := func(float32) float32 { return 1 }
	s := sequence{frames: []Keyframe{{Value: 0}, {At: time.Second, Value: 100, Ease: jump}}, start: time.Unix(10, 0), from: 5}
	if v, done := s.sample(time.Unix(9, 0)); v != 5 || done {
		t.Fatalf("a delayed sequence showed %v, done %v; want 5, not done", v, done)
	}
}

func TestRubberbandAndProject(t *testing.T) {
	if v := Rubberband(50, 0, 100, 200); v != 50 {
		t.Errorf("within, %v", v)
	}
	over, under := Rubberband(150, 0, 100, 200), Rubberband(-50, 0, 100, 200)
	if over <= 100 || over >= 150 || over-100 != -under {
		t.Errorf("past either end, %v and %v", over, under)
	}
	if far := Rubberband(1e6, 0, 100, 200); far >= 300 {
		t.Errorf("however far it is dragged, it stays within its dimension: %v", far)
	}
	if v := Project(0, 1000); v < 498 || v > 500 {
		t.Errorf("a fling of 1000/s goes %v", v)
	}
}

// Textf follows an animated value as it does a signal.
func TestTextfFollowsAnAnimatedValue(t *testing.T) {
	var x *Animated
	tt := NewTester(func() {
		x = NewAnimated(0, Animation{Duration: 100 * time.Millisecond, Ease: Linear})
		Textf("%.0f%%", x)
	}, 100, 100)
	x.Set(100)
	advance(tt, 50*time.Millisecond)
	if !tt.HasText("50%") {
		t.Fatalf("halfway, the text is %v", tt.Texts())
	}
}
