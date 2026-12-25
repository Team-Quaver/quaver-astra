package editor

import (
	"bytes"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

func TestMarkColumnIsReservedAndSharedWithIcons(t *testing.T) {
	ct := newEditorTest(t, "", "first\nsecond\nthird\n")
	ct.tt.Frame()
	ed := &ct.st.ed
	plain := ed.gutterW
	ct.st.GutterMarkColumn = true
	ct.tt.Frame()
	reserved := ed.gutterW
	if reserved <= plain {
		t.Fatalf("the mark column took no room: %v then %v", plain, reserved)
	}
	// The first icon takes the room kept for it.
	ct.st.GutterMarks = []GutterMark{{Line: 1, Color: style.RGB(200, 40, 40), Icon: GutterError}}
	ct.tt.Frame()
	if ed.gutterW != reserved {
		t.Fatalf("the first icon moved the text: the gutter is %v, was %v", ed.gutterW, reserved)
	}
	// A bookmark beside it grows the column a little, for the dot it
	// becomes there.
	ct.st.GutterMarks = append(ct.st.GutterMarks, GutterMark{Line: 2, Color: style.RGB(0, 120, 255), Icon: GutterBookmark})
	ct.tt.Frame()
	if shared := ed.gutterW; shared <= reserved || shared-reserved > ed.view.lineHeight {
		t.Fatalf("the shared column is %v wide from %v, more than a line's height more", shared, reserved)
	}
}

func TestClickInTheMarkColumnCallsBackAndHintShows(t *testing.T) {
	ct := newEditorTest(t, "", "first\nsecond\nthird\n")
	var clicked, gutter []int
	ct.st.GutterMarkHint = GutterMark{Color: style.RGBA(0, 120, 255, 0.35), Icon: GutterBookmark, Tooltip: "Add bookmark"}
	ct.st.OnGutterMarkClick = func(line int) { clicked = append(clicked, line) }
	ct.st.OnGutterClick = func(line int) { gutter = append(gutter, line) }
	ct.tt.Frame()
	ed := &ct.st.ed
	y := ed.view.lineHeight * 1.5
	// From the text to the gutter on the same line, the hint shows.
	ct.tt.Move(ed.gutterW+30, y)
	ct.tt.Frame()
	away := bytes.Clone(ct.tt.Image().Pix)
	ct.tt.Move(6, y)
	ct.tt.Frame()
	if !ed.markHintLine(1) || ed.markHintLine(0) {
		t.Fatal("the hint should show on the hovered line only")
	}
	if bytes.Equal(ct.tt.Image().Pix, away) {
		t.Fatal("the hint was not painted as the pointer came to the gutter")
	}
	ct.tt.Advance(time.Second)
	if !slices.Contains(ct.tt.Texts(), "Add bookmark") {
		t.Errorf("the hint's tooltip did not show: %q", ct.tt.Texts())
	}
	ct.tt.ClickAt(6, y)
	if !slices.Equal(clicked, []int{1}) || len(gutter) != 0 {
		t.Fatalf("clicks in the mark column = %v, in the gutter %v; want [1] and none", clicked, gutter)
	}
	// The rest of the gutter keeps OnGutterClick.
	ct.tt.ClickAt(ed.gutterW-4, y)
	if !slices.Equal(gutter, []int{1}) || len(clicked) != 1 {
		t.Fatalf("a click past the mark column: marks %v, gutter %v", clicked, gutter)
	}
	// With a mark there the hint goes.
	ct.st.GutterMarks = []GutterMark{{Line: 1, Color: style.RGB(0, 120, 255), Icon: GutterBookmark}}
	ct.tt.Frame()
	if ed.markHintLine(1) {
		t.Fatal("the hint showed over an existing bookmark")
	}
}

// A hint with no tooltip paints as the pointer comes to the gutter too.
func TestMarkHintWithoutTooltipPaints(t *testing.T) {
	ct := newEditorTest(t, "", "first\nsecond\nthird\n")
	ct.st.GutterMarkHint = GutterMark{Color: style.RGBA(0, 120, 255, 0.35)}
	ct.tt.Frame()
	ed := &ct.st.ed
	y := ed.view.lineHeight * 1.5
	ct.tt.Move(ed.gutterW+30, y)
	ct.tt.Frame()
	away := bytes.Clone(ct.tt.Image().Pix)
	ct.tt.Move(6, y)
	ct.tt.Frame()
	if bytes.Equal(ct.tt.Image().Pix, away) {
		t.Fatal("the hint was not painted as the pointer came to the gutter")
	}
	ct.tt.Move(ed.gutterW+30, y)
	ct.tt.Frame()
	if !bytes.Equal(ct.tt.Image().Pix, away) {
		t.Fatal("the hint stayed as the pointer left the gutter")
	}
}

func TestBookmarkBesideAnIconIsADotWithItsOwnTooltip(t *testing.T) {
	ct := newEditorTest(t, "", "first\nsecond\nthird\n")
	ct.st.GutterMarks = []GutterMark{
		{Line: 1, Color: style.RGB(200, 40, 40), Icon: GutterError, Tooltip: "an error"},
		{Line: 1, Color: style.RGB(0, 120, 255), Icon: GutterBookmark, Tooltip: "a bookmark"},
	}
	ct.tt.Frame()
	ed := &ct.st.ed
	if !ed.lineHasIconAndBookmark(1) || ed.lineHasIconAndBookmark(0) {
		t.Fatal("line 1 has both an icon and a bookmark")
	}
	tips := func() (error, bookmark bool) {
		texts := ct.tt.Texts()
		return slices.Contains(texts, "an error"), slices.Contains(texts, "a bookmark")
	}
	y := ed.view.lineHeight * 1.5
	from, size := ed.bookmarkDotZone()
	ct.tt.Move(3+from+size/2, y)
	ct.tt.Advance(time.Second)
	if e, b := tips(); e || !b {
		t.Fatalf("over the dot: the error's tip %v, the bookmark's %v", e, b)
	}
	ct.tt.Move(ed.gutterW+40, y)
	ct.tt.Advance(time.Second)
	ct.tt.Move(6, y)
	ct.tt.Advance(time.Second)
	if e, b := tips(); !e || b {
		t.Fatalf("over the icon: the error's tip %v, the bookmark's %v", e, b)
	}
}
