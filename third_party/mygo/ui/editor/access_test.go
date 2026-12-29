package editor

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/uihook"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// accessDiff returns 60 lines and the same with line 20 changed, line 40
// deleted and a line added after line 30.
func accessDiff() (old, nw string) {
	var a, b strings.Builder
	for i := range 60 {
		fmt.Fprintf(&a, "line %d\n", i)
		switch i {
		case 20:
			b.WriteString("changed 20\n")
		case 40:
		case 30:
			b.WriteString("line 30\nadded after 30\n")
		default:
			fmt.Fprintf(&b, "line %d\n", i)
		}
	}
	return a.String(), b.String()
}

// accessAll returns the nodes assistive technology reads of the window,
// in the order it reads them.
func accessAll(tt *tester) []platform.AccessNode { return uihook.AccessTree(tt.Tester).Nodes }

// accessByRole returns the node of a role named name.
func accessByRole(tt *tester, role ui.AccessRole, name string) (platform.AccessNode, bool) {
	for _, a := range accessAll(tt) {
		if a.Role == role && a.Label == name {
			return a, true
		}
	}
	return platform.AccessNode{}, false
}

// accessNamed returns the node named name.
func accessNamed(tt *tester, name string) (platform.AccessNode, bool) {
	for _, a := range accessAll(tt) {
		if a.Label == name {
			return a, true
		}
	}
	return platform.AccessNode{}, false
}

// rectOf is a box of the access tree in DIPs.
func rectOf(r platform.RectF) ui.Rect {
	return ui.Rect{X: float32(r.X), Y: float32(r.Y), W: float32(r.W), H: float32(r.H)}
}

// accessLine is a line of a diff as assistive technology reads it.
type accessLine struct {
	role       ui.AccessRole
	text, line string
}

// sideLines returns the lines inside the text field named side, in the
// order screen readers read them, and their boxes.
func sideLines(tt *tester, side string) ([]accessLine, []ui.Rect) {
	var lines []accessLine
	var boxes []ui.Rect
	in := false
	for _, a := range accessAll(tt) {
		if a.Role == ui.RoleTextField {
			in = a.Label == side
			continue
		}
		if !in {
			continue
		}
		switch a.Role {
		case ui.RoleText, ui.RoleInsertion, ui.RoleDeletion:
			if strings.HasPrefix(a.Description, "Line ") || strings.HasPrefix(a.Description, "Old line ") {
				lines = append(lines, accessLine{a.Role, a.Label, a.Description})
				boxes = append(boxes, rectOf(a.Bounds))
				continue
			}
		}
		in = false // past the side's lines
	}
	return lines, boxes
}

// hasLines reports whether want is a run of got.
func hasLines(got, want []accessLine) bool {
	for i := 0; i+len(want) <= len(got); i++ {
		match := true
		for j := range want {
			if got[i+j] != want[j] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

// Every line of a split diff in view reads as what it is, with its
// number: the old side's changed lines as deletions, the new side's as
// insertions, the others as texts, in the order they show (#1814).
func TestDiffAccessSplitLines(t *testing.T) {
	old, nw := accessDiff()
	d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw)}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 900, 600)
	tt.Frame()
	oldLines, oldBoxes := sideLines(tt, "Old text")
	newLines, newBoxes := sideLines(tt, "New text")
	for _, want := range [][]accessLine{
		{{ui.RoleText, "line 19", "Line 20"}, {ui.RoleDeletion, "line 20", "Line 21"}, {ui.RoleText, "line 21", "Line 22"}},
		{{ui.RoleText, "line 39", "Line 40"}, {ui.RoleDeletion, "line 40", "Line 41"}, {ui.RoleText, "line 41", "Line 42"}},
	} {
		if !hasLines(oldLines, want) {
			t.Errorf("the old side reads %v, want %v among them", oldLines, want)
		}
	}
	for _, want := range [][]accessLine{
		{{ui.RoleText, "line 19", "Line 20"}, {ui.RoleInsertion, "changed 20", "Line 21"}, {ui.RoleText, "line 21", "Line 22"}},
		{{ui.RoleText, "line 30", "Line 31"}, {ui.RoleInsertion, "added after 30", "Line 32"}, {ui.RoleText, "line 31", "Line 33"}},
		{{ui.RoleText, "line 39", "Line 41"}, {ui.RoleText, "line 41", "Line 42"}},
	} {
		if !hasLines(newLines, want) {
			t.Errorf("the new side reads %v, want %v among them", newLines, want)
		}
	}
	// Collapsed lines are not read: the separator says which they are.
	for _, l := range append(oldLines, newLines...) {
		if l.text == "line 5" || l.text == "line 50" {
			t.Errorf("%q, collapsed, is read", l.text)
		}
	}
	// Down the view, each on its side.
	for side, boxes := range map[string][]ui.Rect{"old": oldBoxes, "new": newBoxes} {
		for i, b := range boxes {
			if i > 0 && b.Y < boxes[i-1].Y+boxes[i-1].H {
				t.Errorf("the %s side's line %d at %v overlaps the one before, at %v", side, i, b, boxes[i-1])
			}
			if b.Y+b.H <= 0 || b.Y >= 600 || side == "old" && b.X >= 450 || side == "new" && b.X < 450 {
				t.Errorf("the %s side's line %d is at %v", side, i, b)
			}
		}
	}
	if len(oldLines) == 0 || len(newLines) == 0 {
		t.Fatalf("no lines: old %v, new %v", oldLines, newLines)
	}
}

