package appui

import (
	"github.com/Team-Quaver/quaver-astra/internal/backend"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ===== 收藏的歌单 =====

// favListsState 是「我收藏的歌单」页的状态。
//
// 与「我创建的歌单」分开：前者是别人建的、只读；后者能编辑。这里
// 跟进 Quaver Astra 本体的分栏逻辑：网格展示 + 悬停播放 + 点开进详情。
type favListsState struct {
	loaded      bool
	loading     bool
	loadingMore bool
	err         string
	lists       []backend.SonglistSummary
	total       int64
	hasMore     bool
	page        int
}

func (a *App) favListsView() {
	a.initSignals()
	st := &a.favLists
	a.ensureFavLists(st)

	a.pageEnter(ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20, 24, 28, 24), s.Gap(18))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text("收藏的歌单").Style(s.FontSize(fz(24)), s.FontWeight(800))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if st.total > 0 {
				ui.Textf("%d 个", st.total).Style(s.FontSize(fz(13)), s.TextColor(s.Palette.TextMuted))
			}
			ui.Spacer()
			plainBtn("刷新", func() {
				st.loaded, st.loading, st.page = false, false, 0
				st.lists = nil
			})
		})

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !a.PL.LoggedIn() {
			ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(48)).Children(func() {
				ui.Text("登录后查看你收藏的歌单").Style(s.FontSize(fz(13)), s.TextColor(s.Palette.TextMuted))
				plainBtn("去登录", func() { a.Router.Push("/login") })
			})
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.err != "" {
			ui.Text(st.err).Style(s.FontSize(fz(13)), s.TextColor(s.Palette.TextMuted))
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(st.lists) == 0 {
			if st.loading {
				ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(48)).Children(func() { ui.Spinner() })
			} else {
				ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(48)).Children(func() {
					ui.Icon(Icons["star"]).Style(s.FontSize(fz(40)), s.TextColor(s.Palette.TextMuted), s.AlignSelf(s.Center))
					ui.Text("还没有收藏任何歌单").Style(s.FontSize(fz(13)), s.TextColor(s.Palette.TextMuted))
				})
			}
			return
		}

		a.playlistGrid(st.lists, func(m *ui.Menu, pl backend.SonglistSummary) {
			m.Item("取消收藏").OnClick(func() {
				a.unfavPlaylist(st, pl)
			})
		})

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.loadingMore {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(14)).Children(func() { ui.Spinner() })
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.hasMore {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(10, 0, 2, 0)).Children(func() {
				plainBtn("加载更多", func() { a.loadMoreFavLists(st) })
			})
		}
	})
}

func (a *App) ensureFavLists(st *favListsState) {
	if st.loaded || st.loading || !a.PL.LoggedIn() {
		return
	}
	st.loading = true
	go func() {
		var res backend.FavSonglists
		var err error
		a.withAPILimit(func() { res, err = a.API.FavSonglists(1, 30) })
		a.update(func() {
			st.loading = false
			st.loaded = true
			st.page = 1
			if err != nil {
				st.err = err.Error()
				return
			}
			st.lists = res.Playlists
			st.total = res.Total
			st.hasMore = res.Hasmore
		})
	}()
}

func (a *App) loadMoreFavLists(st *favListsState) {
	if st.loadingMore || !st.hasMore {
		return
	}
	st.loadingMore = true
	page := st.page + 1
	go func() {
		var res backend.FavSonglists
		var err error
		a.withAPILimit(func() { res, err = a.API.FavSonglists(page, 30) })
		a.update(func() {
			st.loadingMore = false
			if err != nil {
				return
			}
			st.page = page
			st.lists = append(st.lists, res.Playlists...)
			if res.Total > 0 {
				st.total = res.Total
			}
			st.hasMore = res.Hasmore
		})
	}()
}

// unfavPlaylist 取消收藏歌单：乐观移除，后端失败时回退。
func (a *App) unfavPlaylist(st *favListsState, pl backend.SonglistSummary) {
	// 乐观移除
	for i, l := range st.lists {
		if l.ID == pl.ID {
			st.lists = append(st.lists[:i], st.lists[i+1:]...)
			break
		}
	}
	if st.total > 0 {
		st.total--
	}
	go func() {
		var err error
		a.withAPILimit(func() { err = a.API.SonglistFav(pl.ID, false) })
		a.update(func() {
			if err != nil {
				// 失败：整页重载拿回正确状态
				st.loaded = false
				st.lists = nil
				a.pendingToast = "取消收藏失败：" + err.Error()
			} else {
				// 同步已缓存的歌单详情页收藏态
				if ps, ok := a.playlist[pl.ID]; ok {
					ps.faved = false
				}
				a.pendingToast = "已取消收藏"
			}
		})
	}()
}
