package editor

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// swipe drags a finger from p by dx and dy, and lifts it once it rested.
func swipe(tt *tester, p ui.Point, dx, dy float32) {
	const n = 10
	tt.FingerDown(p)
	for i := float32(1); i <= n; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(ui.Point{X: p.X + dx*i/n, Y: p.Y + dy*i/n})
	}
	tt.Advance(time.Second)
	tt.FingerUp(ui.Point{X: p.X + dx, Y: p.Y + dy})
	tt.Frame()
}

// A finger scrolls the editor both ways, selecting nothing and leaving
// the caret. A tap places the caret, and a finger held chooses a word.
func TestFingerScrollsEditor(t *testing.T) {
	st := &State{Buffer: NewBuffer(strings.Repeat("some words "+strings.Repeat("x", 100)+"\n", 200))}
	tt := newTester(func() { View(st).Style(fillStyle) }, 300, 400)
	tt.Frame()
	if !tt.SurfaceScrollsAt(ui.Point{X: 150, Y: 300}, -20) {
		t.Error("a native sheet around it takes a finger going up")
	}
	stWide := &State{Buffer: st.Buffer}
	ttWide := newTester(func() { View(stWide).Style(fillStyle) }, 400, 200)
	ttWide.Frame()
	if !ttWide.SurfaceScrollsAt(ui.Point{X: 200, Y: 100}, -20) || !ttWide.SurfaceScrollsAt(ui.Point{X: 200, Y: 100}, 20) {
		t.Error("a native sheet around a wide editor takes vertical drags")
	}
	swipe(tt, ui.Point{X: 150, Y: 300}, 0, -200)
	if y := st.ScrollY(); y < 150 || y > 200 {
		t.Errorf("a finger going up 200 scrolled down %v", y)
	}
	swipe(tt, ui.Point{X: 250, Y: 200}, -150, 0)
	if x := st.ScrollX(); x < 100 || x > 150 {
		t.Errorf("a finger going left 150 scrolled across %v", x)
	}
	if sel := st.Selection(); sel != (Selection{}) {
		t.Errorf("scrolling selected %v", sel)
	}
	swipe(tt, ui.Point{X: 100, Y: 200}, 200, 0)
	if x := st.ScrollX(); x != 0 {
		t.Errorf("a finger going back scrolled to %v, want 0", x)
	}

	p := ui.Point{X: st.TextX() + 5, Y: 200}
	tt.FingerDown(p)
	tt.FingerUp(p)
	tt.Frame()
	if st.Cursor() == 0 || st.SelectedText() != "" {
		t.Errorf("a tap placed the caret at %d, selecting %q", st.Cursor(), st.SelectedText())
	}
	tt.FingerDown(p)
	tt.Advance(time.Second)
	tt.FingerUp(p)
	tt.Frame()
	if got := st.SelectedText(); got != "some" {
		t.Errorf("a finger held chose %q, want some", got)
	}
}

// A finger over an editor as high as its lines scrolls what is around it.
func TestFingerScrollsAroundFitContent(t *testing.T) {
	st := &State{Buffer: NewBuffer(strings.Repeat("line\n", 20)), FitContent: true}
	scroll := ui.NewScrollState()
	tt := newTester(func() {
		ui.ScrollView().TrackScroll(scroll).Style(fillStyle).Children(func() {
			View(st)
			ui.Box().Style(style.Height(1000), style.NoShrink(true))
		})
	}, 300, 400)
	tt.Frame()
	swipe(tt, ui.Point{X: 150, Y: 200}, 0, -100)
	if y := scroll.Y(); y < 50 || y > 100 || st.Selection() != (Selection{}) {
		t.Errorf("a finger going up 100 scrolled %v and selected %v", y, st.Selection())
	}
}

