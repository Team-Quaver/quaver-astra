package editor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestTextAlignPlacesRowsInTheRoom(t *testing.T) {
	short := "Centered title   "
	long := strings.Repeat("words that wrap ", 30)
	doc := short + "\n" + long + "\n\n" + strings.Repeat("x", 400)
	text := strings.TrimRight(short, " ")
	empty := len(short) + 1 + len(long) + 1
	var st *State
	mount := func(a style.Alignment, wrap bool) (*editor, func(int) float32) {
		st = &State{Buffer: NewBuffer(doc), TextAlign: a, SoftWrap: wrap}
		tt := newTester(func() { View(st).Style(fillStyle) }, 600, 400)
		tt.Frame()
		return &st.ed, func(off int) float32 {
			t.Helper()
			r, ok := st.ed.caretRect(off)
			if !ok {
				t.Fatalf("no caret at %d", off)
			}
			return r.X
		}
	}

	if _, x := mount(style.Start, true); x(0) != 0 || x(empty) != 0 {
		t.Errorf("Start: the lines start at %v and %v", x(0), x(empty))
	}

	ed, x := mount(style.Center, true)
	room := ed.textWidth()
	left, right := x(0), x(len(text))
	if left <= 0 || abs32(left-(room-right)) > 1 {
		t.Errorf("Center: the text is at %v to %v in %v, the spaces after it counted", left, right, room)
	}
	if off := ed.offsetAt(x(4)+1, ed.rowTop(0)+1); off != 4 {
		t.Errorf("Center: a click on the caret at 4 gives %d", off)
	}
	if r, ok := st.Rect(0); !ok {
		t.Error("Center: no rectangle of the first character")
	} else if off, over := st.OffsetAt(ui.Point{X: r.X - 40, Y: r.Y + r.H/2}); over {
		t.Errorf("Center: the blank before the text is over the text, at %d", off)
	}
	if got := x(empty); abs32(got-room/2) > 1 {
		t.Errorf("Center: the caret of an empty line is at %v, not in the middle of %v", got, room/2)
	}

	ed, x = mount(style.End, true)
	if got := x(len(text)); abs32(got-room) > 1 {
		t.Errorf("End: the text ends at %v, not at %v", got, room)
	}
	l := ed.view.line(1)
	if len(l.rows) < 2 {
		t.Fatalf("the long line does not wrap in %v", room)
	}
	for i, r := range l.rows[:len(l.rows)-1] {
		if end := r.indent + r.width - ed.view.runsWidth(l.disp, l.faces, r.to-1, r.to); abs32(end-room) > 1 {
			t.Errorf("End: row %d of the wrapped line ends at %v, not at %v", i, end, room)
		}
	}

	ed, x = mount(style.SpaceBetween, true)
	at := len(short) + 1
	l = ed.view.line(1)
	for i, r := range l.rows {
		start, end := x(at+r.from), x(at+len(strings.TrimRight(long[:r.to], " ")))
		if i == len(l.rows)-1 {
			if r.gap != 0 || start != 0 || end >= room-1 {
				t.Errorf("Justify: the last row is at %v to %v, not at the start", start, end)
			}
			continue
		}
		if start != r.indent || abs32(end-room) > 1 {
			t.Errorf("Justify: row %d is at %v to %v, not from %v to %v", i, start, end, r.indent, room)
		}
	}
	that := at + strings.Index(long, "that")
	if off := ed.offsetAt(x(that)+1, ed.rowTop(1)+1); off != that || x(that) <= x(that-1) {
		t.Errorf("Justify: a click on the caret at %d gives %d", that, off)
	}
	if x(0) != 0 || x(empty) != 0 {
		t.Errorf("Justify: lines of one row start at %v and %v", x(0), x(empty))
	}

	if _, x := mount(style.End, false); x(empty+1) != 0 || abs32(x(len(text))-room) > 1 {
		t.Errorf("End without wrap: the line wider than the room starts at %v, the short one ends at %v", x(empty+1), x(len(text)))
	}
}

func TestTextAlignEndWithoutWrapKeepsShortLinesInView(t *testing.T) {
	st := &State{Buffer: NewBuffer("Title \nA short line"), TextAlign: style.End}
	tt := newTester(func() { View(st).Style(fillStyle) }, 600, 400)
	tt.Frame()
	st.Select(5, 5)
	tt.Frame()
	if st.ed.scrollX != 0 {
		t.Errorf("the caret at the end of a short line scrolls the view to %v", st.ed.scrollX)
	}
	if _, h := st.ed.scrollbars(); h {
		t.Errorf("lines that fit show a horizontal scroll bar: %v wide in %v", st.ed.contentWidth(), st.ed.hTrack())
	}

	spaces := "Title" + strings.Repeat(" ", 100)
	st = &State{Buffer: NewBuffer(spaces), TextAlign: style.End}
	tt = newTester(func() { View(st).Style(fillStyle) }, 600, 400)
	tt.Frame()
	st.Select(len(spaces), len(spaces))
	tt.Frame()
	if r, ok := st.ed.caretRect(len(spaces)); !ok || r.X-st.ed.scrollX > st.ed.r.W-st.ed.textX {
		t.Errorf("the caret after 100 spaces is out of view: at %v, scrolled %v", r.X, st.ed.scrollX)
	}
}

func TestTextAlignSpaceBetweenLeavesRightToLeftRows(t *testing.T) {
	st := &State{Buffer: NewBuffer(strings.Repeat("abc אבג def ", 40)), TextAlign: style.SpaceBetween, SoftWrap: true}
	tt := newTester(func() { View(st).Style(fillStyle) }, 600, 400)
	tt.Frame()
	l := st.ed.view.line(0)
	if len(l.rows) < 2 {
		t.Fatalf("the line does not wrap: %d rows", len(l.rows))
	}
	for i, r := range l.rows {
		if r.gap != 0 {
			t.Errorf("row %d, with right-to-left text, is justified by %v", i, r.gap)
		}
	}
}

func TestOffsetAtCountsTheHangingIndentOfStartRows(t *testing.T) {
	st := &State{Buffer: NewBuffer("    " + strings.Repeat("indented words that wrap ", 30)), SoftWrap: true}
	tt := newTester(func() { View(st).Style(fillStyle) }, 600, 400)
	tt.Frame()
	l := st.ed.view.line(0)
	if len(l.rows) < 2 || l.rows[1].indent < st.ed.view.charWidth*2 {
		t.Fatalf("the line has no hanging indent: %d rows", len(l.rows))
	}
	r, ok := st.Rect(l.fromDisp(l.rows[1].from))
	if !ok {
		t.Fatal("no rectangle of the second row")
	}
	if off, over := st.OffsetAt(ui.Point{X: r.X - l.rows[1].indent/2, Y: r.Y + r.H/2}); !over {
		t.Errorf("the hanging indent of a wrapped row is not over the text, at %d", off)
	}
}

func abs32(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}
