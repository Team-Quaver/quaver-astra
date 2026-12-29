package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// Pre-1.0's tests of flings, insets, Draggable under fingers and the
// system's edit menu (ui/touch_test.go at 53e31139c).

// flinging reports whether content tt's fingers let go of flings on.
func flinging(tt *Tester) bool { return tt.e.touch.(*fingers).fl.on }

// A finger stops a fling where it lands; past the slop it pans the
// content from there, and lifted as it moves it flings again, clicking
// nothing. One catching a fling and lifting without moving taps nothing.
func TestTouchPansAfterCatchingFling(t *testing.T) {
	var sv Element
	clicks := 0
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Height(5000), style.NoShrink(true)).OnClick(func() { clicks++ })
		})
	}, 200, 200)
	y := func() float32 { y, _ := scrollOf(tt, sv); return y }
	flick := func() {
		tt.FingerDown(Point{100, 150})
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{100, 100})
		tt.Advance(16 * time.Millisecond)
		tt.FingerUp(Point{100, 40})
	}
	flick()
	// Whole frames (60 Hz), for the frame of the finger's landing not to
	// come too soon after the last, which TestTouchFlingSurvivesFrameTooSoon
	// tests.
	tt.Advance(3 * (time.Second / 60))
	if !flinging(tt) {
		t.Fatalf("no fling after a flick: at %v", y())
	}
	tt.FingerDown(Point{100, 150})
	caught := y()
	tt.Advance(50 * time.Millisecond)
	if flinging(tt) || y() != caught {
		t.Fatalf("the finger did not stop the fling: at %v, was %v", y(), caught)
	}
	tt.FingerMove(Point{100, 146})
	tt.FingerMove(Point{100, 140})
	if y() != caught {
		t.Errorf("within and at the slop: at %v, was %v", y(), caught)
	}
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 100})
	if y() != caught+40 {
		t.Errorf("dragged 40 up after catching the fling: at %v, want %v", y(), caught+40)
	}
	tt.Advance(16 * time.Millisecond)
	tt.FingerUp(Point{100, 40})
	if !flinging(tt) {
		t.Errorf("no fling after the second flick")
	}
	tt.Advance(10 * time.Second)
	if clicks != 0 {
		t.Errorf("flicks clicked: %d clicks", clicks)
	}
	tt.e.x(sv.id).scrollOf().scrollY = 0
	tt.e.mark(sv.id, dirtyPaint)
	tt.Frame()
	tt.Advance(time.Second)
	flick()
	tt.Advance(16 * time.Millisecond)
	tt.FingerDown(Point{100, 100})
	tt.FingerMove(Point{100, 95})
	stopped := y()
	tt.FingerUp(Point{100, 95})
	tt.Advance(time.Second)
	if y() != stopped || clicks != 0 {
		t.Errorf("a tap on a fling: moved from %v to %v, %d clicks", stopped, y(), clicks)
	}
}

// A frame too soon after the last to move a fling (its decay rounds to
// none in float32) leaves the fling going, its time adding up to the next
// frame, rather than ending it as if the content had reached its end
// (#2003).
func TestTouchFlingSurvivesFrameTooSoon(t *testing.T) {
	var sv Element
	tt := NewTester(tallScroller(&sv, 5000), 200, 200)
	tt.FingerDown(Point{100, 150})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 100})
	tt.Advance(16 * time.Millisecond)
	tt.FingerUp(Point{100, 40})
	f := tt.e.touch.(*fingers)
	if !f.fl.on {
		t.Fatalf("no fling after a flick")
	}
	at, vy := f.fl.at, f.fl.vy
	was, _ := scrollOf(tt, sv)
	f.flingStep(at.Add(time.Nanosecond))
	if !f.fl.on {
		t.Fatalf("a frame 1ns after the last ended the fling")
	}
	if y, _ := scrollOf(tt, sv); f.fl.at != at || f.fl.vy != vy || y != was {
		t.Errorf("a frame that moved nothing changed the fling: at %v (was %v), vy %v (was %v), scrolled to %v (was %v)", f.fl.at, at, f.fl.vy, vy, y, was)
	}
	tt.Advance(50 * time.Millisecond)
	if y, _ := scrollOf(tt, sv); y <= was {
		t.Errorf("the fling did not go on: at %v, was %v", y, was)
	}
}

