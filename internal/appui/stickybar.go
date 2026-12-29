package appui

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 吸顶形变层的几何口径：六个页面（歌单详情、歌手、每日 30 首、我喜欢、
// 播放历史、音乐网盘）的页头都是 ScrollView 内边距 20/24 + 168 封面 +
// 20 间距 + 标题列，所以大封面/大标题的起始位置可以直接用这套常量，
// 不必依赖 MyGo 的 Position Sticky（Sticky 受父内容盒约束，滚动到深处
// 容易失效；改成滚动容器外面的固定覆盖层，位置永远钉在页面顶部）。
const (
	stickyBarHeight    = 56
	stickyCoverSize    = 168
	stickySmallCover   = 36
	stickyBarPadX      = 24
	stickyTitleBig     = 26
	stickyTitleSmall   = 15
	stickyCoverBaseX   = 24
	stickyCoverBaseY   = 20
	stickyCoverSmallY  = (stickyBarHeight - stickySmallCover) / 2
	stickyTitleBaseX   = stickyCoverBaseX + stickyCoverSize + 20
	stickyTitleBaseY   = 20
	stickyTitleTargetX = stickyBarPadX + stickySmallCover + 12
)

// 跟随参数：用户反馈旧弹簧「形变慢半拍、不跟手」——临界阻尼弹簧对匀速
// 滚动存在 2v/ω 的稳态滞后，ω=14 时快速滚动几乎落后整个行程。现在改为
// 一阶指数跟随（τ=25ms）并给滞后加一个很小的上限：几何始终紧贴滚动目标
// （最多落后 2%，约 2.6px），滚动停下后剩下的这点误差再按指数收尾，约
// 0.1s 内落定、不过冲；既跟手又保留一点极轻的惯性感。
const (
	stickyFollowTau    = 25 * time.Millisecond
	stickyFollowMaxLag = 0.02
	stickyFollowSnap   = 0.0005
	stickyFollowMaxDT  = 80 * time.Millisecond
)

// stickyMorph 是单个页面的吸顶形变状态，跨视图重建保留。
//
// p 是平滑后的展开进度（0 收起 / 1 完全吸顶），target 由滚动偏移与页头
// 底边算出；两者只由绘制期信号驱动绑定，滚动与形变期间不重建整页。
type stickyMorph struct {
	headBottom float32 // 页头底边在滚动内容里的 y 偏移（含顶部内边距）
	headReady  bool
	target     float32
	p          float32
	at         time.Time
	started    bool
	// live 是 p 的响应式镜像：LivePose/LiveOpacity/PassThrough 的小绑定
	// 读它，每帧写入只触发这些绑定的重算，不重建整页。
	live *ui.Signal[float32]
	// dockY 是列表内搜索/排序控件占位（页头底边）在滚动内容里的 y。
	// 与 headBottom 同源，但必须走信号：控件的 LivePose 绑定只在信号
	// 变化时重算，测量落地时若 p 没变，普通字段不会唤醒它。
	dockY *ui.Signal[float32]
	// viewW 是页面内容区宽度（滚动视口宽 = 覆盖层宽）：控件右对齐要按
	// 页面宽而不是窗口宽算，停靠队列打开时窗口宽会多出队列那一栏。
	viewW *ui.Signal[float32]
}

// stickyProgressTarget 把滚动偏移映射成展开目标：从顶部滚到「页头底边
// 减去吸顶条高度」这一段时由 0 连续到 1，之后保持 1。
func stickyProgressTarget(y, headBottom float32) float32 {
	span := headBottom - stickyBarHeight
	if span <= 0 {
		return 0
	}
	p := y / span
	if p <= 0 {
		return 0
	}
	if p >= 1 {
		return 1
	}
	return p
}

func (m *stickyMorph) liveSignal() *ui.Signal[float32] {
	if m.live == nil {
		m.live = ui.NewSignal(m.p)
	}
	return m.live
}

func (m *stickyMorph) syncLive() {
	if m.live != nil && m.live.Peek() != m.p {
		m.live.Set(m.p)
	}
}

