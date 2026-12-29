package appui

import (
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// update 把状态回填切回主线程（Win 未就绪时直接调用——测试环境用）。
func (a *App) update(fn func()) {
	if a.Win != nil {
		// fn 改的是普通 Go 字段：回填后必须让视图重建，否则异步
		// 加载的数据不会出现（要等下一次无关的重绘才刷新）。
		// 把 fn 和这次重建放在同一个 handler 里：fn 若同时写了视图读取的
		// 信号，二者在 handler 结束时只触发一次重做，而不是重建两遍。
		// 换曲过渡期间只回填、不重建：数据等过渡收尾的重建一起显示。
		a.invalidateN.Add(1)
		if diagEnabled {
			diagNoteInvalidate()
		}
		a.Win.Update(func() {
			fn()
			if a.npTransitioning() {
				a.npDirty.Store(true)
				return
			}
			a.invalidateOnView()
		})
		return
	}
	// Tester 已挂载 View 时，fn 可能写信号、后面的 invalidate 也会写 frame：
	// MyGo 的信号图只在单线程有效，Signal.Set 在调用方 goroutine 上同步 flush。
	// 在 HTTP 协程上直接跑 fn 或 a.invalidate 会与 tester.Frame/Click 并发建树
	// （上一测试的回调还会在新测试里整棵重建 viewBody）。统一 Post 到下一拍
	// tester.Frame 的帧线程执行；普通字段仍在帧线程落盘后供 tester.Frame 渲染。
	if c := a.viewCtx.Load(); c != nil {
		c.Post(func() {
			a.testMu.Lock()
			fn()
			transitioning := a.npTransitioning()
			a.testMu.Unlock()
			if transitioning {
				a.npDirty.Store(true)
				return
			}
			a.invalidateOnView()
		})
		return
	}
	// 没挂载过 View 的纯状态测试没有并发读字段的帧：原地串行回填。
	a.testMu.Lock()
	fn()
	transitioning := a.npTransitioning()
	a.testMu.Unlock()
	if transitioning {
		a.npDirty.Store(true)
		return
	}
	a.invalidate()
}

// ===== 首页 =====

type homeState struct {
	loaded  bool
	loading bool
	err     string

	// 首页滚动位置与右侧快捷跳转的展开/激活态。
	scroll     *ui.ScrollState
	scrollRect ui.Rect
	navShown   bool
	navHideAt  time.Time
	navActive  int
	// navActiveSig 是激活项的响应式镜像：滚动/布局变化只改它，目录按钮的
	// 样式绑定跟着换强调色，不重建首页（滚动期间重建会打断悬停/按压/拖动）。
	navActiveSig *ui.Signal[int]
	// navAnchorVer 在各区块顶部测量落地时加一，唤醒激活项计算；锚点本身
	// 放普通切片（同一视图线程读写，Effect 不订阅滚动，只在布局后量一次），
	// 长度跟随 items 数量分配，不写死区块数。
	navAnchorVer *ui.Signal[int]
	navAnchors   []homeNavAnchor
	navAnchorOK  bool
	// gripHover/layerHover 是上一帧结束时指针在不在把手/目录上：视图重建会
	// 换掉节点，所以每次重建先清掉，帧尾的 rehover 会重新报 enter。
	gripHover  bool
	layerHover bool
	// scrolling/scrollFrom/scrollTo/scrollAt 是跳转的平滑滚动（见
	// homeScrollStep）：引擎的滚动动画绑在容器节点上，重建就丢。
	scrolling  bool
	scrollFrom float32
	scrollTo   float32
	scrollAt   time.Time

	recs    []backend.SonglistSummary
	newsong []player.Song
	newsErr string

	ai       []backend.SonglistSummary
	aiPage   int
	aiMore   bool
	aiLoaded bool
	aiBusy   bool
	aiErr    string

	topGroups []backend.ToplistGroup
	topGroup  int
	topLoaded bool
	topBusy   bool
	topErr    string

	// topFeat 是「巅峰榜」分类下四个主榜（飙升/热歌/新歌/流行指数）的
	// Top5 特写数据，按标题索引；单个榜失败或未命中只影响自己那张卡。
	topFeat map[string]*homeToplistFeature
}

// homeToplistFeature 是首页主榜 Top5 卡片的数据态。
type homeToplistFeature struct {
	title   string
	id      int64
	songs   []player.Song
	loaded  bool
	loading bool
	err     bool
}

func (a *App) homeView() {
	st := &a.home
	a.ensureHome()
	st.ensureNavSignals()

	root := a.pageEnter(ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)))
	var items []homeNavItem
	root.Children(func() {
		sv := ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(24, homePagePad, 30, homePagePad), style.Gap(28)).TrackScroll(scrollState(&st.scroll))
		sv.Children(func() {
			a.homeHeader()

			// 无限电台 hero + 新歌速递。宽屏双栏，窄屏自动换行。
			var radio, news ui.Element
			lead := ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.GapX(18), style.GapY(18), style.Align(style.Stretch))
			lead.Children(func() {
				radio = a.homeRadioCard()
				news = a.homeNewSongs(st)
			})

			recs := a.homeRecommendations(st)
			ai := a.homeAI(st)
			tops := a.homeToplists(st)

			items = []homeNavItem{
				{label: "无限电台", anchor: radio, top: true},
				{label: "新歌速递", anchor: news},
				{label: "推荐歌单", anchor: recs},
				{label: "AI 歌单", anchor: ai},
				{label: "排行榜", anchor: tops},
			}
		})
		// 布局后的视口位置与各区块顶部：快捷跳转要用它把区块滚到顶，
		// 也要按滚动位置算当前高亮项。Effect 第一次运行在布局前（尺寸为 0），
		// 订阅尺寸信号保证布局落地后重跑一次；滚动不在这里重算。
		ui.Effect(func() {
			sv.Size().Get()
			ui.Current().Size().Get()
			if b := sv.LayoutBounds(); b.H > 0 {
				st.scrollRect = b
				a.homeNavMeasure(items, b, st)
			}
		})

		a.homeQuickNav(items)
	})
}

// homeHeader 把首页从“后台仪表盘”拉回一张有日期的听歌桌面：
// 早上、下午与深夜各有自己的问候，右侧只留日期和星期，不放无意义的
// 统计数字。它是页面里唯一的大字号标题，下面各区围绕它降一级。
func (a *App) homeHeader() {
	now := time.Now()
	name := ""
	if a.PL.LoggedIn() {
		if me := a.PL.Me(); me.Name != "" {
			name = "，" + me.Name
		}
	}
	greeting := homeGreeting(now.Hour()) + name
	weekday := [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}[int(now.Weekday())]

	ui.Row().Style(style.Width(style.Fill), style.Align(style.End), style.Gap(18)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Gap(5)).Children(func() {
			ui.Text(greeting).Style(style.FontSize(fz(30)), style.FontWeight(800), style.SingleLine(true), style.Ellipsis("…"))
		})
		ui.Column().Style(style.Align(style.End), style.Gap(1)).Children(func() {
			ui.Text(now.Format("01 / 02")).Style(style.Font("monospace"), style.FontSize(fz(17)), style.FontWeight(800))
			ui.Text(weekday).Style(style.FontSize(fz(10.5)), style.TextColor(style.Palette.TextMuted))
		})
	})
}

func homeGreeting(h int) string {
	switch {
	case h < 5:
		return "夜深了"
	case h < 11:
		return "早上好"
	case h < 13:
		return "中午好"
	case h < 18:
		return "下午好"
	case h < 23:
		return "晚上好"
	default:
		return "夜深了"
	}
}

// radioBadgeLabelStyle 是电台封套左上徽章里「无限电台」标签的样式。
// 最小宽取 4 个 fz(11) 汉字的宽度（44 DIP）：装有中文字体时本征宽本来就是
// 44，不改变布局；没有中文字体的环境（如无 CJK 字体的 CI）Pango 改用缺字
// hex box 占位符，其步进随 hintMetrics 开关变化（MyGo #4145 默认改 unhinted
// 后由约 13 缩到约 7.8），靠本征宽度会被算成约 31 DIP 而显得被压扁。
func radioBadgeLabelStyle() style.Attr {
	return style.Of(
		style.FontSize(fz(11)), style.FontWeight(700), style.TextColor(style.RGBA(247, 241, 228, 0.92)),
		style.SingleLine(true), style.NoShrink(true), style.MinWidth(fz(44)),
	)
}

