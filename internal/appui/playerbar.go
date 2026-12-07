package appui

import (
	"sync"

	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// qualityShort 是档位短标签。
var qualityShort = map[string]string{
	"auto": "自动", "master": "Master", "atmos71": "全景7.1", "atmos51": "全景5.1",
	"atmos2": "臻品2.0", "flac": "FLAC", "640ogg": "640K", "320ogg": "320K",
	"320": "320K", "128": "128K", "weiyun": "微云",
}

func qualityLabel(tier string, degraded bool) string {
	if tier == "" {
		tier = "auto"
	}
	s := qualityShort[tier]
	if s == "" {
		s = tier
	}
	if degraded {
		return "↓" + s
	}
	return s
}

// barH 是底部播放条的高度。
const barH = 84.0

// barHits 收集这一帧播放条里的交互控件。整条 bar 现在同时是进度条：
// 按下空白处开始 seek，之后指针越过任何按钮都仍由 bar 捕获；按下按钮
// 则把手势原样留给按钮。这样既恢复“整条控制条即进度条”，也不会重演
// Issue 1——拖过控件后丢掉 pressed、离不开 0:00。
type barHits struct {
	rects []ui.Rect
}

func (h *barHits) add(els ...ui.Element) {
	for _, el := range els {
		if el != (ui.Element{}) {
			h.rects = append(h.rects, el.Bounds())
		}
	}
}

func (h *barHits) over(x, y float32) bool {
	for _, r := range h.rects {
		if x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H {
			return true
		}
	}
	return false
}

// playerBar 是底部播放条：整条背景就是进度填充，左边是正在播放的唱片，
// 中间是传输键与时间，右边是音质、音量与队列。布局借用桌面播放器的三段式
// 信息层级，但不使用 macOS 的交通灯、玻璃材质或浮动胶囊。
func (a *App) playerBar(t *ui.Theme) {
	cur, hasCur := a.PL.Current()

	// 进度比例（拖拽中用拖拽值预览）
	frac := float32(0)
	if hasCur && a.PL.Duration() > 0 {
		frac = float32(a.PL.Position() / a.PL.Duration())
	}
	if a.seekDragging {
		frac = a.seekFrac
	}

	// 播放条贴满窗口底部：左右顶到窗口边缘，上边紧接内容区/菜单栏。
	// 默认 Stretch 会把容器宽度完整交给条子，不额外留浮动卡片式外边距。
	// TODO(mygo 1.0): .Style(style.Background(a.barBg(t))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	bar := ui.Row().Style(style.Height(barH), style.Padding(9, 16), style.Gap(18), style.Align(style.Center), style.Background(a.barBg(t)), style.Margin(0), style.Radius(0), style.Cursor(style.CursorResizeEW)).Focusable().FocusRing(false).Role(ui.RoleSlider).Label("播放进度")
	a.barRepaint = bar.Repaint

	// 进度要缓动：位置采样只有 5Hz（player tick 200ms），直接用采样值画
	// 会一格一格跳。拖拽时不做缓动，要跟手。
	fill := frac
	if !a.seekDragging {
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui
		fill = frac
	}
	bar.Range(0, 1, float64(fill))
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		// Dragging writes seekFrac and repaints without rebuilding the view
		// (a rebuild would take the pressed node away), so read the live
		// preview here rather than the fill captured as the bar was made.
		fill := frac
		if a.seekDragging {
			fill = a.seekFrac
		}
		// 整条控制条的底色就是已播放部分：填充铺满高度，边界处加一条
		// 细信号线，既能一眼看出进度，也不需要在控件下面再藏一条轨道。
		if fill > 0.001 {
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * fill, H: r.H},
				a.glowNow.Alpha(0.28), 0)
			if fill < 0.999 {
				p.Fill(ui.Rect{X: r.X + r.W*fill - 1, Y: r.Y, W: 2, H: r.H},
					a.glowNow.Alpha(0.58), 0)
			}
		} else if a.PL.Duration() > 0 {
			// At 0:00 the fill is empty, so keep the playhead visible at
			// the very start as the "this whole bar is the progress bar" cue.
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: 2, H: r.H}, a.glowNow.Alpha(0.58), 0)
		}
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 1}, a.glowNow.Alpha(0.35), 0)
		if a.seekDragging {
			p.Fill(ui.Rect{X: r.X + r.W*fill - 1, Y: r.Y, W: 2, H: r.H}, style.Hex("#ffffff"), 0)
		}
	})

	var hits barHits
	bar.Children(func() {
		hits.add(a.barTrack(t, cur, hasCur)...)

		center := ui.Column().Style(style.Width(440), style.Shrink(1), style.MinWidth(300), style.Gap(3), style.Align(style.Stretch))
		center.Children(func() {
			hits.add(a.barTransport(t)...)
			a.barTimes(t)
		})

		hits.add(a.barUtilities(t)...)
	})
	a.barSeekInput(bar, hits)
	a.barSeekKeyboard(bar)
}

