package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// cardStrip is a strip of n cards w DIPs wide, that snaps as mode says,
// in a window 400 DIPs wide, with s tracking its offset.
func cardStrip(s *ScrollState, mode style.Snap, n int, w float32, align style.Alignment) func() {
	return func() {
		Row().ScrollSnap(mode).TrackScroll(s).Style(style.Overflow(style.ScrollX), style.Grow(1), style.Height(200)).Children(func() {
			for range n {
				Box().Style(style.Width(w), style.Height(100), style.NoShrink(true), style.SnapAlign(align))
			}
		})
	}
}

// settle lets what scrolls come to rest: the touchpad settle, and the
// glides end.
func settle(tt *Tester) {
	tt.Advance(snapSettle)
	for i := 0; tt.Animating() && i < 1000; i++ {
		tt.Frame()
	}
}

// notch turns the wheel at p by (dx, dy), not precisely, as a notch does.
func notch(tt *Tester, p Point, dx, dy float32) { tt.Wheel(p, dx, dy, false, 0) }

func TestSnapTouchpadSettles(t *testing.T) {
	s := NewScrollState()
	tt := NewTester(cardStrip(s, style.SnapMandatory, 10, 150, style.Start), 400, 200)
	at := Point{200, 50}
	// The fingers move it freely, and it rests once they settle.
	tt.Scroll(at, 100, 0)
	if s.X() != 100 {
		t.Fatalf("a touchpad scrolled to %v, want 100 at once", s.X())
	}
	tt.Advance(snapSettle / 2)
	if s.X() != 100 {
		t.Errorf("snapped before the touchpad settled: at %v", s.X())
	}
	// The momentum of a fling keeps it going.
	tt.Scroll(at, 20, 0)
	tt.Advance(snapSettle / 2)
	if s.X() != 120 {
		t.Errorf("snapped during the momentum: at %v", s.X())
	}
	tt.Advance(snapSettle)
	tt.Frame()
	if s.X() <= 120 || s.X() >= 150 {
		t.Errorf("settled, on the way to 150: at %v", s.X())
	}
	settle(tt)
	if s.X() != 150 || tt.Animating() {
		t.Errorf("at rest at %v, animating %v; want 150, not", s.X(), tt.Animating())
	}
	// Nearer the card it came from, it goes back to it.
	tt.Scroll(at, 60, 0)
	settle(tt)
	if s.X() != 150 {
		t.Errorf("60 past a card: at %v, want 150", s.X())
	}
	// The end, where the last cards' starts can't come, is a place too.
	tt.Scroll(at, 2000, 0)
	settle(tt)
	if s.X() != 1100 || s.MaxX() != 1100 {
		t.Errorf("at the end: at %v of %v, want 1100", s.X(), s.MaxX())
	}
}

func TestSnapWheelGoesToNext(t *testing.T) {
	s := NewScrollState()
	tt := NewTester(cardStrip(s, style.SnapMandatory, 10, 150, style.Start), 400, 200)
	at := Point{200, 50}
	// A notch goes to the next card, however short it is.
	notch(tt, at, 40, 0)
	tt.Advance(50 * time.Millisecond)
	if s.X() <= 0 || s.X() >= 150 {
		t.Errorf("a notch on its way: at %v", s.X())
	}
	settle(tt)
	if s.X() != 150 || tt.Animating() {
		t.Errorf("after a notch: at %v, animating %v; want 150", s.X(), tt.Animating())
	}
	// Notches on the way go a card further each.
	notch(tt, at, 40, 0)
	tt.Advance(20 * time.Millisecond)
	notch(tt, at, 40, 0)
	settle(tt)
	if s.X() != 450 {
		t.Errorf("after two notches: at %v, want 450", s.X())
	}
	// Back, a card.
	notch(tt, at, -40, 0)
	settle(tt)
	if s.X() != 300 {
		t.Errorf("a notch back: at %v, want 300", s.X())
	}
	// Notches far past the end stop there; at the end, a notch moves
	// nothing.
	for range 10 {
		notch(tt, at, 40, 0)
		tt.Advance(20 * time.Millisecond)
	}
	settle(tt)
	if s.X() != 1100 {
		t.Errorf("past the end: at %v, want 1100", s.X())
	}
	notch(tt, at, 40, 0)
	if tt.Animating() {
		t.Error("a notch at the end moved it")
	}
}

