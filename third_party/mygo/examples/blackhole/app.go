package main

import (
	_ "embed"
	"math"
	"time"

	"github.com/egoist/mygo/internal/text"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

var (
	//go:embed blackhole.kage
	holeSource string
	//go:embed bloom.kage
	bloomSource string
	//go:embed post.kage
	postSource string

	hole  = shader.MustCompile(holeSource)
	bloom = shader.MustCompile(bloomSource)
	post  = shader.MustCompile(postSource)
)

const (
	// The camera's distances from the hole, in its radii: nearest, at
	// rest and farthest (within the shader's escape, 42); and its pitch's
	// bounds, short of the poles.
	near, rest, far = 8, 22, 36
	maxPitch        = 1.4
	// orbitSpeed is how fast the camera circles on its own, in radians a
	// second, and settle how quickly a throw slows to it, a second.
	orbitSpeed, settle = 0.025, 1.2
	// The scene's resolution, a fraction of the window's pixels across,
	// from minQuality up: it drops by a step while frames come later than
	// slowFrame, and rises once they come sooner than fastFrame for a
	// while. The glow renders at glowScale of it.
	minQuality, qualityStep = 0.5, 0.125
	slowFrame, fastFrame    = 1.0 / 50, 1.0 / 90
	glowScale               = 4
)

var (
	white = s.RGBA(255, 255, 255, 0.92)
	muted = s.RGBA(255, 255, 255, 0.5)

	page = s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.End),
		s.Padding(0, 28, 26, 30), s.Background(s.RGB(0, 0, 0)), s.Cursor(s.CursorGrab))
	dragging = s.Of(page, s.Cursor(s.CursorGrabbing))
	title    = s.Of(s.FontSize(22), s.FontWeight(600), s.TextColor(white))
	small    = s.Of(s.FontSize(12), s.TextColor(muted))
)

// app is the window's state.
type app struct {
	cam camera
	// time is the disk's clock, which stands still while the desktop asks
	// for less motion.
	time float64
	// The pointer's drag: whether the primary button is down, where it
	// last was and when; touched tells that the user moved the camera,
	// and the hint fades.
	down         *ui.Signal[bool]
	lastX, lastY float32
	lastMove     time.Time
	touched      bool
	hint         *ui.Signal[float32]
	// The passes' canvases: the scene, a fraction (quality) of the
	// window's pixels across, and its glow; frame is how long frames
	// take, smoothed, and slow and fast how long they took longer or
	// shorter than they should.
	scene, glow       *ui.Canvas
	quality           float64
	frame, slow, fast float64
	// loop moves the scene on, frame after frame, while it moves, and
	// paints root's drawing anew; c is the window's context.
	loop *ui.FrameLoop
	root ui.Element
	c    *ui.Context
	// cpu is set while the window draws on the CPU, which shows a note
	// instead of the scene: nothing moves.
	cpu  bool
	note *text.Layout

	values                                           *shader.Values
	timeVar, eyeVar, rightVar, upVar, fwdVar, focVar shader.Uniform
	postValues                                       *shader.Values
	postTime                                         shader.Uniform
}

func newApp() *app {
	return &app{
		cam:     camera{yaw: 0.6, pitch: 0.1, dist: rest, spinYaw: orbitSpeed},
		down:    ui.NewSignal(false),
		hint:    ui.NewSignal(float32(1)),
		quality: 1, frame: 1.0 / 60,
		values:  hole.NewValues(),
		timeVar: hole.Uniform("Time"), eyeVar: hole.Uniform("Eye"), rightVar: hole.Uniform("Right"),
		upVar: hole.Uniform("Up"), fwdVar: hole.Uniform("Forward"), focVar: hole.Uniform("Focal"),
		postValues: post.NewValues(), postTime: post.Uniform("Time"),
	}
}

func (a *app) view() {
	a.c = ui.Current()
	a.root = ui.Row().Style(s.Dynamic(func() s.Attr {
		if a.down.Get() {
			return dragging
		}
		return page
	})).Draw(a.draw).OnPointer(a.pointer).OnScroll(a.scroll).Children(func() {
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text("Gargantua").Style(title)
			ui.Text("A black hole, its light traced through gravity by shaders written in Go").Style(small)
		})
		ui.Spacer()
		ui.Text("Drag to orbit · Scroll to zoom").Style(s.Dynamic(func() s.Attr {
			return s.Of(small, s.Opacity(a.hint.Get()))
		}))
	})
	a.loop = ui.OnFrame(a.tick)
}

// tick moves the scene on to the frame's time, and paints it anew; it
// runs while the scene moves.
func (a *app) tick(f ui.Frame) bool {
	reduce := a.c.Preferences().ReduceMotion
	dt := min(f.Delta.Seconds(), 0.1)
	if !reduce {
		a.time += dt
	}
	a.step(dt, reduce)
	a.root.Repaint()
	return !a.cpu && (!reduce || a.down.Peek() || a.cam.spinning() || (a.touched && a.hint.Peek() > 0))
}

// move moves the camera, and has the scene move on.
func (a *app) move() {
	a.touched = true
	if !a.loop.Running() {
		a.loop.Start()
	}
}

