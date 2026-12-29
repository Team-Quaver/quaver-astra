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
				Layout: tc.layout, ExpandUnchanged: true,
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

			// Swipe starting in the gutter must scroll without selecting lines,
			// whose numbers do not here (LineSelection).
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
	d := &DiffState{Old: oldBuf, New: newBuf, Layout: DiffUnified, ExpandUnchanged: false, FitContent: true}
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

// restThenSwipe is swipe by a finger that rested before it moved.
func restThenSwipe(tt *tester, p ui.Point, rest time.Duration, dx, dy float32) {
	const n = 10
	tt.FingerDown(p)
	tt.Advance(rest)
	for i := float32(1); i <= n; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(ui.Point{X: p.X + dx*i/n, Y: p.Y + dy*i/n})
	}
	tt.Advance(time.Second)
	tt.FingerUp(ui.Point{X: p.X + dx, Y: p.Y + dy})
	tt.Frame()
}

// thumbOf returns the middle of a scroll bar's thumb of ed, in the window,
// and how far the view scrolls for each DIP it is dragged.
func thumbOf(ed *editor, horizontal bool) (ui.Point, float64) {
	r, b := ed.root.Bounds(), ed.bar(horizontal)
	start, n := b.Thumb()
	_, track := b.along()
	k := float64(b.Content-b.View) / float64(track-2*b.Style.inset()-n)
	if horizontal {
		return ui.Point{X: r.X + start + n/2, Y: r.Y + ed.hbarY + ed.barWidth()/2}, k
	}
	return ui.Point{X: r.X + ed.r.W - ed.barWidth()/2, Y: r.Y + start + n/2}, k
}

// A finger drags the thumbs of scroll bars that stay (KeepScrollbars), at
// once or having rested on them, and moves no caret. Elsewhere on a bar it
// scrolls the text, as over thumbs only a pointer shows, and a tap jumps
// there, as a click does.
func TestFingerDragsScrollbars(t *testing.T) {
	for _, rest := range []time.Duration{0, time.Second} {
		st := &State{Buffer: NewBuffer(strings.Repeat("some words "+strings.Repeat("x", 100)+"\n", 200)), KeepScrollbars: true}
		tt := newTester(func() { View(st).Style(fillStyle) }, 300, 400)
		tt.Frame()
		p, k := thumbOf(&st.ed, false)
		restThenSwipe(tt, p, rest, 0, 100)
		if y, want := st.ScrollY(), 100*k; y < want-1 || y > want+1 {
			t.Errorf("a finger dragging the thumb down 100 after %v scrolled to %v, want %v", rest, y, want)
		}
		p, k = thumbOf(&st.ed, true)
		restThenSwipe(tt, p, rest, 40, 0)
		if x, want := float64(st.ScrollX()), 40*k; x < want-1 || x > want+1 {
			t.Errorf("a finger dragging the thumb across 40 after %v scrolled to %v, want %v", rest, x, want)
		}
		if st.Selection() != (Selection{}) {
			t.Errorf("dragging the thumbs selected %v", st.Selection())
		}
		if menu, _ := tt.EditMenu(); menu != nil {
			t.Errorf("dragging the thumbs opened the edit menu %v", menu)
		}

		// The track: a finger going up on it scrolls down as over the text.
		st.SetScrollY(0)
		tt.Frame()
		restThenSwipe(tt, ui.Point{X: 295, Y: 350}, rest/5, 0, -100)
		if y := st.ScrollY(); y < 80 || y > 100 {
			t.Errorf("a finger going up 100 on the track after %v scrolled to %v", rest/5, y)
		}
		tt.FingerDown(ui.Point{X: 295, Y: 350})
		tt.FingerUp(ui.Point{X: 295, Y: 350})
		tt.Frame()
		if y := st.ScrollY(); y < 1000 {
			t.Errorf("a tap on the track scrolled to %v, want far down", y)
		}
	}

	st := &State{Buffer: NewBuffer(strings.Repeat("some words "+strings.Repeat("x", 100)+"\n", 200))}
	tt := newTester(func() { View(st).Style(fillStyle) }, 300, 400)
	tt.Frame()
	p, _ := thumbOf(&st.ed, false)
	swipe(tt, ui.Point{X: p.X, Y: p.Y + 10}, 0, -20)
	if y := st.ScrollY(); y < 10 || y > 20 {
		t.Errorf("a finger going up 20 over a thumb that did not show scrolled to %v", y)
	}
	p, _ = thumbOf(&st.ed, true)
	swipe(tt, p, 0, -100)
	if y := st.ScrollY(); y < 90 || y > 120 || st.ScrollX() != 0 {
		t.Errorf("a finger going up 100 from a thumb that did not show scrolled to %v, and across %v", y, st.ScrollX())
	}
	tt.SetPreferences(ui.Preferences{AlwaysShowScrollbars: true})
	tt.Frame()
	st.SetScrollY(0)
	tt.Frame()
	p, k := thumbOf(&st.ed, false)
	swipe(tt, p, 0, 100)
	if y, want := st.ScrollY(), 100*k; y < want-1 || y > want+1 {
		t.Errorf("a finger dragging a thumb the desktop shows down 100 scrolled to %v, want %v", y, want)
	}

	oldBuf, newBuf := diffTouchBuffers()
	d := &DiffState{Old: oldBuf, New: newBuf, Layout: DiffSplit, ExpandUnchanged: true, KeepScrollbars: true}
	tt = newTester(func() { DiffView(d).Style(fillStyle) }, 700, 400)
	tt.Frame()
	p, k = thumbOf(&d.eds[1], false)
	swipe(tt, p, 0, 50)
	if y, want := d.ScrollY(), 50*k; y < want-1 || y > want+1 || d.eds[0].scrollY != y {
		t.Errorf("a finger dragging the diff's thumb down 50 scrolled its sides to %v and %v, want %v", d.eds[0].scrollY, y, want)
	}
	p, k = thumbOf(&d.eds[0], true)
	swipe(tt, p, 30, 0)
	if x, want := float64(d.ScrollX(DiffOld)), 30*k; x < want-1 || x > want+1 {
		t.Errorf("a finger dragging the old side's thumb across 30 scrolled it to %v, want %v", x, want)
	}
}

