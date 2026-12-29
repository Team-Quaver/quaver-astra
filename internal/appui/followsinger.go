package appui

import (
	"fmt"
	"sync"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 关注的歌手页（/singers）：版式对齐歌单页 favListsView。
//
// 后端 /user/followed-singers 只给 singers 与 hasmore（没有 total），分页终点看 hasmore。
// 标题旁的总数不能用「已加载条数」冒充（用户反馈：实际关注了上百位却只显示 20 位），
// 改由已拉全量的 followCache 提供；列表翻页在滚动接近底部时自动进行。

// followedSingersPageSize 与后端默认单页条数一致（后端上限 100）。
const followedSingersPageSize = 20

// followSingersLoadMargin 距底部多少像素内提前翻下一页。
const followSingersLoadMargin = 240

type followSingersState struct {
	loaded      bool
	loading     bool
	loadingMore bool
	err         string
	hasMore     bool
	page        int
	singers     []backend.FollowedSinger
	// moreFailed / moreErr 是加载更多失败闩与回执：失败后必须停住自动翻页，
	// 否则 spinner 收起、MaxY 变化会让近底谓词再次成立，断网/401 时变成无上限请求流。
	moreFailed bool
	moreErr    string
	// gen 作废手动刷新/整页重载前发出的在途响应，防止旧页盖到新列表上。
	gen int
	// scroll 跨整页重建保留滚动偏移（TrackScroll）：追加页或关注/取关重建不回顶。
	scroll *ui.ScrollState
	// moreSig 是 loadingMore 的信号镜像：Watch 在视图构建中触发 loadMore 时不能靠
	// 整页 invalidate 点亮 spinner，ui.Show 订阅它即时换尾部加载态。
	moreSig *ui.Signal[bool]
	// hoverArcMid 当前悬停头像圆的是哪张歌手（普通字段，OnHover 里写）。
	// 未悬停时圆弧透明，HitTest 用它直接拒绝弧点击，防止点头像底边被误关注。
	hoverArcMid string
}

func (st *followSingersState) moreSignal() *ui.Signal[bool] {
	followSingersLoadMu.Lock()
	defer followSingersLoadMu.Unlock()
	if st.moreSig == nil {
		st.moreSig = ui.NewSignal(false)
	}
	return st.moreSig
}

// followSingersTotalLabel 返回标题旁的真实关注总数文案。
// 全量缓存未拉齐（仍在翻页或拉取失败）时返回 false 隐藏计数，绝不把已加载条数冒充总数。
func (a *App) followSingersTotalLabel() (string, bool) {
	c := &a.followCache
	if !c.loaded {
		return "", false
	}
	if c.capped {
		return fmt.Sprintf("%d+ 位", singerFollowCacheMaxPages*singerFollowCachePageSize), true
	}
	// 只数 true：部分测试夹具会在 map 里显式放 false，正常路径取消关注走 delete。
	n := 0
	for _, on := range c.mids {
		if on {
			n++
		}
	}
	return fmt.Sprintf("%d 位", n), true
}

func (a *App) followSingersView() {
	a.initSignals()
	st := &a.followSingers
	moreSig := st.moreSignal()
	if a.PL.LoggedIn() {
		a.ensureFollowSingers(st)
		a.ensureFollowCache()
	}

	var svEl, gridEl ui.Element
	svEl = ui.ScrollView().TrackScroll(scrollState(&st.scroll)).Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20, 24, 28, 24), style.Gap(18))
	a.pageEnter(svEl).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
			ui.Text("关注的歌手").Style(style.FontSize(fz(24)), style.FontWeight(800))
			if label, ok := a.followSingersTotalLabel(); ok {
				ui.Text(label).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted))
			}
			ui.Spacer()
			plainBtn("刷新", func() { a.refreshFollowSingers(st) })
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
					st.gen++
					st.loaded, st.loading, st.loadingMore, st.page = false, false, false, 0
					st.hasMore, st.moreFailed, st.moreErr = false, false, ""
					st.err = ""
					moreSig.Set(false)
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

		gridEl = a.followSingerGrid(st.singers)

		// 正常路径不再有「加载更多」按钮：滚动近底自动翻页，尾部只给 spinner / 失败重试。
		ui.Show(moreSig, func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(14)).Children(func() { ui.Spinner() })
		})
		if st.moreFailed {
			ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(8), style.Padding(12)).Children(func() {
				msg := "加载更多失败"
				if st.moreErr != "" {
					msg += "：" + st.moreErr
				}
				ui.Text(msg).Style(style.FontSize(fz(12)), style.TextColor(style.Palette.TextMuted))
				plainBtn("重试加载更多", func() {
					st.moreFailed = false
					st.moreErr = ""
					a.loadMoreFollowSingers(st)
					a.invalidate()
				})
			})
		}
	})

	// 接近尾部自动翻下一页（范式同 comments 的 Watch，但几何在 AfterFrame 取本帧布局结果）：
	// ScrollState.MaxY 在 afterPresent 的 tracks.sync 才回写，Watch 直接读 MaxY 会拿到 spinner
	// 阶段的旧值 0，把超出一屏的第一页误判成「不足一屏」提前拉第 2 页；且后台回填改普通字段
	// 若与旧 spinner 树的 AfterFrame 几何拼在一起也会误判。
	// 这里用网格自身（gridEl 仅本棵树真建了网格才非零）与视口的实时 LayoutBounds 算「离底还差多少」，
	// 写进 nearSig 后由 Watch 触发 loadMore（apply 里写 moreSig 合法，故用 Watch 而非 Effect）。
	// moreSig 进谓词：请求开始/结束让谓词 true→false→true 翻转，「内容不足一屏」时持续填满直至无更多。
	nearSig := ui.NewSignal(false)
	ui.AfterFrame(func() {
		if !gridEl.Valid() {
			nearSig.Set(false)
			return
		}
		svR, gridR := svEl.LayoutBounds(), gridEl.LayoutBounds()
		if svR.H <= 0 || gridR.H <= 0 {
			nearSig.Set(false)
			return
		}
		// 网格底距视口底的剩余距离 + 底部 padding(28)：正好等于距 maxY 还差多少像素可滚。
		remaining := (gridR.Y + gridR.H) - (svR.Y + svR.H) + 28
		nearSig.Set(remaining <= followSingersLoadMargin)
	})
	ui.Watch(func() bool {
		near := nearSig.Get()
		more := moreSig.Get()
		return near && a.PL.LoggedIn() && st.loaded && !st.loading && st.err == "" && st.hasMore &&
			!st.loadingMore && !more && !st.moreFailed
	}, func(near, _ bool) {
		if near {
			a.loadMoreFollowSingers(st)
		}
	})
}

