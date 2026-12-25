package editor

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// newScrollTest makes an editor of text in a window 600 by 400, with
// the keyboard, and renders its first frame.
func newScrollTest(text string) (*State, *tester) {
	st := &State{Buffer: NewBuffer(text)}
	tt := newTester(func() {
		focus(View(st).Style(fillStyle))
	}, 600, 400)
	tt.Frame()
	return st, tt
}

// scrolledRight scrolls the editor of st all the way right, failing when
// it does not scroll sideways.
func scrolledRight(t *testing.T, st *State, tt *tester) {
	t.Helper()
	if _, horizontal := st.ed.scrollbars(); !horizontal {
		t.Fatal("setup: expected a horizontal scrollbar")
	}
	tt.Scroll(250, 200, 10_000, 0)
	if st.ed.scrollX <= 0 || st.ed.scrollX != st.ed.maxScrollX() {
		t.Fatalf("setup: scrolled sideways to %v of %v", st.ed.scrollX, st.ed.maxScrollX())
	}
}

// fits fails unless the lines fit the editor again: no horizontal
// scroll bar, and the text at the left edge.
func fits(t *testing.T, st *State) {
	t.Helper()
	if _, horizontal := st.ed.scrollbars(); horizontal {
		t.Error("horizontal scrollbar is still enabled after the text fits")
	}
	if x := st.ed.scrollX; x != 0 {
		t.Errorf("horizontal offset = %v, want 0", x)
	}
}

// The reproduction of #2043: an app replacing a long line with a short
// one takes the horizontal scroll bar and offset away.
func TestHorizontalScrollbarAfterShortening(t *testing.T) {
	st := &State{Buffer: NewBuffer(strings.Repeat("x", 500))}
	tt := newTester(func() {
		View(st).Style(fillStyle)
	}, 600, 400)
	tt.Frame()

	if _, horizontal := st.ed.scrollbars(); !horizontal {
		t.Fatal("setup: expected a horizontal scrollbar")
	}
	tt.Scroll(250, 200, 10_000, 0)
	if st.ed.scrollX <= 0 {
		t.Fatal("setup: expected a positive horizontal offset")
	}

	st.Buffer.Set("short")
	tt.Frame()

	if _, horizontal := st.ed.scrollbars(); horizontal {
		t.Error("horizontal scrollbar is still enabled after the text fits")
	}
	if x := st.ed.scrollX; x != 0 {
		t.Errorf("horizontal offset = %v, want 0", x)
	}
}

// Deleting most of the widest line by typing takes the bar away too.
func TestHorizontalScrollbarAfterDeleting(t *testing.T) {
	st, tt := newScrollTest(strings.Repeat("x", 500) + "\nshort")
	scrolledRight(t, st, tt)
	st.Select(5, 500)
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	fits(t, st)
}

// A narrower line partly in view leaves the offset as far right as the
// widest line takes it, no farther.
func TestHorizontalScrollClampsToNarrowerLine(t *testing.T) {
	st, tt := newScrollTest(strings.Repeat("x", 500) + "\n" + strings.Repeat("y", 200))
	scrolledRight(t, st, tt)
	before := st.ed.scrollX
	st.Buffer.Edit(Edit{Start: 0, End: 500, Text: "x"})
	tt.Frame()
	if _, horizontal := st.ed.scrollbars(); !horizontal {
		t.Fatal("the line of 200 characters no longer scrolls sideways")
	}
	if m := st.ed.maxScrollX(); st.ed.scrollX != m || m <= 0 || m >= before {
		t.Errorf("horizontal offset = %v of %v, want the narrower line's end, short of %v", st.ed.scrollX, m, before)
	}
}

// longOutOfView is a text whose second line is wide and the others
// short, the wide line scrolled out of view.
func longOutOfView(t *testing.T) (*State, *tester) {
	t.Helper()
	st, tt := newScrollTest("first\n" + strings.Repeat("x", 500) + strings.Repeat("\nshort", 300))
	st.SetScrollY(st.LineTop(150))
	tt.Frame()
	if st.ed.shown[0] <= 1 {
		t.Fatal("setup: the long line is in view")
	}
	return st, tt
}

