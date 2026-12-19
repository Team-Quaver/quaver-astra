package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// TestTextAreaKeepsViewOnAppText checks that a text the app sets, as a
// log growing, leaves the view where the wheel put it.
func TestTextAreaKeepsViewOnAppText(t *testing.T) {
	v := NewSignal(strings.Repeat("a line of the log\n", 2000))
	tt := NewTester(func() {
		TextArea(v).Label("area").Style(style.Grow(1)).AutoFocus()
	}, 400, 300)
	ed := editOf(t, tt, "area")
	tt.Key(Ctrl, KeyHome)
	tt.Scroll(Point{100, 100}, 0, 5000)
	at := ed.scrollY
	if at == 0 {
		t.Fatal("the wheel scrolled nothing")
	}
	v.Set(v.Peek() + "another line\n")
	tt.Frame()
	if y := ed.scrollY; y != at {
		t.Errorf("the view went from %v to %v", at, y)
	}
}

// An input without the focus shows the start of a text too long for it;
// with the focus, the caret's end.
func TestInputShowsItsStartUnfocused(t *testing.T) {
	long := NewSignal(strings.Repeat("abc ", 60))
	tt := NewTester(func() {
		Column().Children(func() {
			TextInput(long).Label("Long").Style(style.Width(120))
			TextInput(NewSignal("")).Label("Other").Style(style.Width(120))
		})
	}, 300, 80)
	ed := editOf(t, tt, "Long")
	if ed.scrollX != 0 {
		t.Errorf("the input without the focus is scrolled %v to its caret at the end", ed.scrollX)
	}
	tt.Focus("Long")
	tt.Key(0, KeyEnd)
	if ed.scrollX == 0 {
		t.Error("the focused input keeps its start, not its caret, in view")
	}
	tt.Key(0, KeyTab)
	if ed.scrollX != 0 {
		t.Errorf("the input the focus left stays scrolled %v", ed.scrollX)
	}
}

// TestTextAreaAppTextWhileDragging checks a drag that goes on as the app
// replaces the text with one of fewer paragraphs, as a chat's input
// cleared while the pointer is still down, from a value or a TextBuffer.
func TestTextAreaAppTextWhileDragging(t *testing.T) {
	long := strings.Repeat("a line of the text area\n", 30)
	for _, buffer := range []bool{false, true} {
		v, buf := NewSignal(long), NewTextBuffer(long)
		set := func(s string) {
			if buffer {
				buf.Set(s)
			} else {
				v.Set(s)
			}
		}
		tt := NewTester(func() {
			if buffer {
				TextAreaBuffer(buf).Label("area").Style(style.Grow(1))
			} else {
				TextArea(v).Label("area").Style(style.Grow(1))
			}
		}, 300, 200)
		ed := editOf(t, tt, "area")
		tt.Press(Point{100, 150}, 0) // far below the first paragraph
		tt.MoveTo(Point{120, 160})
		set("one line")
		tt.MoveTo(Point{130, 170})
		tt.Release(Point{130, 170})
		if got := ed.whole(); got != "one line" || ed.caret > ed.n() || ed.anchor > ed.n() {
			t.Errorf("buffer %v: the area holds %q, selected %d to %d", buffer, got, ed.anchor, ed.caret)
		}
		// A longer text again, while another drag goes on.
		tt.Advance(time.Second)
		tt.Press(Point{100, 10}, 0)
		set(long)
		tt.MoveTo(Point{120, 150})
		tt.Release(Point{120, 150})
		if got := ed.whole(); got != long || ed.caret == 0 {
			t.Errorf("buffer %v: after a longer text, the area holds %d bytes, the caret at %d", buffer, len(got), ed.caret)
		}
	}
}

