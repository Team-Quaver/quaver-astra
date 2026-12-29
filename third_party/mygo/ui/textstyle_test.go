package ui

import (
	"image"
	"image/color"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// layoutOf returns the layout the text labeled s last painted.
func layoutOf(t *testing.T, tt *Tester, s string) *text.Layout {
	t.Helper()
	id := tt.find(s)
	if id == 0 {
		t.Fatalf("no text %q", s)
	}
	l := tt.e.tcache[id].l
	if l == nil {
		t.Fatalf("%q was not laid out", s)
	}
	return l
}

// strokesAndFills returns the glyphs the last frame painted in stroke and
// in fill, and whether every stroke painted before every fill.
func strokesAndFills(tt *Tester, stroke, fill style.Color) (strokes, fills []scene.Glyph, under bool) {
	under = true
	sc := tt.scene()
	for _, op := range sc.Ops {
		if op.Kind != scene.OpGlyphs {
			continue
		}
		for _, g := range sc.Glyphs[op.Start:op.End] {
			switch g.Color {
			case sceneColor(stroke):
				strokes = append(strokes, g)
				under = under && len(fills) == 0
			case sceneColor(fill):
				fills = append(fills, g)
			}
		}
	}
	return strokes, fills, under
}

func TestTextStroke(t *testing.T) {
	black, white := style.RGB(0, 0, 0), style.RGB(255, 255, 255)
	tt := NewTester(func() {
		Text("HH").Style(style.FontSize(32), style.TextColor(black), TextStroke(4, white))
	}, 300, 100)
	strokes, fills, under := strokesAndFills(tt, white, black)
	if len(strokes) != 2 || len(fills) != 2 {
		t.Fatalf("%d strokes, %d fills, want 2 of each", len(strokes), len(fills))
	}
	if !under {
		t.Error("a stroke paints over a glyph's fill")
	}
	for i, s := range strokes {
		f := fills[i]
		// Two DIPs outside the glyph, a pixel of padding beyond. Where the
		// system antialiases the glyph by subpixels (ClearType), its box is
		// a pixel wider each side than the coverage the stroke follows.
		if s.X > f.X-2 || s.Y > f.Y-2 || s.X+s.W < f.X+f.W+2 || s.Y+s.H < f.Y+f.H+2 ||
			s.X < f.X-3 || s.Y < f.Y-3 || s.X+s.W > f.X+f.W+3 || s.Y+s.H > f.Y+f.H+3 {
			t.Errorf("stroke %d at %v,%v %v×%v, its glyph at %v,%v %v×%v", i, s.X, s.Y, s.W, s.H, f.X, f.Y, f.W, f.H)
		}
	}
}

// TestTextStrokeInherited strokes the texts inside an element with its
// stroke, but one whose own stroke is none.
func TestTextStrokeInherited(t *testing.T) {
	black, red := style.RGB(0, 0, 0), style.RGB(255, 0, 0)
	tt := NewTester(func() {
		Column().Style(TextStroke(2, red), style.TextColor(black)).Children(func() {
			Text("A")
			Text("B").Style(TextStroke(0, red))
		})
	}, 300, 100)
	strokes, fills, _ := strokesAndFills(tt, red, black)
	if len(strokes) != 1 || len(fills) != 2 {
		t.Errorf("%d strokes, %d fills, want 1 and 2", len(strokes), len(fills))
	}
}

// TestTextStrokeSpans strokes the text of a span with its own stroke,
// over its paragraph's.
func TestTextStrokeSpans(t *testing.T) {
	black, blue, green := style.RGB(0, 0, 0), style.RGB(0, 0, 255), style.RGB(0, 255, 0)
	tt := NewTester(func() {
		Spans([]Span{{Text: "ab"}, {Text: "cd", Style: TextStroke(2, green)}}).
			Style(style.TextColor(black), TextStroke(2, blue))
	}, 300, 100)
	blues, fills, under := strokesAndFills(tt, blue, black)
	greens, _, _ := strokesAndFills(tt, green, black)
	if len(blues) != 2 || len(greens) != 2 || len(fills) != 4 || !under {
		t.Errorf("%d blue strokes, %d green, %d fills, strokes under: %v; want 2, 2, 4, true", len(blues), len(greens), len(fills), under)
	}
}

// TestTextShadow casts the shadows of two glyphs under them and their
// strokes, offset and blurred as asked.
func TestTextShadow(t *testing.T) {
	black, red, white := style.RGB(0, 0, 0), style.RGB(255, 0, 0), style.RGB(255, 255, 255)
	tt := NewTester(func() {
		Text("HH").Style(style.FontSize(32), style.TextColor(black), TextStroke(1, white), TextShadow(5, 7, 4, red))
	}, 300, 100)
	shadows, fills, under := strokesAndFills(tt, red, black)
	strokes, _, strokesUnder := strokesAndFills(tt, red, white)
	if len(shadows) != 2 || len(fills) != 2 || !under {
		t.Fatalf("%d shadows, %d fills, shadows under: %v; want 2, 2, true", len(shadows), len(fills), under)
	}
	if len(strokes) != 2 || !strokesUnder {
		t.Errorf("shadows under strokes: %v", strokesUnder)
	}
	for i, s := range shadows {
		f := fills[i]
		dx, dy := s.X+s.W/2-(f.X+f.W/2), s.Y+s.H/2-(f.Y+f.H/2)
		// The blur widens it by three sigmas, of half the blur, each side.
		if dx < 4 || dx > 6 || dy < 6 || dy > 8 || s.W < f.W+10 || s.H < f.H+10 {
			t.Errorf("shadow %d at %v,%v %v×%v, its glyph at %v,%v %v×%v", i, s.X, s.Y, s.W, s.H, f.X, f.Y, f.W, f.H)
		}
	}
}

// TestTextShadowSpans casts the shadows of an element's texts, inherited
// but where a text casts none, and of a span's own.
func TestTextShadowSpans(t *testing.T) {
	black, red, blue := style.RGB(0, 0, 0), style.RGB(255, 0, 0), style.RGB(0, 0, 255)
	tt := NewTester(func() {
		Column().Style(TextShadow(1, 1, 0, red), style.TextColor(black)).Children(func() {
			Text("ab")
			Text("cd").Style(TextShadow(0, 0, 0, style.Transparent))
			Spans([]Span{{Text: "ef"}, {Text: "g", Style: TextShadow(0, 2, 0, blue)}})
		})
	}, 300, 100)
	reds, fills, _ := strokesAndFills(tt, red, black)
	blues, _, _ := strokesAndFills(tt, blue, black)
	if len(reds) != 4 || len(blues) != 1 || len(fills) != 7 {
		t.Errorf("%d red shadows, %d blue, %d fills; want 4, 1, 7", len(reds), len(blues), len(fills))
	}
}

// TestTextShadowRenders paints a shadow offset beside its white glyph,
// red, and blurred over more pixels.
func TestTextShadowRenders(t *testing.T) {
	view := func(blur float32) func() {
		return func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Children(func() {
				Text("H").Style(style.FontSize(40), style.TextColor(style.RGB(255, 255, 255)), TextShadow(40, 0, blur, style.RGB(255, 0, 0)))
			})
		}
	}
	sharp, soft := Render(view(0), 140, 60, 1), Render(view(12), 140, 60, 1)
	// The pixels the shadow reddens along the middle row.
	var sharpEdge, softEdge int
	for x := range 140 {
		if c := sharp.RGBAAt(x, 30); c.G < 128 {
			sharpEdge++
		}
		if c := soft.RGBAAt(x, 30); c.G < 250 {
			softEdge++
		}
	}
	if sharpEdge == 0 || softEdge <= sharpEdge {
		t.Errorf("red pixels across the middle: %d sharp, %d blurred", sharpEdge, softEdge)
	}
}

