package appui

import (
	"strconv"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ===== 歌单集合页 =====

// playlistsView 收拢「我创建的歌单」与「我收藏的歌单」。顶部菜单不再重复列出
// 所有歌单，只保留这个稳定入口；两段数据各自加载、各自降级。
func (a *App) playlistsView() {
	a.ensureFavLists(&a.favLists)

	created := a.PL.Playlists()
	a.pageEnter(ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20, 24, 28, 24), s.Gap(22))).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
			ui.Text("歌单").Style(s.FontSize(fz(26)), s.FontWeight(800))
			ui.Text("我创建的歌单与我收藏的歌单").Style(s.FontSize(fz(12.5)), s.TextColor(s.Palette.TextMuted))
		})

		if !a.PL.LoggedIn() {
			ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(48)).Children(func() {
				ui.Text("登录后查看你的歌单").Style(s.FontSize(fz(13)), s.TextColor(s.Palette.TextMuted))
				plainBtn("去登录", func() { a.Router.Push("/login") })
			})
			return
		}

		ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			sectionHeader("我创建的歌单", func() {
				ui.Textf("%d 个", len(created)).Style(s.FontSize(fz(11.5)), s.TextColor(s.Palette.TextMuted))
				linkButton("新建歌单", func() { a.openNewPlaylist(nil) })
			})
			if len(created) == 0 {
				ui.Text("还没有创建歌单").Style(s.FontSize(fz(12.5)), s.TextColor(s.Palette.TextMuted), s.Padding(12))
				return
			}
			lists := make([]backend.SonglistSummary, 0, len(created))
			for _, pl := range created {
				lists = append(lists, backend.SonglistSummary{ID: pl.ID, DirID: pl.DirID, Title: pl.Title, Picurl: pl.Cover})
			}
			a.playlistGrid(lists, func(m *ui.Menu, pl backend.SonglistSummary) {
				m.Item("重命名歌单").OnClick(func() { a.openRenamePlaylist(pl) })
				m.Item("删除歌单").OnClick(func() { a.openDeletePlaylist(pl) })
			})
		})

		st := &a.favLists
		ui.Divider()
		ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			sectionHeader("我收藏的歌单", func() {
				if st.total > 0 {
					ui.Textf("%d 个", st.total).Style(s.FontSize(fz(11.5)), s.TextColor(s.Palette.TextMuted))
				}
				linkButton("刷新", func() {
					st.loaded, st.loading, st.page = false, false, 0
					st.lists = nil
					st.err = ""
					a.invalidate()
				})
			})
			switch {
			case st.err != "":
				ui.Text(st.err).Style(s.FontSize(fz(12.5)), s.TextColor(s.Palette.TextMuted))
			case st.loading && len(st.lists) == 0:
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(28)).Children(func() { ui.Spinner() })
			case len(st.lists) == 0:
				ui.Text("还没有收藏任何歌单").Style(s.FontSize(fz(12.5)), s.TextColor(s.Palette.TextMuted), s.Padding(12))
			default:
				a.playlistGrid(st.lists, func(m *ui.Menu, pl backend.SonglistSummary) {
					m.Item("取消收藏").OnClick(func() {
						a.unfavPlaylist(st, pl)
					})
				})
				if st.loadingMore {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(12)).Children(func() { ui.Spinner() })
				} else if st.hasMore {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						plainBtn("加载更多", func() { a.loadMoreFavLists(st) })
					})
				}
			}
		})
	})
}

// ===== 排行榜 =====

type toplistState struct {
	loaded      bool
	loading     bool
	loadingMore bool
	err         string
	info        backend.SonglistSummary
	songs       []player.Song
	total       int64
	hasMore     bool
	page        int
	list        songListState
	scroll      *ui.ScrollState
	// sticky 是页头→吸顶条的连续形变状态（见 stickybar.go），跨重建保留。
	sticky stickyMorph
}

