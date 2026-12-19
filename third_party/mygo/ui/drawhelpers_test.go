package ui

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// ParsePath reads SVG path data: absolute and relative commands, implicit
// lines after a move, smooth curves, arcs, and numbers run together.
func TestParsePath(t *testing.T) {
	for _, c := range []struct {
		d    string
		want Rect
	}{
		{"M10 20 L30 40 H50 V60 Z", Rect{10, 20, 40, 40}},
		{"m10 20 l20 20 h20 v20 z", Rect{10, 20, 40, 40}},
		{"M0 0 10 10 20 0", Rect{0, 0, 20, 10}},
		{"M0,0L-5-5", Rect{-5, -5, 5, 5}},
		{"M0 0 C0 10 10 10 10 0 S20-10 20 0", Rect{0, -10, 20, 20}},
		// The cubic curves' control points, two thirds of the way to the
		// quadratic ones.
		{"M0 0 Q5 10 10 0 T20 0", Rect{0, -20.0 / 3, 20, 40.0 / 3}},
		{"M0 0 A10 10 0 0 1 20 0", Rect{0, -10, 20, 10}},
		{"M.5.5l1e1 0", Rect{0.5, 0.5, 10, 0}},
	} {
		p, err := ParsePath(c.d)
		if err != nil {
			t.Errorf("%q: %v", c.d, err)
			continue
		}
		b := p.Bounds()
		for i, v := range [4]float32{b.X - c.want.X, b.Y - c.want.Y, b.W - c.want.W, b.H - c.want.H} {
			if math.Abs(float64(v)) > 0.2 {
				t.Errorf("%q: bounds %v, want %v (%d)", c.d, b, c.want, i)
				break
			}
		}
	}
	if p, err := ParsePath(""); err != nil || len(p.ops) != 0 {
		t.Errorf("empty data: %d commands, %v", len(p.ops), err)
	}
	// In error, the path up to the error, as SVG draws it.
	for _, d := range []string{"M0 0 L10 10 L20", "M0 0 L10 10 x", "L10 10", "M0 0 L10 10 Z 5"} {
		p, err := ParsePath(d)
		if err == nil || !strings.HasPrefix(err.Error(), "svg: path data: ") {
			t.Errorf("%q: error %v", d, err)
			continue
		}
		if want := map[bool]int{true: 0, false: 2}[d[0] == 'L']; len(p.ops) < want {
			t.Errorf("%q: %d commands before the error", d, len(p.ops))
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("MustParsePath took data in error")
		}
	}()
	MustParsePath("M0 0 L")
}

// A path parsed fills, strokes and trims as one built.
func TestParsedPathDraws(t *testing.T) {
	built := func() *Path { return (&Path{}).MoveTo(10, 10).LineTo(90, 10).CubeTo(90, 60, 40, 90, 10, 90).Close() }
	parsed := func() *Path { return MustParsePath("M10 10H90C90 60 40 90 10 90Z") }
	// The paths made at each paint: Trim trims the path it is called on,
	// and a frame paints again when the mask atlas makes room.
	render := func(path func() *Path) []byte {
		return Render(func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Draw(func(pt *Painter, r Rect) {
				pt.FillPath(path(), style.RGB(0, 0, 255))
				pt.StrokePath(path().Trim(0, 0.5), 3, style.RGB(255, 0, 0))
			})
		}, 100, 100, 1).Pix
	}
	if a, b := render(built), render(parsed); string(a) != string(b) {
		t.Error("the parsed path draws apart from the same path built")
	}
}

