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

	// 播放/暂停时封套投影的收放时长。播放中封套浮在页面上，暂停时落到页面上。
	npCoverLiftDur = 400 * time.Millisecond

	// 整页开合的位移起点与时长。
	npSlideFrom = 56.0
	npOpenDur   = 340 * time.Millisecond

	// 页面标题/歌手在封面落定后的入场动画：一起从左侧非线性滑入。
	npTextDur   = 240 * time.Millisecond
	npTextSlide = 32.0

	// NP 绘制期动画的节拍按 60Hz 刷新周期走。固定 16ms 会每秒多推 2~3 帧，
	// 在 60Hz 屏上周期性多画/等一帧，看起来就是轻微掉帧。
	npFrameDur = time.Second / 60
)

var debugBlurHook func(index int, isCur bool, v float32)

// npLyricWidth 是歌词列的可排宽度：内容层宽 − 两侧内边距 − 列间距 − 封面列。
func npLyricWidth() float32 {
	c := ui.Current()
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

// npLiveK 是整页开合的绘制期进度（0 收起 → 1 展开）。只有 LiveOpacity /
// LivePose 的小绑定读它，写它不会重建视图。
func (a *App) npLiveK() float32 {
	if a.npKSig == nil {
		return 1
	}
	return a.npKSig.Get()
}

// npTransitioning 报告正在播放页是否处在换曲过渡里：文字滑动，或封面擦入
// 已经起表（新封面的位图已到、蒙版正在走）。后台数据在这个窗口里先压后
// 重建，等过渡收尾一起补（见 invalidateAsync）。
//
// 擦入尚未起表时不算：那时正等新封面位图，压后重建会让位图永远送不进树，
// 蒙版也就永远不会开始。
func (a *App) npTransitioning() bool {
	if a.npAnimating.Load() {
		return true
	}
	if a.npOpen == nil || !a.npOpen.Peek() {
		return false
	}
	return !a.npSwap.at.IsZero() || !a.npCoverWipeAt.IsZero()
}

// npPageIn 是整页落位进度：打开时在前半段就完成淡入 + 上滑，之后整页
// 保持静止，只让封面继续飞；收起时页面保持不动到最后一段再一起下滑淡出。
// 这样中间大部分帧不再整页参与透明度/位移动画，只重绘封面与标题。
func (a *App) npPageIn() float32 {
	k := a.npLiveK()
	if a.npOpen.Peek() {
		return npSmoothStep(0, 0.5, k)
	}
	return npSmoothStep(0, 0.22, k)
}

// npPageFade 与 npPagePose 共用同一条落位进度。
func (a *App) npPageFade() float32 {
	return a.npPageIn()
}

func (a *App) npPagePose() style.Transform {
	return style.Transform{Y: (1 - a.npPageIn()) * npSlideFrom}
}

// npPageOffset 是页面当前的下滑位移，供播放条封面的飞行目标同步。
func (a *App) npPageOffset() float32 {
	return (1 - a.npPageIn()) * npSlideFrom
}

// npStepArm 起一条整页开合的逐帧推进链（同时只跑一条）。
func (a *App) npStepArm(c *ui.Context) {
	if a.npStepping {
		return
	}
	a.npStepping = true
	c.After(npFrameDur, a.npStep)
}

// npStep 推进一帧整页开合：写 npKSig（只重绘），播完再按需重建一次，把
// 收起后的页面从树上摘掉。
func (a *App) npStep() {
	c := ui.Current()
	to := float32(0)
	if a.npOpen.Peek() {
		to = 1
	}
	// 新的一次打开：标题/歌手要等封面落定后重新滑入。
	if to == 1 && a.npProg.goal != 1 {
		a.npTextAt = time.Time{}
		a.npAnimating.Store(false)
	}
	k, moving := a.npProg.to(to, c.Now(), npOpenDur, easeNPMorph)
	a.npK = k
	if a.npKSig != nil {
		a.npKSig.Set(k)
	}
	if moving {
		a.npAnimating.Store(true)
		c.After(npFrameDur, a.npStep)
		return
	}
	// 封面已经落定：标题/歌手这时才开始从左往右滑入，和整页开合分开。
	if k >= 1 && a.npOpen.Peek() && a.npTextAt.IsZero() {
		a.npTextAt = c.Now()
		if a.paintSig == nil {
			a.paintSig = ui.NewSignal(0)
		}
		a.paintArm(c)
		a.npAnimating.Store(true)
	}
	a.npStepping = false
	// 标题还在滑入：继续压后异步重建，等 npTextTick 收尾后再补。
	if a.npOpen.Peek() && a.npTextRunning(c.Now()) {
		return
	}
	a.npAnimating.Store(false)
	// 落定后的重建晚一帧：让 k=0/k=1 的稳定帧先上屏，再把动画期间压后的
	// 异步数据补上（或在收起后把退场页面摘掉）。立刻重建会把最后这一帧
	// 换掉，运动结束时看起来就闪一下。
	if a.npDirty.Swap(false) || (!a.npOpen.Peek() && k == 0) {
		if !a.npRemovePending {
			a.npRemovePending = true
			c.After(npFrameDur, a.npFinish)
		}
	}
}

// npFinish 是动画落定后的那次重建：应用动画期间压后的数据，或在收起后
// 把已经透明的页面从树上摘掉。它晚一帧执行，避免换掉最后一帧。
func (a *App) npFinish() {
	a.npRemovePending = false
	// 换曲过渡还在跑：这笔重建留到过渡收尾（擦入结束/滑动收尾）再做，
	// 否则它会落在滑动或蒙版中间，把正在动的那一帧换掉。
	if a.npTransitioning() {
		a.npDirty.Store(true)
		return
	}
	a.npDirty.Store(false)
	// 落定重建只把动画期间压后的后台数据补上：浮层开着时不能为它把浮层拆掉
	// 重建（见 invalidateAsyncOnView）。
	a.invalidateAsync()
}

// npMetaReveal 是页面标题/歌手的入场进度：等封面完全落定（npTextAt 起算）
// 后才从头滑入；收起时跟着页面进度先退场，给封面让路。
func (a *App) npMetaReveal() float32 {
	k := a.npLiveK()
	// 页面还在开合时，上一次的 npTextAt 不能拿来提前显示标题：等封面
	// 落定（k==1）后，npStep 才会重新起算这次入场。
	if a.npOpen.Peek() && k < 1 {
		return 0
	}
	if sig := a.paintSig; sig != nil {
		sig.Get() // 文字动画靠 paintTick 逐帧重算
	}
	page := npSmoothStep(0.86, 1, k)
	if a.npTextAt.IsZero() {
		if a.npOpen.Peek() {
			// 页面还在开合，标题动画尚未开始。
			return 0
		}
		return page
	}
	m, _ := motion{start: a.npTextAt, dur: npTextDur, ease: easeNPMorph}.at(ui.Current().Now())
	if a.npOpen.Peek() {
		return m
	}
	return min(m, page)
}

// npMetaPose 是标题/歌手一起从左往右的非线性滑入：入场从左侧 -32 起步，
// 收起时反向滑回左侧并淡出。
func (a *App) npMetaPose() style.Transform {
	return style.Transform{X: (1 - a.npMetaReveal()) * -npTextSlide}
}

// npTextRunning 报告标题/歌手入场是否还在跑。
func (a *App) npTextRunning(now time.Time) bool {
	if a.npTextAt.IsZero() {
		return false
	}
	_, moving := motion{start: a.npTextAt, dur: npTextDur, ease: easeNPMorph}.at(now)
	return moving
}

// npTextTick 推进封面落定后的标题/歌手入场，返回是否还在动。
func (a *App) npTextTick(c *ui.Context) bool {
	if a.npTextAt.IsZero() {
		return false
	}
	moving := a.npTextRunning(c.Now())
	if !moving && !a.npStepping {
		a.npAnimating.Store(false)
		// 还有换曲滑动/封面擦入在跑：压后的数据要等它们收尾的那次重建，
		// 不能在这里提前整页重挂（滑动/蒙版中途的重建就是那一下掉帧）。
		if a.npDirty.Load() && !a.npTransitioning() {
			a.npDirty.Store(false)
			// 同样是补压后的后台数据：浮层开着时压后到它关掉（见
			// invalidateAsyncOnView）。
			a.invalidateAsync()
		}
	}
	return moving
}

// nowPlaying 是正在播放页：绝对定位覆盖内容区（播放条仍在其下方可见）。
//
// 左侧是唱片封套与元信息（歌名、歌手、音质、收藏、更多），右侧默认是歌词；
// 点顶上的「队列」标签，队列会从右缘滑入并取代歌词，点「歌词」再淡回来。
// 播放控制不在这里重复一份，仍由页面下方的播放条负责。
// 背景由封面取色驱动，而不是纯粹压黑一张模糊图。
//
// 动效：整页上滑 + 淡入；只有封面与播放条做共享元素交接，落定后歌名/
// 歌手从左侧非线性滑入；关闭时标题先退场、封面收回后播放条才显示自己的
// 歌名/歌手。
//
// 动效必须是绘制期的：视图每帧重建，元素级的 Enter/Exit 需要「父元素上一帧
// 就在」，而重建后父元素也是新的，引擎直接判成「不播入场」，退场还会每帧
// 留下一份正在淡出的旧副本。npStep 按帧时钟推进进度并写进 npKSig，这里只
// 用 LiveOpacity/LivePose 读它：动画期间只重绘、不重建整页。
func (a *App) nowPlaying(t *ui.Theme) {
	// 每趟重建先清拖拽层悬停标记：MyGo 的 moveHover 对已销毁节点直接跳过，
	// 旧拖拽层被换掉时收不到 OnHover(false)，光靠回调可能把 true 留在原地，
	// 之后按标签/关闭键会被误当成按在纯拖拽层上而跳过 setHold。指针仍停在
	// 拖拽层上时，本帧末尾的 rehover 会给新节点补一次 OnHover(true)。
	a.npDragHover = false
	cur, hasCur := a.PL.Current()
	a.resetLyricFollowOnSongChange(lyricFollowKey(cur))
	var coverURLs []string
	var blurURLs []string
	if hasCur {
		coverURLs = a.songCoverURLs(cur, npCoverSizes)
		blurURLs = a.songCoverURLs(cur, npBlurSizes)
	}

	nc := npPageFor(t)
	np := ui.Box().Key("nowplaying").Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(nc.base),
		ui.LiveOpacity(a.npPageFade), ui.LivePose(a.npPagePose)).
		// 退场期间页面还在树上，但不能再吃掉下面页面的点击。
		IgnoreInput(!a.npOpen.Peek()).
		// 展开时整页吃掉落在空白处（封套、内边距、歌词留白）的按压。
		// MyGo 的命中测试只回报会响应指针的节点；根节点不带处理器时，
		// 空白处的点击会一路落到被盖住的路由页，双击就成了「播下一层的
		// 歌 / 打开下一层的歌单」。子控件有各自的处理器，仍先于这里命中。
		OnPress(func(bool) {})
	np.Children(func() {
		a.npBackdrop(t, nc, coverURLs, blurURLs)

		// 内容层：必须也是绝对定位。
		//
		// 根因（用户报的「正在播放页封面渲染透明化」）：MyGo 里 Absolute 子元素
		// 绘制在流式子元素【之上】（ui/paint.go：先画 flow、再画 absolute，与
		// CSS 定位元素的层叠关系一致）。背景层只做绝对定位的话，模糊封面图与
		// 黑色遮罩就会压在队列和封面上——封面看着像掺进背景里、半透明。
		// 让内容层同样绝对定位，绘制顺序就回到「底图 → 遮罩 → 内容」；
		// 关闭按钮建在最后，仍然最上。
		a.npSplit(t, nc, cur, hasCur)

		// 整页可拖窗口：正在播放页盖住了顶栏，没有这一层用户就无法拖动
		// 无边框窗口。标签与关闭键晚建，盖在拖拽层之上。
		//
		// OnHover 只为告诉根 ObserveInput「这次按下落在纯拖拽层上」：它不设
		// flagClickable，不参与 DragWindow 的 flags 判定（只认 flagDragWindow），
		// 所以拖窗口照常；指针移进标签/关闭键时它们是最上层，拖拽层的悬停
		// 会立刻退出，按控件仍会正常占用整树。
		dragLayer := ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Height(48)).DragWindow()
		dragLayer.OnHover(func(in bool) { a.npDragHover = in })
		a.npTopControls(nc)
	})
}

