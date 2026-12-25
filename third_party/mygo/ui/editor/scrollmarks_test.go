package editor

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestDiffScrollbarChangeMarks(t *testing.T) {
	old := make([]string, 90)
	for i := range old {
		old[i] = fmt.Sprintf("line %d", i)
	}
	newLines := slices.Clone(old)
	newLines[40] = "replacement"
	newLines = slices.Delete(newLines, 60, 61)
	newLines = slices.Insert(newLines, 12, "addition")
	for _, tc := range []struct {
		name       string
		layout     DiffLayout
		connectors bool
	}{
		{"split", DiffSplit, false},
		{"split-connectors", DiffSplit, true},
		{"unified", DiffUnified, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := &DiffState{
				Old: NewBuffer(strings.Join(old, "\n")), New: NewBuffer(strings.Join(newLines, "\n")),
				Layout: tc.layout, Connectors: tc.connectors, ExpandUnchanged: true,
			}
			tt := newScrollMarkTester(t, func() { DiffView(d).Style(fillStyle) })
			ed := &d.eds[1]
			theme := ed.theme
			for _, m := range []struct {
				side DiffSide
				line int
				want style.Color
			}{
				{DiffNew, 12, theme.Added},
				{DiffOld, 40, theme.Modified},
				{DiffNew, 41, theme.Modified},
				{DiffOld, 60, theme.Deleted},
			} {
				checkScrollMark(t, tt, ed, d.LineTop(m.side, m.line), 1, m.want)
			}
			// The track still controls the shared scroll position in split mode.
			x, y := ed.r.X+ed.r.W-1, float32(125)
			tt.PressButton(ui.Point{X: x, Y: y}, 0, 1)
			tt.MoveTo(ui.Point{X: x, Y: y + 30})
			tt.ReleaseButton(ui.Point{X: x, Y: y + 30}, 0)
			tt.Frame()
			if d.ScrollY() <= 0 || tc.layout == DiffSplit && d.ScrollY() != d.eds[0].scrollY {
				t.Errorf("dragging the overview scrolled old/new to %v/%v", d.eds[0].scrollY, d.ScrollY())
			}
			assertNoUntracked(t, tt)
		})
	}
}

func TestDiffScrollbarDeletedFile(t *testing.T) {
	lines := strings.Repeat("-removed\n", 20)
	files, err := ParsePatch("diff --git a/x b/x\ndeleted file mode 100644\n--- a/x\n+++ /dev/null\n@@ -1,20 +0,0 @@\n" + lines)
	if err != nil {
		t.Fatal(err)
	}
	comment := style.RGB(90, 30, 215)
	for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
		t.Run(fmt.Sprint(layout), func(t *testing.T) {
			d := &DiffState{Layout: layout, ScrollMarks: []DiffScrollMark{{Side: DiffOld, Start: 15, End: 16, Color: comment}}}
			d.SetPatch(files[0])
			tt := newScrollMarkTester(t, func() { DiffView(d).Style(fillStyle) })
			ed := &d.eds[1]
			checkScrollMark(t, tt, ed, d.LineTop(DiffOld, 0), 1, ed.theme.Deleted)
			checkScrollMark(t, tt, ed, d.LineTop(DiffOld, 15), ed.barWidth()-1, comment)
			// The first mark starts below the patch's header.
			checkScrollMark(t, tt, ed, 0, 1, ed.theme.Background)
			assertNoUntracked(t, tt)
		})
	}
}

func TestDiffScrollbarConnectorsShortNewSide(t *testing.T) {
	comment := style.RGB(90, 30, 215)
	var oldLines []string
	for i := range 60 {
		oldLines = append(oldLines, fmt.Sprintf("old %d", i))
	}
	d := &DiffState{
		Old: NewBuffer(strings.Join(oldLines, "\n")), New: NewBuffer("old 0\nold 1\n"),
		Layout: DiffSplit, Connectors: true, ExpandUnchanged: true,
		ScrollMarks: []DiffScrollMark{{Side: DiffOld, Start: 45, End: 46, Color: comment}},
	}
	tt := newScrollMarkTester(t, func() { DiffView(d).Style(fillStyle) })
	ed := &d.eds[1]
	checkScrollMark(t, tt, ed, d.LineTop(DiffOld, 45), 1, ed.theme.Deleted)
	checkScrollMark(t, tt, ed, d.LineTop(DiffOld, 45), ed.barWidth()-1, comment)
	assertNoUntracked(t, tt)
}

