package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// Pre-1.0's tests of presses the system cancels, or that the window
// losing the keyboard ends (ui/pointer_cancel_test.go at 53e31139c).

// A press the system cancels (Pointer Events' pointercancel) ends with no
// click: the button is pressed no more, and the next press clicks as
// usual.
func TestPointerCancelClicksNothing(t *testing.T) {
	clicks, rightClicks, canceled := 0, 0, 0
	pressed := false
	tt := NewTester(func() {
		Button("Send").OnClick(func() { clicks++ }).OnPress(func(down bool) { pressed = down }).
			OnPointer(func(ev PointerEvent) {
				switch {
				case ev.Kind == PointerCancel:
					canceled++
				case ev.Kind == PointerRelease && ev.Button == 1:
					rightClicks++
				}
			})
	}, 200, 100)
	r, _ := tt.Find("Send")
	p := r.Center()
	tt.Press(p, 0)
	if !pressed {
		t.Fatal("the button pressed is not pressed")
	}
	tt.CancelPress()
	if clicks != 0 || pressed || canceled != 1 {
		t.Fatalf("canceled: %d clicks, pressed %v, canceled %d times; want 0, false, 1", clicks, pressed, canceled)
	}
	tt.Frame()
	if canceled != 1 {
		t.Fatalf("the cancel told %d times, want 1", canceled)
	}
	// The release the system kept never comes; one coming anyway, with
	// nothing pressed, clicks nothing either.
	tt.Release(p)
	if clicks != 0 {
		t.Fatalf("a stray release after a cancel clicked %d times", clicks)
	}
	tt.ClickAt(p)
	if clicks != 1 || canceled != 1 {
		t.Fatalf("after the cancel, a click: %d clicks, %d cancels; want 1, 1", clicks, canceled)
	}
	// The secondary button's press canceled right-clicks nothing.
	tt.PressButton(p, 1, 1)
	tt.CancelPress()
	if rightClicks != 0 || canceled != 2 {
		t.Fatalf("a canceled right press: %d right clicks, %d cancels", rightClicks, canceled)
	}
	tt.PressButton(p, 1, 1)
	tt.ReleaseButton(p, 1)
	if rightClicks != 1 {
		t.Fatalf("a right click after a cancel: %d right clicks, want 1", rightClicks)
	}
}

// The element pressed hears the cancel of the button pressed, so that it
// lets go of what it holds; observers see it too, as a release that is
// Canceled. A cancel with nothing pressed tells nothing.
func TestPointerCancelReachesHandleInput(t *testing.T) {
	var got []PointerEvent
	var seen []InputEvent
	fired := 0
	armed := false
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(200)).ObserveInput(func(ev InputEvent) {
			if ev.Kind == InputPointerUp {
				seen = append(seen, ev)
			}
		}).Children(func() {
			Box().Label("pad").Style(style.Width(120), style.Height(40)).OnPointer(func(ev PointerEvent) {
				switch ev.Kind {
				case PointerPress:
					armed = true
				case PointerRelease, PointerCancel:
					got = append(got, ev)
					if armed && ev.Kind == PointerRelease {
						fired++
					}
					armed = false
				}
			})
		})
	}, 200, 200)
	tt.ClickAt(Point{20, 20})
	if len(got) != 1 || got[0].Kind != PointerRelease || fired != 1 {
		t.Fatalf("a click: releases %+v, fired %d", got, fired)
	}
	if len(seen) != 1 || seen[0].Canceled {
		t.Fatalf("a click: an observer saw %+v", seen)
	}
	got, seen = nil, nil
	tt.PressButton(Point{20, 20}, 2, 1)
	tt.MoveTo(Point{60, 30})
	tt.CancelPress()
	if len(got) != 1 || got[0].Kind != PointerCancel || got[0].Button != 2 || fired != 1 || armed {
		t.Fatalf("a middle press canceled: releases %+v, fired %d, armed %v", got, fired, armed)
	}
	if len(seen) != 1 || !seen[0].Canceled || seen[0].Button != 2 {
		t.Fatalf("an observer saw %+v of a canceled press", seen)
	}
	got, seen = nil, nil
	tt.CancelPress()
	if len(got) != 0 || len(seen) != 0 {
		t.Fatalf("a cancel with nothing pressed sent %+v, observed %+v", got, seen)
	}
	tt.Press(Point{20, 20}, 0)
	tt.Release(Point{20, 20})
	if len(got) != 1 || got[0].Kind != PointerRelease || fired != 2 {
		t.Fatalf("a click after the cancel: releases %+v, fired %d", got, fired)
	}
}

