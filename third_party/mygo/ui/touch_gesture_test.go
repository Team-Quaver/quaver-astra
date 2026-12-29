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

// baseTriggers shows a select's trigger, "Size", and a menu button,
// "Actions", both without a look, among the rows of a ScrollView.
func baseTriggers(size *Signal[string], sizes, actions *Signal[bool], did *int) (*Tester, *Element) {
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			rows := func(n int) {
				for range n {
					Box().Style(style.Height(50), style.NoShrink(true), style.Width(style.Fill))
				}
			}
			rows(3)
			s := SelectBaseOpen(size, sizes)
			s.Trigger.Label("Size").Style(style.Height(50), style.NoShrink(true), style.Width(style.Fill))
			s.Popup(func(Element) {
				for _, v := range []string{"S", "M"} {
					s.Item(v).Label("Size "+v).Style(style.Height(40), style.Width(120))
				}
			})
			m := MenuBase(actions)
			m.Trigger.Label("Actions").Style(style.Height(50), style.NoShrink(true), style.Width(style.Fill))
			m.Popup(func(Element) {
				m.Item().Label("Delete").Style(style.Height(40), style.Width(120)).OnClick(func() { *did++ })
			})
			rows(30)
		})
	}, 200, 400)
	return tt, &sv
}

// A finger taps the trigger of a select or of a menu without a look, as
// it does a menu button: the popup opens as the finger lifts within the
// slop, not as it goes down, a second tap closes it, a tap on an item
// chooses it, and a swipe that starts on the trigger scrolls what is
// around it and opens nothing.
func TestTouchBaseTriggerOpensOnTap(t *testing.T) {
	for _, name := range []string{"Size", "Actions"} {
		t.Run(name, func(t *testing.T) {
			size, sizes, actions, did := NewSignal("S"), NewSignal(false), NewSignal(false), 0
			tt, sv := baseTriggers(size, sizes, actions, &did)
			open, item := sizes, "Size M"
			if name == "Actions" {
				open, item = actions, "Delete"
			}
			tt.Frame()
			btn, _ := tt.Find(name)
			at := btn.Center()
			tap := func(p Point) {
				tt.FingerDown(p)
				tt.Advance(16 * time.Millisecond)
				tt.FingerUp(p)
				tt.Advance(16 * time.Millisecond)
			}

			// Held past the press delay: nothing opens yet.
			tt.FingerDown(at)
			tt.Advance(200 * time.Millisecond)
			if open.Peek() {
				t.Fatal("the popup opened as the finger went down")
			}
			tt.FingerUp(at)
			tt.Advance(16 * time.Millisecond)
			if !open.Peek() {
				t.Fatal("a tap did not open the popup")
			}
			tt.Advance(time.Second)
			if tap(at); open.Peek() {
				t.Fatal("a second tap did not close the popup")
			}
			tt.Advance(time.Second)
			tap(at)
			b, ok := tt.Find(item)
			if !ok {
				t.Fatalf("no item %q in the popup", item)
			}
			tap(b.Center())
			if open.Peek() || name == "Size" && size.Peek() != "M" || name == "Actions" && did != 1 {
				t.Fatalf("a tap on %q: open %v, size %q, %d clicks", item, open.Peek(), size.Peek(), did)
			}
			tt.Advance(time.Second)

			// A swipe from it, slow to start, scrolls and opens nothing.
			tt.FingerDown(at)
			tt.Advance(150 * time.Millisecond)
			for i := 1; i <= 10; i++ {
				tt.Advance(16 * time.Millisecond)
				tt.FingerMove(Point{at.X, at.Y - float32(i)*10})
			}
			tt.FingerUp(Point{at.X, at.Y - 100})
			tt.Advance(16 * time.Millisecond)
			if open.Peek() {
				t.Error("a swipe from the trigger opened the popup")
			}
			if y, _ := scrollOf(tt, *sv); y <= 0 {
				t.Errorf("a swipe from the trigger scrolled to %v", y)
			}
		})
	}
}

