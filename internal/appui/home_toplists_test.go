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

// TestHomeToplistFeaturedShowsRestOfGroup 守「巅峰榜分类只剩四个主榜 Top5
// 卡片，同分类的其他榜（巅峰潮流榜、分享热度榜…）全被丢掉」。
//
// 病根：featured 分支只遍历 featuredToplistTitles 渲染四张 Top5 卡，g.Toplists
// 里的其余条目根本没进视图。修法：四张特写卡保持不变，下面用现有
// toplistGrid/toplistCard 补齐其余榜；按 trim 后标题精确去重（四个主榜不重复
// 出现），id=0 的占位项跳过。这里的榜单标题取自真实 /top/category 响应。
func TestHomeToplistFeaturedShowsRestOfGroup(t *testing.T) {
	app := loggedApp(t)
	app.Router = ui.NewRouter("/")
	app.home = homeState{
		loaded:    true,
		topLoaded: true,
		topGroups: []backend.ToplistGroup{{
			Name: "巅峰榜",
			Toplists: []backend.ToplistSummary{
				{ID: 135, Title: "巅峰潮流榜", UpdateTips: "QQ音乐 x 微博"},
				{ID: 62, Title: "飙升榜", UpdateTips: "24首歌新上榜"},
				{ID: 26, Title: "热歌榜", UpdateTips: "18首歌新上榜"},
				{ID: 427, Title: "新歌榜", UpdateTips: "22:00 更新"},
				{ID: 4, Title: "流行指数榜", UpdateTips: "每日更新"},
				{ID: 607, Title: "分享热度榜", UpdateTips: "每日更新"},
				{ID: 133, Title: "音乐指数榜", UpdateTips: "每分钟更新"},
				{ID: 134, Title: "畅销实体榜", UpdateTips: "每日更新"},
				{ID: 505, Title: "铃声榜", UpdateTips: "每日更新"},
				{ID: 67, Title: "听歌识曲榜", UpdateTips: "每日更新"},
				{ID: 136, Title: "收藏人气榜", UpdateTips: "8首新歌上榜"},
				{ID: 501, Title: "评论人气榜", UpdateTips: "实时更新"},
				{ID: 301, Title: "腾讯音乐榜", UpdateTips: "由你榜&浪潮榜"},
				{ID: 999, Title: "铃声榜", UpdateTips: "重复下发"}, // 标题重复只留第一条
				{ID: 0, Title: "占位榜", UpdateTips: "每日更新"},   // id=0 不可点，跳过
			},
		}},
	}
	tester := ui.NewTester(app.View, testWinW, 1800)
	tester.Frame()
	tester.Frame()

	rest := []string{
		"巅峰潮流榜", "分享热度榜", "音乐指数榜", "畅销实体榜",
		"铃声榜", "听歌识曲榜", "收藏人气榜", "评论人气榜", "腾讯音乐榜",
	}
	for _, title := range rest {
		if !tester.HasExactText(title) {
			t.Errorf("巅峰榜下缺少其余榜单 %q；当前文本：%v", title, tester.Texts())
		}
	}
	count := func(s string) int {
		n := 0
		for _, x := range tester.Texts() {
			if x == s {
				n++
			}
		}
		return n
	}
	for _, main := range featuredToplistTitles {
		if n := count(main); n != 1 {
			t.Errorf("主榜 %q 在视图里出现了 %d 次（4 张 Top5 特写之外不该再重复铺卡）", main, n)
		}
	}
	// 普通榜单卡同时带卡片 Label 与标题 Text，一张卡会贡献两次精确标题；
	// 重复下发的那张若被渲染，"重复下发"提示与额外标题都会出现。
	if tester.HasExactText("重复下发") {
		t.Error("重复下发的同标题榜单被铺出来了，应按标题精确去重")
	}
	if n := count("铃声榜"); n != 2 {
		t.Errorf("铃声榜应只有一张卡片（Label+Text 共 2 次），实际出现 %d 次", n)
	}
	if tester.HasExactText("占位榜") {
		t.Error("id=0 的占位榜单不该渲染出来（点不进详情）")
	}
	top5 := mustFind(t, tester, "飙升榜 Top 5")
	for _, title := range rest {
		if r := mustFind(t, tester, title); r.Y < top5.Y+top5.H {
			t.Errorf("其余榜单 %q 的 Y=%.1f 应在四张 Top5 特写卡下方（特写底 %.1f）", title, r.Y, top5.Y+top5.H)
		}
	}
}

