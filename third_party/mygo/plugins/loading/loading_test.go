package loading

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// page centers an indicator on white.
var page = style.Of(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Background(style.RGB(255, 255, 255)))

// tester shows the indicator s alone, named by its name, with o.
func tester(s Spinner, o *Options) *ui.Tester {
	return ui.NewTester(func() {
		ui.Column().Style(page).Children(func() {
			s.New(*o).Label(s.Name)
		})
	}, 64, 64)
}

// at returns the tester's frame at its time.
func at(tt *ui.Tester) *image.RGBA {
	tt.Frame()
	return clone(tt.Image())
}

func clone(img *image.RGBA) *image.RGBA {
	c := image.NewRGBA(img.Rect)
	copy(c.Pix, img.Pix)
	return c
}

// ink counts the pixels not white inside r, and outside it.
func ink(img *image.RGBA, r image.Rectangle) (in, out int) {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			p := img.PixOffset(x, y)
			if img.Pix[p] > 250 && img.Pix[p+1] > 250 && img.Pix[p+2] > 250 {
				continue
			}
			if image.Pt(x, y).In(r) {
				in++
			} else {
				out++
			}
		}
	}
	return in, out
}

// differ reports whether two frames differ by more than rounding.
func differ(a, b *image.RGBA) bool {
	for i := range a.Pix {
		d := int(a.Pix[i]) - int(b.Pix[i])
		if d > 2 || d < -2 {
			return true
		}
	}
	return false
}

func TestAll(t *testing.T) {
	all := All()
	if len(all) != 29 {
		t.Fatalf("%d indicators, want loading.dev's 29", len(all))
	}
	names := map[string]bool{}
	for _, s := range all {
		if names[s.Name] || s.New == nil {
			t.Errorf("indicator %q repeated or without its function", s.Name)
		}
		names[s.Name] = true
	}
}

// Every indicator draws in its box, at every point of its cycle, and
// nothing outside it.
func TestDrawsInItsBox(t *testing.T) {
	o := Options{Size: 40, Duration: time.Second}
	for _, s := range All() {
		tt := tester(s, &o)
		r, ok := tt.Find(s.Name)
		if !ok {
			t.Fatalf("%s: not found", s.Name)
		}
		var aspect float32 = 1
		switch s.Name {
		case "Bouncing dots":
			aspect = 1.15
		case "Linear dots":
			aspect = 0.9375
		}
		if r.H != 40 || r.W != 40*aspect {
			t.Errorf("%s: %v×%v, want %v×40", s.Name, r.W, r.H, 40*aspect)
		}
		box := image.Rect(int(r.X)-1, int(r.Y)-1, int(r.X+r.W)+2, int(r.Y+r.H)+2)
		for step := range 8 {
			// Flip is edge on a quarter and three quarters into its cycle.
			if s.Name == "Flip" && step%4 == 2 {
				tt.Advance(time.Second / 8)
				continue
			}
			in, out := ink(at(tt), box)
			if in < 20 || out > 0 {
				t.Errorf("%s at %d/8: %d pixels drawn in its box, %d outside", s.Name, step, in, out)
			}
			tt.Advance(time.Second / 8)
		}
	}
}

// Every indicator moves, asking for frames as it does, and comes back
// where it was after two cycles: Bouncing dots's go up in one and down in
// the next.
func TestMovesInCycles(t *testing.T) {
	o := Options{Duration: time.Second}
	for _, s := range All() {
		tt := tester(s, &o)
		start := at(tt)
		if !tt.FrameRequested() {
			t.Errorf("%s: asks for no frame", s.Name)
		}
		tt.Advance(300 * time.Millisecond)
		a := at(tt)
		// Each frame moves the Tester's clock on by 16 ms: b is two
		// cycles after a.
		tt.Advance(2*time.Second - 32*time.Millisecond)
		b := at(tt)
		if !differ(start, a) {
			t.Errorf("%s: the same 0.3 cycles in", s.Name)
		}
		if differ(a, b) {
			t.Errorf("%s: not the same two cycles later", s.Name)
		}
	}
}

// Where the desktop asks for less motion, an indicator stands still and
// asks for no frames.
func TestReduceMotion(t *testing.T) {
	var o Options
	for _, s := range All() {
		tt := tester(s, &o)
		tt.SetReduceMotion(true)
		at(tt)
		still := at(tt)
		if tt.FrameRequested() {
			t.Errorf("%s: asks for frames at rest", s.Name)
		}
		tt.Advance(time.Second)
		if differ(still, at(tt)) {
			t.Errorf("%s: moves at rest", s.Name)
		}
		if in, _ := ink(still, still.Bounds()); in == 0 {
			t.Errorf("%s: draws nothing at rest", s.Name)
		}
	}
}

