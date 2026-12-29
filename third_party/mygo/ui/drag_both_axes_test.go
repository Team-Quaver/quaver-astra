package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

func TestDragBothAxesTouch(t *testing.T) {
	forms := []struct {
		name string
		axes []style.Axis
	}{
		{"no args", nil},
		{"both args", []style.Axis{style.Horizontal, style.Vertical}},
	}
	for _, form := range forms {
		t.Run(form.name, func(t *testing.T) {
			for _, tc := range []struct {
				name            string
				from, first, to Point
				wantScroll      bool
			}{
				{"horizontal start", Point{60, 80}, Point{100, 75}, Point{115, 30}, false},
				{"vertical start", Point{60, 80}, Point{65, 50}, Point{115, 30}, false},
				{"outside control", Point{60, 170}, Point{65, 140}, Point{115, 100}, true},
			} {
				t.Run(tc.name, func(t *testing.T) {
					scroll := NewScrollState()
					var heard []PointerEventKind
					var last Point
					tt := NewTester(func() {
						ScrollView().TrackScroll(scroll).Style(style.Height(200)).Children(func() {
							Box().Style(style.Width(160), style.Height(120), style.NoShrink(true)).
								DragAxis(form.axes...).OnPointer(func(ev PointerEvent) {
								heard = append(heard, ev.Kind)
								last = ev.Window
							})
							Box().Style(style.Height(500), style.NoShrink(true))
						})
					}, 200, 200)
					t.Cleanup(tt.Close)
					// The native sheet asks before handling a downward drag at the top.
					if wantClaim := !tc.wantScroll; tt.SurfaceScrollsAt(tc.from, 20) != wantClaim {
						t.Errorf("native sheet query at %v: want content claiming the drag = %v", tc.from, wantClaim)
					}
					tt.FingerDown(tc.from)
					tt.FingerMove(tc.first)
					tt.FingerMove(tc.to)
					tt.FingerUp(tc.to)
					if tc.wantScroll {
						if scroll.Y() <= 0 || len(heard) != 0 {
							t.Fatalf("scroll = %g, control heard %v, want scroll only", scroll.Y(), heard)
						}
						return
					}
					want := []PointerEventKind{PointerPress, PointerMove, PointerMove, PointerRelease}
					if scroll.Y() != 0 || !slices.Equal(heard, want) || last != tc.to {
						t.Fatalf("scroll = %g, control heard %v ending at %v, want %v ending at %v", scroll.Y(), heard, last, want, tc.to)
					}
				})
			}
		})
	}
}

func TestDragBothAxesHorizontalSlopOverScroller(t *testing.T) {
	// A control claiming both axes inside a vertical scroll view does not
	// wait for the wider horizontal paging slop when taking a drag from a
	// clickable child.
	scroll := NewScrollState()
	var heard []PointerEventKind
	clicks := 0
	tt := NewTester(func() {
		ScrollView().TrackScroll(scroll).Style(style.Height(200)).Children(func() {
			Box().Style(style.Width(160), style.Height(120), style.NoShrink(true)).
				DragAxis().OnPointer(func(ev PointerEvent) {
				heard = append(heard, ev.Kind)
			}).Children(func() {
				Box().Style(style.Width(160), style.Height(120)).OnClick(func() { clicks++ })
			})
			Box().Style(style.Height(500), style.NoShrink(true))
		})
	}, 200, 200)
	t.Cleanup(tt.Close)
	from := Point{60, 60}
	mid := Point{72, 62} // 12 DIPs across: past touchSlop (8), within pagingSlop (16)
	tt.FingerDown(from)
	tt.FingerMove(mid)
	tt.FingerUp(mid)
	want := []PointerEventKind{PointerPress, PointerMove, PointerRelease}
	if scroll.Y() != 0 || clicks != 0 || !slices.Equal(heard, want) {
		t.Fatalf("scroll = %g, clicks = %d, heard = %v, want no scroll/clicks and %v", scroll.Y(), clicks, heard, want)
	}
}

func TestSliderDragBothAxesTouch(t *testing.T) {
	for _, tc := range []struct {
		name       string
		claimBoth  bool
		axes       []style.Axis
		wantValue  float64
		wantScroll bool
	}{
		{"default", false, nil, 25, true},
		{"no args", true, nil, 75, false},
		{"both args", true, []style.Axis{style.Horizontal, style.Vertical}, 75, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value := NewSignal(0.0)
			scroll := NewScrollState()
			tt := NewTester(func() {
				ScrollView().TrackScroll(scroll).Style(style.Height(200)).Children(func() {
					slider := SliderBase(value, 0, 100).Style(style.Width(200), style.Height(80), style.NoShrink(true))
					if tc.claimBoth {
						slider.DragAxis(tc.axes...)
					}
					Box().Style(style.Height(500), style.NoShrink(true))
				})
			}, 200, 200)
			t.Cleanup(tt.Close)
			tt.FingerDown(Point{50, 45})
			tt.FingerMove(Point{55, 20})
			tt.FingerMove(Point{150, 15})
			tt.FingerUp(Point{150, 15})
			if value.Peek() != tc.wantValue || (scroll.Y() > 0) != tc.wantScroll {
				t.Fatalf("slider = %g, scroll = %g, want slider %g and scrolling %v", value.Peek(), scroll.Y(), tc.wantValue, tc.wantScroll)
			}
		})
	}
}

func TestDragBothAxesMouse(t *testing.T) {
	for _, tc := range []struct {
		name string
		mid  Point
		end  Point
	}{
		{"vertical", Point{105, 125}, Point{150, 160}},
		{"horizontal", Point{125, 105}, Point{160, 150}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var heard []PointerEventKind
			clicks := 0
			tt := NewTester(func() {
				Box().Style(style.Width(200), style.Height(200)).DragAxis().OnPointer(func(ev PointerEvent) {
					heard = append(heard, ev.Kind)
				}).Children(func() {
					Box().Style(style.Width(200), style.Height(200)).OnClick(func() { clicks++ })
				})
			}, 200, 200)
			t.Cleanup(tt.Close)
			at := Point{100, 100}
			tt.ClickAt(at)
			if clicks != 1 || len(heard) != 0 {
				t.Fatalf("click heard %v and %d clicks, want only the child's click", heard, clicks)
			}
			tt.PressButton(at, 0, 1)
			tt.MoveTo(tc.mid)
			tt.MoveTo(tc.end)
			tt.ReleaseButton(tc.end, 0)
			want := []PointerEventKind{PointerPress, PointerMove, PointerMove, PointerRelease}
			if clicks != 1 || !slices.Equal(heard, want) {
				t.Fatalf("drag heard %v and %d total clicks, want %v and one click", heard, clicks, want)
			}
		})
	}
}
