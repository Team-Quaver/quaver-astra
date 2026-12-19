package appui

import (
	"image/color"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

// TestHomeQuickNavFadesInOnApproach 指针靠近右缘时目录要淡入 + 右滑到位，
// 而不是「唰」地出现在那里：展开进度必须经过 0 与 1 之间的中间值。
// 回归：目录的透明度直接取 navShown（0 或 1），靠近时没有任何动画。
func TestHomeQuickNavFadesInOnApproach(t *testing.T) {
	app, tester := homeNavApp(t)

	gripX := float32(testWinW) - homeGripWidth/2
	gripY := float32(topBarH + (testWinH-topBarH-barH)/2)
	tester.MoveTo(ui.Point{X: gripX, Y: gripY})
	tester.Frame()
	if !app.home.navShown {
		t.Fatal("指针靠近右缘后目录没有展开")
	}
	if k := app.navProg.cur; k >= 1 {
		t.Fatalf("目录是瞬间出现的，没有动画：进度 %v", k)
	}

	tester.Advance(90 * time.Millisecond)
	tester.Frame()
	if k := app.navProg.cur; k <= 0 || k >= 1 {
		t.Fatalf("靠近时没有淡入动画：进度 %v", k)
	}

	tester.Advance(300 * time.Millisecond)
	tester.Frame()
	if k := app.navProg.cur; k != 1 {
		t.Fatalf("动画播完后进度应是 1，实际 %v", k)
	}
}

// TestHomeQuickNavSurvivesRebuildWhilePressing 按住目录项期间视图重建，
// 点击仍然要落到那一项上。回归：目录靠「每 420ms 重建一次」续期悬停，
// 重建带走按下的节点，release 落空——真实窗口里就是「点了没反应」。
func TestHomeQuickNavSurvivesRebuildWhilePressing(t *testing.T) {
	app, tester := homeNavApp(t)

	gripX := float32(testWinW) - homeGripWidth/2
	gripY := float32(topBarH + (testWinH-topBarH-barH)/2)
	tester.MoveTo(ui.Point{X: gripX, Y: gripY})
	tester.Advance(220 * time.Millisecond)

	item, ok := tester.Find("跳转到排行榜")
	if !ok {
		t.Fatalf("展开后没有找到排行榜入口；当前帧文本：%v", tester.Texts())
	}
	at := ui.Point{X: item.X + item.W/2, Y: item.Y + item.H/2}
	tester.PressButton(at, 0, 1)
	// 按住期间再来一帧（等同真实窗口里的定时器/播放 tick）：重建不能带走
	// 按下的节点。
	tester.Frame()
	tester.ReleaseButton(at, 0)
	tester.Advance(1500 * time.Millisecond)

	if app.home.scroll.Y() <= 0 {
		t.Fatal("按住期间重建后点击被吞：首页没有滚动")
	}
	if app.home.navActive != 4 {
		t.Fatalf("点击排行榜后激活项是 %d，想看到 4", app.home.navActive)
	}
}

// TestNowPlayingOpensWithAnimation 打开正在播放页要上滑 + 淡入，收起时页面
// 留到退场播完再摘掉。回归：整页动效写在 style.Enter/Exit 上，而视图每帧
// 重建，引擎判定父元素不是「上一帧就在」，入场永远不播。
func TestNowPlayingOpensWithAnimation(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})
	app.npOpen.Set(false)
	tester.Advance(500 * time.Millisecond)
	tester.Frame()
	if k := app.npK; k != 0 {
		t.Fatalf("收起后进度应是 0，实际 %v", k)
	}

	app.npOpen.Set(true)
	tester.Frame()
	if k := app.npK; k >= 1 {
		t.Fatalf("正在播放页是瞬间出现的，没有动画：进度 %v", k)
	}
	tester.Advance(120 * time.Millisecond)
	tester.Frame()
	if k := app.npK; k <= 0 || k >= 1 {
		t.Fatalf("打开正在播放页没有动画：进度 %v", k)
	}
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	if k := app.npK; k != 1 {
		t.Fatalf("动画播完后进度应是 1，实际 %v", k)
	}

	// 收起：页面要留到退场播完。
	app.npOpen.Set(false)
	tester.Frame()
	if _, ok := tester.Find("显示歌词"); !ok {
		t.Fatal("退场还没播完页面就被摘掉了")
	}
	tester.Advance(500 * time.Millisecond)
	tester.Frame()
	if _, ok := tester.Find("显示歌词"); ok {
		t.Fatal("退场播完后页面还在树上")
	}
}