// reddish reports a pixel mostly red.
func reddish(c color.RGBA) bool { return c.R > 150 && c.G < 120 && c.B < 120 }

// redsIn counts the red pixels of img in r, and the rows they are on.
func redsIn(img *image.RGBA, r Rect) (n int, rows map[int]bool) {
	rows = map[int]bool{}
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			if reddish(img.RGBAAt(x, y)) {
				n++
				rows[y] = true
			}
		}
	}
	return n, rows
}

func TestTextDecorations(t *testing.T) {
	red := style.RGB(255, 0, 0)
	for _, tc := range []struct {
		name string
		view func()
		test func(n int, rows map[int]bool) bool
	}{
		{"underline color", func() {
			Text("Hello").Label("t").Style(style.Underline(true), style.DecorationColor(red))
		}, func(n int, rows map[int]bool) bool { return n > 10 && len(rows) == 1 }},
		{"thick strikethrough", func() {
			Text("Hello").Label("t").Style(style.Strikethrough(true), style.DecorationColor(red), style.DecorationThickness(3))
		}, func(n int, rows map[int]bool) bool { return len(rows) == 3 }},
		{"wavy underline", func() {
			Text("Hello world").Label("t").Style(style.WavyUnderline(true), style.DecorationColor(red))
		}, func(n int, rows map[int]bool) bool { return len(rows) >= 2 }},
		{"background", func() {
			Text("Hello").Label("t").Style(style.TextBackground(red))
		}, func(n int, rows map[int]bool) bool { return n > 100 }},
		{"spans", func() {
			Spans([]Span{{Text: "plain "}, {Text: "found", Style: style.Background(red)}, {Text: " typo", Style: style.Of(style.WavyUnderline(true), style.DecorationColor(red))}}).Label("t")
		}, func(n int, rows map[int]bool) bool { return n > 50 }},
		{"spans under the text's color", func() {
			Spans([]Span{{Text: "plain "}, {Text: "typo", Style: style.WavyUnderline(true)}}).Label("t").Style(style.DecorationColor(red))
		}, func(n int, rows map[int]bool) bool { return len(rows) >= 2 }},
	} {
		tt := NewTester(func() {
			// Blue text, which no subpixel (ClearType) fringe of makes
			// reddish.
			Column().Style(style.Align(style.Start), style.TextColor(style.RGB(0, 0, 255))).Children(tc.view)
		}, 300, 60)
		r, _ := tt.Find("t")
		if n, rows := redsIn(tt.Image(), Rect{r.X, r.Y, r.W, r.H + 4}); !tc.test(n, rows) {
			t.Errorf("%s: %d red pixels on %d rows", tc.name, n, len(rows))
		}
	}
}

