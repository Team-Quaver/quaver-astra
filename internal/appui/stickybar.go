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

// stickySpringOmega 是形变进度追随滚动目标的阻尼固有频率（临界阻尼）：
// 滚动停下后还会滑一小段再落定，而不是硬跟手。
const stickySpringOmega = 14.0

// stickyMorph 是单个页面的吸顶形变状态，跨视图重建保留。
//
// p 是平滑后的展开进度（0 收起 / 1 完全吸顶），target 由滚动偏移与页头
// 底边算出；两者都只由 paintTick 按帧时钟推进，并用 paintSig 驱动
// LivePose/LiveOpacity 绑定——滚动与形变期间不重建整页。
type stickyMorph struct {
	headBottom float32 // 页头底边在滚动内容里的 y 偏移（含顶部内边距）
	headReady  bool
	target     float32
	p          float32
	vel        float32
	at         time.Time
	started    bool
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

// setTarget 更新滚动目标；报告是否还需要推进动画帧。首次建立时直接落到
// 目标（页面恢复到深处时不会从顶部闪一下再滑下来）；之后让弹簧追随。
func (m *stickyMorph) setTarget(target float32, now time.Time) bool {
	if target < 0 {
		target = 0
	} else if target > 1 {
		target = 1
	}
	if !m.started {
		m.started = true
		m.target, m.p, m.vel, m.at = target, target, 0, now
		return false
	}
	if target == m.target {
		return m.p != m.target || m.vel != 0
	}
	m.target = target
	// 目标变化时重置时钟基准：滚动间隔期间没有帧链在跑，不能拿很旧的
	// at 算一个巨大的 dt 让进度瞬跳。
	m.at = now
	return m.p != m.target || m.vel != 0
}

// step 按帧时钟推进临界阻尼弹簧，返回是否还在动。落定后返回 false，
// paintTick 不再排下一帧，避免空闲空转。
func (m *stickyMorph) step(now time.Time, reduce bool) bool {
	if !m.started {
		return false
	}
	if m.p == m.target && m.vel == 0 {
		return false
	}
	if reduce {
		m.p, m.vel, m.at = m.target, 0, now
		return false
	}
	dt := now.Sub(m.at).Seconds()
	if dt <= 0 {
		return true
	}
	m.at = now
	if dt > 0.25 {
		dt = 0.25
	}
	// 临界阻尼解析解：p(t) = target + (x + (v + w*x)t)e^{-wt}，其中
	// x = p-target；对任意 dt 都稳定，且从静止起步不会过冲、单调收敛。
	w := stickySpringOmega
	x := float64(m.p - m.target)
	v := float64(m.vel)
	decay := math.Exp(-w * dt)
	np := float64(m.target) + (x+(v+w*x)*dt)*decay
	nv := (v - w*(v+w*x)*dt) * decay
	if np < 0 {
		np = 0
	} else if np > 1 {
		np = 1
	}
	m.p = float32(np)
	m.vel = float32(nv)
	if math.Abs(float64(m.target-m.p)) < 0.0005 && math.Abs(float64(m.vel)) < 0.004 {
		m.p = m.target
		m.vel = 0
		return false
	}
	return true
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

// stickyTitleSlot 是页头里替大标题占位的空盒，高度与真实标题行盒一致。
func stickyTitleSlot() ui.Element {
	return ui.Box().Style(style.Width(style.Fill), style.Height(stickyTitleHeight(stickyTitleBig)))
}

// stickyLive 返回当前平滑进度 p，并订阅 paintSig：LivePose/LiveOpacity 的
// 绑定每帧重算，不触发样式重排，也不重建整页。
func (a *App) stickyLive(m *stickyMorph) float32 {
	if sig := a.ensurePaintSignal(); sig != nil {
		sig.Get()
	}
	return m.p
}

// ensurePaintSignal 懒建只重绘帧链的节拍信号。
func (a *App) ensurePaintSignal() *ui.Signal[int] {
	if a.paintSig == nil {
		a.paintSig = ui.NewSignal(0)
	}
	return a.paintSig
}

// stickyFade 给页头 meta/操作区挂上随 p 淡出的绘制期透明度。它们还在
// 滚动内容里随页面往上走，而标题留在原位开始形变；淡出要早于它们越过
// 标题的位置（p≈0.33 前归零），否则会短暂出现「meta 跑到大标题上面」。
func (a *App) stickyFade(m *stickyMorph) style.Attr {
	a.ensurePaintSignal()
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
	a.ensurePaintSignal()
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
	a.ensurePaintSignal()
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
func (a *App) stickyMorphLayer(m *stickyMorph, sc *ui.ScrollState, title string, cover func() ui.Element, coverLabel string) ui.Element {
	c := ui.Current()
	t := ui.Untrack(func() *ui.Theme { return c.Theme() })
	sig := a.ensurePaintSignal()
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
		if m.setTarget(target, ec.Now()) {
			a.paintArm(ec)
		}
	})

	// 覆盖层本身不能整层 IgnoreInput：展开后 56 高的条区必须吞掉点击，
	// 否则点在不透明条上会穿透到下面被遮住的列表行。改为：
	//   - 条背景盒单独承担命中拦截：p<=0.01 时 IgnoreInput 穿透，p>0.01
	//     时带一个空的 OnPointer 吞掉按下/双击；右侧留出滚动条宽度不拦，
	//     滚动条仍可拖；
	//   - 条上滚轮转发给外层 ScrollState，鼠标停在条上也能继续滚页面；
	//   - 封面/标题只负责画，始终 IgnoreInput，不挡任何区域；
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
			sig.Get()
			return m.p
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
		).Label(coverLabel).IgnoreInput(true)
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
		target := stickyProgressTarget(y, bottom)
		if m.setTarget(target, ec.Now()) {
			a.paintArm(ec)
		}
	})
}

// stickyTick 推进当前页面的吸顶形变弹簧，返回是否还在动。
func (a *App) stickyTick(c *ui.Context) bool {
	m := a.stickyActive
	if m == nil {
		return false
	}
	return m.step(c.Now(), c.Preferences().ReduceMotion)
}
