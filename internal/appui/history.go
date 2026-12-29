package appui

import (
	"strconv"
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

	sc := scrollState(&st.pageScroll)
	st.pageScroll = sc
	root := a.pageEnter(ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)))
	root.Children(func() {
		var dock func()
		if len(records) > 0 {
			dock = func() { a.stickyDockLayer(&st.sticky, sc, &st.view) }
		}
		a.stickyMorphLayer(&st.sticky, sc, "播放历史", func() ui.Element {
			return virtualPlaylistCover("history", stickyCoverSize)
		}, "播放历史封面", stickyAvatarOpts{}, dock)
		var head ui.Element
		sv := ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20, 24, 24, 24)).TrackScroll(sc)
		ui.Effect(func() {
			sv.Size().Get()
			ui.Current().Size().Get()
			if b := sv.Bounds(); b.H > 0 {
				st.pageRect = b
				st.list.viewport = b.H
			}
		})
		sv.Children(func() {
			meta := ""
			var play, extra func()
			if n := len(records); n > 0 {
				meta = strconv.Itoa(n) + " 首"
				play = func() { a.playFrom(st.displaySongs(), 0, st.source) }
				extra = func() {
					plainBtn("清空历史", func() {
						c := ui.Current()
						a.PL.ClearPlayHistory()
						c.Toast("已清空播放历史")
					})
				}
			}
			head = a.virtualPlaylistHeader("播放历史", meta, "history", play, extra, &st.sticky)
			stickyDockGap(len(records) > 0)
			if len(records) == 0 {
				ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(10), style.Padding(48)).Children(func() {
					ui.Icon(Icons["history"]).Style(style.FontSize(fz(42)), style.TextColor(style.Palette.TextMuted), style.AlignSelf(style.Center))
					ui.Text("还没有播放历史").Style(style.FontSize(fz(14)), style.TextColor(style.Palette.TextMuted))
				})
				return
			}
			// 列表子树包 Dynamic：打字与点排序只重建列表，不重建吸顶覆盖层
			// 里的输入框；rowRight（最近播放时间）随显示映射一起重排。
			ui.Dynamic(func() {
				applySongView(st)
				a.songList(st, nil, func(i int) { a.playFrom(st.displaySongs(), i, st.source) })
			})
		})
		a.measureStickyHead(head, sv, sc, &st.sticky)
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
