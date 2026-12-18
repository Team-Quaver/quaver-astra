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
//	⋮ 菜单（.np-menu）      —— 同名搜索 / 跳转歌手（多歌手进次级菜单）/ 跳转专辑 /
//	                           翻译开关 / 歌词大小步进 / 歌词延迟。跳转前先收起正在播放页。
//	音质胶囊浮窗（.np-qinfo）—— 只读展示音频流参数（编码/采样率/采样精度/码率/
//	                           声道）+ 档位徽标。它【不是】音质切换器：切档只在
//	                           播放条胶囊上做，两个浮层状态各自独立。
//
// 两个浮层都锚在按钮上方右对齐（主项目 bottom: calc(100% + 8px)）。
// 底片配色走 npPopFor：深色模式是深玻璃白字，浅色模式跟主题翻成浅底墨字。

// npPopPanel 给浮层内容列套上玻璃外观（主项目 .np-menu / .np-qinfo 共用）。
// 深色走深玻璃，浅色跟主题翻面，避免白字压在浅色页上糊成一片。
func npPopPanel(p npPopPalette, col ui.Element) ui.Element {
	shadow := s.RGBA(0, 0, 0, 0.18)
	if p.dark {
		shadow = s.RGBA(0, 0, 0, 0.35)
	}
	return col.Style(s.Padding(6), s.Gap(2), s.Radius(12), s.Background(p.bg), s.BorderWidth(1), s.BorderColor(p.border),
		s.Shadow(s.BoxShadow{X: 0, Y: 10, Blur: 32, Spread: 0, Color: shadow}))
}

// npAttachAbove 把浮层面板改锚到按钮上方、右缘对齐（PopoverBase 默认在下方左对齐）。
func npAttachAbove(panel, anchor ui.Element) {}

// npJump 跳转前收起正在播放页与两个浮层（主项目 collapseThenRun 的语义）：
// 正在播放页是铺满内容区的常驻浮层，只换路由它仍盖在最上面。
func (a *App) npJump(target string) {
	a.npOpen.Set(false)
	a.setNPQueue(false)
	a.npMoreOpen.Set(false)
	a.npSingerOpen.Set(false)
	a.npQInfoOpen.Set(false)
	a.Router.Push(target)
}

// ===== ⋮ 更多选项菜单 =====

// npMoreMenu 是 ⋮ 按钮的菜单。扁平列表（对齐主项目 openMoreMenu）：
// 无在播曲时只留「未在播放」空态，翻译与歌词大小照旧在。
func (a *App) npMoreMenu(anchor ui.Element) {
	p := npPopFor(ui.Current().Theme())
	ui.PopoverBase(anchor, a.npMoreOpen, func(panel ui.Element) {
		npAttachAbove(panel, anchor)
		npPopPanel(p, ui.Column().Style(s.MinWidth(208))).Children(func() {
			cur, hasCur := a.PL.Current()
			if !hasCur {
				npMenuEmpty(p, "未在播放")
			} else {
				a.npMenuJumps(p, cur)
			}
			a.npMenuAuxRow(p)
			a.npMenuSizeRow(p)
			a.npMenuDelayRow(p)
		})
	}, ui.Placement{Side: ui.SideTop, Align: s.End, Offset: 8})
}

// npMenuJumps 是三组跳转项：同名搜索、跳转歌手、跳转专辑。
//
// 多歌手不再平铺成「跳转歌手：xxx」把一级菜单撑长：一级只留一条「跳转歌手」，
// 点开次级菜单再选具体歌手（与播放条右键菜单同款）。单歌手仍直接点即跳。
func (a *App) npMenuJumps(p npPopPalette, cur player.Song) {
	search, hasSearch := sameNameSearchRoute(cur)
	npMenuItem(p, "同名搜索", !hasSearch, func() {
		a.npJump(search)
	})

	singers := singersWithMid(cur)
	switch len(singers) {
	case 0:
		npMenuItem(p, "跳转歌手", true, nil)
	case 1:
		g := singers[0]
		npMenuItem(p, "跳转歌手", false, func() {
			a.npJump(singerJumpRoute(g))
		})
	default:
		item := npMenuItemArrow(p, "跳转歌手", false, func() {
			a.npSingerOpen.Set(!a.npSingerOpen.Get())
		})
		ui.PopoverBase(item, a.npSingerOpen, func(panel ui.Element) {
			npAttachAbove(panel, item)
			npPopPanel(p, ui.Column().Style(s.MinWidth(148))).Children(func() {
				for _, g := range singers {
					g := g
					npMenuItem(p, g.Name, false, func() {
						a.npJump(singerJumpRoute(g))
					})
				}
			})
		}, ui.Placement{Side: ui.SideRight, Align: s.Start, Offset: 4})
	}

	album, hasAlbum := albumJumpRoute(cur)
	npMenuItem(p, "跳转专辑", !hasAlbum, func() {
		a.npJump(album)
	})
}

