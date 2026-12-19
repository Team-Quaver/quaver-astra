package ui

import (
	"strconv"
	"testing"

	st "github.com/egoist/mygo/style"
)

func mustFind(t *testing.T, tt *Tester, id string) Rect {
	t.Helper()
	r, ok := tt.Find(id)
	if !ok {
		t.Fatalf("no element %q", id)
	}
	return r
}

// TestHitSlopGrowsHitArea: st.HitSlop(5) lets an 18x18 box take a click
// 5 DIPs past its bottom edge, hover and press, with its box unchanged;
// a release past the grown box clicks nothing. A neighbour's own box wins
// over the slop that reaches into it.
func TestHitSlopGrowsHitArea(t *testing.T) {
	clicks := 0
	neighbourClicks := 0
	hovered := false
	tt := NewTester(func() {
		Column().Children(func() {
			Row().Children(func() {
				Box().Label("target").Style(st.Width(18), st.Height(18), st.HitSlop(5), st.Cursor(st.CursorPointer)).
					OnClick(func() { clicks++ }).
					OnHover(func(on bool) { hovered = on })
				Box().Style(st.Width(3), st.Height(18))
				Box().Label("neighbour").Style(st.Width(18), st.Height(18)).
					OnClick(func() { neighbourClicks++ })
			})
		})
	}, 200, 100)
	tt.Frame()
	box := mustFind(t, tt, "target")
	nb := mustFind(t, tt, "neighbour")
	if box.W != 18 || box.H != 18 {
		t.Fatalf("box = %v, want 18x18 (slop changes no layout)", box)
	}
	// 4 DIPs past the bottom edge, on the centre line: inside the grown
	// box, outside the box, over no neighbour.
	at := Point{box.X + box.W/2, box.Y + box.H + 4}
	tt.ClickAt(at)
	tt.Frame()
	if clicks != 1 {
		t.Fatalf("click in slop: clicks = %d, want 1", clicks)
	}
	// Hover follows the grown box.
	tt.MoveTo(at)
	tt.Frame()
	if !hovered {
		t.Fatal("not hovered in slop")
	}
	// A release past the grown box clicks nothing: press in the slop,
	// move out, release.
	tt.Press(at, 0)
	out := Point{box.X + box.W/2, box.Y + box.H + 20}
	tt.MoveTo(out)
	tt.Release(out)
	tt.Frame()
	if clicks != 1 {
		t.Fatalf("release past slop clicked: clicks = %d, want 1", clicks)
	}
	// Exact wins: nb.X+1 is in the neighbour's own box and also in the
	// target's grown box (18 + 3 gap + 1 < 18 + 5). The neighbour takes
	// it, not the target.
	if nb.X+1 >= box.X+box.W+5 {
		t.Skipf("test geometry: neighbour point %v not in target grown box %v", nb.X+1, box)
	}
	tt.ClickAt(Point{nb.X + 1, nb.Y + nb.H/2})
	tt.Frame()
	if neighbourClicks != 1 || clicks != 1 {
		t.Fatalf("neighbour's own box lost to slop: neighbour = %d, target = %d, want 1, 1", neighbourClicks, clicks)
	}
}

// TestHitSlopClipAndPassThrough: a slop cut by an ancestor's clip takes
// no clicks past the clip, and neither does a PassThrough element's.
func TestHitSlopClipAndPassThrough(t *testing.T) {
	clicks := 0
	tt := NewTester(func() {
		Column().Label("clipbox").Style(st.Width(60), st.Height(60), st.Overflow(st.Clip)).Children(func() {
			Box().Label("clipped").Style(st.Width(18), st.Height(18), st.HitSlop(50)).
				OnClick(func() { clicks++ })
		})
	}, 200, 100)
	tt.Frame()
	b := mustFind(t, tt, "clipped")
	clip := mustFind(t, tt, "clipbox")
	// 4 DIPs past the clipped box's right edge, inside the clip: clicks.
	tt.ClickAt(Point{b.X + b.W + 4, b.Y + b.H/2})
	tt.Frame()
	if clicks != 1 {
		t.Fatalf("click in slop inside clip: clicks = %d, want 1", clicks)
	}
	// Past the clip's right edge but still in the grown box: no click.
	tt.ClickAt(Point{clip.X + clip.W + 5, b.Y + b.H/2})
	tt.Frame()
	if clicks != 1 {
		t.Fatalf("click past clip through slop: clicks = %d, want 1", clicks)
	}

	clicks = 0
	tt2 := NewTester(func() {
		Box().Label("through").Style(st.Width(18), st.Height(18), st.HitSlop(10)).
			PassThrough(true).
			OnClick(func() { clicks++ })
	}, 200, 100)
	tt2.Frame()
	b2 := mustFind(t, tt2, "through")
	tt2.ClickAt(Point{b2.X + b2.W + 4, b2.Y + b2.H/2})
	tt2.Frame()
	if clicks != 0 {
		t.Fatalf("PassThrough slop clicked: clicks = %d, want 0", clicks)
	}
}