// dockSignal 返回占位 y 的信号，懒建（首值取当前 headBottom）。
func (m *stickyMorph) dockSignal() *ui.Signal[float32] {
	if m.dockY == nil {
		// 测量 Effect 里写它（与 live 同一口径：这是布局测量的响应式镜像，
		// 不是视图体的业务写入）。
		m.dockY = ui.NewSignal(m.headBottom).OwnedWrite()
	}
	return m.dockY
}

// setDock 在页头测量落地后同步占位 y，唤醒控件的 LivePose 绑定。
// 与 syncLive 同一口径：值没变不写，避免无谓的重算。
func (m *stickyMorph) setDock(y float32) {
	if m.dockY != nil && m.dockY.Peek() == y {
		return
	}
	m.dockSignal().Set(y)
}

// widthSignal 返回页面内容区宽度的信号，懒建。
func (m *stickyMorph) widthSignal() *ui.Signal[float32] {
	if m.viewW == nil {
		m.viewW = ui.NewSignal(float32(0)).OwnedWrite()
	}
	return m.viewW
}

// setViewW 在布局测量后同步页面内容区宽度，唤醒控件的 LivePose 绑定。
func (m *stickyMorph) setViewW(w float32) {
	if m.viewW != nil && m.viewW.Peek() == w {
		return
	}
	m.widthSignal().Set(w)
}

// follow 把 p 追向 target 并报告是否还需要继续推进动画帧。
//
// 计算用解析的一阶指数衰减（对任意 dt 稳定）：先按经过的时间衰减旧误差，
// 再把误差夹在 ±stickyFollowMaxLag 内——所以匀速滚动时滞后不会超过 2%，
// 停下后剩余的这点误差再平滑收尾。首次建立直接落到目标，恢复深滚动时不
// 从顶部闪一下；整个过程不会过冲。
func (m *stickyMorph) follow(target float32, now time.Time) bool {
	if target < 0 {
		target = 0
	} else if target > 1 {
		target = 1
	}
	if !m.started {
		m.started = true
		m.target, m.p, m.at = target, target, now
		m.syncLive()
		return false
	}
	dt := now.Sub(m.at)
	if dt < 0 {
		dt = 0
	}
	if dt > stickyFollowMaxDT {
		dt = stickyFollowMaxDT
	}
	m.target = target
	m.at = now
	if dt > 0 {
		decay := math.Exp(-float64(dt) / float64(stickyFollowTau))
		m.p = target + float32(float64(m.p-target)*decay)
	}
	if m.p < target-stickyFollowMaxLag {
		m.p = target - stickyFollowMaxLag
	} else if m.p > target+stickyFollowMaxLag {
		m.p = target + stickyFollowMaxLag
	}
	if math.Abs(float64(m.p-target)) < stickyFollowSnap {
		m.p = target
	}
	m.syncLive()
	// 是否还要继续推进帧链只看误差是否归零：这一拍已经落定时不再多排一帧，
	// 避免落定后 paintTicking 还挂着一次空转。
	return m.p != m.target
}

// stickyTitleHeight 是标题单行文本盒的高度（与 ui.Text 默认行盒同口径）。
func stickyTitleHeight(size float32) float32 {
	m := ui.Font{Size: fz(size), Weight: 800}.Metrics()
	if h := m.Ascent + m.Descent; h > 0 {
		return h
	}
	return fz(size) * 1.35
}

// stickyCoverSlot 是滚动页头里替大封面占位的空盒：真正的封面画在固定
// 覆盖层里，随进度连续缩放移位，所以这里只保留布局占位，不重复画一个
// 元素造成硬切/重影。
func stickyCoverSlot() ui.Element {
	return ui.Box().Style(style.Width(stickyCoverSize), style.Height(stickyCoverSize), style.NoShrink(true))
}

// stickyDockGap 在页头与列表之间放空盒：有列表内搜索控件的页面放与
// 控件行同高的占位（控件画在吸顶覆盖层里随 p 插值），没有的页面沿用
// 原来的 16 高空盒。
func stickyDockGap(dock bool) ui.Element {
	if dock {
		return ui.Box().Style(style.Width(style.Fill), style.Height(songDockHeight))
	}
	return ui.Box().Style(style.Width(style.Fill), style.Height(16))
}

