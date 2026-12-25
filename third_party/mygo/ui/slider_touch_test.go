package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// TestStepSliderFingerScrub drags a StepSlider in a ScrollView with a
// finger: the slider is pressed from the moment the finger lands, which
// shows its held knob, a horizontal drag scrubs it without scrolling the
// page, and a vertical swipe that starts on it scrolls the page.
func TestStepSliderFingerScrub(t *testing.T) {
	val := NewSignal(20.0)
	scroll := NewScrollState()
	tt := NewTester(func() {
		ScrollView().TrackScroll(scroll).Style(style.Width(300), style.Height(200)).Children(func() {
			Box().Style(style.Height(40), style.NoShrink(true))
			StepSlider(val, 0, 100, 10).Label("Level").Style(style.Width(240))
			Box().Style(style.Height(500), style.NoShrink(true))
		})
	}, 300, 200)

	info, ok := tt.AccessByRole(RoleSlider, "Level")
	if !ok {
		t.Fatal("slider not found")
	}
	r := info.Bounds
	midY := r.Y + r.H/2

	tt.FingerDown(Point{r.X + 20, midY})
	if tt.e.pressed == 0 {
		t.Fatal("the slider is not pressed as the finger lands: its knob would not show held")
	}
	tt.FingerMove(Point{r.X + r.W - 10, midY})
	if tt.e.pressed == 0 {
		t.Fatal("the slider let go while the finger scrubbed it")
	}
	tt.FingerUp(Point{r.X + r.W - 10, midY})
	if val.Peek() < 90 {
		t.Errorf("scrubbed to %v, want near 100", val.Peek())
	}
	if scroll.Y() != 0 {
		t.Errorf("a horizontal scrub scrolled the page to %v", scroll.Y())
	}

	x := r.X + r.W/2
	tt.FingerDown(Point{x, midY})
	tt.FingerMove(Point{x, midY - 16})
	tt.FingerMove(Point{x, midY - 76})
	tt.FingerUp(Point{x, midY - 76})
	if scroll.Y() <= 0 {
		t.Errorf("a vertical swipe over the slider scrolled the page to %v", scroll.Y())
	}
}