// A scroll container reaching the bottom of the safe area goes on under
// the bottom inset, as UIKit's under a floating tab bar, and scrolls as
// far again; what does not scroll stays clear of the insets.
func TestScrollUnderBottomInset(t *testing.T) {
	var sv, top Element
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			top = Box().Style(style.Height(20), style.NoShrink(true))
			sv = ScrollView().Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
				Box().Style(style.Height(1000), style.NoShrink(true))
			})
		})
	}, 200, 400)
	tt.SetInsets(30, 0, 50, 0)
	if r := top.Bounds(); r.Y != 30 {
		t.Errorf("the box is at %v, under the top inset", r.Y)
	}
	tt.Scroll(Point{100, 200}, 0, 10000)
	// 400 high: 30 above, 20 of box, the scroll from 50 to the bottom
	// edge, 350 high, whose end comes out 50 above it.
	if y, _ := scrollOf(tt, sv); y != 1000-(400-50-50) {
		t.Errorf("scrolled to the end at %v, want %v", y, 1000-(400-50-50))
	}
}

// What a finger drags across in a list takes what goes across, and
// leaves what goes down to the list.
func TestTouchDraggableAxisInScroll(t *testing.T) {
	var sv Element
	off := NewSignal(Point{})
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Height(100), style.NoShrink(true)).Draggable(off, DraggableOptions{Axis: style.Horizontal})
			Box().Style(style.Height(1000), style.NoShrink(true))
		})
	}, 200, 200)
	tt.FingerDown(Point{100, 50})
	tt.Advance(time.Millisecond)
	tt.FingerMove(Point{101, 30})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{101, 20})
	tt.Frame()
	if y, _ := scrollOf(tt, sv); off.Peek().X != 0 || y != 10 {
		t.Errorf("down: dragged %v, scrolled %v", off.Peek().X, y)
	}
	tt.FingerUp(Point{101, 20})
	tt.Advance(5 * time.Second)
	tt.e.x(sv.id).scrollOf().scrollY = 0
	tt.e.mark(sv.id, dirtyPaint)
	tt.Frame()
	tt.FingerDown(Point{100, 50})
	tt.Advance(time.Millisecond)
	tt.FingerMove(Point{70, 51})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{40, 51})
	if y, _ := scrollOf(tt, sv); off.Peek().X >= 0 || y != 0 {
		t.Errorf("across: dragged %v, scrolled %v", off.Peek().X, y)
	}
	tt.FingerUp(Point{40, 51})
}

// A finger moving along a slider drags the slider even when the row
// around it drags the same way. Moving up over it still scrolls a list.
func TestTouchSliderInDraggableRow(t *testing.T) {
	for _, test := range []struct {
		name       string
		inList, up bool
	}{
		{"across", false, false},
		{"across in list", true, false},
		{"up in list", true, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			value := NewSignal(0.0)
			off := NewSignal(Point{})
			scroll := NewScrollState()
			row := func() {
				Row().Draggable(off, DraggableOptions{Axis: style.Horizontal}).Children(func() {
					SliderBase(value, 0, 100).Style(style.Width(200), style.Height(80))
				})
			}
			tt := NewTester(func() {
				if !test.inList {
					row()
					return
				}
				ScrollView().TrackScroll(scroll).Style(style.Height(200)).Children(func() {
					row()
					Box().Style(tall)
				})
			}, 200, 200)
			tt.FingerDown(Point{50, 60})
			if test.up {
				tt.FingerMove(Point{48, 40})
				tt.FingerMove(Point{40, 20})
				tt.FingerUp(Point{40, 20})
				if value.Peek() != 25 || off.Peek().X != 0 || scroll.Y() <= 0 {
					t.Errorf("slider %v, row %v, scroll %v, want only the list to scroll after the press", value.Peek(), off.Peek().X, scroll.Y())
				}
			} else {
				tt.FingerMove(Point{150, 60})
				tt.FingerUp(Point{150, 60})
				if value.Peek() != 75 || off.Peek().X != 0 || scroll.Y() != 0 {
					t.Errorf("slider %v, row %v, scroll %v, want 75, 0, 0", value.Peek(), off.Peek().X, scroll.Y())
				}
			}
		})
	}
}

