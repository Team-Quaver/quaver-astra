package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// A drawing that asks for the next frame as each one paints never
// settles: after Frame, one is still asked for, and none once it stops
// asking.
func TestFramePending(t *testing.T) {
	asking := false
	var el Element
	tt := NewTester(func() {
		el = Box().Style(style.Width(10), style.Height(10)).Draw(func(p *Painter, r Rect) {
			if asking {
				p.RepaintNext()
			}
		})
	}, 100, 50)
	if tt.FrameRequested() {
		t.Fatal("a still view asks for a frame")
	}
	asking = true
	el.Repaint()
	tt.Frame()
	if !tt.FrameRequested() {
		t.Fatal("a view that never settles asks for no frame")
	}
	asking = false
	tt.Frame()
	tt.Frame()
	if tt.FrameRequested() {
		t.Error("a frame is asked for after the view settled")
	}
}

// A Tester's clock stands still, however long the test takes, until a
// frame or Advance moves it: Advance by d and a frame, as Tester.Advance
// says.
func TestTesterTime(t *testing.T) {
	var c *Context
	tt := NewTester(func() { c = cur() }, 100, 50)
	start := c.Now()
	if !c.Now().Equal(start) {
		t.Fatalf("the time moved without a frame: %v, then %v", start, c.Now())
	}
	tt.Advance(time.Hour)
	if d := c.Now().Sub(start); d != time.Hour+16*time.Millisecond {
		t.Errorf("the time moved by %v with Advance(1h)", d)
	}
}

// An animation moves on the Tester's clock, a frame each refresh while
// it moves, and asks for no frame once it reaches its target.
func TestAdvanceRunsAFrameEachRefresh(t *testing.T) {
	target := NewSignal[float32](0)
	var x *Animated
	tt := NewTester(func() {
		x = AnimateTo(target.Get, Animation{Duration: 100 * time.Millisecond})
		Box().Style(style.Dynamic(func() style.Attr { return style.Of(style.Width(x.Get()), style.Height(10)) }))
	}, 100, 50)
	target.Set(100)
	tt.Frame()
	frames := tt.Stats().Frames
	tt.Advance(32 * time.Millisecond) // frames at 16 and 32 ms, and Advance's at 48
	if n, v := tt.Stats().Frames-frames, x.Peek(); n != 3 || v <= 0 || v >= 100 || !tt.FrameRequested() {
		t.Errorf("32 ms made %d frames, want 3, the value at %v, a frame asked for %v", n, v, tt.FrameRequested())
	}
	tt.Advance(time.Second)
	if x.Peek() != 100 || tt.FrameRequested() {
		t.Errorf("after a second, the value at %v, a frame asked for %v", x.Peek(), tt.FrameRequested())
	}
}

// Advance paints again at RepaintAfter's time, without running the view.
func TestAdvanceRunsPainterAfter(t *testing.T) {
	ask := false
	views, draws := 0, 0
	var el Element
	tt := NewTester(func() {
		views++
		el = Box().Style(style.Width(10), style.Height(10)).Draw(func(p *Painter, r Rect) {
			draws++
			if ask {
				ask = false
				p.RepaintAfter(100 * time.Millisecond)
			}
		})
	}, 100, 50)
	ask = true
	el.Repaint()
	tt.Frame()
	draws = 0
	tt.Advance(50 * time.Millisecond) // 66 ms on
	if draws != 0 {
		t.Fatalf("painted %d times before its time", draws)
	}
	tt.Advance(20 * time.Millisecond) // 102 ms on
	if views != 1 || draws != 1 {
		t.Errorf("ran the view %d times, painted %d, want 1 and 1", views, draws)
	}
}

// Double clicks and undo steps of text inputs go by the Tester's time
// (the count of clicks comes with the platform's press, PointerEvent.Clicks).
func TestAdvanceMovesInputTime(t *testing.T) {
	text := NewSignal("")
	doubles := 0
	tt := NewTester(func() {
		Column().Children(func() {
			TextInput(text).Label("Field")
			Box().Style(style.Width(50), style.Height(20)).Label("Box").OnPointer(func(ev PointerEvent) {
				if ev.Kind == PointerPress && ev.Clicks == 2 {
					doubles++
				}
			})
		})
	}, 200, 100)
	tt.Click("Box")
	tt.Advance(time.Second)
	tt.Click("Box")
	if doubles != 0 {
		t.Fatalf("clicks a second apart made %d double clicks", doubles)
	}
	tt.Click("Field")
	tt.Type("a")
	tt.Advance(time.Second)
	tt.Type("b")
	tt.Key(Cmd, KeyZ)
	if text.Peek() != "a" {
		t.Errorf("undo left %q, want %q", text.Peek(), "a")
	}
}

