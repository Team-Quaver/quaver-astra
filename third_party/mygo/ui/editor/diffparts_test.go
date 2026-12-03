package editor

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// ExpandUp shows Step lines at the bottom of a separator's gap, the
// ones above the change below it, and ExpandDown the ones at its top.
func TestSeparatorExpands(t *testing.T) {
	var lines []byte
	for range 20 {
		lines = append(lines, "line\n"...)
	}
	// One change in the middle: 11 lines collapse on each side of it,
	// 3 shown around it.
	old := string(lines[:6*5]) + "changed\n" + string(lines[7*5:])
	d := &DiffState{Old: NewBuffer(old), New: NewBuffer(string(lines)), ExpansionLines: 3}
	tt := ui.NewTester(func(c *ui.Context) {
		DiffView(c, d).Fill()
	}, 900, 500)
	tt.Frame()
	if len(d.gapList) != 2 || d.gapList[0].hidden != 3 || d.gapList[1].hidden != 10 {
		t.Fatalf("gaps %+v", d.gapList)
	}
	g := d.gapList[1]
	sep := &DiffSeparator{Lines: g.hidden, Step: d.expansionLines(), Last: true, d: d, a: g.a}

	// ExpandUp reveals the lines just above the change: the hidden run
	// shortens at its end, its start staying.
	sep.ExpandUp()
	tt.Frame()
	if got := d.gapList[1]; got.hidden != 7 || got.hideA != g.hideA {
		t.Fatalf("after ExpandUp %+v", got)
	}

	// ExpandDown reveals the lines below the change above: the hidden
	// run's start moves down.
	sep.ExpandDown()
	tt.Frame()
	if got := d.gapList[1]; got.hidden != 4 || got.hideA != g.hideA+3 {
		t.Fatalf("after ExpandDown %+v", got)
	}
}

// Keep makes the change's new lines the old side's, so that it is no
// longer a change.
func TestHunkActionsKeep(t *testing.T) {
	d := &DiffState{Old: NewBuffer("a\nb\nc"), New: NewBuffer("a\nx\nc")}
	tt := ui.NewTester(func(c *ui.Context) {
		DiffView(c, d).Fill()
	}, 900, 500)
	tt.Frame()
	if len(d.Hunks()) != 1 {
		t.Fatalf("hunks %v", d.Hunks())
	}
	(&DiffHunkActions{Index: 0, d: d}).Keep()
	if d.Old.String() != "a\nx\nc" {
		t.Fatalf("the old side is %q", d.Old.String())
	}
	tt.Frame()
	if len(d.Hunks()) != 0 {
		t.Fatalf("the change kept is still %v", d.Hunks())
	}
}
