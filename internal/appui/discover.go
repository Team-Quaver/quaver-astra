package appui

import (
	"strconv"
	"strings"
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
	info        backend.ToplistInfo
	songs       []player.Song
	total       int64
	hasMore     bool
	page        int
	list        songListState
	scroll      *ui.ScrollState
	// period 是当前查看的期次（"" = 最新一期）；gen 是请求代号，切换期次时
	// 自增，在途的旧期次请求回来后对不上 gen 一律丢弃，不能盖掉新期次数据。
	period     string
	periodSel  *ui.Signal[string]
	periods    []topPeriodOption
	periodVals []string
	gen        int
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
		showPeriodDock := st.err == "" && st.info.Title != "" && toplistHistorySupported(st.info) && len(st.periodVals) > 1
		if st.err == "" && st.info.Title != "" {
			// 榜单页不要列表内搜索/排序：dock 槽位只放期次回溯下拉（不可回溯则不传）。
			// 它与歌单搜索/排序共用 stickyDockHost 的形变插值，吸顶时收进吸顶条右侧。
			var dockFn func()
			if showPeriodDock {
				dockFn = func() {
					a.stickyDockHost(&st.sticky, sc, "榜单期次回溯", func() {
						if st.periodSel == nil {
							st.periodSel = ui.NewSignal(st.period)
						}
						open := a.selectOpen("topPeriod:" + strconv.FormatInt(id, 10))
						a.watchSelectClose(open)
						sel := ui.SelectOpenNamed(st.periodSel, open, st.periodVals, toplistPeriodLabeler(st.periods)).Style(s.Width(s.Fill), s.Height(songDockCtrlHeight))
						sel.Label("选择榜单期次")
						sel.OnChange(func() { a.switchToplistPeriod(st, id, st.periodSel.Get()) })
					}, topPeriodDockW)
				}
			}
			a.stickyMorphLayer(&st.sticky, sc, st.info.Title, func() ui.Element {
				box := ui.Box().Style(s.Width(stickyCoverSize), s.Height(stickyCoverSize), s.NoShrink(true), s.Radius(14), s.Overflow(s.Clip), s.Background(s.Palette.SurfaceHover), s.Align(s.Center), s.Justify(s.Center))
				box.Children(func() {
					ui.Icon(Icons["note"]).Style(s.FontSize(fz(48)), s.TextColor(s.Palette.TextMuted), s.AlignSelf(s.Center))
					if st.info.Picurl != "" {
						a.coverImage(st.info.Picurl)
					}
				})
				return box
			}, "榜单封面", stickyAvatarOpts{}, dockFn)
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
				// 上游对部分不存在的期次会直接拒签报错：给出「重试 / 回到最新一期」，
				// 不让用户卡死在没有出口的错误页。
				ui.Row().Style(s.Gap(10), s.Margin(8, 0, 0, 0)).Children(func() {
					plainBtn("重试", func() { a.reloadToplist(st, id) })
					if st.period != "" {
						linkButton("回到最新一期", func() { a.switchToplistPeriod(st, id, "") })
					}
				})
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
						ui.Row().Style(s.Gap(8), s.Margin(4, 0, 0, 0), s.Align(s.Center)).Children(func() {
							primaryBtn("播放全部", func() { a.playFrom(st.songs, 0, st.list.source) })
						})
					})
				})
			})

			// 可回溯榜有期次 dock：留与控件行同高的 36 高占位（控件画在吸顶覆盖层
			// 里随 p 插值）；不可回溯榜不显示 dock，沿用 16 高的普通间隔。
			stickyDockGap(showPeriodDock)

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

func applyToplistFirstPage(st *toplistState, d backend.ToplistDetail) {
	st.info = d.Info
	st.songs = toPlayerSongs(d.Songs)
	st.total = d.Total
	st.hasMore = d.Hasmore
	st.page = 1
	st.list.songs = st.songs
	st.list.hasMore = st.hasMore
	st.list.page = st.page
	setToplistPeriodOptions(st, d.Info)
}

// setToplistPeriodOptions 在第一页回填后按当期 info 重算近三个月可选期次。
// 只在后台回填/切换落地时改普通字段，绝不在视图体里重算或写信号。
func setToplistPeriodOptions(st *toplistState, info backend.ToplistInfo) {
	opts := recentToplistPeriods(info, time.Now())
	st.periods = opts
	vals := make([]string, len(opts))
	for i, o := range opts {
		vals[i] = o.Value
	}
	st.periodVals = vals
}

