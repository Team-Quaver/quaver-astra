package ui

import (
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

// On Android, flung content slows down along the spline of OverScroller,
// which the system's scroll views fling with (ScrollView, RecyclerView,
// HorizontalScrollView): its constants, its table and its conversion to
// the screen's density, from AOSP's android.widget.OverScroller. Like
// OverScroller, each axis follows its own spline, from its own speed.

const (
	// androidMinFling and androidMaxFling are ViewConfiguration's default
	// minimum and maximum fling velocities, in DIPs a second: a scroll
	// view flings no axis slower than the first, and none faster than
	// the second.
	androidMinFling = 50
	androidMaxFling = 8000
	// androidFriction is ViewConfiguration's scroll friction.
	androidFriction = 0.015
	// androidInflexion is where the spline's tension lines cross, and
	// androidStartTension and androidEndTension their tensions.
	androidInflexion    = 0.35
	androidStartTension = 0.5
	androidEndTension   = 1.0
	// splineSamples is how many steps the spline's table has.
	splineSamples = 100
)

// androidDecelerationRate is OverScroller's DECELERATION_RATE.
var androidDecelerationRate = math.Log(0.78) / math.Log(0.9)

// splineAxis is a fling's way along one axis on Android.
type splineAxis struct {
	distance float32 // DIPs, along the axis's way
	duration time.Duration
	went     float32 // DIPs moved so far
}

// flingSpeed returns how fast content a finger lifted from at vx, vy,
// in DIPs a second, flings on, and whether it does. On Android, as its
// scroll views do with VelocityTracker's speed, an axis slower than the
// minimum fling velocity flings not, and one faster goes at the maximum:
// ViewConfiguration's, lo and hi where the system tells them.
func flingSpeed(vx, vy float32, cfg platform.TouchConfig) (float32, float32, bool) {
	if overscrollKind != overscrollStretch {
		return vx, vy, math.Hypot(float64(vx), float64(vy)) > flingStop
	}
	lo, hi := float32(androidMinFling), float32(androidMaxFling)
	if cfg.MinFling > 0 {
		lo = float32(cfg.MinFling)
	}
	if cfg.MaxFling > 0 {
		hi = float32(cfg.MaxFling)
	}
	axis := func(v float32) float32 {
		if abs32(v) < lo {
			return 0
		}
		return max(-hi, min(v, hi))
	}
	vx, vy = axis(vx), axis(vy)
	return vx, vy, vx != 0 || vy != 0
}

// androidSpline returns the way of content flung at v DIPs a second on a
// screen of density pixels a DIP, as OverScroller's SplineOverScroller
// flings it: its speed, distance and duration in pixels, whose physical
// coefficient takes the screen's pixels an inch (160 a DIP), and both
// distance and duration in whole pixels and milliseconds.
func androidSpline(v, density float32) splineAxis {
	if v == 0 || density <= 0 {
		return splineAxis{}
	}
	ppi := float64(density) * 160
	// g (m/s²), inches a meter, pixels an inch, and OverScroller's "look
	// and feel tuning".
	physical := 9.80665 * 39.37 * ppi * 0.84
	k := androidFriction * physical
	l := math.Log(androidInflexion * math.Abs(float64(v*density)) / k)
	rate := androidDecelerationRate
	px := math.Trunc(k * math.Exp(rate/(rate-1)*l))
	ms := math.Trunc(1000 * math.Exp(l/(rate-1)))
	if px <= 0 || ms <= 0 {
		return splineAxis{}
	}
	return splineAxis{
		distance: float32(math.Copysign(px, float64(v))) / density,
		duration: time.Duration(ms) * time.Millisecond,
	}
}

// splinePositions is OverScroller's SPLINE_POSITION: how far along its
// distance a fling is at each hundredth of its duration. It is built the
// first time something flings on Android, as AOSP builds it, in float32.
var splinePositions = sync.OnceValue(func() *[splineSamples + 1]float32 {
	const p1 = androidStartTension * androidInflexion
	const p2 = 1 - androidEndTension*(1-androidInflexion)
	var pos [splineSamples + 1]float32
	xMin := float32(0)
	for i := range splineSamples {
		alpha := float32(i) / splineSamples
		xMax := float32(1)
		var x, coef float32
		for {
			x = xMin + (xMax-xMin)/2
			coef = 3 * x * (1 - x)
			tx := coef*((1-x)*p1+x*p2) + x*x*x
			if abs32(tx-alpha) < 1e-5 {
				break
			}
			if tx > alpha {
				xMax = x
			} else {
				xMin = x
			}
		}
		pos[i] = coef*((1-x)*androidStartTension+x) + x*x*x
	}
	pos[splineSamples] = 1
	return &pos
})

// splineAt returns how far along its distance a fling on Android is at
// t of its duration, and how fast it goes there, in distances a duration:
// OverScroller's update, between the table's samples.
func splineAt(t float64) (at, speed float64) {
	t = max(t, 0)
	i := int(splineSamples * t)
	if i >= splineSamples {
		return 1, 0
	}
	pos := splinePositions()
	lo, hi := float64(pos[i]), float64(pos[i+1])
	speed = (hi - lo) * splineSamples
	return lo + (t-float64(i)/splineSamples)*speed, speed
}

// splineStep moves an Android fling on to now: it returns how far it goes
// along each axis since the last step, sets its speed, and reports whether
// it ends there.
func (fl *fling) splineStep(now time.Time) (dx, dy float32, ends bool) {
	elapsed := now.Sub(fl.at)
	var d, v [2]float32
	ends = true
	for axis := range fl.spline {
		s := &fl.spline[axis]
		if s.duration <= 0 {
			continue
		}
		at, speed := splineAt(float64(elapsed) / float64(s.duration))
		to := s.distance * float32(at)
		d[axis], s.went = to-s.went, to
		v[axis] = s.distance * float32(speed/s.duration.Seconds())
		if at < 1 {
			ends = false
		}
	}
	fl.vx, fl.vy = v[0], v[1]
	return d[0], d[1], ends
}
