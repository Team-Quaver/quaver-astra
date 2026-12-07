package appui

import (
	"fmt"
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
		a.Win.Update(func() {
			fn()
			a.dirty.Store(true)
		})
		return
	}
	fn()
	a.invalidate()
}

// ===== 首页 =====

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
type homeState struct {
	loaded  bool
	loading bool
	err     string

	// 首页滚动位置与右侧快捷跳转的展开/激活态。
	scroll      *ui.ScrollState
	scrollRect  ui.Rect
	navShown    bool
	navHideAt   time.Time
	navActive   int
	gripHover   bool
	gripHoverAt time.Time
	layerHover  bool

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
}

func (a *App) homeView() {
	st := &a.home
	a.ensureHome()

	root := a.pageEnter(ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)))
	var items []homeNavItem
	root.Children(func() {
		sv := ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(24, 28, 30, 28), style.Gap(28)).TrackScroll(scrollState(&st.scroll))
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
		// 布局后的视口位置：快捷跳转要用它把区块滚到顶。
		ui.Effect(func() {
			sv.Size().Get()
			if b := sv.Bounds(); b.H > 0 {
				st.scrollRect = b
			}
		})

		a.homeQuickNav(items, a.homeActiveSection(items))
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

// homeRadioCard 是首页的无限电台入口，整张卡就是封面本身：未开播时
// 强调色从卡心晕开，开播后当前曲封面铺满整卡并压暗。徽章钉在左上，
// 播放控制悬在卡心，标题落在左下；详情页走顶栏的「猜你喜欢」，只恢复
// 主舞台，不会打断队列——这正是电台的「退出页面保留」语义。
func (a *App) homeRadioCard() ui.Element {
	c := ui.Current()
	t := c.Theme()
	cur, hasCur := a.PL.Current()
	active := a.PL.RadioActive()
	busy := a.PL.RadioLoading()
	artURL := ""
	if active && hasCur {
		artURL = a.songCoverURL(cur, 500)
	}
	art := a.Covers.Get(artURL, a.invalidate)

	heroBg := style.Hex("#151b18")
	heroInk := style.Hex("#f7f1e4")
	heroMuted := style.RGBA(247, 241, 228, 0.64)
	ghostLine := style.RGBA(247, 241, 228, 0.22)

	// 舞台恒为暗色（沿用原 heroBg 的约定）：明暗两种主题下墨色都成立。
	ground := style.Hex("#080b09")

	// 卡高即方形封面的边长：专辑画保持原比例，不再被拉成全景条。
	// 与新歌速递永久五五开：两者 Basis 归零、等权 Grow，任何窗宽都等分。
	const heroH = 248
	card := ui.Box().Style(style.Grow(1), style.Basis(0), style.MinWidth(480), style.Height(heroH), style.Radius(16), style.Overflow(style.Clip), style.Background(heroBg))
	card.Children(func() {
		// 左侧方形封面位：开播铺当前曲封面；未开播（或封面未就绪）时是
		// 强调色从套心晕开落到近黑的封套，与电台页主舞台同一套渐变。
		sleeve := ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0)).Style(style.Width(heroH), style.Height(heroH))
		sleeve.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if art != nil {
				ui.Image(art).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
			} else {
				glow := ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
				// TODO(mygo 1.0): .RadialGradient is an attribute now: put s.RadialGradient(…) in the element's Style, given a signal or a function of the state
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
			}
		})

		// 右侧信息区：控制悬在卡心，标题落在左下。
		ui.Column().Style(style.Position(style.Absolute), style.Left(heroH), style.Right(0), style.Top(0), style.Bottom(0), style.Padding(18, 20)).Children(func() {
			// 控制三键等大：白色主圆键播放/暂停，幽灵圆键下一首与收藏。
			ui.Box().Style(style.Width(style.Fill), style.Grow(1), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(12)).Children(func() {
					// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
					play := ui.ButtonBase().Style(style.Width(52), style.Height(52)).Style(style.Radius(26), style.Align(style.Center), style.Justify(style.Center)).Style(hoverFade)
					play.Children(func() {
						icon := "play"
						if active && a.PL.Playing() {
							icon = "pause"
						}
						ui.Icon(Icons[icon]).Style(style.FontSize(fz(20)), style.TextColor(heroBg))
					})
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					play.Style(style.Background(heroInk))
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
					// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					next.Style(style.Background(style.RGBA(247, 241, 228, 0.1))).Style(style.BorderWidth(1), style.BorderColor(ghostLine))
					next.Tooltip("下一首")
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if false {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						next.Style(style.Background(style.RGBA(247, 241, 228, 0.2)))
					}
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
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
					// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					love.Style(style.Background(style.RGBA(247, 241, 228, 0.1))).Style(style.BorderWidth(1), style.BorderColor(ghostLine))
					love.Tooltip("收藏")
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if false {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						love.Style(style.Background(style.RGBA(247, 241, 228, 0.2)))
					}
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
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
			ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
				ui.Text(title).Style(style.FontSize(fz(24)), style.FontWeight(800), style.TextColor(heroInk), style.SingleLine(true), style.Ellipsis("…"))
				ui.Text(sub).Style(style.FontSize(fz(12)), style.TextColor(heroMuted), style.SingleLine(true), style.Ellipsis("…"))
			})
		})

		// 左上徽章压在封面上：跟随主题强调色，与电台页、顶栏选中态同源。
		// TODO(mygo 1.0): .Style(style.BorderWidth(style.Palette.Accent.Alpha(0.38))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		pill := ui.Row().Style(style.Position(style.Absolute), style.Left(14), style.Top(14), style.Align(style.Center), style.Gap(6), style.Padding(4, 11), style.Radius(999), style.Background(style.RGBA(8, 10, 9, 0.55)), style.BorderWidth(1), style.BorderColor(style.Palette.
			Accent.Alpha(0.38)))
		pill.Children(func() {
			ui.Text("∞").Style(style.FontSize(fz(12)), style.FontWeight(800), style.TextColor(style.Palette.Accent))
			ui.Text("无限电台").Style(style.FontSize(fz(11)), style.FontWeight(700), style.TextColor(style.Palette.Accent))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if active && busy {
				ui.Text("正在续歌…").Style(style.FontSize(fz(10.5)), style.TextColor(heroMuted))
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
	// TODO(mygo 1.0): .RadialGradient is an attribute now: put s.RadialGradient(…) in the element's Style, given a signal or a function of the state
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
		// TODO(mygo 1.0): .Style(style.Background(style.Palette.Border.Alpha(0.7))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Margin(8, 0, 4, 0), style.Background(style.Palette.Border.Alpha(0.7)))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.loading && len(st.newsong) == 0 {
			ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Align(style.Center), style.Justify(style.Center)).Children(func() { ui.Spinner() })
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if st.loading && len(st.recs) == 0 {
		return ui.Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
			sectionHeader("推荐歌单", nil)
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(28)).Children(func() { ui.Spinner() })
		})
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(st.recs) == 0 {
		if st.err != "" {
			return ui.Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
				sectionHeader("推荐歌单", nil)
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
					ui.Text(st.err).Style(style.FontSize(fz(12.5)), style.TextColor(style.Palette.TextMuted), style.Grow(1))
					plainBtn("重试", func() { st.loaded, st.loading = false, false })
				})
			})
		}
		return ui.Element{}
	}
	return ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
		sectionHeader("推荐歌单", nil)
		a.playlistGridWidth(a.contentWidth(homePagePad), st.recs)
	})
}

