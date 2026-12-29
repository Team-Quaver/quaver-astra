//go:build js

package text

import (
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// A layout may still be reading one paragraph as it shapes another,
// even as the room for lines, runs and glyphs grows or is dropped.
func TestClusterRunHostParagraphs(t *testing.T) {
	var e clusterEngine
	e.init(&runRecorder{})
	const text = "abc def ghi"
	first := e.shape([]rune(text), Style{Size: 14}, []Span{{End: 1}, {End: 5}}, 40, false, false)
	for _, s := range []string{"旅", strings.Repeat("x", 600), strings.Repeat("字", maxScratch+1), "a\u0308"} {
		e.shape([]rune(s), Style{Size: 19}, nil, 0, false, false)
	}
	if len(first) != 3 || len(first[0].runs) != 2 {
		t.Fatalf("lost line or run boundaries: %+v", first)
	}
	var got strings.Builder
	for _, l := range first {
		var x float32
		for _, r := range l.runs {
			for _, g := range r.glyphs {
				if g.X != x || g.Cluster != got.Len() || g.Font != r.font || g.Font.Size != 14 {
					t.Fatalf("glyph %d changed: %+v", got.Len(), g)
				}
				got.WriteString(e.glyphs.texts[g.ID])
				x += g.Advance
			}
		}
	}
	if got.String() != text {
		t.Fatalf("first paragraph now %q", got.String())
	}
}

func TestCanvasClusterScratch(t *testing.T) {
	fakeCanvas(t)
	s := newSystem()
	e := newCanvas()
	s.eng = e
	for _, release := range []func(){s.Forget, s.Release} {
		e.shape([]rune("short text"), Style{}, nil, 0, false, false)
		if cap(e.clusters) == 0 || cap(e.shapeScratch.glyphs) == 0 {
			t.Fatal("no room kept for a short text")
		}
		for _, c := range e.clusters[:cap(e.clusters)] {
			if c.font != nil || c.text != "" {
				t.Fatal("cluster kept its font or text")
			}
		}
		release()
		if e.clusters != nil || e.bounds != nil || e.breaks != nil || e.lines != nil || e.runs != nil || e.shapeScratch.glyphs != nil {
			t.Fatal("kept scratch after letting go of fonts")
		}
	}
	// Growing the clusters also writes into the previous backing array.
	e.shape([]rune("short"), Style{}, nil, 0, false, false)
	e.shape([]rune(strings.Repeat("字", maxScratch+1)), Style{}, nil, 10, false, false)
	if e.clusters != nil || max(cap(e.bounds), cap(e.breaks), cap(e.lines), cap(e.runs), cap(e.shapeScratch.glyphs)) > maxScratch {
		t.Fatal("kept a long paragraph's room")
	}
}

type shapedGlyphSnap struct {
	text         string
	run          textRun
	fontSize     float32
	fontShaded   bool
	fontThickens bool
	cluster      int
	rtl          bool
	x            float32
	advance      float32
	object       bool
}

type shapedRunSnap struct {
	fontSize     float32
	fontShaded   bool
	fontThickens bool
	start, end   int
	glyphs       []shapedGlyphSnap
}

type shapedLineSnap struct {
	start, end, mark int
	runs             []shapedRunSnap
}

func snapshotShapedLines(t *testing.T, table *glyphTexts, lines []shapedLine) []shapedLineSnap {
	t.Helper()
	out := make([]shapedLineSnap, len(lines))
	for i, l := range lines {
		ls := shapedLineSnap{start: l.start, end: l.end, mark: l.mark, runs: make([]shapedRunSnap, len(l.runs))}
		for j, r := range l.runs {
			rs := shapedRunSnap{
				fontSize:     r.font.Size,
				fontShaded:   r.font.shaded,
				fontThickens: r.font.thickens,
				start:        r.start,
				end:          r.end,
				glyphs:       make([]shapedGlyphSnap, len(r.glyphs)),
			}
			for k, g := range r.glyphs {
				if g.Font != r.font {
					t.Fatalf("line %d run %d glyph %d: Font pointer mismatch", i, j, k)
				}
				rs.glyphs[k] = shapedGlyphSnap{
					text:         table.texts[g.ID],
					run:          table.run(g.ID),
					fontSize:     g.Font.Size,
					fontShaded:   g.Font.shaded,
					fontThickens: g.Font.thickens,
					cluster:      g.Cluster,
					rtl:          g.RTL,
					x:            g.X,
					advance:      g.Advance,
					object:       g.Object,
				}
			}
			ls.runs[j] = rs
		}
		out[i] = ls
	}
	return out
}

type shapeEquivCase struct {
	name       string
	text       string
	style      Style
	spans      []Span
	width      float32
	rtl        bool
	wholeWords bool
}

func equivCases(koWidth float32) []shapeEquivCase {
	arabicSpans := []string{"بِسْمِ ", "ٱ", "للَّهِ ", "ٱ", "لرَّحْمَ", "ٰ", "نِ ", "بِمُـــؤْمِـــنِـــ", "يـــ", "نَ ", "۝١٦"}
	var arabicText strings.Builder
	var arSp []Span
	n := 0
	for i, piece := range arabicSpans {
		arabicText.WriteString(piece)
		n += len([]rune(piece))
		arSp = append(arSp, Span{End: n, Size: 16 + float32(i%2)*2, Features: string(rune('a' + i%2))})
	}
	return []shapeEquivCase{
		{
			name:  "empty",
			text:  "",
			style: Style{Size: 16},
		},
		{
			name:  "plain_wrap",
			text:  "旅の記録 ライブ 2026 • Concert edition 音乐",
			style: Style{Size: 15},
			width: 165,
		},
		{
			name:  "rtl_mixed_ltr_base",
			text:  "abc عربي (ar) שלום 123 def",
			style: Style{Size: 16},
			width: 95,
			rtl:   false,
		},
		{
			name:  "rtl_mixed_rtl_base",
			text:  "عربي (ar) שלום 123   ",
			style: Style{Size: 16},
			width: 95,
			rtl:   true,
		},
		{
			name:  "arabic_joining_unwrapped",
			text:  arabicText.String(),
			style: Style{Size: 16},
			spans: arSp,
			width: 0,
			rtl:   true,
		},
		{
			name:  "arabic_joining_wrapped",
			text:  arabicText.String(),
			style: Style{Size: 16},
			spans: arSp,
			width: 75,
			rtl:   true,
		},
		{
			name:       "korean_keep_all_wrap",
			text:       "안녕하세요 반갑습니다 오늘은 날씨가 좋네요",
			style:      Style{Size: 16, Lang: "ko"},
			width:      koWidth,
			wholeWords: false,
		},
		{
			name:       "korean_keep_all_whole_words",
			text:       "가나 다라마바사아자 차",
			style:      Style{Size: 16, Lang: "ko"},
			width:      koWidth,
			wholeWords: true,
		},
		{
			name:  "combining_diacritics",
			text:  "e\u0301 a\u0308\u0323 n\u0303 Z\u0300\u0301\u0302 cafe\u0301",
			style: Style{Size: 16},
			width: 55,
		},
		{
			name:  "zwj_emoji_sequences",
			text:  "👩‍👩‍👧‍👦 👍🏽 🇯🇵 🏳️‍🌈 hi 👨‍👩‍👧",
			style: Style{Size: 16},
			width: 65,
		},
		{
			name:  "tabs_unwrapped",
			text:  "\tab\tcd\tefg\thijk",
			style: Style{Size: 16, TabSize: 4, tabStop: 40},
			width: 0,
		},
		{
			name:  "tabs_wrapped",
			text:  "\tab\tcd\tefg\thijk\tlm",
			style: Style{Size: 16, TabSize: 4, tabStop: 40},
			width: 110,
		},
		{
			name:  "object_spans",
			text:  "abc\uFFFCde\uFFFCfg",
			style: Style{Size: 16},
			spans: []Span{{End: 3}, {End: 4, ObjectWidth: 32}, {End: 6}, {End: 7, ObjectWidth: 24}},
			width: 70,
		},
		{
			name:  "huge_single_grapheme_below",
			text:  "a" + strings.Repeat("\u0301", 600),
			style: Style{Size: 16},
			width: 80,
		},
		{
			name:  "huge_single_grapheme_4095",
			text:  "a" + strings.Repeat("\u0301", maxScratch-2),
			style: Style{Size: 16},
		},
		{
			name:  "huge_single_grapheme_4096",
			text:  "a" + strings.Repeat("\u0301", maxScratch-1),
			style: Style{Size: 16},
		},
		{
			name:  "huge_single_grapheme_4097",
			text:  "a" + strings.Repeat("\u0301", maxScratch),
			style: Style{Size: 16},
		},
		{
			name:  "clusters_4095",
			text:  strings.Repeat("字", maxScratch-1),
			style: Style{Size: 16},
			width: 240,
		},
		{
			name:  "clusters_4096",
			text:  strings.Repeat("字", maxScratch),
			style: Style{Size: 16},
			width: 240,
		},
		{
			name:  "clusters_4097",
			text:  strings.Repeat("字", maxScratch+1),
			style: Style{Size: 16},
			width: 240,
		},
	}
}

func checkScratchEquivalence(t *testing.T, newEngine func() *clusterEngine, koWidth float32) {
	t.Helper()
	cases := equivCases(koWidth)

	// Oracle: each case shaped on a brand-new engine with zero prior scratch.
	want := make([][]shapedLineSnap, len(cases))
	for i, tc := range cases {
		fresh := newEngine()
		lines := fresh.shape([]rune(tc.text), tc.style, tc.spans, tc.width, tc.rtl, tc.wholeWords)
		want[i] = snapshotShapedLines(t, fresh.glyphs, lines)
		if tc.name == "korean_keep_all_wrap" && len(lines) < 2 {
			t.Fatalf("korean_keep_all_wrap did not wrap (%d lines) at width %v", len(lines), tc.width)
		}
	}

	warm := newEngine()
	// Prime warm with mixed, RTL, and oversized inputs before comparing.
	for _, seed := range []string{
		"seed عربي (1) 👩‍👩‍👧‍👦",
		strings.Repeat("字", maxScratch+5),
		"short seed",
	} {
		warm.resetScratch()
		warm.shape([]rune(seed), Style{Size: 18}, nil, 80, true, false)
	}

	// Mode 1: cross-layout reset between each case.
	for i, tc := range cases {
		warm.resetScratch()
		lines := warm.shape([]rune(tc.text), tc.style, tc.spans, tc.width, tc.rtl, tc.wholeWords)
		got := snapshotShapedLines(t, warm.glyphs, lines)
		if !reflect.DeepEqual(got, want[i]) {
			t.Fatalf("cross-layout %s: shaped lines differ from fresh engine", tc.name)
		}
		if cap(warm.clusters) > maxScratch || cap(warm.bounds) > maxScratch || cap(warm.breaks) > maxScratch {
			t.Fatalf("cross-layout %s: clusterScratch caps exceeded maxScratch (%d, %d, %d)", tc.name, cap(warm.clusters), cap(warm.bounds), cap(warm.breaks))
		}
		if cap(warm.shapeScratch.glyphs) > maxScratch || cap(warm.runs) > maxScratch || cap(warm.lines) > maxScratch {
			t.Fatalf("cross-layout %s: shapeScratch caps exceeded maxScratch (%d, %d, %d)", tc.name, cap(warm.shapeScratch.glyphs), cap(warm.runs), cap(warm.lines))
		}
		for _, c := range warm.clusters[:cap(warm.clusters)] {
			if c.font != nil || c.text != "" {
				t.Fatalf("cross-layout %s: clusterScratch retained font or text", tc.name)
			}
		}
	}

	// Mode 2: all paragraphs live in one layout (no resetScratch between calls),
	// verifying every earlier paragraph's slices remain intact after later
	// paragraphs grow or drop scratch.
	warm.resetScratch()
	kept := make([][]shapedLine, len(cases))
	for i, tc := range cases {
		kept[i] = warm.shape([]rune(tc.text), tc.style, tc.spans, tc.width, tc.rtl, tc.wholeWords)
	}
	for i, tc := range cases {
		got := snapshotShapedLines(t, warm.glyphs, kept[i])
		if !reflect.DeepEqual(got, want[i]) {
			t.Fatalf("multi-paragraph %s: shaped lines differed or were mutated by later paragraphs", tc.name)
		}
	}
}

func TestClusterRunHostScratchEquivalence(t *testing.T) {
	t.Run("runHost", func(t *testing.T) {
		checkScratchEquivalence(t, func() *clusterEngine {
			var e clusterEngine
			e.init(&runRecorder{})
			return &e
		}, 55)
	})
	t.Run("canvas", func(t *testing.T) {
		fakeCanvas(t)
		probe := newCanvas()
		koWidth := widthBetween(t, probe, Style{Size: 16},
			[]string{"안녕하세요", "반갑습니다", "오늘은 날", "씨가 좋네", "다라마바사", "아자 차"},
			[]string{"안녕하세요 반", "반갑습니다 오", "오늘은 날씨", "씨가 좋네요", "다라마바사아"},
		)
		checkScratchEquivalence(t, func() *clusterEngine {
			return &newCanvas().clusterEngine
		}, koWidth)
	})
}

func TestClusterRunHostScratchBoundaries(t *testing.T) {
	// Single huge grapheme isolates the len(text) > maxScratch guard even when
	// there is only one cluster, two bounds, and one line break.
	for _, n := range []int{maxScratch - 1, maxScratch, maxScratch + 1} {
		var e clusterEngine
		e.init(&paragraphHost{face: Font{Size: 16}})
		text := []rune("a" + strings.Repeat("\u0301", n-1))
		lines := e.shape(text, Style{Size: 16}, nil, 0, false, false)
		if len(lines) != 1 || len(lines[0].runs) != 1 || len(lines[0].runs[0].glyphs) != 1 {
			t.Fatalf("single grapheme len=%d: unexpected lines %+v", n, lines)
		}
		if n <= maxScratch {
			if e.clusters == nil || cap(e.clusters) == 0 || cap(e.bounds) == 0 || cap(e.breaks) == 0 {
				t.Fatalf("single grapheme len=%d: dropped clusterScratch at or below maxScratch", n)
			}
			if cap(e.shapeScratch.glyphs) == 0 {
				t.Fatalf("single grapheme len=%d: dropped shapeScratch at or below maxScratch", n)
			}
		} else {
			if e.clusters != nil || e.bounds != nil || e.breaks != nil {
				t.Fatalf("single grapheme len=%d: kept clusterScratch past maxScratch", n)
			}
		}
	}

	// Multi-grapheme paragraphs at 4095, 4096, 4097 exercise clusterEngine's
	// own scratch cap guards on both clusterScratch and shapeScratch.
	for _, n := range []int{maxScratch - 1, maxScratch, maxScratch + 1} {
		var e clusterEngine
		e.init(&paragraphHost{face: Font{Size: 16}})
		text := []rune(strings.Repeat("字", n))
		lines := e.shape(text, Style{Size: 16}, nil, 0, false, false)
		if len(lines) != 1 || len(lines[0].runs) != 1 || len(lines[0].runs[0].glyphs) != n {
			t.Fatalf("clusters len=%d: got %d glyphs", n, len(lines[0].runs[0].glyphs))
		}
		if max(cap(e.clusters), cap(e.bounds), cap(e.breaks)) > maxScratch {
			t.Fatalf("clusters len=%d: clusterScratch caps exceeded maxScratch (%d, %d, %d)", n, cap(e.clusters), cap(e.bounds), cap(e.breaks))
		}
		if max(cap(e.shapeScratch.glyphs), cap(e.runs), cap(e.lines)) > maxScratch {
			t.Fatalf("clusters len=%d: shapeScratch caps exceeded maxScratch (%d, %d, %d)", n, cap(e.shapeScratch.glyphs), cap(e.runs), cap(e.lines))
		}
		if n <= maxScratch {
			if cap(e.shapeScratch.glyphs) < n || cap(e.shapeScratch.glyphs) > maxScratch {
				t.Fatalf("clusters len=%d: shapeScratch.glyphs cap=%d, want in [%d, %d]", n, cap(e.shapeScratch.glyphs), n, maxScratch)
			}
		} else {
			if e.clusters != nil || e.bounds != nil || e.breaks != nil {
				t.Fatalf("clusters len=%d: kept clusterScratch past maxScratch", n)
			}
			if e.shapeScratch.glyphs != nil || e.runs != nil || e.lines != nil {
				t.Fatalf("clusters len=%d: kept shapeScratch past maxScratch", n)
			}
		}
	}

	// Accumulating multiple paragraphs in one layout past maxScratch drops
	// shapeScratch without mutating either paragraph's returned slices.
	var e clusterEngine
	e.init(&paragraphHost{face: Font{Size: 16}})
	p1 := []rune(strings.Repeat("a", 2050))
	p2 := []rune(strings.Repeat("b", 2050))
	l1 := e.shape(p1, Style{Size: 16}, nil, 0, false, false)
	snap1 := snapshotShapedLines(t, e.glyphs, l1)
	l2 := e.shape(p2, Style{Size: 16}, nil, 0, false, false)
	snap2 := snapshotShapedLines(t, e.glyphs, l2)
	if e.shapeScratch.glyphs != nil || e.runs != nil || e.lines != nil {
		t.Fatal("accumulated multi-paragraph layout past maxScratch kept shapeScratch")
	}
	e.shape([]rune("after drop"), Style{Size: 16}, nil, 0, false, false)
	if !reflect.DeepEqual(snapshotShapedLines(t, e.glyphs, l1), snap1) {
		t.Fatal("first paragraph mutated after multi-paragraph dropScratch")
	}
	if !reflect.DeepEqual(snapshotShapedLines(t, e.glyphs, l2), snap2) {
		t.Fatal("second paragraph mutated after multi-paragraph dropScratch")
	}
}

type layoutGlyphSnap struct {
	font    *Font
	text    string
	id      uint32
	cluster int
	runes   int
	size    float32
	x, y    float32
	advance float32
	rtl     bool
	object  bool
}

type layoutLineSnap struct {
	start, end int
	x, y       float32
	width      float32
	height     float32
	baseline   float32
	rtl        bool
	glyphs     []layoutGlyphSnap
}

func snapshotLayout(l *Layout) []layoutLineSnap {
	out := make([]layoutLineSnap, len(l.Lines))
	for i, ln := range l.Lines {
		ls := layoutLineSnap{
			start:    ln.Start,
			end:      ln.End,
			x:        ln.X,
			y:        ln.Y,
			width:    ln.Width,
			height:   ln.Height,
			baseline: ln.Baseline,
			rtl:      ln.RTL,
			glyphs:   make([]layoutGlyphSnap, len(ln.Glyphs)),
		}
		for j, g := range ln.Glyphs {
			var txt string
			if g.Font != nil {
				if cf, ok := g.Font.data.(*canvasFont); ok && int(g.ID) < len(cf.glyphs.texts) {
					txt = cf.glyphs.texts[g.ID]
				}
			}
			ls.glyphs[j] = layoutGlyphSnap{
				font:    g.Font,
				text:    txt,
				id:      g.ID,
				cluster: g.Cluster,
				runes:   g.Runes,
				size:    g.Size,
				x:       g.X,
				y:       g.Y,
				advance: g.Advance,
				rtl:     g.RTL,
				object:  g.Object,
			}
		}
		out[i] = ls
	}
	return out
}

// A retained Layout and retained shapedLines must remain completely intact
// across Forget, Release, and subsequent shaping of new texts.
func TestCanvasClusterScratchRetainedLayout(t *testing.T) {
	fakeCanvas(t)
	s := newSystem()
	e := newCanvas()
	s.eng = e
	s.UseTabSize()

	keptText := "first paragraph\nعربي (ar) 👩‍👩‍👧‍👦\tEnd\uFFFC"
	keptRunes := []rune(keptText)
	kept := s.Layout(Params{
		Text:  keptText,
		Style: Style{Size: 16, TabSize: 4},
		Spans: EncodeSpans([]Span{{End: 15, Size: 18}, {End: len(keptRunes) - 1}, {End: len(keptRunes), ObjectWidth: 28}}),
		Width: 180,
	})
	wantLayout := snapshotLayout(kept)

	// Also retain raw shapedLine slices directly across forgetGlyphs + reshape.
	rawText := []rune("raw kept عربي (ok) 👩‍👩‍👧‍👦")
	rawTable := e.glyphs
	rawLines := e.shape(rawText, Style{Size: 16}, nil, 90, false, false)
	wantRaw := snapshotShapedLines(t, rawTable, rawLines)

	for _, tc := range []struct {
		name string
		fn   func()
	}{
		{"Forget", s.Forget},
		{"Release", s.Release},
	} {
		tc.fn()
		if e.clusters != nil || e.bounds != nil || e.breaks != nil || e.lines != nil || e.runs != nil || e.shapeScratch.glyphs != nil {
			t.Fatalf("%s: kept scratch after releasing fonts", tc.name)
		}
		for _, p := range []Params{
			{Text: "replacement short text", Style: Style{Size: 12}, Width: 100},
			{Text: "para1\npara2 عربي\npara3 🇯🇵", Style: Style{Size: 22}, Width: 80},
			{Text: strings.Repeat("字", maxScratch+1), Style: Style{Size: 14}, Width: 200},
		} {
			s.Layout(p)
		}
		if got := snapshotLayout(kept); !reflect.DeepEqual(got, wantLayout) {
			t.Fatalf("%s: retained Layout mutated after subsequent layouts", tc.name)
		}
		if got := snapshotShapedLines(t, rawTable, rawLines); !reflect.DeepEqual(got, wantRaw) {
			t.Fatalf("%s: retained shapedLines mutated after subsequent layouts", tc.name)
		}
	}
}

func TestClusterRunHostRetainedHeap(t *testing.T) {
	const n = 100
	host := &paragraphHost{face: Font{Size: 14}}
	text := []rune("Cancel")
	runtime.GC()
	runtime.GC()
	var m0, m1, m2 runtime.MemStats
	runtime.ReadMemStats(&m0)
	engs := make([]clusterEngine, n)
	for i := range engs {
		engs[i].init(host)
		engs[i].shape(text, Style{Size: 14}, nil, 0, false, false)
	}
	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&m1)
	for i := range engs {
		engs[i].forgetGlyphs()
		if engs[i].clusters != nil || engs[i].bounds != nil || engs[i].breaks != nil ||
			engs[i].shapeScratch.glyphs != nil || engs[i].runs != nil || engs[i].lines != nil {
			t.Fatalf("engine %d retained scratch after forgetGlyphs", i)
		}
	}
	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&m2)
	runtime.KeepAlive(engs)
	t.Logf("retained after 1 short shape: %d B/engine; after forgetGlyphs: %d B/engine",
		(int64(m1.HeapAlloc)-int64(m0.HeapAlloc))/n,
		(int64(m2.HeapAlloc)-int64(m0.HeapAlloc))/n)
}

