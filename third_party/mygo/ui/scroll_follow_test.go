package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// A ScrollView following its end keeps it in view in the frame its
// content grows, or it shrinks, while it shows it; scrolled up, it stays
// there, and scrolled back to the end it follows again.
func TestScrollViewFollowEnd(t *testing.T) {
	s := NewScrollState()
	lines := NewSignal(10)
	composer := NewSignal[float32](0)
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ScrollView().FollowEnd().TrackScroll(s).Style(style.Width(style.Fill), style.Grow(1)).Children(func() {
				For(func() []int { return ints(lines.Get()) }, self, func(int) {
					Box().Style(style.Height(50), style.NoShrink(true))
				})
			})
			Box().Style(style.NoShrink(true), style.Dynamic(func() style.Attr { return style.Height(composer.Get()) }))
		})
	}, 200, 200)
	tt.Frame()
	if s.Y() != 300 || s.MaxY() != 300 {
		t.Fatalf("starts at its end: ten lines of 50 in 200: y %v of %v", s.Y(), s.MaxY())
	}
	lines.Set(20)
	tt.Frame()
	if s.Y() != 800 || s.MaxY() != 800 {
		t.Errorf("ten lines more, in the same frame: y %v of %v", s.Y(), s.MaxY())
	}
	composer.Set(60)
	tt.Frame()
	if s.Y() != 860 || s.MaxY() != 860 {
		t.Errorf("the view 60 shorter, in the same frame: y %v of %v", s.Y(), s.MaxY())
	}
	tt.Scroll(Point{100, 50}, 0, -100)
	lines.Set(30)
	tt.Frame()
	if s.Y() != 760 || s.MaxY() != 1360 {
		t.Errorf("scrolled up, then ten lines more: y %v of %v", s.Y(), s.MaxY())
	}
	s.ScrollTo(0, 1360)
	tt.Frame()
	lines.Set(31)
	tt.Frame()
	if s.Y() != 1410 || s.MaxY() != 1410 {
		t.Errorf("back at the end, a line more: y %v of %v", s.Y(), s.MaxY())
	}
	composer.Set(0)
	tt.Frame()
	if s.Y() != 1350 || s.MaxY() != 1350 {
		t.Errorf("the view taller again: y %v of %v", s.Y(), s.MaxY())
	}
}

// Without FollowEnd a ScrollView keeps its offset as its content grows.
func TestScrollViewKeepsOffsetWithoutFollowEnd(t *testing.T) {
	s := NewScrollState()
	lines := NewSignal(10)
	tt := NewTester(func() {
		ScrollView().TrackScroll(s).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			For(func() []int { return ints(lines.Get()) }, self, func(int) {
				Box().Style(style.Height(50), style.NoShrink(true))
			})
		})
	}, 200, 200)
	tt.Frame()
	s.ScrollTo(0, 300)
	tt.Frame()
	lines.Set(20)
	tt.Frame()
	if s.Y() != 300 {
		t.Errorf("y %v, want 300", s.Y())
	}
}