func (a *App) homeAI(st *homeState) ui.Element {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.aiBusy && len(st.ai) == 0 {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(28)).Children(func() { ui.Spinner() })
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(st.ai) == 0 {
			ui.Text("AI 暂时没有生成内容").Style(style.FontSize(fz(12.5)), style.TextColor(style.Palette.TextMuted), style.Padding(16))
			return
		}
		a.playlistGridWidth(a.contentWidth(homePagePad), st.ai)
	})
}

func (a *App) homeToplists(st *homeState) ui.Element {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if st.topErr != "" {
		return ui.Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
			sectionHeader("排行榜", func() {
				linkButton("重试", func() {
					st.topErr = ""
					st.loaded, st.loading = false, false
				})
			})
			ui.Text(st.topErr).Style(style.FontSize(fz(12.5)), style.TextColor(style.Palette.TextMuted))
		})
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if st.topBusy && len(st.topGroups) == 0 {
		return ui.Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
			sectionHeader("排行榜", nil)
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(28)).Children(func() { ui.Spinner() })
		})
	}
	if len(st.topGroups) == 0 {
		return ui.Element{}
	}
	if st.topGroup < 0 || st.topGroup >= len(st.topGroups) {
		st.topGroup = 0
	}
	return ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
		sectionHeader("排行榜", func() {
			ui.Row().Style(style.Wrap(true), style.Gap(6)).Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for i, g := range st.topGroups {
					idx := i
					label := g.Name
					if label == "" {
						label = "分类"
					}
					b := ui.ButtonBase().Style(style.Padding(4, 10), style.Radius(999))
					b.Children(func() {
						ui.Text(label).Style(style.FontSize(fz(11.5)))
					})
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if i == st.topGroup {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						b.Style(style.Background(style.Palette.Accent.Alpha(0.14)))
					} else if false {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						b.Style(style.Background(style.Palette.SurfaceHover))
					}
					// TODO(mygo 1.0): this handler changes st.topGroup, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					b.OnClick(func() {
						st.topGroup = idx
					})
				}
			})
		})
		a.toplistGridWidth(a.contentWidth(homePagePad), st.topGroups[st.topGroup].Toplists)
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
	// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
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
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if false {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Style(style.Background(style.Palette.SurfaceHover))
	}
	row.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Clicks == 2 {
			a.playListNow(songs, i)
		}
	})
	row.ContextMenu(func(m *ui.Menu) {
		a.songContextMenu(m, s, loved, i)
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

// contentWidth 返回页面内容区在左右内边距之内可用的宽度。
//
// ui.Context.Size 给的是窗口内容尺寸，不随队列停靠栏收缩；停靠栏打开时
// 路由区实际少了 queueDockW，网格必须按收缩后的宽度重新分列，否则卡宽
// 仍按整窗计算，首行会少一张卡、右侧留下一条空带。
func (a *App) contentWidth(pad float32) float32 {
	a.initSignals()
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w := ui.Untrack(func() float32 { return c.Size().Get().Width })
	if a.queueOpen.Peek() && !a.npOpen.Peek() {
		w -= queueDockW
	}
	if w < 2*pad {
		return 0
	}
	return w - 2*pad
}

// playlistGrid 是歌单卡片的自适应换行网格。
//
// 列数只由最小卡宽决定，卡宽再按整行铺满的结果统一放大；末行数量不足时
// 仍沿用同一宽度，不会被 flex 拉宽。标题区与元信息区固定高度，单行标题
// 不会把同排卡片的后续内容顶歪。
func (a *App) playlistGrid(lists []backend.SonglistSummary, cardMenu ...func(m *ui.Menu, pl backend.SonglistSummary)) {
	a.playlistGridWidth(a.contentWidth(24), lists, cardMenu...)
}

// playlistGridWidth 按调用方页面内容区的实际宽度排歌单卡片。
func (a *App) playlistGridWidth(width float32, lists []backend.SonglistSummary, cardMenu ...func(m *ui.Menu, pl backend.SonglistSummary)) {
	cardWidth := playlistGridCardWidth(width)
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.GapX(playlistGridGapX), style.GapY(24), style.Align(style.Start)).Children(func() {
		for i := range lists {
			a.playlistCard(cardWidth, lists[i], cardMenu...)
		}
	})
}

// playlistCardWidth 是歌单卡片的最小宽度，也是决定列数的基准。
//
// 网格卡片必须跨行保持同宽；如果让最后一行继续 Grow，末行只有两三张时
// 会把卡片拉宽，看起来就像“后面几张突然变大”。因此这里只用来定列数，
// 实际卡宽由 playlistGridCardWidth 在整行内均分剩余空间得到。
const playlistCardWidth = 172

const playlistGridGapX = 18

// playlistGridCardWidth 返回在 width 内铺满一整行的统一卡宽。
//
// 列数与固定卡宽换行时相同，余下的宽度均分给每一列，所以宽窗口不会再在
// 右侧留下接近一张卡的空洞；所有行（包括末行）都只使用这一个宽度。
func playlistGridCardWidth(width float32) float32 {
	if width <= 0 {
		return playlistCardWidth
	}
	cols := int((width + playlistGridGapX) / (playlistCardWidth + playlistGridGapX))
	if cols < 1 {
		cols = 1
	}
	return (width - float32(cols-1)*playlistGridGapX) / float32(cols)
}

// playlistCard 歌单卡片：封面 1:1，标题单行省略，播放次数紧贴标题下方。
// 文字区仍用固定高度，保证同排卡片的后续内容不会被长标题顶歪。
// cardMenu 让调用方给卡片追加右键菜单（如收藏页的「取消收藏」）。
func (a *App) playlistCard(width float32, pl backend.SonglistSummary, cardMenu ...func(m *ui.Menu, pl backend.SonglistSummary)) {
	art := a.Covers.Get(pl.Picurl, a.invalidate)
	card := ui.Column().Style(style.Width(width), style.NoShrink(true), style.Gap(5)).Label(pl.Title)
	card.Children(func() {
		// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
		box := ui.Box().Style(style.Width(style.Fill), style.AspectRatio(1), style.Overflow(style.Clip), style.Radius(10), style.Background(style.Palette.SurfaceHover), hoverFade)
		box.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if art != nil {
				ui.Image(art).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
			} else {
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Icon(Icons["note"]).Style(style.FontSize(fz(34)), style.TextColor(style.Palette.TextMuted), style.AlignSelf(style.Center))
				})
			}
			// 悬停播放按钮
			play := ui.Box().Style(style.Position(style.Absolute), style.Bottom(8), style.Right(8), style.Radius(17), style.Background(style.RGBA(0, 0, 0, 0.55)), style.Align(style.Center), style.Justify(style.Center)).Style(style.Width(34), style.Height(34))

			// 悬停淡入而不是硬切（主项目 .card:hover .art .play 同一件事）。
			vis := float32(0)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if false {
				vis = 1
			}
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui
			play.Style(ui.LiveOpacity(vis))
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
	if len(liked) > 0 {
		st.songs = liked
	}
	root := a.pageEnter(ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)))
	root.Children(func() {
		// 浮钮先建：点击落在本帧时，后面的 List 才能在同一帧消费滚动请求。
		if a.PL.LoggedIn() && len(liked) > 0 {
			idx := a.songRowIndex(st.songs)
			first, _ := st.list.Visible()
			a.songListActions(idx, first <= 0,
				func() { a.scrollSongListToRow(st, idx) },
				func() { a.scrollSongListToTop(st) })
		}
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20, 24, 24, 24), style.Gap(14)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
				ui.Text("我喜欢").Style(style.FontSize(fz(24)), style.FontWeight(800))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if n := a.PL.LikedTotal(); n > 0 {
					ui.Textf("%d 首", n).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted))
				}
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !a.PL.LoggedIn() {
				ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(10), style.Padding(48)).Children(func() {
					ui.Text("登录后同步你收藏的音乐").Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted))
					plainBtn("去登录", func() { a.Router.Push("/login") })
				})
				return
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(liked) == 0 {
				ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(48)).Children(func() {
					ui.Spinner()
				})
				return
			}
			a.enableSongReorder(st, func(rows []int, to int) { a.reorderLiked(st, rows, to) })
			a.songList(st, nil, func(i int) { a.playListNow(st.songs, i) })
		})
	})
}