// TestToplistCardMetaHugsTitle 守「单行标题榜单卡（视频号热歌榜）标题和
// 每日更新之间空出一整行」。
//
// 病根：toplistCard 的标题盒固定 Height(fz(35))（按两行预留），单行标题只
// 用掉一半，下面留出半行空洞；meta 盒也固定 Height(fz(16))。修法：标题与
// 更新提示都按内容高度自适应，卡片内部不再靠空洞对齐；两行标题仍完整折行、
// 不溢出。
func TestToplistCardMetaHugsTitle(t *testing.T) {
	longTitle := "这是一个非常非常长的榜单标题用来验证两行折行显示不会截断也不会溢出"
	app := loggedApp(t)
	app.Router = ui.NewRouter("/")
	app.home = homeState{
		loaded:    true,
		topLoaded: true,
		topGroups: []backend.ToplistGroup{{
			Name: "特色榜",
			Toplists: []backend.ToplistSummary{
				{ID: 1, Title: "视频号热歌榜", UpdateTips: "单行提示"},
				{ID: 2, Title: longTitle, UpdateTips: "两行提示"},
			},
		}},
	}
	tester := ui.NewTester(app.View, testWinW, 900)
	tester.Frame()
	tester.Frame()
	img := tester.Image()
	if img == nil {
		t.Fatal("无法取得渲染结果")
	}

	// 扫卡片封面下方到 meta 顶部之间的文字墨迹行：标题是文字，ink 行范围
	// 就是实际渲染出来的行盒位置（不依赖 Find 只能拿到卡片整体矩形）。
	inkRows := func(card, meta ui.Rect) (first, last int) {
		first, last = -1, -1
		coverBottom := card.Y + card.W // 封面 AspectRatio(1)
		bg := at(img, int(card.X+3), int(coverBottom)+3)
		for y := int(coverBottom); y < int(meta.Y); y++ {
			ink := 0
			for x := int(card.X) + 2; x < int(card.X+card.W)-2; x++ {
				c := at(img, x, y)
				d := absDiff(int(c.R), int(bg.R)) + absDiff(int(c.G), int(bg.G)) + absDiff(int(c.B), int(bg.B))
				if d > 80 {
					ink++
				}
			}
			if ink > 0 {
				if first < 0 {
					first = y
				}
				last = y
			}
		}
		return first, last
	}

	singleCard := mustFind(t, tester, "视频号热歌榜")
	singleMeta := mustFind(t, tester, "单行提示")
	sFirst, sLast := inkRows(singleCard, singleMeta)
	if sFirst < 0 {
		t.Fatal("单行标题没有渲染出文字墨迹")
	}
	singleGap := singleMeta.Y - float32(sLast+1)
	if singleGap <= 0 || singleGap > 16 {
		t.Errorf("单行标题文字底边到更新提示顶边间距 %.1f，应约等于卡片 Gap(7)+行高余量（不是旧版标题盒留下的 ~35）",
			singleGap)
	}

	longCard := mustFind(t, tester, longTitle)
	longMeta := mustFind(t, tester, "两行提示")
	lFirst, lLast := inkRows(longCard, longMeta)
	if lFirst < 0 {
		t.Fatal("两行标题没有渲染出文字墨迹")
	}
	longGap := longMeta.Y - float32(lLast+1)
	if longGap <= 0 || longGap > 16 {
		t.Errorf("两行标题文字底边到更新提示顶边间距 %.1f，应紧跟其后（约 Gap 7）", longGap)
	}
	singleSpan := sLast - sFirst + 1
	longSpan := lLast - lFirst + 1
	if float32(longSpan) <= float32(singleSpan)*1.5 {
		t.Errorf("长标题只渲染出 %d 行高墨迹（单行 %d），说明两行标题被截断或没折行",
			longSpan, singleSpan)
	}
	if longMeta.Y <= singleMeta.Y+float32(singleSpan) {
		t.Errorf("两行标题没有把更新提示向下推（单行 meta y=%.1f，两行 meta y=%.1f）",
			singleMeta.Y, longMeta.Y)
	}
	if longMeta.Y+longMeta.H > longCard.Y+longCard.H+1 {
		t.Errorf("两行标题卡片的更新提示超出卡片底边：meta 底 %.1f，卡片底 %.1f",
			longMeta.Y+longMeta.H, longCard.Y+longCard.H)
	}
}
