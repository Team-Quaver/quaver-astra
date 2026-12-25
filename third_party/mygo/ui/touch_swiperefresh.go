package ui

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
)

// Android's pull to refresh (overscrollStretch) shows the indicator of
// AndroidX's SwipeRefreshLayout and CircularProgressDrawable, which
// Material 3's PullToRefreshBox draws alike: a disc that comes down over
// the content, which stays where it is, with a ring on it. As the finger
// pulls, the ring's arc grows with an arrow at its end, dim until the
// pull goes far enough to refresh; let go there, the disc settles where
// it rests and the arc spins; a refresh ending shrinks it away.

const (
	// swipeDragRate is how far the indicator comes for each DIP the
	// finger pulls, and swipeRefreshPull how far it comes to refresh,
	// where it rests while refreshing: SwipeRefreshLayout's DRAG_RATE and
	// spinner offset (64dp), with its disc's top that far below where it
	// hides, a disc above the container's top.
	swipeDragRate    = 0.5
	swipeRefreshPull = 64
	// swipeDisc is the disc's diameter; swipeRing the radius of the ring
	// on it, to the middle of its stroke, swipeStroke wide; swipeArrowW
	// and swipeArrowH its arrow's size: CircularProgressDrawable's
	// DEFAULT style (a center radius of 7.5dp, a stroke of 2.5dp).
	swipeDisc                = 40
	swipeStroke              = 2.5
	swipeRing                = 7.5 + swipeStroke/2
	swipeArrowW, swipeArrowH = 10, 5
	// swipeMove is how long the indicator takes, decelerating, to where it
	// rests or back up out of sight once let go; swipeShrink how long it
	// shrinks away as a refresh ends; swipeGrow how long it grows in as
	// one starts unpulled; swipeFade how long the ring takes to brighten
	// or dim as the pull crosses where it refreshes, from swipeDim:
	// SwipeRefreshLayout's durations and starting alpha (76 of 255).
	swipeMove   = 200 * time.Millisecond
	swipeShrink = 150 * time.Millisecond
	swipeGrow   = 400 * time.Millisecond
	swipeFade   = 300 * time.Millisecond
	swipeDim    = 76.0 / 255
	// swipeCycle is a cycle of the spinner, whose arc grows from
	// swipeMinArc of a circle to swipeMaxArc and back, while the ring
	// turns a quarter and the whole swipeGroupTurn more:
	// CircularProgressDrawable's.
	swipeCycle     = 1332 * time.Millisecond
	swipeMinArc    = 0.01
	swipeMaxArc    = 0.8
	swipeGroupTurn = 216.0 / 360
)

// swipeEase is what moves an Android pull to refresh's indicator once no
// finger holds it.
type swipeEase uint8

const (
	swipeStill swipeEase = iota
	// swipeMoving goes to where it rests (fingers.refreshHold) from where
	// it was let go.
	swipeMoving
	// swipeShrinking shrinks it away where it is, as a refresh ends.
	swipeShrinking
	// swipeGrowing grows it in where it rests, as a refresh starts that no
	// finger pulled.
	swipeGrowing
)

// swipeState is how an Android pull to refresh's indicator moves and
// looks, beyond how far it was pulled (overState.over).
type swipeState struct {
	ease swipeEase
	// at is when ease began, from over[1] where it was.
	at   time.Time
	from float32
	// armed says the pull goes far enough to refresh, since armedAt.
	armed   bool
	armedAt time.Time
	// arc is the ring as the finger let go to refresh, which spins from
	// spinAt on; spinAt is zero but while it refreshes or shrinks away.
	arc    swipeArc
	spinAt time.Time
}

// swipeArc is the ring's arc: from start to end, in turns, both turned on
// by rotation, with an arrow at its end arrow times its size.
type swipeArc struct {
	start, end, rotation, arrow float32
}

// fastOutSlowIn is Material's standard curve, the spinner's: made on its
// first use, for apps without fingers not to.
var fastOutSlowIn Easing

// swipes reports whether id's pull to refresh is Android's.
func (f *fingers) swipes(id nodeID) bool {
	return overscrollKind == overscrollStretch && f.pulls(id)
}

// refreshDistance is how far a pull to refresh comes to refresh, and
// where it rests while refreshing.
func refreshDistance() float32 {
	if overscrollKind == overscrollStretch {
		return swipeRefreshPull
	}
	return refreshPull
}

// swipeArm notes the pull going far enough to refresh, or back short of
// it, which brightens or dims the ring.
func (f *fingers) swipeArm(o *overState) {
	armed := -o.over[1] >= swipeRefreshPull
	if armed != o.swipe.armed {
		o.swipe.armed, o.swipe.armedAt = armed, f.now()
	}
}

