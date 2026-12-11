package editor

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestExtraSelectedLinesPaintBesideTheMainRange(t *testing.T) {
	d := &DiffState{}
	d.SetSelectedLines(DiffLineRange{Side: DiffNew, Start: 4, End: 4}, true)
	d.SetExtraSelectedLines([]DiffLineRange{
		{Side: DiffNew, Start: 1, End: 2},
		{Side: DiffOld, Start: 7, End: 7},
	})
	for _, test := range []struct {
		side DiffSide
		line int
		want bool
	}{
		{DiffNew, 4, true}, {DiffNew, 1, true}, {DiffNew, 2, true},
		{DiffNew, 3, false}, {DiffNew, 7, false}, {DiffOld, 7, true}, {DiffOld, 4, false},
	} {
		if got := d.lineSelected(test.side, test.line); got != test.want {
			t.Errorf("lineSelected(%v, %d) = %v, want %v", test.side, test.line, got, test.want)
		}
	}
	d.SetExtraSelectedLines(nil)
	if d.lineSelected(DiffNew, 1) {
		t.Error("extra ranges survived being cleared")
	}
}

// The actions of lines show at the right edge of their rows, take their
// clicks, and go as the app takes them away.
func TestDiffLineActions(t *testing.T) {
	for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
		var clicked []any
		d := &DiffState{Old: NewBuffer("a\nb\nc\n"), New: NewBuffer("a\nx\nc\n"), Layout: layout, ExpandUnchanged: true}
		d.LineActions = []DiffLineAction{{Side: DiffNew, Line: 1, Key: "keep"}}
		d.RenderLineActions = func(bar ui.Element, a DiffLineAction) {
			ui.Button("Accept").OnClick(func() { clicked = append(clicked, a.Key) })
		}
		tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 300)
		tt.Frame()
		tt.Frame()
		r, ok := tt.Find("Accept")
		if !ok {
			t.Fatalf("layout %v: no action: %v", layout, tt.Texts())
		}
		lh := d.eds[1].view.lineHeight
		if r.X < 600 || r.Y < lh || r.Y > 2*lh+4 {
			t.Fatalf("layout %v: the action is at %+v, want at the right of the second row", layout, r)
		}
		if err := tt.Click("Accept"); err != nil {
			t.Fatal(err)
		}
		if len(clicked) != 1 || clicked[0] != "keep" {
			t.Fatalf("layout %v: clicked %v", layout, clicked)
		}
		d.LineActions = nil
		d.Refresh()
		tt.Frame()
		if _, ok := tt.Find("Accept"); ok {
			t.Fatalf("layout %v: the action stayed", layout)
		}
	}
}

// A unified view shows the old side's actions too: a deleted line's in
// its block, an unchanged line's on the new line it is kept as.
func TestDiffLineActionsOfOldLinesUnified(t *testing.T) {
	d := &DiffState{Old: NewBuffer("a\nb\nc\n"), New: NewBuffer("a\nx\nc\n"), Layout: DiffUnified, ExpandUnchanged: true}
	d.LineActions = []DiffLineAction{{Side: DiffOld, Line: 1, Key: "deleted"}, {Side: DiffOld, Line: 2, Key: "kept"}}
	d.RenderLineActions = func(bar ui.Element, a DiffLineAction) { ui.Text(a.Key.(string)) }
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 300)
	tt.Frame()
	tt.Frame()
	for _, a := range d.LineActions {
		r, ok := tt.Find(a.Key.(string))
		if !ok {
			t.Fatalf("no action %v: %v", a.Key, tt.Texts())
		}
		if want := float32(d.LineTop(DiffOld, a.Line) - d.ScrollY()); r.Y < want || r.Y > want+4 {
			t.Errorf("the action %v is at %v, want at the row at %v", a.Key, r.Y, want)
		}
	}
}
