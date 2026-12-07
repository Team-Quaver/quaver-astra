package main

import (
	"math/rand/v2"
	"time"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// app is the window's state: the bursts in the air, those still to come,
// and the options of the stage's bursts.
type app struct {
	bursts   []*burst
	emitters []*emitter
	// air is how many pieces are in the air, as the corner tells.
	air *ui.Signal[int]
	// still tells that the desktop asks for less motion, as the last
	// throw found: nothing flies.
	still *ui.Signal[bool]
	// pressed is where the stage was last pressed, in the window.
	pressed ui.Point
	// The stage's options, as its sliders set them.
	count, angle, spread, velocity, decay, gravity, drift, scalar *ui.Signal[float64]
	// The view: its context, the box the pieces fly in, over everything,
	// the loop that moves them, and the emoji shaped.
	c      *ui.Context
	sky    ui.Element
	loop   *ui.FrameLoop
	shapes shapeCache
}

func newApp() *app {
	a := &app{air: ui.NewSignal(0)}
	for _, v := range []**ui.Signal[float64]{&a.count, &a.angle, &a.spread, &a.velocity, &a.decay, &a.gravity, &a.drift, &a.scalar} {
		*v = ui.NewSignal(0.0)
	}
	a.resetOptions()
	return a
}

// resetOptions sets the stage's options as they start: a ring of
// canvas-confetti's default pieces.
func (a *app) resetOptions() {
	d := Defaults()
	a.count.Set(150)
	a.angle.Set(d.Angle)
	a.spread.Set(360)
	a.velocity.Set(30)
	a.decay.Set(d.Decay)
	a.gravity.Set(d.Gravity)
	a.drift.Set(d.Drift)
	a.scalar.Set(d.Scalar)
}

// maxPieces is how many pieces can be in the air: every piece costs each
// frame that paints, so a button pressed again and again lets the oldest,
// most faded pieces go first.
const maxPieces = 1500

// burst throws a burst of confetti as o says, from where its X and Y lie
// in the window.
func (a *app) burst(o Options) {
	b := a.sky.Bounds()
	a.bursts = append(a.bursts, newBurst(o, float32(o.X)*b.W, float32(o.Y)*b.H, a.c.Now()))
	for over := a.inAir() - maxPieces; over > 0; {
		b := a.bursts[0]
		if len(b.pieces) > over {
			b.pieces = b.pieces[over:]
			break
		}
		over -= len(b.pieces)
		a.bursts = a.bursts[1:]
	}
	a.air.Set(a.inAir())
	a.loop.Start()
}

// inAir returns how many pieces are in the air.
func (a *app) inAir() int {
	n := 0
	for _, b := range a.bursts {
		n += len(b.pieces)
	}
	return n
}

// emitter fires n times, every so often, for demos that throw confetti
// for a while.
type emitter struct {
	next  time.Time
	every time.Duration
	i, n  int
	fire  func(i, n int)
}

// repeat calls fire(i, n) n times, now and every d after.
func (a *app) repeat(d time.Duration, n int, fire func(i, n int)) {
	fire(0, n)
	if n > 1 {
		a.emitters = append(a.emitters, &emitter{next: a.c.Now().Add(d), every: d, i: 1, n: n, fire: fire})
		a.loop.Start()
	}
}

// dark reports whether the window's theme is dark, for demos whose white
// pieces would not show on a light background.
func (a *app) dark() bool { return a.c.Theme().Dark }

// preset is one of canvas-confetti's demos.
type preset struct {
	name, about string
	run         func(s *app)
}

var presets = []preset{
	{"Basic Cannon", "One burst, up from below", func(s *app) {
		o := Defaults()
		o.Count, o.Spread, o.Y = 100, 70, 0.6
		s.burst(o)
	}},
	{"Random Direction", "Another angle every time", func(s *app) {
		o := Defaults()
		o.Angle = 55 + rand.Float64()*70
		o.Spread = 50 + rand.Float64()*20
		o.Count = 50 + rand.IntN(50)
		o.Y = 0.6
		s.burst(o)
	}},
	{"Realistic Look", "Five bursts, fast to slow", func(s *app) {
		const total = 200
		fire := func(share float64, change func(o *Options)) {
			o := Defaults()
			o.Count, o.Y = int(total*share), 0.7
			change(&o)
			s.burst(o)
		}
		fire(0.25, func(o *Options) { o.Spread, o.StartVelocity = 26, 55 })
		fire(0.2, func(o *Options) { o.Spread = 60 })
		fire(0.35, func(o *Options) { o.Spread, o.Decay, o.Scalar = 100, 0.91, 0.8 })
		fire(0.1, func(o *Options) { o.Spread, o.StartVelocity, o.Decay, o.Scalar = 120, 25, 0.92, 1.2 })
		fire(0.1, func(o *Options) { o.Spread, o.StartVelocity = 120, 45 })
	}},
	{"Fireworks", "Bursts all around for 5 s", func(s *app) {
		s.repeat(250*time.Millisecond, 20, func(i, n int) {
			for _, x := range [][2]float64{{0.1, 0.3}, {0.7, 0.9}} {
				o := Defaults()
				o.Count = 50 * (n - i) / n
				o.StartVelocity, o.Spread, o.Ticks = 30, 360, 60
				o.X = x[0] + rand.Float64()*(x[1]-x[0])
				o.Y = rand.Float64() - 0.2
				s.burst(o)
			}
		})
	}},
	{"Stars", "Golden stars floating out", func(s *app) {
		s.repeat(100*time.Millisecond, 3, func(int, int) {
			o := Defaults()
			o.Spread, o.Ticks, o.Gravity, o.Decay, o.StartVelocity = 360, 50, 0, 0.94, 30
			o.Colors = []st.Color{st.Hex("#ffe400"), st.Hex("#ffbd00"), st.Hex("#e89400"), st.Hex("#ffca6c"), st.Hex("#fdffb8")}
			o.Count, o.Scalar, o.Shapes = 40, 1.2, []Shape{Star}
			s.burst(o)
			o.Count, o.Scalar, o.Shapes = 10, 0.75, []Shape{Circle}
			s.burst(o)
		})
	}},
	{"Snow", "Flakes drifting down for 8 s", func(s *app) {
		const n = 270
		skew := 1.0
		s.repeat(30*time.Millisecond, n, func(i, n int) {
			left := float64(n-i) / float64(n)
			skew = max(0.8, skew-0.001)
			o := Defaults()
			o.Count, o.StartVelocity, o.Shapes = 1, 0, []Shape{Circle}
			o.Ticks = int(max(200, 500*left))
			o.X, o.Y = rand.Float64(), rand.Float64()*skew-0.2
			o.Colors = []st.Color{st.Hex("#ffffff"), st.Hex("#dbeafe"), st.Hex("#bfdbfe")}
			if !s.dark() {
				o.Colors = []st.Color{st.Hex("#93c5fd"), st.Hex("#bfdbfe"), st.Hex("#cbd5e1")}
			}
			o.Gravity = 0.4 + rand.Float64()*0.2
			o.Scalar = 0.4 + rand.Float64()*0.6
			o.Drift = -0.4 + rand.Float64()*0.8
			s.burst(o)
		})
	}},
	{"School Pride", "Cannons from both sides", func(s *app) {
		s.repeat(25*time.Millisecond, 160, func(int, int) {
			for _, side := range []struct{ angle, x float64 }{{60, 0}, {120, 1}} {
				o := Defaults()
				o.Count, o.Angle, o.Spread, o.X = 2, side.angle, 55, side.x
				o.Colors = []st.Color{st.Hex("#bb0000"), st.Hex("#ffffff")}
				if !s.dark() {
					o.Colors[1] = st.Hex("#1e293b")
				}
				s.burst(o)
			}
		})
	}},
	{"Emoji", "Unicorns and rainbows", func(s *app) {
		s.repeat(100*time.Millisecond, 3, func(int, int) {
			o := Defaults()
			o.Spread, o.Ticks, o.Gravity, o.Decay, o.StartVelocity = 360, 60, 0, 0.96, 20
			o.Shapes, o.Scalar = []Shape{Text("🦄"), Text("🌈")}, 2
			o.Count = 30
			s.burst(o)
			o.Count, o.Flat = 5, true
			s.burst(o)
			o.Count, o.Flat, o.Scalar, o.Shapes = 15, false, 1, []Shape{Circle}
			s.burst(o)
		})
	}},
	{"Hearts", "A shape drawn as a path", func(s *app) {
		s.repeat(100*time.Millisecond, 3, func(int, int) {
			o := Defaults()
			o.Spread, o.Ticks, o.Gravity, o.Decay, o.StartVelocity = 360, 70, 0.3, 0.95, 25
			o.Count, o.Scalar, o.Shapes, o.Flat = 25, 1.5, []Shape{Heart}, true
			o.Colors = []st.Color{st.Hex("#ff4d6d"), st.Hex("#ff758f"), st.Hex("#c9184a"), st.Hex("#ffb3c1")}
			s.burst(o)
		})
	}},
}

var (
	page     = st.Of(st.Width(st.Fill), st.Height(st.Fill), st.Padding(24), st.Gap(20))
	header   = st.Of(st.Direction(st.Horizontal), st.Align(st.End), st.Gap(12))
	heading  = st.Of(st.Gap(4), st.Grow(1))
	title    = st.Of(st.FontSize(28), st.FontWeight(700))
	muted    = st.TextColor(st.Palette.TextMuted)
	small    = st.Of(st.FontSize(12), st.TextColor(st.Palette.TextMuted))
	warning  = st.TextColor(st.Palette.Warning)
	body     = st.Of(st.Direction(st.Horizontal), st.Grow(1), st.Gap(16), st.Align(st.Stretch))
	left     = st.Of(st.Grow(1), st.Gap(16))
	grid     = st.Gap(12)
	gridRow  = st.Of(st.Direction(st.Horizontal), st.Gap(12))
	stage    = st.Of(st.Grow(1), st.Align(st.Center), st.Justify(st.Center), st.Gap(6), st.Cursor(st.CursorPointer))
	bold     = st.FontWeight(700)
	controls = st.Of(st.Width(280), st.NoShrink(true), st.Gap(10), st.Padding(16), st.Radius(12), st.Background(st.Palette.Surface),
		st.BorderWidth(1), st.BorderColor(st.Palette.Border))
	sliderRow   = st.Of(st.Direction(st.Horizontal), st.Gap(8), st.Align(st.Center))
	sliderLabel = st.Of(st.FontSize(12), st.Width(62))
	sliderValue = st.Of(st.FontSize(12), st.Width(40), st.TextAlign(st.End), st.TextColor(st.Palette.TextMuted))
	sky         = st.Of(st.Position(st.Absolute), st.Top(0.01), st.Left(0.01), st.Right(0.01), st.Bottom(0.01))
	// A tile lifts under the pointer and sinks as it presses: a pose,
	// which moves in frames that only paint.
	// As wide as the row each, which shrinks them alike to a third of it.
	tile = st.Of(st.Width(st.Fill), st.Gap(4), st.Padding(12, 14), st.Radius(10), st.BorderWidth(1), st.BorderColor(st.Palette.Border),
		st.Background(st.Palette.Surface), st.Cursor(st.CursorPointer),
		st.Hover(st.Background(st.Palette.SurfaceHover), st.Y(-2)),
		st.Pressed(st.Background(st.Palette.SurfacePressed), st.Scale(0.97)),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}))
)

