package ui

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

// Lines makes a text area as high as its text, from its least lines up
// to its most, past which it scrolls, as before 1.0: empty, one line high
// (with no MinHeight), two lines for two, and three for six, the caret's
// line in view as it types at the end. The theme's MinHeight still holds
// a text area of Lines as high, as before 1.0.
func TestTextAreaLinesBound(t *testing.T) {
	draft := NewSignal("")
	var area *TextAreaElement
	tt := NewTester(func() {
		Column().Style(style.Width(200)).Children(func() {
			area = TextArea(draft).Lines(1, 3)
			area.Label("Draft").Style(style.MinHeight(0))
			TextArea(NewSignal("")).Lines(1, 3).Label("Themed")
		})
	}, 400, 600)
	if r, _ := tt.Find("Themed"); r.H < 80 {
		t.Errorf("a themed text area of Lines(1, 3) is %v high, want the theme's MinHeight, 80", r.H)
	}
	ed := editOf(t, tt, "Draft")
	_, top, _, bottom := tt.e.style(tt.find("Draft")).edges()
	high := func(lines int) float32 { return float32(lines)*ed.lineH + top + bottom }
	check := func(what string, lines int) {
		t.Helper()
		if r, _ := tt.Find("Draft"); math.Abs(float64(r.H-high(lines))) > 1 {
			t.Errorf("%s: %v high, want %d lines, %v", what, r.H, lines, high(lines))
		}
	}
	check("empty", 1)
	draft.Set("one\ntwo")
	tt.Frame()
	check("two lines", 2)
	draft.Set(strings.Repeat("line\n", 5) + "last")
	tt.Frame()
	check("six lines", 3)
	if err := tt.Click("Draft"); err != nil {
		t.Fatal(err)
	}
	end := len([]rune(draft.Peek()))
	tt.e.handle(func() { area.SetTextSelection(end, end) })
	tt.Type("!")
	tt.Frame()
	if ed.scrollY <= 0 {
		t.Errorf("typing at the end of six lines in three scrolled to %v, want down", ed.scrollY)
	}
	if !strings.HasSuffix(draft.Peek(), "last!") {
		t.Errorf("typed into %q, want it at the end", draft.Peek())
	}
}

// A text area as high as its text, in a scroll view, keeps the caret in
// view through it as typing grows it past the view; the app setting the
// text leaves the view where it is.
func TestTextAreaLinesRevealsInScrollView(t *testing.T) {
	draft := NewSignal("")
	tt := NewTester(func() {
		ScrollView().Style(style.Height(200)).Children(func() {
			Column().Children(func() {
				TextArea(draft).Lines(2, 1<<20).Label("Message").Style(style.MinHeight(0)).Focus()
			})
		})
	}, 400, 300)
	tt.Frame()
	for range 30 {
		tt.Type("a line\n")
	}
	tt.Type("last")
	tt.Frame()
	// The caret's line, its last, shows: the padding under it may not.
	if r := box(t, tt, "Message"); r.Y+r.H > 212 || r.Y+r.H < 180 {
		t.Errorf("the caret's line is out of view: the text at %v", r)
	}
	tt.Key(Ctrl, KeyHome) // the start of the text, on every platform
	tt.Frame()
	// Its first line shows; the padding over it may not.
	start := box(t, tt, "Message")
	if start.Y < -12 {
		t.Errorf("the text's start is out of view at %v", start)
	}
	// The app's text leaves the view where it is.
	draft.Set(draft.Peek() + "\nmore\nmore\nmore")
	tt.Frame()
	if r := box(t, tt, "Message"); r.Y != start.Y {
		t.Errorf("the app's text scrolled the view: the text at %v, was %v", r, start)
	}
}

// A text area past its most lines scrolls itself to its caret: text that
// takes it past them at once, and the caret going back to its start, leave
// the scroll view around it showing the area, scrolled only as far as the
// area takes, not to where the caret would be in its text unscrolled.
func TestTextAreaLinesPastTheirMostScrollTheViewToTheArea(t *testing.T) {
	for _, top := range []float32{150, 250, 1000} {
		draft := NewSignal("")
		sc := NewScrollState()
		tt := NewTester(func() {
			ScrollView().TrackScroll(sc).Style(style.Height(300)).Children(func() {
				Column().Children(func() {
					Box().Style(style.Height(top), style.NoShrink(true))
					TextArea(draft).Lines(2, 5).Label("Message").Style(style.NoShrink(true)).Focus()
					Box().Style(style.Height(2000), style.NoShrink(true))
				})
			})
		}, 400, 300)
		tt.Frame()
		// The caret shows in the area and in the view; the padding under
		// it may not.
		check := func(what string, most float32) {
			t.Helper()
			r := box(t, tt, "Message")
			if c, ok := tt.TextCaret(); !ok || c.Y < max(r.Y, 0) || c.Y+c.H > min(r.Y+r.H, 300) || sc.Y() > most+0.5 {
				t.Errorf("an area at %v, %s: the caret at %v (%v), the area at %v, the view scrolled to %v; want the caret in the area "+
					"and in view, the view at most at %v", top, what, c, ok, r, sc.Y(), most)
			}
		}
		tt.Type(strings.Repeat("a line\n", 60) + "last")
		tt.Frame()
		end := box(t, tt, "Message")
		check("61 lines typed at once", max(0, top+end.H-300))
		tt.Key(Ctrl, KeyHome) // the start of the text, on every platform
		tt.Frame()
		check("then the caret at its start", float32(math.Inf(1)))
		// Its last 20 DIPs at the view's top: the caret going to the end
		// shows in its text's box, not in the padding under it.
		sc.ScrollTo(0, top+end.H-20)
		tt.Frame()
		tt.Key(Ctrl, KeyEnd)
		tt.Frame()
		if c, _ := tt.TextCaret(); c.Y < 0 || c.Y+c.H > 300 {
			t.Errorf("an area at %v showing its last 20 DIPs, then the caret at its end: the caret at %v; want it in the view", top, c)
		}
	}
}

// So it does sideways: a text area that does not wrap scrolls itself to its
// caret, and a line typed at once past its width leaves the scroll view
// around it showing the area.
func TestTextAreaLinesPastTheirWidthScrollTheViewToTheArea(t *testing.T) {
	draft := NewSignal("")
	sc := NewScrollState()
	tt := NewTester(func() {
		ScrollView().TrackScroll(sc).Style(style.Width(300), style.Height(200), style.Overflow(style.ScrollX)).Children(func() {
			Row().Children(func() {
				Box().Style(style.Width(600), style.NoShrink(true))
				TextArea(draft).Lines(1, 3).Label("Message").Style(style.Width(200), style.NoShrink(true), style.NoWrap(true)).Focus()
				Box().Style(style.Width(3000), style.NoShrink(true))
			})
		})
	}, 400, 300)
	tt.Frame()
	tt.Type(strings.Repeat("word ", 120))
	tt.Frame()
	r := box(t, tt, "Message")
	if c, ok := tt.TextCaret(); !ok || c.X < max(r.X, 0) || c.X > min(r.X+r.W, 300) || sc.X() > 600+200-300+0.5 {
		t.Errorf("a line typed at once past the area's width: the caret at %v (%v), the area at %v, the view scrolled to %v; want the "+
			"caret in the area and in view, the view at most at its end", c, ok, r, sc.X())
	}
}
