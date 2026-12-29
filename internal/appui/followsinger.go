package appui

import (
	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 关注的歌手页（/singers）：版式对齐歌单页 favListsView。
//
// 后端 /user/followed-singers 只给 singers 与 hasmore（没有 total），
// 所以标题计数是「当前已加载到的条数」，分页终点也只能看 hasmore。

// followedSingersPageSize 与后端默认单页条数一致（后端上限 100）。
const followedSingersPageSize = 20

type followSingersState struct {
	loaded      bool
	loading     bool
	loadingMore bool
	err         string
	singers     []backend.FollowedSinger
	hasMore     bool
	page        int
}

func (a *App) followSingersView() {
	a.initSignals()
	st := &a.followSingers
	if a.PL.LoggedIn() {
		a.ensureFollowSingers(st)
		a.ensureFollowCache()
	}

	a.pageEnter(ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20, 24, 28, 24), style.Gap(18))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
			ui.Text("关注的歌手").Style(style.FontSize(fz(24)), style.FontWeight(800))
			if st.loaded {
				ui.Textf("%d 位", len(st.singers)).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted))
			}
			ui.Spacer()
			plainBtn("刷新", func() {
				st.loaded, st.loading, st.loadingMore, st.page = false, false, false, 0
				st.hasMore = false
				st.singers = nil
				st.err = ""
				// 手动刷新同时放开全量关注态缓存的重试（自动失败退避见 failed 字段注释）。
				a.followCache.loaded = false
				a.followCache.failed = false
				a.invalidate()
			})
		})

		if !a.PL.LoggedIn() {
			ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(10), style.Padding(48)).Children(func() {
				ui.Text("登录后查看你关注的歌手").Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted))
				plainBtn("去登录", func() { a.Router.Push("/login") })
			})
			return
		}
		if st.err != "" {
			ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(10), style.Padding(48)).Children(func() {
				ui.Text(st.err).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted))
				plainBtn("重试", func() {
					st.loaded, st.loading, st.loadingMore = false, false, false
					st.err = ""
					a.invalidate()
				})
			})
			return
		}
		if len(st.singers) == 0 {
			if st.loading {
				ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(48)).Children(func() { ui.Spinner() })
			} else {
				ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(8), style.Padding(48)).Children(func() {
					ui.Icon(Icons["user"]).Style(style.FontSize(fz(40)), style.TextColor(style.Palette.TextMuted), style.AlignSelf(style.Center))
					ui.Text("还没有关注任何歌手").Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted))
				})
			}
			return
		}

		a.followSingerGrid(st.singers)

		if st.loadingMore {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(14)).Children(func() { ui.Spinner() })
			return
		}
		if st.hasMore {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(10, 0, 2, 0)).Children(func() {
				plainBtn("加载更多", func() { a.loadMoreFollowSingers(st) })
			})
		}
	})
}

func (a *App) ensureFollowSingers(st *followSingersState) {
	if st.loaded || st.loading || !a.PL.LoggedIn() || a.API == nil {
		return
	}
	st.loading = true
	go func() {
		var res backend.FollowedSingers
		var err error
		a.withAPILimit(func() { res, err = a.API.FollowedSingers(1, followedSingersPageSize) })
		a.update(func() {
			st.loading = false
			st.loaded = true
			st.page = 1
			if err != nil {
				st.err = err.Error()
				return
			}
			st.err = ""
			st.singers = res.Singers
			st.hasMore = res.Hasmore
			a.mergeFollowedMids(res.Singers)
		})
	}()
}