func (a *App) fetchToplistFirstPage(st *toplistState, id int64, period string, gen int) {
	go func() {
		var d backend.ToplistDetail
		var err error
		a.withAPILimit(func() { d, err = a.API.ToplistDetail(id, 1, 100, period) })
		a.update(func() {
			// 切过期次后旧请求才回来：代号不一致直接丢弃，不把旧期次盖到新列表上。
			if gen != st.gen {
				return
			}
			st.loading = false
			st.loaded = true
			st.list.loading = false
			st.list.fetching = false
			if err != nil {
				st.err = err.Error()
				return
			}
			st.err = ""
			applyToplistFirstPage(st, d)
		})
	}()
}

func (a *App) ensureToplist(st *toplistState, id int64) {
	if st.loaded || st.loading {
		return
	}
	st.loading = true
	st.err = ""
	gen, period := st.gen, st.period
	a.fetchToplistFirstPage(st, id, period, gen)
}

// reloadToplist 错误页「重试」：不带期次变化重拉当前期次第一页。
func (a *App) reloadToplist(st *toplistState, id int64) {
	st.gen++
	st.loading = true
	st.loaded = false
	st.err = ""
	st.list.loading = true
	a.fetchToplistFirstPage(st, id, st.period, st.gen)
	a.invalidate()
}

// switchToplistPeriod 切换期次（Select 的事件回调里调用）：复位分页、列表
// 与整页滚动位置，并带新 period 重拉第一页；旧在途请求由 gen 作废。
func (a *App) switchToplistPeriod(st *toplistState, id int64, period string) {
	if st.period == period {
		return
	}
	st.period = period
	st.gen++
	st.loaded, st.loading, st.loadingMore = false, true, false
	st.err = ""
	st.songs = nil
	st.total, st.hasMore, st.page = 0, false, 1
	st.list.songs = nil
	st.list.loading = true
	st.list.hasMore = false
	st.list.page = 1
	st.list.fetching = false
	st.list.scrollAnim = listScrollAnim{}
	if st.scroll != nil {
		st.scroll.ScrollTo(0, 0)
	}
	// 先清空期次列表，加载中不残留上一期的选项；回填后按新 info 重建。
	st.periods = []topPeriodOption{{Value: "", Label: "最新一期"}}
	st.periodVals = []string{""}
	if st.periodSel != nil && st.periodSel.Peek() != period {
		st.periodSel.Set(period)
	}
	a.fetchToplistFirstPage(st, id, period, st.gen)
	a.invalidate()
}

func (a *App) loadToplistPage(st *toplistState, id int64, page int) {
	if st.loadingMore || page <= st.page {
		return
	}
	st.loadingMore = true
	st.list.loading = true
	st.list.page = page
	gen, period := st.gen, st.period
	go func() {
		var d backend.ToplistDetail
		var err error
		a.withAPILimit(func() { d, err = a.API.ToplistDetail(id, page, 100, period) })
		a.update(func() {
			if gen != st.gen {
				return
			}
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

// isHiddenToplistTitle 按 trim 后的精确标题过滤空壳/失效榜单（不改子模块，保持零漂移）。
// 真实探针实测：畅销实体榜（id=134）info.songnum=20，但第 1、2 页 songs 均为空
// 且 compat.go 算出 hasmore=true；中国原创榜（id=138）详情 CGI 直接报 code=10007。
// 过滤条件只写在这一个地方，首页分组在渲染入口统一过一遍。
func isHiddenToplistTitle(title string) bool {
	switch strings.TrimSpace(title) {
	case "畅销实体榜", "中国原创榜":
		return true
	}
	return false
}

// filterHiddenToplists 过滤掉隐藏榜单；某分类因此一个榜都不剩时整组去掉，
// 免得留下一个点进去全是空白的分类标签。没有命中过滤时原样返回，零分配。
func filterHiddenToplists(groups []backend.ToplistGroup) []backend.ToplistGroup {
	hit := false
	for _, g := range groups {
		for _, pl := range g.Toplists {
			if isHiddenToplistTitle(pl.Title) {
				hit = true
				break
			}
		}
		if hit {
			break
		}
	}
	if !hit {
		return groups
	}
	out := make([]backend.ToplistGroup, 0, len(groups))
	for _, g := range groups {
		kept := make([]backend.ToplistSummary, 0, len(g.Toplists))
		for _, pl := range g.Toplists {
			if !isHiddenToplistTitle(pl.Title) {
				kept = append(kept, pl)
			}
		}
		if len(kept) == 0 {
			continue
		}
		g.Toplists = kept
		out = append(out, g)
	}
	return out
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
