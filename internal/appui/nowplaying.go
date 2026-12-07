package appui

import (
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 正在播放页的布局常量：内容层与歌词列宽都从它们推导，不能各写一份
// （逐字高亮要先按歌词列宽量行高，宽度对不上换行的行就会错位）。
const (
	npPadY  = 60.0  // 内容层上下内边距
	npPadX  = 60.0  // 内容层左右内边距
	npGap   = 56.0  // 歌词列与封面列的间距
	npSideW = 340.0 // 左侧封面/信息列宽

	// 歌词列首尾留白：主项目 .np-lyrics 用 38% 的伪元素留白，MyGo 没有
	// mask-image，改用等价的上下 padding。留白按「当前句对齐封面中心」
	// 分配：首句要能升到红线，末句也要能升到红线。
	//
	// 首次布局还量不到封面几何时，用这个偏移估算封面中心比列表中心高
	// 多少：左侧封面块用 Justify(Center) 居中，封面下方还有歌名、歌手
	// 与音质行，约 120px 高，封面中心因此比整块中心高约 60px。
	npCoverCenterGuess = 60.0

	// 非当前句的模糊（对齐主项目 .np-ly-line 的 blur(1.6px)）。模糊值按帧
	// 插值，换句与进出静默期时才是淡入淡出，而不是硬切。
	npLyricBlur    = 1.6
	npLyricBlurDur = 260 * time.Millisecond

	// 换曲封面蒙版：0.64s 擦过整张封套，边缘留一条约 16% 的软渐变。
	// 方向由 npCoverWipeDir 决定（见 npCoverMask）。
	npCoverWipeDur     = 640 * time.Millisecond
	npCoverWipeFeather = 0.16
)

var debugBlurHook func(index int, isCur bool, v float32)

// npLyricWidth 是歌词列的可排宽度：内容层宽 − 两侧内边距 − 列间距 − 封面列。
func npLyricWidth() float32 {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w := c.Size().Get().Width
	v := w - 2*npPadX - npGap - npSideW
	if v < 120 {
		v = 120
	}
	return v
}

// npLyricViewport 返回歌词列表上一帧的绝对位置与高度；首次布局还没量过
// 列表时，按窗口减去播放条与正在播放页的内边距估算。
func (a *App) npLyricViewport() (top, height float32) {
	c := ui.Current()
	if a.npListRect.H > 0 {
		return a.npListRect.Y, a.npListRect.H
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	h := c.Size().Get().Height
	return npPadY, max(h-barH-npPadY-24, 0)
}

// npLyricFocusY 返回当前句应对齐的绝对 Y 坐标：封面正中。封面几何来自
// 上一帧；首帧还没有时退回「列表中心再上移一点」的估算，等量到封面后
// 下一帧会修正到实际中心。
func (a *App) npLyricFocusY(list ui.Rect) float32 {
	if a.npCoverRect.H > 0 {
		return a.npCoverRect.Y + a.npCoverRect.H/2
	}
	if list.H > 0 {
		return list.Y + list.H/2 - npCoverCenterGuess
	}
	return 0
}

// npListPadding 返回歌词列表的首尾留白。上方留出到红线的高度，下方留出
// 红线到列表底部的空间，首句和末句因此都能滚到封面中心，而不是被列首/
// 列尾夹住。
func (a *App) npListPadding() (top, bottom float32) {
	listTop, h := a.npLyricViewport()
	if h <= 0 {
		return 0, 0
	}
	focus := a.npLyricFocusY(ui.Rect{Y: listTop, H: h}) - listTop
	if focus < 0 {
		focus = 0
	}
	if focus > h {
		focus = h
	}
	return focus, h - focus
}

// npCoverSize is the record sleeve's edge, in DIPs. It fills the side
// column unless the window is too short, in which case it shrinks so the
// metadata and the quality row below still fit on screen.
func npCoverSize() float32 {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	h := c.Size().Get().Height
	// npPadY at the top, 24 at the bottom, and the metadata block below
	// the sleeve (title, artist, quality row, gaps) which must stay visible.
	avail := h - npPadY - 24 - 150
	size := float32(npSideW)
	if avail > 0 && avail < size {
		size = avail
	}
	if size < 180 {
		size = 180
	}
	return size
}

// nowPlaying 是正在播放页：绝对定位覆盖内容区（播放条仍在其下方可见）。
//
// 左侧是唱片封套与元信息（歌名、歌手、音质、收藏、更多），右侧默认是歌词；
// 点顶上的「队列」标签，队列会从右缘滑入并取代歌词，点「歌词」再淡回来。
// 播放控制不在这里重复一份，仍由页面下方的播放条负责。
// 背景由封面取色驱动，而不是纯粹压黑一张模糊图。
//
// 动效（对齐主项目 .np）：整体上滑 + 淡入，.34s cubic-bezier(.32,.72,.24,1)；
// 关闭时同样滑回下方（MyGo 的 Exit 会给退场元素留一份副本，兄弟不为它留位）。
func (a *App) nowPlaying(t *ui.Theme) {
	cur, hasCur := a.PL.Current()
	a.resetLyricFollowOnSongChange(cur.Mid)
	// 跟随动画只读一次当前偏移并把下一帧排在自己的时钟上；不要让
	// 整个视图订阅 npScroll——布局写完 ScrollState 会在帧尾再触发一次
	// 整页重建，新树没量过几何，之后的点击/拖动全落空。
	ui.Untrack(func() struct{} { a.advanceLyricFollow(); return struct{}{} })
	var coverURLs []string
	var blurURLs []string
	if hasCur {
		coverURLs = a.songCoverURLs(cur, npCoverSizes)
		blurURLs = a.songCoverURLs(cur, npBlurSizes)
	}

	// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
	// TODO(mygo 1.0): an element's transition is the attribute ui, with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui (see docs/ui/migration.md#animation)
	np := ui.Box().Key("nowplaying").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(npBase),
		style.Enter(style.Y(56), style.Opacity(0)), style.Exit(style.Y(56), style.Opacity(0)),
		ui.Animate(&ui.Transition{Colors: true, Opacity: true, Position: true, Size: true, Shadow: true, Pose: true, Animation: ui.Animation{Duration: 340 * time.Millisecond, Ease: easePanel}}))
	np.Children(func() {
		a.npBackdrop(coverURLs, blurURLs)

		// 内容层：必须也是绝对定位。
		//
		// 根因（用户报的「正在播放页封面渲染透明化」）：MyGo 里 Absolute 子元素
		// 绘制在流式子元素【之上】（ui/paint.go：先画 flow、再画 absolute，与
		// CSS 定位元素的层叠关系一致）。背景层只做绝对定位的话，模糊封面图与
		// 黑色遮罩就会压在队列和封面上——封面看着像掺进背景里、半透明。
		// 让内容层同样绝对定位，绘制顺序就回到「底图 → 遮罩 → 内容」；
		// 关闭按钮建在最后，仍然最上。
		a.npSplit(t, cur, hasCur)

		// 整页可拖窗口：正在播放页盖住了顶栏，没有这一层用户就无法拖动
		// 无边框窗口。标签与关闭键晚建，盖在拖拽层之上。
		ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Height(48)).DragWindow()
		a.npTopControls()
	})
}