func (a *App) toplistView(id int64) {
	if a.toplists == nil {
		a.toplists = map[int64]*toplistState{}
	}
	st := getOrCreatePage(a.toplists, &a.toplistRec, id, func() *toplistState { return &toplistState{} })
	a.ensureToplist(st, id)
	// 复用歌单版式的整页滚动骨架：列表首行不自己滚，滚动交给外层 ScrollView。
	st.list.source = pageSource("排行榜", st.info.Title)
	sc := scrollState(&st.scroll)
	st.list.pageScroll = sc

	root := a.pageEnter(ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)))
	root.Children(func() {
		// 右下角浮钮先建：点击落在本帧时，后面的列表才能在同一帧消费滚动请求。
		// atTop 只在布尔翻转时写信号，偏移逐帧变化不重挂按钮，也不触发整页重建。
		if st.err == "" && st.info.Title != "" && len(st.songs) > 0 {
			atTop := func() bool { return sc.Y() <= 1 }
			atTopSig := a.listAtTopSignal(&st.list.listActionsAtTop, atTop)
			a.trackListAtTop(atTopSig, atTop)
			ui.Dynamic(func() {
				a.songListActions(st.songs, atTopSig,
					func(idx int) { a.scrollSongListToRow(&st.list, idx) },
					func() { a.scrollSongListToTop(&st.list) })
			})
		}
		if st.err == "" && st.info.Title != "" {
			// 榜单页不要列表内搜索/排序：不传 dock，吸顶条右侧保持干净。
			a.stickyMorphLayer(&st.sticky, sc, st.info.Title, func() ui.Element {
				box := ui.Box().Style(s.Width(stickyCoverSize), s.Height(stickyCoverSize), s.NoShrink(true), s.Radius(14), s.Overflow(s.Clip), s.Background(s.Palette.SurfaceHover), s.Align(s.Center), s.Justify(s.Center))
				box.Children(func() {
					ui.Icon(Icons["note"]).Style(s.FontSize(fz(48)), s.TextColor(s.Palette.TextMuted), s.AlignSelf(s.Center))
					if st.info.Picurl != "" {
						a.coverImage(st.info.Picurl)
					}
				})
				return box
			}, "榜单封面")
		}
		sv := ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20, 24, 24, 24)).TrackScroll(sc)
		ui.Effect(func() {
			sv.Size().Get()
			ui.Current().Size().Get()
			if b := sv.Bounds(); b.H > 0 {
				st.list.pageRect = b
				st.list.viewport = b.H
				st.list.list.viewport = b.H
			}
		})
		var headEl ui.Element
		sv.Children(func() {
			if st.err != "" {
				ui.Text(st.err).Style(s.FontSize(fz(13)), s.TextColor(s.Palette.TextMuted))
				return
			}
			if st.info.Title == "" {
				ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(48)).Children(func() { ui.Spinner() })
				return
			}
			// 封面与标题画在 stickyMorphLayer 的固定覆盖层里，从页头原位连续
			// 形变进吸顶条；页头这里留同尺寸占位，meta/按钮随展开进度淡出。
			headEl = ui.Row().Style(s.Width(s.Fill), s.Gap(20), s.Align(s.Start)).Children(func() {
				stickyCoverSlot()
				ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(8)).Children(func() {
					stickyTitleSlot()
					metaCol := ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Style(a.stickyFade(&st.sticky))
					metaCol.Children(func() {
						meta := ""
						if st.info.Songnum > 0 {
							meta = strconv.FormatInt(st.info.Songnum, 10) + " 首"
						}
						if st.info.Listennum > 0 {
							if meta != "" {
								meta += " · "
							}
							meta += compactNumber(st.info.Listennum) + " 次播放"
						}
						if meta != "" {
							ui.Text(meta).Style(s.FontSize(fz(13)), s.TextColor(s.Palette.TextMuted))
						}
						ui.Row().Style(s.Gap(8), s.Margin(4, 0, 0, 0)).Children(func() {
							primaryBtn("播放全部", func() { a.playFrom(st.songs, 0, st.list.source) })
						})
					})
				})
			})

			// 没有列表内搜索/排序控件，沿用 16 高的普通间隔占位。
			stickyDockGap(false)

			// 虚拟化 ui.List（在 songList 内）：整页滚动、触底翻页。
			st.list.songs = st.songs
			st.list.loading = st.loading
			st.list.hasMore = st.hasMore
			st.list.page = st.page
			st.list.fetching = st.loadingMore
			a.songList(&st.list, func(page int) { a.loadToplistPage(st, id, page) }, func(i int) {
				a.playFrom(st.songs, i, st.list.source)
			})
		})
		if headEl.Valid() && st.err == "" && st.info.Title != "" {
			a.measureStickyHead(headEl, sv, sc, &st.sticky)
		}
	})
}

func (a *App) ensureToplist(st *toplistState, id int64) {
	if st.loaded || st.loading {
		return
	}
	st.loading = true
	st.err = ""
	go func() {
		var d backend.ToplistDetail
		var err error
		a.withAPILimit(func() { d, err = a.API.ToplistDetail(id, 1, 100) })
		a.update(func() {
			st.loading = false
			st.loaded = true
			st.list.loading = false
			st.list.fetching = false
			if err != nil {
				st.err = err.Error()
				return
			}
			st.info = d.Info
			st.songs = toPlayerSongs(d.Songs)
			st.total = d.Total
			st.hasMore = d.Hasmore
			st.page = 1
			st.list.songs = st.songs
			st.list.hasMore = st.hasMore
			st.list.page = st.page
		})
	}()
}