func TestDiffScrollbarMarkFollowsLayout(t *testing.T) {
	comment := style.RGB(90, 30, 215)
	head, tail := strings.Repeat("before\n", 20), strings.Repeat("after\n", 50)
	d := &DiffState{
		Old: NewBuffer(head + "old\n" + tail), New: NewBuffer(head + "new\n" + tail),
		ScrollMarks:   []DiffScrollMark{{Side: DiffOld, Start: 40, End: 41, Color: comment}},
		Annotations:   []DiffAnnotation{{Side: DiffNew, Line: 20, Height: 150}},
		ScrollPastEnd: true,
	}
	layout := ui.NewSignal(DiffSplit)
	tt := newScrollMarkTester(t, func() {
		ui.Column().Style(fillStyle).Children(func() {
			ui.Dynamic(func() {
				d.Layout = layout.Get()
				DiffView(d).Style(style.Grow(1), style.Width(style.Fill))
			})
		})
	})
	ed := &d.eds[1]
	check := func() {
		t.Helper()
		checkScrollMark(t, tt, ed, d.LineTop(DiffOld, 40), ed.barWidth()-1, comment)
	}
	check()
	d.ExpandAll()
	tt.Frame()
	check()
	layout.Set(DiffUnified)
	tt.Frame()
	tt.Frame()
	check()
	d.FitContent = true
	d.Refresh()
	tt.Frame()
	assertNoScrollMark(t, tt, comment)
	assertNoUntracked(t, tt)
}

func TestDiffScrollbarMarkSpansWrappedDeletion(t *testing.T) {
	comment := style.RGB(90, 30, 215)
	tail := strings.Repeat("kept\n", 20)
	d := &DiffState{
		Old: NewBuffer(strings.Repeat("deleted words ", 20) + "\n" + tail), New: NewBuffer(tail),
		Layout: DiffUnified, Wrap: true, ExpandUnchanged: true,
		ScrollMarks: []DiffScrollMark{{Side: DiffOld, Start: 0, End: 1, Color: comment}},
	}
	tt := newScrollMarkTester(t, func() { DiffView(d).Style(fillStyle) })
	ed := &d.eds[1]
	wrapped := d.LineTop(DiffOld, 1)
	tt.Resize(340, 160)
	tt.Frame()
	if narrow := d.LineTop(DiffOld, 1); narrow <= wrapped {
		t.Fatalf("narrowing the view changed wrapped height from %v to %v", wrapped, narrow)
	}
	checkScrollMark(t, tt, ed, wrapped, ed.barWidth()-1, comment)
	assertNoUntracked(t, tt)
}

func TestDiffScrollbarUpdatesOnOldEdit(t *testing.T) {
	lines := make([]string, 60)
	for i := range lines {
		lines[i] = fmt.Sprintf("same %d", i)
	}
	text := strings.Join(lines, "\n") + "\n"
	d := &DiffState{
		Old: NewBuffer(text), New: NewBuffer(text),
		Layout: DiffSplit, ExpandUnchanged: true,
	}
	tt := newScrollMarkTester(t, func() { DiffView(d).Style(fillStyle) })
	ed := &d.eds[1]
	checkScrollMark(t, tt, ed, d.LineTop(DiffOld, 25), 1, ed.theme.Background)
	// Replacing one line in place on Old keeps block layout unchanged; the
	// shared scrollbar still updates with the modified mark.
	start := d.Old.Offset(Pos{Line: 25})
	end := d.Old.Offset(Pos{Line: 26})
	d.Old.Edit(Edit{Start: start, End: end, Text: "edited 25\n"})
	tt.Frame()
	tt.Frame()
	checkScrollMark(t, tt, ed, d.LineTop(DiffOld, 25), 1, ed.theme.Modified)
	assertNoUntracked(t, tt)
}