// npSplit is the quiet layout: the sleeve and its metadata on the left,
// the lyrics (or the queue, once shown) on the right. The cover column
// mirrors a record player's deck while the right pane is the working area.
func (a *App) npSplit(t *ui.Theme, cur player.Song, hasCur bool) {
	ui.Row().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Padding(npPadY, npPadX, 24, npPadX), style.Gap(npGap), style.Align(style.Stretch)).Children(func() {
		a.npLeft(t, cur, hasCur)
		a.npRightPane(t)
	})
}

// npRightPane holds the single right-hand surface. Lyrics are the default;
// the queue takes their place when the user opens it, and the two crossfade
// instead of swapping abruptly. Radio has no editable queue, so it always
// falls back to lyrics.
func (a *App) npRightPane(t *ui.Theme) {
	queue := a.npQueue && !a.PL.RadioActive()
	ui.Box().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Overflow(style.Clip)).Children(func() {
		if queue {
			a.npQueuePane(t)
		} else {
			a.npLyricPane(t)
		}
	})
}

// npLyricPane is the right-hand reading column: a small header naming the
// source, then the lyrics themselves. It fades back in when the queue closes.
func (a *App) npLyricPane(t *ui.Theme) {
	_ = t
	// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
	// TODO(mygo 1.0): an element's transition is the attribute ui, with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui (see docs/ui/migration.md#animation)
	pane := ui.Column().Key("np-lyrics").Style(style.Grow(1), style.Basis(0), style.MinWidth(0),
		style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0)),
		ui.Animate(&ui.Transition{Colors: true, Opacity: true, Position: true, Size: true, Shadow: true, Pose: true, Animation: ui.Animation{Duration: 340 * time.Millisecond, Ease: easePanel}}))
	pane.Children(func() {
		// ui.Row(c).Style(style.Width(style.Fill)).Height(26).Style(style.Align(ui.End)).Children(func() {
		// 	ui.Text(c, "歌词").Style(style.FontSize(fz(10.5))).Style(style.FontWeight(800)).
		// 		LetterSpacing(1.4).Style(style.TextColor(ui.RGBA(255, 255, 255, 0.42)))
		// 	ui.Spacer(c)
		// 	if len(a.PL.QrcLines()) > 0 {
		// 		source := "歌词源 · QQ 音乐 QRC"
		// 		if a.PL.LyricFormat() == "ttml" {
		// 			source = "歌词源 · TTML"
		// 		}
		// 		ui.Text(c, source).Style(style.FontSize(fz(10.5))).
		// 			TextColor(ui.RGBA(255, 255, 255, 0.42)).SingleLine()
		// 	}
		// })
		// ui.Box(c).Style(style.Width(style.Fill)).Height(1).Style(style.Background(ui.RGBA(255, 255, 255, 0.08)))
		a.lyricColumn(t)
	})
}

// npQueuePane is the queue in the lyric area: it slides in from the right
// edge when the user switches to it. Its header, list and rows are shared
// with the docked panel outside now-playing.
func (a *App) npQueuePane(t *ui.Theme) {
	s := a.queuePalette(t, true)
	// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
	// TODO(mygo 1.0): an element's transition is the attribute ui, with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui (see docs/ui/migration.md#animation)
	pane := ui.Column().Key("np-queue").Style(style.Grow(1), style.Basis(0), style.Width(style.Fill), style.MinWidth(0),
		style.Enter(style.X(56), style.Opacity(0)), style.Exit(style.X(56), style.Opacity(0)),
		ui.Animate(&ui.Transition{Colors: true, Opacity: true, Position: true, Size: true, Shadow: true, Pose: true, Animation: ui.Animation{Duration: 340 * time.Millisecond, Ease: easePanel}}))
	pane.Children(func() {
		// 播放页上用顶部标签切回歌词，头行不再重复一个「收起」。
		a.queueHead(s, nil)
		a.queueBody(s)
	})
}

// npTopControls keeps the pane tabs and the close button above the layout.
// Lyrics are the default surface; the 队列 tab slides the queue in from the
// right, and 歌词 fades the lyrics back in.
func (a *App) npTopControls() {
	queue := a.npQueue && !a.PL.RadioActive()
	tabs := ui.Row().Style(style.Position(style.Absolute), style.Top(16), style.Left(npPadX), style.Gap(6), style.Align(style.Center), style.Padding(3, 3), style.Radius(999), style.Background(style.RGBA(10, 12, 18, 0.32)))
	tabs.Children(func() {
		a.npTab("歌词", "显示歌词", !queue, func() {
			a.npQueue = false
			a.queueJumpPending = false
		})
		if !a.PL.RadioActive() {
			a.npTab("队列", "显示播放队列", queue, func() {
				a.npQueue = true
				a.queueJumpPending = true
				a.npMoreOpen.Set(false)
				a.npQInfoOpen.Set(false)
			})
		}
	})

	// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
	closeBtn := ui.Box().Style(style.Position(style.Absolute), style.Top(14), style.Right(14), style.Radius(999), style.Background(style.RGBA(255, 255, 255, 0.10)), style.Align(style.Center), style.Justify(style.Center), style.Width(32), style.Height(32), hoverFade)
	closeBtn.Children(func() {
		ui.Icon(Icons["clear"]).Style(style.FontSize(fz(15)), style.TextColor(style.Hex("#ffffff")), style.AlignSelf(style.Center))
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if false {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		closeBtn.Style(style.Background(style.RGBA(255, 255, 255, 0.20)))
	}
	closeBtn.Tooltip("关闭正在播放页")
	closeBtn.Label("关闭正在播放页")
	// TODO(mygo 1.0): this handler changes a.npOpen.Get(), a.npMoreOpen.Get(), a.npQInfoOpen.Get(), which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	closeBtn.OnClick(func() {
		a.npOpen.Set(false)
		a.npMoreOpen.Set(false)
		a.npQInfoOpen.Set(false)
	})
}