// TestNowPlayingActionsMoveToPlayerBar 钉住 NP 的动作排：打开后评论/喜欢/
// 更多与关闭键都在播放条最左侧，关闭键最左；收起后只剩常驻的喜欢。
func TestNowPlayingActionsMoveToPlayerBar(t *testing.T) {
	app, p, tester := npMenuApp(t, "")
	p.PlayList([]player.Song{{
		Mid: "m1", Name: "晴天", Title: "晴天", Artists: "周杰伦",
		Album: "叶惠美", SongID: 228908, Interval: 269,
	}}, 0)
	tester.Advance(450 * time.Millisecond)
	tester.Frame()

	closeBtn, ok := tester.Find("关闭正在播放页")
	if !ok {
		t.Fatalf("找不到播放条上的关闭键；当前帧文本：%v", tester.Texts())
	}
	comment, ok := tester.Find("评论")
	if !ok {
		t.Fatalf("找不到播放条上的评论键；当前帧文本：%v", tester.Texts())
	}
	heart, ok := tester.Find("收藏")
	if !ok {
		t.Fatalf("找不到播放条上的喜欢键；当前帧文本：%v", tester.Texts())
	}
	more, ok := tester.Find("更多操作")
	if !ok {
		t.Fatalf("找不到播放条上的更多键；当前帧文本：%v", tester.Texts())
	}

	barTop := float32(testWinH) - barH
	for name, r := range map[string]ui.Rect{
		"关闭": closeBtn, "评论": comment, "喜欢": heart, "更多": more,
	} {
		if r.Y < barTop {
			t.Errorf("%s 键不在播放条上：y=%.0f，条顶 %.0f", name, r.Y, barTop)
		}
	}
	if !(closeBtn.X < comment.X && comment.X < heart.X && heart.X < more.X) {
		t.Errorf("动作排顺序不对：关闭 %.0f / 评论 %.0f / 喜欢 %.0f / 更多 %.0f",
			closeBtn.X, comment.X, heart.X, more.X)
	}
	if closeBtn.X > 60 {
		t.Errorf("关闭键不在最左边：x=%.0f", closeBtn.X)
	}

	// 收起：页面动作退场，只留下播放条常驻的喜欢。
	app.npOpen.Set(false)
	tester.Advance(500 * time.Millisecond)
	tester.Frame()
	for _, label := range []string{"关闭正在播放页", "评论", "更多操作"} {
		if _, ok := tester.Find(label); ok {
			t.Errorf("收起后 %q 还在树上", label)
		}
	}
	if _, ok := tester.Find("收藏"); !ok {
		t.Fatal("收起后常驻的喜欢键不该消失")
	}
}

// TestNPTitleSlidesInAfterCover 守标题/歌手的入场时机：封面落定后，页面
// 标题才从左侧非线性滑到最终位置；它不再从播放条 morph，也不和封面抢时间。
func TestNPTitleSlidesInAfterCover(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})
	tester.Advance(450 * time.Millisecond)
	app.npOpen.Set(false)
	tester.Advance(450 * time.Millisecond)
	tester.Frame()

	app.npOpen.Set(true)
	tester.Frame()
	for i := 0; i < 120 && app.npK < 1; i++ {
		tester.Advance(8 * time.Millisecond)
	}
	tester.Frame()
	if app.npK < 1 {
		t.Fatalf("封面动画没有落定：k=%v", app.npK)
	}
	start, ok := tester.Find("晴天")
	if !ok {
		t.Fatalf("找不到页面标题；当前帧文本：%v", tester.Texts())
	}
	// 页面标题的最终 x 是 60；封面落定那一刻它应仍在左侧偏移处。
	if start.X >= 50 {
		t.Fatalf("封面刚落定标题就已经在终点：x=%.0f", start.X)
	}
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	end, ok := tester.Find("晴天")
	if !ok {
		t.Fatalf("标题滑入后消失了；当前帧文本：%v", tester.Texts())
	}
	if end.X < 55 {
		t.Fatalf("标题没有滑到最终位置：x=%.0f", end.X)
	}
}