// barTrack is the left third: one click target for the cover and metadata,
// with the favourite control separated so liking a song never opens the
// now-playing view by accident.
func (a *App) barTrack(t *ui.Theme, cur player.Song, hasCur bool) []ui.Element {
	var hits []ui.Element
	ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(150), style.Align(style.Center), style.Gap(10)).Children(func() {
		// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
		info := ui.ButtonBase().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(11), style.Align(style.Center)).Style(hoverFade).Label("正在播放")
		info.Children(func() {
			// TODO(mygo 1.0): .Style(style.Background(t.SurfaceHover)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			cover := ui.Box().Style(style.Width(52), style.Height(52)).Style(style.NoShrink(true), style.Radius(8), style.Overflow(style.Clip), style.Background(t.SurfaceHover))
			cover.Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if art := a.Covers.Get(a.songCoverURL(cur, 300), a.invalidate); art != nil {
					ui.Image(art).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
				} else {
					ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						// TODO(mygo 1.0): .Style(style.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(Icons["note"]).Style(style.FontSize(fz(20)), style.TextColor(t.TextMuted), style.AlignSelf(style.Center))
					})
				}
			})

			title := "Quaver Astra"
			sub := "双击歌曲开始播放"
			if a.PL.Loading() {
				title = "加载中…"
				sub = "正在准备音频"
			} else if e := a.PL.Error(); e != "" {
				title = "播放失败"
				sub = e
			} else if hasCur {
				title = cur.DisplayName()
				sub = cur.Artists
			}
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(title).Style(style.FontSize(fz(13.5)), style.FontWeight(700), style.SingleLine(true), style.Ellipsis("…"))
				// TODO(mygo 1.0): .Style(style.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(sub).Style(style.FontSize(fz(11.5)), style.TextColor(t.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
			})
		})
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if false {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			info.Style(style.Background(t.SurfaceHover.Alpha(0.5)))
		}
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		info.OnClick(func() {
			if hasCur {
				a.npOpen.Set(!a.npOpen.Get())
				// 重新打开时右栏回到默认的歌词；浮层也一并收起，不然旧菜单还挂着。
				a.npQueue = false
				a.npMoreOpen.Set(false)
				a.npQInfoOpen.Set(false)
			}
		})
		a.keepPress(info)
		if hasCur {
			info.ContextMenu(func(m *ui.Menu) { a.barTrackMenu(m, cur) })
		}
		hits = append(hits, info)
		if hasCur && cur.CloudFileID == "" {
			hits = append(hits, a.loveBtn(cur, hasCur, t))
		} else {
			ui.Box().Style(style.Width(32), style.Height(32))
		}
	})
	return hits
}

// barTrackMenu 是播放条歌曲信息区的右键菜单：跳转歌手 / 跳转专辑 / 同名搜索。
// 跳转前走 npJump，正在播放页开着时先收起，否则换了路由仍被整页浮层盖住。
// 多歌手时「跳转歌手」收进子菜单，避免菜单被三四个歌手名撑长。
func (a *App) barTrackMenu(m *ui.Menu, cur player.Song) {
	singers := singersWithMid(cur)
	switch len(singers) {
	case 0:
		m.Item("跳转歌手").Disabled(true)
	case 1:
		g := singers[0]
		m.Item("跳转歌手").OnClick(func() {
			a.npJump(singerJumpRoute(g))
		})
	default:
		m.Submenu("跳转歌手", func(m *ui.Menu) {
			for _, g := range singers {
				g := g
				m.Item(g.Name).OnClick(func() {
					a.npJump(singerJumpRoute(g))
				})
			}
		})
	}

	album, hasAlbum := albumJumpRoute(cur)
	m.Item("跳转专辑").Disabled(!hasAlbum).OnClick(func() {
		a.npJump(album)
	})

	search, hasSearch := sameNameSearchRoute(cur)
	m.Item("同名搜索").Disabled(!hasSearch).OnClick(func() {
		a.npJump(search)
	})
}

