package ui

import (
	"time"

	"github.com/egoist/mygo/internal/reactive"
)

// A Timeline plays several tweens along one playhead, so that motion that
// belongs together is written, controlled and tested together: a card
// arriving while its title fades in, rows following one another, a small
// bounce after the card lands. Its tweens are values that follow the
// playhead, which bindings and Draws read as an animated value's:
//
//	tl := ui.NewTimeline(ui.TimelineOptions{})
//	x := tl.Tween(ui.Tween{From: -200, To: 0, Duration: 400 * time.Millisecond})
//	fade := tl.Tween(ui.Tween{From: 0, To: 1, Duration: 300 * time.Millisecond},
//		ui.AfterPrevious(-150*time.Millisecond))
//	ui.Box().Style(s.Dynamic(func() s.Attr {
//		return s.Of(s.X(x.Get()), s.Opacity(fade.Get()))
//	}))
//
// A timeline plays from the frame after it is made (unless its options
// say Paused), on the window's frame clock: the window asks for frames
// only while it plays. Play, Pause, Reverse, Restart and Seek control it
// from handlers. It is used on the main thread, and stops for good when
// the component, branch or row making it goes.
//
// While the desktop asks for less motion (Preferences.ReduceMotion), a
// timeline that would play is at once where it would come to rest, unless
// its NonMotion says it moves nothing; Seek still puts its playhead, as a
// scrubber still moves. One that repeats for ever, with no end to come to
// rest at, holds at its end and plays on from where it was once the
// desktop asks no more.
type Timeline struct {
	e    *engine
	loop *FrameLoop
	o    TimelineOptions
	segs []tweenSeg
	// labels are the times Label marked.
	labels []timelineLabel
	// The tween placed last, which those after it are placed from.
	prevStart, prevEnd time.Duration
	// duration is the end of the last tween.
	duration time.Duration
	// raw is where the playhead is through its repeats, its Delay
	// included; reverse says it plays backward, paused that it holds.
	raw     time.Duration
	reverse bool
	paused  bool
	// over says that less motion put it at once where it rests: at its
	// start when atStart, else at its end.
	over, atStart bool
	// sought says that Seek put the playhead, which shows the end where
	// the next play starts, until it plays forward.
	sought bool
	// head is where the playhead is, within the duration, which the
	// tweens read; done says it rests at its end or start.
	head *Signal[time.Duration]
	done *Signal[bool]
}

// A Tween is a value going from From to To along Ease over Duration, which
// a Timeline places and plays. With no Ease it eases out (EaseOut), as an
// Animation does.
type Tween struct {
	From, To float32
	Duration time.Duration
	Ease     Easing
}

// TimelineOptions say how a timeline plays.
type TimelineOptions struct {
	// Repeat is how many more times the timeline plays after the first,
	// RepeatForever for as long as it lasts.
	Repeat int
	// Alternate plays every other time backward.
	Alternate bool
	// Delay holds the timeline at its first values for a while before it
	// plays, and RepeatDelay the values it got to between plays.
	Delay, RepeatDelay time.Duration
	// Paused makes the timeline at its start, holding until Play.
	Paused bool
	// NonMotion says that the timeline's tweens move nothing on screen,
	// as fades: it still plays while the desktop asks for less motion,
	// as Animation's NonMotion does. Give what moves a timeline of its
	// own, which goes to rest at once.
	NonMotion bool
}

// NewTimeline returns a timeline playing as o says, with no tweens yet:
// add them with Tween, placed one after another, before it first plays.
func NewTimeline(o TimelineOptions) *Timeline {
	if o.Repeat < RepeatForever || o.Delay < 0 || o.RepeatDelay < 0 {
		panic("ui: a Timeline's Repeat must be RepeatForever or nonnegative, and its delays nonnegative")
	}
	c := top
	if c == &outside {
		panic("ui.NewTimeline called outside a window: make timelines while a view is made or while the window's handlers and effects run")
	}
	t := &Timeline{e: c.e, o: o, paused: o.Paused, head: NewSignal(time.Duration(0)).OwnedWrite(), done: NewSignal(false).OwnedWrite()}
	t.loop = newRepeatLoop(c, t.step)
	t.loop.repeats = o.Repeat == RepeatForever
	reactive.OnCleanup(t.loop.dispose)
	t.cue()
	return t
}

