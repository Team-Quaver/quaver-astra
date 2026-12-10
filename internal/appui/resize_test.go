package appui

import (
	"math"
	"testing"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/egoist/mygo/ui"
)

// windowMode 把 Tester 变成「窗口口径」：不每帧替应用重建，只留应用自己
// 发起的重建（invalidate / invalidateNow）。
func windowMode(app *App) { app.frameLoopOff = true }

// gridStep 返回第一行相邻两张卡片的 x 间距：卡宽 + 列间距。卡宽由引擎在
// 布局期按网格内容区算（auto-fill 轨道），窗口尺寸变化后重新布局才会变。
func gridStep(t *testing.T, tester *ui.Tester, titles []string) float32 {
	t.Helper()
	first := mustFind(t, tester, titles[0])
	for _, title := range titles[1:] {
		r := mustFind(t, tester, title)
		if r.Y > first.Y+0.5 {
			continue
		}
		return r.X - first.X
	}
	t.Fatal("第一行只有一张卡片，量不出列间距")
	return 0
}

// TestResizeRelayoutsGridWithoutRebuild 守住自适应框架的新口径：主界面的
// 卡片网格是引擎布局期的 auto-fill Grid，窗口缩放由引擎直接重排，卡宽与
// 列间距跟随新宽度、右侧不留空带，应用不必为此重建整棵保留树（frame 不
// bump）。拖拽窗口边缘因此无感，也不会在按住时把节点换掉、抢走点击。
func TestResizeRelayoutsGridWithoutRebuild(t *testing.T) {
	app := loggedApp(t)
	const n = 12
	titles := make([]string, n)
	lists := make([]backend.SonglistSummary, n)
	for i := range titles {
		titles[i] = "歌单 " + string(rune('A'+i))
		lists[i] = backend.SonglistSummary{ID: int64(i + 1), Title: titles[i], Listennum: int64(100 + i)}
	}
	app.favLists = favListsState{loaded: true, lists: lists, total: n}
	app.Router = ui.NewRouter("/favlists")

	tester := ui.NewTester(app.View, 1200, 800)
	tester.Frame()
	tester.Frame()
	windowMode(app)

	before := gridStep(t, tester, titles)
	frame := app.frame.Peek()

	tester.Resize(1700, 800)
	tester.Frame()
	tester.Frame()

	after := gridStep(t, tester, titles)
	if math.Abs(float64(after-before)) < 1 {
		t.Fatalf("窗口拉宽后列间距 %.1f 没有从 %.1f 变化：引擎没有按新宽度重排网格", after, before)
	}
	// 1700 宽、内容区左右各 24 内边距：auto-fill 算出 8 列，首行第 8 张卡
	// 的右缘应贴住内容区右缘，而不是停在旧宽度留下一条空带。
	last := mustFind(t, tester, titles[7])
	if math.Abs(float64(last.X+last.W-(1700-24))) > 1 {
		t.Fatalf("拉宽后首行末卡右缘 %.1f，应贴住内容区右缘 %d（引擎重排并铺满）", last.X+last.W, 1700-24)
	}
	if app.frame.Peek() != frame {
		t.Fatal("主界面缩放窗口触发了整树重建：自适应应在布局期由引擎完成，拖拽会卡顿/闪烁")
	}
}

// TestResizeWhilePressingSkipsRebuild 守住按住指针时缩放窗口不重建：主界面
// 缩放本就由引擎重排，不会换掉按下的节点，点击/拖动不会落空，也不需要在
// 松手后补一次重建。
func TestResizeWhilePressingSkipsRebuild(t *testing.T) {
	app := loggedApp(t)
	tester := ui.NewTester(app.View, 1200, 800)
	tester.Frame()
	tester.Frame()
	windowMode(app)

	app.setHold(true)
	frame := app.frame.Peek()
	tester.Resize(1700, 800)
	tester.Frame()
	tester.Frame()
	if app.heldInvalidate.Load() {
		t.Fatal("主界面缩放不再请求重建，按住期间不应记下待重建")
	}
	if app.frame.Peek() != frame {
		t.Fatal("按住期间窗口缩放触发了重建：按下的节点会被换掉，点击落空")
	}
	app.setHold(false)
	if app.heldInvalidate.Load() {
		t.Fatal("松手后不应留有待补的缩放重建")
	}
	if app.frame.Peek() != frame {
		t.Fatal("松手后补了一次缩放重建：新框架缩放由引擎重排，无需重建")
	}
}
