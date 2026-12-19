package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// TestControlsTakeThePrimaryButton: the secondary and middle buttons drag
// neither a slider, nor an element Draggable, nor a split's divider; the
// secondary one opens the context menu; the primary one drags them.
func TestControlsTakeThePrimaryButton(t *testing.T) {
	v, size := NewSignal(50.0), NewSignal[float32](100)
	off := NewSignal(Point{})
	menus := 0
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Start)).Children(func() {
			Slider(v, 0, 100).Style(style.Width(200)).Label("slider")
			Box().Style(style.Width(40), style.Height(40)).Label("card").Draggable(off, DraggableOptions{}).ContextMenu(func(m *Menu) {
				menus++
				m.Item("Remove")
			})
			Split(size, pane("a"), pane("b")).Style(style.Height(100), style.Width(300))
		})
	}, 400, 400)
	tt.Frame()
	slider, card := box(t, tt, "slider"), box(t, tt, "card")
	for _, b := range []int{1, 2} {
		drag := func(from, to Point) {
			tt.PressButton(from, b, 1)
			tt.MoveTo(Point{(from.X + to.X) / 2, (from.Y + to.Y) / 2})
			tt.MoveTo(to)
			tt.ReleaseButton(to, b)
			if tt.SystemMenu() != nil {
				tt.CloseMenu()
			}
			tt.Key(0, KeyEscape)
		}
		drag(Point{slider.X + 20, slider.Y + slider.H/2}, Point{slider.X + 180, slider.Y + slider.H/2})
		if v.Peek() != 50 {
			t.Errorf("button %d dragged the slider to %v", b, v.Peek())
		}
		drag(Point{card.X + 20, card.Y + 20}, Point{card.X + 120, card.Y + 80})
		if off.Peek() != (Point{}) {
			t.Errorf("button %d dragged the card to %v", b, off.Peek())
		}
		// The split's divider sits at size, below the slider and the card.
		y := card.Y + card.H + 50
		drag(Point{100.5, y}, Point{200.5, y})
		if size.Peek() != 100 {
			t.Errorf("button %d dragged the split to %v", b, size.Peek())
		}
	}
	if menus == 0 {
		t.Error("the secondary button opened no context menu over the card")
	}
	// The primary button still drags them.
	tt.Drag(Point{slider.X + 20, slider.Y + slider.H/2}, Point{slider.X + 180, slider.Y + slider.H/2})
	if v.Peek() <= 50 {
		t.Errorf("the primary button left the slider at %v", v.Peek())
	}
}

// TestPressedButton: an element's OnPointer hears which button presses
// it, and its release; a drag (Draggable) and a click follow the primary
// button alone. (TestControlsTakeThePrimaryButton has the secondary
// button open the context menu.)
func TestPressedButton(t *testing.T) {
	type seen struct {
		pressed, moved, released int
		button                   int
		clicked                  bool
	}
	var s seen
	off := NewSignal(Point{})
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(100)).Label("card").
			OnPointer(func(ev PointerEvent) {
				switch ev.Kind {
				case PointerPress:
					s.pressed++
					s.button = ev.Button
				case PointerMove:
					s.moved++
				case PointerRelease:
					s.released++
				}
			}).
			OnClick(func() { s.clicked = true }).
			Draggable(off, DraggableOptions{})
	}, 200, 200)
	for _, b := range []int{0, 1, 2} {
		s = seen{}
		off.Set(Point{})
		tt.Frame()
		tt.PressButton(Point{50, 50}, b, 1)
		if s.pressed != 1 || s.button != b {
			t.Fatalf("button %d: pressed %d times, by button %d", b, s.pressed, s.button)
		}
		tt.MoveTo(Point{70, 50})
		tt.ReleaseButton(Point{70, 50}, b)
		primary := b == 0
		if got := off.Peek().X; (got == 20) != primary {
			t.Errorf("button %d: dragged by %v", b, got)
		}
		if s.released != 1 {
			t.Errorf("button %d: released %d times", b, s.released)
		}
		// A drag is no click; a press and release where it pressed, of
		// the primary button alone, is.
		if s.clicked {
			t.Errorf("button %d: a drag clicked", b)
		}
		s.clicked = false
		tt.PressButton(Point{50, 50}, b, 1)
		tt.ReleaseButton(Point{50, 50}, b)
		if s.clicked != primary {
			t.Errorf("button %d: a click %v", b, s.clicked)
		}
	}
}

// TestPressedButtonDisabled: a disabled element hears no press.
func TestPressedButtonDisabled(t *testing.T) {
	pressed := false
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(100)).Disabled(true).OnPointer(func(ev PointerEvent) {
			if ev.Kind == PointerPress {
				pressed = true
			}
		})
	}, 200, 200)
	tt.PressButton(Point{50, 50}, 1, 1)
	if pressed {
		t.Error("a disabled element tells the button pressing it")
	}
}
