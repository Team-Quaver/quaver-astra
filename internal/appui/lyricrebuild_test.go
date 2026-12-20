package appui

import (
	"image/color"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// ===== 歌词滚动不得拆掉浮层与走带控制条 =====
//
// 病根（用户报「歌词滚动时 ⋮ 更多菜单、走带控制条闪烁且影响点击」）：歌词一
// 换行、或换行跟随动画落定，就要整页重建一次；而 ⋮ 菜单、跳转歌手次级菜单、
// 音频流信息浮窗、切档菜单、音量浮窗都是 showLayer 挂在「建它的那一趟构建」
// 上的——整页重建会把浮层连同锚点一起拆掉重建。表现就是菜单闪一下，落在菜单
// 项 / 播放条按钮上的按压跟着节点一起没了，松手的点击落空。
//
// 窗口口径下更糟：心跳里的换行重建原本直接 bump frame，绕过了 invalidate 的
// 全部压后条件（按住、拖滚动条、页面开合、下拉框），按下的走带键因此也会被
// 换掉。
//
// 这组测试守住两条：
//  1. 歌词驱动的重建在浮层开着、按压进行中时必须压后；
//  2. 压后的那次重建在浮层关掉后要补上，歌词不能永远停在旧高亮上。

// forceLyricLineMoved 让下一次心跳认为「视图里建的那一句已经不是当前句」。
// 真实窗口里这由播放位置推进自然发生；测试里直接把 lastLyricLine 置成哨兵，
// 走的是同一条 lyricLineMoved → invalidateLyric 路径。
func forceLyricLineMoved(app *App) { app.lastLyricLine = -2 }

// TestLyricScrollKeepsMoreMenuClickable 守住「歌词换行不拆 ⋮ 菜单」：菜单开着
// 时按住一项，中途歌词换行，松手仍然点得中。
func TestLyricScrollKeepsMoreMenuClickable(t *testing.T) {
	app, _, tester := npMenuApp(t, testQRCXML)
	windowMode(app)
	app.search.kw = "晴天"

	if err := tester.Click("更多操作"); err != nil {
		t.Fatalf("打不开 ⋮ 菜单：%v", err)
	}
	tester.Frame()
	if !app.npMoreOpen.Get() {
		t.Fatal("⋮ 菜单没开")
	}

	r := mustFind(t, tester, "同名搜索")
	p := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	frame := app.frame.Peek()

	tester.PressButton(p, 0, 1)
	forceLyricLineMoved(app)
	app.onTick()
	if got := app.frame.Peek(); got != frame {
		t.Fatalf("歌词换行把整页重建了（frame %d → %d）：开着的 ⋮ 菜单会被拆掉重建，闪一下且点不中", frame, got)
	}
	if !app.lyricPending.Load() {
		t.Error("被压后的歌词重建没有记下来，浮层关掉后没人补")
	}
	tester.ReleaseButton(p, 0)

	if got := app.Router.Path(); got != "/search" {
		t.Fatalf("按住菜单项期间歌词换行，松手后 path = %q，期望 /search：点击被重建吃掉了", got)
	}
}

// TestLyricScrollDoesNotStealPlayerBarClick 守住「歌词换行不抢走带控制条的
// 点击」：按住播放条上的按钮，中途歌词换行，松手仍然点得中。
//
// 窗口里心跳走的是 invalidateLyricOnView（Win != nil 那一支），这里直接调它，
// 钉住的就是窗口口径下那条路径——它必须和 invalidate 一样在按住期间压后。
func TestLyricScrollDoesNotStealPlayerBarClick(t *testing.T) {
	app, _, tester := npMenuApp(t, testQRCXML)
	windowMode(app)

	r := mustFind(t, tester, "更多操作")
	p := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	frame := app.frame.Peek()

	tester.PressButton(p, 0, 1)
	forceLyricLineMoved(app)
	app.invalidateLyricOnView()
	if got := app.frame.Peek(); got != frame {
		t.Fatalf("按住期间歌词换行重建了整页（frame %d → %d）：按下的按钮被换掉，松手的点击落空", frame, got)
	}
	tester.ReleaseButton(p, 0)

	if !app.npMoreOpen.Get() {
		t.Fatal("按住播放条按钮期间歌词换行，松手后 ⋮ 菜单没打开：点击被重建吃掉了")
	}
}

// TestLyricRebuildHeldWhileOverlayOpen 逐个浮层守住压后：⋮ 菜单、跳转歌手
// 次级菜单、音频流信息浮窗、切档菜单、音量浮窗只要有一个开着，歌词驱动的
// 重建（换行、跟随落定）都不能把整页重挂；关掉之后要补上。
func TestLyricRebuildHeldWhileOverlayOpen(t *testing.T) {
	app, _, tester := npMenuApp(t, testQRCXML)
	windowMode(app)
	tester.Frame()

	cases := []struct {
		name string
		sig  *ui.Signal[bool]
	}{
		{"⋮ 菜单", app.npMoreOpen},
		{"跳转歌手次级菜单", app.npSingerOpen},
		{"音频流信息浮窗", app.npQInfoOpen},
		{"切档菜单", app.qualityOpen},
		{"音量浮窗", app.volOpen},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app.lyricPending.Store(false)
			tc.sig.Set(true)
			tester.Frame()
			frame := app.frame.Peek()

			app.invalidateLyricOnView()
			app.invalidateLyricAsyncOnView()
			if got := app.frame.Peek(); got != frame {
				t.Fatalf("浮层开着时歌词重建了整页（frame %d → %d）：浮层会被拆掉重建", frame, got)
			}
			if !app.lyricPending.Load() {
				t.Fatal("被压后的歌词重建没有记下来")
			}

			tc.sig.Set(false)
			tester.Frame()
			if app.lyricPending.Load() {
				t.Fatal("浮层关掉后没有补上被压后的歌词重建：歌词会永远停在旧的那一句")
			}
		})
	}
}