// draw draws the scene in its three passes.
func (a *app) draw(p *ui.Painter, r ui.Rect) {
	was := a.cpu
	if a.cpu = !p.Accelerated(); a.cpu {
		// Seconds a frame on the CPU: the scene needs a GPU.
		if a.note == nil {
			a.note = p.ShapeText("The black hole draws on a GPU.", s.FontSize(15), 0)
		}
		p.Text(a.note, r.X+30, r.Y+60, muted)
		return
	}
	if was {
		// The GPU came back.
		a.loop.Start()
	}
	scale := float64(p.Scale())
	w := max(1, int(math.Round(float64(r.W)*scale*a.quality)))
	h := max(1, int(math.Round(float64(r.H)*scale*a.quality)))
	a.scene = sized(a.scene, w, h)
	a.glow = sized(a.glow, max(1, w/glowScale), max(1, h/glowScale))

	eye, right, up, forward := a.cam.axes()
	a.values.Float(a.timeVar, float32(a.time)).Float(a.focVar, focal)
	for _, v := range [...]struct {
		u shader.Uniform
		d vec3
	}{{a.eyeVar, eye}, {a.rightVar, right}, {a.upVar, up}, {a.fwdVar, forward}} {
		x := v.d.f32()
		a.values.Vec3(v.u, x[0], x[1], x[2])
	}
	a.scene.Draw(p, func(cp *ui.Painter) {
		hole.Draw(cp, ui.Rect{W: float32(w), H: float32(h)}, shader.Options{Values: a.values})
	})
	gw, gh := a.glow.Size()
	a.glow.Draw(p, func(cp *ui.Painter) {
		bloom.Draw(cp, ui.Rect{W: float32(gw), H: float32(gh)}, shader.Options{Images: [4]*ui.Bitmap{a.scene.Bitmap()}})
	})
	post.Draw(p, r, shader.Options{
		Values: a.postValues.Float(a.postTime, float32(a.time)),
		Images: [4]*ui.Bitmap{a.scene.Bitmap(), a.glow.Bitmap()},
	})
}

// sized returns cv, or a canvas of w×h pixels where cv is not one.
func sized(cv *ui.Canvas, w, h int) *ui.Canvas {
	if cv != nil {
		if cw, ch := cv.Size(); cw == w && ch == h {
			return cv
		}
	}
	return ui.NewCanvas(w, h)
}

// step moves the camera on by dt seconds, fades the hint once the user
// moved it, and fits the resolution to how fast frames come.
func (a *app) step(dt float64, reduce bool) {
	cam := &a.cam
	if !a.down.Peek() {
		goal := orbitSpeed
		if reduce {
			goal = 0
		}
		k := 1 - math.Exp(-dt*settle)
		cam.spinYaw += (goal - cam.spinYaw) * k
		cam.spinPitch -= cam.spinPitch * min(1, 2*k)
		cam.yaw += cam.spinYaw * dt
		cam.pitch = clamp(cam.pitch+cam.spinPitch*dt, -maxPitch, maxPitch)
	}
	if h := a.hint.Peek(); a.touched && h > 0 {
		a.hint.Set(max(0, h-float32(dt)/0.6))
	}

	if dt <= 0 {
		return
	}
	a.frame += (dt - a.frame) * 0.1
	if a.frame > slowFrame {
		a.slow += dt
	} else {
		a.slow = 0
	}
	if a.frame < fastFrame {
		a.fast += dt
	} else {
		a.fast = 0
	}
	switch {
	case a.slow > 0.5 && a.quality > minQuality:
		a.quality = max(minQuality, a.quality-qualityStep)
		a.slow, a.frame = 0, fastFrame
	case a.fast > 3 && a.quality < 1:
		a.quality = min(1, a.quality+qualityStep)
		a.fast = 0
	}
}

// spinning reports whether the camera still turns on its own.
func (c *camera) spinning() bool {
	return math.Abs(c.spinYaw) > 1e-3 || math.Abs(c.spinPitch) > 1e-3
}

// pointer takes the pointer's drags: a drag turns the camera around the
// hole, and a throw keeps it turning, slowing down to its own orbit.
func (a *app) pointer(ev ui.PointerEvent) {
	cam := &a.cam
	now := a.c.Now()
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		a.down.Set(true)
		a.move()
		a.lastX, a.lastY, a.lastMove = ev.X, ev.Y, now
		cam.spinYaw, cam.spinPitch = 0, 0
	case ui.PointerMove:
		if !a.down.Peek() {
			return
		}
		dt := max(now.Sub(a.lastMove).Seconds(), 1.0/240)
		dyaw, dpitch := -float64(ev.X-a.lastX)*0.005, float64(ev.Y-a.lastY)*0.004
		cam.yaw += dyaw
		cam.pitch = clamp(cam.pitch+dpitch, -maxPitch, maxPitch)
		// The throw: the drag's speed, smoothed over its last moves.
		k := min(1, dt/0.06)
		cam.spinYaw += (dyaw/dt - cam.spinYaw) * k
		cam.spinPitch += (dpitch/dt - cam.spinPitch) * k
		a.lastX, a.lastY, a.lastMove = ev.X, ev.Y, now
	case ui.PointerRelease, ui.PointerCancel:
		if !a.down.Peek() {
			return
		}
		a.down.Set(false)
		if now.Sub(a.lastMove) > 80*time.Millisecond {
			// Held still before letting go: no throw.
			cam.spinYaw, cam.spinPitch = 0, 0
		}
	}
}

// scroll comes closer to the hole, or goes farther.
func (a *app) scroll(ev ui.ScrollEvent) bool {
	_, dy := ev.Distance()
	a.cam.dist = clamp(a.cam.dist*math.Exp(float64(dy)*0.003), near, far)
	a.move()
	return true
}

func clamp(x, lo, hi float64) float64 { return max(lo, min(hi, x)) }
