package appui

import (
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestNowPlayingWindowDragKeepsLyricFollowLive 守住「在正在播放页顶部拖动
// 窗口时歌词照常换行跟随，松手不跳、不进入 3 秒静默期」。
//
// 用户反馈：在 NP 页顶部按住拖动窗口时，歌词滚动会被影响——当前句换行后
// 歌词停在原地好几秒，松手才猛地跟过去。病根是正在播放页顶部的窗口拖拽层
// 只带 flagDragWindow：MyGo 的 pointerDown 命中它时直接调 dragWin 并返回，
// 既不记录 pressed 也不派发 release；但根节点的 ObserveInput 仍把它当成
// 「按住节点」置 hold，于是整段拖动期间歌词换行/跟随重建全被压后，松手才
// 一次性补上；若系统在窗口移动时拿走了指针（X11 拖动 / PointerCancel），
// 还会因为 pressed 为 0 收不到 InputPointerUp，hold 一直卡到 10 秒过期。
// 修法是拖拽层用 OnHover 标记「这次按下落在纯拖拽层上」，根 ObserveInput
// 不再为它置 hold；窗口拖动本身不需要节点留活。
//
// 这条测试真的从 NP 顶部拖拽层按下并移动超过 8px（断言 WindowDrags ≥ 1），
// 期间推进播放到下一句，要求歌词列表在拖动中就开始跟随、松手后不跳也不暂停；
// 同时覆盖拖拽中丢失释放（PointerCancel）不会把歌词跟随锁死。
func TestNowPlayingWindowDragKeepsLyricFollowLive(t *testing.T) {
	for _, tc := range []struct {
		name   string
		cancel bool
	}{
		{"normal-release", false},
		{"lost-release", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			eng := &seekEngine{pos: 4.5}
			app, tester := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, lyricFollowQRC(40), "", eng)
			app.PL.StartTicker()
			waitLyricIndex(t, app, 3)
			tester.Frame()
			settleLyricFollow(t, app, tester)
			tester.Advance(800 * time.Millisecond)
			tester.Frame()
			windowMode(app)

			// x=500 不在左上的「歌词/队列」标签上，y=20 落在顶部拖拽层内。
			from := ui.Point{X: 500, Y: 20}
			tester.PressButton(from, 0, 1)
			if got := tester.WindowDrags(); got < 1 {
				t.Fatalf("在 NP 顶部按下没有触发窗口拖动（WindowDrags=%d）", got)
			}
			if app.hold.Load() {
				t.Fatal("按在纯拖拽层上却置了 hold：整段拖动期间歌词换行与跟随都会被压后")
			}
			// 拖动超过 8px 阈值（仍留在顶部拖拽层内）。
			for i := 1; i <= 4; i++ {
				tester.MoveTo(ui.Point{X: 500 + float32(i)*4, Y: 20 + float32(i)*4})
			}

			// 拖动期间播放推进到下一句：走真实窗口的心跳路径。
			eng.set(7.5)
			waitLyricIndex(t, app, 6)
			app.applyTickOnView(app.PL.Position())
			if tc.cancel {
				tester.CancelPress()
			}
			if app.hold.Load() {
				t.Fatal("拖拽中（或释放丢失）hold 仍卡在 true：歌词跟随被锁死")
			}
			tester.Frame()
			if app.npFollow.line != 6 {
				t.Fatalf("拖动期间换行没有启动跟随：跟随行 %d，期望 6", app.npFollow.line)
			}
			if app.lyricFollowPaused(time.Now()) {
				t.Fatal("拖动窗口被误判成用户滚动，进入了静默暂停期")
			}
			for i := 0; i < 80 && (app.npFollow.active || app.npFollow.pending); i++ {
				tester.Advance(16 * time.Millisecond)
			}
			if app.npFollow.active || app.npFollow.pending {
				t.Fatal("拖动期间换行的跟随动画没有走完")
			}
			if app.lyricFollowPaused(time.Now()) {
				t.Fatal("拖动期间跟随后被误判成用户滚动")
			}
			if app.npRowLine != 6 {
				t.Fatalf("拖动期间跟随目标停在旧句：npRowLine=%d，期望 6", app.npRowLine)
			}

			if !tc.cancel {
				y := app.npScroll.Y()
				tester.ReleaseButton(ui.Point{X: 516, Y: 36}, 0)
				tester.Advance(100 * time.Millisecond)
				if app.lyricFollowPaused(time.Now()) {
					t.Fatal("松手后进入了静默暂停期")
				}
				if d := math.Abs(float64(app.npScroll.Y() - y)); d > 0.5 {
					t.Fatalf("松手把歌词列表拽走了：偏移 %.1f → %.1f", y, app.npScroll.Y())
				}
			}
		})
	}
}

// TestLyricFollowIgnoresLayoutClamp 守住「非用户输入造成的偏移变化不暂停跟随」：
// 歌词行高/换行变化会让内容高度和可滚上限 MaxY 改变，布局会把旧偏移钳回新
// 范围；旧实现只比对偏移差值，把这个钳位差值当成用户滚动，开了 3 秒静默期，
// 表现就是歌词模糊突然消失、自动跟随被莫名打断。
//
// 这里把字号从 100% 缩到 70%：最后一句处的总行高变矮、MaxY 变小，布局必然把
// 偏移钳到新的 MaxY；这不是用户滚动，跟随不得暂停。
func TestLyricFollowIgnoresLayoutClamp(t *testing.T) {
	eng := &seekEngine{pos: 39.9}
	app, tester := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, lyricFollowQRC(40), "", eng)
	app.PL.StartTicker()
	waitLyricIndex(t, app, 39)
	tester.Frame()
	settleLyricFollow(t, app, tester)
	tester.Advance(800 * time.Millisecond)
	tester.Frame()
	windowMode(app)
	beforeY, beforeMax := app.npScroll.Y(), app.npScroll.MaxY()

	app.Conf.Set("Style.LyricScale", 70)
	app.lyricScaleSig.Set(0.7)
	tester.Frame()
	// 布局把偏移钳进新的可滚范围；再触发一次歌词重建让 advance 比对偏移。
	if max := app.npScroll.MaxY(); max >= beforeMax {
		t.Fatalf("字号缩小后 MaxY 没变小（%.1f → %.1f），测不到钳位", beforeMax, max)
	}
	app.invalidateLyricOnView()
	tester.Frame()
	if got := app.npScroll.Y(); math.Abs(float64(got-beforeY)) < 0.5 {
		t.Fatalf("布局没有钳位偏移（仍为 %.1f），测不到非用户偏移变化", got)
	}
	if app.lyricFollowPaused(time.Now()) {
		t.Fatal("布局钳位被误判成用户滚动，进入了 3 秒静默暂停期")
	}
}