// TestDottedUnderline checks that a dotted underline is drawn as dots:
// along the row of a solid underline under the same text, some of its
// pixels are lit and some are not, set on the text or above it.
func TestDottedUnderline(t *testing.T) {
	red := style.RGB(255, 0, 0)
	// lit returns the red pixels of the reddest row under the text, and
	// how wide that row's run from its first to its last red pixel is.
	lit := func(view func()) (n, span int) {
		t.Helper()
		tt := NewTester(func() { Column().Style(style.Align(style.Start)).Children(view) }, 300, 60)
		r, ok := tt.Find("t")
		if !ok {
			t.Fatal("no text")
		}
		img := tt.Image()
		for y := int(r.Y); y < int(r.Y+r.H+4); y++ {
			count, first, last := 0, -1, -1
			for x := int(r.X); x < int(r.X+r.W); x++ {
				if c := img.RGBAAt(x, y); c.R > 200 && c.G < 60 && c.B < 60 {
					count++
					if first < 0 {
						first = x
					}
					last = x
				}
			}
			if count > n {
				n, span = count, last-first+1
			}
		}
		return n, span
	}
	solid, _ := lit(func() { Text("Hello world").Label("t").Style(style.Underline(true), style.DecorationColor(red)) })
	for _, v := range []struct {
		name string
		view func()
	}{
		{"text", func() {
			Text("Hello world").Label("t").Style(style.DottedUnderline(true), style.DecorationColor(red))
		}},
		{"inherited", func() {
			Box().Style(style.DottedUnderline(true), style.DecorationColor(red)).Children(func() { Text("Hello world").Label("t") })
		}},
	} {
		n, span := lit(v.view)
		if n == 0 || span < solid*3/4 || n > span*2/3 {
			t.Errorf("%s: %d dotted pixels over %d, a solid underline %d", v.name, n, span, solid)
		}
	}
}

// TestUnderlineOffset checks text-underline-offset: the top of the
// underline that many DIPs below the baseline, set on the text or above
// it, as thick as without it.
func TestUnderlineOffset(t *testing.T) {
	red := style.RGB(255, 0, 0)
	// rows returns the rows of red pixels, from the baseline of the
	// text's first line.
	rows := func(view func()) []int {
		t.Helper()
		tt := NewTester(func() {
			Column().Style(style.Padding(10), style.Align(style.Start), style.TextColor(style.RGB(0, 0, 255))).Children(view)
		}, 300, 80)
		r, _ := tt.Find("t")
		l := layoutOf(t, tt, "t")
		base := int(math.Round(float64(r.Y + l.Lines[0].Baseline)))
		img := tt.Image()
		var out []int
		for y := 0; y < img.Bounds().Dy(); y++ {
			for x := 0; x < img.Bounds().Dx(); x++ {
				if reddish(img.RGBAAt(x, y)) {
					out = append(out, y-base)
					break
				}
			}
		}
		return out
	}
	plain := rows(func() { Text("Hello").Label("t").Style(style.Underline(true), style.DecorationColor(red)) })
	if len(plain) == 0 {
		t.Fatal("no underline")
	}
	for _, off := range []float32{3, 6} {
		for _, v := range []struct {
			name string
			view func()
		}{
			{"text", func() {
				Text("Hello").Label("t").Style(style.Underline(true), style.DecorationColor(red), style.UnderlineOffset(off))
			}},
			{"inherited", func() {
				Box().Style(style.UnderlineOffset(off)).Children(func() {
					Text("Hello").Label("t").Style(style.Underline(true), style.DecorationColor(red))
				})
			}},
		} {
			got := rows(v.view)
			if len(got) != len(plain) || got[0] != int(off) {
				t.Errorf("offset %v, %s: rows %v, without it %v", off, v.name, got, plain)
			}
		}
	}
}

