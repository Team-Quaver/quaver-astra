package editor

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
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

// The actions on a change keep off its text: they go to the nearest row of
// it, or next to it, that ends before them.
func TestHunkActionsKeepOffTheText(t *testing.T) {
	long := strings.Repeat("x", 300)
	const barW, barH = 80, 22
	for _, c := range []struct {
		name     string
		old, new string
		layout   DiffLayout
		wrap     bool
		row      float64 // the row they are on, from the change's first
	}{
		{"short", "a\nb\nc", "a\nB\nc", DiffSplit, false, 0},
		{"second line", "a\nb\nc\nd", "a\n" + long + "\nshort\nd", DiffSplit, false, 1},
		{"above", "a\nb\nc", "a\n" + long + "\nc", DiffSplit, false, -1},
		{"below", long + "\nb\nc", long + "\n" + long + "1\nc", DiffSplit, false, 1},
		{"nowhere", long + "\nb\n" + long, long + "\n" + long + "1\n" + long, DiffSplit, false, 0},
		{"unified deleted", "a\n" + long + "\nc", "a\nb\nc", DiffUnified, false, 1},
		{"unified deletion alone", long + "\n" + long + "1\nc", long + "\nc", DiffUnified, false, 1},
		{"wrapped", long + "\n" + long, long + "\n" + strings.Repeat("x", 100) + "\n" + long, DiffUnified, true, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := &DiffState{Old: NewBuffer(c.old + "\n"), New: NewBuffer(c.new + "\n"), Layout: c.layout, Wrap: c.wrap,
				ExpandUnchanged: true, HunkActions: true}
			d.RenderHunkActions = func(e ui.Element, _ *DiffHunkActions) {
				e.Style(style.Width(barW), style.Height(barH))
			}
			tt := newTester(func() { DiffView(d).Style(fillStyle) }, 700, 500)
			tt.Frame()
			d.GoToHunk(0)
			tt.Frame()
			d.eds[1].focused = true
			d.update()
			tt.Frame()
			var bar *elemNode
			for key, n := range d.elems {
				if strings.HasPrefix(key, "hunk actions ") {
					bar = n
				}
			}
			if bar == nil {
				t.Fatal("no actions")
			}
			ed := &d.eds[1]
			hk := d.model.hunks[0]
			top := ed.view.heights.geometry(hk.B0).rows
			if c.layout == DiffUnified && hk.A1 > hk.A0 {
				top, _ = d.deletedLineRows(hk.A0, d.shownLines(ed.view.text, false))
			}
			want := top + c.row*float64(ed.view.lineHeight) - ed.scrollY
			if got := float64(bar.box.Y); math.Abs(got-want) > 0.5 {
				t.Errorf("the actions are at %v, want %v (rows of %v)", got, want, ed.view.lineHeight)
			}
		})
	}
}

// Scrolling sideways brings a line's text under its actions, or out from
// under them: they move with that.
func TestHunkActionsFollowSidewaysScroll(t *testing.T) {
	d := &DiffState{Old: NewBuffer("a\nc\n"), New: NewBuffer("a\n" + strings.Repeat("x", 60) + "\n" + strings.Repeat("y", 200) + "\nc\n"),
		ExpandUnchanged: true, HunkActions: true, Layout: DiffUnified}
	d.RenderHunkActions = func(e ui.Element, _ *DiffHunkActions) { e.Style(style.Width(80), style.Height(22)) }
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 500, 300)
	tt.Frame()
	ed := &d.eds[1]
	d.GoToHunk(0)
	ed.focused = true
	d.update()
	tt.Frame()
	// On the row above while the first line reaches them, then on it.
	for _, c := range []struct {
		dx  float32
		row float64
	}{{0, -1}, {ed.maxScrollX(), 0}, {-ed.maxScrollX(), -1}} {
		tt.Scroll(200, 100, c.dx, 0)
		tt.Frame()
		want := ed.view.heights.geometry(1).rows + c.row*float64(ed.view.lineHeight)
		var got float64
		for key, n := range d.elems {
			if strings.HasPrefix(key, "hunk actions ") {
				got = float64(n.box.Y)
			}
		}
		if math.Abs(got-want) > 0.5 {
			t.Errorf("scrolled to %v, the actions are at %v, want %v", ed.scrollX, got, want)
		}
	}
}