// npSplit is the quiet layout: the sleeve and its metadata on the left,
// the lyrics (or the queue, once shown) on the right. The cover column
// mirrors a record player's deck while the right pane is the working area.
func (a *App) npSplit(t *ui.Theme, nc npPageColors, cur player.Song, hasCur bool) {
	ui.Row().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Padding(npPadY, npPadX, 24, npPadX), style.Gap(npGap), style.Align(style.Stretch)).Children(func() {
		a.npLeft(t, nc, cur, hasCur)
		a.npRightPane(t, nc)
	})
}

// npRightPane holds the single right-hand surface. Lyrics are the default;
// the queue takes their place when the user opens it, and the two crossfade
// instead of swapping abruptly. Radio has no editable queue, so it always
// falls back to lyrics.
func (a *App) npRightPane(t *ui.Theme, nc npPageColors) {
	queue := a.npQueue && !a.PL.RadioActive()
	ui.Box().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Overflow(style.Clip)).Children(func() {
		if queue {
			// 歌词列表不在树上：悬停标记跟着清，否则「不模糊」会一直挂着。
			a.npLyricHover = false
			a.npQueuePane(t)
		} else {
			a.npLyricPane(t, nc)
		}
	})
}

// npLyricPane is the right-hand reading column: a small header naming the
// source, then the lyrics themselves. It fades back in when the queue closes.
func (a *App) npLyricPane(t *ui.Theme, nc npPageColors) {
	_ = t
	pane := ui.Column().Key("np-lyrics").Style(style.Grow(1), style.Basis(0), style.MinWidth(0),
		ui.LiveOpacity(a.npQueueFade),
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
		//
		// 歌词字号是建行时按 Style.LyricScale 算死的（lyricColumnLine），改字号
		// 只有重建这一块才生效。整页重建会把 ⋮ 菜单里按住的步进器换掉：它一按
		// 下就改值、按住还会连发，重建当场把连发打断（AGENTS.md「按压期间不
		// 重建」）。所以字号改动只让歌词这一块重建——局部 Dynamic 订阅缩放
		// 信号，浮层与步进器原样留着。面板内部用 Untrack 构建，免得列表滚动、
		// 窗口尺寸这类读取把整块拖进这次重建（同歌手页的标签面板）。
		ui.Dynamic(func() {
			if sig := a.lyricScaleSig; sig != nil {
				sig.Get()
			}
			// lyricFrame 是歌词自己的节拍：换行/间奏/跟随落定只重挂这块，
			// 浮层开着时也能继续更新，而根 Dynamic 不必重建。
			if sig := a.lyricFrame; sig != nil {
				sig.Get()
			}
			ui.Untrack(func() struct{} {
				// 跟随动画只读一次当前偏移并把下一帧排在自己的时钟上；
				// 不能让歌词 Dynamic 订阅 npScroll——布局写完 ScrollState
				// 会在帧尾再触发一次重建，新树没量过几何，之后点击/拖动
				// 全落空。
				a.advanceLyricFollow()
				a.lyricColumn(t, nc)
				return struct{}{}
			})
		})
	})
}

// npQueuePane is the queue in the lyric area: it slides in from the right
// edge when the user switches to it. Its header, list and rows are shared
// with the docked panel outside now-playing.
func (a *App) npQueuePane(t *ui.Theme) {
	s := a.queuePalette(t, true)
	pane := ui.Column().Key("np-queue").Style(style.Grow(1), style.Basis(0), style.Width(style.Fill), style.MinWidth(0),
		ui.LivePose(ui.AnimatedPose{X: a.npQueueSlide}), ui.LiveOpacity(a.npQueueAppear),
		ui.Animate(&ui.Transition{Colors: true, Opacity: true, Position: true, Size: true, Shadow: true, Pose: true, Animation: ui.Animation{Duration: 340 * time.Millisecond, Ease: easePanel}}))
	pane.Children(func() {
		// 播放页上用顶部标签切回歌词，头行不再重复一个「收起」。
		a.queueHead(s, nil)
		a.queueBody(s, true)
	})
}