// TestTabSize puts the tab stops of texts every so many spaces, set on
// them or on an element around them.
func TestTabSize(t *testing.T) { checkTabSize(t, NewTester) }

// Each window's text system sets tab stops, though another window's was
// told to first: a Recorder's, or a Tester's, is its own.
func TestTabSizeInEachTextSystem(t *testing.T) {
	NewTester(func() { Text("\tfirst").Style(style.TabSize(4)) }, 200, 100)
	checkTabSize(t, func(view func(), width, height float32) *Tester {
		return testerOn(text.New(), view, width, height)
	})
}

// checkTabSize checks tab stops in a window newTester makes.
func checkTabSize(t *testing.T, newTester func(view func(), width, height float32) *Tester) {
	t.Helper()
	tt := newTester(func() {
		Column().Style(style.TabSize(4), style.Font("monospace"), style.Align(style.Start)).Children(func() {
			Text("    b").Label("four spaces")
			Text("  b").Label("two spaces")
			Text("\tb").Label("four")
			Text("\tb").Label("two").Style(style.TabSize(2))
		})
	}, 400, 300)
	width := func(label string) float32 {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %s", label)
		}
		return r.W
	}
	if four, two := layoutOf(t, tt, "four").Params.Style.TabSize, layoutOf(t, tt, "two").Params.Style.TabSize; four != 4 || two != 2 {
		t.Errorf("tab sizes %v and %v, want 4 and 2", four, two)
	}
	// A tab of 4 columns is as wide as 4 spaces, the box of each rounded
	// up to a whole pixel.
	if a, b := width("four"), width("four spaces"); a != b {
		t.Errorf("a tab of 4 and a letter is %v wide, 4 spaces and the letter %v", a, b)
	}
	if a, b := width("two"), width("two spaces"); a != b {
		t.Errorf("a tab of 2 and a letter is %v wide, 2 spaces and the letter %v", a, b)
	}
	if width("four") <= width("two") {
		t.Errorf("a tab of 4 is no wider than one of 2")
	}
}

func TestLetterSpacingAndFeatures(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Gap(8), style.Align(style.Start)).Children(func() {
			Text("Wide").Label("plain")
			Text("Wide").Label("spaced").Style(style.LetterSpacing(6))
			Row().Style(style.FontFeatures("tnum,liga=0"), style.LetterSpacing(1)).Children(func() {
				Text("12:30").Label("time")
			})
		})
	}, 400, 200)
	plain, _ := tt.Find("plain")
	spaced, _ := tt.Find("spaced")
	if spaced.W < plain.W+3*6 {
		t.Errorf("letter spacing of 6 makes Wide %v wide, from %v", spaced.W, plain.W)
	}
	if s := layoutOf(t, tt, "time").Params.Style; s.Features != "tnum,liga=0" || s.LetterSpacing != 1 {
		t.Errorf("the text inherits features %q and letter spacing %v", s.Features, s.LetterSpacing)
	}
}

// TestFixedLineHeight sets the height of lines in DIPs whatever the font
// size, over a LineHeight around it.
func TestFixedLineHeight(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.LineHeight(3), style.Align(style.Start)).Children(func() {
			Text("a\nb").Label("small").Style(style.FontSize(10), style.FixedLineHeight(30))
			Text("a\nb").Label("large").Style(style.FontSize(20), style.FixedLineHeight(30))
			// Under the font's ascent and descent, as display titles set tight: still 30 a line.
			Text("a\nb").Label("tight").Style(style.FontSize(32), style.FixedLineHeight(30))
		})
	}, 300, 300)
	for _, s := range []string{"small", "large", "tight"} {
		r, _ := tt.Find(s)
		if r.H < 59.5 || r.H > 60.5 {
			t.Errorf("%s: two lines of 30 DIPs are %v high", s, r.H)
		}
	}
}