// refreshFollowSingers 手动刷新：作废在途分页、清回第一页未加载态，并且只有这里故意回顶。
func (a *App) refreshFollowSingers(st *followSingersState) {
	st.gen++
	st.loaded, st.loading, st.loadingMore, st.page = false, false, false, 0
	st.hasMore, st.moreFailed, st.moreErr = false, false, ""
	st.singers = nil
	st.err = ""
	st.moreSignal().Set(false)
	scrollState(&st.scroll).ScrollTo(0, 0)
	// 手动刷新同时放开全量关注态缓存的重试（自动失败退避见 failed 字段注释）。
	a.followCache.loaded = false
	a.followCache.failed = false
	a.invalidate()
}

func (a *App) ensureFollowSingers(st *followSingersState) {
	if st.loaded || st.loading || !a.PL.LoggedIn() || a.API == nil {
		return
	}
	st.loading = true
	gen := st.gen
	go func() {
		var res backend.FollowedSingers
		var err error
		a.withAPILimit(func() { res, err = a.API.FollowedSingers(1, followedSingersPageSize) })
		a.update(func() {
			if gen != st.gen {
				return
			}
			st.loading = false
			st.loaded = true
			if err != nil {
				st.err = err.Error()
				st.hasMore = false
				return
			}
			st.err = ""
			st.page = 1
			st.singers = res.Singers
			st.hasMore = res.Hasmore && len(res.Singers) > 0
			a.mergeFollowedMids(res.Singers)
		})
	}()
}

// followSingersLoadMu 只护住 loadMore 入口的「检查在途 + 置在途」临界区：
// Tester 下 a.update 在 HTTP 协程执行，moreSig.Set 可能同步唤醒 Watch apply，
// 与视图线程正在新建的 Watch 并发进入 loadMore；不原子化就会把同一页发两次。
var followSingersLoadMu sync.Mutex

