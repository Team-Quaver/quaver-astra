package chart

import "github.com/egoist/mygo/ui"

// AnimateLinear returns a scale that follows target's, as a says: when
// target's domain changes, the scale moves from the domain it shows to
// the new one, frame by frame, so that what is placed with it, grid lines,
// marks and the labels of axes, slides to its new place rather than
// jumping. Call it while a view is made, and read the scale in bindings,
// Draw functions and Axes.Ticks, as a signal; target is followed as a
// binding follows what it reads:
//
//	y := chart.AnimateLinear(func() chart.Linear {
//		_, hi := chart.Extent(sales.Get()...)
//		return chart.NewLinear(0, hi).Nice(4)
//	}, ui.Smooth)
//	chart.Plot(chart.Axes{Ticks: func(side chart.Side) []chart.Tick {
//		if side == chart.Left {
//			return y.Ticks(4)
//		}
//		return nil
//	}}, func(area ui.Element) {
//		area.Draw(func(p *ui.Painter, r ui.Rect) {
//			for _, tick := range y.PeekTicks(4) {
//				p.Line(r.X, chart.Y(r, tick.At), r.X+r.W, chart.Y(r, tick.At), 1, p.Theme().Border)
//			}
//		})
//		ui.Watch(y.Get, func(_, _ chart.Linear) { area.Repaint() }) // a Draw follows nothing
//	})
//
// The scale's Format and Clamp are the target's at once. While the
// desktop asks for less motion (ui.Preferences.ReduceMotion), the domain
// changes at once too.
func AnimateLinear(target func() Linear, a ui.Animation) *AnimatedLinear {
	first := ui.Untrack(target)
	s := &AnimatedLinear{t: ui.NewAnimated(1, a), from: [2]float64{first.Lo, first.Hi}, to: first, ver: ui.NewSignal(0)}
	ui.WatchFunc(target, func(v, _ Linear) {
		if v.Lo != s.to.Lo || v.Hi != s.to.Hi {
			// From where the domain is now, even on the way to another.
			lo, hi := s.domain(float64(s.t.Peek()))
			s.from = [2]float64{lo, hi}
			s.t.Jump(0)
			s.t.Animate(1, a)
		}
		s.to = v
		s.ver.Set(s.ver.Peek() + 1)
	}, nil)
	return s
}

// AnimatedLinear is a linear scale moving between domains, which
// AnimateLinear makes.
type AnimatedLinear struct {
	// t is how far the domain has come from from to to's, from 0 to 1.
	t    *ui.Animated
	from [2]float64
	to   Linear
	// ver changes as to does.
	ver *ui.Signal[int]
}

// domain is the domain at t of the way.
func (s *AnimatedLinear) domain(t float64) (lo, hi float64) {
	if t == 1 {
		return s.to.Lo, s.to.Hi
	}
	return s.from[0] + (s.to.Lo-s.from[0])*t, s.from[1] + (s.to.Hi-s.from[1])*t
}

// Get returns the scale as it is in this frame, and subscribes what is
// being bound or computed, which then follows it as it moves.
func (s *AnimatedLinear) Get() Linear {
	s.ver.Get()
	sc := s.to
	sc.Lo, sc.Hi = s.domain(float64(s.t.Get()))
	return sc
}

// Peek returns the scale as it is in this frame without subscribing, for
// a Draw function, which an Effect or a Watch reading Get repaints.
func (s *AnimatedLinear) Peek() Linear {
	sc := s.to
	sc.Lo, sc.Hi = s.domain(float64(s.t.Peek()))
	return sc
}

// Target returns the scale it heads for, target's last, and subscribes
// what is being bound or computed to it.
func (s *AnimatedLinear) Target() Linear {
	s.ver.Get()
	return s.to
}

// Ticks returns the ticks of the scale it heads for, placed on the scale
// as it is in this frame, without those off it: the round values the
// axis ends at, and on the way there, new ticks come in from where their
// values were. It subscribes what is being bound or computed, as Get.
func (s *AnimatedLinear) Ticks(count int) []Tick { return s.ticks(s.Get(), count) }

// PeekTicks returns Ticks without subscribing, as Peek.
func (s *AnimatedLinear) PeekTicks(count int) []Tick { return s.ticks(s.Peek(), count) }

func (s *AnimatedLinear) ticks(now Linear, count int) []Tick {
	now.Clamp = false
	const eps = 1e-4
	ticks := s.to.Ticks(count)
	out := ticks[:0]
	for _, t := range ticks {
		t.At = now.At(t.Value)
		if t.At >= -eps && t.At <= 1+eps {
			out = append(out, t)
		}
	}
	return out
}