// Balance wraps a text in as many lines as it would take, of about the
// same length: the last is not a word alone.
func TestBalancedText(t *testing.T) {
	const words = "Balanced headings wrap their words evenly over"
	const s = words + " x"
	// A column a pixel wider than the words but the last, which plain
	// text then holds alone on its last line, in any font.
	width := NewSignal[float32](1000)
	tt := NewTester(func() {
		Column().Style(style.Width(func() float32 { return width.Get() }), style.Align(style.Start)).Children(func() {
			Text(words).Label("words").Style(style.FontSize(20))
			Text(s).Label("plain").Style(style.FontSize(20))
			Text(s).Label("balanced").Style(style.FontSize(20), style.Balance(true))
		})
	}, 1000, 400)
	width.Set(float32(math.Ceil(float64(layoutOf(t, tt, "words").Width))) + 1)
	tt.Frame()
	pl, bl := layoutOf(t, tt, "plain").Lines, layoutOf(t, tt, "balanced").Lines
	if len(pl) < 2 || len(bl) != len(pl) {
		t.Fatalf("%d lines plain, %d balanced", len(pl), len(bl))
	}
	spread := func(lines []text.Line) float32 {
		lo, hi := float32(math.MaxFloat32), float32(0)
		for _, l := range lines {
			lo, hi = min(lo, l.Width), max(hi, l.Width)
		}
		return hi - lo
	}
	if spread(bl) >= spread(pl) {
		t.Errorf("balanced lines spread %v, plain ones %v", spread(bl), spread(pl))
	}
}

// Pretty wraps a paragraph as it would, but for its last line, which takes
// a word from the line before rather than hold one alone.
func TestPrettyText(t *testing.T) { checkPrettyText(t, NewTester) }

// Each window's text system wraps pretty text, though another window's
// asked for it first: a Recorder's, or a Tester's, is its own.
func TestPrettyTextInEachTextSystem(t *testing.T) {
	NewTester(func() { Text("first").Style(style.Pretty(true)) }, 200, 100)
	checkPrettyText(t, func(view func(), width, height float32) *Tester {
		return testerOn(text.New(), view, width, height)
	})
}

// checkPrettyText checks pretty text in windows newTester makes.
func checkPrettyText(t *testing.T, newTester func(view func(), width, height float32) *Tester) {
	t.Helper()
	last := func(l *text.Layout) string {
		line := l.Lines[len(l.Lines)-1]
		return strings.TrimSpace(string(l.Runes[line.Start:line.End]))
	}
	// The first of these texts whose last line, wrapped as it is, is a
	// word alone: where it wraps depends on the system's fonts.
	words := strings.Fields("Body text wraps its words over as many lines as it takes and then ends on a word that is alone x")
	var plain, pretty *text.Layout
	for n := 8; n <= len(words); n++ {
		s := strings.Join(words[:n], " ")
		tt := newTester(func() {
			Column().Style(style.Width(240), style.Align(style.Start)).Children(func() {
				Text(s).Label("plain").Style(style.FontSize(20))
				Text(s).Label("pretty").Style(style.FontSize(20), style.Pretty(true))
			})
		}, 400, 400)
		plain, pretty = layoutOf(t, tt, "plain"), layoutOf(t, tt, "pretty")
		if len(plain.Lines) >= 2 && !strings.Contains(last(plain), " ") {
			break
		}
	}
	pl, pr := plain.Lines, pretty.Lines
	if len(pl) < 2 || strings.Contains(last(plain), " ") {
		t.Fatalf("no text ends on a word alone: %d lines, the last %q", len(pl), last(plain))
	}
	if len(pr) != len(pl) || !strings.Contains(last(pretty), " ") {
		t.Errorf("%d lines pretty, the last %q", len(pr), last(pretty))
	}
	for i := range len(pl) - 2 {
		if pl[i].Start != pr[i].Start || pl[i].End != pr[i].End {
			t.Errorf("line %d moved: %d-%d, pretty %d-%d", i, pl[i].Start, pl[i].End, pr[i].Start, pr[i].End)
		}
	}
}

