package text

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// breakAllSystem is breakSystem with BreakAll in use.
func breakAllSystem(shy float32) *System {
	s := breakSystem(shy)
	s.UseBreakAll()
	return s
}

// TestBreakAll breaks lines between any two graphemes, filling each line,
// as CSS's word-break: break-all does (#2786): the whitespace ending a line
// hangs, and the next starts after it. Without it, or before UseBreakAll,
// lines break as they did.
func TestBreakAll(t *testing.T) {
	p := Params{Text: "ab cdef", Style: Style{Size: 10}, Width: 50}
	if got := texts(breakSystem(0).Layout(Params{Text: p.Text, Style: p.Style, Width: p.Width, BreakAll: true})); !slices.Equal(got, []string{"ab ", "cdef"}) {
		t.Errorf("before UseBreakAll: %q", got)
	}
	s := breakAllSystem(0)
	if got := texts(s.Layout(p)); !slices.Equal(got, []string{"ab ", "cdef"}) {
		t.Errorf("without BreakAll: %q", got)
	}
	p.BreakAll = true
	for _, c := range []struct {
		text  string
		width float32
		want  []string
	}{
		{"ab cdef", 50, []string{"ab cd", "ef"}},
		// The spaces ending a line hang, however many.
		{"ab cd ef", 50, []string{"ab cd ", "ef"}},
		{"abcde   fg", 50, []string{"abcde   ", "fg"}},
		{"  abcdef", 50, []string{"  abc", "def"}},
		{"/usr/local/share/mygo", 80, []string{"/usr/loc", "al/share", "/mygo"}},
		// A grapheme wider than the line has it alone, with trailing
		// hanging spaces kept on that line instead of spawning blank lines.
		{"abc", 5, []string{"a", "b", "c"}},
		{"a   bc", 5, []string{"a   ", "b", "c"}},
		// Words kept whole otherwise break too.
		{"aaaaaaaaaaaa b", 50, []string{"aaaaa", "aaaaa", "aa b"}},
		// Each paragraph on its own.
		{"abcdefg\nhi jklmnop", 50, []string{"abcde", "fg", "hi jk", "lmnop"}},
		// U+2028 line separators force line breaks within a paragraph.
		{"alpha\u2028beta", 1000, []string{"alpha\u2028", "beta"}},
		{"alpha\u2028beta", 30, []string{"alp", "ha\u2028", "bet", "a"}},
		{"alpha\u2028", 1000, []string{"alpha\u2028", ""}},
	} {
		p.Text, p.Width = c.text, c.width
		l := s.Layout(p)
		if got := texts(l); !slices.Equal(got, c.want) {
			t.Errorf("%q at %v: %q, want %q", c.text, c.width, got, c.want)
		}
		checkLines(t, l)
	}

	// NoWrap wins over BreakAll.
	p = Params{Text: "ab cdef", Style: Style{Size: 10}, Width: 50, NoWrap: true, BreakAll: true}
	if got := texts(s.Layout(p)); !slices.Equal(got, []string{"ab cdef"}) {
		t.Errorf("with NoWrap: %q", got)
	}

	// Words kept whole, and Korean, which keeps its words whole, break
	// all the same.
	p = Params{Text: "aaaaaaa", Style: Style{Size: 10}, Width: 50, BreakAll: true, NoBreakWords: true}
	if got := texts(s.Layout(p)); !slices.Equal(got, []string{"aaaaa", "aa"}) {
		t.Errorf("with NoBreakWords: %q", got)
	}
	p = Params{Text: "가나 다라마바", Style: Style{Size: 10, Lang: "ko"}, Width: 50, BreakAll: true}
	if got := texts(s.Layout(p)); !slices.Equal(got, []string{"가나 다라", "마바"}) {
		t.Errorf("in Korean: %q", got)
	}

	// The first line indented, narrower by it.
	p = Params{Text: "abcdefghij", Style: Style{Size: 10}, Width: 50, Indent: 20, BreakAll: true}
	if got := texts(s.Layout(p)); !slices.Equal(got, []string{"abc", "defgh", "ij"}) {
		t.Errorf("indented: %q", got)
	}
	// Cut by MaxLines, the last line ends with the ellipsis.
	p = Params{Text: "abcdefghijkl", Style: Style{Size: 10}, Width: 50, MaxLines: 2, BreakAll: true}
	if l := s.Layout(p); len(l.Lines) != 2 || !l.Truncated || lineText(l, 0) != "abcde" {
		t.Errorf("cut to two lines: %q, truncated %v", texts(l), l.Truncated)
	}
	// Balanced, as many lines as wide as they need.
	p = Params{Text: "abcdefghijkl", Style: Style{Size: 10}, Width: 100, BreakAll: true, Balance: true}
	if got := texts(s.Layout(p)); !slices.Equal(got, []string{"abcdef", "ghijkl"}) {
		t.Errorf("balanced: %q", got)
	}

	// LayoutFrom and MeasureHeight keep BreakAll distinct from default wrapping.
	unwrapped := s.Layout(Params{Text: "ab cdef", Style: Style{Size: 10}})
	def := s.LayoutFrom(unwrapped, Params{Text: "ab cdef", Style: Style{Size: 10}, Width: 50})
	brk := s.LayoutFrom(def, Params{Text: "ab cdef", Style: Style{Size: 10}, Width: 50, BreakAll: true})
	if got := texts(brk); !slices.Equal(got, []string{"ab cd", "ef"}) {
		t.Errorf("LayoutFrom BreakAll: %q", got)
	}
	if _, ok := s.MeasureHeight(unwrapped, Params{Text: "ab cdef", Style: Style{Size: 10}, Width: 50, BreakAll: true}); ok {
		t.Error("MeasureHeight unexpectedly took fast path for BreakAll")
	}
}

