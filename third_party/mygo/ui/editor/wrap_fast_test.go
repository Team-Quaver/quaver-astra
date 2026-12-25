package editor

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// canBreakRef is the direct reference definition of soft-wrap break rules
// that breakClass and breakPairMask must match for every Unicode rune pair.
func canBreakRef(prev, r rune) bool {
	if closing(r) || opening(prev) {
		return false
	}
	if prev == ' ' || prev == '\t' {
		return r != ' ' && r != '\t'
	}
	if isCJK(r) || isCJK(prev) {
		return !(r < utf8.RuneSelf && strings.ContainsRune(".,;:!?)]}", r)) && !(prev < utf8.RuneSelf && strings.ContainsRune("([{", prev))
	}
	return isWordRune(prev) != isWordRune(r) && r != ' ' && r != '\t' && !strings.ContainsRune(".,;:)]}>'\"", r)
}

func TestBreakClassMatchesReference(t *testing.T) {
	// Exhaustive 128 x 128 ASCII matrix.
	for a := range rune(utf8.RuneSelf) {
		for b := range rune(utf8.RuneSelf) {
			if got, want := canBreak(a, b), canBreakRef(a, b); got != want {
				t.Fatalf("canBreak(%U, %U) = %v, want %v", a, b, got, want)
			}
		}
	}
	// Canonical representative for each of the 12 break classes.
	reps := [numBreakClasses]rune{
		brkSpace:             ' ',
		brkWord:              'a',
		brkOther:             '+',
		brkASCIIOpen:         '(',
		brkASCIICloseBoth:    '.',
		brkASCIICloseCJK:     '!',
		brkASCIINoBreakAfter: '"',
		brkCJK:               '中',
		brkOpenCJK:           '「',
		brkOpenOther:         '“',
		brkCloseCJK:          '。',
		brkCloseOther:        '”',
	}
	for cls, rep := range reps {
		if got := int(breakClass(rep)); got != cls {
			t.Fatalf("rep %U has class %d, want %d", rep, got, cls)
		}
	}
	// Verify all 12 x 12 class pairs against canBreakRef.
	for _, a := range reps {
		for _, b := range reps {
			if got, want := canBreak(a, b), canBreakRef(a, b); got != want {
				t.Fatalf("canBreak(%U, %U) = %v, want %v", a, b, got, want)
			}
		}
	}
	// Verify every non-ASCII Unicode codepoint has the exact same predicate
	// tuple as its class representative, proving equivalence for all 1.1M x 1.1M pairs.
	type pred struct{ close, open, cjk, word bool }
	predOf := func(r rune) pred {
		return pred{closing(r), opening(r), isCJK(r), isWordRune(r)}
	}
	var repPred [numBreakClasses]pred
	for cls, rep := range reps {
		repPred[cls] = predOf(rep)
	}
	for r := rune(utf8.RuneSelf); r <= unicode.MaxRune; r++ {
		cls := breakClass(r)
		if cls < brkWord || cls >= numBreakClasses {
			t.Fatalf("non-ASCII %U mapped to unexpected class %d", r, cls)
		}
		// Non-ASCII codepoints never hit ASCII punctuation branches in canBreakRef;
		// verify predicate equivalence to the class representative.
		got := predOf(r)
		want := repPred[cls]
		if cls == brkCJK || cls == brkOpenCJK || cls == brkCloseCJK {
			// When isCJK is true, canBreakRef never reads isWordRune.
			got.word, want.word = false, false
		}
		if got != want {
			t.Fatalf("codepoint %U (class %d): pred %+v != rep %U pred %+v", r, cls, got, reps[cls], want)
		}
	}
}

