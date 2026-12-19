package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/l10n"

	// MyGo's own strings in the languages the tests show.
	_ "github.com/egoist/mygo/locales/ja"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	_ "github.com/egoist/mygo/locales/zh-Hant"
)

// TestControlsSayTheLanguage checks that the controls say MyGo's own
// strings in the window's language, assistive technology's included, and
// that saying them allocates nothing.
func TestControlsSayTheLanguage(t *testing.T) {
	open, query, current := NewSignal(true), NewSignal("x"), NewSignal(0)
	var f *formats
	tt := NewTester(func() {
		f = Current().formatsOf()
		Column().Children(func() {
			FindBar(open, query, func() int { return 0 }, current)
			SearchField(NewSignal(""))
		})
	}, 600, 200)
	t.Cleanup(func() { tt.SetLocale("") })
	if !tt.HasText("No matches") || !tt.HasText("Done") {
		t.Fatalf("in English: %q", tt.Texts())
	}
	for _, lang := range []string{"ja", "zh-Hans", "zh-Hant"} {
		tt.SetLocale(lang)
		tx := l10n.In(lang)
		if !tt.HasText(tx.NoMatches()) || !tt.HasText(tx.Done()) || tt.HasText("Done") {
			t.Errorf("in %s: %q", lang, tt.Texts())
		}
		tree := accessOn(tt)
		accessNode(t, tree, RoleToolbar, tx.Find())
		accessNode(t, tree, RoleButton, tx.Previous())
	}
	f.texts().Search()
	if allocs := testing.AllocsPerRun(100, func() { _ = f.texts().Search() }); allocs != 0 && !raceEnabled {
		t.Errorf("a control's string allocates %v times", allocs)
	}
}
