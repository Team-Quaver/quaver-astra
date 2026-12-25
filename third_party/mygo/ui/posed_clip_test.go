package ui

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// TestInViewUnderPosedClip checks that a box in a scroll view is in view
// where a pose of an element around both shows it, as the pose changes:
// moved past where the layout put the scroll view, scrolled out of it
// though not of that place, and with a margin, in DIPs of the window.
func TestInViewUnderPosedClip(t *testing.T) {
	x, y, scale := NewSignal[float32](0), NewSignal[float32](0), NewSignal[float32](1)
	var first, below, near Reader[bool]
	tt := NewTester(func() {
		Column().Style(style.Padding(100, 0, 0, 120)).Children(func() {
			Column().Style(style.Width(32), style.X(x), style.Y(y), style.Scale(scale)).Children(func() {
				ScrollView().Style(style.Height(60)).Children(func() {
					first = Box().Style(style.Width(32), style.Height(32)).InView(InViewOptions{})
					Box().Style(style.Height(40))
					b := Box().Style(style.Width(32), style.Height(32))
					below, near = b.InView(InViewOptions{}), b.InView(InViewOptions{Margin: style.Edges{Bottom: 20}})
				})
			})
		})
	}, 400, 300)
	defer tt.Close()
	for _, s := range []struct {
		x, y, scale        float32
		first, below, near bool
	}{
		{0, 0, 1, true, false, true},
		{-40, 0, 1, true, false, true},
		{40, 0, 1, true, false, true},
		{0, 70, 1, true, false, true},
		{0, -30, 1, true, false, true},    // below shows nowhere, but where the scroll view was laid out
		{-160, 0, 1, false, false, false}, // out of the window
		{0, 0, 2, true, false, false},     // 24 DIPs below the edge
		{-40, 0, 0.5, true, false, true},  // 6 below it
		{0, 0, 1, true, false, true},
	} {
		x.Set(s.x)
		y.Set(s.y)
		scale.Set(s.scale)
		tt.Frame()
		tt.Frame()
		if first.Peek() != s.first || below.Peek() != s.below || near.Peek() != s.near {
			t.Errorf("moved by %v, %v at scale %v: the first box in view %v, want %v; the one below %v, want %v, and within 20 DIPs %v, want %v",
				s.x, s.y, s.scale, first.Peek(), s.first, below.Peek(), s.below, near.Peek(), s.near)
		}
	}
}

// TestInViewAsPainted nests boxes that clip, scroll and are posed at
// random around a red box, which must be in view just when a pixel of it
// is painted.
func TestInViewAsPainted(t *testing.T) {
	shown := 0
	const n = 300
	for seed := range uint64(n) {
		rng := rand.New(rand.NewPCG(seed, 4425))
		var in Reader[bool]
		var views []Element
		even := func(lo, hi int) float32 { return float32(2 * (lo/2 + rng.IntN((hi-lo)/2+1))) }
		tt := NewTester(func() {
			var nest func(depth int)
			nest = func(depth int) {
				if depth == 0 {
					in = Box().Style(style.Width(24), style.Height(24), style.Shrink(0), style.Background(style.RGBA(255, 0, 0, 1))).InView(InViewOptions{})
					return
				}
				st := []style.Attr{style.Width(even(40, 120)), style.Height(even(40, 120)), style.Shrink(0), style.Padding(even(0, 40), 0, 0, even(0, 40))}
				if rng.IntN(2) == 0 {
					st = append(st, style.X(even(-50, 50)), style.Y(even(-50, 50)))
				}
				if rng.IntN(4) == 0 {
					st = append(st, style.Scale(2))
				}
				switch rng.IntN(5) {
				case 0:
					st = append(st, style.Overflow(style.Clip))
				case 1:
					st = append(st, style.Overflow(style.ClipX))
				case 2:
					st = append(st, style.Overflow(style.ClipY))
				case 3:
					views = append(views, ScrollView().Style(st...).Children(func() {
						nest(depth - 1)
						Box().Style(style.Height(200), style.Shrink(0))
					}))
					return
				}
				Box().Style(st...).Children(func() { nest(depth - 1) })
			}
			nest(4)
		}, 200, 200)
		for _, v := range views {
			v.ScrollTo(0, even(0, 40))
		}
		tt.Frame()
		tt.Frame()
		img, red := tt.Image(), false
		for i := 0; i < len(img.Pix); i += 4 {
			// Darker under the thumb of a scrollbar.
			if img.Pix[i] > 100 && img.Pix[i+1] < 60 && img.Pix[i+2] < 60 {
				red = true
				break
			}
		}
		if red {
			shown++
		}
		if in.Peek() != red {
			t.Errorf("seed %d: in view %v, painted %v", seed, in.Peek(), red)
		}
		tt.Close()
	}
	if shown < n/10 || shown > n*9/10 {
		t.Fatalf("the box shows in %d of %d windows, too few or many to tell", shown, n)
	}
}

