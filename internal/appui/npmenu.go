package appui

import (
	"math"
	"sync"

	"github.com/Team-Quaver/quaver-astra/internal/player"
	"github.com/Team-Quaver/quaver-astra/internal/streaminfo"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 正在播放页的两个浮层（形态对齐主项目 components/NowPlaying.ts）：
//
//	⋮ 菜单（.np-menu）      —— 同名搜索 / 跳转歌手（多歌手逐项）/ 跳转专辑 /
//	                           翻译开关 / 歌词大小步进。跳转前先收起正在播放页。
//	音质胶囊浮窗（.np-qinfo）—— 只读展示音频流参数（编码/采样率/采样精度/码率/
//	                           声道）+ 档位徽标。它【不是】音质切换器：切档只在
//	                           播放条胶囊上做，两个浮层状态各自独立。
//
// 两个浮层都锚在按钮上方右对齐（主项目 bottom: calc(100% + 8px)），
// 底片走 npPop* 的深玻璃口径。

// npPopPanel 给浮层内容列套上深玻璃外观（主项目 .np-menu / .np-qinfo 共用）。
func npPopPanel(col ui.Element) ui.Element {
	return col.Style(s.Padding(6), s.Gap(2), s.Radius(12), s.Background(npPopBg), s.BorderWidth(1), s.BorderColor(npPopBorder),
		s.Shadow(s.BoxShadow{X: 0, Y: 10, Blur: 32, Spread: 0, Color: s.RGBA(0, 0, 0, 0.35)}))
}

// npAttachAbove 把浮层面板改锚到按钮上方、右缘对齐（PopoverBase 默认在下方左对齐）。
func npAttachAbove(panel, anchor ui.Element) {}

// npJump 跳转前收起正在播放页与两个浮层（主项目 collapseThenRun 的语义）：
// 正在播放页是铺满内容区的常驻浮层，只换路由它仍盖在最上面。
func (a *App) npJump(target string) {
	a.npOpen.Set(false)
	a.npQueue = false
	a.npMoreOpen.Set(false)
	a.npQInfoOpen.Set(false)
	a.Router.Push(target)
}

// ===== ⋮ 更多选项菜单 =====

// npMoreMenu 是 ⋮ 按钮的菜单。扁平列表（对齐主项目 openMoreMenu）：
// 无在播曲时只留「未在播放」空态，翻译与歌词大小照旧在。
func (a *App) npMoreMenu(anchor ui.Element) {
	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep a.npMoreOpen.Get() in a *ui.Signal and pass it
	ui.PopoverBase(anchor, a.npMoreOpen, func(panel ui.Element) {
		npAttachAbove(panel, anchor)
		npPopPanel(ui.Column().Style(s.MinWidth(208))).Children(func() {
			cur, hasCur := a.PL.Current()
			if !hasCur {
				npMenuEmpty("未在播放")
			} else {
				a.npMenuJumps(cur)
			}
			a.npMenuAuxRow()
			a.npMenuSizeRow()
		})
	}, ui.Placement{Side: ui.SideTop, Align: s.End, Offset: 8})
}

// npMenuJumps 是三组跳转项：同名搜索、跳转歌手（多歌手逐项）、跳转专辑。
func (a *App) npMenuJumps(cur player.Song) {
	search, hasSearch := sameNameSearchRoute(cur)
	npMenuItem("同名搜索", !hasSearch, func() {
		a.npJump(search)
	})

	singers := singersWithMid(cur)
	if len(singers) == 0 {
		npMenuItem("跳转歌手", true, nil)
	}
	for _, g := range singers {
		label := "跳转歌手"
		if len(singers) > 1 {
			// 多歌手逐项列出，名字区分（主项目跳转歌手：xxx 的形态）。
			label = "跳转歌手：" + g.Name
		}
		g := g
		npMenuItem(label, false, func() {
			a.npJump(singerJumpRoute(g))
		})
	}

	album, hasAlbum := albumJumpRoute(cur)
	npMenuItem("跳转专辑", !hasAlbum, func() {
		a.npJump(album)
	})
}

// npMenuAuxRow 是歌词辅助行三档选择：关闭 / 翻译 / 音译。两路共用
// 歌词下方同一行，所以这里做互斥单选，不做两个独立开关。
func (a *App) npMenuAuxRow() {
	cur := a.PL.LyricAuxMode()
	row := ui.Column().Style(s.Width(s.Fill), s.Padding(7, 10), s.Radius(8), s.Gap(7))
	row.Children(func() {
		ui.Text("歌词辅助行").Style(s.FontSize(fz(13)), s.TextColor(npPopDim))
		ui.Row().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
			options := []struct{ id, label string }{
				{"off", "关闭"},
				{"translation", "翻译"},
				{"romanization", "音译"},
			}
			for _, opt := range options {
				opt := opt
				// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
				b := ui.ButtonBase().Style(s.Grow(1), s.Height(28), s.Radius(7), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1), s.BorderColor(npPopBorder)).Style(hoverFade)
				b.Children(func() {
					ui.Text(opt.label).Style(s.FontSize(fz(11.5)), s.TextColor(npPopDim))
				})
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if cur == opt.id {
					// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					b.Style(s.Background(npPopHover)).Style(s.BorderWidth(1), s.BorderColor(npPopText.Alpha(0.35)))
				} else if false {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					b.Style(s.Background(npPopHover))
				}
				b.OnClick(func() {
					a.PL.SetLyricAuxMode(opt.id)
				})
			}
		})
	})
}