// barTransport keeps the five transport controls together above the time.
// Radio keeps played history in the queue, so prev stays available there
// (disabled only at the session head); shuffle and repeat still disappear.
func (a *App) barTransport(t *ui.Theme) []ui.Element {
	var hits []ui.Element
	ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Align(style.Center), style.Gap(7)).Children(func() {
		radio := a.PL.RadioActive()
		if !radio {
			hits = append(hits, a.shuffleBtn(t))
		}
		if radio && !a.PL.CanPrev() {
			hits = append(hits, a.iconBtnDisabled("prev", "电台开头，没有更早的歌曲", 20))
		} else {
			hits = append(hits, a.iconBtn("prev", "上一首"+a.hotkeyTip(hkPrev), 20, func() { a.PL.Prev() }))
		}
		hits = append(hits, a.playBtn(t))
		hits = append(hits, a.iconBtn("next", "下一首"+a.hotkeyTip(hkNext), 20, func() { a.PL.Next(false) }))
		if !radio {
			hits = append(hits, a.modeBtn(t))
		}
	})
	return hits
}

func (a *App) barTimes(t *ui.Theme) {
	pos := a.PL.Position()
	if a.seekDragging {
		pos = float64(a.seekFrac) * a.PL.Duration()
	}
	ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Align(style.Center), style.Gap(4)).Children(func() {
		// TODO(mygo 1.0): .Style(style.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(fmtTime(pos)).Style(style.Font("monospace"), style.FontSize(fz(10)), style.TextColor(t.TextMuted))
		// TODO(mygo 1.0): .Style(style.TextColor(t.TextMuted.Alpha(0.55))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("/").Style(style.Font("monospace"), style.FontSize(fz(10)), style.TextColor(t.TextMuted.Alpha(0.55)))
		// TODO(mygo 1.0): .Style(style.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(fmtTime(a.PL.Duration())).Style(style.Font("monospace"), style.FontSize(fz(10)), style.TextColor(t.TextMuted))
	})
}

// barSeekInput handles the whole bar as one slider. A press on a control
// is left for that control; a press on the bar itself takes the pointer,
// so the following moves keep arriving here even when they cross the
// cover, transport or utility buttons. That capture is the Issue 1 guard.
func (a *App) barSeekInput(bar ui.Element, hits barHits) {
	bar.OnPointer(func(ev ui.PointerEvent) {
		width := bar.Bounds().W
		if width <= 0 {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 || a.PL.Duration() <= 0 {
				return
			}
			a.hold.Store(true)
			a.seekDragging = true
			a.seekFrac = seekFracAt(ev.X, width)
			bar.Repaint()
		case ui.PointerMove:
			if !a.seekDragging {
				return
			}
			a.seekFrac = seekFracAt(ev.X, width)
			bar.Repaint()
		case ui.PointerRelease:
			a.hold.Store(false)
			if !a.seekDragging {
				return
			}
			a.seekDragging = false
			a.seekFrac = seekFracAt(ev.X, width)
			if a.PL.Duration() > 0 {
				a.PL.SeekTo(float64(a.seekFrac))
			}
			// 不在事件回调里立刻重建：那会把正在处理本次释放的树换掉。
			// 下一帧再刷新即可。
			a.animationFrame()
		case ui.PointerCancel:
			a.hold.Store(false)
			a.seekDragging = false
			a.animationFrame()
		}
	})
}

func (a *App) barSeekKeyboard(bar ui.Element) {
	bar.OnKey(func(ev ui.KeyEvent) bool {
		pos := a.PL.Position()
		dur := a.PL.Duration()
		switch {
		case ev.Key == ui.KeyHome:
			a.PL.SeekTo(0)
		case ev.Key == ui.KeyEnd:
			a.PL.SeekTo(1)
		case dur > 0 && ev.Key == ui.KeyLeft:
			a.PL.SeekTo(clampF64(pos/dur-0.01, 0, 1))
		case dur > 0 && ev.Key == ui.KeyRight:
			a.PL.SeekTo(clampF64(pos/dur+0.01, 0, 1))
		default:
			return false
		}
		a.invalidate()
		return true
	})
}

