package ui

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

func swipeOf(tt *Tester, at Point, dx, dy float32) {
	tt.FingerDown(at)
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{at.X + dx/2, at.Y + dy/2})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{at.X + dx, at.Y + dy})
	tt.Advance(16 * time.Millisecond)
	tt.FingerUp(Point{at.X + dx, at.Y + dy})
	tt.Frame()
}

func TestSwipeOverOnPointer(t *testing.T) {
	for _, h := range []float32{299, 300, 305} {
		t.Run(fmt.Sprintf("down over 300x%v", h), func(t *testing.T) {
			scroll := NewScrollState()
			var heard []PointerEventKind
			tt := NewTester(func() {
				ScrollView().TrackScroll(scroll).Style(style.Width(400), style.Height(400)).Children(func() {
					Box().Style(style.Width(300), style.Height(h), style.NoShrink(true)).
						OnPointer(func(ev PointerEvent) { heard = append(heard, ev.Kind) })
					Box().Style(style.Width(300), style.Height(600), style.NoShrink(true))
				})
			}, 400, 400)
			defer tt.Close()
			swipeOf(tt, Point{150, 150}, 0, -100)
			if scroll.Y() <= 0 {
				t.Errorf("a finger going up over 300x%v scrolled %v", h, scroll.Y())
			}
			if got := heard; !slices.Equal(got, []PointerEventKind{PointerPress, PointerCancel}) {
				t.Errorf("the element heard %v, want a press whose drag it does not keep", got)
			}
		})
	}

	for _, w := range []float32{299, 300, 305} {
		t.Run(fmt.Sprintf("across over %vx300", w), func(t *testing.T) {
			scroll := NewScrollState()
			var heard []PointerEventKind
			tt := NewTester(func() {
				Row().TrackScroll(scroll).Style(style.Width(400), style.Height(400), style.Overflow(style.ScrollX)).Children(func() {
					Box().Style(style.Width(w), style.Height(300), style.NoShrink(true)).
						OnPointer(func(ev PointerEvent) { heard = append(heard, ev.Kind) })
					Box().Style(style.Width(600), style.Height(300), style.NoShrink(true))
				})
			}, 400, 400)
			defer tt.Close()
			swipeOf(tt, Point{150, 150}, -100, 0)
			if scroll.X() <= 0 {
				t.Errorf("a finger going across over %vx300 scrolled %v", w, scroll.X())
			}
			if got := heard; !slices.Equal(got, []PointerEventKind{PointerPress, PointerCancel}) {
				t.Errorf("the element heard %v, want a press whose drag it does not keep", got)
			}
		})
	}

	for _, tc := range []struct {
		name   string
		axes   []style.Axis
		claims bool
	}{
		{"DragAxis vertical", []style.Axis{style.Vertical}, true},
		{"DragAxis horizontal", []style.Axis{style.Horizontal}, false},
		{"DragAxis both", nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scroll := NewScrollState()
			var heard []PointerEventKind
			tt := NewTester(func() {
				ScrollView().TrackScroll(scroll).Style(style.Width(400), style.Height(400)).Children(func() {
					Box().Style(style.Width(300), style.Height(300), style.NoShrink(true)).
						DragAxis(tc.axes...).
						OnPointer(func(ev PointerEvent) { heard = append(heard, ev.Kind) })
					Box().Style(style.Width(300), style.Height(600), style.NoShrink(true))
				})
			}, 400, 400)
			defer tt.Close()
			swipeOf(tt, Point{150, 200}, 0, -100)
			want := []PointerEventKind{PointerPress, PointerCancel}
			if tc.claims {
				if scroll.Y() != 0 {
					t.Errorf("a finger going up scrolled %v, want the claimed drag", scroll.Y())
				}
				want = []PointerEventKind{PointerPress, PointerMove, PointerMove, PointerRelease}
			} else if scroll.Y() <= 0 {
				t.Errorf("a finger going up scrolled %v, want the scroll alone", scroll.Y())
			}
			if !slices.Equal(heard, want) {
				t.Errorf("the element heard %v, want %v", heard, want)
			}
		})
	}

	t.Run("nothing scrolls", func(t *testing.T) {
		var heard []PointerEventKind
		tt := NewTester(func() {
			Box().Style(style.Width(300), style.Height(305)).OnPointer(func(ev PointerEvent) {
				heard = append(heard, ev.Kind)
			})
		}, 400, 400)
		defer tt.Close()
		swipeOf(tt, Point{150, 200}, 0, -100)
		want := []PointerEventKind{PointerPress, PointerMove, PointerMove, PointerRelease}
		if !slices.Equal(heard, want) {
			t.Errorf("the element heard %v, want the drag %v", heard, want)
		}
	})

	t.Run("scroller fits", func(t *testing.T) {
		scroll := NewScrollState()
		var heard []PointerEventKind
		tt := NewTester(func() {
			ScrollView().TrackScroll(scroll).Style(style.Width(400), style.Height(400)).Children(func() {
				Box().Style(style.Width(300), style.Height(305)).OnPointer(func(ev PointerEvent) {
					heard = append(heard, ev.Kind)
				})
			})
		}, 400, 400)
		defer tt.Close()
		swipeOf(tt, Point{150, 200}, 0, -100)
		want := []PointerEventKind{PointerPress, PointerMove, PointerMove, PointerRelease}
		if !slices.Equal(heard, want) {
			t.Errorf("the element heard %v, want the drag %v", heard, want)
		}
		if scroll.Y() != 0 {
			t.Errorf("the finger scrolled %v out of a container that fits", scroll.Y())
		}
	})
}

func TestTouchColorPickerInScroll(t *testing.T) {
	color := NewSignal(style.Hex("#808080"))
	scroll := NewScrollState()
	tt := NewTester(func() {
		ScrollView().TrackScroll(scroll).Style(style.Width(360), style.Height(300)).Children(func() {
			Box().Style(style.Width(style.Fill), style.NoShrink(true)).Children(func() {
				ColorPicker(color)
			})
			Box().Style(style.Height(600), style.NoShrink(true))
		})
	}, 360, 300)
	defer tt.Close()
	sq, ok := tt.Find("Saturation and brightness")
	if !ok {
		t.Fatal("the square of saturation and brightness not found")
	}
	was := color.Peek()
	tt.FingerDown(Point{sq.X + sq.W/4, sq.Y + sq.H/4})
	tt.FingerMove(Point{sq.X + 3 * sq.W / 4, sq.Y + sq.H / 2})
	tt.FingerUp(Point{sq.X + 3 * sq.W / 4, sq.Y + sq.H / 2})
	tt.Frame()
	if color.Peek() == was {
		t.Errorf("dragging the square left the color %v", color.Peek())
	}
	if scroll.Y() != 0 {
		t.Errorf("dragging the square scrolled %v", scroll.Y())
	}
	hue, ok := tt.Find("Hue")
	if !ok {
		t.Fatal("the hue slider not found")
	}
	swipeOf(tt, Point{hue.X + hue.W/2, hue.Y + hue.H/2}, 0, -100)
	if scroll.Y() <= 0 {
		t.Errorf("a finger going up over the hue slider scrolled %v", scroll.Y())
	}
}
