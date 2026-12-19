package appui

import (
	"testing"

	"github.com/Team-Quaver/quaver-astra/internal/conf"
)

func TestWindowBackgroundFollowsThemeVariants(t *testing.T) {
	cases := []struct {
		name  string
		theme string
		light string
		dark  string
		want  string
	}{
		{"强制浅色默认", "light", "", "", "#f3efe6"},
		{"强制深色默认", "dark", "", "", "#101412"},
		{"强制浅色纯白", "light", lightPaletteWhite, "", "#ffffff"},
		{"强制深色纯黑", "dark", "", darkPaletteOLED, "#000000"},
		{"跟随系统默认", "system", "", "", "light-dark(#f3efe6, #101412)"},
		{"跟随系统纯白纯黑", "system", lightPaletteWhite, darkPaletteOLED, "light-dark(#ffffff, #000000)"},
		{"损坏配置回退", "broken", "", "", "light-dark(#f3efe6, #101412)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := conf.Open(t.TempDir())
			store.Set("Style.Theme", tc.theme)
			if tc.light != "" {
				store.Set(lightPaletteKey, tc.light)
			}
			if tc.dark != "" {
				store.Set(darkPaletteKey, tc.dark)
			}
			if got := WindowBackground(store); got != tc.want {
				t.Errorf("theme %q: background %q, want %q", tc.theme, got, tc.want)
			}
		})
	}
	if got := WindowBackground(nil); got != "light-dark(#f3efe6, #101412)" {
		t.Errorf("nil store: %q", got)
	}
}
