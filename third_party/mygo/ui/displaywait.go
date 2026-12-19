package ui

import (
	"time"

	"github.com/egoist/mygo/internal/pacing"
	"github.com/egoist/mygo/internal/platform"
)

// A window's frames that follow each other come at the display's
// refreshes, marked Paced (platform.PacedSurface). The main thread never
// waits for the display: a paced frame the GPU renderer cannot draw at
// once, as no drawable is free (Metal's) or the swap chain has no room
// (Direct3D's), or one drawn in memory before the display showed the last
// on a surface that shows such frames at once (Windows'), waits, drawn
// once it can (FrameNow) with the input that came meanwhile, at the time
// the display asked for it, so that what moves keeps its pace.

// displayWaiter is a GPU renderer that waits for the display off the main
// thread: a frame following the last one draws once the display can take
// it (Direct3D's), or once the last, built while the display could not,
// was drawn (Metal's). refreshWaiter is one for frames drawn in memory.
type displayWaiter interface {
	// Ready reports whether a frame can draw at once; otherwise wake runs,
	// on any goroutine, once it can.
	Ready(wake func()) bool
}

// displayWait is what a window's paced frames wait on (windowHost.wait):
// nil until a frame waits.
type displayWait struct {
	// waiting tells that a paced frame waits for on, the GPU renderer or
	// the refresh, to be able to draw it; ready draws it then, at the
	// time the display asked for it (at), through wake.
	waiting bool
	on      displayWaiter
	at      time.Time
	wake    func()
	ready   func()
	// refresh paces the frames drawn in memory on a surface that shows
	// them at once (platform.RefreshSurface); nil until one is.
	refresh *refreshWaiter
}

// refreshWaiter holds the frames drawn in memory on a surface that shows
// them at once, as Windows' GDI does, to the display's refreshes: after
// each, a goroutine waits for the next refresh
// (platform.RefreshSurface.AwaitRefresh), and paced frames that come
// meanwhile, as an animation's, wait for it (windowHost.waitDisplay).
// Otherwise they follow each other as fast as the main thread draws them,
// thousands a second. The wait lasts at least half a refresh, in case the
// surface's returns at once, and at most two, so that a refresh missed
// never stops an animation.
type refreshWaiter struct {
	surface platform.RefreshSurface
	post    func(func())
	period  time.Duration
	// waiting tells that a goroutine waits for the refresh; wake is what
	// Ready was given meanwhile.
	waiting bool
	wake    func()
	// flush closes once the surface's wait under way returns, one that
	// outlasted its bounds included, which the next wait takes up rather
	// than start another; only the waiting goroutine reaches it.
	flush chan struct{}
}

func (r *refreshWaiter) Ready(wake func()) bool {
	if !r.waiting {
		return true
	}
	r.wake = wake
	return false
}

// presented has the next paced frame wait for the display's next refresh.
func (r *refreshWaiter) presented() {
	if r.waiting {
		return
	}
	r.waiting = true
	go r.await(r.surface, r.period)
}

// await waits for the display's next refresh, within its bounds, and has
// the main thread tell Ready's caller.
func (r *refreshWaiter) await(s platform.RefreshSurface, period time.Duration) {
	start := time.Now()
	if r.flush == nil {
		done := make(chan struct{})
		r.flush = done
		go func() {
			s.AwaitRefresh()
			close(done)
		}()
	}
	t := time.NewTimer(2 * period)
	select {
	case <-r.flush:
		r.flush = nil
	case <-t.C:
	}
	t.Stop()
	if d := period/2 - time.Since(start); d > 0 {
		time.Sleep(d)
	}
	r.post(r.refreshed)
}

// refreshed runs on the main thread once the refresh came.
func (r *refreshWaiter) refreshed() {
	r.waiting = false
	if w := r.wake; w != nil {
		r.wake = nil
		w()
	}
}

// waiter returns what paced frames wait for: the GPU renderer, or the
// display's refresh after a frame drawn in memory; nil for nothing.
func (h *windowHost) waiter() displayWaiter {
	if h.gpu != nil {
		w, _ := h.gpu.(displayWaiter)
		return w
	}
	if h.wait != nil && h.wait.refresh != nil {
		return h.wait.refresh
	}
	return nil
}

// waitDisplay reports whether a frame paced by the display, asked for at,
// waits for the GPU renderer to be able to draw it, or for the display's
// refresh after a frame drawn in memory (waiter): rather than wait on
// the main thread, as for a drawable the display holds most of a refresh,
// the frame draws once it can, built with the input that came meanwhile,
// at the time it was asked for, so that what moves keeps its pace.
func (h *windowHost) waitDisplay(at time.Time) bool {
	w := h.waiter()
	if _, paced := h.conn.Surface.(platform.PacedSurface); w == nil || !paced || h.conn.Post == nil {
		return false
	}
	d := h.wait
	if d == nil {
		d = &displayWait{}
		h.wait = d
	}
	if d.waiting && d.on == w {
		// Refreshes passing meanwhile ask for the same frame.
		return true
	}
	if d.wake == nil {
		d.ready = func() {
			if !d.waiting || h.detached {
				return
			}
			d.waiting, d.on = false, nil
			if p, ok := h.conn.Surface.(platform.PacedSurface); ok {
				h.frameAt = d.at
				p.FrameNow()
			}
		}
		d.wake = func() { h.conn.Post(d.ready) }
	}
	if w.Ready(d.wake) {
		return false
	}
	d.waiting, d.on, d.at = true, w, at
	return true
}

// drawsNow notes that the frame the surface asked for draws: one waiting
// for the display draws with it, and wakes nothing more.
func (h *windowHost) drawsNow() {
	if d := h.wait; d != nil {
		d.waiting, d.on = false, nil
	}
}

// refreshPresented has the paced frames following one drawn in memory
// wait for the display's next refresh, where the surface shows it at once
// (refreshWaiter); uncapped (MYGO_UNCAPPED), they follow it at once.
func (h *windowHost) refreshPresented() {
	s, ok := h.conn.Surface.(platform.RefreshSurface)
	if !ok || h.conn.Post == nil || pacing.Uncapped {
		return
	}
	if h.wait == nil {
		h.wait = &displayWait{}
	}
	r := h.wait.refresh
	if r == nil {
		r = &refreshWaiter{post: h.conn.Post}
		h.wait.refresh = r
	}
	period := time.Second / 60
	if hz := h.conn.Surface.RefreshRate(); hz > 0 {
		period = time.Duration(float64(time.Second) / hz)
	}
	r.surface, r.period = s, period
	r.presented()
}

// frameAhead reports whether the content asks for its next frame as it
// starts one while something moves (platform.FrameAheadSurface).
func (h *windowHost) frameAhead() bool {
	s, ok := h.conn.Surface.(platform.FrameAheadSurface)
	return ok && s.FrameAhead()
}