func (a *app) view() {
	a.c = ui.Current()
	a.still = ui.NewSignal(a.c.Preferences().ReduceMotion)
	a.loop = ui.OnFrame(a.tick)
	a.loop.Stop()
	ui.Column().Style(page).Children(func() {
		ui.Row().Style(header).Children(func() {
			ui.Column().Style(heading).Children(func() {
				ui.Text("Confetti").Style(title)
				ui.Text("canvas-confetti's demos in native UI, every piece drawn anew each frame by one drawing.").Style(muted)
			})
			ui.Textf("%d in the air", a.air).Style(small)
		})
		ui.Show(a.still.Get, func() {
			ui.Text("Confetti rests while the desktop asks for less motion.").Style(warning)
		})
		ui.Row().Style(body).Children(func() {
			ui.Column().Style(left).Children(func() {
				a.presets()
				var st ui.Element
				st = ui.Column().Style(stage).Draw(dashed).OnPointer(func(ev ui.PointerEvent) {
					// A click throws a burst from where it pressed.
					switch ev.Kind {
					case ui.PointerPress:
						a.pressed = ev.Window
					case ui.PointerRelease:
						if st.Bounds().Contains(ev.Window) && a.calm() {
							a.burst(a.custom(a.pressed))
						}
					}
				}).Label("Stage").Children(func() {
					ui.Text("Click anywhere here").Style(bold)
					ui.Text("to throw your burst from the pointer").Style(small)
				})
			})
			a.controls()
		})
	})
	// The pieces fly over everything, from the window's (0, 0), and the
	// pointer goes through them, as through what takes no input.
	a.sky = ui.Box().Style(sky).Draw(func(p *ui.Painter, _ ui.Rect) {
		now := p.Now()
		for _, b := range a.bursts {
			b.draw(p, now, &a.shapes)
		}
	})
}