// TestTextAreaLineEndsAtWrap checks that End pressed again stays at the
// end of the line it went to, and that a click at the end of a wrapped
// line puts the caret there, Home going to that line's start.
func TestTextAreaLineEndsAtWrap(t *testing.T) {
	s := NewSignal("the quick brown fox jumps over the lazy dog and keeps running")
	tt := NewTester(func() {
		TextArea(s).Label("area").Style(style.Width(160))
	}, 200, 400)
	ed := editOf(t, tt, "area")
	first := ed.paras[0].l.Lines[0]
	area := box(t, tt, "area")
	tt.ClickAt(Point{area.X + 40, area.Y + 10})
	tt.Key(0, KeyEnd)
	end := ed.caret
	x0, y0, _ := ed.caretXY(end)
	tt.Key(0, KeyEnd)
	if x, y, _ := ed.caretXY(ed.caret); ed.caret != end || x != x0 || y != y0 {
		t.Errorf("End again went to %d at %v,%v, want it to stay at %d at %v,%v", ed.caret, x, y, end, x0, y0)
	}
	tt.ClickAt(Point{area.X + area.W - 2, area.Y + 10})
	if ed.caret < first.End-1 || ed.caret > first.End {
		t.Fatalf("the click at the end of the first line put the caret at %d, want %d", ed.caret, first.End)
	}
	if _, y, _ := ed.caretXY(ed.caret); y != y0 {
		t.Errorf("the caret clicked at the end of the first line is drawn at %v, the line at %v", y, y0)
	}
	tt.Key(0, KeyHome)
	if ed.caret != first.Start {
		t.Errorf("Home from a click at the end of the first line went to %d, want %d", ed.caret, first.Start)
	}
}

// TestTextAreaRevealsWrapped checks that the caret comes into view when
// the paragraphs above it are taller than estimated, as long ones
// wrapping after short ones.
func TestTextAreaRevealsWrapped(t *testing.T) {
	s := strings.Repeat("short\n", 2000) + strings.Repeat(strings.Repeat("word ", 80)+"\n", 300) + "end"
	tt := NewTester(func() {
		TextArea(NewSignal(s)).Label("area").Style(style.Grow(1)).AutoFocus()
	}, 400, 300)
	ed := editOf(t, tt, "area")
	r := box(t, tt, "area")
	check := func(what string) {
		t.Helper()
		x, y, h := ed.caretXY(ed.caret)
		if top := y - ed.scrollY; top < 0 || top+h > r.H || x < 0 {
			t.Errorf("%s: the caret at %v, the view from %v, %v high", what, y, ed.scrollY, r.H)
		}
	}
	tt.Key(Ctrl, KeyEnd)
	check("Ctrl+End")
	tt.Key(Ctrl, KeyHome)
	check("Ctrl+Home")
	tt.Key(Ctrl, KeyEnd)
	check("Ctrl+End again")
}

// TestTextAreaShowsThroughPadding checks that the paragraph showing in the
// padding above the view is laid out, as the text is drawn there.
func TestTextAreaShowsThroughPadding(t *testing.T) {
	v := NewSignal(strings.Repeat("line\n", 200))
	tt := NewTester(func() {
		TextArea(v).Label("area").Style(style.Grow(1), style.Padding(8)).AutoFocus()
	}, 400, 300)
	ed := editOf(t, tt, "area")
	tt.Key(Ctrl, KeyHome)
	tt.Scroll(Point{100, 100}, 0, 50*ed.lineH+2) // 2 DIPs into paragraph 50
	tt.Frame()
	if ed.paras[49].l == nil {
		t.Error("the paragraph above the view, in its padding, is not laid out")
	}
}

// TestTextAreaInForm checks that a form lines a field's label up with
// the first line of its text area.
func TestTextAreaInForm(t *testing.T) {
	bio := NewSignal("The first line")
	tt := NewTester(func() {
		Form(func() {
			Field("About you", func() { TextArea(bio).Label("bio").Style(style.Height(110)) })
		})
	}, 500, 300)
	label := textAt(t, tt, "About you", 0) // half way down its line
	ed := editOf(t, tt, "bio")
	r := box(t, tt, "bio")
	_, top, _, _ := tt.e.style(ed.id).edges()
	_, y, h := ed.caretXY(0)
	if line := r.Y + top + y + h/2; abs32(label.Y-line) > 0.5 {
		t.Errorf("the label's line is centered at %v, the first line of the text area at %v", label.Y, line)
	}
}