// TestBreakAllGraphemes keeps a grapheme on one line: a letter with its
// combining marks, an emoji sequence, a flag, a skin-tone modifier, a
// keycap, a Hangul jamo syllable. Lines hold whole graphemes even at a
// width narrower than any of them.
func TestBreakAllGraphemes(t *testing.T) {
	s := breakAllSystem(0)
	graphemes := []string{"e\u0301", "👩‍👩‍👧", "👨‍💻", "🏳️‍🌈", "x", "🇯🇵", "👍🏽", "❤️", "1️⃣", "a\u0308\u0323", "각"}
	text := strings.Join(graphemes, "")
	l := s.Layout(Params{Text: text, Style: Style{Size: 10}, Width: 1, BreakAll: true})
	if got := texts(l); !slices.Equal(got, graphemes) {
		t.Errorf("at width 1: %q, want %q", got, graphemes)
	}
	checkLines(t, l)
	// No grapheme is ever split at any intermediate width either.
	for _, w := range []float32{10, 20, 35, 50} {
		l = s.Layout(Params{Text: text, Style: Style{Size: 10}, Width: w, BreakAll: true})
		checkLines(t, l)
		at := 0
		for _, g := range graphemes {
			gr := len([]rune(g))
			// Every grapheme lies completely inside one line.
			li := l.LineAt(at)
			if l.Lines[li].Start > at || l.Lines[li].End < at+gr {
				t.Errorf("width %v: grapheme %q [%d,%d) split across lines %+v", w, g, at, at+gr, lineRanges(l))
			}
			at += gr
		}
	}
}

// ligatureEngine is breakEngine that shapes "fi" as one glyph of advance 20.
type ligatureEngine struct{ breakEngine }

func (e *ligatureEngine) shape(text []rune, style Style, spans []Span, width float32, rtl, wholeWords bool) []shapedLine {
	lines := e.breakEngine.shape(text, style, spans, width, rtl, wholeWords)
	for i := range lines {
		for j := range lines[i].runs {
			r := &lines[i].runs[j]
			var glyphs []Glyph
			for k := 0; k < len(r.glyphs); k++ {
				g := r.glyphs[k]
				if text[g.Cluster] == 'f' && k+1 < len(r.glyphs) && text[r.glyphs[k+1].Cluster] == 'i' {
					g.Advance += r.glyphs[k+1].Advance
					k++
				}
				glyphs = append(glyphs, g)
			}
			r.glyphs = glyphs
		}
	}
	return lines
}