// A unified diff reads its deleted lines, which are not the new text's,
// as deletions with their old numbers, told apart from the new ones ("Old
// line 21" before "Line 21"), before the lines added in their place.
func TestDiffAccessUnifiedLines(t *testing.T) {
	old, nw := accessDiff()
	d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw), Layout: DiffUnified}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 900, 600)
	tt.Frame()
	lines, _ := sideLines(tt, "New text")
	for _, want := range [][]accessLine{
		{{ui.RoleText, "line 19", "Line 20"}, {ui.RoleDeletion, "line 20", "Old line 21"}, {ui.RoleInsertion, "changed 20", "Line 21"}, {ui.RoleText, "line 21", "Line 22"}},
		{{ui.RoleText, "line 30", "Line 31"}, {ui.RoleInsertion, "added after 30", "Line 32"}},
		{{ui.RoleText, "line 39", "Line 41"}, {ui.RoleDeletion, "line 40", "Old line 41"}, {ui.RoleText, "line 41", "Line 42"}},
	} {
		if !hasLines(lines, want) {
			t.Errorf("the diff reads %v, want %v among them", lines, want)
		}
	}
}

// A separator says which lines it collapses, by their numbers in both
// texts where they differ.
func TestDiffAccessSeparators(t *testing.T) {
	old, nw := accessDiff()
	for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
		d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw), Layout: layout}
		tt := newTester(func() { DiffView(d).Style(fillStyle) }, 900, 600)
		tt.Frame()
		for name, want := range map[string]string{
			"17 unmodified lines": "Lines 1 to 17",
			"4 unmodified lines":  "Lines 25 to 28",
			"3 unmodified lines":  "Old lines 35 to 37, new lines 36 to 38",
			"16 unmodified lines": "Lines 45 to 60",
		} {
			a, ok := accessByRole(tt, ui.RoleGroup, name)
			if !ok || a.Description != want {
				t.Errorf("layout %d: the separator %q is described %q (%v), want %q", layout, name, a.Description, ok, want)
			}
		}
	}
}

// A patch's lines are numbered as in its file.
func TestDiffAccessPatchNumbers(t *testing.T) {
	files, err := ParsePatch("--- a/x\n+++ b/x\n@@ -21,4 +21,4 @@ func main\n a\n-b\n+B\n c\n d\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
		d := &DiffState{Layout: layout}
		d.SetPatch(files[0])
		tt := newTester(func() { DiffView(d).Style(fillStyle) }, 900, 400)
		tt.Frame()
		lines, _ := sideLines(tt, "New text")
		want := []accessLine{{ui.RoleText, "a", "Line 21"}, {ui.RoleInsertion, "B", "Line 22"}, {ui.RoleText, "c", "Line 23"}}
		if layout == DiffUnified {
			want = []accessLine{{ui.RoleText, "a", "Line 21"}, {ui.RoleDeletion, "b", "Old line 22"}, {ui.RoleInsertion, "B", "Line 22"}, {ui.RoleText, "c", "Line 23"}}
		}
		if !hasLines(lines, want) {
			t.Errorf("layout %d reads %v, want %v", layout, lines, want)
		}
	}
}

