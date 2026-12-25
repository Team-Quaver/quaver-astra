//go:build windows && (amd64 || arm64)

package text

import (
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"testing"
)

// Latin text wrapped from one line is what DirectWrite wraps, for any text
// made of what wrapping takes, at any width, in a font's first checks and
// beyond.
func TestDWriteWrapFuzz(t *testing.T) {
	iterations := 400
	if n, err := strconv.Atoi(os.Getenv("MYGO_WRAP_FUZZ")); err == nil {
		iterations = n
	}
	words := []string{"a", "I", "to", "the", "window", "layout", "AVATAR", "Type", "fi", "ffl", "office", "don't", "well-known", "e.g.", "U.S.A.", "1,234.56", "3.14", "$5", "50%", "a/b", "http://example.com/path?q=1&r=2", "(paren)", "[box]", "{curly}", "\"quoted\"", "'single'", "end.", "yes,", "stop;", "wait:", "what?", "no!", "x+y", "a=b", "#tag", "@me", "under_score", "<tag>", "~", "*star*", "pipe|", `back\slash`, "café", "Über", "señor", "naïve", "Ærø", "garçon", "verylongwordthatdoesnotfitalineandhastobrokenbydirectwrite", "--", "-", "...", "A-1", "1-2", "T.", "V,", "Y.", "L'", "f)", "ß"}
	seps := []string{" ", " ", " ", " ", "  ", "   ", "", "-", "/"}
	styles := []Style{{Size: 13}, {Size: 14, Weight: 700}, {Size: 13, Italic: true}, {Size: 15, Family: "Georgia"}, {Size: 12, Family: "Arial"}, {Size: 13, Family: "Consolas"}, {Size: 16, Family: "Times New Roman"}, {Size: 13, Family: "Calibri"}, {Size: 13, Lang: "en-US"}}
	rng := rand.New(rand.NewPCG(1, 2))
	s := newSystem()
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.engine().(*dwrite)
	wrapped, leftOut := 0, 0
	defer func() { t.Logf("%d wrappings compared, %d left to DirectWrite", wrapped, leftOut) }()
	for it := range iterations {
		var b strings.Builder
		for range 1 + rng.IntN(80) {
			b.WriteString(words[rng.IntN(len(words))])
			b.WriteString(seps[rng.IntN(len(seps))])
		}
		text := []rune(b.String())
		style := styles[it%len(styles)]
		if !wrapsFromWhole(text, style, nil, 1, false, false) {
			continue
		}
		family, custom := e.family(style.Family)
		format := formatKey{style.Family, family, custom, style.weight(), style.Italic, style.FontSize(), style.Lang}
		for _, width := range []float32{float32(20 + rng.IntN(100)), float32(100 + rng.IntN(400)), float32(300+rng.IntN(500)) + rng.Float32()} {
			e.resetScratch()
			// Every wrapping checked by the test, not only some.
			if f := e.wrapFonts[format]; f != nil {
				f.checked = wrapCheckedFirst
				f.lines = 1
			}
			got := e.wrapWhole(text, style, width)
			if got == nil {
				// What does not shape as a glyph for each rune, or may
				// break otherwise, stays with DirectWrite.
				leftOut++
				continue
			}
			wrapped++
			want := e.shapeText(text, style, nil, width, false, false)
			if !sameLines(got, want) {
				report(t, text, style, width, got, want)
				return
			}
		}
	}
	for k, f := range e.wrapFonts {
		if f.disagreed {
			t.Errorf("%+v disagreed with DirectWrite", k)
		}
	}
	if wrapped == 0 {
		t.Error("nothing was wrapped from one line")
	}
}

