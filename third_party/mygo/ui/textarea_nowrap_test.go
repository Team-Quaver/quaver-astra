package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/scene"

	"github.com/egoist/mygo/style"
)

// noWrapURLs is a list of URLs, one a line, the first far wider than a
// text area 300 DIPs wide.
var noWrapURLs = "https://example.com/" + strings.Repeat("a-long-path/", 30) + "end\nhttps://example.org/short\nlast"

// noWrapArea shows s in a text area 300×120, NoWrap or not, and returns
// its Tester, its value and its editor.
func noWrapArea(t *testing.T, s string, noWrap bool) (*Tester, *Signal[string], *textEdit) {
	t.Helper()
	v := NewSignal(s)
	tt := NewTester(func() {
		TextArea(v).Label("area").Style(style.Width(300), style.Height(120), style.NoWrap(noWrap))
	}, 400, 300)
	return tt, v, editOf(t, tt, "area")
}

// lineRows returns how many lines paragraph k is laid out on.
func lineRows(ed *textEdit, k int) int { return len(ed.layoutOf(k).Lines) }

// TestTextAreaNoWrapKeepsLines checks that a NoWrap text area keeps a line
// wider than it on one row, where a text area wraps it by default, and
// scrolls sideways, with a scroll bar along its bottom.
func TestTextAreaNoWrapKeepsLines(t *testing.T) {
	_, _, wrapped := noWrapArea(t, noWrapURLs, false)
	if rows := lineRows(wrapped, 0); rows < 2 {
		t.Fatalf("a text area wraps a long line by default: %d rows", rows)
	}
	if lo, hi := wrapped.extentX(wrapped.viewW); wrapped.noWrap || lo != 0 || hi != wrapped.viewW {
		t.Errorf("a text area that wraps scrolls sideways, over %v to %v", lo, hi)
	}
	tt, _, ed := noWrapArea(t, noWrapURLs, true)
	for k := range ed.paras {
		if rows := lineRows(ed, k); rows != 1 {
			t.Errorf("NoWrap: line %d on %d rows, want one", k, rows)
		}
	}
	if lo, hi := ed.extentX(ed.viewW); hi-lo <= ed.viewW || ed.scrollX != 0 {
		t.Errorf("NoWrap: scrolled to %v of %v to %v sideways, want 0 of more than %v", ed.scrollX, lo, hi, ed.viewW)
	}
	// A scroll bar along the bottom, as wide as the view shows of the
	// lines.
	r := box(t, tt, "area")
	found := false
	for _, op := range tt.scene().Ops {
		if op.Kind == scene.OpFill && op.Rect.H == 6 && op.Rect.W > 6 && op.Rect.Y > r.Y+r.H-12 {
			found = true
		}
	}
	if !found {
		t.Error("NoWrap: no scroll bar along the bottom")
	}
}