func TestCharWidthsBMPAndReset(t *testing.T) {
	orig := shapeText
	t.Cleanup(func() { shapeText = orig })

	shapedCalls := map[string]int{}
	shapeText = func(_ *text.System, p text.Params) *text.Layout {
		shapedCalls[p.Text]++
		if p.Text == asciiPrintableCode {
			gs := make([]text.Glyph, len(asciiPrintableCode))
			for i := range gs {
				gs[i] = text.Glyph{Cluster: i, Advance: 8}
			}
			return &text.Layout{Width: float32(len(asciiPrintableCode) * 8), Lines: []text.Line{{Glyphs: gs}}}
		}
		r, _ := utf8.DecodeRuneInString(p.Text)
		switch r {
		case 0x0301: // combining acute accent: zero advance
			return &text.Layout{Width: 0}
		case 0xFFFD: // negative width must not be cached as valid
			return &text.Layout{Width: -1}
		default:
			// Distinct sub-pixel fractional width per codepoint.
			return &text.Layout{Width: float32(10) + float32(r%97)*0.125}
		}
	}

	var cw charWidths
	st1 := text.Style{Family: "mono", Size: 14}
	cw.reset(st1, nil)
	if cw.bmp != nil || cw.other != nil {
		t.Fatalf("expected lazy nil bmp/other after ASCII reset")
	}

	// Zero-width combining mark is preserved bit-for-bit and cached.
	if w := cw.of(0x0301); w != 0 {
		t.Fatalf("zero-width rune = %v, want 0", w)
	}
	if w := cw.of(0x0301); w != 0 {
		t.Fatalf("cached zero-width rune = %v, want 0", w)
	}
	if n := shapedCalls[string(rune(0x0301))]; n != 1 {
		t.Fatalf("zero-width rune shaped %d times, want 1", n)
	}

	// More than 4,096 distinct BMP runes stay cached without eviction.
	for r := rune(0x4E00); r < 0x4E00+5000; r++ {
		want := float32(10) + float32(r%97)*0.125
		if got := cw.of(r); math.Float32bits(got) != math.Float32bits(want) {
			t.Fatalf("first of(%U) = %v, want %v", r, got, want)
		}
	}
	for r := rune(0x4E00); r < 0x4E00+5000; r++ {
		want := float32(10) + float32(r%97)*0.125
		if got := cw.of(r); math.Float32bits(got) != math.Float32bits(want) {
			t.Fatalf("cached of(%U) = %v, want %v", r, got, want)
		}
		if n := shapedCalls[string(r)]; n != 1 {
			t.Fatalf("BMP rune %U shaped %d times, want 1", r, n)
		}
	}

	// Non-BMP runes fall back to other map and cache cleanly.
	emoji := rune(0x1F600)
	wantEmoji := float32(10) + float32(emoji%97)*0.125
	if got := cw.of(emoji); got != wantEmoji {
		t.Fatalf("emoji width = %v, want %v", got, wantEmoji)
	}
	if got := cw.of(emoji); got != wantEmoji {
		t.Fatalf("cached emoji width = %v, want %v", got, wantEmoji)
	}
	if n := shapedCalls[string(emoji)]; n != 1 {
		t.Fatalf("emoji shaped %d times, want 1", n)
	}

	// Reset with same style keeps cache; reset with new style clears it.
	cw.reset(st1, nil)
	if cw.bmp == nil || cw.other == nil {
		t.Fatalf("same-style reset cleared caches")
	}
	st2 := text.Style{Family: "mono", Size: 16}
	cw.reset(st2, nil)
	if cw.bmp != nil || cw.other != nil {
		t.Fatalf("new-style reset did not clear bmp/other")
	}
}

func TestRowEndPlainAndWrapRowCountMatchesRowEnd(t *testing.T) {
	st := &State{Buffer: NewBuffer("x"), SoftWrap: true}
	tt := newTester(func() {
		View(st).Style(fillStyle)
	}, 600, 300)
	tt.Frame()
	v := &st.ed.view

	samples := []string{
		"",
		"a",
		"hello world this is a plain ascii line with punctuation: foo(bar, baz)!",
		"    indented line with several words and symbols: a+b == c && d != e;",
		"这是第123行，用于测试软换行的中文文本：每一行都含有若干标点符号、English words 和数字 42。逗号、顿号和句号！",
		"「引文」与（括号）还有“英文引号”和‘单引号’以及English(parens)混合测试。",
		"2-byte: café résumé naïve Привет мир ελληνικά",
		"3-byte edges: \u0800\u0fff\u4dff\u4e00\u9fff\ua000\ud7ff\ue000\uffff",
		"4-byte emoji: 😀🚀🎉👨‍👩‍👧‍👦 mixed 中文 and ASCII",
		// Invalid UTF-8 sequences: lone continuation, overlong 3-byte, surrogate, truncated 3-byte at end.
		"bad\x80utf8 \xe0\x80\x80 \xed\xa0\x80 end\xe4\xb8",
		"superlongwordwithoutanybreakopportunitieswhatsoever1234567890abcdefghijklmnopqrstuvwxyz",
	}

	modes := []WrapIndent{WrapIndentNone, WrapIndentSame, WrapIndentDeeper}
	widths := []float32{12, 40, 85, 160, 320, 600}
	for _, mode := range modes {
		v.setWrapIndent(mode)
		for _, width := range widths {
			v.setWrap(true, width)
			for _, s := range samples {
				for start := range s {
					got := v.rowEndPlain(s, start, 0)
					want := v.rowEnd(s, nil, start, 0)
					if got != want {
						t.Fatalf("mode=%v width=%v start=%d s=%q: rowEndPlain=%d, rowEnd=%d", mode, width, start, s, got, want)
					}
				}
				gotRows := v.wrapRowCount(s, nil)
				wantRows := len(v.wrapBreaks(s, nil, false)) + 1
				if gotRows != wantRows {
					t.Fatalf("mode=%v width=%v s=%q: wrapRowCount=%d, want=%d", mode, width, s, gotRows, wantRows)
				}
			}
		}
	}

	// Non-empty faces path in wrapRowCount matches wrapBreaks(..., false).
	s := "func example(alpha, beta string) error { return nil }"
	faces := []faceRun{{end: 4, face: 1}, {end: 12, face: 0}, {end: len(s), face: 1}}
	v.faceTable = []tokenFace{{}, {bold: true}}
	for _, width := range []float32{40, 100, 200, 500} {
		v.setWrap(true, width)
		got := v.wrapRowCount(s, faces)
		want := len(v.wrapBreaks(s, faces, false)) + 1
		if got != want {
			t.Fatalf("faces width=%v: wrapRowCount=%d, want=%d", width, got, want)
		}
	}
}