// Read-only editor.View and default read-only DiffView expose draggable
// touch selection handles and hold-to-drag selection without activating
// the system IME or allowing edits.
func TestTouchReadOnlyEditorHandlesAndHoldDrag(t *testing.T) {
	const src = "alpha beta gamma delta\n"
	st := &State{Buffer: NewBuffer(src), ReadOnly: true}
	tt := newTester(func() { View(st).Style(fillStyle) }, 390, 200)
	tt.Frame()

	// 1. Hold-and-drag without lifting extends selection by word.
	p := ui.Point{X: st.TextX() + 10, Y: 10}
	to := ui.Point{X: st.TextX() + 100, Y: 10}
	tt.FingerDown(p)
	tt.Advance(600 * time.Millisecond)
	tt.FingerMove(to)
	if _, ok := tt.Magnifier(); !ok {
		t.Error("no magnifier while hold-dragging read-only editor")
	}
	tt.FingerUp(to)
	tt.Frame()
	if got := st.SelectedText(); got == "alpha" || !strings.HasPrefix(got, "alpha ") {
		t.Fatalf("hold-drag on read-only editor selected %q, want extended selection", got)
	}
	if active, _ := tt.TextInputActive(); active {
		t.Error("read-only editor activated input methods")
	}
	if tt.TextInputState().Client != nil {
		t.Error("read-only editor exposed a platform IME client")
	}

	// 2. Clear selection and long-press a word, then drag its end handle.
	clear := ui.Point{X: st.TextX() + 10, Y: 100}
	tt.FingerDown(clear)
	tt.FingerUp(clear)
	tt.Frame()
	tt.FingerDown(p)
	tt.Advance(600 * time.Millisecond)
	tt.FingerUp(p)
	tt.Frame()
	if got := st.SelectedText(); got != "alpha" {
		t.Fatalf("long-press selected %q, want alpha", got)
	}
	b, _, ok := st.ed.BoundsForRange(ui.TextInputRange{Start: 5, End: 5})
	if !ok {
		t.Fatal("no bounds for end of alpha")
	}
	endHandle := ui.Point{X: b.X, Y: b.Y + b.H}
	tt.FingerDown(endHandle)
	dragTo := ui.Point{X: endHandle.X + 80, Y: endHandle.Y}
	tt.FingerMove(dragTo)
	if _, ok := tt.Magnifier(); !ok {
		t.Error("no magnifier while dragging read-only editor handle")
	}
	tt.FingerUp(dragTo)
	tt.Frame()
	if got := st.SelectedText(); got == "alpha" || !strings.HasPrefix(got, "alpha ") {
		t.Fatalf("handle drag on read-only editor selected %q, want extended selection", got)
	}
	tt.Type("MUTATED")
	if st.Buffer.String() != src {
		t.Errorf("read-only editor buffer mutated to %q", st.Buffer.String())
	}
}

func TestTouchReadOnlyDiffViewHandles(t *testing.T) {
	d := &DiffState{
		Old:    NewBuffer("alpha beta gamma\n"),
		New:    NewBuffer("alpha beta delta\n"),
		Layout: DiffSplit,
	}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 600, 200)
	tt.Frame()
	tt.Frame()
	ed := &d.eds[0]
	r := ed.root.LayoutBounds()
	b0, _, ok := ed.BoundsForRange(ui.TextInputRange{Start: 1, End: 1})
	if !ok {
		t.Fatal("no bounds for alpha in DiffView")
	}
	p := ui.Point{X: r.X + b0.X + 2, Y: r.Y + b0.Y + b0.H/2}
	tt.FingerDown(p)
	tt.Advance(600 * time.Millisecond)
	tt.FingerUp(p)
	tt.Frame()
	if got := ed.selectedText(); got != "alpha" {
		t.Fatalf("long-press on read-only diff side selected %q, want alpha", got)
	}
	if active, _ := tt.TextInputActive(); active {
		t.Error("read-only DiffView activated input methods")
	}
	b, _, ok := ed.BoundsForRange(ui.TextInputRange{Start: 5, End: 5})
	if !ok {
		t.Fatal("no bounds for end of alpha in DiffView")
	}
	endHandle := ui.Point{X: r.X + b.X, Y: r.Y + b.Y + b.H}
	tt.FingerDown(endHandle)
	dragTo := ui.Point{X: endHandle.X + 70, Y: endHandle.Y}
	tt.FingerMove(dragTo)
	tt.FingerUp(dragTo)
	tt.Frame()
	if got := ed.selectedText(); got == "alpha" || !strings.HasPrefix(got, "alpha ") {
		t.Fatalf("handle drag on read-only DiffView selected %q, want extended selection", got)
	}
}

