package ui

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// Smoothly scrolling a list with a tall header and uniform rows to a distant
// row glides steadily to the row without overshooting or stopping and then
// jumping, as it used to when the header skewed the measured-row average.
func TestListSmoothScrollToDistantRowDoesNotSnap(t *testing.T) {
	const (
		n      = 220
		width  = 600
		height = 500
	)
	for _, tc := range []struct {
		name     string
		headerH  float32
		from, to int
		align    style.Alignment
	}{
		{"down", 292, 0, 150, style.Center},
		{"up", 292, 205, 20, style.Center},
		{"short header to end", 10, 0, n - 1, style.End},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var l *ListElement[int, int]
			scroll := NewScrollState()
			tt := NewTester(func() {
				l = List(ints(n), self, func(i int, r ListRow) {
					h := float32(54)
					if i == 0 {
						h = tc.headerH
					}
					Box().Style(style.Height(h))
				}).Style(laFlat).RowStyle(laFlat).EstimatedRowHeight(54)
				l.TrackScroll(scroll)
			}, width, height)
			defer tt.Close()
			tt.Frame()
			tt.Frame()
			if tc.from > 0 {
				l.ScrollTo(tc.from, style.Start)
				tt.Frame()
				tt.Frame()
			}
			l.ScrollTo(tc.to, tc.align, Smooth)
			prev := scroll.Y()
			var travel float32
			quiet := 0
			for range 90 {
				tt.Advance(16 * time.Millisecond)
				tt.Frame()
				y := scroll.Y()
				dy := y - prev
				if math.Abs(float64(dy)) <= .5 {
					quiet++
					continue
				}
				if quiet >= 6 && math.Abs(float64(dy)) > 1 {
					t.Fatalf("glide settled then jumped %v px", dy)
				}
				quiet = 0
				if math.Abs(float64(dy)) > 1 {
					if travel == 0 {
						travel = dy
					} else if travel > 0 && dy < -1 || travel < 0 && dy > 1 {
						t.Fatalf("glide reversed direction: moved %v then %v", travel, dy)
					}
					prev = y
				}
			}
			r, ok := rowBox(l, tc.to)
			if !ok {
				t.Fatalf("row %d not visible after glide", tc.to)
			}
			switch tc.align {
			case style.Center:
				if math.Abs(float64(r.Y+r.H/2-height/2)) > 1 {
					t.Fatalf("row %d ended at %v, want it centred in %d", tc.to, r, height)
				}
			case style.End:
				if math.Abs(float64(r.Y+r.H-height)) > 1 {
					t.Fatalf("row %d ended at %v, want its bottom at %d", tc.to, r, height)
				}
			}
		})
	}
}

// Smoothly scrolling a list with EstimatedRowHeight works without TrackScroll
// attached, when topWith must index newly measured height blocks itself.
func TestListSmoothScrollWithoutTrackScroll(t *testing.T) {
	const (
		n      = 220
		width  = 600
		height = 500
	)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(n), self, func(i int, r ListRow) {
			h := float32(54)
			if i == 0 {
				h = 292
			}
			Box().Style(style.Height(h))
		}).Style(laFlat).RowStyle(laFlat).EstimatedRowHeight(54)
	}, width, height)
	defer tt.Close()
	tt.Frame()
	l.ScrollTo(150, style.Center, Smooth)
	for range 90 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	r, ok := rowBox(l, 150)
	if !ok || math.Abs(float64(r.Y+r.H/2-height/2)) > 1 {
		t.Fatalf("row 150 ended at %v (found %v), want it centred in %d", r, ok, height)
	}
}

// Smoothly scrolling a fixed-height list still lands the row where asked.
func TestListSmoothScrollToFixedRows(t *testing.T) {
	const (
		n      = 100
		width  = 400
		height = 400
	)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(n), self, func(i int, r ListRow) {
			Box().Style(style.Height(40))
		}).Style(laFlat).RowStyle(laFlat).RowHeight(40)
	}, width, height)
	defer tt.Close()
	l.ScrollTo(70, style.Center, Smooth)
	for range 90 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	r, ok := rowBox(l, 70)
	if !ok || math.Abs(float64(r.Y+r.H/2-height/2)) > 1 {
		t.Fatalf("row 70 ended at %v (found %v), want it centred in %d", r, ok, height)
	}
}

// ScrollState.ScrollTo stays in bar() coordinates when a list sets
// EstimatedRowHeight and no row-targeted glide is active.
func TestListScrollStateOffsetMatchesBarWithEstimatedRowHeight(t *testing.T) {
	const (
		n      = 220
		width  = 600
		height = 500
	)
	var l *ListElement[int, int]
	scroll := NewScrollState()
	tt := NewTester(func() {
		l = List(ints(n), self, func(i int, r ListRow) {
			h := float32(54)
			if i == 0 {
				h = 292
			}
			Box().Style(style.Height(h))
		}).Style(laFlat).RowStyle(laFlat).EstimatedRowHeight(54)
		l.TrackScroll(scroll)
	}, width, height)
	defer tt.Close()
	tt.Frame()
	l.ScrollTo(120, style.Start)
	tt.Frame()
	tt.Frame()
	beforeY := scroll.Y()
	beforeRow, _ := l.Visible()
	scroll.ScrollTo(0, beforeY)
	tt.Frame()
	tt.Frame()
	afterRow, _ := l.Visible()
	if afterRow != beforeRow {
		t.Fatalf("ScrollState.ScrollTo(0, scroll.Y()) moved visible row from %d to %d (y %v -> %v)", beforeRow, afterRow, beforeY, scroll.Y())
	}
}

// topWith indexes dirty height blocks before reading prefix sums.
func TestRowHeightsTopWithDirtyBlocks(t *testing.T) {
	hs := rowHeights{n: 200, def: 54, hasDef: true}
	hs.set(0, 292)
	hs.set(100, 54)
	got := hs.topWith(150, 0, hs.glideEstimate())
	want := 292.0 + 149*54.0
	if got != want {
		t.Fatalf("topWith(150) = %v, want %v", got, want)
	}
}
