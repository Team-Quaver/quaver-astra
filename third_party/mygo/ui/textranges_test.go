package ui

import (
	"math/rand/v2"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// The TextRanges tests are pre-1.0's (ui/editor_layout_spans_test.go,
// ui/text_range_box_test.go and ui/textarea_test.go at 53e31139c), on
// 1.0's elements.

// rangedInput builds a text input, or a text area if multi, labeled
// "Input", of the text in s, styled with the ranges ranges gives.
func rangedInput(s *Signal[string], multi bool, ranges func() []TextRange, attrs ...style.Attr) Element {
	if multi {
		return TextAreaBase(s).TextRanges(ranges).Style(attrs...).Label("Input")
	}
	return TextInputBase(s).TextRanges(ranges).Style(attrs...).Label("Input")
}

// caretPoint returns where the caret before rune i shows in the window,
// half way down its line.
func caretPoint(tt *Tester, ed *textEdit, i int) Point {
	r := tt.e.absRect(ed.id)
	l, t, _, _ := tt.e.style(ed.id).edges()
	x, y, h := ed.caretXY(i)
	return Point{r.X + l + x - ed.scrollX, r.Y + t + y - ed.scrollY + h/2}
}

// caretXs returns the x of the carets of l, before each rune and after
// the last.
func caretXs(l *text.Layout) []float32 {
	n := len(l.Runes)
	xs := make([]float32, n+1)
	for i := range xs {
		xs[i], _, _ = l.Caret(i)
	}
	return xs
}

// The ranges in reach of a paragraph, found by their starts, style it as
// all of the ranges do, overlapping as an app's may, and with an input
// method composing in or near it.
func TestRangeSpansSame(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for range 4000 {
		var ranges []TextRange
		for at := rng.IntN(5); at < 400; {
			n := 1 + rng.IntN(8)
			r := TextRange{Start: at, End: at + n}
			if rng.IntN(2) == 0 {
				r.Color = style.RGBA(1, 0, 0, 1)
			}
			if rng.IntN(3) == 0 {
				r.Weight = 700
			}
			ranges = append(ranges, r)
			at += n + rng.IntN(6)
			if rng.IntN(2) == 0 {
				at -= rng.IntN(2 * n) // the next starts inside this one, or before it
			}
			at = max(at, 0)
		}
		ed := &textEdit{tr: &textRanges{ranges: ranges}, rangeStyle: (*textEdit).styleInReach}
		ed.tr.sortRanges()
		start := rng.IntN(420)
		end := start + rng.IntN(60)
		if rng.IntN(2) == 0 {
			ed.composing, ed.caret = "かな", max(0, start-2+rng.IntN(end-start+5))
		}
		k1, p1 := ed.rangeSpans(start, end, true)
		if p1 != nil { // the editor's, reused by the next call
			p1 = &rangePaint{runs: slices.Clone(p1.runs), styles: slices.Clone(p1.styles), paints: p1.paints}
		}
		if k, _ := ed.rangeSpans(start, end, false); k != k1 {
			t.Fatalf("ranges %v, %d to %d: key %q, want %q", ed.tr.ranges, start, end, k, k1)
		}
		k2, p2 := ed.styleRanges(ed.tr.ranges, start, end, true)
		if k1 != k2 || !reflect.DeepEqual(p1, p2) {
			t.Fatalf("ranges %v, %d to %d, composing %d runes at %d: %q %+v, want %q %+v",
				ed.tr.ranges, start, end, utf8.RuneCountInString(ed.composing), ed.caret, k1, p1, k2, p2)
		}
	}
}

// Ranges overlap and nest as an attributed string's attributes do: each
// of Color and Weight is that of the last range given setting it, and
// runs styled alike as one.
func TestSortRangesMergesThem(t *testing.T) {
	red, blue := style.RGBA(1, 0, 0, 1), style.RGBA(0, 0, 1, 1)
	tr := &textRanges{ranges: []TextRange{
		{Start: 5, End: 20, Weight: 700},
		{Start: 0, End: 10, Color: red},
		{Start: 12, End: 15, Color: blue}, // inside the bold one: blue and bold
		{Start: 30, End: 34, Color: red},
		{Start: 30, End: 32, Color: blue}, // given after the red one
		{Start: 40, End: 44, Color: red, Weight: 700},
		{Start: 41, End: 42, Weight: 400}, // sets the weight alone
		{Start: 44, End: 46, Color: red, Weight: 700},
	}}
	tr.sortRanges()
	want := []TextRange{
		{Start: 0, End: 5, Color: red},
		{Start: 5, End: 10, Color: red, Weight: 700},
		{Start: 10, End: 12, Weight: 700},
		{Start: 12, End: 15, Color: blue, Weight: 700},
		{Start: 15, End: 20, Weight: 700},
		{Start: 30, End: 32, Color: blue},
		{Start: 32, End: 34, Color: red},
		{Start: 40, End: 41, Color: red, Weight: 700},
		{Start: 41, End: 42, Color: red, Weight: 400},
		{Start: 42, End: 46, Color: red, Weight: 700},
	}
	if !reflect.DeepEqual(tr.ranges, want) {
		t.Fatalf("kept %v, want %v", tr.ranges, want)
	}
}

func TestSortRangesKeepsBoxBoundaries(t *testing.T) {
	fill, ink := style.RGB(60, 80, 200), style.RGB(220, 20, 20)
	tr := &textRanges{ranges: []TextRange{
		{Start: 0, End: 2, Background: fill, PaddingX: 4},
		{Start: 2, End: 4, Background: fill, PaddingX: 4},
		{Start: 0, End: 4, Color: ink},
		{Start: 3, End: 4, PaddingX: 6},
	}}
	tr.sortRanges()
	want := []TextRange{
		{Start: 0, End: 2, Color: ink, Background: fill, PaddingX: 4, box: 1},
		{Start: 2, End: 3, Color: ink, Background: fill, PaddingX: 4, box: 2},
		{Start: 3, End: 4, Color: ink, PaddingX: 6, box: 4},
	}
	if !slices.Equal(tr.ranges, want) {
		t.Errorf("merged to %v, want %v", tr.ranges, want)
	}
}

// Merged, ranges style each rune as applying them one after another to
// the runes does, as NSMutableAttributedString's addAttribute.
func TestSortRangesAsApplied(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	for range 2000 {
		var ranges []TextRange
		for range rng.IntN(12) {
			at := rng.IntN(60)
			r := TextRange{Start: at, End: at + 1 + rng.IntN(20)}
			if rng.IntN(3) > 0 {
				r.Color = style.RGBA(uint8(rng.IntN(3)), 0, 0, 1)
			}
			if rng.IntN(2) == 0 {
				r.Weight = style.Weight(100 * (1 + rng.IntN(9)))
			}
			ranges = append(ranges, r)
		}
		var want [100]TextRange
		var covered [100]bool
		for _, r := range ranges {
			for i := r.Start; i < r.End; i++ {
				covered[i] = true
				if r.Color.A > 0 {
					want[i].Color = r.Color
				}
				if r.Weight != 0 {
					want[i].Weight = r.Weight
				}
			}
		}
		tr := &textRanges{ranges: slices.Clone(ranges)}
		tr.sortRanges()
		var got [100]TextRange
		var gotCovered [100]bool
		last := 0
		for _, r := range tr.ranges {
			if r.Start < last || r.End <= r.Start {
				t.Fatalf("%v merged to %v: not sorted and apart", ranges, tr.ranges)
			}
			last = r.End
			for i := r.Start; i < r.End; i++ {
				got[i], gotCovered[i] = TextRange{Color: r.Color, Weight: r.Weight}, true
			}
		}
		if got != want || gotCovered != covered {
			t.Fatalf("%v merged to %v", ranges, tr.ranges)
		}
	}
}

// Calling TextRanges for each range, as an app finding its mentions one
// by one may, styles the text as one call with all of them.
func TestTextRangesCalledForEach(t *testing.T) {
	red, blue, green := style.RGB(220, 0, 0), style.RGB(0, 0, 220), style.RGB(0, 160, 0)
	given := []TextRange{
		{Start: 0, End: 10, Color: red},
		{Start: 5, End: 20, Color: blue},
		{Start: 8, End: 15, Color: green}, // over the blue one, given after it
	}
	s := NewSignal(strings.Repeat("abcd ", 6))
	tt := NewTester(func() {
		Column().Children(func() {
			each := TextAreaBase(s)
			for _, r := range given {
				each.TextRanges([]TextRange{r})
			}
			each.Label("Each")
			TextAreaBase(s).TextRanges(given).Label("Once")
		})
	}, 320, 240)
	want := []TextRange{{Start: 0, End: 5, Color: red}, {Start: 5, End: 8, Color: blue}, {Start: 8, End: 15, Color: green}, {Start: 15, End: 20, Color: blue}}
	for _, name := range []string{"Each", "Once"} {
		if got := editOf(t, tt, name).tr.inReach(0); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: kept %v, want %v", name, got, want)
		}
	}
}

