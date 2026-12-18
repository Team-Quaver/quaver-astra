package editor

import (
	"fmt"
	"math"
	"strings"
	"testing"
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
	tt := newTester(func() {
		DiffView(d).Style(fillStyle)
	}, 900, 500)
	tt.Frame()
	if len(d.gapList) != 2 || d.gapList[0].hidden != 3 || d.gapList[1].hidden != 10 {
		t.Fatalf("gaps %+v", d.gapList)
	}
	g := d.gapList[1]
	sep := &DiffSeparator{Lines: g.hidden, Step: d.expansionLines(), Last: true, d: d, a: g.a}

	if d.Expanded() {
		t.Fatal("expanded before any line was")
	}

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
	if !d.Expanded() {
		t.Fatal("not expanded after lines were")
	}
	d.CollapseAll()
	if d.Expanded() {
		t.Fatal("expanded after CollapseAll")
	}
}

// Keep makes the change's new lines the old side's, so that it is no
// longer a change.
func TestHunkActionsKeep(t *testing.T) {
	d := &DiffState{Old: NewBuffer("a\nb\nc"), New: NewBuffer("a\nx\nc")}
	tt := newTester(func() {
		DiffView(d).Style(fillStyle)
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

// Expanding the lines above a change brings them in above the view: what was
// being read stays where it was.
func TestExpandUpKeepsTheViewInPlace(t *testing.T) {
	var old, nw strings.Builder
	for i := range 400 {
		fmt.Fprintf(&old, "line %d\n", i)
		if i == 200 || i == 399 {
			fmt.Fprintf(&nw, "changed %d\n", i)
		} else {
			fmt.Fprintf(&nw, "line %d\n", i)
		}
	}
	for _, layout := range []DiffLayout{DiffUnified, DiffSplit} {
		for _, all := range []bool{false, true} {
			d := &DiffState{Old: NewBuffer(old.String()), New: NewBuffer(nw.String()), Layout: layout, ExpansionLines: 50}
			tt := newTester(func() {
				DiffView(d).Style(fillStyle)
			}, 900, 160)
			tt.Frame()
			g := d.gapList[0]
			sep := &DiffSeparator{Lines: g.hidden, Step: d.expansionLines(), First: true, d: d, a: g.a}
			read := g.hideA + g.hidden
			at := d.LineTop(DiffNew, read) - d.ScrollY()
			if all {
				sep.ExpandAll()
			} else {
				sep.ExpandUp()
			}
			tt.Frame()
			tt.Frame()
			if got := d.LineTop(DiffNew, read) - d.ScrollY(); math.Abs(got-at) > 1 {
				t.Errorf("layout %v, all %v: the line read moved from %v to %v (scroll %v)", layout, all, at, got, d.ScrollY())
			}
		}
	}
}

// With a line above the gap in view, that line stays in place: the lines
// expanded up come in below it.
func TestExpandUpKeepsTheLineAboveInPlace(t *testing.T) {
	old := numberedLines(400, "")
	nw := strings.Replace(strings.Replace(old, "line 20 ", "changed 20 ", 1), "line 300 ", "changed 300 ", 1)
	for _, connectors := range []bool{false, true} {
		d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw), ExpansionLines: 50, Connectors: connectors}
		tt := newTester(func() { DiffView(d).Style(fillStyle) }, 900, 160)
		tt.Frame()
		g := d.gapList[1]
		sep := &DiffSeparator{Lines: g.hidden, Step: d.expansionLines(), d: d, a: g.a}
		// The separator is at the bottom of the view, then at its top.
		for _, top := range []int{g.hideA - 3, g.hideA} {
			d.CollapseAll()
			tt.Frame()
			d.SetScrollY(d.LineTop(DiffOld, top))
			tt.Frame()
			read := g.hideA + g.hidden
			if top < g.hideA {
				read = g.hideA - 1
			}
			at := d.LineTop(DiffOld, read) - d.ScrollY()
			sep.ExpandUp()
			tt.Frame()
			tt.Frame()
			if got := d.LineTop(DiffOld, read) - d.ScrollY(); math.Abs(got-at) > 1 {
				t.Errorf("connectors %v, from line %d: line %d moved from %v to %v", connectors, top, read, at, got)
			}
		}
	}
}

// A scroll or a jump asked for with an expansion wins over the place it
// keeps.
func TestExpandThenScroll(t *testing.T) {
	old := numberedLines(400, "")
	nw := strings.Replace(strings.Replace(old, "line 200 ", "changed 200 ", 1), "line 390 ", "changed 390 ", 1)
	for _, layout := range []DiffLayout{DiffUnified, DiffSplit} {
		d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw), Layout: layout, ExpansionLines: 50}
		tt := newTester(func() { DiffView(d).Style(fillStyle) }, 900, 160)
		tt.Frame()
		g := d.gapList[0]
		sep := &DiffSeparator{Lines: g.hidden, Step: d.expansionLines(), First: true, d: d, a: g.a}
		if layout == DiffSplit {
			sep.ExpandUp()
			d.SetScrollY(0)
			tt.Frame()
			if got := d.ScrollY(); got != 0 {
				t.Errorf("scrolled to %v after SetScrollY(0)", got)
			}
		}
		sep.ExpandUp()
		d.GoToHunk(1)
		tt.Frame()
		tt.Frame()
		h := d.Hunks()[1]
		if at := d.LineTop(DiffNew, h.NewStart) - d.ScrollY(); at < 0 || at > 160 {
			t.Errorf("layout %v: GoToHunk after an expansion left its hunk at %v", layout, at)
		}
	}
}

// The text of a separator, which says how many lines it expands, expands
// them all.
func TestDefaultSeparatorTextExpandsAll(t *testing.T) {
	old := numberedLines(1000, "")
	nw := strings.Replace(old, "line 999 ", "changed 999 ", 1)
	d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw)}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 900, 400)
	tt.Frame()
	hidden := d.gapList[0].hidden
	if err := tt.Click(fmt.Sprintf("Expand %d unmodified lines", hidden)); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := d.gapList[0].hidden; got != 0 {
		t.Fatalf("the separator's text left %d of %d lines collapsed", got, hidden)
	}
}