func (a *App) barUtilities(t *ui.Theme) []ui.Element {
	var hits []ui.Element
	ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(140), style.Justify(style.End), style.Align(style.Center), style.Gap(2)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.PL.RadioActive() {
			// TODO(mygo 1.0): .Style(style.BorderWidth(t.Accent.Alpha(0.38))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Padding(3, 8), style.Radius(6), style.BorderWidth(1), style.BorderColor(t.Accent.Alpha(0.38)), style.Margin(0, 6, 0, 0)).Children(func() {
				// TODO(mygo 1.0): .Style(style.TextColor(t.Accent)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("∞ 无限电台").Style(style.FontSize(fz(10.5)), style.FontWeight(700), style.TextColor(t.Accent))
			})
		}
		hits = append(hits, a.qualityPill(t))
		hits = append(hits, a.volumeCtl(t))
		if !a.PL.RadioActive() {
			hits = append(hits, a.queueBtn(t))
		}
	})
	return hits
}

func clampF32(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clampF64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func seekFracAt(x, width float32) float32 {
	if width <= 0 {
		return 0
	}
	// 10 DIPs at each end snap to the exact endpoints. This is both easier
	// to hit and the regression guard for the old "cannot drag to 0" bug.
	if x <= 10 {
		return 0
	}
	if x >= width-10 {
		return 1
	}
	return clampF32(x / width)
}

func (a *App) playBtn(t *ui.Theme) ui.Element {
	// TODO(mygo 1.0): .Style(style.Background(t.Text)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	btn := ui.ButtonBase().Style(style.Width(40), style.Height(40)).Style(style.Radius(20), style.Align(style.Center), style.Justify(style.Center), style.Background(t.Text))
	// tooltip 里带上快捷键：播放条是纯图标按钮，用户得知道能不能用键盘控制。
	btn.Tooltip("播放/暂停" + a.hotkeyTip(hkPlayPause))
	btn.Label("播放/暂停")
	// 悬停压暗（主项目 .pb-play 是 transform: scale，MyGo 的元素没有缩放，
	// 用透明度做同一件事），走 Animate 让它是缓动的而不是硬切。
	o := float32(1)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if false {
		o = 0.85
	}
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui
	btn.Style(ui.LiveOpacity(o))
	btn.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.PL.Loading() {
			sp := ui.Spinner()
			// TODO(mygo 1.0): .AlignSelf is an attribute now: put s.AlignSelf(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			sp.Style(style.TextColor(t.Background), style.AlignSelf(style.Center))
			return
		}
		name := "play"
		if a.PL.Playing() {
			name = "pause"
		}
		// TODO(mygo 1.0): .Style(style.TextColor(t.Background)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(Icons[name]).Style(style.FontSize(fz(20)), style.TextColor(t.Background), style.AlignSelf(style.Center))
	})
	btn.OnClick(func() {
		a.PL.PlayOrPause()
	})
	return a.keepPress(btn)
}

