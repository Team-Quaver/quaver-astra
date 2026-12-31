package appui

import (
	"fmt"
	"sync"
	"time"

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

// barCoverSize 是播放条封面的边长。换曲滑动按这个宽度把整张封面滑过，
// 新旧两层各占一格。
const barCoverSize = 52.0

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
	if a.seekDragging.Load() {
		frac = a.seekFrac
	}

	// 播放条贴满窗口底部：左右顶到窗口边缘，上边紧接内容区/菜单栏。
	// 默认 Stretch 会把容器宽度完整交给条子，不额外留浮动卡片式外边距。
	// 平时不设光标（默认箭头，子按钮自己的光标优先）；只有按在播放条
	// 本体上（statePressed，即 seek 拖拽）才切横向拖拽光标。用 mygo 原生
	// Pressed 状态切换，指针被 bar 捕获移出窗口也仍然生效，且不重建视图。
	bar := ui.Row().Style(style.Height(barH), style.Padding(9, 16), style.Gap(18), style.Align(style.Center), style.Background(a.barBg(t)), style.Margin(0), style.Radius(0), style.Pressed(style.Cursor(style.CursorResizeEW))).Focusable().FocusRing(false).Role(ui.RoleSlider).Label("播放进度")
	a.barRepaint = bar.Repaint
	// 悬停提亮只重绘不重建：invalidate 会把悬停/按下的子节点换掉。
	// OnHover 沿祖先链冒泡语义派发，指针落在子控件上时 bar 仍在 hover 链里。
	bar.OnHover(func(in bool) {
		if a.barHover.Swap(in) != in {
			bar.Repaint()
		}
	})

	// 进度要缓动：位置采样只有 5Hz（player tick 200ms），直接用采样值画
	// 会一格一格跳。拖拽时不做缓动，要跟手。
	fill := frac
	if !a.seekDragging.Load() {
		fill = frac
	}
	bar.Range(0, 1, float64(fill))
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		// Read the live position here, not the fill captured as the bar was
		// made: the 200 ms tick repaints this element, so playback moves
		// without rebuilding the view (which would take hovers, tooltips and
		// a pressed node with it). While a drag previews, use seekFrac.
		fill := float32(0)
		if dur := a.PL.Duration(); dur > 0 {
			fill = clampF32(float32(a.PL.Position() / dur))
		}
		if a.seekDragging.Load() {
			fill = a.seekFrac
		}
		// 整条控制条的底色就是已播放部分：填充铺满高度，边界处加一条
		// 细信号线，既能一眼看出进度，也不需要在控件下面再藏一条轨道。
		// 指针停在 bar 上且未拖拽时提亮填充与播放头作为可拖提醒。
		// 浅色纸面底色上单纯提高 glowNow 不透明度反而会变暗，所以悬停时
		// 把填充色往白色混一档、同时让边界播放头更不透明，保证相对更亮。
		fillCol, edgeCol := a.glowNow.Alpha(0.28), a.glowNow.Alpha(0.58)
		if a.barHover.Load() && !a.seekDragging.Load() {
			fillCol = a.glowNow.Mix(style.Hex("#ffffff"), 0.5).Alpha(0.25)
			edgeCol = a.glowNow.Mix(style.Hex("#ffffff"), 0.35).Alpha(0.88)
		}
		if fill > 0.001 {
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * fill, H: r.H},
				fillCol, 0)
			if fill < 0.999 {
				p.Fill(ui.Rect{X: r.X + r.W*fill - 1, Y: r.Y, W: 2, H: r.H},
					edgeCol, 0)
			}
		} else if a.PL.Duration() > 0 {
			// At 0:00 the fill is empty, so keep the playhead visible at
			// the very start as the "this whole bar is the progress bar" cue.
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: 2, H: r.H}, edgeCol, 0)
		}
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 1}, a.glowNow.Alpha(0.35), 0)
		if a.seekDragging.Load() {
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

		// 正在播放页打开时，评论/喜欢/更多与关闭键落在播放条最左侧：
		// 右侧控制簇、走带键与音量不动，只在左侧让出一排页面动作。
		if a.npOpen.Peek() || a.npK > 0 {
			hits.add(a.barNPActions(t, cur, hasCur)...)
		}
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
		info := ui.ButtonBase().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(11), style.Align(style.Center)).Label("正在播放")
		// 正在播放页打开时左侧让给页面动作：信息区仍然占位（走带键与右侧
		// 工具簇不重排），但不再接受悬停/点击——那一块的交互归动作排。
		if !a.npOpen.Peek() {
			info.Style(hoverFade, style.Hover(style.Background(t.SurfaceHover.Alpha(0.5))))
		}
		info.Children(func() {
			var art *ui.Bitmap
			if hasCur {
				art = a.Covers.Get(a.songCoverURL(cur, 300), a.coverRedrawAsync(a.invalidateAsync))
			}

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

			c := ui.Current()
			now := c.Now()
			key := ""
			if hasCur {
				key = songSwapKey(cur)
			}
			prevArt := a.barCoverShown
			if a.barSwap.note(key, title, sub, now, a.PL.NavDirection()) {
				// 旧封面留给滑出的那一层；新图还没到时也先由它顶着。
				a.barSwap.prevArt = prevArt
				a.armSongSwap(c)
			}
			if art != nil {
				a.barCoverShown = art
			}

			// 圆角按绘制期进度收缩（见 barCoverRadius）。必须传函数：在
			// 建视图时直接调用会把 npKSig 变成整个 viewBody 的依赖，整页
			// 开合的每一帧都会重挂整棵视图，正是「封面上移时掉帧」的来源。
			cover := ui.Box().Style(style.Width(barCoverSize), style.Height(barCoverSize)).Style(style.NoShrink(true), style.Radius(func() float32 { return a.barCoverRadius() }), style.Overflow(style.Clip), style.Background(t.SurfaceHover))
			// 打开正在播放页时，这一张封面放大上移到页面里的大封面；关闭时
			// 原路退回。几何取上一帧的布局，绘制期只读，不重建整页。
			cover.Style(ui.LiveOpacity(func() float32 { return 1 - a.npMorphReveal() }), ui.LivePose(a.barCoverPose))
			cover.Children(func() {
				_, swap := a.barSwap.progress(now)
				// 页面开合/展开中不做换曲滑动：这张封面正在飞去大封面，
				// 无缝交接优先；此时只画当前曲目的封面。
				// 读普通字段而不是 npLiveK()：后者是信号，建视图时读它
				// 会让整个 viewBody 订阅开合进度，动画期间每帧重建。
				slide := swap && a.npK <= 0.001 && a.barSwap.prevArt != nil
				if slide {
					a.barCoverLayer(a.barSwap.prevArt, t).Style(style.Position(style.Absolute),
						ui.LivePose(func() style.Transform {
							k, _ := a.swapProgress(&a.barSwap, ui.Current().Now())
							return style.Transform{X: -float32(a.barSwap.dir) * barCoverSize * k}
						}))
				}
				curLayer := a.barCoverLayer(art, t)
				if slide {
					// 上一首：新封面从左侧滑入；下一首：从右侧滑入。
					curLayer.Style(style.Position(style.Absolute),
						ui.LivePose(func() style.Transform {
							k, _ := a.swapProgress(&a.barSwap, ui.Current().Now())
							return style.Transform{X: float32(a.barSwap.dir) * barCoverSize * (1 - k)}
						}))
				}
			})
			csz := cover.Size()
			ui.Effect(func() {
				csz.Get()
				if b := cover.LayoutBounds(); b.H > 0 {
					a.barCoverRect = b
				}
			})

			meta := ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0),
				style.Overflow(style.Clip), ui.LiveOpacity(a.npBarMetaReveal))
			meta.Children(func() {
				_, swap := a.barSwap.progress(now)
				showOld := swap && a.barSwap.prevTitle != ""
				if showOld {
					old := a.barMetaText("bar-old", a.barSwap.prevTitle, a.barSwap.prevSub, t)
					old.Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0),
						ui.LiveOpacity(func() float32 {
							k, _ := a.swapProgress(&a.barSwap, ui.Current().Now())
							return 1 - k
						}),
						ui.LivePose(func() style.Transform {
							k, _ := a.swapProgress(&a.barSwap, ui.Current().Now())
							return style.Transform{X: -float32(a.barSwap.dir) * barSwapSlide * k}
						}))
				}
				curEl := a.barMetaText("bar", title, sub, t)
				if showOld {
					curEl.Style(
						ui.LiveOpacity(func() float32 {
							k, _ := a.swapProgress(&a.barSwap, ui.Current().Now())
							return k
						}),
						ui.LivePose(func() style.Transform {
							k, _ := a.swapProgress(&a.barSwap, ui.Current().Now())
							return style.Transform{X: float32(a.barSwap.dir) * barSwapSlide * (1 - k)}
						}))
				}
			})
		})
		info.OnClick(func() {
			if hasCur {
				a.npOpen.Set(!a.npOpen.Get())
				// 重新打开时右栏回到默认的歌词；浮层也一并收起，不然旧菜单还挂着。
				a.setNPQueue(false)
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
			love := a.loveBtn(cur, hasCur, t)
			// 喜欢是唯一在页面关闭后留下的动作：打开时它随评论/更多一起
			// 滑到左侧动作排里，关闭时滑回封面信息旁的常驻位置。
			love.Style(ui.LivePose(a.barLovePose))
			lsz := love.Size()
			ui.Effect(func() {
				lsz.Get()
				if b := love.LayoutBounds(); b.H > 0 {
					a.barLoveRect = b
				}
			})
			hits = append(hits, love)
		} else {
			ui.Box().Style(style.Width(32), style.Height(32))
		}
	})
	return hits
}