// stickyTitleSlot 是页头里替大标题占位的空盒，高度与真实标题行盒一致。
func stickyTitleSlot() ui.Element {
	return ui.Box().Style(style.Width(style.Fill), style.Height(stickyTitleHeight(stickyTitleBig)))
}

// stickyLive 返回当前平滑进度 p，并订阅它的响应式镜像：LivePose/
// LiveOpacity/PassThrough 的小绑定只跟着这个值重算，不触发样式重排，
// 也不重建整页。
func (a *App) stickyLive(m *stickyMorph) float32 {
	if m == nil {
		return 0
	}
	return m.liveSignal().Get()
}

// stickyFade 给页头 meta/操作区挂上随 p 淡出的绘制期透明度。它们还在
// 滚动内容里随页面往上走，而标题留在原位开始形变；淡出要早于它们越过
// 标题的位置（p≈0.33 前归零），否则会短暂出现「meta 跑到大标题上面」。
func (a *App) stickyFade(m *stickyMorph) style.Attr {
	return ui.LiveOpacity(func() float32 {
		k := 1 - a.stickyLive(m)*3.2
		if k < 0 {
			return 0
		}
		if k > 1 {
			return 1
		}
		return k
	})
}

// stickyCoverPose 把大封面从起始位置连续缩小、上移到吸顶条左侧；缩放
// 原点固定在左上角，位置与尺寸都由同一个 p 驱动，反向滚动平滑还原。
func (a *App) stickyCoverPose(m *stickyMorph) style.Attr {
	return ui.LivePose(func() style.Transform {
		p := a.stickyLive(m)
		scale := float32(stickySmallCover) / float32(stickyCoverSize)
		return style.Transform{
			Y:       (stickyCoverSmallY - stickyCoverBaseY) * p,
			Scale:   1 + (scale-1)*p,
			OriginX: style.Frac(0),
			OriginY: style.Frac(0),
		}
	})
}

// stickyTitlePose 把大标题从页头位置/字号连续过渡到吸顶条里的小标题。
func (a *App) stickyTitlePose(m *stickyMorph) style.Attr {
	smallH := stickyTitleHeight(stickyTitleSmall)
	scale := float32(stickyTitleSmall) / float32(stickyTitleBig)
	targetY := (stickyBarHeight - smallH) / 2
	dy := targetY - stickyTitleBaseY
	dx := float32(stickyTitleTargetX - stickyTitleBaseX)
	return ui.LivePose(func() style.Transform {
		p := a.stickyLive(m)
		return style.Transform{
			X:       dx * p,
			Y:       dy * p,
			Scale:   1 + (scale-1)*p,
			OriginX: style.Frac(0),
			OriginY: style.Frac(0),
		}
	})
}

// 列表内搜索/排序控件的几何：控件画在吸顶形变层里，滚动内容里只留
// 同高空盒（stickyDockGap）。p=0 时控件右缘与列表内容右缘对齐（窗口
// 右侧 24），p=1 时收进吸顶条右侧、右缘再让出滚动条滑位；两态之间
// 由 stickyDockPose 按 p 连续插值。
const (
	songDockHeight     = 36 // 控件行与占位盒同高
	songDockCtrlHeight = 30 // 输入框与排序按钮高
	songDockInputW     = 200
	songDockBtnW       = 52
	songDockSegGap     = 4
	songDockGap        = 10
	songDockSegW       = songDockBtnW*3 + songDockSegGap*2
	songDockW          = songDockInputW + songDockGap + songDockSegW
	songDockBarInset   = 14 // p=1 时右缘让给滚动条滑位的宽度
	// 控件行最左到小标题起点：窄窗上控件被夹到这条线右侧，不盖
	// x 24..60 的小封面。
	songDockLeftMin = stickyTitleTargetX
)

// stickyDockPose 把列表内搜索/排序控件从列表右上角的占位处连续移到
// 吸顶条内右侧。终点位置只由 p 决定；起点 y 依赖页头测量（占位在内容
// 里的位置），所以绑定同时读 p 与 dockY 两个信号：测量落地、p 没变时
// 也能重算。
//
// 控件元素的布局原点是覆盖层左上角（Left/Top 均为 0），宽度始终
// songDockW、不缩放：x/y 由 transform 平移到目标，缩放恒 1。
func (a *App) stickyDockPose(m *stickyMorph) style.Attr {
	return a.stickyDockPoseW(m, songDockW)
}