// TestLyricFollowPausesOnKeyboardScroll 守住真实用户滚动仍有暂停：滚轮走
// OnScroll，键盘滚动由引擎直接改容器偏移、不经过 OnScroll，只能靠偏移变化
// 来认。修掉「布局钳位误判」时不能把这条一起丢掉。
func TestLyricFollowPausesOnKeyboardScroll(t *testing.T) {
	eng := &seekEngine{pos: 4.5}
	app, tester := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, lyricFollowQRC(40), "", eng)
	app.PL.StartTicker()
	waitLyricIndex(t, app, 3)
	tester.Frame()
	settleLyricFollow(t, app, tester)
	tester.Advance(800 * time.Millisecond)
	tester.Frame()
	windowMode(app)

	// 先点 NP 页空白处清掉任何遗留焦点，再把指针停在歌词行上（行在滚动
	// 容器内，deepHit 才会沿祖先链找到歌词列表）。
	tester.ClickAt(ui.Point{X: 470, Y: 80})
	row := mustFind(t, tester, "第4句")
	tester.MoveTo(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2})
	before := app.npScroll.Y()
	tester.Key(0, ui.KeyPageDown)
	tester.Frame()
	// 键盘滚动是引擎直接改容器偏移，不经过 OnScroll：下一趟歌词重建才会
	// 由偏移差认出来。
	app.invalidateLyricOnView()
	tester.Frame()
	if got := app.npScroll.Y(); math.Abs(float64(got-before)) < 0.5 {
		t.Fatalf("PageDown 没有滚动歌词列表（Y 仍为 %.1f）", got)
	}
	if !app.lyricFollowPaused(time.Now()) {
		t.Fatal("键盘滚动歌词后没有暂停自动跟随")
	}
	if app.npFollow.active || app.npFollow.pending {
		t.Fatal("键盘滚动后跟随动画仍在跑，会把用户正在看的歌词拽走")
	}
}

// TestNowPlayingDragHoverDoesNotStickAcrossRebuild 守住顶部拖拽层的悬停标记
// 不会在整页重建后残留为 true。
//
// MyGo 的 moveHover 遇到已销毁的节点直接跳过，不会补发 onHover(false)；若
// 拖拽层重建后 npDragHover 停在 true，随后按「歌词/队列」标签或关闭键时根
// ObserveInput 会误以为按下落在纯拖拽层上而跳过 setHold，破坏「按压期间不
// 重建」，按下的控件可能被回填重建换掉、点击落空。
func TestNowPlayingDragHoverDoesNotStickAcrossRebuild(t *testing.T) {
	eng := &seekEngine{pos: 4.5}
	app, tester := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, lyricFollowQRC(40), "", eng)
	tester.Frame()
	tester.Advance(800 * time.Millisecond)
	tester.Frame()
	windowMode(app)

	// 指针停在顶部拖拽层上 -> 整页重建：拖拽层节点被换掉，新的节点仍要在
	// 同一位置保持悬停为真，静止不动再按下仍应拖动窗口且不置 hold。
	tester.MoveTo(ui.Point{X: 500, Y: 20})
	if !app.npDragHover {
		t.Fatal("指针停在顶部拖拽层上，npDragHover 却为 false")
	}
	app.invalidate()
	tester.Frame()
	if !app.npDragHover {
		t.Fatal("整页重建后指针仍停在拖拽层上，npDragHover 却被清成 false")
	}
	top := ui.Point{X: 500, Y: 20}
	tester.PressButton(top, 0, 1)
	if tester.WindowDrags() < 1 {
		t.Fatal("重建后静止按在拖拽层上没有触发窗口拖动")
	}
	if app.hold.Load() {
		t.Fatal("重建后静止按在纯拖拽层上仍置了 hold")
	}
	tester.ReleaseButton(top, 0)

	// 再从拖拽层移到覆盖在它上面的「队列」标签：旧的拖拽层节点已被重建
	// 销毁（收不到 OnHover(false)），也必须在标签上按下时恢复正常占树并
	// 真的点中。
	app.invalidate()
	tester.Frame()
	tab := mustFind(t, tester, "显示播放队列")
	at := ui.Point{X: tab.X + tab.W/2, Y: tab.Y + tab.H/2}
	tester.MoveTo(at)
	if app.npDragHover {
		t.Fatal("重建后把指针移到「队列」标签上，npDragHover 仍残留为 true")
	}
	tester.PressButton(at, 0, 1)
	if !app.hold.Load() {
		t.Fatal("按在「队列」标签上没有置 hold：按压期间重建会换掉按下的控件")
	}
	tester.ReleaseButton(at, 0)
	tester.Frame()
	if !app.npQueue {
		t.Fatal("按在「队列」标签上没有切换到队列")
	}
}
