package editor

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// gotoHunk moves the caret to the next hunk, then the one after it,
// going round to the first when the caret is past the last.
func TestGotoHunk(t *testing.T) {
	st := &State{Buffer: NewBuffer("a\nX\nc\nd\nY\nf\n"), DiffBase: NewBuffer("a\nb\nc\nd\ne\nf\n")}
	tt := ui.NewTester(func(c *ui.Context) {
		View(c, st).Fill()
	}, 600, 400)
	ed := &st.ed
	tt.Frame()
	line := func() int { return ed.view.text.LineOf(ed.primary().head) }
	if !ed.gotoHunk(1) {
		t.Fatal("gotoHunk found no hunk")
	}
	if line() != 1 {
		t.Fatalf("at line %d, want 1", line())
	}
	if !ed.gotoHunk(1) {
		t.Fatal("gotoHunk found no second hunk")
	}
	if line() != 4 {
		t.Fatalf("at line %d, want 4", line())
	}
	// Past the last hunk, it goes round to the first.
	if !ed.gotoHunk(1) {
		t.Fatal("gotoHunk did not go round")
	}
	if line() != 1 {
		t.Fatalf("at line %d, want 1", line())
	}
	// Backwards from the first hunk goes to the last.
	if !ed.gotoHunk(-1) {
		t.Fatal("gotoHunk did not go back")
	}
	if line() != 4 {
		t.Fatalf("at line %d, want 4", line())
	}
	// Backwards from past the last hunk stops at it.
	r := &ed.view.text
	st.SetSelections(Selection{Anchor: r.LineStart(5), Head: r.LineStart(5)})
	if !ed.gotoHunk(-1) {
		t.Fatal("gotoHunk did not go back")
	}
	if line() != 4 {
		t.Fatalf("at line %d, want 4", line())
	}
}

// An editor without a diff has no hunks to go to.
func TestGotoHunkNone(t *testing.T) {
	ct := newEditorTest(t, "", "a\nb\n")
	if (&ct.st.ed).gotoHunk(1) {
		t.Fatal("found a hunk without a diff")
	}
}

// show opens the goto-line box remembering where the view was; close
// closes it and puts the view back.
func TestGoToLineClose(t *testing.T) {
	ct := newEditorTest(t, "", "one\ntwo\nthree\n")
	ed := &ct.st.ed
	g := &ed.goTo
	ed.setScroll(40)
	ed.scrollX = 12
	g.show(ed)
	if !g.open || g.text != "" || g.preview != -1 {
		t.Fatalf("after show: open %v, text %q, preview %d", g.open, g.text, g.preview)
	}
	ed.setScroll(120)
	g.close(ed)
	if g.open || g.preview != -1 {
		t.Fatalf("after close: open %v, preview %d", g.open, g.preview)
	}
	if ed.scrollY != 40 {
		t.Fatalf("the view is at %v, want 40", ed.scrollY)
	}
}

// step moves the completions' selection round the list, and does
// nothing when none show.
func TestCompletionsStep(t *testing.T) {
	cc := &completions{shown: true, filtered: []int{3, 7, 9}}
	cc.step(1)
	if cc.selected != 1 || !cc.scrollTo {
		t.Fatalf("selected %d, scroll %v", cc.selected, cc.scrollTo)
	}
	cc.scrollTo = false
	cc.step(-1)
	if cc.selected != 0 || !cc.scrollTo {
		t.Fatalf("selected %d, scroll %v", cc.selected, cc.scrollTo)
	}
	// Before the first goes round to the last.
	cc.scrollTo = false
	cc.step(-1)
	if cc.selected != 2 || !cc.scrollTo {
		t.Fatalf("selected %d, scroll %v", cc.selected, cc.scrollTo)
	}
	// No completions: nothing moves.
	cc2 := &completions{shown: true}
	cc2.step(1)
	if cc2.selected != 0 {
		t.Fatalf("selected %d with no completions", cc2.selected)
	}
}

// macCodeBindings gives every command a name, and the platform's
// arrow-home-end bindings their Zed sense.
func TestMacCodeBindings(t *testing.T) {
	bs := macCodeBindings()
	if len(bs) == 0 {
		t.Fatal("no bindings")
	}
	for _, b := range bs {
		if b.Command == NoCommand {
			t.Errorf("%v: no command", b)
		}
		if _, ok := CommandNamed(b.Command.String()); !ok {
			t.Errorf("%v: nameless command %v", b, b.Command)
		}
	}
	has := func(b Binding) bool {
		for _, x := range bs {
			if x == b {
				return true
			}
		}
		return false
	}
	cmd, ctrl, alt := ui.Super, ui.Ctrl, ui.Alt
	for _, b := range []Binding{
		{0, ui.KeyLeft, 0, 0, MoveLeft},
		{cmd, ui.KeyLeft, 0, 0, MoveLineStart},
		{cmd, ui.KeyUp, 0, 0, MoveDocStart},
		{ctrl | alt, ui.KeyRight, 0, 0, MoveSubwordRight},
		{ctrl, ui.KeyA, 0, 0, MoveLineStart},
	} {
		if !has(b) {
			t.Errorf("macCodeBindings lacks %v", b)
		}
	}
}
