package editor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A binding reading the State's caret and version, and a diff's stats,
// follows the edits and the caret: an app's status bar.
func TestBindingsFollowTheEditor(t *testing.T) {
	st := &State{Buffer: NewBuffer("one\ntwo\n")}
	d := &DiffState{Old: NewBuffer("one\ntwo\n"), New: st.Buffer}
	runs := 0
	tt := ui.NewTester(func() {
		ui.Column().Style(fillStyle).Children(func() {
			View(st).Style(style.Width(style.Fill), style.Grow(1))
			ui.Text(func() string {
				runs++
				st.Version()
				p := st.CursorPos()
				added, deleted := d.Stats()
				return fmt.Sprintf("Ln %d, Col %d +%d -%d modified %v", p.Line+1, p.Col+1, added, deleted, st.Buffer.Modified())
			})
		})
	}, 500, 300)
	if !tt.HasText("Ln 1, Col 1 +0 -0 modified false") {
		t.Fatalf("the status shows %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: 200, Y: 5})
	tt.Type("x")
	if !tt.HasText("Ln 1, Col 5 +1 -1 modified true") {
		t.Fatalf("after typing, the status shows %q", tt.Texts())
	}
	before := runs
	// Painting, blinking and scrolling do not run it.
	tt.Advance(2 * blinkInterval)
	if runs != before {
		t.Fatalf("the status ran %d times as the caret blinked", runs-before)
	}
	tt.Key(0, ui.KeyDown)
	if !tt.HasText("Ln 2, Col 4 +1 -1 modified true") {
		t.Fatalf("after moving down, the status shows %q", tt.Texts())
	}
}

// A binding reading the State after the app set its text is not
// reported as writing a signal.
func TestBindingsAfterTheAppEdits(t *testing.T) {
	st := &State{Buffer: NewBuffer("one\ntwo\n")}
	d := &DiffState{Old: NewBuffer("one\ntwo\n"), New: st.Buffer}
	tt := ui.NewTester(func() {
		ui.Column().Style(fillStyle).Children(func() {
			View(st).Style(style.Width(style.Fill), style.Grow(1))
			ui.Text(func() string {
				added, deleted := d.Stats()
				return fmt.Sprintf("v%d +%d -%d", st.Version(), added, deleted)
			})
		})
	}, 500, 300)
	before := st.Buffer.Version()
	st.Buffer.Set("one\ntwo\nthree\n")
	tt.Frame()
	if want := fmt.Sprintf("v%d +1 -0", st.Buffer.Version()); st.Buffer.Version() == before || !tt.HasText(want) {
		t.Fatalf("after the app's edit, the status shows %q, want %q", tt.Texts(), want)
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Fatalf("the editor's own writes are reported: %v", w)
	}
}

// A binding reading Composing and MarkedRange follows a composition as it
// starts, changes and ends: a live preview keeping its markers meanwhile.
func TestBindingsFollowComposition(t *testing.T) {
	st := &State{Buffer: NewBuffer("ab")}
	tt := ui.NewTester(func() {
		ui.Column().Style(fillStyle).Children(func() {
			View(st).Style(style.Width(style.Fill), style.Grow(1))
			ui.Text(func() string {
				a, z, ok := st.MarkedRange()
				return fmt.Sprintf("composing %v %d-%d %v", st.Composing(), a, z, ok)
			})
		})
	}, 500, 300)
	tt.ClickAt(ui.Point{X: 200, Y: 5})
	if !tt.HasText("composing false 0-0 false") {
		t.Fatalf("before composing, the status shows %q", tt.Texts())
	}
	tt.Compose("ni", 2)
	if !tt.HasText("composing true 2-4 true") {
		t.Fatalf("composing, the status shows %q", tt.Texts())
	}
	tt.Compose("你", 1)
	if !tt.HasText("composing true 2-5 true") {
		t.Fatalf("after the composition changed, the status shows %q", tt.Texts())
	}
	tt.Type("你")
	if !tt.HasText("composing false 0-0 false") {
		t.Fatalf("after committing, the status shows %q", tt.Texts())
	}
	tt.Compose("x", 1)
	tt.Compose("", 0)
	if !tt.HasText("composing false 0-0 false") {
		t.Fatalf("after cancelling, the status shows %q", tt.Texts())
	}
}

// Bindings reading ScrollY, ScrollX, MaxScrollX and VisibleLines follow
// wheel scrolling, programmatic scrolling and viewport resizes, while
// bindings that only read text or selections do not re-run on pure scroll.
func TestBindingsFollowScrollAndViewport(t *testing.T) {
	var b strings.Builder
	longTail := strings.Repeat("abcdefghij", 12)
	for i := range 80 {
		fmt.Fprintf(&b, "line %02d %s\n", i, longTail)
	}
	st := &State{Buffer: NewBuffer(b.String()), SoftWrap: false}
	editRuns := 0
	scrollRuns := 0
	tt := ui.NewTester(func() {
		ui.Column().Style(fillStyle).Children(func() {
			View(st).Style(style.Width(style.Fill), style.Grow(1))
			ui.Text(func() string {
				editRuns++
				p := st.CursorPos()
				return fmt.Sprintf("edit v%d Ln %d", st.Version(), p.Line+1)
			})
			ui.Text(func() string {
				scrollRuns++
				first, last := st.VisibleLines()
				return fmt.Sprintf("scroll y=%.0f x=%.0f maxX=%.0f vis=%d..%d",
					st.ScrollY(), st.ScrollX(), st.MaxScrollX(), first, last)
			})
		})
	}, 400, 200)
	tt.Frame()

	first0, last0 := st.VisibleLines()
	maxX0 := st.MaxScrollX()
	if last0 <= first0 || maxX0 <= 0 {
		t.Fatalf("expected scrollable viewport, vis=%d..%d maxX=%.1f", first0, last0, maxX0)
	}
	if want := fmt.Sprintf("scroll y=0 x=0 maxX=%.0f vis=%d..%d", maxX0, first0, last0); !tt.HasText(want) {
		t.Fatalf("initial viewport status shows %q, want %q", tt.Texts(), want)
	}

	editBefore := editRuns
	// Vertical wheel scroll updates ScrollY and VisibleLines without
	// re-running the text/caret binding.
	tt.Scroll(ui.Point{X: 100, Y: 60}, 0, 120)
	tt.Frame()
	y1 := st.ScrollY()
	first1, last1 := st.VisibleLines()
	if y1 <= 0 || first1 <= first0 {
		t.Fatalf("vertical wheel scroll did not advance viewport: y=%.1f vis=%d..%d (was %d..%d)", y1, first1, last1, first0, last0)
	}
	if want := fmt.Sprintf("scroll y=%.0f x=0 maxX=%.0f vis=%d..%d", y1, st.MaxScrollX(), first1, last1); !tt.HasText(want) {
		t.Fatalf("after vertical wheel scroll, status shows %q, want %q", tt.Texts(), want)
	}
	if editRuns != editBefore {
		t.Fatalf("vertical scroll re-ran text/caret binding %d times", editRuns-editBefore)
	}

	// Horizontal wheel scroll updates ScrollX without re-running the
	// text/caret binding.
	tt.Scroll(ui.Point{X: 100, Y: 60}, 80, 0)
	tt.Frame()
	x1 := st.ScrollX()
	if x1 <= 0 {
		t.Fatalf("horizontal wheel scroll did not advance ScrollX: %.1f", x1)
	}
	if want := fmt.Sprintf("scroll y=%.0f x=%.0f maxX=%.0f vis=%d..%d", st.ScrollY(), x1, st.MaxScrollX(), first1, last1); !tt.HasText(want) {
		t.Fatalf("after horizontal wheel scroll, status shows %q, want %q", tt.Texts(), want)
	}
	if editRuns != editBefore {
		t.Fatalf("horizontal scroll re-ran text/caret binding %d times", editRuns-editBefore)
	}

	// Programmatic ScrollTo, SetScrollY and SetScrollX update the binding.
	st.ScrollTo(30)
	tt.Frame()
	first2, last2 := st.VisibleLines()
	if first2 < 25 {
		t.Fatalf("ScrollTo(30) landed at vis=%d..%d", first2, last2)
	}
	if want := fmt.Sprintf("scroll y=%.0f x=%.0f maxX=%.0f vis=%d..%d", st.ScrollY(), st.ScrollX(), st.MaxScrollX(), first2, last2); !tt.HasText(want) {
		t.Fatalf("after ScrollTo(30), status shows %q, want %q", tt.Texts(), want)
	}

	st.SetScrollY(0)
	st.SetScrollX(0)
	tt.Frame()
	first3, last3 := st.VisibleLines()
	if want := fmt.Sprintf("scroll y=0 x=0 maxX=%.0f vis=%d..%d", st.MaxScrollX(), first3, last3); !tt.HasText(want) {
		t.Fatalf("after SetScrollY(0)/SetScrollX(0), status shows %q, want %q", tt.Texts(), want)
	}

	// Resizing the viewport updates VisibleLines and MaxScrollX.
	tt.Resize(520, 320)
	tt.Frame()
	first4, last4 := st.VisibleLines()
	if last4 <= last3 {
		t.Fatalf("taller viewport did not show more lines: %d..%d vs %d..%d", first4, last4, first3, last3)
	}
	if want := fmt.Sprintf("scroll y=0 x=0 maxX=%.0f vis=%d..%d", st.MaxScrollX(), first4, last4); !tt.HasText(want) {
		t.Fatalf("after Resize, status shows %q, want %q", tt.Texts(), want)
	}

	// Caret blinking does not re-run the scroll binding.
	scrollBefore := scrollRuns
	tt.Advance(2 * blinkInterval)
	if scrollRuns != scrollBefore {
		t.Fatalf("caret blinking re-ran scroll binding %d times", scrollRuns-scrollBefore)
	}

	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Fatalf("scroll tracking reported owned writes: %v", w)
	}
}

// Programmatic selection and edit methods on State (GoTo, SetSelections,
// Select, Insert, Run) notify bindings following the editor, just as user
// input does.
func TestBindingsFollowProgrammaticStateChanges(t *testing.T) {
	st := &State{Buffer: NewBuffer("one\ntwo\nthree\n")}
	tt := ui.NewTester(func() {
		ui.Column().Style(fillStyle).Children(func() {
			View(st).Style(style.Width(style.Fill), style.Grow(1))
			ui.Text(func() string {
				p := st.CursorPos()
				s := st.Selection()
				return fmt.Sprintf("v%d Ln %d Col %d sel %d-%d %q",
					st.Version(), p.Line+1, p.Col+1, s.Anchor, s.Head, st.SelectedText())
			})
		})
	}, 500, 300)
	v0 := st.Buffer.Version()
	if want := fmt.Sprintf("v%d Ln 1 Col 1 sel 0-0 %q", v0, ""); !tt.HasText(want) {
		t.Fatalf("initial status shows %q, want %q", tt.Texts(), want)
	}

	st.GoTo(Pos{Line: 2, Col: 3})
	tt.Frame()
	if want := fmt.Sprintf("v%d Ln 3 Col 4 sel 11-11 %q", v0, ""); !tt.HasText(want) {
		t.Fatalf("after GoTo, status shows %q, want %q", tt.Texts(), want)
	}

	st.Select(4, 7)
	tt.Frame()
	if want := fmt.Sprintf("v%d Ln 2 Col 4 sel 4-7 %q", v0, "two"); !tt.HasText(want) {
		t.Fatalf("after Select, status shows %q, want %q", tt.Texts(), want)
	}

	st.SetSelections(Selection{Anchor: 0, Head: 3})
	tt.Frame()
	if want := fmt.Sprintf("v%d Ln 1 Col 4 sel 0-3 %q", v0, "one"); !tt.HasText(want) {
		t.Fatalf("after SetSelections, status shows %q, want %q", tt.Texts(), want)
	}

	if !st.Run(MoveDown) {
		t.Fatal("Run(MoveDown) returned false")
	}
	tt.Frame()
	if want := fmt.Sprintf("v%d Ln 2 Col 4 sel 7-7 %q", v0, ""); !tt.HasText(want) {
		t.Fatalf("after Run(MoveDown), status shows %q, want %q", tt.Texts(), want)
	}

	st.Insert("!")
	tt.Frame()
	v1 := st.Buffer.Version()
	if v1 == v0 {
		t.Fatal("Insert did not advance buffer version")
	}
	if want := fmt.Sprintf("v%d Ln 2 Col 5 sel 8-8 %q", v1, ""); !tt.HasText(want) {
		t.Fatalf("after Insert, status shows %q, want %q", tt.Texts(), want)
	}

	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Fatalf("programmatic state changes reported owned writes: %v", w)
	}
}