// Editing a line keeps the width of a long line out of view, which is
// still there: its scroll bar stays, with the caret on a short line.
func TestHorizontalScrollKeepsLinesOutOfView(t *testing.T) {
	st, tt := longOutOfView(t)
	at := st.Buffer.Offset(Pos{Line: 200})
	st.Select(at, at)
	tt.Frame()
	if _, horizontal := st.ed.scrollbars(); !horizontal {
		t.Fatal("setup: expected a horizontal scrollbar")
	}
	// An edit of another line, one of new lines above the long one, one
	// of lines between them, and one taking lines away.
	for _, e := range []Edit{
		{Start: st.Buffer.Offset(Pos{Line: 180}), Text: "z"},
		{Start: 0, Text: "a\nb\n"},
		{Start: st.Buffer.Offset(Pos{Line: 50}), Text: "c\nd\ne\n"},
		{Start: st.Buffer.Offset(Pos{Line: 10}), End: st.Buffer.Offset(Pos{Line: 40})},
	} {
		st.Buffer.Edit(e)
		tt.Frame()
		if _, horizontal := st.ed.scrollbars(); !horizontal {
			t.Fatalf("after %+v, no horizontal scrollbar, with the long line out of view", e)
		}
	}
	// The long line itself edited out of view: its width is not known,
	// and nothing in view scrolls sideways.
	long := strings.Index(st.Buffer.String(), strings.Repeat("x", 500))
	st.Buffer.Edit(Edit{Start: long, End: long + 500, Text: "x"})
	tt.Frame()
	fits(t, st)
}

// The caret on a long line scrolled out of view keeps the offset as an
// edit of another line goes by.
func TestHorizontalScrollKeepsOffsetOfCaretOutOfView(t *testing.T) {
	st, tt := newScrollTest(strings.Repeat("x", 500) + strings.Repeat("\nshort", 300))
	st.Select(60, 60)
	tt.Frame()
	tt.Scroll(250, 200, 300-st.ed.scrollX, 0)
	if st.ed.scrollX != 300 {
		t.Fatalf("setup: scrolled sideways to %v", st.ed.scrollX)
	}
	st.SetScrollY(st.LineTop(150))
	tt.Frame()
	at := st.Buffer.Offset(Pos{Line: 200})
	st.Buffer.Edit(Edit{Start: at, Text: "z"})
	tt.Frame()
	if st.ed.scrollX != 300 {
		t.Errorf("horizontal offset = %v after an edit of another line, want 300", st.ed.scrollX)
	}
}

// Scrolling sideways between an edit and the next frame keeps the range
// of the last frame, rather than the lines not laid out yet's.
func TestHorizontalScrollBetweenEditAndFrame(t *testing.T) {
	st, tt := newScrollTest(strings.Repeat("x", 500))
	scrolledRight(t, st, tt)
	before := st.ed.scrollX
	st.Buffer.Edit(Edit{Start: 500, Text: "y"})
	st.ensure()
	tt.Scroll(250, 200, -10, 0)
	if x := st.ed.scrollX; x < before-11 || x > before-9 {
		t.Errorf("horizontal offset = %v after scrolling 10 left of %v", x, before)
	}
}

// Another tab size makes lines of tabs narrower.
func TestHorizontalScrollAfterTabSize(t *testing.T) {
	st, tt := newScrollTest(strings.Repeat("\t", 60) + "x")
	st.TabSize = 8
	st.Refresh()
	tt.Frame()
	scrolledRight(t, st, tt)
	st.TabSize = 1
	st.Refresh()
	tt.Frame()
	fits(t, st)
}

// Taking a wide inlay away makes its line narrower.
func TestHorizontalScrollAfterInlay(t *testing.T) {
	st, tt := newScrollTest("short\nline")
	st.SetInlays([]Inlay{{Offset: 5, Text: strings.Repeat("x", 500)}})
	tt.Frame()
	scrolledRight(t, st, tt)
	st.SetInlays(nil)
	tt.Frame()
	fits(t, st)
}

// Setting inlays every frame forgets the widths of their lines alone: a
// long line out of view still scrolls sideways.
func TestHorizontalScrollInlaysEveryFrame(t *testing.T) {
	st, tt := longOutOfView(t)
	at := st.Buffer.Offset(Pos{Line: 160})
	for i := range 5 {
		st.SetInlays([]Inlay{{Offset: at, Text: strings.Repeat("i", i+1)}})
		tt.Frame()
		if _, horizontal := st.ed.scrollbars(); !horizontal {
			t.Fatalf("frame %d: no horizontal scrollbar, with the long line out of view", i)
		}
	}
}

// A replacement showing a long range as a few characters makes the line
// narrower.
func TestHorizontalScrollAfterReplacement(t *testing.T) {
	st, tt := newScrollTest(strings.Repeat("x", 500) + "\nshort")
	scrolledRight(t, st, tt)
	st.SetReplacements([]Replacement{{Start: 5, End: 500, Text: "…"}})
	tt.Frame()
	fits(t, st)
}