func TestExpandTabsIntoMatchesDisplay(t *testing.T) {
	samples := []string{
		"",
		"no tabs here",
		"\tleading",
		"\t\t\tthree",
		"a\tb\tcd\tefg\thijk\t",
		"中文\t对齐\tEnglish\t123",
		strings.Repeat("a", maxTabColumn-2) + "\tafter\tmore",
		strings.Repeat("中", maxTabColumn+5) + "\tbeyond",
	}
	for _, tabSize := range []int{0, 1, 2, 4, 8} {
		v := view{tabSize: tabSize}
		if tabSize == 0 {
			// view.display assumes positive tabSize; mirror view.setStyle's default 4.
			v.tabSize = 4
		}
		var buf []byte
		for _, s := range samples {
			var l lineLayout
			l.text = s
			v.display(&l)
			buf = expandTabsInto(buf[:0], s, tabSize)
			if got := string(buf); got != l.disp {
				t.Fatalf("tabSize=%d s=%q: expandTabsInto=%q, display=%q", tabSize, s, got, l.disp)
			}
		}
	}
}

type statefulTestTokenizer struct {
	calls int
}

func (tk *statefulTestTokenizer) Tokenize(line string, state uint64, dst []Token) ([]Token, uint64) {
	tk.calls++
	if strings.HasPrefix(line, "/*") {
		return append(dst, Token{End: len(line), Kind: TokenComment}), 1
	}
	if state == 1 {
		return append(dst, Token{End: len(line), Kind: TokenKeyword}), 1
	}
	return dst, 0
}

type unconfirmedCustomHL struct {
	calls int
}

func (h *unconfirmedCustomHL) Edit(Snapshot, Snapshot, []Change) {}
func (h *unconfirmedCustomHL) Highlight(int, time.Duration) bool { return false }
func (h *unconfirmedCustomHL) Tokens(int, string, []Token) ([]Token, bool) {
	h.calls++
	return nil, false
}