// homeRadioCard 是首页的无限电台入口：左侧深色封套承载强调色渐变或
// 当前曲封面，右侧信息区跟随主题表面；徽章钉在封套左上，播放控制悬在
// 信息区中部，标题落在左下。详情页走顶栏的「猜你喜欢」，只恢复主舞台，
// 不会打断队列——这正是电台的「退出页面保留」语义。
func (a *App) homeRadioCard() ui.Element {
	c := ui.Current()
	t := ui.Untrack(func() *ui.Theme { return c.Theme() })
	cur, hasCur := a.PL.Current()
	active := a.PL.RadioActive()
	busy := a.PL.RadioLoading()
	artURL := ""
	if active && hasCur {
		artURL = a.songCoverURL(cur, 500)
	}

	heroInk := t.Text
	heroMuted := t.TextMuted
	ghostLine := t.Border

	// 卡面跟随当前主题：浅色/纯白首页上不再突然出现一整块黑色。
	// 左侧封面仍保留深色套封，让强调色渐变有足够的明暗层次；右侧信息区
	// 用主题表面，控制键与标题都按当前主题取色。
	ground := style.Hex("#0b0e19")

	// 卡高即方形封面的边长：专辑画保持原比例，不再被拉成全景条。
	// 与新歌速递永久五五开：两者 Basis 归零、等权 Grow，任何窗宽都等分。
	const heroH = 248
	card := ui.Box().Style(style.Grow(1), style.Basis(0), style.MinWidth(480), style.Height(heroH), style.Radius(16), style.Overflow(style.Clip), style.Background(t.Surface),
		style.BorderWidth(1), style.BorderColor(t.Border)).Label("无限电台卡片")
	card.Children(func() {
		// 左侧方形封面位：开播铺当前曲封面；未开播（或封面未就绪）时是
		// 强调色从套心晕开落到近黑的封套，与电台页主舞台同一套渐变。
		sleeve := ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0)).Style(style.Width(heroH), style.Height(heroH))
		sleeve.Children(func() {
			// 底图常驻：封面没到（或没有封面）时就是强调色晕开的封套。
			glow := ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
			glow.Style(ui.GradientFill(ui.RadialGradient{
				Stops: []ui.GradientStop{
					{Color: style.Palette.Accent, At: 0},
					{Color: t.Accent.Mix(ground, 0.55), At: 0.5},
					{Color: ground, At: 1},
				},
				Oklab: true,
			}))
			glow.Children(func() {
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Icon(Icons["guess"]).Style(style.FontSize(fz(56)), style.TextColor(style.Palette.AccentText))
				})
			})
			if artURL != "" {
				a.coverImage(artURL)
			}
		})

		// 右侧信息区：控制悬在卡心，标题落在左下。信息区铺一层极淡的强调色，
		// 从封套边缘向内过渡到主题表面，消掉左右两半的硬切边。
		panelBg := ui.LinearGradient{
			Stops: []ui.GradientStop{
				{Color: t.Accent.Mix(t.Surface, 0.90), At: 0},
				{Color: t.Surface, At: 0.34},
				{Color: t.Surface, At: 1},
			},
			Angle: 0,
			Oklab: true,
		}
		ui.Column().Style(style.Position(style.Absolute), style.Left(heroH), style.Right(0), style.Top(0), style.Bottom(0), style.Padding(18, 20)).Style(ui.GradientFill(panelBg)).Children(func() {
			// 封套与信息区之间的窄阴影，让左侧封面像一张压在卡片上的实体
			// 封套，而不是两块颜色硬拼在一起。宽度落在信息区的左内边距里，
			// 不压标题。
			ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Bottom(0), style.Width(18)).
				Style(ui.GradientFill(ui.LinearGradient{
					From:  style.RGBA(0, 0, 0, 0.26),
					To:    style.RGBA(0, 0, 0, 0),
					Angle: 90,
				}))
			// 控制三键等大：强调色主圆键播放/暂停，幽灵圆键下一首与收藏。
			controls := ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.Align(style.Center), style.Justify(style.Center))
			controls.Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(12)).Children(func() {
					play := ui.ButtonBase().Style(style.Width(52), style.Height(52)).Style(style.Radius(26), style.Align(style.Center), style.Justify(style.Center)).Style(hoverFade)
					play.Children(func() {
						icon := "play"
						if active && a.PL.Playing() {
							icon = "pause"
						}
						ui.Icon(Icons[icon]).Style(style.FontSize(fz(20)), style.TextColor(t.AccentText))
					})
					play.Style(style.Background(t.Accent), style.Hover(style.Background(t.AccentHover)))
					play.Tooltip("播放/暂停")
					play.OnClick(func() {
						if active {
							a.PL.PlayOrPause()
						} else {
							a.startRadioFromUI(true)
						}
					})

					next := ui.ButtonBase().Style(style.Width(52), style.Height(52)).Style(style.Radius(26), style.Align(style.Center), style.Justify(style.Center)).Style(hoverFade)
					next.Children(func() {
						ui.Icon(Icons["next"]).Style(style.FontSize(fz(20)), style.TextColor(heroInk))
					})
					next.Style(style.Background(t.SurfaceHover.Alpha(0.55))).Style(style.BorderWidth(1), style.BorderColor(ghostLine), style.Hover(style.Background(t.SurfaceHover)))
					next.Tooltip("下一首")
					next.OnClick(func() {
						if active {
							a.PL.Next(false)
						}
					})

					love := ui.ButtonBase().Style(style.Width(52), style.Height(52)).Style(style.Radius(26), style.Align(style.Center), style.Justify(style.Center)).Style(hoverFade)
					love.Children(func() {
						icon := "heart"
						if hasCur && a.PL.IsLoved(cur.Mid) {
							icon = "heartFill"
						}
						ui.Icon(Icons[icon]).Style(style.FontSize(fz(20)), style.TextColor(heroInk))
					})
					love.Style(style.Background(t.SurfaceHover.Alpha(0.55))).Style(style.BorderWidth(1), style.BorderColor(ghostLine), style.Hover(style.Background(t.SurfaceHover)))
					love.Tooltip("收藏")
					love.OnClick(func() {
						if hasCur {
							a.PL.ToggleLove(cur)
						}
					})
				})
			})

			title := "猜你喜欢"
			sub := "无限电台 · 按你的口味持续播放"
			if active && hasCur {
				title = cur.DisplayName()
				sub = cur.Artists
				if cur.Album != "" {
					sub += " · " + cur.Album
				}
			} else if busy {
				title = "正在为你取歌…"
				sub = "约 5 首一轮，播到第五首自动续批"
			} else if e := a.PL.RadioError(); e != "" {
				sub = e
			}
			ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
				ui.Box().Style(style.Width(26), style.Height(3), style.Radius(2), style.Background(t.Accent.Alpha(0.72)))
				ui.Text(title).Style(style.FontSize(fz(24)), style.FontWeight(800), style.TextColor(heroInk), style.SingleLine(true), style.Ellipsis("…"))
				ui.Text(sub).Style(style.FontSize(fz(12)), style.TextColor(heroMuted), style.SingleLine(true), style.Ellipsis("…"))
			})
		})

		// 左上徽章压在封面上：跟随主题强调色，与电台页、顶栏选中态同源。
		pill := ui.Row().Style(style.Position(style.Absolute), style.Left(14), style.Top(14), style.Align(style.Center), style.Gap(6), style.Padding(4, 11), style.Radius(999), style.Background(style.RGBA(8, 10, 9, 0.55)), style.BorderWidth(1), style.BorderColor(style.Palette.
			Accent.Alpha(0.38)))
		pill.Children(func() {
			ui.Text("∞").Style(style.FontSize(fz(12)), style.FontWeight(800), style.TextColor(style.RGBA(247, 241, 228, 0.95)))
			ui.Text("无限电台").Style(radioBadgeLabelStyle())
			if active && busy {
				ui.Text("正在续歌…").Style(style.FontSize(fz(10.5)), style.TextColor(style.RGBA(247, 241, 228, 0.64)))
			}
		})
	})
	return card
}

// radioIdleCover fills the radio sleeve while it is off air: the theme accent
// glows from the middle into the theme's black (dark) or white (light) ground.
// The infinity mark is a vector icon, not a font glyph, so it stays crisp and
// matches the navigation icon. On air, the current track's cover takes over.
func (a *App) radioIdleCover(iconSize float32) ui.Element {
	c := ui.Current()
	t := c.Theme()
	ground := style.Hex("#f7f1e4")
	if a.appearance() {
		ground = style.Hex("#080b09")
	}
	sleeve := ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Label("无限电台封面")
	sleeve.Style(ui.GradientFill(ui.RadialGradient{
		Stops: []ui.GradientStop{
			{Color: style.Palette.Accent, At: 0},
			{Color: t.Accent.Mix(ground, 0.55), At: 0.5},
			{Color: ground, At: 1},
		},
		Oklab: true,
	}))
	sleeve.Children(func() {
		ui.Icon(Icons["guess"]).Style(style.FontSize(iconSize), style.TextColor(style.Palette.AccentText), style.AlignSelf(style.Center))
	})
	return sleeve
}

func (a *App) homeNewSongs(st *homeState) ui.Element {
	panel := ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(340), style.Height(248), style.Padding(14), style.Radius(16), style.Background(style.Palette.
		Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border))
	panel.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Column().Style(style.Grow(1), style.Gap(0)).Children(func() {
				ui.Text("新歌速递").Style(style.FontSize(fz(15)), style.FontWeight(800))
			})
			if len(st.newsong) > 0 {
				linkButton("播放全部", func() { a.playListNow(st.newsong, 0) })
			}
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Margin(8, 0, 4, 0), style.Background(style.Palette.Border.Alpha(0.7)))
		if st.loading && len(st.newsong) == 0 {
			ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Align(style.Center), style.Justify(style.Center)).Children(func() { ui.Spinner() })
			return
		}
		if len(st.newsong) == 0 {
			msg := st.newsErr
			if msg == "" {
				msg = "暂时没有新歌"
			}
			ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Text(msg).Style(style.FontSize(fz(12)), style.TextColor(style.Palette.TextMuted))
			})
			return
		}
		for i := 0; i < len(st.newsong) && i < 5; i++ {
			a.compactSongRow(st.newsong, i)
		}
	})
	return panel
}

func (a *App) homeRecommendations(st *homeState) ui.Element {
	if st.loading && len(st.recs) == 0 {
		return ui.Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
			sectionHeader("推荐歌单", nil)
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(28)).Children(func() { ui.Spinner() })
		})
	}
	if len(st.recs) == 0 {
		if st.err != "" {
			return ui.Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
				sectionHeader("推荐歌单", nil)
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
					ui.Text(st.err).Style(style.FontSize(fz(12.5)), style.TextColor(style.Palette.TextMuted), style.Grow(1))
					plainBtn("重试", func() {
						st.loaded, st.loading = false, false
						a.invalidate()
					})
				})
			})
		}
		return ui.Element{}
	}
	return ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
		sectionHeader("推荐歌单", nil)
		a.playlistGrid(st.recs)
	})
}

func (a *App) homeAI(st *homeState) ui.Element {
	if st.aiErr != "" {
		return ui.Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
			sectionHeader("AI 歌单", func() {
				linkButton("重试", func() { a.loadHomeAI(1) })
			})
			ui.Text(st.aiErr).Style(style.FontSize(fz(12.5)), style.TextColor(style.Palette.TextMuted))
		})
	}
	if !st.aiLoaded && !st.aiBusy {
		return ui.Element{}
	}
	return ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
		sectionHeader("AI 歌单", func() {
			label := "换一批"
			if st.aiBusy {
				label = "生成中…"
			}
			if !st.aiBusy {
				linkButton(label, func() {
					page := st.aiPage + 1
					if !st.aiMore {
						page = 1
					}
					a.loadHomeAI(page)
				})
			}
		})
		if st.aiBusy && len(st.ai) == 0 {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(28)).Children(func() { ui.Spinner() })
			return
		}
		if len(st.ai) == 0 {
			ui.Text("AI 暂时没有生成内容").Style(style.FontSize(fz(12.5)), style.TextColor(style.Palette.TextMuted), style.Padding(16))
			return
		}
		a.playlistGrid(st.ai)
	})
}

