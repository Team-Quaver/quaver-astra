package editor

import (
	"image"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestCodeEditorActiveLineGutter(t *testing.T) {
	white, blue := style.RGB(255, 255, 255), style.RGB(0, 0, 255)
	red := style.RGB(255, 0, 0)
	line := strings.Repeat("x", 150)
	ct := newEditorTest(t, "", "|"+line+"\nnext")
	st := ct.st
	st.SoftWrap, st.NoActiveLine = true, true
	st.Theme = &Theme{Background: white}
	ct.tt.Frame()

	halfRow := int(st.ed.view.lineHeight / 2)
	nextLine := int(st.LineTop(1))
	if st.LineTop(1) <= float64(st.ed.view.lineHeight) {
		t.Fatal("the first line did not wrap")
	}
	wantGutterPixel(t, ct.tt.Image(), 2, halfRow, white)

	st.Theme = &Theme{Background: white, ActiveLineGutter: blue, GutterBorder: red}
	ct.tt.Frame()
	img := ct.tt.Image()
	edge := int(st.GutterWidth())
	wantGutterPixel(t, img, 2, halfRow, blue)
	wantGutterPixel(t, img, 2, nextLine-halfRow, blue)
	wantGutterPixel(t, img, 2, nextLine+halfRow, white)
	wantGutterPixel(t, img, edge+2, halfRow, white)
	wantGutterPixel(t, img, edge-1, halfRow, red)

	st.Select(len(line)+1, len(line)+1)
	ct.tt.Frame()
	img = ct.tt.Image()
	wantGutterPixel(t, img, 2, halfRow, white)
	wantGutterPixel(t, img, 2, nextLine+halfRow, blue)
}

func TestCodeEditorKeepFoldMarkers(t *testing.T) {
	ct := newEditorTest(t, "go", stickySource)
	// The same two headers, first in the text and then pinned above it.
	for _, y := range []float64{0, 2 * float64(ct.st.ed.view.lineHeight)} {
		ct.st.SetScrollY(y)
		ct.tt.Move(5, 200) // Over the gutter, below the foldable lines.
		hover := ct.tt.Image()
		ct.tt.Move(300, 200)
		away := ct.tt.Image()
		if imagesEqual(hover, away) {
			t.Fatalf("scroll %v: hovering the gutter showed no markers", y)
		}
		ct.st.KeepFoldMarkers = true
		ct.tt.Frame()
		if !imagesEqual(hover, ct.tt.Image()) {
			t.Errorf("scroll %v: kept markers differ from those on hover", y)
		}
		ct.st.KeepFoldMarkers = false
		ct.tt.Frame()
		if !imagesEqual(away, ct.tt.Image()) {
			t.Errorf("scroll %v: markers stayed after turning KeepFoldMarkers off", y)
		}
	}
}

func TestCodeEditorGutterBorder(t *testing.T) {
	white, blue, red := style.RGB(255, 255, 255), style.RGB(0, 0, 255), style.RGB(255, 0, 0)

	ct := newEditorTest(t, "", "        x|")
	st := ct.st
	st.TabSize, st.NoActiveLine, st.CursorShape = 4, true, CursorNone
	st.WrapGuides = []int{12}
	theme := Theme{Background: white, IndentGuide: blue, ActiveIndentGuide: blue, WrapGuide: blue}
	st.Theme = &theme
	ct.tt.Frame()
	guide := func(col int) int { return int(math.Round(float64(st.ColumnX(col)))) }
	edge := int(st.GutterWidth()) - 1
	img := ct.tt.Image()
	wantGutterPixel(t, img, edge, 2, white)
	wantGutterPixel(t, img, guide(0), 2, blue)

	withBorder := theme
	withBorder.GutterBorder = red
	st.Theme = &withBorder
	ct.tt.Frame()
	img = ct.tt.Image()
	wantGutterPixel(t, img, edge, 2, red)
	wantGutterPixel(t, img, edge, 398, red)
	wantGutterPixel(t, img, guide(0), 2, white)
	wantGutterPixel(t, img, guide(4), 2, blue)
	wantGutterPixel(t, img, guide(12), 2, blue)

	resized := withBorder
	resized.Background = style.RGB(220, 240, 255)
	st.Theme = &resized
	st.GutterDigits = 5
	ct.tt.Frame()
	img = ct.tt.Image()
	wantGutterPixel(t, img, edge, 398, resized.Background)
	wantGutterPixel(t, img, int(st.GutterWidth())-1, 398, red)

	st.LineNumbers, st.NoFolding = LineNumbersOff, true
	ct.tt.Frame()
	if w := st.GutterWidth(); w != 0 {
		t.Fatalf("hidden gutter width = %v, want 0", w)
	}
	img = ct.tt.Image()
	wantGutterPixel(t, img, 0, 2, resized.Background)
	wantGutterPixel(t, img, guide(0), 2, blue)
}

func TestCodeEditorGutterBorderAtFractionalZoom(t *testing.T) {
	white, red := style.RGB(255, 255, 255), style.RGB(255, 0, 0)
	buf := NewBuffer("x")
	st := &State{
		Buffer: buf, DiffBase: NewBuffer(buf.String()),
		LineNumbers: LineNumbersOff, NoFolding: true,
		Theme: &Theme{Background: white, GutterBorder: red},
	}
	tt := newTester(func() {
		View(st).Style(fillStyle, style.PaddingLeft(65))
	}, 600, 400)
	tt.SetZoom(0.9)
	// The 10-DIP gutter starts at x=65, so its right edge snaps to pixel 68.
	img := tt.Image()
	wantGutterPixel(t, img, 66, 30, white)
	wantGutterPixel(t, img, 67, 30, red)
	wantGutterPixel(t, img, 68, 30, white)
}

func TestDiffViewerGutterBorderKeepsChangeMarks(t *testing.T) {
	white, green, red := style.RGB(255, 255, 255), style.RGB(0, 255, 0), style.RGB(255, 0, 0)
	d := &DiffState{
		Old: NewBuffer("first\n"), New: NewBuffer("first\nadded\n"), Layout: DiffUnified,
		NoLineNumbers: true, NoBackground: true,
		Theme: &Theme{Background: white, Added: green, GutterBorder: red},
	}
	tt := newTester(func() {
		ui.Box().Style(fillStyle, style.PaddingLeft(2)).Children(func() {
			DiffView(d).Style(fillStyle)
		})
	}, 600, 400)
	tt.SetZoom(0.25)

	// The 6-DIP gutter starts at x=2. At quarter scale the change mark
	// and separator share its only device pixel.
	img := tt.Image()
	wantGutterPixel(t, img, 1, int(d.LineTop(DiffNew, 1)*0.25)+1, green)
	wantGutterPixel(t, img, 1, 30, red)
}

func TestDiffViewerGutterBorderAcrossBlocks(t *testing.T) {
	red := style.RGB(255, 0, 0)
	check := func(t *testing.T, d *DiffState, side DiffSide, rows float32) {
		t.Helper()
		d.Theme = &Theme{GutterBorder: red}
		tt := newTester(func() { DiffView(d).Style(fillStyle) }, 600, 400)
		ed := &d.eds[DiffNew]
		x := int(ed.content.Bounds().X+ed.gutterW) - 1
		y := int(d.LineTop(side, 1) + float64(rows*ed.view.lineHeight))
		wantGutterPixel(t, tt.Image(), x, y, red)
	}

	t.Run("unified deletion", func(t *testing.T) {
		check(t, &DiffState{
			Old: NewBuffer("before\nremoved\nafter\n"), New: NewBuffer("before\nafter\n"),
			Layout: DiffUnified,
		}, DiffOld, 0.5)
	})
	t.Run("connector annotation", func(t *testing.T) {
		check(t, &DiffState{
			Old: NewBuffer("first\nold\nlast\n"), New: NewBuffer("first\nnew\nlast\n"),
			Connectors:       true,
			Annotations:      []DiffAnnotation{{Side: DiffNew, Line: 1, Height: 40}},
			RenderAnnotation: func(DiffAnnotation) { ui.Text("note") },
		}, DiffNew, 1.5)
	})
}

func TestCodeEditorGutterBorderLeavesScrolledTextVisible(t *testing.T) {
	white, blue, red := style.RGB(255, 255, 255), style.RGB(0, 0, 255), style.RGB(255, 0, 0)
	green := style.RGB(0, 255, 0)
	line := strings.Repeat("M", 150)
	ct := newEditorTest(t, "", line+"\n|"+line)
	st := ct.st
	st.NoActiveLine = true
	st.Theme = &Theme{Background: white, Text: green, Cursor: blue, GutterBorder: red}
	st.TextBackgrounds = []TextBackground{{Start: 0, End: len(line), Color: green}}
	edge := st.GutterWidth()
	pad := st.TextX() - edge

	// The first row has text at the edge, the second has the caret there.
	st.SetScrollX(pad)
	ct.tt.Frame()
	img := ct.tt.Image()
	mid := int(st.ed.view.lineHeight / 2)
	caretY := int(st.LineTop(1)) + mid
	wantGutterPixel(t, img, int(edge), mid, green)
	wantGutterPixel(t, img, int(edge), caretY, blue)
	wantGutterPixel(t, img, int(edge)-1, caretY, red)
}

func wantGutterPixel(t *testing.T, img *image.RGBA, x, y int, want style.Color) {
	t.Helper()
	if got := img.RGBAAt(x, y); got.R != want.R || got.G != want.G || got.B != want.B {
		t.Errorf("pixel at (%d, %d) = %v, want (%d, %d, %d)", x, y, got, want.R, want.G, want.B)
	}
}

// The wedge of lines deleted after the last line sits at its bottom
// edge, with or without a final newline, apart from that of lines
// deleted above it.
func TestCodeEditorDeletedWedgeAtEnd(t *testing.T) {
	red := style.RGB(255, 0, 0)
	for _, c := range []struct {
		base, text string
		line       int
		bottom     bool
	}{
		{"a\nb\nc\n", "a\nb\n", 2, false},
		{"a\nb\nc", "a\nb", 1, true},
		{"a\nb\nc\nd", "a\nb", 1, true},
		{"a\nx\nb", "a\nb", 1, false},
	} {
		st := &State{Buffer: NewBuffer(c.text), DiffBase: NewBuffer(c.base), Theme: &Theme{Deleted: red}}
		tt := newViewTest(st, 400, 200)
		img := tt.Image()
		top, bottom := -1, -1
		for y := range img.Bounds().Dy() {
			for x := range int(st.GutterWidth()) {
				if p := img.RGBAAt(x, y); p.R > 200 && p.G < 80 && p.B < 80 {
					if top < 0 {
						top = y
					}
					bottom = y
				}
			}
		}
		lt, lb := st.LineTop(c.line), st.LineTop(c.line)+float64(st.ed.view.lineHeight)
		want, edge := lt, "top"
		if c.bottom {
			want, edge = lb, "bottom"
		}
		if top < 0 || math.Abs(float64(top)-want) > 4 || math.Abs(float64(bottom+1)-want) > 4 {
			t.Errorf("%q to %q: wedge in rows %d to %d, want at the %s edge of line %d (y %v)", c.base, c.text, top, bottom, edge, c.line, want)
		}
	}

	// Deletions both above and after the last line without a final newline
	// draw a wedge at each edge of that line.
	for _, c := range []struct {
		base, text string
		line       int
	}{
		{"a\nx\nb\nc", "a\nb", 1},
		{"x\na\nc", "a", 0},
	} {
		st := &State{Buffer: NewBuffer(c.text), DiffBase: NewBuffer(c.base), Theme: &Theme{Deleted: red}}
		tt := newViewTest(st, 400, 200)
		img := tt.Image()
		hasRed := func(y0, y1 int) bool {
			for y := max(y0, 0); y < min(y1, img.Bounds().Dy()); y++ {
				for x := range int(st.GutterWidth()) {
					if p := img.RGBAAt(x, y); p.R > 200 && p.G < 80 && p.B < 80 {
						return true
					}
				}
			}
			return false
		}
		lt := int(math.Round(st.LineTop(c.line)))
		lb := int(math.Round(st.LineTop(c.line) + float64(st.ed.view.lineHeight)))
		if !hasRed(lt, lt+4) || !hasRed(lb-4, lb) || hasRed(lt+5, lb-5) {
			t.Errorf("%q to %q: want wedges at both edges of line %d (y %d and %d)", c.base, c.text, c.line, lt, lb)
		}
	}

	// A wrapped last line puts its trailing deletion wedge at the bottom of
	// its last wrapped row.
	long := strings.Repeat("b", 120)
	st := &State{Buffer: NewBuffer("a\n" + long), DiffBase: NewBuffer("a\n" + long + "\nc"), SoftWrap: true, Theme: &Theme{Deleted: red}}
	tt := newViewTest(st, 400, 200)
	img := tt.Image()
	g := st.ed.view.heights.geometry(1)
	if g.below-g.rows <= float64(st.ed.view.lineHeight) {
		t.Fatal("the last line did not wrap")
	}
	top, bottom := -1, -1
	for y := range img.Bounds().Dy() {
		for x := range int(st.GutterWidth()) {
			if p := img.RGBAAt(x, y); p.R > 200 && p.G < 80 && p.B < 80 {
				if top < 0 {
					top = y
				}
				bottom = y
			}
		}
	}
	if top < 0 || math.Abs(float64(top)-g.below) > 4 || math.Abs(float64(bottom+1)-g.below) > 4 {
		t.Errorf("wrapped last line: wedge in rows %d to %d, want at bottom y %v", top, bottom, g.below)
	}
}