// A wider window brings the offset into its range.
func TestHorizontalScrollAfterWiderWindow(t *testing.T) {
	st, tt := newScrollTest(strings.Repeat("x", 100))
	scrolledRight(t, st, tt)
	tt.SetSize(2000, 400)
	fits(t, st)
}

// An edit lays out the lines in view again, not every line the editor
// measured: the widths it keeps are of a few lines, however many it
// laid out.
func TestHorizontalScrollEditCost(t *testing.T) {
	var b strings.Builder
	for i := range 2000 {
		b.WriteString(strings.Repeat("w", 100+i%300))
		b.WriteByte('\n')
	}
	st, tt := newScrollTest(b.String())
	for y := 0; y < 2000; y += 20 {
		st.SetScrollY(st.LineTop(y))
		tt.Frame()
	}
	if n := len(st.ed.view.measured.e); n > maxLineWidths {
		t.Fatalf("%d widths kept, want at most %d", n, maxLineWidths)
	}
	st.SetScrollY(st.LineTop(1000))
	tt.Frame()
	widest := st.ed.contentWidth()
	at := st.Buffer.Offset(Pos{Line: 1010})
	st.Select(at, at)
	tt.Frame()
	laid := st.ed.view.laidOut
	tt.Type("z")
	shown := st.ed.shown[1] - st.ed.shown[0] + 1
	if n := st.ed.view.laidOut - laid; n > 1 {
		t.Errorf("%d lines laid out after an edit, with %d in view: want the line edited", n, shown)
	}
	if w := st.ed.contentWidth(); w != widest {
		t.Errorf("content %v wide after an edit of a narrow line, want %v", w, widest)
	}
}

func TestLineWidths(t *testing.T) {
	var lw lineWidths
	lw.set(3, 100)
	lw.set(5, 300)
	lw.set(9, 200)
	lw.set(5, 250) // laid out again, the same text: as wide still
	if w := lw.widest(); w != 300 {
		t.Fatalf("widest %v, want 300", w)
	}
	// Two lines inserted at 4: 5 and 9 move to 7 and 11.
	lw.splice(4, 1, 3)
	lw.forget(7, 7)
	if w := lw.widest(); w != 200 {
		t.Fatalf("widest %v after the widest line was forgotten, want 200", w)
	}
	// Lines 10 to 12 taken away, 11 among them.
	lw.splice(10, 3, 1)
	if w := lw.widest(); w != 100 {
		t.Fatalf("widest %v after the lines were taken away, want 100", w)
	}
	lw.reset()
	if w := lw.widest(); w != 0 {
		t.Fatalf("widest %v after reset, want 0", w)
	}
	// Only the widest are kept.
	for i := range 3 * maxLineWidths {
		lw.set(i, float32(i))
	}
	if len(lw.e) != maxLineWidths {
		t.Fatalf("%d widths kept, want %d", len(lw.e), maxLineWidths)
	}
	for _, e := range lw.e {
		if e.line < 2*maxLineWidths {
			t.Fatalf("line %d kept, narrower than %d others", e.line, maxLineWidths)
		}
	}
}

// The reproduction of #2382: Shift turns a mouse's wheel sideways, as it
// does in scroll containers, both ways; the wheel alone still scrolls
// down, and a sideways or diagonal move with Shift keeps its own axes.
func TestShiftWheelScrollsSideways(t *testing.T) {
	st, tt := newScrollTest(strings.Repeat(strings.Repeat("x", 500)+"\n", 100))
	if _, horizontal := st.ed.scrollbars(); !horizontal {
		t.Fatal("setup: expected a horizontal scrollbar")
	}
	tt.HoldModifiers(ui.Shift)
	tt.Scroll(250, 200, 0, 60)
	if st.ed.scrollX != 60 || st.ed.scrollY != 0 {
		t.Fatalf("Shift and the wheel down scrolled to (%v, %v), want (60, 0)", st.ed.scrollX, st.ed.scrollY)
	}
	tt.Scroll(250, 200, 0, -20)
	if st.ed.scrollX != 40 || st.ed.scrollY != 0 {
		t.Errorf("Shift and the wheel up scrolled to (%v, %v), want (40, 0)", st.ed.scrollX, st.ed.scrollY)
	}
	tt.Scroll(250, 200, 10, 30)
	if st.ed.scrollX != 50 || st.ed.scrollY != 30 {
		t.Errorf("Shift and a diagonal move scrolled to (%v, %v), want (50, 30)", st.ed.scrollX, st.ed.scrollY)
	}
	tt.HoldModifiers(0)
	tt.Scroll(250, 200, 0, 30)
	if st.ed.scrollX != 50 || st.ed.scrollY != 60 {
		t.Errorf("the wheel alone scrolled to (%v, %v), want (50, 60)", st.ed.scrollX, st.ed.scrollY)
	}
}