// TestBreakAllLigatures breaks between graphemes even when the unbroken line
// formed a ligature across the break: shaping each side of the break lets
// "abfide" break into "abf" and "ide" at 30 DIPs, and "fi" into "f" and "i"
// at width 1, matching CSS word-break: break-all across all engines.
func TestBreakAllLigatures(t *testing.T) {
	s := newSystem()
	s.eng = &ligatureEngine{}
	s.UseBreakAll()
	l := s.Layout(Params{Text: "abfide", Style: Style{Size: 10}, Width: 30, BreakAll: true})
	if got := texts(l); !slices.Equal(got, []string{"abf", "ide"}) {
		t.Errorf("abfide at 30: lines %q, want [abf ide]", got)
	}
	checkLines(t, l)
	if l.Lines[0].Width != 30 || l.Lines[1].Width != 30 {
		t.Errorf("widths %v, %v; want 30, 30", l.Lines[0].Width, l.Lines[1].Width)
	}
	// Word-wrap would move "bfide" to line 2 after "a "; BreakAll fills
	// line 1 with "a bf" (breaking the "fi" ligature) and puts "ide" on line 2.
	l = s.Layout(Params{Text: "a bfide", Style: Style{Size: 10}, Width: 40, BreakAll: true})
	if got := texts(l); !slices.Equal(got, []string{"a bf", "ide"}) {
		t.Errorf("a bfide at 40: lines %q, want [\"a bf\" \"ide\"]", got)
	}
	checkLines(t, l)
	// At width 1, even a two-letter ligature breaks into its two graphemes.
	l = s.Layout(Params{Text: "fi", Style: Style{Size: 10}, Width: 1, BreakAll: true})
	if got := texts(l); !slices.Equal(got, []string{"f", "i"}) {
		t.Errorf("fi at 1: lines %q, want [f i]", got)
	}
	checkLines(t, l)
	// When the first letter of the ligature does not fit, keep the break before it.
	l = s.Layout(Params{Text: "ab  fi", Style: Style{Size: 10}, Width: 40, BreakAll: true})
	if got := texts(l); !slices.Equal(got, []string{"ab  ", "fi"}) {
		t.Errorf("ab  fi at 40: lines %q, want [\"ab  \" \"fi\"]", got)
	}
	checkLines(t, l)
}

// TestBreakAllHyphens shows a hyphen where a line breaks at a soft hyphen,
// with room for it, and nothing at the others, whether the engine emits a
// glyph for soft hyphens or omits it (as Core Text and DirectWrite do).
func TestBreakAllHyphens(t *testing.T) {
	for _, omit := range []bool{false, true} {
		s := breakAllSystem(0)
		s.eng.(*breakEngine).omit = omit
		// When the hyphen does not fit after "abc", break before the soft hyphen.
		l := s.Layout(Params{Text: "abc\u00ADdef", Style: Style{Size: 10}, Width: 30, BreakAll: true})
		if got := texts(l); !slices.Equal(got, []string{"abc", "\u00ADdef"}) {
			t.Errorf("omit=%v abc\\u00ADdef at 30: lines %q, want [abc \\u00ADdef]", omit, got)
		}
		if len(l.Lines) > 0 && l.Lines[0].Width != 30 {
			t.Errorf("omit=%v line 0 width %v, want 30", omit, l.Lines[0].Width)
		}
		// When the next grapheme does not fit but the hyphen does, break after soft hyphen.
		l = s.Layout(Params{Text: "abc\u00ADe\u0301fg", Style: Style{Size: 10}, Width: 40, BreakAll: true})
		if got := texts(l); !slices.Equal(got, []string{"abc\u00AD", "e\u0301fg"}) {
			t.Errorf("omit=%v abc\\u00ADéfg at 40: lines %q", omit, got)
		}
		if len(l.Lines) > 0 && l.Lines[0].Width != 40 {
			t.Errorf("omit=%v the line broken at a soft hyphen is %v wide, want 40 with its hyphen", omit, l.Lines[0].Width)
		}
		// Where the next grapheme fits, the line goes on past it.
		l = s.Layout(Params{Text: "abc\u00ADdefg", Style: Style{Size: 10}, Width: 40, BreakAll: true})
		if got := texts(l); !slices.Equal(got, []string{"abc\u00ADd", "efg"}) {
			t.Errorf("omit=%v abc\\u00ADdefg at 40: lines %q", omit, got)
		}
		if len(l.Lines) > 0 && l.Lines[0].Width != 40 {
			t.Errorf("omit=%v the line holding a soft hyphen is %v wide, want 40", omit, l.Lines[0].Width)
		}
	}
}