// Paused, an indicator stops where it is, and goes on from there.
func TestPaused(t *testing.T) {
	for _, s := range All() {
		paused := ui.NewSignal(false)
		o := Options{Duration: time.Second, Paused: paused.Get}
		tt := tester(s, &o)
		tt.Advance(300 * time.Millisecond)
		paused.Set(true)
		at(tt)
		held := at(tt)
		if tt.FrameRequested() {
			t.Errorf("%s: asks for frames paused", s.Name)
		}
		tt.Advance(400 * time.Millisecond)
		if differ(held, at(tt)) {
			t.Errorf("%s: moves paused", s.Name)
		}
		paused.Set(false)
		if differ(held, at(tt)) {
			t.Errorf("%s: not where it stopped as it goes on", s.Name)
		}
		tt.Advance(200 * time.Millisecond)
		if !differ(held, at(tt)) {
			t.Errorf("%s: does not go on", s.Name)
		}
	}
}

// An indicator draws in the color given, and in the theme's text color
// without one.
func TestColor(t *testing.T) {
	red := style.RGB(255, 0, 0)
	for _, color := range []style.Color{{}, red} {
		text := ui.LightTheme().Text
		img := ui.NewTester(func() {
			ui.Column().Style(page).Children(func() { Morph(Options{Size: 40, Color: color}) })
		}, 64, 64).Image()
		want := color
		if want == (style.Color{}) {
			want = text
		}
		p := img.PixOffset(32, 32)
		if got := style.RGB(img.Pix[p], img.Pix[p+1], img.Pix[p+2]); got != style.RGB(want.R, want.G, want.B) {
			t.Errorf("color %v: drawn in %v, want %v", color, got, want)
		}
	}
}

func TestOneOptions(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("two Options did not panic")
		}
	}()
	ui.NewTester(func() { Arc(Options{}, Options{}) }, 32, 32)
}

func TestBezier(t *testing.T) {
	for _, c := range []struct{ t, want float64 }{{0, 0}, {0.5, 0.5}, {1, 1}, {0.25, 0.1291}} {
		if got := easeInOut(c.t); got < c.want-1e-3 || got > c.want+1e-3 {
			t.Errorf("ease-in-out(%v) = %v, want %v", c.t, got, c.want)
		}
	}
	// Cascade's overshoots below 0 and past 1.
	if overshoot(0.1) >= 0 || overshoot(0.9) <= 1 {
		t.Errorf("overshoot: %v at 0.1, %v at 0.9", overshoot(0.1), overshoot(0.9))
	}
}

// A spinning indicator paints itself and its ancestors in each frame,
// and nothing else: no binding runs, nothing lays out or is made.
func TestBudget(t *testing.T) {
	o := Options{}
	for _, s := range All() {
		tt := ui.NewTester(func() {
			ui.Column().Style(page).Children(func() {
				ui.Text("Waiting")
				s.New(o).Label(s.Name)
				ui.Text("for the network")
			})
		}, 120, 120)
		tt.Frame()
		s0 := tt.Stats()
		for range 10 {
			tt.Advance(16 * time.Millisecond)
		}
		s1 := tt.Stats()
		frames, painted := s1.Frames-s0.Frames, s1.Painted-s0.Painted
		if frames < 10 || s1.Bindings != s0.Bindings || s1.Measured != s0.Measured || s1.Arranged != s0.Arranged || s1.Made != s0.Made || s1.Shaped != s0.Shaped {
			t.Errorf("%s: %d frames, %+v from %+v", s.Name, frames, s1, s0)
		}
		// The indicator, the column and the window's root.
		if painted > 3*frames {
			t.Errorf("%s: %d nodes painted in %d frames", s.Name, painted, frames)
		}
	}
}

// With a FrameRate, an indicator paints again that often, not at each
// of the display's refreshes, and still moves in its cycles (#3028).
func TestFrameRate(t *testing.T) {
	for _, s := range All() {
		paints := func(fps float32) int {
			o := Options{Duration: time.Second, FrameRate: fps}
			tt := ui.NewTester(func() {
				ui.Column().Style(page).Children(func() { s.New(o) })
			}, 120, 120)
			tt.Frame()
			s0 := tt.Stats()
			start := tt.Image()
			for range 60 {
				tt.Advance(16 * time.Millisecond)
			}
			if !differ(start, tt.Image()) {
				t.Errorf("%s at %v fps: does not move", s.Name, fps)
			}
			return tt.Stats().Painted - s0.Painted
		}
		full, slow := paints(0), paints(10)
		if slow*4 > full {
			t.Errorf("%s: %d nodes painted at 10 fps, %d at the display's", s.Name, slow, full)
		}
	}
}
