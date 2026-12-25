package editor

import (
	"bytes"
	"image"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestMinimapRunsPreserveIndentAndSemanticKinds(t *testing.T) {
	line := "  func main()"
	tokens := []Token{{End: 2, Kind: TokenText}, {End: 6, Kind: TokenKeyword}, {End: 7, Kind: TokenText}, {End: 11, Kind: TokenFunction}}
	semantic := []SemanticToken{{Start: 7, End: 11, Kind: TokenProperty}}
	got := minimapRuns(line, tokens, semantic, 0)
	want := []minimapRun{
		{text: "  ", kind: TokenText},
		{text: "func", kind: TokenKeyword},
		{text: " ", kind: TokenText},
		{text: "main", kind: TokenProperty},
		{text: "()", kind: TokenText},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Minimap runs = %#v, want %#v", got, want)
	}
}

// besideMinimap shows state's editor with a minimap at its right.
func besideMinimap(state *State) *tester {
	tt := newTester(func() {
		ui.Row().Style(fillStyle).Children(func() {
			View(state).Style(style.Grow(1), style.Height(style.Fill))
			Minimap(state).Style(style.Width(86), style.Height(style.Fill))
		})
	}, 400, 500)
	tt.Frame()
	return tt
}

// center is the middle of the minimap's row i of state's editor.
func center(t *testing.T, state *State, i int) ui.Point {
	t.Helper()
	m := state.ed.minimaps[0]
	if i >= len(m.rows) {
		t.Fatalf("the minimap has %d rows, not %d", len(m.rows), i+1)
	}
	return m.rows[i].el.Bounds().Center()
}

func TestMinimapRowsNavigate(t *testing.T) {
	state := &State{Buffer: NewBuffer("x\nlong")}
	tt := newTester(func() {
		Minimap(state).Style(style.Width(86))
	}, 320, 240)
	tt.Frame()
	m := state.ed.minimaps[0]
	if len(m.rows) < 2 {
		t.Fatalf("the minimap has %d rows", len(m.rows))
	}
	short, long := m.rows[0].el.Bounds(), m.rows[1].el.Bounds()
	if short.X != long.X || long.Y != short.Y+minimapRowStep {
		t.Fatalf("Minimap rows are not stacked and left-aligned: %+v, %+v", short, long)
	}
	p := long.Center()
	tt.ClickAt(p.X, p.Y)
	tt.Frame()
	if state.ScrollY() <= 0 {
		t.Fatal("clicking the Minimap did not reveal its document line")
	}
}

// Assistive technology reads the editor, not the minimap's picture of it,
// as VS Code hides its minimap.
func TestMinimapIsLeftOutOfAccessibility(t *testing.T) {
	state := &State{Buffer: NewBuffer(strings.Repeat("value\n", 200))}
	without := newTester(func() {
		ui.Row().Style(fillStyle).Children(func() {
			View(state).Style(style.Grow(1), style.Height(style.Fill))
		})
	}, 400, 500)
	without.Frame()
	want := len(without.AccessAll())
	tt := besideMinimap(&State{Buffer: NewBuffer(strings.Repeat("value\n", 200))})
	if got := len(tt.AccessAll()); got != want {
		for _, a := range tt.AccessAll() {
			t.Logf("%v %q at %v", a.Role, a.Name, a.Bounds)
		}
		t.Fatalf("with a minimap, assistive technology reads %d elements, %d without", got, want)
	}
}

func TestMinimapDragScrollsEditorContinuously(t *testing.T) {
	state := &State{Buffer: NewBuffer(strings.Repeat("value\n", 200))}
	tt := besideMinimap(state)
	p := center(t, state, 0)
	down := ui.Point{X: p.X, Y: p.Y + 48}
	tt.Press(p.X, p.Y)
	tt.Move(down.X, down.Y)
	tt.Frame()
	if state.ScrollY() == 0 {
		t.Fatal("dragging inside the Minimap did not scroll the editor before release")
	}
	during := state.ScrollY()
	tt.Release(down.X, down.Y)
	tt.Frame()
	if math.Abs(state.ScrollY()-during) > 0.01 {
		t.Fatalf("releasing a Minimap drag changed the scroll: during=%v after=%v", during, state.ScrollY())
	}
	tt.Tester.Scroll(down, 0, 36)
	if state.ScrollY() <= during {
		t.Fatal("scrolling over the Minimap did not reach the editor")
	}
	before := state.ScrollY()
	tt.ClickAt(p.X, p.Y)
	tt.Frame()
	if state.ScrollY() >= before {
		t.Fatalf("a click after a drag retained stale gesture state: scroll=%v", state.ScrollY())
	}
}

// A finger dragging down the minimap scrolls the editor, not a sheet or
// row around it that drags the same way.
func TestMinimapFingerInDraggable(t *testing.T) {
	state := &State{Buffer: NewBuffer(strings.Repeat("value\n", 200))}
	off := ui.NewSignal(ui.Point{})
	tt := newTester(func() {
		ui.Box().Style(fillStyle).Draggable(off, ui.DraggableOptions{Axis: style.Vertical}).Children(func() {
			ui.Row().Style(fillStyle).Children(func() {
				View(state).Style(style.Grow(1), style.Height(style.Fill))
				Minimap(state).Style(style.Width(86), style.Height(style.Fill))
			})
		})
	}, 400, 500)
	tt.Frame()
	p := center(t, state, 0)
	tt.FingerDown(p)
	for d := float32(3); d <= 60; d += 3 {
		tt.FingerMove(ui.Point{X: p.X, Y: p.Y + d})
	}
	tt.FingerUp(ui.Point{X: p.X, Y: p.Y + 60})
	tt.Frame()
	if state.ScrollY() == 0 || off.Peek() != (ui.Point{}) {
		t.Errorf("editor scrolled to %v, row moved %v, want a scroll and the row still", state.ScrollY(), off.Peek())
	}
}

func TestMinimapCancelEndsDrag(t *testing.T) {
	state := &State{Buffer: NewBuffer(strings.Repeat("value\n", 200))}
	tt := besideMinimap(state)
	p := center(t, state, 0)
	tt.Press(p.X, p.Y)
	tt.Move(p.X, p.Y+36)
	tt.Frame()
	// The window losing the keyboard cancels the press.
	tt.SetFocused(false)
	tt.Frame()
	if state.minimapDrag.active {
		t.Fatal("canceled Minimap drag remained active")
	}
	tt.SetFocused(true)
	before := state.ScrollY()
	tt.ClickAt(p.X, p.Y)
	tt.Frame()
	if state.ScrollY() >= before {
		t.Fatalf("click after cancellation retained stale drag state: %v", state.ScrollY())
	}
}

// The rows light from what the view shows now, and the blank that the
// view scrolled into below the text's end lights its own block at the
// bottom of the minimap, as VS Code's.
func TestMinimapBandAtTheEndOfTheText(t *testing.T) {
	ct := newEditorTest(t, "", strings.Repeat("line\n", 100))
	ed := &ct.st.ed
	rows := 40
	band := func() (first, top, last int) {
		all := minimapAllRows(ed)
		first = minimapFirst(ed, rows, all)
		top, last = minimapBand(ed, first, rows)
		return first, top, last
	}
	ct.st.SetScrollY(0)
	ct.tt.Frame()
	first, top, last := band()
	if first != 0 || top != 0 || last >= rows-1 {
		t.Fatalf("at the top: from line %d, rows %d..%d", first, top, last)
	}
	tall := last - top
	ct.st.SetScrollY(ed.scrollMax())
	ct.tt.Frame()
	first, top, last = band()
	// The blank scrolled into is lit as the text is: the block keeps its
	// height at the end.
	if last != rows-1 || last-top < tall-1 {
		t.Fatalf("at the end: from line %d, rows %d..%d, %d tall at the top", first, top, last, tall+1)
	}
}

// A short text is whole in the minimap; a longer one is a row for each
// line that fits, scrolling with the editor.
func TestMinimapShowsEveryLineInTurn(t *testing.T) {
	state := &State{Buffer: NewBuffer(strings.Repeat("value\n", 999))}
	tt := besideMinimap(state)
	m := state.ed.minimaps[0]
	fit := int((500 - 2*minimapPadY) / minimapRowStep)
	check := func(first int) {
		t.Helper()
		if len(m.rows) != fit || m.first != first {
			t.Fatalf("%d rows from line %d, want %d from %d", len(m.rows), m.first, fit, first)
		}
		for i, r := range m.rows {
			if r.line != first+i {
				t.Fatalf("row %d is of line %d", i, r.line)
			}
		}
	}
	check(0)
	state.SetScrollY(state.ed.scrollMax())
	tt.Frame()
	tt.Frame()
	check(minimapAllRows(&state.ed) - fit)
}

// A drag from the blank below the text keeps following the finger however
// far the text is above it.
func TestMinimapDragFromBlankFollowsTheFinger(t *testing.T) {
	state := &State{Buffer: NewBuffer(strings.Repeat("value\n", 3000))}
	tt := besideMinimap(state)
	state.SetScrollY(state.ed.scrollMax())
	tt.Frame()
	tt.Frame()
	m := state.ed.minimaps[0]
	if m.rows[len(m.rows)-1].line < state.Buffer.LineCount() {
		t.Fatal("no blank rows at the end of the text")
	}
	x, y := float32(357), float32(minimapPadY+len(m.rows)*minimapRowStep-1)
	tt.Press(x, y)
	was := state.ScrollY()
	for step := 1; step <= 4; step++ {
		tt.Move(x, y-float32(3*step))
		tt.Frame()
		now := state.ScrollY()
		if now >= was {
			t.Fatalf("the drag stopped following the finger at step %d: %v -> %v", step, was, now)
		}
		was = now
	}
	tt.Release(x, y-12)
}

// A click below the last row of the minimap, where no code is, takes the
// view to the end of the text and lights the rows that show it.
func TestMinimapClickBelowTheRowsGoesToTheEnd(t *testing.T) {
	state := &State{Buffer: NewBuffer(strings.Repeat("value\n", 100))}
	tt := besideMinimap(state)
	tt.ClickAt(357, 490)
	tt.Frame()
	want := max(0, state.ed.view.heights.total()-float64(state.ed.viewH))
	if state.ScrollY() != want {
		t.Fatalf("the click took the view to %v, want the end at %v", state.ScrollY(), want)
	}
	m := state.ed.minimaps[0]
	_, last := minimapBand(&state.ed, m.first, len(m.rows))
	if m.first+last != state.Buffer.LineCount()-1 {
		t.Fatalf("the end lights through line %d, want the last", m.first+last)
	}
}

// The rows painted follow the editor as it scrolls.
func TestMinimapLightsTheRowsInView(t *testing.T) {
	state := &State{Buffer: NewBuffer(strings.Repeat("value\n", 76*4))}
	tt := besideMinimap(state)
	m := state.ed.minimaps[0]
	if !m.rows[0].lit || m.rows[60].lit {
		t.Fatalf("at the top, row 0 lit %v and row 60 lit %v", m.rows[0].lit, m.rows[60].lit)
	}
	tt.Tester.Scroll(ui.Point{X: 100, Y: 100}, 0, 3000)
	tt.Frame()
	if m.rows[0].lit {
		t.Fatal("scrolled away, the first row stays lit")
	}
}

// A wrapped line has a row in the minimap for each it wraps to, and a
// folded line none.
func TestMinimapRowsAreTheEditorsRows(t *testing.T) {
	long := strings.Repeat("word ", 500)
	state := &State{Buffer: NewBuffer("short\n" + long + "\nlast"), SoftWrap: true}
	tt := besideMinimap(state)
	tt.Frame()
	ed := &state.ed
	wraps := ed.view.heights.wraps.rows(1)
	m := ed.minimaps[0]
	if wraps < 20 || len(m.rows) <= wraps {
		t.Fatalf("the long line wraps to %d rows, the minimap has %d", wraps, len(m.rows))
	}
	for i := range wraps {
		r := m.rows[1+i]
		if r.line != 1 || r.wrap != i || len(r.runs) == 0 {
			t.Fatalf("row %d is row %d of line %d, with %d runs", 1+i, r.wrap, r.line, len(r.runs))
		}
	}
	// A click on a row of the line brings that row to the top.
	tt.ClickAt(357, float32(minimapPadY+10*minimapRowStep+1))
	tt.Frame()
	if want := float64(ed.view.lineHeight) * 10; math.Abs(state.ScrollY()-want) > 0.01 {
		t.Fatalf("the click scrolled to %v, want %v", state.ScrollY(), want)
	}
}

func TestMinimapSkipsFoldedLines(t *testing.T) {
	ct := newEditorTest(t, "go", "func f() {\n\ta()\n\tb()\n}\nx\n")
	ed := &ct.st.ed
	rows := minimapAllRows(ed)
	ed.toggleFoldLine(0)
	ct.st.Refresh()
	ct.tt.Frame()
	ct.tt.Frame()
	if got := minimapAllRows(ed); got >= rows {
		t.Fatalf("folded, the minimap still has %d rows of %d", got, rows)
	}
}

func TestMinimapShownOfLongLine(t *testing.T) {
	if got := minimapShown("short"); got != "short" {
		t.Errorf("got %q", got)
	}
	long := "x" + strings.Repeat("界", 1000)
	got := minimapShown(long)
	if len(got) > 240 || len(got) < 237 || !strings.HasPrefix(long, got) || !strings.HasSuffix(got, "界") {
		t.Errorf("got %d bytes", len(got))
	}
}

// The tabs of a minimap are as wide as the editor's once TabSize changes.
func TestMinimapFollowsTheTabSize(t *testing.T) {
	source := strings.Repeat("\t\tvalue\n", 20)
	state := &State{Buffer: NewBuffer(source), TabSize: 2}
	tt := besideMinimap(state)
	before := tt.Image()
	state.TabSize = 8
	state.Refresh()
	tt.Frame()
	tt.Frame()
	got := tt.Image()
	want := besideMinimap(&State{Buffer: NewBuffer(source), TabSize: 8}).Image()
	// The minimap alone: the editor is at its left.
	minimap := func(img *image.RGBA) []byte {
		b := img.Bounds()
		b.Min.X = b.Max.X - b.Dx()*86/400
		var pix []byte
		for y := b.Min.Y; y < b.Max.Y; y++ {
			pix = append(pix, img.Pix[img.PixOffset(b.Min.X, y):img.PixOffset(b.Max.X-1, y)+4]...)
		}
		return pix
	}
	if bytes.Equal(minimap(before), minimap(want)) {
		t.Fatal("the tab size shows nowhere in the minimap")
	}
	if !bytes.Equal(minimap(got), minimap(want)) {
		t.Fatal("the minimap kept the tabs it had")
	}
}