func TestMouseBaseTriggerOpensOnPress(t *testing.T) {
	size, sizes, actions, did := NewSignal("S"), NewSignal(false), NewSignal(false), 0
	tt, _ := baseTriggers(size, sizes, actions, &did)
	for _, name := range []string{"Size", "Actions"} {
		open := sizes
		if name == "Actions" {
			open = actions
		}
		btn, _ := tt.Find(name)
		tt.PressButton(btn.Center(), 0, 1)
		if !open.Peek() {
			t.Errorf("a mouse's press on %s did not open its popup", name)
		}
		tt.ReleaseButton(btn.Center(), 0)
		open.Set(false)
		tt.Frame()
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

// A finger that moves on a source without holding it drags nothing,
// however slowly it goes and whatever else is there: what scrolls or
// follows a finger around the source gets it. Nor does the next press
// drag what that finger left.
func TestTouchDragNeedsLongPress(t *testing.T) {
	for _, c := range []struct {
		name               string
		click, menu, pager bool
		to                 Point // where the finger goes, for each DIP
	}{
		{name: "a row", to: Point{0, -1}},
		{name: "a row that clicks", click: true, to: Point{0, -1}},
		{name: "a row holding something with a menu", click: true, menu: true, to: Point{0, -1}},
		{name: "a row in a pager", pager: true, to: Point{-1, 0}},
		{name: "a row that clicks in a pager", click: true, pager: true, to: Point{-1, 0}},
	} {
		for _, step := range []float32{2, 5, 12, 30} {
			drags, paged := 0, 0
			var sv Element
			tt := NewTester(func() {
				sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					pages := Column()
					if c.pager {
						pages.DragAxis(style.Horizontal).OnPointer(func(ev PointerEvent) {
							if ev.Kind == PointerMove {
								paged++
							}
						})
					}
					pages.Children(func() {
						for i := range 30 {
							row := Box().Style(style.Height(50), style.NoShrink(true), style.Width(style.Fill)).Drag(i).
								OnDragging(func(on bool) {
									if on {
										drags++
									}
								})
							if c.click {
								row.OnClick(func() {})
							}
							if c.menu {
								row.Children(func() {
									Box().Style(style.Width(style.Fill), style.Height(style.Fill)).
										ContextMenu(func(m *Menu) { m.Item("Delete") })
								})
							}
						}
					})
				})
			}, 200, 400)
			tt.e.enableTouch()
			tt.Frame()
			// Past the press delay, short of the long press.
			tt.FingerDown(Point{150, 175})
			tt.Advance(150 * time.Millisecond)
			for d := step; d <= 60; d += step {
				tt.FingerMove(Point{150 + c.to.X*d, 175 + c.to.Y*d})
			}
			tt.FingerUp(Point{150 + c.to.X*60, 175 + c.to.Y*60})
			if y, _ := scrollOf(tt, sv); drags != 0 || c.pager == (paged == 0) || c.pager == (y != 0) {
				t.Errorf("%s, %v DIPs a move: dragged %d times, paged %d times, scrolled to %v", c.name, step, drags, paged, y)
			}
			tt.Advance(2 * time.Second)
			drags = 0
			tt.FingerDown(Point{100, 325})
			tt.FingerUp(Point{100, 325})
			tt.MoveTo(Point{20, 20})
			if drags != 0 {
				t.Errorf("%s, %v DIPs a move: a tap after it dragged %d times", c.name, step, drags)
			}
			tt.Close()
		}
	}
}

// The system taking the finger, as for a call, ends what it drags, which
// drops nowhere.
func TestTouchCancelEndsDrag(t *testing.T) {
	clicks := 0
	var dropped []int
	tt, _ := dragRows(&clicks, &dropped)
	tt.e.enableTouch()
	tt.Frame()
	tt.FingerDown(Point{100, 175})
	tt.Advance(600 * time.Millisecond)
	tt.FingerMove(Point{100, 300})
	tt.FingerMove(Point{100, 425})
	if !dragging(tt) {
		t.Fatal("a row held then moved did not drag")
	}
	tt.FingerCancel()
	if dragging(tt) || len(dropped) != 0 || clicks != 0 {
		t.Errorf("the finger taken: dragging %v, dropped %v, %d clicks", dragging(tt), dropped, clicks)
	}
}