func (a *App) loadToplistPage(st *toplistState, id int64, page int) {
	if st.loadingMore || page <= st.page {
		return
	}
	st.loadingMore = true
	st.list.loading = true
	st.list.page = page
	go func() {
		var d backend.ToplistDetail
		var err error
		a.withAPILimit(func() { d, err = a.API.ToplistDetail(id, page, 100) })
		a.update(func() {
			st.loadingMore = false
			st.list.loading = false
			st.list.fetching = false
			if err != nil {
				return
			}
			st.page = page
			st.songs = append(st.songs, toPlayerSongs(d.Songs)...)
			st.hasMore = d.Hasmore
			st.list.songs = st.songs
			st.list.hasMore = st.hasMore
			st.list.page = st.page
		})
	}()
}

// toplistGrid 是榜单卡片的自适应网格，和歌单网格同一套 auto-fill 轨道，
// 只是卡片落地页换成榜单详情。列数与卡宽由引擎在布局期算，缩放窗口、队列
// 停靠栏开合都只触发重排，不需要应用重建视图。
func (a *App) toplistGrid(lists []backend.ToplistSummary) {
	ui.Box().Style(
		s.Width(s.Fill),
		s.Columns(s.RepeatAutoFill(s.Fr(1).Min(playlistCardMinW))),
		s.GapX(playlistGridGapX),
		s.GapY(playlistGridGapY),
	).Children(func() {
		for i := range lists {
			a.toplistCard(lists[i])
		}
	})
}

func (a *App) toplistCard(pl backend.ToplistSummary) {
	art := toplistArtFor(pl.Title)
	card := ui.Column().Style(s.NoShrink(true), s.Gap(7)).Label(pl.Title).Group()
	card.Children(func() {
		// 首页榜单封面统一是「渐变 + 图标」虚位封面，不再铺代理图：
		// 榜单色只负责身份，同一分类里靠 EXACT 表保证不撞脸。
		box := ui.Box().Style(s.Width(s.Fill), s.AspectRatio(1), s.Overflow(s.Clip), s.Radius(10), ui.GradientFill(toplistArtGradient(art.color)))
		box.Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(art.icon).Style(s.FontSize(fz(34)), s.TextColor(s.Hex("#ffffff")), s.AlignSelf(s.Center))
			})
			badge := ui.Box().Style(s.Position(s.Absolute), s.Top(8), s.Left(8), s.Padding(2, 7), s.Radius(999), s.Background(s.RGBA(0, 0, 0, 0.58)), s.Align(s.Center), s.Justify(s.Center))
			badge.Children(func() { ui.Text("榜").Style(s.FontSize(fz(10)), s.TextColor(s.Hex("#fff")), s.FontWeight(700)) })
			play := ui.Box().Style(s.Position(s.Absolute), s.Bottom(8), s.Right(8), s.Radius(17), s.Background(s.RGBA(0, 0, 0, 0.55)), s.Align(s.Center), s.Justify(s.Center)).Style(s.Width(34), s.Height(34))

			// The card is a Group: the play button fades in while the pointer is
			// anywhere on it, as CSS's .card:hover .play.
			play.Style(s.Opacity(0), s.GroupHover(s.Opacity(1)), ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut}}))
			play.Children(func() {
				ui.Icon(Icons["play"]).Style(s.FontSize(fz(16)), s.TextColor(s.Hex("#fff")), s.AlignSelf(s.Center))
			})
			play.OnClick(func() {
				a.Router.Push("/toplist/" + strconv.FormatInt(pl.ID, 10))
			})
		})
		// 标题按内容自适应一/两行，更新提示紧跟其后：旧版标题盒固定 35 高
		// （按两行预留），单行标题下面会空出半行多，看起来像标题和更新时间
		// 断开；同一行卡片不靠留空洞对齐，各自按真实行数占位。
		ui.Text(pl.Title).Style(s.Width(s.Fill), s.FontSize(fz(12.5)), s.MaxLines(2), s.Ellipsis("…"), s.LineHeight(1.35))
		meta := pl.UpdateTips
		if meta == "" {
			if pl.UpdateType == 0 {
				meta = "每周更新"
			} else {
				meta = "每日更新"
			}
		}
		ui.Text(meta).Style(s.Width(s.Fill), s.FontSize(fz(11)), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
	})
	card.OnClick(func() {
		a.Router.Push("/toplist/" + strconv.FormatInt(pl.ID, 10))
	})
}

func compactNumber(n int64) string {
	switch {
	case n >= 100000000:
		return strconv.FormatFloat(float64(n)/100000000, 'f', 1, 64) + "亿"
	case n >= 10000:
		return strconv.FormatFloat(float64(n)/10000, 'f', 1, 64) + "万"
	default:
		return strconv.FormatInt(n, 10)
	}
}