// npTab is one pill of the top tab strip. Accessibility labels describe the
// action ("显示或隐藏歌词") while the visible text stays short.
func (a *App) npTab(text, label string, active bool, run func()) {
	// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
	b := ui.ButtonBase().Style(style.Padding(6, 13), style.Radius(999)).Label(label).Style(hoverFade)
	color := style.RGBA(255, 255, 255, 0.58)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case active:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(style.RGBA(255, 255, 255, 0.16)))
		color = style.Hex("#ffffff")
	case false:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(style.RGBA(255, 255, 255, 0.07)))
		color = style.RGBA(255, 255, 255, 0.82)
	}
	b.Tooltip(label)
	b.Children(func() {
		ui.Text(text).Style(style.FontSize(fz(12.5)), style.FontWeight(650), style.TextColor(color))
	})
	b.OnClick(func() {
		run()
		a.invalidate()
	})
}

// npBackdrop 画正在播放页的背景：封面取色的深色渐变 + 轻度模糊的封面
// 本身，再加一层压暗遮罩。
//
// 参考实现（mygo-cloudmusic）的底不是一张模糊封面，而是封面主色压深后的
// 渐变：颜色一致、边缘干净，白字永远压得住。这里没有取到色时退回原来的
// 模糊封面方案，所以冷启动也不会空成一块纯黑。
//
// 换曲时按封面地址重置淡入时钟：旧图的模糊底会消失、新图要等下载，中间空出
// 的那一拍就是主项目注释里说的「切歌闪一下」——淡入把它盖过去。这里只淡入
// 装饰层、不动内容层，所以哪怕动画没跑完，封面与歌词也始终是实心的。
func (a *App) npBackdrop(covers, blurCovers []string) {
	c := ui.Current()
	top, foot, tinted := npBackdropColors(a)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if tinted {
		// TODO(mygo 1.0): .Gradient(top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gradient(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), ui.GradientFill(ui.LinearGradient{From: top, To: foot, Angle: 180}))
	} else {
		ui.Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), ui.GradientFill(ui.LinearGradient{From: npBase, To: style.Hex("#05060b"), Angle: 180}))
	}

	coverKey := ""
	if len(blurCovers) > 0 {
		coverKey = blurCovers[0]
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if blur := a.Covers.GetBestBlur(blurCovers, a.invalidate); blur != nil {
		if a.npBlurKey != coverKey {
			a.npBlurKey, a.npBlurAt = coverKey, c.Now()
		}
		img := ui.Image(blur).Fit(ui.Cover).Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill))
		styleFade(motion{
			start: a.npBlurAt,
			dur:   420 * time.Millisecond,
			ease:  ui.EaseOut,
		}, img, 0, npBlurOpacity*0.62)
	}

	// 压暗遮罩：上浅下深（主项目 .np-scrim 的 180° 渐变）。注意角度是 180
	// 而不是 90——MyGo 与 CSS 同口径，90° 是「向右」，那样渐变会横过来。
	ui.Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), ui.GradientFill(ui.LinearGradient{From: npScrimTop, To: npScrimBottom, Angle: 180}))

	// 左缘再压一层：封面与歌词都是纯白文字，背景却是任意色相的封面。
	// 向右 60% 收干净，保证左侧文字的对比度。
	ui.Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), ui.GradientFill(ui.LinearGradient{From: style.RGBA(6, 8, 13, 0.62), To: style.RGBA(6, 8, 13, 0), Angle: 90}))

	// 封面色的薄雾：让整页不只是黑，也不会盖掉模糊底。
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if tinted {
		// TODO(mygo 1.0): .Gradient(top.Alpha(0.34)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gradient(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Height(360), ui.GradientFill(ui.LinearGradient{From: top.Alpha(0.34), To: style.RGBA(0, 0, 0, 0), Angle: 180}))
	}
}

// npBackdropColors derives the backdrop's two stops from the cover tint.
// Like NetEase's player, the hue is kept while the value is pushed down so
// that white text reads over any sleeve.
func npBackdropColors(a *App) (top, foot style.Color, ok bool) {
	accent, _, tinted := a.tint.get()
	if !tinted {
		return style.Hex("#171a22"), style.Hex("#080a10"), false
	}
	deep := style.Hex("#07080d")
	top = accent.Mix(deep, 0.74)
	foot = accent.Mix(deep, 0.90)
	return top, foot, true
}

// npLeft is the left-hand deck: sleeve, metadata, then the quality pill,
// favourite and more button in one row. Everything is left-aligned with
// the sleeve. Playback is not repeated here: the player bar under the page
// already owns progress, transport and volume, and two sets of the same
// controls only compete for the eye (and for tests' labels).
func (a *App) npLeft(t *ui.Theme, cur player.Song, hasCur bool) {
	_ = t
	size := npCoverSize()
	ui.Column().Style(style.Width(npSideW), style.Gap(18), style.Align(style.Start), style.Justify(style.Center)).
		Children(func() {
			a.npCover(cur, hasCur, size)

			title := "未在播放"
			artist := "选一首歌，让封面先亮起来"
			album := ""
			if hasCur {
				title = cur.DisplayName()
				artist = cur.Artists
				album = cur.Album
			}
			ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
				ui.Text(title).Style(style.FontSize(fz(26)), style.FontWeight(800), style.LetterSpacing(-0.4), style.TextColor(style.Hex("#ffffff")), style.SingleLine(true), style.Ellipsis("…"))
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6)).Children(func() {
					sub := artist
					if album != "" && hasCur {
						sub += " · " + album
					}
					ui.Text(sub).Style(style.FontSize(fz(13)), style.TextColor(style.RGBA(255, 255, 255, 0.62)), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1))
				})
			})

			// 音质 + 收藏 + 更多。浮层锚点跟按钮走，所以这一行必须常驻
			//（无在播曲时两个浮层显示各自的空态文案）。
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6)).Children(func() {
				a.qualityPillNP()
				ui.Spacer()
				if hasCur {
					if cur.CloudFileID == "" {
						a.npLove(cur)
					}
				}
				more := a.npIconButton("more", "更多操作", 17)
				// TODO(mygo 1.0): this handler changes a.npMoreOpen.Get(), a.npQInfoOpen.Get(), which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				more.OnClick(func() {
					a.npMoreOpen.Set(!a.npMoreOpen.Get())
					// 同一锚区只开一个（主项目 closeQMenu 的互斥）
					a.npQInfoOpen.Set(false)
				})
				a.npMoreMenu(more)
			})
		})
}