// iconBtn 是播放条上的圆形图标按钮。label 用于无障碍 tooltip——
// 纯图标按钮没有文字说明，键盘/读屏用户无从得知其作用。
func (a *App) iconBtn(icon, label string, size float32, fn func()) ui.Element {
	// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
	b := ui.ButtonBase().Style(style.Width(32), style.Height(32)).Style(style.Radius(16), style.Align(style.Center), style.Justify(style.Center)).Style(hoverFade)
	b.Children(func() {
		ui.Icon(Icons[icon]).Style(style.FontSize(fz(size)), style.AlignSelf(style.Center))
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if false {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(style.Palette.SurfaceHover))
	}
	if label != "" {
		b.Tooltip(label)
	}
	b.OnClick(func() {
		fn()
	})
	return a.keepPress(b)
}

// iconBtnDisabled 是保持占位但不接受点击的图标按钮。电台的上一首用它，
// 避免布局在中段塌掉；禁用态压暗，tooltip 说明原因。
func (a *App) iconBtnDisabled(icon, label string, size float32) ui.Element {
	b := ui.ButtonBase().Style(style.Width(32), style.Height(32)).Style(style.Radius(16), style.Align(style.Center), style.Justify(style.Center), style.Opacity(0.34))
	b.Children(func() {
		ui.Icon(Icons[icon]).Style(style.FontSize(fz(size)), style.AlignSelf(style.Center))
	})
	b.Disabled(true)
	if label != "" {
		b.Tooltip(label)
	}
	return b
}

// queueBtn 是播放条上的队列开关。正在播放页开着时它切换右栏（歌词 ↔ 队列）；
// 页面没开时它开关内容区右侧的停靠栏。
func (a *App) queueBtn(t *ui.Theme) ui.Element {
	onNP := a.npOpen.Get() && !a.PL.RadioActive()
	open := a.queueOpen.Get()
	if onNP {
		open = a.npQueue
	}
	// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
	b := ui.ButtonBase().Style(style.Width(32), style.Height(32)).Style(style.Radius(16), style.Align(style.Center), style.Justify(style.Center)).Style(hoverFade)
	b.Children(func() {
		ic := ui.Icon(Icons["queue"]).Style(style.FontSize(fz(18)), style.AlignSelf(style.Center))
		if open {
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			ic.Style(style.TextColor(t.Accent))
		}
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case open:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(t.Accent.Alpha(0.13)))
	case false:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(t.SurfaceHover))
	}
	b.Tooltip("播放队列")
	b.Label("播放队列")
	// TODO(mygo 1.0): this handler changes a.npQueue, a.npMoreOpen.Get(), a.npQInfoOpen.Get(), a.queueJumpPending, a.queueOpen.Get(), which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		if onNP {
			a.npQueue = !a.npQueue
			if a.npQueue {
				// 正在播放页的 ⋮ 菜单/音质浮窗和右栏抢同一块区域：
				// 开队列时先收掉，不然它们会被压在队列底下点不到。
				a.npMoreOpen.Set(false)
				a.npQInfoOpen.Set(false)
				a.queueJumpPending = true
			}
		} else {
			a.queueOpen.Set(!a.queueOpen.Get())
			if a.queueOpen.Get() {
				a.queueJumpPending = true
			}
			a.Conf.Set("Window.QueueOpen", a.queueOpen.Get())
		}
		// npQueue is a plain field read as the view is made: ask for a frame
		// so switching lyrics ↔ queue actually shows.
		a.invalidate()
	})
	return a.keepPress(b)
}

func (a *App) volumeCtl(t *ui.Theme) ui.Element {
	icon := "volHigh"
	v := a.PL.Volume()
	switch {
	case a.PL.Muted() || v <= 0:
		icon = "volMute"
	case v < 0.33:
		icon = "volLow"
	case v < 0.66:
		icon = "volMid"
	}
	// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
	b := ui.ButtonBase().Style(style.Width(32), style.Height(32)).Style(style.Radius(16), style.Align(style.Center), style.Justify(style.Center)).Style(hoverFade)
	b.Children(func() { ui.Icon(Icons[icon]).Style(style.FontSize(fz(17)), style.AlignSelf(style.Center)) })
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if false {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(t.SurfaceHover))
	}
	b.Tooltip("音量")
	b.Label("音量")
	// TODO(mygo 1.0): this handler changes a.volOpen.Get(), which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		a.volOpen.Set(!a.volOpen.Get())
	})
	// 用 PopoverBase 自己画面板：ui.Popover 已经带一层主题边框/内边距，
	// 再套一个带边框的 Column 就会看到内外两条圆角描边。
	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep a.volOpen.Get() in a *ui.Signal and pass it
	ui.PopoverBase(b, a.volOpen, func(panel ui.Element) {
		panel.Style(style.Width(220), style.Padding(12), style.Gap(10), style.Background(style.Palette.Surface), style.Radius(12),
			style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 32, Spread: 0, Color: style.RGBA(0, 0, 0, 0.18)}))
		panel.Children(func() {
			if a.volSig == nil {
				a.volSig = ui.NewSignal(a.PL.Volume())
			}
			vol := a.volSig.Get()
			sl := ui.Slider(a.volSig, 0, 1).Style(style.Width(style.Fill))
			sl.OnChange(func() { a.PL.SetVolume(a.volSig.Get()) })
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
				linkButton("静音", func() { a.PL.ToggleMute() })
				ui.Spacer()
				// TODO(mygo 1.0): .Style(style.TextColor(t.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%d%%", int(vol*100)).Style(style.FontSize(fz(12)), style.TextColor(t.TextMuted))
			})
		})
	})
	return a.keepPress(b)
}

