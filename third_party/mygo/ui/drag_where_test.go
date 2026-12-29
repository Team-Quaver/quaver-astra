package ui

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// stroke moves a finger from p by dx and dy, once it rested, and lifts it.
func stroke(tt *Tester, p Point, rest time.Duration, dx, dy float32) {
	const n = 5
	tt.FingerDown(p)
	tt.Advance(rest)
	for i := float32(1); i <= n; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{p.X + dx*i/n, p.Y + dy*i/n})
	}
	tt.Advance(time.Second)
	tt.FingerUp(Point{p.X + dx, p.Y + dy})
	tt.Frame()
}

// A finger landing where DragWhere says drags the element from there, held
// still or whichever way it goes, whatever scrolls or drags around it.
// Elsewhere it pans what the element scrolls, or what is around it, and a
// tap clicks. A mouse drags all of it.
func TestDragWhere(t *testing.T) {
	const strip = 160 // the element drags from there on
	kinds := map[PointerEventKind]string{PointerPress: "press", PointerMove: "move", PointerRelease: "release", PointerCancel: "cancel"}
	for _, scrolls := range []bool{true, false} {
		t.Run(fmt.Sprintf("scrolls itself %v", scrolls), func(t *testing.T) {
			var heard []PointerEvent
			var asked []Point
			var scrolled, paged float32
			clicks := 0
			outer := NewScrollState()
			tt := NewTester(func() {
				pager := Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, 0, 0, 20)).DragAxis(style.Horizontal)
				last := float32(0)
				pager.OnPointer(func(ev PointerEvent) {
					if ev.Kind != PointerPress {
						paged += ev.X - last
					}
					last = ev.X
				}).Children(func() {
					ScrollView().TrackScroll(outer).Style(style.Height(300)).Children(func() {
						el := Box().Style(style.Width(200), style.Height(600), style.NoShrink(true)).
							OnClick(func() { clicks++ }).
							OnPointer(func(ev PointerEvent) { heard = append(heard, ev) }).
							DragWhere(func(x, y float32) bool {
								asked = append(asked, Point{x, y})
								return x >= strip
							})
						if scrolls {
							el.OnScroll(func(ev ScrollEvent) bool { scrolled += ev.DY; return true })
						}
					})
				})
			}, 240, 300)
			told := func() (s []string) {
				for _, ev := range heard {
					if k := kinds[ev.Kind]; len(s) == 0 || s[len(s)-1] != k {
						s = append(s, k)
					}
				}
				return s
			}
			reset := func() { heard, asked, scrolled, paged, clicks = nil, nil, 0, 0, 0 }
			still := func(what string) {
				t.Helper()
				if scrolled != 0 || paged != 0 || outer.Y() != 0 {
					t.Errorf("%s scrolled it %v and what is around it %v, and turned the page %v, want nothing", what, scrolled, outer.Y(), paged)
				}
			}

			// The element starts 20 in: at is where the finger is in it.
			at := Point{180, 200}
			tt.FingerDown(Point{at.X + 20, at.Y})
			if got := told(); !slices.Equal(got, []string{"press"}) || heard[0].X != at.X || heard[0].Y != at.Y || heard[0].Pointer != PointerTouch {
				t.Fatalf("a finger landing where it drags told it %v (%+v), want a press at %v", got, heard, at)
			}
			if len(asked) != 1 || asked[0] != at {
				t.Errorf("DragWhere was asked %v, want %v", asked, at)
			}
			tt.Advance(time.Second)
			if got := told(); !slices.Equal(got, []string{"press"}) {
				t.Errorf("held still where it drags, a finger told it %v", got)
			}
			// It wavers, short of a drag.
			tt.FingerMove(Point{at.X + 17, at.Y + 5})
			tt.FingerUp(Point{at.X + 17, at.Y + 5})
			if got := told(); !slices.Equal(got, []string{"press", "release"}) || clicks != 1 || heard[1].X != at.X || heard[1].Y != at.Y {
				t.Errorf("a tap where it drags told it %v (%+v) and clicked %d times", got, heard, clicks)
			}
			for _, way := range []Point{{0, -100}, {0, 60}, {-100, 0}} {
				reset()
				stroke(tt, Point{at.X + 20, at.Y}, 0, way.X, way.Y)
				if got := told(); !slices.Equal(got, []string{"press", "move", "release"}) {
					t.Errorf("a finger dragging it by %v told it %v", way, got)
				}
				if ev := heard[len(heard)-1]; ev.X != at.X+way.X || ev.Y != at.Y+way.Y {
					t.Errorf("a finger dragging it by %v let go at %v, %v", way, ev.X, ev.Y)
				}
				still(fmt.Sprintf("dragging it by %v", way))
			}
			// Nor does a native sheet around it take the finger.
			if !tt.SurfaceScrollsAt(Point{at.X + 20, at.Y}, 20) {
				t.Error("a sheet around it takes a finger going down where it drags")
			}

			// Elsewhere a quick finger presses nothing, and one that rested
			// takes its press back.
			for _, rest := range []time.Duration{0, 200 * time.Millisecond} {
				reset()
				outer.ScrollTo(0, 0)
				tt.Frame()
				stroke(tt, Point{60, 200}, rest, 0, -100)
				want := []string(nil)
				if rest > 0 {
					want = []string{"press", "cancel"}
				}
				if got := told(); !slices.Equal(got, want) || clicks != 0 {
					t.Errorf("a finger scrolling after %v told it %v and clicked %d times, want %v", rest, got, clicks, want)
				}
				if went := scrolled + outer.Y(); went != 80 || (scrolled != 0) != scrolls {
					t.Errorf("a finger going up 100 after %v scrolled it %v and what is around it %v", rest, scrolled, outer.Y())
				}
			}
			reset()
			outer.ScrollTo(0, 0)
			tt.Frame()
			stroke(tt, Point{160, 200}, 0, -100, 0)
			if paged > -80 || len(heard) != 0 {
				t.Errorf("a finger going across turned the page %v, and told the element %v", paged, told())
			}
			reset()
			tt.FingerDown(Point{60, 200})
			tt.FingerMove(Point{63, 205})
			tt.FingerUp(Point{63, 205})
			if got := told(); !slices.Equal(got, []string{"press", "release"}) || clicks != 1 || heard[1].X != 40 || heard[1].Y != 200 {
				t.Errorf("a tap told it %v (%+v) and clicked %d times", got, heard, clicks)
			}

			reset()
			tt.PressButton(Point{60, 200}, 0, 1)
			tt.MoveTo(Point{60, 100})
			tt.ReleaseButton(Point{60, 100}, 0)
			if got := told(); !slices.Equal(got, []string{"press", "move", "release"}) || len(asked) != 0 {
				t.Errorf("a mouse dragging it told it %v, and asked DragWhere %v", got, asked)
			}
			still("a mouse dragging it")
		})
	}
}