// Laying out and painting the ranges of a paragraph allocates nothing
// when they set only colors, and a frame of a text area colored line by
// line allocates no more than one without ranges does.
func TestRangesPaintWithoutAllocating(t *testing.T) {
	red := style.RGB(220, 0, 0)
	ed := &textEdit{tr: &textRanges{}, rangeStyle: (*textEdit).styleInReach}
	for l := range 20 {
		for i := range 10 {
			at := l*40 + i*4
			ed.tr.ranges = append(ed.tr.ranges, TextRange{Start: at, End: at + 3, Color: red})
		}
	}
	ed.tr.sortRanges()
	ed.rangeSpans(0, 39, true) // grows the editor's buffers
	if n := testing.AllocsPerRun(100, func() {
		for l := range 20 {
			ed.rangeSpans(l*40, l*40+39, false)
			ed.rangeSpans(l*40, l*40+39, true)
		}
	}); n != 0 {
		t.Errorf("%v allocations to style 20 lines, want none", n)
	}

	const lines = 200
	src := strings.Repeat(strings.Repeat("abc ", 10)[:39]+"\n", lines)
	var ranges []TextRange
	for l := range lines {
		for i := range 10 {
			at := l*40 + i*4
			ranges = append(ranges, TextRange{Start: at, End: at + 3, Color: red})
		}
	}
	frame := func(colored bool) float64 {
		tt := NewTester(func() {
			a := TextAreaBase(NewSignal(src))
			if colored {
				a.TextRanges(ranges)
			}
			a.Style(style.Width(600), style.Height(4000))
		}, 640, 4000)
		return testing.AllocsPerRun(10, func() {
			tt.e.markAll(dirtyPaint)
			tt.Frame()
		})
	}
	if plain, colored := frame(false), frame(true); colored > plain {
		t.Errorf("a frame of %d colored lines allocates %v times, %v without colors", lines, colored, plain)
	}
}