// Deleted lines standing on collapsed lines, as a unified view shows them
// without context lines, are read as deleted.
func TestDiffAccessDeletedOnCollapsedLines(t *testing.T) {
	var a []string
	for i := range 40 {
		a = append(a, fmt.Sprintf("line %d", i))
	}
	b := slices.Delete(slices.Clone(a), 20, 21)
	d := &DiffState{Old: NewBuffer(strings.Join(a, "\n") + "\n"), New: NewBuffer(strings.Join(b, "\n") + "\n"), Layout: DiffUnified, ContextLines: -1}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 400)
	tt.Frame()
	var read []string
	for _, n := range accessAll(tt) {
		if n.Role == ui.RoleDeletion {
			read = append(read, n.Label)
		}
	}
	if !slices.Equal(read, []string{"line 20"}) {
		t.Errorf("deleted lines read: %q, want line 20", read)
	}
}

// Only the lines in view are read, of a file as long as a deleted one,
// and scrolling reads those that come into view, each the same node from
// frame to frame.
func TestDiffAccessLinesInView(t *testing.T) {
	const n = 100000
	var sb strings.Builder
	for i := range n {
		fmt.Fprintf(&sb, "deleted %d\n", i)
	}
	for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
		d := &DiffState{Old: NewBuffer(sb.String()), New: NewBuffer(""), Layout: layout}
		// Compared before a window shows them: a text this long is
		// compared off the main thread there, and reads no line until
		// that ends.
		d.Hunks()
		tt := newTester(func() { DiffView(d).Style(fillStyle) }, 900, 400)
		tt.Frame()
		count := func() (int, string) {
			deleted, first := 0, ""
			for _, a := range accessAll(tt) {
				if a.Role == ui.RoleDeletion {
					if deleted == 0 {
						first = a.Label
					}
					deleted++
				}
			}
			return deleted, first
		}
		got, first := count()
		if got == 0 || got > 40 || first != "deleted 0" {
			t.Errorf("layout %d: %d deleted lines read, from %q, in a view of 20", layout, got, first)
		}
		d.SetScrollY(float64(n / 2 * 20))
		tt.Frame()
		got, first = count()
		var num int
		if _, err := fmt.Sscanf(first, "deleted %d", &num); err != nil || got == 0 || got > 40 || num < n/2-200 || num > n/2+200 {
			t.Errorf("layout %d: scrolled halfway, %d deleted lines read from %q", layout, got, first)
		}
		// The empty new text reads no line.
		if lines, _ := sideLines(tt, "New text"); layout == DiffSplit && len(lines) > 0 {
			t.Errorf("the new side, empty, reads %v", lines)
		}
	}
}

// An editor tells where its lines in view are, by their index in the
// text it gives, by which a range of it is found.
func TestEditorLineBoxes(t *testing.T) {
	var sb strings.Builder
	for i := range 1000 {
		fmt.Fprintf(&sb, "line %d\n", i)
	}
	st := &State{Buffer: NewBuffer(sb.String())}
	tt := newTester(func() { View(st).Style(fillStyle) }, 600, 400)
	tt.Frame()
	st.SetScrollY(100 * float64(st.ed.view.lineHeight))
	tt.Frame()
	var n platform.AccessNode
	n.Bounds = platform.RectF{W: 600, H: 400}
	describeText(&st.ed, &n)
	boxes := n.LineBoxes
	if len(boxes) == 0 || len(boxes) > 30 || boxes[0].Line < 99 || boxes[0].Line > 101 {
		t.Fatalf("scrolled to line 100, the boxes are of %d lines from %v", len(boxes), boxes)
	}
	for i, b := range boxes {
		if i > 0 && (b.Line != boxes[i-1].Line+1 || b.Bounds.Y < boxes[i-1].Bounds.Y+boxes[i-1].Bounds.H-0.5) {
			t.Fatalf("box %d, %+v, does not follow %+v", i, b, boxes[i-1])
		}
	}
	// Line 105's text, by its units, is where its box is.
	start, count, _ := platform.LineUnits(n.Value, 105)
	var want platform.RectF
	for _, b := range boxes {
		if b.Line == 105 {
			want = b.Bounds
		}
	}
	if got := platform.RangeBounds(&n, start+2, count-2); got != want || want.H == 0 {
		t.Errorf("a range of line 105 is at %v, want %v", got, want)
	}
	if got := platform.RangeBounds(&n, 0, 1); got != n.Bounds {
		t.Errorf("line 0, out of view, is at %v, want the editor's bounds", got)
	}
}