// tabEngine is breakEngine where '\t' advances to the next multiple of 40 DIPs
// from the start of the shaped slice.
type tabEngine struct{ breakEngine }

func (e *tabEngine) shape(text []rune, style Style, spans []Span, width float32, rtl, wholeWords bool) []shapedLine {
	e.shaped += len(text)
	f := e.font(style)
	run := shapedRun{font: f, start: 0, end: len(text)}
	x := float32(0)
	for i, r := range text {
		adv := float32(10)
		if r == '\t' {
			adv = (float32(int(x/40+1e-4))+1)*40 - x
		}
		run.glyphs = append(run.glyphs, Glyph{Font: f, ID: uint32(r), X: x, Advance: adv, Cluster: i, RTL: rtl})
		x += adv
	}
	return []shapedLine{{start: 0, end: len(text), runs: []shapedRun{run}}}
}

// TestBreakAllTabs shapes lines containing tabs from their own start without
// reshaping every subsequent tab-free line of a long paragraph.
func TestBreakAllTabs(t *testing.T) {
	s := newSystem()
	e := &tabEngine{}
	s.eng = e
	s.UseBreakAll()

	// First line: "a" (10) + "\t" (30->40) + "b" (10->50). Next line: "c" (10) + "\t" (30->40) + "d" (10->50).
	l := s.Layout(Params{Text: "a\tbc\tde", Style: Style{Size: 10}, Width: 50, BreakAll: true})
	if got := texts(l); !slices.Equal(got, []string{"a\tb", "c\td", "e"}) {
		t.Errorf("tabbed lines %q, want [\"a\\tb\" \"c\\td\" \"e\"]", got)
	}
	checkLines(t, l)

	// A long log line with a single leading tab does not reshape O(N^2).
	e.shaped = 0
	long := "INFO\t" + strings.Repeat("x", 500)
	l = s.Layout(Params{Text: long, Style: Style{Size: 10}, Width: 50, BreakAll: true})
	if len(l.Lines) < 10 {
		t.Fatalf("long tabbed log: %d lines", len(l.Lines))
	}
	if e.shaped > 2*len([]rune(long)) {
		t.Errorf("shaped %d runes for a %d-rune paragraph with one leading tab", e.shaped, len([]rune(long)))
	}
}

// trimEngine is breakEngine that draws a fullwidth comma ending the text it
// shapes half as wide, as Core Text trims fullwidth punctuation at a line's
// end.
type trimEngine struct{ breakEngine }

func (e *trimEngine) shape(text []rune, style Style, spans []Span, width float32, rtl, wholeWords bool) []shapedLine {
	lines := e.breakEngine.shape(text, style, spans, width, rtl, wholeWords)
	for i := range lines {
		runs := lines[i].runs
		if len(runs) == 0 {
			continue
		}
		gs := runs[len(runs)-1].glyphs
		if g := &gs[len(gs)-1]; text[g.Cluster] == '，' {
			g.Advance /= 2
		}
	}
	return lines
}