func TestSnapWheelPassesOnAtTheEnd(t *testing.T) {
	outer, inner := NewScrollState(), NewScrollState()
	tt := NewTester(func() {
		Row().TrackScroll(outer).Style(style.Overflow(style.ScrollX), style.Grow(1), style.Height(200)).Children(func() {
			Row().ScrollSnap(style.SnapMandatory).TrackScroll(inner).Style(style.Overflow(style.ScrollX), style.Width(300), style.Height(100), style.NoShrink(true)).Children(func() {
				for range 2 {
					Box().Style(style.Width(300), style.Height(100), style.NoShrink(true), style.SnapAlign(style.Start))
				}
			})
			Box().Style(style.Width(1000), style.Height(100), style.NoShrink(true))
		})
	}, 400, 200)
	at := Point{100, 50}
	notch(tt, at, 40, 0)
	settle(tt)
	if inner.X() != 300 || outer.X() != 0 {
		t.Fatalf("a notch: inner at %v, outer at %v; want 300, 0", inner.X(), outer.X())
	}
	// At the last place, notches scroll the container around it.
	notch(tt, at, 40, 0)
	settle(tt)
	if inner.X() != 300 || outer.X() != 40 {
		t.Errorf("a notch at the end: inner at %v, outer at %v; want 300, 40", inner.X(), outer.X())
	}
}

func TestSnapProximity(t *testing.T) {
	s := NewScrollState()
	tt := NewTester(func() {
		Row().ScrollSnap(style.SnapProximity).TrackScroll(s).Style(style.Overflow(style.ScrollX), style.Grow(1), style.Height(200), style.Gap(300)).Children(func() {
			for range 5 {
				Box().Style(style.Width(150), style.Height(100), style.NoShrink(true), style.SnapAlign(style.Start))
			}
		})
	}, 400, 200)
	at := Point{200, 50}
	// Far from a place, within a third of the view of none, it rests
	// where it stops.
	tt.Scroll(at, 200, 0)
	settle(tt)
	if s.X() != 200 {
		t.Errorf("between places: at %v, want 200", s.X())
	}
	// Near one, it snaps.
	tt.Scroll(at, 200, 0)
	settle(tt)
	if s.X() != 450 {
		t.Errorf("near a place: at %v, want 450", s.X())
	}
	// A notch goes to the next place only near it, and otherwise as far
	// as it scrolls.
	notch(tt, at, 40, 0)
	settle(tt)
	if s.X() != 490 {
		t.Errorf("a notch from a place: at %v, want 490", s.X())
	}
	notch(tt, at, 340, 0)
	settle(tt)
	if s.X() != 900 {
		t.Errorf("a notch near the next place: at %v, want 900", s.X())
	}
}

func TestSnapAlignments(t *testing.T) {
	for _, tc := range []struct {
		align style.Alignment
		rtl   bool
		// The third card, 350 to 500 DIPs from the start of the content,
		// after a gap of 50, rests at want.
		want float32
	}{
		{style.Start, false, 350},
		{style.Center, false, 225},
		{style.End, false, 100},
		// Right to left, the offset and Start count from the right, where
		// the content starts: the same.
		{style.Start, true, 350},
		{style.Center, true, 225},
		{style.End, true, 100},
	} {
		t.Run(fmt.Sprint(tc.align, tc.rtl), func(t *testing.T) {
			s := NewScrollState()
			tt := NewTester(func() {
				Row().ScrollSnap(style.SnapMandatory).TrackScroll(s).Style(style.Overflow(style.ScrollX), style.Grow(1), style.Height(200)).Children(func() {
					Box().Style(style.Width(50), style.NoShrink(true))
					for range 10 {
						Box().Style(style.Width(150), style.Height(100), style.NoShrink(true), style.SnapAlign(tc.align))
					}
				})
			}, 400, 200)
			if tc.rtl {
				tt.SetDirection(RightToLeft)
			}
			tt.Frame()
			s.ScrollTo(tc.want+30, 0)
			tt.Frame()
			// The user scrolls a bit, and lets go.
			dx := float32(0.1)
			if tc.rtl {
				dx = -dx
			}
			tt.Scroll(Point{200, 50}, dx, 0)
			settle(tt)
			if s.X() != tc.want {
				t.Errorf("at %v, want %v", s.X(), tc.want)
			}
		})
	}
}