// TestLyricScrollCatchesUpAfterMenuCloses 守住压后不是丢：菜单关掉之后，歌词
// 列要跟上当前句（lastLyricLine 回到播放位置对应的那一句）。
func TestLyricScrollCatchesUpAfterMenuCloses(t *testing.T) {
	app, _, tester := npMenuApp(t, testQRCXML)
	windowMode(app)

	if err := tester.Click("更多操作"); err != nil {
		t.Fatalf("打不开 ⋮ 菜单：%v", err)
	}
	tester.Frame()

	forceLyricLineMoved(app)
	app.onTick()
	if !app.lyricPending.Load() {
		t.Fatal("菜单开着时歌词换行没有被压后")
	}

	app.npMoreOpen.Set(false)
	// 页面开合/标题入场还在跑时 invalidate 走 npDirty，等它落定再补；这里把
	// 时间推过去，让被压后的那次重建真的发生。
	tester.Advance(700 * time.Millisecond)
	tester.Frame()

	want := app.PL.LyricIndex(app.lyricClockAt(app.PL.Position()))
	if app.lastLyricLine != want {
		t.Fatalf("菜单关掉后歌词仍停在第 %d 句，期望跟到第 %d 句：被压后的重建没补上",
			app.lastLyricLine, want)
	}
}

// ===== 后台回填同样不得拆掉开着的浮层 =====
//
// 病根与歌词那条同源，只是走的是另一条入口：封面落地、模糊底、取色、评论数、
// 页面动画落定这些【后台回填】到达时也会整页重建。浮层开着时它们会把菜单拆
// 掉重建——按住 ⋮ 菜单里的步进器连发时，封面一张加载完就断一次
// （TestNowPlayingMoreMenuLyricSizeHoldKeepsRepeating 的偶发失败就是这条）。
//
// 例外只有一个：浮层自己要的数据（流参数探测、可播档位探测）必须照常重建，
// 否则开着的浮层会一直停在「探测中…」/完整档位表。
//
// 这两条直接对重建入口做断言，不渲染窗口：窗口口径的 Tester 里，后台协程
// （封面挑档、档位探测）会与测试主协程并发 bump frame，那是另一码事，不该由
// 这两条测试去碰。

// backfillApp 是一个只有信号、没有窗口的 App：重建入口只看信号与压后条件，
// 置 frameLoopOff 让 rebuildOnView 真的 bump frame（窗口口径）。
func backfillApp() *App {
	app := &App{}
	app.initSignals()
	app.frameLoopOff = true
	return app
}

