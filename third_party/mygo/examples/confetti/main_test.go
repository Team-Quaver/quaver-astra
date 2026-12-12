package main

import (
	"image/color"
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A demo throws its pieces, which fly while the window draws frames and
// go once they faded; the stage throws a burst of its own from the
// pointer.
func TestBursts(t *testing.T) {
	s := newApp()
	tt := ui.NewTester(s.view, windowW, windowH)
	if tt.Animating() {
		t.Fatal("frames before anything flies")
	}

	if err := tt.Click("Basic Cannon"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if s.inAir() != 100 || !tt.HasText("100 in the air") || !tt.Animating() {
		t.Fatalf("%d pieces after Basic Cannon, want 100", s.inAir())
	}
	tt.Advance(200 * tick)
	if len(s.bursts) != 0 || !tt.HasText("0 in the air") {
		t.Errorf("%d bursts after they faded, want 0", len(s.bursts))
	}
	if tt.Animating() || tt.FrameRequested() {
		t.Error("frames once the confetti went")
	}

	r, ok := tt.Find("Click anywhere here")
	if !ok {
		t.Fatal("no stage")
	}
	tt.ClickAt(ui.Point{X: r.X, Y: r.Y + 100})
	if s.inAir() != 150 {
		t.Fatalf("%d pieces after clicking the stage, want 150", s.inAir())
	}
	if b := s.bursts[0]; math.Abs(float64(b.x-r.X)) > 1 || math.Abs(float64(b.y-r.Y-100)) > 1 {
		t.Errorf("the burst starts at %.0f, %.0f, want the pointer at %.0f, %.0f", b.x, b.y, r.X, r.Y+100)
	}
}

// Pressing a demo again and again lets the oldest pieces go first.
func TestMaxPieces(t *testing.T) {
	s := newApp()
	tt := ui.NewTester(s.view, windowW, windowH)
	for range 8 {
		if err := tt.Click("Realistic Look"); err != nil {
			t.Fatal(err)
		}
	}
	// Realistic Look throws five bursts, of 50, 40, 70, 20 and 20 pieces:
	// the first two go, and 10 pieces of the third.
	if s.inAir() != maxPieces || len(s.bursts[0].pieces) != 60 || s.bursts[0].pieces[0].id != 10 {
		t.Errorf("%d pieces after 1600 thrown, want the last %d", s.inAir(), maxPieces)
	}
}

// Fireworks fire two bursts now and two more every 250 ms for 5 seconds.
func TestFireworks(t *testing.T) {
	s := newApp()
	tt := ui.NewTester(s.view, windowW, windowH)

	if err := tt.Click("Fireworks"); err != nil {
		t.Fatal(err)
	}
	if s.inAir() != 100 || len(s.emitters) != 1 {
		t.Fatalf("%d pieces and %d emitters after Fireworks, want 100 and 1", s.inAir(), len(s.emitters))
	}
	tt.Advance(250*time.Millisecond - 16*time.Millisecond)
	if s.inAir() != 100+2*(50*19/20) {
		t.Errorf("%d pieces 250 ms in, want %d", s.inAir(), 100+2*(50*19/20))
	}
	tt.Advance(5 * time.Second)
	if len(s.emitters) != 0 {
		t.Errorf("%d emitters after 5 s, want 0", len(s.emitters))
	}
}

// While the desktop asks for less motion, nothing flies.
func TestReduceMotion(t *testing.T) {
	s := newApp()
	tt := ui.NewTester(s.view, windowW, windowH)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if !tt.HasText("Confetti rests while the desktop asks for less motion.") {
		t.Error("no notice as the desktop asks for less motion, before a throw")
	}
	if err := tt.Click("Realistic Look"); err != nil {
		t.Fatal(err)
	}
	if s.inAir() != 0 || !tt.HasText("Confetti rests while the desktop asks for less motion.") {
		t.Errorf("%d pieces with less motion, want 0", s.inAir())
	}
}

// A burst's easing goes from 0 to 1, fast at first as its speed decays.
func TestDecayEase(t *testing.T) {
	ease := decayEase(0.9, 200)
	if ease(0) != 0 || math.Abs(float64(ease(1)-1)) > 1e-6 {
		t.Errorf("ease(0) = %v, ease(1) = %v", ease(0), ease(1))
	}
	// After 10 ticks, 1 - 0.9^10 of the way.
	if got, want := ease(10.0/200), 1-math.Pow(0.9, 10); math.Abs(float64(got)-want) > 1e-4 {
		t.Errorf("ease after 10 ticks = %v, want %v", got, want)
	}
}

// Confetti in the air paints its drawing anew each frame and nothing
// else: no view built, nothing laid out; nothing reads a signal
// untracked.
func TestFramesOnlyPaint(t *testing.T) {
	s := newApp()
	tt := ui.NewTester(s.view, windowW, windowH)
	if err := tt.Click("Basic Cannon"); err != nil {
		t.Fatal(err)
	}
	// The tile under the pointer settles.
	tt.MoveTo(ui.Point{X: 1, Y: windowH - 1})
	tt.Advance(time.Second)
	before := tt.Stats()
	tt.Frame()
	d := tt.Stats()
	// The drawing, and the root on the way to it.
	if s.inAir() == 0 || d.Measured != before.Measured || d.Arranged != before.Arranged || d.Painted-before.Painted > 2 {
		t.Errorf("a frame of confetti measured %d, arranged %d and painted %d nodes",
			d.Measured-before.Measured, d.Arranged-before.Arranged, d.Painted-before.Painted)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

// A piece is drawn where its burst carries it: it starts where the burst
// does, and its color fades as it falls.
func TestDraw(t *testing.T) {
	o := Defaults()
	o.Count, o.Shapes, o.Flat, o.Gravity, o.StartVelocity = 1, []Shape{Square}, true, 0, 0
	o.Colors = []s.Color{s.RGB(255, 0, 0)}
	now := time.Unix(100, 0)
	b := newBurst(o, 50, 50, now)
	var shapes shapeCache
	render := func(at time.Time) color.RGBA {
		img := ui.Render(func() {
			ui.Current().Root().Style(s.Background(s.RGB(255, 255, 255)))
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, _ ui.Rect) { b.draw(p, at, &shapes) })
		}, 100, 100, 1)
		return img.RGBAAt(50, 50)
	}
	if c := render(now); c != (color.RGBA{255, 0, 0, 255}) {
		t.Errorf("thrown, the piece shows %v", c)
	}
	if c := render(now.Add(b.life / 2)); c.G < 100 || c.G > 155 || c.R != 255 {
		t.Errorf("halfway, the piece shows %v, want it half faded", c)
	}
}