// The transform helpers map points as their names say, and compose.
func TestTransformHelpers(t *testing.T) {
	apply := func(m Matrix, x, y float32) (float32, float32) {
		w := m.G*x + m.H*y + 1
		return (m.A*x + m.C*y + m.X) / w, (m.B*x + m.D*y + m.Y) / w
	}
	near := func(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-4 }
	for _, c := range []struct {
		name         string
		m            Matrix
		x, y, wx, wy float32
	}{
		{"translation", Translation(3, -4), 1, 1, 4, -3},
		{"scaling", Scaling(2, 3), 1, 1, 2, 3},
		{"rotation", Rotation(90), 1, 0, 0, 1}, // clockwise, y down
		{"skewing", Skewing(45, 0), 0, 1, 1, 1},
		{"around", Rotation(180).Around(10, 10), 12, 10, 8, 10},
		{"then", Scaling(2, 2).Then(Translation(5, 0)), 1, 1, 7, 2},
	} {
		if x, y := apply(c.m, c.x, c.y); !near(x, c.wx) || !near(y, c.wy) {
			t.Errorf("%s: (%v, %v) goes to (%v, %v), want (%v, %v)", c.name, c.x, c.y, x, y, c.wx, c.wy)
		}
	}
}

// StrokeDashed paints a dashed border; DrawOver paints after the
// element's children, Draw before them.
func TestStrokeDashedAndDrawOver(t *testing.T) {
	red, blue := style.RGB(255, 0, 0), style.RGB(0, 0, 255)
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(60)).
			Draw(func(p *Painter, r Rect) { p.StrokeDashed(r, red, 6, 2) }).
			DrawOver(func(p *Painter, r Rect) { p.Fill(Rect{r.X, r.Y, 10, 10}, blue, 0) }).
			Children(func() {
				Box().Style(style.Width(40), style.Height(40), style.Background(style.RGB(0, 255, 0)))
			})
	}, 200, 100)
	var dashed, child, over = -1, -1, -1
	for i, op := range tt.scene().Ops {
		switch {
		case op.Kind == scene.OpFill && op.Dashed && op.BorderColor == sceneColor(red):
			dashed = i
		case op.Kind == scene.OpFill && op.Color == sceneColor(style.RGB(0, 255, 0)):
			child = i
		case op.Kind == scene.OpFill && op.Color == sceneColor(blue):
			over = i
		}
	}
	if dashed < 0 || child < 0 || over < 0 || !(dashed < child && child < over) {
		t.Errorf("ops at %d (dashed), %d (child), %d (over)", dashed, child, over)
	}
	// The dashes show: some pixels of the top edge are red, some are not.
	img := tt.Image()
	reds := 0
	for x := 10; x < 90; x++ {
		if c := img.RGBAAt(x, 0); c.R > 200 && c.G < 80 {
			reds++
		}
	}
	if reds == 0 || reds > 70 {
		t.Errorf("%d of 80 pixels along the top edge are red", reds)
	}
}

// AnimationFrameRate paints a drawing again at the rate asked for,
// rounded to what the display shows evenly, and tells the display to
// refresh as often while nothing else moves.
func TestAnimationFrameRate(t *testing.T) {
	var fps float32
	full := false
	draws := 0
	tt := newTesterWith(func(h *testHost) { h.hz = 120 }, func() {
		Box().Style(style.Width(100), style.Height(20)).Draw(func(p *Painter, r Rect) {
			draws++
			if fps > 0 {
				p.AnimationFrameRate(fps)
			}
		})
		Box().Style(style.Width(10), style.Height(10)).Draw(func(p *Painter, r Rect) {
			if full {
				p.AnimationFrame()
			}
		})
	}, 200, 100)
	// paints returns how many of n refreshes of a display of hz paint the
	// drawing, after it asked for a rate.
	paints := func(hz float32, n int) int {
		tt.h.hz = hz
		tt.e.mark(tt.e.root, dirtyPaint)
		tt.e.markTree(tt.e.root, dirtyPaint)
		tt.Advance(0)
		start := draws
		step := time.Duration(float64(time.Second) / float64(hz))
		for range n {
			tt.now = tt.now.Add(step)
			tt.h.clock = tt.now
			tt.e.runTimers(tt.now)
			tt.e.frame(tt.now)
		}
		return draws - start
	}
	for _, c := range []struct {
		hz, fps float32
		every   int
		told    float32
	}{
		{120, 60, 2, 60},
		{120, 50, 2, 60}, // what the display shows evenly, at least as many
		{120, 30, 4, 30},
		{120, 120, 1, 0},
		{60, 30, 2, 30},
	} {
		fps = c.fps
		if got, want := paints(c.hz, 24), 24/c.every; got < want-1 || got > want {
			t.Errorf("at %v Hz asking for %v: painted %d of 24 refreshes, want %d", c.hz, c.fps, got, want)
		}
		if tt.h.frameRate != c.told {
			t.Errorf("at %v Hz asking for %v: told the surface %v frames a second, want %v", c.hz, c.fps, tt.h.frameRate, c.told)
		}
	}
	// Another drawing asking for the display's rate: the surface is told
	// of the display's own.
	fps, full = 30, true
	paints(120, 8)
	if tt.h.frameRate != 0 {
		t.Errorf("with AnimationFrame too, told the surface %v, want 0", tt.h.frameRate)
	}
	// Once nothing moves, nothing is asked for.
	fps, full = 0, false
	paints(120, 8)
	if tt.h.frameRate != 0 || tt.FrameRequested() {
		t.Errorf("at rest: told %v, frame asked %v", tt.h.frameRate, tt.FrameRequested())
	}
}