// A control disabled takes no clicks, and takes them once enabled.
func TestDeferredControlIdentityAndConfiguration(t *testing.T) {
	checked, disabled := NewSignal(false), NewSignal(true)
	tt := NewTester(func() {
		Checkbox(checked, "Check").Disabled(disabled)
	}, 200, 100)
	tt.Click("Check")
	if checked.Peek() {
		t.Fatal("a disabled control handled input")
	}
	disabled.Set(false)
	tt.Frame()
	tt.Click("Check")
	if !checked.Peek() {
		t.Fatal("an enabled control took no click")
	}
}

// An input read only takes no typing, and does once editable again.
func TestDeferredInputOptions(t *testing.T) {
	text, readOnly := NewSignal("original"), NewSignal(true)
	tt := NewTester(func() {
		TextInput(text).ReadOnly(readOnly).Placeholder("Type").Label("Input")
	}, 200, 100)
	tt.Focus("Input")
	tt.Type("x")
	if text.Peek() != "original" {
		t.Fatal("a read-only input took typing")
	}
	readOnly.Set(false)
	tt.Frame()
	tt.Type("y")
	if text.Peek() == "original" {
		t.Fatal("an editable input took no typing")
	}
}

// An element's bounds are its box while it shows, and empty once it is
// gone or its window closed.
func TestHandleBoundsBetweenBuilds(t *testing.T) {
	show := NewSignal(true)
	var box Element
	tt := NewTester(func() {
		Show(show.Get, func() { Box().Style(style.Width(80), style.Height(40)).Ref(&box) })
	}, 100, 60)
	if b := box.Bounds(); b.W != 80 || b.H != 40 {
		t.Fatalf("bounds %+v", b)
	}
	keep := box
	show.Set(false)
	tt.Frame()
	if b := keep.Bounds(); b != (Rect{}) {
		t.Fatalf("bounds of an element gone %+v", b)
	}
	show.Set(true)
	tt.Frame()
	tt.e.close()
	if b := box.Bounds(); b != (Rect{}) {
		t.Fatalf("bounds in a closed window %+v", b)
	}
}

// A click's handler closing the window, as a close button does where the
// window closes at once (GTK), closes it as the event ends, not under the
// nodes the event goes on to walk, and no frame follows.
func TestCloseWhileBuilding(t *testing.T) {
	var tt *Tester
	closed, draws := false, 0
	tt = NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Button("Close").OnClick(func() {
				tt.e.close()
				closed = true
			})
			Box().Style(style.Width(10), style.Height(10)).Draw(func(p *Painter, r Rect) {
				if closed {
					draws++
				}
			})
		})
	}, 200, 100)
	tt.Click("Close")
	if !closed || !tt.e.closed {
		t.Fatalf("clicked %v, closed %v", closed, tt.e.closed)
	}
	tt.Frame()
	if draws != 0 {
		t.Errorf("painted %d times after the window closed", draws)
	}
}

// Selecting all of a focused input's text has typing replace it; giving
// it the focus alone keeps the caret where it is.
func TestHandleSelectAllSelectsTextOfFocusedInput(t *testing.T) {
	text := NewSignal("token")
	var in *TextInputElement
	tt := NewTester(func() {
		in = TextInput(text)
		in.Label("Find")
	}, 200, 50)
	in.SetTextSelection(0, 5)
	in.Focus()
	tt.Frame()
	tt.Type("x")
	if text.Peek() != "x" {
		t.Fatalf("typing after selecting all gave %q, want the text replaced", text.Peek())
	}
	text.Set("query")
	tt.Frame()
	tt.Key(0, KeyEnd)
	in.SetTextSelection(0, 5)
	tt.Frame()
	tt.Type("y")
	if text.Peek() != "y" {
		t.Fatalf("typing after selecting all of a focused input gave %q", text.Peek())
	}
	in.Focus()
	tt.Frame()
	tt.Type("z")
	if text.Peek() != "yz" {
		t.Fatalf("typing after Focus gave %q, want yz", text.Peek())
	}
}
