package editor

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// newViewTest shows st's editor, focused, in a window w×h.
func newViewTest(st *State, w, h int) *tester {
	tt := newTester(func() { focus(View(st).Style(fillStyle)) }, w, h)
	tt.Frame()
	return tt
}

// A State given another buffer edits it, its find following.
func TestReviewSwapBuffer(t *testing.T) {
	long := strings.Repeat("line\n", 100)
	st := &State{Buffer: NewBuffer(long)}
	st.Buffer.SetLanguage(LanguageNamed("go"))
	tt := newViewTest(st, 500, 300)
	st.Select(len(long), len(long))
	st.Find("line")
	tt.Frame()
	nb := NewBuffer("short line")
	nb.SetLanguage(LanguageNamed("go"))
	st.Buffer = nb
	tt.Frame()
	if n, _ := st.FindMatches(); n != 1 {
		t.Fatalf("%d matches in the new buffer, want 1", n)
	}
	st.Select(0, 0)
	tt.Type("x")
	if got := nb.String(); got != "xshort line" {
		t.Fatalf("typed into the new buffer: %q", got)
	}
}

// Line numbers toggled on make room for themselves.
func TestReviewToggleLineNumbers(t *testing.T) {
	st := &State{Buffer: NewBuffer("a\nb"), LineNumbers: LineNumbersOff, NoFolding: true}
	tt := newViewTest(st, 400, 200)
	st.Run(ToggleLineNumbers)
	tt.Frame()
	if st.ed.gutterW == 0 {
		t.Fatal("no gutter for the numbers toggled on")
	}
}

// The pointer resting off the text, over the gutter or past a line's
// end, asks for no hover.
func TestReviewHoverOffText(t *testing.T) {
	st := &State{Buffer: NewBuffer("first line\nfoo := bar\n")}
	var asked []int
	st.OnHover = func(r HoverRequest) { asked = append(asked, r.Offset) }
	tt := newViewTest(st, 600, 300)
	ed := &st.ed
	y := float32(ed.view.heights.geometry(1).rows-ed.scrollY) + ed.view.lineHeight/2
	rest := func() { tt.Advance(time.Hour) }
	tt.Move(ed.textX+40, y)
	tt.Move(5, y) // to the gutter
	rest()
	tt.Move(500, y) // past the line's end
	rest()
	if len(asked) != 0 {
		t.Fatalf("hover asked for %v off the text", asked)
	}
	// Over the text, it asks.
	tt.Move(ed.textX+ed.view.charWidth, y)
	rest()
	if len(asked) == 0 {
		t.Fatal("resting over the text asked for no hover")
	}
}

// Down from the end of a short line lands on the first row of a wrapped
// one, and a press past a row's end puts the caret on that row.
func TestReviewWrapRowEnd(t *testing.T) {
	st := &State{Buffer: NewBuffer(strings.Repeat("x", 38) + "\nabcdefghij " + strings.Repeat("z", 45)), SoftWrap: true, WrapColumn: 40}
	tt := newViewTest(st, 800, 400)
	st.Select(35, 35)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	ed := &st.ed
	if cr, _ := ed.caretRect(st.Cursor()); cr.Y != float32(ed.rowTop(1)) {
		t.Fatalf("Down to y %v, want the first row of line 1 at %v", cr.Y, ed.rowTop(1))
	}
	st2 := &State{Buffer: NewBuffer("abcdefghij " + strings.Repeat("z", 45)), SoftWrap: true, WrapColumn: 40}
	tt = newViewTest(st2, 800, 400)
	ed = &st2.ed
	tt.ClickAt(ed.textX+ed.view.charWidth*30, float32(ed.rowTop(0))+ed.view.lineHeight/2)
	tt.Frame()
	if cr, _ := ed.caretRect(st2.Cursor()); cr.Y != float32(ed.rowTop(0)) {
		t.Fatalf("a press past row 0's end put the caret at y %v", cr.Y)
	}
}

// Lines deleted after the last line are marked below it, and reverting
// their hunk brings them back.
func TestReviewDiffDeletionAtEnd(t *testing.T) {
	st := &State{Buffer: NewBuffer("a\nb"), DiffBase: NewBuffer("a\nb\nc")}
	tt := newViewTest(st, 400, 200)
	tt.Frame()
	if g := st.ed.gitDiff; g == nil || g.status(1) != 4 {
		t.Fatal("no mark of the lines deleted after the last line")
	}
	st.Select(3, 3)
	st.Run(RevertHunk)
	if got := st.Buffer.String(); got != "a\nb\nc" {
		t.Fatalf("reverted into %q", got)
	}
}

// Lines added after the final newline are marked as added, not the line
// before them changed, whether there at first or typed, and their hunk
// reverts to the base.
func TestReviewDiffLinesAddedAfterFinalNewline(t *testing.T) {
	marks := func(st *State) []int {
		var out []int
		for line := range st.Buffer.LineCount() {
			out = append(out, st.ed.gitDiff.status(line))
		}
		return out
	}
	for _, c := range []struct {
		base, text string
		marks      []int
		hunks      []DiffHunk
	}{
		{"a\n}\n", "a\n}\n\n// changed\n", []int{0, 0, 1, 1, 0}, []DiffHunk{{2, 2, 2, 4}}},
		{"a\n", "a\n\n", []int{0, 1, 0}, []DiffHunk{{1, 1, 1, 2}}},
		{"", "a\nb\n", []int{1, 1, 0}, []DiffHunk{{0, 0, 0, 2}}},
	} {
		st := &State{Buffer: NewBuffer(c.text), DiffBase: NewBuffer(c.base)}
		newViewTest(st, 400, 200)
		if got := marks(st); !slices.Equal(got, c.marks) {
			t.Errorf("%q to %q: marks %v, want %v", c.base, c.text, got, c.marks)
		}
		last := strings.LastIndex(c.text[:len(c.text)-1], "\n") + 1
		st.Select(last, last)
		st.Run(RevertHunk)
		if got := st.Buffer.String(); got != c.base {
			t.Errorf("%q to %q: reverted into %q", c.base, c.text, got)
		}

		typed := &State{Buffer: NewBuffer(c.base), DiffBase: NewBuffer(c.base)}
		tt := newViewTest(typed, 400, 200)
		typed.Buffer.Edit(Edit{Start: len(c.base), End: len(c.base), Text: c.text[len(c.base):]})
		tt.Frame()
		if got := marks(typed); !slices.Equal(got, c.marks) {
			t.Errorf("%q typed to %q: marks %v, want %v", c.base, c.text, got, c.marks)
		}

		d := &DiffState{Old: NewBuffer(c.base), New: NewBuffer(c.text), Editable: true}
		if got := d.Hunks(); !slices.Equal(got, c.hunks) {
			t.Errorf("%q to %q: editable diff's hunks %v, want %v", c.base, c.text, got, c.hunks)
		}
	}

	// Lines added that then touch a change before them are one change.
	st := &State{Buffer: NewBuffer("y\n"), DiffBase: NewBuffer("y\n")}
	tt := newViewTest(st, 400, 200)
	for _, e := range []Edit{{Start: 2, End: 2, Text: "y"}, {Start: 0, End: 2, Text: "\n"}, {Start: 1, End: 2}} {
		st.Buffer.Edit(e)
		tt.Frame()
	}
	if got, want := marks(st), []int{2, 0}; !slices.Equal(got, want) {
		t.Errorf("%q against \"y\\n\": marks %v, want %v", st.Buffer.String(), got, want)
	}
}