// Tween adds tw to the timeline where at places it, following the tween
// before it at once with no placement, and returns its value, which
// follows the playhead: its From before its time, its To after it.
//
//	x := tl.Tween(ui.Tween{From: 0, To: 120, Duration: 300 * time.Millisecond})
//	y := tl.Tween(ui.Tween{From: 20, To: 0, Duration: 200 * time.Millisecond},
//		ui.AfterPrevious(-150*time.Millisecond))
func (t *Timeline) Tween(tw Tween, at ...TweenPlacement) *Memo[float32] {
	finiteMotion("tween", float64(tw.From), float64(tw.To))
	if tw.Duration < 0 {
		panic("ui: animation durations must not be negative")
	}
	start := t.place(at)
	seg := tweenSeg{start: start, dur: tw.Duration, from: tw.From, to: tw.To, ease: tw.Ease}
	t.segs = append(t.segs, seg)
	t.prevStart, t.prevEnd = start, start+tw.Duration
	if end := start + tw.Duration; end > t.duration {
		t.duration = end
		// A timeline that rested at its end plays on to the new one, or,
		// in less motion, rests there.
		if t.over || t.done.Peek() && !t.reverse && !t.paused {
			t.cue()
		}
	}
	return NewMemo(func() float32 { return seg.show(t.head.Get()) })
}

// Label marks a time of the timeline for a tween to start at with AtLabel.
// With no placement it marks where the tween before it ends.
//
//	tl.Label("rows", ui.AtTime(200*time.Millisecond))
//	tl.Tween(ui.Tween{...}, ui.AtLabel("rows", 40*time.Millisecond))
func (t *Timeline) Label(name string, at ...TweenPlacement) {
	t.labels = append(t.labels, timelineLabel{name: name, at: t.place(at)})
}

// Duration is how long the timeline plays once: the end of its last
// tween, without its delays and repeats.
func (t *Timeline) Duration() time.Duration { return t.duration }

// Time returns where the playhead is, from the timeline's start, and
// subscribes what reads it.
func (t *Timeline) Time() time.Duration { return t.head.Get() }

// Progress returns how far the playhead is along the timeline, from 0 to
// 1, and subscribes what reads it.
func (t *Timeline) Progress() float32 {
	h := t.head.Get()
	if t.duration <= 0 {
		if t.done.Get() && !t.atStart {
			return 1
		}
		return 0
	}
	return min(max(float32(h)/float32(t.duration), 0), 1)
}

// Settled reports whether the timeline rests: at its end with its repeats
// played out, or at its start after playing in reverse. It subscribes what
// reads it, so that a Watch of it goes on once the timeline arrived.
func (t *Timeline) Settled() bool { return t.done.Get() }

// Playing reports whether the playhead moves.
func (t *Timeline) Playing() bool { return t.loop.Running() }

// Play plays the timeline forward from where the playhead is, or from its
// start when it rests at its end.
func (t *Timeline) Play() {
	if end, ok := t.end(); t.done.Peek() && !t.reverse || ok && t.raw >= t.o.Delay+end {
		t.raw = 0
	}
	t.paused, t.reverse, t.over, t.sought = false, false, false, false
	t.cue()
}

// Restart plays the timeline from its start, Delay included.
func (t *Timeline) Restart() {
	t.raw, t.paused, t.reverse, t.over, t.sought = 0, false, false, false, false
	t.cue()
}

