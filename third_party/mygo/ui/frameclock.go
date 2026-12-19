package ui

import (
	"slices"
	"time"

	"github.com/egoist/mygo/internal/reactive"
)

// The window's frame clock, for what runs frame by frame: a FrameLoop
// runs a function in each frame while it runs, before the frame lays out
// and paints what the function changed. The animated values (animated.go)
// and timelines (timeline.go) move on it. A Draw that moves by itself
// needs none: it reads Painter.Now and asks for the next frame with
// Painter.RepaintNext.
//
// The engine reaches the loops through an interface (frameRunner), set
// by the first loop a window makes: apps that make none link none of it.

// Frame is what a FrameLoop's function is told of the frame it runs in.
type Frame struct {
	// Now is the frame's time, as Painter.Now and Context.Now tell it
	// while the frame is made.
	Now time.Time
	// Delta is how long since the loop last ran, or, in the first frame
	// after it started, since it started.
	Delta time.Duration
}

// FrameLoop runs a function in every frame of a window while it runs, as
// the display paces the frames: a simulation, a game's step, a value
// moved by hand. The window asks for frames only while a loop runs.
type FrameLoop struct {
	e       *engine
	fn      func(Frame) bool
	running bool
	gone    bool
	// last is when the loop last ran, or started.
	last time.Time
}

// OnFrame runs fn in every frame of the window from the next on, before
// the frame lays out and paints, for as long as fn returns true; Start
// runs it again. What fn changes, the frame shows: signals it sets wake
// their readers, which lay out and paint as any change does. It runs
// with the window's context current and its changes batched, as a
// handler does, and stops for good when the component, branch or row
// that made it goes, or, made outside one (in a handler), when the
// window closes:
//
//	stars := ui.NewSignal(0.0)
//	ui.OnFrame(func(f ui.Frame) bool {
//		stars.Update(func(a float64) float64 { return a + 30*f.Delta.Seconds() })
//		return true
//	})
//
// Frames come only while the window shows: one hidden asks for none,
// and the next frame's Delta then counts the time it was hidden. Tests
// step a Tester's clock with Advance.
func OnFrame(fn func(f Frame) bool) *FrameLoop {
	c := top
	if c == &outside {
		panic("ui.OnFrame called outside a window: call it while a view is made or while the window's handlers and effects run")
	}
	l := newFrameLoop(c.e, fn)
	reactive.OnCleanup(l.dispose)
	l.Start()
	return l
}

// newFrameLoop returns a loop of e running fn, which does not run until
// it starts.
func newFrameLoop(e *engine, fn func(Frame) bool) *FrameLoop {
	return &FrameLoop{e: e, fn: fn}
}

// Start runs the loop again from the next frame, unless it runs, the
// first frame's Delta counting from now. A loop whose component went
// does not start.
func (l *FrameLoop) Start() {
	if l.running || l.gone {
		return
	}
	e := l.e
	ls, _ := e.loops.(*frameLoops)
	if ls == nil {
		ls = &frameLoops{e: e}
		e.loops = ls
	}
	l.running, l.last = true, e.time()
	ls.list = append(ls.list, l)
	e.wake()
}

// Stop stops the loop, which runs no more until it starts again.
func (l *FrameLoop) Stop() {
	if !l.running {
		return
	}
	l.running = false
	if ls, _ := l.e.loops.(*frameLoops); ls != nil {
		if i := slices.Index(ls.list, l); i >= 0 {
			ls.list = slices.Delete(ls.list, i, i+1)
		}
	}
}

// Running reports whether the loop runs.
func (l *FrameLoop) Running() bool { return l.running }

// dispose stops the loop for good, as its component or its window goes:
// the loop, if the app keeps it, holds the window no more.
func (l *FrameLoop) dispose() {
	l.Stop()
	l.gone = true
	l.e = nil
}

// frameRunner runs a window's frame loops in its frames (frameLoops).
type frameRunner interface {
	// run runs the loops that run, at the frame's time now.
	run(now time.Time)
	// running reports whether a loop runs, for which frames are asked.
	running() bool
	// dispose stops the loops that run for good, as the window closes.
	dispose()
}

// frameLoops are the loops of a window that run, in the order they
// started.
type frameLoops struct {
	e       *engine
	list    []*FrameLoop
	scratch []*FrameLoop
}

func (ls *frameLoops) running() bool { return len(ls.list) > 0 }

func (ls *frameLoops) dispose() {
	for len(ls.list) > 0 {
		ls.list[len(ls.list)-1].dispose()
	}
	ls.scratch = nil
}

// run runs the loops in one batch: what they set wakes its readers once,
// before the frame lays out. A loop started by another runs from the next
// frame.
func (ls *frameLoops) run(now time.Time) {
	if len(ls.list) == 0 {
		return
	}
	ls.scratch = append(ls.scratch[:0], ls.list...)
	ls.e.handle(func() {
		for _, l := range ls.scratch {
			if !l.running {
				continue
			}
			d := max(now.Sub(l.last), 0)
			l.last = now
			if !l.fn(Frame{Now: now, Delta: d}) {
				l.Stop()
			}
		}
	})
	clear(ls.scratch)
}

// time returns the window's time: the frame's while one is made, else
// its clock's, as Context.Now does.
func (e *engine) time() time.Time {
	if e.inFrame && !e.now.IsZero() {
		return e.now
	}
	return e.clock()
}