// A text wrapped across widths is kept while frames wrap it, and let go of
// after.
func TestDWriteWrapKept(t *testing.T) {
	s := newSystem()
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.engine().(*dwrite)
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

// report tells the first line where wrapped text differs from DirectWrite's.
func report(t *testing.T, text []rune, style Style, width float32, got, want []shapedLine) {
	t.Helper()
	t.Logf("text %q", string(text))
	for i := range min(len(got), len(want)) {
		if got[i].start != want[i].start || got[i].end != want[i].end {
			t.Fatalf("in %+v at %v, line %d is %q, DirectWrite's %q", style, width, i, string(text[got[i].start:got[i].end]), string(text[want[i].start:want[i].end]))
		}
		if !sameLines(got[i:i+1], want[i:i+1]) {
			x, y := got[i].runs, want[i].runs
			t.Errorf("in %+v at %v, line %d %q has %d runs, DirectWrite's %d", style, width, i, string(text[got[i].start:got[i].end]), len(x), len(y))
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
	t.Fatalf("in %+v at %v, %d lines, DirectWrite's %d", style, width, len(got), len(want))
}

// Prose of plain words, as most text is, wraps from one line in every font,
// as DirectWrite wraps it.
func TestDWriteWrapProse(t *testing.T) {
	words := []string{"a", "I", "to", "the", "window", "layout", "AVATAR", "Type", "don't", "end.", "yes,", "stop;", "wait:", "what?", "no!", "(paren)", "\"quoted\"", "café", "Über", "señor", "naïve", "Ærø", "garçon", "T.", "V,", "Y.", "L'", "ß", "WAVE", "Toyota", "AVAST", "1984", "x2"}
	styles := []Style{{Size: 13}, {Size: 14, Weight: 700}, {Size: 13, Italic: true}, {Size: 15, Family: "Georgia"}, {Size: 12, Family: "Arial"}, {Size: 13, Family: "Consolas"}, {Size: 16, Family: "Times New Roman"}, {Size: 11, Family: "Tahoma"}, {Size: 13, Lang: "en-US"}}
	rng := rand.New(rand.NewPCG(3, 4))
	s := newSystem()
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.engine().(*dwrite)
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
		family, custom := e.family(style.Family)
		format := formatKey{style.Family, family, custom, style.weight(), style.Italic, style.FontSize(), style.Lang}
		for _, width := range []float32{float32(60 + rng.IntN(100)), float32(150+rng.IntN(400)) + rng.Float32()} {
			e.resetScratch()
			if f := e.wrapFonts[format]; f != nil {
				f.checked = wrapCheckedFirst
				f.lines = 1
			}
			got := e.wrapWhole(text, style, width)
			if got == nil {
				leftOut++
				continue
			}
			wrapped++
			if want := e.shapeText(text, style, nil, width, false, false); !sameLines(got, want) {
				report(t, text, style, width, got, want)
			}
		}
	}
	t.Logf("%d wrappings compared, %d left to DirectWrite", wrapped, leftOut)
	if leftOut > wrapped/10 {
		t.Errorf("%d of %d wrappings left to DirectWrite", leftOut, wrapped+leftOut)
	}
}

// A text wrapped from its one line across widths measures its height at a
// new width from that line, without laying it out, as LayoutFrom lays it out.
func TestDWriteMeasureHeight(t *testing.T) {
	words := []string{"window", "layout", "AVATAR", "Type", "don't", "end.", "yes,", "what?", "(paren)", "\"quoted\"", "café", "WAVE", "1984", "a", "to"}
	styles := []Style{{Size: 13}, {Size: 14, Weight: 700}, {Size: 13, Italic: true}, {Size: 15, Family: "Georgia"}, {Size: 12, Family: "Arial"}, {Size: 13, Lang: "en-US"}}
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
				t.Fatalf("%q in %+v at %v: measured %v high, laid out %v", p.Text, p.Style, p.Width, h, l.Height)
			}
		}
	}
	if measured == 0 {
		t.Error("no height was measured from one line")
	}
	t.Logf("%d heights measured", measured)
}

func TestDWriteWrapCompactText(t *testing.T) {
	s := newSystem()
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.engine().(*dwrite)
	style := Style{Size: 14}
	text := []rune("[" + strings.Repeat(`{"name":"office","value":123},`, 100) + "0]")
	const width = 320
	got := e.shape(text, style, nil, width, false, false)
	if len(e.wholes) != 0 {
		t.Fatal("kept a speculative single line for compact JSON")
	}
	want := e.shapeText(text, style, nil, width, false, false)
	if len(got) < 2 || !sameLines(got, want) {
		t.Fatal("compact JSON did not wrap as DirectWrite wrapped it")
	}
	e.resetScratch()
	prose := []rune(strings.Repeat("The window layout wraps again. ", 32))
	if e.wrapWhole(prose, style, width) == nil || len(e.wholes) != 1 {
		t.Fatal("ordinary prose lost its reusable line")
	}
}