// A tap places the caret where the finger landed, selecting nothing, however
// it wavers before it lifts.
func TestFingerTapWavers(t *testing.T) {
	st := &State{Buffer: NewBuffer(strings.Repeat("some words here\n", 50))}
	tt := newTester(func() { View(st).Style(fillStyle) }, 300, 400)
	tt.Frame()
	lh := st.ed.view.lineHeight
	for i := range 8 {
		for _, rest := range []time.Duration{0, 300 * time.Millisecond} {
			p := ui.Point{X: st.TextX() + 40 + float32(i), Y: lh * (3.5 + float32(i))}
			want, ok := st.OffsetAt(p)
			if !ok {
				t.Fatalf("no text at %v", p)
			}
			tt.FingerDown(p)
			tt.Advance(rest)
			tt.FingerMove(ui.Point{X: p.X + 5, Y: p.Y + 3})
			tt.FingerUp(ui.Point{X: p.X + 5, Y: p.Y + 3})
			tt.Frame()
			if got := st.Cursor(); got != want || st.SelectedText() != "" {
				t.Errorf("a tap at %v that wavered after %v placed the caret at %d and selected %q, want %d", p, rest, got, st.SelectedText(), want)
			}
		}
	}
}

// A finger that rested before it scrolls leaves the caret, what is selected,
// the focus and the keyboard as they were, as one that scrolls at once.
func TestFingerRestsBeforeScrolling(t *testing.T) {
	const rest = 300 * time.Millisecond
	st := &State{Buffer: NewBuffer(strings.Repeat("some words\n", 200))}
	tt := newTester(func() { View(st).Style(fillStyle) }, 300, 400)
	tt.Frame()
	restThenSwipe(tt, ui.Point{X: 150, Y: 300}, rest, 0, -200)
	active, _ := tt.TextInputActive()
	if y := st.ScrollY(); y < 150 || y > 200 || st.Selection() != (Selection{}) || st.ed.focused || active {
		t.Errorf("a finger that rested and went up 200 scrolled to %v, selected %v, gave the editor the focus %v and the keyboard %v",
			y, st.Selection(), st.ed.focused, active)
	}

	for _, layout := range []DiffLayout{DiffUnified, DiffSplit} {
		oldBuf, newBuf := diffTouchBuffers()
		d := &DiffState{Old: oldBuf, New: newBuf, Layout: layout, ExpandUnchanged: true, LineSelection: true}
		tt := newTester(func() { DiffView(d).Style(fillStyle) }, 700, 400)
		tt.Frame()
		tt.FingerDown(ui.Point{X: 500, Y: 100})
		tt.Advance(time.Second)
		tt.FingerUp(ui.Point{X: 500, Y: 100})
		tt.Frame()
		word := d.eds[1].selectedText()
		restThenSwipe(tt, ui.Point{X: 500, Y: 300}, rest, 0, -100)
		if y, got := d.ScrollY(), d.eds[1].selectedText(); word == "" || got != word || y < 80 || y > 100 {
			t.Errorf("layout %v: a finger that rested and went up 100 scrolled to %v and left %q selected of %q", layout, y, got, word)
		}
	}
}