// npCover is the sleeve: a rounded square over the tinted backdrop, with a
// floating shadow. A missing cover keeps the layout stable with a note.
//
// Changing songs wipes the incoming sleeve over the outgoing one with a
// diagonal gradient mask: 下一首从左下擦到右上，上一首从右上擦回左下。
// The old bitmap stays underneath until the new one has loaded and the
// wipe begins, so a slow CDN never flashes the background through.
func (a *App) npCover(cur player.Song, hasCur bool, size float32) {
	var urls []string
	var art *ui.Bitmap
	if hasCur {
		urls = a.songCoverURLs(cur, npCoverSizes)
		art = a.Covers.GetBest(urls, a.invalidate)
	}
	old, dir, k := a.npCoverTransition(cur, art, len(urls) > 0)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if art == nil && old == nil {
		box := ui.Box().Style(style.Width(size), style.Height(size)).Style(style.Radius(18), style.Background(style.RGBA(255, 255, 255, 0.07)), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, 0.10)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Icon(Icons["note"]).Style(style.FontSize(fz(size*0.22)), style.TextColor(style.RGBA(255, 255, 255, 0.35)), style.AlignSelf(style.Center))
		})
		bsz := box.Size()
		ui.Effect(func() {
			bsz.Get()
			if b := box.Bounds(); b.H > 0 {
				a.npCoverRect = b
			}
		})
		return
	}

	// 两张图必须叠在同一个圆角框里：阴影只画一次，蒙版只作用在新图上，
	// 旧图才不会被一起擦掉。
	frame := ui.Box().Style(style.Width(size), style.Height(size)).Style(style.Radius(18), style.Overflow(style.Clip), style.Shadow(style.BoxShadow{X: 0, Y: 24, Blur: 70, Spread: 0, Color: style.RGBA(0, 0, 0, 0.52)}))
	// 封面盒子同样在布局之后才有：Effect 首跑要读信号才会重跑，跟着封面
	// 自己的尺寸重跑，窗口缩放后歌词就能重新对齐到封面正中。
	fsz := frame.Size()
	ui.Effect(func() {
		fsz.Get()
		if b := frame.Bounds(); b.H > 0 {
			a.npCoverRect = b
		}
	})
	frame.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if old != nil {
			ui.Image(old).Fit(ui.Cover).Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill))
		}
		if art != nil {
			img := ui.Image(art).Fit(ui.Cover).Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill))
			if dir != 0 {
				img.Mask(ui.Mask{Image: npCoverMask(k, dir)})
			}
		}
	})
}

// npCoverMask 是对角擦入的蒙版。dir 为 +1 时角度 45°（左下 → 右上），
// -1 时 225°（右上 → 左下）；k 是缓动后的进度。
//
// 进度把软边也算进来：k=0 时整张透明，k=1 时整张不透明，所以两端都
// 不会在动画首尾留下半格渐变。MyGo 的渐变会把第一个 stop 之前铺成第一个
// 颜色、最后一个之后铺成最后一个颜色，因此这里可以把 stops 放到 0..1 外。
func npCoverMask(k float32, dir int) ui.LinearGradient {
	angle := float32(45)
	if dir < 0 {
		angle = 225
	}
	f := float32(npCoverWipeFeather)
	at := -f + clampF32(k)*(1+2*f)
	return ui.LinearGradient{
		Angle: angle,
		Stops: []ui.GradientStop{
			{Color: style.RGBA(0, 0, 0, 1), At: at - f},
			{Color: style.RGBA(0, 0, 0, 0), At: at + f},
		},
	}
}

// npCoverTransition 维护换曲封面的擦入状态。返回旧封面、方向与进度：
// dir=0 表示本帧不播（首次出现、等新图、或已结束），此时旧图若存在就
// 继续铺满，等新图到了再起表。
func (a *App) npCoverTransition(cur player.Song, art *ui.Bitmap, hasURL bool) (*ui.Bitmap, int, float32) {
	c := ui.Current()
	key := cur.Mid
	if key == "" {
		key = cur.CloudKey
	}
	if key != a.npCoverKey {
		if a.npCoverKey == "" {
			// 首次出现或重新打开播放页：直接落位，不补一次换曲动画。
			a.npCoverPrev = nil
			a.npCoverWipeDir = 0
			a.npCoverWipeAt = time.Time{}
		} else {
			a.npCoverPrev = a.npCoverShown
			a.npCoverWipeDir = 1
			if a.PL.NavDirection() < 0 {
				a.npCoverWipeDir = -1
			}
			a.npCoverWipeAt = time.Time{}
		}
		a.npCoverKey = key
	}
	if art != nil {
		a.npCoverShown = art
	}

	if a.npCoverWipeDir != 0 && !hasURL {
		// 新曲根本没有封面，别把上一首的图一直挂在这里。
		a.npCoverPrev = nil
		a.npCoverWipeDir = 0
		a.npCoverWipeAt = time.Time{}
	}
	if a.npCoverWipeDir == 0 {
		return nil, 0, 1
	}
	if art == nil {
		// 新图还在路上：旧图先铺满，等它到了再开始擦入。
		return a.npCoverPrev, 0, 1
	}
	if a.npCoverWipeAt.IsZero() {
		a.npCoverWipeAt = c.Now()
	}
	k, moving := motion{
		start: a.npCoverWipeAt,
		dur:   npCoverWipeDur,
		ease:  easePage,
	}.at(c.Now())
	if moving {
		a.animationFrame()
	}
	if k >= 1 {
		a.npCoverPrev = nil
		a.npCoverWipeDir = 0
		a.npCoverWipeAt = time.Time{}
		return nil, 0, 1
	}
	return a.npCoverPrev, a.npCoverWipeDir, k
}