func TestSnapBothAxes(t *testing.T) {
	s := NewScrollState()
	grid := func(st style.Attr) func() {
		return func() {
			Box().ScrollSnap(style.SnapMandatory).TrackScroll(s).Style(style.Overflow(style.ScrollBoth), style.Grow(1)).Children(func() {
				Column().Children(func() {
					for range 5 {
						Row().Children(func() {
							for range 5 {
								Box().Style(st)
							}
						})
					}
				})
			})
		}
	}
	tt := NewTester(grid(style.Of(style.Width(200), style.Height(200), style.NoShrink(true), style.SnapAlign(style.Start))), 300, 300)
	tt.Scroll(Point{150, 150}, 130, 250)
	settle(tt)
	if s.X() != 200 || s.Y() != 200 {
		t.Errorf("at %v, %v; want 200, 200", s.X(), s.Y())
	}
	// SnapAlignX snaps sideways only.
	s = NewScrollState()
	tt = NewTester(grid(style.Of(style.Width(200), style.Height(1000), style.NoShrink(true), style.SnapAlignX(style.Start))), 300, 300)
	tt.Scroll(Point{150, 150}, 130, 250)
	settle(tt)
	if s.X() != 200 || s.Y() != 250 {
		t.Errorf("snapping sideways only: at %v, %v; want 200, 250", s.X(), s.Y())
	}
}

func TestSnapLargeElementRestsAnywhereInIt(t *testing.T) {
	s := NewScrollState()
	tt := NewTester(func() {
		ScrollView().ScrollSnap(style.SnapMandatory).TrackScroll(s).Children(func() {
			for _, h := range []float32{200, 1000, 200} {
				Box().Style(style.Height(h), style.NoShrink(true), style.SnapAlign(style.Start))
			}
		})
	}, 200, 200)
	at := Point{100, 100}
	// Inside the tall element, it rests where it stops.
	tt.Scroll(at, 0, 500)
	settle(tt)
	if s.Y() != 500 {
		t.Errorf("in the tall element: at %v, want 500", s.Y())
	}
	// Notches scroll through it, and stop at its end, before the next.
	notch(tt, at, 0, 40)
	settle(tt)
	if s.Y() != 540 {
		t.Errorf("a notch in it: at %v, want 540", s.Y())
	}
	notch(tt, at, 0, 500)
	settle(tt)
	if s.Y() != 1000 {
		t.Errorf("a notch past its end: at %v, want 1000, its end", s.Y())
	}
	notch(tt, at, 0, 40)
	settle(tt)
	if s.Y() != 1200 {
		t.Errorf("a notch at its end: at %v, want 1200, the next", s.Y())
	}
}

func TestSnapStaysAtItsElementAsTheLayoutMoves(t *testing.T) {
	s := NewScrollState()
	tt := NewTester(cardStrip(s, style.SnapMandatory, 10, 150, style.Center), 400, 200)
	at := Point{200, 50}
	notch(tt, at, 40, 0)
	notch(tt, at, 40, 0)
	settle(tt)
	// The third card, from 300 to 450, is centered.
	if s.X() != 175 {
		t.Fatalf("after two notches: at %v, want 175", s.X())
	}
	tt.Resize(500, 200)
	tt.Frame()
	if s.X() != 125 {
		t.Errorf("wider: at %v, want 125, still centering the third card", s.X())
	}
	// Where the app scrolls it, it stays.
	s.ScrollTo(210, 0)
	tt.Frame()
	tt.Resize(400, 200)
	tt.Frame()
	if s.X() != 210 {
		t.Errorf("set by the app: at %v, want 210", s.X())
	}
}

func TestSnapFreshMandatoryRests(t *testing.T) {
	s := NewScrollState()
	s.ScrollTo(160, 0)
	tt := NewTester(cardStrip(s, style.SnapMandatory, 10, 150, style.Start), 400, 200)
	tt.Frame()
	if s.X() != 150 {
		t.Errorf("first shown at 160: at %v, want 150", s.X())
	}
}

func TestSnapAppTakesOver(t *testing.T) {
	s := NewScrollState()
	tt := NewTester(cardStrip(s, style.SnapMandatory, 10, 150, style.Start), 400, 200)
	at := Point{200, 50}
	notch(tt, at, 40, 0)
	tt.Advance(50 * time.Millisecond)
	s.ScrollTo(620, 0, Animation{Duration: 100 * time.Millisecond})
	settle(tt)
	if s.X() != 620 {
		t.Errorf("ScrollTo on the way: at %v, want 620", s.X())
	}
	tt.Scroll(at, 10, 0)
	tt.Advance(snapSettle / 2)
	s.ScrollTo(10, 0)
	settle(tt)
	if s.X() != 10 {
		t.Errorf("set while settling: at %v, want 10", s.X())
	}
}