// calm reports whether things may fly: not while the desktop asks for
// less motion, which it notes.
func (a *app) calm() bool {
	still := a.c.Preferences().ReduceMotion
	a.still.Set(still)
	return !still
}

// tick moves the confetti on to the frame's time: the demos that throw
// confetti for a while throw more, and bursts that faded away go. It runs
// while confetti flies or a demo throws more.
func (a *app) tick(f ui.Frame) bool {
	emitters := a.emitters[:0]
	for _, e := range a.emitters {
		for e.i < e.n && !f.Now.Before(e.next) {
			e.fire(e.i, e.n)
			e.i++
			e.next = e.next.Add(e.every)
		}
		if e.i < e.n {
			emitters = append(emitters, e)
		}
	}
	clear(a.emitters[len(emitters):])
	a.emitters = emitters
	bursts := a.bursts[:0]
	for _, b := range a.bursts {
		if f.Now.Sub(b.born) < b.life {
			bursts = append(bursts, b)
		}
	}
	clear(a.bursts[len(bursts):])
	a.bursts = bursts
	a.air.Set(a.inAir())
	a.sky.Repaint()
	return len(a.bursts) > 0 || len(a.emitters) > 0
}

// dashed draws the stage's dashed outline, its corners rounded 12 DIPs.
func dashed(p *ui.Painter, r ui.Rect) {
	const radius = 12
	// A quarter circle's control points lie k of the radius from its ends.
	const k = 0.5523 * radius
	x0, y0, x1, y1 := r.X+0.5, r.Y+0.5, r.X+r.W-0.5, r.Y+r.H-0.5
	var path ui.Path
	path.MoveTo(x0+radius, y0).LineTo(x1-radius, y0).
		CubeTo(x1-radius+k, y0, x1, y0+radius-k, x1, y0+radius).LineTo(x1, y1-radius).
		CubeTo(x1, y1-radius+k, x1-radius+k, y1, x1-radius, y1).LineTo(x0+radius, y1).
		CubeTo(x0+radius-k, y1, x0, y1-radius+k, x0, y1-radius).LineTo(x0, y0+radius).
		CubeTo(x0, y0+radius-k, x0+radius-k, y0, x0+radius, y0).Close()
	p.StrokePath(path.Cap(ui.ButtCap).Dash(0, 6, 4), 1, p.Theme().Border)
}