// A slider keeps drags along its own axis and lets a cross-axis Draggable
// or list take drags across it, for Slider, RangeSlider knobs, and vertical
// SliderBase alike.
func TestTouchSlidersRespectDragAxis(t *testing.T) {
	t.Run("horizontal slider in vertical draggable", func(t *testing.T) {
		value := NewSignal(0.0)
		off := NewSignal(Point{})
		tt := NewTester(func() {
			Box().Style(style.Width(200), style.Height(200)).Draggable(off, DraggableOptions{Axis: style.Vertical}).Children(func() {
				SliderBase(value, 0, 100).Style(style.Width(200), style.Height(80))
			})
		}, 200, 200)
		tt.FingerDown(Point{50, 40})
		tt.FingerMove(Point{50, 120})
		tt.FingerUp(Point{50, 120})
		if off.Peek().Y <= 0 || value.Peek() != 25 {
			t.Errorf("vertical drag over horizontal slider: off %v, slider %v", off.Peek(), value.Peek())
		}
		off.Set(Point{})
		value.Set(0)
		for range 120 {
			tt.Advance(16 * time.Millisecond)
		}
		tt.FingerDown(Point{50, 40})
		tt.FingerMove(Point{150, 40})
		tt.FingerUp(Point{150, 40})
		if off.Peek().Y != 0 || value.Peek() != 75 {
			t.Errorf("horizontal drag over horizontal slider: off %v, slider %v", off.Peek(), value.Peek())
		}
	})

	t.Run("Slider in horizontal draggable", func(t *testing.T) {
		value := NewSignal(0.0)
		off := NewSignal(Point{})
		tt := NewTester(func() {
			Row().Draggable(off, DraggableOptions{Axis: style.Horizontal}).Children(func() {
				Slider(value, 0, 100).Style(style.Width(200))
			})
		}, 200, 100)
		tt.FingerDown(Point{50, 10})
		tt.FingerMove(Point{150, 10})
		tt.FingerUp(Point{150, 10})
		if value.Peek() <= 50 || off.Peek().X != 0 {
			t.Errorf("slider %v, row %v, want slider > 50 and row 0", value.Peek(), off.Peek().X)
		}
	})

	t.Run("vertical SliderBase in horizontal draggable", func(t *testing.T) {
		value := NewSignal(0.0)
		off := NewSignal(Point{})
		tt := NewTester(func() {
			Row().Style(style.Width(200), style.Height(200)).Draggable(off, DraggableOptions{Axis: style.Horizontal}).Children(func() {
				SliderBase(value, 0, 100, SliderOptions{Orientation: Vertical}).Style(style.Width(80), style.Height(200))
			})
		}, 200, 200)
		tt.FingerDown(Point{40, 150})
		tt.FingerMove(Point{40, 50})
		tt.FingerUp(Point{40, 50})
		if value.Peek() != 75 || off.Peek().X != 0 {
			t.Errorf("vertical drag: slider %v, row %v, want 75, 0", value.Peek(), off.Peek().X)
		}
		tt.FingerDown(Point{40, 100})
		tt.FingerMove(Point{140, 100})
		tt.FingerUp(Point{140, 100})
		if off.Peek().X <= 0 || value.Peek() != 50 {
			t.Errorf("horizontal drag: slider %v, row %v, want row > 0 and slider 50", value.Peek(), off.Peek().X)
		}
	})

	t.Run("RangeSlider knob in draggable row and list", func(t *testing.T) {
		lo, hi := NewSignal(20.0), NewSignal(80.0)
		off := NewSignal(Point{})
		scroll := NewScrollState()
		tt := NewTester(func() {
			ScrollView().TrackScroll(scroll).Style(style.Width(200), style.Height(200)).Children(func() {
				Box().Style(style.Height(80), style.NoShrink(true))
				Row().Draggable(off, DraggableOptions{Axis: style.Horizontal}).Children(func() {
					RangeSlider(lo, hi, 0, 100, 0).Style(style.Width(200))
				})
				Box().Style(tall)
			})
		}, 200, 200)
		r, ok := tt.Find("minimum")
		if !ok {
			t.Fatal("minimum knob not found")
		}
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		tt.FingerDown(Point{cx, cy})
		tt.FingerMove(Point{cx + 60, cy})
		tt.FingerUp(Point{cx + 60, cy})
		if lo.Peek() <= 40 || off.Peek().X != 0 || scroll.Y() != 0 {
			t.Errorf("across on knob: lo %v, row %v, scroll %v", lo.Peek(), off.Peek().X, scroll.Y())
		}
		r, _ = tt.Find("minimum")
		cx, cy = r.X+r.W/2, r.Y+r.H/2
		tt.FingerDown(Point{cx, cy})
		tt.FingerMove(Point{cx, cy - 30})
		tt.FingerMove(Point{cx, cy - 60})
		tt.FingerUp(Point{cx, cy - 60})
		if scroll.Y() <= 0 || off.Peek().X != 0 {
			t.Errorf("up on knob: scroll %v, row %v", scroll.Y(), off.Peek().X)
		}
	})
}