// Reverse plays the timeline backward from where the playhead is to its
// start, as a menu closes the way it opened; from its end when it is
// over, played in less motion.
func (t *Timeline) Reverse() {
	if t.over {
		t.raw = t.o.Delay + t.duration
		if end, ok := t.end(); ok {
			t.raw = t.o.Delay + end
		}
	}
	t.paused, t.reverse, t.over = false, true, false
	t.cue()
}

// Pause holds the playhead where it is, until Play or Reverse.
func (t *Timeline) Pause() {
	t.paused = true
	t.cue()
}

// Seek puts the playhead at d from the timeline's start, and holds it
// there, for a scrubber or a jump: Play or Reverse go on from there.
func (t *Timeline) Seek(d time.Duration) {
	t.raw, t.paused, t.over, t.sought = t.o.Delay+max(d, 0), true, false, true
	t.cue()
}

// SeekProgress puts the playhead at p of the timeline's duration, from 0
// to 1, as Seek does.
func (t *Timeline) SeekProgress(p float32) {
	t.Seek(time.Duration(float64(min(max(p, 0), 1)) * float64(t.duration)))
}

// step moves the playhead on by the frame's time, and reports whether it
// plays on.
func (t *Timeline) step(f Frame) bool {
	if t.reverse {
		// Back to where it starts playing, not into its Delay.
		t.raw = max(t.raw-f.Delta, min(t.raw, t.o.Delay))
	} else {
		t.raw += f.Delta
	}
	t.cue()
	return !t.done.Peek() && !t.paused
}

// cue puts the playhead where raw and the options say, and plays it on
// while it moves.
func (t *Timeline) cue() {
	if !t.paused && !t.o.NonMotion && t.e.reduceMotion {
		// Less motion: the timeline is at once where it would rest, at its
		// end, or at its start when it plays back to it or alternates an
		// even number of times.
		t.over = true
	}
	if t.over {
		t.atStart = t.reverse || t.o.Alternate && t.o.Repeat != RepeatForever && (t.o.Repeat+1)%2 == 0
		h := t.duration
		if t.atStart {
			h = 0
		}
		t.head.Set(h)
		t.done.Set(true)
		t.loop.Stop()
		if t.o.Repeat == RepeatForever && !t.atStart {
			// Playing for ever, it has no end to rest at: it plays on from
			// where it was once the desktop asks for less motion no more.
			t.loop.hold(func() {
				if t.over && !t.paused && !t.reverse {
					t.over = false
					t.cue()
				}
			})
		}
		return
	}
	t.atStart = false
	// Whether it played at all, before the end holds the playhead: a
	// timeline whose tweens take no time ends where it starts.
	played := t.raw > t.o.Delay
	// Nothing plays past the end, so that playing back goes on from it at
	// once.
	if end, ok := t.end(); ok {
		t.raw = min(t.raw, t.o.Delay+end)
	}
	t.raw = max(t.raw, 0)
	raw := t.raw - t.o.Delay
	h, _, done := playhead(raw, t.duration, t.o.Repeat, t.o.Alternate, t.o.RepeatDelay)
	if t.sought && raw == t.duration {
		h = t.duration
	}
	if t.duration <= 0 {
		// A timeline whose tweens take no time is over once it played.
		done = played
	}
	if t.reverse {
		done = raw <= 0
		t.atStart = done
	}
	t.head.Set(h)
	t.done.Set(done)
	if done || t.paused {
		t.loop.Stop()
	} else {
		t.loop.Start()
	}
}

// end returns how long the timeline plays with its repeats, false when it
// repeats for ever.
func (t *Timeline) end() (time.Duration, bool) {
	if t.o.Repeat == RepeatForever {
		return 0, false
	}
	plays := time.Duration(t.o.Repeat) + 1
	return plays*t.duration + (plays-1)*t.o.RepeatDelay, true
}

