//go:build linux && !android && (amd64 || arm64 || loong64) && !android

package text

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/gofont/gomediumitalic"
	"golang.org/x/image/font/gofont/gomonobolditalic"
)

// Punctuation and full-width forms in a language that writes Han get the
// family the language picks before the generic families (#595), and
// nothing else does.
func TestHanPunctRuns(t *testing.T) {
	for _, c := range []struct {
		text  string
		style Style
		spans []Span
		want  []hanRun
	}{
		{"macOS、Windows、Linux", Style{Lang: "zh-Hans"}, nil, []hanRun{{5, 6, "zh-Hans", ""}, {13, 14, "zh-Hans", ""}}},
		{"a（b）c", Style{Lang: "ja", Family: "Inter"}, nil, []hanRun{{1, 2, "ja", "Inter"}, {3, 4, "ja", "Inter"}}},
		{"文件、。编辑", Style{Lang: "zh"}, nil, []hanRun{{2, 4, "zh", ""}}},
		{"macOS、Windows", Style{Lang: "en"}, nil, nil},
		{"macOS、Windows", Style{}, nil, nil},
		{"a、b、c", Style{Lang: "en"}, []Span{{End: 2, Lang: "zh-Hant"}, {End: 5}}, []hanRun{{1, 2, "zh-Hant", ""}}},
		{"a、、b", Style{Lang: "zh-Hans"}, []Span{{End: 2, Family: "serif"}, {End: 4}}, []hanRun{{1, 2, "zh-Hans", "serif"}, {2, 3, "zh-Hans", ""}}},
	} {
		if got := hanPunctRuns([]rune(c.text), c.style, c.spans); !reflect.DeepEqual(got, c.want) {
			t.Errorf("hanPunctRuns(%q, %+v, %+v) = %v, want %v", c.text, c.style, c.spans, got, c.want)
		}
	}
}

func TestPangoFamilyBeforeGeneric(t *testing.T) {
	before := func(generic string) string { return "CJK " + generic }
	for _, c := range []struct{ list, want string }{
		{"", "CJK system-ui,UI,system-ui,sans-serif"},
		{"sans-serif", "CJK sans-serif,sans-serif"},
		{"Inter, monospace, serif", "Inter,CJK monospace,monospace,serif"},
		{"Inter", "Inter,CJK system-ui"},
	} {
		if got := pangoFamily(c.list, "UI", before); got != c.want {
			t.Errorf("pangoFamily(%q) = %q, want %q", c.list, got, c.want)
		}
		if got, want := pangoFamily(c.list, "UI", func(string) string { return "" }), pangoFamily(c.list, "UI", nil); got != want {
			t.Errorf("pangoFamily(%q) without a family = %q, want %q", c.list, got, want)
		}
	}
}

func TestFcHanLang(t *testing.T) {
	for tag, want := range map[string]string{
		"zh": "zh-cn", "zh-Hans": "zh-cn", "zh-CN": "zh-cn", "zh_CN": "zh-cn", "zh-Hans-SG": "zh-sg", "zh-SG": "zh-sg",
		"zh-Hant": "zh-tw", "zh-TW": "zh-tw", "zh-Hant-HK": "zh-hk", "zh-HK": "zh-hk", "zh-MO": "zh-mo", "zh-Hans-HK": "zh-cn",
		"yue": "zh-hk", "yue-Hans": "zh-cn", "cmn-Hant-TW": "zh-tw", "ja": "ja", "ja-JP": "ja", "ko-KR": "ko",
	} {
		if got := fcHanLang(tag); got != want {
			t.Errorf("fcHanLang(%q) = %q, want %q", tag, got, want)
		}
	}
}

