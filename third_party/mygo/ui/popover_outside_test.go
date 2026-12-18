package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// Clicking outside a non-modal popover dismisses it before hit-testing the
// press underneath. If dismissing the popover synchronously rebuilds
// underlying elements (for example a Dynamic or editor replacement tracking
// open), those newly built elements must be laid out before hit-testing so
// the same click still lands on them instead of missing a 0x0 unlaid-out box.
func TestPopoverOutsideClickHitsRebuiltTarget(t *testing.T) {
	open := NewSignal(false)
	active := NewSignal(0)
	clicks := 0
	tt := NewTester(func() {
		var anchor Element
		Column().Style(style.Gap(12), style.Padding(12)).Children(func() {
			anchor = Button("Anchor").OnClick(func() {
				active.Set(1)
				open.Set(true)
			})
			Dynamic(func() {
				_ = open.Get()
				Button("Other").OnClick(func() {
					clicks++
					active.Set(2)
					open.Set(true)
				})
			})
		})
		Popover(anchor, open, func(Element) {
			Text("Popover body")
		})
	}, 400, 300)
	tt.Frame()

	// Open the popover from Anchor.
	if err := tt.Click("Anchor"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !open.Peek() || active.Peek() != 1 || !tt.HasText("Popover body") {
		t.Fatalf("popover did not open: open=%v active=%d texts=%q", open.Peek(), active.Peek(), tt.Texts())
	}

	// Click Other while the popover is open: dismissing the popover rebuilds
	// Dynamic's "Other" button during PointerDown, yet the same click must
	// still reach Other's OnClick.
	if err := tt.Click("Other"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if clicks != 1 || active.Peek() != 2 || !open.Peek() {
		t.Fatalf("click on rebuilt target was lost: clicks=%d active=%d open=%v", clicks, active.Peek(), open.Peek())
	}
}