// A button's slop takes the pointer over the clickable row it is in.
func TestHitSlopInsideClickable(t *testing.T) {
	var row, button int
	tt := NewTester(func() {
		Box().Label("row").Style(st.Width(100), st.Height(40), st.Padding(11)).OnClick(func() { row++ }).Children(func() {
			Box().Label("button").Style(st.Width(18), st.Height(18), st.HitSlop(8)).OnClick(func() { button++ })
		})
	}, 200, 100)
	tt.Frame()
	b := mustFind(t, tt, "button")
	tt.ClickAt(Point{b.X + b.W + 5, b.Y + 9})
	if row != 0 || button != 1 {
		t.Fatalf("in the button's slop, over its row: row %d, button %d clicks, want 0, 1", row, button)
	}
	tt.ClickAt(Point{b.X + b.W + 12, b.Y + 9})
	if row != 1 || button != 1 {
		t.Fatalf("past the button's slop, over its row: row %d, button %d clicks, want 1, 1", row, button)
	}
}

// Between two elements whose slops overlap, the nearer takes the press.
func TestHitSlopNearest(t *testing.T) {
	var a, b int
	tt := NewTester(func() {
		Row().Style(st.Gap(10), st.Padding(20)).Children(func() {
			Box().Label("a").Style(st.Width(18), st.Height(18), st.HitSlop(10)).OnClick(func() { a++ })
			Box().Label("b").Style(st.Width(18), st.Height(18), st.HitSlop(10)).OnClick(func() { b++ })
		})
	}, 200, 100)
	tt.Frame()
	r := mustFind(t, tt, "a")
	tt.ClickAt(Point{r.X + r.W + 3, r.Y + 9})
	if a != 1 || b != 0 {
		t.Fatalf("3 DIPs from a, 7 from b: a %d, b %d clicks, want 1, 0", a, b)
	}
	tt.ClickAt(Point{r.X + r.W + 7, r.Y + 9})
	if a != 1 || b != 1 {
		t.Fatalf("7 DIPs from a, 3 from b: a %d, b %d clicks, want 1, 1", a, b)
	}
}

// A long column finds its children at a point by an index, which a slop
// reaches out of.
func TestHitSlopInLongColumn(t *testing.T) {
	clicks := make([]int, 60)
	tt := NewTester(func() {
		Column().Style(st.Gap(12), st.AlignSelf(st.Start)).Children(func() {
			for i := range clicks {
				Box().Label(strconv.Itoa(i)).Style(st.Width(18), st.Height(18), st.NoShrink(true), st.HitSlop(5)).OnClick(func() { clicks[i]++ })
			}
		})
	}, 200, 2000)
	tt.Frame()
	r := mustFind(t, tt, "30")
	tt.ClickAt(Point{r.X + 9, r.Y + r.H + 3})
	tt.ClickAt(Point{r.X + 9, r.Y - 3})
	if clicks[30] != 2 {
		t.Fatalf("3 DIPs under and over the 31st: %v, want it clicked twice", clicks)
	}
}

// Elements in a layer have their slops too.
func TestHitSlopInDialog(t *testing.T) {
	clicks := 0
	open := NewSignal(true)
	tt := NewTester(func() {
		Dialog(open, func(Element) {
			Box().Style(st.Padding(20)).Children(func() {
				Box().Label("button").Style(st.Width(18), st.Height(18), st.HitSlop(8)).OnClick(func() { clicks++ })
			})
		})
	}, 400, 300)
	tt.Frame()
	tt.Advance(1e9)
	b := mustFind(t, tt, "button")
	tt.ClickAt(Point{b.X + b.W + 5, b.Y + 9})
	if clicks != 1 || !open.Peek() {
		t.Fatalf("in a dialog: %d clicks, open %v, want 1, true", clicks, open.Peek())
	}
}

