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

// TestThemeSwatchesShowPaletteColors 守设置页主题区的圆形预览：
// 三个模式选项前都有圆（跟随系统半黑半白、浅色用当前浅色变体底色、深色
// 用当前深色变体底色），浅色/深色变体列表每项前也有对应底色圆。颜色必须
// 取自 theme.go 的调色板，不能写死新色值。
func TestThemeSwatchesShowPaletteColors(t *testing.T) {
	app, tester := testApp(t)
	tester.Frame()
	img := tester.Image()
	if img == nil {
		t.Fatal("无法取得渲染结果")
	}
	check := func(label string, want s.Color) {
		t.Helper()
		r := mustFind(t, tester, label)
		c := at(img, int(r.X+r.W/2), int(r.Y+r.H/2))
		if absDiff(int(c.R), int(want.R)) > 4 || absDiff(int(c.G), int(want.G)) > 4 || absDiff(int(c.B), int(want.B)) > 4 {
			t.Errorf("%s 圆心颜色 = %v，期望调色板色 %v", label, c, want)
		}
	}
	check("主题预览：浅色", palLight.bg)
	check("主题预览：深色", palDark.bg)
	check("主题变体色块：暖灰纸面", palLight.bg)
	check("主题变体色块：纯白", palWhite.bg)
	check("主题变体色块：深墨", palDark.bg)
	check("主题变体色块：纯黑（OLED）", palOLED.bg)

	// 跟随系统：左半白、右半黑（硬边，不拼图片）。
	sys := mustFind(t, tester, "主题预览：跟随系统")
	left := at(img, int(sys.X+sys.W*0.25), int(sys.Y+sys.H/2))
	right := at(img, int(sys.X+sys.W*0.75), int(sys.Y+sys.H/2))
	if absDiff(int(left.R), int(palWhite.bg.R)) > 8 || absDiff(int(right.R), int(palOLED.bg.R)) > 8 {
		t.Errorf("跟随系统预览不是半白半黑：左 %v，右 %v", left, right)
	}

	// 切到纯白浅色变体后，浅色预览跟着所选变体变白。
	app.Conf.Set(lightPaletteKey, lightPaletteWhite)
	app.invalidate()
	tester.Frame()
	img = tester.Image()
	check("主题预览：浅色", palWhite.bg)
}