// A text too long to be told whole tells its lines from the first in view:
// where they start in it, in the units its client counts in, and the
// selection in them.
func TestAccessLongTextStart(t *testing.T) {
	line := "a line with 😀 in it\n"
	st := &State{Buffer: NewBuffer(strings.Repeat(line, accessFullBytes/len(line)+2000))}
	tt := newTester(func() { View(st).Style(fillStyle) }, 600, 400)
	tt.Frame()
	st.SetScrollY(1000 * float64(st.ed.view.lineHeight))
	tt.Frame()
	ed := &st.ed
	at := ed.view.text.LineStart(ed.anchorLine+2) + strings.Index(line, "in it")
	ed.setSels([]sel{ed.newSel(at, at+len("in it"))}, revealNone)
	var got ui.AccessText
	ed.accessText(&got)
	if got.Start == 0 {
		t.Fatal("scrolled to line 1000, the text told starts the whole")
	}
	r := ui.TextInputRange{Start: got.Start, End: got.Start + ui.UTF16Len(got.Value)}
	if text, _ := ed.TextForRange(r); text != got.Value {
		t.Errorf("the text at unit %d is not the one told", got.Start)
	}
	if s := string([]rune(got.Value)[got.SelStart:got.SelEnd]); s != "in it" {
		t.Errorf("the selection told is %d-%d, %q, want %q", got.SelStart, got.SelEnd, s, "in it")
	}
}

// The text fields of a diff's sides tell where their lines in view are,
// so that a range of a line shows where the line does, the box its node
// has, and a range of lines collapsed where their separator is, rather
// than as the whole side (#1814).
func TestDiffLineBoxes(t *testing.T) {
	old, nw := accessDiff()
	for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
		d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw), Layout: layout}
		tt := newTester(func() { DiffView(d).Style(fillStyle) }, 900, 600)
		tt.Frame()
		sides := []struct {
			name, line, text string
			ed               *editor
		}{{"New text", "Line 21", "changed 20", &d.eds[1]}}
		if layout == DiffSplit {
			sides = append(sides, struct {
				name, line, text string
				ed               *editor
			}{"Old text", "Line 21", "line 20", &d.eds[0]})
		}
		sep, ok := accessByRole(tt, ui.RoleGroup, "17 unmodified lines")
		if !ok {
			t.Fatal("no separator of lines 1 to 17")
		}
		for _, side := range sides {
			field, _ := accessNamed(tt, side.name)
			n := platform.AccessNode{Bounds: field.Bounds}
			describeText(side.ed, &n)
			if len(n.LineBoxes) == 0 || len(n.LineBoxes) > 40 {
				t.Fatalf("layout %d, %s: %d line boxes", layout, side.name, len(n.LineBoxes))
			}
			// Line 21 (index 20), a change, where its node is.
			lines, boxes := sideLines(tt, side.name)
			var want ui.Rect
			for i, l := range lines {
				if l.text == side.text && l.line == side.line {
					want = boxes[i]
				}
			}
			start, count, _ := platform.LineUnits(n.Value, 20)
			got := platform.RangeBounds(&n, start, count)
			if want.H == 0 || float32(got.Y) != want.Y || float32(got.H) != want.H || float32(got.X) != want.X {
				t.Errorf("layout %d, %s: line 21 is at %v, its node at %v", layout, side.name, got, want)
			}
			// Line 6, collapsed, where the separator is.
			start, count, _ = platform.LineUnits(n.Value, 5)
			got = platform.RangeBounds(&n, start, count)
			if got.Y != sep.Bounds.Y || got.H != sep.Bounds.H {
				t.Errorf("layout %d, %s: line 6, collapsed, is at %v, its separator at %v", layout, side.name, got, sep.Bounds)
			}
			if got == n.Bounds {
				t.Errorf("layout %d, %s: line 6 is the whole side", layout, side.name)
			}
		}
	}
}

