package ui

import (
	"bytes"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// The pre-1.0 tests of poses (ui/pose_test.go at 53e31139c), with an
// element's AnimatePose as its Style's Pose under a Transition, and a
// Pose's Fade as the Style's Opacity.

// poseLinear moves over 100 ms at one speed.
var poseLinear = &Transition{Animation: Animation{Duration: 100 * time.Millisecond, Ease: Linear}}

func TestPoseMovesInFramesThatOnlyPaint(t *testing.T) {
	lifted := NewSignal(false)
	clicks := 0
	var card Element
	tt := NewTester(func() {
		card = Box().OnClick(func() { clicks++ }).Style(style.Dynamic(func() style.Attr {
			st := style.Of(style.Width(40), style.Height(40), style.Background(style.RGB(255, 0, 0)), Animate(poseLinear))
			if lifted.Get() {
				st = style.Of(st, style.X(100), style.Opacity(0.5))
			}
			return st
		}))
	}, 200, 100)
	lifted.Set(true)
	tt.Frame()
	before := tt.Stats()
	tt.Advance(32 * time.Millisecond)
	if !tt.FrameRequested() {
		t.Fatal("moving, the card asks for no frame")
	}
	if d := diff(tt.Stats(), before); d.Bindings != 0 || d.Measured != 0 || d.Arranged != 0 {
		t.Fatalf("moving, the frames ran %d bindings, measured %d and arranged %d nodes", d.Bindings, d.Measured, d.Arranged)
	}
	b := card.Bounds()
	if b.X < 30 || b.X > 70 {
		t.Fatalf("halfway, the card shows at %+v", b)
	}
	// Faded as far as it moved, red over white.
	if p, want := tt.Image().RGBAAt(int(b.X+20), 20), 127.5*b.X/100; p.R != 255 || math.Abs(float64(p.G)-float64(want)) > 12 {
		t.Errorf("%v of the way, the card is %v, its green not about %v", b.X/100, p, want)
	}
	// The pointer finds it where it shows.
	tt.ClickAt(Point{b.X + 20, 20})
	if clicks != 1 {
		t.Errorf("a click where it shows: %d clicks", clicks)
	}
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if tt.Animating() || tt.FrameRequested() {
		t.Error("in place, it asks for frames")
	}
	if b := card.Bounds(); b.X != 100 {
		t.Errorf("in place, the card shows at %+v", b)
	}
}

// A pose coming to rest in frames that only paint tells Transitioning
// so in the frame it settles, without a layout to see it.
func TestPoseSettlesInFramesThatOnlyPaint(t *testing.T) {
	moved := NewSignal(false)
	var card Element
	tt := NewTester(func() {
		card = Box().Style(style.Dynamic(func() style.Attr {
			st := style.Of(style.Width(40), style.Height(40), Animate(poseLinear))
			if moved.Get() {
				st = style.Of(st, style.X(100))
			}
			return st
		}))
	}, 200, 100)
	moving := card.Transitioning()
	var seen []bool
	Watch(moving.Get, func(on, _ bool) { seen = append(seen, on) })
	moved.Set(true)
	tt.Frame()
	before := tt.Stats()
	tt.Advance(16 * time.Millisecond)
	if !moving.Get() {
		t.Fatal("on its way, the card is not transitioning")
	}
	for range 10 {
		tt.Advance(16 * time.Millisecond)
	}
	// Only the Watch runs, for Transitioning: nothing lays out again.
	if d := diff(tt.Stats(), before); d.Measured != 0 || d.Arranged != 0 {
		t.Fatalf("moving, the frames measured %d and arranged %d nodes", d.Measured, d.Arranged)
	}
	if b := card.Bounds(); b.X != 100 {
		t.Fatalf("at rest, the card shows at %v", b.X)
	}
	if moving.Get() {
		t.Error("the card at rest is transitioning")
	}
	if len(seen) != 3 || !seen[1] || seen[2] {
		t.Errorf("Transitioning went %v, not false, true, false", seen)
	}
}

func TestPoseWithoutMotion(t *testing.T) {
	lifted := NewSignal(false)
	var card Element
	tt := NewTester(func() {
		card = Box().Label("card").Style(style.Dynamic(func() style.Attr {
			st := style.Of(style.Width(40), style.Height(40), style.Background(style.RGB(0, 0, 0)), Animate(poseLinear))
			if lifted.Get() {
				st = style.Of(st, style.Y(-20), style.Scale(2), style.Opacity(0))
			}
			return st
		}))
	}, 200, 200)
	moving := card.Transitioning()
	tt.SetReduceMotion(true)
	lifted.Set(true)
	tt.Frame()
	tt.Advance(16 * time.Millisecond)
	st := tt.e.paintStyle(card.node())
	if st.Pose.Scale != 2 || st.Pose.Y != -20 {
		t.Errorf("with less motion, the pose went to %+v, not at once", st.Pose)
	}
	if o := fracV(st.Opacity); o < 0.2 || o > 0.8 || !moving.Get() {
		t.Errorf("with less motion, the card fades: opacity %v, transitioning %v", o, moving.Get())
	}
}

// Poses nest, in frames that only paint: what is inside moving poses
// follows them, whether its own pose moves or rests.
func TestNestedPosesInFramesThatOnlyPaint(t *testing.T) {
	moved := NewSignal(false)
	var leaf, still Element
	tt := NewTester(func() {
		Box().Style(style.Dynamic(func() style.Attr {
			st := style.Of(style.Width(40), style.Height(40), Animate(poseLinear))
			if moved.Get() {
				st = style.Of(st, style.X(100))
			}
			return st
		})).Children(func() {
			// A pose at rest inside a moving one, and a moving one inside it.
			Box().Style(style.Width(40), style.Height(40), Animate(poseLinear), style.X(10)).Children(func() {
				Box().Style(style.Dynamic(func() style.Attr {
					st := style.Of(style.Width(40), style.Height(40), Animate(poseLinear))
					if moved.Get() {
						st = style.Of(st, style.Y(60))
					}
					return st
				})).Children(func() {
					leaf = Box().Style(style.Width(10), style.Height(10))
				})
				still = Box().Style(style.Width(10), style.Height(10))
			})
		})
	}, 200, 200)
	moved.Set(true)
	tt.Frame()
	before := tt.Stats()
	tt.Advance(32 * time.Millisecond)
	if d := diff(tt.Stats(), before); d.Bindings != 0 {
		t.Fatalf("moving poses ran %d bindings", d.Bindings)
	}
	// The outer box is p of the way: the leaf at 100p+10, 60p; the box
	// below it at 100p+10, where the layout put it.
	l, s := leaf.Bounds(), still.Bounds()
	p := (s.X - 10) / 100
	if p < 0.3 || p > 0.7 {
		t.Fatalf("the outer pose is %v of the way", p)
	}
	if math.Abs(float64(l.X-s.X)) > 0.5 || math.Abs(float64(l.Y-60*p)) > 1 {
		t.Errorf("%v of the way, the innermost element shows at %+v, want %v, %v", p, l, s.X, 60*p)
	}
	if y := still.LayoutBounds().Y; s.Y != y {
		t.Errorf("the element under the resting pose shows at %+v, want y %v", s, y)
	}
}

// An element posed in its first frame shows there at once, and stays;
// posed elsewhere in a frame after, it moves there. (AnimatePose's
// entrances, a pose changed in the build after the first, are a Style's
// Enter in 1.0: TestShowEntersAndExits.)
func TestPoseEntersAfterASecondBuild(t *testing.T) {
	for _, second := range []bool{false, true} {
		entered := NewSignal(false)
		var card Element
		tt := NewTester(func() {
			card = Box().Style(style.Dynamic(func() style.Attr {
				st := style.Of(style.Width(40), style.Height(40), Animate(poseLinear))
				if !entered.Get() {
					st = style.Of(st, style.Y(8), style.Opacity(0))
				}
				return st
			}))
		}, 200, 200)
		if second {
			entered.Set(true)
			tt.Frame()
		}
		tt.Advance(32 * time.Millisecond)
		st := tt.e.paintStyle(card.node())
		y, o := st.Pose.Y, fracV(st.Opacity)
		if !second {
			if y != 8 || o != 0 || tt.Animating() {
				t.Errorf("posed from its first frame, the card shows at %v, opacity %v", y, o)
			}
			continue
		}
		if y < 2 || y > 6 || o < 0.25 || o > 0.75 {
			t.Errorf("halfway in, the card shows at %v, opacity %v", y, o)
		}
		tt.Advance(100 * time.Millisecond)
		if st := tt.e.paintStyle(card.node()); st.Pose.Y != 0 || fracSet(st.Opacity) && fracV(st.Opacity) != 1 {
			t.Errorf("in, the card shows at %v, opacity %v", st.Pose.Y, st.Opacity)
		}
	}
}

// A pose by percent of the element's size follows the size at once, in
// the frame it changes, and moves along its curve when the pose changes.
func TestPosePercent(t *testing.T) {
	w, pct := NewSignal(float32(40)), NewSignal(float32(50))
	var card Element
	tt := NewTester(func() {
		card = Box().Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Width(w.Get()), style.Height(20), Animate(poseLinear),
				style.X(5), style.TranslatePercent(pct.Get(), -100))
		}))
	}, 200, 200)
	moving := card.Transitioning()
	if b := card.Bounds(); b.X != 25 || b.Y != -20 {
		t.Fatalf("posed by percent, the card shows at %v, %v", b.X, b.Y)
	}
	w.Set(80)
	tt.Frame()
	if b := card.Bounds(); b.X != 45 || moving.Get() {
		t.Errorf("resized, the card shows at %v, transitioning %v", b.X, moving.Get())
	}
	pct.Set(0)
	tt.Frame()
	tt.Advance(32 * time.Millisecond)
	if b := card.Bounds(); b.X < 10 || b.X > 40 || !moving.Get() {
		t.Errorf("on its way from 45 to 5, the card shows at %v", b.X)
	}
}