// stickyDockPoseW 与 stickyDockPose 同一套插值口径，只是把槽位宽度参数化，
// 供宽度不是 songDockW 的 dock 控件（如榜单期次下拉）复用：起终点都按各自
// 宽度右对齐到列表右缘/吸顶条右缘（让出滚动条滑位），并夹在 songDockLeftMin 右侧。
func (a *App) stickyDockPoseW(m *stickyMorph, w float32) style.Attr {
	if w <= 0 {
		w = songDockW
	}
	return ui.LivePose(func() style.Transform {
		p := a.stickyLive(m)
		dock := m.dockSignal().Get()
		viewW := m.widthSignal().Get()
		startX := viewW - stickyBarPadX - w
		if startX < songDockLeftMin {
			startX = songDockLeftMin
		}
		endX := viewW - stickyBarPadX - w - songDockBarInset
		if endX < songDockLeftMin {
			endX = songDockLeftMin
		}
		// p=0 时控件落在页头下方 36 高的占位盒里（垂直居中），p=1 时在
		// 56 高的吸顶条里垂直居中。覆盖层原点在页面根顶部，占位在滚动
		// 内容里的 y 就是 headBottom（见 measureStickyHead）。
		startY := dock + float32(songDockHeight-songDockCtrlHeight)/2
		endY := float32(stickyBarHeight-songDockCtrlHeight) / 2
		return style.Transform{
			X: startX + (endX-startX)*p,
			Y: startY + (endY-startY)*p,
		}
	})
}

// stickyDockLayer 把列表内搜索/排序控件画进吸顶形变层（宿主逻辑见 stickyDockHost）。
func (a *App) stickyDockLayer(m *stickyMorph, sc *ui.ScrollState, view *songViewFilter) {
	// 记下当前页的搜索/排序状态：整页重建的守卫要问输入框是否正在组字
	// （见 app.go 的 blockComposing）。只搜索/排序宿主登记它，其它 dock（如榜单
	// 期次下拉）不写 a.songView，免得空 filter 干扰组字守卫。
	a.songView.Store(view)
	a.stickyDockHost(m, sc, "列表内搜索排序", func() { a.songViewControls(view) })
}

// stickyDockHost 是吸顶 dock 的通用宿主：由 stickyDockPoseW 驱动位置，p>0 时
// 自带一条随 p 淡入的条内底色盖住标题溢出；控件只吞自己矩形内指针、不挡列表行
// 与右下浮钮；滚轮转发给外层滚动状态。width 缺省/非正时取 songDockW；控件由
// controls 填充，宽度跟随宿主槽位（s.Width(s.Fill)）即自然右对齐在槽内。
func (a *App) stickyDockHost(m *stickyMorph, sc *ui.ScrollState, label string, controls func(), width ...float32) {
	w := float32(songDockW)
	if len(width) > 0 && width[0] > 0 {
		w = width[0]
	}
	c := ui.Current()
	t := ui.Untrack(func() *ui.Theme { return c.Theme() })
	dock := ui.Box().Style(
		style.Position(style.Absolute), style.Left(0), style.Top(0),
		style.Width(w), style.Height(songDockCtrlHeight),
	)
	dock.Label(label)
	dock.Style(a.stickyDockPoseW(m, w))
	dock.OnScroll(func(ev ui.ScrollEvent) bool {
		if sc == nil || ev.DY == 0 {
			return false
		}
		sc.ScrollTo(0, sc.Y()+ev.DY)
		return true
	})
	dock.Children(func() {
		// 条内底色单独一层，随 p 淡入盖住标题溢出到控件区域的部分；
		// 透明度只挂在底色上，控件本体任何时候都保持不透明（顶部状态
		// 下控件必须看得见）。底色不接输入。
		bg := ui.Box().Style(
			style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
			style.Background(t.Background),
		).IgnoreInput(true)
		bg.Style(ui.LiveOpacity(func() float32 {
			p := a.stickyLive(m)
			if p <= 0.01 {
				return 0
			}
			return p
		}))
		controls()
	})
}

