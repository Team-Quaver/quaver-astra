package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// Placement.MatchWidth makes a popover as wide as its anchor, narrower
// content and wider alike, and it follows the anchor's width.
func TestPlacementMatchWidth(t *testing.T) {
	open := NewSignal(true)
	width := NewSignal[float32](240)
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			b := Button("Anchor").Style(style.Dynamic(func() style.Attr { return style.Width(width.Get()) }))
			PopoverBase(b, open, func(panel Element) {
				panel.Label("Panel").Children(func() {
					Box().Style(style.Width(80), style.Height(20))
				})
			}, Placement{MatchWidth: true})
		})
	}, 600, 400)
	anchor := tt.e.absRect(tt.find("Anchor"))
	panel := tt.e.absRect(tt.find("Panel"))
	if panel.W != anchor.W || panel.X != anchor.X {
		t.Fatalf("the panel %v is not as wide as its anchor %v", panel, anchor)
	}
	width.Set(60)
	tt.Frame()
	anchor = tt.e.absRect(tt.find("Anchor"))
	panel = tt.e.absRect(tt.find("Panel"))
	if anchor.W != 60 || panel.W != 60 {
		t.Fatalf("narrowed: anchor %v, panel %v; want both 60 wide", anchor, panel)
	}
}
