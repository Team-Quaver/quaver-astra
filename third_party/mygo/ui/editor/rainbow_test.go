package editor

import (
	"bytes"
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestBracketDepths(t *testing.T) {
	ct := newEditorTest(t, "go", "func f() {\n\ts := \"})\"\n\t// }\n\tif x {\n\t}\n}\n")
	// The brackets of a string or a comment nest no deeper.
	for line, depth := range []int{0, 1, 1, 1, 2, 1, 0} {
		if got, ok := ct.st.ed.bracketDepth(line); !ok || got != depth {
			t.Fatalf("line %d starts at depth %d, %v, want %d", line, got, ok, depth)
		}
	}
}

func TestBracketDepthsFollowEdits(t *testing.T) {
	ct := newEditorTest(t, "go", "|if x {\n\ty()\n}\n")
	ct.st.ed.bracketDepth(3)
	ct.typ("{")
	for line, depth := range []int{0, 2, 2, 1} {
		if got, ok := ct.st.ed.bracketDepth(line); !ok || got != depth {
			t.Fatalf("after the edit, line %d starts at depth %d, %v, want %d", line, got, ok, depth)
		}
	}
}

func TestRainbowBracketColors(t *testing.T) {
	ct := newEditorTest(t, "go", "|f(g(1))")
	ct.st.BracketColors = true
	ct.st.Theme = &Theme{Brackets: [4]style.Color{
		style.Hex("#ff0000"), style.Hex("#00ff00"), style.Hex("#0000ff"), style.Hex("#ffff00"),
	}}
	ct.st.Refresh()
	ct.tt.Frame()
	v := &ct.st.ed.view
	l := v.line(0)
	var cc runColors
	v.colorsOf(l, &cc)
	// Each pair shares its depth's color: f ( g ( 1 ) ).
	for _, w := range []struct{ off, depth int }{{1, 0}, {3, 1}, {5, 1}, {6, 0}} {
		if got, want := cc.at(l.toDisp(w.off, false), style.Color{}), v.theme.Brackets[w.depth]; got != want {
			t.Fatalf("the bracket at %d is %v, want the depth %d color %v", w.off, got, w.depth, want)
		}
	}
	if got := cc.at(l.toDisp(0, false), style.Color{}); got == v.theme.Brackets[0] || got == v.theme.Brackets[1] {
		t.Fatalf("the call's name took a bracket color: %v", got)
	}
}

// bracketColorAt returns which of the theme's bracket colors a byte of a
// line has, or -1.
func bracketColorAt(v *view, line, off int) int {
	l := v.line(line)
	var cc runColors
	v.colorsOf(l, &cc)
	return slices.Index(v.theme.Brackets[:], cc.at(l.toDisp(off, false), style.Color{}))
}

// Brackets keep the color of their tokens unless BracketColors is set,
// which shows at once when it changes.
func TestBracketColorsAreOptIn(t *testing.T) {
	st := &State{Buffer: NewBuffer("f(g(1))")}
	st.Buffer.SetLanguage(LanguageNamed("go"))
	tt := newTester(func() { View(st).Style(fillStyle) }, 600, 400)
	tt.Frame()
	tt.Frame()
	for _, off := range []int{1, 3, 5, 6} {
		if got := bracketColorAt(&st.ed.view, 0, off); got >= 0 {
			t.Fatalf("the bracket at %d took color %d without BracketColors", off, got)
		}
	}
	plain := bytes.Clone(tt.Image().Pix)
	st.BracketColors = true
	st.Refresh()
	tt.Frame()
	if bytes.Equal(tt.Image().Pix, plain) {
		t.Fatal("BracketColors does not show once set")
	}
	st.BracketColors = false
	st.Refresh()
	tt.Frame()
	if !bytes.Equal(tt.Image().Pix, plain) {
		t.Fatal("BracketColors shows still once unset")
	}
}

// Brackets that an edit of another line puts in a comment lose their color,
// and get it back once they are code again.
func TestBracketColorsFollowTokens(t *testing.T) {
	ct := newEditorTest(t, "go", "|\nf(g(1))\n")
	ct.st.BracketColors = true
	ct.st.Refresh()
	ct.tt.Frame()
	v := &ct.st.ed.view
	if got := bracketColorAt(v, 1, 3); got != 1 {
		t.Fatalf("the inner bracket has color %d, want 1", got)
	}
	ct.typ("/")
	ct.typ("*")
	ct.tt.Frame()
	if got := bracketColorAt(v, 1, 3); got >= 0 {
		t.Fatalf("a bracket in a comment has color %d", got)
	}
	ct.key(0, ui.KeyBackspace)
	ct.tt.Frame()
	if got := bracketColorAt(v, 1, 3); got != 1 {
		t.Fatalf("the inner bracket has color %d once out of the comment, want 1", got)
	}
}

// DiffState.BracketColors colors both sides, and the deleted lines of a
// unified view.
func TestDiffBracketColors(t *testing.T) {
	for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
		d := &DiffState{Old: NewBuffer("a\nf(g(1))\n"), New: NewBuffer("a\n"), Layout: layout}
		tt := newTester(func() { DiffView(d).Style(fillStyle) }, 600, 300)
		tt.Frame()
		tt.Frame()
		plain := bytes.Clone(tt.Image().Pix)
		d.BracketColors = true
		d.Refresh()
		tt.Frame()
		if bytes.Equal(tt.Image().Pix, plain) {
			t.Errorf("layout %v: the deleted line's brackets are not colored", layout)
		}
		d.BracketColors = false
		d.Refresh()
		tt.Frame()
		if !bytes.Equal(tt.Image().Pix, plain) {
			t.Errorf("layout %v: the brackets are colored still once unset", layout)
		}
	}
}
