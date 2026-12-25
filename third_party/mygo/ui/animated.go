package ui

import (
	"fmt"
	"slices"
	"time"

	"github.com/egoist/mygo/internal/reactive"
)

// Animated values: numbers that move to their targets frame by frame, on
// the window's frame clock (frameclock.go), and that bindings and Draws
// read as they move, as they read a signal. A Transition animates what an
// element shows below the view, running no binding; an animated value is
// for what a style cannot say, as a value a Draw paints with, a number a
// text shows, or a pose a drag hands on to a spring. Each frame it moves
// runs the bindings that read it, and only those. Bound to an element's
// Pose or Opacity (live.go), it moves the element at paint, running no
// binding and making no style.

// Animated is a number that moves to the targets it is given along a
// curve or with a spring, or plays a sequence of keyframes, as the
// window's frames go: Get reads it, and what reads it follows it frame by
// frame while it moves. The window asks for frames only while one moves.
// An element moved or faded by it takes it as its Pose or Opacity, which
// it follows at paint without a binding, rather than through an
// attribute's binding, which builds and compares a whole style each frame:
//
//	x := ui.NewAnimated(0, ui.Snappy)
//	ui.Box().Style(card).Style(ui.LivePose(ui.AnimatedPose{X: x}))
//	ui.Button("Move").OnClick(func() { x.Set(200) })
//
// It is used on the main thread, as in handlers and effects. While the
// desktop asks for less motion (Preferences.ReduceMotion) it goes to its
// targets at once, and a sequence ends at its last value, unless the
// Animation's or the KeyframeOptions' NonMotion says it moves nothing, as
// an opacity: a sequence that repeats for ever rests at its last value
// while the desktop asks, and plays again from its first frame once it
// asks no more. Context.DisableAnimations takes it to its targets at
// once too, but a sequence that repeats for ever, having none, plays on.
type Animated struct {
	e    *engine
	loop *FrameLoop
	val  *Signal[float32]
	rest *Signal[bool]
	// a is the Animation Set uses, cur the one the value moves with.
	a, cur Animation
	tr     track
	// seq is the sequence of keyframes it plays (Play), nil for none.
	seq *sequence
	// jumped tells that Jump set the value last, at tr.at, and that its
	// velocity is the jumps'.
	jumped bool
	// refs are the parts of elements' paint-time values it sets
	// (Element.Pose, Element.Opacity), which painted tells as it
	// changes: nil until it paints one, in apps without, which do not
	// link that code (live.go).
	refs    []liveRef
	painted func(v float32)
}

// NewAnimated returns a value at v, at rest, which Set moves to new
// targets as a says. It belongs to the window whose view, handler or
// effect makes it, and stops for good when the component, branch or row
// making it goes.
func NewAnimated(v float32, a Animation) *Animated {
	finiteMotion("animation", float64(v))
	checkAnimation(a)
	c := top
	if c == &outside {
		panic("ui.NewAnimated called outside a window: make animated values while a view is made or while the window's handlers and effects run")
	}
	x := &Animated{e: c.e, a: a, cur: a, val: NewSignal(v).OwnedWrite(), rest: NewSignal(true).OwnedWrite()}
	x.tr.jump([]float64{float64(v)}, c.e.time())
	x.loop = newRepeatLoop(c, x.step)
	reactive.OnCleanup(x.loop.dispose)
	return x
}

// AnimateTo returns a value that follows target as a says: it starts at
// target's value and heads for each new one, a spring keeping its
// velocity when the target changes on the way, even that of a curve.
// target is followed as a binding follows what it reads:
//
//	open := ui.NewSignal(false)
//	height := ui.AnimateTo(func() float32 {
//		if open.Get() {
//			return 240
//		}
//		return 0
//	}, ui.Smooth)
func AnimateTo(target func() float32, a Animation) *Animated {
	x := NewAnimated(Untrack(target), a)
	Watch(target, func(v, _ float32) { x.Animate(v, a) })
	return x
}

// Spring returns a value following target with a spring, as AnimateTo
// does with Animation{Spring: options}: Smooth's spring without options.
func Spring(target func() float32, options ...SpringOptions) *Animated {
	if len(options) > 1 {
		panic("ui: Spring takes at most one SpringOptions")
	}
	var o SpringOptions
	if len(options) > 0 {
		o = options[0]
	}
	return AnimateTo(target, Animation{Spring: o})
}

// Keyframes returns a value playing frames as options say, from the
// first frame's value, and holding the last once done; Play plays it
// again, or other frames.
//
//	pulse := ui.Keyframes([]ui.Keyframe{
//		{At: 0, Value: 1},
//		{At: 150 * time.Millisecond, Value: 1.2, Ease: ui.EaseOut},
//		{At: 400 * time.Millisecond, Value: 1, Ease: ui.EaseInOut},
//	})
func Keyframes(frames []Keyframe, options ...KeyframeOptions) *Animated {
	checkKeyframes(frames, options)
	x := NewAnimated(frames[0].Value, Animation{})
	x.Play(frames, options...)
	return x
}