// The window losing the keyboard ends a press as the system cancelling it
// does: the element pressed hears a cancel, and the press clicks nothing.
func TestPointerCancelOnBlur(t *testing.T) {
	var got []PointerEvent
	var seen []InputEvent
	clicks, canceled := 0, 0
	tt := NewTester(func() {
		Column().ObserveInput(func(ev InputEvent) {
			if ev.Kind == InputPointerUp {
				seen = append(seen, ev)
			}
		}).Children(func() {
			Box().Label("pad").Style(style.Width(100), style.Height(40)).OnPointer(func(ev PointerEvent) {
				if ev.Kind == PointerRelease || ev.Kind == PointerCancel {
					got = append(got, ev)
				}
			})
			Button("Send").OnClick(func() { clicks++ }).OnPointer(func(ev PointerEvent) {
				if ev.Kind == PointerCancel {
					canceled++
				}
			})
		})
	}, 200, 200)
	tt.Press(Point{20, 20}, 0)
	tt.SetFocused(false)
	if len(got) != 1 || got[0].Kind != PointerCancel {
		t.Fatalf("the window lost the keyboard while pressed: releases %+v, want one cancel", got)
	}
	if len(seen) != 1 || !seen[0].Canceled {
		t.Fatalf("the window lost the keyboard while pressed: an observer saw %+v", seen)
	}
	tt.SetFocused(true)
	r, _ := tt.Find("Send")
	tt.Press(Point{r.X + 5, r.Y + 5}, 0)
	tt.SetFocused(false)
	tt.Release(Point{r.X + 5, r.Y + 5})
	if clicks != 0 || canceled != 1 {
		t.Fatalf("a press ended by the window losing the keyboard: %d clicks, %d cancels; want 0, 1", clicks, canceled)
	}
}

// valueDragging reports whether a value drags in tt's window.
func valueDragging(tt *Tester) bool {
	d, ok := tt.e.gesture.(*dragger)
	return ok && d.active != nil
}

// The window losing the keyboard during a list's reorder gives the drag
// up, dropping nothing, and the next drag reorders.
func TestDragCanceledOnBlur(t *testing.T) {
	items := []string{"a", "b", "c"}
	var moves [][]int
	tt := NewTester(func() {
		List(ints(len(items)), self, func(i int, _ ListRow) {
			Text(items[i]).Style(style.Padding(8))
		}).Style(style.Grow(1)).
			Reorder(func(rows []int, to int) { moves = append(moves, append(slices.Clone(rows), to)) })
	}, 300, 400)
	a, c := tcRect(tt, "a"), tcRect(tt, "c")
	tt.Press(Point{a.X + 5, a.Center().Y}, 0)
	tt.MoveTo(Point{a.X + 13, a.Center().Y + 8})
	tt.MoveTo(Point{c.X + 5, c.Y + c.H})
	if !valueDragging(tt) {
		t.Fatal("the drag did not start")
	}
	tt.SetFocused(false)
	if valueDragging(tt) || tt.e.pressed != 0 {
		t.Fatal("the drag or the press outlived the window losing the keyboard")
	}
	tt.Release(Point{c.X + 5, c.Y + c.H})
	if len(moves) != 0 {
		t.Fatalf("losing the keyboard reordered the list: %v", moves)
	}
	tt.SetFocused(true)
	tcDrag(tt, Point{a.X + 5, a.Center().Y}, Point{c.X + 5, c.Y + c.H})
	if len(moves) != 1 {
		t.Fatalf("a drag after the window lost the keyboard reordered %v", moves)
	}
}

// The window losing the keyboard while a scroll bar's thumb drags lets
// the thumb go.
func TestScrollbarDragCanceledOnBlur(t *testing.T) {
	tt, sc := scrollerTester(ScrollbarStyle{}, nil)
	tt.MoveTo(Point{50, 50})
	g := tt.e.barGeometry(sc.node(), tt.e.absRect(sc.node()))
	x, y := g.v.X+g.v.W/2, g.v.Y+g.v.H/2
	tt.Press(Point{x, y}, 0)
	if tt.e.barDrag.id == 0 {
		t.Fatal("the scroll bar's drag did not start")
	}
	tt.MoveTo(Point{x, y + 20})
	tt.SetFocused(false)
	if tt.e.barDrag.id != 0 {
		t.Fatal("the scroll bar's drag outlived the window losing the keyboard")
	}
	was := tt.e.ext[sc.node()].scroll.scrollY
	tt.MoveTo(Point{x, y + 40})
	if tt.e.ext[sc.node()].scroll.scrollY != was {
		t.Fatal("the thumb let go still follows the pointer")
	}
}