// TestTextAreaNoWrapCaretInView moves the caret to the end of a long line
// of a NoWrap text area and back, and checks that it stays in view, the
// area scrolling sideways with it, and that a press hits the rune shown
// under the pointer once scrolled.
func TestTextAreaNoWrapCaretInView(t *testing.T) {
	s := noWrapURLs
	tt, v, ed := noWrapArea(t, s, true)
	r := box(t, tt, "area")
	l, top, _, _ := tt.e.style(ed.id).edges()
	inView := func(what string) {
		t.Helper()
		x, _, _ := ed.caretXY(ed.caret)
		if at := x - ed.scrollX; at < 0 || at > ed.viewW {
			t.Errorf("%s: the caret at %v is out of the view %v wide (scrolled %v)", what, at, ed.viewW, ed.scrollX)
		}
		c := ed.inputState().Caret
		if float32(c.X) < r.X || float32(c.X) > r.X+r.W {
			t.Errorf("%s: input methods see the caret at %v, out of %v", what, c, r)
		}
	}
	tt.ClickAt(Point{r.X + 20, r.Y + 20})
	tt.Key(Ctrl, KeyHome)
	if ed.caret != 0 || ed.scrollX != 0 {
		t.Fatalf("at the start, caret %d scrolled %v", ed.caret, ed.scrollX)
	}
	tt.Key(0, KeyEnd)
	end := strings.IndexByte(s, '\n')
	if ed.caret != end {
		t.Fatalf("End took the caret to %d, want the line's end %d", ed.caret, end)
	}
	if ed.scrollX <= 0 {
		t.Fatalf("at the end of the long line the area scrolled %v", ed.scrollX)
	}
	inView("the line's end")
	if lineRows(ed, 0) != 1 {
		t.Error("the long line wrapped")
	}

	// A press hits what the view shows, scrolled.
	lay := ed.layoutOf(0)
	want := lay.IndexAt(100+ed.scrollX, 5)
	if unscrolled := lay.IndexAt(100, 5); want == unscrolled {
		t.Fatalf("the view is not scrolled far enough to tell: rune %d", want)
	}
	at := Point{r.X + l + 100, r.Y + top + 5}
	tt.ClickAt(at)
	if ed.caret != want || ed.anchor != want {
		t.Errorf("a press at 100 DIPs in hit rune %d-%d, want %d", ed.anchor, ed.caret, want)
	}
	if b, _, ok := ed.BoundsForRange(TextInputRange{Start: want, End: want}); !ok || abs32(b.X-(l+100)) > 8 {
		t.Errorf("the caret's bounds are at %v, want by the press at %v", b, l+100)
	}
	if i, ok := ed.IndexForPoint(Point{l + 100, top + 5}); !ok || i != want {
		t.Errorf("IndexForPoint at the press: %d, want %d", i, want)
	}

	// The line's start takes the view back with the caret.
	tt.Key(0, KeyHome)
	if ed.caret != 0 || ed.scrollX != 0 {
		t.Errorf("Home: caret %d, scrolled %v", ed.caret, ed.scrollX)
	}
	// Down and up keep to the lines: the second is short, and the view
	// follows the caret to it.
	tt.Key(0, KeyEnd)
	tt.Key(0, KeyDown)
	if k := ed.paraOf(ed.caret); k != 1 {
		t.Fatalf("Down went to line %d", k)
	}
	inView("Down")
	// Typing at the end of the long line keeps the caret in view.
	tt.Key(0, KeyUp)
	tt.Key(0, KeyEnd)
	tt.Type(strings.Repeat("x", 40))
	inView("typing")
	if lineRows(ed, 0) != 1 || !strings.Contains(v.Peek(), strings.Repeat("x", 40)) {
		t.Error("typing wrapped the long line, or did not type")
	}
	// An input method's composition at the end shows too.
	tt.Compose(strings.Repeat("か", 20), 20)
	inView("composing")
}

// TestTextAreaNoWrapWheel scrolls a NoWrap text area sideways with a
// touchpad, and with Shift and a mouse's wheel.
func TestTextAreaNoWrapWheel(t *testing.T) {
	tt, _, ed := noWrapArea(t, noWrapURLs, true)
	r := box(t, tt, "area")
	in := Point{r.X + 50, r.Y + 50}
	tt.Scroll(in, 120, 0)
	if ed.scrollX != 120 {
		t.Fatalf("the touchpad scrolled %v, want 120", ed.scrollX)
	}
	// The wheel turned sideways by Shift.
	tt.HoldModifiers(Shift)
	tt.Scroll(in, 0, 60)
	tt.HoldModifiers(0)
	if ed.scrollX != 180 || ed.scrollY != 0 {
		t.Errorf("Shift and the wheel scrolled to %v, %v, want 180, 0", ed.scrollX, ed.scrollY)
	}
	// As far as the long line goes, with room for the caret after it.
	tt.Scroll(in, 1e6, 0)
	lay := ed.layoutOf(0)
	cw := tt.e.textStyleOf(ed.id)
	if want := lay.Width + cw.caretWidth() - ed.viewW; abs32(ed.scrollX-want) > 0.5 {
		t.Errorf("scrolled to the end at %v, want %v", ed.scrollX, want)
	}
	// The press hits the text under it, and the caret stays where it is
	// in view: the view does not jump back.
	at := ed.scrollX
	l, top, _, _ := tt.e.style(ed.id).edges()
	tt.ClickAt(Point{r.X + l + 10, r.Y + top + 5})
	if ed.scrollX != at {
		t.Errorf("a press moved the view from %v to %v", at, ed.scrollX)
	}
	if want := lay.IndexAt(at+10, 5); ed.caret != want {
		t.Errorf("the press hit rune %d, want %d", ed.caret, want)
	}
}