// songViewControls 是搜索输入框 + 三档排序 segmented 的控件本体：
// 搜索词与排序档放在页面持久的信号上，点排序在事件处理器里写信号；
// 打字只由搜索词信号唤醒列表子树，控件节点本身不重建。
func (a *App) songViewControls(view *songViewFilter) {
	t := ui.Untrack(func() *ui.Theme { return ui.Current().Theme() })
	ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(songDockGap), style.Align(style.Center)).Children(func() {
		in := ui.TextInput(view.querySig())
		in.Placeholder("搜索歌单内歌曲")
		in.Label("搜索歌单内歌曲")
		in.Style(style.Width(songDockInputW), style.Height(songDockCtrlHeight))
		a.songInput.Store(in)
		// 输入法组字结束（提交或取消）时，把组字期间压后的整页重建立刻
		// 补上，不必等重试定时器。
		ui.Watch(func() bool { return in.Composing() }, func(composing, _ bool) {
			if !composing {
				a.flushComposingPending()
			}
		})

		opts := []struct {
			order songViewOrder
			label string
		}{{songOrderDefault, "默认"}, {songOrderName, "名字"}, {songOrderArtist, "歌手"}}
		// 排序档与方向只在局部 Dynamic 里读：点排序档（或再点一次切方向）
		// 只重建这组按钮与列表子树，不触发根 Dynamic 重建整页，输入框节点
		// 在打字与点排序期间都保持不变。
		ui.Dynamic(func() {
			cur := songViewOrder(view.orderSig().Get())
			desc := view.descSig().Get()
			seg := ui.Row().Style(style.Height(songDockCtrlHeight), style.NoShrink(true), style.Radius(8), style.BorderWidth(1), style.BorderColor(t.Border), style.Overflow(style.Clip))
			seg.Label("排序")
			seg.Children(func() {
				for i, o := range opts {
					i, active := i, o.order == cur
					if i > 0 {
						ui.Box().Style(style.Width(1), style.Height(style.Fill), style.Background(t.Border))
					}
					btn := ui.ButtonBase().Style(style.Width(songDockBtnW), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center))
					btn.Label("排序：" + o.label)
					// 选中的名字/歌手档在文字旁显示方向箭头（↑ 正序 / ↓ 倒序）；
					// 未选中或默认档不显示方向。
					showDir := active && o.order != songOrderDefault
					if o.order != songOrderDefault {
						if active {
							btn.Tooltip("按" + o.label + "排序（再点一次切换正序/倒序）")
						} else {
							btn.Tooltip("按" + o.label + "排序")
						}
					} else {
						btn.Tooltip("按默认顺序排序（加入顺序）")
					}
					btn.Children(func() {
						col := t.TextMuted
						if active {
							col = t.AccentText
						}
						if showDir {
							ui.Row().Style(style.Align(style.Center), style.Justify(style.Center), style.Gap(2)).Children(func() {
								ui.Text(o.label).Style(style.FontSize(fz(12)), style.FontWeight(700), style.TextColor(col))
								arrow, arrowLabel := "sortUp", "排序方向：正序"
								if desc {
									arrow, arrowLabel = "sortDown", "排序方向：倒序"
								}
								ui.Icon(Icons[arrow]).Style(style.FontSize(fz(11)), style.TextColor(col), style.AlignSelf(style.Center)).Label(arrowLabel)
							})
							return
						}
						ui.Text(o.label).Style(style.FontSize(fz(12)), style.FontWeight(700), style.TextColor(col))
					})
					if active {
						btn.Style(style.Background(t.Accent))
					} else {
						btn.Style(style.Background(t.Surface))
					}
					btn.OnClick(func() {
						if cur == o.order {
							if o.order == songOrderDefault {
								return
							}
							// 再点当前选中的名字/歌手档：在正序与倒序之间切换。
							w := view.descSig()
							w.Set(!w.Get())
							return
						}
						view.orderSig().Set(int(o.order))
					})
				}
			})
		})
	})
}

