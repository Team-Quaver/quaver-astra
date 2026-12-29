//go:build linux && !android && (amd64 || arm64 || loong64)

package text

import (
	"testing"
	"unsafe"
)

// Verify pangoItem's field offsets match PangoItem on 64-bit Linux LP64
// targets (amd64, arm64, loong64).
func TestPangoItemLayout(t *testing.T) {
	var item pangoItem
	if got := unsafe.Offsetof(item.level); got != 40 {
		t.Errorf("offsetof(pangoItem.level) = %d, want 40", got)
	}
	if got := unsafe.Offsetof(item.language); got != 48 {
		t.Errorf("offsetof(pangoItem.language) = %d, want 48", got)
	}
}

// Pango has already chosen a language for each run, which need not be
// the interface language. Use distinct sizes so neither run's font has
// had its metrics read as the style's font, and check that standalone
// Metrics queries still pass a nil language.
func TestPangoRunMetricsLanguage(t *testing.T) {
	s := New()
	defer s.CloseEngine()
	s.SetLanguage("de")
	e, ok := s.engine().(*pangoEngine)
	if !ok {
		t.Skip("Pango unavailable")
	}
	get := pangoLib.fontGetMetrics
	t.Cleanup(func() { pangoLib.fontGetMetrics = get })
	seen := map[uintptr]uintptr{}
	pangoLib.fontGetMetrics = func(font, lang uintptr) uintptr {
		seen[font] = lang
		return get(font, lang)
	}
	l := s.Layout(Params{
		Text:  "Hallo bonjour",
		Style: Style{Size: 12},
		Spans: EncodeSpans([]Span{{End: 6, Size: 17}, {End: 13, Size: 20, Lang: "fr"}}),
	})
	gs := l.Lines[0].Glyphs
	check := func(f *Font, want uintptr, label string) {
		t.Helper()
		got, ok := seen[f.native]
		if !ok {
			t.Fatalf("metrics of %s were not queried", label)
		}
		if got != want {
			t.Errorf("metrics of %s requested with language %#x, want %#x", label, got, want)
		}
	}
	check(gs[0].Font, e.language("de"), "the de run")
	check(gs[len(gs)-1].Font, e.language("fr"), "the fr run")

	// Standalone Metrics queries keep passing language 0 so setting a
	// window language does not force Pango to shape another sample.
	standaloneStyle := Style{Size: 23}
	s.Metrics(standaloneStyle)
	sf := s.font(standaloneStyle)
	if sf == nil {
		t.Fatal("standalone Metrics returned nil font")
	}
	check(sf, 0, "standalone Metrics")
}

// Vertical and decoration metrics read with a run's language match those
// read with Pango's default (NULL) language across scripts, emoji, spans,
// hinting modes, and standalone Metrics queries.
func TestPangoMetricsEquivalence(t *testing.T) {
	probe := New()
	defer probe.CloseEngine()
	if _, ok := probe.engine().(*pangoEngine); !ok {
		t.Skip("Pango unavailable")
	}

	type fontMetrics struct {
		ascent, descent, height        float32
		underlineTop, underlineThick   float32
		strikeTop, strikeThick         float32
		lineGap                        float32
	}
	readNullMetrics := func(native uintptr) fontMetrics {
		l := &pangoLib
		m := l.fontGetMetrics(native, 0)
		if m == 0 {
			return fontMetrics{}
		}
		defer l.metricsUnref(m)
		ascent := float32(l.metricsGetAscent(m)) / pangoScale
		descent := float32(l.metricsGetDescent(m)) / pangoScale
		var lineGap float32
		if l.metricsGetHeight != nil {
			lineGap = max(float32(l.metricsGetHeight(m))/pangoScale-ascent-descent, 0)
		}
		return fontMetrics{
			ascent:         ascent,
			descent:        descent,
			height:         ascent + descent + lineGap,
			underlineTop:   float32(l.metricsGetUnderlinePos(m)) / pangoScale,
			underlineThick: float32(l.metricsGetUnderlineThick(m)) / pangoScale,
			strikeTop:      float32(l.metricsGetStrikePos(m)) / pangoScale,
			strikeThick:    float32(l.metricsGetStrikeThick(m)) / pangoScale,
			lineGap:        lineGap,
		}
	}

	cases := []struct {
		name  string
		lang  string
		text  string
		spans []Span
	}{
		{"en", "en", "Account settings", nil},
		{"de", "de", "Kontoeinstellungen", nil},
		{"fr", "fr", "Paramètres du compte", nil},
		{"zh-CN", "zh-CN", "账户设置", nil},
		{"ja", "ja", "アカウント設定", nil},
		{"ko", "ko", "계정 설정", nil},
		{"ar", "ar", "إعدادات الحساب", nil},
		{"emoji", "en", "Status ✅ Done 😀", nil},
		{
			"mixed-spans",
			"en",
			"Hallo bonjour 账户 アカウント 계정 الحساب ✅",
			[]Span{
				{End: 6, Size: 15, Lang: "de"},
				{End: 14, Size: 16, Lang: "fr"},
				{End: 17, Size: 17, Lang: "zh-CN"},
				{End: 23, Size: 18, Lang: "ja"},
				{End: 26, Size: 19, Lang: "ko"},
				{End: 33, Size: 20, Lang: "ar"},
				{End: 34, Size: 21, Lang: "en"},
			},
		},
	}

	for _, hinted := range []bool{false, true} {
		mode := "unhinted"
		if hinted {
			mode = "hinted"
		}
		t.Run(mode, func(t *testing.T) {
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					s := New()
					defer s.CloseEngine()
					if hinted {
						s.SetFontRendering("gray", "slight", "", true)
					}
					s.SetLanguage(tc.lang)
					p := Params{
						Text:  tc.text,
						Style: Style{Size: 14},
					}
					if len(tc.spans) > 0 {
						p.Spans = EncodeSpans(tc.spans)
					}
					l := s.Layout(p)
					checked := map[uintptr]bool{}
					for _, line := range l.Lines {
						for _, g := range line.Glyphs {
							f := g.Font
							if f == nil || f.native == 0 || checked[f.native] {
								continue
							}
							checked[f.native] = true
							got := fontMetrics{
								ascent:         f.Ascent,
								descent:        f.Descent,
								height:         f.Ascent + f.Descent + max(f.LineGap, 0),
								underlineTop:   f.underlineTop,
								underlineThick: f.underlineThick,
								strikeTop:      f.strikeTop,
								strikeThick:    f.strikeThick,
								lineGap:        f.LineGap,
							}
							want := readNullMetrics(f.native)
							if got != want {
								t.Errorf("font %#x metrics = %+v, want %+v (NULL language)", f.native, got, want)
							}
						}
					}
					if len(checked) == 0 {
						t.Fatal("no run fonts checked")
					}
					// UnderlineMetrics must agree with the style's font metrics.
					below, thick, ok := s.UnderlineMetrics(l, 0)
					sf := s.font(p.Style)
					if len(tc.spans) > 0 {
						sf = s.font(tc.spans[0].style(p.Style))
					}
					wantNull := readNullMetrics(sf.native)
					if ok != (wantNull.underlineThick > 0) || (ok && (below != -wantNull.underlineTop || thick != wantNull.underlineThick)) {
						t.Errorf("UnderlineMetrics = (%v, %v, %v), want (%v, %v, %v)",
							below, thick, ok, -wantNull.underlineTop, wantNull.underlineThick, wantNull.underlineThick > 0)
					}
				})
			}
		})
	}

	// Standalone Metrics() queries must return identical vertical metrics
	// regardless of System.SetLanguage.
	styles := []Style{
		{Family: "sans-serif", Size: 12, Weight: 400},
		{Family: "sans-serif", Size: 16, Weight: 600},
		{Family: "serif", Size: 14, Weight: 400},
		{Family: "monospace", Size: 13, Weight: 400},
	}
	langs := []string{"", "en", "de", "fr", "zh-CN", "ja", "ko", "ar"}
	for _, st := range styles {
		base := New()
		wantA, wantD, wantH := base.Metrics(st)
		base.CloseEngine()
		for _, lang := range langs {
			s := New()
			s.SetLanguage(lang)
			gotA, gotD, gotH := s.Metrics(st)
			s.CloseEngine()
			if gotA != wantA || gotD != wantD || gotH != wantH {
				t.Errorf("Metrics(%+v) with lang %q = (%v, %v, %v), want (%v, %v, %v)",
					st, lang, gotA, gotD, gotH, wantA, wantD, wantH)
			}
		}
	}
}

