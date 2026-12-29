package ui

import (
	"image"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// refreshTester is an Android pull to refresh, the times it fired and
// whether it refreshes.
func refreshTester(t *testing.T) (*Tester, Element, *Signal[bool], *int) {
	withOverscroll(t, overscrollStretch)
	refreshing := NewSignal(false)
	fired := new(int)
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).PullToRefresh(refreshing, func() { *fired++ }).Children(func() {
			Box().Style(style.Height(1000), style.NoShrink(true))
		})
	}, 200, 200)
	return tt, sv, refreshing, fired
}

// pulledOf is how far the indicator of sv was pulled.
func pulledOf(tt *Tester, sv Element) float32 {
	if o := tt.e.touch.(*fingers).overOf(sv.id); o != nil {
		return -o.over[1]
	}
	return 0
}

// pullTo puts a finger down and pulls until the indicator comes at least
// to, a DIP at a time, and returns where the finger is.
func pullTo(tt *Tester, sv Element, to float32) Point {
	at := Point{100, 20}
	tt.FingerDown(at)
	tt.Advance(time.Millisecond)
	for pulledOf(tt, sv) < to {
		at.Y++
		tt.FingerMove(at)
	}
	tt.Advance(16 * time.Millisecond)
	return at
}

// ringPixels counts the pixels of the ring within 15 DIPs of the disc's
// center (cx, cy) that differ from the disc's face: any ink, and dark ink
// at the ring's full alpha.
func ringPixels(img *image.RGBA, cx, cy int) (ink, dark int) {
	face := img.RGBAAt(cx+17, cy)
	for y := max(cy-15, 0); y <= cy+15; y++ {
		for x := cx - 15; x <= cx+15; x++ {
			if (x-cx)*(x-cx)+(y-cy)*(y-cy) > 15*15 {
				continue
			}
			c := img.RGBAAt(x, y)
			if d := int(face.R) - int(c.R); d > 12 {
				ink++
				if c.R < 160 {
					dark++
				}
			}
		}
	}
	return ink, dark
}

// On Android the indicator follows half the finger, with no band, and
// its disc comes down from above the container's top, as
// SwipeRefreshLayout's: empty for the first 40% of the way to refresh,
// then with a dim ring growing, which brightens where it refreshes.
func TestSwipeRefreshPulls(t *testing.T) {
	tt, sv, _, fired := refreshTester(t)
	at := pullTo(tt, sv, 20)
	o := tt.e.touch.(*fingers).overOf(sv.id)
	if o.over[1] != o.raw[1]*swipeDragRate {
		t.Errorf("the finger pulled %v, the indicator came %v", -o.raw[1], -o.over[1])
	}
	// The disc's top is 40 above where it rests: 20 of it shows.
	img := tt.Image()
	bg := img.RGBAAt(5, 5)
	bottom := swipeTop(pulledOf(tt, sv)) + swipeDisc
	if img.RGBAAt(100, 5) == bg || img.RGBAAt(100, int(bottom)+12) != bg {
		t.Errorf("pulled %v, the disc does not show down to %v", pulledOf(tt, sv), bottom)
	}
	// Short of 40% of the way, no ring.
	for pulledOf(tt, sv) < swipeRefreshPull*0.35 {
		at.Y++
		tt.FingerMove(at)
	}
	tt.Advance(16 * time.Millisecond)
	cy := int(swipeTop(pulledOf(tt, sv)) + swipeDisc/2)
	if ink, _ := ringPixels(tt.Image(), 100, cy); ink != 0 {
		t.Errorf("pulled %v, a ring of %d pixels", pulledOf(tt, sv), ink)
	}
	// Most of the way: a dim ring.
	for pulledOf(tt, sv) < swipeRefreshPull*0.9 {
		at.Y++
		tt.FingerMove(at)
	}
	tt.Advance(swipeFade)
	cy = int(swipeTop(pulledOf(tt, sv)) + swipeDisc/2)
	ink, dark := ringPixels(tt.Image(), 100, cy)
	if ink < 20 || dark != 0 {
		t.Errorf("pulled %v, a ring of %d pixels, %d at full alpha", pulledOf(tt, sv), ink, dark)
	}
	// Far enough: bright, after a fade.
	for pulledOf(tt, sv) < swipeRefreshPull {
		at.Y++
		tt.FingerMove(at)
	}
	tt.Advance(swipeFade / 3)
	_, mid := ringPixels(tt.Image(), 100, int(swipeTop(pulledOf(tt, sv))+swipeDisc/2))
	tt.Advance(swipeFade)
	cy = int(swipeTop(pulledOf(tt, sv)) + swipeDisc/2)
	if cy != swipeRefreshPull-swipeDisc+swipeDisc/2 {
		t.Errorf("at the way to refresh, the disc's center is at %v", cy)
	}
	_, dark = ringPixels(tt.Image(), 100, cy)
	if dark < 20 || mid >= dark {
		t.Errorf("pulled far enough, %d pixels at full alpha, %d during the fade", dark, mid)
	}
	// Past it, the disc goes on slower, up to the way again.
	top := swipeTop(pulledOf(tt, sv))
	for range 200 {
		at.Y++
		tt.FingerMove(at)
	}
	if got := swipeTop(pulledOf(tt, sv)); got <= top || got > top+swipeRefreshPull {
		t.Errorf("pulled %v, the disc's top is at %v, from %v", pulledOf(tt, sv), got, top)
	}
	tt.FingerUp(at)
	if *fired != 1 {
		t.Errorf("fired %d times", *fired)
	}
}