// npCoverIdle 在正在播放页收起时清掉换曲状态：期间切过的歌不该在下次
// 打开时补播一次蒙版动画。
func (a *App) npCoverIdle() {
	a.npCoverKey = ""
	a.npCoverPrev = nil
	a.npCoverWipeDir = 0
	a.npCoverWipeAt = time.Time{}
}

// npLove is the sleeve's favourite control, drawn for the dark page rather
// than the light player bar.
func (a *App) npLove(cur player.Song) {
	loved := a.PL.IsLoved(cur.Mid)
	// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
	b := ui.ButtonBase().Style(style.Width(32), style.Height(32)).Style(style.Radius(16), style.Align(style.Center), style.Justify(style.Center)).Style(hoverFade)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hover := false
	b.Children(func() {
		name := "heart"
		col := style.RGBA(255, 255, 255, 0.72)
		if loved {
			name, col = "heartFill", style.Hex("#ef666f")
		} else if hover {
			col = style.Hex("#ef666f")
		}
		ui.Icon(Icons[name]).Style(style.FontSize(fz(17)), style.TextColor(col), style.AlignSelf(style.Center)).
			Label(loveLabel(loved))
	})
	if hover {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(style.RGBA(255, 255, 255, 0.10)))
	}
	b.Tooltip(loveLabel(loved))
	b.OnClick(func() {
		a.PL.ToggleLove(cur)
	})
}

// qualityPillNP 在深色背景上的音质胶囊。它是【只读】的音频流参数入口：
// 点开的是流信息浮窗（编码/采样率/采样精度/码率/声道 + 档位徽标），不是
// 音质切换菜单——切档在播放条胶囊上（qualityMenu），两者状态互相独立。
func (a *App) qualityPillNP() {
	// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
	pill := ui.ButtonBase().Style(style.Padding(3, 10), style.Radius(999), style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, 0.30)), hoverFade)
	pill.Children(func() {
		ui.Text(a.qualityText()).Style(style.FontSize(fz(11)), style.FontWeight(600), style.TextColor(style.Hex("#ffffff")))
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if false {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		pill.Style(style.Background(style.RGBA(255, 255, 255, 0.12)))
	}
	pill.Tooltip("音质").Label("音质")
	// TODO(mygo 1.0): this handler changes a.npQInfoOpen.Get(), a.npMoreOpen.Get(), which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	pill.OnClick(func() {
		a.npQInfoOpen.Set(!a.npQInfoOpen.Get())
		// 同一锚区只开一个
		a.npMoreOpen.Set(false)
	})
	a.npQualityInfo(pill)
}

// npIconButton is the dark-page counterpart of iconBtn, with a label and a
// tooltip so pure icons stay addressable by screen readers and tests.
func (a *App) npIconButton(icon, label string, size float32) ui.Element {
	// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
	b := ui.ButtonBase().Style(style.Width(32), style.Height(32)).Style(style.Radius(16), style.Align(style.Center), style.Justify(style.Center)).Style(hoverFade)
	b.Children(func() {
		ui.Icon(Icons[icon]).Style(style.FontSize(fz(size)), style.TextColor(style.RGBA(255, 255, 255, 0.78)), style.AlignSelf(style.Center))
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if false {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(style.RGBA(255, 255, 255, 0.10)))
	}
	b.Tooltip(label)
	b.Label(label)
	return b
}

// lyricColumn 左侧歌词列（行级歌词 + 翻译 + 跟随滚动）。
func (a *App) lyricColumn(t *ui.Theme) {
	c := ui.Current()
	lines, state := a.PL.LyricLines()
	cur := a.PL.LyricIndex(a.PL.Position())

	if state == "ok" && cur >= 0 && cur != a.lastLyricLine {
		a.lastLyricLine = cur
		// 用户滚动后的静默期里只记当前句，不把列表拽回去。
		if !a.lyricFollowPaused(c.Now()) {
			a.followLyricLine(cur)
		}
	}

	ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.Height(style.Fill), style.Gap(8)).Children(func() {
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch state {
		case "loading":
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() { ui.Spinner() })
		case "none":
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Text("暂无歌词").Style(style.FontSize(fz(14)), style.TextColor(style.RGBA(255, 255, 255, 0.6)))
			})
		default:
			if len(lines) == 0 {
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Text("Quaver Astra").Style(style.FontSize(fz(15)), style.FontWeight(700), style.TextColor(style.RGBA(255, 255, 255, 0.7)))
				})
				break
			}
			// 首尾 padding 负责留白；不再叠加 Absolute 渐变——渐变只要横跨
			// 内容层就会在右侧模糊底上切出硬边（用户反馈过这条异常分界）。
			// 列表自身负责裁切滚动内容，背景保持原本连续的模糊渐变。
			a.lyricList(len(lines), cur, func(i int) {
				a.lyricColumnLine(lines[i], i)
			})
		}
	})
}

