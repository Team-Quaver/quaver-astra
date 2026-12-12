package ui

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// Tests of scrolling by the app ported from before 1.0
// (docs/rfc/pre-1.0-tests/motion.md).

// feedTester shows a scroll container 100 high of content 1000 high,
// whose scrolling feed keeps.
func feedTester(feed *ScrollState, view ...*Element) *Tester {
	return NewTester(func() {
		el := ScrollView()
		if len(view) > 0 {
			el.Ref(view[0])
		}
		el.TrackScroll(feed).Style(style.Width(100), style.Height(100)).Children(func() {
			Box().Style(style.Width(100), style.Height(1000))
		})
	}, 200, 200)
}

// A ScrollTo glides along its Animation, says it scrolls while it does,
// and the user scrolling stops it where it is.
func TestScrollToGlides(t *testing.T) {
	feed := NewScrollState()
	tt := feedTester(feed)
	feed.ScrollTo(0, 500, Animation{Duration: 100 * time.Millisecond, Ease: Linear})
	tt.Frame()
	advance(tt, 50*time.Millisecond)
	if y := Untrack(feed.Y); y < 240 || y > 260 || !Untrack(feed.Scrolling) {
		t.Fatalf("halfway, scrolled to %v, scrolling %v", y, Untrack(feed.Scrolling))
	}
	advance(tt, 60*time.Millisecond)
	tt.Frame()
	if y := Untrack(feed.Y); y != 500 || Untrack(feed.Scrolling) || tt.Animating() {
		t.Fatalf("there, scrolled to %v, scrolling %v", y, Untrack(feed.Scrolling))
	}
	// To the end, and the user scrolling stops it.
	feed.ScrollTo(0, math.MaxFloat32, Smooth)
	tt.Frame()
	advance(tt, 30*time.Millisecond)
	tt.Scroll(Point{50, 50}, 0, -10)
	tt.Frame()
	if Untrack(feed.Scrolling) {
		t.Error("the user scrolling did not stop it")
	}
	y := Untrack(feed.Y)
	tt.Advance(time.Second)
	if Untrack(feed.Y) != y {
		t.Errorf("stopped, it went on from %v to %v", y, Untrack(feed.Y))
	}
}

// The app scrolling at once while a ScrollTo is on its way jumps there
// and stops it, as setting scrollTop stops a smooth scroll; set and asked
// to glide again before a frame, it glides.
func TestScrollToGivesWayToTheApp(t *testing.T) {
	feed := NewScrollState()
	var view Element
	tt := feedTester(feed, &view)
	feed.ScrollTo(0, 800, Animation{Duration: 100 * time.Millisecond, Ease: Linear})
	tt.Frame()
	advance(tt, 50*time.Millisecond)
	if !Untrack(feed.Scrolling) || Untrack(feed.Y) == 0 {
		t.Fatalf("halfway, scrolled to %v, scrolling %v", Untrack(feed.Y), Untrack(feed.Scrolling))
	}
	feed.ScrollTo(0, 0)
	tt.Frame()
	tt.Frame()
	if Untrack(feed.Y) != 0 || Untrack(feed.Scrolling) {
		t.Fatalf("set back to the top, it shows %v, scrolling %v", Untrack(feed.Y), Untrack(feed.Scrolling))
	}
	tt.Advance(time.Second)
	if Untrack(feed.Y) != 0 || tt.Animating() {
		t.Fatalf("stopped, it went on to %v", Untrack(feed.Y))
	}
	view.ScrollTo(0, 100)
	view.ScrollTo(0, 500, Animation{Duration: 100 * time.Millisecond, Ease: Linear})
	advance(tt, 50*time.Millisecond)
	// Halfway from 100, not from the top.
	if y := Untrack(feed.Y); !Untrack(feed.Scrolling) || y < 280 || y > 320 {
		t.Fatalf("asked to glide again, it shows %v, scrolling %v", y, Untrack(feed.Scrolling))
	}
}