// swipeLet starts the indicator on its way once no finger holds it, as
// SwipeRefreshLayout does: down to where it rests to refresh, or up out of
// sight; shrinking away where it is as a refresh ends; or growing in where
// it rests as one starts unpulled. It reports whether it eases along the
// vertical rather than springing.
func (f *fingers) swipeLet(id nodeID, o *overState) bool {
	s := &o.swipe
	to := f.refreshHold(id)
	pulled := -o.over[1]
	now := f.now()
	switch {
	case pulled < 0 || pulled == 0 && to == 0:
		// Past the bottom, or nowhere: it springs.
		return false
	case pulled == 0:
		o.over[1] = to
		s.ease, s.at, s.from = swipeGrowing, now, to
		s.arc, s.spinAt = swipeArc{}, now
	case to == 0 && !s.spinAt.IsZero():
		s.ease, s.at, s.from = swipeShrinking, now, o.over[1]
	default:
		if to != 0 && s.spinAt.IsZero() {
			// Let go to refresh: the ring stays as it was until the disc
			// rests, then spins.
			s.arc, s.spinAt = swipeArcAt(pulled), now.Add(swipeMove)
		}
		s.ease, s.at, s.from = swipeMoving, now, o.over[1]
	}
	return true
}

// swipeDone puts the indicator where its ease takes it.
func (f *fingers) swipeDone(id nodeID, o *overState) {
	s := &o.swipe
	o.over[1] = f.refreshHold(id)
	s.ease = swipeStill
	if o.over[1] == 0 {
		*s = swipeState{}
	}
}

// swipeStep moves the indicator on to now, and reports whether it goes
// on.
func (f *fingers) swipeStep(id nodeID, o *overState, now time.Time) bool {
	s := &o.swipe
	el := now.Sub(s.at)
	switch s.ease {
	case swipeMoving:
		if el >= swipeMove {
			f.swipeDone(id, o)
			return false
		}
		// DecelerateInterpolator(2).
		u := 1 - float32(el)/float32(swipeMove)
		u *= u
		o.over[1] = s.from + (f.refreshHold(id)-s.from)*(1-u*u)
	case swipeShrinking:
		if el >= swipeShrink {
			f.swipeDone(id, o)
			return false
		}
		f.e.mark(id, dirtyPaint)
	case swipeGrowing:
		if el >= swipeGrow {
			s.ease = swipeStill
			return false
		}
		f.e.mark(id, dirtyPaint)
	default:
		return false
	}
	return true
}

// swipeArcAt is the ring for a pull that far: SwipeRefreshLayout's
// moveSpinner, whose arc shows from 40% of the way to refreshing and grows
// to 0.8 of a circle there, its arrow with it, turning on with the tension
// of a pull past it.
func swipeArcAt(pulled float32) swipeArc {
	drag := min(pulled/swipeRefreshPull, 1)
	grown := max(drag-0.4, 0) * 5 / 3
	tension := swipeTension(pulled)
	return swipeArc{
		end:      min(grown*swipeMaxArc, swipeMaxArc),
		rotation: (-0.25 + 0.4*grown + tension*2) * 0.5,
		arrow:    min(grown, 1),
	}
}

// swipeTension is how much a pull past where it refreshes takes the disc
// on, as a slingshot: up to half of the way again for twice that.
func swipeTension(pulled float32) float32 {
	const sling = swipeRefreshPull
	t := max(0, min(pulled-sling, sling*2)/sling) / 4
	return (t - t*t) * 2
}

// swipeTop is where the disc's top is below the container's for a pull
// that far: a disc above it at first, swipeRefreshPull below that at the
// way to refresh, and further only as far as the tension takes it.
func swipeTop(pulled float32) float32 {
	const sling = swipeRefreshPull
	return -swipeDisc + sling*min(pulled/sling, 1) + sling*swipeTension(pulled)*2
}

// spinner is the ring d into spinning: CircularProgressDrawable's
// indeterminate animation, whose arc's end runs ahead in the first half of
// each cycle and its start catches up in the second, as the ring turns.
// A ring let go with an arc first draws it in over half a cycle, its start
// catching up with its end, as the drawable's finishing does.
func (s *swipeState) spinner(d time.Duration) swipeArc {
	if d < 0 {
		return s.arc
	}
	a := s.arc
	start, rotation := float32(0), float32(0)
	if a.end > a.start {
		half := swipeCycle / 2
		goal := float32(math.Floor(float64(a.rotation/swipeMaxArc))) + 1
		if d < half {
			t := float32(d) / float32(half)
			return swipeArc{
				start:    a.start + (a.end-swipeMinArc-a.start)*t,
				end:      a.end,
				rotation: a.rotation + (goal-a.rotation)*t,
				arrow:    a.arrow,
			}
		}
		d -= half
		start, rotation = a.end-swipeMinArc, goal
	}
	if fastOutSlowIn == nil {
		fastOutSlowIn = CubicBezier(0.4, 0, 0.2, 1)
	}
	n := int(d / swipeCycle)
	t := float32(d%swipeCycle) / float32(swipeCycle)
	const grow = swipeMaxArc - swipeMinArc
	from := start + float32(n)*grow
	var out swipeArc
	if t < 0.5 {
		out.start = from
		out.end = from + grow*fastOutSlowIn(t*2) + swipeMinArc
	} else {
		out.end = from + swipeMaxArc
		out.start = out.end - grow*(1-fastOutSlowIn(t*2-1)) - swipeMinArc
	}
	out.rotation = rotation + 0.25*(float32(n)+t) + swipeGroupTurn*(float32(n)+t)
	return out
}

