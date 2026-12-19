package ui

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// TestTextAreaScrollToBeforeLayout checks that Element.ScrollTo scrolls a
// text area's text, asked before its first layout too, keeping the
// selection, and lays out only the lines that come into view.
func TestTextAreaScrollToBeforeLayout(t *testing.T) {
	buf := NewTextBuffer(strings.Repeat("a line of text with words that may wrap\n", 5000))
	var area *TextAreaElement
	var lines Reader[TextLines]
	tt := NewTester(func() {
		area = TextAreaBuffer(buf).SetTextSelection(1, 3)
		area.Style(style.Width(260), style.Height(160))
		area.ScrollTo(0, 45000)
		lines = area.TrackLines()
	}, 320, 200)
	l := lines.Get()
	if l.ScrollY < 44900 || l.ScrollY > 45100 {
		t.Fatalf("first paint reported ScrollY = %v, want near 45000", l.ScrollY)
	}
	if start, end := area.TextSelection(); start != 1 || end != 3 {
		t.Fatalf("ScrollTo changed the selection to [%d, %d)", start, end)
	}
	if shaped := tt.Stats().Shaped; shaped > 30 {
		t.Fatalf("ScrollTo shaped %d paragraphs, want only those in and near the view", shaped)
	}

	// Each later jump lays out only the lines that come into view.
	before := tt.Stats()
	area.ScrollTo(0, 9000)
	tt.Frame()
	if y := lines.Get().ScrollY; y < 8900 || y > 9100 {
		t.Fatalf("later ScrollTo reported ScrollY = %v, want near 9000", y)
	}
	if d := diff(tt.Stats(), before); d.Shaped > 30 || d.Measured != 0 || d.Arranged != 0 {
		t.Fatalf("later ScrollTo shaped %d, measured %d, arranged %d", d.Shaped, d.Measured, d.Arranged)
	}
	area.ScrollTo(0, math.MaxFloat32)
	tt.Frame()
	l = lines.Get()
	if y := l.ScrollY + area.ed.viewH; y < l.Height()-1 || y > l.Height()+1 {
		t.Fatalf("ScrollTo past the end put the view's bottom at %v, the text ends at %v", y, l.Height())
	}
	area.ScrollTo(0, -10)
	tt.Frame()
	if y := lines.Get().ScrollY; y != 0 {
		t.Fatalf("ScrollTo past the start reported ScrollY = %v", y)
	}
	if start, end := area.TextSelection(); start != 1 || end != 3 {
		t.Fatalf("ScrollTo changed the selection to [%d, %d)", start, end)
	}
}

// TestTextAreaScrollToPreservesComposition checks that ScrollTo keeps an
// input method's composition, that the next frame does not go back to
// the caret, and that typing then shows the caret again.
func TestTextAreaScrollToPreservesComposition(t *testing.T) {
	s := NewSignal(strings.Repeat("a paragraph\n", 200))
	var area *TextAreaElement
	var lines Reader[TextLines]
	tt := NewTester(func() {
		area = TextArea(s)
		area.Label("Area").Style(style.Width(260), style.Height(140))
		lines = area.TrackLines()
	}, 320, 200)
	tt.Focus("Area")
	area.SetTextSelection(0, 0)
	tt.Compose("候補", 2)
	client := tt.TextInputState().Client
	before, ok := client.MarkedRange()
	if !ok {
		t.Fatal("expected marked text")
	}
	selection := client.Selection()
	area.ScrollTo(0, 700)
	tt.Frame()
	y := lines.Get().ScrollY
	if y < 600 {
		t.Fatalf("ScrollTo during a composition scrolled to %v, want near 700", y)
	}
	tt.Frame()
	if got := lines.Get().ScrollY; got != y {
		t.Fatalf("the next frame went back from %v to %v", y, got)
	}
	if after, ok := client.MarkedRange(); !ok || after != before || client.Selection() != selection {
		t.Fatal("ScrollTo changed the input method's composition or selection")
	}
	tt.Type("確定")
	if !strings.HasPrefix(s.Peek(), "確定a paragraph\n") || lines.Get().ScrollY != 0 {
		t.Fatal("committing the composition did not show the caret at the start")
	}
}

// TestTextAreaScrollToSmooth checks that ScrollTo with an Animation glides
// a text area's text there over frames, and that the wheel takes over
// from it on its way, as it does from a scroll container's.
func TestTextAreaScrollToSmooth(t *testing.T) {
	s := NewSignal(strings.Repeat("a paragraph\n", 400))
	var area *TextAreaElement
	var lines Reader[TextLines]
	tt := NewTester(func() {
		area = TextArea(s)
		area.Label("Area").Style(style.Width(260), style.Height(140))
		lines = area.TrackLines()
	}, 320, 200)
	area.ScrollTo(0, 2000, Smooth)
	tt.Frame()
	tt.Frame()
	mid := lines.Get().ScrollY
	if mid <= 0 || mid >= 2000 {
		t.Fatalf("two frames into a smooth ScrollTo, ScrollY = %v, want between 0 and 2000", mid)
	}
	tt.Advance(2 * time.Second)
	if y := lines.Get().ScrollY; y < 1999 || y > 2001 {
		t.Fatalf("a smooth ScrollTo ended at %v, want 2000", y)
	}

	// The wheel stops a smooth scroll on its way, where it is.
	area.ScrollTo(0, 0, Smooth)
	tt.Frame()
	tt.Frame()
	tt.Scroll(Point{100, 70}, 0, 10)
	at := lines.Get().ScrollY
	tt.Advance(2 * time.Second)
	if y := lines.Get().ScrollY; y != at || y < 500 {
		t.Fatalf("after the wheel took over at %v, the text went on to %v", at, y)
	}

	// So does moving the caret, which shows it.
	area.ScrollTo(0, 3000, Smooth)
	tt.Frame()
	area.SetTextSelection(0, 0)
	tt.Advance(2 * time.Second)
	if y := lines.Get().ScrollY; y != 0 {
		t.Fatalf("moving the caret during a smooth ScrollTo left the text at %v, not the caret's", y)
	}
}

// TestTextAreaScrollToSideways checks that ScrollTo scrolls a NoWrap text
// area sideways within its lines, and a wrapping one not at all.
func TestTextAreaScrollToSideways(t *testing.T) {
	for _, noWrap := range []bool{true, false} {
		var el *TextAreaElement
		tt := NewTester(func() {
			el = TextArea(NewSignal(noWrapURLs))
			el.Style(style.Width(300), style.Height(120), style.NoWrap(noWrap))
		}, 400, 300)
		ed := el.ed
		el.ScrollTo(150, 0)
		tt.Frame()
		want := float32(0)
		if noWrap {
			want = 150
		}
		if ed.scrollX != want {
			t.Errorf("NoWrap %v: ScrollTo(150, 0) scrolled to %v, want %v", noWrap, ed.scrollX, want)
		}
		el.ScrollTo(1e6, 0)
		tt.Frame()
		lo, hi := ed.extentX(ed.viewW)
		if ed.scrollX != max(lo, hi-ed.viewW) {
			t.Errorf("NoWrap %v: ScrollTo past the end scrolled to %v, the lines end at %v", noWrap, ed.scrollX, hi)
		}
	}
}
