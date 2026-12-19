package appui

import (
	"image/color"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/player"
)

func approxF32(a, b float32) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d < 1e-3
}

// TestInterludeDotsPhasesMatchAMLL 守住间奏点演出的阶段口径（对齐 AMLL
// interlude-dots）：非前奏空等 500ms → 180ms 渐入 + 三颗圆点错峰入场 →
// 呼吸缩放 + 三段依次点亮 → 最后 1s 先放大再收缩淡出。
func TestInterludeDotsPhasesMatchAMLL(t *testing.T) {
	// 8s 间奏：开始 1.8，锚点 0（非前奏）。
	il := player.LyricInterlude{Start: 1.8, End: 9.8, Anchor: 0}

	// 开始后 0.2s 仍处在 500ms 的入场延迟里：活跃但完全透明。
	s := interludeDotsAt(il, 2.0)
	if !s.Active || s.Opacity != 0 || s.Scale != 1 {
		t.Errorf("入场延迟期快照 = %+v，期望 Active、透明、scale=1", s)
	}
	for i, o := range s.Opacities {
		if o != 0 {
			t.Errorf("入场延迟期第 %d 颗圆点透明度 = %v，期望 0", i, o)
		}
	}

	// 延迟结束后 300ms：容器已渐入（>0），圆点至少第一颗点亮且按顺序领先。
	s = interludeDotsAt(il, 1.8+0.5+0.3)
	if !s.Active || s.Opacity <= 0 {
		t.Fatalf("主体阶段快照应活跃且已渐入：%+v", s)
	}
	if s.Opacities[0] <= s.Opacities[1] {
		t.Errorf("第一颗圆点应领先第二颗：%v", s.Opacities)
	}
	if s.Opacities[2] > s.Opacities[1] {
		t.Errorf("点亮顺序应从第一颗到第三颗：%v", s.Opacities)
	}

	// 主体后段：第三颗也应明显点亮；整体缩放在呼吸范围内。
	s = interludeDotsAt(il, 7.5)
	if !s.Active || s.Opacities[2] <= interludeDotInactiveOpacity {
		t.Errorf("主体后段第三颗未点亮：%+v", s)
	}
	if s.Scale < 1 || s.Scale > interludeBreatheMaxScale+1e-4 {
		t.Errorf("呼吸缩放 %v 越界 [1, %v]", s.Scale, interludeBreatheMaxScale)
	}

	// 退场第一阶段（body 结束于 1.8+7s=8.8？本例 8s 间奏 body=6.5s，delay 到 2.3，
	// bodyEnd=8.8，totalEnd=9.8）：8.9 处已进入退场，处于放大蓄力段。
	exitStart := interludeDotsAt(il, 8.9)
	if !exitStart.Active {
		t.Fatal("退场阶段快照应仍活跃")
	}
	if exitStart.Scale <= 1 {
		t.Errorf("退场阶段应在放大蓄力，scale=%v", exitStart.Scale)
	}
	// 退场末段：缩放压到 0.4，透明度落回 0。
	late := interludeDotsAt(il, 9.7995)
	if !late.Active || late.Scale > 0.6 {
		t.Errorf("退场末段应缩到接近 0.4，实测 %+v", late)
	}
	if late.Opacity > 0.2 {
		t.Errorf("退场末段应接近淡出，opacity=%v", late.Opacity)
	}
	if end := interludeDotsAt(il, 9.8); end.Active {
		t.Errorf("间奏结束后不应活跃：%+v", end)
	}
}