// npTopControls keeps the pane tabs above the layout. Lyrics are the default
// surface; the 队列 tab slides the queue in from the right, and 歌词 fades the
// lyrics back in. The close control now lives on the player bar's far left
// (see barNPActions), beside the page's other actions.
func (a *App) npTopControls(nc npPageColors) {
	queue := a.npQueue && !a.PL.RadioActive()
	tabs := ui.Row().Style(style.Position(style.Absolute), style.Top(16), style.Left(npPadX), style.Gap(6), style.Align(style.Center), style.Padding(3, 3), style.Radius(999), style.Background(nc.tabBg))
	tabs.Children(func() {
		a.npTab(nc, "歌词", "显示歌词", !queue, func() {
			a.setNPQueue(false)
			a.queueJumpPending = false
		})
		if !a.PL.RadioActive() {
			a.npTab(nc, "队列", "显示播放队列", queue, func() {
				a.setNPQueue(true)
				a.queueJumpPending = true
				a.npMoreOpen.Set(false)
				a.npQInfoOpen.Set(false)
			})
		}
	})
}

// npTab is one pill of the top tab strip. Accessibility labels describe the
// action ("显示或隐藏歌词") while the visible text stays short.
func (a *App) npTab(nc npPageColors, text, label string, active bool, run func()) {
	b := ui.ButtonBase().Style(style.Padding(6, 13), style.Radius(999)).Label(label).Style(hoverFade, style.Hover(style.Background(nc.tabHover)))
	color := nc.tabInk
	if active {
		b.Style(style.Background(nc.tabActiveBg))
		color = nc.tabInkActive
	}
	b.Tooltip(label)
	b.Children(func() {
		ui.Text(text).Style(style.FontSize(fz(12.5)), style.FontWeight(650), style.TextColor(color))
	})
	b.OnClick(func() {
		run()
		a.invalidateNow()
	})
}

// npBackdrop 画正在播放页的背景：封面取色的渐变 + 轻度模糊的封面本身，
// 再加一层压暗/提亮遮罩。深色模式压暗，浅色模式铺一层浅色覆盖蒙版，让
// 模糊封面保留氛围色而页面整体回到浅色主题，墨色歌词因此仍然可读。
//
// 参考实现（mygo-cloudmusic）的底不是一张模糊封面，而是封面主色压深后的
// 渐变：颜色一致、边缘干净，白字永远压得住。这里没有取到色时退回原来的
// 模糊封面方案，所以冷启动也不会空成一块纯黑。
//
// 换曲时按封面地址重置淡入时钟：旧图的模糊底会消失、新图要等下载，中间空出
// 的那一拍就是主项目注释里说的「切歌闪一下」——淡入把它盖过去。这里只淡入
// 装饰层、不动内容层，所以哪怕动画没跑完，封面与歌词也始终是实心的。
func (a *App) npBackdrop(t *ui.Theme, nc npPageColors, covers, blurCovers []string) {
	c := ui.Current()
	top, foot, tinted := npBackdropColors(a, t)
	switch {
	case tinted:
		ui.Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), ui.GradientFill(ui.LinearGradient{From: top, To: foot, Angle: 180}))
	case t.Dark:
		ui.Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), ui.GradientFill(ui.LinearGradient{From: npBase, To: style.Hex("#05060b"), Angle: 180}))
	default:
		ui.Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), ui.GradientFill(ui.LinearGradient{From: top, To: foot, Angle: 180}))
	}

	coverKey := ""
	if len(blurCovers) > 0 {
		coverKey = blurCovers[0]
	}
	if blur := a.Covers.GetBestBlur(blurCovers, a.coverRedrawAsync(a.invalidateAsync)); blur != nil {
		to := nc.blur
		if a.npBlurKey != coverKey {
			a.npBlurKey = coverKey
			// 页面正在开合时模糊底跟着页面根节点一起淡入，不再单独跑一条
			// 全屏淡入链（那会和封面动画并行多推一轮重绘）。只有页面已经
			// 打开、换曲换底图时才用独立的 420ms 淡入盖住切图。
			if a.npK >= 1 {
				a.npBlurAt = c.Now()
			} else {
				a.npBlurAt = time.Time{}
			}
		}
		img := ui.Image(blur).Fit(ui.Cover).Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill))
		if a.npBlurAt.IsZero() {
			img.Style(ui.LiveOpacity(to))
		} else {
			// 模糊底的淡入同样是绘制期的：只有 LiveOpacity 读它，进度由
			// paintTick 推。
			if a.paintSig == nil {
				a.paintSig = ui.NewSignal(0)
			}
			sig := a.paintSig
			start := a.npBlurAt
			img.Style(ui.LiveOpacity(func() float32 {
				sig.Get()
				k, _ := motion{start: start, dur: 420 * time.Millisecond, ease: ui.EaseOut}.at(c.Now())
				return k * to
			}))
			a.paintArm(c)
		}
	}

	// 遮罩：深色模式压暗，浅色模式盖一层浅色蒙版（上浅下深，180°）。
	// 注意角度是 180 而不是 90——MyGo 与 CSS 同口径，90° 是「向右」，
	// 那样渐变会横过来。
	ui.Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), ui.GradientFill(ui.LinearGradient{From: nc.scrimTop, To: nc.scrimBottom, Angle: 180}))

	// 左缘再罩一层：左侧是封面与元信息，浅/深模式都靠它把文字从任意
	// 色相的模糊封面上拉出来。向右 60% 收干净。
	ui.Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), ui.GradientFill(ui.LinearGradient{From: nc.leftScrim, To: nc.leftScrim.Alpha(0), Angle: 90}))

	// 封面色的薄雾：让整页不只是灰白/黑，也不会盖掉模糊底。
	if tinted {
		ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Height(360), ui.GradientFill(ui.LinearGradient{From: top.Alpha(nc.mistAlpha), To: top.Alpha(0), Angle: 180}))
	}
}

// npBackdropColors derives the backdrop's two stops from the cover tint.
// Dark keeps the hue while pushing the value down so white text reads; light
// mixes the same hue toward the theme background so the light scrim does not
// turn into a flat grey, and dark ink stays legible.
func npBackdropColors(a *App, t *ui.Theme) (top, foot style.Color, ok bool) {
	accent, _, tinted := a.tint.get()
	if t.Dark {
		if !tinted {
			return style.Hex("#171a22"), style.Hex("#080a10"), false
		}
		deep := style.Hex("#07080d")
		return accent.Mix(deep, 0.74), accent.Mix(deep, 0.90), true
	}
	if !tinted {
		return t.Surface, t.SurfaceHover, false
	}
	return accent.Mix(t.Background, 0.80), accent.Mix(t.Background, 0.92), true
}

