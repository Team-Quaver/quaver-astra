package appui

import (
	"testing"

	"github.com/Team-Quaver/quaver-astra/internal/conf"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestSettingsThemeModes 锁住设置页的主题入口：明暗三选一，以及浅色/深色
// 主题各自的下拉菜单。点击会走 mygo.Theme.SetSource 的 onMain，在无 GUI
// 主循环的测试里会阻塞，所以这里只确认控件都在；主题变体本身由
// TestThemeVariants 验证。
func TestSettingsThemeModes(t *testing.T) {
	_, tester := testApp(t)
	tester.Frame()
	for _, label := range []string{"跟随系统", "浅色", "深色", "浅色主题", "深色主题", "暖灰纸面", "深墨"} {
		mustFind(t, tester, label)
	}
}

// TestQueueDockColorFollowsThemeVariant 钉住主界面播放队列的底色：它走
// 当前主题的 side 色，纯白与纯黑（OLED）变体也要同步，不能停在暖灰
// 纸面/深墨两套固定值上。
func TestQueueDockColorFollowsThemeVariant(t *testing.T) {
	app := &App{Conf: conf.Open(t.TempDir())}
	light := ui.LightTheme()
	dark := ui.DarkTheme()
	light.Dark = false
	dark.Dark = true

	cases := []struct {
		name   string
		key, v string
		dark   bool
		want   s.Color
	}{
		{"light paper", "", "", false, palLight.side},
		{"light white", lightPaletteKey, lightPaletteWhite, false, palWhite.side},
		{"dark ink", "", "", true, palDark.side},
		{"dark oled", darkPaletteKey, darkPaletteOLED, true, palOLED.side},
	}
	for _, c := range cases {
		if c.key != "" {
			app.Conf.Set(c.key, c.v)
		}
		theme := light
		if c.dark {
			theme = dark
		}
		if got := app.panelBg(theme); got != c.want {
			t.Errorf("%s: 队列底色 = %v，期望 %v", c.name, got, c.want)
		}
	}
}
