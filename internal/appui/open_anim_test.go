package appui

import (
	"image/color"
	"testing"
	"time"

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
	if _, ok := tester.Find("关闭正在播放页"); !ok {
		t.Fatal("退场还没播完页面就被摘掉了")
	}
	tester.Advance(500 * time.Millisecond)
	tester.Frame()
	if _, ok := tester.Find("关闭正在播放页"); ok {
		t.Fatal("退场播完后页面还在树上")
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