func TestSnapReducedMotion(t *testing.T) {
	s := NewScrollState()
	tt := NewTester(cardStrip(s, style.SnapMandatory, 10, 150, style.Start), 400, 200)
	tt.SetReduceMotion(true)
	at := Point{200, 50}
	notch(tt, at, 40, 0)
	if s.X() != 150 {
		t.Errorf("a notch: at %v, want 150 at once", s.X())
	}
	tt.Scroll(at, 100, 0)
	tt.Advance(snapSettle)
	tt.Frame()
	if s.X() != 300 {
		t.Errorf("a touchpad settled: at %v, want 300 at once", s.X())
	}
}

func TestSnapScrollbarTrack(t *testing.T) {
	s := NewScrollState()
	tt := NewTester(cardStrip(s, style.SnapMandatory, 10, 150, style.Start), 400, 200)
	tt.MoveTo(Point{200, 100})
	// A press on the track past the thumb goes to the place nearest a
	// page on, 360 DIPs, past where it was.
	tt.Press(Point{390, 196}, 0)
	tt.Release(Point{390, 196})
	settle(tt)
	if s.X() != 300 {
		t.Errorf("a press on the track: at %v, want 300", s.X())
	}
}

func TestSnapOff(t *testing.T) {
	s := NewScrollState()
	tt := NewTester(cardStrip(s, 0, 10, 150, style.Start), 400, 200)
	tt.Scroll(Point{200, 50}, 100, 0)
	settle(tt)
	if s.X() != 100 {
		t.Errorf("without ScrollSnap: at %v, want 100", s.X())
	}
}

func TestSnapList(t *testing.T) {
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(1000), self, func(i int, r ListRow) {
			Box().Style(style.Height(varied(i)*3), style.SnapAlign(style.Start))
		}).Style(style.Padding(0), style.Grow(1))
		l.ScrollSnap(style.SnapMandatory)
	}, 300, 400)
	at := Point{100, 100}
	// Through rows not measured before, the touchpad settles at the top
	// of one.
	for range 5 {
		tt.Scroll(at, 0, 333)
	}
	settle(tt)
	// The boxes marking the places, inside the rows' padding.
	marked := func(i int) (Rect, bool) {
		for _, r := range l.v.rows {
			if r.i == i {
				return tt.e.absRect(tt.e.n(r.node).first), true
			}
		}
		return Rect{}, false
	}
	first := -1
	for i := range 1000 {
		if r, ok := marked(i); ok && r.Y >= -0.5 && r.Y < 0.5 {
			first = i
			break
		}
	}
	if first <= 0 {
		t.Fatal("at rest, no row starts at the top")
	}
	// A notch goes on to the next row.
	for i := 1; i <= 3; i++ {
		notch(tt, at, 0, 40)
		settle(tt)
		if r, _ := marked(first + i); r.Y < -0.5 || r.Y > 0.5 {
			t.Errorf("after %d notches, row %d starts at %v, want 0", i, first+i, r.Y)
		}
	}
}

// The arrows, a page and the ends go to a place, as notches of the wheel
// do: on to the next place that way, from the container the pointer is
// over or the one holding the focus.
func TestSnapKeysGoToNext(t *testing.T) {
	s := NewScrollState()
	tt := NewTester(cardStrip(s, style.SnapMandatory, 10, 150, style.Start), 400, 200)
	tt.MoveTo(Point{200, 50})
	tt.Key(0, KeyRight)
	settle(tt)
	if s.X() != 150 {
		t.Errorf("after Right: at %v, want 150", s.X())
	}
	tt.Key(0, KeyRight)
	tt.Key(0, KeyRight)
	settle(tt)
	if s.X() != 450 {
		t.Errorf("after Right twice: at %v, want 450", s.X())
	}
	tt.Key(0, KeyLeft)
	settle(tt)
	if s.X() != 300 {
		t.Errorf("after Left: at %v, want 300", s.X())
	}

	// Down the page, the keys go to the places of the rows.
	v := NewScrollState()
	tt = NewTester(func() {
		ScrollView().ScrollSnap(style.SnapMandatory).TrackScroll(v).Style(style.Padding(0)).Children(func() {
			Button("First").Style(style.Height(30), style.NoShrink(true), style.SnapAlign(style.Start))
			for range 29 {
				Box().Style(style.Height(30), style.NoShrink(true), style.SnapAlign(style.Start))
			}
		})
	}, 200, 100)
	if err := tt.Focus("First"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, KeyDown)
	settle(tt)
	if v.Y() != 30 {
		t.Errorf("after Down: at %v, want 30", v.Y())
	}
	// A page, 60 DIPs, on to the place nearest it past where it was.
	tt.Key(0, KeyPageDown)
	settle(tt)
	if v.Y() != 90 {
		t.Errorf("after PageDown: at %v, want 90", v.Y())
	}
	tt.Key(0, KeyEnd)
	settle(tt)
	if v.Y() != 800 {
		t.Errorf("after End: at %v, want 800", v.Y())
	}
	tt.Key(0, KeyHome)
	settle(tt)
	if v.Y() != 0 {
		t.Errorf("after Home: at %v, want 0", v.Y())
	}
}