// Like the canvas and Paint engines, return the same font on each call
// so that repeated words find their pen positions.
type paragraphHost struct {
	runRecorder
	face Font
}

func (h *paragraphHost) font(Style) *Font { return &h.face }

func BenchmarkClusterParagraphs(b *testing.B) {
	var e clusterEngine
	e.init(&paragraphHost{face: Font{Size: 15}})
	text := []rune("旅の記録 ライブ 2026 • Concert edition 音乐")
	b.ReportAllocs()
	for b.Loop() {
		e.resetScratch()
		e.shape(text, Style{Size: 15}, nil, 165, false, false)
	}
}

func BenchmarkClusterShortText(b *testing.B) {
	var e clusterEngine
	e.init(&paragraphHost{face: Font{Size: 14}})
	text := []rune("Cancel")
	b.ReportAllocs()
	for b.Loop() {
		e.resetScratch()
		e.shape(text, Style{Size: 14}, nil, 0, false, false)
	}
}

func BenchmarkClusterColdSingleLayout(b *testing.B) {
	host := &paragraphHost{face: Font{Size: 14}}
	text := []rune("Cancel")
	b.ReportAllocs()
	for b.Loop() {
		var e clusterEngine
		e.init(host)
		e.shape(text, Style{Size: 14}, nil, 0, false, false)
	}
}

func BenchmarkClusterMultiParagraphVaried(b *testing.B) {
	var e clusterEngine
	e.init(&paragraphHost{face: Font{Size: 15}})
	paras := [][]rune{
		[]rune("Settings"),
		[]rune("旅の記録 ライブ 2026 • Concert edition 音乐"),
		[]rune("The quick brown fox jumps over the lazy dog."),
		[]rune("عربي (ar) mixed with Latin 2026"),
		[]rune("Hello 👩‍👩‍👧‍👦 e\u0301 world 👍🏽"),
		[]rune("안녕하세요 반갑습니다 오늘은 날씨가 좋네요"),
	}
	styles := []Style{
		{Size: 15},
		{Size: 15},
		{Size: 15},
		{Size: 15},
		{Size: 15},
		{Size: 15, Lang: "ko"},
	}
	b.ReportAllocs()
	for b.Loop() {
		e.resetScratch()
		for i, p := range paras {
			e.shape(p, styles[i], nil, 165, false, false)
		}
	}
}
