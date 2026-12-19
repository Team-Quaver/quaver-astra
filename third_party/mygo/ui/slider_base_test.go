package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"

	"github.com/egoist/mygo/style"
)

// A vertical SliderBase goes up from lo at the bottom: a press sets the
// value from the bottom, Up and Right raise it, steps snap the values
// and the arrows move by one, Page Up by the large step, and assistive
// technology reads it vertical with its step, stepping it up and down.
func TestSliderBaseVerticalSteps(t *testing.T) {
	v := NewSignal(0.0)
	tt := NewTester(func() {
		SliderBase(v, -12, 12, SliderOptions{Orientation: Vertical, Step: 0.5, LargeStep: 3}).
			Label("Gain").Style(style.Width(20), style.Height(240))
	}, 100, 300)
	r, _ := tt.Find("Gain")
	// A quarter of the way up: -6.
	tt.PressButton(Point{r.X + 10, r.Y + 180}, 0, 1)
	tt.ReleaseButton(Point{r.X + 10, r.Y + 180}, 0)
	if v.Peek() != -6 {
		t.Errorf("pressed a quarter of the way up, the value is %v", v.Peek())
	}
	// Snapped to the steps.
	tt.PressButton(Point{r.X + 10, r.Y + 177}, 0, 1)
	tt.ReleaseButton(Point{r.X + 10, r.Y + 177}, 0)
	if got := v.Peek(); got != -5.5 {
		t.Errorf("pressed between steps, the value is %v, want -5.5", got)
	}
	tt.Focus("Gain")
	for _, c := range []struct {
		key  Key
		want float64
	}{
		{KeyUp, -5}, {KeyRight, -4.5}, {KeyDown, -5}, {KeyLeft, -5.5},
		{KeyPageUp, -2.5}, {KeyPageDown, -5.5}, {KeyEnd, 12}, {KeyUp, 12}, {KeyHome, -12},
	} {
		tt.Key(0, c.key)
		if v.Peek() != c.want {
			t.Errorf("%v made it %v, want %v", c.key, v.Peek(), c.want)
		}
	}
	tree := accessOn(tt)
	n := accessNode(t, tree, RoleSlider, "Gain")
	if n.States&platform.AccessVertical == 0 || n.Step != 0.5 || n.Min != -12 || n.Max != 12 || n.Now != -12 {
		t.Errorf("reads %+v", n)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: n.ID, Action: platform.AccessIncrement})
	if v.Peek() != -11.5 {
		t.Errorf("incremented, the value is %v", v.Peek())
	}
	// Right to left, a vertical slider's arrows stay as they are.
	tt.SetDirection(RightToLeft)
	tt.Key(0, KeyRight)
	if v.Peek() != -11 {
		t.Errorf("Right, right to left, made it %v", v.Peek())
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: n.ID, Action: platform.AccessDecrement})
	if v.Peek() != -11.5 {
		t.Errorf("decremented right to left, the value is %v", v.Peek())
	}
}

// SliderBase follows lo and hi given as signals: the keys and the pointer
// keep to the range as it is, and assistive technology reads it.
func TestSliderBaseBoundRange(t *testing.T) {
	v := NewSignal(5.0)
	hi := NewSignal(10.0)
	tt := NewTester(func() {
		SliderBase(v, 0, hi).Label("Seek").Style(style.Width(200), style.Height(20))
	}, 300, 100)
	tt.Focus("Seek")
	tt.Key(0, KeyEnd)
	if v.Peek() != 10 {
		t.Fatalf("End made it %v", v.Peek())
	}
	hi.Set(200)
	tt.Frame()
	tt.Key(0, KeyEnd)
	if v.Peek() != 200 {
		t.Errorf("End, the range grown, made it %v", v.Peek())
	}
	r, _ := tt.Find("Seek")
	tt.PressButton(Point{r.X + 50, r.Y + 10}, 0, 1)
	tt.ReleaseButton(Point{r.X + 50, r.Y + 10}, 0)
	if v.Peek() != 50 {
		t.Errorf("pressed a quarter across, the value is %v", v.Peek())
	}
	n := accessNode(t, accessOn(tt), RoleSlider, "Seek")
	if n.Max != 200 || n.Now != 50 {
		t.Errorf("reads %+v", n)
	}
}

// A press of a button but the primary one moves no slider as the pointer
// drags: its moves tell the button pressing.
func TestSliderSecondaryDragMovesNothing(t *testing.T) {
	a, b := NewSignal(0.0), NewSignal(0.0)
	var buttons []int
	tt := NewTester(func() {
		Column().Children(func() {
			Slider(a, 0, 100).Label("A").Style(style.Width(200))
			SliderBase(b, 0, 100).Label("B").Style(style.Width(200), style.Height(20)).
				OnPointer(func(ev PointerEvent) {
					if ev.Kind == PointerMove {
						buttons = append(buttons, ev.Button)
					}
				})
		})
	}, 300, 200)
	for _, name := range []string{"A", "B"} {
		r, _ := tt.Find(name)
		y := r.Y + r.H/2
		tt.PressButton(Point{r.X + 10, y}, 1, 1)
		tt.MoveTo(Point{r.X + 150, y})
		tt.ReleaseButton(Point{r.X + 150, y}, 1)
	}
	if a.Peek() != 0 || b.Peek() != 0 {
		t.Errorf("secondary drags set the sliders to %v and %v", a.Peek(), b.Peek())
	}
	if len(buttons) == 0 || buttons[0] != 1 {
		t.Errorf("the moves of a secondary press told buttons %v", buttons)
	}
}

// An app's OnPointer and OnKey on a slider run first and leave the
// slider its own: it still drags, and gets the keys the app does not
// take.
func TestHandlersAddToABasesOwn(t *testing.T) {
	v := NewSignal(0.0)
	var presses, spaces int
	tt := NewTester(func() {
		SliderBase(v, 0, 100).Label("Seek").Style(style.Width(200), style.Height(20)).
			OnPointer(func(ev PointerEvent) {
				if ev.Kind == PointerPress {
					presses++
				}
			}).
			OnKey(func(k KeyEvent) bool {
				if k.Key == KeySpace {
					spaces++
					return true
				}
				if k.Key == KeyHome {
					return true // kept from the slider
				}
				return false
			})
	}, 300, 100)
	r, _ := tt.Find("Seek")
	tt.Drag(Point{r.X + 10, r.Y + 10}, Point{r.X + 100, r.Y + 10})
	if presses != 1 || v.Peek() != 50 {
		t.Errorf("pressed %d times, dragged to %v", presses, v.Peek())
	}
	tt.Focus("Seek")
	tt.Key(0, KeySpace)
	tt.Key(0, KeyRight)
	tt.Key(0, KeyHome)
	if spaces != 1 || v.Peek() != 51 {
		t.Errorf("Space went %d times to the app, the arrows made it %v", spaces, v.Peek())
	}
}