// A finger scrolling back to the top can't pull the indicator down until
// it lifts and starts a new pull there.
func TestSwipeRefreshStartsAtTop(t *testing.T) {
	for _, tc := range []struct {
		name  string
		start func(*Tester, Element)
	}{
		{"below the top", func(tt *Tester, sv Element) {
			sv.ScrollTo(0, 300)
			tt.FingerDown(Point{100, 20})
			tt.FingerMove(Point{100, 40}) // past the slop
		}},
		{"back at the top before panning", func(tt *Tester, sv Element) {
			sv.ScrollTo(0, 300)
			tt.FingerDown(Point{100, 20})
			sv.ScrollTo(0, 0)
			tt.FingerMove(Point{100, 40})
		}},
		{"scroll away and back", func(tt *Tester, _ Element) {
			tt.FingerDown(Point{100, 360})
			tt.FingerMove(Point{100, 340})
			tt.FingerMove(Point{100, 40})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tt, sv, refreshing, fired := refreshTester(t)
			tt.Resize(200, 600)
			tc.start(tt, sv)
			tt.FingerMove(Point{100, 500}) // at least 160 DIPs past the top
			tt.FingerMove(Point{100, 520}) // keep going from the top
			if y, _ := scrollOf(tt, sv); y != 0 || pulledOf(tt, sv) != 0 {
				t.Errorf("scrolled to %v, pulled %v", y, pulledOf(tt, sv))
			}
			tt.FingerUp(Point{100, 520})
			if *fired != 0 || refreshing.Peek() {
				t.Fatalf("scrolling to the top refreshed: fired %d, refreshing %v", *fired, refreshing.Peek())
			}

			tt.FingerDown(Point{100, 20})
			tt.FingerMove(Point{100, 40})
			tt.FingerMove(Point{100, 190})
			tt.FingerUp(Point{100, 190})
			if *fired != 1 || !refreshing.Peek() {
				t.Errorf("pulling from the top: fired %d, refreshing %v", *fired, refreshing.Peek())
			}
		})
	}
}

// Starting a drag while the previous refresh shrinks away must not
// turn that animation into a new pull below the top.
func TestSwipeRefreshDuringShrink(t *testing.T) {
	tt, sv, refreshing, fired := refreshTester(t)
	tt.Resize(200, 600)
	tt.e.enableTouch()
	sv.ScrollTo(0, 300)
	refreshing.Set(true)
	tt.Frame()
	tt.Advance(swipeGrow)
	refreshing.Set(false)
	tt.Frame()
	if got := pulledOf(tt, sv); got != swipeRefreshPull {
		t.Fatalf("shrinking, the indicator is %v down", got)
	}
	tt.FingerDown(Point{100, 20})
	tt.FingerMove(Point{100, 40})
	tt.FingerMove(Point{100, 500})
	if y, _ := scrollOf(tt, sv); y != 0 {
		t.Errorf("scrolled to %v, pulled %v", y, pulledOf(tt, sv))
	}
	tt.FingerUp(Point{100, 500})
	if *fired != 0 || refreshing.Peek() {
		t.Errorf("caught a shrinking indicator: fired %d, refreshing %v", *fired, refreshing.Peek())
	}
}

