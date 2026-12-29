package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// listWheelView is a list of 100 rows 40 high in a window 200 by 100.
func listWheelView() (*Tester, *ListElement[int, int]) {
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(100), self, func(i int, _ ListRow) {
			Box().Style(style.Width(style.Fill), style.Height(40))
		}).Style(style.Width(200), style.Height(100))
	}, 200, 100)
	tt.Frame()
	return tt, l
}

// listOffset returns how far down list l is scrolled.
func listOffset(tt *Tester, l *ListElement[int, int]) float32 {
	off, _, _ := l.v.bar()
	return float32(off)
}

// A notch of a mouse wheel over a list glides there over wheelDuration,
// as in a scroll view (TestWheelNotchGlides), rather than jumping in one
// frame; a touchpad scrolls it at once.
func TestListWheelNotchGlides(t *testing.T) {
	tt, l := listWheelView()
	p := Point{50, 50}
	tt.MoveTo(p)
	wheelNotch(tt, p, 120)
	if got := listOffset(tt, l); got != 0 {
		t.Fatalf("a notch scrolled the list at once, to %v", got)
	}
	tt.Advance(wheelDuration / 3)
	if mid := listOffset(tt, l); mid <= 0 || mid >= 120 {
		t.Fatalf("a third of the way through the glide, the list scrolled %v of 120", mid)
	}
	tt.Advance(wheelDuration)
	if got := listOffset(tt, l); got != 120 {
		t.Fatalf("a notch of 120 DIPs scrolled the list %v", got)
	}
	// Two notches in a row go twice as far.
	wheelNotch(tt, p, 120)
	tt.Advance(time.Millisecond)
	wheelNotch(tt, p, 120)
	tt.Advance(2 * wheelDuration)
	if got := listOffset(tt, l); got != 360 {
		t.Fatalf("two more notches scrolled the list to %v, want 360", got)
	}
	if tt.FrameRequested() {
		t.Error("the glide asks for frames once it ended")
	}
	// Reversed, it turns at once.
	wheelNotch(tt, p, 120)
	tt.Advance(wheelDuration / 3)
	wheelNotch(tt, p, -120)
	tt.Advance(2 * wheelDuration)
	if got := listOffset(tt, l); got >= 360+120 || got <= 360-120 {
		t.Fatalf("a notch back on the way scrolled the list to %v", got)
	}
	// A touchpad scrolls at once.
	at := listOffset(tt, l)
	tt.Scroll(p, 0, 30)
	if got := listOffset(tt, l); got != at+30 {
		t.Fatalf("a touchpad scrolled the list from %v to %v", at, got)
	}
}

// Notches past the end of a list stop there and ask for no more frames;
// the app scrolling the list on the way takes over; with less motion
// asked for, a notch scrolls at once.
func TestListWheelEnds(t *testing.T) {
	tt, l := listWheelView()
	p := Point{50, 50}
	tt.MoveTo(p)
	for range 60 {
		wheelNotch(tt, p, 120)
	}
	tt.Advance(time.Second)
	if got := listOffset(tt, l); got != 100*40-100 {
		t.Fatalf("past the end, the list is at %v", got)
	}
	if tt.FrameRequested() {
		t.Error("the glide asks for frames at the end")
	}
	wheelNotch(tt, p, -120)
	tt.Advance(wheelDuration / 3)
	handle(func() { l.ScrollTo(0, style.Start) })
	tt.Advance(time.Second)
	if got := listOffset(tt, l); got != 0 {
		t.Fatalf("scrolled to the top on the way: at %v", got)
	}
	tt.SetReduceMotion(true)
	wheelNotch(tt, p, 120)
	tt.Frame()
	if got := listOffset(tt, l); got != 120 {
		t.Fatalf("with less motion, a notch scrolled the list to %v", got)
	}
}

// A notch at the end of a list in a scroll view scrolls the view.
func TestListWheelPassesOnAtItsEnd(t *testing.T) {
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(200), style.Height(200)).Children(func() {
			List(ints(3), self, func(i int, _ ListRow) {
				Box().Style(style.Width(style.Fill), style.Height(40))
			}).Style(style.Width(200), style.Height(100), style.NoShrink(true))
			Box().Style(style.Height(1000), style.NoShrink(true))
		})
	}, 200, 200)
	tt.Frame()
	p := Point{50, 50}
	tt.MoveTo(p)
	for range 3 {
		wheelNotch(tt, p, 40)
		tt.Advance(time.Second)
	}
	if got := tt.e.x(sv.id).scroll.scrollY; got <= 0 {
		t.Fatalf("notches past the end of the list left the view around it at %v", got)
	}
}

// Turned back at the list's end before the first notch's frame, the
// notches the other way take the glide back there, as in a scroll view
// (TestWheelReversedAtEnd).
func TestListWheelReversedAtEnd(t *testing.T) {
	tt, l := listWheelView()
	p := Point{50, 50}
	tt.MoveTo(p)
	for range 50 {
		wheelNotch(tt, p, 120)
		tt.Advance(2 * wheelDuration)
	}
	end := listOffset(tt, l)
	if end != 3900 {
		t.Fatalf("scrolled to %v, want the end at 3900", end)
	}
	wheelNotch(tt, p, -99)
	if !wheelNotch(tt, p, 99) {
		t.Error("the notch back down was not taken")
	}
	for range 5 {
		wheelNotch(tt, p, 99)
	}
	tt.Advance(time.Second)
	if got := listOffset(tt, l); got != end {
		t.Errorf("rests at %v, want %v", got, end)
	}
	// A diagonal notch reversing a vertical-only list does not claim to
	// have scrolled sideways.
	wheelNotch(tt, p, -99)
	took, sideways := tt.e.scroll(p, 40, 99, false)
	if !took || sideways {
		t.Errorf("diagonal reversal on vertical list: took=%v sideways=%v, want true false", took, sideways)
	}
	tt.Advance(time.Second)
	if got := listOffset(tt, l); got != end {
		t.Errorf("after diagonal reversal rests at %v, want %v", got, end)
	}
}

// Notches going past the end of a list slow down into it, as in a scroll
// view (TestWheelGlidesIntoTheEnd).
func TestListWheelGlidesIntoTheEnd(t *testing.T) {
	tt, l := listWheelView()
	p := Point{50, 50}
	tt.MoveTo(p)
	handle(func() { l.ScrollToEnd() })
	tt.Advance(time.Second)
	end := listOffset(tt, l)
	if end != 3900 {
		t.Fatalf("scrolled to %v, want the end at 3900", end)
	}
	wheelNotch(tt, p, -200)
	tt.Advance(time.Second)
	for range 3 {
		wheelNotch(tt, p, 120)
	}
	tt.Advance(wheelDuration * 2 / 3)
	if got := listOffset(tt, l); got <= end-200 || got >= end {
		t.Errorf("two thirds through the ease into the end: at %v, want still on the way to %v", got, end)
	}
	tt.Advance(wheelDuration)
	if got := listOffset(tt, l); got != end || tt.FrameRequested() {
		t.Errorf("after the ease: at %v, frames asked for %v; want %v and none", got, tt.FrameRequested(), end)
	}
}