// A container that snaps lines up the place of an element scrolled into
// view: the card around it is centered, not just shown, and stays there.
func TestSnapRevealLinesUp(t *testing.T) {
	s := NewScrollState()
	var inner [10]Element
	tt := NewTester(func() {
		Row().ScrollSnap(style.SnapMandatory).TrackScroll(s).Style(style.Overflow(style.ScrollX), style.Grow(1), style.Height(200)).Children(func() {
			for i := range 10 {
				Box().Style(style.Width(150), style.Height(100), style.NoShrink(true), style.SnapAlign(style.Center)).Children(func() {
					// Inside the card, what comes into view.
					inner[i] = Button(fmt.Sprintf("Card %d", i)).Style(style.Width(20), style.Height(20))
				})
			}
		})
	}, 400, 200)
	inner[4].ScrollIntoView(ScrollIntoViewOptions{})
	tt.Frame()
	// Card 4, from 600 to 750, is centered.
	if s.X() != 475 {
		t.Errorf("revealed: at %v, want 475", s.X())
	}
	settle(tt)
	if s.X() != 475 {
		t.Errorf("revealed, at rest: at %v, want 475", s.X())
	}
	// The focus moving to card 6 lines it up too.
	if err := tt.Focus("Card 5"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, KeyTab)
	settle(tt)
	if !tt.Focused("Card 6") || s.X() != 775 {
		t.Errorf("Tab to card 6: at %v, want 775", s.X())
	}
	// Smoothly, it glides to the place.
	inner[1].ScrollIntoView(ScrollIntoViewOptions{Align: style.End, Animation: &Smooth})
	tt.Frame()
	if !tt.Animating() {
		t.Error("a smooth reveal does not glide")
	}
	settle(tt)
	if s.X() != 25 {
		t.Errorf("revealed smoothly: at %v, want 25", s.X())
	}
}

// Down a page, an element taller than the view rests anywhere it fills
// it: the reveal shows its start.
func TestSnapRevealLargeElement(t *testing.T) {
	s := NewScrollState()
	var tall Element
	tt := NewTester(func() {
		ScrollView().ScrollSnap(style.SnapMandatory).TrackScroll(s).Style(style.Padding(0)).Children(func() {
			for i := range 10 {
				b := Box().Style(style.Height(60), style.NoShrink(true), style.SnapAlign(style.Start))
				if i == 5 {
					b.Style(style.Height(300), style.NoShrink(true), style.SnapAlign(style.Start)).Children(func() {
						Box().Style(style.Height(250), style.NoShrink(true))
						tall = Box().Style(style.Height(20), style.NoShrink(true))
					})
				}
			}
		})
	}, 200, 100)
	// The box at 550 in the tall element from 300 to 600: shown at the
	// bottom of the view, within the element's places.
	tall.ScrollIntoView(ScrollIntoViewOptions{})
	tt.Frame()
	settle(tt)
	if s.Y() != 470 {
		t.Errorf("revealed: at %v, want 470", s.Y())
	}
}

// flickX pans the strip at y from x0 to x1 in steps over the time ms takes,
// and lifts the finger: quick, it flings.
func flickX(tt *Tester, y, x0, x1 float32, ms int) {
	tt.FingerDown(Point{x0, y})
	const n = 6
	for i := 1; i <= n; i++ {
		tt.Advance(time.Duration(ms/n) * time.Millisecond)
		tt.FingerMove(Point{x0 + (x1-x0)*float32(i)/n, y})
	}
	tt.FingerUp(Point{x1, y})
}

// panStillX pans the strip at y from x0 to x1, holds the finger still, and
// lifts it: it does not fling.
func panStillX(tt *Tester, y, x0, x1 float32) {
	tt.FingerDown(Point{x0, y})
	const n = 6
	for i := 1; i <= n; i++ {
		tt.Advance(50 * time.Millisecond)
		tt.FingerMove(Point{x0 + (x1-x0)*float32(i)/n, y})
	}
	tt.Advance(300 * time.Millisecond)
	tt.FingerUp(Point{x1, y})
}

