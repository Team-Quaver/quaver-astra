package ui

import (
	"image"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// liveRed is the color of the boxes the tests move.
var liveRed = style.RGB(240, 0, 0)

// liveBox makes a 20×20 liveRed box at (10, 10), posed by pose, and counts
// its clicks.
func liveBox(clicks *int, pose AnimatedPose) Element {
	return Box().Label("box").Style(at(10, 10, 20, 20), style.Background(liveRed)).
		OnClick(func() { *clicks++ }).Style(LivePose(pose))
}

// A box moved by an animated value at paint follows it frame by frame,
// running no binding and laying nothing out; once the value settles, the
// window asks for no more frames.
func TestLivePoseFollowsFrames(t *testing.T) {
	var x *Animated
	var box Element
	clicks := 0
	tt := NewTester(func() {
		x = NewAnimated(0, Animation{Duration: 160 * time.Millisecond, Ease: Linear})
		box = liveBox(&clicks, AnimatedPose{X: x})
	}, 200, 100)
	resting(t, tt)
	x.Set(100)
	before := tt.Stats()
	for range 10 {
		tt.Frame()
		if b := box.Bounds(); math.Abs(float64(b.X-10-x.Peek())) > 1e-3 {
			t.Fatalf("at %v, the box shows at %v", x.Peek(), b)
		}
		if b := box.LayoutBounds(); b.X != 10 {
			t.Fatalf("the layout moved the box to %v", b)
		}
	}
	d := diff(tt.Stats(), before)
	if d.Bindings != 0 || d.Measured != 0 || d.Arranged != 0 {
		t.Fatalf("moving the box at paint ran %d bindings, measured %d and arranged %d nodes", d.Bindings, d.Measured, d.Arranged)
	}
	if d.Frames == 0 || d.Painted == 0 {
		t.Fatalf("moving, the window painted %d nodes in %d frames", d.Painted, d.Frames)
	}
	closeFloat(t, x.Peek(), 100)
	if c := tt.Image().RGBAAt(115, 20); c.R != 240 {
		t.Fatalf("the box does not show where it went: %v", c)
	}
	if c := tt.Image().RGBAAt(15, 20); c.R == 240 && c.G == 0 {
		t.Fatal("the box still shows where it was")
	}
	resting(t, tt)
}

// An animated value sets the opacity an element paints with, times its
// style's.
func TestLiveOpacityFollowsFrames(t *testing.T) {
	var k *Animated
	var box Element
	tt := NewTester(func() {
		k = NewAnimated(1, Animation{Duration: 160 * time.Millisecond, Ease: Linear, NonMotion: true})
		box = Box().Style(at(10, 10, 20, 20), style.Background(liveRed), style.Opacity(0.5)).Style(LiveOpacity(k))
	}, 100, 100)
	opacity := func() float32 {
		o, _ := tt.e.paintStyle(box.node()).Opacity.Value()
		return o
	}
	closeFloat(t, opacity(), 0.5)
	k.Set(0)
	before := tt.Stats()
	for range 10 {
		tt.Frame()
		closeFloat(t, opacity(), 0.5*k.Peek())
	}
	if d := diff(tt.Stats(), before); d.Bindings != 0 || d.Measured != 0 {
		t.Fatalf("fading the box at paint ran %d bindings and measured %d nodes", d.Bindings, d.Measured)
	}
	closeFloat(t, opacity(), 0)
	if c := tt.Image().RGBAAt(20, 20); c.R == 240 && c.G == 0 {
		t.Fatal("faded out, the box still shows")
	}
	resting(t, tt)
}

// The damage of a frame moving a box at paint is where it was and where
// it goes, and nothing else.
func TestLivePoseDamage(t *testing.T) {
	var x *Animated
	tt := NewTester(func() {
		x = NewAnimated(0, Animation{Duration: 160 * time.Millisecond, Ease: Linear})
		clicks := 0
		liveBox(&clicks, AnimatedPose{X: x})
		Box().Style(at(10, 60, 20, 20), style.Background(style.RGB(0, 0, 240)))
	}, 200, 100)
	var d scene.Differ
	d.Diff(tt.scene())
	d.Remember(tt.scene())
	x.Set(100)
	for range 10 {
		from := x.Peek()
		tt.Frame()
		damage, ok := d.Diff(tt.scene())
		if !ok || len(damage) == 0 {
			t.Fatalf("a frame moving the box from %v to %v damaged %v (%v)", from, x.Peek(), damage, ok)
		}
		was := image.Rect(int(10+from), 10, int(math.Ceil(float64(30+from))), 30)
		now := image.Rect(int(10+x.Peek()), 10, int(math.Ceil(float64(30+x.Peek()))), 30)
		// With the pixels its edges smooth.
		within := was.Union(now).Inset(-4)
		for _, r := range damage {
			if !r.In(within) {
				t.Fatalf("moving the box from %v to %v damaged %v, beyond %v", from, x.Peek(), r, within)
			}
		}
		for _, p := range []image.Point{was.Min.Add(image.Pt(1, 1)), now.Max.Sub(image.Pt(1, 1))} {
			covered := false
			for _, r := range damage {
				covered = covered || p.In(r)
			}
			if !covered {
				t.Fatalf("moving the box from %v to %v left %v out of the damage %v", from, x.Peek(), p, damage)
			}
		}
		d.Remember(tt.scene())
	}
}

// A box moved at paint takes clicks where it shows, not where the layout
// put it, and assistive technology finds it there.
func TestLivePoseHitTestingAndAccessibility(t *testing.T) {
	var x, k *Animated
	clicks := 0
	tt := NewTester(func() {
		x = NewAnimated(0, Animation{Duration: 100 * time.Millisecond, Ease: Linear})
		k = NewAnimated(1, Animation{Duration: 100 * time.Millisecond, Ease: Linear})
		liveBox(&clicks, AnimatedPose{X: x, Y: x, Scale: k})
	}, 200, 200)
	x.Set(100)
	k.Set(2)
	tt.Advance(200 * time.Millisecond)
	resting(t, tt)
	// Centered at (120, 120) and twice as large.
	tt.ClickAt(Point{20, 20})
	if clicks != 0 {
		t.Fatal("the box took a click where the layout put it")
	}
	tt.ClickAt(Point{129, 129})
	if clicks != 1 {
		t.Fatal("the box took no click where it shows")
	}
	a, ok := tt.AccessNamed("box")
	if !ok {
		t.Fatal("no box in the accessibility tree")
	}
	if b := a.Bounds; math.Abs(float64(b.X-100)) > 0.5 || math.Abs(float64(b.Y-100)) > 0.5 || math.Abs(float64(b.W-40)) > 0.5 {
		t.Fatalf("assistive technology finds the box at %v", b)
	}
}

// Under Reduce Motion an animated value posing a box goes to its target
// at once, and the window asks for no more frames.
func TestLivePoseReduceMotion(t *testing.T) {
	var x *Animated
	var box Element
	clicks := 0
	tt := NewTester(func() {
		x = NewAnimated(0, Animation{Duration: time.Second, Ease: Linear})
		box = liveBox(&clicks, AnimatedPose{X: x})
	}, 200, 100)
	tt.SetReduceMotion(true)
	x.Set(100)
	tt.Frame()
	if b := box.Bounds(); b.X != 110 {
		t.Fatalf("under Reduce Motion, the box shows at %v", b)
	}
	resting(t, tt)
}

// The style's pose and opacity, and what its transition animates of them,
// go under the values given at paint; a new style keeps them.
func TestLivePoseOverStyle(t *testing.T) {
	var x *Animated
	var box Element
	lift := NewSignal(false)
	tt := NewTester(func() {
		x = NewAnimated(30, Animation{Duration: time.Second, Ease: Linear})
		box = Box().Style(at(10, 10, 20, 20)).Style(style.Dynamic(func() style.Attr {
			st := style.Of(style.Background(liveRed), Animate(&Transition{Pose: true, Animation: Animation{Duration: 100 * time.Millisecond, Ease: Linear}}))
			if lift.Get() {
				st = style.Of(st, style.Y(-8), style.Scale(2))
			}
			return st
		})).Style(LivePose(AnimatedPose{X: x})).Style(LiveOpacity(0.5))
	}, 200, 100)
	if b := box.Bounds(); b.X != 40 || b.Y != 10 {
		t.Fatalf("at first, the box shows at %v", b)
	}
	lift.Set(true)
	tt.Frame()
	tt.Advance(50 * time.Millisecond)
	p := tt.e.paintStyle(box.node()).Pose
	if p.X != 30 || p.Y >= 0 || p.Y <= -8 || p.Scale <= 1 || p.Scale >= 2 {
		t.Fatalf("halfway through the style's transition, the box shows %+v", p)
	}
	tt.Advance(100 * time.Millisecond)
	if b := box.Bounds(); b.X != 30 || b.Y != -8 || b.W != 40 {
		t.Fatalf("lifted, the box shows at %v", b)
	}
	if o, _ := tt.e.paintStyle(box.node()).Opacity.Value(); o != 0.5 {
		t.Fatalf("restyled, the box paints with an opacity of %v", o)
	}
	lift.Set(false)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	if b := box.Bounds(); b.X != 40 || b.Y != 10 || b.W != 20 {
		t.Fatalf("back, the box shows at %v", b)
	}
	resting(t, tt)
}

// A function of signals sets the pose with a binding of its own, which
// makes no style and lays nothing out.
func TestLivePoseFunction(t *testing.T) {
	x := NewSignal(float32(0))
	var box Element
	tt := NewTester(func() {
		box = Box().Style(at(10, 10, 20, 20), style.Background(liveRed)).
			Style(LivePose(func() style.Transform { return style.Transform{X: x.Get(), Rotate: 90} }))
	}, 200, 100)
	before := tt.Stats()
	x.Set(50)
	tt.Frame()
	d := diff(tt.Stats(), before)
	if d.Bindings != 1 || d.Measured != 0 {
		t.Fatalf("a new pose ran %d bindings and measured %d nodes", d.Bindings, d.Measured)
	}
	if b := box.Bounds(); math.Abs(float64(b.X-60)) > 1e-3 {
		t.Fatalf("the box shows at %v", b)
	}
}

// An element gone stops being told, and a value shared by many elements
// moves them all.
func TestLivePoseSharedAndGone(t *testing.T) {
	var x *Animated
	show := NewSignal(true)
	var boxes [3]Element
	tt := NewTester(func() {
		x = NewAnimated(0, Animation{Duration: 100 * time.Millisecond, Ease: Linear})
		for i := range boxes {
			Show(func() bool { return i > 0 || show.Get() }, func() {
				boxes[i] = Box().Style(at(10, float32(10+30*i), 20, 20)).Style(LivePose(AnimatedPose{X: x}))
			})
		}
	}, 200, 100)
	show.Set(false)
	tt.Frame()
	if boxes[0].Valid() {
		t.Fatal("the first box did not go")
	}
	x.Set(50)
	tt.Advance(200 * time.Millisecond)
	for _, b := range boxes[1:] {
		if r := b.Bounds(); r.X != 60 {
			t.Fatalf("a box sharing the value shows at %v", r)
		}
	}
	if len(x.refs) != 2 {
		t.Fatalf("the value still tells %d elements", len(x.refs))
	}
	resting(t, tt)
}

// A style changing without a transition, or dropping its transition as
// it moves, keeps the values given at paint over what it shows.
func TestLivePoseRestyled(t *testing.T) {
	var box Element
	y := NewSignal(float32(0))
	glide := NewSignal(false)
	tt := NewTester(func() {
		box = Box().Style(at(10, 10, 20, 20)).Style(style.Dynamic(func() style.Attr {
			st := style.Of(style.Background(liveRed), style.Y(y.Get()))
			if glide.Get() {
				st = style.Of(st, Animate(&Transition{Pose: true, Animation: Animation{Duration: time.Second, Ease: Linear}}))
			}
			return st
		})).Style(LivePose(style.Transform{X: 30}))
	}, 200, 100)
	y.Set(20)
	tt.Frame()
	if b := box.Bounds(); b.X != 40 || b.Y != 30 {
		t.Fatalf("restyled, the box shows at %v", b)
	}
	glide.Set(true)
	tt.Frame()
	y.Set(40)
	tt.Advance(200 * time.Millisecond)
	if b := box.Bounds(); b.X != 40 || b.Y <= 30 || b.Y >= 50 {
		t.Fatalf("gliding, the box shows at %v", b)
	}
	// Its transition gone, the box goes to its style at once, still
	// posed by its own.
	glide.Set(false)
	tt.Frame()
	if b := box.Bounds(); b.X != 40 || b.Y != 50 {
		t.Fatalf("stopped, the box shows at %v", b)
	}
	resting(t, tt)
}
