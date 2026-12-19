package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// menuRows shows rows with a ⋯ menu button each in a ScrollView, the
// first row's menu open while open is true.
func menuRows(open *Signal[bool]) (*Tester, *Element) {
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			for i := range 30 {
				Row().Style(style.Height(50), style.NoShrink(true), style.Width(style.Fill)).Children(func() {
					Text("row")
					var o PopoverMenuButtonOptions
					if i == 0 {
						o.Open = open
					}
					ButtonBase().Label("More").Style(style.Width(44), style.Height(44)).Children(func() { Text("⋯") }).
						PopoverMenuButton(func(m *Menu) { m.Item("Delete") }, o)
				})
			}
		})
	}, 200, 400)
	return tt, &sv
}

// A finger taps a menu button: the menu opens as it lifts within the
// slop, not as it goes down, and a swipe that starts on the button
// scrolls what is around it and opens nothing, as Android's views click
// on ACTION_UP. A mouse still opens it as it presses.
func TestTouchMenuButtonOpensOnTap(t *testing.T) {
	open := NewSignal(false)
	tt, sv := menuRows(open)
	tt.e.enableTouch()
	tt.Frame()
	btn, _ := tt.Find("More")
	at := Point{btn.X + btn.W/2, btn.Y + btn.H/2}

	// Held past the press delay: nothing opens yet.
	tt.FingerDown(at)
	tt.Advance(200 * time.Millisecond)
	if open.Peek() {
		t.Fatal("the menu opened as the finger went down")
	}
	tt.FingerUp(at)
	tt.Advance(16 * time.Millisecond)
	if !open.Peek() {
		t.Fatal("a tap did not open the menu")
	}
	open.Set(false)
	tt.Advance(time.Second)

	// A swipe from it, slow to start, scrolls and opens nothing.
	tt.FingerDown(at)
	tt.Advance(150 * time.Millisecond)
	for i := 1; i <= 6; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{at.X, at.Y + 200 - float32(i)*30})
	}
	tt.FingerUp(Point{at.X, at.Y + 20})
	tt.Advance(16 * time.Millisecond)
	if open.Peek() {
		t.Error("a swipe from the button opened the menu")
	}
	if y, _ := scrollOf(tt, *sv); y <= 0 {
		t.Errorf("a swipe from the button scrolled to %v", y)
	}
}

func TestMouseMenuButtonOpensOnPress(t *testing.T) {
	open := NewSignal(false)
	tt, _ := menuRows(open)
	btn, _ := tt.Find("More")
	tt.PressButton(Point{btn.X + btn.W/2, btn.Y + btn.H/2}, 0, 1)
	if !open.Peek() {
		t.Fatal("a mouse's press did not open the menu")
	}
}

// dragging reports whether a value is dragged in tt's window.
func dragging(tt *Tester) bool {
	d, _ := tt.e.gesture.(*dragger)
	return d != nil && d.active != nil
}

// dragRows shows rows that drag their number in a ScrollView, over a
// target at the bottom taking what they drag.
func dragRows(clicks *int, dropped *[]int) (*Tester, *Element) {
	var sv Element
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			sv = ScrollView().Style(style.Width(style.Fill), style.Grow(1)).Children(func() {
				for i := range 30 {
					Box().Style(style.Height(50), style.NoShrink(true), style.Width(style.Fill)).Drag(i).
						OnClick(func() { *clicks++ })
				}
			})
			Box().Style(style.Height(50), style.NoShrink(true), style.Width(style.Fill)).
				OnDrop(func(v int, _ Point) { *dropped = append(*dropped, v) })
		})
	}, 200, 450)
	return tt, &sv
}

// A finger on a row that drags a value scrolls the list as it moves; held
// still, it lifts the row, which then follows it, as Android's
// ItemTouchHelper and Flutter's ReorderableListView do. Held and let go
// where it was, it clicks nothing.
func TestTouchDragRowLongPress(t *testing.T) {
	clicks := 0
	var dropped []int
	tt, sv := dragRows(&clicks, &dropped)
	tt.e.enableTouch()
	tt.Frame()

	// Past the press delay, short of the long press, it scrolls.
	tt.FingerDown(Point{100, 175})
	tt.Advance(150 * time.Millisecond)
	for i := 1; i <= 5; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{100, 175 - float32(i)*10})
	}
	if dragging(tt) {
		t.Fatal("a swipe on a row dragged it")
	}
	tt.FingerUp(Point{100, 125})
	for range 100 {
		tt.Advance(16 * time.Millisecond)
	}
	scrolled, _ := scrollOf(tt, *sv)
	if scrolled <= 0 {
		t.Fatalf("a swipe on a row scrolled to %v", scrolled)
	}

	// Held, it lifts the row: moving drags it, and the list stays.
	tt.FingerDown(Point{100, 175})
	tt.Advance(600 * time.Millisecond)
	for i := 1; i <= 5; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{100, 175 + float32(i)*24})
	}
	if !dragging(tt) {
		t.Fatal("a row held then moved did not drag")
	}
	if y, _ := scrollOf(tt, *sv); y != scrolled {
		t.Errorf("dragging a row scrolled the list from %v to %v", scrolled, y)
	}
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 415})
	tt.FingerUp(Point{100, 415})
	want := int((175 + scrolled) / 50)
	if len(dropped) != 1 || dropped[0] != want || clicks != 0 {
		t.Errorf("dropped %v, want [%d], %d clicks", dropped, want, clicks)
	}

	// Held and let go: no click, nothing dragged.
	tt.Advance(time.Second)
	tt.FingerDown(Point{100, 75})
	tt.Advance(600 * time.Millisecond)
	tt.FingerUp(Point{100, 75})
	if clicks != 0 || len(dropped) != 1 || dragging(tt) {
		t.Errorf("held and let go: %d clicks, dropped %v", clicks, dropped)
	}
	// A tap still clicks.
	tt.Advance(time.Second)
	tt.FingerDown(Point{100, 75})
	tt.Advance(16 * time.Millisecond)
	tt.FingerUp(Point{100, 75})
	if clicks != 1 {
		t.Errorf("a tap on a row: %d clicks", clicks)
	}
}

// A row that drags and has a context menu, held and let go where it was,
// shows its menu, as iOS's long press does; held and moved, it drags.
func TestTouchDragRowMenu(t *testing.T) {
	tt := NewTester(func() {
		ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			for i := range 30 {
				Box().Style(style.Height(50), style.NoShrink(true), style.Width(style.Fill)).Drag(i).
					ContextMenu(func(m *Menu) { m.Item("Delete") })
			}
		})
	}, 200, 400)
	tt.e.enableTouch()
	tt.Frame()
	tt.FingerDown(Point{100, 75})
	tt.Advance(600 * time.Millisecond)
	if m := tt.Menu(); m != nil {
		t.Fatalf("the menu showed while the row was held: %v", m)
	}
	tt.FingerUp(Point{100, 75})
	tt.Advance(16 * time.Millisecond)
	if m := tt.Menu(); len(m) != 1 || m[0] != "Delete" {
		t.Errorf("held and let go: menu %v", m)
	}
}
