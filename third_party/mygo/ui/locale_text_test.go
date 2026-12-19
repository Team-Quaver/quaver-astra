package ui

import "testing"

// A change of the app's language shapes text again, in the new language:
// its glyphs differ, as 直 in Japanese and in Chinese.
func TestLocaleShapesTextAnew(t *testing.T) {
	tt := NewTester(func() { Text("直骨") }, 200, 100)
	t.Cleanup(func() { tt.SetLocale("") })
	tt.SetLocale("ja")
	made := tt.e.text.LayoutsMade()
	tt.SetLocale("zh-Hans")
	if tt.e.text.LayoutsMade() == made {
		t.Fatal("the text kept its shaping in Japanese after the app turned to Chinese")
	}
}