// TestBreakAllTrimmedLineEnd keeps on a line the punctuation that fits it
// as the engine draws it at the line's end, narrower than within the
// paragraph, as Core Text draws a fullwidth comma.
func TestBreakAllTrimmedLineEnd(t *testing.T) {
	s := newSystem()
	s.eng = &trimEngine{}
	s.UseBreakAll()
	l := s.Layout(Params{Text: "ab，cd", Style: Style{Size: 10}, Width: 25, BreakAll: true})
	if got := texts(l); !slices.Equal(got, []string{"ab，", "cd"}) {
		t.Errorf("lines %q, want [ab， cd]", got)
	}
	checkLines(t, l)
	if l.Lines[0].Width != 25 {
		t.Errorf("the first line is %v wide, want 25", l.Lines[0].Width)
	}
	// Narrower still, the comma goes on as it would.
	l = s.Layout(Params{Text: "ab，cd", Style: Style{Size: 10}, Width: 24, BreakAll: true})
	if got := texts(l); !slices.Equal(got, []string{"ab", "，c", "d"}) {
		t.Errorf("at 24: lines %q, want [ab ，c d]", got)
	}
}

// TestBreakAllPaddedAndObjects accounts for span padding and inline object
// widths when breaking lines at grapheme boundaries.
func TestBreakAllPaddedAndObjects(t *testing.T) {
	s := breakAllSystem(0)
	// "ab" (20) + padded "cd" (20 + 2*5 = 30) = 50 -> fits 50; adding "e" overflows.
	spans := EncodeSpans([]Span{{End: 2}, {End: 4, PaddingX: 5}, {End: 6}})
	l := s.Layout(Params{Text: "abcdef", Style: Style{Size: 10}, Spans: spans, Width: 50, BreakAll: true})
	if got := texts(l); !slices.Equal(got, []string{"abcd", "ef"}) {
		t.Errorf("padded spans: %q, want [abcd ef]", got)
	}
	for i, ln := range l.Lines {
		if ln.Width > 50+0.5 {
			t.Errorf("padded line %d width %v > 50", i, ln.Width)
		}
	}

	// Inline object of width 30 beside 10-DIP runes: "a" (10) + obj (30) + "b" (10) = 50.
	objSpans := EncodeSpans([]Span{{End: 1}, {End: 2, ObjectWidth: 30, ObjectHeight: 10}, {End: 4}})
	l = s.Layout(Params{Text: "a\uFFFCbc", Style: Style{Size: 10}, Spans: objSpans, Width: 50, BreakAll: true})
	if got := texts(l); !slices.Equal(got, []string{"a\uFFFCb", "c"}) {
		t.Errorf("inline object: %q, want [\"a\\uFFFCb\" \"c\"]", got)
	}
}

// TestBreakAllMinContent lays out a text at the narrowest width as its
// widest grapheme wide, as the min-content width of an element breaking
// all its lines is.
func TestBreakAllMinContent(t *testing.T) {
	s := breakAllSystem(0)
	text := strings.Repeat("abcdefghij ", 300)
	l := s.Layout(Params{Text: text, Style: Style{Size: 10}, Width: 1, NoBreakWords: true, BreakAll: true})
	// A line a letter, with the space after it hanging.
	if l.Width != 10 || len(l.Lines) != 3000 {
		t.Errorf("%d lines, %v wide; want 3000 lines, 10 wide", len(l.Lines), l.Width)
	}
	// Shaped once, not a line at a time.
	e := s.eng.(*breakEngine)
	e.shaped = 0
	s.Layout(Params{Text: text + "x", Style: Style{Size: 10}, Width: 1, BreakAll: true})
	if n := len(text) + 1; e.shaped != n {
		t.Errorf("shaped %d runes for a paragraph of %d", e.shaped, n)
	}
}