// TestBackfillHeldWhileOverlayOpen 逐个浮层守住：浮层开着时后台回填不整页重建，
// 关掉之后补上。
func TestBackfillHeldWhileOverlayOpen(t *testing.T) {
	app := backfillApp()

	cases := []struct {
		name string
		sig  *ui.Signal[bool]
	}{
		{"⋮ 菜单", app.npMoreOpen},
		{"跳转歌手次级菜单", app.npSingerOpen},
		{"音频流信息浮窗", app.npQInfoOpen},
		{"切档菜单", app.qualityOpen},
		{"音量浮窗", app.volOpen},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app.asyncPending.Store(false)
			tc.sig.Set(true)
			frame := app.frame.Peek()

			app.invalidateAsync() // 封面 / 模糊底 / 取色 / 评论数回填
			if got := app.frame.Peek(); got != frame {
				t.Fatalf("浮层开着时后台回填重建了整页（frame %d → %d）：浮层会被拆掉重建", frame, got)
			}
			if !app.asyncPending.Load() {
				t.Fatal("被压后的后台回填没有记下来")
			}

			// 浮层关掉（View 里的 Watch 就是这么调 flushAsyncPending 的）。
			tc.sig.Set(false)
			app.flushAsyncPending()
			if app.asyncPending.Load() {
				t.Fatal("浮层关掉后没有补上被压后的后台回填")
			}
			if app.frame.Peek() == frame {
				t.Fatal("浮层关掉后补的重建没有真的发生")
			}
		})
	}
}

// TestOverlayOwnDataStillRefreshes 守住例外：浮层自己要的数据回来时必须照常
// 重建（不然它一直停在「探测中…」）；而同一份数据在【别的】浮层开着时仍然
// 压后，不为它把那个浮层拆掉。
func TestOverlayOwnDataStillRefreshes(t *testing.T) {
	app := backfillApp()

	// 流信息浮窗开着：探测回来要立刻重建。
	app.npQInfoOpen.Set(true)
	frame := app.frame.Peek()
	app.qinfoRedraw()
	if got := app.frame.Peek(); got == frame {
		t.Fatal("流信息浮窗开着，探测回来却没有重建：它会一直停在「探测中…」")
	}

	// 切档菜单开着：档位详情回来同样要立刻重建。
	app.npQInfoOpen.Set(false)
	app.qualityOpen.Set(true)
	frame = app.frame.Peek()
	app.tiersRedraw()
	if got := app.frame.Peek(); got == frame {
		t.Fatal("切档菜单开着，档位详情回来却没有重建：菜单会一直停在完整档位表")
	}

	// 换成 ⋮ 菜单开着：这两份数据都不是它要的，按后台回填压后。
	app.qualityOpen.Set(false)
	app.npMoreOpen.Set(true)
	app.asyncPending.Store(false)
	frame = app.frame.Peek()
	app.qinfoRedraw()
	app.tiersRedraw()
	if got := app.frame.Peek(); got != frame {
		t.Fatalf("⋮ 菜单开着时别的浮层的数据重建了整页（frame %d → %d）：菜单会被拆掉重建", frame, got)
	}
	if !app.asyncPending.Load() {
		t.Fatal("被压后的后台回填没有记下来")
	}
}