func TestWrapHintApproxFrontierAndCustomHighlighter(t *testing.T) {
	// Build > 128 lines so diffWrapBounds allocates its hint table.
	var sb strings.Builder
	sb.WriteString("/* start multi-line state\n")
	for range 220 {
		sb.WriteString("plain looking text that becomes styled once frontier passes it\n")
	}
	buf := NewBuffer(sb.String())

	tk := &statefulTestTokenizer{}
	th := newTokenHighlighter(tk, buf.Snapshot())
	var v view
	v.setBuffer(buf)
	v.hl = th
	v.setStyle(Font{Size: 14}, 0, 1, 4)
	// Configure TokenKeyword as bold (with identical mono ASCII widths) so v.styled is true.
	v.faces[TokenKeyword] = 1
	v.faceTable = []tokenFace{{}, {bold: true}}
	v.styled = true
	v.widths.mono = 8
	for c := 32; c < 127; c++ {
		v.widths.ascii[c] = 8
	}
	v.faceWidths = make([]charWidths, 2)
	v.faceWidths[1] = v.widths
	v.faceWidths[1].style = v.faceStyle(1)

	var bounds diffWrapBounds
	target := 200

	// 1. With frontier == 1, line 200 is unconfirmed (state 0, exact=false):
	//    wrapLineNow caches an approx hint with plain=true.
	v.setWrap(true, 160)
	s1 := bounds.scratch(&v, 200, 1)
	if len(s1.hints) == 0 || s1.frontier != 1 {
		t.Fatalf("unexpected scratch: hints=%d frontier=%d", len(s1.hints), s1.frontier)
	}
	v.wrapLineNow(target, &s1)
	if !s1.hints[0].approx || !s1.hints[0].plain || s1.hints[0].size == 0 {
		t.Fatalf("expected approx plain hint, got %+v", s1.hints[0])
	}
	callsAfterFirst := tk.calls

	// 2. Subsequent resize while frontier is still 1 hits the cached approx hint without tokenizing.
	v.setWrap(true, 120)
	s2 := bounds.scratch(&v, 200, 1)
	v.wrapLineNow(target, &s2)
	if tk.calls != callsAfterFirst {
		t.Fatalf("expected cached approx hint hit, tokenizer calls grew from %d to %d", callsAfterFirst, tk.calls)
	}

	// 3. Advance Highlight past line 200: frontier moves past target and state 1 reaches it.
	if !th.Highlight(target+5, time.Hour) {
		t.Fatalf("Highlight did not finish")
	}
	if th.frontier <= target {
		t.Fatalf("frontier = %d, want > %d", th.frontier, target)
	}
	v.setWrap(true, 140)
	s3 := bounds.scratch(&v, 200, 1)
	v.wrapLineNow(target, &s3)
	if s3.hints[0].approx {
		t.Fatalf("expected approx cleared once frontier passed target, got %+v", s3.hints[0])
	}
	if s3.hints[0].plain {
		t.Fatalf("expected plain=false after TokenKeyword became styled at target, got %+v", s3.hints[0])
	}

	// 4. Custom highlighters returning exact=false must never cache approx hints.
	custom := &unconfirmedCustomHL{}
	v.hl = custom
	v.hlGen++
	v.setWrap(true, 150)
	sc := bounds.scratch(&v, 200, 1)
	if sc.frontier != -1 {
		t.Fatalf("custom highlighter frontier = %d, want -1", sc.frontier)
	}
	v.wrapLineNow(target, &sc)
	if sc.hints[0].size != 0 || sc.hints[0].approx {
		t.Fatalf("custom highlighter must not cache unconfirmed hint, got %+v", sc.hints[0])
	}
}

func TestWrapRowsVersionAndNonzero(t *testing.T) {
	var w wrapRows
	w.reset(10, true)
	v0 := w.version
	if w.nonzero != 0 || w.before(10) != 0 {
		t.Fatalf("fresh reset: nonzero=%d before=%d", w.nonzero, w.before(10))
	}
	// Measuring an unknown line as 1 row updates known without bumping version or nonzero.
	w.set(2, 1)
	if w.known != 1 || w.version != v0 || w.nonzero != 0 {
		t.Fatalf("after set(2,1): known=%d version=%d (want %d) nonzero=%d", w.known, w.version, v0, w.nonzero)
	}
	// Wrapping a line past 1 row bumps version and nonzero and updates before().
	w.set(3, 4)
	if w.known != 2 || w.version == v0 || w.nonzero != 1 || w.before(4) != 3 || w.before(3) != 0 {
		t.Fatalf("after set(3,4): known=%d version=%d nonzero=%d before(3)=%d before(4)=%d",
			w.known, w.version, w.nonzero, w.before(3), w.before(4))
	}
	// Unwrapping back to 1 row decrements nonzero and zeroes before().
	v1 := w.version
	w.set(3, 1)
	if w.version == v1 || w.nonzero != 0 || w.before(10) != 0 {
		t.Fatalf("after set(3,1): version=%d nonzero=%d before=%d", w.version, w.nonzero, w.before(10))
	}
	// forget() and splice() keep nonzero and before() consistent.
	w.set(1, 3)
	w.set(5, 2)
	if w.nonzero != 2 || w.before(10) != 3 {
		t.Fatalf("before forget: nonzero=%d before=%d", w.nonzero, w.before(10))
	}
	w.forget(1, 2)
	if w.nonzero != 1 || w.before(10) != 1 {
		t.Fatalf("after forget: nonzero=%d before=%d", w.nonzero, w.before(10))
	}
	w.splice(4, 3, 1)
	if w.nonzero != 0 || w.before(len(w.extra)) != 0 {
		t.Fatalf("after splice: nonzero=%d before=%d", w.nonzero, w.before(len(w.extra)))
	}
}