// Loop returns the progress of an animation that starts over every
// period, from 0 to 1 along ease, for as long as its component lasts: a
// spinner turns with Loop(time.Second, ui.Linear) times 360 degrees, and
// a placeholder pulses with an opacity of 0.5 + 0.5 times Loop(d,
// ui.Bounce(ui.EaseInOut)). It rests at 1 while the desktop asks for less
// motion, and starts over once it asks no more; DisableAnimations does
// not stop it, and Stop stops it where it is.
func Loop(period time.Duration, ease Easing) *Animated {
	if ease == nil {
		ease = Linear
	}
	return Keyframes([]Keyframe{{Value: 0}, {At: max(period, time.Millisecond), Value: 1, Ease: ease}},
		KeyframeOptions{Repeat: RepeatForever})
}

// checkAnimation panics for an Animation that cannot move a value.
func checkAnimation(a Animation) {
	if a.Duration < 0 || a.Delay < 0 {
		panic("ui: animation durations must not be negative")
	}
	if a.Duration == 0 {
		a.Spring.physics() // panics now for invalid options
	}
}

// Get returns the value as it is in this frame, and subscribes what is
// being bound or computed, which then follows it as it moves.
func (x *Animated) Get() float32 { return x.val.Get() }

// Peek returns the value without subscribing.
func (x *Animated) Peek() float32 { return x.val.Peek() }

// Any returns the value as Get does, for Textf.
func (x *Animated) Any() any { return x.val.Get() }

// Format formats the value, read as Get reads it, so that Textf follows
// it.
func (x *Animated) Format(f fmt.State, verb rune) { x.val.Format(f, verb) }

// Settled reports whether the value rests at its target, or at the end of
// its keyframes, and subscribes what reads it: a Watch of it goes on
// once the value arrived, as by removing what faded out.
func (x *Animated) Settled() bool { return x.rest.Get() }

// Target returns where the value is headed: its target, or the last
// value of the keyframes it plays.
func (x *Animated) Target() float32 {
	if x.seq != nil {
		return x.seq.final()
	}
	return float32(x.tr.goal()[0])
}

// Velocity returns how fast the value goes, in its units per second, as
// of the last frame it moved in or the last Jump: zero at rest.
func (x *Animated) Velocity() float32 {
	if x.seq != nil || !x.tr.moving && !x.tr.pending && !x.jumped {
		return 0
	}
	return float32(x.tr.velocity[0])
}

// Set heads the value for target with its Animation.
func (x *Animated) Set(target float32) { x.Animate(target, x.a) }

// Animate heads the value for target as a says, from where it is: a new
// target on the way, or a new kind of Animation, takes over, and a
// spring keeps the velocity the value has, even a curve's or the jumps'
// (Jump), unless a's spring gives one (SpringOptions.Velocity).
func (x *Animated) Animate(target float32, a Animation) {
	finiteMotion("animation", float64(target))
	checkAnimation(a)
	e := x.e
	now := e.time()
	x.seq = nil
	if e.reduceMotion && !a.NonMotion || e.instant {
		// Less motion, or no animations (DisableAnimations): at once.
		x.settle(target, now)
		return
	}
	tr := &x.tr
	if x.jumped {
		// What the jumps gave hands on to the spring for a moment.
		if now.Sub(tr.at) > maxJumpGap {
			tr.velocity[0] = 0
		}
		tr.at = now
		x.jumped = false
	}
	to := [1]float64{float64(target)}
	moving := tr.to(to[:], a, now)
	if a.Duration == 0 && a.Spring.Velocity != 0 && (tr.moving || tr.pending) {
		tr.velocity[0] = float64(a.Spring.Velocity)
	}
	if !moving && tr.velocity[0] != 0 && a.Duration == 0 && a.Delay == 0 {
		// At its target, but going, as a card let go where it rests: the
		// spring brings it back.
		tr.target, tr.moving, tr.curve = tr.value, true, false
		tr.m, tr.k, tr.c, tr.eps = a.Spring.physics()
		moving = true
	}
	x.cur = a
	x.set(float32(tr.value[0]))
	x.moving(moving)
}

// Jump sets the value at once, as a drag moves it under the pointer. The
// value's velocity follows the jumps, so that an animation taking over
// from the last within a tenth of a second (Animate) keeps going the way
// they went: a thrown card flies on.
func (x *Animated) Jump(v float32) {
	finiteMotion("animation", float64(v))
	now := x.e.time()
	tr := &x.tr
	vel := 0.0
	if dt := now.Sub(tr.at).Seconds(); x.jumped && dt > 0 && dt <= maxJumpGap.Seconds() {
		vel = (float64(v) - tr.value[0]) / dt
	} else if x.jumped && dt <= 0 {
		vel = tr.velocity[0]
	}
	x.seq = nil
	tr.jump([]float64{float64(v)}, now)
	tr.velocity[0] = vel
	x.jumped = true
	x.set(v)
	x.moving(false)
}