// stickyMorphLayer 是盖在滚动容器上方的固定覆盖层（不随内容滚动）：
//
//   - 顶部 56 高的背景条随 p 淡入；
//   - 大封面/大标题从页头原位连续缩小、移位到吸顶条；
//   - 展开时只让 56 高条区吞掉点击（右侧留出滚动条滑块），其余区域与
//     收起态都穿透，不抢列表行、浮钮和页头按钮的点击。
//
// 滚动目标由 Effect 订阅滚动偏移（以及 measureStickyHead 的尺寸变化）后
// 写入普通字段并启动 paintTick 帧链；绘制期绑定只读 paintSig，整页重建
// 次数为 0。
// stickyAvatarOpts 让个别页面（目前只有歌手页）把覆盖层头像变成可悬停的圆组并画蒙版。
// 零值保持原行为：头像 IgnoreInput 纯绘制，完全不影响其余五个吸顶页。
type stickyAvatarOpts struct {
	interactive bool
	// onHover 回传头像圆组的悬停进出，调用方只写普通字段给弧 HitTest 门控用。
	onHover func(in bool)
}

func (a *App) stickyMorphLayer(m *stickyMorph, sc *ui.ScrollState, title string, cover func() ui.Element, coverLabel string, avatarOpt stickyAvatarOpts, dock ...func()) ui.Element {
	c := ui.Current()
	t := ui.Untrack(func() *ui.Theme { return c.Theme() })
	m.liveSignal()
	a.stickyActive = m

	ui.Effect(func() {
		if sc == nil {
			return
		}
		ec := ui.Current()
		y := sc.Y()
		if !m.headReady {
			// 首帧布局后 measureStickyHead 才会量到页头底边并直接落到目标；
			// 这里先订阅滚动信号但不启动动画，避免深滚动恢复时从顶部闪一下。
			return
		}
		target := stickyProgressTarget(y, m.headBottom)
		if m.follow(target, ec.Now()) {
			a.paintArm(ec)
		}
	})

	// 覆盖层本身不能整层 IgnoreInput：展开后 56 高的条区必须吞掉点击，
	// 否则点在不透明条上会穿透到下面被遮住的列表行。改为：
	//   - 条背景盒单独承担命中拦截：p<=0.01 时 IgnoreInput 穿透，p>0.01
	//     时带一个空的 OnPointer 吞掉按下/双击；右侧留出滚动条宽度不拦，
	//     滚动条仍可拖；
	//   - 条上滚轮转发给外层 ScrollState，鼠标停在条上也能继续滚页面；
	//   - 封面/标题只负责画：除歌手页开启 avatarOpt.interactive（圆悬停组 + 细弧 + 滚轮
	//     转发给 sc）外，其余页面始终 IgnoreInput，不挡任何区域；
	//   - 覆盖层其余部分没有可命中节点，指针照常落到列表/浮钮。
	layer := ui.Box().Style(
		style.Position(style.Absolute),
		style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		style.ZIndex(5),
	).PassThrough(true)
	layer.Children(func() {
		// 背景条：p=0 时完全透明；label 留在背景条上供测试与读屏定位。
		bg := ui.Box().Style(
			style.Position(style.Absolute),
			style.Top(0), style.Left(0), style.Right(0), style.Height(stickyBarHeight),
			style.Background(t.Background),
			style.BorderWidth(0, 0, 1, 0), style.BorderColor(t.Border),
		).Label("吸顶标题栏")
		bg.Style(ui.LiveOpacity(func() float32 {
			return a.stickyLive(m)
		}))
		bg.IgnoreInput(func() bool { return a.stickyLive(m) <= 0.01 })
		bg.OnPointer(func(ui.PointerEvent) {})
		bg.HitTest(func(x, y float32, r ui.Rect) bool {
			// 右缘留给滚动条滑块，避免展开后顶部滑块拖不动；条高区域其余
			// 部分照常吞掉点击。
			return x < r.X+r.W-14
		})
		bg.OnScroll(func(ev ui.ScrollEvent) bool {
			if sc == nil || ev.DY == 0 {
				return false
			}
			sc.ScrollTo(0, sc.Y()+ev.DY)
			return true
		})

		// 形变封面：起始位置就是页头大封面（24,20,168x168），p 连续放大
		// 缩小到吸顶条左侧（24,10,36x36）。只画不接输入。
		cov := ui.Box().Style(
			style.Position(style.Absolute),
			style.Left(stickyCoverBaseX), style.Top(stickyCoverBaseY),
			style.Width(stickyCoverSize), style.Height(stickyCoverSize),
		).Label(coverLabel)
		if !avatarOpt.interactive {
			cov.IgnoreInput(true)
		} else {
			// 歌手页：细圆弧画在 cov 里随头像形变；cov 是悬停组并配圆 HitTest（圆外方角不触发），
			// 自身不加 OnClick（歌手页头像本不可点）；滚轮转发给外层 ScrollView 照常滚页面。
			cov.Group().HitTest(avatarCircleHitTest)
			if avatarOpt.onHover != nil {
				cov.OnHover(avatarOpt.onHover)
			}
			cov.OnScroll(func(ev ui.ScrollEvent) bool {
				if sc == nil || ev.DY == 0 {
					return false
				}
				sc.ScrollTo(0, sc.Y()+ev.DY)
				return true
			})
		}
		cov.Style(a.stickyCoverPose(m))
		cov.Children(func() { cover() })

		// 形变标题：起始位置/字号与页头大标题一致，单行省略；p 连续过渡
		// 到吸顶条小标题。只画不接输入。
		titleWrap := ui.Box().Style(
			style.Position(style.Absolute),
			style.Left(stickyTitleBaseX), style.Right(stickyBarPadX), style.Top(stickyTitleBaseY),
			style.Height(stickyTitleHeight(stickyTitleBig)),
		).IgnoreInput(true)
		titleWrap.Style(a.stickyTitlePose(m))
		titleWrap.Children(func() {
			ui.Text(title).Style(
				style.Width(style.Fill),
				style.FontSize(fz(stickyTitleBig)), style.FontWeight(800),
				style.SingleLine(true), style.Ellipsis("…"),
			)
		})

		// 列表内搜索/排序控件：调用方给了 dock 回调才画。只吞自己矩形
		// 内的指针，滚轮转发给外层滚动，其余规则与背景条一致。
		if len(dock) > 0 && dock[0] != nil {
			dock[0]()
		}
	})
	return layer
}