// A finger going up a page a little aslant scrolls the page over an editor
// and a diff as high as their lines, whose long lines one going across scrolls.
func TestFingerScrollsPageAslant(t *testing.T) {
	oldBuf, newBuf := diffTouchBuffers()
	st := &State{Buffer: newBuf, FitContent: true}
	d := &DiffState{Old: oldBuf, New: newBuf, Layout: DiffUnified, ExpandUnchanged: true, FitContent: true}
	for _, c := range []struct {
		name string
		view func() ui.Element
		x    func() float32
	}{
		{"editor", func() ui.Element { return View(st) }, st.ScrollX},
		{"diff", func() ui.Element { return DiffView(d) }, func() float32 { return d.ScrollX(DiffNew) }},
	} {
		page := ui.NewScrollState()
		tt := newTester(func() {
			ui.ScrollView().TrackScroll(page).Style(fillStyle).Children(func() {
				c.view().Style(style.Width(style.Fill), style.NoShrink(true))
			})
		}, 390, 400)
		tt.Frame()
		tt.Frame()
		swipe(tt, ui.Point{X: 200, Y: 300}, -20, -200)
		if y := page.Y(); y < 150 || y > 200 || c.x() != 0 {
			t.Errorf("%s: a finger going up 200 and across 20 scrolled the page %v and the lines across %v", c.name, y, c.x())
		}
		before := page.Y()
		swipe(tt, ui.Point{X: 300, Y: 200}, -150, -20)
		if x := c.x(); x < 100 || x > 150 || page.Y() != before {
			t.Errorf("%s: a finger going across 150 and up 20 scrolled the lines %v and the page from %v to %v", c.name, x, before, page.Y())
		}
	}
}

// Over what lies on the lines of a split diff, as an annotation, a finger
// scrolls the side it is on as far as its own lines run, but for what
// scrolls in the annotation.
func TestFingerScrollsDiffFromAnnotation(t *testing.T) {
	oldBuf, _ := diffTouchBuffers()
	inner := ui.NewScrollState()
	d := &DiffState{
		Old: oldBuf, New: NewBuffer(strings.Repeat("short\n", 150)), Layout: DiffSplit, ExpandUnchanged: true,
		Annotations: []DiffAnnotation{{Side: DiffOld, Line: 2, Height: 80}, {Side: DiffNew, Line: 2, Height: 80}, {Side: DiffNew, Line: 8, Height: 80, Key: "list"}},
	}
	d.RenderAnnotation = func(a DiffAnnotation) {
		if a.Key == nil {
			ui.Text("a note")
			return
		}
		ui.ScrollView().TrackScroll(inner).Style(fillStyle).Children(func() {
			ui.Box().Style(style.Height(500), style.NoShrink(true))
		})
	}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 700, 600)
	tt.Frame()
	tt.Frame()
	on := func(side DiffSide, line int) ui.Point {
		ed := &d.eds[side]
		r := ed.root.Bounds()
		return ui.Point{X: r.X + r.W/2, Y: r.Y + float32(ed.view.heights.geometry(line).below) + 40}
	}
	// The mouse was over the old side before the finger came.
	tt.Move(100, 20)
	swipe(tt, on(DiffNew, 2), -100, 0)
	if x := d.ScrollX(DiffOld); x != 0 {
		t.Errorf("a finger going across the new side's annotation, whose lines fit, scrolled the old side %v", x)
	}
	swipe(tt, on(DiffOld, 2), -100, 0)
	if x := d.ScrollX(DiffOld); x < 80 || x > 100 {
		t.Errorf("a finger going across 100 on the old side's annotation scrolled it %v", x)
	}
	swipe(tt, on(DiffNew, 8), 0, -60)
	if inner.Y() < 40 || d.ScrollY() != 0 {
		t.Errorf("a finger on a list in an annotation scrolled it %v and the diff %v", inner.Y(), d.ScrollY())
	}
	swipe(tt, on(DiffNew, 2), 0, -60)
	if y := d.ScrollY(); y < 40 || y > 60 {
		t.Errorf("a finger going up 60 on an annotation scrolled the diff %v", y)
	}
}