func TestAnimationFrameRateNonFinite(t *testing.T) {
	for _, tc := range []struct {
		name string
		fps  float32
	}{
		{"NaN", float32(math.NaN())},
		{"+Inf", float32(math.Inf(1))},
		{"-Inf", float32(math.Inf(-1))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			draws := 0
			tt := NewTester(func() {
				Box().Style(style.Width(20), style.Height(20)).Draw(func(p *Painter, r Rect) {
					draws++
					p.AnimationFrameRate(tc.fps)
				})
			}, 100, 100)
			defer tt.Close()
			if !tt.FrameRequested() {
				t.Error("drawing did not request the next animation frame")
			}
			if tt.e.pacing != nil {
				t.Error("non-finite rate enabled frame pacing")
			}
			tt.Frame()
			if draws != 2 {
				t.Errorf("painted %d times after two frames, want 2", draws)
			}
		})
	}
}

// RepaintAfter paints a drawing again once its time comes, on the
// window's clock, and in no frame before: the earliest time asked for
// wins, and an element that went asks for nothing.
func TestRepaintAfter(t *testing.T) {
	draws := 0
	after := []time.Duration{time.Second}
	show := NewSignal(true)
	tt := NewTester(func() {
		Show(show.Get, func() {
			Box().Style(style.Width(20), style.Height(20)).Draw(func(p *Painter, r Rect) {
				draws++
				for _, d := range after {
					p.RepaintAfter(d)
				}
			})
		})
	}, 100, 100)
	if draws != 1 {
		t.Fatalf("painted %d times at first", draws)
	}
	before := tt.Stats()
	tt.Advance(500 * time.Millisecond)
	if draws != 1 {
		t.Fatal("painted again before its time")
	}
	tt.Advance(500 * time.Millisecond)
	if draws != 2 {
		t.Fatalf("painted %d times once its time came, want 2", draws)
	}
	if d := tt.Stats(); d.Bindings != before.Bindings || d.Measured != before.Measured {
		t.Fatal("repainting ran bindings or laid out")
	}
	// Two times asked for in one painting: the earlier.
	after = []time.Duration{time.Second, 100 * time.Millisecond}
	tt.Advance(time.Second)
	if draws != 3 {
		t.Fatalf("painted %d times, want 3", draws)
	}
	tt.Advance(100 * time.Millisecond)
	if draws != 4 {
		t.Fatalf("the earlier time did not paint it: %d", draws)
	}
	// Gone, it paints no more, and nothing waits for it.
	after = []time.Duration{time.Second}
	tt.Advance(100 * time.Millisecond)
	show.Set(false)
	tt.Frame()
	n := draws
	tt.Advance(2 * time.Second)
	if draws != n || tt.FrameRequested() {
		t.Fatalf("gone, it painted %d more times, asking for frames: %v", draws-n, tt.FrameRequested())
	}
}