// The button of a popover closes it, pressed in its slop as in its box.
func TestHitSlopOfPopoverButton(t *testing.T) {
	open := NewSignal(false)
	tt := NewTester(func() {
		Box().Style(st.Padding(20)).Children(func() {
			b := Box().Label("button").Style(st.Width(18), st.Height(18), st.HitSlop(8)).OnClick(func() { open.Set(!open.Peek()) })
			Popover(b, open, func(Element) { Text("inside") })
		})
	}, 400, 300)
	tt.Frame()
	b := mustFind(t, tt, "button")
	at := Point{b.X - 5, b.Y + 9}
	tt.ClickAt(at)
	tt.Advance(1e9)
	if !open.Peek() {
		t.Fatal("a click in the slop did not open the popover")
	}
	tt.ClickAt(at)
	tt.Advance(1e9)
	if open.Peek() {
		t.Fatal("a second click in the slop left the popover open")
	}
}

// Released over a neighbour's own box, the press clicks neither.
func TestHitSlopReleasedOverNeighbour(t *testing.T) {
	var a, b int
	tt := NewTester(func() {
		Row().Style(st.Gap(3), st.Padding(20)).Children(func() {
			Box().Label("a").Style(st.Width(18), st.Height(18), st.HitSlop(10)).OnClick(func() { a++ })
			Box().Label("b").Style(st.Width(18), st.Height(18)).OnClick(func() { b++ })
		})
	}, 200, 100)
	tt.Frame()
	r, nb := mustFind(t, tt, "a"), mustFind(t, tt, "b")
	at := Point{nb.X + 2, nb.Y + 9}
	tt.Press(r.Center(), 0)
	tt.MoveTo(at)
	tt.Release(at)
	if a != 0 || b != 0 {
		t.Fatalf("a %d, b %d clicks, want none", a, b)
	}
}

// A binding's slop, set after the first frame, and a state's grow it too.
func TestHitSlopReactive(t *testing.T) {
	clicks := 0
	slop := NewSignal[float32](0)
	tt := NewTester(func() {
		Box().Style(st.Padding(20)).Children(func() {
			Box().Label("button").Style(st.Width(18), st.Height(18), st.HitSlop(slop)).OnClick(func() { clicks++ })
		})
	}, 200, 100)
	tt.Frame()
	b := mustFind(t, tt, "button")
	at := Point{b.X - 5, b.Y + 9}
	tt.ClickAt(at)
	slop.Set(8)
	tt.Frame()
	tt.ClickAt(at)
	if clicks != 1 {
		t.Fatalf("%d clicks, want 1, once the slop grew", clicks)
	}
	slop.Set(2)
	tt.Frame()
	tt.ClickAt(at)
	if clicks != 1 {
		t.Fatalf("%d clicks, want 1 still, once the slop shrank", clicks)
	}
}

// s.HitSlopStart is on the right in a layout right to left.
func TestHitSlopRightToLeft(t *testing.T) {
	clicks := 0
	tt := NewTester(func() {
		Box().Style(st.Padding(20)).Direction(RightToLeft).Children(func() {
			Box().Label("button").Style(st.Width(18), st.Height(18), st.HitSlopStart(8)).OnClick(func() { clicks++ })
		})
	}, 200, 100)
	tt.Frame()
	b := mustFind(t, tt, "button")
	tt.ClickAt(Point{b.X - 5, b.Y + 9})
	if clicks != 0 {
		t.Fatal("clicked on the left")
	}
	tt.ClickAt(Point{b.X + b.W + 5, b.Y + 9})
	if clicks != 1 {
		t.Fatal("not clicked on the right")
	}
}