func (a *App) homeToplists(st *homeState) ui.Element {
	// 空壳/失效榜单在首页排行榜入口统一过滤一次：分类标签、分类卡片网格、
	// 巅峰榜 Top5 与「其余榜单」网格以及跳详情的卡片都从这里取数据。
	topGroups := filterHiddenToplists(st.topGroups)
	if st.topErr != "" {
		return ui.Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
			sectionHeader("排行榜", func() {
				linkButton("重试", func() {
					st.topErr = ""
					st.loaded, st.loading = false, false
					a.invalidate()
				})
			})
			ui.Text(st.topErr).Style(style.FontSize(fz(12.5)), style.TextColor(style.Palette.TextMuted))
		})
	}
	if st.topBusy && len(topGroups) == 0 {
		return ui.Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
			sectionHeader("排行榜", nil)
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(28)).Children(func() { ui.Spinner() })
		})
	}
	if len(topGroups) == 0 {
		return ui.Element{}
	}
	if st.topGroup < 0 || st.topGroup >= len(topGroups) {
		st.topGroup = 0
	}
	return ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
		sectionHeader("排行榜", func() {
			ui.Row().Style(style.Wrap(true), style.Gap(6)).Children(func() {
				for i, g := range topGroups {
					idx := i
					label := g.Name
					if label == "" {
						label = "分类"
					}
					b := ui.ButtonBase().Style(style.Padding(4, 10), style.Radius(999), style.Hover(style.Background(style.Palette.SurfaceHover)))
					b.Label(label)
					b.Children(func() {
						ui.Text(label).Style(style.FontSize(fz(11.5)))
					})
					if i == st.topGroup {
						b.Style(style.Background(style.Palette.Accent.Alpha(0.14)))
					}
					// 分类只是普通字段（st.topGroup），不是信号：MyGo 1.0 的视图是
					// 保留式的，写普通字段不会唤醒根 Dynamic。不 invalidate 的话，
					// 真实窗口里点分类「没反应」，要等下一次无关的重建（切路由、
					// 后台回填）碰巧带上它才生效。
					b.OnClick(func() {
						if st.topGroup == idx {
							return
						}
						st.topGroup = idx
						a.invalidate()
					})
					// 按下期间首页若被后台回填重建，按下的节点会被换掉、松手落空，
					// 点击被吞；keepPress 把重建压后到松开。
					a.keepPress(b)
				}
			})
		})
		g := topGroups[st.topGroup]
		if isFeaturedToplistGroup(g) {
			a.homeToplistFeatured(st, g)
		} else {
			a.toplistGrid(g.Toplists)
		}
	})
}

// isFeaturedToplistGroup 认出「巅峰榜」分类：只有它把四个主榜换成 Top5
// 卡片，特色榜/地区榜/全球榜/网络榜仍保持榜单卡片网格。
func isFeaturedToplistGroup(g backend.ToplistGroup) bool {
	return strings.TrimSpace(g.Name) == "巅峰榜"
}

// featuredToplistSummary 在当前分类里按 trim 后的精确标题找主榜摘要；
// 不用关键词模糊匹配，避免「国风热歌榜」误命中「热歌榜」。
func featuredToplistSummary(g backend.ToplistGroup, title string) (backend.ToplistSummary, bool) {
	for _, pl := range g.Toplists {
		if strings.TrimSpace(pl.Title) == title {
			return pl, true
		}
	}
	return backend.ToplistSummary{}, false
}

// startHomeToplistFeatures 在分类数据到位后，为四个主榜各拉一次
// ToplistDetail(id, 1, 5)；每个榜独立 goroutine + withAPILimit，失败或
// 空结果只把该卡片降级成「封面 + 榜单名 + 查看榜单」，不影响其他卡。
func (a *App) startHomeToplistFeatures(st *homeState) {
	if st.topFeat == nil {
		st.topFeat = map[string]*homeToplistFeature{}
	}
	var group *backend.ToplistGroup
	for i := range st.topGroups {
		if isFeaturedToplistGroup(st.topGroups[i]) {
			group = &st.topGroups[i]
			break
		}
	}
	if group == nil || a.API == nil {
		return
	}
	for _, title := range featuredToplistTitles {
		card := st.topFeat[title]
		if card == nil {
			card = &homeToplistFeature{title: title}
			st.topFeat[title] = card
		}
		sum, ok := featuredToplistSummary(*group, title)
		if !ok {
			// 未命中：降级为封面 + 榜单名（没有 id 就没法跳详情）。
			card.id, card.songs = 0, nil
			card.loaded, card.loading, card.err = true, false, false
			continue
		}
		if card.id == sum.ID && (card.loaded || card.loading) {
			continue
		}
		card.id = sum.ID
		card.songs = nil
		card.loaded, card.loading, card.err = false, true, false
		id, c := sum.ID, card
		go func() {
			var d backend.ToplistDetail
			var err error
			a.withAPILimit(func() { d, err = a.API.ToplistDetail(id, 1, 5, "") })
			a.update(func() {
				c.loading = false
				c.loaded = true
				if err != nil {
					c.err = true
					c.songs = nil
					return
				}
				c.err = false
				c.songs = toPlayerSongs(d.Songs)
				if len(c.songs) > 5 {
					c.songs = c.songs[:5]
				}
			})
		}()
	}
}

// homeToplistFeatured 铺四张主榜 Top5 卡片：宽屏两列，窄屏（含队列停靠
// 栏打开）自动折成单列；主榜下面把该分类其余榜单用普通单品卡片补齐，避免
// 上游同分类的其他榜（巅峰潮流榜、分享热度榜…）被整批丢掉。
func (a *App) homeToplistFeatured(st *homeState, g backend.ToplistGroup) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(18)).Children(func() {
		ui.Box().Style(
			style.Width(style.Fill),
			style.Columns(style.RepeatAutoFill(style.Fr(1).Min(420))),
			style.GapX(18),
			style.GapY(18),
		).Children(func() {
			for _, title := range featuredToplistTitles {
				a.featuredToplistCard(st, g, title)
			}
		})
		if rest := featuredToplistRest(g); len(rest) > 0 {
			a.toplistGrid(rest)
		}
	})
}

// featuredToplistRest 取「巅峰榜」分类里除四个主榜外的其余榜单：四张 Top5
// 特写已经占用了主榜，这里按 trim 后标题精确去重（上游偶尔重复下发同一榜），
// 并跳过 id=0（点不进详情的占位项）。
func featuredToplistRest(g backend.ToplistGroup) []backend.ToplistSummary {
	seen := make(map[string]bool, len(featuredToplistTitles)+len(g.Toplists))
	for _, title := range featuredToplistTitles {
		seen[strings.TrimSpace(title)] = true
	}
	var rest []backend.ToplistSummary
	for _, pl := range g.Toplists {
		if pl.ID == 0 {
			continue
		}
		key := strings.TrimSpace(pl.Title)
		if seen[key] {
			continue
		}
		seen[key] = true
		rest = append(rest, pl)
	}
	return rest
}

func (a *App) featuredToplistCard(st *homeState, g backend.ToplistGroup, title string) {
	t := ui.Untrack(func() *ui.Theme { return ui.Current().Theme() })
	sum, hasSum := featuredToplistSummary(g, title)
	var card *homeToplistFeature
	if st.topFeat != nil {
		card = st.topFeat[title]
	}
	if card == nil {
		card = &homeToplistFeature{title: title, id: sum.ID}
	}
	if hasSum && card.id == 0 {
		card.id = sum.ID
	}
	art := toplistArtFor(title)

	el := ui.Row().Style(style.Width(style.Fill), style.Gap(14), style.Padding(14), style.Radius(14),
		style.Background(t.Surface), style.BorderWidth(1), style.BorderColor(t.Border), style.Align(style.Start)).Label(title + " Top 5")
	el.Children(func() {
		// 左侧方形渐变封面 + 白色图标（与榜单卡片同一套虚位封面）。
		cover := ui.Box().Style(style.Width(132), style.Height(132), style.NoShrink(true), style.Radius(12), style.Overflow(style.Clip),
			ui.GradientFill(toplistArtGradient(art.color)), style.Align(style.Center), style.Justify(style.Center))
		cover.Children(func() {
			ui.Icon(art.icon).Style(style.FontSize(fz(46)), style.TextColor(style.Hex("#ffffff")), style.AlignSelf(style.Center))
		})

		ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
			// 顶部：榜单名 + 右对齐「查看榜单 >」。
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6), style.Height(28)).Children(func() {
				ui.Text(title).Style(style.FontSize(fz(15)), style.FontWeight(800), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1))
				if card.id > 0 {
					id := card.id
					link := linkButton("查看榜单 >", func() {
						a.Router.Push("/toplist/" + strconv.FormatInt(id, 10))
					})
					link.Label("查看榜单：" + title)
					link.Style(style.NoShrink(true))
				}
			})

			// 单榜失败/加载中/空结果都只剩「封面 + 榜单名 + 查看榜单」，
			// 不在这里转圈，避免整块区域被一个慢榜卡死。
			for i, s := range card.songs {
				if i >= 5 {
					break
				}
				idx := i
				song := s
				loved := a.PL.IsLoved(song.Mid)
				row := ui.Row().Style(style.Width(style.Fill), style.Height(26), style.Gap(8), style.Align(style.Center), style.Radius(6), hoverFade).Label(title + "第" + strconv.Itoa(i+1) + "首")
				row.Style(style.Hover(style.Background(t.SurfaceHover)))
				row.Children(func() {
					ui.Textf("%d", i+1).Style(style.Font("monospace"), style.FontSize(fz(11)), style.FontWeight(700), style.TextColor(t.TextMuted), style.Width(14))
					label := song.DisplayName()
					if song.Artists != "" {
						label += " · " + song.Artists
					}
					ui.Text(label).Style(style.FontSize(fz(12.5)), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1))
					hb := ui.ButtonBase().Style(style.Width(22), style.Height(22)).Style(style.Radius(11), style.Align(style.Center), style.Justify(style.Center)).Style(hoverFade, style.Hover(style.Background(t.SurfaceHover))).Group()
					hb.Children(func() {
						icon, col := heartStyle(loved, false, t)
						ui.Icon(Icons[icon]).Style(style.FontSize(fz(13)), style.TextColor(col), style.AlignSelf(style.Center), style.GroupHover(style.TextColor(t.Danger))).Label(loveLabel(loved))
					})
					hb.OnClick(func() {
						a.PL.ToggleLove(song)
					})
					ui.Text(fmtTime(song.Interval)).Style(style.FontSize(fz(11)), style.TextColor(t.TextMuted), style.Width(36), style.TextAlign(style.End))
				})
				row.OnClick(func() {
					if len(card.songs) > 0 {
						a.playFrom(card.songs, idx, pageSource("排行榜", title))
					}
				})
			}
		})
	})
}