func TestScrollXAndSetScrollX(t *testing.T) {
	st, tt := newScrollTest(strings.Repeat("x", 500))
	maxX := st.ed.maxScrollX()
	if maxX <= 0 {
		t.Fatalf("setup: maxScrollX = %v, want > 0", maxX)
	}
	if got := st.ScrollX(); got != 0 {
		t.Fatalf("initial ScrollX = %v, want 0", got)
	}
	if got := st.MaxScrollX(); got != maxX {
		t.Fatalf("MaxScrollX = %v, want %v", got, maxX)
	}

	st.SetScrollX(120)
	tt.Frame()
	if got := st.ScrollX(); got != 120 {
		t.Fatalf("SetScrollX(120) = %v, want 120", got)
	}

	st.SetScrollX(float32(math.NaN()))
	if got := st.ScrollX(); got != 120 {
		t.Fatalf("SetScrollX(NaN) changed ScrollX to %v, want 120", got)
	}

	st.SetScrollX(-20)
	if got := st.ScrollX(); got != 0 {
		t.Fatalf("SetScrollX(-20) = %v, want 0", got)
	}

	st.SetScrollX(1e9)
	tt.Frame()
	if got := st.ScrollX(); got != maxX {
		t.Fatalf("SetScrollX(1e9) = %v, want %v", got, maxX)
	}

	// SetScrollX overrides a pending horizontal reveal of the selections.
	st.Select(0, 0)
	st.SetScrollX(120)
	tt.Frame()
	if got := st.ScrollX(); got != 120 {
		t.Fatalf("SetScrollX after Select = %v, want 120", got)
	}

	// A selection change after SetScrollX in the same frame reveals horizontally again.
	st.Select(0, 0)
	st.SetScrollX(120)
	st.Select(0, 0)
	tt.Frame()
	if got := st.ScrollX(); got != 0 {
		t.Fatalf("Select after SetScrollX in same frame = %v, want 0", got)
	}
}

func TestSetScrollXSyncWithReplacementSettles(t *testing.T) {
	dst := &State{Buffer: NewBuffer("prefix [x] " + strings.Repeat("a", 100))}
	dst.SetReplacements([]Replacement{{
		Start: 7,
		End:   10,
		Width: 20,
		Content: func(box ui.Element, _ Replacement) {
			box.Children(func() { ui.Text("X") })
		},
	}})
	builds := 0
	tt := newTester(func() {
		builds++
		dst.SetScrollX(1000)
		View(dst).Style(fillStyle)
	}, 600, 400)
	tt.Frame()
	if tt.FramePending() {
		t.Fatalf("synced SetScrollX with visible replacement kept requesting frames (builds=%d)", builds)
	}
	if got, want := dst.ScrollX(), dst.ed.maxScrollX(); got != want || want <= 0 || want >= 1000 {
		t.Fatalf("ScrollX = %v, want maxScrollX %v (in (0, 1000))", got, want)
	}
	builds = 0
	tt.Frame()
	if tt.FramePending() || builds > 1 {
		t.Fatalf("subsequent synced frame did not settle in 1 build: builds=%d pending=%v", builds, tt.FramePending())
	}
}

