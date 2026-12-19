package editor

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// tester is a ui.Tester with the pointer's methods the editor's tests
// were written with: by coordinates, double clicks counted by presses at
// the same place in a row.
type tester struct {
	*ui.Tester
	// states are the editors' States mounted in it, whose options a frame
	// shows (Frame).
	states       []*State
	diffs        []*DiffState
	lastX, lastY float32
	clicks       int
	idle         time.Duration
}

func newTester[N int | float32 | float64](view func(), width, height N) *tester {
	t := &tester{}
	mountHook = func(st *State) { t.states = append(t.states, st) }
	diffMountHook = func(d *DiffState) { t.diffs = append(t.diffs, d) }
	t.Tester = ui.NewTester(view, float32(width), float32(height))
	return t
}

// Frame shows the options of the States as they are now, as the old
// editor read them every frame, and makes a frame.
func (t *tester) Frame() {
	for _, st := range t.states {
		if st.ed.c != nil {
			st.Refresh()
		}
	}
	for _, d := range t.diffs {
		if d.c != nil {
			d.Refresh()
		}
	}
	t.Tester.Frame()
}

// fillStyle fills the parent, as the old Fill.
var fillStyle = style.Of(style.Width(style.Fill), style.Height(style.Fill))

func (t *tester) Move(x, y float32) { t.MoveTo(ui.Point{X: x, Y: y}) }

func (t *tester) Press(x, y float32) {
	if t.clicks > 0 && x == t.lastX && y == t.lastY && t.idle < 500*time.Millisecond {
		t.clicks = t.clicks%3 + 1
	} else {
		t.clicks = 1
	}
	t.lastX, t.lastY, t.idle = x, y, 0
	t.Tester.PressButton(ui.Point{X: x, Y: y}, 0, t.clicks)
}

func (t *tester) Release(x, y float32) { t.Tester.ReleaseButton(ui.Point{X: x, Y: y}, 0) }

func (t *tester) ClickAt(x, y float32) {
	t.Press(x, y)
	t.Release(x, y)
}

func (t *tester) ClickAtWith(mods ui.Modifiers, x, y float32) {
	t.HoldModifiers(mods)
	t.ClickAt(x, y)
	t.HoldModifiers(0)
}

func (t *tester) Advance(d time.Duration) {
	t.idle += d
	t.Tester.Advance(d)
}

func (t *tester) Scroll(x, y, dx, dy float32) { t.Tester.Scroll(ui.Point{X: x, Y: y}, dx, dy) }
func (t *tester) Wheel(x, y, dx, dy float32)  { t.Tester.Scroll(ui.Point{X: x, Y: y}, dx, dy) }
func (t *tester) SetSize(w, h int)            { t.Resize(float32(w), float32(h)) }
func (t *tester) FramePending() bool {
	for _, st := range t.states {
		if st.ed.nextSet || st.ed.laterSet {
			return true
		}
	}
	return t.FrameRequested()
}

// focus gives el the keyboard focus, as the old AutoFocus.
func focus(el ui.Element) ui.Element {
	el.Focus()
	return el
}