// alpha is how bright the ring is at now, as the pull crossed where it
// refreshes last.
func (s *swipeState) alpha(now time.Time) float32 {
	t := float32(1)
	if !s.armedAt.IsZero() {
		t = min(float32(now.Sub(s.armedAt))/float32(swipeFade), 1)
	}
	if s.armed {
		return swipeDim + (1-swipeDim)*t
	}
	return 1 - (1-swipeDim)*t
}

// fading reports whether the ring brightens or dims at now.
func (s *swipeState) fading(now time.Time) bool {
	return !s.armedAt.IsZero() && now.Sub(s.armedAt) < swipeFade
}

// paintSwipe paints Android's pull to refresh indicator for o in box.
func (f *fingers) paintSwipe(p *Painter, o *overState, box Rect) {
	s := &o.swipe
	now := f.now()
	pulled := -o.over[1]
	scale := float32(1)
	switch s.ease {
	case swipeShrinking:
		scale = 1 - accelDecel(float32(now.Sub(s.at))/float32(swipeShrink))
	case swipeGrowing:
		scale = accelDecel(float32(now.Sub(s.at)) / float32(swipeGrow))
	}
	if scale <= 0 {
		return
	}
	cx, cy := box.X+box.W/2, box.Y+swipeTop(pulled)+swipeDisc/2
	r := swipeDisc / 2 * scale
	disc := Rect{cx - r, cy - r, 2 * r, 2 * r}
	p.Shadow(disc, r, 0, 2*scale, 6*scale, 0, style.RGBA(0, 0, 0, 0.28))
	p.Fill(disc, p.e.theme.Surface, r)
	var a swipeArc
	alpha := float32(1)
	switch {
	case !s.spinAt.IsZero():
		a = s.spinner(now.Sub(s.spinAt))
	case s.ease == swipeMoving:
		// Let go short of refreshing: the disc goes back up empty.
		return
	default:
		a, alpha = swipeArcAt(pulled), s.alpha(now)
	}
	if a.end <= a.start {
		return
	}
	c := p.e.theme.Resolve(p.e.theme.TextMuted).Alpha(alpha)
	ring := swipeRing * scale
	a0 := float64(a.start+a.rotation) * 2 * math.Pi
	a1 := float64(a.end+a.rotation) * 2 * math.Pi
	var path Path
	path.Cap(SquareCap)
	addArc(&path, cx, cy, ring, a0, a1)
	p.StrokePath(&path, swipeStroke*scale, c)
	if a.arrow <= 0 {
		return
	}
	// The arrow at the arc's end, pointing the way it turns.
	w, h := swipeArrowW*a.arrow*scale, swipeArrowH*a.arrow*scale
	sin, cos := math.Sincos(a1)
	ux, uy := float32(cos), float32(sin) // out from the center
	tx, ty := -uy, ux                    // along the way it turns
	px, py := cx+ux*ring, cy+uy*ring
	off := swipeStroke * scale / 2
	var arrow Path
	arrow.MoveTo(px-ux*w/2+tx*off, py-uy*w/2+ty*off).
		LineTo(px+ux*w/2+tx*off, py+uy*w/2+ty*off).
		LineTo(px+tx*(off+h), py+ty*(off+h)).
		Close()
	p.FillPath(&arrow, c)
}

// accelDecel is Android's AccelerateDecelerateInterpolator, its
// animations' default.
func accelDecel(t float32) float32 {
	t = max(0, min(t, 1))
	return float32(math.Cos(float64(t+1)*math.Pi))/2 + 0.5
}

// addArc adds an arc of radius r around (cx, cy) to path, from the angle
// a0 to a1 in radians, clockwise from three o'clock, in cubic curves of up
// to a quarter turn.
func addArc(path *Path, cx, cy, r float32, a0, a1 float64) {
	n := int(math.Ceil(math.Abs(a1-a0) / (math.Pi / 2)))
	if n == 0 {
		return
	}
	step := (a1 - a0) / float64(n)
	k := r * float32(4.0/3*math.Tan(step/4))
	at := func(a float64) (x, y, tx, ty float32) {
		s, c := math.Sincos(a)
		return cx + r*float32(c), cy + r*float32(s), -float32(s), float32(c)
	}
	x, y, _, _ := at(a0)
	path.MoveTo(x, y)
	for i := range n {
		x0, y0, t0x, t0y := at(a0 + float64(i)*step)
		x1, y1, t1x, t1y := at(a0 + float64(i+1)*step)
		path.CubeTo(x0+k*t0x, y0+k*t0y, x1-k*t1x, y1-k*t1y, x1, y1)
	}
}