// TestLyricKeepsFollowingWhileOverlayOpen 守住「开着 ⋮ 菜单/音质浮窗时歌词
// 仍然换行、高亮、自动滚到当前句」。
//
// 用户反馈：正在播放页开着更多菜单（或音质详情浮窗）时，歌词不再继续滚动，
// 高亮也停在旧句。病根是歌词驱动的重建整个压在浮层关闭后（lyricPending），
// 而「当前句变了 → 起跟随」发生在 lyricColumn 的构建里：没有构建就没有换行
// 检测，也没有跟随目标。修法是把歌词列从整页重建里拆出来，自带局部 Dynamic
// 和独立信号 lyricFrame；浮层开着时只 bump 这个信号重挂歌词子树，根 frame
// 仍不重建，菜单/浮窗不闪、点击不丢；浮层关掉后照旧补一次整页重建。
//
// 这条测试用窗口口径（滚动不整页重建），并直接断言根 frame 不变、菜单项仍
// 在且点得中，最后再确认歌词已跟到新的一句并滚出位移。
func TestLyricKeepsFollowingWhileOverlayOpen(t *testing.T) {
	eng := &seekEngine{pos: 4.5}
	app, tester := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, lyricFollowQRC(40), "", eng)
	app.PL.StartTicker()
	waitLyricIndex(t, app, 3)
	tester.Frame()
	settleLyricFollow(t, app, tester)
	// 让开场/标题/跟随的收尾动画先全部落定，再切窗口口径。
	tester.Advance(800 * time.Millisecond)
	tester.Frame()
	windowMode(app)

	if err := tester.Click("更多操作"); err != nil {
		t.Fatalf("打不开 ⋮ 菜单：%v", err)
	}
	tester.Frame()
	if !app.npMoreOpen.Get() {
		t.Fatal("⋮ 菜单没开")
	}
	frame := app.frame.Peek()
	before := app.npScroll.Y()

	// 播放推进到第 12 句（12.5s）：只走窗口线程的心跳换行路径（applyTickOnView），
	// 不触发整页 invalidate。
	eng.set(12.5)
	app.PL.SeekTo(12.5 / 269)
	app.applyTickOnView(app.PL.Position())
	tester.Frame()
	// 跟随动画在帧链里推进；菜单开着它也应该照常走完。
	tester.Advance(500 * time.Millisecond)
	tester.Frame()

	if got := app.frame.Peek(); got != frame {
		t.Fatalf("浮层开着时歌词换行重建了整页（frame %d → %d）：菜单/浮窗会被拆掉重建", frame, got)
	}
	if !app.npMoreOpen.Get() {
		t.Fatal("歌词换行把 ⋮ 菜单关了")
	}
	if _, ok := tester.Find("同名搜索"); !ok {
		t.Fatalf("歌词换行后菜单项消失；当前帧文本：%v", tester.Texts())
	}
	want := app.PL.LyricIndex(app.lyricClockAt(app.PL.Position()))
	if app.lastLyricLine != want {
		t.Fatalf("菜单开着时歌词高亮仍停在旧句：lastLyricLine=%d，期望 %d", app.lastLyricLine, want)
	}
	if app.npFollow.pending || app.npFollow.active {
		t.Fatalf("菜单开着时歌词跟随没有走完：%+v", app.npFollow)
	}
	if app.npRowLine != want {
		t.Fatalf("菜单开着时跟随目标行是 %d，期望 %d", app.npRowLine, want)
	}
	if after := app.npScroll.Y(); after <= before+100 {
		t.Fatalf("菜单开着时歌词没有自动滚到当前句：Y %.1f → %.1f", before, after)
	}
	if _, ok := tester.Find(fmtLyricLineText(want)); !ok {
		t.Fatalf("菜单开着时当前句没有出现在视口里；当前帧文本：%v", tester.Texts())
	}
	// 点菜单项照常生效：歌词子树重建没有丢掉按压/点击。
	if err := tester.Click("同名搜索"); err != nil {
		t.Fatalf("歌词换行后点不到菜单项：%v", err)
	}
	tester.Frame()
	if got := app.Router.Path(); got != "/search" {
		t.Fatalf("歌词子树重建后菜单项点击落空：path=%q，期望 /search", got)
	}
}

// fmtLyricLineText 给出 lyricFollowQRC 里第 idx 句（从 0 起）的文本。
func fmtLyricLineText(idx int) string {
	return "第" + strconv.Itoa(idx+1) + "句"
}

// TestLyricSubtreeRebuildHeldDuringPress 守住「按住歌词行时歌词子树重建要
// 压后」：那一刻重挂歌词树会把指针下的行换掉，松手的点击（跳转到该句）
// 就落空；压后的更新要在手势结束后补上，不能永远停在旧高亮。
func TestLyricSubtreeRebuildHeldDuringPress(t *testing.T) {
	eng := &seekEngine{pos: 4.5}
	app, tester := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, lyricFollowQRC(40), "", eng)
	app.PL.StartTicker()
	waitLyricIndex(t, app, 3)
	tester.Frame()
	settleLyricFollow(t, app, tester)
	tester.Advance(800 * time.Millisecond)
	tester.Frame()
	windowMode(app)

	r := mustFind(t, tester, "第6句")
	p := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	tester.PressButton(p, 0, 1)
	before := app.lyricFrame.Peek()
	frame := app.frame.Peek()
	app.invalidateLyricOnView()
	if got := app.lyricFrame.Peek(); got != before {
		t.Fatalf("按住歌词行时歌词子树被重挂了（lyricFrame %d → %d）：按下的行会被换掉", before, got)
	}
	if got := app.frame.Peek(); got != frame {
		t.Fatalf("按住歌词行时触发了整页重建（frame %d → %d）", frame, got)
	}
	tester.ReleaseButton(p, 0)
	if got := app.PL.Position(); got < 5.5 || got > 6.5 {
		t.Fatalf("按住歌词行期间来了歌词更新，松手后点击落空：位置停在 %.2f，期望跳到第6句 6s 附近", got)
	}
	tester.Frame()
	if got := app.lyricFrame.Peek(); got == before {
		t.Fatal("松手后没有补上被压后的歌词子树重建")
	}
}

