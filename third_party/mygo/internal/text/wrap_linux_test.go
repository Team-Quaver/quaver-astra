//go:build linux && !android && (amd64 || arm64 || loong64)

package text

import (
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"testing"
)

// Latin text wrapped from one line is what Pango wraps, for any text made of
// what wrapping takes, at any width, in a font's first checks and beyond.
func TestPangoWrapFuzz(t *testing.T) {
	iterations := 400
	if n, err := strconv.Atoi(os.Getenv("MYGO_WRAP_FUZZ")); err == nil {
		iterations = n
	}
	words := []string{"a", "I", "to", "the", "window", "layout", "AVATAR", "Type", "fi", "ffl", "office", "don't", "well-known", "e.g.", "U.S.A.", "1,234.56", "3.14", "$5", "50%", "a/b", "http://example.com/path?q=1&r=2", "(paren)", "[box]", "{curly}", "\"quoted\"", "'single'", "end.", "yes,", "stop;", "wait:", "what?", "no!", "x+y", "a=b", "#tag", "@me", "under_score", "<tag>", "~", "*star*", "pipe|", `back\slash`, "café", "Über", "señor", "naïve", "Ærø", "garçon", "verylongwordthatdoesnotfitalineandhastobrokenbypango", "--", "-", "...", "A-1", "1-2", "T.", "V,", "Y.", "L'", "f)", "ß"}
	seps := []string{" ", " ", " ", " ", "  ", "   ", "", "-", "/"}
	styles := []Style{{Size: 13}, {Size: 14, Weight: 700}, {Size: 13, Italic: true}, {Size: 15, Family: "serif"}, {Size: 12, Family: "sans-serif"}, {Size: 13, Family: "monospace"}, {Size: 13, Lang: "en-US"}}
	rng := rand.New(rand.NewPCG(1, 2))
	s := newSystem()
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.engine().(*pangoEngine)
	wrapped, leftOut := 0, 0
	defer func() { t.Logf("%d wrappings compared, %d left to Pango", wrapped, leftOut) }()
	for it := range iterations {
		var b strings.Builder
		for range 1 + rng.IntN(80) {
			b.WriteString(words[rng.IntN(len(words))])
			b.WriteString(seps[rng.IntN(len(seps))])
		}
		text := []rune(strings.TrimRight(b.String(), " "))
		style := styles[it%len(styles)]
		if !wrapsFromWholePango(text, style, nil, 1, false, false) {
			continue
		}
		skey := styleKey(style)
		for _, width := range []float32{float32(20 + rng.IntN(100)), float32(100 + rng.IntN(400)), float32(300+rng.IntN(500)) + rng.Float32()} {
			e.resetScratch()
			if f := e.wrapFonts[skey]; f != nil {
				f.checked = wrapCheckedFirst
				f.lines = 1
			}
			got := e.wrapWhole(text, style, width)
			if got == nil {
				leftOut++
				continue
			}
			wrapped++
			want := e.layoutLines(text, style, nil, width, false, false, nil)
			if !sameLines(got, want) {
				reportPango(t, text, style, width, got, want)
				return
			}
		}
	}
	for k, f := range e.wrapFonts {
		if f.disagreed {
			t.Errorf("%+v disagreed with Pango", k)
		}
	}
	if wrapped == 0 {
		t.Error("nothing was wrapped from one line")
	}
}

// A text wrapped across widths is kept while frames wrap it, and let go of
// after.
func TestPangoWrapKept(t *testing.T) {
	s := newSystem()
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.engine().(*pangoEngine)
	text := []rune("the window layout wraps again at every width of the window")
	style := Style{Size: 13}
	for w := 100; w < 140; w++ {
		e.resetScratch()
		if e.wrapWhole(text, style, float32(w)) == nil {
			t.Fatalf("not wrapped from one line at %d", w)
		}
		e.endFrame()
	}
	if len(e.wholes) != 1 {
		t.Fatalf("%d texts kept, want 1", len(e.wholes))
	}
	for range keptWholeFrames + 1 {
		e.endFrame()
	}
	if len(e.wholes) != 0 {
		t.Errorf("%d texts kept after they stopped wrapping", len(e.wholes))
	}
}