// barCoverLayer 是播放条封面槽里的一层：有图时铺满，新图未到时用占位
// 图标。换曲滑动时新旧两层各用它建一份，再各自平移。
func (a *App) barCoverLayer(art *ui.Bitmap, t *ui.Theme) ui.Element {
	layer := ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill))
	layer.Children(func() {
		if art != nil {
			ui.Image(art).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
			return
		}
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Icon(Icons["note"]).Style(style.FontSize(fz(20)), style.TextColor(t.TextMuted), style.AlignSelf(style.Center))
		})
	})
	return layer
}

// barMetaText 是播放条的一行歌名 + 一行歌手。换曲滑动时旧的一份绝对
// 定位盖在流式的新一份上，各自平移并交叉淡出。
//
// 两行都走 marqueeLine：放得下就静止，超长就在这一行内滚动，而不是截断
// 成「…」。key 区分新旧两层（见 marqueeLine）。
func (a *App) barMetaText(key, title, sub string, t *ui.Theme) ui.Element {
	col := ui.Column().Style(style.Width(style.Fill), style.Gap(2))
	col.Children(func() {
		a.marqueeLine(key+"-title", title, t, style.Of(style.FontSize(fz(13.5)), style.FontWeight(700)), t.Text)
		a.marqueeLine(key+"-sub", sub, t, style.Of(style.FontSize(fz(11.5))), t.TextMuted)
	})
	return col
}