func (a *App) modeBtn(t *ui.Theme) ui.Element {
	icon := "loopAll"
	if a.PL.Mode() == "one" {
		icon = "loopOne"
	}
	return a.iconBtn(icon, "循环模式", 17, func() { a.PL.CycleMode() })
}

func (a *App) shuffleBtn(t *ui.Theme) ui.Element {
	// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
	shuf := ui.ButtonBase().Style(style.Width(32), style.Height(32)).Style(style.Radius(16), style.Align(style.Center), style.Justify(style.Center)).Style(hoverFade)
	shuf.Children(func() {
		ic := ui.Icon(Icons["shuffle"]).Style(style.FontSize(fz(16)), style.AlignSelf(style.Center))
		if a.PL.Shuffle() {
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			ic.Style(style.TextColor(t.Accent))
		}
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if false {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		shuf.Style(style.Background(t.SurfaceHover))
	}
	shuf.Tooltip("随机播放")
	shuf.OnClick(func() {
		a.PL.SetShuffle(!a.PL.Shuffle())
	})
	return a.keepPress(shuf)
}

// qualityPill 是播放条上的音质胶囊（浅色底，跟随主题）。
func (a *App) qualityPill(t *ui.Theme) ui.Element {
	// TODO(mygo 1.0): .Style(style.BorderWidth(t.Border)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
	pill := ui.ButtonBase().Style(style.Padding(3, 10), style.Radius(999), style.BorderWidth(1), style.BorderColor(t.Border)).Style(hoverFade)
	pill.Children(func() {
		ui.Text(a.qualityText()).Style(style.FontSize(fz(11)), style.FontWeight(600))
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if false {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		pill.Style(style.Background(t.SurfaceHover))
	}
	pill.Tooltip("音质")
	pill.Label("音质")
	// 微云文件没有 QQ 音质档位可切，胶囊只展示来源。
	if cur, ok := a.PL.Current(); ok && cur.CloudFileID != "" {
		return pill
	}
	// 提前按当前曲目取一次可播档位；点开菜单时通常已经就位，未就位则先退回
	// 完整档位表，探测回来后再重绘。
	if cur, ok := a.PL.Current(); ok {
		a.qualTiers.lookup(cur.Mid, a.loadSongTiers, a.invalidate)
	}
	// TODO(mygo 1.0): this handler changes a.qualityOpen.Get(), which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	pill.OnClick(func() {
		a.qualityOpen.Set(!a.qualityOpen.Get())
	})
	a.qualityMenu(pill, t.Text, t.Accent.Alpha(0.12), t.SurfaceHover)
	return a.keepPress(pill)
}

// qualityText 当前生效音质的展示文本（会话覆盖优先于配置）。
func (a *App) qualityText() string {
	tier := a.PL.Quality()
	degraded := false
	if st := a.PL.Stream(); st != nil {
		tier = st.Tier
		degraded = st.Degraded
	}
	return qualityLabel(tier, degraded)
}

// qualityMenu 是音档选择菜单。播放条与正在播放页共用——两处只有配色不同，
// 逻辑（选中项高亮、切换后关闭、写回配置）完全一致。
func (a *App) qualityMenu(anchor ui.Element, fg style.Color, activeBg, hoverBg style.Color) {
	// 同上：PopoverBase 只画一层，避免内外双边框。
	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep a.qualityOpen.Get() in a *ui.Signal and pass it
	ui.PopoverBase(anchor, a.qualityOpen, func(panel ui.Element) {
		panel.Style(style.Width(210), style.Padding(6), style.Background(style.Palette.Surface), style.Radius(12),
			style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 32, Spread: 0, Color: style.RGBA(0, 0, 0, 0.18)}))
		panel.Children(func() {
			var available []string
			if cur, ok := a.PL.Current(); ok {
				available = a.qualTiers.lookup(cur.Mid, a.loadSongTiers, a.invalidate)
			}
			cur := playingQualityTier(a.PL.Quality(), a.PL.Stream())
			if available != nil && cur != "" && cur != "auto" && !tierAllowed(available, cur) {
				// 实际播出档位一定得在菜单里，否则降档后没有任何高亮项。
				available = append(append([]string{}, available...), cur)
			}
			ids, labels := tierLabels(a.PL.TierTable(), available)
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i, id := range ids {
				// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
				item := ui.ButtonBase().Style(style.Width(style.Fill), style.Padding(7, 10), style.Radius(8)).Style(hoverFade)
				sel := cur == id
				item.Children(func() {
					ui.Text(labels[i]).Style(style.FontSize(fz(13)), style.Grow(1))
					if sel {
						ui.Icon(Icons["play"]).Style(style.FontSize(fz(13)), style.TextColor(fg), style.AlignSelf(style.Center))
					}
				})
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if sel {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					item.Style(style.Background(activeBg))
				} else if false {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					item.Style(style.Background(hoverBg))
				}
				// TODO(mygo 1.0): this handler changes a.qualityOpen.Get(), which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				item.OnClick(func() {
					a.qualityOpen.Set(false)
					a.PL.SwitchQuality(id)
				})
			}
		})
	})
}