// TestEllipsis ends a text MaxLines cuts with the mark asked for.
func TestEllipsis(t *testing.T) {
	long := strings.Repeat("A long name that does not fit ", 4)
	tt := NewTester(func() {
		Column().Style(style.Width(120), style.Align(style.Start)).Children(func() {
			Text(long).Label("arrow").Style(style.MaxLines(1), style.Ellipsis(" →"))
		})
	}, 400, 100)
	l := layoutOf(t, tt, "arrow")
	line := l.Lines[0]
	if !l.Truncated || !strings.HasSuffix(string(l.Runes[line.Start:line.End]), "→") && !strings.HasSuffix(strings.TrimSpace(textOfLine(l, line)), "→") {
		t.Errorf("cut %v, the line %q", l.Truncated, textOfLine(l, line))
	}
}

// textOfLine returns what a line of a layout shows, its glyphs' clusters
// included: an ellipsis is a glyph past the text's runes.
func textOfLine(l *text.Layout, line text.Line) string {
	s := string(l.Runes[line.Start:line.End])
	if l.Truncated {
		s += l.Params.Ellipsis
	}
	return s
}

// TestTruncated tells whether the text of an element was cut, after the
// frame that cut it or let it fit: of a text, and of a text inside an
// element, as a button's.
func TestTruncated(t *testing.T) {
	long := strings.Repeat("A long name that does not fit ", 4)
	width := NewSignal(float32(120))
	var cut, fits, plain, box, hidden Reader[bool]
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			cut = Text(long).Style(style.Dynamic(func() style.Attr { return style.Of(style.MaxLines(1), style.Width(width.Get())) })).Truncated()
			fits = Text("Short").Style(style.MaxLines(1), style.Width(120)).Truncated()
			plain = Text(long).Style(style.Width(120)).Truncated()
			box = Row().Style(style.Width(50)).Children(func() {
				Text(long).Style(style.MaxLines(1), style.MinWidth(0))
			}).Truncated()
			hidden = Row().Style(style.Width(50)).Children(func() {
				Text(long).Style(style.MaxLines(1), style.MinWidth(0)).Hidden(true)
			}).Truncated()
		})
	}, 400, 300)
	if !cut.Peek() || !box.Peek() {
		t.Errorf("cut %v, inside a row %v; want true", cut.Peek(), box.Peek())
	}
	if fits.Peek() || plain.Peek() || hidden.Peek() {
		t.Errorf("fits %v, plain %v, hidden %v; want false", fits.Peek(), plain.Peek(), hidden.Peek())
	}
	width.Set(2000)
	tt.Frame()
	if cut.Peek() {
		t.Error("text that fits at its new width is still Truncated")
	}
	width.Set(120)
	tt.Frame()
	if !cut.Peek() {
		t.Error("text narrowed again is not Truncated")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

// TestCaretColor paints the caret of a focused text input in the color
// CaretColor sets on it or on an element around it.
func TestCaretColor(t *testing.T) {
	magenta := style.RGB(255, 0, 255)
	count := func(tt *Tester, want color.RGBA) int {
		img, n := tt.Image(), 0
		for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
			for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
				if img.RGBAAt(x, y) == want {
					n++
				}
			}
		}
		return n
	}
	for name, build := range map[string]func(v *Signal[string]){
		"on the input": func(v *Signal[string]) {
			TextInput(v).Label("field").Style(style.Width(100), style.CaretColor(magenta))
		},
		"inherited": func(v *Signal[string]) {
			Box().Style(style.CaretColor(magenta)).Children(func() { TextInput(v).Label("field").Style(style.Width(100)) })
		},
		"on a text area": func(v *Signal[string]) {
			TextArea(v).Label("field").Style(style.Width(100), style.Height(60), style.CaretColor(magenta))
		},
		"none": func(v *Signal[string]) { TextInput(v).Label("field").Style(style.Width(100)) },
	} {
		v := NewSignal("")
		tt := NewTester(func() { build(v) }, 200, 100)
		tt.Focus("field")
		tt.Frame()
		n := count(tt, color.RGBA{255, 0, 255, 255})
		if name == "none" && n != 0 {
			t.Errorf("without CaretColor: %d pixels of magenta", n)
		} else if name != "none" && n == 0 {
			t.Errorf("%s: no pixel of the caret's color", name)
		}
	}
}