// A finger drags a Draggable around what clicks inside it, which it then
// does not click.
func TestTouchDraggableAroundClickable(t *testing.T) {
	off := NewSignal(Point{})
	clicks := 0
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draggable(off, DraggableOptions{Axis: style.Horizontal}).Children(func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill)).OnClick(func() { clicks++ })
		})
	}, 200, 200)
	tt.FingerDown(Point{150, 50})
	tt.Advance(time.Millisecond)
	tt.FingerMove(Point{120, 50})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{80, 50})
	tt.Advance(200 * time.Millisecond)
	tt.FingerUp(Point{80, 50})
	tt.Frame()
	if clicks != 0 || off.Peek().X >= -30 {
		t.Errorf("%d clicks, dragged to %v", clicks, off.Peek().X)
	}
}

// The keyboard coming up over the focused input scrolls it into view.
func TestKeyboardRevealsFocus(t *testing.T) {
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Height(500), style.NoShrink(true))
			TextInput(NewSignal("")).AutoFocus()
		})
	}, 300, 600)
	tt.Frame()
	y0, _ := scrollOf(tt, sv)
	tt.SetInsets(0, 0, 300, 0)
	tt.Frame()
	if y, _ := scrollOf(tt, sv); y <= y0 {
		t.Errorf("under the keyboard: scrolled from %v to %v", y0, y)
	}
}

// showEditMenu taps p twice, to place the caret and tap it, and fails unless
// the system's edit menu then shows.
func showEditMenu(t *testing.T, tt *Tester, p Point) {
	t.Helper()
	tap := func() {
		tt.Advance(time.Second)
		tt.FingerDown(p)
		tt.FingerUp(p)
		tt.Advance(16 * time.Millisecond)
	}
	// Once to place the caret, where it isn't yet.
	if tap(); tt.h.touch.menu == nil {
		tap()
	}
	if tt.h.touch.menu == nil {
		t.Fatal("tapped twice on the caret: no menu")
	}
}

