package appui

import (
	"math"

	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 间奏点（AMLL 的呼吸 Count-in 倒计时指示器）。
//
// 两行歌词之间出现足够长的间奏时，在间奏前的最后一句下方插入三颗圆点：
// 圆点错峰淡入、整体按 4s 左右的节拍呼吸缩放，并按间奏剩余时间依次点亮
// （三颗分别对应倒计时的三段），临近下一句时先轻微放大蓄力、再收缩淡出。
//
// 演出参数与 AMLL core 的 interlude-dots 保持一致，观感才会像同一种东西：
// 颜色沿用正在播放页的歌词墨色，所有时间都从歌词渲染时钟（position − 延迟）
// 推出，暂停/继续天然冻结与恢复；绘制期每帧重算，只重绘不重建整页。

const (
	interludeDot3TrailingMs = 750.0
	interludeExitPhase1Ms   = 750.0
	interludeExitPhase2Ms   = 250.0
	interludeExitTotalMs    = interludeExitPhase1Ms + interludeExitPhase2Ms
	interludeExitFadeMs     = 250.0
	interludeEnterHoldMs    = 500.0
	// interludeShiftInMs 是「歌词下移一行」的展开时长：先让行高从 0 长到
	// 满高（把后续歌词平滑推下去），等它落定后圆点才开始淡入，避免突然
	// 多出一整行、或者圆点跟着行高一起从上方滑下来。
	interludeShiftInMs = 300.0
	// interludeShiftOutMs 与退场淡出对齐：圆点淡出的同时把预留的行高收回去，
	// 下一句开始时行已被摘掉，歌词不会在那一刻硬生生往上跳一行。
	interludeShiftOutMs          = interludeExitFadeMs
	interludeShiftEntryWindow    = 0.5 // 秒：首次建行距间奏起点不超过它才播入场移位（区分正常进入与跳转）
	interludeEnterFadeMs         = 180.0
	interludeDotEnterFadeMs      = 750.0
	interludeDotEnterStaggerMs   = 80.0
	interludeDotEnterTotalMs     = 2*interludeDotEnterStaggerMs + interludeDotEnterFadeMs // 910ms
	interludeBreatheBasePeriodMs = 4000.0
	interludeFallbackHoldMs      = 3000.0
	interludeBreatheMaxScale     = 1.25
	interludeBreatheMinScale     = 0.4
	interludeDotInactiveOpacity  = 0.2
	interludeDotActiveOpacity    = 0.9
	interludeDotCount            = 3
)

var (
	interludeEaseLighting   = bezier(0.56, 0.01, 0.45, 1)
	interludeEaseEnterFade  = bezier(0.59, 0.02, 0.07, 1)
	interludeEaseExitPhase1 = bezier(0.14, 0.06, 0.25, 1)
	interludeEaseExitPhase2 = bezier(0.29, 0.03, 1, 0.38)
	interludeEaseExitFade   = bezier(0.43, 0.08, 0.83, 0.31)
)

type interludeDotsMode uint8

const (
	interludeModeBreathe interludeDotsMode = iota
	interludeModeFallbackHold
)

// interludeDotsPlan 是某段间奏的演出编排（毫秒，相对间奏起点）。
type interludeDotsPlan struct {
	mode           interludeDotsMode
	delayEndMs     float64
	bodyEndMs      float64
	totalEndMs     float64
	breathePeriod  float64
	segmentMs      float64
	dot3DurationMs float64
	dot3Target     float64
}

// planInterludeDots 按 AMLL 的 setInterlude 口径，把间奏时长排成三段点亮：
// 非前奏先空等 500ms 给上一行移位留出视觉缓冲，末尾 1s 是退场；主体不足
// 910ms 连进退场都摆不下就不显示，主体不足 3s 降级为进退场 + 常态高亮。
func planInterludeDots(gapMs float64, anchor int) (interludeDotsPlan, bool) {
	if gapMs <= 0 {
		return interludeDotsPlan{}, false
	}
	delay := interludeEnterHoldMs
	if anchor == -1 {
		// 前奏没有上一行要等，但同样要先完成行高展开、把首句推下去，
		// 再淡入圆点：否则圆点会跟着正在变高的行一起从上往下滑。
		delay = interludeShiftInMs
	}
	bodyMs := gapMs - delay - interludeExitTotalMs
	if bodyMs < interludeDotEnterTotalMs {
		return interludeDotsPlan{}, false
	}
	p := interludeDotsPlan{
		delayEndMs: delay,
		bodyEndMs:  delay + bodyMs,
		totalEndMs: delay + bodyMs + interludeExitTotalMs,
	}
	if bodyMs < interludeFallbackHoldMs {
		p.mode = interludeModeFallbackHold
		p.dot3Target = 1
		return p, true
	}
	p.mode = interludeModeBreathe
	cycles := math.Floor(bodyMs / interludeBreatheBasePeriodMs)
	if cycles < 1 {
		cycles = 1
	}
	p.breathePeriod = bodyMs / cycles
	p.segmentMs = math.Round((bodyMs + interludeDot3TrailingMs) / interludeDotCount)
	p.dot3DurationMs = bodyMs - p.segmentMs*2
	if p.dot3DurationMs <= 0 {
		p.dot3DurationMs = p.segmentMs
	}
	p.dot3Target = p.dot3DurationMs / p.segmentMs
	return p, true
}

// interludeDotsSnapshot 是一帧的视觉状态，字段口径对齐 AMLL 的
// InterludeDotsSnapshot（Active 为 false 时不绘制）。
type interludeDotsSnapshot struct {
	Active    bool
	Opacities [interludeDotCount]float32
	Scale     float32
	Opacity   float32
}

type interludeDotFractions = [interludeDotCount]float64

func interludeClamp01(v float64) float64 {
	switch {
	case v < 0:
		return 0
	case v > 1:
		return 1
	default:
		return v
	}
}

func interludeFracToOpacity(fraction float64) float32 {
	return float32(interludeDotInactiveOpacity + (interludeDotActiveOpacity-interludeDotInactiveOpacity)*interludeClamp01(fraction))
}

// enterOpacity 是主体的整体入场淡入：前 180ms 从 0 升到 1。
func enterOpacity(internalMs float64) float32 {
	if internalMs <= 0 {
		return 0
	}
	return interludeEaseEnterFade(float32(interludeClamp01(internalMs / interludeEnterFadeMs)))
}

// dotEnterAlpha 是单颗圆点的错峰入场系数：每颗晚 80ms、各自在 750ms 内
// 以二次曲线从 0 到 1。
func dotEnterAlpha(index int, internalMs float64) float32 {
	t := float32(interludeClamp01((internalMs - float64(index)*interludeDotEnterStaggerMs) / interludeDotEnterFadeMs))
	return t * t
}

// computeDotFraction 计算单颗圆点在给定时刻的点亮分数。
func computeDotFraction(startDelay, duration, internalMs, target float64) float64 {
	if internalMs <= startDelay || duration <= 0 {
		return 0
	}
	localT := (internalMs - startDelay) / duration
	return float64(interludeEaseLighting(float32(interludeClamp01(localT)))) * target
}

// breathingProgress 是 AMLL 的呼吸式缩放曲线：一个周期里 0→0.5 鼓起、
// 0.5→1 回落，外加一点四次谐波让起伏不那么机械。
func breathingProgress(t float64) float64 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	angle := 4.0 * math.Pi * t
	s := math.Sin(angle)
	c := math.Cos(angle)
	return t - 0.084*s + 0.008*(1-c) + 0.0046*s*(c-s)
}