// TextRanges paint runs of an input's text in their color and lay them out
// in their weight, in a text area and a single-line input alike, and
// follow the function that gives them.
func TestTextRanges(t *testing.T) {
	area, line := NewSignal("hi @Scout there\nnext"), NewSignal("to @Scout now")
	styled := NewSignal(true)
	red := style.RGB(220, 0, 0)
	tt := NewTester(func() {
		Column().Style(style.Gap(10), style.Padding(10)).Children(func() {
			TextAreaBase(area).TextRanges(func() []TextRange {
				if !styled.Get() {
					return nil
				}
				return []TextRange{{Start: 3, End: 9, Color: red, Weight: 700}}
			}).Style(style.Width(260)).Label("Area")
			TextInputBase(line).TextRanges(func() []TextRange {
				if !styled.Get() {
					return nil
				}
				return []TextRange{{Start: 3, End: 9, Color: red}}
			}).Style(style.Width(260)).Label("Line")
		})
	}, 320, 160)
	// The glyphs painted red, read from the scene: pixels would count the
	// colored edges that subpixel antialiasing, as ClearType's, gives black
	// text too.
	if n := len(glyphsIn(tt, red)); n != 2*len("@Scout") {
		t.Fatalf("%d glyphs red with the ranges, want %d", n, 2*len("@Scout"))
	}
	ed := editOf(t, tt, "Area")
	bold := ed.layoutOf(0).Lines[0].Width
	styled.Set(false)
	tt.Frame()
	if n := len(glyphsIn(tt, red)); n != 0 {
		t.Errorf("%d glyphs stayed red without the ranges", n)
	}
	if plain := ed.layoutOf(0).Lines[0].Width; plain >= bold {
		t.Errorf("the bold mention is %v wide, plain %v", bold, plain)
	}
}

