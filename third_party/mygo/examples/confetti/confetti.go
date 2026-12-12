package main

import (
	"math"
	"math/rand/v2"
	"time"

	layout "github.com/egoist/mygo/internal/text"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Options say how a burst of confetti flies, as canvas-confetti's: speeds
// and distances are in DIPs per tick, a sixtieth of a second, as it moves
// its pieces once per animation frame.
type Options struct {
	// Count is how many pieces the burst throws.
	Count int
	// Angle is the direction it throws them, in degrees counterclockwise
	// from the right (90 is up), and Spread how far they stray from it,
	// in degrees.
	Angle, Spread float64
	// StartVelocity is how fast a piece starts, from half of it to one and
	// a half times it; Decay is what its speed keeps every tick.
	StartVelocity, Decay float64
	// Gravity pulls the pieces down 3 DIPs every tick, times Gravity, and
	// Drift moves them sideways.
	Gravity, Drift float64
	// Ticks is how long the pieces last, fading as they go.
	Ticks int
	// X and Y are where the burst starts, as fractions of the window's
	// width and height.
	X, Y float64
	// Colors and Shapes are chosen from at random for each piece.
	Colors []s.Color
	Shapes []Shape
	// Scalar scales the pieces.
	Scalar float64
	// Flat keeps the pieces facing the viewer instead of tumbling.
	Flat bool
}

// Shape is how a piece of confetti looks: a Square, a Circle, a Star, a
// Heart, or Text, an emoji.
type Shape struct {
	kind shapeKind
	text string
}

type shapeKind uint8

const (
	square shapeKind = iota
	circle
	star
	heart
	text
)

var (
	Square = Shape{kind: square}
	Circle = Shape{kind: circle}
	Star   = Shape{kind: star}
	Heart  = Shape{kind: heart}
)

// Text is a piece of confetti showing str, as an emoji.
func Text(str string) Shape { return Shape{kind: text, text: str} }

// defaultColors are canvas-confetti's.
var defaultColors = []s.Color{
	s.Hex("#26ccff"), s.Hex("#a25afd"), s.Hex("#ff5e7e"), s.Hex("#88ff5a"),
	s.Hex("#fcff42"), s.Hex("#ffa62d"), s.Hex("#ff36ff"),
}

// Defaults returns canvas-confetti's options: 50 squares and circles
// thrown up from the middle of the window.
func Defaults() Options {
	return Options{
		Count:         50,
		Angle:         90,
		Spread:        45,
		StartVelocity: 45,
		Decay:         0.9,
		Gravity:       1,
		Ticks:         200,
		X:             0.5,
		Y:             0.5,
		Colors:        defaultColors,
		Shapes:        []Shape{Square, Circle},
		Scalar:        1,
	}
}

// tick is how long canvas-confetti moves its pieces once.
const tick = time.Second / 60

// burst is a burst of confetti in the air. canvas-confetti adds up three
// motions for each piece: a burst that slows down as its speed decays, a
// fall at a steady speed under gravity and drift, which fades it, and a
// spin, seen in a tilted plane, which makes it tumble. Here each piece is
// where they put it at the burst's age, worked out as it is drawn.
type burst struct {
	x, y  float32 // where it starts, in window DIPs
	life  time.Duration
	fallX float32 // how far it falls, in DIPs, over its life
	fallY float32
	ease  ui.Easing // of the pieces' burst
	// pieces are its pieces, and born when it was thrown.
	pieces []piece
	born   time.Time
}

// piece is a piece of confetti in a burst.
type piece struct {
	id    int // its place in the burst
	w, h  float32
	color s.Color
	shape Shape
	// toX and toY are where the burst carries it, and spin how many
	// degrees it turns in its plane, which tilt turns away from the viewer
	// around an axis turned by turn degrees.
	toX, toY   float32
	spin       float32
	tilt, turn float32
}

// newBurst makes a burst starting at (x, y) in window DIPs, thrown at now.
func newBurst(o Options, x, y float32, now time.Time) *burst {
	shapes, colors := o.Shapes, o.Colors
	if len(shapes) == 0 {
		shapes = []Shape{Square, Circle}
	}
	if len(colors) == 0 {
		colors = defaultColors
	}
	ticks := float64(max(o.Ticks, 1))
	b := &burst{
		x:      x,
		y:      y,
		life:   time.Duration(ticks) * tick,
		fallX:  float32(o.Drift * ticks),
		fallY:  float32(3 * o.Gravity * ticks),
		ease:   decayEase(o.Decay, ticks),
		pieces: make([]piece, o.Count),
		born:   now,
	}
	// What the speed adds up to over the ticks, per DIP per tick of the
	// starting speed.
	reach := ticks
	if o.Decay != 1 {
		reach = (1 - math.Pow(o.Decay, ticks)) / (1 - o.Decay)
	}
	angle, spread := o.Angle*math.Pi/180, o.Spread*math.Pi/180
	for i := range b.pieces {
		dir := -angle + spread/2 - rand.Float64()*spread
		speed := o.StartVelocity*0.5 + rand.Float64()*o.StartVelocity
		shape := shapes[rand.IntN(len(shapes))]
		p := piece{
			id:    i,
			color: colors[rand.IntN(len(colors))],
			shape: shape,
			toX:   float32(math.Cos(dir) * speed * reach),
			toY:   float32(math.Sin(dir) * speed * reach),
		}
		sc := float32(o.Scalar)
		switch shape.kind {
		case square:
			p.w, p.h = 10*sc, 10*sc*(0.5+0.4*rand.Float32())
		case circle:
			p.w, p.h = 8*sc, 8*sc
		case star:
			p.w, p.h = 16*sc, 16*sc
		case heart:
			p.w, p.h = 14*sc, 13*sc
		case text:
			p.w, p.h = 12*sc, 12*sc
		}
		if !o.Flat {
			p.tilt = 45 + 40*rand.Float32()
			p.turn = 360 * rand.Float32()
			if shape.kind != circle {
				// About a turn a second, either way, as canvas-confetti
				// turns its pieces' tilt 0.1 radians a tick. A circle looks
				// the same however it spins.
				turns := (0.6 + 0.8*rand.Float64()) * b.life.Seconds()
				if rand.IntN(2) == 0 {
					turns = -turns
				}
				p.spin = float32(turns * 360)
			}
		}
		b.pieces[i] = p
	}
	return b
}

// decayEase is how far a burst has gone, as a fraction of how far it goes,
// t of the way through ticks ticks, its speed keeping decay of itself
// every tick.
func decayEase(decay, ticks float64) ui.Easing {
	if decay == 1 {
		return ui.Linear
	}
	// decay^(t ticks), as an exponential, which is cheaper every frame.
	k := math.Log(decay) * ticks
	total := 1 - math.Exp(k)
	return func(t float32) float32 {
		return float32((1 - math.Exp(k*float64(t))) / total)
	}
}

// draw draws the burst's pieces at now. Each piece spins in its plane,
// which its tilt turns away from the viewer (seen edge on as it spins,
// it tumbles) around an axis turned by its turn, and goes where the burst
// carries it and the fall moves the whole burst, fading.
func (b *burst) draw(p *ui.Painter, now time.Time, shapes *shapeCache) {
	t := min(max(float32(now.Sub(b.born))/float32(b.life), 0), 1)
	fade := 1 - t
	e := b.ease(t)
	fx, fy := b.x+b.fallX*t, b.y+b.fallY*t
	for i := range b.pieces {
		pc := &b.pieces[i]
		m := rotation(pc.spin * t)
		if pc.tilt != 0 {
			// Turned about its horizontal axis, without perspective: it
			// only looks shorter.
			m = m.Then(ui.Matrix{A: 1, D: cos(pc.tilt)}).Then(rotation(pc.turn))
		}
		m.X, m.Y = fx+pc.toX*e, fy+pc.toY*e
		p.Transform(m, func() { pc.paint(p, fade, shapes) })
	}
}

// rotation turns clockwise by degrees, in the window's coordinates.
func rotation(degrees float32) ui.Matrix {
	sn, cs := math.Sincos(float64(degrees) * math.Pi / 180)
	return ui.Matrix{A: float32(cs), B: float32(sn), C: -float32(sn), D: float32(cs)}
}

func cos(degrees float32) float32 { return float32(math.Cos(float64(degrees) * math.Pi / 180)) }

// paint paints what the piece looks like, around (0, 0), its color faded
// by fade.
func (pc *piece) paint(p *ui.Painter, fade float32, shapes *shapeCache) {
	r := ui.Rect{X: -pc.w / 2, Y: -pc.h / 2, W: pc.w, H: pc.h}
	c := pc.color
	c.A = uint8(float32(c.A)*fade + 0.5)
	switch pc.shape.kind {
	case circle:
		p.Fill(r, c, pc.w/2)
	case star:
		p.FillPath(starPath(r), c)
	case heart:
		p.FillPath(heartPath(r), c)
	case text:
		l := shapes.text(p, pc.shape.text, pc.h)
		p.Text(l, -l.Width/2, -l.Height/2, s.RGBA(255, 255, 255, fade))
	default:
		p.Fill(r, c, 0)
	}
}

// shapeCache keeps the emoji shaped, by text and size: the pieces show
// the same few.
type shapeCache struct {
	m map[shapeKey]*layout.Layout
}

type shapeKey struct {
	s    string
	size float32
}

func (c *shapeCache) text(p *ui.Painter, str string, size float32) *layout.Layout {
	k := shapeKey{str, size}
	if l := c.m[k]; l != nil {
		return l
	}
	if c.m == nil {
		c.m = map[shapeKey]*layout.Layout{}
	}
	l := p.ShapeText(str, s.Of(s.FontSize(size), s.LineHeight(1)), 0)
	c.m[k] = l
	return l
}

// starPath is a five-pointed star filling r.
func starPath(r ui.Rect) *ui.Path {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	outer := r.W / 2
	inner := outer * 0.45
	path := &ui.Path{}
	for i := range 10 {
		rad := outer
		if i%2 == 1 {
			rad = inner
		}
		a := -math.Pi/2 + float64(i)*math.Pi/5
		x, y := cx+rad*float32(math.Cos(a)), cy+rad*float32(math.Sin(a))
		if i == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	return path.Close()
}

// heartPath is a heart filling r.
func heartPath(r ui.Rect) *ui.Path {
	x, y, w, h := r.X, r.Y, r.W, r.H
	return (&ui.Path{}).
		MoveTo(x+w/2, y+h).
		CubeTo(x-w*0.15, y+h*0.55, x+w*0.05, y-h*0.1, x+w/2, y+h*0.22).
		CubeTo(x+w*0.95, y-h*0.1, x+w*1.15, y+h*0.55, x+w/2, y+h).
		Close()
}
