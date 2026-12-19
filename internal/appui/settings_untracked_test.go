package appui

import (
	"strings"
	"testing"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/conf"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

// TestSettingsSystemAccentReadsUntracked 守设置页读系统高亮色的方式：
// 它只在建这一行时取一次，外观变化会重设主题并重建页面，直接读
// c.Preferences() 会被 mygo 报成「reads a signal outside any binding」。
func TestSettingsSystemAccentReadsUntracked(t *testing.T) {
	app := &App{
		API:           backend.NewClient("http://127.0.0.1:1"),
		Conf:          conf.Open(t.TempDir()),
		PL:            player.New(npBackend{}, loadEngine{}, &nullPrefs{}),
		Router:        ui.NewRouter("/settings"),
		Covers:        NewCoverCache(),
		playlist:      map[int64]*playlistState{},
		lastLyricLine: -2,
	}
	app.initSignals()
	app.Conf.Set(accentModeKey, "system")
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.SetPreferences(ui.Preferences{Accent: defaultAccent})
	tester.Frame()
	tester.Frame()
	for _, u := range tester.Untracked() {
		if strings.Contains(u, "/internal/appui/settings.go:") {
			t.Fatalf("设置页在绑定外读信号：%s", u)
		}
	}
}
