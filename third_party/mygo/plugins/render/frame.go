package render

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A Frame is the frame of a composition a view shows: its index, counted
// from 0 at the start of the composition, or of the sequence showing the
// view (Sequence, Shift), of Count frames at FPS frames a second.
//
// A view runs once, as every view of package ui does, and follows the
// frame as it follows signals: what it shows of the frame it reads in a
// binding, which runs again for each frame made.
//
//	ui.Text("Hello").Style(s.Dynamic(func() s.Attr {
//		return s.Opacity(float32(f.Interpolate([]float64{0, 20}, []float64{0, 1})))
//	}))
//
// Interpolate and Spring turn the frame into positions, opacities and
// colors, and Sequence shows a part of the video during some of its
// frames. ui's own animations (a Transition) move with the video's clock
// too, from what the frames before showed.
type Frame struct {
	// Count is the frames of the composition or sequence.
	Count int
	// FPS is the frames a second.
	FPS float64

	// s is the render the frame is of, nil for a Frame made by hand
	// (FrameAt), whose index and sub are its own.
	s     *session
	index int
	sub   float64
	// up is the frame this one is a part of (Shift, Loop), which it maps
	// with from and loop: its index is up's minus from, modulo loop when
	// loop is more than 0.
	up         *Frame
	from, loop int
}

// position is where a render is: the frame of the composition it makes,
// and how far, in frames, the time it makes it at is from the frame's,
// below 0 while motion blur samples the shutter's time.
type position struct {
	index int
	sub   float64
}

// FrameAt returns frame index of count at fps frames a second, as a view
// is shown it alone, for tests and for Interpolate's maths.
func FrameAt(index, count int, fps float64) Frame {
	return Frame{index: index, Count: count, FPS: fps}
}

// at returns the frame's index and its fraction: read from the render as
// a signal is, so that what reads it in a binding follows it.
func (f Frame) at() (int, float64) {
	if f.up == nil {
		if f.s == nil {
			return f.index, f.sub
		}
		p := f.s.pos.Get()
		return p.index, p.sub
	}
	i, sub := f.up.at()
	g := i - f.from
	if f.loop > 0 {
		g = ((g % f.loop) + f.loop) % f.loop
		if g == 0 && sub < 0 && i-f.from != 0 {
			// A sample just before the loop starts again is at its end.
			g = f.loop
		}
	}
	return g, sub
}

// Index returns the frame's index, from 0.
func (f Frame) Index() int {
	i, _ := f.at()
	return i
}

// Exact returns where the frame is, in frames: Index, or a fraction
// before it while motion blur samples the time the shutter is open
// before the frame (Composition.MotionBlur). What moves with Exact,
// Seconds, Time, Interpolate and Spring blurs; what moves with Index,
// a whole number, does not.
func (f Frame) Exact() float64 {
	i, sub := f.at()
	return float64(i) + sub
}

// Time returns how long after the start of the composition, or sequence,
// the frame shows.
func (f Frame) Time() time.Duration {
	return time.Duration(math.Round(f.Exact() * float64(time.Second) / f.fps()))
}

// Seconds returns Time in seconds.
func (f Frame) Seconds() float64 { return f.Exact() / f.fps() }

// Progress returns how far into its Count frames the frame is: 0 for the
// first, 1 for the last.
func (f Frame) Progress() float64 {
	if f.Count <= 1 {
		return 1
	}
	return min(max(f.Exact()/float64(f.Count-1), 0), 1)
}

func (f Frame) fps() float64 {
	if f.FPS > 0 {
		return f.FPS
	}
	return defaultFPS
}

// Frames returns how many frames d lasts at the frame's FPS, rounded.
func (f Frame) Frames(d time.Duration) int {
	return int(math.Round(d.Seconds() * f.fps()))
}

// Shift returns the frame as a sequence of count frames starting at from
// sees it: its Index is f.Index()-from, and it Shows within 0 and count.
// A count of 0 or less lasts to the end of f's.
func (f Frame) Shift(from, count int) Frame {
	if count <= 0 {
		count = f.Count - from
	}
	up := f
	return Frame{Count: count, FPS: f.FPS, s: f.s, up: &up, from: from}
}

// Shows reports whether the frame is within its Count, as the frame of a
// sequence (Shift) is while the sequence plays.
func (f Frame) Shows() bool {
	i := f.Index()
	return i >= 0 && i < f.Count
}

// Loop returns the frame as a sequence of count frames playing again and
// again sees it: Index is f.Index() modulo count.
func (f Frame) Loop(count int) Frame {
	if count <= 0 {
		panic("render: Loop takes a positive count")
	}
	up := f
	return Frame{Count: count, FPS: f.FPS, s: f.s, up: &up, loop: count}
}