// OnPointerMove reports coordinates in the element's local box after undoing
// poses on the element and its ancestors, matching OnPointer.
func TestOnPointerMoveUnposesTransforms(t *testing.T) {
	var moved, pressed Point
	var gotMove, gotPress bool
	tt := NewTester(func() {
		Box().Style(style.Position(style.Absolute), style.Left(10), style.Top(20), style.X(40), style.Y(15)).Children(func() {
			Box().Style(style.Width(80), style.Height(60), style.X(20), style.Y(10), style.Scale(2), style.Origin(0, 0)).
				OnPointerMove(func(x, y float32) {
					moved = Point{x, y}
					gotMove = true
				}).
				OnPointer(func(ev PointerEvent) {
					if ev.Kind == PointerPress {
						pressed = Point{ev.X, ev.Y}
						gotPress = true
					}
				})
		})
	}, 300, 200)
	// Visual origin is (10+40+20, 20+15+10) = (70, 45); at scale 2 around (0, 0),
	// local (25, 15) sits at window (120, 75).
	p := Point{120, 75}
	tt.MoveTo(p)
	if !gotMove {
		t.Fatal("OnPointerMove did not fire over the posed element")
	}
	tt.Press(p, 0)
	tt.Release(p)
	if !gotPress {
		t.Fatal("OnPointer did not fire over the posed element")
	}
	if math.Abs(float64(moved.X-25)) > 0.01 || math.Abs(float64(moved.Y-15)) > 0.01 {
		t.Fatalf("OnPointerMove reported %+v, want {25 15}", moved)
	}
	if math.Abs(float64(moved.X-pressed.X)) > 0.01 || math.Abs(float64(moved.Y-pressed.Y)) > 0.01 {
		t.Fatalf("OnPointerMove reported %+v, OnPointer reported %+v", moved, pressed)
	}
}

// TestPosedMoves moves a posed element up as what it holds moves down as
// far: the text inside it is where it was but for the pose, which turns
// around a middle that moved.
func TestPosedMoves(t *testing.T) {
	for _, pose := range []struct {
		name string
		st   style.Attr
	}{
		{"rotated", style.Rotate(10)},
		{"scaled", style.Scale(0.5)},
	} {
		t.Run(pose.name, func(t *testing.T) {
			show := func(inside *Signal[bool]) *Tester {
				return NewTester(func() {
					Column().Style(style.Padding(40)).Children(func() {
						Box().Style(style.Height(20)).Hidden(inside)
						Column().Style(style.Size(200, style.Px(80)), pose.st).Children(func() {
							Box().Style(style.Height(20)).Hidden(func() bool { return !inside.Get() })
							Row().Children(func() { Text("Some text") })
						})
					})
				}, 320, 200)
			}
			inside := NewSignal(false)
			tt, want := show(inside), show(NewSignal(true))
			tt.Image()
			inside.Set(true)
			tt.Frame()
			if !bytes.Equal(tt.Image().Pix, want.Image().Pix) {
				t.Error("the text paints where the element's pose had it before it moved")
			}
		})
	}
}