func diffTouchBuffers() (oldBuf, newBuf *Buffer) {
	var oldB, newB strings.Builder
	for i := 1; i <= 150; i++ {
		fmt.Fprintf(&oldB, "line %03d alpha beta gamma delta epsilon %s\n", i, strings.Repeat("x", 80))
		if i%20 == 0 {
			fmt.Fprintf(&newB, "line %03d CHANGED alpha beta gamma delta epsilon %s\n", i, strings.Repeat("x", 80))
		} else {
			fmt.Fprintf(&newB, "line %03d alpha beta gamma delta epsilon %s\n", i, strings.Repeat("x", 80))
		}
	}
	return NewBuffer(oldB.String()), NewBuffer(newB.String())
}

// A finger scrolls a diff viewer both ways without selecting lines or text,
// reports SurfaceScrollsAt for native sheets, and selects a word with the
// edit menu on long press.
func TestFingerDiffView(t *testing.T) {
	for _, tc := range []struct {
		name   string
		layout DiffLayout
		w      float32
	}{
		{"unified", DiffUnified, 390},
		{"split", DiffSplit, 700},
	} {
		t.Run(tc.name, func(t *testing.T) {
			oldBuf, newBuf := diffTouchBuffers()
			d := &DiffState{
				Old: oldBuf, New: newBuf,
				Layout: tc.layout, ExpandUnchanged: true, LineSelection: true,
			}
			tt := newTester(func() { DiffView(d).Style(fillStyle) }, tc.w, 600)
			tt.Frame()

			codePt := ui.Point{X: tc.w - 150, Y: 300}
			if !tt.SurfaceScrollsAt(codePt, -20) || !tt.SurfaceScrollsAt(codePt, 20) {
				t.Errorf("SurfaceScrollsAt(%v) = false, want true", codePt)
			}
			if tc.layout == DiffSplit {
				oldPt := ui.Point{X: 150, Y: 300}
				if !tt.SurfaceScrollsAt(oldPt, -20) {
					t.Errorf("SurfaceScrollsAt(old side %v) = false, want true", oldPt)
				}
			}

			// Swipe starting in the gutter must scroll without selecting lines.
			gutterPt := ui.Point{X: 25, Y: 300}
			swipe(tt, gutterPt, 0, -150)
			if y := d.ScrollY(); y < 100 || y > 160 {
				t.Errorf("swiping from gutter scrolled %.1f, want ~140", y)
			}
			if rng, ok := d.SelectedLines(); ok {
				t.Errorf("swiping from gutter selected lines %+v", rng)
			}
			if got := d.eds[1].selectedText(); got != "" {
				t.Errorf("swiping selected text %q", got)
			}

			// Horizontal swipe scrolls horizontally without selecting text.
			swipe(tt, codePt, -150, 0)
			if x := d.ScrollX(DiffNew); x < 80 || x > 160 {
				t.Errorf("horizontal swipe scrolled X=%.1f, want ~140", x)
			}
			swipe(tt, ui.Point{X: tc.w - 250, Y: 300}, 200, 0)
			if x := d.ScrollX(DiffNew); x != 0 {
				t.Errorf("horizontal swipe back scrolled X=%.1f, want 0", x)
			}

			// Long press on code selects a word and opens the edit menu.
			holdPt := ui.Point{X: tc.w - 200, Y: 100}
			tt.FingerDown(holdPt)
			tt.Advance(600 * time.Millisecond)
			tt.FingerUp(holdPt)
			tt.Frame()
			if menu, _ := tt.EditMenu(); len(menu) == 0 {
				t.Errorf("long press on DiffView showed no edit menu (got %v)", menu)
			}
			if got := d.eds[1].selectedText(); got == "" {
				t.Errorf("long press on DiffView selected no word")
			}

			if tc.layout == DiffSplit {
				// Long press on the old side selects a word and opens the edit menu too.
				oldHold := ui.Point{X: 150, Y: 100}
				tt.FingerDown(oldHold)
				tt.Advance(600 * time.Millisecond)
				tt.FingerUp(oldHold)
				tt.Frame()
				if menu, _ := tt.EditMenu(); len(menu) == 0 {
					t.Errorf("long press on old side showed no edit menu (got %v)", menu)
				}
				if got := d.eds[0].selectedText(); got == "" {
					t.Errorf("long press on old side selected no word")
				}
			}

			// Find bar open: empty space of findBox still passes touch through to code.
			d.Find("alpha")
			tt.Frame()
			before := d.ScrollY()
			if !tt.SurfaceScrollsAt(codePt, -20) {
				t.Errorf("SurfaceScrollsAt with find bar open = false, want true")
			}
			swipe(tt, codePt, 0, -100)
			if d.ScrollY() <= before+50 {
				t.Errorf("swipe with find bar open scrolled from %.1f to %.1f", before, d.ScrollY())
			}
		})
	}
}