// The edit menu goes as the caret is tapped again, as a finger lands
// elsewhere, as keys are typed and as the input goes.
func TestTouchEditMenuGoes(t *testing.T) {
	open := NewSignal(true)
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Height(100), style.NoShrink(true))
			// Holding text, which the menu chooses all of: an empty one
			// has nothing to offer while nothing is to paste.
			Show(open, func() { TextInput(NewSignal("hello")).Style(style.Width(200)).AutoFocus() })
		})
	}, 300, 300)
	tap := func(p Point) {
		tt.Advance(time.Second)
		tt.FingerDown(p)
		tt.FingerUp(p)
		tt.Advance(16 * time.Millisecond)
	}
	at := Point{20, 110}
	showEditMenu(t, tt, at)
	tap(at)
	if menu, _ := tt.EditMenu(); menu != nil {
		t.Errorf("the caret tapped again: the menu stays: %q", menu)
	}
	showEditMenu(t, tt, at)
	tap(Point{20, 250})
	if menu, _ := tt.EditMenu(); menu != nil {
		t.Errorf("a tap elsewhere: the menu stays: %q", menu)
	}
	showEditMenu(t, tt, at)
	tt.Type("a")
	if menu, _ := tt.EditMenu(); menu != nil {
		t.Errorf("typed: the menu stays: %q", menu)
	}
	showEditMenu(t, tt, at)
	open.Set(false)
	tt.Frame()
	if menu, _ := tt.EditMenu(); menu != nil {
		t.Errorf("the input gone: the menu stays: %q", menu)
	}
}

// As in #2249: the menu of an input in a dialog goes as Save closes it,
// and as the dialog closes without a finger, too.
func TestTouchEditMenuGoesWithDialog(t *testing.T) {
	open := NewSignal(true)
	tt := NewTester(func() {
		Dialog(open, func(Element) {
			Column().Style(style.Width(200)).Children(func() {
				TextInput(NewSignal("hello")).Label("Name").AutoFocus()
				PrimaryButton("Save").OnClick(func() { open.Set(false) })
			})
		})
	}, 400, 400)
	at := func(label string) Point {
		r := box(t, tt, label)
		return Point{r.X + 10, r.Y + r.H/2}
	}
	showEditMenu(t, tt, at("Name"))
	save := at("Save")
	tt.Advance(time.Second)
	tt.FingerDown(save)
	tt.FingerUp(save)
	tt.Advance(16 * time.Millisecond)
	if menu, _ := tt.EditMenu(); open.Peek() || menu != nil {
		t.Errorf("Save tapped: open %v, the menu shows %q", open.Peek(), menu)
	}
	open.Set(true)
	tt.Advance(time.Second)
	showEditMenu(t, tt, at("Name"))
	open.Set(false)
	tt.Frame()
	if menu, _ := tt.EditMenu(); menu != nil {
		t.Errorf("the dialog closed: the menu stays: %q", menu)
	}
}

// A scrolled ScrollView inside a clickable container inside a Draggable
// still scrolls back toward its top when a finger pauses past pressDelay
// (pressing the clickable ancestor) before dragging down.
func TestTouchScrollInClickableInDraggable(t *testing.T) {
	off := NewSignal(Point{})
	scroll := NewScrollState()
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(200)).Draggable(off, DraggableOptions{Axis: style.Vertical}).Children(func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill)).OnClick(func() {}).Children(func() {
				ScrollView().TrackScroll(scroll).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					Box().Style(style.Width(200), style.Height(1000), style.NoShrink(true))
				})
			})
		})
	}, 200, 200)
	tt.Frame()
	tt.FingerDown(Point{100, 150})
	tt.FingerMove(Point{100, 50})
	tt.FingerUp(Point{100, 50})
	for range 30 {
		tt.Advance(50 * time.Millisecond)
	}
	yBefore := scroll.Y()
	if yBefore <= 20 {
		t.Fatalf("setup scroll Y = %v, want > 20", yBefore)
	}
	off.Set(Point{})
	tt.Frame()

	tt.FingerDown(Point{100, 50})
	tt.Advance(150 * time.Millisecond)
	tt.FingerMove(Point{100, 54})
	tt.FingerMove(Point{100, 100})
	tt.FingerMove(Point{100, 160})
	tt.FingerUp(Point{100, 160})
	tt.Frame()
	if off.Peek().Y != 0 || scroll.Y() >= yBefore {
		t.Errorf("after pause+drag down: draggable %v, scroll %v (was %v)", off.Peek(), scroll.Y(), yBefore)
	}
}

