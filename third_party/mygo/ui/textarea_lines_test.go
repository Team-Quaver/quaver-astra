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