// lyricList 是正在播放页三种歌词布局共用的列表：接管滚动状态（跟随换行由
// lyricfollow.go 按帧推进偏移），并记下上一帧的视口，供居中目标计算。
// cur 是本帧的当前句；若它没被建出来（跳转太远），先瞬间居中，下一帧再
// 缓动到封面中心。
func (a *App) lyricList(n, cur int, row func(int)) ui.Element {
	c := ui.Current()
	// 窗口高度变了的时候先按页面内边距估一次视口：布局后的 Bounds
	// 只能在下一趟 build 才读得到，而跟随目标与首尾留白这一刻就要用。
	if h := c.Size().Get().Height; h != a.npWinH {
		a.npWinH = h
		a.npListRect = ui.Rect{Y: npPadY, H: max(h-barH-npPadY-24, 0)}
		a.npList.viewport = a.npListRect.H
	}
	a.npList.rowH = 44
	topPad, bottomPad := a.npListPadding()
	el := ui.ScrollView().Style(style.Grow(1), style.Padding(topPad, 0, bottomPad, 0)).TrackScroll(a.npScroll)
	el.Children(func() {
		for i := 0; i < n; i++ {
			i := i
			row(i)
		}
	})
	el.OnScroll(func(ev ui.ScrollEvent) bool {
		a.pauseLyricFollow(c.Now())
		// 视图每帧重建会让滚动容器的滚轮缓动跟着旧节点一起消失；
		// 自己把偏移写进持久 ScrollState，下一帧布局再落下。
		a.npScroll.ScrollTo(0, a.npScroll.Y()+ev.DY)
		return true
	})
	// 列表的盒子在布局之后才有，Effect 的第一次运行又必须读到信号才会再跑：
	// 跟着列表自己的尺寸走（Size 是 1.0 里唯一会变化的几何 reader），尺寸一变
	// （窗口缩放、列宽变化）就重新取一次位置，npListRect 不会停在首帧。
	sz := el.Size()
	ws := c.Size()
	ui.Effect(func() {
		ws.Get()
		sz.Get()
		// 每趟 build 都是新节点：布局前的 Bounds 是 0，不能拿它覆盖
		// 上一帧量到的视口，否则紧随其后的行 Effect 会以为列表不存在。
		if b := el.Bounds(); b.H > 0 {
			a.npListRect = b
			a.npList.viewport = b.H
		}
		// 拖动滚动条不经过 OnScroll：布局把偏移写回之后，和建视图时的
		// 快照比一下，差了就是用户滚的。跟随自己写的偏移不计（npWrote）。
		if !a.npFollow.active && !a.npFollow.pending && !a.npWrote && a.npScrollSeenOK {
			y := a.npScroll.Y()
			if d := y - a.npScrollSeen; d > 0.5 || d < -0.5 {
				a.pauseLyricFollow(c.Now())
			}
			a.npScrollSeen = y
		}
	})
	if f := &a.npFollow; f.pending && f.line == cur && !f.seen {
		a.npList.ScrollTo(cur, style.Center)
		a.npScrollAbsorb, a.npScrollAbsorbAt = true, c.Now()
		if a.npResume {
			a.npResume, a.npSnapAt = false, c.Now()
		}
	}
	// 静默期结束、当前句已在列表里但不是上一帧的位置：让这一跳淡入，
	// 而不是把画面硬切过去。
	if a.npResume && a.npFollow.pending {
		a.npResume, a.npSnapAt = false, c.Now()
	}
	if !a.npSnapAt.IsZero() {
		k, moving := motion{start: a.npSnapAt, dur: 220 * time.Millisecond, ease: ui.EaseOut}.at(c.Now())
		el.Style(ui.LiveOpacity(k))
		if !moving {
			a.npSnapAt = time.Time{}
		}
	}
	return el
}

// lyricLineBlur 是一行歌词的目标模糊量：当前句 0，其余句 npLyricBlur；
// 用户滚动后的静默期（lyricFollowPause）里一律 0，让正在找的那句保持可读。
// 真正的淡入淡出由调用方的 AnimateWith 按帧插值。
func (a *App) lyricLineBlur(isCur bool, now time.Time) float32 {
	if isCur || a.lyricFollowPaused(now) {
		return 0
	}
	return npLyricBlur
}

