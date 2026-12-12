package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// TestHoverAsPopupCloses checks that a select's trigger, the pointer
// resting on it, hovers in the frame its popup closes, as the popup's
// backdrop covered it, so that a trigger lit while open or hovered does
// not go dark for a frame.
func TestHoverAsPopupCloses(t *testing.T) {
	for _, how := range []string{"click", "escape"} {
		t.Run(how, func(t *testing.T) {
			choice, open, hovered := NewSignal(1), NewSignal(false), NewSignal(false)
			var dark []int // the frames painted with the trigger dark
			var tt *Tester
			tt = NewTester(func() {
				Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
					s := SelectBaseOpen(choice, open)
					s.Trigger.Label("Pick").Style(style.Width(80), style.Height(24)).OnHover(hovered.Set).
						Draw(func(p *Painter, r Rect) {
							if !hovered.Get() && !open.Get() && tt != nil {
								dark = append(dark, tt.Stats().Frames)
							}
						})
					s.Popup(func(panel Element) {
						panel.Style(style.Width(120))
						for v := range 3 {
							s.Item(v).Label(string(rune('A' + v))).Style(style.Height(24))
						}
					})
				})
			}, 300, 200)
			tt.MoveTo(Point{40, 32})
			tt.ClickAt(Point{40, 32})
			if !open.Peek() {
				t.Fatal("the popup did not open")
			}
			dark = nil
			if how == "click" {
				tt.ClickAt(Point{40, 32}) // on the backdrop, over the trigger
			} else {
				tt.Key(0, KeyEscape)
			}
			tt.Frame()
			if open.Peek() {
				t.Fatal("the popup did not close")
			}
			if len(dark) > 0 || !hovered.Peek() {
				t.Fatalf("the trigger under the pointer painted dark in frames %v, hovered %v", dark, hovered.Peek())
			}
		})
	}
}