func (a *App) ensureHome() {
	st := &a.home
	if st.loaded || st.loading {
		return
	}
	st.loading = true
	st.err = ""
	st.newsErr = ""
	st.aiBusy = true
	st.topBusy = true

	var wg sync.WaitGroup
	wg.Add(4)
	go func() {
		defer wg.Done()
		var recs backend.RecommendSonglists
		var err error
		a.withAPILimit(func() { recs, err = a.API.RecommendSonglists(1, 13) })
		a.update(func() {
			if err != nil {
				st.err = err.Error()
				return
			}
			st.err = ""
			st.recs = recs.Songlists
		})
	}()
	go func() {
		defer wg.Done()
		var newest struct {
			Songs []backend.Song `json:"songs"`
		}
		var err error
		a.withAPILimit(func() { newest, err = a.API.RecommendNewsong() })
		a.update(func() {
			if err != nil {
				st.newsErr = err.Error()
				return
			}
			st.newsErr = ""
			st.newsong = toPlayerSongs(newest.Songs)
		})
	}()
	go func() {
		defer wg.Done()
		var ai backend.AISonglists
		var err error
		a.withAPILimit(func() { ai, err = a.API.RecommendAISonglists(1, 8) })
		a.update(func() {
			st.aiLoaded = true
			st.aiBusy = false
			st.aiPage = 1
			if err != nil {
				st.aiErr = err.Error()
				return
			}
			st.aiErr = ""
			st.ai = ai.Songlists
			st.aiMore = ai.HasMore
		})
	}()
	go func() {
		defer wg.Done()
		var tops backend.ToplistCategories
		var err error
		a.withAPILimit(func() { tops, err = a.API.ToplistCategories() })
		a.update(func() {
			st.topLoaded = true
			st.topBusy = false
			if err != nil {
				st.topErr = err.Error()
				return
			}
			st.topErr = ""
			st.topGroups = tops.Groups
			a.startHomeToplistFeatures(st)
		})
	}()
	go func() {
		wg.Wait()
		a.update(func() {
			st.loading = false
			st.loaded = true
		})
	}()
}

func (a *App) loadHomeAI(page int) {
	st := &a.home
	if st.aiBusy {
		return
	}
	st.aiBusy = true
	st.aiErr = ""
	a.invalidate()
	go func() {
		var res backend.AISonglists
		var err error
		a.withAPILimit(func() { res, err = a.API.RecommendAISonglists(page, 8) })
		a.update(func() {
			st.aiBusy = false
			if err != nil {
				st.aiErr = err.Error()
				return
			}
			st.ai = res.Songlists
			st.aiPage = page
			st.aiMore = res.HasMore
		})
	}()
}

// startRadioFromUI 统一处理首页与电台页的开台入口：收起可编辑队列，
// 开台本身由 player 维护，离开页面不会停。
func (a *App) startRadioFromUI(autoplay bool) {
	a.queueOpen.Set(false)
	a.Conf.Set("Window.QueueOpen", false)
	a.PL.StartRadio(autoplay)
}

// compactSongRow 是新歌速递的紧凑行（无封面）。
func (a *App) compactSongRow(songs []player.Song, i int) {
	s := songs[i]
	loved := a.PL.IsLoved(s.Mid)
	row := ui.Row().Style(style.Width(style.Fill), style.Height(34), style.Padding(0, 4, 0, 4), style.Gap(10), style.Align(style.Center), style.Radius(7), hoverFade)
	row.Children(func() {
		col := style.Palette.TextMuted
		if i == 0 {
			col = style.Palette.Accent
		}
		ui.Textf("%02d", i+1).Style(style.Font("monospace"), style.FontSize(fz(10)), style.FontWeight(700), style.TextColor(col), style.Width(22))
		ui.Text(s.DisplayName()).Style(style.FontSize(fz(12.5)), style.FontWeight(600), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1))
		ui.Text(s.Artists).Style(style.FontSize(fz(10.5)), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Width(108), style.TextAlign(style.End))
	})
	row.Style(style.Hover(style.Background(style.Palette.SurfaceHover)))
	key := songClickKey(s, i)
	row.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 {
			a.rowPressed(key, func() { a.playListNow(songs, i) })
		}
	})
	row.ContextMenu(func(m *ui.Menu) {
		// 首页新歌速递不在评论入口的页面范围内：来源留空，菜单不出「评论」。
		a.songContextMenu(m, s, loved, i, "")
	})
}

func (a *App) openPlaylistAndPlay(id int64) {
	go func() {
		var d backend.SonglistDetail
		var err error
		a.withAPILimit(func() { d, err = a.API.SonglistDetail(id, 1, 100) })
		a.update(func() {
			if err != nil {
				return
			}
			a.playListNow(toPlayerSongs(d.Songs), 0)
		})
	}()
}

// homePagePad 是首页内容区的左右内边距。
const homePagePad = 28

// playlistGrid 是歌单卡片的自适应网格。标题区与元信息区固定高度，单行
// 标题不会把同排卡片的后续内容顶歪。
func (a *App) playlistGrid(lists []backend.SonglistSummary, cardMenu ...func(m *ui.Menu, pl backend.SonglistSummary)) {
	responsiveGrid(playlistCardMinW, playlistGridGapX, playlistGridGapY, func() {
		for i := range lists {
			a.playlistCard(lists[i], cardMenu...)
		}
	})
}

// responsiveGrid 用引擎原生的 auto-fill 轨道排卡片，等价 CSS 的
// repeat(auto-fill, minmax(minW, 1fr))：列数与卡宽都在布局期由引擎按网格
// 实际内容区算，缩放窗口、队列停靠栏开合只触发重排，不再整树重建视图；
// auto-fill 保留空轨道，末行卡片也不会被拉宽。
func responsiveGrid(minW, gapX, gapY float32, children func()) {
	ui.Box().Style(
		style.Width(style.Fill),
		style.Columns(style.RepeatAutoFill(style.Fr(1).Min(minW))),
		style.GapX(gapX),
		style.GapY(gapY),
	).Children(children)
}

// 歌单/榜单/搜索卡片网格的轨道参数：最小卡宽、列间距与行间距。列数与实际
// 卡宽由引擎的 auto-fill Grid 在布局期算（见 responsiveGrid）：末行保留空
// 轨道、卡片不会被拉宽，缩放窗口或开合停靠栏都只触发重排，不必重建视图。
const (
	playlistCardMinW = 172
	playlistGridGapX = 18
	playlistGridGapY = 24
)

// playlistCard 歌单卡片：封面 1:1，标题单行省略，播放次数紧贴标题下方。
// 文字区仍用固定高度，保证同排卡片的后续内容不会被长标题顶歪。
// cardMenu 让调用方给卡片追加右键菜单（如收藏页的「取消收藏」）。
func (a *App) playlistCard(pl backend.SonglistSummary, cardMenu ...func(m *ui.Menu, pl backend.SonglistSummary)) {
	card := ui.Column().Style(style.NoShrink(true), style.Gap(5)).Label(pl.Title)
	card.Children(func() {
		box := ui.Box().Style(style.Width(style.Fill), style.AspectRatio(1), style.Overflow(style.Clip), style.Radius(10), style.Background(style.Palette.SurfaceHover), hoverFade)
		box.Children(func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(Icons["note"]).Style(style.FontSize(fz(34)), style.TextColor(style.Palette.TextMuted), style.AlignSelf(style.Center))
			})
			if pl.Picurl != "" {
				a.coverImage(pl.Picurl)
			}
			// 悬停播放按钮
			play := ui.Box().Style(style.Position(style.Absolute), style.Bottom(8), style.Right(8), style.Radius(17), style.Background(style.RGBA(0, 0, 0, 0.55)), style.Align(style.Center), style.Justify(style.Center)).Style(style.Width(34), style.Height(34))

			// 悬停淡入而不是硬切（主项目 .card:hover .art .play 同一件事）。
			play.Style(style.Opacity(0), style.Hover(style.Opacity(1)), ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut}}))
			play.Children(func() {
				ui.Icon(Icons["play"]).Style(style.FontSize(fz(16)), style.TextColor(style.Hex("#ffffff")), style.AlignSelf(style.Center))
			})
			play.OnClick(func() {
				a.openPlaylistAndPlay(pl.ID)
			})
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(fz(18))).Children(func() {
			ui.Text(pl.Title).Style(style.FontSize(fz(12.5)), style.SingleLine(true), style.Ellipsis("…"))
		})
		sub := compactNumber(pl.Listennum) + " 次播放"
		ui.Box().Style(style.Width(style.Fill), style.Height(fz(16))).Children(func() {
			ui.Text(sub).Style(style.FontSize(fz(11)), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
		})
	})
	if len(cardMenu) > 0 && cardMenu[0] != nil {
		card.ContextMenu(func(m *ui.Menu) {
			cardMenu[0](m, pl)
		})
	}
	card.OnClick(func() {
		a.Router.Push("/playlist/" + strconv.FormatInt(pl.ID, 10))
	})
}

// ===== 我喜欢 / 每日 30 首 =====