// npBarActionSlide 是页面动作排从右侧滑入的行程（DIPs）。打开时从右侧
// 往左进入槽位，关闭时原路往右滑出。
const npBarActionSlide = 20.0

// npBarAction 把页面动作绑到整页开合进度上：delay 越大，越晚到位（打开时
// 从右侧往左依次出现，关闭时从右往左依次退出）。只有绘制期绑定，不重建。
func (a *App) npBarAction(e ui.Element, delay float32) ui.Element {
	return e.Style(
		ui.LiveOpacity(func() float32 { return npActionReveal(a.npLiveK(), delay) }),
		ui.LivePose(func() style.Transform {
			p := npActionReveal(a.npLiveK(), delay)
			return style.Transform{X: (1 - p) * npBarActionSlide}
		}),
	)
}

// npActionReveal 是单个动作的到位进度：k 是整页进度，delay 是它开始
// 入场的相位（0..1）。返回到位程度，未开始为 0，到位为 1。
func npActionReveal(k, delay float32) float32 {
	if delay <= 0 {
		return clampF32(k)
	}
	if delay >= 1 {
		if k >= 1 {
			return 1
		}
		return 0
	}
	return clampF32((k - delay) / (1 - delay))
}

// barNPActions 是正在播放页在播放条最左侧的动作排：
//
//	[关闭页面] [评论] [喜欢槽位] [更多]
//
// 喜欢不在这一排里另起一份：播放条常驻的红心会滑进中间的槽位（见
// barLovePose），关闭页面时其余动作向右滑出，只留下红心滑回原位。
func (a *App) barNPActions(t *ui.Theme, cur player.Song, hasCur bool) []ui.Element {
	var hits []ui.Element
	strip := ui.Row().Style(style.Position(style.Absolute), style.Left(16), style.Top((barH-32)/2), style.Width(146), style.Height(32),
		style.Align(style.Center), style.Justify(style.Start), style.Gap(6), ui.LiveOpacity(func() float32 { return a.npLiveK() }))
	// 退场动画期间已经不能再点：页面关掉后这一排只是画面残影。
	strip.IgnoreInput(!a.npOpen.Peek())
	strip.Children(func() {
		closeBtn := a.iconBtn("clear", "关闭正在播放页", 15, func() {
			a.npOpen.Set(false)
			a.npMoreOpen.Set(false)
			a.npQInfoOpen.Set(false)
		})
		closeBtn.Label("关闭正在播放页")
		closeBtn = a.npBarAction(closeBtn, 0.32)
		hits = append(hits, closeBtn)

		if hasCur && cur.SongID != 0 {
			comment := a.npBarAction(a.barCommentBtn(t, cur), 0.16)
			hits = append(hits, comment)
		}

		// 喜欢槽位：常驻红心平移到这里，动作排只负责留出准确的位置。
		slot := ui.Box().Style(style.Width(32), style.Height(32))
		ssz := slot.Size()
		ui.Effect(func() {
			ssz.Get()
			if b := slot.LayoutBounds(); b.W > 0 {
				a.barLikeSlot = b
			}
		})

		more := a.iconBtn("more", "更多操作", 17, func() {
			a.npSingerOpen.Set(false)
			a.npMoreOpen.Set(!a.npMoreOpen.Get())
			// 同一锚区只开一个（主项目 closeQMenu 的互斥）
			a.npQInfoOpen.Set(false)
		})
		more.Label("更多操作")
		a.npMoreMenu(more)
		more = a.npBarAction(more, 0)
		hits = append(hits, more)
	})
	return hits
}