// A child scrolling itself before yielding to its parent has already
// taken the gesture, even when the parent was at the top.
func TestSwipeRefreshAfterChildScroll(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	refreshing := NewSignal(false)
	fired := 0
	offset := float32(100)
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).PullToRefresh(refreshing, func() { fired++ }).Children(func() {
			Box().Style(style.Width(style.Fill), style.Height(1000), style.NoShrink(true)).OnScroll(func(ev ScrollEvent) bool {
				was := offset
				offset = max(0, offset+ev.DY)
				return offset != was
			})
		})
	}, 200, 400)
	tt.FingerDown(Point{100, 20})
	tt.FingerMove(Point{100, 40})
	tt.FingerMove(Point{100, 140})
	if offset != 0 {
		t.Fatalf("child at %v", offset)
	}
	tt.FingerMove(Point{100, 320})
	if got := pulledOf(tt, sv); got != 0 {
		t.Errorf("after scrolling a child, pulled %v", got)
	}
	tt.FingerUp(Point{100, 320})
	if fired != 0 || refreshing.Peek() {
		t.Errorf("after scrolling a child: fired %d, refreshing %v", fired, refreshing.Peek())
	}
}

// A pull short of SwipeRefreshLayout's 64 DIPs doesn't refresh, though
// iOS's 60 would, and its disc goes back up empty, decelerating, in
// 200ms.
func TestSwipeRefreshShortPull(t *testing.T) {
	tt, sv, refreshing, fired := refreshTester(t)
	at := pullTo(tt, sv, refreshPull)
	if pulledOf(tt, sv) >= swipeRefreshPull {
		t.Fatalf("pulled %v", pulledOf(tt, sv))
	}
	from, lift := pulledOf(tt, sv), tt.now
	tt.FingerUp(at)
	if *fired != 0 || refreshing.Peek() {
		t.Fatalf("pulled %v, it refreshed", from)
	}
	tt.Advance(swipeMove/2 - 2*refresh)
	// DecelerateInterpolator(2): 1 - (1-t)⁴ of the way.
	u := 1 - float64(tt.now.Sub(lift))/float64(swipeMove)
	if got, want := pulledOf(tt, sv), from*float32(u*u*u*u); math.Abs(float64(got-want)) > 0.01 {
		t.Errorf("%v after the lift, it is %v down, want %v", tt.now.Sub(lift), got, want)
	}
	cy := int(swipeTop(pulledOf(tt, sv)) + swipeDisc/2)
	if ink, _ := ringPixels(tt.Image(), 100, cy); ink != 0 {
		t.Errorf("going back, a ring of %d pixels", ink)
	}
	tt.Advance(swipeMove / 2)
	if pulledOf(tt, sv) != 0 {
		t.Errorf("after 200ms, it is %v down", pulledOf(tt, sv))
	}
	tt.Advance(time.Second) // the scroll bars fade
	if tt.FingersMoving() {
		t.Error("back up, it moves on")
	}
}