// A word longer than the line breaks mid-word from the one line, as
// Pango breaks it, instead of leaving the paragraph to Pango's
// quadratic wrap of the overlong word.
func TestPangoWrapOverlongWord(t *testing.T) {
	s := newSystem()
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.engine().(*pangoEngine)
	style := Style{Size: 13}
	for ci, tc := range []struct {
		text  string
		width float32
	}{
		{strings.Repeat("x", 5000), 100},
		{strings.Repeat("x", 5000), 40},
		{"the " + strings.Repeat("y", 500), 100},
		{strings.Repeat("don't", 800), 41},
		{strings.Repeat("12345abcde", 400), 50},
		{strings.Repeat("café", 1000), 60},
	} {
		text := []rune(tc.text)
		e.resetScratch()
		got := e.wrapWhole(text, style, tc.width)
		if got == nil {
			t.Fatalf("case %d width %v: overlong word left to Pango", ci, tc.width)
		}
		want := e.layoutLines(text, style, nil, tc.width, false, false, nil)
		if !sameLines(got, want) {
			reportPango(t, text, style, tc.width, got, want)
			return
		}
	}
	if f := e.wrapFonts[styleKey(style)]; f != nil && f.disagreed {
		t.Error("overlong wrapping disagreed with Pango")
	}
}

// Counting an overlong apostrophe token's lines at a new width must
// not rest on mid-word break predictions alone: a break landing
// before an apostrophe carries no hyphen, which text shaped at other
// widths never checked. Declining is the safe answer.
func TestPangoMeasureOverlongWord(t *testing.T) {
	s := newSystem()
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.engine().(*pangoEngine)
	style := Style{Size: 13}
	text := []rune(strings.Repeat("don't", 60))
	e.resetScratch()
	e.wrapWhole(text, style, 100)
	f := e.wrapFonts[styleKey(style)]
	if f == nil {
		t.Fatal("no wrap font for the style")
	}
	f.checked = wrapCheckedFirst
	f.lines = 1
	f.disagreed = false
	e.resetScratch()
	lines, _, ok := e.measureWrappedLines(text, style, 41, false, false)
	if !ok {
		return
	}
	want := len(e.layoutLines(text, style, nil, 41, false, false, nil))
	if lines != want {
		t.Fatalf("counted %d lines, Pango wraps %d", lines, want)
	}
}

// reportPango tells the first line where wrapped text differs from Pango's.
func reportPango(t *testing.T, text []rune, style Style, width float32, got, want []shapedLine) {
	t.Helper()
	t.Logf("text %q", string(text))
	for i := range min(len(got), len(want)) {
		if got[i].start != want[i].start || got[i].end != want[i].end {
			t.Fatalf("in %+v at %v, line %d is %q, Pango's %q", style, width, i, string(text[got[i].start:got[i].end]), string(text[want[i].start:want[i].end]))
		}
		if !sameLines(got[i:i+1], want[i:i+1]) {
			x, y := got[i].runs, want[i].runs
			t.Errorf("in %+v at %v, line %d %q has %d runs, Pango's %d", style, width, i, string(text[got[i].start:got[i].end]), len(x), len(y))
			if len(x) == 1 && len(y) == 1 {
				for k := range min(len(x[0].glyphs), len(y[0].glyphs)) {
					g, h := x[0].glyphs[k], y[0].glyphs[k]
					if g.ID != h.ID || g.X != h.X || g.Advance != h.Advance {
						t.Errorf("  glyph %d (%q): id %d/%d x %v/%v advance %v/%v", k, string(text[g.Cluster]), g.ID, h.ID, g.X, h.X, g.Advance, h.Advance)
					}
				}
			}
			t.FailNow()
		}
	}
	t.Fatalf("in %+v at %v, %d lines, Pango's %d", style, width, len(got), len(want))
}

