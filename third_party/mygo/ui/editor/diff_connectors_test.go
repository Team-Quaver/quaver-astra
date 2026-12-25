package editor

import (
	"image/color"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/uihook"
	"github.com/egoist/mygo/ui"
)

// Connector bands join changes whose sides keep their own heights; the
// shorter side does not grow a blank filler as high as the longer one.
func TestDiffViewerConnectorsKeepIndependentHeights(t *testing.T) {
	d := &DiffState{
		Old:             NewBuffer("before\none old line\nafter\n"),
		New:             NewBuffer("before\nfirst new line\nsecond new line\nthird new line\nafter\n"),
		Connectors:      true,
		ExpandUnchanged: true,
	}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 600, 400)
	tt.Frame()
	tt.Frame()

	oldHeight := d.eds[0].view.heights.total()
	newHeight := d.eds[1].view.heights.total()
	if oldHeight >= newHeight {
		t.Fatalf("connector diff heights old=%v new=%v, want the shorter side to stay shorter", oldHeight, newHeight)
	}
	// The bridge parts the sides, and a band crosses it: beside the second
	// line, not the background's color.
	old, new := d.eds[0].r, d.eds[1].r
	if gap := new.X - (old.X + old.W); gap != diffBridgeWidth {
		t.Fatalf("the sides are %v apart, want %v", gap, diffBridgeWidth)
	}
	lh := d.eds[1].view.lineHeight
	img := tt.Image()
	x := int(old.X + old.W + diffBridgeWidth/2)
	if band, bg := img.RGBAAt(x, int(1.5*lh)), img.RGBAAt(x, int(7*lh)); band == bg {
		t.Fatalf("no band in the bridge: %v", band)
	}
	// Turned off, the sides line up again, a line apart.
	d.Connectors = false
	d.Refresh()
	tt.Frame()
	tt.Frame()
	if a, b := d.eds[0].view.heights.total(), d.eds[1].view.heights.total(); a != b {
		t.Fatalf("without connectors old=%v new=%v, want them even", a, b)
	}
	old, new = d.eds[0].r, d.eds[1].r
	if gap := new.X - (old.X + old.W); gap != 1 {
		t.Fatalf("the sides are %v apart, want 1", gap)
	}
}

// A shorter side gets a transparent tail in the shared scroll range, so a
// wheel over it keeps moving both sides after its last line has passed.
func TestDiffViewerConnectorsScrollPastShortSide(t *testing.T) {
	oldLines := []string{"old 0", "old 1", "old 2", "old 3", "old 4", "old 5", "old 6", "old 7"}
	newLines := make([]string, 80)
	for i := range newLines {
		newLines[i] = "new " + strconv.Itoa(i)
	}
	d := &DiffState{
		Old:             NewBuffer(strings.Join(oldLines, "\n")),
		New:             NewBuffer(strings.Join(newLines, "\n")),
		Connectors:      true,
		ExpandUnchanged: true,
	}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 600, 100)
	tt.Frame()
	tt.Frame()

	shortEnd := d.eds[0].naturalScrollMax()
	if longEnd := d.eds[1].scrollMax(); shortEnd <= 0 || shortEnd >= longEnd {
		t.Fatalf("fixture scroll ends short=%v long=%v", shortEnd, longEnd)
	}
	d.SetScrollY(shortEnd)
	tt.Frame()
	tt.Scroll(100, 50, 0, 40)
	tt.Frame()
	if got := d.eds[0].scrollY; got <= shortEnd {
		t.Fatalf("wheel over the short side stopped at %v, its content end", got)
	}
	if d.eds[0].scrollY != d.eds[1].scrollY {
		t.Fatalf("shared scroll diverged: short=%v long=%v", d.eds[0].scrollY, d.eds[1].scrollY)
	}
}

// Each side of an unaligned view has its separators over its own half, the
// text and the buttons on the old side's.
func TestDiffViewerConnectorsSeparators(t *testing.T) {
	var lines []string
	for i := range 60 {
		lines = append(lines, "line "+strconv.Itoa(i))
	}
	old := strings.Join(lines, "\n")
	lines[30] = "changed\nand more"
	d := &DiffState{Old: NewBuffer(old), New: NewBuffer(strings.Join(lines, "\n")), Connectors: true}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 900, 600)
	tt.Frame()
	tt.Frame()
	expanding := 0
	for _, n := range uihook.AccessTree(tt.Tester).Nodes {
		if n.Label == "Expand 27 unmodified lines" {
			expanding++
			if float32(n.Bounds.X) > d.eds[0].r.W {
				t.Fatalf("the buttons are on the new side: %+v", n.Bounds)
			}
		}
	}
	if expanding != 1 {
		t.Fatalf("%d first separators with a button, want 1: %v", expanding, tt.Texts())
	}
}

// Lines deleted from the end of a text with a final newline are marked below
// the last line shown, not below the empty line after the newline, which the
// diff hides.
func TestDiffViewerConnectorsMarkDeletionsAfterTheLastLine(t *testing.T) {
	d := &DiffState{
		Old:        NewBuffer("keep\ngone one\ngone two\n"),
		New:        NewBuffer("keep\n"),
		Connectors: true,
	}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 600, 400)
	tt.Frame()
	tt.Frame()
	last := d.shownLines(d.eds[1].view.text, false) - 1
	if last != 0 {
		t.Fatalf("the new side shows %d lines, want 1", last+1)
	}
	if st := d.sides[1].lineStyle(last); st.edgeBottom.A == 0 {
		t.Fatal("the last shown line has no mark under it for the deleted lines")
	}
}