func (a *App) dailyView() {
	st := &a.daily
	a.ensureDaily()
	a.pageEnter(ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20, 24, 24, 24), style.Gap(14))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(10)).Children(func() {
			ui.Text("每日 30 首").Style(style.FontSize(fz(24)), style.FontWeight(800))
			ui.Spacer()
			if len(st.songs) > 0 {
				primaryBtn("播放全部", func() { a.playListNow(st.songs, 0) })
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.err != "" {
			ui.Text(st.err).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted), style.Padding(24))
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(st.songs) == 0 {
			ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(48)).Children(func() { ui.Spinner() })
			return
		}
		a.songList(st, nil, func(i int) { a.playListNow(st.songs, i) })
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
		if !a.PL.RadioActive() && !a.PL.RadioLoading() {
			a.startRadioFromUI(true)
		}
	}

	cur, hasCur := a.PL.Current()
	active := a.PL.RadioActive()
	busy := a.PL.RadioLoading()
	artURL := ""
	if active && hasCur {
		artURL = a.songCoverURL(cur, 500)
	}
	art := a.Covers.Get(artURL, a.invalidate)

	a.pageEnter(ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(28, 32, 32, 32), style.Gap(18), style.Align(style.Center))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.MaxWidth(680), style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Text("∞").Style(style.FontSize(fz(17)), style.FontWeight(800), style.TextColor(style.Palette.Accent))
			ui.Text("无限电台").Style(style.FontSize(fz(15)), style.FontWeight(800), style.TextColor(style.Palette.Accent))
			ui.Spacer()
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if art != nil {
					ui.Image(art).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
				} else if !active {
					a.radioIdleCover(fz(92))
				} else {
					ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Text("∞").Style(style.FontSize(fz(92)), style.FontWeight(800), style.TextColor(style.Palette.Accent))
					})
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

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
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
	list          songListState
	scroll        *ui.ScrollState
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
}

