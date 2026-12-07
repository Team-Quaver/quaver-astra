package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// An animated color goes to its target mixed with premultiplied alpha:
// from transparent red, a blue does not go through red. It still
// changes smoothly while the desktop asks for less motion.
func TestAnimatedColor(t *testing.T) {
	var c *AnimatedColor
	tt := NewTester(func() {
		c = NewAnimatedColor(style.RGBA(255, 0, 0, 0), Animation{Duration: 100 * time.Millisecond, Ease: Linear})
		Box().Label("box").Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Width(10), style.Height(10), style.Background(c.Get()))
		}))
	}, 100, 100)
	shown := func() style.Color { return tt.e.style(tt.find("box")).Background }
	c.Set(style.RGB(0, 0, 255))
	advance(tt, 50*time.Millisecond)
	if s := shown(); s.R != 0 || s.B != 255 || s.A < 120 || s.A > 135 || Untrack(c.Settled) {
		t.Errorf("halfway, the color is %+v", s)
	}
	tt.SetReduceMotion(true)
	green := style.RGB(0, 255, 0)
	c.Set(green)
	advance(tt, 50*time.Millisecond)
	if s := shown(); s.G == 255 || s.G == 0 {
		t.Errorf("with less motion, colors still change smoothly: %+v", s)
	}
	tt.Advance(time.Second)
	if s := shown(); s != green || !Untrack(c.Settled) || tt.FrameRequested() {
		t.Errorf("over, the color is %+v", s)
	}
	// A color of the theme, at rest, follows the theme.
	c.Jump(style.Palette.Accent)
	tt.Frame()
	if s := shown(); s != style.Palette.Accent {
		t.Errorf("jumped to the accent, the color is %+v", s)
	}
}

// With Oklab, an animated color mixes in Oklab, as MixOklab does.
func TestAnimatedColorInOklab(t *testing.T) {
	yellow, blue := style.RGB(255, 255, 0), style.RGB(0, 0, 255)
	var lab, srgb *AnimatedColor
	tt := NewTester(func() {
		a := Animation{Duration: 100 * time.Millisecond, Ease: Linear}
		srgb = NewAnimatedColor(yellow, a)
		a.Oklab = true
		lab = NewAnimatedColor(yellow, a)
	}, 100, 100)
	srgb.Set(blue)
	lab.Set(blue)
	advance(tt, 50*time.Millisecond)
	near := func(a, b style.Color) bool {
		d := func(x, y uint8) bool { return int(x)-int(y) <= 1 && int(y)-int(x) <= 1 }
		return d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B) && d(a.A, b.A)
	}
	if got, want := lab.Peek(), yellow.MixOklab(blue, 0.5); !near(got, want) {
		t.Errorf("halfway in Oklab, the color is %+v, want %+v", got, want)
	}
	if got, want := srgb.Peek(), yellow.Mix(blue, 0.5); !near(got, want) {
		t.Errorf("halfway in sRGB, the color is %+v, want %+v", got, want)
	}
}

// Width animates the width alone: the height follows the layout at once.
func TestWidthTransition(t *testing.T) {
	open := NewSignal(false)
	tt := NewTester(func() {
		Box().Label("panel").Style(style.Dynamic(func() style.Attr {
			s := style.Of(style.Width(100), style.Height(20), Animate(&Transition{Width: true, Animation: linear.Animation}))
			if open.Get() {
				s = style.Of(s, style.Width(180), style.Height(60))
			}
			return s
		}))
	}, 300, 200)
	open.Set(true)
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	r, _ := tt.Find("panel")
	if r.W <= 110 || r.W >= 170 || r.H != 60 {
		t.Fatalf("halfway, the panel is %v×%v", r.W, r.H)
	}
	for tt.Animating() {
		tt.Frame()
	}
	if r, _ := tt.Find("panel"); r.W != 180 || r.H != 60 {
		t.Fatalf("at rest, the panel is %v×%v", r.W, r.H)
	}
	// Only the height changing does not animate.
	open.Set(false)
	tt.Frame()
	if r, _ := tt.Find("panel"); r.H != 20 {
		t.Fatalf("its height is %v at once", r.H)
	}
}

// Transitioning tells whether the element's transition moves it, after
// the frame that set it moving and the one that brought it to rest.
func TestTransitioning(t *testing.T) {
	far := NewSignal(false)
	var moving Reader[bool]
	var heard []bool
	tt := NewTester(func() {
		b := Box().Style(style.Dynamic(func() style.Attr {
			s := style.Of(style.Width(20), style.Height(20), Animate(linear))
			if far.Get() {
				s = style.Of(s, style.X(100))
			}
			return s
		}))
		moving = b.Transitioning()
		Watch(moving.Get, func(on, _ bool) { heard = append(heard, on) })
	}, 200, 100)
	if moving.Peek() {
		t.Fatal("at rest, it moves")
	}
	far.Set(true)
	tt.Frame()
	if !moving.Peek() {
		t.Fatal("going, it does not move")
	}
	for tt.Animating() {
		tt.Frame()
	}
	tt.Frame()
	if moving.Peek() || len(heard) != 3 || heard[0] || !heard[1] || heard[2] {
		t.Fatalf("arrived: moving %v, heard %v", moving.Peek(), heard)
	}
}