// npLeft is the left-hand deck: sleeve, metadata, then the quality pill,
// favourite and more button in one row. Everything is left-aligned with
// the sleeve. Playback is not repeated here: the player bar under the page
// already owns progress, transport and volume, and two sets of the same
// controls only compete for the eye (and for tests' labels).
func (a *App) npLeft(t *ui.Theme, nc npPageColors, cur player.Song, hasCur bool) {
	size := npCoverSize()
	ui.Column().Style(style.Width(npSideW), style.Gap(18), style.Align(style.Start), style.Justify(style.Center)).
		Children(func() {
			// 淡入放在父容器上：封面的 BoxShadow 不会被同一元素上的
			// LiveOpacity 一起压暗，直接放在 frame 上会让大阴影先露出来，
			// 交接时像多了一层错位的大圆角封面。
			coverWrap := ui.Box().Style(style.Width(size), style.Height(size), ui.LiveOpacity(a.npMorphReveal))
			coverWrap.Children(func() {
				a.npCover(nc, cur, hasCur, size)
			})

			title := "未在播放"
			sub := "选一首歌，让封面先亮起来"
			if hasCur {
				title = cur.DisplayName()
				sub = cur.Artists
				if cur.Album != "" {
					sub += " · " + cur.Album
				}
			}

			c := ui.Current()
			now := c.Now()
			key := ""
			if hasCur {
				key = songSwapKey(cur)
			}
			// 页面完全展开后才接换曲滑动：展开/收起时文字由 npMetaReveal
			// 统一从左侧带入，两套位移动画不能同时抢同一个元素。页面关着/
			// 正在开合时只同步当前曲目，重新打开不会补播。
			// npK 是普通字段（最近一帧的进度）。这里不能读 npLiveK()：
			// 建视图时读信号会把整棵视图订阅到开合进度上，动画期间每帧重建。
			if a.npOpen.Peek() && a.npK >= 1 {
				if a.npSwap.note(key, title, sub, now, a.PL.NavDirection()) {
					a.armSongSwap(c)
				}
			} else {
				a.npSwap.sync(key, title, sub)
			}

			meta := ui.Column().Style(style.Width(style.Fill), style.Overflow(style.Clip),
				ui.LiveOpacity(a.npMetaReveal), ui.LivePose(a.npMetaPose))
			meta.Children(func() {
				_, swap := a.npSwap.progress(now)
				showOld := swap && a.npSwap.prevTitle != ""
				if showOld {
					// 上一首的歌名/专辑从反方向退场：下一首时往左，上一首
					// 时往右。旧层绝对定位，不参与布局，新层仍是流式的。
					old := a.npMetaText(t, nc, "np-old", a.npSwap.prevTitle, a.npSwap.prevSub)
					old.Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0),
						ui.LiveOpacity(func() float32 {
							k, _ := a.swapProgress(&a.npSwap, ui.Current().Now())
							return 1 - k
						}),
						ui.LivePose(func() style.Transform {
							k, _ := a.swapProgress(&a.npSwap, ui.Current().Now())
							return style.Transform{X: -float32(a.npSwap.dir) * npSwapSlide * k}
						}))
				}
				curEl := a.npMetaText(t, nc, "np", title, sub)
				if showOld {
					// 新内容：上一首从左到右进入（X 从负到 0），下一首
					// 从右到左进入（X 从正到 0）。
					curEl.Style(
						ui.LiveOpacity(func() float32 {
							k, _ := a.swapProgress(&a.npSwap, ui.Current().Now())
							return k
						}),
						ui.LivePose(func() style.Transform {
							k, _ := a.swapProgress(&a.npSwap, ui.Current().Now())
							return style.Transform{X: float32(a.npSwap.dir) * npSwapSlide * (1 - k)}
						}))
				}
			})

			// 音质留在页面上；评论/喜欢/更多已经搬到播放条最左侧（见
			// barNPActions）。这一行必须常驻，音质浮窗的锚点跟它走。
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6)).Children(func() {
				a.qualityPillNP(nc)
			})
		})
}

// npMetaText 是左侧的一行歌名 + 一行「歌手 · 专辑」。换曲滑动时新旧两份
// 同时存在：旧的一份绝对定位盖在流式的新一份上，各自平移并交叉淡出。
//
// 两行都走 marqueeLine：放得下就静止，超长就在这一行内滚动，而不是截断
// 成「…」。key 区分新旧两层（见 marqueeLine）。
func (a *App) npMetaText(t *ui.Theme, nc npPageColors, key, title, sub string) ui.Element {
	col := ui.Column().Style(style.Width(style.Fill), style.Gap(4))
	col.Children(func() {
		a.marqueeLine(key+"-title", title, t, style.Of(style.FontSize(fz(26)), style.FontWeight(800), style.LetterSpacing(-0.4)), nc.ink)
		a.marqueeLine(key+"-sub", sub, t, style.Of(style.FontSize(fz(13))), nc.inkMuted)
	})
	return col
}

// npCoverShadow 返回封套在给定悬浮强度下的投影：lift 为 1 时是原来的
// 大软影，0 时没有投影（封套平贴页面），中间值用于收放过渡。
func npCoverShadow(lift float32, nc npPageColors) style.BoxShadow {
	lift = clampF32(lift)
	if lift <= 0 {
		return style.BoxShadow{}
	}
	return style.BoxShadow{X: 0, Y: 24 * lift, Blur: 70 * lift, Spread: 0, Color: nc.coverShadow.Alpha(lift)}
}

// npCoverLiftTo 在播放状态变化时改封套投影的目标：播放 → 悬浮，暂停 →
// 平贴。从当前强度起算，交给 paintTick 逐帧推进。
//
// 不能靠元素上的 ui.Transition：整页是每次重建的，节点换新后引擎不接前后
// 两份样式，投影会直接跳变。绘制期的写法与歌词模糊、封面擦入一致。
func (a *App) npCoverLiftTo(goal float32, c *ui.Context) {
	if goal == a.npLiftGoal {
		return
	}
	a.npLiftFrom = a.npCoverLiftValue(c.Now())
	a.npLiftGoal = goal
	a.npLiftAt = c.Now()
	if a.paintSig == nil {
		a.paintSig = ui.NewSignal(0)
	}
	a.paintArm(c)
}

// npCoverLiftValue 是当前投影强度：过渡中按时间插值，落定后就是目标值。
func (a *App) npCoverLiftValue(now time.Time) float32 {
	if a.npLiftAt.IsZero() {
		return a.npLiftGoal
	}
	k, _ := motion{start: a.npLiftAt, dur: npCoverLiftDur, ease: ui.EaseInOut}.at(now)
	return a.npLiftFrom + (a.npLiftGoal-a.npLiftFrom)*k
}

// npLiftTick 推进封套投影的收放，返回是否还在动。
func (a *App) npLiftTick(c *ui.Context) bool {
	if a.npLiftAt.IsZero() {
		return false
	}
	_, moving := motion{start: a.npLiftAt, dur: npCoverLiftDur, ease: ui.EaseInOut}.at(c.Now())
	if !moving {
		a.npLiftAt = time.Time{}
	}
	return moving
}

// npCover is the sleeve: a rounded square over the tinted backdrop. It floats
// on a shadow while the track plays and lies flat on the page while paused.
// A missing cover keeps the layout stable with a note.
//
// Changing songs wipes the incoming sleeve over the outgoing one with a
// diagonal gradient mask: 下一首从左下擦到右上，上一首从右上擦回左下。
// The old bitmap stays underneath until the new one has loaded and the
// wipe begins, so a slow CDN never flashes the background through.
func (a *App) npCover(nc npPageColors, cur player.Song, hasCur bool, size float32) {
	c := ui.Current()
	// 投影跟着播放状态走：播放中悬浮，暂停后平贴。页面刚打开时直接落位；
	// 之后播放状态再变才起一条绘制期的收放（重建不会把动画打断）。
	goal := float32(0)
	if a.PL.Playing() {
		goal = 1
	}
	if !a.npLiftReady {
		a.npLiftReady = true
		a.npLiftFrom, a.npLiftGoal = goal, goal
		a.npLiftAt = time.Time{}
	} else {
		a.npCoverLiftTo(goal, c)
	}
	var urls []string
	var art *ui.Bitmap
	if hasCur {
		urls = a.songCoverURLs(cur, npCoverSizes)
		art = a.Covers.GetBest(urls, a.coverRedrawAsync(a.invalidateAsync))
	}
	old, dir := a.npCoverTransition(cur, art, len(urls) > 0)
	if art == nil && old == nil {
		box := ui.Box().Style(style.Width(size), style.Height(size)).Style(style.Radius(18), style.Background(nc.coverBg), style.BorderWidth(1), style.BorderColor(nc.coverBorder), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Icon(Icons["note"]).Style(style.FontSize(fz(size*0.22)), style.TextColor(nc.coverInk), style.AlignSelf(style.Center))
		})
		bsz := box.Size()
		ui.Effect(func() {
			bsz.Get()
			if b := box.LayoutBounds(); b.H > 0 {
				a.npCoverRect = b
				a.npCoverTarget = b
			}
		})
		return
	}

	// 两张图必须叠在同一个圆角框里：阴影只画一次，蒙版只作用在新图上，
	// 旧图才不会被一起擦掉。
	//
	// 投影只属于「播放中」：暂停后封套平落在页面上，不再有悬浮感。强度由
	// npCoverLiftTo 起表，响应式样式订阅 paintSig 逐帧重算，按暂停/继续时
	// 投影是收放而不是硬切。
	frame := ui.Box().Style(style.Width(size), style.Height(size)).Style(style.Radius(18), style.Overflow(style.Clip),
		style.Shadow(func() style.BoxShadow {
			if sig := a.paintSig; sig != nil {
				sig.Get() // 订阅绘制期时钟：投影每帧收放
			}
			return npCoverShadow(a.npCoverLiftValue(c.Now()), nc)
		}))
	// 封面盒子同样在布局之后才有：Effect 首跑要读信号才会重跑，跟着封面
	// 自己的尺寸重跑，窗口缩放后歌词就能重新对齐到封面正中。
	fsz := frame.Size()
	ui.Effect(func() {
		fsz.Get()
		// LayoutBounds 不是 Bounds：后者带页面开合/换曲位移的变换，动画中间
		// 量到的坐标会和歌词行的 LayoutBounds 差一个位移（56px 偏移），跟随
		// 目标因此把当前句算偏。对齐几何统一用布局坐标。
		if b := frame.LayoutBounds(); b.H > 0 {
			a.npCoverRect = b
			a.npCoverTarget = b
		}
	})
	frame.Children(func() {
		if old != nil {
			ui.Image(old).Fit(ui.Cover).Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill))
		}
		if art != nil {
			img := ui.Image(art).Fit(ui.Cover).Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill))
			if dir != 0 {
				// 擦入是绘制期的：蒙版由 Effect 跟着 paintSig 每帧重设，
				// 视图不重建（整页重建每帧要新建 250 个节点）。
				if a.paintSig == nil {
					a.paintSig = ui.NewSignal(0)
				}
				sig := a.paintSig
				ui.Effect(func() {
					sig.Get()
					k, _ := motion{start: a.npCoverWipeAt, dur: npCoverWipeDur, ease: easePage}.at(c.Now())
					img.Mask(ui.Mask{Image: npCoverMask(k, dir)})
				})
				a.paintArm(c)
			}
		}
	})
}