func (a *App) playlistView(id int64) {
	if a.playlist == nil {
		a.playlist = map[int64]*playlistState{}
	}
	st := getOrCreatePage(a.playlist, &a.playlistRec, id, func() *playlistState { return &playlistState{} })
	a.ensurePlaylist(st, id)

	root := a.pageEnter(ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)))
	root.Children(func() {
		// 浮钮先建：点击落在本帧时，后面铺开的行才能在同一帧挂上
		// ScrollIntoView 请求。
		if st.err == "" && st.info.Title != "" && len(st.songs) > 0 {
			idx := a.songRowIndex(st.songs)
			// 滚动状态懒建：这一段先于下面的 ScrollView 跑，首次进入本页时
			// st.scroll 还是 nil。
			sc := scrollState(&st.scroll)
			a.advanceScrollTo(&st.scrollAnim, sc)
			a.songListActions(idx, ui.Untrack(func() bool { return sc.Y() <= 1 }),
				func() {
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
						if max := sc.MaxY(); max > 0 && to > max {
							to = max
						}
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
		}
		sv := ui.ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20, 24, 24, 24), style.Gap(16)).TrackScroll(scrollState(&st.scroll))
		ui.Effect(func() {
			sv.Size().Get()
			ui.Current().Size().Get()
			if b := sv.Bounds(); b.H > 0 {
				st.scrollRect = b
				st.list.viewport = b.H
			}
		})
		sv.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if st.err != "" {
				ui.Text(st.err).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted))
				return
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if st.info.Title == "" {
				ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(48)).Children(func() { ui.Spinner() })
				return
			}
			// 头部
			art := a.Covers.Get(st.info.Picurl, a.invalidate)
			ui.Row().Style(style.Width(style.Fill), style.Gap(20), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if art != nil {
					ui.Image(art).Fit(ui.Cover).Style(style.Width(168), style.Height(168)).Style(style.Radius(14))
				} else {
					ui.Box().Style(style.Width(168), style.Height(168)).Style(style.Radius(14), style.Background(style.Palette.SurfaceHover), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Icon(Icons["note"]).Style(style.FontSize(fz(48)), style.TextColor(style.Palette.TextMuted), style.AlignSelf(style.Center))
					})
				}
				ui.Column().Style(style.Grow(1), style.Gap(8)).Children(func() {
					ui.Text(st.info.Title).Style(style.FontSize(fz(26)), style.FontWeight(800), style.MaxLines(2), style.Ellipsis("…"))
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
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if st.info.Desc != "" {
						lines := 2
						toggle := "展开"
						if st.expanded {
							lines = 0
							toggle = "收起"
						}
						body := ui.Text(st.info.Desc).Style(style.FontSize(fz(12.5)), style.TextColor(style.Palette.TextMuted))
						if lines > 0 {
							// TODO(mygo 1.0): .Ellipsis is an attribute now: put s.Ellipsis(…) in the element's Style, given a signal or a function of the state
							// TODO(mygo 1.0): .MaxLines is an attribute now: put s.MaxLines(…) in the element's Style, given a signal or a function of the state
							body = body.Style(style.MaxLines(lines), style.Ellipsis("…"))
						}
						linkButton(toggle, func() { st.expanded = !st.expanded })
					}
					ui.Row().Style(style.Gap(8), style.Margin(4, 0, 0, 0)).Children(func() {
						primaryBtn("播放全部", func() { a.playListNow(st.songs, 0) })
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

			// 歌曲行：整页滚动（原版行为），触底翻页
			//
			// 行必须交给 ui.List 铺：拖拽换序是列表自己消费 ListState.Reorder 的，
			// 拿 Column 直接循环 songRow 的话回调挂上了也永远不会被调用（自建歌单
			// 「拖不动」就是这么来的）。不给 List 尺寸，它就和原来的 Column 一样
			// 按全部行的高度撑开，滚动仍由整页的 Scroll 负责。
			//
			// 末尾那段 Padding 是落点：无尺寸列表的底边就是最后一行的底边，指针压
			// 在那条线上已经算列表外，「拖到最后一首之后」会被判成丢在外面。
			reveal := -1
			if st.reveal {
				reveal, st.reveal = st.revealRow, false
			}
			st.list.songs = st.songs
			if a.canReorderPlaylist(st, id) {
				a.enableSongReorder(&st.list, func(rows []int, to int) { a.reorderCreatedPlaylist(st, id, rows, to) })
			} else {
				st.list.list.reorder = nil
				st.list.list.key = nil
			}
			// 只有自建歌单才有「从歌单删除」；非自建歌单传 nil，菜单不会
			// 因为空追加项多出一条分隔线。
			var extraMenu func(m *ui.Menu, s player.Song, row int)
			if a.isCreatedPlaylist(id) {
				extraMenu = func(m *ui.Menu, s player.Song, row int) {
					m.Item("从歌单删除").OnClick(func() {
						a.deleteFromPlaylist(st, row, s)
					})
				}
			}
			// 打开页面时用户歌单可能还没同步上来（冷启动直接进歌单页），
			// ensurePlaylist 那会儿认不出自建歌单；认出后在这里补一次。
			if a.isCreatedPlaylist(id) && st.loaded && st.hasMore && !st.prefetching && !st.loadingMore && !st.prefetchTried {
				st.prefetching, st.prefetchTried = true, true
				go a.prefetchPlaylistPages(st, id, st.page+1)
			}
			songsKey := func(s player.Song) string {
				if s.Mid != "" {
					return s.Mid
				}
				return fmt.Sprint(s.SongID, "/", s.SongType)
			}
			lst := ui.List(st.songs, songsKey, func(s player.Song, r ui.ListRow) {
				// 行函数构造时只读一次行号：列表本身负责行的复用，这里
				// 不需要订阅索引信号，用 Untrack 标明是故意的。
				idx := ui.Untrack(func() int { return r.Index() })
				row := a.songRow(&st.list, idx, nil, extraMenu)
				if idx == reveal {
					row.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Center, Animation: &ui.Smooth})
				}
			})
			lst.OnActivate(func(s player.Song) {
				for i := range st.songs {
					if st.songs[i].Mid == s.Mid && st.songs[i].SongID == s.SongID {
						a.playListNow(st.songs, i)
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
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if st.loadingMore {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(14)).Children(func() { ui.Spinner() })
			}

			// 接近底部：翻页（自建歌单后台补齐期间不重复拉）
			if st.hasMore && !st.loadingMore && !st.prefetching && st.scroll.MaxY() > 0 && st.scroll.Y() >= st.scroll.MaxY()-300 {
				st.loadingMore = true
				st.page++
				go a.loadPlaylistPage(st, id, st.page)
			}
		})
	})
}