func (a *App) loadMoreFollowSingers(st *followSingersState) {
	moreSig := st.moreSignal()
	followSingersLoadMu.Lock()
	if st.loading || st.loadingMore || moreSig.Peek() || st.moreFailed || !st.hasMore || !a.PL.LoggedIn() || a.API == nil {
		followSingersLoadMu.Unlock()
		return
	}
	st.loadingMore = true
	page := st.page + 1
	gen := st.gen
	followSingersLoadMu.Unlock()
	moreSig.Set(true)

	go func() {
		var res backend.FollowedSingers
		var err error
		a.withAPILimit(func() { res, err = a.API.FollowedSingers(page, followedSingersPageSize) })
		a.update(func() {
			if gen != st.gen {
				return
			}
			// 关键顺序：先把普通字段（page/hasMore/moreFailed/singers）改完，最后才写 moreSig。
			// 因为 moreSig.Set 会同步跑 Watch compute+apply，若先写信号，compute 会读到旧的
			// hasMore=true、loadingMore 又刚变回 false，当场把刚拉完的同一页再请求一遍。
			if err != nil {
				// 加载更多失败不清掉已展示的歌手：底部给错误说明与「重试加载更多」入口，
				// 并闩住 moreFailed，防止 spinner 消失后自动重试形成请求风暴。
				st.moreFailed = true
				st.moreErr = err.Error()
				st.loadingMore = false
				moreSig.Set(false)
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
			// 上游说还有下一页却一条没给就收手，否则会原地反复请求空页。
			st.hasMore = res.Hasmore && len(res.Singers) > 0
			st.moreFailed = false
			st.moreErr = ""
			st.loadingMore = false
			a.mergeFollowedMids(res.Singers)
			moreSig.Set(false)
		})
	}()
}

func (a *App) followSingerGrid(singers []backend.FollowedSinger) ui.Element {
	grid := ui.Box().Style(
		style.Width(style.Fill),
		style.Columns(style.RepeatAutoFill(style.Fr(1).Min(playlistCardMinW))),
		style.GapX(playlistGridGapX),
		style.GapY(playlistGridGapY),
	)
	grid.Children(func() {
		// 按 mid 键控：ui.For 存活期间的切片追加只挂新卡片，不动已有卡片。
		ui.For(singers, func(sg backend.FollowedSinger) string {
			if sg.Mid != "" {
				return sg.Mid
			}
			return "name:" + sg.Name
		}, func(sg backend.FollowedSinger) {
			a.followSingerCard(sg)
		})
	})
	return grid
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
	// 卡片高度保持「圆头像 + 名字」紧凑原样，头像外没有任何按钮或预留行。
	card := ui.Column().Style(style.NoShrink(true), style.Gap(5)).Label(sg.Name)
	card.Children(func() {
		// 1:1 圆盒是 Group 并配圆 HitTest：悬停圆内才亮出底部细弧，圆外方角/名字行不触发。
		// 圆盒自身无 OnClick，除弧以外的区域点击照常落到卡片进歌手页。
		box := ui.Box().Style(style.Width(style.Fill), style.AspectRatio(1), style.Overflow(style.Clip), style.Radius(999), style.Background(style.Palette.SurfaceHover)).Group().HitTest(avatarCircleHitTest)
		box.OnHover(func(in bool) {
			// 事件回调里写普通字段（不在视图体写信号），弧 HitTest 读它门控是否可点。
			if in {
				a.followSingers.hoverArcMid = sg.Mid
			} else if a.followSingers.hoverArcMid == sg.Mid {
				a.followSingers.hoverArcMid = ""
			}
		})
		box.Children(func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(Icons["user"]).Style(style.FontSize(fz(34)), style.TextColor(style.Palette.TextMuted), style.AlignSelf(style.Center))
			})
			if u := singerPicURL(sg.Mid, sg.Pic); u != "" {
				a.coverImage(u)
			}
			if a.PL.LoggedIn() {
				a.singerAvatarArc(sg, func() bool { return a.followSingers.hoverArcMid == sg.Mid })
			}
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
