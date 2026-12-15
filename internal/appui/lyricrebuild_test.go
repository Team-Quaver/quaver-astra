package appui

import (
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