func (a *App) likedView() {
	liked := a.PL.LikedCache()
	st := &a.liked
	st.source = "我喜欢"
	if len(liked) > 0 {
		st.songs = liked
	}
	sc := scrollState(&st.pageScroll)
	st.pageScroll = sc
	root := a.pageEnter(ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)))
	root.Children(func() {
		// 浮钮先建：点击落在本帧时，后面的 List 才能在同一帧消费滚动请求。
		// 定位钮要找「当前曲在显示列表里的行号」，包在只读搜索/排序信号的
		// Dynamic 里，过滤后定位仍落到显示行。
		if a.PL.LoggedIn() && len(liked) > 0 {
			atTop := func() bool { return sc.Y() <= 1 }
			atTopSig := a.listAtTopSignal(&st.listActionsAtTop, atTop)
			a.trackListAtTop(atTopSig, atTop)
			ui.Dynamic(func() {
				applySongView(st)
				a.songListActions(st.displaySongs(), atTopSig,
					func(idx int) { a.scrollSongListToRow(st, idx) },
					func() { a.scrollSongListToTop(st) })
			})
		}
		// 形变层先于滚动容器入树：Tester/无障碍按树序找文本时，形变标题
		// 排在歌曲行前面；绘制上它用 ZIndex(5) 盖在滚动内容上方。
		var dock func()
		if a.PL.LoggedIn() && len(liked) > 0 {
			dock = func() { a.stickyDockLayer(&st.sticky, sc, &st.view) }
		}
		a.stickyMorphLayer(&st.sticky, sc, "我喜欢", func() ui.Element {
			return virtualPlaylistCover("heart", stickyCoverSize)
		}, "我喜欢封面", stickyAvatarOpts{}, dock)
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
			if n := a.PL.LikedTotal(); n > 0 {
				meta = strconv.FormatInt(n, 10) + " 首"
			} else if len(liked) > 0 {
				meta = strconv.Itoa(len(liked)) + " 首"
			}
			var play func()
			if a.PL.LoggedIn() && len(liked) > 0 {
				play = func() { a.playFrom(st.displaySongs(), 0, st.source) }
			}
			head = a.virtualPlaylistHeader("我喜欢", meta, "heart", play, nil, &st.sticky)
			stickyDockGap(true)
			if !a.PL.LoggedIn() {
				ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(10), style.Padding(48)).Children(func() {
					ui.Text("登录后同步你收藏的音乐").Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted))
					plainBtn("去登录", func() { a.Router.Push("/login") })
				})
				return
			}
			if len(liked) == 0 {
				ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(48)).Children(func() {
					ui.Spinner()
				})
				return
			}
			// 列表子树包 Dynamic：打字/点排序只重建这里，不重建吸顶覆盖
			// 层里的输入框；非默认档或搜索有内容时关掉拖拽重排。
			ui.Dynamic(func() {
				st.songs = a.PL.LikedCache()
				applySongView(st)
				if st.view.isDefault() {
					a.enableSongReorder(st, func(rows []int, to int) { a.reorderLiked(st, rows, to) })
				} else {
					st.list.reorder = nil
					st.list.key = nil
				}
				a.songList(st, nil, func(i int) { a.playFrom(st.displaySongs(), i, st.source) })
			})
		})
		a.measureStickyHead(head, sv, sc, &st.sticky)
	})
}

func (a *App) dailyView() {
	st := &a.daily
	st.source = "每日 30 首"
	a.ensureDaily()
	sc := scrollState(&st.pageScroll)
	st.pageScroll = sc
	root := a.pageEnter(ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)))
	root.Children(func() {
		var dock func()
		if len(st.songs) > 0 {
			dock = func() { a.stickyDockLayer(&st.sticky, sc, &st.view) }
		}
		a.stickyMorphLayer(&st.sticky, sc, "每日 30 首", func() ui.Element {
			return virtualPlaylistCover("daily", stickyCoverSize)
		}, "每日 30 首封面", stickyAvatarOpts{}, dock)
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
			var play func()
			if len(st.songs) > 0 {
				meta = strconv.Itoa(len(st.songs)) + " 首"
				play = func() { a.playFrom(st.displaySongs(), 0, st.source) }
			}
			head = a.virtualPlaylistHeader("每日 30 首", meta, "daily", play, nil, &st.sticky)
			stickyDockGap(len(st.songs) > 0)
			if st.err != "" {
				ui.Text(st.err).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted), style.Padding(24))
				return
			}
			if len(st.songs) == 0 {
				ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(48)).Children(func() { ui.Spinner() })
				return
			}
			// 列表子树包 Dynamic：打字与点排序只重建列表，不重建吸顶
			// 覆盖层里的输入框（见 songview.go）。
			ui.Dynamic(func() {
				applySongView(st)
				a.songList(st, nil, func(i int) { a.playFrom(st.displaySongs(), i, st.source) })
			})
		})
		a.measureStickyHead(head, sv, sc, &st.sticky)
	})
}

func (a *App) ensureDaily() {
	st := &a.daily
	if st.loaded || st.loading {
		return
	}
	st.loading = true
	go func() {
		var d backend.SonglistDetail
		var err error
		a.withAPILimit(func() { d, err = a.API.RecommendDaily() })
		a.update(func() {
			st.loading = false
			st.loaded = true
			if err != nil {
				st.err = err.Error()
				return
			}
			st.songs = toPlayerSongs(d.Songs)
		})
	}()
}

// ===== 猜你喜欢 =====

type guessState struct {
	autoStarted bool
}

// guessView 是猜你喜欢无限电台的主舞台。电台状态在 player 里，页面只读：
// 离开再回来不会重开一轮；「换一批」是唯一主动换歌的入口，已播的歌可以
// 用「上一首」回听。
func (a *App) guessView() {
	st := &a.guess
	if !st.autoStarted {
		st.autoStarted = true
		// 自动开台要写 queueOpen 信号（startRadioFromUI）。在视图体里写
		// 信号会让正在建的这个视图自己再醒一次，mygo 也会报「在组件体 /
		// memo / effect 运行中写信号」。挪进定时器：它与事件处理器同一
		// 口径（untracked、可以写），开台时机仍然只差一帧。
		ui.Current().After(0, func() {
			if !a.PL.RadioActive() && !a.PL.RadioLoading() {
				a.startRadioFromUI(true)
			}
		})
	}

	cur, hasCur := a.PL.Current()
	active := a.PL.RadioActive()
	busy := a.PL.RadioLoading()
	artURL := ""
	if active && hasCur {
		artURL = a.songCoverURL(cur, 500)
	}

	a.pageEnter(ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(28, 32, 32, 32), style.Gap(18), style.Align(style.Center))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.MaxWidth(680), style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Text("∞").Style(style.FontSize(fz(17)), style.FontWeight(800), style.TextColor(style.Palette.Accent))
			ui.Text("无限电台").Style(style.FontSize(fz(15)), style.FontWeight(800), style.TextColor(style.Palette.Accent))
			ui.Spacer()
			if busy {
				ui.Text("正在续上下一轮…").Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.TextMuted))
			} else if active {
				ui.Text("自动续批 · 可回听上一首").Style(style.FontSize(fz(11.5)), style.TextColor(style.Palette.TextMuted))
			}
		})

		ui.Spacer()
		stage := ui.Column().Style(style.Width(520), style.MaxWidth(640), style.Align(style.Center), style.Gap(14))
		stage.Children(func() {
			cover := ui.Box().Style(style.Width(252), style.Height(252)).Style(style.Radius(20), style.Overflow(style.Clip), style.Background(style.Palette.SurfaceHover), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 48, Spread: 0, Color: style.RGBA(0, 0, 0, 0.22)}))
			cover.Children(func() {
				if !active {
					a.radioIdleCover(fz(92))
				} else {
					ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Text("∞").Style(style.FontSize(fz(92)), style.FontWeight(800), style.TextColor(style.Palette.Accent))
					})
				}
				if artURL != "" {
					a.coverImage(artURL)
				}
			})

			title := "猜你喜欢"
			sub := "按你的口味持续播放"
			if active && hasCur {
				title = cur.DisplayName()
				sub = cur.Artists
				if cur.Album != "" {
					sub += " · " + cur.Album
				}
			} else if busy {
				title = "正在为你取歌…"
				sub = "约 5 首一轮，播到第五首自动续批"
			} else if e := a.PL.RadioError(); e != "" {
				sub = e
			}
			ui.Text(title).Style(style.FontSize(fz(27)), style.FontWeight(800), style.SingleLine(true), style.Ellipsis("…"))
			ui.Text(sub).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"))

			ui.Row().Style(style.Align(style.Center), style.Gap(10), style.Margin(4, 0, 0, 0)).Children(func() {
				if !active {
					primaryBtn("开始电台", func() { a.startRadioFromUI(true) })
				} else {
					label := "播放"
					if a.PL.Playing() {
						label = "暂停"
					}
					primaryBtn(label, func() { a.PL.PlayOrPause() })
					if a.PL.CanPrev() {
						plainBtn("上一首", func() { a.PL.Prev() })
					}
					plainBtn("下一首", func() { a.PL.Next(false) })
					if hasCur {
						love := "收藏"
						if a.PL.IsLoved(cur.Mid) {
							love = "已收藏"
						}
						plainBtn(love, func() { a.PL.ToggleLove(cur) })
					}
				}
				plainBtn("换一批", func() { a.startRadioFromUI(true) })
			})
		})
		ui.Spacer()
	})
}

// ===== 歌单详情 =====

type playlistState struct {
	loaded      bool
	loading     bool
	err         string
	info        backend.SonglistSummary
	creator     backend.Creator
	songs       []player.Song
	total       int64
	hasMore     bool
	page        int
	faved       bool
	favKnown    bool
	expanded    bool
	loadingMore bool
	prefetching bool
	// prefetchTried 本轮加载已尝试过后台补齐：失败也不重试，退回滚动翻页。
	prefetchTried bool
	// viewPrefetchTried 本轮加载已因列表内搜索/排序触发过后台补齐：拉不齐
	// 就按已加载部分排序，不反复重试。
	viewPrefetchTried bool
	list              songListState
	scroll            *ui.ScrollState
	// listRect/scrollRect 是上一帧布局里内层列表与外层滚动视口的窗口盒：
	// 「定位到正在播放」用它直接算目标偏移，给持久 ScrollState 做缓动。
	listRect   ui.Rect
	scrollRect ui.Rect
	scrollAnim listScrollAnim
	// reveal/revealRow 是「定位到正在播放」的一次性请求。整页滚动由外层
	// Scroll 接管，内层 List 自己不会滚，所以只能让目标行在下一趟 build 时
	// 调 ScrollIntoView；发完即清，否则用户再也滚不开这一行。
	reveal    bool
	revealRow int
	// listActionsAtTop 是右下角浮钮的「是否在顶部」布尔信号：只在布尔翻转时
	// 写它，偏移逐帧变化不重挂按钮节点（见 listactions.go: trackListAtTop）。
	listActionsAtTop *ui.Signal[bool]
	// sticky 是页头→吸顶条的连续形变状态（见 stickybar.go）。
	sticky stickyMorph
}