// Swiping from a collapsed unchanged-lines separator scrolls the diff without
// expanding it, and tapping the separator's expand button still expands it.
func TestFingerDiffViewSeparatorAndAnnotation(t *testing.T) {
	oldBuf, newBuf := diffTouchBuffers()
	var clicked int
	d := &DiffState{
		Old: oldBuf, New: newBuf,
		Layout: DiffUnified, ExpandUnchanged: false, HunkActions: true,
		Annotations: []DiffAnnotation{{Side: DiffNew, Line: 19, Height: 220, Key: "ann"}},
		RenderAnnotation: func(DiffAnnotation) {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				ui.Button("Comment").OnClick(func() { clicked++ })
			})
		},
	}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 390, 600)
	tt.Frame()
	tt.Frame()

	var sepBounds ui.Rect
	for _, a := range tt.AccessAll() {
		if strings.Contains(a.Name, "unmodified lines") && a.Bounds.Y > 50 {
			sepBounds = a.Bounds
			break
		}
	}
	if sepBounds.H == 0 {
		t.Fatal("separator not found")
	}
	sepY := sepBounds.Y + sepBounds.H/2
	if !tt.SurfaceScrollsAt(ui.Point{X: 200, Y: sepY}, -20) {
		t.Errorf("SurfaceScrollsAt over separator = false, want true")
	}
	// Clicking the separator's background must not move the editor caret.
	caretBefore := d.eds[1].sels[0].head
	tt.ClickAt(320, sepY)
	tt.Frame()
	if got := d.eds[1].sels[0].head; got != caretBefore {
		t.Errorf("clicking separator background moved caret from %d to %d", caretBefore, got)
	}
	swipe(tt, ui.Point{X: 200, Y: sepY}, 0, -150)
	if d.ScrollY() < 80 {
		t.Errorf("swiping from separator scrolled %.1f, want >= 80", d.ScrollY())
	}

	// Scroll back to top and verify tapping the separator's expand label expands it.
	d.SetScrollY(0)
	tt.Frame()
	tt.Frame()
	btn, ok := tt.Find("Comment")
	if !ok {
		t.Fatal("annotation button not found")
	}
	annBody := ui.Point{X: 200, Y: btn.Y + 120}
	if !tt.SurfaceScrollsAt(annBody, -20) {
		t.Errorf("SurfaceScrollsAt over annotation = false, want true")
	}
	// Clicking the annotation's background must not move the editor caret.
	caretBefore = d.eds[1].sels[0].head
	tt.ClickAt(annBody.X, annBody.Y)
	tt.Frame()
	if got := d.eds[1].sels[0].head; got != caretBefore {
		t.Errorf("clicking annotation background moved caret from %d to %d", caretBefore, got)
	}
	swipe(tt, annBody, 0, -150)
	if d.ScrollY() < 80 {
		t.Errorf("swiping from annotation scrolled %.1f, want >= 80", d.ScrollY())
	}
	d.SetScrollY(0)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("Comment"); err != nil {
		t.Fatal(err)
	}
	if clicked != 1 {
		t.Errorf("annotation button clicks = %d, want 1", clicked)
	}
	// Tapping the separator's expand label still expands the collapsed lines.
	beforeExpand := d.eds[1].view.heights.total()
	var expandPt ui.Point
	for _, a := range tt.AccessAll() {
		if strings.Contains(a.Name, "Expand") && strings.Contains(a.Name, "unmodified lines") && a.Bounds.Y > 50 {
			expandPt = a.Bounds.Center()
			break
		}
	}
	if expandPt == (ui.Point{}) {
		t.Fatal("expand label not found")
	}
	tt.FingerDown(expandPt)
	tt.FingerUp(expandPt)
	tt.Frame()
	tt.Frame()
	if after := d.eds[1].view.heights.total(); after <= beforeExpand {
		t.Errorf("tapping separator expand label did not expand: height %.1f -> %.1f", beforeExpand, after)
	}
}