// TextRanges keep their style while an input method composes in their
// paragraph: the composition sits unstyled at the caret, and the runs
// after it move past it.
func TestTextRangesWhileComposing(t *testing.T) {
	red := style.RGB(220, 0, 0)
	for _, tc := range []struct {
		caret int
		ends  []int // the layout's span ends, plain and red by turns from plain
	}{
		{1, []int{5, 11}},       // hss|i @Scout
		{3, []int{5, 11}},       // hi ss|@Scout
		{6, []int{3, 6, 8, 11}}, // hi @Scss|out
		{9, []int{3, 9}},        // hi @Scoutss|
		{15, []int{3, 9}},       // hi @Scout theress|
	} {
		for _, multi := range []bool{true, false} {
			s := NewSignal("hi @Scout there")
			tt := NewTester(func() {
				rangedInput(s, multi, func() []TextRange {
					return []TextRange{{Start: 3, End: 9, Color: red, Weight: 700}}
				}, style.Width(280))
			}, 300, 120)
			if err := tt.Click("Input"); err != nil {
				t.Fatal(err)
			}
			tt.Key(0, KeyHome)
			for range tc.caret {
				tt.Key(0, KeyRight)
			}
			tt.Compose("ss", 2)
			ed := editOf(t, tt, "Input")
			if ed.composing != "ss" || ed.caret != tc.caret {
				t.Fatalf("caret %d: not composing at it", tc.caret)
			}
			key, rp := ed.rangeSpans(0, ed.n(), true)
			if rp == nil {
				t.Fatalf("caret %d: nothing to paint", tc.caret)
			}
			var ends []int
			for i, st := range rp.styles {
				ends = append(ends, st.End)
				if red := rp.runs[i].Color == red; red != (i%2 == 1) {
					t.Errorf("caret %d: span %d red %v", tc.caret, i, red)
				}
			}
			if !slices.Equal(ends, tc.ends) || key == "" {
				t.Errorf("caret %d, multiline %v: spans end at %v, want %v", tc.caret, multi, ends, tc.ends)
			}
			if n := len(glyphsIn(tt, red)); n != len("@Scout") {
				t.Errorf("caret %d, multiline %v: %d glyphs red while composing", tc.caret, multi, n)
			}
		}
	}
}

// The TextRanges of a paragraph are those that meet it, the one begun in
// the paragraph above among them: each paragraph finds its own, and a
// layout that needs no weights builds none.
func TestTextRangesOfParagraphs(t *testing.T) {
	red, blue := style.RGB(220, 0, 0), style.RGB(0, 0, 220)
	s := NewSignal("one two\nthree four\nfive")
	tt := NewTester(func() {
		rangedInput(s, true, func() []TextRange {
			return []TextRange{
				{Start: 0, End: 3, Color: red},    // one
				{Start: 4, End: 13, Color: blue},  // two\nthree
				{Start: 14, End: 18, Weight: 700}, // four
				{Start: 19, End: 23, Color: red},  // five
			}
		}, style.Width(280))
	}, 300, 120)
	ed := editOf(t, tt, "Input")
	type want struct {
		ends   []int
		colors []style.Color
	}
	for p, w := range []want{
		{[]int{3, 4, 7}, []style.Color{red, {}, blue}},
		{[]int{5, 6, 10}, []style.Color{blue, {}, {}}},
		{[]int{4}, []style.Color{red}},
	} {
		start, end := ed.edges(p)
		_, rp := ed.rangeSpans(start, end, true)
		if rp == nil {
			t.Fatalf("paragraph %d: nothing to paint", p)
		}
		var ends []int
		var colors []style.Color
		for i, st := range rp.styles {
			ends = append(ends, st.End)
			colors = append(colors, rp.runs[i].Color)
		}
		if !slices.Equal(ends, w.ends) || !slices.Equal(colors, w.colors) {
			t.Errorf("paragraph %d: spans end at %v in %v, want %v in %v", p, ends, colors, w.ends, w.colors)
		}
	}
	a, b := ed.edges(0)
	if key, _ := ed.rangeSpans(a, b, false); key != "" {
		t.Errorf("the first paragraph has no weights, but its key is %q", key)
	}
	a, b = ed.edges(1)
	if key, _ := ed.rangeSpans(a, b, false); key == "" {
		t.Error("the second paragraph has a weight, but no key")
	}
}