// npMenuSizeRow 是歌词大小步进行（写 Style.LyricScale，百分数存储）。
//
// 主项目在逐字模式藏这行是因为 AMLL 有自己的排版变量；Astra 的逐字行同样吃
// LyricScale（karaokeRubyLine 的字号就是缩放后的 size），所以这里行级/逐字都给，
// 否则逐字模式下没有别的入口能调字号。无歌词时不出现（调了也没东西可调）。
func (a *App) npMenuSizeRow() {
	lines, state := a.PL.LyricLines()
	if state != "ok" || len(lines) == 0 {
		return
	}
	val := a.Conf.Float("Style.LyricScale", 100) / 100
	// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
	row := ui.Row().Style(s.Width(s.Fill), s.Padding(5, 10), s.Radius(8), s.Align(s.Center), s.Gap(10)).Style(hoverFade)
	row.Children(func() {
		ui.Text("歌词大小").Style(s.FontSize(fz(13)), s.TextColor(npPopDim), s.Grow(1))
		ui.Textf("%.0f%%", math.Round(val*100)).
			Style(s.FontSize(fz(11.5)), s.TextColor(npPopDim), s.SingleLine(true))
		if a.lyricScaleSig == nil {
			a.lyricScaleSig = ui.NewSignal(val)
		}
		st := ui.Stepper(a.lyricScaleSig, 0.7, 1.5, 0.1).Label("歌词大小调节")
		st.OnChange(func() {
			v := a.lyricScaleSig.Get()
			a.Conf.Set("Style.LyricScale", math.Round(v*100))
		})
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if false {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Style(s.Background(npPopHover))
	}
}

// npMenuItem 是菜单里的一条跳转项。禁用项不响应点击（对齐主项目 disabled 按钮）。
func npMenuItem(label string, disabled bool, run func()) {
	// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
	item := ui.ButtonBase().Style(s.Width(s.Fill), s.Padding(7, 10), s.Radius(8)).Style(hoverFade)
	// 文字必须包进 item.Children：MyGo 的元素挂给当前构建栈的父节点，
	// 不包就是按钮的兄弟，点文字命不中按钮。
	var txt ui.Element
	item.Children(func() {
		// Grow(1) 把文字撑满行宽：ButtonBase 自带 .Style(s.Align(s.Center), s.Justify(s.Center))，不撑的话
		// 标签会在行里居中，跟主项目 .np-menu-item 的左对齐不符。
		txt = ui.Text(label).Style(s.FontSize(fz(13)), s.TextColor(npPopDim), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
	})
	if disabled {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		item.Disabled(true).Style(ui.LiveOpacity(0.45))
		return
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if false {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		item.Style(s.Background(npPopHover))
		txt.Style(s.TextColor(npPopText))
	}
	item.OnClick(func() {
		run()
	})
}

// npMenuEmpty 是菜单的空态行（主项目 .np-menu-empty）。
func npMenuEmpty(text string) {
	ui.Text(text).Style(s.FontSize(fz(12)), s.TextColor(npPopText2), s.SingleLine(true))
}

// ===== 音质胶囊：只读音频流信息浮窗 =====

// npQualityInfo 是音质胶囊的浮窗：展示当前播放流的参数，不改任何设置。
func (a *App) npQualityInfo(anchor ui.Element) {
	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep a.npQInfoOpen.Get() in a *ui.Signal and pass it
	ui.PopoverBase(anchor, a.npQInfoOpen, func(panel ui.Element) {
		npAttachAbove(panel, anchor)
		npPopPanel(ui.Column().Style(s.MinWidth(228), s.Padding(10, 12))).Children(func() {
			a.npQInfoBody()
		})
	}, ui.Placement{Side: ui.SideTop, Align: s.End, Offset: 8})
}

// npQInfoBody 浮窗内容：标题 + 档位徽标 + 参数行（或空态）。
// 流参数不占 resolve 协商的关键路径——浮窗开着才探测，回来前先给「探测中…」。
func (a *App) npQInfoBody() {
	_, hasCur := a.PL.Current()
	st := a.PL.Stream()

	head := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(14))
	head.Children(func() {
		ui.Text("音频流信息").Style(s.FontSize(fz(11)), s.TextColor(npPopText2), s.Grow(1))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if hasCur && st != nil {
			// 档位徽标（主项目 qi-tier）：回退了要写明，不然对不上播放条的 ↓ 前缀。
			label := st.TierLabel
			if label == "" {
				label = qualityLabel(st.Tier, false)
			}
			if st.Degraded {
				label += "（已回退）"
			}
			ui.Text(label).Style(s.FontSize(fz(11)), s.FontWeight(600), s.TextColor(npPopDim))
		}
	})
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(npPopLine))

	switch {
	case !hasCur:
		npQIEmpty("未在播放")
	case st == nil || st.URL == "":
		npQIEmpty("等待播放流…")
	default:
		state, info := a.npQInfo.lookup(st.URL, st.Size, a.PL.Duration(), a.invalidate)
		if state != qinfoDone {
			npQIEmpty("探测中…")
			return
		}
		if info == nil {
			npQIEmpty("流信息不可用")
			return
		}
		npQIRow("编码格式", info.Codec)
		npQIRow("采样率", info.FmtSampleRate())
		npQIRow("采样精度", info.FmtBitDepth())
		npQIRow("码率", info.FmtBitrate())
		npQIRow("声道", info.FmtChannels())
	}
}

// npQIRow 是参数行：左标签、右数值（主项目 qi-row 的两栏形态）。
func npQIRow(label, value string) {
	row := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(16), s.Padding(3, 2))
	row.Children(func() {
		ui.Text(label).Style(s.FontSize(fz(12.5)), s.TextColor(npPopText2), s.SingleLine(true))
		ui.Spacer()
		ui.Text(value).Style(s.FontSize(fz(12.5)), s.FontWeight(500), s.TextColor(npPopText), s.SingleLine(true), s.Ellipsis("…"))
	})
}

func npQIEmpty(text string) {
	ui.Text(text).Style(s.FontSize(fz(12)), s.TextColor(npPopText2), s.SingleLine(true))
}

// ===== 流参数探测缓存 =====

const (
	qinfoIdle = iota
	qinfoPending
	qinfoDone
)

// streamFetch 是流参数探测入口，测试可替换。
var streamFetch = streaminfo.Fetch

// qinfoProbe 缓存一条流的探测结果：探测在后台跑（HTTP Range 取文件头），
// 回来后 invalidate 重绘。UI 线程只在锁内读写元数据，探测结果一次落定。
type qinfoProbe struct {
	mu    sync.Mutex
	url   string
	state int
	info  *streaminfo.Info
}

// lookup 返回 url 对应流的探测状态；没有缓存就挂一个后台探测（只挂一次）。
func (q *qinfoProbe) lookup(url string, size int64, dur float64, redraw func()) (int, *streaminfo.Info) {
	q.mu.Lock()
	if q.url == url {
		state, info := q.state, q.info
		q.mu.Unlock()
		return state, info
	}
	q.url, q.state, q.info = url, qinfoPending, nil
	q.mu.Unlock()

	fn := streamFetch
	go func() {
		info := fn(url, size, dur)
		q.mu.Lock()
		if q.url == url {
			q.info, q.state = info, qinfoDone
		}
		q.mu.Unlock()
		if redraw != nil {
			redraw()
		}
	}()
	return qinfoPending, nil
}

// seed 预置一条流的探测结果（测试用）。
func (q *qinfoProbe) seed(url string, info *streaminfo.Info) {
	q.mu.Lock()
	q.url, q.info, q.state = url, info, qinfoDone
	q.mu.Unlock()
}

// reset 清空缓存（测试换流时用；不能整结构体覆盖，里面有锁）。
func (q *qinfoProbe) reset() {
	q.mu.Lock()
	q.url, q.info, q.state = "", nil, qinfoIdle
	q.mu.Unlock()
}