// A finger held on the number of a line selects the line where numbers do
// (LineSelection), and the lines it moves over.
func TestFingerHoldsLineNumber(t *testing.T) {
	for _, layout := range []DiffLayout{DiffUnified, DiffSplit} {
		oldBuf, newBuf := diffTouchBuffers()
		var told []DiffLineRange
		d := &DiffState{Old: oldBuf, New: newBuf, Layout: layout, ExpandUnchanged: true, LineSelection: true,
			OnLineSelection: func(r DiffLineRange) { told = append(told, r) }}
		tt := newTester(func() { DiffView(d).Style(fillStyle) }, 700, 600)
		tt.Frame()
		ed := &d.eds[1]
		x := ed.root.Bounds().X + 10
		at := func(line int) ui.Point { return ui.Point{X: x, Y: float32(ed.view.heights.geometry(line).rows) + 5} }
		tt.FingerDown(at(3))
		tt.Advance(time.Second)
		if want := (DiffLineRange{Side: DiffNew, Start: 3, End: 3}); len(told) != 1 || told[0] != want {
			t.Errorf("layout %v: a finger held on line 3's number selected %v", layout, told)
		}
		for line := 4; line <= 7; line++ {
			tt.Advance(16 * time.Millisecond)
			tt.FingerMove(at(line))
		}
		tt.FingerUp(at(7))
		tt.Frame()
		if r, ok := d.SelectedLines(); !ok || r != (DiffLineRange{Side: DiffNew, Start: 3, End: 7}) || d.ScrollY() != 0 || d.DraggingLines() {
			t.Errorf("layout %v: a finger held on line 3's number and moved to 7's selected %v %v and scrolled %v", layout, r, ok, d.ScrollY())
		}
	}
}

