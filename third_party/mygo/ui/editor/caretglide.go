package editor

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	caretDuration = 120 * time.Millisecond
	caretRetarget = 72 * time.Millisecond
)

// caretGlide follows the displayed position of each selection by its ID.
// It belongs to the overlay. Layout and editing use the real selections.
type caretGlide struct {
	carets map[int]caretTransition
	space  caretSpace
	now    time.Time
	pass   uint64
	moving bool
}

// caretSpace changes when the same document offset can paint elsewhere.
type caretSpace struct {
	clip    ui.Rect
	version uint64
	scrollY float64
	scrollX float32
	textX   float32
	look    int
	shape   CursorShape
}

type caretTransition struct {
	from, to ui.Point
	start    time.Time
	duration time.Duration
	head     int
	pass     uint64
}

func (ed *editor) beginCaretGlide(p *ui.Painter, clip ui.Rect) *caretGlide {
	if !ed.o.smoothCaret || !ed.focused || p.ReduceMotion() || ed.gesture.active || ed.markedActive {
		ed.caretGlide = nil
		return nil
	}
	if ed.caretGlide == nil {
		ed.caretGlide = &caretGlide{carets: make(map[int]caretTransition)}
	}
	g := ed.caretGlide
	space := caretSpace{
		clip: clip, version: ed.view.version, scrollY: ed.scrollY, scrollX: ed.scrollX,
		textX: ed.textX, look: ed.lookGen, shape: ed.o.cursorShape,
	}
	if space != g.space {
		clear(g.carets)
		g.space = space
	}
	g.now, g.pass, g.moving = p.Now(), g.pass+1, false
	return g
}

func (g *caretGlide) position(s sel, cell ui.Rect) ui.Rect {
	if !s.empty() || cell.Intersect(g.space.clip).Empty() {
		return cell
	}
	to := ui.Point{X: cell.X, Y: cell.Y}
	f, ok := g.carets[s.id]
	if !ok || f.to != to {
		next := caretTransition{to: to}
		if ok && f.head != s.head {
			from, moving := f.position(g.now)
			if from != to && math.Abs(float64(to.X-from.X)) <= 4*float64(cell.H) &&
				math.Abs(float64(to.Y-from.Y)) <= 2*float64(cell.H) {
				next.from, next.start, next.duration = from, g.now, caretDuration
				if moving {
					next.duration = caretRetarget
				}
			}
		}
		f = next
	}
	f.head, f.pass = s.head, g.pass
	g.carets[s.id] = f
	at, moving := f.position(g.now)
	g.moving = g.moving || moving
	cell.X, cell.Y = at.X, at.Y
	return cell
}

func (f caretTransition) position(now time.Time) (ui.Point, bool) {
	elapsed := now.Sub(f.start)
	if f.duration == 0 || elapsed >= f.duration {
		return f.to, false
	}
	left := 1 - float32(max(0, elapsed))/float32(f.duration)
	t := 1 - left*left*left // cubic ease-out
	return ui.Point{X: f.from.X + t*(f.to.X-f.from.X), Y: f.from.Y + t*(f.to.Y-f.from.Y)}, true
}

func (g *caretGlide) end(p *ui.Painter) {
	for id, f := range g.carets {
		if f.pass != g.pass {
			delete(g.carets, id)
		}
	}
	if g.moving {
		p.AnimationFrame()
	}
}