// set sets the value to v, and the elements painting with it.
func (x *Animated) set(v float32) {
	x.val.Set(v)
	if x.painted != nil {
		x.painted(v)
	}
}

// maxJumpGap is how long the velocity of Jump's moves lasts.
const maxJumpGap = 100 * time.Millisecond

// Stop stops the value where it is.
func (x *Animated) Stop() { x.settle(x.val.Peek(), x.e.time()) }

// Play plays frames from where the value is, as options say, holding the
// last frame's value once done: the first time through, the first
// segment starts from the value shown, so that interrupting a sequence
// does not jump. It replaces what the value was doing.
func (x *Animated) Play(frames []Keyframe, options ...KeyframeOptions) {
	checkKeyframes(frames, options)
	var o KeyframeOptions
	if len(options) > 0 {
		o = options[0]
	}
	now := x.e.time()
	s := &sequence{frames: slices.Clone(frames), options: o, start: now.Add(o.Delay), from: x.val.Peek()}
	if x.e.reduceMotion && !o.NonMotion && s.forever() {
		x.hold(s, now)
		return
	}
	if x.e.reduceMotion && !o.NonMotion || x.e.instant && !s.forever() {
		x.settle(s.final(), now)
		return
	}
	x.jumped = false
	x.seq = s
	x.moving(true)
}

// hold rests the value at the last value of s, a sequence repeating for
// ever, while the desktop asks for less motion, and plays s again from its
// first frame once it asks no more, unless something else took the value
// over meanwhile.
func (x *Animated) hold(s *sequence, now time.Time) {
	x.settle(s.final(), now)
	x.seq = s
	x.loop.hold(func() {
		if x.seq != s {
			return
		}
		x.seq = &sequence{frames: s.frames, options: s.options, start: x.e.time().Add(s.options.Delay), from: s.frames[0].Value}
		x.moving(true)
	})
}

// settle sets the value at v, at rest.
func (x *Animated) settle(v float32, now time.Time) {
	x.seq, x.jumped = nil, false
	x.tr.jump([]float64{float64(v)}, now)
	x.set(v)
	x.moving(false)
}

// moving starts or stops the value's frames.
func (x *Animated) moving(on bool) {
	x.rest.Set(!on)
	x.loop.repeats = x.seq != nil && x.seq.options.Repeat == RepeatForever
	if on {
		x.loop.Start()
	} else {
		x.loop.Stop()
	}
}

// step moves the value to the frame's time, and reports whether it moves
// on.
func (x *Animated) step(f Frame) bool {
	reduce, instant := x.e.reduceMotion, x.e.instant
	if s := x.seq; s != nil {
		if reduce && !s.options.NonMotion && s.forever() {
			x.hold(s, f.Now)
			return false
		}
		v, done := s.sample(f.Now)
		// A sequence repeating for ever has no end to go to at once: it
		// plays on through DisableAnimations.
		if reduce && !s.options.NonMotion || instant && !s.forever() {
			v, done = s.final(), true
		}
		if done {
			x.settle(v, f.Now)
			return false
		}
		x.set(v)
		return true
	}
	tr := &x.tr
	tr.advance(f.Now)
	if reduce && !x.cur.NonMotion || instant {
		x.settle(float32(tr.goal()[0]), f.Now)
		return false
	}
	x.set(float32(tr.value[0]))
	if !tr.moving && !tr.pending {
		x.rest.Set(true)
		return false
	}
	return true
}

// Rubberband returns value held within lo and hi as iOS holds content
// dragged past its edges: beyond them, it goes less and less far, as on a
// rubber band, the less the larger dimension is (the size of what is
// dragged, along the drag).
func Rubberband(value, lo, hi, dimension float32) float32 {
	band := func(over float32) float32 {
		if dimension <= 0 {
			return 0
		}
		const c = 0.55
		return (1 - 1/(over*c/dimension+1)) * dimension
	}
	switch {
	case value < lo:
		return lo - band(lo-value)
	case value > hi:
		return hi + band(value-hi)
	}
	return value
}

// Project returns where a value going at velocity, in its units per
// second, comes to rest as iOS's scroll views slow down (their normal
// deceleration rate): where a fling would carry it, to choose the target
// a spring takes it to (SpringOptions.Velocity).
func Project(value, velocity float32) float32 {
	const rate = 0.998 // kept of the velocity each millisecond
	return value + velocity/1000*rate/(1-rate)
}