// A value dragged when the system cancels the press drops nowhere and is
// not missed, as one given up with Escape.
func TestPointerCancelDropsNothing(t *testing.T) {
	dropped, missed, clicks := 0, 0, 0
	tt := NewTester(func() {
		Column().Style(style.Gap(20), style.Padding(20)).Children(func() {
			tcBox("Source", 100, 40).Drag("hello").OnClick(func() { clicks++ }).
				OnDragMissed(func(Point) { missed++ })
			tcBox("Target", 200, 100).OnDrop(func(string, Point) { dropped++ })
		})
	}, 400, 400)
	src, target := tcRect(tt, "Source"), tcRect(tt, "Target")
	tt.Press(Point{src.X + 10, src.Y + 10}, 0)
	tt.MoveTo(Point{src.X + 30, src.Y + 30})
	tt.MoveTo(Point{target.X + 20, target.Y + 20})
	tt.CancelPress()
	if dropped != 0 || missed != 0 || clicks != 0 {
		t.Fatalf("a drag canceled over its target: %d drops, %d misses, %d clicks", dropped, missed, clicks)
	}
	if valueDragging(tt) || tt.e.pressed != 0 {
		t.Fatal("the drag or the press outlived the cancel")
	}
	tcDrag(tt, Point{src.X + 10, src.Y + 10}, Point{target.X + 20, target.Y + 20})
	if dropped != 1 {
		t.Fatalf("a drag after the cancel dropped %d times, want 1", dropped)
	}
}

// A drag the system cancels is no release: a handle previewing a width
// as it drags undoes the preview, and one let go commits it.
func TestPointerCancelEndsNoDrag(t *testing.T) {
	width, preview := float32(100), float32(0)
	var from float32
	ended := 0
	tt := NewTester(func() {
		Box().Label("handle").Style(style.Width(20), style.Height(20)).OnPointer(func(ev PointerEvent) {
			switch ev.Kind {
			case PointerPress:
				from = ev.Window.X
			case PointerMove:
				preview = ev.Window.X - from
			case PointerCancel:
				preview = 0
			case PointerRelease:
				width, preview = width+preview, 0
				ended++
			}
		})
	}, 200, 200)
	tt.Press(Point{10, 10}, 0)
	tt.MoveTo(Point{30, 10})
	tt.MoveTo(Point{50, 10})
	if preview != 40 {
		t.Fatalf("dragged by 40, the preview is %v", preview)
	}
	tt.CancelPress()
	if width != 100 || preview != 0 || ended != 0 {
		t.Fatalf("a drag canceled: width %v, preview %v, ended %d times; want 100, 0, 0", width, preview, ended)
	}
	tt.Press(Point{10, 10}, 0)
	tt.MoveTo(Point{30, 10})
	tt.MoveTo(Point{50, 10})
	tt.Release(Point{50, 10})
	if width != 140 || ended != 1 {
		t.Fatalf("a drag let go: width %v, ended %d times; want 140, 1", width, ended)
	}
}

// A Draggable element whose press the system takes throws nothing: it
// goes back to where the press took it.
func TestPointerCancelDraggableGoesBack(t *testing.T) {
	offset := NewSignal(Point{})
	clicks := 0
	tt := dragTester(offset, DraggableOptions{
		Axis:   style.Horizontal,
		Bounds: &Rect{W: 200},
		Snap:   Nearest(Point{}, Point{X: 200}),
	}, &clicks)
	card := tt.find("card")
	// Fast enough that a release would throw it to 200.
	throwCard(tt, Point{25, 25}, 96, 0, 6)
	if offset.Peek() != (Point{X: 96}) {
		t.Fatalf("dragged by 96, the offset is %v", offset.Peek())
	}
	tt.CancelPress()
	if offset.Peek() != (Point{}) {
		t.Fatalf("canceled, it rests at %v, want where the press took it", offset.Peek())
	}
	// Unthrown, it goes straight back, never further than where it was.
	last := float32(96)
	for i := 0; i < 200 && tt.Animating(); i++ {
		x := tt.e.ext[card].more.motion.drag.x
		if x > last+0.01 {
			t.Fatalf("canceled at 96, it went on to %v: thrown", x)
		}
		last = x
		tt.Frame()
	}
	tt.Advance(2 * time.Second)
	if r := dragCard(t, tt); r.X != 0 || tt.Animating() || clicks != 0 {
		t.Fatalf("back at rest, the card shows at %v (%d clicks)", r, clicks)
	}
}

// A menu opened by a press, waiting for the release to choose the item
// under it, chooses nothing when the press is canceled or the window
// loses the keyboard.
func TestPointerCancelChoosesNoMenuItem(t *testing.T) {
	for _, blur := range []bool{false, true} {
		var chose []string
		tt := NewTester(func() {
			Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
				PopoverMenuButton("File", func(m *Menu) {
					m.Item("New").OnClick(func() { chose = append(chose, "New") })
					m.Item("Open").OnClick(func() { chose = append(chose, "Open") })
				})
			})
		}, 400, 400)
		tt.PressButton(box(t, tt, "File").Center(), 0, 1)
		o := box(t, tt, "Open")
		tt.MoveTo(o.Center())
		if blur {
			tt.SetFocused(false)
		} else {
			tt.CancelPress()
		}
		tt.ReleaseButton(o.Center(), 0)
		if len(chose) != 0 {
			t.Errorf("blur %v: the press ended over Open chose %q", blur, chose)
		}
	}
}