// DragAxis still claims its way where DragWhere does not.
func TestDragWhereWithDragAxis(t *testing.T) {
	var moves int
	var scrolled float32
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(200)).DragAxis(style.Horizontal).
			OnPointer(func(ev PointerEvent) {
				if ev.Kind == PointerMove {
					moves++
				}
			}).
			OnScroll(func(ev ScrollEvent) bool { scrolled += ev.DY; return true }).
			DragWhere(func(x, y float32) bool { return x >= 160 })
	}, 200, 200)
	for _, c := range []struct {
		from           Point
		dx, dy         float32
		drags, scrolls bool
	}{
		{Point{60, 150}, 60, 0, true, false},
		{Point{60, 150}, 0, -60, false, true},
		{Point{180, 150}, 0, -60, true, false},
		{Point{180, 150}, -60, 0, true, false},
	} {
		moves, scrolled = 0, 0
		stroke(tt, c.from, 0, c.dx, c.dy)
		if (moves > 0) != c.drags || (scrolled != 0) != c.scrolls {
			t.Errorf("a finger going %v, %v from %v moved it %d times and scrolled it %v", c.dx, c.dy, c.from, moves, scrolled)
		}
	}
}

// An editor that scrolls itself, as the code editor, is pressed as a finger
// lifts: one that rested before it scrolls tells it nothing, and leaves the
// focus, for which a phone shows its keyboard. Held on, it chooses a word,
// whatever was pressed last.
func TestTouchPressesEditorAsItLifts(t *testing.T) {
	var clicks []int
	var scrolled float32
	c := &primitiveClient{text: "alpha beta"}
	tt := NewTester(func() {
		Column().Children(func() {
			Button("Elsewhere").Style(style.Height(40))
			Box().Style(style.Width(200), style.Height(200)).TextInputClient(c).
				OnPointer(func(ev PointerEvent) {
					if ev.Kind == PointerPress {
						clicks = append(clicks, ev.Clicks)
					}
				}).
				OnScroll(func(ev ScrollEvent) bool { scrolled += ev.DY; return true })
		})
	}, 200, 240)
	p := Point{100, 200}
	stroke(tt, p, 300*time.Millisecond, 0, -100)
	if active, _ := tt.TextInputActive(); len(clicks) != 0 || active || scrolled != 80 {
		t.Errorf("a finger that rested and went up 100 pressed it %v, gave it the keyboard %v and scrolled it %v", clicks, active, scrolled)
	}
	tt.FingerDown(p)
	tt.Advance(300 * time.Millisecond)
	if active, _ := tt.TextInputActive(); len(clicks) != 0 || active {
		t.Errorf("a finger resting on it pressed it %v and gave it the keyboard %v", clicks, active)
	}
	tt.FingerUp(p)
	if active, _ := tt.TextInputActive(); !slices.Equal(clicks, []int{1}) || !active {
		t.Errorf("a tap pressed it %v and gave it the keyboard %v", clicks, active)
	}
	if err := tt.Click("Elsewhere"); err != nil {
		t.Fatal(err)
	}
	clicks = nil
	tt.FingerDown(p)
	tt.Advance(time.Second)
	tt.FingerUp(p)
	if !slices.Equal(clicks, []int{2}) {
		t.Errorf("a finger held on it pressed it %v, want a double click", clicks)
	}
}