// npCoverMask 是对角擦入的蒙版。dir 为 +1 时角度 45°（左下 → 右上），
// -1 时 225°（右上 → 左下）；k 是缓动后的进度。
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

// npCoverTransition 维护换曲封面的擦入状态。返回旧封面与方向：
// dir=0 表示本帧不播（首次出现、等新图、或已结束），此时旧图若存在就
// 继续铺满，等新图到了再起表。进度由 npWipeTick 推进（只重绘），不在
// 这里算。
func (a *App) npCoverTransition(cur player.Song, art *ui.Bitmap, hasURL bool) (*ui.Bitmap, int) {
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
		// 新曲根本没有封面，别把上一首的图一直挂在这里；npCoverShown 也要清，
		// 否则 A(有封面)→B(无封面)→C(有封面) 时新曲会把 A 的旧图当擦入底图。
		a.npCoverPrev = nil
		a.npCoverShown = nil
		a.npCoverWipeDir = 0
		a.npCoverWipeAt = time.Time{}
	}
	if a.npCoverWipeDir == 0 {
		return nil, 0
	}
	if art == nil {
		// 新图还在路上：旧图先铺满，等它到了再开始擦入。
		return a.npCoverPrev, 0
	}
	if a.npCoverWipeAt.IsZero() {
		a.npCoverWipeAt = c.Now()
	}
	return a.npCoverPrev, a.npCoverWipeDir
}

// npCoverIdle 在正在播放页收起时清掉换曲状态：期间切过的歌不该在下次
// 打开时补播一次蒙版动画。封套投影同理——收起期间播放状态可能已经变了，
// 下次打开直接落位。
func (a *App) npCoverIdle() {
	a.npCoverKey = ""
	a.npCoverPrev = nil
	a.npCoverShown = nil
	a.npCoverWipeDir = 0
	a.npCoverWipeAt = time.Time{}
	a.npLiftReady = false
	a.npLiftAt = time.Time{}
	a.npLiftFrom, a.npLiftGoal = 0, 0
}

// qualityPillNP 在深色背景上的音质胶囊。它是【只读】的音频流参数入口：
// 点开的是流信息浮窗（编码/采样率/采样精度/码率/声道 + 档位徽标），不是
// 音质切换菜单——切档在播放条胶囊上（qualityMenu），两者状态互相独立。
func (a *App) qualityPillNP(nc npPageColors) {
	pill := ui.ButtonBase().Style(style.Padding(3, 10), style.Radius(999), style.BorderWidth(1), style.BorderColor(nc.pillBorder), hoverFade, style.Hover(style.Background(nc.pillHover)))
	pill.Children(func() {
		ui.Text(a.qualityText()).Style(style.FontSize(fz(11)), style.FontWeight(600), style.TextColor(nc.pillInk))
	})
	pill.Tooltip("音质").Label("音质")
	pill.OnClick(func() {
		a.npQInfoOpen.Set(!a.npQInfoOpen.Get())
		// 同一锚区只开一个
		a.npMoreOpen.Set(false)
	})
	a.npQualityInfo(pill)
}