func (a *App) playlistView(id int64) {
	if a.playlist == nil {
		a.playlist = map[int64]*playlistState{}
	}
	st := getOrCreatePage(a.playlist, &a.playlistRec, id, func() *playlistState { return &playlistState{} })
	a.ensurePlaylist(st, id)
	// 歌单页的右键菜单带「评论」，浮窗顶部的播放来源也从这里取。
	st.list.source = pageSource("歌单", st.info.Title)

	root := a.pageEnter(ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)))
	root.Children(func() {
		// 滚动状态懒建：这一段先于下面的 ScrollView 跑，首次进入本页时
		// st.scroll 还是 nil。
		sc := scrollState(&st.scroll)
		var headEl ui.Element
		// 浮钮先建：点击落在本帧时，后面铺开的行才能在同一帧挂上
		// ScrollIntoView 请求。
		if st.err == "" && st.info.Title != "" && len(st.songs) > 0 {
			a.advanceScrollTo(&st.scrollAnim, sc)
			atTop := func() bool { return sc.Y() <= 1 }
			atTopSig := a.listAtTopSignal(&st.listActionsAtTop, atTop)
			a.trackListAtTop(atTopSig, atTop)
			// 定位钮要找「当前曲在显示列表里的行号」：包在只读搜索/排序
			// 信号的 Dynamic 里，过滤/排序后定位仍落到显示行（行号即显示
			// 行下标，listRect 量的是显示列表的布局盒）。
			ui.Dynamic(func() {
				applySongView(&st.list)
				a.songListActions(st.list.displaySongs(), atTopSig,
					func(idx int) {
						if idx < 0 {
							return
						}
						// ScrollIntoView 的平滑动画挂在当帧的滚动容器节点上，
						// 视图重建就丢了；算好目标偏移，交给持久 ScrollState。
						if st.listRect.H > 0 && st.scrollRect.H > 0 {
							rowY := st.listRect.Y + float32(idx)*songRowHeight
							to := sc.Y() + rowY - st.scrollRect.Y - (st.scrollRect.H-songRowHeight)/2
							if to < 0 {
								to = 0
							}
							// 不在这里按当前 MaxY 夹紧：布局后内容高度可能还在变化，
							// 提前夹紧会停在旧上限；ScrollState.ScrollTo 会按布局后的
							// 真实上限夹好。
							st.scrollAnim = listScrollAnim{active: true, from: float64(sc.Y()), to: float64(to), start: ui.Current().Now()}
							a.animationFrame()
							return
						}
						st.reveal, st.revealRow = true, idx
					},
					func() {
						st.scrollAnim = listScrollAnim{active: true, from: float64(sc.Y()), to: 0, start: ui.Current().Now()}
						a.animationFrame()
					})
			})
		}
		if st.err == "" && st.info.Title != "" {
			// 与其它四个页面一致：没有歌曲时不出搜索/排序控件与 36 高占位。
			var dock func()
			if len(st.songs) > 0 {
				dock = func() { a.stickyDockLayer(&st.sticky, sc, &st.list.view) }
			}
			a.stickyMorphLayer(&st.sticky, sc, st.info.Title, func() ui.Element {
				box := ui.Box().Style(style.Width(stickyCoverSize), style.Height(stickyCoverSize), style.NoShrink(true), style.Radius(14), style.Overflow(style.Clip), style.Background(style.Palette.SurfaceHover), style.Align(style.Center), style.Justify(style.Center))
				box.Children(func() {
					ui.Icon(Icons["note"]).Style(style.FontSize(fz(48)), style.TextColor(style.Palette.TextMuted), style.AlignSelf(style.Center))
					if st.info.Picurl != "" {
						a.coverImage(st.info.Picurl)
					}
				})
				return box
			}, "歌单封面", stickyAvatarOpts{}, dock)
		}
		sv := ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20, 24, 24, 24)).TrackScroll(sc)
		ui.Effect(func() {
			sv.Size().Get()
			ui.Current().Size().Get()
			if b := sv.Bounds(); b.H > 0 {
				st.scrollRect = b
				st.list.viewport = b.H
			}
		})
		sv.Children(func() {
			if st.err != "" {
				ui.Text(st.err).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted))
				return
			}
			if st.info.Title == "" {
				ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(48)).Children(func() { ui.Spinner() })
				return
			}
			// 头部：封面/标题由 stickyMorphLayer 从页头原位连续形变进吸顶条，
			// 这里留同尺寸占位；meta/简介/按钮随展开进度淡出。
			headEl = ui.Row().Style(style.Width(style.Fill), style.Gap(20), style.Align(style.Start)).Children(func() {
				stickyCoverSlot()
				ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(8)).Children(func() {
					stickyTitleSlot()
					metaCol := ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Style(a.stickyFade(&st.sticky))
					metaCol.Children(func() {
						created := a.isCreatedPlaylist(id)
						meta := ""
						if !created {
							meta = st.creator.Nick
							if meta == "" {
								meta = st.info.Nickname
							}
						}
						if n := st.info.Songnum; n > 0 {
							if meta != "" {
								meta += " · "
							}
							meta += strconv.FormatInt(n, 10) + " 首"
						}
						ui.Text(meta).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted))
						if st.info.Desc != "" {
							lines := 2
							toggle := "展开"
							if st.expanded {
								lines = 0
								toggle = "收起"
							}
							body := ui.Text(st.info.Desc).Style(style.FontSize(fz(12.5)), style.TextColor(style.Palette.TextMuted))
							if lines > 0 {
								body = body.Style(style.MaxLines(lines), style.Ellipsis("…"))
							}
							linkButton(toggle, func() {
								st.expanded = !st.expanded
								a.invalidate()
							})
						}
						ui.Row().Style(style.Gap(8), style.Margin(4, 0, 0, 0)).Children(func() {
							primaryBtn("播放全部", func() { a.playFrom(st.list.displaySongs(), 0, st.list.source) })
							// 自建歌单不显示收藏按钮：收藏是收藏别人的歌单。
							if !a.isCreatedPlaylist(id) {
								favLabel := "收藏歌单"
								if st.faved {
									favLabel = "已收藏"
								}
								plainBtn(favLabel, func() { a.togglePlaylistFav(st, id) })
							}
						})
					})
				})
			})

			// 列表内搜索/排序控件的占位：控件画在吸顶覆盖层里随 p 插值，
			// 这里留同高占位，替换掉原来的 16 高空盒；没有歌曲时不出控件。
			stickyDockGap(len(st.songs) > 0)

			// 歌曲行：整页滚动（原版行为），触底翻页
			//
			// 行必须交给 ui.List 铺：拖拽换序是列表自己消费 ListState.Reorder 的，
			// 拿 Column 直接循环 songRow 的话回调挂上了也永远不会被调用（自建歌单
			// 「拖不动」就是这么来的）。不给 List 尺寸，它就和原来的 Column 一样
			// 按全部行的高度撑开，滚动仍由整页的 Scroll 负责。
			//
			// 末尾那段 Padding 是落点：无尺寸列表的底边就是最后一行的底边，指针压
			// 在那条线上已经算列表外，「拖到最后一首之后」会被判成丢在外面。
			//
			// 列表内搜索/排序：整个列表子树包在 Dynamic 里，只读搜索词与
			// 排序档两个信号——打字与点排序只重建列表，不重建吸顶覆盖层
			// 里的输入框（输入法组字不被打断）。所有操作都作用在显示列表
			// 上，过滤/排序态下的删除/定位先映射回原始下标（见 songview.go）。
			ui.Dynamic(func() {
				st.list.songs = st.songs
				applySongView(&st.list)
				reveal := -1
				if st.reveal {
					reveal, st.reveal = st.revealRow, false
				}
				display := st.list.displaySongs()
				if a.canReorderPlaylist(st, id) && st.list.view.isDefault() {
					a.enableSongReorder(&st.list, func(rows []int, to int) { a.reorderCreatedPlaylist(st, id, rows, to) })
				} else {
					st.list.list.reorder = nil
					st.list.list.key = nil
				}
				// 只有自建歌单才有「从歌单删除」；非自建歌单传 nil，菜单不会
				// 因为空追加项多出一条分隔线。删除拿到的是显示行下标，先映射
				// 回原始下标再删，否则过滤/排序后会删错歌。
				var extraMenu func(m *ui.Menu, s player.Song, row int)
				if a.isCreatedPlaylist(id) {
					extraMenu = func(m *ui.Menu, s player.Song, row int) {
						m.Item("从歌单删除").OnClick(func() {
							a.deleteFromPlaylist(st, st.list.originalIndex(row), s)
						})
					}
				}
				// 打开页面时用户歌单可能还没同步上来（冷启动直接进歌单页），
				// ensurePlaylist 那会儿认不出自建歌单；认出后在这里补一次。
				if a.isCreatedPlaylist(id) && st.loaded && st.hasMore && !st.prefetching && !st.loadingMore && !st.prefetchTried {
					st.prefetching, st.prefetchTried = true, true
					go a.prefetchPlaylistPages(st, id, st.page+1)
				}
				// 非自建歌单还有页没拉完时，选了非默认排序或输入搜索就后台
				// 拉齐剩余页（拉齐前按已加载部分排序，拉不齐不报错中断）。
				// 只尝试一次：失败后停在已加载部分，不因重建反复重试。
				if !a.isCreatedPlaylist(id) && st.loaded && st.hasMore && !st.prefetching && !st.loadingMore && !st.viewPrefetchTried && !st.list.view.isDefault() {
					st.viewPrefetchTried = true
					st.prefetching = true
					go a.prefetchPlaylistPages(st, id, st.page+1)
				}
				if len(display) == 0 && st.list.viewRows != nil {
					// 过滤后一首都不剩：给出明确提示，不再走列表。
					ui.Text("没有匹配的歌曲").Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted), style.Padding(24))
					return
				}
				songsKey := songListKey
				lst := ui.List(display, songsKey, func(s player.Song, r ui.ListRow) {
					// 行函数构造时只读一次行号：列表本身负责行的复用，这里
					// 不需要订阅索引信号，用 Untrack 标明是故意的。
					idx := ui.Untrack(func() int { return r.Index() })
					row := a.songRow(&st.list, idx, nil, extraMenu)
					// The row keeps the press on the list's own row node, so the
					// list still hears the click and the double click. Pairing the
					// two clicks by time survives a rebuild between them.
					el := r.Element()
					el.OnPointer(func(ev ui.PointerEvent) {
						if ev.Kind == ui.PointerPress && ev.Button == 0 {
							a.rowPressed(songClickKey(s, idx), func() { a.playFrom(display, idx, st.list.source) })
						}
					})
					a.keepPress(el)
					if idx == reveal {
						row.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Center, Animation: &ui.Smooth})
					}
				})
				lst.OnActivate(func(s player.Song) {
					if a.rowActivatedRecently() {
						return
					}
					key := songListKey(s)
					if key == "" {
						return
					}
					for i := range display {
						if songListKey(display[i]) == key {
							a.playFrom(display, i, st.list.source)
							return
						}
					}
				})
				lst.Style(style.Width(style.Fill), style.Padding(0, 0, 24, 0)).RowHeight(songRowHeight).TrackScroll(st.list.list.state())
				if st.list.list.reorder != nil {
					lst.Reorder(st.list.list.reorder)
				}
				ui.Effect(func() {
					lst.Size().Get()
					if b := lst.Bounds(); b.H > 0 {
						st.listRect = b
					}
				})
				if st.loadingMore {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(14)).Children(func() { ui.Spinner() })
				}

				// 接近底部：翻页（后台补齐期间不重复拉）。滚动位置
				// 在这里读一次就够（重建会再读），Untrack 说明是故意的。
				if st.hasMore && !st.loadingMore && !st.prefetching && ui.Untrack(func() bool {
					max := st.scroll.MaxY()
					return max > 0 && st.scroll.Y() >= max-300
				}) {
					st.loadingMore = true
					st.page++
					go a.loadPlaylistPage(st, id, st.page)
				}
			})
		})
		if headEl.Valid() && st.err == "" && st.info.Title != "" {
			a.measureStickyHead(headEl, sv, sc, &st.sticky)
		}
	})
}