// A fresh font map each time: once a font is known, its metrics are
// cached by both Pango and the text system.
func BenchmarkPangoFirstLayout(b *testing.B) {
	for _, c := range []struct {
		name, tag, text string
		spans           func(size float32) string
	}{
		{name: "en", tag: "en", text: "Account settings"},
		{name: "zh-CN", tag: "zh-CN", text: "账户设置"},
		{name: "ja", tag: "ja", text: "アカウント設定"},
		{name: "ko", tag: "ko", text: "계정 설정"},
		{name: "ar", tag: "ar", text: "إعدادات الحساب"},
		{name: "mixed", tag: "zh-CN", text: "Settings 账户设置 アカウント設定 계정 설정 ✅"},
		{
			name: "spans",
			tag:  "de",
			text: "Hallo bonjour 账户设置",
			spans: func(size float32) string {
				return EncodeSpans([]Span{
					{End: 6, Size: size + 1},
					{End: 14, Size: size + 2, Lang: "fr"},
					{End: 18, Size: size + 3, Lang: "zh-CN"},
				})
			},
		},
	} {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				s := New()
				s.SetLanguage(c.tag)
				for _, weight := range []int{400, 600} {
					for _, size := range []float32{12, 13, 14, 16, 20} {
						p := Params{Text: c.text, Style: Style{Size: size, Weight: weight}}
						if c.spans != nil {
							p.Spans = c.spans(size)
						}
						s.Layout(p)
					}
				}
				s.CloseEngine()
			}
		})
	}
}

// Standalone Metrics queries on fresh font maps verify no regression when
// metrics are queried without shaping a run.
func BenchmarkPangoMetricsCold(b *testing.B) {
	for _, c := range []struct{ name, tag string }{
		{"default", ""},
		{"zh-CN", "zh-CN"},
	} {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				s := New()
				s.SetLanguage(c.tag)
				for _, weight := range []int{400, 600} {
					for _, size := range []float32{12, 13, 14, 16, 20} {
						s.Metrics(Style{Size: size, Weight: weight})
					}
				}
				s.CloseEngine()
			}
		})
	}
}

func BenchmarkPangoMetricsWarm(b *testing.B) {
	s := New()
	defer s.CloseEngine()
	s.SetLanguage("zh-CN")
	style := Style{Size: 14, Weight: 400}
	s.Metrics(style)
	b.ReportAllocs()
	for b.Loop() {
		s.Metrics(style)
	}
}

func BenchmarkPangoLayoutWarm(b *testing.B) {
	s := New()
	defer s.CloseEngine()
	s.SetLanguage("zh-CN")
	p := Params{Text: "Settings 账户设置 アカウント設定 계정 설정 ✅", Style: Style{Size: 14}}
	s.Layout(p)
	b.ReportAllocs()
	for b.Loop() {
		s.Shape(p)
	}
}