// A finger landing on the number of a line drags over the numbers to select
// lines where they do (LineSelection), at once and scrolling nothing: those
// of either side of a split diff, and the deleted ones of a unified one. A
// tap selects the line it landed on, and held past the bottom a finger
// scrolls on. From what lies between the lines it scrolls.
func TestFingerDragsLineNumbers(t *testing.T) {
	var oldB, newB strings.Builder
	for i := range 100 {
		fmt.Fprintf(&oldB, "line %d\n", i)
		switch {
		case i < 5 || i > 9:
			fmt.Fprintf(&newB, "line %d\n", i)
		case i < 7:
			fmt.Fprintf(&newB, "changed %d\n", i)
		}
	}
	for _, c := range []struct {
		name     string
		layout   DiffLayout
		side     DiffSide
		from, to int
	}{
		{"unified", DiffUnified, DiffNew, 1, 4},
		{"unified, up", DiffUnified, DiffNew, 12, 8},
		{"unified, deleted", DiffUnified, DiffOld, 5, 8},
		{"split, new", DiffSplit, DiffNew, 1, 12},
		{"split, old", DiffSplit, DiffOld, 12, 6},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := &DiffState{Old: NewBuffer(oldB.String()), New: NewBuffer(newB.String()), Layout: c.layout, ExpandUnchanged: true, LineSelection: true,
				Annotations:      []DiffAnnotation{{Side: DiffNew, Line: 2, Height: 60}},
				RenderAnnotation: func(DiffAnnotation) { ui.Text("a note") }}
			page := ui.NewScrollState()
			tt := newTester(func() {
				ui.ScrollView().TrackScroll(page).Style(fillStyle).Children(func() {
					DiffView(d).Style(style.Width(style.Fill), style.Height(500), style.NoShrink(true))
					ui.Box().Style(style.Height(1000), style.NoShrink(true))
				})
			}, 700, 600)
			tt.Frame()
			tt.Frame()
			ed := d.viewerOf(c.side)
			x := ed.root.Bounds().X + 10
			at := func(line int) ui.Point {
				return ui.Point{X: x, Y: float32(d.LineTop(c.side, line)-d.ScrollY()) + ed.view.lineHeight/2}
			}
			lines := func(a, b int) DiffLineRange { return DiffLineRange{Side: c.side, Start: min(a, b), End: max(a, b)} }
			still := func(what string) {
				t.Helper()
				if d.ScrollY() != 0 || page.Y() != 0 || ed.selectedText() != "" {
					t.Errorf("%s scrolled the diff to %v and the page to %v, and selected %q", what, d.ScrollY(), page.Y(), ed.selectedText())
				}
			}

			a, b := at(c.from), at(c.to)
			tt.FingerDown(a)
			if r, ok := d.SelectedLines(); !ok || r != lines(c.from, c.from) || !d.DraggingLines() {
				t.Errorf("a finger landing on %d selected %v %v", c.from, r, ok)
			}
			for i := float32(1); i <= 10; i++ {
				tt.Advance(16 * time.Millisecond)
				tt.FingerMove(ui.Point{X: x, Y: a.Y + (b.Y-a.Y)*i/10})
			}
			tt.FingerUp(b)
			tt.Frame()
			if r, ok := d.SelectedLines(); !ok || r != lines(c.from, c.to) || d.DraggingLines() {
				t.Errorf("a finger dragged from %d to %d selected %v %v", c.from, c.to, r, ok)
			}
			still("dragging over the numbers")

			// Near the next line, which it wavers over.
			tap := ui.Point{X: x, Y: b.Y + ed.view.lineHeight/2 - 2}
			tt.FingerDown(tap)
			tt.FingerMove(ui.Point{X: x + 2, Y: tap.Y + 5})
			tt.FingerUp(ui.Point{X: x + 2, Y: tap.Y + 5})
			tt.Frame()
			if r, ok := d.SelectedLines(); !ok || r != lines(c.to, c.to) {
				t.Errorf("a tap on %d that wavered selected %v %v", c.to, r, ok)
			}
			still("a tap on a number")

			// By the annotation under line 2, in the gutter.
			d.SetSelectedLines(DiffLineRange{}, false)
			tt.Frame()
			note := ui.Point{X: x, Y: float32(d.LineTop(DiffNew, 2)) + ed.view.lineHeight + 50}
			swipe(tt, note, 0, -40)
			if _, ok := d.SelectedLines(); ok || d.ScrollY() < 20 {
				t.Errorf("a finger going up 40 by an annotation scrolled the diff to %v, and selected lines %v", d.ScrollY(), ok)
			}
			d.SetScrollY(0)
			tt.Frame()

			// Held under the diff.
			if c.side == DiffOld && c.layout == DiffUnified {
				return // the deleted lines end above
			}
			tt.FingerDown(at(14))
			tt.FingerMove(ui.Point{X: x, Y: 550})
			for range 20 {
				tt.Advance(16 * time.Millisecond)
			}
			tt.FingerUp(ui.Point{X: x, Y: 550})
			tt.Frame()
			if r, ok := d.SelectedLines(); !ok || r.Start != 14 || r.End < 30 || d.ScrollY() < 50 || page.Y() != 0 {
				t.Errorf("a finger dragged from 14 and held under the diff selected %v %v, and scrolled it to %v and the page to %v", r, ok, d.ScrollY(), page.Y())
			}
		})
	}
}

// A mouse still selects by dragging, and drags the numbers of lines and the
// scroll bar, once the window followed a finger.
func TestMouseDragsAfterFinger(t *testing.T) {
	st := &State{Buffer: NewBuffer(strings.Repeat("some words\n", 200))}
	tt := newTester(func() { View(st).Style(fillStyle) }, 300, 400)
	tt.Frame()
	swipe(tt, ui.Point{X: 150, Y: 300}, 0, -100)
	st.SetScrollY(0)
	tt.Frame()
	drag := func(from, to ui.Point) {
		tt.Press(from.X, from.Y)
		tt.Move(to.X, to.Y)
		tt.Release(to.X, to.Y)
		tt.Frame()
	}
	lh := st.ed.view.lineHeight
	drag(ui.Point{X: st.TextX(), Y: lh / 2}, ui.Point{X: 290, Y: lh * 1.5})
	if got := st.SelectedText(); got != "some words\nsome words" {
		t.Errorf("a mouse dragged over two lines selected %q", got)
	}
	drag(ui.Point{X: 10, Y: lh / 2}, ui.Point{X: 10, Y: lh * 2.5})
	if got := st.SelectedText(); got != strings.Repeat("some words\n", 3) {
		t.Errorf("a mouse dragged over the numbers of three lines selected %q", got)
	}
	p, k := thumbOf(&st.ed, false)
	drag(p, ui.Point{X: p.X, Y: p.Y + 50})
	if y, want := st.ScrollY(), 50*k; y < want-1 || y > want+1 {
		t.Errorf("a mouse dragging the thumb down 50 scrolled to %v, want %v", y, want)
	}
}