func interludeDotsAt(il player.LyricInterlude, clock float64) interludeDotsSnapshot {
	if il.End <= il.Start {
		return interludeDotsSnapshot{}
	}
	plan, ok := planInterludeDots((il.End-il.Start)*1000, il.Anchor)
	if !ok {
		return interludeDotsSnapshot{}
	}
	return interludeDotsAtPlan(il, plan, clock)
}

// interludeDotsAtPlan 是已经排好演出计划的快照计算：绘制回调每帧调用，
// 不需要每帧把整段间奏重新排一遍。
func interludeDotsAtPlan(il player.LyricInterlude, plan interludeDotsPlan, clock float64) interludeDotsSnapshot {
	hidden := interludeDotsSnapshot{}
	elapsed := (clock - il.Start) * 1000
	if elapsed < 0 || elapsed >= plan.totalEndMs {
		return hidden
	}
	snap := interludeDotsSnapshot{Active: true, Scale: 1}
	if elapsed < plan.delayEndMs {
		return snap
	}
	internal := elapsed - plan.delayEndMs

	writeDots := func(fractions interludeDotFractions) {
		for i := 0; i < interludeDotCount; i++ {
			snap.Opacities[i] = interludeFracToOpacity(fractions[i]) * dotEnterAlpha(i, internal)
		}
	}

	if elapsed >= plan.bodyEndMs {
		exit := elapsed - plan.bodyEndMs
		fadeT := interludeClamp01((exit - (interludeExitTotalMs - interludeExitFadeMs)) / interludeExitFadeMs)
		snap.Opacity = enterOpacity(internal) * (1 - interludeEaseExitFade(float32(fadeT)))
		if exit < interludeExitPhase1Ms {
			snap.Scale = 1 + interludeEaseExitPhase1(float32(exit/interludeExitPhase1Ms))*(interludeBreatheMaxScale-1)
		} else {
			phase2 := interludeClamp01((exit - interludeExitPhase1Ms) / interludeExitPhase2Ms)
			snap.Scale = interludeBreatheMaxScale - interludeEaseExitPhase2(float32(phase2))*(interludeBreatheMaxScale-interludeBreatheMinScale)
		}
		trailing := interludeClamp01(exit / interludeDot3TrailingMs)
		writeDots(interludeDotFractions{1, 1, plan.dot3Target + (1-plan.dot3Target)*trailing})
		return snap
	}

	snap.Opacity = enterOpacity(internal)
	if plan.mode == interludeModeFallbackHold {
		snap.Scale = 1
		writeDots(interludeDotFractions{1, 1, 1})
		return snap
	}

	cycleT := math.Mod(internal, plan.breathePeriod) / plan.breathePeriod
	progress := breathingProgress(cycleT)
	if progress <= 0.5 {
		snap.Scale = 1 + float32(progress/0.5)*(interludeBreatheMaxScale-1)
	} else {
		snap.Scale = interludeBreatheMaxScale - float32((progress-0.5)/0.5)*(interludeBreatheMaxScale-1)
	}
	writeDots(interludeDotFractions{
		computeDotFraction(0, plan.segmentMs, internal, 1),
		computeDotFraction(plan.segmentMs, plan.segmentMs, internal, 1),
		computeDotFraction(plan.segmentMs*2, plan.dot3DurationMs, internal, plan.dot3Target),
	})
	return snap
}