func TestCodeEditorAppScrollMarks(t *testing.T) {
	bookmark := style.RGB(90, 30, 215)
	st := &State{
		Buffer: NewBuffer(strings.Repeat("line\n", 80)),
		ScrollMarks: []ScrollMark{
			{Start: 30, End: 31, Color: bookmark},
			{Start: 50, End: 49, Color: bookmark},
			{Start: 100, End: 102, Color: bookmark},
		},
	}
	tt := newScrollMarkTester(t, func() { View(st).Style(fillStyle) })
	ed := &st.ed
	inset := ed.barWidth() - 1
	checkScrollMark(t, tt, ed, st.LineTop(30), inset, bookmark)
	checkScrollMark(t, tt, ed, st.LineTop(49), inset, ed.theme.Background)

	start := ed.view.text.LineStart(30)
	st.SetDiagnostics(st.Buffer.Version(), []Diagnostic{{Start: start, End: start + 1, Severity: SeverityError}})
	tt.Frame()
	checkScrollMark(t, tt, ed, st.LineTop(30), inset, ed.theme.SeverityColor(SeverityError))

	// Replacing a diagnostic in place (same count) still repaints the scrollbar.
	st.SetDiagnostics(st.Buffer.Version(), []Diagnostic{{Start: start, End: start + 1, Severity: SeverityWarning}})
	tt.Frame()
	checkScrollMark(t, tt, ed, st.LineTop(30), inset, ed.theme.SeverityColor(SeverityWarning))
	st.SetDiagnostics(st.Buffer.Version(), nil)
	tt.Frame()
	checkScrollMark(t, tt, ed, st.LineTop(30), inset, bookmark)

	// Updating ScrollMarks repaints the overlay without remaking or repainting rows.
	before := tt.Stats()
	st.ScrollMarks = []ScrollMark{{Start: -5, End: 1, Color: bookmark}}
	st.Refresh()
	tt.Frame()
	after := tt.Stats()
	if after.Made != before.Made {
		t.Errorf("updating ScrollMarks made %d nodes, want 0", after.Made-before.Made)
	}
	if painted := after.Painted - before.Painted; painted > 5 {
		t.Errorf("updating ScrollMarks painted %d nodes, want overlay only", painted)
	}
	checkScrollMark(t, tt, ed, 0, inset, bookmark)
	checkScrollMark(t, tt, ed, st.LineTop(30), inset, ed.theme.Background)

	// Adaptive LightDark colors resolve with the window theme.
	lightMark, darkMark := style.RGB(90, 30, 215), style.RGB(215, 140, 30)
	st.ScrollMarks = []ScrollMark{{Start: 30, End: 31, Color: style.LightDark(lightMark, darkMark)}}
	st.Refresh()
	tt.Frame()
	checkScrollMark(t, tt, ed, st.LineTop(30), inset, lightMark)
	tt.SetDark(true)
	tt.Frame()
	checkScrollMark(t, tt, ed, st.LineTop(30), inset, darkMark)
	tt.SetDark(false)
	tt.Frame()

	st.NoScrollbars = true
	st.Refresh()
	tt.Frame()
	assertNoScrollMark(t, tt, lightMark)
	assertNoUntracked(t, tt)
}

func TestCodeEditorAppScrollMarkInsideFold(t *testing.T) {
	bookmark := style.RGB(90, 30, 215)
	var b strings.Builder
	for i := range 20 {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	b.WriteString("func folded() {\n")
	for i := range 10 {
		fmt.Fprintf(&b, "\tbody %d\n", i)
	}
	b.WriteString("}\n")
	for i := range 50 {
		fmt.Fprintf(&b, "tail %d\n", i)
	}
	st := &State{
		Buffer:      NewBuffer(b.String()),
		ScrollMarks: []ScrollMark{{Start: 24, End: 26, Color: bookmark}},
	}
	tt := newScrollMarkTester(t, func() { View(st).Style(fillStyle) })
	ed := &st.ed
	st.Fold(20)
	tt.Frame()
	checkScrollMark(t, tt, ed, st.LineTop(24), ed.barWidth()-1, bookmark)
	assertNoUntracked(t, tt)
}

func newScrollMarkTester(t *testing.T, view func()) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(view, 700, 160)
	t.Cleanup(tt.Close)
	tt.SetScale(1)
	tt.Frame()
	tt.Frame()
	return tt
}

func assertNoUntracked(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func checkScrollMark(t *testing.T, tt *ui.Tester, ed *editor, top float64, inset float32, want style.Color) {
	t.Helper()
	bar := ed.barIn(ed.r, false)
	x := int(bar.Box.X + bar.Box.W - bar.Style.TrackWidth + inset)
	y := int(bar.Box.Y+float32(top)/bar.Content*bar.Box.H) + 1
	got := tt.Image().RGBAAt(x, y)
	if want := (color.RGBA{R: want.R, G: want.G, B: want.B, A: want.A}); got != want {
		t.Errorf("mark at (%d, %d) = %v, want %v", x, y, got, want)
	}
}

func assertNoScrollMark(t *testing.T, tt *ui.Tester, unwanted style.Color) {
	t.Helper()
	img := tt.Image()
	pixel := color.RGBA{R: unwanted.R, G: unwanted.G, B: unwanted.B, A: unwanted.A}
	for y := range img.Bounds().Dy() {
		if img.RGBAAt(img.Bounds().Max.X-1, y) == pixel {
			t.Fatalf("a mark is still painted at y %d", y)
		}
	}
}