// Sequence shows view during count frames from from, given the frame as
// the sequence sees it (Shift), in a layer that fills the parent, above
// the layers before it, as video editors stack clips. A count of 0 or
// less lasts to the end of f's. view runs as the sequence starts showing,
// and what it made goes as it stops; the layer stays in the layout
// meanwhile, empty.
func (f Frame) Sequence(from, count int, view func(f Frame)) {
	g := f.Shift(from, count)
	Layer().Children(func() {
		ui.Show(g.Shows, func() { view(g) })
	})
}

// layer is the style of Layer.
var layer = style.Of(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0))

// Layer returns a box filling its parent, laid out apart from its
// siblings, over those before it: for what overlaps, as the layers of a
// video.
func Layer() ui.Element {
	return ui.Box().BaseStyle(layer)
}

// Interpolate maps f.Exact() from the frames in to the values out, as the
// package's Interpolate does.
func (f Frame) Interpolate(in, out []float64, o ...Interpolation) float64 {
	return Interpolate(f.Exact(), in, out, o...)
}

// Spring returns where a spring of o going from 0 to 1, starting at the
// first frame, is at this one: 0 at the start, past 1 where it
// overshoots, 1 once it rests (ui.SpringOptions.Progress). ui.Smooth,
// ui.Snappy and ui.Bouncy have the springs of ui's animations.
func (f Frame) Spring(o ui.SpringOptions) float64 {
	return o.Progress(f.Time())
}

// SpringIn returns where a spring of o is at this frame, as Spring does,
// its time stretched or shrunk so that it comes to rest in frames frames
// (ui.SpringOptions.SettleTime).
func (f Frame) SpringIn(o ui.SpringOptions, frames int) float64 {
	if frames <= 0 {
		return 1
	}
	settle := o.SettleTime()
	t := time.Duration(float64(settle) * f.Exact() / float64(frames))
	return o.Progress(t)
}

// Extrapolate says what Interpolate returns outside the range of its
// input.
type Extrapolate uint8

const (
	// Clamp keeps the value at the end of the output range.
	Clamp Extrapolate = iota
	// Extend goes on as the nearest segment goes.
	Extend
	// Identity returns the input.
	Identity
)

// Interpolation describes how Interpolate goes from value to value: along
// Easing, linear when nil, between each two, and Left and Right before
// and after the input's range, Clamp by default.
type Interpolation struct {
	Easing      ui.Easing
	Left, Right Extrapolate
}

// Interpolate maps x from the increasing values in to those of out, of
// the same length, two at least: between in[i] and in[i+1] it goes from
// out[i] to out[i+1] along o's Easing. A view fades in over its first
// half second with
//
//	opacity := f.Interpolate([]float64{0, 15}, []float64{0, 1})
func Interpolate(x float64, in, out []float64, o ...Interpolation) float64 {
	if len(in) < 2 || len(in) != len(out) {
		panic("render: Interpolate takes as many inputs as outputs, two at least")
	}
	for i := 1; i < len(in); i++ {
		if !(in[i] > in[i-1]) {
			panic("render: Interpolate's inputs must increase")
		}
	}
	var opt Interpolation
	if len(o) > 0 {
		opt = o[0]
	}
	if x < in[0] {
		switch opt.Left {
		case Clamp:
			return out[0]
		case Identity:
			return x
		}
	}
	last := len(in) - 1
	if x > in[last] {
		switch opt.Right {
		case Clamp:
			return out[last]
		case Identity:
			return x
		}
	}
	i := 0
	for i < last-1 && x > in[i+1] {
		i++
	}
	t := (x - in[i]) / (in[i+1] - in[i])
	if opt.Easing != nil && t >= 0 && t <= 1 {
		t = float64(opt.Easing(float32(t)))
	}
	return out[i] + t*(out[i+1]-out[i])
}

// InterpolateColor maps x from in to the colors out as Interpolate maps
// it to numbers, mixing them in sRGB, outside in's range clamped.
func InterpolateColor(x float64, in []float64, out []style.Color, o ...Interpolation) style.Color {
	if len(in) < 2 || len(in) != len(out) {
		panic("render: InterpolateColor takes as many inputs as outputs, two at least")
	}
	idx := make([]float64, len(in))
	for i := range idx {
		idx[i] = float64(i)
	}
	var opt Interpolation
	if len(o) > 0 {
		opt = o[0]
	}
	// Where x is, in segments: the easing applies within one.
	p := Interpolate(x, in, idx, Interpolation{Easing: opt.Easing})
	i := min(int(p), len(out)-2)
	return out[i].Mix(out[i+1], float32(p-float64(i)))
}
