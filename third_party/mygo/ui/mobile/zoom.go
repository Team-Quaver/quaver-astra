package mobile

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Zoom is how a Zoomable shows its content.
type Zoom struct {
	// Scale is how large, 1 when 0; X and Y how far the content moved, in
	// DIPs from its place; Rotation how far it turned, in degrees, if
	// ZoomOptions.Rotate.
	Scale, X, Y, Rotation float32
}

// ZoomOptions are how far a Zoomable goes.
type ZoomOptions struct {
	// Min and Max are the scales it goes from and to: 1 and 4 by default.
	Min, Max float32
	// DoubleTap is the scale a double tap zooms to from the smallest, and
	// back; 2 by default.
	DoubleTap float32
	// Rotate lets two fingers turn the content too.
	Rotate bool
}

// Zoomable shows content that two fingers pinch to zoom, one drags once
// zoomed, and a double tap zooms, as UIScrollView's zooming and Flutter's
// InteractiveViewer, for a photo or a map: around the point between the
// fingers. It clips the content to its box; size it with its Style.
func Zoomable(z *ui.Signal[Zoom], o ZoomOptions, content func()) ui.Element {
	if o.Min <= 0 {
		o.Min = 1
	}
	if o.Max <= 0 {
		o.Max = 4
	}
	if o.DoubleTap <= 0 {
		o.DoubleTap = 2
	}
	// animate says the last change goes there with a spring, as a double
	// tap's; fingers move it at once.
	animate := ui.NewSignal(false)
	box := ui.Box().BaseStyle(style.Grow(1), style.Overflow(style.Clip)).Role(ui.RoleImage)
	clamp := func(v Zoom) Zoom {
		b := box.Bounds()
		if v.Scale == 0 {
			v.Scale = 1
		}
		v.Scale = max(o.Min, min(v.Scale, o.Max))
		// Smaller than its box, it stays in the middle.
		mx, my := max(0, b.W*(v.Scale-1)/2), max(0, b.H*(v.Scale-1)/2)
		v.X = max(-mx, min(v.X, mx))
		v.Y = max(-my, min(v.Y, my))
		return v
	}
	box.OnPinch(func(p ui.Pinch) {
		b := box.Bounds()
		v := z.Peek()
		if v.Scale == 0 {
			v.Scale = 1
		}
		// Around the point between the fingers.
		k := max(o.Min, min(v.Scale*p.Scale, o.Max)) / v.Scale
		cx, cy := p.X-b.W/2, p.Y-b.H/2
		v.X = cx - (cx-v.X)*k
		v.Y = cy - (cy-v.Y)*k
		v.Scale *= k
		if o.Rotate {
			v.Rotation += p.Rotation * 180 / 3.14159265
		}
		animate.Set(false)
		z.Set(clamp(v))
	})
	var last ui.Point
	box.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			last = ev.Window
			if ev.Clicks == 2 {
				v := z.Peek()
				b := box.Bounds()
				if v.Scale > o.Min {
					v = Zoom{Scale: o.Min, Rotation: v.Rotation}
				} else {
					v.Scale = o.DoubleTap
					v.X = (b.W/2 - ev.X) * (v.Scale - 1)
					v.Y = (b.H/2 - ev.Y) * (v.Scale - 1)
				}
				animate.Set(true)
				z.Set(clamp(v))
			}
		case ui.PointerMove:
			v := z.Peek()
			if v.Scale <= 1 {
				return
			}
			v.X += ev.Window.X - last.X
			v.Y += ev.Window.Y - last.Y
			last = ev.Window
			animate.Set(false)
			z.Set(clamp(v))
		}
	})
	box.Children(func() {
		ui.Box().Style(style.Dynamic(func() style.Attr {
			v := z.Get()
			if v.Scale == 0 {
				v.Scale = 1
			}
			st := style.Of(style.Width(style.Fill), style.Height(style.Fill), style.Translate(v.X, v.Y), style.Scale(v.Scale), style.Rotate(v.Rotation))
			if animate.Get() {
				st = style.Of(st, ui.Animate(settleTransition()))
			}
			return st
		})).Children(content)
	})
	return box
}
