package appui

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// virtualPlaylistCover 是虚拟歌单（每日 30 首 / 我喜欢 / 播放历史 / 音乐
// 网盘）的封套，照首页无限电台卡片的 sleeve：强调色从中心晕开落到近黑
// #0b0e19，中央放菜单栏/顶栏现有的那枚图标。
func virtualPlaylistCover(icon string, size float32) ui.Element {
	c := ui.Current()
	t := ui.Untrack(func() *ui.Theme { return c.Theme() })
	ground := style.Hex("#0b0e19")
	radius := float32(14)
	if size < 100 {
		radius = 8
	}
	box := ui.Box().Style(
		style.Width(size), style.Height(size), style.NoShrink(true),
		style.Radius(radius), style.Overflow(style.Clip),
		style.Align(style.Center), style.Justify(style.Center),
	).Style(ui.GradientFill(ui.RadialGradient{
		Stops: []ui.GradientStop{
			{Color: style.Palette.Accent, At: 0},
			{Color: t.Accent.Mix(ground, 0.55), At: 0.5},
			{Color: ground, At: 1},
		},
		Oklab: true,
	}))
	box.Children(func() {
		ui.Icon(Icons[icon]).Style(style.FontSize(fz(size*0.32)), style.TextColor(style.Palette.AccentText), style.AlignSelf(style.Center))
	})
	return box
}

// virtualPlaylistHeader 是虚拟歌单页的正式歌单版式头部：左侧 168 方形
// 封套 + 右侧标题 / meta /「播放全部」主按钮（与 playlistView 同一骨架）。
// play 为 nil 时不画「播放全部」；extra 用于挂页面自己的次要操作（清空
// 历史、刷新、刮削全部等）。
func (a *App) virtualPlaylistHeader(title, meta, icon string, play func(), extra func(), m *stickyMorph) ui.Element {
	c := ui.Current()
	t := ui.Untrack(func() *ui.Theme { return c.Theme() })
	head := ui.Row().Style(style.Width(style.Fill), style.Gap(20), style.Align(style.Start))
	head.Children(func() {
		// 封面与标题画在 stickyMorphLayer 的固定覆盖层里（从页头原位连续
		// 形变进吸顶条），这里只保留同尺寸占位，避免重复元素硬切/重影。
		stickyCoverSlot()
		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(8)).Children(func() {
			stickyTitleSlot()
			metaCol := ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Style(a.stickyFade(m))
			metaCol.Children(func() {
				if meta != "" {
					ui.Text(meta).Style(style.FontSize(fz(13)), style.TextColor(t.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
				}
				if play != nil || extra != nil {
					ui.Row().Style(style.Gap(8), style.Margin(4, 0, 0, 0), style.Wrap(true)).Children(func() {
						if play != nil {
							primaryBtn("播放全部", play)
						}
						if extra != nil {
							extra()
						}
					})
				}
			})
		})
	})
	return head
}