// TestInViewFlying checks that an element flying in from another's place,
// out of the clips around it, is in view and takes the focus all the way.
func TestInViewFlying(t *testing.T) {
	there := NewSignal(false)
	var in Reader[bool]
	tt := spatialTester(func() {
		Show(func() bool { return !there.Get() }, func() {
			Box().Style(with(boxAt(0, 0, 20, 20), Animate(flying)))
		})
		Box().Style(with(boxAt(200, 0, 100, 100), style.Overflow(style.Clip))).Children(func() {
			Show(there, func() {
				in = Button("hero").Style(with(boxAt(0, 0, 20, 20), Animate(flying))).InView(InViewOptions{})
			})
		})
	}, 300, 100)
	defer tt.Close()
	there.Set(true)
	tt.Frame()
	tt.Advance(34 * time.Millisecond) // 50 ms in, halfway
	id := tt.find("hero")
	if b := tt.e.shownBox(id); !flown(tt, id) || b.X <= 20 || b.X >= 180 {
		t.Fatalf("halfway, the hero shows at %v, flying %v", b, flown(tt, id))
	}
	if !tt.e.inViewOf(id, InViewOptions{}) || tt.e.shownClip(id) != (Rect{0, 0, 300, 100}) {
		t.Errorf("halfway, in view %v, cut by %v", tt.e.inViewOf(id, InViewOptions{}), tt.e.shownClip(id))
	}
	settle(tt)
	if !in.Peek() || tt.e.shownClip(id) != (Rect{200, 0, 100, 100}) {
		t.Errorf("once there, in view %v, cut by %v", in.Peek(), tt.e.shownClip(id))
	}
}

// TestSpatialFocusUnderPosedClip moves the focus with the arrows among
// buttons in a scroll view that a pose moved past where it was laid out.
func TestSpatialFocusUnderPosedClip(t *testing.T) {
	names := []string{"Field", "One", "Two"}
	tt := spatialTester(func() {
		Column().Children(func() {
			Button("Field").Style(style.Width(80), style.Height(30))
			Column().Style(style.Width(80), style.X(200)).Children(func() {
				ScrollView().Style(style.Height(100)).Children(func() {
					Button("One").Style(style.Width(80), style.Height(30))
					Button("Two").Style(style.Width(80), style.Height(30))
				})
			})
		})
	}, 400, 300)
	defer tt.Close()
	if got := focusedOf(tt, names...); got != "Field" {
		t.Fatalf("the focus starts on %q", got)
	}
	for i, s := range []struct {
		key  Key
		want string
	}{{KeyDown, "One"}, {KeyDown, "Two"}, {KeyUp, "One"}, {KeyUp, "Field"}} {
		tt.Key(0, s.key)
		if got := focusedOf(tt, names...); got != s.want {
			t.Fatalf("step %d (%v): the focus is on %q, want %q", i, s.key, got, s.want)
		}
	}
}

// TestSelectableUnderPosedClip drags from a text past the end of its
// last line, in a clipping box that a pose moved past where it was laid
// out: the selection reaches the text's end.
func TestSelectableUnderPosedClip(t *testing.T) {
	for _, x := range []float32{0, 200} {
		tt := NewTester(func() {
			Column().Selectable().Style(style.Width(100), style.X(x)).Children(func() {
				Column().Style(style.Overflow(style.Clip)).Children(func() {
					Text("first")
					Text("last")
				})
			})
		}, 400, 200)
		from, end := textAt(t, tt, "first", 0), textAt(t, tt, "last", 4)
		tt.Drag(Point{from.X + x, from.Y}, Point{end.X + x + 30, end.Y + 60})
		if got := copied(tt); got != "first\nlast" {
			t.Errorf("moved by %v, a drag past the last line copied %q", x, got)
		}
		tt.Close()
	}
}