// TestNPAnimationDefersAsyncRebuild 守住动画期间的重建压制：封面/模糊底/
// 取色/评论数这类异步数据在开合途中到达时，不能立刻重建整页（会在运动里
// 闪一下）；动画落定后要补一次重建。
func TestNPAnimationDefersAsyncRebuild(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})
	tester.Advance(450 * time.Millisecond)
	tester.Frame()
	windowMode(app)

	// 开始收起，走到动画中段。
	app.npOpen.Set(false)
	tester.Frame()
	tester.Advance(100 * time.Millisecond)
	tester.Frame()
	if app.npK <= 0 || app.npK >= 1 {
		t.Fatalf("没有停在动画中段：k=%v", app.npK)
	}
	before := app.frame.Peek()
	app.invalidate() // 模拟异步封面/取色回填
	tester.Frame()
	if got := app.frame.Peek(); got != before {
		t.Fatalf("动画中异步数据触发了立刻重建：frame %d→%d", before, got)
	}

	// 落定后补一次重建。
	tester.Advance(600 * time.Millisecond)
	tester.Frame()
	if got := app.frame.Peek(); got == before {
		t.Fatal("动画落定后没有补重建")
	}
}

// TestNPAnimationDoesNotRebuildView 守住正在播放页开合的绘制期口径：开合
// 进度只写 npKSig，由 LiveOpacity/LivePose/响应式样式读它，整个视图不能
// 因此重建。回归：播放条封面圆角、换曲判定与标题换曲判定在建视图时直接读
// 了 npLiveK()，让 Dynamic 订阅到 npKSig，340ms 动画里每帧重挂整页——
// 表现就是封面飞上来、评论/关闭/红心/更多滑向播放条时掉帧。
func TestNPAnimationDoesNotRebuildView(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})
	tester.Advance(450 * time.Millisecond)
	tester.Frame()
	windowMode(app)

	// 先合上，让收起动画也走完（结束时会有一次落定后的重建）。
	app.npOpen.Set(false)
	tester.Advance(450 * time.Millisecond)
	tester.Frame()

	// 打开这一帧本身要重建：npOpen 是视图的依赖。
	app.npOpen.Set(true)
	opened := app.buildSeq
	tester.Advance(120 * time.Millisecond)
	if app.buildSeq != opened {
		t.Fatalf("开合动画中视图被重建了 %d 次：build %d→%d",
			app.buildSeq-opened, opened, app.buildSeq)
	}
	// 封面落定、标题滑入也走绘制期，不应再重建。
	tester.Advance(400 * time.Millisecond)
	if app.buildSeq != opened {
		t.Fatalf("动画收尾时视图被重建了 %d 次：build %d→%d",
			app.buildSeq-opened, opened, app.buildSeq)
	}
	if app.npK != 1 {
		t.Fatalf("开合动画没有落定：k=%v", app.npK)
	}
}

// TestHomeQuickNavScrollsSmoothly 点目录项要平滑滚过去，而不是瞬间跳到位：
// 滚动中途的偏移必须落在起点与终点之间。回归：ScrollTo 不带 Animation 时
// 引擎立刻滚到位（带 Animation 又绑在每帧重建的容器节点上，下一帧就丢）。
func TestHomeQuickNavScrollsSmoothly(t *testing.T) {
	app, tester := homeNavApp(t)

	gripX := float32(testWinW) - homeGripWidth/2
	gripY := float32(topBarH + (testWinH-topBarH-barH)/2)
	tester.MoveTo(ui.Point{X: gripX, Y: gripY})
	tester.Advance(220 * time.Millisecond)

	start := app.home.scroll.Y()
	// 用中段的区块：排行榜在测试窗口里已经滚到底，偏移会被引擎夹到 MaxY，
	// 那样中途与落定是同一个值，看不出是不是平滑。
	if err := tester.Click("跳转到推荐歌单"); err != nil {
		t.Fatalf("点击推荐歌单入口失败：%v", err)
	}
	// 点击后第一帧（Click 自己跑了一帧）不能已经滚到位。
	first := app.home.scroll.Y()
	tester.Advance(200 * time.Millisecond)
	mid := app.home.scroll.Y()

	tester.Advance(700 * time.Millisecond)
	tester.Frame()
	end := app.home.scroll.Y()

	if end <= start {
		t.Fatalf("点击后首页没有滚动：start=%v end=%v", start, end)
	}
	if mid <= start || mid >= end {
		t.Fatalf("滚动是瞬间跳过去的：start=%v mid=%v end=%v", start, mid, end)
	}
	if first >= end-(end-start)/4 {
		t.Fatalf("点击后第一帧就滚到位了：first=%v end=%v", first, end)
	}
	if app.home.scrolling {
		t.Fatal("滚动落定后 scrolling 仍为 true")
	}
}
