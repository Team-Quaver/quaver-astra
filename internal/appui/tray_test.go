package appui

import (
	"image/color"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/conf"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo"
)

func TestTrayTitleLine(t *testing.T) {
	cases := []struct {
		name string
		song player.Song
		want string
	}{
		{"无曲目", player.Song{}, trayIdleLabel},
		{"只有空标题", player.Song{Name: "  ", Title: "\n"}, trayIdleLabel},
		{"单歌手", player.Song{Name: "夜曲", Singers: []player.Singer{{Name: "周杰伦"}}}, "夜曲 - 周杰伦"},
		{"多歌手", player.Song{
			Title:    "以父之名",
			Singers:  []player.Singer{{Name: "周杰伦"}, {Name: "费玉清"}},
			Subtitle: "《无间道》插曲",
		}, "以父之名 - 周杰伦 / 费玉清"},
		{"无歌手只留歌名", player.Song{Name: "纯音乐"}, "纯音乐"},
		{"Artists 兜底", player.Song{Name: "夜曲", Artists: "周杰伦/方文山"}, "夜曲 - 周杰伦 / 方文山"},
		{"压成一行", player.Song{Name: "夜\n曲  ", Singers: []player.Singer{{Name: " 周  杰伦 "}}}, "夜 曲 - 周 杰伦"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := trayTitleLine(tc.song); got != tc.want {
				t.Fatalf("trayTitleLine() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTrayTitleClampsByDisplayWidth(t *testing.T) {
	long := trayTitleLine(player.Song{
		Name:    "夜的第七章（Live at 台北小巨蛋 Concert Version）",
		Singers: []player.Singer{{Name: "周杰伦"}, {Name: "温岚"}},
	})
	if displayCols(long) > trayTitleMaxCols || !strings.HasSuffix(long, trayTitleEllipsis) {
		t.Fatalf("长标题未按列宽截断: %d cols %q", displayCols(long), long)
	}
	if !strings.HasPrefix(long, "夜的第七章") {
		t.Fatalf("截断后应保留曲名开头: %q", long)
	}
	if got := clampDisplayCols("夜曲 - 甲乙丙丁", 6); strings.Contains(got, "-") || !strings.HasSuffix(got, trayTitleEllipsis) {
		t.Fatalf("悬空分隔符未清理: %q", got)
	}
	if got := clampDisplayCols(strings.Repeat("🎵", 30), 12); displayCols(got) > 12 {
		t.Fatalf("emoji 列宽计算错误: %q (%d)", got, displayCols(got))
	}
}

func TestTrayIconIsSmallPNG(t *testing.T) {
	for _, style := range []trayIconStyle{trayIconBlack, trayIconWhite, trayIconColor} {
		data, err := trayIcon(style)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(strings.NewReader(string(data)))
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Width != 32 || cfg.Height != 32 {
			t.Fatalf("托盘图标 = %dx%d, want 32x32", cfg.Width, cfg.Height)
		}
	}
}

func TestTrayIconContrastsWithShell(t *testing.T) {
	for _, tc := range []struct {
		name    string
		style   trayIconStyle
		wantInk uint8
	}{
		{"深色面板用白图标", trayIconWhite, 255},
		{"浅色面板用黑图标", trayIconBlack, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := trayIcon(tc.style)
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(strings.NewReader(string(data)))
			if err != nil {
				t.Fatal(err)
			}
			opaque := 0
			b := img.Bounds()
			for y := b.Min.Y; y < b.Max.Y; y++ {
				for x := b.Min.X; x < b.Max.X; x++ {
					c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
					if c.A < 250 {
						continue
					}
					opaque++
					if c.R != tc.wantInk || c.G != tc.wantInk || c.B != tc.wantInk {
						t.Fatalf("不透明像素 = #%02x%02x%02x, want #%02x%02x%02x",
							c.R, c.G, c.B, tc.wantInk, tc.wantInk, tc.wantInk)
					}
				}
			}
			if opaque == 0 {
				t.Fatal("图标没有不透明像素")
			}
		})
	}
}

func TestTrayColorIconUsesBrandColour(t *testing.T) {
	if !traySupportsColorIcon() {
		t.Skip("当前平台不提供彩色托盘图标")
	}
	data, err := trayIcon(trayIconColor)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(strings.NewReader(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	colored := 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if c.A < 250 {
				continue
			}
			if c.R != c.G || c.G != c.B {
				colored++
			}
		}
	}
	if colored == 0 {
		t.Fatal("彩色托盘图标没有彩色像素")
	}
}

func TestTrayIconMode(t *testing.T) {
	cases := []struct {
		mode   string
		style  trayIconStyle
		forced bool
	}{
		{"auto", trayIconBlack, false},
		{"", trayIconBlack, false},
		{"light", trayIconWhite, true},
		{"dark", trayIconBlack, true},
	}
	for _, tc := range cases {
		style, forced := trayIconModeStyle(tc.mode)
		if style != tc.style || forced != tc.forced {
			t.Fatalf("trayIconModeStyle(%q) = %v/%t, want %v/%t", tc.mode, style, forced, tc.style, tc.forced)
		}
	}
	if traySupportsColorIcon() {
		style, forced := trayIconModeStyle("color")
		if style != trayIconColor || !forced {
			t.Fatalf("trayIconModeStyle(\"color\") = %v/%t, want color/true", style, forced)
		}
	} else if _, forced := trayIconModeStyle("color"); forced {
		t.Fatal("不支持的平台不应接受彩色托盘图标")
	}
}

func TestTrayIconModesRespectPlatform(t *testing.T) {
	hasColor := false
	for _, mode := range trayIconModes {
		if mode.key == "color" {
			hasColor = true
		}
	}
	if hasColor != traySupportsColorIcon() {
		t.Fatalf("彩色档可见性 = %t, 平台支持 = %t", hasColor, traySupportsColorIcon())
	}
}

func TestTrayAutoStyleUsesDesktopAppearance(t *testing.T) {
	t.Setenv("XDG_CURRENT_DESKTOP", "GNOME")
	a := &App{Conf: conf.Open(t.TempDir())}
	a.initSignals()
	a.setTrayDesktopAppearance(true, true)
	if got := a.trayIconStyle(); got != trayIconWhite {
		t.Fatalf("深色桌面自动档 = %v, want white", got)
	}
	a.setTrayDesktopAppearance(false, true)
	if got := a.trayIconStyle(); got != trayIconBlack {
		t.Fatalf("GNOME 浅色桌面自动档 = %v, want black", got)
	}
	a.Conf.Set(trayIconKey, "light")
	if got := a.trayIconStyle(); got != trayIconWhite {
		t.Fatalf("手动浅色图标 = %v, want white", got)
	}
	a.Conf.Set(trayIconKey, "dark")
	if got := a.trayIconStyle(); got != trayIconBlack {
		t.Fatalf("手动深色图标 = %v, want black", got)
	}
}

func TestTrayMenuMatchesQuaverAstra(t *testing.T) {
	p := player.New(nil, nilEngine{}, &nullPrefs{})
	a := &App{PL: p}
	a.initSignals()
	root, items := a.buildTrayMenu()
	got := root.Items()
	if len(got) != 10 {
		t.Fatalf("托盘根菜单 = %d 项, want 10", len(got))
	}
	wantLabels := []string{
		trayIdleLabel, "上一曲", "播放", "下一曲", "循环模式",
		"", trayWindowShowLabel, "检查更新…", "", "退出",
	}
	for i, want := range wantLabels {
		if got[i].Label != want {
			t.Errorf("第 %d 项 = %q, want %q", i+1, got[i].Label, want)
		}
	}
	if !items.track.Disabled {
		t.Error("曲目行应为纯展示项")
	}
	loop := got[4].Submenu
	if len(loop) != 4 {
		t.Fatalf("循环模式 = %d 项, want 4", len(loop))
	}
	for i, want := range []struct {
		label string
		typ   mygo.MenuItemType
	}{
		{"列表循环", mygo.MenuItemRadio},
		{"单曲循环", mygo.MenuItemRadio},
		{"", mygo.MenuItemSeparator},
		{"随机播放", mygo.MenuItemCheckbox},
	} {
		if loop[i].Label != want.label || loop[i].Type != want.typ {
			t.Errorf("循环第 %d 项 = %q/%s, want %q/%s", i+1, loop[i].Label, loop[i].Type, want.label, want.typ)
		}
	}
}

func TestTrayClickTrackerRequiresDoubleClick(t *testing.T) {
	var clicks trayClickTracker
	start := time.Unix(1_700_000_000, 0)
	if clicks.click(start) {
		t.Fatal("第一次左键点击不应打开窗口")
	}
	if !clicks.click(start.Add(trayDoubleClickWindow)) {
		t.Fatal("双击窗口内的第二次左键点击应打开窗口")
	}
	if clicks.click(start.Add(trayDoubleClickWindow + time.Millisecond)) {
		t.Fatal("完成双击后应立即开始新的点击序列")
	}
}

func TestTrayClickTrackerIgnoresLateSecondClick(t *testing.T) {
	var clicks trayClickTracker
	start := time.Unix(1_700_000_000, 0)
	if clicks.click(start) {
		t.Fatal("第一次左键点击不应打开窗口")
	}
	late := start.Add(trayDoubleClickWindow + time.Millisecond)
	if clicks.click(late) {
		t.Fatal("超出双击窗口的点击不应打开窗口")
	}
	if !clicks.click(late.Add(trayDoubleClickWindow)) {
		t.Fatal("迟到点击应重新起算并可与下一击组成双击")
	}
}

func TestTrayRightClickResetsPendingLeftClick(t *testing.T) {
	var clicks trayClickTracker
	start := time.Unix(1_700_000_000, 0)
	clicks.click(start)
	clicks.reset()
	if clicks.click(start.Add(time.Millisecond)) {
		t.Fatal("右键菜单后残留的左键点击不应组成双击")
	}
}