// rangeBoxes returns the fills of the last frame in the color of the
// ranges' boxes, from the top left.
func rangeBoxes(tt *Tester, fill style.Color) []scene.Op {
	ops := fillsIn(tt, fill)
	slices.SortFunc(ops, func(a, b scene.Op) int {
		if a.Rect.Y != b.Rect.Y {
			return int(a.Rect.Y - b.Rect.Y)
		}
		return int(a.Rect.X - b.Rect.X)
	})
	return ops
}

// A range's box pads its runes in the layout, which carets, selections,
// clicks and arrows go by; it shows around the composition of an input
// method inside it, and not in a password.
func TestTextRangeBox(t *testing.T) {
	const src = "to @Scout now"
	const start, end, pad = 3, 9, 8
	fill, border := style.RGB(172, 207, 251), style.RGB(14, 61, 108)
	for _, kind := range []struct {
		name  string
		multi bool
	}{{"input", false}, {"area", true}} {
		t.Run(kind.name, func(t *testing.T) {
			draft := NewSignal(src)
			styled, masked := NewSignal(false), NewSignal(false)
			tt := NewTester(func() {
				ranges := func() []TextRange {
					if !styled.Get() {
						return nil
					}
					return []TextRange{{Start: start, End: end, Background: fill, Radius: 4, PaddingX: pad,
						BorderWidth: 1, BorderColor: border}}
				}
				attrs := []style.Attr{style.Width(280), style.Height(80), style.Padding(10)}
				if kind.multi {
					TextAreaBase(draft).TextRanges(ranges).Style(attrs...).Label("Input")
				} else {
					TextInputBase(draft).TextRanges(ranges).Password(masked).Style(attrs...).Label("Input")
				}
			}, 320, 120)
			ed := editOf(t, tt, "Input")
			boxes := func() int {
				n := 0
				for _, op := range fillsIn(tt, fill) {
					if op.BorderColor == sceneColor(border) && op.Border[0] > 0 && op.Radii[0] > 0 {
						n++
					}
				}
				return n
			}
			plain := caretXs(ed.layoutOf(0))
			plainW := ed.layoutOf(0).Width
			styled.Set(true)
			tt.Frame()
			padded := ed.layoutOf(0)
			x0, y, h := padded.Caret(start)
			x1, _, _ := padded.Caret(end)
			if abs32(x0-plain[start]) > 0.01 || abs32(x1-plain[end]-2*pad) > 0.01 || abs32(padded.Width-plainW-2*pad) > 0.01 {
				t.Fatalf("caret edges %.2f to %.2f and width %.2f, want %.2f to %.2f and %.2f",
					x0, x1, padded.Width, plain[start], plain[end]+2*pad, plainW+2*pad)
			}
			if rects := padded.Selection(start, end); len(rects) != 1 || abs32(rects[0].X-x0) > 0.01 || abs32(rects[0].W-(x1-x0)) > 0.01 {
				t.Errorf("selection %v does not cover the box from %.2f to %.2f", rects, x0, x1)
			}
			if n := boxes(); n != 1 {
				t.Fatalf("drew %d styled boxes, want 1", n)
			}
			_ = y
			_ = h

			p0, p1 := caretPoint(tt, ed, start), caretPoint(tt, ed, end)
			tt.Press(Point{p0.X + 1, p0.Y}, 0)
			tt.MoveTo(Point{p1.X - 1, p1.Y})
			tt.Release(Point{p1.X - 1, p1.Y})
			tt.Command("copy")
			if got := tt.Clipboard(); got != "@Scout" {
				t.Errorf("drag copied %q, want @Scout", got)
			}
			ed.setSelection(start, start)
			tt.Frame()
			tt.Key(0, KeyRight)
			if ed.caret != start+1 {
				t.Errorf("Right landed at %d, want %d", ed.caret, start+1)
			}
			tt.Compose("かな", 2)
			if got := boxes(); got != 1 || draft.Peek() != src {
				t.Errorf("composing drew %d boxes with value %q, want the composition in the one box and the original value", got, draft.Peek())
			}
			tt.Compose("", 0)
			if !kind.multi {
				masked.Set(true)
				tt.Frame()
				if got := boxes(); got != 0 || ed.layoutOf(0).Params.Spans != "" {
					t.Errorf("password drew %d boxes with layout spans %q", got, ed.layoutOf(0).Params.Spans)
				}
				masked.Set(false)
			}
			styled.Set(false)
			tt.Frame()
			if boxes() != 0 || ed.layoutOf(0).Width != plainW {
				t.Errorf("removing ranges left %d boxes and width %.2f, want width %.2f", boxes(), ed.layoutOf(0).Width, plainW)
			}
		})
	}
}