// lyricColumn 左侧歌词列（行级歌词 + 翻译 + 跟随滚动）。
func (a *App) lyricColumn(t *ui.Theme, nc npPageColors) {
	c := ui.Current()
	lines, state := a.PL.LyricLines()
	clock := a.lyricClockAt(a.PL.Position())
	cur := a.PL.LyricIndex(clock)
	interlude, hasInterlude := a.PL.LyricInterludeAt(clock)

	if state == "ok" {
		// 记下这一帧的歌词状态：心跳的 lyricLineMoved 靠它判断「当前句或
		// 间奏状态变了」。间奏没有换行（cur 仍是锚定行），所以必须单独记，
		// 否则圆点行的插入/摘除要等下一次别的重建才会发生。
		moved := cur != a.lastLyricLine
		a.lastLyricLine = cur
		a.lastInterludeOK, a.lastInterludeAnchor = hasInterlude, interlude.Anchor
		if moved && cur >= 0 {
			// 用户滚动后的静默期里只记当前句，不把列表拽回去。
			if !a.lyricFollowPaused(c.Now()) {
				a.followLyricLine(cur)
			}
		}
	}

	// 间奏点行的展开/收回收成动画：正常进入时从当前帧起把后续歌词平滑推下去，
	// 再淡入圆点；离开窗口就清掉状态，下一次进入重新计时。
	showDots := state == "ok" && len(lines) > 0 && hasInterlude && interludeDotsShow(interlude)
	if showDots {
		a.ensureInterludeShift(interlude, clock)
	} else {
		a.interludeShift = interludeShiftState{}
	}

	ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.Height(style.Fill), style.Gap(8)).Children(func() {
		switch state {
		case "loading":
			a.npLyricHover = false
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() { ui.Spinner() })
		case "none":
			a.npLyricHover = false
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Text("暂无歌词").Style(style.FontSize(fz(14)), style.TextColor(nc.inkMuted))
			})
		default:
			if len(lines) == 0 {
				a.npLyricHover = false
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Text("Quaver Astra").Style(style.FontSize(fz(15)), style.FontWeight(700), style.TextColor(nc.ink.Alpha(0.7)))
				})
				break
			}
			// 首尾 padding 负责留白；不再叠加 Absolute 渐变——渐变只要横跨
			// 内容层就会在右侧模糊底上切出硬边（用户反馈过这条异常分界）。
			// 列表自身负责裁切滚动内容，背景保持原本连续的模糊渐变。
			a.lyricList(len(lines), cur, func(i int) {
				// 前奏间奏点排在第一句之前；句间间奏点紧跟锚定的上一句，
				// 后续行据此下移，和 AMLL 把间奏点算进流式排版一致。
				if showDots && interlude.Anchor == -1 && i == 0 {
					a.lyricInterludeDots(nc, interlude)
				}
				a.lyricColumnLine(nc, lines[i], i)
				if showDots && interlude.Anchor == i {
					a.lyricInterludeDots(nc, interlude)
				}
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
	// 歌词是自动跟随滚动的，滚动条只是噪点，还会在指针经过右缘时冒出来抢走
	// 按压（系统开了 AlwaysShowScrollbars 时更是常驻）。隐藏滚动条与命中区，
	// 滚轮 / ScrollTo / 键盘仍可滚。
	el := ui.ScrollView().Style(style.Grow(1), style.Padding(topPad, 0, bottomPad, 0)).TrackScroll(a.npScroll).Scrollbars(false)
	// 指针停在歌词上只撤销模糊；自动跟随不中断，只有用户自己滚动才暂停。
	el.OnHover(func(in bool) { a.lyricHover(in) })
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
		// 每趟 build 都是新节点：布局前的 LayoutBounds 是 0，不能拿它覆盖
		// 上一帧量到的视口，否则紧随其后的行 Effect 会以为列表不存在。
		// 用 LayoutBounds 而不是 Bounds：页面开合/换曲时 Bounds 带位移变换，
		// 列表与歌词行（LayoutBounds）不在同一坐标系，跟随目标会偏。
		if b := el.LayoutBounds(); b.H > 0 {
			a.npListRect = b
			a.npList.viewport = b.H
		}
		// 键盘滚动/拖动滚动条不经过 OnScroll：布局把偏移写回之后，和建视图
		// 时的快照比一下，差了就是用户滚的。跟随自己写的偏移不计（npWrote）；
		// 滚动范围（MaxY，行高/换行/间奏点变化会引起）也变了则可能是布局
		// 钳位（含 followEnd 对齐末端），那是非用户输入，不能误判成暂停。
		if !a.npFollow.active && !a.npFollow.pending && !a.npWrote && a.npScrollSeenOK {
			y, maxY := a.npScroll.Y(), a.npScroll.MaxY()
			if d := y - a.npScrollSeen; (d > 0.5 || d < -0.5) && maxY == a.npScrollMaxSeen {
				a.pauseLyricFollow(c.Now())
			}
			a.npScrollSeen, a.npScrollMaxSeen = y, maxY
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
		// 淡入是绘制期的：视图里只有 LiveOpacity 读它，进度由 paintTick
		// 推（写 paintSig，不重建整页）。k 按 npSnapAt 现算，所以换曲/
		// 恢复的第一帧就是 0，不会闪一下旧值。
		if a.paintSig == nil {
			a.paintSig = ui.NewSignal(0)
		}
		sig := a.paintSig
		start := a.npSnapAt
		el.Style(ui.LiveOpacity(func() float32 {
			sig.Get()
			k, _ := motion{start: start, dur: 220 * time.Millisecond, ease: ui.EaseOut}.at(c.Now())
			return k
		}))
		a.paintArm(c)
	}
	return el
}

// paintArm 起一条只重绘的帧链（同时只跑一条）：npSnapTick / npBlurTick
// 任一还在动就继续跑。
func (a *App) paintArm(c *ui.Context) {
	if a.paintTicking {
		return
	}
	a.paintTicking = true
	c.After(npFrameDur, a.paintTick)
}

// paintTick 推进一帧绘制期动画：只写 paintSig（LiveOpacity 的绑定读它），
// 视图不重建。整页重建每帧要新建 250 个节点、量 260 多个盒子、重画 39 个
// 图层，正在播放页的淡入因此掉到 20 帧以下。
func (a *App) paintTick() {
	a.paintTicking = false
	c := ui.Current()
	moving := a.npSnapTick(c)
	if a.npBlurTick(c) {
		moving = true
	}
	if a.npWipeTick(c) {
		moving = true
	}
	if a.npLiftTick(c) {
		moving = true
	}
	if a.npTextTick(c) {
		moving = true
	}
	if a.songSwapTick(c) {
		moving = true
	}
	if a.splashFadeTick(c) {
		moving = true
	}
	if a.interludeShiftTick(c) {
		moving = true
	}
	if a.stickyTick(c) {
		moving = true
	}
	if !a.enterUntil.IsZero() {
		// 入场绑定读 paintSig；结束后再多推一帧，让进度落到 1。
		if c.Now().Before(a.enterUntil) {
			moving = true
		} else {
			moving = true
			a.enterUntil = time.Time{}
		}
	}
	if a.paintSig != nil {
		a.paintSig.Update(func(n int) int { return n + 1 })
	}
	if moving {
		a.paintArm(c)
	}
}

// npSnapTick 推进「恢复跟随的那一跳」的淡入，返回是否还在动。
func (a *App) npSnapTick(c *ui.Context) bool {
	if a.npSnapAt.IsZero() {
		return false
	}
	_, moving := motion{start: a.npSnapAt, dur: 220 * time.Millisecond, ease: ui.EaseOut}.at(c.Now())
	if !moving {
		a.npSnapAt = time.Time{}
	}
	return moving
}

// npBlurTick 推进模糊底图的淡入，返回是否还在动。
func (a *App) npBlurTick(c *ui.Context) bool {
	if a.npBlurAt.IsZero() {
		return false
	}
	_, moving := motion{start: a.npBlurAt, dur: 420 * time.Millisecond, ease: ui.EaseOut}.at(c.Now())
	if !moving {
		a.npBlurAt = time.Time{}
	}
	return moving
}

// npWipeTick 推进换曲封面的擦入，返回是否还在动。擦完后把旧图从树上摘
// 掉，重建一次（每帧重建的 640ms 就是这么省下来的）。
func (a *App) npWipeTick(c *ui.Context) bool {
	if a.npCoverWipeDir == 0 || a.npCoverWipeAt.IsZero() {
		return false
	}
	_, moving := motion{start: a.npCoverWipeAt, dur: npCoverWipeDur, ease: easePage}.at(c.Now())
	if moving {
		return true
	}
	a.npCoverPrev = nil
	a.npCoverWipeDir = 0
	a.npCoverWipeAt = time.Time{}
	// 滑动收尾时压后的那笔重建就是等这一次：擦入结束的重建把它一起做掉。
	if !a.npAnimating.Load() {
		a.npDirty.Store(false)
	}
	// 旧封面此时已被新图完全盖住，这笔重建只是把它从树上摘掉：浮层开着时
	// 压后到浮层关掉，不为它把菜单拆掉（见 invalidateAsyncOnView）。
	a.invalidateAsync()
	return false
}

// lyricLineBlur 是一行歌词的目标模糊量：当前句 0，其余句 npLyricBlur。
// 两种情况整片都不糊：指针悬停在歌词上（用户要读），或用户自行滚动后的
// 静默期（正在找那句）。注意悬停只撤销模糊，不暂停自动跟随——跟随是否
// 暂停只看滚动静默期（lyricFollowPaused）。真正的淡入淡出由调用方按帧插值。
func (a *App) lyricLineBlur(isCur bool, now time.Time) float32 {
	if isCur || a.npLyricHover || a.lyricFollowPaused(now) {
		return 0
	}
	return npLyricBlur
}

// lyricScale 是歌词字号的缩放倍数（Style.LyricScale 存的是百分数）。
//
// 读信号而不是配置：⋮ 菜单的步进器一按下就先写信号，配置在同一个处理器里
// 随后才落盘，而歌词列的重建是在这批写完之后才跑的——读信号保证重建拿到的
// 一定是新值。信号在 initSignals 里按配置建好，两边始终一致。
func (a *App) lyricScale() float32 {
	if a.lyricScaleSig != nil {
		return float32(a.lyricScaleSig.Peek())
	}
	if a.Conf == nil {
		return 1
	}
	return float32(a.Conf.Float("Style.LyricScale", 100) / 100)
}

// lyricColumnLine 是歌词列表的一行（与列表容器分开命名，便于单独维护行样式）。
func (a *App) lyricColumnLine(nc npPageColors, line player.LyricLine, index int) {
	c := ui.Current()
	cur := a.PL.LyricIndex(a.lyricClockAt(a.PL.Position()))
	isCur := index == cur
	scale := a.lyricScale()
	size := 18 * scale
	if isCur {
		size = 29 * scale
	}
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
	// 行间过渡：非当前句压暗并模糊（深色对齐主项目 .np-ly-line 的 opacity
	// .34 + blur(1.6px)；浅色下墨色本身对比更弱，留到 .46 保证可见度）。
	// 两个值都走 Animate 而不是硬切，「成为当前句 / 不再是当前句」这一跳
	// 因此是缓动的。
	target := nc.lyricRowOpacity
	if isCur {
		target = 1
	}
	row.Style(ui.LiveOpacity(target))
	// 当前句清晰，其余句子模糊（对齐主项目 .np-ly-line 的 blur(1.6px)）。
	// 用户滚动歌词后的 3s 静默期里整片都不模糊——那会儿用户正在找、在
	// 读，糊掉只会帮倒忙。模糊值本身走缓动，换句与进出静默期都是淡入淡出。
	bv := a.lyricLineBlur(isCur, c.Now())
	if debugBlurHook != nil {
		debugBlurHook(index, isCur, bv)
	}
	// 模糊量是响应式属性：订阅 npLyricHoverSig，指针进出歌词列时只有这些
	// 行重算样式，整棵视图不重建。重建会把指针下面的节点换掉，tooltip 与
	// 悬停底色跟着闪一次；歌词滚动时行不断从指针下经过，那一下闪会连成一片。
	row.Style(style.Blur(func() float32 {
		if sig := a.npLyricHoverSig; sig != nil {
			sig.Get() // 订阅：悬停变化时重新求值
		}
		return a.lyricLineBlur(isCur, c.Now())
	}))
	if !isCur {
		// The line shrinks a hair as it gives up the focus. The current line
		// springs back to full size, matching the reference's lyric motion.
		row.Style(style.Scale(0.985))
	} else {
		row.Style(style.Scale(1))
	}
	row.Children(func() {
		qrcLine, hasQRC := a.PL.QrcLineAt(index)
		switch {
		case hasQRC && qrcLine.HasRuby():
			// 日文 QRC 的振假名挂在词上：即使不是当前句也画在词上方，
			// 这是歌词正文的一部分，不受翻译/音译档位影响。
			a.karaokeRubyLine(qrcLine, isCur, size, npLyricWidth(), style.Start, func(fill float32) style.Color {
				if !isCur {
					return nc.lyric
				}
				return npKaraoke(nc, fill)
			}, false)
		case isCur && a.karaokeLineAt(nc, index, size):
			// 已经由逐字绘制接管。
		default:
			txt := ui.Text(line.Text).Style(style.Font(a.lyricFontFamily()), style.FontSize(fz(size)), style.TextColor(nc.lyric))
			// 主项目行级歌词给非当前句 500；原生只给 400 会在模糊底上
			// 过早失去笔画，当前句再升到 800，层级才和 AMLL 的前后景一致。
			txt.Style(style.FontWeight(500))
			if isCur {
				txt.Style(style.FontWeight(800))
			}
		}
		if aux := player.AuxText(line, a.PL.LyricAuxMode()); aux != "" {
			col := nc.aux
			if !isCur {
				col = nc.auxDim
			}
			// 翻译/音译共用这一行；长文本允许换行，列表会按实际行高重新居中。
			ui.Text(aux).Style(style.Font(a.lyricFontFamily()), style.FontSize(fz(size*0.6)), style.TextColor(col))
		}
	})
	if !isCur {
		row.Style(style.Hover(style.Background(nc.ink.Alpha(0.055))))
	}
	// 点击行跳转
	row.OnClick(func() {
		// 屏幕上的行是被延迟挪出来的一行，落点要回到真实播放位：行时间 + 延迟。
		// （正数延迟让歌词更晚出现，所以播放位置要到 line.Time + delay 才唱到该行。）
		at := line.Time
		if curSong, ok := a.PL.Current(); ok {
			at += float64(a.lyricDelayMs(curSong)) / 1000
		}
		if d := a.PL.Duration(); d > 0 {
			a.PL.SeekTo(at / d)
		}
	})
	// 播放中每 200ms 就有一次重绘请求：按住行的这段时间里不让视图
	// 重建，否则松开时按在一棵新树之外的旧行上，点击不会被触发。
	a.keepPress(row)
}

// npKaraoke 是逐字高亮在本页配色下的插值：未唱低对比、唱完用正文墨色。
func npKaraoke(nc npPageColors, fill float32) style.Color {
	switch {
	case fill >= 1:
		return nc.karaokeLit
	case fill <= 0:
		return nc.karaokeDim
	}
	return nc.karaokeDim.Mix(nc.karaokeLit, fill)
}

// karaokeLineAt 在「这一行有词级时间轴」时画逐字高亮，返回是否接管渲染。
// index 是行号，不能用「当前行」反查——列表在建别的行时也会调到这里。
func (a *App) karaokeLineAt(nc npPageColors, index int, size float32) bool {
	ql, ok := a.PL.QrcLineAt(index)
	if !ok || len(ql.Words) == 0 {
		return false
	}
	a.karaokeRubyLine(ql, true, size, npLyricWidth(), style.Start, func(fill float32) style.Color {
		return npKaraoke(nc, fill)
	}, false)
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

// queuePalette 取本帧的队列配色。glass 为真时用正在播放页的口径：深色模式
// 走深玻璃，浅色模式跟着页面换成主题墨色与浅色分隔线。
func (a *App) queuePalette(t *ui.Theme, glass bool) queuePalette {
	if glass {
		if !t.Dark {
			return queuePalette{
				title: t.Text, sub: t.TextMuted, hover: t.SurfaceHover,
				bg: t.Surface.Alpha(0.72), border: t.Border, tint: t.Accent.Alpha(0.12),
				accent: t.Accent, icon: t.Text,
				line: t.Border, divider: true,
			}
		}
		return queuePalette{
			title: npPopText, sub: npPopText2, hover: npPopHover,
			bg: npPopBg, border: npPopBorder, tint: t.Accent.Alpha(0.16),
			accent: t.Accent, icon: npPopDim,
			line: npPopLine, divider: true,
		}
	}
	return queuePalette{
		title: t.Text, sub: t.TextMuted, hover: t.SurfaceHover,
		bg: a.panelBg(t), border: t.Border, tint: a.rowTint(t),
		accent: t.Accent, icon: t.Text,
	}
}

// queueHeadH/queueRowH 是面板的固定行高：头行与单首歌的行。两处必须和
// queueHead/queueRow 里写的高度是同一个数。
const (
	queueHeadH = 44.0
	queueRowH  = 46.0
)

// queueDockW 是内容区右侧停靠队列栏的宽度。它在 mainRow 里作为占空间的
// flex 兄弟挂载，路由区 Grow 自动收缩，引擎网格跟着重排，无需应用手动减宽。
const queueDockW = 300

// queuePanel 是内容区右侧的停靠队列栏（正在播放页未打开时的形态）。
// 开关时从右缘外侧滑入/滑出：它是从内容区边上「抽出来」的一栏，位移要
// 和正在播放页右栏的队列一致，不能生硬地闪现。
//
// 它绝对定位在 mainRow 右侧，不参与排布；mainRow 另有一个宽度与它的
// queueSlide 严格互补的占位槽，内容区因此像窗口缩窄一样平滑让出/收回
// 300px，面板左缘始终贴着内容区右缘滑入滑出。
func (a *App) queuePanel() {
	c := ui.Current()
	s := a.queuePalette(c.Theme(), false)
	panel := ui.Column().Key("queue-dock").Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Right(0), style.Width(queueDockW), style.ZIndex(1),
		style.Background(s.bg), style.BorderColor(s.border), style.BorderWidth(1, 0, 0, 1),
		ui.LivePose(ui.AnimatedPose{X: a.queueSlide}), ui.LiveOpacity(a.queueFade),
		ui.Animate(&ui.Transition{Colors: true, Opacity: true, Position: true, Size: true, Shadow: true, Pose: true, Animation: ui.Animation{Duration: 340 * time.Millisecond, Ease: easePanel}}))
	panel.Children(func() {
		a.queueHead(s, func() {
			a.queueOpen.Set(false)
			a.Conf.Set("Window.QueueOpen", false)
		})
		a.queueBody(s, false)
	})
}

// queueHead 是面板头行：标题 + 清空 +（停靠栏才有的）收起。onClose 为 nil
// 时不画收起——正在播放页用顶部标签切回歌词。
func (a *App) queueHead(s queuePalette, onClose func()) {
	ui.Row().Style(style.Width(style.Fill), style.Height(queueHeadH), style.Padding(0, 12, 0, 12), style.Align(style.Center), style.Gap(8)).Children(func() {
		ui.Textf("播放列表 · %d 首", a.PL.QueueLen()).Style(style.FontSize(fz(13)), style.FontWeight(700), style.TextColor(s.title), style.SingleLine(true), style.Grow(1))
		a.queueIconBtn(s, "trash", "清空播放列表", func() { a.PL.ClearQueue() })
		if onClose != nil {
			a.queueIconBtn(s, "clear", "收起播放列表", onClose)
		}
	})
	if s.divider {
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(s.line))
	}
}

