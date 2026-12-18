package ui

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TestOffFrameTransitionCapsFirstStep verifies that a transition started
// outside a frame (such as router.Push from a pointer-up handler while the
// display link is idle) caps its first-frame step to one refresh period
// rather than jumping ahead by the full wake/build delay.
func TestOffFrameTransitionCapsFirstStep(t *testing.T) {
	r := NewRouter("/notes")
	r.Transition = PageAuto
	r.Animation = &Animation{Duration: 300 * time.Millisecond, Ease: Linear}
	tt := transitionTester(r)

	// Push outside a frame, then simulate a 60 ms idle-wake + page-setup gap
	// before Frame 1 renders (3.6 frames at 60 Hz).
	r.Push("/notes/1")
	tt.frameAt(tt.now.Add(60 * time.Millisecond))

	// First frame should advance by at most one refresh period (~16.67 ms = 22.2 px),
	// NOT 60 ms (80 px), while still bringing the incoming page onto the stage.
	x0 := shownX(tt, "Note 1")
	want0 := float32(400) * (1 - float32((time.Second/60).Seconds()/0.300))
	if diff := x0 - want0; diff < -1 || diff > 1 {
		t.Fatalf("first frame after 60 ms delay jumped: x0 = %v, want %v (±1)", x0, want0)
	}

	// Subsequent frames step smoothly from the capped start.
	step := 16 * time.Millisecond
	tt.frameAt(tt.now.Add(step))
	x1 := shownX(tt, "Note 1")
	want1 := want0 - float32(400)*float32(step.Seconds()/0.300)
	if diff := x1 - want1; diff < -1 || diff > 1 {
		t.Fatalf("frame 2 position = %v, want %v (±1)", x1, want1)
	}

	// Transition settles cleanly after remaining duration from Frame 1.
	tt.Advance(300 * time.Millisecond)
	if tt.HasText("All notes") || shownX(tt, "Note 1") != 0 {
		t.Fatalf("did not settle: texts=%q x=%v", tt.Texts(), shownX(tt, "Note 1"))
	}
}

// TestOffFrameTransformsCapFirstStep: an element's Transforms, started
// outside a frame, take the first frame's step its pose does.
func TestOffFrameTransformsCapFirstStep(t *testing.T) {
	on := NewSignal(false)
	var box Element
	tt := NewTester(func() {
		box = Box().Style(style.Dynamic(func() style.Attr {
			x, tr := 0.0, []style.Transform{{}}
			if on.Get() {
				x, tr = 100, []style.Transform{{X: 200}}
			}
			return style.Of(style.Width(40), style.Height(40), style.X(x), Animate(poseLinear),
				Transforms(func() []style.Transform { return tr }))
		}))
	}, 400, 100)
	handle(func() { on.Set(true) })
	tt.frameAt(tt.now.Add(60 * time.Millisecond))
	want := (time.Second / 60).Seconds() / poseLinear.Animation.Duration.Seconds()
	shown := *tt.e.paintStyle(box.id).Transforms
	if len(shown) != 1 {
		t.Fatalf("on its way, it shows %v", shown)
	}
	// Where it shows is its pose moved by its transforms.
	pose := float64(tt.e.shownBox(box.id).X-shown[0].X) / 100
	if k := float64(shown[0].X) / 200; math.Abs(k-want) > 0.01 || math.Abs(pose-want) > 0.01 {
		t.Errorf("the first frame, 60 ms late, moved its transforms %v and its pose %v of the way, want %v", k, pose, want)
	}
}

// TestOffFrameSwipeGiveUpSettles: a page let go short of half the way,
// with the first frame late, slides back all the way before the gesture
// ends: its end moves with its tracks' start.
func TestOffFrameSwipeGiveUpSettles(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	r := NewRouter("/a")
	r.Animation = &Animation{Duration: 300 * time.Millisecond, Ease: Linear}
	tt := swipeTester(r)
	r.Push("/a/b")
	tt.Advance(time.Second)
	swipeFrom(tt, 110)
	v := r.views[0]
	tt.Advance(200 * time.Millisecond)
	// Let go outside a frame, the first coming 60 ms later.
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: 110, Y: 200, Clicks: 1, Touch: true})
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerLeave, Touch: true})
	tt.frameAt(tt.now.Add(60 * time.Millisecond))
	step := 8 * time.Millisecond
	last := shownX(tt, "page /a/b")
	for i := 0; i < 60 && v.peek != nil; i++ {
		last = shownX(tt, "page /a/b")
		tt.frameAt(tt.now.Add(step))
	}
	if v.peek != nil {
		t.Fatal("the gesture did not end")
	}
	// The frame before it ended showed the page a step from where it rests.
	if most := float32(100 * step.Seconds() / 0.3); last > most+0.5 {
		t.Errorf("the page jumped %v to rest as the gesture ended, want at most a step (%v)", last, most)
	}
}