// TestTextAreaNoWrapDrag selects past the right side of a NoWrap text
// area: the view scrolls along, frame after frame while the pointer stays
// out, and the selection follows it; letting go stops it.
func TestTextAreaNoWrapDrag(t *testing.T) {
	tt, _, ed := noWrapArea(t, noWrapURLs, true)
	r := box(t, tt, "area")
	l, top, _, _ := tt.e.style(ed.id).edges()
	y := r.Y + top + 5
	tt.PressButton(Point{r.X + l + 1, y}, 0, 1)
	tt.MoveTo(Point{r.X + r.W + 20, y})
	first := ed.scrollX
	if first <= 0 {
		t.Fatalf("a drag past the right side did not scroll: %v", first)
	}
	tt.Advance(100 * time.Millisecond)
	if ed.scrollX <= first {
		t.Errorf("with the pointer still out, the view stayed at %v", ed.scrollX)
	}
	tt.ReleaseButton(Point{r.X + r.W + 20, y}, 0)
	if a, z := ed.sel(); a != 0 || z <= 0 {
		t.Errorf("the drag selected %d-%d", a, z)
	}
	x, _, _ := ed.caretXY(ed.caret)
	if at := x - ed.scrollX; at < 0 || at > ed.viewW {
		t.Errorf("the selection's end at %v is out of view", at)
	}
	stopped := ed.scrollX
	tt.Advance(100 * time.Millisecond)
	if ed.scrollX != stopped {
		t.Error("let go, it goes on scrolling")
	}
}

// TestTextAreaNoWrapRTL scrolls a NoWrap text area laid out right to left,
// whose long line starts at its right and goes past its left: the view
// shows its start, and scrolls left to its end.
func TestTextAreaNoWrapRTL(t *testing.T) {
	v := NewSignal(strings.Repeat("שלום עולם ", 40) + "\nקצר")
	tt := NewTester(func() {
		TextArea(v).Label("area").Style(style.Width(300), style.Height(120), style.NoWrap(true))
	}, 400, 300)
	tt.SetDirection(RightToLeft)
	tt.Frame()
	ed := editOf(t, tt, "area")
	lay := ed.layoutOf(0)
	if len(lay.Lines) != 1 || lay.Lines[0].X >= 0 {
		t.Fatalf("the long line is laid out %v, want one line going past the left", lay.Lines)
	}
	if lo, _ := ed.extentX(ed.viewW); ed.scrollX != 0 || lo >= 0 {
		t.Fatalf("the view starts scrolled %v of %v, want at the start", ed.scrollX, lo)
	}
	// Scrolling toward the end goes left.
	r := box(t, tt, "area")
	tt.Scroll(Point{r.X + 50, r.Y + 50}, -100, 0)
	if ed.scrollX != -100 {
		t.Errorf("scrolled left to %v, want -100", ed.scrollX)
	}
	_, top, _, _ := tt.e.style(ed.id).edges()
	tt.ClickAt(Point{r.X + r.W - 20, r.Y + top + 5})
	tt.Key(0, KeyEnd) // the end of the line, at its left
	x, _, _ := ed.caretXY(ed.caret)
	if at := x - ed.scrollX; at < 0 || at > ed.viewW || ed.scrollX != lay.Lines[0].X {
		t.Errorf("at the end, the caret at %v of the view scrolled %v, want %v", at, ed.scrollX, lay.Lines[0].X)
	}
}