func (a *App) loadMoreFollowSingers(st *followSingersState) {
	if st.loadingMore || !st.hasMore || !a.PL.LoggedIn() || a.API == nil {
		return
	}
	st.loadingMore = true
	page := st.page + 1
	go func() {
		var res backend.FollowedSingers
		var err error
		a.withAPILimit(func() { res, err = a.API.FollowedSingers(page, followedSingersPageSize) })
		a.update(func() {
			st.loadingMore = false
			if err != nil {
				// 加载更多失败不清掉已展示的歌手，只给回执让用户可以重试。
				a.pendingToast = "加载更多失败：" + err.Error()
				return
			}
			st.page = page
			// 中途取消关注会让服务端后续页整体前移一位，按 mid 去重防止同名卡片重复出现。
			seen := make(map[string]bool, len(st.singers))
			for _, g := range st.singers {
				seen[g.Mid] = true
			}
			for _, g := range res.Singers {
				if g.Mid != "" && seen[g.Mid] {
					continue
				}
				seen[g.Mid] = true
				st.singers = append(st.singers, g)
			}
			st.hasMore = res.Hasmore
			a.mergeFollowedMids(res.Singers)
		})
	}()
}

func (a *App) followSingerGrid(singers []backend.FollowedSinger) {
	responsiveGrid(playlistCardMinW, playlistGridGapX, playlistGridGapY, func() {
		for i := range singers {
			a.followSingerCard(singers[i])
		}
	})
}

// mergeFollowedMids 列表接口返回的条目本来就来自「我关注的歌手」，可以顺手并进
// 关注态缓存，让卡片在全量缓存拉完前就先显示 −；本机刚操作过的 mid（touched）
// 不被这次分页快照覆盖，防止在途的旧页响应把刚取消的歌手重新点亮。
func (a *App) mergeFollowedMids(list []backend.FollowedSinger) {
	if len(list) == 0 {
		return
	}
	c := &a.followCache
	if c.mids == nil {
		c.mids = map[string]bool{}
	}
	for _, sg := range list {
		if sg.Mid == "" {
			continue
		}
		if c.touched != nil && c.touched[sg.Mid] {
			continue
		}
		c.mids[sg.Mid] = true
	}
}

// followSingerCard 歌手卡：卡宽/列距/行距与 playlistCard 同一套网格轨道，
// 封面换成 1:1 正圆头像，不加歌单卡那种悬停播放按钮（歌手不是歌单）。
func (a *App) followSingerCard(sg backend.FollowedSinger) {
	// 卡片本身不再是 Group：悬停名字行/卡片空白不应亮起关注按钮。
	card := ui.Column().Style(style.NoShrink(true), style.Gap(5)).Label(sg.Name)
	card.Children(func() {
		// 组要包住按钮行，按钮的 GroupHover 才跟随得到；但 HitTest 只放行顶部正圆，
		// 所以只有圆头像本身是触发区。按钮行空白不命中组，指针落回 card（点空白照常进歌手页）。
		wrap := ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Group().HitTest(avatarCircleHitTest)
		wrap.Children(func() {
			// 卡宽由 auto-fill 轨道在布局期决定，写死数值半径会随轨道变宽变成椭圆；
			// Radius(999) 在 1:1 方盒上恒被夹到 宽/2，与 avatarImage 同一口径。
			box := ui.Box().Style(style.Width(style.Fill), style.AspectRatio(1), style.Overflow(style.Clip), style.Radius(999), style.Background(style.Palette.SurfaceHover))
			box.Children(func() {
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Icon(Icons["user"]).Style(style.FontSize(fz(34)), style.TextColor(style.Palette.TextMuted), style.AlignSelf(style.Center))
				})
				if u := singerPicURL(sg.Mid, sg.Pic); u != "" {
					a.coverImage(u)
				}
			})
			// 头像正下方居中放固定高度按钮行：行高预留，悬停只改按钮 Opacity 不重排。
			btnRow := ui.Row().Style(style.Width(style.Fill), style.Height(singerFollowRowHeight), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center))
			btnRow.Children(func() {
				if a.PL.LoggedIn() {
					a.singerFollowButton(sg, singerFollowBtnSize)
				}
			})
		})
		// 名字区固定高度 + 单行省略：长名字不会把同排后续行或卡片撑歪。
		ui.Box().Style(style.Width(style.Fill), style.Height(fz(18))).Children(func() {
			ui.Text(sg.Name).Style(style.FontSize(fz(12.5)), style.SingleLine(true), style.Ellipsis("…"))
		})
	})
	card.OnClick(func() {
		a.Router.Push(singerJumpRoute(player.Singer{Mid: sg.Mid, Name: sg.Name}))
	})
}
