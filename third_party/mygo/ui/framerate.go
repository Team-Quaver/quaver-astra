package ui

import (
	"math"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

// pacing is what the drawings asking for frames at a rate of their own
// (Painter.AnimationFrameRate) wait on: an *pacer on the engine, made by
// the first of them, so that apps without one link none of it.
type pacer struct {
	// due are the elements a timer paints again, by node, the timer's
	// generation of it.
	due map[nodeID]uint32
	// rate is the most frames a second the drawings painted in the frame
	// asked for, told is what the surface was told last.
	rate, told float32
	// timing is set while a timer of the drawings marks one to paint
	// again: the frame it asks for is one the lower rate is for.
	timing bool
}

// refreshHost is a host that knows how often its display refreshes, and
// can have it refresh less often (platform.FrameRateSurface).
type refreshHost interface {
	refreshRate() float32
	setFrameRate(fps float32)
}

// AnimationFrameRate is AnimationFrame for a drawing that looks as smooth
// at fps frames a second as at the display's rate, as a record turning, a
// slow wave or a level meter: the window paints it again that often,
// rather than at each of the display's refreshes (120 a second on
// ProMotion displays), and has the display refresh as often where it can
// (macOS), for less power. The rate rounds up to one the display shows
// evenly, a whole number of its refreshes a frame: 60, 40 or 30 a second
// of a 120 Hz display's, 60 or 30 of a 60 Hz one's. The window draws at
// the fastest anything in it asks for: at the display's while another
// drawing asks for AnimationFrame or something animates.
func (p *Painter) AnimationFrameRate(fps float32) {
	if p.at == 0 || p.copying {
		return
	}
	if fps <= 0 || math.IsNaN(float64(fps)) || math.IsInf(float64(fps), 0) {
		p.AnimationFrame()
		return
	}
	e := p.e
	hz := float32(0)
	rh, _ := e.host.(refreshHost)
	if rh != nil {
		hz = rh.refreshRate()
	}
	every := 1
	if hz > 0 {
		// A display of 59.94 Hz draws 30 frames a second every 2.
		every = max(1, int(hz/fps+0.05))
	}
	if hz > 0 && every == 1 {
		p.AnimationFrame()
		return
	}
	pc, _ := e.pacing.(*pacer)
	if pc == nil {
		pc = &pacer{due: map[nodeID]uint32{}}
		e.pacing = pc
		e.afterFrame(func() { e.pace(pc) })
		e.unpace = func() {
			if pc.told != 0 && !pc.timing {
				e.tellRate(pc, 0)
			}
		}
	}
	d := time.Duration(float32(time.Second) / fps)
	rate := fps
	if hz > 0 {
		rate = hz / float32(every)
		// Half a refresh early, as refreshes come a little late or early:
		// the frame the timer asks for is the refresh the rate falls on.
		d = time.Duration((float64(every) - 0.5) * float64(time.Second) / float64(hz))
	}
	pc.rate = max(pc.rate, rate)
	id, gen := p.at, e.n(p.at).gen
	if g, ok := pc.due[id]; ok && g == gen {
		return // a timer paints it already
	}
	pc.due[id] = gen
	e.schedule(d, func() {
		delete(pc.due, id)
		if e.alive(id, gen) {
			pc.timing = true
			e.mark(id, dirtyPaint)
			pc.timing = false
		}
	})
}

// pace tells the surface how often the display need refresh after a
// frame: at the rate the drawings asked for while nothing else moves (a
// track, a finger, a wheel's glide, a frame loop: engine.moves), else at
// its own (0).
func (e *engine) pace(pc *pacer) {
	rate := pc.rate
	pc.rate = 0
	if len(e.again) > 0 || e.moves() || len(pc.due) == 0 {
		rate = 0
	}
	e.tellRate(pc, rate)
}

// tellRate tells the surface to have the display refresh rate times a
// second (0 for its own), unless it was told so last.
func (e *engine) tellRate(pc *pacer, rate float32) {
	if rate == pc.told {
		return
	}
	pc.told = rate
	if rh, ok := e.host.(refreshHost); ok {
		rh.setFrameRate(rate)
	}
}

// frameInterval returns one refresh period of the window's display, or
// 1/60 s when the host does not report its refresh rate.
func (e *engine) frameInterval() time.Duration {
	if rh, ok := e.host.(refreshHost); ok {
		if hz := rh.refreshRate(); hz > 0 {
			return time.Duration(float64(time.Second) / float64(hz))
		}
	}
	return time.Second / 60
}

// refreshRate returns how often the window's display refreshes, 0 when it
// does not tell.
func (h *windowHost) refreshRate() float32 {
	if h.conn == nil || h.conn.Surface == nil {
		return 0
	}
	return float32(h.conn.Surface.RefreshRate())
}

// setFrameRate has the display refresh fps times a second, where the
// surface can (0 for its own rate).
func (h *windowHost) setFrameRate(fps float32) {
	if h.conn == nil {
		return
	}
	if s, ok := h.conn.Surface.(platform.FrameRateSurface); ok {
		s.SetFrameRate(float64(fps))
	}
}

func (h *testHost) refreshRate() float32     { return h.hz }
func (h *testHost) setFrameRate(fps float32) { h.frameRate = fps }
