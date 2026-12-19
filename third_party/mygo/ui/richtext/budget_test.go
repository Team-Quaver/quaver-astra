package richtext

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The editor's budgets, counted rather than timed: what a keystroke, a
// move of the caret, a scroll and a long document cost, in paragraphs laid
// out and painted by the editor and nodes measured and painted by the
// engine.

// budgetTester shows an editor of doc in a window of 600×400 with the
// focus, and returns it with its editor's state.
func budgetTester(t *testing.T, doc *Document) (*ui.Tester, *editor) {
	t.Helper()
	var ed *editor
	madeEditor = func(e *editor) { ed = e }
	defer func() { madeEditor = nil }()
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Editor(doc)
		})
	}, 600, 400)
	focusEditor(t, tt)
	return tt, ed
}

// counts are what a step cost.
type counts struct {
	laid, painted   int // paragraphs, by the editor
	measured, nodes int // nodes, by the engine
	made, shaped    int
	bindings        int
}

func (c counts) String() string {
	return fmt.Sprintf("laid %d, painted %d paragraphs; measured %d, painted %d, made %d nodes, %d bindings",
		c.laid, c.painted, c.measured, c.nodes, c.made, c.bindings)
}

// step returns what fn cost.
func step(tt *ui.Tester, ed *editor, fn func()) counts {
	s0, l0, p0 := tt.Stats(), ed.stats.laid, ed.stats.painted
	fn()
	s1 := tt.Stats()
	return counts{
		laid: ed.stats.laid - l0, painted: ed.stats.painted - p0,
		measured: s1.Measured - s0.Measured, nodes: s1.Painted - s0.Painted, made: s1.Made - s0.Made,
		bindings: s1.Bindings - s0.Bindings, shaped: s1.Shaped - s0.Shaped,
	}
}

// A character typed in a document of 10,000 paragraphs lays out and
// paints the paragraph it is typed in alone: no other paragraph, no row
// made, one node measured.
func TestBudgetTyping(t *testing.T) {
	doc := NewDocument(longText(10000))
	tt, ed := budgetTester(t, doc)
	at := doc.Text().paraStart(5) + 4
	doc.SetSelection(at, at)
	tt.Frame()
	tt.Type("x") // the first, which starts typing's step of undo
	c := step(tt, ed, func() { tt.Type("y") })
	t.Log(c)
	if c.laid != 1 || c.painted != 1 || c.made != 0 || c.measured > 1 || c.shaped != 0 {
		t.Errorf("a key typed: %v; want 1 paragraph laid out and painted, 1 node measured, none made", c)
	}
	// The engine paints the row and the nodes around it, not the others.
	if c.nodes > 4 {
		t.Errorf("a key typed painted %d nodes", c.nodes)
	}
	if p := lineOf(doc.Text(), 5); p[:13] != "Paraxygraph 5" {
		t.Fatalf("paragraph 5 is %q", p)
	}
}

// Moving the caret within a paragraph paints it alone and lays nothing
// out; into the next paragraph, it paints the two.
func TestBudgetCaret(t *testing.T) {
	doc := NewDocument(longText(10000))
	tt, ed := budgetTester(t, doc)
	at := doc.Text().paraStart(3) + 2
	doc.SetSelection(at, at)
	tt.Frame()
	c := step(tt, ed, func() { tt.Key(0, ui.KeyRight) })
	t.Log(c)
	if c.laid != 0 || c.painted != 1 || c.measured != 0 || c.made != 0 || c.nodes > 4 {
		t.Errorf("the caret moved in a paragraph: %v; want 1 painted, none laid out", c)
	}
	_, end := doc.Text().ParagraphRange(at)
	doc.SetSelection(end, end)
	tt.Frame()
	c = step(tt, ed, func() { tt.Key(0, ui.KeyRight) })
	if c.laid != 0 || c.painted != 2 || c.measured != 0 {
		t.Errorf("the caret moved to the next paragraph: %v; want 2 painted, none laid out", c)
	}
}

// A document of 100,000 paragraphs shows as one of a few: the paragraphs
// in view, and a couple beyond each edge, are laid out, painted and made
// rows.
func TestBudgetLongDocument(t *testing.T) {
	var ed *editor
	var tt *ui.Tester
	doc := NewDocument(longText(100000))
	c := counts{}
	func() {
		tt, ed = budgetTester(t, doc)
		s := tt.Stats()
		c = counts{laid: ed.stats.laid, painted: ed.stats.painted, made: s.Made, measured: s.Measured}
	}()
	// 400 DIPs of paragraphs of two lines or so: about a dozen in view.
	t.Log(c)
	if c.laid > 16 || c.painted > 16 || c.made > 20 {
		t.Errorf("the first frame of 100,000 paragraphs: %v", c)
	}
	// A scroll lays out and makes only the paragraphs coming into view.
	c = step(tt, ed, func() { tt.Scroll(ui.Point{X: 300, Y: 200}, 0, 60) })
	t.Log(c)
	if c.laid > 3 || c.made > 3 {
		t.Errorf("a scroll of 60 DIPs: %v", c)
	}
	// Far down: still only what shows.
	c = step(tt, ed, func() {
		n := doc.Text().Len()
		doc.SetSelection(n, n)
		tt.Frame()
	})
	t.Log(c)
	if c.laid > 16 || c.painted > 16 {
		t.Errorf("going to the end: %v", c)
	}
}

// A paragraph typed into grows a line: the paragraphs below move, and are
// painted where they go, but none is laid out anew.
func TestBudgetNewLine(t *testing.T) {
	doc := NewDocument(longText(1000))
	tt, ed := budgetTester(t, doc)
	_, end := doc.Text().ParagraphRange(0)
	doc.SetSelection(end, end)
	tt.Frame()
	c := step(tt, ed, func() { tt.Type("and a few more words that make the heading wrap onto another line") })
	t.Log(c)
	if c.laid != 1 {
		t.Errorf("a paragraph that grew: %v; want 1 laid out", c)
	}
	// Enter makes a paragraph: its row, and the one split.
	c = step(tt, ed, func() { tt.Key(0, ui.KeyEnter) })
	t.Log(c)
	if c.laid > 3 || c.made > 2 {
		t.Errorf("Enter: %v; want the two paragraphs and their neighbors' spacing laid out", c)
	}
}

// Formatting a word lays out its paragraph alone.
func TestBudgetFormat(t *testing.T) {
	doc := NewDocument(longText(1000))
	tt, ed := budgetTester(t, doc)
	at := doc.Text().paraStart(2)
	doc.SetSelection(at, at+9)
	tt.Frame()
	c := step(tt, ed, func() { tt.Key(ui.Cmd, ui.KeyB) })
	t.Log(c)
	if c.laid != 1 || c.painted != 1 {
		t.Errorf("⌘B on a word: %v; want its paragraph alone", c)
	}
}