// TestLyricCatchUpAfterSeekDragEnds 守住「拖进度条期间被压后的歌词子树更新，
// 松开/取消后要补上」。
//
// 用户反馈：拖进度条时歌词换行被压后，松手（或系统取消手势）后高亮仍停在
// 旧句，拖完暂停就再也不动。病根是 seekDragging 期间 bumpLyricOnView 只把
// 重建记进 lyricDeferred，而 playerbar 的 PointerRelease/PointerCancel 清
// seekDragging 后没有调 scheduleLyricDeferredFlush。修法是在这两处补上，
// 并按手势结束后的下一拍只补一次歌词子树重建。这条测试断言拖动期间不重建、
// 结束 lyricFrame 前进且高亮跟到当前句。
func TestLyricCatchUpAfterSeekDragEnds(t *testing.T) {
	for _, tc := range []struct {
		name   string
		cancel bool
	}{
		{"松开", false},
		{"取消", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			eng := &seekEngine{pos: 4.5}
			// 120 句足够覆盖播放条中段（30%）松手后的落点（约 80s），
			// 释放按正常进度条手势走，不去压左侧控件区。
			app, tester := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, lyricFollowQRC(120), "", eng)
			app.PL.StartTicker()
			waitLyricIndex(t, app, 3)
			tester.Frame()
			settleLyricFollow(t, app, tester)
			tester.Advance(800 * time.Millisecond)
			tester.Frame()
			windowMode(app)

			r := mustFind(t, tester, "播放进度")
			y := r.Y + r.H/2
			dur := app.PL.Duration()
			if dur <= 0 {
				dur = 269
			}
			const targetPos = 12.5
			p := ui.Point{X: r.X + r.W*0.30, Y: y}
			tester.PressButton(p, 0, 1)
			if !app.seekDragging.Load() {
				t.Fatal("按在播放条上没有进入拖动状态")
			}
			before := app.lyricFrame.Peek()

			// 拖动期间播放推进到第 12 句：歌词换行被 seekDragging 压后。
			eng.set(targetPos)
			app.PL.SeekTo(targetPos / dur)
			app.applyTickOnView(targetPos)
			tester.Frame()
			if got := app.lyricFrame.Peek(); got != before {
				t.Fatalf("拖进度条期间歌词子树被重挂了（lyricFrame %d → %d）", before, got)
			}

			if tc.cancel {
				tester.CancelPress()
			} else {
				tester.ReleaseButton(p, 0)
			}
			if app.seekDragging.Load() {
				t.Fatal("拖动结束后 seekDragging 仍为 true")
			}
			tester.Frame()
			if got := app.lyricFrame.Peek(); got <= before {
				t.Fatalf("拖动结束后没有补上被压后的歌词子树重建（lyricFrame %d → %d）", before, got)
			}
			for i := 0; i < 150 && (app.npFollow.pending || app.npFollow.active); i++ {
				tester.Advance(16 * time.Millisecond)
			}
			tester.Frame()
			want := app.PL.LyricIndex(app.lyricClockAt(app.PL.Position()))
			if app.lastLyricLine != want {
				t.Fatalf("拖动结束后歌词高亮停在旧句：lastLyricLine=%d，期望 %d", app.lastLyricLine, want)
			}
			if app.npRowLine != want {
				t.Fatalf("拖动结束后跟随目标行是 %d，期望 %d", app.npRowLine, want)
			}
		})
	}
}
