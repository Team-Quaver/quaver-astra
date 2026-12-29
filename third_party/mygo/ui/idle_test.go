package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// TestIdleFrameDoesNothing: a frame asked for with nothing changed lays
// out, paints and presents nothing, and asks for no next one; with a
// screen reader, it tells no tree either, until something it reads
// changes.
func TestIdleFrameDoesNothing(t *testing.T) {
	label := NewSignal("a")
	tt := NewTester(func() {
		Column().Style(style.Height(style.Fill)).Children(func() {
			Text(label)
			Button("Go")
			Box().Style(style.Height(40), style.Overflow(style.Scroll)).Children(func() {
				for range 10 {
					Text("row")
				}
			})
		})
	}, 300, 200)
	tt.Frame()
	before := tt.Stats()
	tt.Frame()
	tt.Frame()
	if d := diff(tt.Stats(), before); d.Frames != 0 || d.Painted != 0 || d.Reused != 0 {
		t.Errorf("idle frames worked: %+v", d)
	}
	if tt.FrameRequested() {
		t.Error("an idle frame asked for another")
	}
	label.Set("b")
	tt.Frame()
	if d := diff(tt.Stats(), before); d.Frames != 1 {
		t.Errorf("a change made %d frames, want 1", d.Frames)
	}
	if tt.FrameRequested() {
		t.Error("the frame of a change asked for another")
	}

	tt.UseScreenReader()
	tt.Frame()
	told := tt.h.access
	if told == nil {
		t.Fatal("no tree told to the screen reader")
	}
	before = tt.Stats()
	tt.Frame()
	if tt.h.access != told || tt.Stats().Frames != before.Frames {
		t.Error("an idle frame told the tree again")
	}
	// A mark that changes nothing it reads tells nothing: the platform
	// keeps the tree it has.
	tt.e.mark(tt.e.root, dirtyAccess)
	tt.Frame()
	if tt.h.access != told {
		t.Error("a frame that changed nothing assistive technology reads told the tree again")
	}
	// A change only assistive technology reads tells the tree, and lays
	// out and paints nothing.
	goID := tt.find("Go")
	tt.e.x(goID).accOf().desc = "Goes"
	tt.e.mark(goID, dirtyAccess)
	if !tt.FrameRequested() {
		t.Error("a change of what assistive technology reads asked for no frame")
	}
	tt.Frame()
	if tt.h.access == told {
		t.Error("a change of what assistive technology reads told no tree")
	}
	if d := diff(tt.Stats(), before); d.Frames != 0 {
		t.Errorf("a change of what assistive technology reads laid out and painted: %+v", d)
	}
	// Text changing tells the tree, in the frame that paints it.
	told = tt.h.access
	label.Set("c")
	tt.Frame()
	if tt.h.access == told {
		t.Error("a text changed told no tree")
	}
}

// TestFrameAsksAfterWindowMark: a virtual container marked to place its
// rows again during a frame (dirtyWindow alone) has the frame ask for the
// next.
func TestFrameAsksAfterWindowMark(t *testing.T) {
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(NewSignalFunc(ints(100), nil), self, textRow).RowHeight(20)
	}, 300, 200)
	tt.Frame()
	once := true
	tt.e.afterFrame(func() {
		if once {
			once = false
			tt.e.mark(l.id, dirtyWindow)
		}
	})
	tt.e.mark(tt.e.root, dirtyPaint)
	tt.Frame()
	if !tt.FrameRequested() {
		t.Fatal("a frame leaving a list to place its rows asked for no next")
	}
	tt.Frame()
	if tt.FrameRequested() {
		t.Error("the frame placing the rows asked for another")
	}
}

// A container's restyle changing its font and its visibility at once
// tells assistive technology, as each alone does.
func TestRestyleFontAndInvisibleTellsAccess(t *testing.T) {
	hide := NewSignal(false)
	tt := NewTester(func() {
		Box().Style(style.Dynamic(func() style.Attr {
			if hide.Get() {
				return style.Of(style.FontSize(20), style.Invisible(true))
			}
			return style.Attr{}
		})).Children(func() { Text("inside") })
	}, 200, 100)
	tt.Frame()
	if tt.e.accessDirty {
		t.Fatal("what assistive technology reads stays changed after a frame")
	}
	hide.Set(true)
	if !tt.e.accessDirty {
		t.Error("hiding a container as its font changed told assistive technology nothing")
	}
}

// TestSettledWindowSleeps: after each of the things a user does to a
// window (pointing at a button with a tooltip, clicking, toggling a
// switch, typing, leaving and coming back, drawn inactive, the theme
// changed, resized), once its transitions, the tooltip's delay and the
// caret's blinking are over, the window asks for no frame and sets no
// timer for an hour: an idle app sleeps.
func TestSettledWindowSleeps(t *testing.T) {
	n, on, name := NewSignal(0), NewSignal(false), NewSignal("")
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(16)).Children(func() {
			Textf("%d", n).Style(style.FontSize(56), style.FontWeight(style.Bold))
			Row().Style(style.Gap(8)).Children(func() {
				Button("−").Label("Decrement").Style(style.Width(44)).OnClick(func() { n.Update(func(v int) int { return v - 1 }) })
				PrimaryButton("+").Label("Increment").Style(style.Width(44)).Tooltip("Count up").OnClick(func() { n.Update(func(v int) int { return v + 1 }) })
			})
			Switch(on, "On")
			TextInput(name).Label("Name").Style(style.Width(160))
		})
	}, 360, 300)
	steps := []struct {
		what string
		do   func()
	}{
		{"opened", func() {}},
		{"pointed at a button with a tooltip", func() {
			r, _ := tt.Find("Increment")
			tt.MoveTo(Point{r.X + r.W/2, r.Y + r.H/2})
		}},
		{"clicked", func() { tt.Click("Increment") }},
		{"toggled a switch", func() { tt.Focus("On"); tt.Key(0, KeySpace) }},
		{"typed into a text input", func() {
			tt.Click("Name")
			tt.Type("hi")
		}},
		{"left with the caret in a text input", func() { tt.SetFocused(false) }},
		{"focused again", func() { tt.SetFocused(true) }},
		{"drawn inactive", func() { tt.SetWindowActive(false) }},
		{"drawn active again", func() { tt.SetWindowActive(true) }},
		{"switched to dark", func() { tt.SetDark(true) }},
		{"resized", func() { tt.Resize(400, 320) }},
	}
	for _, step := range steps {
		step.do()
		// Transitions, the tooltip's delay and the caret's blinking end
		// within a minute. (A second first, as the tip that shows then
		// starts its transition at the frame its timer runs in.)
		tt.Advance(time.Second)
		tt.Advance(time.Minute)
		// Each frame asked for, or timer due within the hour, wakes the
		// app.
		wakeups := 0
		for end := tt.now.Add(time.Hour); wakeups < 100; wakeups++ {
			if tt.FrameRequested() || tt.Animating() {
				tt.Frame()
				continue
			}
			d, ok := tt.NextTimer()
			if !ok || tt.now.Add(d).After(end) {
				break
			}
			tt.Advance(d)
		}
		if wakeups != 0 {
			t.Errorf("%s, then settled: %d wakeups in an hour", step.what, wakeups)
		}
		if step.what == "pointed at a button with a tooltip" && !tt.HasText("Count up") {
			t.Error("the tooltip did not show")
		}
	}
	if n.Peek() != 1 || !on.Peek() || name.Peek() != "hi" {
		t.Errorf("the steps counted %d, switched %v, typed %q", n.Peek(), on.Peek(), name.Peek())
	}
}