func TestDiffSplitResizeNoTransientMismatch(t *testing.T) {
	old := bigGo(500)
	lines := strings.Split(old, "\n")
	for i := 10; i < len(lines); i += 50 {
		lines[i] = strings.Replace(lines[i], "err", "e", 1) + " // changed, and extra words to soft-wrap on narrow windows"
	}
	d := &DiffState{
		Old:        NewBuffer(old),
		New:        NewBuffer(strings.Join(lines, "\n")),
		Layout:     DiffSplit,
		Wrap:       true,
		FitContent: true,
	}
	d.Old.SetLanguage(LanguageNamed("go"))
	d.New.SetLanguage(LanguageNamed("go"))
	tt := newTester(func() {
		ui.ScrollView().Style(fillStyle).Children(func() {
			ui.Box().Style(style.Height(100))
			DiffView(d).Style(style.Width(style.Fill))
		})
	}, 1200, 600)
	tt.SetScale(2)
	tt.Frame()
	tt.Frame()

	for _, w := range []int{1180, 900, 720, 1040, 1200} {
		tt.SetSize(w, 600)
		tt.Frame()
		wa, wb := d.eds[0].view.wrapWidth, d.eds[1].view.wrapWidth
		if wa != wb {
			t.Fatalf("width=%d: wrapWidth mismatch old=%v new=%v", w, wa, wb)
		}
		ha, hb := d.eds[0].view.heights.total(), d.eds[1].view.heights.total()
		if math.Abs(ha-hb) > 0.5 {
			t.Fatalf("width=%d: total height mismatch old=%v new=%v", w, ha, hb)
		}
		if !blocksSorted(d.sides[0].blks) || !blocksSorted(d.sides[1].blks) {
			t.Fatalf("width=%d: side blocks not sorted", w)
		}
		// Equal split widths must never emit alignment spacers on unchanged lines.
		for side := range 2 {
			for _, b := range d.sides[side].blks {
				if b.kind == blockSpacer && b.below {
					// Check the line belongs to a hunk.
					if d.model.hunkAt(b.line, side == 0) < 0 {
						t.Fatalf("width=%d side=%d: unexpected alignment spacer on unchanged line %d: %+v", w, side, b.line, b)
					}
				}
			}
		}
	}
}

func TestDiffUnchangedCursorAndAnnotations(t *testing.T) {
	// Build a file with long unchanged lines (to trigger unequal-width wrapping
	// via SplitPercent) and two hunks separated by collapsed unchanged lines.
	var oldLines, newLines []string
	for range 60 {
		line := strings.Repeat("word ", 20) + "line"
		oldLines = append(oldLines, line)
		newLines = append(newLines, line)
	}
	newLines[2] = "changed near top"
	newLines[55] = "changed near bottom"

	d := &DiffState{
		Old:          NewBuffer(strings.Join(oldLines, "\n") + "\n"),
		New:          NewBuffer(strings.Join(newLines, "\n") + "\n"),
		Layout:       DiffSplit,
		Wrap:         true,
		SplitPercent: 30, // forces viewA.wrapWidth != viewB.wrapWidth -> alignRows=true
		Annotations: []DiffAnnotation{
			{Side: DiffOld, Line: 4, Height: 24},  // visible unchanged line (within context of hunk 0)
			{Side: DiffNew, Line: 25, Height: 30}, // hidden unchanged line (inside collapsed gap)
			{Side: DiffNew, Line: 53, Height: 18}, // visible unchanged line (within context of hunk 1)
		},
	}
	tt := newTester(func() {
		DiffView(d).Style(fillStyle)
	}, 900, 500)
	tt.Frame()
	tt.Frame()

	// Hidden line 25's annotation must not produce a block on either side.
	for side := range 2 {
		for _, b := range d.sides[side].blks {
			if b.kind == blockAnnotation && b.line == 25 {
				t.Fatalf("side %d emitted annotation block for hidden line 25: %+v", side, b)
			}
		}
	}
	// Visible annotations on lines 4 (old) and 53 (new) must be present with idNum set.
	hasAnn := func(side, line int) bool {
		return slices.ContainsFunc(d.sides[side].blks, func(b block) bool {
			return b.kind == blockAnnotation && b.line == line && b.idNum == line
		})
	}
	if !hasAnn(0, 4) || !hasAnn(1, 53) {
		t.Fatalf("missing visible annotations: old=%+v new=%+v", d.sides[0].blks, d.sides[1].blks)
	}
	// With SplitPercent=30 and long visible unchanged lines, the wider new side
	// must have alignment spacers on visible unchanged lines matching the narrower old side.
	hasAlignSpacer := slices.ContainsFunc(d.sides[1].blks, func(b block) bool {
		return b.kind == blockSpacer && b.below && b.line == 4
	})
	if !hasAlignSpacer {
		t.Fatalf("expected alignment spacer on new side visible unchanged line 4, got %+v", d.sides[1].blks)
	}
}