// queueIconBtn 是头行上的小图标按钮。纯图标要有 Label：读屏与测试都得知道
// 这个按钮干什么。
func (a *App) queueIconBtn(s queuePalette, icon, label string, run func()) {
	b := ui.ButtonBase().Style(style.Width(26), style.Height(26)).Style(style.Radius(13), style.Align(style.Center), style.Justify(style.Center)).Style(hoverFade, style.Hover(style.Background(s.hover)))
	b.Children(func() {
		ui.Icon(Icons[icon]).Style(style.FontSize(fz(14)), style.TextColor(s.icon), style.AlignSelf(style.Center))
	})
	b.Tooltip(label)
	b.Label(label)
	b.OnClick(func() {
		run()
	})
}

// queueBody 是队列列表本体，停靠栏与正在播放页右栏共用。它用虚拟化的
// ui.List：长队列（几百上千首）展开时只建视口里的十几行，不会为了打开
// 面板把整队行都造一遍。列表项只是队列下标，行内容在需要时才向播放器取。
//
// 行可以拖着换序：Reorder 把被拖动的下标交给播放器，由 MoveInQueue 移动
// 队列并让当前曲跟着走。不开启时整行只响应点击，队列顺序没法改。
func (a *App) queueBody(s queuePalette, inNP bool) {
	n := a.PL.QueueLen()
	a.queueList.rowH = queueRowH
	jump, jumpOK := a.queueJumpIndex(n)
	if jumpOK {
		// 首次打开（包括启动时配置里就记着展开）视口还没量过，不能拿
		// 0 去算居中偏移：那会得出 row*行高 + 半行，正在播放那首的最上边
		// 被削掉一半。先按当前形态的已知几何估一个视口，列表布局时用
		// ScrollState 的待滚动偏移定位；随后 Effect 量到真实高度再覆盖它。
		a.queueList.viewport = a.queueListHeight(inNP)
	}
	cur, _ := a.PL.Current()
	at := make([]int, n)
	for i := range at {
		at[i] = i
	}
	el := ui.List(at, func(i int) int { return i }, func(i int, _ ui.ListRow) {
		if row, ok := a.PL.QueueRow(i); ok {
			a.queueRow(s, row, i, cur.Mid)
		}
	})
	el.Style(style.Grow(1)).RowHeight(queueRowH)
	el.Reorder(func(rows []int, to int) {
		a.PL.MoveInQueue(rows, to)
	})
	el.TrackScroll(a.queueList.state())
	if jumpOK {
		a.queueList.ScrollTo(jump, style.Center)
	}
	ui.Effect(func() {
		el.Size().Get()
		if b := el.Bounds(); b.H > 0 && b.H != a.queueList.viewport {
			a.queueList.viewport = b.H
			// The visible range, which the jump and the tests read, is
			// measured after layout: 排到 Effect 外再重建（在 Effect 里直接
			// 写 frame 信号会自唤醒/违反 owned-write 约定）。
			ui.Current().After(0, a.invalidate)
		}
	})
}