// interludeDotsShow 报告某段间奏是否有足够时长撑起完整的进退场。
func interludeDotsShow(il player.LyricInterlude) bool {
	if il.End <= il.Start {
		return false
	}
	_, ok := planInterludeDots((il.End-il.Start)*1000, il.Anchor)
	return ok
}

// interludeShiftState 是一段间奏的「下移一行」过程：from 是这一行真正被
// 建出来时的歌词时钟，而不是写死的 il.Start——播放位置每 200ms 才由心跳
// 同步一次，跨过间奏起点的首个帧可能已经晚了近 0.2s；若按 il.Start 起算，
// 行会一出现就跳过小半段展开，看起来仍是突然多了一行。pause 期间歌词时钟
// 冻结，展开也自然跟着冻结；离开间奏/换曲时清掉，重新进入再从头记。
type interludeShiftState struct {
	valid      bool
	start, end float64
	anchor     int
	from       float64
}

func (a *App) ensureInterludeShift(il player.LyricInterlude, clock float64) {
	s := &a.interludeShift
	if s.valid && s.start == il.Start && s.end == il.End && s.anchor == il.Anchor {
		// 同一段间奏往回拖到建行起点之前：重新从当前位置展开，别卡在 0 等时钟追上来。
		if clock < s.from {
			s.from = clock
		}
		return
	}
	*s = interludeShiftState{valid: true, start: il.Start, end: il.End, anchor: il.Anchor, from: il.Start}
	// 正常进入/前奏：从这一帧的时钟起播。跳转直接落进间奏中段时（距起点
	// 已超过入场窗口）不补播展开，直接以满高出现。
	if elapsed := clock - il.Start; elapsed >= 0 && elapsed <= interludeShiftEntryWindow {
		s.from = clock
	}
}

// interludeShiftFactor 返回行高相对满高的系数（0..1）：入场先以 easePage
// 展开到满高，退场在最后 interludeShiftOutMs 里按圆点的淡出曲线收回。
func interludeShiftFactor(s interludeShiftState, clock float64) float32 {
	if !s.valid {
		return 1
	}
	if elapsed := (clock - s.from) * 1000; elapsed < interludeShiftInMs {
		if elapsed <= 0 {
			return 0
		}
		return easePage(float32(elapsed / interludeShiftInMs))
	}
	if remaining := (s.end - clock) * 1000; remaining < interludeShiftOutMs {
		if remaining <= 0 {
			return 0
		}
		return 1 - interludeEaseExitFade(float32(1-remaining/interludeShiftOutMs))
	}
	return 1
}

