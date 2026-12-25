package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// A Watch or an Effect that scrolls an element into view, as the write
// it follows grows what is above the element, scrolls to where the
// element goes, not to where it was: the element at the end of a
// container scrolled to its end shows still.
func TestScrollIntoViewAfterGrow(t *testing.T) {
	for _, how := range []string{"watch before", "watch after", "effect"} {
		t.Run(how, func(t *testing.T) {
			grow := NewSignal(false)
			var btn Element
			reveal := func() {
				if how == "effect" {
					Effect(func() {
						if grow.Get() {
							btn.ScrollIntoView(ScrollIntoViewOptions{})
						}
					})
					return
				}
				Watch(grow.Get, func(on, _ bool) {
					if on {
						btn.ScrollIntoView(ScrollIntoViewOptions{})
					}
				})
			}
			tt := NewTester(func() {
				if how == "watch before" {
					reveal()
				}
				Column().Style(style.Height(200)).Children(func() {
					ScrollView().Children(func() {
						Column().Style(style.Height(190), style.NoShrink(true))
						Show(grow.Get, func() { Column().Style(style.Height(60), style.NoShrink(true)) })
						btn = Text("end")
					})
				})
				if how != "watch before" {
					reveal()
				}
			}, 300, 400)
			tt.Frame()
			btn.ScrollIntoView(ScrollIntoViewOptions{})
			tt.Frame()
			grow.Set(true)
			tt.Frame()
			if r := btn.Shown(); r.H != btn.LayoutBounds().H {
				t.Errorf("the element shows %v, at %v: not scrolled into view", r, btn.LayoutBounds())
			}
		})
	}
}