// Non-Latin scripts, mixed-font runs, combining marks, emoji, trailing
// whitespace, narrow emergency breaks, and multi-font MeasureHeight all match
// DirectWrite; unsupported inputs fall back cleanly without flagging the font.
func TestDWriteWrapScripts(t *testing.T) {
	s := newSystem()
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.engine().(*dwrite)

	cases := []struct {
		name      string
		text      string
		style     Style
		widths    []float32
		wantWhole bool
	}{
		{"chinese_spaced", "窗口 按钮 布局 渲染 滚动 更新 阴影 光标 内存 线程 信号 位图 笔画 栏目 编辑器 内核", Style{Size: 13, Lang: "zh-Hans"}, []float32{40, 80, 120, 200, 350}, true},
		{"chinese_unspaced", "窗口按钮，布局渲染。滚动更新：阴影光标！内存线程（信号位图）《笔画栏目》编辑器内核。", Style{Size: 13, Lang: "zh-Hans"}, []float32{26, 52, 91, 130, 220}, true},
		{"chinese_mixed_u3000", "AVATARHello\u3000 ， fflHello《标题》token-002026年（测试）“引用”。\u3000fi  fi。窗口https://example.com/a/b渲染well-known？？（测试）  \u3000  窗口（测试）\u3000。ffl。$12.34", Style{Size: 13, Lang: "zh-Hans"}, []float32{40, 80, 123, 180, 300}, true},
		{"japanese_kinsoku", "「日本語のテキスト」をウィンドウの幅に合わせて折り返します。（テスト）、。！？12345ABC。", Style{Size: 13, Lang: "ja"}, []float32{40, 75, 110, 180, 280}, true},
		{"korean_nolang", "창 레이아웃 렌더링 스크롤 업데이트 그림자 커서 메모리 스레드 테스트 2026.", Style{Size: 13}, []float32{40, 90, 150, 250}, true},
		{"korean_keep_words", "창 레이아웃 렌더링 스크롤 업데이트 그림자 커서 메모리 스레드 테스트 2026.", Style{Size: 13, Lang: "ko"}, []float32{40, 90}, false},
		{"cyrillic_greek", "Привет мир! Окно макет рендеринг. Γειά σου κόσμε! Δοκιμή διάταξης 123.", Style{Size: 14}, []float32{45, 95, 160, 260}, true},
		{"emoji_and_symbol", "Hello 👨‍👩‍👧‍👦 world ❤️ ⏺ 👍🏽 窗口 🇺🇸 test 123!", Style{Size: 14}, []float32{1, 20, 45, 90, 160}, true},
		{"combining_after_cjk", "窗口布局 café naïve a\u0308\u0323 Z\u0335\u0301\u0327 渲染完成", Style{Size: 14}, []float32{20, 55, 100, 180}, true},
		{"surrogates_smp", "𠀀𝐀😀窗口布局 𠀁𝐁🚀测试渲染", Style{Size: 14}, []float32{15, 45, 90, 160}, true},
		{"leading_space_punct", " ，测试  ，。窗口", Style{Size: 13, Lang: "zh-Hans"}, []float32{1, 2, 5, 10, 15, 20, 40, 80}, true},
		{"trailing_spaces_end", "hello world   ", Style{Size: 13}, []float32{30, 50, 100, 300}, true},
		{"trailing_u3000_end", "窗口测试。\u3000中文布局  \u3000  ", Style{Size: 13, Lang: "zh-Hans"}, []float32{26, 52, 78, 120, 300}, true},
		{"all_spaces", "          ", Style{Size: 13}, []float32{1, 10, 25, 100}, true},
		{"kern_liga_emergency", "AVATARfiAVATARfflAVATARToWaYeVeTeTriffleoffice", Style{Size: 14, Family: "Georgia"}, []float32{1, 12, 20, 35, 60}, true},
		{"long_mixed_2000", strings.Repeat("窗口按钮布局渲染滚动更新，Hello world AVATAR 2026! ", 45), Style{Size: 13, Lang: "zh-Hans"}, []float32{80, 180, 320, 500}, true},
		{"arabic_fallback", "Hello مرحبا بالعالم world 123", Style{Size: 14}, []float32{60, 120}, false},
		{"soft_hyphen_fallback", "super\u00adcali\u00adfragilistic\u00adexpialidocious", Style{Size: 13}, []float32{40, 80}, false},
		{"zwsp_fallback", "abc\u200bdef\u200b窗口\u200b布局", Style{Size: 13}, []float32{30, 60}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := []rune(tc.text)
			family, custom := e.family(tc.style.Family)
			format := formatKey{tc.style.Family, family, custom, tc.style.weight(), tc.style.Italic, tc.style.FontSize(), tc.style.Lang}
			for _, width := range tc.widths {
				e.resetScratch()
				if f := e.wrapFonts[format]; f != nil {
					f.checked = wrapCheckedFirst
					f.lines = 1
				}
				var got []shapedLine
				if wrapsFromWhole(r, tc.style, nil, width, false, false) {
					got = e.wrapWhole(r, tc.style, width)
				}
				if !tc.wantWhole {
					if got != nil {
						t.Fatalf("at %v: expected fallback to DirectWrite, got %d lines", width, len(got))
					}
					continue
				}
				if got == nil {
					t.Fatalf("at %v: expected wrapWhole to succeed, got nil", width)
				}
				want := e.shapeText(r, tc.style, nil, width, false, false)
				if !sameLines(got, want) {
					report(t, r, tc.style, width, got, want)
				}
			}
		})
	}
	for k, f := range e.wrapFonts {
		if f.disagreed {
			t.Errorf("%+v disagreed with DirectWrite", k)
		}
	}
}