// interludeShiftMoving 报告此刻是否还在移位窗口内（需要逐帧推进 layout）。
func interludeShiftMoving(s interludeShiftState, clock float64) bool {
	if !s.valid {
		return false
	}
	if elapsed := (clock - s.from) * 1000; elapsed < interludeShiftInMs {
		return true
	}
	remaining := (s.end - clock) * 1000
	return remaining > 0 && remaining < interludeShiftOutMs
}

// interludeShiftTick 由 paintTick 调用：移位期间保持帧链不断，让 Height 的
// 响应式绑定随 paintSig 每帧重算、引擎重新布局。暂停时返回 false：歌词时钟
// 不动，行高也不用推进；恢复播放会经 OnNotify 重建并重新 arm。
func (a *App) interludeShiftTick(c *ui.Context) bool {
	if a.PL == nil || !a.PL.Playing() {
		return false
	}
	return interludeShiftMoving(a.interludeShift, a.lyricPosAt(c.Now()))
}

// lyricInterludeDots 在歌词列表里插入一行间奏点。行高按歌词字号缩放，
// 位置紧跟锚定行（前奏则是首句之前），左缘与歌词正文对齐。
func (a *App) lyricInterludeDots(nc npPageColors, il player.LyricInterlude) {
	c := ui.Current()
	if a.paintSig == nil {
		a.paintSig = ui.NewSignal(0)
	}
	scale := a.lyricScale()
	em := 18 * scale
	if em <= 0 {
		em = 18
	}
	fullH := interludeRowHeight(scale)
	shift := a.interludeShift
	// AMLL 的 .interludeDots 原比例是 0.3em 点径 / 0.18em 间距；Astra 的歌词
	// 基准字号比 AMLL 小一档，直接用原比例显得偏小，这里放大到 0.4em / 0.22em
	// （仍保持三颗圆点与间距的 0.6:1 观感）。行高留一点余量装下呼吸放大 1.25×。
	dot := em * interludeDotEm
	gap := em * interludeDotGapEm
	clusterW := dot*interludeDotCount + gap*(interludeDotCount-1)
	const insetX = 4.0 // 与 lyricColumnLine 的横向 padding 一致，圆点左缘对齐歌词

	row := ui.Box().Style(style.Width(style.Fill), style.Height(func() float32 {
		// 读到 paintSig 才会在 paintTick 推进时重新求值；样式绑定只让这一行
		// 重新布局，不重建整棵歌词视图。
		if sig := a.paintSig; sig != nil {
			sig.Get()
		}
		if a.PL == nil {
			return fullH
		}
		return fullH * interludeShiftFactor(shift, a.lyricPosAt(c.Now()))
	}), style.Padding(0, insetX)).
		Label("间奏倒计时").IgnoreInput(true)
	if a.PL != nil && a.PL.Playing() && interludeShiftMoving(shift, a.lyricPosAt(c.Now())) {
		a.paintArm(c)
	}
	plan, planOK := planInterludeDots((il.End-il.Start)*1000, il.Anchor)
	row.Draw(func(p *ui.Painter, r ui.Rect) {
		if a.PL == nil || !planOK {
			return
		}
		clock := a.lyricPosAt(p.Now())
		snap := interludeDotsAtPlan(il, plan, clock)
		if !snap.Active {
			return
		}
		cx := r.X + insetX + clusterW/2
		cy := r.Y + r.H/2
		scaledDot := dot * snap.Scale
		scaledGap := gap * snap.Scale
		left := cx - (scaledDot*interludeDotCount+scaledGap*(interludeDotCount-1))/2
		for i := 0; i < interludeDotCount; i++ {
			alpha := snap.Opacities[i] * snap.Opacity
			if alpha <= 0.001 {
				continue
			}
			x := left + float32(i)*(scaledDot+scaledGap)
			p.Fill(ui.Rect{X: x, Y: cy - scaledDot/2, W: scaledDot, H: scaledDot},
				nc.lyric.Alpha(alpha), scaledDot/2)
		}
		if a.PL.Playing() {
			// 逐帧连续动画用 AnimationFrame（而不是单次 RepaintNext）：它会
			// 让引擎按显示刷新节奏持续请求下一帧，呼吸缩放和圆点淡入/退场
			// 不会再被 200ms 的播放心跳带出阶梯感。
			p.AnimationFrame()
		}
	})
}

const (
	interludeDotEm       = 0.4
	interludeDotGapEm    = 0.22
	interludeRowHeightEm = 2.0
)

// interludeRowHeight 供测试核对行高与字号的关系；实际布局在 lyricInterludeDots。
func interludeRowHeight(scale float32) float32 {
	if scale <= 0 {
		scale = 1
	}
	return 18 * scale * interludeRowHeightEm
}