// SnapPaged: a flick goes one place on, however fast or gentle, and back;
// a drag let go of still rests at the nearest; the ends hold.
func TestSnapPagedOnePlaceAFlick(t *testing.T) {
	s := NewScrollState()
	tt := NewTester(cardStrip(s, style.SnapPaged, 10, 150, style.Start), 400, 200)
	for i, want := range []float32{150, 300, 450} {
		flickX(tt, 50, 300, 180, 96) // 1250 DIPs a second
		settle(tt)
		if s.X() != want {
			t.Fatalf("flick %d: at %v, want %v", i+1, s.X(), want)
		}
	}
	flickX(tt, 50, 180, 300, 96)
	settle(tt)
	if s.X() != 300 {
		t.Errorf("a flick back: at %v, want 300", s.X())
	}
	panStillX(tt, 50, 200, 140)
	settle(tt)
	if s.X() != 300 {
		t.Errorf("a drag of 60: at %v, want back at 300", s.X())
	}
	panStillX(tt, 50, 200, 100) // past half a card
	settle(tt)
	if s.X() != 450 {
		t.Errorf("a drag of 100: at %v, want 450", s.X())
	}
	flickX(tt, 50, 200, 160, 96) // a gentle flick, 40 DIPs in 96 ms
	settle(tt)
	if s.X() != 600 {
		t.Errorf("a gentle flick: at %v, want 600", s.X())
	}
	flickX(tt, 50, 160, 200, 96)
	settle(tt)
	if s.X() != 450 {
		t.Errorf("a gentle flick back: at %v, want 450", s.X())
	}
	s.ScrollTo(0, 0)
	settle(tt)
	flickX(tt, 50, 180, 300, 96)
	settle(tt)
	if s.X() != 0 {
		t.Errorf("a flick back at the start: at %v, want 0", s.X())
	}
	// A column pages down as a row does across.
	v := NewScrollState()
	tv := NewTester(func() {
		Column().ScrollSnap(style.SnapPaged).TrackScroll(v).Style(style.Overflow(style.Scroll), style.Width(400), style.Height(200)).Children(func() {
			for range 10 {
				Box().Style(style.Height(200), style.Width(100), style.NoShrink(true), style.SnapAlign(style.Start))
			}
		})
	}, 400, 200)
	tv.FingerDown(Point{50, 190})
	for i := 1; i <= 6; i++ {
		tv.Advance(16 * time.Millisecond)
		tv.FingerMove(Point{50, 190 - 120*float32(i)/6})
	}
	tv.FingerUp(Point{50, 70})
	settle(tv)
	if v.Y() != 200 {
		t.Errorf("a column flicked up: at %v, want 200", v.Y())
	}
	// Mandatory flings on past the next card.
	m := NewScrollState()
	tm := NewTester(cardStrip(m, style.SnapMandatory, 10, 150, style.Start), 400, 200)
	flickX(tm, 50, 300, 180, 96)
	settle(tm)
	if m.X() <= 150 {
		t.Errorf("a mandatory strip flung to %v: the test's flick is too slow", m.X())
	}
}

func TestSnapWheelInterruptsQueuedScroll(t *testing.T) {
	s := NewScrollState()
	tt := NewTester(cardStrip(s, style.SnapMandatory, 10, 150, style.Start), 400, 200)
	defer tt.Close()
	tt.Frame()
	s.ScrollTo(600, 0, Animation{Duration: 160 * time.Millisecond, Ease: Linear})
	notch(tt, Point{200, 50}, 40, 0)
	settle(tt)
	if s.X() != 150 {
		t.Errorf("wheel snapped to %v, want 150", s.X())
	}
}

func TestSnapPagedLiftInterruptsQueuedScroll(t *testing.T) {
	s := NewScrollState()
	tt := NewTester(cardStrip(s, style.SnapPaged, 10, 150, style.Start), 400, 200)
	defer tt.Close()
	tt.FingerDown(Point{300, 50})
	for x := float32(280); x >= 180; x -= 20 {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{x, 50})
	}
	s.ScrollTo(600, 0, Animation{Duration: 160 * time.Millisecond, Ease: Linear})
	tt.FingerUp(Point{180, 50})
	settle(tt)
	if s.X() != 150 {
		t.Errorf("flick snapped to %v, want 150", s.X())
	}
}