// place resolves where a tween or label starts, in at most one placement.
func (t *Timeline) place(at []TweenPlacement) time.Duration {
	if len(at) > 1 {
		panic("ui: a Timeline placement takes at most one TweenPlacement")
	}
	var p TweenPlacement
	if len(at) == 1 {
		p = at[0]
	}
	var pos time.Duration
	switch p.kind {
	case placeWith:
		pos = t.prevStart + p.at
	case placeAt:
		pos = p.at
	case placeLabel:
		pos = t.label(p.label) + p.at
	default:
		pos = t.prevEnd + p.at
	}
	// Nothing starts before the timeline does: an overlap larger than
	// what came before it starts at zero.
	return max(pos, 0)
}

// label returns where a label was marked.
func (t *Timeline) label(name string) time.Duration {
	for i := len(t.labels) - 1; i >= 0; i-- {
		if t.labels[i].name == name {
			return t.labels[i].at
		}
	}
	panic("ui: a Timeline has no label " + name)
}

// A TweenPlacement says where along the timeline a tween or a label starts:
// relative to the tween before it, at a label, or at a time, as GSAP's
// position parameter. With no placement, what comes next follows the
// tween before it at once, as AfterPrevious(0). Nothing starts before the
// timeline does: a placement before its start is at its start.
//
//	tl.Tween(ui.Tween{...}, ui.AfterPrevious(-150*time.Millisecond)) // overlaps it by 150ms
//	tl.Tween(ui.Tween{...}, ui.WithPrevious(100*time.Millisecond))
//	tl.Tween(ui.Tween{...}, ui.AtLabel("intro", 200*time.Millisecond))
//	tl.Tween(ui.Tween{...}, ui.AtTime(500*time.Millisecond))
type TweenPlacement struct {
	kind  placeKind
	at    time.Duration
	label string
}

// placeKind is what a TweenPlacement measures from.
type placeKind uint8

const (
	placeAfter placeKind = iota // after the one before it, which is nothing
	placeWith
	placeAt
	placeLabel
)

// AfterPrevious starts a tween offset after the tween before it ends, or
// with a negative offset that long before, to overlap it, as GSAP's "+="
// and "-=".
func AfterPrevious(offset time.Duration) TweenPlacement {
	return TweenPlacement{kind: placeAfter, at: offset}
}

// WithPrevious starts a tween offset after the tween before it starts, to
// move something along with it, as GSAP's "<".
func WithPrevious(offset time.Duration) TweenPlacement {
	return TweenPlacement{kind: placeWith, at: offset}
}

// AtTime starts a tween at time t of the timeline.
func AtTime(t time.Duration) TweenPlacement { return TweenPlacement{kind: placeAt, at: t} }

// AtLabel starts a tween offset after a Label of the timeline, as rows
// staggered from one label each start i times a step after it:
//
//	for i := range rows {
//		rows[i] = tl.Tween(ui.Tween{From: 0, To: 1, Duration: 200 * time.Millisecond},
//			ui.AtLabel("rows", time.Duration(i)*40*time.Millisecond))
//	}
func AtLabel(name string, offset time.Duration) TweenPlacement {
	return TweenPlacement{kind: placeLabel, label: name, at: offset}
}

// tweenSeg is one tween as the timeline placed it.
type tweenSeg struct {
	start, dur time.Duration
	from, to   float32
	ease       Easing
}

// show returns the value of s with the playhead at now: 0 to 1 of its
// time along its Ease, between its From and its To.
func (s tweenSeg) show(now time.Duration) float32 {
	if s.dur <= 0 {
		// A tween that takes no time is where it ends as soon as its time
		// comes.
		if now >= s.start {
			return s.to
		}
		return s.from
	}
	if now <= s.start {
		return s.from
	}
	if now >= s.start+s.dur {
		return s.to
	}
	ease := s.ease
	if ease == nil {
		ease = EaseOut
	}
	return lerp(s.from, s.to, ease(float32(now-s.start)/float32(s.dur)))
}

// timelineLabel is a label marked on a timeline.
type timelineLabel struct {
	name string
	at   time.Duration
}