// Pressed in its slop and dragged there, the element's row, which shows
// it while hovered, hovers on, and a right click opens the element's menu.
func TestHitSlopPastItsRow(t *testing.T) {
	var hover, menu bool
	clicks := 0
	tt := NewTester(func() {
		Box().Style(st.Padding(20)).Children(func() {
			Box().Style(st.AlignSelf(st.Start)).OnHover(func(on bool) { hover = on }).Children(func() {
				Box().Label("button").Style(st.Width(18), st.Height(18), st.HitSlop(8)).
					OnClick(func() { clicks++ }).ContextMenu(func(*Menu) { menu = true })
			})
		})
	}, 200, 100)
	tt.Frame()
	b := mustFind(t, tt, "button")
	at := Point{b.X + 9, b.Y - 4}
	tt.MoveTo(at)
	tt.Press(at, 0)
	to := Point{b.X + 10, b.Y - 5}
	tt.MoveTo(to)
	if !hover {
		t.Error("dragged in the slop, the row lost the hover")
	}
	tt.Release(to)
	if clicks != 1 {
		t.Errorf("%d clicks, want 1", clicks)
	}
	tt.RightClickAt(at)
	if !menu {
		t.Error("a right click in the slop opened no menu")
	}
}

// Past a posed element's box as it shows, and past the box of one that
// clips what is inside it, the slop takes the pointer; a negative one is
// as none.
func TestHitSlopPosedClippingNegative(t *testing.T) {
	var posed, clips, negative int
	tt := NewTester(func() {
		Column().Style(st.Padding(20), st.Gap(40), st.Align(st.Start)).Children(func() {
			Box().Label("posed").Style(st.Width(18), st.Height(18), st.X(50), st.HitSlop(8)).OnClick(func() { posed++ })
			Box().Label("clips").Style(st.Width(18), st.Height(18), st.Overflow(st.Clip), st.HitSlop(8)).
				OnClick(func() { clips++ }).Children(func() { Text("x") })
			Box().Label("negative").Style(st.Width(18), st.Height(18), st.HitSlop(-4)).OnClick(func() { negative++ })
		})
	}, 200, 200)
	tt.Frame()
	tt.ClickAt(Point{20 + 50 + 18 + 5, 29})
	c, n := mustFind(t, tt, "clips"), mustFind(t, tt, "negative")
	tt.ClickAt(Point{c.X + c.W + 5, c.Y + 9})
	tt.ClickAt(Point{n.X + 1, n.Y + 1})
	tt.ClickAt(Point{n.X - 1, n.Y + 1})
	if posed != 1 || clips != 1 || negative != 1 {
		t.Fatalf("posed %d, clips %d, negative %d clicks, want 1 each", posed, clips, negative)
	}
}

// A finger landing in a title bar button's slop presses it, and does not
// move the window.
func TestHitSlopOverDragWindow(t *testing.T) {
	var e *engine
	clicks := 0
	tt := NewTester(func() {
		e = here().e
		Row().DragWindow().Style(st.Width(200), st.Height(40), st.Padding(11)).Children(func() {
			Box().Label("button").Style(st.Width(18), st.Height(18), st.HitSlop(8)).OnClick(func() { clicks++ })
		})
	}, 200, 100)
	tt.Frame()
	b := mustFind(t, tt, "button")
	in, past := Point{b.X + b.W + 5, b.Y + 9}, Point{b.X + b.W + 20, b.Y + 9}
	if e.dragRegionAt(in) || !e.dragRegionAt(past) {
		t.Fatalf("drag region in the slop %v, past it %v, want false, true", e.dragRegionAt(in), e.dragRegionAt(past))
	}
	tt.ClickAt(in)
	if clicks != 1 || tt.WindowDrags() != 0 {
		t.Fatalf("%d clicks, %d drags, want 1, 0", clicks, tt.WindowDrags())
	}
}

// What hears of a press around the element hears of one in its slop.
func TestHitSlopPressObservers(t *testing.T) {
	var in, out, seen int
	tt := NewTester(func() {
		Box().Style(st.Padding(20)).Children(func() {
			Box().Label("button").Style(st.Width(18), st.Height(18), st.HitSlop(8)).OnClick(func() {}).
				OnPressInside(func() { in++ }).OnPressOutside(func() { out++ }).
				ObserveInput(func(ev InputEvent) {
					if ev.Kind == InputPointerDown {
						seen++
					}
				})
		})
	}, 200, 100)
	tt.Frame()
	b := mustFind(t, tt, "button")
	tt.ClickAt(Point{b.X + b.W + 5, b.Y + 9})
	if in != 1 || out != 0 || seen != 1 {
		t.Fatalf("inside %d, outside %d, observed %d, want 1, 0, 1", in, out, seen)
	}
}