// lyricColumnLine 是歌词列表的一行（与列表容器分开命名，便于单独维护行样式）。
func (a *App) lyricColumnLine(line player.LyricLine, index int) {
	c := ui.Current()
	cur := a.PL.LyricIndex(a.PL.Position())
	isCur := index == cur
	scale := a.Conf.Float("Style.LyricScale", 100) / 100
	size := 18 * float32(scale)
	if isCur {
		size = 29 * float32(scale)
	}
	// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
	row := ui.Column().Style(style.Width(style.Fill), style.Padding(8, 4), style.Gap(5), style.Radius(10), style.Cursor(style.CursorPointer), hoverFade).Label(line.Text)
	if isCur {
		a.followLyricRow(row, index)
		// 行刚建出来时还没有布局几何，上面的调用只能记下「当前句在」，
		// 算不出目标。布局完成后 Size 信号才会变化，Effect 这时才读得到
		// 真实的 LayoutBounds；跟随动画从这里起步，而不是靠反复重建去
		// 等下一帧（每帧都是新节点，永远等不到几何）。跟随动画跑起来后
		// 也要继续用布局后的几何修正 npRowRect，跟随目标才能跟上实际行位。
		rowEl, line := row, index
		ui.Effect(func() {
			sz := rowEl.Size()
			sz.Get()
			if rowEl.LayoutBounds().H <= 0 {
				return
			}
			if (a.npFollow.pending || a.npFollow.active) && a.npFollow.line == line {
				a.followLyricRow(rowEl, line)
			}
		})
	}
	// 行间过渡：非当前句压暗并模糊（对齐主项目 .np-ly-line 的 opacity .34 +
	// blur(1.6px)）。两个值都走 Animate 而不是硬切，「成为当前句 / 不再是
	// 当前句」这一跳因此是缓动的。
	target := float32(0.34)
	if isCur {
		target = 1
	}
	// TODO(mygo 1.0): a transform's origin is an attribute in 1.0 (s.Origin(x, y), fractions of the box, its center when not set)
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui
	row.Style(ui.LiveOpacity(target))
	// 当前句清晰，其余句子模糊（对齐主项目 .np-ly-line 的 blur(1.6px)）。
	// 用户滚动歌词后的 3s 静默期里整片都不模糊——那会儿用户正在找、在
	// 读，糊掉只会帮倒忙。模糊值本身走缓动，换句与进出静默期都是淡入淡出。
	bv := a.lyricLineBlur(isCur, c.Now())
	if debugBlurHook != nil {
		debugBlurHook(index, isCur, bv)
	}
	row.Style(style.Blur(bv))
	if !isCur {
		// The line shrinks a hair as it gives up the focus. The current line
		// springs back to full size, matching the reference's lyric motion.
		row.Style(style.Scale(0.985))
	} else {
		row.Style(style.Scale(1))
	}
	row.Children(func() {
		qrcLine, hasQRC := a.PL.QrcLineAt(index)
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case hasQRC && qrcLine.HasRuby():
			// 日文 QRC 的振假名挂在词上：即使不是当前句也画在词上方，
			// 这是歌词正文的一部分，不受翻译/音译档位影响。
			a.karaokeRubyLine(qrcLine, isCur, size, npLyricWidth(), style.Start, func(fill float32) style.Color {
				if !isCur {
					return style.Hex("#ffffff")
				}
				return karaokeColor(fill)
			}, false)
		case isCur && a.karaokeLineAt(index, size):
			// 已经由逐字绘制接管。
		default:
			// TODO(mygo 1.0): .Font(a.lyricFontFamily()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Style(style.FontSize(fz(size))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			txt := ui.Text(line.Text).Style(style.Font(a.lyricFontFamily()), style.FontSize(fz(size)), style.TextColor(style.Hex("#ffffff")))
			// 主项目行级歌词给非当前句 500；原生只给 400 会在模糊底上
			// 过早失去笔画，当前句再升到 800，层级才和 AMLL 的前后景一致。
			// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
			txt.Style(style.FontWeight(500))
			if isCur {
				// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
				txt.Style(style.FontWeight(800))
			}
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if aux := player.AuxText(line, a.PL.LyricAuxMode()); aux != "" {
			col := style.RGBA(255, 255, 255, 0.72)
			if !isCur {
				col = style.RGBA(255, 255, 255, 0.42)
			}
			// 翻译/音译共用这一行；长文本允许换行，列表会按实际行高重新居中。
			// TODO(mygo 1.0): .Font(a.lyricFontFamily()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Font(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Style(style.FontSize(fz(size * 0.6))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(aux).Style(style.Font(a.lyricFontFamily()), style.FontSize(fz(size*0.6)), style.TextColor(col))
		}
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if false && !isCur {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Style(style.Background(style.RGBA(255, 255, 255, 0.055)))
	}
	// 点击行跳转
	row.OnClick(func() {
		if d := a.PL.Duration(); d > 0 {
			a.PL.SeekTo(line.Time / d)
		}
	})
	// 播放中每 200ms 就有一次重绘请求：按住行的这段时间里不让视图
	// 重建，否则松开时按在一棵新树之外的旧行上，点击不会被触发。
	a.keepPress(row)
}

// karaokeLineAt 在「这一行有词级时间轴」时画逐字高亮，返回是否接管渲染。
// index 是行号，不能用「当前行」反查——列表在建别的行时也会调到这里。
func (a *App) karaokeLineAt(index int, size float32) bool {
	ql, ok := a.PL.QrcLineAt(index)
	if !ok || len(ql.Words) == 0 {
		return false
	}
	a.karaokeRubyLine(ql, true, size, npLyricWidth(), style.Start, karaokeColor, false)
	return true
}

// ===== 播放队列面板 =====

// queuePalette 是队列面板的配色。
//
// 面板有两个落点：内容区右侧的停靠栏（正在播放页没开）和正在播放页上替代
// 歌词区的右栏。列表本体、拖拽换序、当前行高亮、悬停删除在两处必须一模一样，
// 不然两边迟早长出不一样的队列；能变的只有颜色与容器装饰，所以把颜色单独抽出来。
type queuePalette struct {
	title, sub, hover, bg, border, tint, accent, icon style.Color
	// line/divider 只在正在播放页上用：停靠栏本来就贴着内容区边界，头行下再加
	// 一条横线显脏；播放页的右栏压在模糊封面上，需要一条线把头行和列表分开。
	line    style.Color
	divider bool
}

// queuePalette 取本帧的队列配色。glass 为真时用正在播放页的深玻璃口径——
// 那一页恒为深底（见 npBase），跟随明暗主题的字色会在玻璃上糊掉。
func (a *App) queuePalette(t *ui.Theme, glass bool) queuePalette {
	if glass {
		return queuePalette{
			title: npPopText, sub: npPopText2, hover: npPopHover,
			bg: npPopBg, border: npPopBorder, tint: t.Accent.Alpha(0.16),
			accent: t.Accent, icon: npPopDim,
			line: npPopLine, divider: true,
		}
	}
	return queuePalette{
		title: t.Text, sub: t.TextMuted, hover: t.SurfaceHover,
		bg: panelBg(t), border: t.Border, tint: a.rowTint(t),
		accent: t.Accent, icon: t.Text,
	}
}

// queueHeadH/queueRowH 是面板的固定行高：头行与单首歌的行。两处必须和
// queueHead/queueRow 里写的高度是同一个数。
const (
	queueHeadH = 44.0
	queueRowH  = 46.0
)

// queueDockW 是内容区右侧停靠队列栏的宽度。页面网格的可用宽度要按它
// 收缩，见 App.contentWidth。
const queueDockW = 300

// queuePanel 是内容区右侧的停靠队列栏（正在播放页未打开时的形态）。
// 开关时从右缘外侧滑入/滑出：它是从内容区边上「抽出来」的一栏，位移要
// 和正在播放页右栏的队列一致，不能生硬地闪现。
func (a *App) queuePanel() {
	c := ui.Current()
	s := a.queuePalette(c.Theme(), false)
	// TODO(mygo 1.0): .Style(style.Background(s.bg)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(s.border) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
	// TODO(mygo 1.0): an element's transition is the attribute ui, with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui (see docs/ui/migration.md#animation)
	panel := ui.Column().Key("queue-dock").Style(style.Width(queueDockW), style.Background(s.bg), style.BorderColor(s.border), style.BorderWidth(1, 0, 0, 1),
		style.Enter(style.X(300), style.Opacity(0)), style.Exit(style.X(300), style.Opacity(0)),
		ui.Animate(&ui.Transition{Colors: true, Opacity: true, Position: true, Size: true, Shadow: true, Pose: true, Animation: ui.Animation{Duration: 340 * time.Millisecond, Ease: easePanel}}))
	panel.Children(func() {
		a.queueHead(s, func() {
			a.queueOpen.Set(false)
			a.Conf.Set("Window.QueueOpen", false)
		})
		a.queueBody(s)
	})
}

// queueHead 是面板头行：标题 + 清空 +（停靠栏才有的）收起。onClose 为 nil
// 时不画收起——正在播放页用顶部标签切回歌词。
func (a *App) queueHead(s queuePalette, onClose func()) {
	ui.Row().Style(style.Width(style.Fill), style.Height(queueHeadH), style.Padding(0, 12, 0, 12), style.Align(style.Center), style.Gap(8)).Children(func() {
		// TODO(mygo 1.0): .Style(style.TextColor(s.title)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("播放列表 · %d 首", a.PL.QueueLen()).Style(style.FontSize(fz(13)), style.FontWeight(700), style.TextColor(s.title), style.SingleLine(true), style.Grow(1))
		a.queueIconBtn(s, "trash", "清空播放列表", func() { a.PL.ClearQueue() })
		if onClose != nil {
			a.queueIconBtn(s, "clear", "收起播放列表", onClose)
		}
	})
	if s.divider {
		// TODO(mygo 1.0): .Style(style.Background(s.line)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(s.line))
	}
}

// queueIconBtn 是头行上的小图标按钮。纯图标要有 Label：读屏与测试都得知道
// 这个按钮干什么。
func (a *App) queueIconBtn(s queuePalette, icon, label string, run func()) {
	// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
	b := ui.ButtonBase().Style(style.Width(26), style.Height(26)).Style(style.Radius(13), style.Align(style.Center), style.Justify(style.Center)).Style(hoverFade)
	b.Children(func() {
		// TODO(mygo 1.0): .Style(style.TextColor(s.icon)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(Icons[icon]).Style(style.FontSize(fz(14)), style.TextColor(s.icon), style.AlignSelf(style.Center))
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if false {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(s.hover))
	}
	b.Tooltip(label)
	b.Label(label)
	b.OnClick(func() {
		run()
	})
}

// queueBody 是队列列表本体：两个落点共用（拖拽换序、当前行高亮、悬停删除）。
func (a *App) queueBody(s queuePalette) {
	n := a.PL.QueueLen()
	a.queueList.rowH = queueRowH
	a.scrollQueueToCurrent(n)
	cur, _ := a.PL.Current()
	el := ui.ScrollView().Style(style.Grow(1)).TrackScroll(a.queueList.state())
	el.Children(func() {
		for i := 0; i < n; i++ {
			i := i
			if row, ok := a.PL.QueueRow(i); ok {
				a.queueRow(s, row, i, cur.Mid)
			}
		}
	})
	ui.Effect(func() {
		el.Size().Get()
		if b := el.Bounds(); b.H > 0 {
			a.queueList.viewport = b.H
		}
	})
}

// scrollQueueToCurrent 把队列滚到当前曲目。只在刚打开时发一次请求：
// 展开后用户自己滚动的位置不能被后续重绘拽回去。请求由列表在布局时
// 消费，所以面板滑入的第一帧就已经落在当前曲上。
func (a *App) scrollQueueToCurrent(n int) {
	if !a.queueJumpPending || n == 0 {
		return
	}
	cur, ok := a.PL.Current()
	if !ok || cur.Mid == "" {
		return
	}
	for i := 0; i < n; i++ {
		if row, ok := a.PL.QueueRow(i); ok && row.Mid == cur.Mid {
			a.queueList.ScrollTo(i, style.Center)
			a.queueJumpPending = false
			return
		}
	}
	// 当前曲不在队列里（理论上只在队列刚被整体替换的瞬间出现）：放弃这次
	// 定位，避免每帧重新扫一遍长队列。
	a.queueJumpPending = false
}

func (a *App) queueRow(s queuePalette, r player.QueueRowView, i int, curMid string) {
	isCur := r.Mid == curMid
	// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
	row := ui.Row().Style(style.Width(style.Fill), style.Height(queueRowH), style.Padding(0, 10, 0, 10), style.Gap(10), style.Align(style.Center), style.Radius(8), hoverFade).
		Label(r.DisplayName())
	row.Children(func() {
		ui.Box().Style(style.Width(22), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if isCur && a.PL.Playing() {
				// TODO(mygo 1.0): .Style(style.TextColor(s.accent)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(Icons["note"]).Style(style.FontSize(fz(13)), style.TextColor(s.accent), style.AlignSelf(style.Center))
			} else {
				// TODO(mygo 1.0): .Style(style.TextColor(s.sub)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%d", i+1).Style(style.FontSize(fz(11)), style.TextColor(s.sub), style.AlignSelf(style.Center))
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if art := a.Covers.Get(a.queueRowCoverURL(r, 300), a.invalidate); art != nil {
			ui.Image(art).Fit(ui.Cover).Style(style.Width(34), style.Height(34)).Style(style.Radius(5))
		} else {
			// TODO(mygo 1.0): .Style(style.Background(s.hover)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(34), style.Height(34)).Style(style.Radius(5), style.Background(s.hover))
		}
		ui.Column().Style(style.Grow(1), style.Gap(0)).Children(func() {
			// TODO(mygo 1.0): .Style(style.TextColor(s.title)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(r.DisplayName()).Style(style.FontSize(fz(12.5)), style.TextColor(s.title), style.SingleLine(true), style.Ellipsis("…"))
			// TODO(mygo 1.0): .Style(style.TextColor(s.sub)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(r.Artists).Style(style.FontSize(fz(11)), style.TextColor(s.sub), style.SingleLine(true), style.Ellipsis("…"))
		})
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if false {
			del := ui.ButtonBase().Style(style.Width(24), style.Height(24)).Style(style.Radius(12), style.Align(style.Center), style.Justify(style.Center)).Style(hoverFade)
			del.Children(func() {
				// TODO(mygo 1.0): .Style(style.TextColor(s.icon)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(Icons["clear"]).Style(style.FontSize(fz(12)), style.TextColor(s.icon), style.AlignSelf(style.Center))
			})
			del.Tooltip("从播放列表移除")
			del.OnClick(func() {
				a.PL.RemoveAt(i)
			})
		}
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if isCur {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Style(style.Background(s.tint))
	} else if false {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Style(style.Background(s.hover))
	}
	row.OnClick(func() {
		a.PL.Jump(i)
	})
	a.keepPress(row)
}