// With connectors, the line between the sides that takes the focus and
// the arrows is still a line, in the middle of the bridge, where it shows
// its focus; each side's separator is read once,
// and a separator's half over the new side is Blank to the app's.
func TestDiffViewerConnectorsDividerAndSeparators(t *testing.T) {
	var old, nw strings.Builder
	for i := range 40 {
		old.WriteString("line " + strconv.Itoa(i) + "\n")
		if i == 20 {
			nw.WriteString("added\nand more\n")
		}
		nw.WriteString("line " + strconv.Itoa(i) + "\n")
	}
	var blanks, full int
	d := &DiffState{Old: NewBuffer(old.String()), New: NewBuffer(nw.String()), Connectors: true}
	d.RenderSeparator = func(sep ui.Element, s *DiffSeparator) {
		if s.Blank {
			blanks++
		} else {
			full++
		}
		DefaultSeparator(sep, s)
	}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 400)
	tt.Frame()
	tt.Frame()
	div, ok := accessOf(tt, ui.RoleSplitter, "")
	if !ok {
		t.Fatal("the diff has no divider")
	}
	ws := d.split.widths(d.width)
	if mid := float64(ws[0] + diffBridgeWidth/2); div.Bounds.W != 1 || div.Bounds.X+0.5 != mid {
		t.Fatalf("the divider is at %+v, want a line at %v, the middle of the bridge", div.Bounds, mid)
	}
	if blanks == 0 || blanks != full {
		t.Fatalf("built %d blank halves of separators and %d full ones, want a blank one for each", blanks, full)
	}
	groups := 0
	for _, n := range uihook.AccessTree(tt.Tester).Nodes {
		if n.Role == ui.RoleGroup && strings.HasSuffix(n.Label, " unmodified lines") && !strings.HasPrefix(n.Label, "Expand") {
			groups++
			if n.Bounds.X >= float64(ws[0]) {
				t.Errorf("a separator over the new side is read: %+v", n)
			}
		}
	}
	if groups != full {
		t.Fatalf("%d separators read, want %d, one each", groups, full)
	}
}

// A file added has no lines on its old side, which still marks with a line
// across where the new lines go, as any change a side lacks.
func TestDiffViewerConnectorsMarkAFileAddedOnTheEmptySide(t *testing.T) {
	d := &DiffState{Old: NewBuffer(""), New: NewBuffer("one\ntwo\nthree\n"), Connectors: true}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 600, 400)
	tt.Frame()
	tt.Frame()
	if st := d.sides[0].lineStyle(0); st.edgeTop.A == 0 {
		t.Fatal("the empty old side has no line across where the new lines go")
	}
	for _, span := range d.sides[0].hide {
		if span.from <= 0 && span.to >= 0 {
			t.Fatal("the empty old side's one line is hidden, so its mark is not drawn")
		}
	}
}

// dividerColumns is the color of each column across the line between the
// sides, from 3 DIPs left of it to 3 right, at y.
func dividerColumns(tt *tester, y int) [7]color.RGBA {
	div, _ := accessOf(tt, ui.RoleSplitter, "")
	img := tt.Image()
	var cs [7]color.RGBA
	for i := range cs {
		cs[i] = img.RGBAAt(int(div.Bounds.X+0.5)+i-3, y)
	}
	return cs
}

// The divider shows the focus by its own line taking the accent, not by a
// ring round a line 1 DIP wide, which reads as two more lines beside it.
func TestDiffViewerDividerShowsFocusAsItsLine(t *testing.T) {
	for _, connectors := range []bool{false, true} {
		old, nw := "a\nb\nc\n", "a\nadded\nb\nc\n"
		d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw), Connectors: connectors}
		tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 400)
		tt.Frame()
		tt.Frame()
		rest := dividerColumns(tt, 300)
		div, _ := accessOf(tt, ui.RoleSplitter, "")
		if err := tt.Focus(div.Label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		focused := dividerColumns(tt, 300)
		for i := range focused {
			if i != 3 && focused[i] != rest[i] {
				t.Fatalf("connectors %v: with the focus, column %d beside the line is %v, was %v: a ring", connectors, i-3, focused[i], rest[i])
			}
		}
		if focused[3] == rest[3] || focused[3] == focused[2] {
			t.Fatalf("connectors %v: the focused line is %v, as it was (%v)", connectors, focused[3], rest[3])
		}
	}
}

// With connectors, the line between the sides is under the bridge, and
// shows while the pointer is over its handle, to find it by.
func TestDiffViewerConnectorsDividerShowsUnderThePointer(t *testing.T) {
	d := &DiffState{Old: NewBuffer("a\nb\nc\n"), New: NewBuffer("a\nadded\nb\nc\n"), Connectors: true}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 400)
	tt.Frame()
	tt.Frame()
	if cs := dividerColumns(tt, 300); cs[3] != cs[2] {
		t.Fatalf("the line shows across the bridge with the pointer away: %v", cs)
	}
	div, _ := accessOf(tt, ui.RoleSplitter, "")
	tt.MoveTo(ui.Point{X: float32(div.Bounds.X) + 0.5, Y: 300})
	tt.Frame()
	if cs := dividerColumns(tt, 300); cs[3] == cs[2] {
		t.Fatalf("the line does not show with the pointer over its handle: %v", cs)
	}
	tt.MoveTo(ui.Point{X: 100, Y: 300})
	tt.Frame()
	if cs := dividerColumns(tt, 300); cs[3] != cs[2] {
		t.Fatalf("the line still shows after the pointer left: %v", cs)
	}
}
