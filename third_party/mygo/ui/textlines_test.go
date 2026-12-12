package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

// TestTextLines (pre-1.0's, ui/textlines_test.go at 53e31139c):
// TrackLines tells where the text area wraps its lines and where they
// are, as its caret has them, and follows the text as it changes.
func TestTextLines(t *testing.T) {
	long := strings.Repeat("word ", 80)
	s := NewSignal("one\n" + long + "\nthree\n" + strings.Repeat("short\n", 500))
	var lines Reader[TextLines]
	tt := NewTester(func() {
		area := TextArea(s)
		area.Label("Text").Style(style.Grow(1))
		lines = area.TrackLines()
	}, 400, 300)
	tt.Frame()
	ed := editOf(t, tt, "Text")
	l := lines.Get()
	if n := l.Count(); n != 504 {
		t.Fatalf("Count = %d, want 504", n)
	}
	if rows := l.Rows(0); len(rows) != 1 || rows[0] != 0 {
		t.Errorf("Rows(0) = %v, want [0]", rows)
	}
	rows := l.Rows(1)
	if len(rows) < 3 || rows[0] != 0 {
		t.Fatalf("Rows(1) = %v, want several rows from 0", rows)
	}
	start := ed.start(1)
	for k, r := range rows {
		// A row's first rune has its caret on that row.
		_, y, _ := ed.caretXY(start + r)
		if want := l.Top(1) + float32(k)*ed.lineH; y != want {
			t.Errorf("row %d starts at rune %d, at y %v; want %v", k, r, y, want)
		}
	}
	if top, want := l.Top(2), l.Top(1)+float32(len(rows))*ed.lineH; top != want {
		t.Errorf("Top(2) = %v, want %v under the wrapped line", top, want)
	}
	if at := l.At(l.Top(1) + ed.lineH*1.5); at != 1 {
		t.Errorf("At inside the wrapped line = %d, want 1", at)
	}
	if at := l.At(-10); at != 0 {
		t.Errorf("At above = %d, want 0", at)
	}
	if at := l.At(1e9); at != 503 {
		t.Errorf("At below = %d, want 503", at)
	}
	if h := l.Height(); h < l.Top(503) {
		t.Errorf("Height %v is above the last line, at %v", h, l.Top(503))
	}
	_, top, _, _ := tt.e.style(ed.id).edges()
	if l.Origin.Y != top || l.ScrollY != 0 {
		t.Errorf("the first line starts at %v, scrolled %v; want at %v, not scrolled", l.Origin, l.ScrollY, top)
	}

	// An edit: the lines follow the text.
	if err := tt.Click("Text"); err != nil {
		t.Fatal(err)
	}
	ed.setSelection(0, 0) // the start, as Cmd+Up on a Mac and Ctrl+Home elsewhere
	tt.Frame()
	tt.Key(0, KeyEnter)
	tt.Key(0, KeyEnter)
	tt.Frame()
	l = lines.Get()
	if n := l.Count(); n != 506 {
		t.Fatalf("after the edit, Count = %d, want 506", n)
	}
	if rows := l.Rows(3); len(rows) < 3 {
		t.Errorf("after the edit, the long line has rows %v", rows)
	}

	// Scrolled, it tells how far, after the frame.
	r, _ := tt.Find("Text")
	tt.Scroll(Point{r.X + 20, r.Y + 20}, 0, 200)
	tt.Frame()
	if l := lines.Get(); l.ScrollY != ed.scrollY || l.ScrollY <= 0 {
		t.Errorf("scrolled to %v, TrackLines tells %v", ed.scrollY, l.ScrollY)
	}
}

// TestTextLinesBeforeLayout (pre-1.0's): lines of no text area are
// placed a line apart.
func TestTextLinesBeforeLayout(t *testing.T) {
	var lines TextLines
	if lines.Count() != 0 || lines.Top(3) <= 0 || lines.At(100) != 0 || len(lines.Rows(0)) != 1 {
		t.Errorf("zero TextLines: Count %d, Top(3) %v, At %d, Rows %v", lines.Count(), lines.Top(3), lines.At(100), lines.Rows(0))
	}
}

// TestTextLinesRepaintGutter: an effect reading TrackLines repaints a
// gutter as the area scrolls, and not in frames that move no line.
func TestTextLinesRepaintGutter(t *testing.T) {
	s := NewSignal(strings.Repeat("line\n", 200))
	painted := 0
	tt := NewTester(func() {
		Row().Style(style.Height(200)).Children(func() {
			area := TextArea(s)
			area.Label("Text").Style(style.Grow(1), style.Height(200))
			lines := area.TrackLines()
			gutter := Box().Style(style.Width(30)).Draw(func(p *Painter, r Rect) { painted++ })
			Effect(func() {
				lines.Get()
				gutter.Repaint()
			})
		})
	}, 400, 200)
	tt.Frame()
	tt.Frame()
	before := painted
	tt.Frame()
	if painted != before {
		t.Errorf("a frame that moved no line painted the gutter %d times", painted-before)
	}
	r, _ := tt.Find("Text")
	tt.Scroll(Point{r.X + 20, r.Y + 20}, 0, 100)
	tt.Frame()
	tt.Frame()
	if painted == before {
		t.Error("scrolling the area did not paint the gutter again")
	}
}
