package editor

import (
	"bytes"
	"fmt"
	"image"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The editor's budgets on the retained engine, by counts: what a key
// typed, a step of scrolling and opening a long file lay out, shape,
// make and paint.

// work is what the editor and its window did between two points.
type work struct {
	laid, shaped     int
	made, painted    int
	moved, measured  int
	tokenized        int
	rows, linesKnown int
}

type budgetTest struct {
	st  *State
	tt  *tester
	tok *int
}

// countingGo is Go's language, counting the lines its tokenizer
// tokenizes.
func countingGo(n *int) *Language {
	g := *LanguageNamed("go")
	inner := g.Tokenizer
	g.Tokenizer = TokenizerFunc(func(line string, state uint64, tokens []Token) ([]Token, uint64) {
		// The highlighter's pass alone, not the tokens of a line asked
		// for as it is laid out or as brackets are matched.
		pcs := make([]uintptr, 4)
		fr := runtime.CallersFrames(pcs[:runtime.Callers(2, pcs)])
		for {
			f, more := fr.Next()
			if strings.HasSuffix(f.Function, "tokenHighlighter).Highlight.func2") {
				*n++
				break
			}
			if !more {
				break
			}
		}
		return inner.Tokenize(line, state, tokens)
	})
	return &g
}

func newBudgetTest(t *testing.T, text string) *budgetTest {
	t.Helper()
	tok := 0
	st := &State{Buffer: NewBuffer(text)}
	st.Buffer.SetLanguage(countingGo(&tok))
	tt := newTester(func() { focus(View(st).Style(fillStyle)) }, 800, 600)
	tt.SetScale(2)
	for range 3 {
		tt.Frame()
	}
	return &budgetTest{st: st, tt: tt, tok: &tok}
}

// settle frames until the editor does nothing more unasked: the
// highlighter, which tokenizes for a few milliseconds a frame, caught up
// with the view, however slow the machine, so that what is measured next
// is the work of what the test does alone.
func (b *budgetTest) settle() {
	for range 1000 {
		tok := *b.tok
		b.tt.Frame()
		if *b.tok == tok && !b.tt.FrameRequested() {
			return
		}
	}
	panic("the editor never settled")
}

func (b *budgetTest) now() work {
	s := b.tt.Stats()
	v := &b.st.ed.view
	return work{
		laid: v.laidOut, shaped: v.shaped.shaped, made: s.Made, painted: s.Painted, moved: s.Moved,
		measured: s.Measured, tokenized: *b.tok, rows: len(b.st.ed.rows), linesKnown: len(v.lines.m),
	}
}

func (w work) minus(o work) work {
	return work{
		laid: w.laid - o.laid, shaped: w.shaped - o.shaped, made: w.made - o.made, painted: w.painted - o.painted,
		moved: w.moved - o.moved, measured: w.measured - o.measured, tokenized: w.tokenized - o.tokenized,
		rows: w.rows, linesKnown: w.linesKnown,
	}
}

// goLines returns n lines of Go.
func goLines(n int) string {
	var b strings.Builder
	b.WriteString("package p\n\nfunc f() {\n")
	for i := range n {
		fmt.Fprintf(&b, "\tx%d := g(%d, \"s\") // a call\n", i, i)
	}
	b.WriteString("}\n")
	return b.String()
}

// A key typed lays out and shapes the line it is typed in alone, paints
// its row and the carets, and tokenizes the lines the highlighter must
// to find the states after the edit unchanged.
func TestBudgetTyping(t *testing.T) {
	b := newBudgetTest(t, goLines(2000))
	b.st.GoTo(Pos{Line: 10, Col: 3})
	b.settle()
	before := b.now()
	b.tt.Type("y")
	d := b.now().minus(before)
	if d.laid != 1 || d.shaped > 1 {
		t.Errorf("a key typed laid out %d lines and shaped %d texts, want the line typed in", d.laid, d.shaped)
	}
	// The row of the line, the overlay of the carets, and the elements
	// around them up to the window's root: the editor's, its content's,
	// its lines' and the root.
	if d.painted > 6 || d.made != 0 || d.measured != 0 {
		t.Errorf("a key typed painted %d nodes, made %d and measured %d", d.painted, d.made, d.measured)
	}
	// The line typed in, and the next, which starts as it did.
	if d.tokenized > 4 {
		t.Errorf("a key typed tokenized %d lines", d.tokenized)
	}
	// Typing again costs the same.
	before = b.now()
	b.tt.Type("z")
	if d := b.now().minus(before); d.laid != 1 || d.painted > 6 {
		t.Errorf("the second key typed laid out %d lines and painted %d nodes", d.laid, d.painted)
	}
}

// A key typed in a line that opens a comment highlights the lines after
// it again as far as the view, and no further than the highlighter must.
func TestBudgetHighlightIncremental(t *testing.T) {
	b := newBudgetTest(t, goLines(5000))
	b.st.GoTo(Pos{Line: 2500, Col: 1})
	b.settle()
	before := b.now()
	b.tt.Type("/")
	b.tt.Frame()
	if d := b.now().minus(before); d.tokenized > 60 {
		t.Errorf("a key typed far down tokenized %d lines", d.tokenized)
	}
	// A block comment opened changes the colors of the lines after it in
	// view: they paint again, and the highlighter tokenizes on as far as
	// it shows them, not to the end of the text.
	before = b.now()
	b.tt.Type("*")
	for range 3 {
		b.tt.Frame()
	}
	d := b.now().minus(before)
	if d.tokenized > 400 {
		t.Errorf("opening a comment tokenized %d lines of 5000", d.tokenized)
	}
	if d.painted < 10 {
		t.Errorf("opening a comment painted %d nodes, want the lines it colors anew", d.painted)
	}
	if d.laid > 2 {
		t.Errorf("opening a comment laid out %d lines, want the line typed in", d.laid)
	}
}

// Scrolling makes the rows of the lines coming into view, paints them,
// and replays what the rows staying in view painted, moved.
func TestBudgetScroll(t *testing.T) {
	b := newBudgetTest(t, goLines(2000))
	lh := b.st.ed.view.lineHeight
	before := b.now()
	b.tt.Scroll(400, 300, 0, 3*lh)
	d := b.now().minus(before)
	// Three lines come into view.
	if d.made > 4 || d.laid > 4 {
		t.Errorf("scrolling three lines made %d rows and laid out %d lines", d.made, d.laid)
	}
	if d.moved < 20 {
		t.Errorf("scrolling replayed %d rows, want those staying in view", d.moved)
	}
	// The rows coming into view, the overlay, and the elements around.
	if d.painted > 12 {
		t.Errorf("scrolling painted %d nodes", d.painted)
	}
	// Each step costs the same.
	before = b.now()
	b.tt.Scroll(400, 300, 0, 3*lh)
	if d2 := b.now().minus(before); d2.made > 4 || d2.painted > 12 {
		t.Errorf("the second step made %d rows and painted %d nodes", d2.made, d2.painted)
	}
}

// A frame scrolled is painted as one painted anew: the rows replayed
// moved are where they would be, and those leaving the view and showing
// the lines coming into it show those.
func TestScrollReplaysPixels(t *testing.T) {
	b := newBudgetTest(t, goLines(300))
	lh := b.st.ed.view.lineHeight
	for range 5 {
		b.tt.Scroll(400, 300, 0, 2.5*lh)
	}
	b.tt.Scroll(400, 300, 0, -4.5*lh)
	got := b.tt.Image()
	fresh := newBudgetTest(t, goLines(300))
	// The pointer where the wheel turned, as over the first.
	fresh.tt.MoveTo(ui.Point{X: 400, Y: 300})
	fresh.st.SetScrollY(b.st.ScrollY())
	fresh.tt.Frame()
	want := fresh.tt.Image()
	if !imagesEqual(got, want) {
		t.Fatal("a frame replaying scrolled rows differs from one painted anew")
	}
}

// A file of 100,000 lines opens laying out the lines in view, and each
// step of scrolling costs as much at its end as at its start: what the
// editor keeps stays a view's worth.
func TestBudgetLongFile(t *testing.T) {
	const n = 100_000
	b := newBudgetTest(t, goLines(n))
	start := b.now()
	// The lines in view, laid out again as the scale changed.
	if start.rows > 60 || start.laid > 2*start.rows+2 {
		t.Fatalf("opening laid out %d lines and made %d rows", start.laid, start.rows)
	}
	lh := float64(b.st.ed.view.lineHeight)
	step := func() work {
		before := b.now()
		b.tt.Scroll(400, 300, 0, float32(3*lh))
		return b.now().minus(before)
	}
	first := step()
	// Far down, by the scroll bar's way.
	b.st.SetScrollY(float64(n/2) * lh)
	// The highlighter catches up with the view a frame's budget at a
	// time, showing its guesses meanwhile.
	for i := 0; (b.tt.FramePending() || b.st.ed.nextSet) && i < 1000; i++ {
		b.tt.Frame()
	}
	far := step()
	if far.made > first.made+1 || far.painted > first.painted+2 || far.laid > first.laid+1 || far.tokenized > first.tokenized+8 {
		t.Errorf("a step far down did %+v, at the top %+v", far, first)
	}
	end := b.now()
	if end.rows > 60 || end.linesKnown > 600 {
		t.Errorf("far down the editor keeps %d rows and %d lines laid out", end.rows, end.linesKnown)
	}
	// The highlighter does not tokenize the lines between: it waits for
	// the view's, and jumps from the states it knows.
	if end.tokenized > n/2+1000 {
		t.Logf("tokenized %d lines to show line %d", end.tokenized, n/2)
	}
}

func imagesEqual(a, b interface{ Bounds() image.Rectangle }) bool {
	ai, bi := a.(*image.RGBA), b.(*image.RGBA)
	return ai.Bounds() == bi.Bounds() && bytes.Equal(ai.Pix, bi.Pix)
}
