package appui

import (
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ===== 播放历史 =====
//
// 页面只读 Player 里的本地历史（history.go）：最近播放的曲目在前，每行
// 右侧显示最近一次在本机播放的时间。历史不依赖登录态，也不走网络。

func (a *App) historyView() {
	st := &a.history
	records := a.PL.PlayHistory()
	st.source = "播放历史"
	st.loading = false
	st.err = ""
	st.songs = make([]player.Song, 0, len(records))
	st.rowRight = make([]string, 0, len(records))
	now := time.Now()
	for _, r := range records {
		st.songs = append(st.songs, r.Song)
		st.rowRight = append(st.rowRight, formatPlayedAt(r.PlayedAt, now))
	}

	a.pageEnter(ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20, 24, 24, 24), style.Gap(14))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
			ui.Text("播放历史").Style(style.FontSize(fz(24)), style.FontWeight(800))
			if n := len(records); n > 0 {
				ui.Textf("%d 首", n).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted))
			}
			ui.Spacer()
			if len(records) > 0 {
				plainBtn("清空历史", func() {
					c := ui.Current()
					a.PL.ClearPlayHistory()
					c.Toast("已清空播放历史")
				})
			}
		})
		ui.Text("仅在本机成功播放过的曲目会记入历史，最近播放的排在最前；记录只保存在本地，不会同步到账号。").
			Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.TextMuted))

		if len(records) == 0 {
			ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(10), style.Padding(48)).Children(func() {
				ui.Icon(Icons["history"]).Style(style.FontSize(fz(42)), style.TextColor(style.Palette.TextMuted), style.AlignSelf(style.Center))
				ui.Text("还没有播放历史").Style(style.FontSize(fz(14)), style.TextColor(style.Palette.TextMuted))
				ui.Text("在本地播放过的歌曲会出现在这里").Style(style.FontSize(fz(12)), style.TextColor(style.Palette.TextMuted))
			})
			return
		}
		a.songList(st, nil, func(i int) { a.playFrom(st.songs, i, st.source) })
	})
}

// formatPlayedAt 把播放时间格式化成列表右侧的短串：今天/昨天用相对日，
// 同年只写月日，跨年才带年份，避免窄列被长日期挤爆。
func formatPlayedAt(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	lt := t.Local()
	n := now.Local()
	y1, m1, d1 := lt.Date()
	y2, m2, d2 := n.Date()
	yday := n.AddDate(0, 0, -1)
	yy, ym, yd := yday.Date()
	switch {
	case y1 == y2 && m1 == m2 && d1 == d2:
		return "今天 " + lt.Format("15:04")
	case y1 == yy && m1 == ym && d1 == yd:
		return "昨天 " + lt.Format("15:04")
	case y1 == y2:
		return lt.Format("01-02 15:04")
	default:
		return lt.Format("2006-01-02 15:04")
	}
}