// Prose of plain words wraps from one line in every font, as Pango wraps it.
func TestPangoWrapProse(t *testing.T) {
	words := []string{"a", "I", "to", "the", "window", "layout", "AVATAR", "Type", "don't", "end.", "yes,", "stop;", "wait:", "what?", "no!", "(paren)", "\"quoted\"", "café", "Über", "señor", "naïve", "Ærø", "garçon", "T.", "V,", "Y.", "L'", "ß", "WAVE", "Toyota", "AVAST", "1984", "x2"}
	styles := []Style{{Size: 13}, {Size: 14, Weight: 700}, {Size: 13, Italic: true}, {Size: 15, Family: "serif"}, {Size: 12, Family: "sans-serif"}, {Size: 13, Family: "monospace"}, {Size: 13, Lang: "en-US"}}
	rng := rand.New(rand.NewPCG(3, 4))
	s := newSystem()
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.engine().(*pangoEngine)
	wrapped, leftOut := 0, 0
	for it := range 600 {
		var b strings.Builder
		for k := range 1 + rng.IntN(70) {
			if k > 0 {
				b.WriteString(" ")
			}
			b.WriteString(words[rng.IntN(len(words))])
		}
		text := []rune(b.String())
		style := styles[it%len(styles)]
		skey := styleKey(style)
		for _, width := range []float32{float32(60 + rng.IntN(100)), float32(150+rng.IntN(400)) + rng.Float32()} {
			e.resetScratch()
			if f := e.wrapFonts[skey]; f != nil {
				f.checked = wrapCheckedFirst
				f.lines = 1
			}
			got := e.wrapWhole(text, style, width)
			if got == nil {
				leftOut++
				continue
			}
			wrapped++
			if want := e.layoutLines(text, style, nil, width, false, false, nil); !sameLines(got, want) {
				reportPango(t, text, style, width, got, want)
			}
		}
	}
	t.Logf("%d wrappings compared, %d left to Pango", wrapped, leftOut)
	if leftOut > wrapped/10 {
		t.Errorf("%d of %d wrappings left to Pango", leftOut, wrapped+leftOut)
	}
}

// A text wrapped from its one line across widths measures its height at a new
// width from that line, without laying it out, as LayoutFrom lays it out.
func TestPangoMeasureHeight(t *testing.T) {
	words := []string{"window", "layout", "AVATAR", "Type", "don't", "end.", "yes,", "what?", "(paren)", "\"quoted\"", "café", "WAVE", "1984", "a", "to"}
	styles := []Style{{Size: 13}, {Size: 14, Weight: 700}, {Size: 13, Italic: true}, {Size: 15, Family: "serif"}, {Size: 12, Family: "sans-serif"}, {Size: 13, Lang: "en-US"}}
	rng := rand.New(rand.NewPCG(5, 6))
	s := newSystem()
	measured := 0
	for it := range 60 {
		var b strings.Builder
		for k := range 10 + rng.IntN(70) {
			if k > 0 {
				b.WriteString(" ")
			}
			b.WriteString(words[rng.IntN(len(words))])
		}
		p := Params{Text: b.String(), Style: styles[it%len(styles)]}
		var l *Layout
		for w := 100; w <= 700; w += 23 {
			p.Width = float32(w) + rng.Float32()
			h, ok := s.MeasureHeight(l, p)
			l = s.LayoutFrom(l, p)
			if !ok {
				continue
			}
			measured++
			if h != l.Height {
				t.Fatalf("in %+v at %v: MeasureHeight %v != LayoutFrom %v", p.Style, p.Width, h, l.Height)
			}
		}
		s.EndFrame()
	}
	if measured == 0 {
		t.Fatal("MeasureHeight never ran")
	}
}

func TestPangoDescCacheEviction(t *testing.T) {
	s := newSystem()
	// Non-ASCII text ensures shaping goes through layoutLines and e.desc().
	sample := "héllo — wörld"
	small := s.Layout(Params{Text: sample, Style: Style{Size: 10}})
	// Evict the 256-entry desc cache so newly allocated PangoFontDescriptions
	// may reuse previously freed addresses.
	for i := range 270 {
		_ = s.Layout(Params{Text: sample, Style: Style{Size: 10 + float32(i)*0.25}})
	}
	big := s.Layout(Params{Text: sample, Style: Style{Size: 40}})
	if big.Width <= small.Width*2 {
		t.Fatalf("after desc cache eviction: big.Width=%v, small.Width=%v (reused layout kept stale font?)", big.Width, small.Width)
	}
	again := s.Layout(Params{Text: sample, Style: Style{Size: 10}})
	if again.Width != small.Width {
		t.Fatalf("after desc cache eviction: small width changed from %v to %v", small.Width, again.Width)
	}
}