// Keyframe is a value at At since a sequence starts. The first At must be
// zero, and those after strictly increase. Ease is the curve of the
// segment arriving at this frame, Linear when nil.
type Keyframe struct {
	At    time.Duration
	Value float32
	Ease  Easing
}

// RepeatForever repeats a sequence of Keyframes, or a Timeline, for as
// long as it lasts (KeyframeOptions.Repeat, TimelineOptions.Repeat). While
// the element it was made in is hidden, as a page a Router keeps, it holds
// still, asking for no frames, and goes on from where the time puts it as
// the element shows again.
const RepeatForever = -1

// KeyframeOptions say how a sequence of keyframes plays.
type KeyframeOptions struct {
	// Repeat is how many more times the sequence plays after the first,
	// as Motion's repeat: RepeatForever for ever. Alternate plays every
	// other time backward.
	Repeat    int
	Alternate bool
	// Delay is how long the sequence holds its first value before it
	// plays, and RepeatDelay how long it holds where it got to before it
	// plays again.
	Delay, RepeatDelay time.Duration
	// NonMotion says that the sequence moves nothing on screen, as a
	// pulsing opacity: it still plays while the desktop asks for less
	// motion, as Animation's NonMotion does.
	NonMotion bool
}

// checkKeyframes panics for frames or options a sequence cannot play.
func checkKeyframes(frames []Keyframe, options []KeyframeOptions) {
	if len(frames) < 2 || frames[0].At != 0 {
		panic("ui: Keyframes needs at least two frames starting at zero")
	}
	for i, f := range frames {
		finiteMotion("keyframe", float64(f.Value))
		if i > 0 && f.At <= frames[i-1].At {
			panic("ui: keyframe times must strictly increase")
		}
	}
	if len(options) > 1 {
		panic("ui: Keyframes takes at most one KeyframeOptions")
	}
	if len(options) == 1 {
		if o := options[0]; o.Repeat < RepeatForever || o.Delay < 0 || o.RepeatDelay < 0 {
			panic("ui: keyframe Repeat must be RepeatForever or nonnegative, and its delays nonnegative")
		}
	}
}

// playhead folds how long an animation has played into the time it shows:
// where it is within its duration, repeating and alternating as asked, and
// whether it came to rest at its end. iteration is which time through it
// is, for what starts from a value of its own the first time. A duration of
// zero plays on, for an animation whose duration is not known yet.
func playhead(raw, d time.Duration, repeat int, alternate bool, repeatDelay time.Duration) (time.Duration, int64, bool) {
	if raw <= 0 {
		return 0, 0, false
	}
	if d <= 0 {
		return raw, 0, false
	}
	plays := int64(repeat) + 1 // zero when it plays for ever
	period := max(d+repeatDelay, d)
	iteration, rest := int64(raw/period), raw%period
	if repeat != RepeatForever && (iteration >= plays || iteration == plays-1 && rest >= d) {
		if alternate && plays%2 == 0 {
			return 0, iteration, true // it came back to where it started
		}
		return d, iteration, true
	}
	at := min(rest, d)
	if alternate && iteration%2 == 1 {
		at = d - at
	}
	return at, iteration, false
}

// sequence is a sequence of keyframes an Animated plays.
type sequence struct {
	frames  []Keyframe
	options KeyframeOptions
	start   time.Time
	// from is the first value the first time through, which interrupting
	// a sequence starts from.
	from float32
}

// forever reports whether the sequence repeats for ever.
func (s *sequence) forever() bool { return s.options.Repeat == RepeatForever }

func (s *sequence) final() float32 {
	plays := int64(s.options.Repeat) + 1
	if s.options.Alternate && s.options.Repeat != RepeatForever && plays%2 == 0 {
		return s.frames[0].Value
	}
	return s.frames[len(s.frames)-1].Value
}

// sample returns the value at now, and whether the sequence is over.
func (s *sequence) sample(now time.Time) (float32, bool) {
	elapsed := now.Sub(s.start)
	if elapsed < 0 {
		return s.from, false // delayed
	}
	d := s.frames[len(s.frames)-1].At
	at, iteration, done := playhead(elapsed, d, s.options.Repeat, s.options.Alternate, s.options.RepeatDelay)
	if done {
		return s.final(), true
	}
	for i := 1; i < len(s.frames); i++ {
		b := s.frames[i]
		if at > b.At {
			continue
		}
		a := s.frames[i-1]
		if i == 1 && iteration == 0 {
			a.Value = s.from
		}
		t := float32(at-a.At) / float32(b.At-a.At)
		ease := b.Ease
		if ease == nil {
			ease = Linear
		}
		return lerp(a.Value, b.Value, ease(t)), false
	}
	return s.final(), false
}

func lerp(a, b, t float32) float32 { return a + (b-a)*t }