// A range's padding widens its line, which wraps sooner, and the text
// grows with it.
func TestTextRangeBoxWrap(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("the canvas-free text engine used by Node.js does not wrap")
	}
	draft := NewSignal("See a command")
	width, styled := NewSignal[float32](300), NewSignal(false)
	tt := NewTester(func() {
		TextAreaBase(draft).TextRanges(func() []TextRange {
			if !styled.Get() {
				return nil
			}
			return []TextRange{{Start: 6, End: 13, PaddingX: 8}}
		}).Style(style.Width(func() float32 { return width.Get() })).Label("Input")
	}, 320, 220)
	ed := editOf(t, tt, "Input")
	l, _, r, _ := tt.e.style(ed.id).edges()
	width.Set(ed.layoutOf(0).Width + l + r + 4)
	tt.Frame()
	if n := len(ed.layoutOf(0).Lines); n != 1 {
		t.Fatalf("the plain text takes %d lines", n)
	}
	height := ed.height()
	styled.Set(true)
	tt.Frame()
	if n, h := len(ed.layoutOf(0).Lines), ed.height(); n <= 1 || h <= height {
		t.Fatalf("padded text has %d lines and height %.2f, plain height %.2f", n, h, height)
	}
	styled.Set(false)
	tt.Frame()
	if h := ed.height(); h != height {
		t.Errorf("height after removing padding is %.2f, want %.2f", h, height)
	}
}