// npMenuAuxRow 是歌词辅助行三档选择：关闭 / 翻译 / 音译。两路共用
// 歌词下方同一行，所以这里做互斥单选，不做两个独立开关。
func (a *App) npMenuAuxRow(p npPopPalette) {
	cur := a.PL.LyricAuxMode()
	row := ui.Column().Style(s.Width(s.Fill), s.Padding(7, 10), s.Radius(8), s.Gap(7))
	row.Children(func() {
		ui.Text("歌词辅助行").Style(s.FontSize(fz(13)), s.TextColor(p.dim))
		ui.Row().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
			options := []struct{ id, label string }{
				{"off", "关闭"},
				{"translation", "翻译"},
				{"romanization", "音译"},
			}
			for _, opt := range options {
				opt := opt
				b := ui.ButtonBase().Style(s.Grow(1), s.Height(28), s.Radius(7), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1), s.BorderColor(p.border)).Style(hoverFade, s.Hover(s.Background(p.hover)))
				b.Children(func() {
					ui.Text(opt.label).Style(s.FontSize(fz(11.5)), s.TextColor(p.dim))
				})
				if cur == opt.id {
					b.Style(s.Background(p.hover)).Style(s.BorderWidth(1), s.BorderColor(p.text.Alpha(0.35)))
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
func (a *App) npMenuSizeRow(p npPopPalette) {
	lines, state := a.PL.LyricLines()
	if state != "ok" || len(lines) == 0 {
		return
	}
	val := a.Conf.Float("Style.LyricScale", 100) / 100
	if a.lyricScaleSig == nil {
		a.lyricScaleSig = ui.NewSignal(val)
	}
	row := ui.Row().Style(s.Width(s.Fill), s.Padding(5, 10), s.Radius(8), s.Align(s.Center), s.Gap(10)).Style(hoverFade, s.Hover(s.Background(p.hover)))
	row.Children(func() {
		ui.Text("歌词大小").Style(s.FontSize(fz(13)), s.TextColor(p.dim), s.Grow(1))
		// 读数跟着步进信号走：步进器一按下就改值，读数不能等整页重建。
		ui.Dynamic(func() {
			ui.Textf("%.0f%%", math.Round(a.lyricScaleSig.Get()*100)).
				Style(s.FontSize(fz(11.5)), s.TextColor(p.dim), s.SingleLine(true))
		})
		st := ui.Stepper(a.lyricScaleSig, 0.7, 1.5, 0.1).Label("歌词大小调节")
		st.OnChange(func() {
			// 只写配置：信号这一步已经由步进器写过了，歌词列的局部 Dynamic
			// 跟着它重建（见 npLyricPane）。这里【不】能 invalidate——整页
			// 重建会把按住的步进器换掉，连发当场断掉。
			a.Conf.Set("Style.LyricScale", math.Round(a.lyricScaleSig.Get()*100))
		})
	})
}

// npMenuDelayRow 是歌词延迟行：− / 读数（点击归零）/ +，0.1s 一档、±10s，
// 按歌曲记录（见 lyricdelay.go）。正数歌词更晚出现，负数更早出现。
//
// 无歌词或没有当前曲时不出现（调了也没东西可调）；与歌词大小行同一版式。
func (a *App) npMenuDelayRow(p npPopPalette) {
	cur, hasCur := a.PL.Current()
	if !hasCur || lyricDelaySongKey(cur) == "" {
		return
	}
	lines, state := a.PL.LyricLines()
	if state != "ok" || len(lines) == 0 {
		return
	}
	row := ui.Row().Style(s.Width(s.Fill), s.Padding(5, 10), s.Radius(8), s.Align(s.Center), s.Gap(10)).Style(hoverFade, s.Hover(s.Background(p.hover)))
	// 读数与按钮禁用态绑定在局部信号上：调延迟只更新菜单这一行，不触发
	// 整页重建（浮层开着时整页重建会把菜单连同锚点拆掉；这里也不需要等
	// 压后的重建才看到新读数）。
	delaySig := ui.NewSignal(a.lyricDelayMs(cur))
	apply := func(next int) {
		next = normalizeLyricDelay(next)
		a.setLyricDelayMs(cur, next)
		delaySig.Set(a.lyricDelayMs(cur))
	}
	row.Children(func() {
		ui.Text("歌词延迟").Style(s.FontSize(fz(13)), s.TextColor(p.dim), s.Grow(1), s.SingleLine(true))
		ui.Dynamic(func() {
			ms := delaySig.Get()
			a.npDelayButton(p, "−", "歌词提前 0.1 秒", ms <= -lyricDelayLimit, func() {
				apply(ms - lyricDelayStep)
			})
			val := ui.ButtonBase().Style(s.MinWidth(46), s.Height(22), s.Padding(0, 4), s.Radius(7), s.Align(s.Center), s.Justify(s.Center)).Style(hoverFade, s.Hover(s.Background(p.hover), s.TextColor(p.text)))
			val.Tooltip("点击归零（本曲）")
			val.Label("重置歌词延迟")
			val.Children(func() {
				ui.Text(fmtLyricDelay(ms)).Style(s.FontSize(fz(11.5)), s.TextColor(p.dim), s.SingleLine(true))
			})
			val.OnClick(func() {
				apply(0)
			})
			a.npDelayButton(p, "+", "歌词延后 0.1 秒", ms >= lyricDelayLimit, func() {
				apply(ms + lyricDelayStep)
			})
		})
	})
}

// npDelayButton 是延迟行两侧的圆钮。Label/Tooltip 用完整动作文案，读屏与
// 测试（也是按钮的可访问名）都能找到，可见字符只留 − / +。
func (a *App) npDelayButton(p npPopPalette, glyph, label string, disabled bool, run func()) {
	b := ui.ButtonBase().Style(s.Width(22), s.Height(22), s.Radius(11), s.Align(s.Center), s.Justify(s.Center)).Style(hoverFade, s.Hover(s.Background(p.hover), s.TextColor(p.text)))
	b.Label(label)
	b.Tooltip(label)
	b.Children(func() {
		ui.Text(glyph).Style(s.FontSize(fz(14)), s.TextColor(p.dim), s.SingleLine(true))
	})
	if disabled {
		b.Disabled(true).Style(ui.LiveOpacity(0.35))
		return
	}
	b.OnClick(func() {
		run()
	})
}

// npMenuItem 是菜单里的一条跳转项。禁用项不响应点击（对齐主项目 disabled 按钮）。
func npMenuItem(p npPopPalette, label string, disabled bool, run func()) ui.Element {
	return npMenuItemWithArrow(p, label, false, disabled, run)
}

// npMenuItemArrow 是带「›」提示的菜单项：点开次级菜单（如多歌手时的跳转歌手）。
func npMenuItemArrow(p npPopPalette, label string, disabled bool, run func()) ui.Element {
	return npMenuItemWithArrow(p, label, true, disabled, run)
}

func npMenuItemWithArrow(p npPopPalette, label string, arrow, disabled bool, run func()) ui.Element {
	item := ui.ButtonBase().Style(s.Width(s.Fill), s.Padding(7, 10), s.Radius(8)).Style(hoverFade, s.Hover(s.Background(p.hover), s.TextColor(p.text)))
	// 文字必须包进 item.Children：MyGo 的元素挂给当前构建栈的父节点，
	// 不包就是按钮的兄弟，点文字命不中按钮。
	item.Children(func() {
		// Grow(1) 把文字撑满行宽：ButtonBase 自带 .Style(s.Align(s.Center), s.Justify(s.Center))，不撑的话
		// 标签会在行里居中，跟主项目 .np-menu-item 的左对齐不符。
		ui.Text(label).Style(s.FontSize(fz(13)), s.TextColor(p.dim), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
		if arrow {
			ui.Text("›").Style(s.FontSize(fz(13)), s.TextColor(p.dim), s.SingleLine(true))
		}
	})
	if disabled {
		item.Disabled(true).Style(ui.LiveOpacity(0.45))
		return item
	}
	item.OnClick(func() {
		run()
	})
	return item
}

// npMenuEmpty 是菜单的空态行（主项目 .np-menu-empty）。
func npMenuEmpty(p npPopPalette, text string) {
	ui.Text(text).Style(s.FontSize(fz(12)), s.TextColor(p.text2), s.SingleLine(true))
}

// ===== 音质胶囊：只读音频流信息浮窗 =====

// npQualityInfo 是音质胶囊的浮窗：展示当前播放流的参数，不改任何设置。
func (a *App) npQualityInfo(anchor ui.Element) {
	p := npPopFor(ui.Current().Theme())
	ui.PopoverBase(anchor, a.npQInfoOpen, func(panel ui.Element) {
		npAttachAbove(panel, anchor)
		npPopPanel(p, ui.Column().Style(s.MinWidth(228), s.Padding(10, 12))).Children(func() {
			a.npQInfoBody(p)
		})
	}, ui.Placement{Side: ui.SideTop, Align: s.End, Offset: 8})
}

// npQInfoBody 浮窗内容：标题 + 档位徽标 + 参数行（或空态）。
// 流参数不占 resolve 协商的关键路径——浮窗开着才探测，回来前先给「探测中…」。
func (a *App) npQInfoBody(p npPopPalette) {
	_, hasCur := a.PL.Current()
	st := a.PL.Stream()

	head := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(14))
	head.Children(func() {
		ui.Text("音频流信息").Style(s.FontSize(fz(11)), s.TextColor(p.text2), s.Grow(1))
		if hasCur && st != nil {
			// 档位徽标（主项目 qi-tier）：回退了要写明，不然对不上播放条的 ↓ 前缀。
			label := st.TierLabel
			if label == "" {
				label = qualityLabel(st.Tier, false)
			}
			if st.Degraded {
				label += "（已回退）"
			}
			ui.Text(label).Style(s.FontSize(fz(11)), s.FontWeight(600), s.TextColor(p.dim))
		}
	})
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.line))

	switch {
	case !hasCur:
		npQIEmpty(p, "未在播放")
	case st == nil || st.URL == "":
		npQIEmpty(p, "等待播放流…")
	default:
		state, info := a.npQInfo.lookup(st.URL, st.Size, a.PL.Duration(), a.viewCallback(a.qinfoRedraw))
		if state != qinfoDone {
			npQIEmpty(p, "探测中…")
			return
		}
		if info == nil {
			npQIEmpty(p, "流信息不可用")
			return
		}
		npQIRow(p, "编码格式", info.Codec)
		npQIRow(p, "采样率", info.FmtSampleRate())
		npQIRow(p, "采样精度", info.FmtBitDepth())
		npQIRow(p, "码率", info.FmtBitrate())
		npQIRow(p, "声道", info.FmtChannels())
	}
}

// npQIRow 是参数行：左标签、右数值（主项目 qi-row 的两栏形态）。
func npQIRow(p npPopPalette, label, value string) {
	row := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(16), s.Padding(3, 2))
	row.Children(func() {
		ui.Text(label).Style(s.FontSize(fz(12.5)), s.TextColor(p.text2), s.SingleLine(true))
		ui.Spacer()
		ui.Text(value).Style(s.FontSize(fz(12.5)), s.FontWeight(500), s.TextColor(p.text), s.SingleLine(true), s.Ellipsis("…"))
	})
}

func npQIEmpty(p npPopPalette, text string) {
	ui.Text(text).Style(s.FontSize(fz(12)), s.TextColor(p.text2), s.SingleLine(true))
}

// ===== 流参数探测缓存 =====

const (
	qinfoIdle = iota
	qinfoPending
	qinfoDone
)

// streamFetch 是流参数探测入口，测试可替换。
var streamFetch = streaminfo.Fetch

// qinfoRedraw 是流参数探测回来后的重绘入口：这份数据只服务音频流信息浮窗，
// 所以浮窗开着时必须照常重建，否则它会一直停在「探测中…」；浮窗没开时按普通
// 后台回填处理，不为它把此刻开着的另一个浮层拆掉（见 invalidateOverlayData）。
func (a *App) qinfoRedraw() { a.invalidateOverlayData(a.npQInfoOpen) }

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