// TestCaretWidthAndPlaceholderColor: CaretWidth widens the caret, and
// PlaceholderColor colors an empty input's placeholder, on the input or
// around it.
func TestCaretWidthAndPlaceholderColor(t *testing.T) {
	magenta := style.RGB(255, 0, 255)
	count := func(tt *Tester) int {
		img, n := tt.Image(), 0
		for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
			for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
				if c := img.RGBAAt(x, y); c.R > 200 && c.B > 200 && c.G < 80 {
					n++
				}
			}
		}
		return n
	}
	caret := func(w float32) int {
		v := NewSignal("")
		tt := NewTester(func() {
			TextInput(v).Label("field").Style(style.Width(100), style.CaretColor(magenta), style.CaretWidth(w))
		}, 200, 100)
		tt.Focus("field")
		tt.Frame()
		return count(tt)
	}
	if thin, wide := caret(0), caret(3); thin == 0 || wide < 3*thin {
		t.Errorf("caret of %d pixels, %d at CaretWidth 3", thin, wide)
	}
	v := NewSignal("")
	tt := NewTester(func() {
		Box().Style(style.PlaceholderColor(magenta)).Children(func() {
			TextInput(v).Placeholder("Name").Label("field").Style(style.Width(100))
		})
	}, 200, 100)
	if count(tt) == 0 {
		t.Error("the placeholder is not in PlaceholderColor")
	}
	v.Set("Ann")
	tt.Frame()
	if n := count(tt); n != 0 {
		t.Errorf("with a value, %d pixels in PlaceholderColor", n)
	}
}

// TestSelectionColor highlights a selection in the color SelectionColor
// sets around it, and others in the theme's.
func TestSelectionColor(t *testing.T) {
	highlight := style.RGB(255, 200, 0)
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Gap(10), style.Align(style.Start)).Children(func() {
			Column().Selectable().Style(style.SelectionColor(highlight)).Children(func() { Text("Colored") })
			Column().Selectable().Children(func() { Text("Plain") })
		})
	}, 300, 150)
	painted := func(name string, c style.Color) bool {
		r, _ := tt.Find(name)
		img := tt.Image()
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			for x := int(r.X); x < int(r.X+r.W); x++ {
				if p := img.RGBAAt(x, y); p.R == c.R && p.G == c.G && p.B == c.B {
					return true
				}
			}
		}
		return false
	}
	selectBetween(t, tt, "Colored", 0, "Colored", 7)
	if !painted("Colored", highlight) {
		t.Error("the selection is not in its color")
	}
	selectBetween(t, tt, "Plain", 0, "Plain", 5)
	if painted("Plain", highlight) {
		t.Error("the plain selection is in the other's color")
	}
}

// TestTextStyleChangesRepaint: a decoration's color changing paints the
// text again and shapes nothing; a tab size changing shapes it anew.
func TestTextStyleChangesRepaint(t *testing.T) {
	red, blue := style.RGB(255, 0, 0), style.RGB(0, 0, 255)
	color := NewSignal(red)
	tabs := NewSignal(float32(2))
	NewTester(func() {}, 10, 10) // the text system's fonts, once
	tt := NewTester(func() {
		Column().Style(style.Dynamic(func() style.Attr { return style.Of(style.DecorationColor(color.Get()), style.TabSize(tabs.Get())) })).Children(func() {
			Text("a\tb").Style(style.Underline(true))
		})
	}, 300, 100)
	before := tt.Stats()
	color.Set(blue)
	tt.Frame()
	if d := tt.Stats().Shaped - before.Shaped; d != 0 {
		t.Errorf("a decoration's color shaped %d texts", d)
	}
	if len(fillsIn(tt, blue)) == 0 {
		t.Error("the underline is not in its new color")
	}
	before = tt.Stats()
	tabs.Set(4)
	tt.Frame()
	if d := tt.Stats().Shaped - before.Shaped; d != 1 {
		t.Errorf("a tab size shaped %d texts, want 1", d)
	}
}

func TestFontFamilies(t *testing.T) {
	families := FontFamilies()
	seen := map[string]bool{}
	for _, f := range families {
		key := strings.ToLower(f.Name)
		if seen[key] {
			t.Errorf("%q listed twice", f.Name)
		}
		seen[key] = true
	}
}

// A text of one line laid out narrower than it was first shaped, as a
// column measures it at its own width, paints in its box: centered, or
// right to left, its line is laid out again at its width rather than
// kept where the wider width aligned it.
func TestTextAlignedNarrowerThanShaped(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Text("Hello").Label("center").Style(style.TextAlign(style.Center))
			Row().Direction(RightToLeft).Children(func() { Text("Hello").Label("rtl") })
		})
	}, 400, 100)
	isDark := func(r, g, b uint8) bool { return r < 120 && g < 120 && b < 120 }
	img := tt.Image()
	for _, l := range []string{"center", "rtl"} {
		if n, _ := countPixels(img, box(t, tt, l), 1, isDark); n < 20 {
			t.Errorf("%s: %d dark pixels of its words in its box %v", l, n, box(t, tt, l))
		}
	}
}