// TestSelectionRangesWrappedSpace verifies that dragging a visual selection
// across wrapped lines preserves trimmed hanging whitespace between lines,
// while stopping at the end of a line still omits the trimmed space.
func TestSelectionRangesWrappedSpace(t *testing.T) {
	s := breakAllSystem(0)
	l := s.Layout(Params{Text: "ab cd ef", Style: Style{Size: 10}, Width: 50, BreakAll: true})
	if got := texts(l); !slices.Equal(got, []string{"ab cd ", "ef"}) {
		t.Fatalf("setup lines %q", got)
	}
	// Selecting across both lines preserves the hanging space at index 5.
	got := l.SelectionRanges(CaretPosition{0, Downstream}, CaretPosition{8, Upstream})
	if !slices.Equal(got, []Range{{0, 8}}) {
		t.Errorf("cross-line selection ranges = %v, want [{0 8}]", got)
	}
	// Selecting to the end of line 0 alone does not include the trimmed space.
	line0 := l.SelectionRanges(CaretPosition{0, Downstream}, CaretPosition{5, Upstream})
	if !slices.Equal(line0, []Range{{0, 5}}) {
		t.Errorf("line 0 selection ranges = %v, want [{0 5}]", line0)
	}
}

// checkLines checks that the lines of a layout hold each rune once, in
// order, and only glyphs of their own runes, from the start of the line.
func checkLines(t *testing.T, l *Layout) {
	t.Helper()
	at := 0
	for i, line := range l.Lines {
		if at < len(l.Runes) && l.Runes[at] == '\n' {
			at++ // the newline between paragraphs
		}
		if line.Start != at {
			t.Errorf("line %d starts at %d, want %d", i, line.Start, at)
		}
		at = line.End
		minX := float32(1e9)
		for _, g := range line.Glyphs {
			if g.Runes > 0 && (g.Cluster < line.Start || g.Cluster >= line.End) {
				t.Errorf("line %d (%d-%d) has a glyph of rune %d", i, line.Start, line.End, g.Cluster)
			}
			minX = min(minX, g.X)
		}
		if len(line.Glyphs) > 0 && minX-line.X > 0.01 {
			t.Errorf("line %d starts its glyphs at %v, %v right of the line", i, minX, minX-line.X)
		}
	}
	if at != len(l.Runes) {
		t.Errorf("the lines end at %d of %d runes", at, len(l.Runes))
	}
}