// Multilingual fuzz: randomized CJK, Japanese, Cyrillic, Emoji, and mixed
// paragraphs wrapped from one line match DirectWrite at every width.
func TestDWriteWrapFuzzMultilingual(t *testing.T) {
	pools := []struct {
		name   string
		tokens []string
		styles []Style
	}{
		{
			name:   "zh_mixed",
			tokens: []string{"窗口", "布局", "渲染", "测试", "，", "。", "！", "？", "（测试）", "《标题》", "“引用”", " ", "  ", "\u3000", "Hello", "AVATAR", "fi", "ffl", "2026年", "well-known", "https://example.com/a/b", "$12.34", "token-00"},
			styles: []Style{{Size: 13, Lang: "zh-Hans"}, {Size: 14}, {Size: 15, Weight: 700, Family: "Microsoft YaHei"}},
		},
		{
			name:   "ja",
			tokens: []string{"ウィンドウ", "レイアウト", "描画", "日本語", "テキスト", "の", "を", "に", "、", "。", "「引用」", "（注）", " ", "123", "ABC"},
			styles: []Style{{Size: 13, Lang: "ja"}, {Size: 14}},
		},
		{
			name:   "cyrillic_emoji",
			tokens: []string{"Привет", "мир", "окно", "макет", "тест", "👨‍👩‍👧‍👦", "❤️", "⏺", "👍🏽", "🇺🇸", " ", "  ", ",", ".", "!", "AVATAR"},
			styles: []Style{{Size: 13}, {Size: 14, Weight: 700}},
		},
	}

	rng := rand.New(rand.NewPCG(11, 22))
	s := newSystem()
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.engine().(*dwrite)
	wrapped := 0
	for _, pool := range pools {
		for it := range 120 {
			var b strings.Builder
			for range 6 + rng.IntN(25) {
				b.WriteString(pool.tokens[rng.IntN(len(pool.tokens))])
			}
			text := []rune(b.String())
			style := pool.styles[it%len(pool.styles)]
			family, custom := e.family(style.Family)
			format := formatKey{style.Family, family, custom, style.weight(), style.Italic, style.FontSize(), style.Lang}
			for _, width := range []float32{float32(25 + rng.IntN(90)), float32(100+rng.IntN(300)) + rng.Float32()} {
				e.resetScratch()
				if f := e.wrapFonts[format]; f != nil {
					f.checked = wrapCheckedFirst
					f.lines = 1
				}
				got := e.wrapWhole(text, style, width)
				if got == nil {
					continue
				}
				wrapped++
				want := e.shapeText(text, style, nil, width, false, false)
				if !sameLines(got, want) {
					t.Errorf("pool %s failed:", pool.name)
					report(t, text, style, width, got, want)
					return
				}
			}
		}
	}
	for k, f := range e.wrapFonts {
		if f.disagreed {
			t.Errorf("%+v disagreed with DirectWrite", k)
		}
	}
	if wrapped == 0 {
		t.Error("no multilingual paragraphs were wrapped from one line")
	}
	t.Logf("%d multilingual wrappings compared", wrapped)
}

// MeasureHeight matches LayoutFrom on CJK, mixed-font, and exact-line-height
// paragraphs wrapped from one line.
func TestDWriteMeasureHeightMultilingual(t *testing.T) {
	cases := []struct {
		name  string
		text  string
		style Style
	}{
		{"chinese_spaced", strings.Repeat("窗口 按钮 布局 渲染 滚动 更新 阴影 光标 内存 线程 ", 12), Style{Size: 13, Lang: "zh-Hans"}},
		{"chinese_unspaced", strings.Repeat("窗口按钮，布局渲染。滚动更新：阴影光标！内存线程。", 12), Style{Size: 13, Lang: "zh-Hans"}},
		{"mixed_cjk_latin", strings.Repeat("Start token-00 中文片段 layout window 渲染更新 ", 10), Style{Size: 14}},
		{"mixed_exact_lh", strings.Repeat("Start token-00 中文片段 layout window 渲染更新 ", 10), Style{Size: 14, LineHeight: 1.5, ExactLineHeight: true}},
		{"mixed_emoji_latin", strings.Repeat("Hello world 👨‍👩‍👧‍👦 窗口布局 test AVATAR 2026 ", 10), Style{Size: 14}},
	}
	s := newSystem()
	measured := 0
	for _, tc := range cases {
		p := Params{Text: tc.text, Style: tc.style}
		var l *Layout
		for w := 80; w <= 620; w += 21 {
			p.Width = float32(w) + 0.37
			h, ok := s.MeasureHeight(l, p)
			l = s.LayoutFrom(l, p)
			if !ok {
				continue
			}
			measured++
			if h != l.Height {
				t.Fatalf("[%s] at %v: measured %v high, laid out %v", tc.name, p.Width, h, l.Height)
			}
		}
	}
	if measured == 0 {
		t.Error("no multilingual heights were measured from one line")
	}
	t.Logf("%d multilingual heights measured", measured)
}
