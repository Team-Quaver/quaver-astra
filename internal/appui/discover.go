package appui

import (
	"strconv"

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

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(created) == 0 {
				ui.Text("还没有创建歌单").Style(s.FontSize(fz(12.5)), s.TextColor(s.Palette.TextMuted), s.Padding(12))
				return
			}
			lists := make([]backend.SonglistSummary, 0, len(created))
			for _, pl := range created {
				lists = append(lists, backend.SonglistSummary{ID: pl.ID, DirID: pl.DirID, Title: pl.Title, Picurl: pl.Cover})
			}
			a.playlistGrid(lists)
		})

		st := &a.favLists
		ui.Divider()
		ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
			sectionHeader("我收藏的歌单", func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if st.total > 0 {
					ui.Textf("%d 个", st.total).Style(s.FontSize(fz(11.5)), s.TextColor(s.Palette.TextMuted))
				}
				linkButton("刷新", func() {
					st.loaded, st.loading, st.page = false, false, 0
					st.lists = nil
				})
			})
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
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
}

func (a *App) toplistView(id int64) {
	if a.toplists == nil {
		a.toplists = map[int64]*toplistState{}
	}
	st := getOrCreatePage(a.toplists, &a.toplistRec, id, func() *toplistState { return &toplistState{} })
	a.ensureToplist(st, id)

	a.pageEnter(ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20, 24, 28, 24), s.Gap(16)).TrackScroll(scrollState(&st.scroll))).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.err != "" {
			ui.Text(st.err).Style(s.FontSize(fz(13)), s.TextColor(s.Palette.TextMuted))
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.info.Title == "" {
			ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(48)).Children(func() { ui.Spinner() })
			return
		}
		art := a.Covers.Get(st.info.Picurl, a.invalidate)
		ui.Row().Style(s.Width(s.Fill), s.Gap(20), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if art != nil {
				ui.Image(art).Fit(ui.Cover).Style(s.Width(168), s.Height(168)).Style(s.Radius(14))
			} else {
				ui.Box().Style(s.Width(168), s.Height(168)).Style(s.Radius(14), s.Background(s.Palette.SurfaceHover), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Icon(Icons["note"]).Style(s.FontSize(fz(48)), s.TextColor(s.Palette.TextMuted), s.AlignSelf(s.Center))
				})
			}
			ui.Column().Style(s.Grow(1), s.Gap(8)).Children(func() {
				ui.Text("排行榜").Style(s.FontSize(fz(10.5)), s.FontWeight(700), s.TextColor(s.Palette.Accent))
				ui.Text(st.info.Title).Style(s.FontSize(fz(26)), s.FontWeight(800), s.MaxLines(2), s.Ellipsis("…"))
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
					ui.Text(meta).Style(s.FontSize(fz(12.5)), s.TextColor(s.Palette.TextMuted))
				}
				ui.Row().Style(s.Gap(8), s.Margin(4, 0, 0, 0)).Children(func() {
					primaryBtn("播放全部", func() { a.playListNow(st.songs, 0) })
				})
			})
		})

		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			st.list.songs = st.songs
			a.songList(&st.list, func(page int) { a.loadToplistPage(st, id, page) }, func(i int) {
				a.playListNow(st.songs, i)
			})
		})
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
		})
	}()
}

func (a *App) loadToplistPage(st *toplistState, id int64, page int) {
	if st.loadingMore || page <= st.page {
		return
	}
	st.loadingMore = true
	go func() {
		var d backend.ToplistDetail
		var err error
		a.withAPILimit(func() { d, err = a.API.ToplistDetail(id, page, 100) })
		a.update(func() {
			st.loadingMore = false
			st.list.fetching = false
			if err != nil {
				return
			}
			st.page = page
			st.songs = append(st.songs, toPlayerSongs(d.Songs)...)
			st.hasMore = d.Hasmore
			st.list.songs = st.songs
		})
	}()
}

// toplistGrid 与歌单网格同宽同节奏，只是落地页换成榜单详情。
func (a *App) toplistGrid(lists []backend.ToplistSummary) {
	a.toplistGridWidth(a.contentWidth(24), lists)
}

// toplistGridWidth 按页面内容区宽度排榜单卡片，和歌单网格共用卡宽算法。
func (a *App) toplistGridWidth(width float32, lists []backend.ToplistSummary) {
	cardWidth := playlistGridCardWidth(width)
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.GapX(playlistGridGapX), s.GapY(24), s.Align(s.Start)).Children(func() {
		for i := range lists {
			a.toplistCard(cardWidth, lists[i])
		}
	})
}

func (a *App) toplistCard(width float32, pl backend.ToplistSummary) {
	art := a.Covers.Get(pl.Picurl, a.invalidate)
	card := ui.Column().Style(s.Width(width), s.NoShrink(true), s.Gap(7)).Label(pl.Title)
	card.Children(func() {
		// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
		box := ui.Box().Style(s.Width(s.Fill), s.AspectRatio(1), s.Overflow(s.Clip), s.Radius(10), s.Background(s.Palette.SurfaceHover), hoverFade)
		box.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if art != nil {
				ui.Image(art).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
			} else {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Icon(Icons["note"]).Style(s.FontSize(fz(34)), s.TextColor(s.Palette.TextMuted), s.AlignSelf(s.Center))
				})
			}
			badge := ui.Box().Style(s.Position(s.Absolute), s.Top(8), s.Left(8), s.Padding(2, 7), s.Radius(999), s.Background(s.RGBA(0, 0, 0, 0.58)), s.Align(s.Center), s.Justify(s.Center))
			badge.Children(func() { ui.Text("榜").Style(s.FontSize(fz(10)), s.TextColor(s.Hex("#fff")), s.FontWeight(700)) })
			play := ui.Box().Style(s.Position(s.Absolute), s.Bottom(8), s.Right(8), s.Radius(17), s.Background(s.RGBA(0, 0, 0, 0.55)), s.Align(s.Center), s.Justify(s.Center)).Style(s.Width(34), s.Height(34))

			vis := float32(0)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if false {
				vis = 1
			}
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui
			play.Style(ui.LiveOpacity(vis))
			play.Children(func() {
				ui.Icon(Icons["play"]).Style(s.FontSize(fz(16)), s.TextColor(s.Hex("#fff")), s.AlignSelf(s.Center))
			})
			play.OnClick(func() {
				a.Router.Push("/toplist/" + strconv.FormatInt(pl.ID, 10))
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(fz(35))).Children(func() {
			ui.Text(pl.Title).Style(s.FontSize(fz(12.5)), s.MaxLines(2), s.Ellipsis("…"), s.LineHeight(1.35))
		})
		meta := pl.UpdateTips
		if meta == "" {
			if pl.UpdateType == 0 {
				meta = "每周更新"
			} else {
				meta = "每日更新"
			}
		}
		ui.Box().Style(s.Width(s.Fill), s.Height(fz(16))).Children(func() {
			ui.Text(meta).Style(s.FontSize(fz(11)), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
		})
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