// What took a finger keeps it until it lifts: coming back to where it
// went down, a little higher or lower, or going on across, it does not
// lose the finger to what scrolls or drags around it.
func TestTouchDragKeepsFinger(t *testing.T) {
	t.Run("slider in a list", func(t *testing.T) {
		value := NewSignal(0.0)
		scroll := NewScrollState()
		tt := NewTester(func() {
			ScrollView().TrackScroll(scroll).Style(style.Width(200), style.Height(200)).Children(func() {
				SliderBase(value, 0, 100).Style(style.Width(200), style.Height(80), style.NoShrink(true))
				Box().Style(style.Height(1000), style.NoShrink(true))
			})
		}, 200, 200)
		tt.FingerDown(Point{100, 60})
		tt.FingerMove(Point{150, 60})
		tt.FingerMove(Point{100, 40})
		tt.FingerMove(Point{50, 40})
		tt.FingerUp(Point{50, 40})
		if value.Peek() != 25 || scroll.Y() != 0 {
			t.Errorf("slider %v, scroll %v, want 25, 0", value.Peek(), scroll.Y())
		}
	})

	t.Run("row in a list, from a button in it", func(t *testing.T) {
		scroll := NewScrollState()
		var kinds []PointerEventKind
		tt := NewTester(func() {
			ScrollView().TrackScroll(scroll).Style(style.Width(200), style.Height(200)).Children(func() {
				Box().Style(style.Height(80), style.NoShrink(true)).DragAxis(style.Horizontal).
					OnPointer(func(ev PointerEvent) { kinds = append(kinds, ev.Kind) }).Children(func() {
					Box().Style(style.Width(style.Fill), style.Height(style.Fill)).OnClick(func() {})
				})
				Box().Style(style.Height(1000), style.NoShrink(true))
			})
		}, 200, 200)
		tt.FingerDown(Point{100, 60})
		tt.FingerMove(Point{150, 60})
		tt.FingerMove(Point{100, 40})
		tt.FingerUp(Point{100, 40})
		if want := []PointerEventKind{PointerPress, PointerMove, PointerMove, PointerRelease}; !slices.Equal(kinds, want) || scroll.Y() != 0 {
			t.Errorf("heard %v, want %v; scroll %v", kinds, want, scroll.Y())
		}
	})

	t.Run("slider in a draggable sheet", func(t *testing.T) {
		value := NewSignal(0.0)
		off := NewSignal(Point{})
		tt := NewTester(func() {
			Box().Style(style.Width(200), style.Height(200)).Draggable(off, DraggableOptions{Axis: style.Vertical}).Children(func() {
				SliderBase(value, 0, 100).Style(style.Width(200), style.Height(80))
			})
		}, 200, 200)
		tt.FingerDown(Point{100, 40})
		tt.FingerMove(Point{120, 40})
		tt.FingerMove(Point{150, 120})
		tt.FingerUp(Point{150, 120})
		if value.Peek() != 75 || off.Peek().Y != 0 {
			t.Errorf("slider %v, sheet %v, want 75, 0", value.Peek(), off.Peek().Y)
		}
	})
}