// With the system's fonts, an ideographic comma between Latin words in
// Chinese is drawn with the font fontconfig picks for Chinese (#595).
func TestPangoHanPunctBetweenLatin(t *testing.T) {
	e, err := newPango()
	if err != nil {
		t.Skip(err)
	}
	han := e.hanFamily("zh-Hans", "sans-serif")
	if han == "" {
		t.Skip("no font for Chinese")
	}
	want := e.shape([]rune("、"), Style{Family: han, Size: 12, Lang: "zh-Hans"}, nil, 0, false, false)[0].runs[0].font
	text := []rune("macOS、Windows")
	for _, r := range e.shape(text, Style{Family: "sans-serif", Size: 12, Lang: "zh-Hans"}, nil, 0, false, false)[0].runs {
		if r.start <= 5 && 5 < r.end && r.font != want {
			t.Errorf("、 drawn with another font than %s's", han)
		}
	}
}

// A flex item may give text exactly the width of its unconstrained
// layout. Kerning in strings such as "11" must not make Pango wrap it.
func TestPangoLayoutAtMeasuredWidth(t *testing.T) {
	s := newSystem()
	for _, family := range []string{"sans-serif", "serif", "monospace"} {
		for _, size := range []float32{10, 12, 14, 16} {
			for _, value := range []string{"11", "10", "12", "1911", "2011", "2111", "2211", "2001", "2002", "2012", "2021", "2011-04-17", "2011-06-17", "11:30", "2.11.1", "AV", "office"} {
				t.Run(fmt.Sprintf("%s/%g/%s", family, size, value), func(t *testing.T) {
					p := Params{Text: value, Style: Style{Family: family, Size: size}}
					p.Width = s.Layout(p).Width
					for _, maxLines := range []int{0, 1} {
						p.MaxLines = maxLines
						l := s.Layout(p)
						if len(l.Lines) != 1 || l.Truncated || l.Lines[0].End != len(l.Runes) {
							t.Errorf("at measured width %g, MaxLines %d: %d lines, truncated %v, end %d of %d", p.Width, maxLines, len(l.Lines), l.Truncated, l.Lines[0].End, len(l.Runes))
						}
					}
				})
			}
		}
	}
}

// Letter spacing makes a text's measured width fractional, so a flex
// item may lay it out at a width a thousandth of a dip short of its own
// measurement. Truncating the scaled width must not wrap it.
func TestPangoLayoutAtMeasuredWidthWithLetterSpacing(t *testing.T) {
	s := newSystem()
	for _, spacing := range []float32{0.1, 0.25, 0.5, 1, 1.5} {
		for _, value := range []string{"System", "Settings", "Favorites", "Home", "Now Playing"} {
			t.Run(fmt.Sprintf("%g/%s", spacing, value), func(t *testing.T) {
				p := Params{Text: value, Style: Style{Family: "sans-serif", Size: 14, LetterSpacing: spacing}}
				p.Width = s.Layout(p).Width
				for _, maxLines := range []int{0, 1} {
					p.MaxLines = maxLines
					l := s.Layout(p)
					if len(l.Lines) != 1 || l.Truncated || l.Lines[0].End != len(l.Runes) {
						t.Errorf("at measured width %g, MaxLines %d: %d lines, truncated %v, end %d of %d", p.Width, maxLines, len(l.Lines), l.Truncated, l.Lines[0].End, len(l.Runes))
					}
				}
			})
		}
	}
}