func TestSetScrollXOnShrinkInSameFrame(t *testing.T) {
	for _, withReplacement := range []bool{false, true} {
		st := &State{Buffer: NewBuffer("prefix [x] " + strings.Repeat("a", 100))}
		if withReplacement {
			st.SetReplacements([]Replacement{{
				Start: 7,
				End:   10,
				Width: 20,
				Content: func(box ui.Element, _ Replacement) {
					box.Children(func() { ui.Text("X") })
				},
			}})
		}
		tt := newTester(func() {
			View(st).Style(fillStyle)
		}, 1200, 400)
		tt.Frame()
		if st.ed.maxScrollX() != 0 {
			t.Fatalf("withReplacement=%v: setup expected line to fit at 1200 DIP, maxScrollX=%v", withReplacement, st.ed.maxScrollX())
		}

		st.SetScrollX(120)
		tt.SetSize(500, 400)
		if got := st.ScrollX(); got != 120 {
			t.Errorf("withReplacement=%v: shrink 1200->500 with SetScrollX(120) = %v, want 120", withReplacement, got)
		}
		if tt.FramePending() {
			t.Errorf("withReplacement=%v: frame still pending after shrink", withReplacement)
		}
	}

	// Anchored overlays (popups, completions, hovers) rebuild when paint
	// restores scrollX after a same-frame shrink.
	st := &State{Buffer: NewBuffer(strings.Repeat("a", 120))}
	st.ShowPopup(40, func(panel ui.Element) {
		panel.Children(func() { ui.Text("popup-anchor") })
	})
	tt := newTester(func() {
		View(st).Style(fillStyle)
	}, 1200, 400)
	tt.Frame()
	before, ok := tt.Find("popup-anchor")
	if !ok {
		t.Fatal("setup: popup not rendered")
	}

	st.SetScrollX(120)
	tt.SetSize(500, 400)
	after, ok := tt.Find("popup-anchor")
	if !ok {
		t.Fatal("popup missing after shrink")
	}
	if want := before.X - 120; math.Abs(float64(after.X-want)) > 1 {
		t.Fatalf("popup X after shrink + SetScrollX(120) = %v, want ~%v (before=%v)", after.X, want, before.X)
	}
	if tt.FramePending() {
		t.Fatal("popup frame still pending after shrink")
	}
}

func TestSetScrollXKeepsVerticalReveal(t *testing.T) {
	for _, wrap := range []bool{false, true} {
		var b strings.Builder
		for i := range 120 {
			if i == 90 {
				b.WriteString(strings.Repeat("x", 500) + "\n")
				continue
			}
			b.WriteString("short\n")
		}
		st := &State{Buffer: NewBuffer(b.String()), SoftWrap: wrap}
		tt := newTester(func() {
			View(st).Style(fillStyle)
		}, 600, 400)
		tt.Frame()

		st.GoTo(Pos{Line: 90, Col: 400})
		st.SetScrollX(0)
		tt.Frame()

		first, last := st.VisibleLines()
		if first > 90 || last < 90 {
			t.Errorf("wrap=%v: GoTo(90) then SetScrollX(0) left visible lines [%d,%d]", wrap, first, last)
		}
		if got := st.ScrollX(); got != 0 {
			t.Errorf("wrap=%v: ScrollX = %v, want 0", wrap, got)
		}
	}
}

func TestSetScrollXUnmeasuredAndBufferSwitch(t *testing.T) {
	// Jump to an unmeasured long line and restore ScrollX in the same frame.
	var b strings.Builder
	for i := range 200 {
		if i == 150 {
			b.WriteString(strings.Repeat("x", 500) + "\n")
			continue
		}
		b.WriteString("short\n")
	}
	st, tt := newScrollTest(b.String())
	st.SetScrollY(st.LineTop(150))
	st.SetScrollX(120)
	tt.Frame()
	if got := st.ScrollX(); got != 120 {
		t.Fatalf("SetScrollY(unmeasured long line) + SetScrollX(120) = %v, want 120", got)
	}

	// Switch buffer and restore ScrollX before the new buffer is painted.
	st.Buffer = NewBuffer(strings.Repeat("y", 500))
	st.SetScrollX(120)
	tt.Frame()
	if got := st.ScrollX(); got != 120 {
		t.Fatalf("buffer switch + SetScrollX(120) = %v, want 120", got)
	}
}

func TestSetScrollXBeforeFirstFrameAndWrapped(t *testing.T) {
	st := &State{Buffer: NewBuffer(strings.Repeat("x", 500))}
	st.SetScrollX(120)
	tt := newTester(func() {
		View(st).Style(fillStyle)
	}, 600, 400)
	tt.Frame()
	if got := st.ScrollX(); got != 120 {
		t.Fatalf("ScrollX set before first frame = %v, want 120", got)
	}

	short := &State{Buffer: NewBuffer("short")}
	short.SetScrollX(120)
	ttShort := newTester(func() {
		View(short).Style(fillStyle)
	}, 600, 400)
	ttShort.Frame()
	if got := short.ScrollX(); got != 0 {
		t.Fatalf("short text ScrollX after first frame = %v, want 0", got)
	}

	wrapped := &State{Buffer: NewBuffer(strings.Repeat("x", 500)), SoftWrap: true}
	wrapped.SetScrollX(120)
	if got := wrapped.ScrollX(); got != 0 {
		t.Fatalf("SoftWrap SetScrollX = %v, want 0", got)
	}
}