// playingQualityTier 是切档菜单要高亮的档位：有实际播出流时以流档位为准
// （请求 master 但回退到 flac，就要高亮 flac），没有流时才用请求档位。
func playingQualityTier(requested string, st *player.StreamInfo) string {
	if st != nil && st.Tier != "" {
		return st.Tier
	}
	return requested
}

func tierAllowed(ids []string, id string) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}

// songTierProbe 缓存每首歌实际拥有的档位。nil = 详情尚未返回或请求失败
// （调用方退回完整档位表）；非 nil 空切片 = 详情确认没有任何已知档位。
type songTierProbe struct {
	mu    sync.Mutex
	mid   string
	tiers []string
}

// lookup 返回 mid 对应曲目的档位；首次遇到该 mid 时在后台拉一次详情。
func (q *songTierProbe) lookup(mid string, load func(string) []string, redraw func()) []string {
	if mid == "" {
		return nil
	}
	q.mu.Lock()
	if q.mid == mid {
		tiers := q.tiers
		q.mu.Unlock()
		return tiers
	}
	q.mid, q.tiers = mid, nil
	q.mu.Unlock()

	go func() {
		tiers := load(mid)
		q.mu.Lock()
		if q.mid == mid {
			q.tiers = tiers
		}
		q.mu.Unlock()
		if redraw != nil {
			redraw()
		}
	}()
	return nil
}

// loadSongTiers 拉取歌曲详情并映射成播放器档位 id。请求失败返回 nil，
// 让菜单退回完整档位表而不是露出空列表。
func (a *App) loadSongTiers(mid string) []string {
	if a.API == nil {
		return nil
	}
	var tiers []string
	a.withAPILimit(func() {
		detail, err := a.API.SongDetail(mid)
		if err == nil {
			tiers = detail.TrackInfo.File.AvailableTiers()
		}
	})
	return tiers
}

// loveBtn 是播放条上的红心。
//
// 未收藏态用正文色（t.Text）而不是 t.TextMuted：这是一枚只有轮廓的线框图标，
// 深色底上再降一档亮度就没什么可读性了（用户报的「无红心状态的红心在深色
// 模式无可读性」）。正文色在浅/深两套主题下都有 10:1 以上的对比度；悬停时
// 预演红心色（告诉用户点下去会变成什么），收藏后是实心红心。
func (a *App) loveBtn(s player.Song, hasCur bool, t *ui.Theme) ui.Element {
	if !hasCur {
		return ui.Element{}
	}
	loved := a.PL.IsLoved(s.Mid)
	// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
	b := ui.ButtonBase().Style(style.Width(32), style.Height(32)).Style(style.Radius(16), style.Align(style.Center), style.Justify(style.Center)).Style(hoverFade)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hover := false
	b.Children(func() {
		name, col := heartStyle(loved, hover, t)
		// TODO(mygo 1.0): .Style(style.TextColor(col)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(Icons[name]).Style(style.FontSize(fz(17)), style.TextColor(col), style.AlignSelf(style.Center)).
			Label(loveLabel(loved))
	})
	if !loved && hover {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(t.SurfaceHover))
	}
	b.Tooltip(loveLabel(loved))
	b.OnClick(func() {
		a.PL.ToggleLove(s)
	})
	return a.keepPress(b)
}

func (a *App) barBg(t *ui.Theme) style.Color {
	if t.Dark {
		return style.Hex("#171c18")
	}
	return style.Hex("#fbf8f1")
}