func (a *App) ensurePlaylist(st *playlistState, id int64) {
	if st.loaded || st.loading {
		return
	}
	st.loading = true
	st.page = 1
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
			err = a.API.SonglistDelSong(st.info.DirID, st.info.ID, s.SongID, backend.SonglistWriteType(s.SongType))
		})
		a.update(func() {
			if err != nil {
				// 后端失败：标记重载，下次渲染时拉最新状态
				st.loaded = false
				st.songs = nil
				st.list.songs = nil
				st.prefetchTried = false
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
		st.kw = kw
		st.requestSeq++
		st.tabSig().Set(0)
		st.loadedTab = -1
		st.tabs = [searchTabCount]searchTabData{}
		st.list = songListState{}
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
			// TODO(mygo 1.0): ui.Tabs takes a signal in 1.0, not a pointer: keep st.tabSig().Get() in a *ui.Signal and pass it
			ui.Tabs(st.tabSig(), "歌曲", "歌手", "专辑", "歌单")
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if st.kw == "" {
			// 热搜词
			if len(st.hot) > 0 {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8)).Children(func() {
					for _, h := range st.hot {
						hk := h
						chip := ui.ButtonBase().Style(style.Padding(4, 12), style.Radius(999), style.BorderWidth(1), style.BorderColor(style.Palette.Border))
						chip.Children(func() { ui.Text(hk).Style(style.FontSize(fz(12.5))) })
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						if false {
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							chip.Style(style.Background(style.Palette.SurfaceHover))
						}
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
		if st.loadedTab != st.tabSig().Get() {
			st.loadedTab = st.tabSig().Get()
			a.ensureSearchTab(st, st.tabSig().Get())
		}
		sd := &st.tabs[st.tabSig().Get()]
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if sd.err != "" {
			ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
				ui.Text(sd.err).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted))
				linkButton("重试", func() {
					sd.err = ""
					st.loadedTab = -1
				})
			})
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if sd.loading && !sd.loaded {
			ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(48)).Children(func() { ui.Spinner() })
			return
		}
		switch st.tabSig().Get() {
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
			a.searchResultGrid(st, st.tabSig().Get())
		}
	})
}

