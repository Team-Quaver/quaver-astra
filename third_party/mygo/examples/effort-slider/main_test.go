package main

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// now is the Tester's clock, as the window's handlers read it.
func now(s *slider) time.Time { return s.c.Now() }

// The thumb stays under the pointer while it drags, choosing the nearest
// level, and eases to that level when let go; the arrow keys step.
func TestSlider(t *testing.T) {
	s := newSlider()
	tt := ui.NewTester(s.view, windowW, windowH)
	ox, oy := float32(126), float32(cardY)
	at := func(pos float32) ui.Point { return ui.Point{X: ox + stopX + stopGap*pos, Y: oy + brainY} }

	tt.Press(at(0), 0)
	tt.MoveTo(at(1.3))
	if pos, _ := s.thumb(now(s)); math.Abs(pos-1.3) > 0.01 || s.level != 1 {
		t.Errorf("dragged to 1.3, the thumb is at %.2f, level %d", pos, s.level)
	}
	tt.MoveTo(at(2.7))
	if pos, _ := s.thumb(now(s)); math.Abs(pos-2.7) > 0.01 || s.level != 3 || levels[s.level] != "Extra" {
		t.Errorf("dragged to 2.7, the thumb is at %.2f, level %d", pos, s.level)
	}
	tt.Release(at(2.7))
	// A frame after it was let go, it has set off from 2.7 toward 3.
	if pos, moving := s.thumb(now(s)); pos < 2.7 || pos >= 2.9 || !moving {
		t.Errorf("let go at 2.7, the thumb is at %.2f, moving %v", pos, moving)
	}
	if !tt.FrameRequested() {
		t.Error("the thumb eases without asking for frames")
	}
	tt.Advance(moveTime)
	if pos, moving := s.thumb(now(s)); pos != 3 || moving {
		t.Errorf("after easing, the thumb is at %.2f, moving %v; want level 3", pos, moving)
	}

	tt.Key(0, ui.KeyRight)
	if s.level != 4 {
		t.Errorf("right arrow went to level %d, want 4", s.level)
	}
	// Screen readers read the level and where it is among them.
	tt.Frame()
	if n, _ := tt.AccessNamed("Effort"); n.Value != "Max" || n.Now != 4 || n.Min != 0 || n.Max != galaxy {
		t.Errorf("at Max, the slider reads %q, %v of %v to %v", n.Value, n.Now, n.Min, n.Max)
	}
	tt.Key(0, ui.KeyHome)
	if s.level != 0 {
		t.Errorf("Home went to level %d, want 0", s.level)
	}
	tt.Advance(time.Second)
	if tt.FrameRequested() {
		t.Error("at rest, the card asks for frames")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// End goes Galaxy, whose effects come in and go when the slider leaves it.
func TestGalaxy(t *testing.T) {
	s := newSlider()
	tt := ui.NewTester(s.view, windowW, windowH)
	tt.ClickAt(ui.Point{X: 126 + stopX, Y: cardY + brainY})
	tt.Key(0, ui.KeyEnd)
	if g := s.galaxyLevel(now(s)); s.level != galaxy || g > 0.2 {
		t.Fatalf("End went to level %d, Galaxy %.2f in a frame after", s.level, g)
	}
	tt.Advance(time.Second)
	if g := s.galaxyLevel(now(s)); g != 1 {
		t.Errorf("a second into Galaxy, it is %.2f in", g)
	}
	tt.Key(0, ui.KeyLeft)
	tt.Advance(galaxyOut)
	if g := s.galaxyLevel(now(s)); s.level != 4 || g != 0 {
		t.Errorf("after leaving Galaxy, level %d and Galaxy %.2f in", s.level, g)
	}
}