// TestInterludeDotsFallbackHoldAndIntro：主体不足 3s 降级为常态高亮（不
// 呼吸）；前奏（anchor=-1）没有 500ms 入场延迟，一开始就能淡入。
func TestInterludeDotsFallbackHoldAndIntro(t *testing.T) {
	// 直接测编排：4s 空隙去掉延迟/退场后主体 2.5s（不足 3s）。
	plan, ok := planInterludeDots(4000, 0)
	if !ok || plan.mode != interludeModeFallbackHold || plan.dot3Target != 1 {
		t.Fatalf("4s 空隙应降级为 fallback-hold，实测 %+v ok=%v", plan, ok)
	}
	if plan, ok := planInterludeDots(2000, 0); ok {
		t.Errorf("主体不足入场/退场总长的间奏不应显示，实测 %+v", plan)
	}

	intro := player.LyricInterlude{Start: 0, End: 7.8, Anchor: -1}
	// 前奏没有 500ms 的上一行缓冲，但仍先让行高展开把首句推下去，再淡入圆点。
	s := interludeDotsAt(intro, 0.1)
	if !s.Active || s.Opacity != 0 {
		t.Errorf("前奏移位期间圆点应保持透明：%+v", s)
	}
	s = interludeDotsAt(intro, (interludeShiftInMs+interludeEnterFadeMs*0.5)/1000)
	if !s.Active || s.Opacity <= 0 {
		t.Errorf("前奏移位完成后圆点应已开始淡入：%+v", s)
	}
}

// TestInterludeShiftProgressAndCollapse 守住行高动画的两段曲线：入场从 0
// 缓动到满高，退场在最后一段随圆点淡出收回，间奏结束后系数为 0。
func TestInterludeShiftProgressAndCollapse(t *testing.T) {
	shift := interludeShiftState{valid: true, start: 1.8, end: 9.8, anchor: 0, from: 1.8}
	if got := interludeShiftFactor(shift, 1.8); got != 0 {
		t.Errorf("入场起点行高系数 = %v，期望 0", got)
	}
	mid := interludeShiftFactor(shift, 1.8+interludeShiftInMs/2000)
	if mid <= 0 || mid >= 1 {
		t.Errorf("入场中途行高系数 = %v，期望在 (0,1)", mid)
	}
	if got := interludeShiftFactor(shift, 1.8+0.5); got != 1 {
		t.Errorf("入场落定后行高系数 = %v，期望 1", got)
	}
	// 离结束还剩超过收起时长时保持满高。
	if got := interludeShiftFactor(shift, 9.8-0.3); got != 1 {
		t.Errorf("退场前段行高系数 = %v，期望 1", got)
	}
	exitMid := interludeShiftFactor(shift, 9.8-0.125)
	if exitMid <= 0 || exitMid >= 1 {
		t.Errorf("退场中途行高系数 = %v，期望在 (0,1)", exitMid)
	}
	if got := interludeShiftFactor(shift, 9.8); got != 0 {
		t.Errorf("间奏结束时行高系数 = %v，期望 0", got)
	}
	if !interludeShiftMoving(shift, 1.8+0.05) || !interludeShiftMoving(shift, 9.7) {
		t.Error("入场/退场窗口内应报告仍在移位")
	}
	if interludeShiftMoving(shift, 4.0) {
		t.Error("间奏中段不应继续逐帧布局")
	}
}