// searchResultGrid 渲染歌手/专辑/歌单三块卡片结果，并负责触底之外的
// 「加载更多」。歌曲仍走虚拟列表，不套这层滚动容器。
func (a *App) searchResultGrid(st *searchState, tab int) {
	sd := st.tabs[tab]
	cardWidth := searchCardGridWidth(a.contentWidth(24))
	empty := map[int]string{
		searchTabSingers:   "没有找到相关歌手",
		searchTabAlbums:    "没有找到相关专辑",
		searchTabSonglists: "没有找到相关歌单",
	}[tab]

	ui.ScrollView().Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(16)).Children(func() {
			switch tab {
			case searchTabSingers:
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(sd.singers) == 0 {
					ui.Text(empty).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted), style.Padding(24))
					return
				}
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.GapX(searchCardGapX), style.GapY(24), style.Align(style.Start)).Children(func() {
					for i := range sd.singers {
						a.searchSingerCard(cardWidth, sd.singers[i])
					}
				})
			case searchTabAlbums:
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(sd.albums) == 0 {
					ui.Text(empty).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted), style.Padding(24))
					return
				}
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.GapX(searchCardGapX), style.GapY(24), style.Align(style.Start)).Children(func() {
					for i := range sd.albums {
						a.searchAlbumCard(cardWidth, sd.albums[i])
					}
				})
			default:
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(sd.songlists) == 0 {
					ui.Text(empty).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted), style.Padding(24))
					return
				}
				a.playlistGrid(sd.songlists)
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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