func (a *App) ensurePlaylist(st *playlistState, id int64) {
	if st.loaded || st.loading {
		return
	}
	st.loading = true
	st.page = 1
	// 重载时复位搜索/排序触发的补齐标记：带着排序重载后仍要能拉齐剩余页。
	st.viewPrefetchTried = false
	// 自建歌单后台补齐期间，禁止滚动翻页重复拉同一页。
	prefetchAll := a.isCreatedPlaylist(id)
	st.prefetching = prefetchAll
	st.prefetchTried = prefetchAll
	go func() {
		var d backend.SonglistDetail
		var err error
		a.withAPILimit(func() { d, err = a.API.SonglistDetail(id, 1, 100) })
		if err != nil {
			a.update(func() {
				st.loading = false
				st.loaded = true
				st.prefetching = false
				st.err = err.Error()
			})
			return
		}
		// 非自建歌单要查收藏态：调 /songlist/fav/check 拿已收藏 ID 集合。
		var favIDs []int64
		if !a.isCreatedPlaylist(id) {
			a.withAPILimit(func() { favIDs, _ = a.API.SonglistFavCheck() })
		}
		a.update(func() {
			st.loading = false
			st.loaded = true
			st.prefetching = prefetchAll
			st.info = d.Info
			st.creator = d.Creator
			st.songs = toPlayerSongs(d.Songs)
			st.total = d.Total
			st.hasMore = d.Hasmore != 0
			st.list.songs = st.songs
			st.favKnown = true
			for _, fid := range favIDs {
				if fid == id {
					st.faved = true
					break
				}
			}
		})
		// 自建歌单要支持重排，而后端 SeqSonglist 要求一次提交全部歌曲：
		// 只提交当前页会打乱未提交歌曲的顺序。这里在后台把剩余页拉齐，
		// 拉完后 hasMore 置 false，拖拽随之开启。
		if prefetchAll {
			a.prefetchPlaylistPages(st, id, 2)
		}
	}()
}

// prefetchPlaylistPages 从 page 起把歌单剩余页拉齐（调用方已置 prefetching）。
// 中途失败就停在那里：hasMore 留着，滚动翻页仍可继续，拖拽则保持关闭——
// 列表没拉齐时全量重排会打乱没提交的那部分。
func (a *App) prefetchPlaylistPages(st *playlistState, id int64, page int) {
	for {
		var more backend.SonglistDetail
		var err error
		a.withAPILimit(func() { more, err = a.API.SonglistDetail(id, page, 100) })
		if err != nil || len(more.Songs) == 0 {
			break
		}
		a.update(func() {
			st.songs = append(st.songs, toPlayerSongs(more.Songs)...)
			st.list.songs = st.songs
			st.hasMore = more.Hasmore != 0
			st.page = page
		})
		if more.Hasmore == 0 {
			break
		}
		page++
	}
	a.update(func() { st.prefetching = false })
}

func (a *App) loadPlaylistPage(st *playlistState, id int64, page int) {
	go func() {
		var d backend.SonglistDetail
		var err error
		a.withAPILimit(func() { d, err = a.API.SonglistDetail(id, page, 100) })
		a.update(func() {
			st.loadingMore = false
			if err != nil {
				return
			}
			st.songs = append(st.songs, toPlayerSongs(d.Songs)...)
			st.hasMore = d.Hasmore != 0
			st.list.songs = st.songs
		})
	}()
}

func (a *App) togglePlaylistFav(st *playlistState, id int64) {
	target := !st.faved
	st.faved = target
	go func() {
		var err error
		a.withAPILimit(func() { err = a.API.SonglistFav(id, target) })
		a.update(func() {
			if err != nil {
				st.faved = !target
			} else {
				// 收藏态变化后作废「收藏的歌单」缓存
				a.favLists.loaded = false
			}
		})
	}()
}

// deleteFromPlaylist 乐观删除歌单内歌曲：先从本地切片移除，后端失败时整页重载。
func (a *App) deleteFromPlaylist(st *playlistState, idx int, s player.Song) {
	if idx < 0 || idx >= len(st.songs) {
		return
	}
	// 乐观删除：立刻从 UI 移除
	st.songs = append(st.songs[:idx], st.songs[idx+1:]...)
	st.list.songs = st.songs
	if st.total > 0 {
		st.total--
	}
	if st.info.Songnum > 0 {
		st.info.Songnum--
	}
	go func() {
		var err error
		a.withAPILimit(func() {
			err = a.API.SonglistDelSong(st.info.DirID, st.info.ID, s.SongID, s.SongType)
		})
		a.update(func() {
			if err != nil {
				// 后端失败：标记重载，下次渲染时拉最新状态
				st.loaded = false
				st.songs = nil
				st.list.songs = nil
				st.prefetchTried = false
				st.viewPrefetchTried = false
				a.pendingToast = "删除失败：" + err.Error()
			} else {
				a.pendingToast = "已从歌单删除"
			}
		})
	}()
}

// ===== 搜索 =====

const (
	searchTabSongs = iota
	searchTabSingers
	searchTabAlbums
	searchTabSonglists
	searchTabCount

	searchPageSize = 30
	// 歌手/专辑卡与歌单卡同一套自适应网格：只定最小宽度，实际卡宽按
	// 当前内容区均分，避免固定 150 宽在右侧留下一条空洞。
	searchCardMinWidth = 150
	searchCardGapX     = 16
)

// searchTabData 是单个分类的结果。分页游标各存一份，切换标签不会串页。
type searchTabData struct {
	loaded      bool
	loading     bool
	loadingMore bool
	err         string
	page        int
	total       int64
	nextpage    int64
	songs       []player.Song
	singers     []backend.SearchSinger
	albums      []backend.SearchAlbum
	songlists   []backend.SonglistSummary
}

func (st *searchState) tabSig() *ui.Signal[int] {
	if st.tab == nil {
		st.tab = ui.NewSignal(0)
	}
	return st.tab
}

type searchState struct {
	kw         string
	requestSeq uint64
	tab        *ui.Signal[int] // 0 歌曲 1 歌手 2 专辑 3 歌单
	loadedTab  int             // 已触发过加载的标签；-1 表示需要重新加载
	tabs       [searchTabCount]searchTabData
	hot        []string
	hotLoaded  bool
	list       songListState
}

func (a *App) searchView(kw string) {
	st := &a.search
	if kw != st.kw {
		// The Watch in View resets this page for the new keyword before the
		// frame that shows it; if a build wins the race, show nothing.
		return
	}
	if kw == "" && !st.hotLoaded {
		st.hotLoaded = true
		go func() {
			var hot []string
			var err error
			a.withAPILimit(func() { hot, err = a.API.SearchHotkey() })
			a.update(func() {
				if err == nil {
					st.hot = hot
				}
			})
		}()
	}

	a.pageEnter(ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20, 24, 24, 24), style.Gap(14))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
			ui.Text("搜索").Style(style.FontSize(fz(24)), style.FontWeight(800))
			ui.Spacer()
			ui.Tabs(st.tabSig(), "歌曲", "歌手", "专辑", "歌单")
		})
		if st.kw == "" {
			// 热搜词
			if len(st.hot) > 0 {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8)).Children(func() {
					for _, h := range st.hot {
						hk := h
						chip := ui.ButtonBase().Style(style.Padding(4, 12), style.Radius(999), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Hover(style.Background(style.Palette.SurfaceHover)))
						chip.Children(func() { ui.Text(hk).Style(style.FontSize(fz(12.5))) })
						chip.OnClick(func() {
							a.openSearch(hk)
						})
					}
				})
			} else {
				ui.Text("输入关键词搜索").Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted), style.Padding(24))
			}
			return
		}
		// 标签信号由根 Dynamic 跟踪（app.go 里 a.search.tab），切换标签会
		// 重建整个视图；这里只需要这一次的值挑选分支，显式 Untrack，免得
		// 被 mygo 报成「reads a signal outside any binding」。
		tab := ui.Untrack(func() int { return st.tabSig().Get() })
		if st.loadedTab != tab {
			st.loadedTab = tab
			a.ensureSearchTab(st, tab)
		}
		sd := &st.tabs[tab]
		if sd.err != "" {
			ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
				ui.Text(sd.err).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted))
				linkButton("重试", func() {
					sd.err = ""
					st.loadedTab = -1
					a.invalidate()
				})
			})
			return
		}
		if sd.loading && !sd.loaded {
			ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(48)).Children(func() { ui.Spinner() })
			return
		}
		switch tab {
		case searchTabSongs:
			st.list.songs = sd.songs
			st.list.loading = sd.loading
			st.list.err = sd.err
			a.songList(&st.list, nil,
				func(i int) {
					// 搜索结果是临时列表：双击只立即播放这一首，不把整页
					// 结果塞进队列，原来的播放队列保持不动。
					a.PL.PlayNow(sd.songs[i])
				})
		default:
			a.searchResultGrid(st, tab)
		}
	})
}