// barCommentBtn 是播放条上的评论入口：样式跟随明暗主题，角标沿用页面上
// 那枚（超过 99 只显示 99）。
func (a *App) barCommentBtn(t *ui.Theme, cur player.Song) ui.Element {
	n := a.commentCountOf(cur.SongID)
	b := ui.ButtonBase().Style(style.Width(32), style.Height(32)).Style(style.Radius(16), style.Align(style.Center), style.Justify(style.Center)).Style(hoverFade, style.Hover(style.Background(t.SurfaceHover)))
	b.Children(func() {
		ui.Icon(Icons["comment"]).Style(style.FontSize(fz(17)), style.TextColor(t.Text), style.AlignSelf(style.Center))
		if n > 0 {
			ui.Box().Label("评论数").Style(style.Position(style.Absolute), style.Top(-5), style.Right(-7), style.MinWidth(17), style.Height(17), style.Padding(0, 4),
				style.Radius(999), style.Background(t.Accent), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Text(commentBadge(n)).Style(style.FontSize(fz(10)), style.FontWeight(700), style.TextColor(t.AccentText), style.NoWrap(true))
			})
		}
	})
	b.Tooltip("评论")
	b.Label("评论")
	b.OnClick(func() {
		a.openComments(cur, a.playSourceLabel(cur))
	})
	return b
}

// npMorphReveal 是共享元素动效的交接进度：0 时播放条上的封面/信息在，
// 1 时页面里的封面/信息在。只在最后一段淡入页面版本，避免两张封面叠着走。
func (a *App) npMorphReveal() float32 {
	return npMorphRevealAt(a.npLiveK())
}

// npMorphRevealAt 把整页进度 k 映射成交接进度。
func npMorphRevealAt(k float32) float32 {
	return npSmoothStep(0.98, 1, k)
}

