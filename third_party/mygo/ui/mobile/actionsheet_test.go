package mobile

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/l10n"
	_ "github.com/egoist/mygo/locales/ja"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestActionSheetMessage checks that ActionSheet displays ActionSheetOptions.Message
// in both Cupertino and Material looks, with or without a Title, and keeps the
// header visible when the action list overflows and scrolls.
func TestActionSheetMessage(t *testing.T) {
	defer SetLook(Automatic)
	for _, l := range []Look{Cupertino, Material} {
		SetLook(l)
		for _, tc := range []struct {
			name    string
			title   string
			message string
			count   int
		}{
			{"title and message", "Delete draft?", "This cannot be undone.", 2},
			{"message only", "", "Choose how to share this file.", 2},
			{"scrolling actions with message", "Export", "Select a destination format.", 20},
		} {
			t.Run(tc.name, func(t *testing.T) {
				open := ui.NewSignal(true)
				actions := make([]Action, tc.count)
				for i := range actions {
					actions[i] = Action{Label: string(rune('a' + i))}
				}
				tt := ui.NewTester(func() {
					ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
					ActionSheet(open, ActionSheetOptions{Title: tc.title, Message: tc.message}, actions...)
				}, 400, 800)
				defer tt.Close()
				advance(tt, 2*time.Second)

				if tc.title != "" && !tt.HasText(tc.title) {
					t.Errorf("look %d: missing title %q in %v", l, tc.title, tt.Texts())
				}
				if !tt.HasText(tc.message) {
					t.Errorf("look %d: missing message %q in %v", l, tc.message, tt.Texts())
				} else if r, ok := tt.Find(tc.message); !ok || r.H <= 0 || r.W <= 0 {
					t.Errorf("look %d: message %q has empty bounds %v (ok=%v)", l, tc.message, r, ok)
				}
			})
		}
	}
}

// TestActionSheetCancelLocale checks that the default Cancel button on
// Cupertino follows the window's locale (both visible text and accessible name)
// and updates when the locale changes, while an explicit Cancel label stays as
// given.
func TestActionSheetCancelLocale(t *testing.T) {
	defer SetLook(Automatic)
	SetLook(Cupertino)

	open := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
		ActionSheet(open, ActionSheetOptions{Title: "Title"}, Action{Label: "Share"})
	}, 400, 800)
	defer tt.Close()
	defer tt.SetLocale("")

	for _, lang := range []string{"zh-Hans", "ja", "en"} {
		open.Set(true)
		tt.SetLocale(lang)
		advance(tt, 2*time.Second)
		want := l10n.In(lang).Cancel()
		if !tt.HasText(want) {
			t.Errorf("locale %q: missing localized cancel %q in %v", lang, want, tt.Texts())
		}
		if lang != "en" && tt.HasText("Cancel") {
			t.Errorf("locale %q: cancel stayed hardcoded English %q in %v", lang, "Cancel", tt.Texts())
		}
		if n, ok := tt.AccessNamed(want); !ok || n.Role != ui.RoleButton {
			t.Errorf("locale %q: accessible cancel button %q missing (ok=%v, role=%v)", lang, want, ok, n.Role)
		}
		if err := tt.Click(want); err != nil || open.Peek() {
			t.Errorf("locale %q: clicking %q failed: err=%v open=%v", lang, want, err, open.Peek())
		}
	}

	// An explicit Cancel label overrides localization.
	openCustom := ui.NewSignal(true)
	ttCustom := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
		ActionSheet(openCustom, ActionSheetOptions{Title: "Title", Cancel: "Back"}, Action{Label: "Share"})
	}, 400, 800)
	defer ttCustom.Close()
	ttCustom.SetLocale("zh-Hans")
	advance(ttCustom, 2*time.Second)
	if !ttCustom.HasText("Back") {
		t.Errorf("explicit Cancel overridden: %v", ttCustom.Texts())
	}
}