// Let go far enough, the disc settles where it rests in 200ms with its
// ring as it was, then spins; a refresh ending shrinks it away in 150ms
// where it is.
func TestSwipeRefreshSpinsAndShrinks(t *testing.T) {
	tt, sv, refreshing, fired := refreshTester(t)
	at := pullTo(tt, sv, swipeRefreshPull*1.5)
	tt.FingerUp(at)
	if *fired != 1 || !refreshing.Peek() {
		t.Fatalf("fired %d, refreshing %v", *fired, refreshing.Peek())
	}
	tt.Advance(swipeMove)
	tt.Frame()
	if got := pulledOf(tt, sv); got != swipeRefreshPull {
		t.Fatalf("settled %v down", got)
	}
	const cx, cy = 100, swipeRefreshPull - swipeDisc/2
	// The spinner turns: its frames differ, each with a ring, at full
	// alpha, on the disc.
	var frames []*image.RGBA
	for range 6 {
		tt.Advance(100 * time.Millisecond)
		img := tt.Image()
		if _, dark := ringPixels(img, cx, cy); dark < 4 {
			t.Errorf("spinning, %d pixels of ring", dark)
		}
		frames = append(frames, img)
	}
	for i := 1; i < len(frames); i++ {
		if same(frames[i-1], frames[i]) {
			t.Errorf("spinning, frames %d and %d are the same", i-1, i)
		}
	}
	if !tt.FingersMoving() {
		t.Error("spinning, no frames are asked for")
	}
	refreshing.Set(false)
	tt.Advance(swipeShrink / 2)
	if got := pulledOf(tt, sv); got != swipeRefreshPull {
		t.Errorf("shrinking, it moved to %v", got)
	}
	img := tt.Image()
	bg := img.RGBAAt(5, 5)
	if img.RGBAAt(cx+swipeDisc/2-3, cy) != bg || img.RGBAAt(cx, cy) == bg {
		t.Error("halfway through shrinking, the disc is not smaller")
	}
	tt.Advance(swipeShrink / 2)
	if pulledOf(tt, sv) != 0 {
		t.Errorf("shrunk, it is %v down", pulledOf(tt, sv))
	}
	if tt.Image().RGBAAt(cx, cy) != bg {
		t.Error("shrunk, the disc shows")
	}
	tt.Advance(time.Second)
	if tt.FingersMoving() {
		t.Error("shrunk, it moves on")
	}
}

// Set refreshing by the app, the disc grows in where it rests, spinning,
// as SwipeRefreshLayout's setRefreshing(true).
func TestSwipeRefreshSetGrows(t *testing.T) {
	tt, sv, refreshing, _ := refreshTester(t)
	tt.e.enableTouch()
	tt.Frame()
	refreshing.Set(true)
	tt.Frame()
	if got := pulledOf(tt, sv); got != swipeRefreshPull {
		t.Fatalf("refreshing, it is %v down", got)
	}
	const cx, cy = 100, swipeRefreshPull - swipeDisc/2
	tt.Advance(swipeGrow / 4)
	img := tt.Image()
	bg := img.RGBAAt(5, 5)
	if img.RGBAAt(cx+swipeDisc/2-3, cy) != bg {
		t.Error("growing, the disc is full size")
	}
	tt.Advance(swipeGrow)
	img = tt.Image()
	if img.RGBAAt(cx+swipeDisc/2-3, cy) == bg {
		t.Error("grown, the disc is not full size")
	}
	if _, dark := ringPixels(img, cx, cy); dark < 4 {
		t.Errorf("grown, %d pixels of ring", dark)
	}
}

// The ring follows SwipeRefreshLayout's moveSpinner, and the spinner
// CircularProgressDrawable's cycles: it never jumps, from the ring let go
// through its drawing in and its cycles, and its arc stays between 0.01
// and 0.8 of a circle.
func TestSwipeRefreshArcs(t *testing.T) {
	if a := swipeArcAt(swipeRefreshPull * 0.4); a.end != 0 || a.arrow != 0 {
		t.Errorf("at 40%%, %+v", a)
	}
	if a := swipeArcAt(swipeRefreshPull); a.end != swipeMaxArc || a.arrow != 1 {
		t.Errorf("at the way, %+v", a)
	}
	if top := swipeTop(swipeRefreshPull * 10); top != 2*swipeRefreshPull-swipeDisc {
		t.Errorf("far past, the disc's top at %v", top)
	}
	for _, s := range []swipeState{{arc: swipeArcAt(swipeRefreshPull * 1.3)}, {}} {
		last := s.spinner(-time.Millisecond)
		for d := time.Duration(0); d < 5*swipeCycle; d += time.Millisecond {
			a := s.spinner(d)
			head, tail := a.end+a.rotation, a.start+a.rotation
			if dh, dt := head-(last.end+last.rotation), tail-(last.start+last.rotation); abs32(dh) > 0.01 || abs32(dt) > 0.01 {
				t.Fatalf("from %+v at %v, it jumps by %v, %v", s.arc, d, dh, dt)
			}
			if l := a.end - a.start; d > swipeCycle && (l < swipeMinArc-1e-4 || l > swipeMaxArc+1e-4) {
				t.Fatalf("at %v, an arc of %v", d, l)
			}
			last = a
		}
	}
}

func same(a, b *image.RGBA) bool {
	for i := range a.Pix {
		if a.Pix[i] != b.Pix[i] {
			return false
		}
	}
	return true
}