// An editor that moves without changing size, as the room around it
// grows or its page scrolls, tells where its lines show now: its line
// boxes, a diff's of the lines a separator collapses among them, and a
// diff's line nodes, the deleted lines' too, move with it.
func TestAccessLinesFollowAMovedEditor(t *testing.T) {
	var sb strings.Builder
	for i := range 100 {
		fmt.Fprintf(&sb, "line %d\n", i)
	}
	old, nw := accessDiff()
	st := &State{Buffer: NewBuffer(sb.String())}
	d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw), Layout: DiffUnified}
	pad := ui.NewSignal(float32(0))
	tt := newTester(func() {
		ui.ScrollView().Style(fillStyle).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Align(style.Start), style.PaddingTop(pad), style.PaddingLeft(pad)).Children(func() {
				View(st).Style(style.Width(600), style.Height(200))
				DiffView(d).Style(style.Width(700), style.Height(300))
				ui.Box().Style(style.Width(style.Fill), style.Height(2000))
			})
		})
	}, 900, 800)
	// ui.Tester's frames: this package's Frame refreshes the States, which
	// places the editors again wherever they are.
	tt.Tester.Frame()
	// places returns where the editor's first line box, the diff's first
	// (its separator's) and the diff's lines of its change are from the
	// tops of their text fields, and where those are.
	places := func() (out []string, fields string) {
		field, _ := accessNamed(tt, "Code editor")
		if len(field.LineBoxes) > 0 {
			b := field.LineBoxes[0]
			out = append(out, fmt.Sprintf("line %d at %v, %v", b.Line, b.Bounds.X-field.Bounds.X, b.Bounds.Y-field.Bounds.Y))
		}
		side, _ := accessNamed(tt, "New text")
		if len(side.LineBoxes) > 0 {
			b := side.LineBoxes[0]
			out = append(out, fmt.Sprintf("%d lines from %d at %v, %v", max(b.Count, 1), b.Line, b.Bounds.X-side.Bounds.X, b.Bounds.Y-side.Bounds.Y))
		}
		lines, boxes := sideLines(tt, "New text")
		for i, l := range lines {
			if l.text == "line 20" || l.text == "changed 20" {
				out = append(out, fmt.Sprintf("%s %q at %v, %v", l.line, l.text, float64(boxes[i].X)-side.Bounds.X, float64(boxes[i].Y)-side.Bounds.Y))
			}
		}
		return out, fmt.Sprint(field.Bounds, side.Bounds)
	}
	want, fields := places()
	if len(want) != 4 {
		t.Fatalf("not the lines in view: %q", want)
	}
	for _, move := range []struct {
		name string
		fn   func()
	}{
		{"the room around it grown", func() { pad.Set(150) }},
		{"the page scrolled", func() { tt.Tester.Scroll(ui.Point{X: 450, Y: 10}, 0, 60) }},
	} {
		move.fn()
		tt.Tester.Frame()
		got, moved := places()
		if moved == fields {
			t.Fatalf("%s: the fields are where they were, %s", move.name, fields)
		}
		fields = moved
		if !slices.Equal(got, want) {
			t.Errorf("%s: from their fields' tops, %q, want %q", move.name, got, want)
		}
	}
}

// The lines a fold hides show where the line holding them is.
func TestEditorLineBoxesFolded(t *testing.T) {
	ct := newEditorTest(t, "go", "func a() {\n\tb()\n\tc()\n}\nd\n")
	st := ct.st
	st.Fold(0)
	ct.tt.Frame()
	if got := st.Folded(); len(got) != 1 {
		t.Fatalf("folded %v", got)
	}
	var n platform.AccessNode
	n.Bounds = platform.RectF{W: 600, H: 400}
	describeText(&st.ed, &n)
	first, _, _ := platform.LineUnits(n.Value, 0)
	inside, _, _ := platform.LineUnits(n.Value, 2)
	head, folded := platform.RangeBounds(&n, first, 1), platform.RangeBounds(&n, inside, 1)
	if head == n.Bounds || folded != head {
		t.Errorf("c(), folded, is at %v, the line folding it at %v (%+v)", folded, head, n.LineBoxes)
	}
}

// describeText describes the text of ed on n as the tree does
// (Element.AccessText), its lines' boxes from n's Bounds.
func describeText(ed *editor, n *platform.AccessNode) {
	t := ui.AccessText{Value: n.Value, Placeholder: n.Placeholder}
	ed.accessText(&t)
	n.Value, n.Placeholder, n.SelStart, n.SelEnd = t.Value, t.Placeholder, t.SelStart, t.SelEnd
	n.LineBoxes = nil
	for _, l := range t.Lines {
		b := l.Bounds
		n.LineBoxes = append(n.LineBoxes, platform.AccessLineBox{Line: l.Line, Count: l.Count, Bounds: platform.RectF{
			X: n.Bounds.X + float64(b.X), Y: n.Bounds.Y + float64(b.Y), W: float64(b.W), H: float64(b.H),
		}})
	}
}