// npSmoothStep 是 0..1 的平滑阶跃：x<=lo 为 0，x>=hi 为 1，中间 smoothstep。
func npSmoothStep(lo, hi, x float32) float32 {
	if x <= lo {
		return 0
	}
	if x >= hi {
		return 1
	}
	t := (x - lo) / (hi - lo)
	return t * t * (3 - 2*t)
}

// barCoverRadius 让播放条封面的圆角在飞行中从 8 平滑长到 18。元素整体
// 被缩放，样式半径也会同比缩放，所以要除以当前 scale。
func (a *App) barCoverRadius() float32 {
	k := a.npLiveK()
	if k <= 0 || a.barCoverRect.W <= 0 || a.npCoverTarget.W <= 0 {
		return 8
	}
	scale := 1 + (a.npCoverTarget.W/a.barCoverRect.W-1)*k
	if scale <= 0.01 {
		return 8
	}
	return (8 + (18-8)*k) / scale
}

// barCoverPose 把播放条封面从原位放大平移到大封面的位置。进度 k 是页面的
// 开合进度；目标 Y 还要加上页面自身的上滑位移，飞行中的封面才与页面同步。
func (a *App) barCoverPose() style.Transform {
	k := a.npLiveK()
	if k <= 0 || a.barCoverRect.W <= 0 || a.npCoverTarget.W <= 0 {
		return style.Transform{}
	}
	scx := a.barCoverRect.X + a.barCoverRect.W/2
	scy := a.barCoverRect.Y + a.barCoverRect.H/2
	tcx := a.npCoverTarget.X + a.npCoverTarget.W/2
	tcy := a.npCoverTarget.Y + a.npPageOffset() + a.npCoverTarget.H/2
	scale := 1 + (a.npCoverTarget.W/a.barCoverRect.W-1)*k
	return style.Transform{X: (tcx - scx) * k, Y: (tcy - scy) * k, Scale: scale}
}

// npBarMetaReveal 是播放条自己的歌名/歌手可见度：打开时立即让位，收起时
// 等封面完全落回播放条后才在最后一点出现。
func (a *App) npBarMetaReveal() float32 {
	return 1 - npSmoothStep(0.0, 0.06, a.npLiveK())
}

// barLovePose 把常驻红心从封面信息旁滑到左侧动作排的「喜欢」槽位。
func (a *App) barLovePose() style.Transform {
	k := a.npLiveK()
	if k <= 0 || a.barLoveRect.W <= 0 || a.barLikeSlot.W <= 0 {
		return style.Transform{}
	}
	dx := (a.barLikeSlot.X + a.barLikeSlot.W/2) - (a.barLoveRect.X + a.barLoveRect.W/2)
	dy := (a.barLikeSlot.Y + a.barLikeSlot.H/2) - (a.barLoveRect.Y + a.barLoveRect.H/2)
	return style.Transform{X: dx * k, Y: dy * k}
}

// barTrackMenu 是播放条歌曲信息区的右键菜单：跳转歌手 / 跳转专辑 / 同名搜索。
// 跳转前走 npJump，正在播放页开着时先收起，否则换了路由仍被整页浮层盖住。
// 多歌手时「跳转歌手」收进子菜单，避免菜单被三四个歌手名撑长。
func (a *App) barTrackMenu(m *ui.Menu, cur player.Song) {
	a.trackMenuItems(m, cur)
}

