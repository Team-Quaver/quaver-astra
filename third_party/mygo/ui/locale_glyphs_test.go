package ui

import (
	"bytes"
	"testing"

	"github.com/egoist/mygo/style"
)

// TestLocaleGlyphs checks that a change of the window's language
// (Tester.SetLocale, a window's LocaleChanged) draws the texts naming no
// language of their own in the new one's glyphs: 直 and 骨 are drawn apart
// in Japanese and in Chinese. A text laid out again keeps its shaping
// where only its lines break again, which was the old language's.
func TestLocaleGlyphs(t *testing.T) {
	image := func(tt *Tester) []byte { tt.Frame(); return bytes.Clone(tt.Image().Pix) }
	lang := NewSignal("ja")
	ref := NewTester(func() { Text("直骨").Style(style.FontSize(48)).Lang(lang) }, 200, 100)
	ja := image(ref)
	lang.Set("zh-Hans")
	hans := image(ref)
	if bytes.Equal(ja, hans) {
		t.Skip("the system's fonts draw 直骨 the same in Japanese and in Chinese")
	}
	tt := NewTester(func() { Text("直骨").Style(style.FontSize(48)) }, 200, 100)
	defer tt.SetLocale("")
	for _, c := range []struct {
		tag  string
		want []byte
	}{{"ja", ja}, {"zh-Hans", hans}, {"ja", ja}} {
		tt.SetLocale(c.tag)
		if !bytes.Equal(image(tt), c.want) {
			t.Fatalf("in a window in %s, 直骨 draws other glyphs than Lang(%q) does", c.tag, c.tag)
		}
	}
}

// The text of an input, and what it holds in place of a text, follow the
// window's language too, as they keep their layouts themselves.
func TestLocaleGlyphsOfInputs(t *testing.T) {
	image := func(tt *Tester) []byte { tt.Frame(); return bytes.Clone(tt.Image().Pix) }
	for name, view := range map[string]func(){
		"TextInput": func() { TextInput(NewSignal("直骨")).Style(style.FontSize(48)) },
		"TextArea":  func() { TextArea(NewSignal("直骨")).Style(style.FontSize(48)) },
		"OneTimeCodeInput": func() {
			code := NewSignal("直骨")
			OneTimeCodeInput(code).Alphanumeric().Style(style.FontSize(36))
		},
	} {
		lang := NewSignal("ja")
		ref := NewTester(func() { Box().Lang(lang).Children(view) }, 400, 200)
		ja := image(ref)
		lang.Set("zh-Hans")
		hans := image(ref)
		if bytes.Equal(ja, hans) {
			t.Skipf("the system's fonts draw 直骨 the same in Japanese and in Chinese in a %s", name)
		}
		tt := NewTester(func() { Box().Children(view) }, 400, 200)
		for _, c := range []struct {
			tag  string
			want []byte
		}{{"ja", ja}, {"zh-Hans", hans}, {"ja", ja}} {
			tt.SetLocale(c.tag)
			if !bytes.Equal(image(tt), c.want) {
				t.Errorf("in a window in %s, a %s draws other glyphs than Lang(%q) does", c.tag, name, c.tag)
			}
		}
		tt.SetLocale("")
	}
}
