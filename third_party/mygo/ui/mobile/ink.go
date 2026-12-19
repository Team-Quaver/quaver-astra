package mobile

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// inkGrow is how long a ripple takes to cover what was pressed, and
// inkFade how long it takes to go after the press.
const (
	inkGrow = 225 * time.Millisecond
	inkFade = 150 * time.Millisecond
)

var inkGrowing, inkFading *ui.Transition

// Ink draws Material's ripple, with the elements c makes, over the element as it is pressed, spreading
// from where the finger went down, and returns it. It hears the element's
// presses with an OnPointer of its own, the element's others still
// running; the element clips the ripple to its box, cut to radius.
func Ink(el ui.Element) ui.Element {
	c := ui.Current()
	if inkGrowing == nil {
		inkGrowing = &ui.Transition{Animation: ui.Animation{Duration: inkGrow, Ease: ui.EaseOut}, Pose: true}
		inkFading = &ui.Transition{Animation: ui.Animation{Duration: inkFade}, Opacity: true}
	}
	type ripple struct {
		x, y, r float32
		grown   bool // scaled up to cover the element
		shown   bool
	}
	s := ui.NewSignal(ripple{})
	// grow cancels the timer that grows the ripple, as another press
	// starts one or the element goes.
	grow := func() {}
	ui.OnCleanup(func() { grow() })
	el.Children(func() {
		ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Overflow(style.Clip)).Children(func() {
			ui.Box().Style(style.Dynamic(func() style.Attr {
				r := s.Get()
				st := style.Of(style.Position(style.Absolute), style.Left(r.x-r.r), style.Top(r.y-r.r), style.Width(2*r.r), style.Height(2*r.r),
					style.Radius(r.r), style.Background(style.RGBA(128, 128, 128, 0.2)), style.Scale(0.01), style.Opacity(0))
				if r.shown {
					st = style.Of(st, style.Opacity(1))
				} else {
					st = style.Of(st, ui.Animate(inkFading))
				}
				if r.grown {
					st = style.Of(st, style.Pose(style.Transform{Scale: 1}))
					if r.shown {
						st = style.Of(st, ui.Animate(inkGrowing))
					}
				}
				return st
			}))
		})
	})
	el.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			b := el.Bounds()
			far := float32(math.Hypot(float64(max(ev.X, b.W-ev.X)), float64(max(ev.Y, b.H-ev.Y))))
			// From a dot where the finger is, then out to the corners.
			s.Set(ripple{x: ev.X, y: ev.Y, r: far, shown: true})
			grow()
			grow = c.After(time.Millisecond, func() {
				grow = func() {}
				if r := s.Peek(); r.shown {
					r.grown = true
					s.Set(r)
				}
			})
		case ui.PointerRelease, ui.PointerCancel:
			r := s.Peek()
			r.shown, r.grown = false, true
			s.Set(r)
		}
	})
	return el
}