// TestBreakAllLayout breaks lines between graphemes with the system's text
// engine, as with any other: in a monospaced font five characters wide,
// "ab cdef" takes "ab cd" and "ef" (#2786).
func TestBreakAllLayout(t *testing.T) {
	s := Shared()
	s.UseBreakAll()
	style := Style{Family: "monospace", Size: 16}
	char := s.Layout(Params{Text: "a", Style: style}).Width
	width := 5*char + 0.5
	if _, stub := s.eng.(*stubEngine); !stub {
		if got := texts(s.Layout(Params{Text: "ab cdef", Style: style, Width: width})); !slices.Equal(got, []string{"ab ", "cdef"}) {
			t.Errorf("without BreakAll: %q", got)
		}
	}
	l := s.Layout(Params{Text: "ab cdef", Style: style, Width: width, BreakAll: true})
	if got := texts(l); !slices.Equal(got, []string{"ab cd", "ef"}) {
		t.Errorf("with BreakAll: %q", got)
	}
	checkLines(t, l)
	log := `{"path":"/var/log/mygo/app.log","id":"4f9c2a7e-1b3d"}`
	l = s.Layout(Params{Text: log, Style: style, Width: 20*char + 0.5, BreakAll: true})
	if got := texts(l); !slices.Equal(got, []string{log[:20], log[20:40], log[40:]}) {
		t.Errorf("a line of JSON: %q", got)
	}
	checkLines(t, l)
	for _, line := range l.Lines {
		if line.Width > 20*char+0.5 {
			t.Errorf("a line is %v wide, wider than %v", line.Width, 20*char)
		}
	}

	// Graphemes stay whole, in any font.
	graphemes := []string{"e\u0301", "👩‍👩‍👧", "x", "🇯🇵", "👍🏽", "a\u0308\u0323"}
	l = s.Layout(Params{Text: strings.Join(graphemes, ""), Style: Style{Size: 16}, Width: 1, BreakAll: true})
	if got := texts(l); !slices.Equal(got, graphemes) {
		t.Errorf("at width 1: %q, want %q", got, graphemes)
	}
	checkLines(t, l)

	// Right to left, lines take their runes in order and their glyphs
	// from their own start.
	hebrew := "שלום עולם ומה שלומך היום"
	plain := s.Layout(Params{Text: hebrew, Style: Style{Size: 16}})
	l = s.Layout(Params{Text: hebrew, Style: Style{Size: 16}, Width: plain.Width / 3, BreakAll: true})
	if len(l.Lines) < 3 {
		t.Errorf("Hebrew in %d lines", len(l.Lines))
	}
	checkLines(t, l)
	for i, line := range l.Lines {
		if len(line.Glyphs) == 0 {
			t.Errorf("line %d has no glyphs", i)
		}
		if !line.RTL || line.Width > plain.Width/3+0.5 {
			t.Errorf("line %d: RTL %v, %v wide in %v", i, line.RTL, line.Width, plain.Width/3)
		}
	}

	// Mixed BiDi RTL with trailing space on a wrapped line has no visual gap
	// and preserves all runes in order.
	mixed := "שלום ab cd עולם"
	plainMixed := s.Layout(Params{Text: mixed, Style: Style{Size: 16}})
	l = s.Layout(Params{Text: mixed, Style: Style{Size: 16}, Width: plainMixed.Width * 0.55, BreakAll: true})
	if len(l.Lines) < 2 {
		t.Errorf("mixed BiDi in %d lines", len(l.Lines))
	}
	checkLines(t, l)
	for i, line := range l.Lines {
		maxRight := line.X
		for _, g := range line.Glyphs {
			maxRight = max(maxRight, g.X+g.Advance)
		}
		if maxRight-(line.X+line.Width) > 1.0 {
			t.Errorf("mixed BiDi line %d glyphs extend to %v past line right %v", i, maxRight, line.X+line.Width)
		}
	}

	// Arabic cursive script wraps at grapheme boundaries without overflowing.
	arabic := "مرحبا بكم في عالم النص الطويل"
	plainAr := s.Layout(Params{Text: arabic, Style: Style{Size: 16}})
	l = s.Layout(Params{Text: arabic, Style: Style{Size: 16}, Width: plainAr.Width / 3, BreakAll: true})
	if len(l.Lines) < 3 {
		t.Errorf("Arabic in %d lines", len(l.Lines))
	}
	checkLines(t, l)
	for i, line := range l.Lines {
		if !line.RTL || line.Width > plainAr.Width/3+1.0 {
			t.Errorf("Arabic line %d: RTL %v, %v wide in %v", i, line.RTL, line.Width, plainAr.Width/3)
		}
	}
}

// A whole whose glyphs run in falling cluster order, as a single RTL
// line shapes, slices from its index: every slice keeps its glyphs, in
// visual order moved to the line's start, exactly as scanning finds
// them, even though successive slices lie earlier in the glyphs.
func TestBreakAllDescendingSlice(t *testing.T) {
	text := []rune("abcdefghij")
	glyphs := make([]Glyph, 0, len(text))
	for c := len(text) - 1; c >= 0; c-- {
		glyphs = append(glyphs, Glyph{Cluster: c, Runes: 1, X: float32(len(text)-1-c) * 10, Advance: 10, RTL: true})
	}
	whole := shapedLine{start: 0, end: len(text), runs: []shapedRun{{start: 0, end: len(text), glyphs: glyphs}}}
	b := &allBreaker{text: text, graphemes: make([]bool, len(text))}
	for i := range b.graphemes {
		b.graphemes[i] = true
	}
	if b.measure(whole) {
		t.Fatal("a single RTL direction measured mixed")
	}
	if !b.lineRTL || !b.indexOK {
		t.Fatalf("lineRTL %v, indexOK %v, want both", b.lineRTL, b.indexOK)
	}
	for _, tc := range []struct{ start, end int }{{0, 4}, {4, 7}, {7, 10}, {0, 10}} {
		got, want := b.sliceLine(whole, tc.start, tc.end), scanLine(whole, tc.start, tc.end)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("slice [%d,%d): got %+v, want %+v", tc.start, tc.end, got, want)
		}
	}
}