// With its lines wrapped, an editor has nothing to scroll sideways: Shift
// and the wheel go on to the containers around it, which may.
func TestShiftWheelPassesOnWhenWrapped(t *testing.T) {
	st := &State{Buffer: NewBuffer(strings.Repeat(strings.Repeat("x", 500)+"\n", 100)), SoftWrap: true}
	tt := newTester(func() {
		ui.Box().Style(style.Overflow(style.ScrollX), style.Width(600), style.Height(400)).Children(func() {
			View(st).Style(style.Width(1200), style.Height(400), style.NoShrink(true))
		})
	}, 600, 400)
	tt.Frame()
	before := st.ed.root.Bounds().X
	tt.HoldModifiers(ui.Shift)
	tt.Scroll(250, 200, 0, 60)
	tt.HoldModifiers(0)
	tt.Frame()
	if x := st.ed.root.Bounds().X; st.ed.scrollY != 0 || x == before {
		t.Errorf("Shift and the wheel scrolled the editor to %v and its container by %v, want 0 and more", st.ed.scrollY, before-x)
	}
}

// MaxScrollX is 0 for lines that fit, for lines that wrap, and before
// the editor is laid out.
func TestMaxScrollXFitsAndWraps(t *testing.T) {
	if got := (&State{Buffer: NewBuffer(strings.Repeat("x", 500))}).MaxScrollX(); got != 0 {
		t.Fatalf("before a frame, MaxScrollX = %v, want 0", got)
	}
	if st, _ := newScrollTest("short"); st.MaxScrollX() != 0 {
		t.Fatalf("a short line: MaxScrollX = %v, want 0", st.MaxScrollX())
	}
	st, tt := newScrollTest(strings.Repeat("x ", 500))
	if st.MaxScrollX() <= 0 {
		t.Fatalf("setup: a long line's MaxScrollX = %v", st.MaxScrollX())
	}
	st.SoftWrap = true
	tt.Frame()
	if got := st.MaxScrollX(); got != 0 {
		t.Fatalf("wrapped: MaxScrollX = %v, want 0", got)
	}
}

// Carets out of view still measure their lines. A long line's last piece
// may shape wider than the advances that laid it out; a shaped line's
// layout must also stay in the shape cache for the next frame.
func TestHorizontalScrollMeasuresOffscreenCarets(t *testing.T) {
	const tail = "独特的HanLatin宽度"
	long := strings.Repeat("x", pieceBytes) + tail
	st, _ := newScrollTest(strings.Repeat("ordinary\n", 180) + long + "\nuniquely shaped ASCII caret")
	ed := &st.ed
	v := &ed.view
	if ed.shown[1] >= 180 {
		t.Fatal("setup: the long line is in view")
	}
	l := v.line(180)
	p := &l.rows[0].pieces[len(l.rows[0].pieces)-1]
	if p.l != nil || l.disp[p.from:p.to] != tail {
		t.Fatal("setup: expected an unshaped final piece")
	}
	width, scroll := l.width, st.MaxScrollX()
	warm := v.line(181).rows[0].pieces[0].l
	if warm == nil {
		t.Fatal("setup: expected a shaped ASCII line")
	}
	// Simulate the extra Han/Latin spacing of a text engine.
	useShaper(t, func(sys *text.System, params text.Params) *text.Layout {
		lay := sys.Shape(params)
		if params.Text == tail {
			out := *lay
			out.Width += 2000
			return &out
		}
		return lay
	})
	var sels []Selection
	for n := 1; n <= maxScrollbarCarets; n++ {
		off := v.text.LineStart(n)
		sels = append(sels, Selection{off, off})
	}
	for _, n := range []int{180, 181} {
		off := v.text.LineEnd(n)
		sels = append(sels, Selection{off, off})
	}
	// The primary caret remains visible.
	st.SetSelections(append(sels, Selection{})...)
	ed.caretsOn = true
	v.shaped.endFrame()
	v.shaped.endFrame()
	ed.overlayKey()
	if p.l == nil || l.width <= width || st.MaxScrollX() <= scroll {
		t.Fatalf("offscreen line width %v → %v, scroll limit %v → %v", width, l.width, scroll, st.MaxScrollX())
	}
	if v.shaped.cur[shapeKey{warm.Params.Text, warm.Params.Spans}] != warm {
		t.Fatal("offscreen ASCII caret did not retain its shape")
	}
}