func (a *App) resetSearch(kw string) {
	st := &a.search
	st.kw = kw
	st.requestSeq++
	st.loadedTab = -1
	st.tabs = [searchTabCount]searchTabData{}
	st.list = songListState{}
	st.tabSig().Set(0)
	// 同一路径只换查询参数时，路由复用同一个页面，不会重建正文；而
	// searchView 是按建页时读到的 kw 取结果的，必须让外层视图重建一次，
	// 新关键词才会真的去搜。
	a.invalidate()
}

// searchResultGrid 渲染歌手/专辑/歌单三块卡片结果，并负责触底之外的
// 「加载更多」。歌曲仍走虚拟列表，不套这层滚动容器。
func (a *App) searchResultGrid(st *searchState, tab int) {
	sd := st.tabs[tab]
	empty := map[int]string{
		searchTabSingers:   "没有找到相关歌手",
		searchTabAlbums:    "没有找到相关专辑",
		searchTabSonglists: "没有找到相关歌单",
	}[tab]

	ui.ScrollView().Style(style.Grow(1), style.Width(style.Fill), style.Padding(20, 24, 24, 24)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(16)).Children(func() {
			switch tab {
			case searchTabSingers:
				if len(sd.singers) == 0 {
					ui.Text(empty).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted), style.Padding(24))
					return
				}
				responsiveGrid(searchCardMinWidth, searchCardGapX, playlistGridGapY, func() {
					for i := range sd.singers {
						a.searchSingerCard(sd.singers[i])
					}
				})
			case searchTabAlbums:
				if len(sd.albums) == 0 {
					ui.Text(empty).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted), style.Padding(24))
					return
				}
				responsiveGrid(searchCardMinWidth, searchCardGapX, playlistGridGapY, func() {
					for i := range sd.albums {
						a.searchAlbumCard(sd.albums[i])
					}
				})
			default:
				if len(sd.songlists) == 0 {
					ui.Text(empty).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted), style.Padding(24))
					return
				}
				a.playlistGrid(sd.songlists)
			}
			if sd.nextpage > 0 {
				if sd.loadingMore {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(14)).Children(func() { ui.Spinner() })
				} else {
					linkButton("加载更多", func() {
						a.loadSearchPage(st, tab, sd.page+1)
					})
				}
			}
		})
	})
}

// searchSingerCard 歌手卡：圆形头像 + 名称 + 歌曲数，落点是歌手页。
func (a *App) searchSingerCard(g backend.SearchSinger) {
	name := strings.TrimSpace(stripSearchHighlight(g.Name))
	if name == "" {
		name = "歌手"
	}
	card := ui.Column().Style(style.NoShrink(true), style.Gap(6))
	card.Children(func() {
		// 卡宽由 grid 轨道在布局期决定；正方形头像给一个足够大的圆角，
		// 引擎按边长一半 clamp，视觉仍是正圆。
		box := ui.Box().Style(style.Width(style.Fill), style.AspectRatio(1), style.Overflow(style.Clip), style.Radius(999), style.Background(style.Palette.SurfaceHover), hoverFade)
		box.Children(func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(Icons["user"]).Style(style.FontSize(fz(34)), style.TextColor(style.Palette.TextMuted), style.AlignSelf(style.Center))
			})
			if url := singerPicURL(g.Mid, g.Pic); url != "" {
				a.coverImage(url)
			}
		})
		ui.Text(name).Style(style.FontSize(fz(12.5)), style.SingleLine(true), style.Ellipsis("…"))
		sub := ""
		if g.SongNum > 0 {
			sub = strconv.FormatInt(g.SongNum, 10) + " 首"
		}
		ui.Text(sub).Style(style.FontSize(fz(11)), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
	})
	card.OnClick(func() {
		if g.Mid != "" {
			a.Router.Push("/singer/" + g.Mid + "?name=" + url.QueryEscape(name))
		}
	})
}

// searchAlbumCard 专辑卡：方形封面 + 名称 + 歌手/发行时间，落点是专辑页。
func (a *App) searchAlbumCard(al backend.SearchAlbum) {
	name := strings.TrimSpace(stripSearchHighlight(al.Name))
	if name == "" {
		name = "专辑"
	}
	pic := strings.TrimSpace(al.Pic)
	if strings.HasPrefix(pic, "http:") {
		pic = "https:" + strings.TrimPrefix(pic, "http:")
	}
	if pic == "" {
		pic = coverURL("", al.Mid, 300)
	}
	card := ui.Column().Style(style.NoShrink(true), style.Gap(6))
	card.Children(func() {
		box := ui.Box().Style(style.Width(style.Fill), style.AspectRatio(1), style.Overflow(style.Clip), style.Radius(10), style.Background(style.Palette.SurfaceHover), hoverFade)
		box.Children(func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(Icons["note"]).Style(style.FontSize(fz(34)), style.TextColor(style.Palette.TextMuted), style.AlignSelf(style.Center))
			})
			if pic != "" {
				a.coverImage(pic)
			}
		})
		ui.Text(name).Style(style.FontSize(fz(12.5)), style.SingleLine(true), style.Ellipsis("…"), style.LineHeight(1.35))
		ui.Text(joinParts(stripSearchHighlight(al.Singer), al.TimePublic)).
			Style(style.FontSize(fz(11)), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
	})
	card.OnClick(func() {
		if al.Mid != "" {
			a.Router.Push("/album/" + al.Mid + "?name=" + url.QueryEscape(name))
		}
	})
}

// ensureSearchTab 首次切到某个分类时拉第一页；各分类独立缓存。
func (a *App) ensureSearchTab(st *searchState, tab int) {
	sd := &st.tabs[tab]
	if sd.loaded || sd.loading {
		return
	}
	if a.API == nil {
		sd.err = "后端未连接"
		return
	}
	sd.loading = true
	kw := st.kw
	seq := st.requestSeq
	go func() {
		var res backend.SearchResults
		var err error
		a.withAPILimit(func() { res, err = a.API.Search(kw, tab, 1, searchPageSize) })
		a.update(func() {
			if st.requestSeq != seq || st.kw != kw {
				return
			}
			sd.loading = false
			if err != nil {
				sd.err = err.Error()
				return
			}
			sd.loaded = true
			sd.page = 1
			applySearchResults(sd, tab, res, false)
			if tab == searchTabSongs {
				st.list.songs = sd.songs
				st.list.fetching = false
			}
		})
	}()
}

// loadSearchPage 追加下一页。分页请求不能改动 kw 的代际号，否则会把
// 其它分类已经发起的首屏请求误判成过期。
func (a *App) loadSearchPage(st *searchState, tab, page int) {
	sd := &st.tabs[tab]
	if page <= sd.page || sd.loadingMore {
		return
	}
	if a.API == nil {
		return
	}
	sd.loadingMore = true
	kw := st.kw
	seq := st.requestSeq
	go func() {
		var res backend.SearchResults
		var err error
		a.withAPILimit(func() { res, err = a.API.Search(kw, tab, page, searchPageSize) })
		a.update(func() {
			if st.requestSeq != seq || st.kw != kw {
				return
			}
			sd.loadingMore = false
			if tab == searchTabSongs {
				st.list.fetching = false
			}
			if err != nil {
				return
			}
			sd.page = page
			applySearchResults(sd, tab, res, true)
			if tab == searchTabSongs {
				st.list.songs = sd.songs
			}
		})
	}()
}

// applySearchResults 把一页响应写回对应分类。
func applySearchResults(sd *searchTabData, tab int, res backend.SearchResults, appendMode bool) {
	switch tab {
	case searchTabSingers:
		if appendMode {
			sd.singers = append(sd.singers, res.Singer...)
		} else {
			sd.singers = res.Singer
		}
	case searchTabAlbums:
		if appendMode {
			sd.albums = append(sd.albums, res.Album...)
		} else {
			sd.albums = res.Album
		}
	case searchTabSonglists:
		if appendMode {
			sd.songlists = append(sd.songlists, res.Songlists...)
		} else {
			sd.songlists = res.Songlists
		}
	default:
		songs := toPlayerSongs(res.Song)
		for i := range songs {
			songs[i].Name = stripSearchHighlight(songs[i].Name)
			songs[i].Title = stripSearchHighlight(songs[i].Title)
			songs[i].Artists = stripSearchHighlight(songs[i].Artists)
			songs[i].Album = stripSearchHighlight(songs[i].Album)
			for j := range songs[i].Singers {
				songs[i].Singers[j].Name = stripSearchHighlight(songs[i].Singers[j].Name)
			}
		}
		if appendMode {
			sd.songs = append(sd.songs, songs...)
		} else {
			sd.songs = songs
		}
	}
	sd.total = res.TotalNum
	sd.nextpage = res.Nextpage
}

// stripSearchHighlight 去掉上游 highlight=1 在名称里插的 <em> 标签。
// UI 文本按纯文本绘制，不去掉会把标签原样显示出来。
func stripSearchHighlight(s string) string {
	if !strings.Contains(s, "<") {
		return s
	}
	s = strings.ReplaceAll(s, "<em>", "")
	s = strings.ReplaceAll(s, "</em>", "")
	return s
}