// presets builds a tile for each of canvas-confetti's demos, three to a
// row.
func (a *app) presets() {
	ui.Column().Style(grid).Children(func() {
		for row := 0; row < len(presets); row += 3 {
			ui.Row().Style(gridRow).Children(func() {
				for _, p := range presets[row:min(row+3, len(presets))] {
					ui.Column().Style(tile).Role(ui.RoleButton).Label(p.name).OnClick(func() {
						if a.calm() {
							p.run(a)
						}
					}).Children(func() {
						ui.Text(p.name).Style(bold)
						ui.Text(p.about).Style(small)
					})
				}
			})
		}
	})
}

// controls builds the sliders of the stage's bursts.
func (a *app) controls() {
	ui.Column().Style(controls).Children(func() {
		ui.Text("Your burst").Style(bold)
		slider := func(label string, v *ui.Signal[float64], lo, hi float64, format string) {
			ui.Row().Style(sliderRow).Children(func() {
				ui.Text(label).Style(sliderLabel)
				ui.Slider(v, lo, hi).Label(label).Style(st.Grow(1))
				ui.Textf(format, v).Style(sliderValue)
			})
		}
		slider("Count", a.count, 1, 400, "%.0f")
		slider("Angle", a.angle, 0, 360, "%.0f°")
		slider("Spread", a.spread, 0, 360, "%.0f°")
		slider("Velocity", a.velocity, 0, 90, "%.0f")
		slider("Decay", a.decay, 0.8, 0.99, "%.2f")
		slider("Gravity", a.gravity, -1, 3, "%.1f")
		slider("Drift", a.drift, -2, 2, "%.1f")
		slider("Size", a.scalar, 0.4, 3, "%.1f×")
		ui.Spacer()
		ui.Button("Reset").OnClick(a.resetOptions)
	})
}

// custom returns the stage's options for a burst from at, in the window.
func (a *app) custom(at ui.Point) Options {
	o := Defaults()
	o.Count = int(a.count.Peek())
	o.Angle, o.Spread, o.StartVelocity, o.Decay = a.angle.Peek(), a.spread.Peek(), a.velocity.Peek(), a.decay.Peek()
	o.Gravity, o.Drift, o.Scalar = a.gravity.Peek(), a.drift.Peek(), a.scalar.Peek()
	b := a.sky.Bounds()
	o.X, o.Y = float64(at.X/b.W), float64(at.Y/b.H)
	return o
}