// TestInlineStroke strokes the runs of a RichText with the stroke its
// style gives them, a run's own over the paragraph's, and none with a
// zero width, under all the glyphs.
func TestInlineStroke(t *testing.T) {
	black, blue, green := style.RGB(0, 0, 0), style.RGB(0, 0, 255), style.RGB(0, 255, 0)
	tt := NewTester(func() {
		RichText(func() {
			Text("ab")
			Text("cd").Style(TextStroke(2, green))
			Text("ef").Style(TextStroke(0, blue))
		}).Style(style.TextColor(black), TextStroke(2, blue))
	}, 300, 100)
	blues, fills, under := strokesAndFills(tt, blue, black)
	greens, _, _ := strokesAndFills(tt, green, black)
	if len(blues) != 2 || len(greens) != 2 || len(fills) != 6 || !under {
		t.Errorf("%d blue strokes, %d green, %d fills, strokes under: %v; want 2, 2, 6, true", len(blues), len(greens), len(fills), under)
	}
}

// TestInlineStrokeHidden strokes none of the text of a run hidden or
// faded out, whether the stroke is its own or its paragraph's.
func TestInlineStrokeHidden(t *testing.T) {
	black, blue, green := style.RGB(0, 0, 0), style.RGB(0, 0, 255), style.RGB(0, 255, 0)
	tt := NewTester(func() {
		RichText(func() {
			Text("ab")
			Text("cd").Style(style.Invisible(true))
			Text("ef").Style(TextStroke(2, green), style.Opacity(0))
		}).Style(style.TextColor(black), TextStroke(2, blue))
	}, 300, 100)
	blues, fills, _ := strokesAndFills(tt, blue, black)
	greens, _, _ := strokesAndFills(tt, green, black)
	if len(blues) != 2 || len(greens) != 0 || len(fills) != 2 {
		t.Errorf("%d blue strokes, %d green, %d fills; want 2, 0, 2", len(blues), len(greens), len(fills))
	}
}

// TestMorphStroke moves the glyphs of a text morphing to another with
// their strokes.
func TestMorphStroke(t *testing.T) {
	value := NewSignal("ab")
	white := style.RGB(255, 255, 255)
	tt := NewTester(func() {
		Text(value).Style(TextStroke(2, white)).ContentTransition(ContentTransition{Morph: true, Animation: lin100})
	}, 200, 100)
	value.Set("ba")
	tt.Frame()
	tt.Advance(20 * time.Millisecond)
	// The two move, each with its stroke.
	gs := tt.scene().Glyphs
	if len(gs) != 4 {
		t.Fatalf("halfway from ab to ba, %d glyphs paint, want 2 and their strokes", len(gs))
	}
	strokes := gs[:2]
	for _, g := range gs[2:] {
		for _, s := range strokes {
			if g.Color == s.Color {
				t.Errorf("a glyph in its stroke's color %v", g.Color)
			}
		}
	}
	if strokes[0].Color != sceneColor(white) || strokes[1].Color != strokes[0].Color {
		t.Errorf("strokes in %v and %v", strokes[0].Color, strokes[1].Color)
	}
}

// TestMorphShadow moves the shadows of a text morphing to another with
// their glyphs, as far from them as at rest.
func TestMorphShadow(t *testing.T) {
	value := NewSignal("ab")
	red := style.RGB(255, 0, 0)
	tt := NewTester(func() {
		Text(value).Style(style.FontSize(30), TextShadow(5, 7, 0, red)).ContentTransition(ContentTransition{Morph: true, Animation: lin100})
	}, 200, 100)
	value.Set("ba")
	tt.Frame()
	tt.Advance(20 * time.Millisecond)
	sc := tt.scene()
	gs := sc.Glyphs
	if len(gs) != 4 {
		t.Fatalf("halfway from ab to ba, %d glyphs paint, want 2 and their shadows", len(gs))
	}
	for i, sh := range gs[:2] {
		g := gs[2+i]
		if sh.Color != sceneColor(red) || g.Color == sh.Color {
			t.Fatalf("shadow %d in %v, its glyph in %v", i, sh.Color, g.Color)
		}
		shm, gm := sc.GlyphTransform(&sh), sc.GlyphTransform(&g)
		if dx, dy := sh.X+shm.X-(g.X+gm.X), sh.Y+shm.Y-(g.Y+gm.Y); dx < 4 || dx > 6 || dy < 6 || dy > 8 {
			t.Errorf("shadow %d is %v,%v from its glyph, want 5,7", i, dx, dy)
		}
	}
}