// queueListHeight 估算当前形态下队列列表的视口高度。只在打开队列、列表
// 还没布局过时用来算首帧的居中偏移；实际高度随后由 Effect 量到并写回。
// 停靠栏与正在播放页右栏的容器高度不同，不能共用上一次的测量值。
func (a *App) queueListHeight(inNP bool) float32 {
	h := ui.Current().Size().Get().Height
	if inNP {
		// 播放条上方的内容区，扣掉正在播放页上下内边距、头行与分隔线。
		return max(h-barH-npPadY-24-queueHeadH-1, 1)
	}
	// 停靠栏填满主行：扣掉顶栏、播放条、头行与上边框。
	return max(h-barH-topBarH-queueHeadH-1, 1)
}

// queueJumpIndex 找刚打开队列时要定位的当前曲目下标。只在刚打开时发一次
// 请求：展开后用户自己滚动的位置不能被后续重绘拽回去。找不到/当前曲不在
// 队列里时也消费掉请求，避免每帧重新扫一遍长队列。
func (a *App) queueJumpIndex(n int) (int, bool) {
	if !a.queueJumpPending || n == 0 {
		return 0, false
	}
	cur, ok := a.PL.Current()
	if !ok || cur.Mid == "" {
		return 0, false
	}
	for i := 0; i < n; i++ {
		if row, ok := a.PL.QueueRow(i); ok && row.Mid == cur.Mid {
			a.queueJumpPending = false
			return i, true
		}
	}
	a.queueJumpPending = false
	return 0, false
}

func (a *App) queueRow(s queuePalette, r player.QueueRowView, i int, curMid string) {
	isCur := r.Mid == curMid
	row := ui.Row().Style(style.Width(style.Fill), style.Height(queueRowH), style.Padding(0, 10, 0, 10), style.Gap(10), style.Align(style.Center), style.Radius(8), hoverFade, style.Hover(style.Background(s.hover))).Group().
		Label(r.DisplayName())
	row.Children(func() {
		ui.Box().Style(style.Width(22), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			if isCur && a.PL.Playing() {
				ui.Icon(Icons["note"]).Style(style.FontSize(fz(13)), style.TextColor(s.accent), style.AlignSelf(style.Center))
			} else {
				ui.Textf("%d", i+1).Style(style.FontSize(fz(11)), style.TextColor(s.sub), style.AlignSelf(style.Center))
			}
		})
		ui.Box().Style(style.Width(34), style.Height(34), style.Radius(5), style.Overflow(style.Clip), style.Background(s.hover)).Children(func() {
			if url := a.queueRowCoverURL(r, 300); url != "" {
				a.coverImage(url)
			}
		})
		ui.Column().Style(style.Grow(1), style.Gap(0)).Children(func() {
			ui.Text(r.DisplayName()).Style(style.FontSize(fz(12.5)), style.TextColor(s.title), style.SingleLine(true), style.Ellipsis("…"))
			ui.Text(r.Artists).Style(style.FontSize(fz(11)), style.TextColor(s.sub), style.SingleLine(true), style.Ellipsis("…"))
		})
		del := ui.ButtonBase().Style(style.Width(24), style.Height(24)).Style(style.Radius(12), style.Align(style.Center), style.Justify(style.Center)).Style(hoverFade, style.Opacity(0), style.GroupHover(style.Opacity(1)))
		del.Children(func() {
			ui.Icon(Icons["clear"]).Style(style.FontSize(fz(12)), style.TextColor(s.icon), style.AlignSelf(style.Center))
		})
		del.Tooltip("从播放列表移除")
		del.OnClick(func() {
			a.PL.RemoveAt(i)
		})
	})
	if isCur {
		row.Style(style.Background(s.tint))
	}
	row.OnClick(func() {
		a.PL.Jump(i)
	})
	row.ContextMenu(func(m *ui.Menu) {
		a.queueRowMenu(m, i)
	})
	a.keepPress(row)
}

// queueRowMenu 是播放队列行的右键菜单：内容与播放条歌曲信息区一致
// （跳转歌手/专辑/同名搜索、打开评论、添加到歌单），末尾多一项把这首
// 从队列里删掉。停靠栏与正在播放页右栏共用 queueRow，两处都有。
func (a *App) queueRowMenu(m *ui.Menu, i int) {
	song, ok := a.PL.QueueSong(i)
	if !ok {
		return
	}
	a.trackMenuItems(m, song)
	m.Separator()
	m.Item("从播放队列删除").OnClick(func() {
		a.PL.RemoveAt(i)
	})
}
