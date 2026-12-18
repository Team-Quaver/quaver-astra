package editor

import (
	"bytes"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Flagged lines take the warning color on either side, and a unified view
// marks the old side's on its rows: an unchanged line's, and a deleted
// line's in its block, which paints again as the flags change.
func TestDiffFlagged(t *testing.T) {
	const old, nw = "a\ngone\nalso\nb\nc\n", "a\nb\nnew\nc\n"
	for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
		for _, ind := range []DiffIndicators{DiffBars, DiffClassic} {
			for _, f := range []DiffFlag{{DiffOld, 2, 2}, {DiffOld, 3, 3}, {DiffNew, 2, 2}, {DiffNew, 3, 3}} {
				d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw), Layout: layout, Indicators: ind}
				tt := newTester(func() { DiffView(d).Style(fillStyle) }, 600, 300)
				tt.Frame()
				tt.Frame()
				plain := bytes.Clone(tt.Image().Pix)
				d.Flagged = []DiffFlag{f}
				d.Refresh()
				tt.Frame()
				flagged := tt.Image()
				if bytes.Equal(flagged.Pix, plain) {
					t.Errorf("layout %v, indicators %v: %+v shows nothing", layout, ind, f)
				}
				d.Flagged = nil
				d.Refresh()
				tt.Frame()
				if !bytes.Equal(tt.Image().Pix, plain) {
					t.Errorf("layout %v, indicators %v: %+v stays once taken away", layout, ind, f)
				}
			}
		}
	}
}

// A deleted line of a unified view selected by its number shows it at
// once.
func TestDiffSelectDeletedLineRepaints(t *testing.T) {
	d := &DiffState{Old: NewBuffer("a\ngone\nalso\nb\n"), New: NewBuffer("a\nb\n"), Layout: DiffUnified}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 600, 300)
	tt.Frame()
	tt.Frame()
	plain := bytes.Clone(tt.Image().Pix)
	d.SetSelectedLines(DiffLineRange{Side: DiffOld, Start: 1, End: 1}, true)
	tt.Frame()
	if bytes.Equal(tt.Image().Pix, plain) {
		t.Fatal("the deleted line selected paints as before")
	}
}

// A binding reading BarOpen and Expanded follows them.
func TestDiffBarOpenAndExpandedAreFollowed(t *testing.T) {
	old := numberedLines(400, "")
	d := &DiffState{Old: NewBuffer(old), New: NewBuffer(old + "more\n")}
	var bar, expanded bool
	tt := newTester(func() {
		ui.Text(func() string {
			bar, expanded = d.BarOpen(), d.Expanded()
			return ""
		})
		DiffView(d).Style(fillStyle)
	}, 600, 300)
	tt.Frame()
	if bar || expanded {
		t.Fatalf("bar %v, expanded %v at first", bar, expanded)
	}
	tt.ClickAt(450, 100)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	if !bar {
		t.Fatal("the binding did not see the find bar open")
	}
	d.ExpandAll()
	tt.Frame()
	if !expanded {
		t.Fatal("the binding did not see the lines expanded")
	}
	d.CollapseAll()
	tt.Frame()
	if expanded {
		t.Fatal("the binding did not see the lines collapsed")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if bar {
		t.Fatal("the binding did not see the find bar close")
	}
}