// TestTextRangeOneBox checks that a range draws its box as one, as CSS's
// box-decoration-break: slice draws an inline box: other ranges coloring
// or weighting its runes, and the runs of scripts it holds, neither split
// it nor pad it inside, its carets and hit testing go through it, and
// ranges side by side keep a box each.
func TestTextRangeOneBox(t *testing.T) {
	fill, border, ink := style.RGB(172, 207, 251), style.RGB(14, 61, 108), style.RGB(220, 20, 20)
	const pad = 8
	boxed := func(start, end int) TextRange {
		return TextRange{Start: start, End: end, Background: fill, Radius: 4, PaddingX: pad, BorderWidth: 1, BorderColor: border}
	}
	for _, c := range []struct {
		name, text string
		ranges     []TextRange
		boxes      int
		// edges are carets at the boxes' ends, inner those where the runs
		// of one box meet.
		edges, inner []int
		// Right steps rune by rune up to arrows, short of right-to-left
		// runes, which it crosses as they show.
		arrows int
	}{
		{"span", "to @Scout now", []TextRange{boxed(3, 9), {Start: 5, End: 7, Color: ink}}, 1, []int{3, 9}, []int{5, 7}, 10},
		{"scripts", "to @Scout日本سلام now", []TextRange{boxed(3, 15), {Start: 9, End: 11, Color: ink, Weight: 700}}, 1, []int{3, 15}, []int{9, 11}, 11},
		{"apart", "to @Scout now", []TextRange{boxed(3, 6), boxed(6, 9), {Start: 3, End: 9, Color: ink}}, 2, []int{3, 6, 9}, nil, 10},
	} {
		t.Run(c.name, func(t *testing.T) {
			draft := NewSignal(c.text)
			styled := NewSignal(false)
			tt := NewTester(func() {
				rangedInput(draft, false, func() []TextRange {
					if !styled.Get() {
						// The ranges but the boxes, so that the text
						// differs by their padding alone: a weight
						// changes advances in some fonts.
						return slices.DeleteFunc(slices.Clone(c.ranges), func(r TextRange) bool { return r.PaddingX != 0 })
					}
					return c.ranges
				}, style.Width(360), style.Height(60), style.Padding(10))
			}, 400, 100)
			ed := editOf(t, tt, "Input")
			plain := caretXs(ed.layoutOf(0))
			plainW := ed.layoutOf(0).Width
			styled.Set(true)
			tt.Frame()
			l := ed.layoutOf(0)
			if d := l.Width - plainW; abs32(d-2*pad*float32(c.boxes)) > 0.01 {
				t.Errorf("the boxes widen the text %.2f, want %v", d, 2*pad*c.boxes)
			}
			ops := rangeBoxes(tt, fill)
			if len(ops) != c.boxes {
				t.Fatalf("drew %d boxes, want %d", len(ops), c.boxes)
			}
			for _, op := range ops {
				if slices.Contains(op.Radii[:], 0) || slices.Contains(op.Border[:], 0) || op.BorderColor != sceneColor(border) {
					t.Errorf("a whole box with radii %v and border %v", op.Radii, op.Border)
				}
			}
			if c.boxes == 1 {
				x0, x1 := caretPoint(tt, ed, c.edges[0]).X, caretPoint(tt, ed, c.edges[1]).X
				if r := ops[0].Rect; abs32(r.X-x0) > 1 || abs32(r.X+r.W-x1) > 1 {
					t.Errorf("the box from %.2f to %.2f, its ends' carets at %.2f and %.2f", r.X, r.X+r.W, x0, x1)
				}
			}
			// Inside a box, carets move by its start's padding only.
			for _, i := range c.inner {
				got, _, _ := l.Caret(i)
				if abs32(got-plain[i]-pad) > 0.01 {
					t.Errorf("caret %d moves %.2f, want %v", i, got-plain[i], pad)
				}
			}
			// Clicks at the boxes' ends and inside them land there.
			for _, i := range append(slices.Clone(c.edges), c.inner...) {
				tt.ClickAt(caretPoint(tt, ed, i))
				if ed.caret != i {
					t.Errorf("a click at caret %d landed at %d", i, ed.caret)
				}
			}
			// Arrows step through the box, rune by rune.
			first, last := c.edges[0], c.edges[len(c.edges)-1]
			ed.setSelection(first-1, first-1)
			tt.Frame()
			for i := first; i <= c.arrows; i++ {
				tt.Key(0, KeyRight)
				if ed.caret != i {
					t.Fatalf("Right landed at %d, want %d", ed.caret, i)
				}
			}
			// A selection over the boxes goes from caret to caret, in one
			// piece but where a box ends with a right-to-left word, whose
			// glyphs a browser's selection hugs too, not the padding after.
			x0, _, _ := l.Caret(first - 1)
			x1, _, _ := l.Caret(last + 1)
			r := l.Selection(first-1, last+1)
			pieces := 1
			if c.name == "scripts" {
				pieces = 2
			}
			if len(r) != pieces || abs32(r[0].X-x0) > 0.01 || abs32(r[len(r)-1].X+r[len(r)-1].W-x1) > 0.01 {
				t.Errorf("selection %v, want %d pieces from %.2f to %.2f", r, pieces, x0, x1)
			}
		})
	}
}