// TestLyricInterludeDotsShiftDownThenFadeIn 守住用户反馈的进入观感：
// 间奏点不再是瞬间多出一整行把歌词硬推下去，而是先平滑展开一行（后续
// 歌词逐步下移），圆点随后才淡入；退场也同步把行高收回，下一句开始时不跳。
func TestLyricInterludeDotsShiftDownThenFadeIn(t *testing.T) {
	qrc := "[0,2000]第一句\n[10000,2000]第二句"
	eng := &seekEngine{pos: 0.5}
	app, tester := npTestAppEngine(t, color.RGBA{R: 240, G: 240, B: 240, A: 255}, qrc, "", eng)
	tester.Advance(450 * time.Millisecond)

	app.PL.SeekTo(0.5 / 269)
	tester.Frame()
	tester.Frame()
	if _, ok := tester.Find("间奏倒计时"); ok {
		t.Fatal("间奏开始前不应出现间奏点")
	}
	secondBefore := mustFind(t, tester, "第二句")

	// 刚跨进 1.8s 开始的间奏：行高应处在展开途中，而不是第一帧就占满一行。
	app.PL.SeekTo(1.85 / 269)
	tester.Frame()
	tester.Frame()
	row, ok := tester.Find("间奏倒计时")
	if !ok {
		t.Fatal("刚进入间奏时应已插入间奏点行")
	}
	fullH := interludeRowHeight(1)
	if row.H <= 0 || row.H >= fullH {
		t.Fatalf("入场途中行高 = %.1f，期望在 (0, %.1f)", row.H, fullH)
	}
	secondEarly := mustFind(t, tester, "第二句")
	earlyShift := secondEarly.Y - secondBefore.Y
	if earlyShift <= 0 || earlyShift >= fullH {
		t.Fatalf("入场途中后续歌词下移 %.1f，期望在 (0, %.1f)", earlyShift, fullH)
	}

	// 移位落定（300ms）：行高到满高，圆点此时才开始淡入；后续歌词落到最终位置。
	tester.Advance(450 * time.Millisecond)
	row, ok = tester.Find("间奏倒计时")
	if !ok || !approxF32(row.H, fullH) {
		t.Fatalf("移位落定后行高 = %.1f（ok=%v），期望 %.1f", row.H, ok, fullH)
	}
	secondFull := mustFind(t, tester, "第二句")
	if secondFull.Y <= secondEarly.Y+5 {
		t.Fatalf("移位完成后后续歌词应继续下移：%.1f → %.1f", secondEarly.Y, secondFull.Y)
	}

	// 临近下一句（9.8s 结束）：行高随圆点淡出同步收回，不是到点才整行消失。
	app.PL.SeekTo(9.7 / 269)
	tester.Frame()
	tester.Frame()
	row, ok = tester.Find("间奏倒计时")
	if !ok {
		t.Fatal("退场收行途中间奏点行不应提前消失")
	}
	if row.H <= 0 || row.H >= fullH {
		t.Fatalf("退场途中行高 = %.1f，期望在 (0, %.1f)", row.H, fullH)
	}
	secondExit := mustFind(t, tester, "第二句")
	if secondExit.Y >= secondFull.Y {
		t.Fatalf("退场收行时后续歌词应向上收回：%.1f → %.1f", secondFull.Y, secondExit.Y)
	}

	app.PL.SeekTo(9.9 / 269)
	tester.Frame()
	tester.Frame()
	if _, ok := tester.Find("间奏倒计时"); ok {
		t.Fatal("间奏结束后间奏点行应被摘掉")
	}
}

// TestLyricInterludeDotsRenderAndInsert 守住整页行为：间奏窗口里在锚定行
// 下方插入间奏点行（后续歌词下移），离开窗口就摘掉；绘制回调真的落下
// 圆点墨迹；心跳也能认出「当前句没变但间奏状态变了」并请求重建。
func TestLyricInterludeDotsRenderAndInsert(t *testing.T) {
	qrc := "[0,2000]第一句\n[10000,2000]第二句"
	// 浅色封面 → 浅色磨砂底，测试默认浅色主题下墨色圆点的对比稳定。
	app, tester := npTestAppLyrics(t, color.RGBA{R: 240, G: 240, B: 240, A: 255}, qrc, "")
	tester.Advance(450 * time.Millisecond)
	tester.Frame()

	// 第一句播放中（0.5s）还没有间奏点。
	app.PL.SeekTo(0.5 / 269)
	tester.Frame()
	tester.Frame()
	if _, ok := tester.Find("间奏倒计时"); ok {
		t.Fatal("第一句播放中不应出现间奏点")
	}
	secondBefore := mustFind(t, tester, "第二句")

	// 进入 2..10s 的间奏（渲染时钟已提前 0.2s，4s 肯定在里面）。
	app.PL.SeekTo(4.0 / 269)
	tester.Frame()
	tester.Frame()
	row, ok := tester.Find("间奏倒计时")
	if !ok {
		t.Fatalf("间奏中应出现间奏点；当前标签/文本：%v", tester.Texts())
	}
	if approxF32(row.H, interludeRowHeight(1)) == false {
		t.Errorf("间奏点行高 = %.1f，期望 %.1f", row.H, interludeRowHeight(1))
	}
	// 插在锚定行之后：第二句被推到更下面。
	secondDuring := mustFind(t, tester, "第二句")
	if secondDuring.Y <= secondBefore.Y+10 {
		t.Errorf("间奏点没有把后续歌词下推：第二句 Y %.1f → %.1f", secondBefore.Y, secondDuring.Y)
	}

	// 圆点确实画出来了：行左侧区域里数与背景明显不同的像素。
	img := tester.Image()
	if img == nil {
		t.Fatal("无法取得渲染结果")
	}
	bg := at(img, int(row.X+row.W-12), int(row.Y+row.H/2))
	ink := 0
	x0, x1 := int(row.X), int(row.X+min(row.W, 120))
	y0, y1 := int(row.Y), int(row.Y+row.H)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c := at(img, x, y)
			if absDiff(int(c.R), int(bg.R))+absDiff(int(c.G), int(bg.G))+absDiff(int(c.B), int(bg.B)) > 24 {
				ink++
			}
		}
	}
	if ink < 12 {
		t.Errorf("间奏点行里只有 %d 个墨迹像素，圆点似乎没画出来", ink)
	}

	// 心跳：当前句不变、只进入间奏时也必须触发一次歌词重建，让圆点行被建出来。
	// Tester 口径下 invalidate 只标脏（下一帧由 Tester 驱动），所以看 dirty。
	app.lastInterludeOK, app.lastInterludeAnchor = false, 0
	app.dirty.Store(false)
	if !app.lyricLineMoved(4.0) {
		t.Fatal("间奏状态变化没有被 lyricLineMoved 认出来")
	}
	app.onTick()
	if !app.dirty.Load() {
		t.Fatal("间奏状态变化没有触发歌词重建")
	}

	// 下一句开始（10.5s）后间奏点消失。
	app.PL.SeekTo(10.5 / 269)
	tester.Frame()
	tester.Frame()
	if _, ok := tester.Find("间奏倒计时"); ok {
		t.Fatal("下一句开始后间奏点应被摘掉")
	}
}

