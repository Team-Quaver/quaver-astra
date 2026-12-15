package appui

import (
	"testing"

	"github.com/Team-Quaver/quaver-astra/internal/backend"

	"github.com/egoist/mygo/ui"
)

// homeToplistApp 造一个只带排行榜分类的首页：两个分类各一张榜单卡。
//
// windowed 为真时用窗口口径（frameLoopOff）：Tester 不再每帧强制整树重建，
// 只有应用自己发起的重建才换页——真实窗口就是这样。
func homeToplistApp(t *testing.T, windowed bool) (*App, *ui.Tester) {
	t.Helper()
	app := loggedApp(t)
	if windowed {
		windowMode(app)
	}
	app.Router = ui.NewRouter("/")
	app.home = homeState{
		loaded:    true,
		topLoaded: true,
		topGroups: []backend.ToplistGroup{
			{Name: "巅峰榜", Toplists: []backend.ToplistSummary{{ID: 4, Title: "热歌榜", UpdateTips: "每日更新"}}},
			{Name: "特色榜", Toplists: []backend.ToplistSummary{{ID: 26, Title: "新歌榜", UpdateTips: "每日更新"}}},
		},
	}
	// 窗口给高一些：排行榜是首页最后一块，矮窗口里它在折叠线以下，点不到。
	tester := ui.NewTester(app.View, testWinW, 1600)
	tester.Frame()
	return app, tester
}

// TestHomeToplistGroupTabSwitches 守「首页排行榜的分类标签点了没反应，要切到
// 别的页面再回来才生效」。
//
// 病根：标签的 OnClick 只写普通字段 st.topGroup，没有 invalidate。MyGo 1.0 的
// 视图是保留式的，普通字段不会自己唤醒根 Dynamic——真实窗口里只有别的重建
// （切路由、后台回填）碰巧发生时才会带上新分类，看起来就是点击无效。
// Tester 默认每帧强制整树重建，会把这条掩盖，所以用窗口口径跑。
func TestHomeToplistGroupTabSwitches(t *testing.T) {
	app, tester := homeToplistApp(t, true)

	if !tester.HasExactText("热歌榜") {
		t.Fatalf("首屏没有默认分类的榜单；文本：%v", tester.Texts())
	}
	if err := tester.Click("特色榜"); err != nil {
		t.Fatalf("点不到「特色榜」分类：%v", err)
	}
	if app.home.topGroup != 1 {
		t.Fatalf("点「特色榜」后 topGroup = %d，应为 1", app.home.topGroup)
	}
	if !tester.HasExactText("新歌榜") {
		t.Fatalf("点「特色榜」后榜单没换成新分类；文本：%v", tester.Texts())
	}
	if tester.HasExactText("热歌榜") {
		t.Fatalf("点「特色榜」后旧分类的榜单还在；文本：%v", tester.Texts())
	}
}

// TestHomeToplistGroupTabSurvivesRebuildDuringPress 守「按下分类标签的瞬间首页
// 被后台回填重建，松开后点击被吞」。
//
// 病根：首页的封面是异步回填的，回填会 invalidate 整页；按下期间重建会把按
// 下的节点换掉，release 落空。分类标签要 keepPress，让重建压后到松手。
func TestHomeToplistGroupTabSurvivesRebuildDuringPress(t *testing.T) {
	app, tester := homeToplistApp(t, false)

	r := mustFind(t, tester, "特色榜")
	at := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	tester.PressButton(at, 0, 1)
	// 按住期间后台数据到达：整页重建。
	app.invalidate()
	tester.Frame()
	tester.ReleaseButton(at, 0)

	if app.home.topGroup != 1 {
		t.Fatalf("按住期间重建后点击被吞：topGroup = %d，应为 1", app.home.topGroup)
	}
	if !tester.HasExactText("新歌榜") {
		t.Fatalf("松手后榜单没换成新分类；文本：%v", tester.Texts())
	}
}
