package ui

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// corners returns where the element at a 200×100 box maps points of its
// box: its corners and (50, 30).
func corners(tt *Tester, id nodeID) []float32 {
	r := tt.e.absRect(id)
	m, posed := tt.e.matrixOf(id, r)
	var out []float32
	for _, p := range [][2]float32{{0, 0}, {200, 0}, {0, 100}, {200, 100}, {50, 30}} {
		x, y := r.X+p[0], r.Y+p[1]
		if posed {
			x, y = m.Point(x, y)
		}
		out = append(out, x, y)
	}
	return out
}

// TestTransformsInOrder composes Transforms in the order they are given,
// as pre-1.0 composed an element's transforms in the order they were
// called: where the points of the box went with each, at 53e31139c.
func TestTransformsInOrder(t *testing.T) {
	for _, c := range []struct {
		name string
		at   style.Attr
		want []float32
	}{
		{"translate, rotate", Transforms([]style.Transform{{X: 100}, {Rotate: 90}}),
			[]float32{250, 150, 250, 350, 150, 150, 150, 350, 220, 200}},
		{"rotate, translate", Transforms([]style.Transform{{Rotate: 90}, {X: 100}}),
			[]float32{350, 50, 350, 250, 250, 50, 250, 250, 320, 100}},
		{"rotate y, translate z, perspective", Transforms([]style.Transform{{RotateY: 40}, {Z: 50}, {Perspective: 600}}),
			[]float32{105.37233, 88.23617, 274.8238, 101.16223, 105.37233, 211.7638, 274.8238, 198.83775, 155.62256, 126.82774}},
		{"perspective, rotate y", style.Of(style.Origin(0, 0.5), Transforms([]style.Transform{{Perspective: 600}, {RotateY: -40}})),
			[]float32{100, 100, 253.20888, 100, 100, 200, 253.20888, 200, 138.30222, 130}},
		{"scale, skew, rotate", Transforms([]style.Transform{{ScaleX: 2}, {SkewX: 20}, {Rotate: 30}}),
			[]float32{36.03453, -2.4005127, 382.4447, 197.59949, 17.555283, 102.40054, 363.96542, 302.40054, 117.09331, 79.039795}},
	} {
		var box Element
		tt := NewTester(func() {
			box = Box().Style(style.Position(style.Absolute), style.Left(100), style.Top(100), style.Width(200), style.Height(100), c.at)
		}, 600, 400)
		got := corners(tt, box.id)
		for i := range got {
			if math.Abs(float64(got[i]-c.want[i])) > 0.01 {
				t.Errorf("%s: the box maps to %v, want %v", c.name, got, c.want)
				break
			}
		}
	}
}

// TestTransformsOneIsPose: a list of one Transform poses as Pose does,
// in 2D and in 3D, and Pose acts after the list.
func TestTransformsOneIsPose(t *testing.T) {
	p := style.Transform{X: 12, Y: -7, XPercent: 10, Scale: 1.2, ScaleY: 0.9, Rotate: 17, SkewX: 8, RotateX: 20, RotateY: 30, Z: 40, Perspective: 700}
	var a, b, c Element
	tt := NewTester(func() {
		at := style.Of(style.Position(style.Absolute), style.Left(100), style.Top(100), style.Width(200), style.Height(100))
		// Pose sets every part of the pose, the Origin too: after it.
		origin := style.Origin(0.3, 0.6)
		a = Box().Style(at, style.Pose(p), origin)
		b = Box().Style(at, Transforms([]style.Transform{p}), origin)
		c = Box().Style(at, Transforms([]style.Transform{{Rotate: 30}}), style.X(50))
	}, 600, 400)
	pa, pb := corners(tt, a.id), corners(tt, b.id)
	for i := range pa {
		if math.Abs(float64(pa[i]-pb[i])) > 0.01 {
			t.Fatalf("the list maps the box to %v, the pose to %v", pb, pa)
		}
	}
	// Turned around its center at (200, 150), then moved 50 right.
	got := corners(tt, c.id)
	s, co := math.Sincos(30 * math.Pi / 180)
	x, y := float64(100-200), float64(100-150)
	if wx, wy := 200+x*co-y*s+50, 150+x*s+y*co; math.Abs(float64(got[0])-wx) > 0.01 || math.Abs(float64(got[1])-wy) > 0.01 {
		t.Errorf("the corner is at %v,%v, want %v,%v", got[0], got[1], wx, wy)
	}
}

// TestTransformsAnimate: a Transition with Pose takes a list to another
// step by step, the shorter made longer with Transforms that do nothing,
// and the pointer finds the element where it shows.
func TestTransformsAnimate(t *testing.T) {
	turned := NewSignal(false)
	clicks := 0
	var box Element
	tt := NewTester(func() {
		box = Box().OnClick(func() { clicks++ }).Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(40), style.Height(40),
			Animate(poseLinear), Transforms(func() []style.Transform {
				if turned.Get() {
					return []style.Transform{{Rotate: 90}, {X: 200}}
				}
				return []style.Transform{{}}
			}))
	}, 400, 100)
	turned.Set(true)
	tt.Frame()
	tt.Advance(16 * time.Millisecond)
	// On its way: turned as far as it moved, the second step coming
	// from one that does nothing.
	shown := *tt.e.paintStyle(box.id).Transforms
	if len(shown) != 2 {
		t.Fatalf("on its way, it shows %v", shown)
	}
	k := shown[0].Rotate / 90
	if k <= 0 || k >= 1 || math.Abs(float64(shown[1].X-200*k)) > 0.01 {
		t.Fatalf("on its way, it shows %v", shown)
	}
	// Turned around its center, which the second step moves.
	if b := box.Bounds(); math.Abs(float64(b.X+b.W/2-(20+200*k))) > 0.5 || b.W <= 40 {
		t.Errorf("%v of the way, the box shows at %+v", k, b)
	}
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if tt.Animating() {
		t.Error("at rest, it still moves")
	}
	if b := box.Bounds(); math.Abs(float64(b.X-200)) > 0.01 {
		t.Errorf("at rest, the box shows at %+v, want at 200", b)
	}
	tt.ClickAt(Point{220, 20})
	if clicks != 1 {
		t.Errorf("a click where it shows: %d clicks", clicks)
	}
}

// TestTransformsBackface hides an element with BackfaceHidden whose
// Transforms turn its back to the viewer.
func TestTransformsBackface(t *testing.T) {
	var front, back Element
	tt := NewTester(func() {
		at := style.Of(style.Width(40), style.Height(40), style.BackfaceHidden(true))
		front = Box().Style(at, Transforms([]style.Transform{{RotateY: 30}, {Perspective: 800}}))
		back = Box().Style(at, Transforms([]style.Transform{{RotateY: 150}, {Perspective: 800}}))
	}, 100, 200)
	if _, hidden := tt.e.visiblePart(front.id, tt.e.absRect(front.id)); hidden {
		t.Error("turned 30 degrees, its front is hidden")
	}
	if r, hidden := tt.e.visiblePart(back.id, tt.e.absRect(back.id)); !hidden || r.W != 0 {
		t.Error("turned 150 degrees, its back shows")
	}
}
