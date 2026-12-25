package ui

import (
	"testing"

	sty "github.com/egoist/mygo/style"
)

// A maximum in percent on an axis a parent scrolls is of the scrollport,
// as a minimum is (CSS's max-height: 50% in a box that scrolls): along a
// column that scrolls down, across a column that scrolls sideways and a
// row that scrolls down, and in a stack. The content past it overflows.
func TestMaxPercentOfTheScrollport(t *testing.T) {
	tall := NewSignal[float32](500)
	tt := NewTester(func() {
		Column().Children(func() {
			ScrollView().Style(sty.Width(300), sty.Height(200)).Children(func() {
				Box().Label("down").Style(sty.MaxHeight(sty.Percent(50))).Children(func() {
					Box().Style(sty.Height(func() float32 { return tall.Get() }), sty.NoShrink(true))
				})
			})
			Column().Style(sty.Width(400), sty.Height(100), sty.Overflow(sty.ScrollX)).Children(func() {
				Box().Label("across").Style(sty.MaxWidth(sty.Percent(50)), sty.Height(10)).Children(func() {
					Box().Style(sty.Width(800), sty.Height(10), sty.NoShrink(true))
				})
			})
			Row().Style(sty.Width(300), sty.Height(200), sty.Overflow(sty.Scroll)).Children(func() {
				Box().Label("row").Style(sty.Width(50), sty.MaxHeight(sty.Percent(50))).Children(func() {
					Box().Style(sty.Height(500), sty.NoShrink(true))
				})
			})
			Box().Style(sty.Width(300), sty.Height(200), sty.Direction(sty.Stacked), sty.Overflow(sty.ScrollBoth)).Children(func() {
				Box().Label("stacked").Style(sty.Width(1000), sty.Height(1000), sty.MaxWidth(sty.Percent(50)), sty.MaxHeight(sty.Percent(50)))
			})
		})
	}, 400, 800)
	wantBox(t, tt, "down", 300, 100)
	wantBox(t, tt, "across", 200, 10)
	wantBox(t, tt, "row", 50, 100)
	wantBox(t, tt, "stacked", 150, 100)

	// Content shorter than the maximum keeps its size.
	tall.Set(40)
	tt.Frame()
	wantBox(t, tt, "down", 300, 40)
}

// A minimum wins over a maximum, in percent of the scrollport too, and
// both follow the view's size in the frame it changes.
func TestMinOverMaxPercentInAScrollView(t *testing.T) {
	h := NewSignal[float32](200)
	tt := NewTester(func() {
		ScrollView().Style(sty.Width(300), sty.Height(func() float32 { return h.Get() })).Children(func() {
			Box().Label("both").Style(sty.MinHeight(sty.Percent(80)), sty.MaxHeight(sty.Percent(50)))
			Box().Label("capped").Style(sty.MaxHeight(sty.Percent(25))).Children(func() {
				Box().Style(sty.Height(500), sty.NoShrink(true))
			})
		})
	}, 300, 400)
	wantBox(t, tt, "both", 300, 160)
	wantBox(t, tt, "capped", 300, 50)
	frames := tt.Stats().Frames
	h.Set(400)
	tt.Frame()
	wantBox(t, tt, "both", 300, 320)
	wantBox(t, tt, "capped", 300, 100)
	if n := tt.Stats().Frames - frames; n != 1 {
		t.Errorf("the view's new size took %d frames", n)
	}
}