// measureStickyHead 在布局后量一次大页头底边在滚动内容里的位置，并立即
// 按当前滚动偏移把形变目标对齐；滚动本身由 stickyMorphLayer 的 Effect
// 订阅。读取 sc.Y 用 Untrack，避免每次滚动都重跑测量。
func (a *App) measureStickyHead(head, sv ui.Element, sc *ui.ScrollState, m *stickyMorph) {
	ui.Effect(func() {
		if !head.Valid() || !sv.Valid() {
			return
		}
		head.Size().Get()
		sv.Size().Get()
		ec := ui.Current()
		ec.Size().Get()
		b := head.Bounds()
		sb := sv.Bounds()
		if b.H <= 0 || sb.H <= 0 {
			return
		}
		y := ui.Untrack(func() float32 {
			if sc == nil {
				return 0
			}
			return sc.Y()
		})
		// 页头底边相对滚动内容顶部的坐标 = 窗口 y - 滚动视口 y + 已滚距离。
		bottom := b.Y + b.H - sb.Y + y
		if bottom <= 0 {
			return
		}
		m.headBottom = bottom
		m.headReady = true
		// 搜索/排序控件的占位就在页头正下方，右缘按页面内容区宽度对齐：
		// 同步给信号，让控件的 LivePose 绑定在 p 没变时也能重算（见
		// stickyDockPose）。
		m.setDock(bottom)
		m.setViewW(sb.W)
		target := stickyProgressTarget(y, bottom)
		if m.follow(target, ec.Now()) {
			a.paintArm(ec)
		}
	})
}

// stickyTick 推进当前页面的吸顶形变收尾，返回是否还在动。减少动效时直接
// 落到目标。
func (a *App) stickyTick(c *ui.Context) bool {
	m := a.stickyActive
	if m == nil {
		return false
	}
	if c.Preferences().ReduceMotion {
		if m.p == m.target {
			return false
		}
		m.p = m.target
		m.syncLive()
		return false
	}
	return m.follow(m.target, c.Now())
}