// trackMenuItems 填充「播放条歌曲信息区」那一套菜单项。播放队列的行
// 右键也用它，两处能力不会各自漂移：队列只是多一项「从播放队列删除」。
func (a *App) trackMenuItems(m *ui.Menu, cur player.Song) {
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

	m.Separator()
	m.Item("打开评论").Disabled(cur.SongID == 0).OnClick(func() {
		a.openComments(cur, a.playSourceLabel(cur))
	})
	// 与歌单/歌手/我喜欢/每日 30 首里的歌曲右键菜单同款：列出自建歌单，
	// 末尾提供「加入至新建歌单」。
	m.Submenu("添加到歌单", func(m *ui.Menu) {
		a.addToPlaylistItems(m, cur)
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
	if a.seekDragging.Load() {
		pos = float64(a.seekFrac) * a.PL.Duration()
	}
	ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Align(style.Center), style.Gap(4)).Children(func() {
		// The position label follows the tick's signal, so it moves without the
		// whole view being made anew five times a second.
		ui.Text(func() string {
			p := pos
			if a.playhead != nil {
				p = a.playhead.Get()
			}
			if a.seekDragging.Load() {
				p = float64(a.seekFrac) * a.PL.Duration()
			}
			return fmtTime(p)
		}).Style(style.Font("monospace"), style.FontSize(fz(10)), style.TextColor(t.TextMuted))
		ui.Text("/").Style(style.Font("monospace"), style.FontSize(fz(10)), style.TextColor(t.TextMuted.Alpha(0.55)))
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
			a.seekDragging.Store(true)
			a.seekFrac = seekFracAt(ev.X, width)
			bar.Repaint()
		case ui.PointerMove:
			if !a.seekDragging.Load() {
				return
			}
			a.seekFrac = seekFracAt(ev.X, width)
			bar.Repaint()
		case ui.PointerRelease:
			a.hold.Store(false)
			a.heldInvalidate.Store(false)
			if !a.seekDragging.Load() {
				return
			}
			a.seekDragging.Store(false)
			a.seekFrac = seekFracAt(ev.X, width)
			if a.PL.Duration() > 0 {
				a.PL.SeekTo(float64(a.seekFrac))
			}
			// 拖进度条期间到达的歌词换行被压进 lyricDeferred；松开后补上
			// 只重挂歌词子树的那一次（否则停手暂停时高亮会停在旧句）。
			a.scheduleLyricDeferredFlush()
			// 不在事件回调里立刻重建：那会把正在处理本次释放的树换掉。
			// 下一帧再刷新即可；本拍先重绘把白色拖拽头撤掉。
			bar.Repaint()
			a.animationFrame()
		case ui.PointerCancel:
			a.hold.Store(false)
			a.heldInvalidate.Store(false)
			a.seekDragging.Store(false)
			bar.Repaint()
			a.scheduleLyricDeferredFlush()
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
		if a.PL.RadioActive() {
			ui.Row().Style(style.Padding(3, 8), style.Radius(6), style.BorderWidth(1), style.BorderColor(t.Accent.Alpha(0.38)), style.Margin(0, 6, 0, 0)).Children(func() {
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
	btn := ui.ButtonBase().Style(style.Width(40), style.Height(40)).Style(style.Radius(20), style.Align(style.Center), style.Justify(style.Center), style.Background(t.Text))
	// tooltip 里带上快捷键：播放条是纯图标按钮，用户得知道能不能用键盘控制。
	btn.Tooltip("播放/暂停" + a.hotkeyTip(hkPlayPause))
	btn.Label("播放/暂停")
	// 悬停压暗（主项目 .pb-play 是 transform: scale，MyGo 的元素没有缩放，
	// 用透明度做同一件事），状态样式带过渡，是缓动的而不是硬切。
	btn.Style(style.Hover(style.Opacity(0.85)), ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut}}))
	btn.Children(func() {
		if a.PL.Loading() {
			sp := ui.Spinner()
			sp.Style(style.TextColor(t.Background), style.AlignSelf(style.Center))
			return
		}
		name := "play"
		if a.PL.Playing() {
			name = "pause"
		}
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
	b := ui.ButtonBase().Style(style.Width(32), style.Height(32)).Style(style.Radius(16), style.Align(style.Center), style.Justify(style.Center)).Style(hoverFade, style.Hover(style.Background(style.Palette.SurfaceHover)))
	b.Children(func() {
		ui.Icon(Icons[icon]).Style(style.FontSize(fz(size)), style.AlignSelf(style.Center))
	})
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
	onNP := a.npOpen.Peek() && !a.PL.RadioActive()
	open := a.queueOpen.Peek()
	if onNP {
		open = a.npQueue
	}
	b := ui.ButtonBase().Style(style.Width(32), style.Height(32)).Style(style.Radius(16), style.Align(style.Center), style.Justify(style.Center)).Style(hoverFade, style.Hover(style.Background(t.Accent.Alpha(0.13))))
	b.Children(func() {
		ic := ui.Icon(Icons["queue"]).Style(style.FontSize(fz(18)), style.AlignSelf(style.Center))
		if open {
			ic.Style(style.TextColor(t.Accent))
		}
	})
	if open {
		b.Style(style.Background(t.Accent.Alpha(0.13)))
	}
	b.Tooltip("播放队列")
	b.Label("播放队列")
	b.OnClick(func() {
		if onNP {
			a.setNPQueue(!a.npQueue)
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
		// npQueue is a plain field read as the view is made: rebuild at once
		// so switching lyrics ↔ queue actually shows.
		a.invalidateNow()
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
	b := ui.ButtonBase().Style(style.Width(32), style.Height(32)).Style(style.Radius(16), style.Align(style.Center), style.Justify(style.Center)).Style(hoverFade, style.Hover(style.Background(t.SurfaceHover)))
	b.Children(func() { ui.Icon(Icons[icon]).Style(style.FontSize(fz(17)), style.AlignSelf(style.Center)) })
	b.Tooltip("音量")
	b.Label("音量")
	b.OnClick(func() {
		// 打开时把持久信号对齐播放器的真实音量（静音、快捷键、系统
		// 媒体中心都可能在我们之外改过它）。
		if a.volSig == nil {
			a.volSig = ui.NewSignal(a.PL.Volume())
		} else {
			a.volSig.Set(a.PL.Volume())
		}
		a.volOpen.Set(!a.volOpen.Get())
	})
	// 用 PopoverBase 自己画面板：ui.Popover 已经带一层主题边框/内边距，
	// 再套一个带边框的 Column 就会看到内外两条圆角描边。
	ui.PopoverBase(b, a.volOpen, func(panel ui.Element) {
		panel.Style(style.Width(220), style.Padding(12), style.Gap(10), style.Background(style.Palette.Surface), style.Radius(12),
			style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 32, Spread: 0, Color: style.RGBA(0, 0, 0, 0.18)}))
		panel.Children(func() {
			if a.volSig == nil {
				a.volSig = ui.NewSignal(a.PL.Volume())
			}
			sl := ui.Slider(a.volSig, 0, 1).Style(style.Width(style.Fill))
			// 拖动期间 SetVolume 会让播放器通知整页重建；把按压交给
			// setHold，重建推迟到松手，滑块节点不会在指针下被换掉。
			sl.OnPress(a.setHold)
			sl.OnChange(func() { a.PL.SetVolume(a.volSig.Get()) })
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
				linkButton("静音", func() { a.PL.ToggleMute() })
				ui.Spacer()
				// 百分比是绑定：拖动时逐帧更新，不重跑视图体。
				ui.Text(func() string {
					return fmt.Sprintf("%d%%", int(a.volSig.Get()*100+0.5))
				}).Style(style.FontSize(fz(12)), style.TextColor(t.TextMuted))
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
	shuf := ui.ButtonBase().Style(style.Width(32), style.Height(32)).Style(style.Radius(16), style.Align(style.Center), style.Justify(style.Center)).Style(hoverFade, style.Hover(style.Background(t.SurfaceHover)))
	shuf.Children(func() {
		ic := ui.Icon(Icons["shuffle"]).Style(style.FontSize(fz(16)), style.AlignSelf(style.Center))
		if a.PL.Shuffle() {
			ic.Style(style.TextColor(t.Accent))
		}
	})
	shuf.Tooltip("随机播放")
	shuf.OnClick(func() {
		a.PL.SetShuffle(!a.PL.Shuffle())
	})
	return a.keepPress(shuf)
}

// qualityPill 是播放条上的音质胶囊（浅色底，跟随主题）。
func (a *App) qualityPill(t *ui.Theme) ui.Element {
	pill := ui.ButtonBase().Style(style.Padding(3, 10), style.Radius(999), style.BorderWidth(1), style.BorderColor(t.Border)).Style(hoverFade, style.Hover(style.Background(t.SurfaceHover)))
	pill.Children(func() {
		ui.Text(a.qualityText()).Style(style.FontSize(fz(11)), style.FontWeight(600))
	})
	pill.Tooltip("音质")
	pill.Label("音质")
	// 微云文件没有 QQ 音质档位可切，胶囊只展示来源。
	if cur, ok := a.PL.Current(); ok && cur.CloudFileID != "" {
		return pill
	}
	// 提前按当前曲目取一次可播档位；点开菜单时通常已经就位，未就位则先退回
	// 完整档位表，探测回来后再重绘。
	if cur, ok := a.PL.Current(); ok {
		a.qualTiers.lookup(cur.Mid, a.loadSongTiers, a.viewCallback(a.tiersRedraw))
	}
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
	ui.PopoverBase(anchor, a.qualityOpen, func(panel ui.Element) {
		panel.Style(style.Width(210), style.Padding(6), style.Background(style.Palette.Surface), style.Radius(12),
			style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 32, Spread: 0, Color: style.RGBA(0, 0, 0, 0.18)}))
		panel.Children(func() {
			var available []string
			if cur, ok := a.PL.Current(); ok {
				available = a.qualTiers.lookup(cur.Mid, a.loadSongTiers, a.viewCallback(a.tiersRedraw))
			}
			cur := playingQualityTier(a.PL.Quality(), a.PL.Stream())
			if available != nil && cur != "" && cur != "auto" && !tierAllowed(available, cur) {
				// 实际播出档位一定得在菜单里，否则降档后没有任何高亮项。
				available = append(append([]string{}, available...), cur)
			}
			ids, labels := tierLabels(a.PL.TierTable(), available)
			for i, id := range ids {
				item := ui.ButtonBase().Style(style.Width(style.Fill), style.Padding(7, 10), style.Radius(8)).Style(hoverFade, style.Hover(style.Background(hoverBg)))
				sel := cur == id
				item.Children(func() {
					ui.Text(labels[i]).Style(style.FontSize(fz(13)), style.Grow(1))
					if sel {
						ui.Icon(Icons["play"]).Style(style.FontSize(fz(13)), style.TextColor(fg), style.AlignSelf(style.Center))
					}
				})
				if sel {
					item.Style(style.Background(activeBg))
				}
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

// tiersRedraw 是档位详情回来后的重绘入口：这份数据只服务切档菜单，菜单开着
// 时必须照常重建，否则它会一直停在完整档位表；菜单没开时按普通后台回填处理，
// 不为它把此刻开着的另一个浮层拆掉（见 invalidateOverlayData）。
func (a *App) tiersRedraw() { a.invalidateOverlayData(a.qualityOpen) }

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
// 预演红心色（告诉用户点下去会变成什么）。收藏后是实心中性色（用户要求走带
// 控制实心态为中性色，不再用 Danger 红），悬停也不再变红。
func (a *App) loveBtn(s player.Song, hasCur bool, t *ui.Theme) ui.Element {
	if !hasCur {
		return ui.Element{}
	}
	loved := a.PL.IsLoved(s.Mid)
	b := ui.ButtonBase().Style(style.Width(32), style.Height(32)).Style(style.Radius(16), style.Align(style.Center), style.Justify(style.Center)).Style(hoverFade, style.Hover(style.Background(t.SurfaceHover))).Group()
	b.Children(func() {
		name, col := transportHeartStyle(loved, false, t)
		hoverCol := t.Danger
		if loved {
			hoverCol = t.Text
		}
		ui.Icon(Icons[name]).Style(style.FontSize(fz(17)), style.TextColor(col), style.AlignSelf(style.Center), style.GroupHover(style.TextColor(hoverCol))).
			Label(loveLabel(loved))
	})
	b.Tooltip(loveLabel(loved))
	b.OnClick(func() {
		a.PL.ToggleLove(s)
	})
	return a.keepPress(b)
}

func (a *App) barBg(t *ui.Theme) style.Color {
	// 纯白/纯黑（OLED）是整窗纯色主题，播放条不能还停在暖纸或近黑的
	// 默认底色上，否则会在底部切出一条不同的色带。
	if t.Dark {
		if a.darkPalette() == darkPaletteOLED {
			return palOLED.card
		}
		return style.Hex("#171c18")
	}
	if a.lightPalette() == lightPaletteWhite {
		return palWhite.card
	}
	return style.Hex("#fbf8f1")
}