// Goroutines that write the same font to the cache at once each find the
// whole font there afterwards (#682).
func TestWriteCacheFileConcurrent(t *testing.T) {
	data := make([]byte, 1<<20)
	for i := range data {
		data[i] = byte(i * 7)
	}
	for round := range 20 {
		dir := t.TempDir()
		path := filepath.Join(dir, "font.font")
		var wg sync.WaitGroup
		errs := make([]error, 16)
		for i := range errs {
			wg.Go(func() {
				if err := writeCacheFile(dir, path, data); err != nil {
					errs[i] = err
					return
				}
				got, err := os.ReadFile(path)
				if err == nil && !bytes.Equal(got, data) {
					err = fmt.Errorf("read %d bytes, not the font's %d", len(got), len(data))
				}
				errs[i] = err
			})
		}
		wg.Wait()
		for i, err := range errs {
			if err != nil {
				t.Fatalf("round %d, writer %d: %v", round, i, err)
			}
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 {
			t.Fatalf("round %d: %d files in the cache, want only the font", round, len(entries))
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if mode := info.Mode().Perm(); mode != 0o644 {
			t.Fatalf("round %d: font's mode %v, want 0644", round, mode)
		}
	}
}

// Engines share fontconfig's current configuration: a font every engine
// registers, as each Tester's does the app's, is added to it once, not
// once an engine, which grew it and slowed each Tester more than the one
// before (#1944). Each engine still lays out with the font, one that has
// laid out text before registering it too. Go Mono is monospaced, so
// "iiiiiiii" is as wide as "mmmmmmmm" only in it.
func TestPangoRegisterAddsFileOnce(t *testing.T) {
	if _, err := newPango(); err != nil {
		t.Skip(err)
	}
	l := &pangoLib
	if l.fcConfigAppFontAddFile == nil || l.fcFontSetAdd == nil || l.fontMapConfigChanged == nil {
		t.Skip("no fontconfig or PangoFT2")
	}
	const family = "MyGo Test Once Mono"
	faces := func() int32 {
		set := l.fcConfigGetFonts(l.fcConfigGetCurrent(), fcSetApplication)
		if set == nil {
			return 0
		}
		return set.nfont
	}
	monospaced := func(s *System) bool {
		width := func(text string) float32 {
			return s.Layout(Params{Text: text, Style: Style{Size: 20, Family: family}}).Lines[0].Width
		}
		i, m := width("iiiiiiii"), width("mmmmmmmm")
		return i > m-0.5 && i < m+0.5
	}
	if err := newSystem().RegisterFont(gomonobolditalic.TTF, family); err != nil {
		t.Fatal(err)
	}
	want := faces()
	for i := range 3 {
		s := newSystem()
		s.Layout(Params{Text: "Hello", Style: Style{Size: 20}})
		if err := s.RegisterFont(gomonobolditalic.TTF, family); err != nil {
			t.Fatal(err)
		}
		if got := faces(); got != want {
			t.Errorf("engine %d: %d faces of the app's fonts in fontconfig, want %d", i+2, got, want)
		}
		if !monospaced(s) {
			t.Errorf("engine %d: text does not use the registered font", i+2)
		}
	}
}

// The faces of the app's fonts whose own family the app gives other files
// (takeFamilies) are the process's, edited once: an engine registering the
// same fonts after, as each Tester's does, leaves them as they are, rather
// than edit them again while another engine may match fonts against them.
func TestPangoRegisterLeavesEditedFacesAlone(t *testing.T) {
	if _, err := newPango(); err != nil {
		t.Skip(err)
	}
	l := &pangoLib
	if l.fcConfigAppFontAddFile == nil || l.fcFontSetAdd == nil || l.fontMapConfigChanged == nil || l.fcPatternDel == nil {
		t.Skip("no fontconfig or PangoFT2")
	}
	register := func(s *System) {
		t.Helper()
		// The italic face's own family, Go Medium, goes to the upright, as
		// in TestRegisterFontUnderOwnFamily.
		if err := s.RegisterFont(gomediumitalic.TTF, "MyGo Test Given Medium Italic"); err != nil {
			t.Fatal(err)
		}
		if err := s.RegisterFont(gomedium.TTF, "Go Medium"); err != nil {
			t.Fatal(err)
		}
	}
	width := func(s *System, family string, italic bool) float32 {
		return s.Layout(Params{Text: "The quick brown fox jumps over the lazy dog", Style: Style{Size: 40, Family: family, Weight: 500, Italic: italic}}).Width
	}
	first := newSystem()
	register(first)
	upright, italic := width(first, "Go Medium", false), width(first, "MyGo Test Given Medium Italic", true)
	if upright == italic {
		t.Fatalf("Go Medium's faces are alike: %v", upright)
	}

	del := l.fcPatternDel
	t.Cleanup(func() { l.fcPatternDel = del })
	var dels int
	l.fcPatternDel = func(pattern uintptr, object string) int32 {
		dels++
		return del(pattern, object)
	}
	for i := range 3 {
		s := newSystem()
		register(s)
		if dels != 0 {
			t.Fatalf("engine %d edited the faces of the app's fonts again: %d deletions", i+2, dels)
		}
		if got := width(s, "Go Medium", true); got == italic {
			t.Errorf("engine %d: Go Medium, italic: width %v, the face registered under another family", i+2, got)
		}
		if got := width(s, "MyGo Test Given Medium Italic", true); got != italic {
			t.Errorf("engine %d: MyGo Test Given Medium Italic: width %v, want %v", i+2, got, italic)
		}
	}
}

// lcdFilterRule gives subpixel glyphs FreeType's LCD filter where
// fontconfig names no filter, as cairo 1.17 and later do by default, and
// keeps a filter fontconfig names (#1025).
func TestLCDFilterRule(t *testing.T) {
	if _, err := newPango(); err != nil {
		t.Skip(err)
	}
	l := &pangoLib
	if l.cairoVersion() < 11700 || l.fcConfigParseFromMemory == nil {
		t.Skip("needs cairo 1.17 or later, whose default filter is FreeType's")
	}
	draw := func() []byte {
		e, err := newPango()
		if err != nil {
			t.Fatal(err)
		}
		e.setFontRendering("subpixel", "slight", "rgb")
		var out []byte
		for _, r := range e.shape([]rune("Illumination 测试"), Style{Family: "sans-serif", Size: 13}, nil, 0, false, false)[0].runs {
			for _, g := range r.glyphs {
				if b := e.draw(r.font, g.ID, 1, 0, true, true); b.pix != nil {
					if !b.subpixel {
						t.Fatal("glyph not drawn with subpixel antialiasing")
					}
					out = append(out, b.pix...)
				}
			}
		}
		return out
	}
	// Rules loaded later apply later, as the user's after the system's.
	rule := func(xml string) {
		t.Helper()
		if l.fcConfigParseFromMemory(l.fcConfigGetCurrent(), xml, int32(gTrue)) == 0 {
			t.Fatalf("fontconfig refused %s", xml)
		}
	}
	set := func(edit string) string {
		return `<?xml version="1.0"?><!DOCTYPE fontconfig SYSTEM "fonts.dtd"><fontconfig><match target="font">` + edit + `</match></fontconfig>`
	}
	rule(set(`<edit name="lcdfilter" mode="assign"><const>lcdlegacy</const></edit>`))
	legacy := draw()
	rule(lcdFilterRule)
	if !bytes.Equal(draw(), legacy) {
		t.Error("lcdFilterRule replaced the legacy filter fontconfig names")
	}
	rule(set(`<edit name="lcdfilter" mode="delete"/>`))
	unnamed := draw()
	if bytes.Equal(unnamed, legacy) {
		t.Fatal("cairo draws subpixel glyphs with the legacy filter by default")
	}
	rule(lcdFilterRule)
	if !bytes.Equal(draw(), unnamed) {
		t.Error("where fontconfig names no filter, lcdFilterRule draws otherwise than cairo's default")
	}
	rule(set(`<edit name="lcdfilter" mode="assign"><const>lcddefault</const></edit>`))
	if !bytes.Equal(draw(), unnamed) {
		t.Error("cairo's default filter is not FreeType's")
	}
}

// Where the desktop's settings leave antialiasing to fontconfig (no
// XSETTINGS value) and fontconfig gives fonts subpixel antialiasing
// (rgba), glyphs are drawn in grayscale, not in the colors of their
// subpixels, which made them color glyphs, white whatever the text's
// color (#1426).
func TestGrayGlyphsWhereFontconfigAsksForSubpixels(t *testing.T) {
	if _, err := newPango(); err != nil {
		t.Skip(err)
	}
	l := &pangoLib
	if l.fcConfigParseFromMemory == nil {
		t.Skip("no FcConfigParseAndLoadFromMemory")
	}
	rgba := `<?xml version="1.0"?><!DOCTYPE fontconfig SYSTEM "fonts.dtd"><fontconfig><match target="font">` +
		`<edit name="rgba" mode="assign"><const>rgb</const></edit></match></fontconfig>`
	if l.fcConfigParseFromMemory(l.fcConfigGetCurrent(), rgba, int32(gTrue)) == 0 {
		t.Fatalf("fontconfig refused %s", rgba)
	}
	for _, r := range [][3]string{{"", "", ""}, {"gray", "slight", ""}, {"subpixel", "slight", "rgb"}, {"none", "full", "rgb"}} {
		e, err := newPango()
		if err != nil {
			t.Fatal(err)
		}
		e.setFontRendering(r[0], r[1], r[2])
		_, subpixel := e.textParams()
		drawn := 0
		for _, run := range e.shape([]rune("Candle 显示右侧边栏"), Style{Family: "sans-serif", Size: 13}, nil, 0, false, false)[0].runs {
			for _, g := range run.glyphs {
				b := e.glyph(run.font, g.ID, 1, 0, 0, subpixel)
				if b.pix == nil {
					continue
				}
				drawn++
				if b.color {
					t.Errorf("settings %q: glyph %d drawn as a color glyph", r, g.ID)
				}
				if b.subpixel != subpixel {
					t.Errorf("settings %q: glyph %d drawn with subpixels %v, want %v", r, g.ID, b.subpixel, subpixel)
				}
			}
		}
		if drawn == 0 {
			t.Skip("no glyphs drawn")
		}
	}
}

func TestGrayscaleFontPreservesColorGlyphs(t *testing.T) {
	e, err := newPango()
	if err != nil {
		t.Skip(err)
	}
	found := false
	for _, f := range e.fontMapFamilies() {
		if f.Name == "Noto Color Emoji" {
			found = true
			break
		}
	}
	if !found {
		t.Skip("needs Noto Color Emoji")
	}
	e.setFontRendering("gray", "slight", "rgb")
	drawn := 0
	for _, run := range e.shape([]rune("😀"), Style{Family: "Noto Color Emoji", Size: 20}, nil, 0, false, false)[0].runs {
		for _, g := range run.glyphs {
			b := e.glyph(run.font, g.ID, 1, 0, 0, false)
			if b.pix == nil {
				continue
			}
			drawn++
			if !b.color || b.subpixel {
				t.Errorf("emoji glyph %d: color=%v, subpixel=%v", g.ID, b.color, b.subpixel)
			}
		}
	}
	if drawn == 0 {
		t.Fatal("no emoji glyphs drawn")
	}
}

// A bitmap emoji font's glyphs are as big as the text's: fontconfig
// scales its one strike (109 pixels in Noto Color Emoji) with a matrix,
// and the Font's size is the em the glyphs are drawn at, not the strike's
// (#3729).
func TestBitmapEmojiFontSize(t *testing.T) {
	e, err := newPango()
	if err != nil {
		t.Skip(err)
	}
	found := false
	for _, f := range e.fontMapFamilies() {
		if f.Name == "Noto Color Emoji" {
			found = true
			break
		}
	}
	if !found {
		t.Skip("needs Noto Color Emoji")
	}
	for _, style := range []Style{
		{Family: "Noto Color Emoji", Size: 16},
		{Family: "monospace", Size: 14},  // the emoji a fallback
		{Family: "sans-serif", Size: 31}, // a size no strike has
	} {
		emoji := false
		for _, run := range e.shape([]rune("(✅ Done)"), style, nil, 0, false, false)[0].runs {
			if run.font == nil {
				continue
			}
			if got := run.font.Size; math.Abs(float64(got-style.Size)) > 0.01 {
				t.Errorf("%s %g: run at %d has font size %g", style.Family, style.Size, run.start, got)
			}
			if len(run.glyphs) > 0 && run.glyphs[0].Cluster == 1 {
				emoji = true
				if f := run.font; f.Ascent > style.Size*1.5 {
					t.Errorf("%s %g: emoji ascent %g", style.Family, style.Size, f.Ascent)
				}
			}
		}
		if !emoji {
			t.Errorf("%s: no run starts at the emoji", style.Family)
		}
	}
}
