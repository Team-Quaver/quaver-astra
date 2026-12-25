package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"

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

// TestValueControlsSayTheLanguage checks that the parts of the number
// fields, the stepper and the color picker that only assistive technology
// hears named are named in the window's language, as it changes too,
// without the view being made again, and that a name the app gives stays.
func TestValueControlsSayTheLanguage(t *testing.T) {
	made := 0
	tt := NewTester(func() {
		made++
		Column().Children(func() {
			NumberInput(NewSignal(2.0), 1, 9, 1)
			Stepper(NewSignal(2.0), 1, 9, 1)
			ColorPicker(NewSignal(style.Hex("#e11d48")))
		})
		Column().Children(func() {
			DecimalInput(NewSignal("2.00"), "1", "9", "0.01").Increase().Label("More money")
		})
	}, 600, 800)
	t.Cleanup(func() { tt.SetLocale("") })
	type name struct {
		role platform.AccessRole
		text func(l10n.Messages) string
		n    int
	}
	names := []name{
		{RoleButton, l10n.Messages.Decrease, 2},
		{RoleButton, l10n.Messages.Increase, 1},
		{RoleSlider, l10n.Messages.Hue, 1},
		{RoleSlider, l10n.Messages.Opacity, 1},
	}
	// The stepper's arrows are parts of the stepper, seen by their labels.
	arrows := []func(l10n.Messages) string{l10n.Messages.Decrement, l10n.Messages.Increment}
	for _, lang := range []string{"en", "ja", "zh-Hans", "zh-Hant", "en"} {
		tt.SetLocale(lang)
		tx := l10n.In(lang)
		tree := accessOn(tt)
		count := func(role platform.AccessRole, label string) (n int) {
			for _, x := range tree.Nodes {
				if x.Role == role && x.Label == label {
					n++
				}
			}
			return n
		}
		for _, x := range names {
			if got := count(x.role, x.text(tx)); got != x.n {
				t.Errorf("in %s: %d of role %v named %q, want %d", lang, got, x.role, x.text(tx), x.n)
			}
		}
		for _, text := range arrows {
			if _, ok := tt.Find(text(tx)); !ok {
				t.Errorf("in %s: no arrow of the stepper named %q", lang, text(tx))
			}
		}
		if count(RoleButton, "More money") != 1 {
			t.Errorf("in %s: the name the app gave is gone", lang)
		}
	}
	if made != 1 {
		t.Errorf("the view was made %d times, want once", made)
	}
}