// In a split view with Connectors, the bridge and divider grip allow vertical
// touch scrolling and report SurfaceScrollsAt, while a horizontal drag on the
// divider grip still resizes the split.
func TestFingerDiffViewSplitConnectorsAndGrip(t *testing.T) {
	oldBuf, newBuf := diffTouchBuffers()
	d := &DiffState{Old: oldBuf, New: newBuf, Layout: DiffSplit, Connectors: true, ExpandUnchanged: true}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 700, 500)
	tt.Frame()

	// Center of the 700-wide view is the divider grip inside the 56-wide bridge.
	gripPt := ui.Point{X: 350, Y: 250}
	bridgePt := ui.Point{X: 335, Y: 250}
	if !tt.SurfaceScrollsAt(bridgePt, -20) {
		t.Error("SurfaceScrollsAt over connector bridge = false, want true")
	}
	if !tt.SurfaceScrollsAt(gripPt, -20) {
		t.Error("SurfaceScrollsAt over divider grip = false, want true")
	}
	swipe(tt, bridgePt, 0, -140)
	if d.ScrollY() < 80 {
		t.Errorf("vertical swipe on bridge scrolled %.1f, want >= 80", d.ScrollY())
	}
	beforeY := d.ScrollY()
	swipe(tt, gripPt, 0, -140)
	if d.ScrollY() < beforeY+80 {
		t.Errorf("vertical swipe on divider grip scrolled %.1f -> %.1f", beforeY, d.ScrollY())
	}
	// Horizontal swipe on divider grip resizes the split.
	beforePct := d.SplitPercent
	swipe(tt, gripPt, 60, 0)
	if d.SplitPercent == beforePct || d.SplitPercent <= 50 {
		t.Errorf("horizontal swipe on divider grip set SplitPercent=%.1f (was %.1f), want > 50", d.SplitPercent, beforePct)
	}
}

// A finger over a FitContent DiffView (over code, gutter, or separator)
// scrolls an enclosing ScrollView without selecting lines or text.
func TestFingerScrollsAroundFitContentDiffView(t *testing.T) {
	oldBuf, newBuf := diffTouchBuffers()
	d := &DiffState{Old: oldBuf, New: newBuf, Layout: DiffUnified, ExpandUnchanged: false, FitContent: true, LineSelection: true}
	scroll := ui.NewScrollState()
	tt := newTester(func() {
		ui.ScrollView().TrackScroll(scroll).Style(fillStyle).Children(func() {
			DiffView(d).Style(style.Width(style.Fill), style.NoShrink(true))
		})
	}, 390, 400)
	tt.Frame()
	tt.Frame()
	swipe(tt, ui.Point{X: 25, Y: 200}, 0, -120)
	if y := scroll.Y(); y < 50 || y > 130 {
		t.Errorf("FitContent DiffView gutter swipe scrolled outer ScrollView %.1f, want ~110", y)
	}
	if rng, ok := d.SelectedLines(); ok {
		t.Errorf("FitContent DiffView gutter swipe selected lines %+v", rng)
	}
	if got := d.eds[1].selectedText(); got != "" {
		t.Errorf("FitContent DiffView swipe selected %q", got)
	}
}
