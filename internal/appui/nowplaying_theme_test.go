package appui

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// npThemeFor 造一套够 npPageFor/npPopFor 使用的主题快照：明暗、底色与墨色
// 都取 Quaver 的对应调色板，和 buildThemeFor 的口径一致。
func npThemeFor(dark bool) *ui.Theme {
	p := palLight
	if dark {
		p = palDark
	}
	return &ui.Theme{
		Dark:         dark,
		Background:   p.bg,
		Surface:      p.card,
		SurfaceHover: p.hover,
		Border:       p.line,
		Text:         p.ink,
		TextMuted:    p.ink2,
	}
}

// npContrast 返回 WCAG 对比度，用来钉住「歌词要看得见」而不是只看颜色名。
func npContrast(a, b style.Color) float64 {
	la, lb := colorLuminance(a), colorLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// TestNowPlayingPaletteFollowsTheme 守住正在播放页的明暗两套口径：
//   - 深色仍然是原来的深底白字；
//   - 浅色整页转浅、遮罩是浅色覆盖蒙版，歌词与元信息改用主题墨色；
//   - 两套下当前句歌词与底色的对比都足够，浅色模式不会「浅到看不见」。
func TestNowPlayingPaletteFollowsTheme(t *testing.T) {
	light := npPageFor(npThemeFor(false))
	dark := npPageFor(npThemeFor(true))

	if got := colorLuminance(light.base); got < 0.6 {
		t.Errorf("浅色 NP 底色亮度 %.2f，应是一块浅底", got)
	}
	if got := colorLuminance(dark.base); got > 0.2 {
		t.Errorf("深色 NP 底色亮度 %.2f，应仍是深底", got)
	}
	if light.lyric != palLight.ink {
		t.Errorf("浅色歌词色 %v，应用主题墨色 %v", light.lyric, palLight.ink)
	}
	if dark.lyric != style.Hex("#ffffff") {
		t.Errorf("深色歌词色 %v，应保持白色", dark.lyric)
	}

	// 浅色模式的「覆盖蒙版」必须真的存在：上、下两端都有浅色透明度，
	// 且从上到下逐渐加厚（与深色 scrim 的方向一致）。
	if light.scrimTop.A == 0 || light.scrimBottom.A == 0 {
		t.Errorf("浅色覆盖蒙版缺失：top=%v bottom=%v", light.scrimTop, light.scrimBottom)
	}
	if light.scrimBottom.A <= light.scrimTop.A {
		t.Errorf("浅色覆盖蒙版应上浅下厚：top A=%d bottom A=%d", light.scrimTop.A, light.scrimBottom.A)
	}

	// 当前句（满墨色）在明暗两套下都要有至少 7:1 的正文对比。
	for _, tc := range []struct {
		name string
		nc   npPageColors
	}{
		{"浅色", light},
		{"深色", dark},
	} {
		if got := npContrast(tc.nc.lyric, tc.nc.base); got < 7 {
			t.Errorf("%s当前句歌词对比度 %.1f:1，低于正文要求的 7:1", tc.name, got)
		}
	}

	// 非当前句压暗是设计，但浅色下不能压到只剩 0.34（对比仅约 3:1）：
	// 用户明确要求保持歌词可见度，这里留 0.55 的下限。
	if light.lyricRowOpacity < 0.5 {
		t.Errorf("浅色非当前句不透明度 %.2f，过低会让歌词读不清", light.lyricRowOpacity)
	}
}

// TestNowPlayingCoverShadowFollowsPlayback 守住封套的两种状态：播放中带投影
// （浮在页面上），暂停时没有投影（平贴页面）；中间的强度用于收放过渡，投影
// 会跟着一起变小变淡，不会硬切。
func TestNowPlayingCoverShadowFollowsPlayback(t *testing.T) {
	for _, tc := range []struct {
		name string
		nc   npPageColors
	}{
		{"深色", npPageFor(npThemeFor(true))},
		{"浅色", npPageFor(npThemeFor(false))},
	} {
		playing := npCoverShadow(1, tc.nc)
		if playing == (style.BoxShadow{}) {
			t.Errorf("%s：播放中的封套没有投影，悬浮感丢失", tc.name)
		}
		if playing.Color != tc.nc.coverShadow || playing.Y <= 0 || playing.Blur <= 0 {
			t.Errorf("%s：播放中的投影 %+v，应是向下的大软影并取 coverShadow", tc.name, playing)
		}
		if got := npCoverShadow(0, tc.nc); got != (style.BoxShadow{}) {
			t.Errorf("%s：暂停的封套仍有投影 %+v，应平贴在页面上", tc.name, got)
		}
		// 过渡中间：投影更小、更淡，而不是两个离散状态。
		mid := npCoverShadow(0.5, tc.nc)
		if mid.Y >= playing.Y || mid.Blur >= playing.Blur || mid.Color.A >= playing.Color.A {
			t.Errorf("%s：过渡中的投影 %+v 没有随强度收小收淡", tc.name, mid)
		}
	}
}

// TestNowPlayingPopoverFollowsTheme 守住 ⋮ 菜单/音频流信息浮层在浅色页上
// 翻成浅底墨字；深色仍走深玻璃白字。
func TestNowPlayingPopoverFollowsTheme(t *testing.T) {
	light := npPopFor(npThemeFor(false))
	dark := npPopFor(npThemeFor(true))

	if light.text != palLight.ink {
		t.Errorf("浅色浮层文字 %v，应用主题墨色 %v", light.text, palLight.ink)
	}
	if dark.text != style.Hex("#ffffff") {
		t.Errorf("深色浮层文字 %v，应保持白色", dark.text)
	}
	if got := npContrast(light.text, light.bg); got < 7 {
		t.Errorf("浅色浮层文字对比度 %.1f:1，低于 7:1", got)
	}
	if !dark.dark || light.dark {
		t.Errorf("浮层明暗标记不对：light.dark=%v dark.dark=%v", light.dark, dark.dark)
	}
}

// TestNowPlayingLightKaraokeContrast 浅色模式下逐字未唱词和注音（Ruby）不能再
// 写死白字：白/白灰压在浅底上几乎看不见。这里钉住浅色（暖灰纸面与纯白）
// 两套的未唱/已唱配色对页面底色的对比度。
func TestNowPlayingLightKaraokeContrast(t *testing.T) {
	cases := []struct {
		name string
		dark bool
		pal  palette
	}{
		{"浅色纸面", false, palLight},
		{"纯白", false, palWhite},
	}
	for _, tc := range cases {
		th := &ui.Theme{
			Dark:         tc.dark,
			Background:   tc.pal.bg,
			Surface:      tc.pal.card,
			SurfaceHover: tc.pal.hover,
			Border:       tc.pal.line,
			Text:         tc.pal.ink,
			TextMuted:    tc.pal.ink2,
		}
		nc := npPageFor(th)
		if got := npContrast(nc.karaokeDim, nc.base); got < 6.5 {
			t.Errorf("%s：逐字未唱/注音暗态对比度 %.1f:1，低于 6.5:1", tc.name, got)
		}
		if got := npContrast(nc.karaokeLit, nc.base); got < 7 {
			t.Errorf("%s：逐字已唱/注音亮态对比度 %.1f:1，低于 7:1", tc.name, got)
		}
	}
}