// Find selects its match, and a fold moves the caret out of the lines it
// hides: bindings following the selection see both.
func TestBindingsFollowFindAndFold(t *testing.T) {
	st := &State{Buffer: NewBuffer("import (\n\t\"a\"\n\t\"b\"\n)\nfunc a() {\n\tx := 1\n}\none two\n")}
	st.Buffer.SetLanguage(LanguageNamed("go"))
	tt := ui.NewTester(func() {
		ui.Column().Style(fillStyle).Children(func() {
			View(st).Style(style.Width(style.Fill), style.Grow(1))
			ui.Text(func() string {
				s := st.Selection()
				return fmt.Sprintf("sel %d-%d", s.Anchor, s.Head)
			})
		})
	}, 500, 300)

	st.Find("two")
	tt.Frame()
	if want := "sel 46-49"; !tt.HasText(want) {
		t.Fatalf("after Find, status shows %q, want %q", tt.Texts(), want)
	}

	// The caret in the body goes to the end of the line folding it.
	st.GoTo(Pos{Line: 5, Col: 2})
	tt.Frame()
	st.Fold(4)
	tt.Frame()
	if want := "sel 31-31"; !tt.HasText(want) {
		t.Fatalf("after Fold, status shows %q, want %q", tt.Texts(), want)
	}

	st.GoTo(Pos{Line: 1, Col: 2})
	tt.Frame()
	st.FoldImports()
	tt.Frame()
	if want := "sel 8-8"; !tt.HasText(want) {
		t.Fatalf("after FoldImports, status shows %q, want %q", tt.Texts(), want)
	}

	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Fatalf("find and fold reported owned writes: %v", w)
	}
}

// A diff refreshed in a view body, as a viewer whose options follow the
// view applies them, is not reported as writing a signal.
func TestDiffRefreshInABody(t *testing.T) {
	d := &DiffState{Old: NewBuffer("one\n"), New: NewBuffer("two\n")}
	show := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.DynamicOn(show.Get, func(on bool) {
			if !on {
				return
			}
			DiffView(d)
			d.Refresh()
			ui.Text(func() string {
				added, deleted := d.Stats()
				return fmt.Sprintf("+%d -%d", added, deleted)
			})
		})
	}, 400, 200)
	show.Set(false)
	tt.Frame()
	show.Set(true)
	tt.Frame()
	if !tt.HasText("+1 -1") {
		t.Fatalf("the stats show %q", tt.Texts())
	}
	if w := tt.OwnedWrites(); len(w) > 0 {
		t.Fatalf("the diff's own writes are reported: %v", w)
	}
}
