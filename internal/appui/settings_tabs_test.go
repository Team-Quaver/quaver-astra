package appui

import (
	"testing"

	"github.com/Team-Quaver/quaver-astra/internal/backend"

	"github.com/egoist/mygo/ui"
)

// TestSettingsTabsSwitchOnFirstVisit 守「刚启动时打开设置页，标签点不动」。
//
// 病根：根 ui.Dynamic 只在自己的顶层读 a.settings.tab（app.go），而页面正文
// 是经 Router.View 的 Untrack 边界建的。标签信号若由页面自己第一次懒建，根
// Dynamic 那一轮已经跑完、订阅不到它——点标签只写信号（高亮会动），内容不
// 换，要等下一次别的重建才碰巧订阅上。Tester 每帧强制整树重建，会把这条
// 掩盖，所以这里用窗口口径（frameLoopOff）跑。
func TestSettingsTabsSwitchOnFirstVisit(t *testing.T) {
	app := loggedApp(t)
	windowMode(app)
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()

	if !tester.HasText("主题") {
		t.Fatalf("外观标签的内容没建出来；文本：%v", tester.Texts())
	}
	if err := tester.Click("播放"); err != nil {
		t.Fatalf("点不到「播放」标签：%v", err)
	}
	if !tester.HasText("播放后端") {
		t.Fatalf("点「播放」标签后内容没换；文本：%v", tester.Texts())
	}
}

// TestSearchTabsSwitchOnFirstVisit 是同一条病根在搜索页上的样子：标签信号
// 同样由页面懒建，第一次进搜索页时根 Dynamic 订阅不到。
func TestSearchTabsSwitchOnFirstVisit(t *testing.T) {
	app := newTestApp(t)
	windowMode(app)
	// 根视图在这里就建好了（路由停在 /settings）：View 里的 Watch 订阅的是
	// 这一刻的路由，之后换成搜索页不会再触发 resetSearch 把预置数据清掉。
	tester := ui.NewTester(app.View, testWinW, testWinH)
	app.Router = ui.NewRouter("/search?kw=周杰伦")
	app.singers = map[string]*singerState{"s1": {loaded: true, name: "周杰伦"}}
	app.search.kw = "周杰伦"
	app.search.loadedTab = searchTabSongs
	app.search.tabs = [searchTabCount]searchTabData{
		searchTabSongs:   {loaded: true},
		searchTabSingers: {loaded: true, singers: []backend.SearchSinger{{Mid: "s1", Name: "周杰伦", SongNum: 128}}},
	}
	// 窗口口径下只有应用自己发起的重建才换页。
	app.invalidate()
	tester.Frame()

	if err := tester.Click("歌手"); err != nil {
		t.Fatalf("点不到「歌手」标签：%v", err)
	}
	if !tester.HasText("128 首") {
		t.Fatalf("点「歌手」标签后内容没换；文本：%v", tester.Texts())
	}
}
