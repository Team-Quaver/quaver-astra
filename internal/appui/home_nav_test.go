package appui

import (
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

func homeNavFixture(t *testing.T) *App {
	t.Helper()
	app := loggedApp(t)
	app.Router = ui.NewRouter("/")
	app.home = homeState{
		loaded: true,
		recs: []backend.SonglistSummary{
			{ID: 1, Title: "今日循环", Listennum: 328000},
			{ID: 2, Title: "深夜通勤", Listennum: 182000},
			{ID: 3, Title: "华语新声", Listennum: 92000},
			{ID: 4, Title: "独立摇滚", Listennum: 76000},
		},
		newsong: []player.Song{
			{Mid: "n1", Title: "自由的你", Artists: "G.E.M.邓紫棋"},
			{Mid: "n2", Title: "以我之见", Artists: "谭维维"},
			{Mid: "n3", Title: "醒时歌", Artists: "周传雄/希林娜依高"},
		},
		ai:       []backend.SonglistSummary{{ID: 11, Title: "AI · 雨夜 Synthwave"}, {ID: 12, Title: "AI · 清晨 Neo Soul"}},
		aiLoaded: true,
		topGroups: []backend.ToplistGroup{{
			Name: "精选",
			Toplists: []backend.ToplistSummary{
				{ID: 4, Title: "热歌榜", UpdateTips: "每日更新"},
				{ID: 26, Title: "新歌榜", UpdateTips: "每日更新"},
			},
		}},
		topLoaded: true,
	}
	return app
}

func homeNavApp(t *testing.T) (*App, *ui.Tester) {
	t.Helper()
	app := homeNavFixture(t)
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	return app, tester
}

// homeNavWindowApp 造窗口口径的快捷跳转测试：只在应用自己 invalidate 时
// 重建整树，Tester 默认每帧强制重建会把「没人在滚动时重算高亮」掩盖掉。
// 窗口给矮一些，好让中段区块都能滚到视口顶部而不被 MaxY 夹住。
func homeNavWindowApp(t *testing.T, height float32) (*App, *ui.Tester) {
	t.Helper()
	app := homeNavFixture(t)
	windowMode(app)
	tester := ui.NewTester(app.View, testWinW, height)
	tester.Frame()
	tester.Frame() // 布局落地后测量 Effect 才拿得到区块顶部
	return app, tester
}

// TestHomeQuickNavRevealsAtRightEdgeAndHidesAway 快捷跳转在右侧中部
// 出现，指针离开后自动收起；它不能常驻盖住封面和卡片。
func TestHomeQuickNavRevealsAtRightEdgeAndHidesAway(t *testing.T) {
	app, tester := homeNavApp(t)
	if app.home.navShown {
		t.Fatal("首页首次渲染时快捷跳转不应展开")
	}

	gripX := float32(testWinW) - 4 - homeGripWidth/2
	gripY := float32(topBarH + (testWinH-topBarH-barH)/2)
	tester.MoveTo(ui.Point{X: gripX, Y: gripY})
	tester.Advance(220 * time.Millisecond)
	if !app.home.navShown {
		t.Fatal("指针移到右侧把手后快捷跳转没有展开")
	}
	if _, ok := tester.Find("跳转到排行榜"); !ok {
		t.Fatalf("展开后没有找到排行榜入口；当前帧文本：%v", tester.Texts())
	}

	tester.MoveTo(ui.Point{X: testWinW / 2, Y: testWinH / 2})
	tester.Advance(600 * time.Millisecond)
	if app.home.navShown {
		t.Fatalf("指针离开后快捷跳转没有自动收起：hideAt=%v now=%v",
			app.home.navHideAt, time.Now())
	}
}

// TestHomeQuickNavJumpsToSection 点排行榜入口后，首页滚动容器应滚到
// 排行榜区块，而不是把点击吞掉或跳去别的路由。
func TestHomeQuickNavJumpsToSection(t *testing.T) {
	app, tester := homeNavApp(t)

	gripX := float32(testWinW) - 4 - homeGripWidth/2
	gripY := float32(topBarH + (testWinH-topBarH-barH)/2)
	tester.MoveTo(ui.Point{X: gripX, Y: gripY})
	tester.Advance(220 * time.Millisecond)

	if err := tester.Click("跳转到排行榜"); err != nil {
		t.Fatalf("点击排行榜入口失败：%v", err)
	}
	tester.Advance(1500 * time.Millisecond)

	if app.home.scroll.Y() <= 0 {
		t.Fatal("点击排行榜后首页没有滚动")
	}
	if app.home.navActive != 4 {
		t.Fatalf("点击排行榜后激活项是 %d，想看到 4", app.home.navActive)
	}
	if app.Router.Path() != "/" {
		t.Fatalf("快捷跳转把路由切到了 %q", app.Router.Path())
	}
}

// TestHomeQuickNavRadioReturnsToTop 点无限电台应回到整页开头（问候与日期），
// 而不是把电台卡片贴到顶栏下面。
func TestHomeQuickNavRadioReturnsToTop(t *testing.T) {
	app, tester := homeNavApp(t)

	gripX := float32(testWinW) - 4 - homeGripWidth/2
	gripY := float32(topBarH + (testWinH-topBarH-barH)/2)
	tester.MoveTo(ui.Point{X: gripX, Y: gripY})
	tester.Advance(220 * time.Millisecond)

	if err := tester.Click("跳转到排行榜"); err != nil {
		t.Fatalf("点击排行榜入口失败：%v", err)
	}
	tester.Advance(1500 * time.Millisecond)
	if app.home.scroll.Y() <= 0 {
		t.Fatal("点击排行榜后首页没有滚动")
	}

	if err := tester.Click("跳转到无限电台"); err != nil {
		t.Fatalf("点击无限电台入口失败：%v", err)
	}
	tester.Advance(1500 * time.Millisecond)

	if app.home.scroll.Y() > 0.5 {
		t.Fatalf("点击无限电台后滚动位置是 %.1f，想回到 0", app.home.scroll.Y())
	}
	if app.home.navActive != 0 {
		t.Fatalf("点击无限电台后激活项是 %d，想看到 0", app.home.navActive)
	}
	if app.Router.Path() != "/" {
		t.Fatalf("回到顶部时路由被切到了 %q", app.Router.Path())
	}
}

// TestHomeQuickNavGripClickOpens：点右侧把手也要打开目录，并且点击给的
// 停留时间要够指针移进去（不能 420ms 就收）。回归：OnClick 只改普通字段
// 不 invalidate，真实窗口里点了完全没反应。
func TestHomeQuickNavGripClickOpens(t *testing.T) {
	app, tester := homeNavApp(t)
	grip := mustFind(t, tester, "快捷跳转")
	tester.ClickAt(ui.Point{X: grip.X + grip.W/2, Y: grip.Y + grip.H/2})
	tester.MoveTo(ui.Point{X: 200, Y: 200})
	tester.Advance(1 * time.Second)
	if !app.home.navShown {
		t.Fatal("点击把手后目录没有保持展开")
	}
	if _, ok := tester.Find("跳转到排行榜"); !ok {
		t.Fatalf("点击把手后目录没有出现；当前帧文本：%v", tester.Texts())
	}
}

var homeNavLabels = [...]string{"无限电台", "新歌速递", "推荐歌单", "AI 歌单", "排行榜"}

func openHomeNav(t *testing.T, tester *ui.Tester) {
	t.Helper()
	grip := mustFind(t, tester, "快捷跳转")
	tester.MoveTo(ui.Point{X: grip.X + grip.W/2, Y: grip.Y + grip.H/2})
	tester.Advance(220 * time.Millisecond)
	if _, ok := tester.Find("跳转到无限电台"); !ok {
		t.Fatalf("目录没有展开；当前帧文本：%v", tester.Texts())
	}
}

func homeNavScrollTo(t *testing.T, app *App, tester *ui.Tester, y float32) {
	t.Helper()
	app.home.scroll.ScrollTo(0, y)
	tester.Frame()
	tester.Frame()
}

func navAnchorTop(t *testing.T, app *App, i int) float32 {
	t.Helper()
	if i < 0 || i >= len(app.home.navAnchors) || !app.home.navAnchors[i].present {
		t.Fatalf("第 %d 个区块没有量到可用锚点（当前锚点=%v）", i, app.home.navAnchors)
	}
	return app.home.navAnchors[i].top
}

// assertNavSignalDiscipline 守 mygo 的信号纪律：视图体/Effect 不能写普通信号，
// 绑定/页面不能越界读未订阅的信号，Watch/Effect 的首跑必须真的读到信号
// （否则它永远不会再跑，高亮之类会静默失效）。
func assertNavSignalDiscipline(t *testing.T, tester *ui.Tester) {
	t.Helper()
	if w := tester.OwnedWrites(); len(w) > 0 {
		t.Errorf("视图体/memo/Effect 里写了信号：%v", w)
	}
	if u := tester.Untracked(); len(u) > 0 {
		t.Errorf("在绑定之外读了信号：%v", u)
	}
	if st := tester.StaticEffects(); len(st) > 0 {
		t.Errorf("Watch/Effect 首跑没读任何信号（永远不会再跑）：%v", st)
	}
}

// assertNavHighlight 断言目录里只有 want 这一项渲染成强调色高亮：
// 统计每个按钮矩形内接近默认强调色的像素（激活项的文字/短横线/底色），
// 不是只读普通字段——字段对了但样式绑定没跑，这里会直接失败。
func assertNavHighlight(t *testing.T, tester *ui.Tester, want int) {
	t.Helper()
	img := tester.Image()
	if img == nil {
		t.Fatal("无法取得渲染结果")
	}
	scores := make([]int, len(homeNavLabels))
	for i, label := range homeNavLabels {
		r := mustFind(t, tester, "跳转到"+label)
		area := rectPx(img, r)
		for y := area.Min.Y; y < area.Max.Y; y++ {
			for x := area.Min.X; x < area.Max.X; x++ {
				c := at(img, x, y)
				if absDiff(int(c.R), int(defaultAccent.R)) < 45 &&
					absDiff(int(c.G), int(defaultAccent.G)) < 45 &&
					absDiff(int(c.B), int(defaultAccent.B)) < 45 {
					scores[i]++
				}
			}
		}
	}
	if scores[want] < 80 {
		t.Fatalf("高亮项 %q 的强调色像素只有 %d，没渲染出激活态（各项=%v）",
			homeNavLabels[want], scores[want], scores)
	}
	for i, n := range scores {
		if i != want && n*4 > scores[want] {
			t.Errorf("滚动后应只有 %q 高亮，但 %q 也有 %d 个强调色像素（各项=%v）",
				homeNavLabels[want], homeNavLabels[i], n, scores)
		}
	}
}

// TestHomeQuickNavHighlightFollowsScroll 守「右侧目录永远高亮无限电台，不跟
// 首页滚动位置走」。
//
// 用户反馈：不管首页滚到哪，右侧快捷跳转高亮的都是「无限电台」，只有手动点
// 某一项才会变。病根有两层：homeActiveSection 在视图体里读本次刚建出、尚未
// 布局的 anchor.LayoutBounds()（全 0），best 退化成 -1 落回 navActive；滚轮/
// 拖动滚动条又没有任何响应式绑定在读 ScrollState.Y，不会重算。修法是把测量
// 放到布局后的 Effect，激活项由 Watch 订阅 scroll.Y 写 navActiveSig，按钮
// 用样式绑定跟随，不重建整页。
//
// 这条守：不点任何东西、只改滚动位置，目录的渲染高亮随区块变化；页面最底
// 时最后一项「排行榜」能亮；滚回顶部时第一项「无限电台」亮；整个滚动过程
// 没有整页重建（frame/Remakes/invalidateN 都不动）。
func TestHomeQuickNavHighlightFollowsScroll(t *testing.T) {
	app, tester := homeNavWindowApp(t, 420)
	if !app.home.navAnchorOK {
		t.Fatal("布局后没有量到各区块顶部，高亮无从计算")
	}
	openHomeNav(t, tester)

	frames := app.frame.Peek()
	remakes := len(tester.Remakes())
	invalids := app.invalidateN.Load()

	if got := app.home.navActive; got != 0 {
		t.Fatalf("顶部激活项 = %d，应为第一项 0", got)
	}
	assertNavHighlight(t, tester, 0)

	steps := []struct {
		name string
		y    float32
		want int
	}{
		{"推荐歌单", navAnchorTop(t, app, 2), 2},
		{"AI 歌单", navAnchorTop(t, app, 3), 3},
		{"排行榜(滚到底)", app.home.scroll.MaxY(), 4},
		{"回到顶部", 0, 0},
	}
	for _, step := range steps {
		homeNavScrollTo(t, app, tester, step.y)
		if got := app.home.navActive; got != step.want {
			t.Errorf("滚到「%s」(y=%.1f) 后激活项 = %d，应为 %d（锚点=%v，scrollY=%.1f）",
				step.name, step.y, got, step.want, app.home.navAnchors, app.home.scroll.Y())
		}
		assertNavHighlight(t, tester, step.want)
	}

	if got := app.frame.Peek(); got != frames {
		t.Errorf("只滚动就触发了整页重建：frame %d → %d", frames, got)
	}
	if got := len(tester.Remakes()); got != remakes {
		t.Errorf("只滚动就重挂了 Dynamic 子树：Remakes %d → %d", remakes, got)
	}
	if got := app.invalidateN.Load(); got != invalids {
		t.Errorf("只滚动就发起了 invalidate：%d → %d", invalids, got)
	}
	assertNavSignalDiscipline(t, tester)
}

// TestHomeQuickNavHighlightUpdatesWhileCollapsed 守「目录收起时滚了页面，
// 就近展开第一帧高亮还是旧项」：收起时按钮不建，激活项仍要跟着滚动算出来。
func TestHomeQuickNavHighlightUpdatesWhileCollapsed(t *testing.T) {
	app, tester := homeNavWindowApp(t, 420)
	if app.home.navShown {
		t.Fatal("首次渲染时目录不应展开")
	}
	homeNavScrollTo(t, app, tester, navAnchorTop(t, app, 3))
	if got := app.home.navActive; got != 3 {
		t.Fatalf("目录收起时滚到 AI 歌单，激活项 = %d，应为 3", got)
	}
	openHomeNav(t, tester)
	if got := app.home.navActive; got != 3 {
		t.Fatalf("展开后激活项 = %d，应从 3 开始（第一帧就正确）", got)
	}
	assertNavHighlight(t, tester, 3)
	assertNavSignalDiscipline(t, tester)
}

// TestHomeQuickNavClickHoldsHighlightWhileScrolling 守点击后的平滑滚动期
// 间高亮保持刚点的项（st.scrolling），落定后仍与所在区块一致。
func TestHomeQuickNavClickHoldsHighlightWhileScrolling(t *testing.T) {
	app, tester := homeNavWindowApp(t, 420)
	openHomeNav(t, tester)
	if err := tester.Click("跳转到推荐歌单"); err != nil {
		t.Fatalf("点击推荐歌单入口失败：%v", err)
	}
	tester.Advance(100 * time.Millisecond)
	if !app.home.scrolling {
		t.Fatal("点击后平滑滚动没有进行中")
	}
	if got := app.home.navActive; got != 2 {
		t.Fatalf("平滑滚动途中激活项 = %d，应保持点击的 2", got)
	}
	assertNavHighlight(t, tester, 2)

	tester.Advance(800 * time.Millisecond)
	if app.home.scrolling {
		t.Fatal("平滑滚动没有落定")
	}
	if got := app.home.navActive; got != 2 {
		t.Fatalf("平滑滚动落定后激活项 = %d，应为实际所在的 2", got)
	}
	assertNavHighlight(t, tester, 2)
	assertNavSignalDiscipline(t, tester)
}

// TestHomeQuickNavWheelOverLayerScrollsPage 守目录展开时指针压在目录上
// 滚轮仍能滚首页：目录是 ScrollView 的兄弟浮层，不转发滚轮的话页面不动。
func TestHomeQuickNavWheelOverLayerScrollsPage(t *testing.T) {
	app, tester := homeNavWindowApp(t, 420)
	openHomeNav(t, tester)
	item := mustFind(t, tester, "跳转到推荐歌单")
	at := ui.Point{X: item.X + item.W/2, Y: item.Y + item.H/2}
	before := app.home.scroll.Y()
	tester.Scroll(at, 0, 300)
	tester.Frame()
	if after := app.home.scroll.Y(); after <= before {
		t.Fatalf("指针压在目录上滚动滚轮，首页偏移仍停在 %.1f（没有转发给 ScrollView）", after)
	}
	if got := app.home.navActive; got != 2 {
		t.Errorf("在目录上滚轮滚到推荐歌单附近，激活项 = %d，应为 2", got)
	}
	assertNavHighlight(t, tester, 2)
	assertNavSignalDiscipline(t, tester)
}

// TestHomeNavPickSkipsMissingAnchor 守缺失区块的判定口径：不存在的区块
// 既不因阅读线胜出，也不因「平局保留当前项」被保留；它前面最后一个存在的
// 区块胜出（这里 current 恰好指向缺失项也不该保留）。
func TestHomeNavPickSkipsMissingAnchor(t *testing.T) {
	anchors := []homeNavAnchor{
		{top: 95, present: true},
		{top: 95, present: true},
		{top: 371, present: false}, // 推荐歌单：空区块，不参与判定
		{top: 653, present: true},
		{top: 937, present: true},
	}
	got := homeNavPick(300, 900, anchors, 1)
	if got != 1 {
		t.Fatalf("滚到本该是推荐歌单的位置（y=300）时激活 = %d，应为上一个存在的新歌速递(1)，不能是缺失的推荐歌单(2)", got)
	}
	// 当前项本身指向缺失的推荐歌单时，平局规则也不能把它保留下来。
	if got := homeNavPick(300, 900, anchors, 2); got == 2 {
		t.Fatalf("缺失的区块被平局规则保留成了激活项：%d", got)
	}
	// 滚到底时选最后一个存在的区块；把末项设为缺失则退到它前面存在的区块。
	anchors[4].present = false
	if got := homeNavPick(900, 900, anchors, 0); got != 3 {
		t.Fatalf("滚到底时激活 = %d，应为最后一个存在的区块(3)", got)
	}
}

// homeNavMissingRecsApp 造一个推荐歌单区块为空的首页（recs=nil、err=""，
// homeRecommendations 返回 ui.Element{}），窗口口径，其余区块正常渲染。
func homeNavMissingRecsApp(t *testing.T) (*App, *ui.Tester) {
	t.Helper()
	app := loggedApp(t)
	app.Router = ui.NewRouter("/")
	app.home = homeState{
		loaded: true,
		// recs 保持 nil、err 为空：推荐歌单这一块根本不进布局。
		recs: nil,
		newsong: []player.Song{
			{Mid: "n1", Title: "自由的你", Artists: "G.E.M.邓紫棋"},
			{Mid: "n2", Title: "以我之见", Artists: "谭维维"},
		},
		ai:       []backend.SonglistSummary{{ID: 11, Title: "AI · 雨夜 Synthwave"}, {ID: 12, Title: "AI · 清晨 Neo Soul"}},
		aiLoaded: true,
		topGroups: []backend.ToplistGroup{{
			Name: "精选",
			Toplists: []backend.ToplistSummary{
				{ID: 4, Title: "热歌榜", UpdateTips: "每日更新"},
				{ID: 26, Title: "新歌榜", UpdateTips: "每日更新"},
			},
		}},
		topLoaded: true,
	}
	windowMode(app)
	tester := ui.NewTester(app.View, testWinW, 420)
	tester.Frame()
	tester.Frame()
	return app, tester
}

// TestHomeQuickNavScrollsWithMissingSection 守「某个区块为空时测量全有或
// 全无 → navAnchorOK 永远 false → 高亮退回永不跟滚动」。
//
// 病根：homeNavMeasure 只要有一个 anchor 量不到就整次 return；而推荐歌单
// 为空等情况下区块真的不渲染。现在每个 anchor 独立记录是否存在，空的永不
// 参与判定，至少量到一个就置 navAnchorOK。这条用推荐歌单为空的首页验证：
// 高亮仍随滚动走到 AI 歌单/底部/顶部，且滚到本该是推荐歌单的位置时高亮的是
// 上一个存在的区块（新歌速递），不是缺失的推荐歌单。
func TestHomeQuickNavScrollsWithMissingSection(t *testing.T) {
	app, tester := homeNavMissingRecsApp(t)
	if !app.home.navAnchorOK {
		t.Fatal("推荐歌单为空时其他区块已量到，navAnchorOK 应为 true")
	}
	if len(app.home.navAnchors) != len(homeNavLabels) {
		t.Fatalf("锚点数量 = %d，应随 items 长度 = %d", len(app.home.navAnchors), len(homeNavLabels))
	}
	if app.home.navAnchors[2].present {
		t.Fatal("推荐歌单为空，第二个锚点（推荐歌单）不应标成存在")
	}
	openHomeNav(t, tester)

	// 先点「新歌速递」把平局候选设在上一项，再滚到本该是推荐歌单起亮的位置。
	if err := tester.Click("跳转到新歌速递"); err != nil {
		t.Fatalf("点击新歌速递失败：%v", err)
	}
	tester.Advance(900 * time.Millisecond)
	if got := app.home.navActive; got != 1 {
		t.Fatalf("点新歌速递落定后激活项 = %d，应为 1", got)
	}
	aiTop := navAnchorTop(t, app, 3)
	homeNavScrollTo(t, app, tester, aiTop-homeNavReadLine-0.5)
	if got := app.home.navActive; got != 1 {
		t.Fatalf("滚到推荐歌单本该开始的位置前，激活项 = %d，应为上一个存在的新歌速递(1)，不是缺失的推荐歌单(2)", got)
	}
	assertNavHighlight(t, tester, 1)

	homeNavScrollTo(t, app, tester, aiTop)
	if got := app.home.navActive; got != 3 {
		t.Fatalf("滚到 AI 歌单顶部后激活项 = %d，应为 3", got)
	}
	assertNavHighlight(t, tester, 3)

	homeNavScrollTo(t, app, tester, app.home.scroll.MaxY())
	if got := app.home.navActive; got != 4 {
		t.Fatalf("滚到页面最底后激活项 = %d，应为最后存在的排行榜(4)", got)
	}
	assertNavHighlight(t, tester, 4)

	homeNavScrollTo(t, app, tester, 0)
	if got := app.home.navActive; got != 0 {
		t.Fatalf("滚回顶部后激活项 = %d，应为第一项无限电台(0)", got)
	}
	assertNavHighlight(t, tester, 0)
	assertNavSignalDiscipline(t, tester)
}
