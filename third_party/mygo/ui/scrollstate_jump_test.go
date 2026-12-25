package ui

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// jumpTester shows a list of 40 rows 300 by 500, rows 3 to 8 far taller
// than the others, whose scrolling s keeps.
func jumpTester(s *ScrollState, list **ListElement[int, int]) *Tester {
	rows := make([]int, 40)
	for i := range rows {
		rows[i] = i
	}
	return NewTesterWith(func() {
		*list = List(func() []int { return rows }, func(i int) int { return i }, func(i int, _ ListRow) {
			h := float32(32)
			if i >= 3 && i <= 8 {
				h = 220
			}
			Box().Style(style.Height(h)).Label("List row")
		}).Style(style.Height(500), style.Width(300))
		(*list).TrackScroll(s)
	}, 300, 500, TesterOptions{ReduceMotion: true})
}

// An absolute ScrollTo on a list lands where it asked, though the rows
// it passes on the way are taller than their estimate (#3367).
func TestListScrollToStartPastUnmeasuredRows(t *testing.T) {
	for _, tc := range []struct {
		name string
		to   func(s *ScrollState, l *ListElement[int, int])
	}{
		{"state", func(s *ScrollState, _ *ListElement[int, int]) { s.ScrollTo(0, 0) }},
		{"element", func(_ *ScrollState, l *ListElement[int, int]) { l.Element.ScrollTo(0, 0) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewScrollState()
			var list *ListElement[int, int]
			tt := jumpTester(s, &list)
			list.ScrollTo(14, style.Start)
			tt.Frame()
			if s.Y() < 500 {
				t.Fatalf("the row jump went to %v", s.Y())
			}
			tc.to(s, list)
			for range 3 {
				tt.Frame()
				if got := s.Y(); got != 0 {
					t.Fatalf("ScrollTo(0, 0) landed at %v, want 0", got)
				}
			}
			if first, _ := list.Visible(); first != 0 {
				t.Fatalf("the first row shown is %d", first)
			}
		})
	}
}

// Smoothly, it lands there too.
func TestListGlideToStartPastUnmeasuredRows(t *testing.T) {
	s := NewScrollState()
	var list *ListElement[int, int]
	rows := make([]int, 40)
	for i := range rows {
		rows[i] = i
	}
	tt := NewTester(func() {
		list = List(func() []int { return rows }, func(i int) int { return i }, func(i int, _ ListRow) {
			h := float32(32)
			if i >= 3 && i <= 8 {
				h = 220
			}
			Box().Style(style.Height(h))
		}).Style(style.Height(500), style.Width(300))
		list.TrackScroll(s)
	}, 300, 500)
	list.ScrollTo(14, style.Start)
	tt.Frame()
	s.ScrollTo(0, 0, Animation{Duration: 160 * time.Millisecond, Ease: Linear})
	tt.Frame()
	for tt.Animating() {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	tt.Frame()
	if s.Y() != 0 || s.Scrolling() {
		t.Fatalf("the glide to the top landed at %v (scrolling %v)", s.Y(), s.Scrolling())
	}
	// And to the end.
	s.ScrollTo(0, math.MaxFloat32)
	tt.Frame()
	tt.Frame()
	if s.Y() != s.MaxY() {
		t.Fatalf("to the end: %v of %v", s.Y(), s.MaxY())
	}
}

// Target reads a ScrollTo back while it waits for its container, as on
// a page not shown, and while it glides there (#3368).
func TestTrackScrollTarget(t *testing.T) {
	s := NewScrollState()
	shown := NewSignal(false)
	var seen []bool
	tt := NewTester(func() {
		Effect(func() {
			_, _, ok := s.Target()
			seen = append(seen, ok)
		})
		Show(shown, func() {
			ScrollView().TrackScroll(s).Style(style.Height(100)).Children(func() {
				for range 20 {
					Box().Style(style.Height(50))
				}
			})
		})
	}, 200, 100)
	tt.Frame()
	if _, _, ok := s.Target(); ok {
		t.Fatal("a target before any ScrollTo")
	}
	s.ScrollTo(0, 300)
	tt.Frame()
	if x, y, ok := s.Target(); !ok || x != 0 || y != 300 || s.Y() != 0 {
		t.Fatalf("waiting for its page: target %v, %v, %v; y %v", x, y, ok, s.Y())
	}
	shown.Set(true)
	tt.Frame()
	if _, _, ok := s.Target(); ok || s.Y() != 300 {
		t.Fatalf("shown: target %v, y %v", ok, s.Y())
	}
	if len(seen) != 3 || seen[0] || !seen[1] || seen[2] {
		t.Fatalf("an effect reading the target saw %v", seen)
	}

	// Past the end, it lands as far as the content goes.
	s.ScrollTo(0, math.MaxFloat32)
	if _, y, ok := s.Target(); !ok || y != math.MaxFloat32 {
		t.Fatalf("asked: %v, %v", y, ok)
	}
	tt.Frame()
	if _, _, ok := s.Target(); ok || s.Y() != 900 {
		t.Fatalf("at the end: target %v, y %v", ok, s.Y())
	}

	// Smoothly, it goes on until it is there.
	s.ScrollTo(0, 100, Animation{Duration: 160 * time.Millisecond, Ease: Linear})
	tt.Frame()
	tt.Advance(48 * time.Millisecond)
	if _, y, ok := s.Target(); !ok || y != 100 || s.Y() == 100 {
		t.Fatalf("on its way: target %v, %v; y %v", y, ok, s.Y())
	}
	for tt.Animating() {
		tt.Frame()
	}
	if _, _, ok := s.Target(); ok || s.Y() != 100 {
		t.Fatalf("at rest: target %v, y %v", ok, s.Y())
	}

	// The wheel taking over ends it where the wheel left it.
	s.ScrollTo(0, 800, Animation{Duration: 160 * time.Millisecond, Ease: Linear})
	tt.Frame()
	tt.Advance(32 * time.Millisecond)
	tt.Scroll(Point{50, 50}, 0, -40)
	tt.Frame()
	if _, _, ok := s.Target(); ok || s.Scrolling() {
		t.Fatalf("the wheel took over: target %v, scrolling %v", ok, s.Scrolling())
	}
}