// TestTextRangeBoxWraps checks a range's box broken across lines, as
// CSS's box-decoration-break: slice: padded, rounded and bordered at its
// start on the first line and its end on the last, open where the line
// breaks, and one box on each line, though another range splits its runs.
func TestTextRangeBoxWraps(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("the canvas-free text engine used by Node.js does not wrap")
	}
	fill, border, ink := style.RGB(172, 207, 251), style.RGB(14, 61, 108), style.RGB(220, 20, 20)
	const pad = 8
	draft := NewSignal("See a command here")
	styled, width := NewSignal(false), NewSignal[float32](60)
	tt := NewTester(func() {
		TextAreaBase(draft).TextRanges(func() []TextRange {
			if !styled.Get() {
				return nil
			}
			return []TextRange{{Start: 4, End: 18, Background: fill, Radius: 4, PaddingX: pad, BorderWidth: 1, BorderColor: border},
				{Start: 6, End: 9, Color: ink}}
		}).Style(style.Width(func() float32 { return width.Get() })).Label("Input")
	}, 400, 220)
	ed := editOf(t, tt, "Input")
	// The narrowest width "See a command " fits on a line at, with room
	// for the box's padding: not enough for "here".
	for width.Peek() < 400 {
		if l := ed.layoutOf(0); len(l.Lines) == 2 && l.Lines[0].End == 14 {
			break
		}
		width.Set(width.Peek() + 2)
		tt.Frame()
	}
	width.Set(width.Peek() + pad + 2)
	tt.Frame()
	plain := ed.layoutOf(0)
	plainLines := slices.Clone(plain.Lines)
	plainX := caretXs(plain)
	styled.Set(true)
	tt.Frame()
	l := ed.layoutOf(0)
	if len(plainLines) != 2 || len(l.Lines) != 2 || plainLines[0].End != 14 || l.Lines[0].End != 14 {
		t.Fatalf("lines %d and %d, the first to %d and %d", len(plainLines), len(l.Lines), plainLines[0].End, l.Lines[0].End)
	}
	for i := range l.Lines {
		if d := l.Lines[i].Width - plainLines[i].Width; abs32(d-pad) > 0.01 {
			t.Errorf("line %d is %.2f wider, want %v", i, d, pad)
		}
	}
	for _, c := range []struct{ i, by int }{{4, 0}, {7, pad}, {9, pad}, {15, 0}, {17, 0}, {18, pad}} {
		got, _, _ := l.Caret(c.i)
		if abs32(got-plainX[c.i]-float32(c.by)) > 0.01 {
			t.Errorf("caret %d moves %.2f, want %d", c.i, got-plainX[c.i], c.by)
		}
	}
	ops := rangeBoxes(tt, fill)
	if len(ops) != 2 {
		t.Fatalf("drew %d boxes, want one on each line", len(ops))
	}
	first, second := ops[0], ops[1]
	if first.Radii[0] == 0 || first.Radii[3] == 0 || first.Border[3] == 0 || first.Radii[1] != 0 || first.Radii[2] != 0 || first.Border[1] != 0 {
		t.Errorf("the first line's box, open on the right: radii %v, border %v", first.Radii, first.Border)
	}
	if second.Radii[1] == 0 || second.Radii[2] == 0 || second.Border[1] == 0 || second.Radii[0] != 0 || second.Radii[3] != 0 || second.Border[3] != 0 {
		t.Errorf("the second line's box, open on the left: radii %v, border %v", second.Radii, second.Border)
	}
	// Clicks at the line's start and end land at the runes there.
	for _, i := range []int{15, 18} {
		tt.ClickAt(caretPoint(tt, ed, i))
		if ed.caret != i {
			t.Errorf("a click at caret %d landed at %d", i, ed.caret)
		}
	}
	if r := l.Selection(4, 18); len(r) != 2 {
		t.Errorf("the box selected is %v, want a piece on each line", r)
	}
}

// TestTextRangeBoxAcrossParagraphs checks a range's box going on past a
// newline, as past a line's break: open at the end of the first
// paragraph's piece and at the start of the next's.
func TestTextRangeBoxAcrossParagraphs(t *testing.T) {
	fill := style.RGB(172, 207, 251)
	const pad = 8
	for _, name := range []string{"string", "buffer"} {
		t.Run(name, func(t *testing.T) {
			const src = "ab @Sc\nout cd"
			ranges := func() []TextRange {
				return []TextRange{{Start: 3, End: 10, Background: fill, Radius: 4, PaddingX: pad}}
			}
			tt := NewTester(func() {
				var area *TextAreaElement
				if name == "buffer" {
					area = TextAreaBufferBase(NewTextBuffer(src))
				} else {
					area = TextAreaBase(NewSignal(src))
				}
				area.TextRanges(ranges).Style(style.Width(300)).Label("Input")
			}, 320, 220)
			ops := rangeBoxes(tt, fill)
			if len(ops) != 2 {
				t.Fatalf("drew %d boxes, want one in each paragraph", len(ops))
			}
			if r := ops[0].Radii; r[0] == 0 || r[3] == 0 || r[1] != 0 || r[2] != 0 {
				t.Errorf("the first paragraph's box, open on the right: radii %v", r)
			}
			if r := ops[1].Radii; r[1] == 0 || r[2] == 0 || r[0] != 0 || r[3] != 0 {
				t.Errorf("the second paragraph's box, open on the left: radii %v", r)
			}
			ed := editOf(t, tt, "Input")
			for p := range 2 {
				l := ed.layoutOf(p)
				plain := text.Shared().Shape(text.Params{Text: string(l.Runes), Style: l.Params.Style})
				if d := l.Width - plain.Width; abs32(d-pad) > 0.01 {
					t.Errorf("paragraph %d is %.2f wider, want %v", p, d, pad)
				}
			}
		})
	}
}
