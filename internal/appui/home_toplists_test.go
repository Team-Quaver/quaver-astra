package appui

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/player"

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

// featuredFixtureApp 造一个首页「巅峰榜」分类带四个主榜、特色榜带一个
// 「国风热歌榜」的 App，用来验证主榜 Top5 卡片与精确标题匹配。
type featuredBackend struct{ loggedBackend }

func (featuredBackend) Resolve(string, string, int64, string, []string, int64) (*player.StreamInfo, error) {
	return &player.StreamInfo{URL: "test://stream", Tier: "flac", TierLabel: "FLAC"}, nil
}

func featuredFixtureApp(t *testing.T) *App {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"info":{"title":"榜单"},"songs":[],"total":0}}`))
	}))
	t.Cleanup(srv.Close)
	app := loggedApp(t)
	// 用可成功起播的假后端，避免点击曲目后因取流失败触发自动跳歌。
	app.PL = player.New(featuredBackend{}, loadEngine{}, &nullPrefs{})
	app.API = backend.NewClient(srv.URL)
	app.Router = ui.NewRouter("/")
	app.home = homeState{
		loaded:    true,
		topLoaded: true,
		topGroups: []backend.ToplistGroup{
			{Name: "巅峰榜", Toplists: []backend.ToplistSummary{
				{ID: 1, Title: "飙升榜"},
				{ID: 2, Title: "热歌榜"},
				{ID: 3, Title: "新歌榜"},
				{ID: 4, Title: "流行指数榜"},
			}},
			{Name: "特色榜", Toplists: []backend.ToplistSummary{
				{ID: 5, Title: "国风热歌榜"},
			}},
		},
	}
	return app
}

// TestHomeToplistFeaturedCards 守首页「巅峰榜」下四个主榜的 Top5 卡片：
// 四张卡都在、每张显示 5 行曲目、点行从该曲目起播该榜、点「查看榜单」
// 进对应榜单详情；其他分类仍保持榜单卡片网格。
func TestHomeToplistFeaturedCards(t *testing.T) {
	app := featuredFixtureApp(t)
	cn := []string{"一", "二", "三", "四", "五"}
	songs := func(prefix string) []player.Song {
		out := make([]player.Song, 5)
		for i := range out {
			out[i] = player.Song{Mid: prefix + string(rune('a'+i)), Title: prefix + " 第" + cn[i] + "首", Artists: "歌手", Interval: 180}
		}
		return out
	}
	app.home.topFeat = map[string]*homeToplistFeature{
		"飙升榜":   {title: "飙升榜", id: 1, songs: songs("飙升"), loaded: true},
		"热歌榜":   {title: "热歌榜", id: 2, songs: songs("热歌"), loaded: true},
		"新歌榜":   {title: "新歌榜", id: 3, songs: nil, loaded: true, err: true},
		"流行指数榜": {title: "流行指数榜", id: 4, songs: songs("流行"), loaded: true},
	}
	tester := ui.NewTester(app.View, testWinW, 1600)
	tester.Frame()

	for _, title := range []string{"飙升榜", "热歌榜", "新歌榜", "流行指数榜"} {
		if !tester.HasExactText(title) {
			t.Errorf("巅峰榜下缺少主榜卡片 %q；当前文本：%v", title, tester.Texts())
		}
	}
	// 失败的新歌榜降级为封面 + 榜单名 + 查看榜单，不显示任何曲目。
	if tester.HasText("新歌 第一首") {
		t.Error("失败的主榜不该显示曲目行")
	}
	if !tester.HasText("查看榜单 >") {
		t.Error("降级卡片仍应有「查看榜单 >」入口")
	}

	// 点「查看榜单 >」进对应榜单详情。
	if err := tester.Click("查看榜单：飙升榜"); err != nil {
		t.Fatalf("点不到飙升榜的查看榜单：%v", err)
	}
	if got := app.Router.Path(); got != "/toplist/1" {
		t.Fatalf("查看榜单后路由 = %q，期望 /toplist/1", got)
	}

	// 回到首页点一行：从该曲目起播该榜（队列就是这张榜的 Top5）。
	app.Router = ui.NewRouter("/")
	tester = ui.NewTester(app.View, testWinW, 1600)
	tester.Frame()
	if err := tester.Click("热歌榜第3首"); err != nil {
		t.Fatalf("点不到热歌榜第三行：%v", err)
	}
	cur, ok := app.PL.Current()
	if !ok || cur.Mid != "热歌c" {
		t.Fatalf("点行后当前曲 = %q（ok=%v），期望热歌榜第三首", cur.Mid, ok)
	}

	// 特色榜仍是榜单卡片网格（点分类切换后不出现 Top5 卡片）。
	if err := tester.Click("特色榜"); err != nil {
		t.Fatalf("点不到特色榜分类：%v", err)
	}
	tester.Frame()
	if !tester.HasExactText("国风热歌榜") {
		t.Fatalf("特色榜网格缺少国风热歌榜；文本：%v", tester.Texts())
	}
}

// TestHomeToplistFeatureLoadAndDegrade 守四个主榜各自拉 ToplistDetail(id,1,5)：
// 单个榜 500 或空结果只把该卡片降级，其他榜正常显示 5 行；整块不报错也不
// 停在转圈上。
func TestHomeToplistFeatureLoadAndDegrade(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/top/1/detail":
			_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"info":{"id":1,"title":"飙升榜"},"songs":[` +
				`{"mid":"s1","name":"飙升一","singer":[{"name":"甲"}],"interval":200},` +
				`{"mid":"s2","name":"飙升二","singer":[{"name":"乙"}],"interval":210}],"total":2}}`))
		case "/top/2/detail":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":-1,"msg":"boom"}`))
		case "/top/3/detail":
			_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"info":{"id":3,"title":"新歌榜"},"songs":[],"total":0}}`))
		case "/top/4/detail":
			_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"info":{"id":4,"title":"流行指数榜"},"songs":[` +
				`{"mid":"p1","name":"流行一","singer":[{"name":"丙"}],"interval":220}],"total":1}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	app := loggedApp(t)
	app.API = backend.NewClient(srv.URL)
	app.Router = ui.NewRouter("/")
	app.home = homeState{
		loaded:    true,
		topLoaded: true,
		topGroups: []backend.ToplistGroup{{
			Name: "巅峰榜",
			Toplists: []backend.ToplistSummary{
				{ID: 1, Title: "飙升榜"}, {ID: 2, Title: "热歌榜"},
				{ID: 3, Title: "新歌榜"}, {ID: 4, Title: "流行指数榜"},
			},
		}},
	}
	app.startHomeToplistFeatures(&app.home)
	deadline := time.Now().Add(3 * time.Second)
	for {
		app.testMu.Lock()
		done := len(app.home.topFeat) == 4
		for _, c := range app.home.topFeat {
			done = done && c.loaded && !c.loading
		}
		app.testMu.Unlock()
		if done {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("四个主榜的 Top5 请求没有落地")
		}
		time.Sleep(5 * time.Millisecond)
	}
	tester := ui.NewTester(app.View, testWinW, 1600)
	tester.Frame()
	if !tester.HasText("飙升一 · 甲") || !tester.HasText("流行一 · 丙") {
		t.Fatalf("成功的主榜没有显示曲目行；文本：%v", tester.Texts())
	}
	if tester.HasText("飙升三") || tester.HasText("热歌") && tester.HasText("boom") {
		t.Errorf("失败/空的主榜不该把错误或多余行铺出来；文本：%v", tester.Texts())
	}
}