// searchCardGridWidth 与 playlistGridCardWidth 同一算法：先按最小宽度定
// 列数，再把整行剩余宽度均分给每列，末行也不会突然被拉宽。
func searchCardGridWidth(width float32) float32 {
	if width <= 0 {
		return searchCardMinWidth
	}
	cols := int((width + searchCardGapX) / (searchCardMinWidth + searchCardGapX))
	if cols < 1 {
		cols = 1
	}
	return (width - float32(cols-1)*searchCardGapX) / float32(cols)
}

// searchSingerCard 歌手卡：圆形头像 + 名称 + 歌曲数，落点是歌手页。
func (a *App) searchSingerCard(width float32, g backend.SearchSinger) {
	name := strings.TrimSpace(stripSearchHighlight(g.Name))
	if name == "" {
		name = "歌手"
	}
	art := a.Covers.Get(singerPicURL(g.Mid, g.Pic), a.invalidate)
	card := ui.Column().Style(style.Width(width), style.NoShrink(true), style.Gap(6))
	card.Children(func() {
		// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
		box := ui.Box().Style(style.Width(style.Fill), style.AspectRatio(1), style.Overflow(style.Clip), style.Radius(width/2), style.Background(style.Palette.SurfaceHover), hoverFade)
		box.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if art != nil {
				ui.Image(art).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
			} else {
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Icon(Icons["user"]).Style(style.FontSize(fz(34)), style.TextColor(style.Palette.TextMuted), style.AlignSelf(style.Center))
				})
			}
		})
		ui.Text(name).Style(style.FontSize(fz(12.5)), style.SingleLine(true), style.Ellipsis("…"))
		sub := ""
		if g.SongNum > 0 {
			sub = strconv.FormatInt(g.SongNum, 10) + " 首"
		}
		ui.Text(sub).Style(style.FontSize(fz(11)), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	card.OnClick(func() {
		if g.Mid != "" {
			a.Router.Push("/singer/" + g.Mid + "?name=" + url.QueryEscape(name))
		}
	})
}

// searchAlbumCard 专辑卡：方形封面 + 名称 + 歌手/发行时间，落点是专辑页。
func (a *App) searchAlbumCard(width float32, al backend.SearchAlbum) {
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
	art := a.Covers.Get(pic, a.invalidate)
	card := ui.Column().Style(style.Width(width), style.NoShrink(true), style.Gap(6))
	card.Children(func() {
		// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
		box := ui.Box().Style(style.Width(style.Fill), style.AspectRatio(1), style.Overflow(style.Clip), style.Radius(10), style.Background(style.Palette.SurfaceHover), hoverFade)
		box.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if art != nil {
				ui.Image(art).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
			} else {
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Icon(Icons["note"]).Style(style.FontSize(fz(34)), style.TextColor(style.Palette.TextMuted), style.AlignSelf(style.Center))
				})
			}
		})
		ui.Text(name).Style(style.FontSize(fz(12.5)), style.SingleLine(true), style.Ellipsis("…"), style.LineHeight(1.35))
		ui.Text(joinParts(stripSearchHighlight(al.Singer), al.TimePublic)).
			Style(style.FontSize(fz(11)), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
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