// A finger going down a page a little aslant scrolls the page over what
// scrolls sideways itself, as a code block, and over what takes every scroll,
// as a map, moves that both ways.
func TestTouchPansPageOverSidewaysScroller(t *testing.T) {
	for _, takesAll := range []bool{false, true} {
		t.Run(fmt.Sprintf("takes all %v", takesAll), func(t *testing.T) {
			var inX, inY float32
			page := NewScrollState()
			tt := NewTester(func() {
				ScrollView().TrackScroll(page).Style(style.Width(200), style.Height(200)).Children(func() {
					Box().Style(style.Width(200), style.Height(1000), style.NoShrink(true)).OnScroll(func(ev ScrollEvent) bool {
						if !takesAll && ev.DX == 0 {
							return false
						}
						inX += ev.DX
						if takesAll {
							inY += ev.DY
						}
						return true
					})
				})
			}, 200, 200)
			stroke(tt, Point{100, 150}, 0, -10, -100)
			if takesAll {
				if inX != 8 || inY != 80 || page.Y() != 0 {
					t.Errorf("a finger going up 100 and across 10 moved it %v, %v and the page %v", inX, inY, page.Y())
				}
				return
			}
			if inX != 0 || page.Y() != 80 {
				t.Errorf("a finger going up 100 and across 10 moved it across %v and the page %v, want the page alone", inX, page.Y())
			}
			stroke(tt, Point{100, 150}, 0, -100, -10)
			if inX != 80 || page.Y() != 80 {
				t.Errorf("a finger going across 100 and up 10 moved it across %v and the page to %v", inX, page.Y())
			}
		})
	}
}