// Moving the pointer vertically from a hovered change to actions placed on
// the row above or below it keeps them visible so they can be clicked.
func TestHunkActionsHoverReachAboveAndBelow(t *testing.T) {
	long := strings.Repeat("x", 300)
	for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
		for _, c := range []struct {
			name     string
			old, new string
			above    bool
		}{
			{"above", "a\n" + long + "\nc\n", "a\n" + long + "1\nc\n", true},
			{"below", long + "\n" + long + "\nc\n", long + "\n" + long + "1\nc\n", false},
		} {
			t.Run(fmt.Sprint(layout, "/", c.name), func(t *testing.T) {
				d := &DiffState{
					Old: NewBuffer(c.old), New: NewBuffer(c.new),
					Layout: layout, ExpandUnchanged: true, HunkActions: true,
				}
				tt := newTester(func() { DiffView(d).Style(fillStyle) }, 700, 500)
				tt.Frame()
				ed := &d.eds[1]
				lh := ed.view.lineHeight
				hk := d.model.hunks[0]
				hunkTop := ed.view.heights.geometry(hk.B0).rows
				if layout == DiffUnified && hk.A1 > hk.A0 {
					hunkTop, _ = d.deletedLineRows(hk.A0, d.shownLines(ed.view.text, false))
				}
				hunkBottom := ed.view.heights.geometry(hk.B1 - 1).below
				// Hover the change near the edge the actions sit beside.
				startY := float32(hunkBottom) - lh/2
				if c.above {
					startY = float32(hunkTop) + lh/2
				}
				tt.Move(600, startY)
				tt.Frame()
				var bar *elemNode
				for k, n := range d.elems {
					if strings.HasPrefix(k, "hunk actions ") {
						bar = n
					}
				}
				if bar == nil {
					t.Fatal("no hunk actions on hover")
				}
				if c.above && float64(bar.box.Y) >= hunkTop-0.5 {
					t.Fatalf("expected actions above hunk (%v), got %+v", hunkTop, bar.box)
				}
				if !c.above && float64(bar.box.Y) < hunkBottom-0.5 {
					t.Fatalf("expected actions below hunk (%v), got %+v", hunkBottom, bar.box)
				}
				// Move horizontally under the actions, then 1 DIP at a time into them.
				bx := bar.box.X + bar.box.W/4
				by := bar.box.Y + bar.box.H/2
				tt.Move(bx, startY)
				tt.Frame()
				step := float32(1)
				if by < startY {
					step = -1
				}
				for y := startY; (step > 0 && y <= by) || (step < 0 && y >= by); y += step {
					tt.Move(bx, y)
					tt.Frame()
					var cur *elemNode
					for k, n := range d.elems {
						if strings.HasPrefix(k, "hunk actions ") {
							cur = n
						}
					}
					if cur == nil {
						t.Fatalf("actions vanished at y=%v moving from %v to %v (bar %+v)", y, startY, by, bar.box)
					}
				}
				if err := tt.Click("Revert change"); err != nil {
					t.Fatalf("clicking Revert after reaching actions: %v", err)
				}
				tt.Frame()
				if len(d.Hunks()) != 0 {
					t.Fatalf("Revert did not clear the hunk: %v", d.Hunks())
				}
			})
		}
	}
}

// In a unified diff, an annotation under a deleted line counts as occupied
// so hunk actions do not land on top of it.
func TestHunkActionsAvoidDeletedLineAnnotation(t *testing.T) {
	long := strings.Repeat("x", 300)
	d := &DiffState{
		Old: NewBuffer("a\n" + long + "\nc\n"),
		New: NewBuffer("a\n" + long + "1\nc\n"),
		Layout: DiffUnified, ExpandUnchanged: true, HunkActions: true,
		Annotations: []DiffAnnotation{{Side: DiffOld, Line: 1, Height: 40, Key: "ann"}},
		RenderAnnotation: func(a DiffAnnotation) {
			ui.Text("annotation").Style(style.Height(a.Height))
		},
	}
	d.RenderHunkActions = func(e ui.Element, _ *DiffHunkActions) {
		e.Style(style.Width(80), style.Height(16))
	}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 700, 500)
	tt.Frame()
	d.GoToHunk(0)
	tt.Frame()
	d.eds[1].focused = true
	d.update()
	tt.Frame()
	var bar, ann *elemNode
	for k, n := range d.elems {
		if strings.HasPrefix(k, "hunk actions ") {
			bar = n
		}
		if strings.HasPrefix(k, "annotation ") {
			ann = n
		}
	}
	if bar == nil || ann == nil {
		t.Fatalf("bar=%v ann=%v", bar, ann)
	}
	if bar.box.Y+bar.box.H > ann.box.Y && bar.box.Y < ann.box.Y+ann.box.H {
		t.Fatalf("actions %+v overlap deleted-line annotation %+v", bar.box, ann.box)
	}
}

// The text of a separator is as large as the code around it asks for.
func TestDefaultSeparatorTextFollowsFont(t *testing.T) {
	old := numberedLines(1000, "")
	nw := strings.Replace(old, "line 999 ", "changed 999 ", 1)
	wide := func(size float32) float32 {
		d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw), Font: Font{Size: size}}
		tt := newTester(func() { DiffView(d).Style(fillStyle) }, 900, 400)
		tt.Frame()
		sep, ok := tt.Find(fmt.Sprintf("Expand %d unmodified lines", d.gapList[0].hidden))
		if !ok {
			t.Fatal("no separator")
		}
		return sep.W
	}
	if small, large := wide(13), wide(25); large < small*1.7 {
		t.Errorf("the text is %v wide with a font of 25, and %v with one of 13", large, small)
	}
}
