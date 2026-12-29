package richtext

import (
	"bytes"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A change of the window's language draws the document in the new one's
// glyphs, as ui's texts (ui.TestLocaleGlyphs): 直 and 骨 are drawn apart in
// Japanese and in Chinese.
func TestLocaleGlyphs(t *testing.T) {
	image := func(tt *ui.Tester, lang string) []byte {
		tt.SetLocale(lang)
		tt.Frame()
		return bytes.Clone(tt.Image().Pix)
	}
	view := func() { EditorBase(NewDocument(NewText("直骨")), EditorOptions{FontSize: 48}) }
	// first is the document first shown in lang.
	first := func(lang string) []byte {
		show := ui.NewSignal(false)
		tt := ui.NewTester(func() { ui.Show(show.Get, view) }, 200, 100)
		image(tt, lang)
		show.Set(true)
		return image(tt, lang)
	}
	ja, hans := first("ja"), first("zh-Hans")
	if bytes.Equal(ja, hans) {
		t.Skip("the system's fonts draw 直骨 the same in Japanese and in Chinese")
	}
	tt := ui.NewTester(view, 200, 100)
	defer tt.SetLocale("")
	if !bytes.Equal(image(tt, "ja"), ja) || !bytes.Equal(image(tt, "zh-Hans"), hans) || !bytes.Equal(image(tt, "ja"), ja) {
		t.Error("the document keeps the glyphs of the language before")
	}
}