// TestLyricInterludeDotsWithHeaderDurationSwallowingGap 复刻 QRC 歌词的真实
// 形态：QRC 行头时长一路拉到下一行开头，但逐字时间轴很早结束。间奏点必须
// 按词尾识别出空档并显示，不能被行头时长吞掉。
func TestLyricInterludeDotsWithHeaderDurationSwallowingGap(t *testing.T) {
	qrc := "[0,40000]第(0,500)一(500,500)句(1000,1000)\n" +
		"[40000,2000]第(40000,1000)二(41000,1000)句(42000,1000)"
	app, tester := npTestAppLyrics(t, color.RGBA{R: 240, G: 240, B: 240, A: 255}, qrc, "")
	tester.Advance(450 * time.Millisecond)

	// 10s 在第一句唱完（2s）与第二句开始（40s）之间的长间奏里。
	app.PL.SeekTo(10.0 / 269)
	tester.Frame()
	tester.Frame()
	if _, ok := tester.Find("间奏倒计时"); !ok {
		t.Fatal("行头时长吞掉句间空档时，间奏点没有显示")
	}
}

// TestLyricInterludeDotsFollowLyricDelay：歌词延迟调的是歌词渲染时钟，
// 间奏点也必须跟着挪，而不是按裸播放位置显示。
func TestLyricInterludeDotsFollowLyricDelay(t *testing.T) {
	qrc := "[0,2000]第一句\n[10000,2000]第二句"
	app, tester := npTestAppLyrics(t, color.RGBA{R: 10, G: 12, B: 18, A: 255}, qrc, "")
	tester.Advance(450 * time.Millisecond)
	cur, _ := app.PL.Current()

	// 播放位置 4s，渲染时钟 4s：间奏中。
	app.PL.SeekTo(4.0 / 269)
	tester.Frame()
	tester.Frame()
	if _, ok := tester.Find("间奏倒计时"); !ok {
		t.Fatal("4s 时应在间奏中")
	}
	// 歌词延迟 +5s：渲染时钟变成 -1s，落到第一句之前，间奏点应消失。
	app.setLyricDelayMs(cur, 5000)
	tester.Frame()
	tester.Frame()
	if _, ok := tester.Find("间奏倒计时"); ok {
		t.Fatal("延迟把歌词时钟推到第一句之前后，间奏点不该还留着")
	}
}