// TestTextAreaNoWrapBuffer checks that a text area of a TextBuffer keeps
// its lines whole and scrolls sideways too, its NoWrap beside a Text's.
func TestTextAreaNoWrapBuffer(t *testing.T) {
	buf := NewTextBuffer(noWrapURLs)
	tt := NewTester(func() {
		Text("label").Style(style.NoWrap(true))
		TextAreaBuffer(buf).Label("area").Style(style.Width(300), style.Height(120), style.NoWrap(true))
	}, 400, 300)
	ed := editOf(t, tt, "area")
	if lo, hi := ed.extentX(ed.viewW); !ed.noWrap || hi-lo <= ed.viewW || lineRows(ed, 0) != 1 {
		t.Errorf("a NoWrap buffer area does not scroll sideways: its lines reach %v to %v, in %v", lo, hi, ed.viewW)
	}
}

// TestTextAreaNoWrapEditsExtent checks that edits which add and remove
// paragraphs keep each paragraph's extent with it: the area scrolls as
// far sideways as an area built afresh with the same text.
func TestTextAreaNoWrapEditsExtent(t *testing.T) {
	long := strings.Repeat("wide ", 40)
	tt, v, ed := noWrapArea(t, "a\n"+long+"\nb\nc", true)
	check := func(what string) {
		t.Helper()
		tt.Frame()
		_, _, fresh := noWrapArea(t, v.Peek(), true)
		lo, hi := ed.extentX(ed.viewW)
		flo, fhi := fresh.extentX(fresh.viewW)
		if lo != flo || hi != fhi {
			t.Errorf("%s: scrolls over %v to %v sideways, an area built afresh %v to %v", what, lo, hi, flo, fhi)
		}
	}
	r := box(t, tt, "area")
	tt.ClickAt(Point{r.X + 20, r.Y + 10})
	tt.Key(Ctrl, KeyHome)
	tt.Key(0, KeyEnd)
	tt.Key(0, KeyEnter) // a paragraph after "a"
	tt.Key(0, KeyEnter)
	check("two paragraphs added before the wide one")
	tt.Key(0, KeyBackspace)
	tt.Key(0, KeyBackspace)
	check("removed again")
	tt.Key(0, KeyDown)
	tt.Key(0, KeyHome)
	for range 20 {
		tt.Key(Shift, KeyRight)
	}
	tt.Key(0, KeyBackspace) // the wide one narrower
	check("the widest paragraph narrowed")
	tt.Key(Cmd, KeyA)
	tt.Key(0, KeyBackspace)
	check("all deleted")
	if lo, hi := ed.extentX(ed.viewW); lo != 0 || hi != ed.viewW || ed.scrollX != 0 {
		t.Errorf("an empty area scrolls over %v to %v, at %v, in a view %v wide", lo, hi, ed.scrollX, ed.viewW)
	}
}

// TestTextAreaDragScrollsDown selects past the bottom of a text area: the
// view scrolls down along, frame after frame, as sideways.
func TestTextAreaDragScrollsDown(t *testing.T) {
	tt, _, ed := noWrapArea(t, strings.Repeat("line\n", 50), false)
	r := box(t, tt, "area")
	tt.PressButton(Point{r.X + 10, r.Y + 10}, 0, 1)
	tt.MoveTo(Point{r.X + 10, r.Y + r.H + 20})
	first := ed.scrollY
	if first <= 0 {
		t.Fatalf("a drag past the bottom did not scroll: %v", first)
	}
	tt.Advance(100 * time.Millisecond)
	if ed.scrollY <= first {
		t.Errorf("with the pointer still out, the view stayed at %v", ed.scrollY)
	}
	tt.ReleaseButton(Point{r.X + 10, r.Y + r.H + 20}, 0)
	if _, y, h := ed.caretXY(ed.caret); y+h < ed.scrollY || y > ed.scrollY+ed.viewH {
		t.Errorf("the selection's end at %v is out of the view from %v", y, ed.scrollY)
	}
}
