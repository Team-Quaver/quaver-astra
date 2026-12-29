package appui

import (
	"encoding/json"
	"fmt"
	"image/color"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

// waitFollowCond 等后台 HTTP 回填落地（网络异步，不能用动画 Advance 代替）。
func waitFollowCond(t *testing.T, tester *ui.Tester, app *App, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		// a.update 经 Context.Post 把回填排在下一帧帧线程：轮询条件时必须顺手
		// 推帧，否则挂在纯 testMu 轮询上的用例会永远等不到 Post 落地。
		if tester != nil {
			tester.Frame()
		}
		app.testMu.Lock()
		ok := cond()
		app.testMu.Unlock()
		if ok {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("等待超时：%s", desc)
}

// followPageFixture 造一个已登录、停在 /singers 的 App，后端按 query page 返回不同页。
func followPageFixture(t *testing.T, handler http.HandlerFunc) (*App, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	app := coverApp(t)
	app.API = backend.NewClient(srv.URL)
	app.Router = ui.NewRouter("/singers")
	// 分页/列表用例只关心 num=20 的列表分页：预置全量缓存已就绪，隔离后台 num=100 拉取。
	app.followCache = singerFollowCache{loaded: true}
	return app, srv
}

// TestFollowSingersNavAndRoute 顶栏出现「关注的歌手」入口，点它进 /singers
// 路由并渲染列表页；点卡片进对应歌手详情路由。
func TestFollowSingersNavAndRoute(t *testing.T) {
	app, _ := followPageFixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/user/followed-singers":
			_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"singers":[{"mid":"s1","name":"周杰伦","pic":""},{"mid":"s2","name":"林俊杰","pic":""}],"hasmore":false}}`))
		default:
			// 卡片点进歌手页后 ensureSinger 的五路请求：给最小可用信封即可。
			_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"songlist":[],"singerlist":[],"list":[],"total":0}}`))
		}
	})
	// 歌手详情回填用 a.update 改 singers map；补初始化避免懒建前的并发读。
	app.singers = map[string]*singerState{}
	app.albums = map[string]*albumState{}
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()

	mustFind(t, tester, "关注的歌手")
	if err := tester.Click("关注的歌手"); err != nil {
		t.Fatalf("点击顶栏「关注的歌手」失败：%v", err)
	}
	if got := app.Router.Path(); got != "/singers" {
		t.Fatalf("点击后路由 = %q，期望 /singers", got)
	}
	tester.Frame()
	waitFollowCond(t, tester, app, "第一页关注的歌手加载完成", func() bool {
		return app.followSingers.loaded && len(app.followSingers.singers) == 2
	})
	tester.Frame()
	for _, s := range []string{"关注的歌手", "2 位", "刷新", "周杰伦", "林俊杰"} {
		mustFind(t, tester, s)
	}

	if err := tester.Click("林俊杰"); err != nil {
		t.Fatalf("点击歌手卡片失败：%v", err)
	}
	if got := app.Router.Path(); got != "/singer/s2" {
		t.Fatalf("点击卡片后路由 = %q，期望 /singer/s2", got)
	}
	if got := app.Router.Query("name"); got != "林俊杰" {
		t.Errorf("卡片跳转应带 name=林俊杰，got %q", got)
	}
}

// TestFollowSingerCardRoundAvatar 歌手卡头像必须是正圆裁剪：封面中心是封面色，
// 1:1 外接方盒的四个角不能被封面色涂满（若退回圆角方卡或 Radius 固定值就会露馅）。
func TestFollowSingerCardRoundAvatar(t *testing.T) {
	red := color.RGBA{R: 230, G: 30, B: 40, A: 255}
	app := coverApp(t)
	app.Router = ui.NewRouter("/singers")
	app.Covers.PutRaw("cover://singer-jay", solidCoverPNG(t, red))
	app.followSingers = followSingersState{
		loaded: true, page: 1,
		singers: []backend.FollowedSinger{
			{Mid: "s1", Name: "周杰伦", Pic: "cover://singer-jay"},
			{Mid: "s2", Name: "一个名字特别特别特别长的歌手用来验证单行省略", Pic: "cover://singer-jay"},
		},
	}
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()

	card := mustFind(t, tester, "周杰伦")
	second := mustFind(t, tester, "一个名字特别特别特别长的歌手用来验证单行省略")
	if card.W < playlistCardMinW-1 {
		t.Fatalf("卡宽 %.1f 小于网格最小卡宽 %d", card.W, playlistCardMinW)
	}
	if second.W != card.W {
		t.Errorf("同排卡片宽度不一致：%.1f vs %.1f（文字区或卡宽被长名字撑歪）", second.W, card.W)
	}
	img := tester.Image()
	if img == nil {
		t.Fatal("无渲染图像")
	}
	// 头像方盒左上角与卡片左上角重合、宽高都等于卡宽（AspectRatio 1:1）。
	isRed := func(x, y int) bool {
		c := at(img, x, y)
		return absDiff(int(c.R), int(red.R)) < 25 && absDiff(int(c.G), int(red.G)) < 25
	}
	cx, cy := int(card.X+card.W/2), int(card.Y+card.W/2)
	if !isRed(cx, cy) {
		t.Fatalf("头像中心 (%d,%d) 未画出封面色：%v", cx, cy, at(img, cx, cy))
	}
	// 四个角距边 3px 处：正圆半径 w/2 时角部距圆心约 0.7*w > w/2，必须裁掉。
	corners := [][2]int{
		{int(card.X) + 3, int(card.Y) + 3},
		{int(card.X+card.W) - 4, int(card.Y) + 3},
		{int(card.X) + 3, int(card.Y+card.W) - 4},
		{int(card.X+card.W) - 4, int(card.Y+card.W) - 4},
	}
	for i, pt := range corners {
		if isRed(pt[0], pt[1]) {
			t.Errorf("头像外接方盒第 %d 个角 (%d,%d) 未被圆角裁剪，仍是封面色——不是正圆头像", i, pt[0], pt[1])
		}
	}
}

// TestFollowSingersStatesAndLoadMore 覆盖未登录、空态、错误重试与「加载更多」分页。
func TestFollowSingersStatesAndLoadMore(t *testing.T) {
	t.Run("未登录不请求且给登录入口", func(t *testing.T) {
		var hits int
		var mu sync.Mutex
		app, _ := followPageFixture(t, func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			hits++
			mu.Unlock()
		})
		// 换成未登录的 player，其余配置/API 保留。
		app.PL = player.New(nil, nilEngine{}, &nullPrefs{})
		tester := ui.NewTester(app.View, testWinW, testWinH)
		tester.Frame()
		tester.Advance(400 * time.Millisecond)
		mustFind(t, tester, "登录后查看你关注的歌手")
		mustFind(t, tester, "去登录")
		mu.Lock()
		n := hits
		mu.Unlock()
		if n != 0 {
			t.Fatalf("未登录不应请求关注歌手接口，实际请求 %d 次", n)
		}
	})

	t.Run("空态与错误重试", func(t *testing.T) {
		var mu sync.Mutex
		fail := true
		app, _ := followPageFixture(t, func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			f := fail
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			if f {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"code":-1,"msg":"关注列表拉取失败","data":null}`))
				return
			}
			_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"singers":[],"hasmore":false}}`))
		})
		tester := ui.NewTester(app.View, testWinW, testWinH)
		tester.Frame()
		tester.Advance(400 * time.Millisecond)
		waitFollowCond(t, tester, app, "首屏错误回填", func() bool { return app.followSingers.loaded && app.followSingers.err != "" })
		tester.Frame()
		mustFind(t, tester, "关注列表拉取失败")

		mu.Lock()
		fail = false
		mu.Unlock()
		if err := tester.Click("重试"); err != nil {
			t.Fatalf("点击重试失败：%v", err)
		}
		tester.Advance(400 * time.Millisecond)
		tester.Frame()
		waitFollowCond(t, tester, app, "重试后拿到空列表", func() bool { return app.followSingers.loaded && app.followSingers.err == "" })
		tester.Frame()
		mustFind(t, tester, "还没有关注任何歌手")
		mustFind(t, tester, "0 位")
	})

	t.Run("首屏不足一屏自动续页翻完并去重", func(t *testing.T) {
		var mu sync.Mutex
		var queries []string
		app, _ := followPageFixture(t, func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			queries = append(queries, r.URL.RawQuery)
			mu.Unlock()
			switch r.URL.Query().Get("page") {
			case "1":
				// 第一页只给 2 条（不足一屏），自动翻页应无需点击直接补齐。
				writeFollowSingersJSON(w, []backend.FollowedSinger{{Mid: "s1", Name: "歌手一"}, {Mid: "s2", Name: "歌手二"}}, true)
			case "2":
				// 第二页故意带回重复的 s2（中途取关导致分页前移），页面应去重。
				writeFollowSingersJSON(w, []backend.FollowedSinger{{Mid: "s2", Name: "歌手二"}, {Mid: "s3", Name: "歌手三"}, {Mid: "s4", Name: "歌手四"}}, false)
			default:
				writeFollowSingersJSON(w, nil, false)
			}
		})
		tester := ui.NewTester(app.View, testWinW, testWinH)
		tester.Frame()
		tester.Advance(400 * time.Millisecond)
		waitFollowCond(t, tester, app, "自动翻完第二页并去重", func() bool {
			return app.followSingers.page == 2 && len(app.followSingers.singers) == 4 && !app.followSingers.hasMore && !app.followSingers.loadingMore
		})
		tester.Frame()
		mustFind(t, tester, "歌手一")
		mustFind(t, tester, "歌手三")
		mustFind(t, tester, "歌手四")
		mustFind(t, tester, "4 位")
		if _, ok := tester.Find("加载更多"); ok {
			t.Error("正常路径不应再出现「加载更多」按钮")
		}

		// 再驱动几帧确认 hasmore=false 后彻底收手。
		for i := 0; i < 5; i++ {
			tester.Frame()
		}
		mu.Lock()
		q := append([]string(nil), queries...)
		mu.Unlock()
		if len(q) != 2 {
			t.Fatalf("自动翻页请求次数 = %d，期望 2 次：%v", len(q), q)
		}
		for i, raw := range q {
			v, _ := url.ParseQuery(raw)
			wantPage := strconv.Itoa(i + 1)
			if v.Get("page") != wantPage || v.Get("num") != strconv.Itoa(followedSingersPageSize) {
				t.Errorf("第 %d 次请求 query = %q", i+1, raw)
			}
		}
	})
}

// writeFollowSingersJSON 按后端信封格式回一页关注的歌手。
func writeFollowSingersJSON(w http.ResponseWriter, singers []backend.FollowedSinger, hasMore bool) {
	w.Header().Set("Content-Type", "application/json")
	if singers == nil {
		singers = []backend.FollowedSinger{}
	}
	raw, _ := json.Marshal(struct {
		Code int                     `json:"code"`
		Msg  string                  `json:"msg"`
		Data backend.FollowedSingers `json:"data"`
	}{0, "ok", backend.FollowedSingers{Singers: singers, Hasmore: hasMore}})
	_, _ = w.Write(raw)
}

// makeFollowSingers 造 n 个 id/名字可区分的歌手。
func makeFollowSingers(prefix string, n int) []backend.FollowedSinger {
	out := make([]backend.FollowedSinger, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, backend.FollowedSinger{Mid: fmt.Sprintf("%s%d", prefix, i), Name: fmt.Sprintf("%s-%d", prefix, i)})
	}
	return out
}

// TestFollowSingersRealTotalCount 守「标题旁显示真实关注总数而不是已加载条数」。
// 用户反馈：实际关注了 137 位，列表只加载了 20 条，标题却写「20 位」。
// 病根：标题取 len(st.singers)（当前分页已加载条数），接口本身又不回 total。
// 本测试守住：总数只取自全量 followCache；未就绪/失败时不显示假数字；
// 撞 20 页上限显示下界「2000+ 位」；关注/取关后计数乐观跟随。
func TestFollowSingersRealTotalCount(t *testing.T) {
	t.Run("全量137已加载20显示137且未就绪时不冒充", func(t *testing.T) {
		app, _ := followPageFixture(t, func(w http.ResponseWriter, r *http.Request) {
			writeFollowSingersJSON(w, makeFollowSingers("g", 20), false)
		})
		mids := map[string]bool{}
		for i := 0; i < 137; i++ {
			mids[fmt.Sprintf("m%d", i)] = true
		}
		// 先模拟全量缓存仍在拉：已加载 20 条也不得显示「20 位」。
		app.followCache = singerFollowCache{loaded: false, loading: true, mids: map[string]bool{"m0": true}}
		app.followSingers = followSingersState{loaded: true, page: 1, singers: makeFollowSingers("m", 20), hasMore: false}
		// 让列表歌手 mid 与全量集合一致，排除去重干扰。
		for i := 0; i < 20; i++ {
			app.followSingers.singers[i].Mid = fmt.Sprintf("m%d", i)
		}
		tester := ui.NewTester(app.View, testWinW, testWinH)
		tester.Frame()
		if _, ok := tester.Find("20 位"); ok {
			t.Fatal("全量缓存未就绪时不应把已加载 20 条冒充总数")
		}
		if label, ok := app.followSingersTotalLabel(); ok {
			t.Fatalf("未就绪时不应给出总数文案，得到 %q", label)
		}

		// 全量拉齐后显示 137；置 failed（且未 loaded）时也不给错数字。
		app.testMu.Lock()
		app.followCache.mids = mids
		app.followCache.loading = false
		app.followCache.loaded = true
		app.testMu.Unlock()
		tester.Frame()
		countRect := mustFind(t, tester, "137 位")
		if _, ok := tester.Find("20 位"); ok {
			t.Fatal("显示真实总数后不应再残留「20 位」")
		}
		// 像素断言：计数文字区域确有落墨（不是透明占位或被遮住），且未超出标题栏一带。
		img := tester.Image()
		if img == nil {
			t.Fatal("无渲染图像")
		}
		bg := at(img, int(countRect.X)-8, int(countRect.Center().Y))
		ink := 0
		for y := int(countRect.Y); y < int(countRect.Y+countRect.H); y++ {
			for x := int(countRect.X); x < int(countRect.X+countRect.W); x++ {
				if absDiff(rgbSum(at(img, x, y)), rgbSum(bg)) > 40 {
					ink++
				}
			}
		}
		if ink < 30 {
			t.Fatalf("标题计数「137 位」区域落墨像素过少（%d），疑似未真实画出", ink)
		}

		app.testMu.Lock()
		app.followCache.loaded = false
		app.followCache.failed = true
		app.testMu.Unlock()
		tester.Frame()
		if _, ok := tester.Find("137 位"); ok {
			t.Fatal("全量缓存失败（未 loaded）时不应继续显示过期的精确总数")
		}
	})

	t.Run("关注与取关后计数即时变化含歌手页操作", func(t *testing.T) {
		mids := map[string]bool{}
		for i := 0; i < 137; i++ {
			mids[fmt.Sprintf("m%d", i)] = true
		}
		var mu sync.Mutex
		failNextUnfollow := false
		serverList := makeFollowSingers("m", 20)
		app, _ := followPageFixture(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Path == "/user/followed-singers" {
				mu.Lock()
				cur := append([]backend.FollowedSinger(nil), serverList...)
				mu.Unlock()
				writeFollowSingersJSON(w, cur, false)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			ff := failNextUnfollow && r.Method == http.MethodDelete
			if ff {
				failNextUnfollow = false
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"code":-1,"msg":"网络抖动","data":null}`))
				return
			}
			mid := r.URL.Path[len("/singer/") : len(r.URL.Path)-len("/follow")]
			if r.Method == http.MethodDelete {
				kept := make([]backend.FollowedSinger, 0, len(serverList))
				for _, g := range serverList {
					if g.Mid != mid {
						kept = append(kept, g)
					}
				}
				serverList = kept
			} else {
				serverList = append([]backend.FollowedSinger{{Mid: mid, Name: "新歌手"}}, serverList...)
			}
			_, _ = w.Write([]byte(`{"code":0,"data":{"ok":true}}`))
		})
		list := append([]backend.FollowedSinger(nil), serverList...)
		app.followCache = singerFollowCache{loaded: true, mids: mids}
		app.followSingers = followSingersState{loaded: true, page: 1, singers: list, hasMore: false}
		tester := ui.NewTester(app.View, testWinW, testWinH)
		tester.Frame()
		mustFind(t, tester, "137 位")

		// 本页/歌手页共用同一个 setSingerFollow：模拟在歌手页关注一位新歌手。
		app.setSingerFollow(backend.FollowedSinger{Mid: "new-star", Name: "新歌手"}, true)
		tester.Frame()
		mustFind(t, tester, "138 位")
		waitFollowToast(t, tester, "已关注")

		// 取消关注一位（直接走乐观入口）→ 总数减一。
		app.setSingerFollow(list[0], false)
		tester.Frame()
		mustFind(t, tester, "137 位")
		if len(app.followCache.mids) != 137 {
			t.Fatalf("取消关注后 mids 仍残留 false 键：len=%d，期望 137", len(app.followCache.mids))
		}
		waitFollowToast(t, tester, "已取消关注")

		// 取消关注失败回滚：计数先减、失败后恢复，不得永久少算一位。
		mu.Lock()
		failNextUnfollow = true
		mu.Unlock()
		app.setSingerFollow(list[1], false)
		waitFollowToast(t, tester, "取消关注失败：网络抖动")
		waitFollowCond(t, tester, app, "取消关注失败计数回滚且重载完成", func() bool {
			return app.followCache.mids[list[1].Mid] && app.followSingers.loaded && len(app.followSingers.singers) == 20
		})
		tester.Frame()
		mustFind(t, tester, "137 位")
	})

	t.Run("撞20页上限显示2000加下界", func(t *testing.T) {
		var hits atomic.Int32
		app, _ := followPageFixture(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("num") == "100" {
				hits.Add(1)
				writeFollowSingersJSON(w, makeFollowSingers(fmt.Sprintf("p%s-", r.URL.Query().Get("page")), 100), true)
				return
			}
			writeFollowSingersJSON(w, makeFollowSingers("m", 20), true)
		})
		app.followCache = singerFollowCache{}
		tester := ui.NewTester(app.View, testWinW, testWinH)
		tester.Frame()
		waitFollowCond(t, tester, app, "全量缓存撞上限完成", func() bool { return app.followCache.loaded })
		if !app.followCache.capped {
			t.Fatal("20 页仍 hasmore=true 时 followCache.capped 应为 true")
		}
		if got, _ := app.followSingersTotalLabel(); got != "2000+ 位" {
			t.Fatalf("撞上限计数文案 = %q，期望「2000+ 位」", got)
		}
		waitFollowCond(t, tester, app, "列表第一页就绪", func() bool { return app.followSingers.loaded })
		tester.Frame()
		mustFind(t, tester, "2000+ 位")
		if got := hits.Load(); got != singerFollowCacheMaxPages {
			t.Fatalf("全量拉取请求数 = %d，期望封顶 %d", got, singerFollowCacheMaxPages)
		}
	})
}

// TestFollowSingersAutoPageOnScrollBottom 守「滚到底自动加载下一页、不点按钮、不重复请求」。
// 用户反馈：关注的歌手只能手动点「加载更多」，点完整页重建还跳回顶部。
// 病根：列表只有底部按钮触发 loadMore，没有滚动近底自动翻页。
// 本测试守住：首屏未到底不提前拉；滚近底部零点击自动拉第 2 页且只拉一次；
// 在途期间重复滚/手动调不并发重复请求；hasMore=false 后不再请求。
func TestFollowSingersAutoPageOnScrollBottom(t *testing.T) {
	var mu sync.Mutex
	pageHits := map[string]int{}
	gate := make(chan struct{})
	app, _ := followPageFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user/followed-singers" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":0,"data":{}}`))
			return
		}
		p := r.URL.Query().Get("page")
		mu.Lock()
		pageHits[p]++
		mu.Unlock()
		if p == "2" {
			select {
			case <-gate:
			case <-time.After(3 * time.Second):
			}
		}
		switch p {
		case "1":
			writeFollowSingersJSON(w, makeFollowSingers("s", 20), true)
		case "2":
			writeFollowSingersJSON(w, makeFollowSingers("s", 40)[20:], false)
		default:
			writeFollowSingersJSON(w, nil, false)
		}
	})
	// 服务端第 2 页按 [20:] 切：上面第一页给的是 s0..s19，第二页应为 s20..s39。
	// makeFollowSingers("s",40)[20:] 正好给出 s20..s39（20 条）。

	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	waitFollowCond(t, tester, app, "第一页加载完成", func() bool { return app.followSingers.loaded && len(app.followSingers.singers) == 20 })
	tester.Frame()
	mustFind(t, tester, "s-0")

	// 首屏顶部不应自动拉第 2 页；正常路径没有「加载更多」按钮。
	app.testMu.Lock()
	scroll := app.followSingers.scroll
	maxY := scroll.MaxY()
	y := scroll.Y()
	app.testMu.Unlock()
	if maxY <= followSingersLoadMargin+10 || y > 1 {
		t.Fatalf("首屏应当足够高且停在顶部：y=%.1f maxY=%.1f", y, maxY)
	}
	for i := 0; i < 5; i++ {
		tester.Frame()
	}
	mu.Lock()
	if pageHits["2"] != 0 {
		t.Fatalf("首屏未到底不应请求第 2 页，实际请求 %d 次", pageHits["2"])
	}
	mu.Unlock()
	if _, ok := tester.Find("加载更多"); ok {
		t.Fatal("正常路径不应再显示「加载更多」按钮")
	}

	// 滚到底：不点任何按钮，自动触发第 2 页请求（服务端先卡住响应验证在途去重）。
	st := &app.followSingers
	st.scroll.ScrollTo(0, st.scroll.MaxY())
	tester.Frame()
	waitFollowCond(t, tester, app, "第 2 页请求已在途", func() bool { return app.followSingers.loadingMore })
	// 在途期间反复触发：不得并发重复请求同一页。
	for i := 0; i < 5; i++ {
		app.loadMoreFollowSingers(st)
		tester.Frame()
	}
	mu.Lock()
	if pageHits["2"] != 1 {
		t.Fatalf("第 2 页在途时发生重复请求：%d 次", pageHits["2"])
	}
	mu.Unlock()
	close(gate)

	waitFollowCond(t, tester, app, "第 2 页合并完成", func() bool {
		return app.followSingers.page == 2 && len(app.followSingers.singers) == 40 && !app.followSingers.hasMore && !app.followSingers.loadingMore
	})
	for i := 0; i < 6; i++ {
		tester.Frame()
		tester.Advance(100 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if pageHits["1"] != 1 || pageHits["2"] != 1 || pageHits["3"] != 0 {
		t.Fatalf("自动翻页请求页次统计不对（期望 page1=1,page2=1,page3=0）：%v", pageHits)
	}
	// 信号纪律兜底：自动翻页 + AfterFrame/Watch 不得引入视图体写信号或未订阅读取。
	if w := tester.OwnedWrites(); len(w) > 0 {
		t.Errorf("/singers 视图体写了信号：%v", w)
	}
	if u := tester.Untracked(); len(u) > 0 {
		t.Errorf("/singers 存在未订阅的信号读取：%v", u)
	}
	if s := tester.StaticEffects(); len(s) > 0 {
		t.Errorf("/singers 存在首跑未读信号的 Watch/Effect：%v", s)
	}
}

// TestFollowSingersAutoPageBrakes 守自动翻页的刹车：失败闩防重试风暴（可手动重试恢复）、
// 上游 hasmore=true 却回 0 条时收手。
func TestFollowSingersAutoPageBrakes(t *testing.T) {
	t.Run("失败闩住不循环且点重试恢复", func(t *testing.T) {
		var mu sync.Mutex
		page2Hits := 0
		failMore := true
		app, _ := followPageFixture(t, func(w http.ResponseWriter, r *http.Request) {
			p := r.URL.Query().Get("page")
			mu.Lock()
			f := failMore
			if p == "2" {
				page2Hits++
			}
			mu.Unlock()
			if p == "1" {
				writeFollowSingersJSON(w, makeFollowSingers("s", 20), true)
				return
			}
			if p == "2" && f {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadGateway)
				_, _ = w.Write([]byte(`{"code":-1,"msg":"bad gateway","data":null}`))
				return
			}
			if p == "2" {
				writeFollowSingersJSON(w, makeFollowSingers("t", 20), false)
				return
			}
			writeFollowSingersJSON(w, nil, false)
		})
		tester := ui.NewTester(app.View, testWinW, testWinH)
		tester.Frame()
		tester.Advance(400 * time.Millisecond)
		waitFollowCond(t, tester, app, "第一页就绪", func() bool { return app.followSingers.loaded })
		tester.Frame()

		st := &app.followSingers
		st.scroll.ScrollTo(0, st.scroll.MaxY())
		tester.Frame()
		waitFollowCond(t, tester, app, "第 2 页失败落闩", func() bool { return st.moreFailed && !st.loadingMore })
		tester.Frame()
		mustFind(t, tester, "重试加载更多")
		mustFind(t, tester, "s-0")
		// 闩住后即便继续在底部滚、驱动多帧与假时钟，也不能再自动重试。
		for i := 0; i < 15; i++ {
			tester.Scroll(ui.Point{X: testWinW / 2, Y: testWinH / 2}, 0, 200)
			tester.Advance(200 * time.Millisecond)
			tester.Frame()
		}
		mu.Lock()
		got := page2Hits
		mu.Unlock()
		if got != 1 {
			t.Fatalf("失败后未闩住自动重试：第 2 页请求了 %d 次（期望 1）", got)
		}

		// 手动点「重试加载更多」恢复翻页（先把失败尾部滚进视口并等滚轮惯性落定）。
		mu.Lock()
		failMore = false
		mu.Unlock()
		st.scroll.ScrollTo(0, st.scroll.MaxY())
		tester.Frame()
		tester.Advance(300 * time.Millisecond)
		tester.Frame()
		if err := tester.Click("重试加载更多"); err != nil {
			r, _ := tester.Find("重试加载更多")
			t.Fatalf("点击重试加载更多失败（rect=%+v maxY=%.1f Y=%.1f）：%v", r, st.scroll.MaxY(), st.scroll.Y(), err)
		}
		tester.Frame()
		waitFollowCond(t, tester, app, "重试后第 2 页成功合并", func() bool {
			return st.page == 2 && len(st.singers) == 40 && !st.hasMore && !st.moreFailed && !st.loadingMore
		})
		for i := 0; i < 5; i++ {
			tester.Frame()
		}
		mu.Lock()
		got = page2Hits
		mu.Unlock()
		if got != 2 {
			t.Fatalf("手动重试一次后期望第 2 页共请求 2 次，实际 %d", got)
		}
		if _, ok := tester.Find("重试加载更多"); ok {
			t.Fatal("重试成功后不应再显示失败重试入口")
		}
	})

	t.Run("hasmore真但空页立即收手", func(t *testing.T) {
		var p2 atomic.Int32
		var p3 atomic.Int32
		app, _ := followPageFixture(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Query().Get("page") {
			case "1":
				writeFollowSingersJSON(w, makeFollowSingers("s", 20), true)
			case "2":
				p2.Add(1)
				writeFollowSingersJSON(w, nil, true) // 异常：hasmore=true 但 0 条
			default:
				p3.Add(1)
				writeFollowSingersJSON(w, nil, true)
			}
		})
		tester := ui.NewTester(app.View, testWinW, testWinH)
		tester.Frame()
		tester.Advance(400 * time.Millisecond)
		waitFollowCond(t, tester, app, "第一页就绪", func() bool { return app.followSingers.loaded })
		tester.Frame()
		st := &app.followSingers
		st.scroll.ScrollTo(0, st.scroll.MaxY())
		tester.Frame()
		waitFollowCond(t, tester, app, "空页回填收手", func() bool { return !st.hasMore && !st.loadingMore })
		for i := 0; i < 10; i++ {
			tester.Frame()
		}
		if p2.Load() != 1 || p3.Load() != 0 {
			t.Fatalf("空页后未收手：page2=%d 次，后续页请求=%d 次", p2.Load(), p3.Load())
		}
	})
}

// TestFollowSingersScrollSurvivesRebuild 守「追加一页与关注/取关重建不回顶，只有手动刷新回顶」。
// 用户反馈：点加载更多或切换关注后页面弹回顶部。
// 病根：ScrollView 没有 TrackScroll 绑定持久 ScrollState，根 Dynamic 每次 invalidate 重建后偏移归零。
// 本测试守住：非底部偏移在追加页、关注新增、取消关注移除重建后都保持不变；手动刷新才归 0。
func TestFollowSingersScrollSurvivesRebuild(t *testing.T) {
	app, _ := followPageFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/user/followed-singers" {
			p := r.URL.Query().Get("page")
			if p == "2" {
				writeFollowSingersJSON(w, makeFollowSingers("b", 30), false)
				return
			}
			// 手动刷新后重拉第 1 页。
			writeFollowSingersJSON(w, makeFollowSingers("a", 30), false)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"ok":true}}`))
	})
	// 预置 40 张卡让页面有足够滚动空间；followCache 给足 40 个 mid。
	list := makeFollowSingers("a", 30)
	list = append(list, makeFollowSingers("extra", 10)...)
	mids := map[string]bool{}
	for _, sg := range list {
		mids[sg.Mid] = true
	}
	app.followSingers = followSingersState{loaded: true, page: 1, singers: list, hasMore: true}
	app.followCache = singerFollowCache{loaded: true, mids: mids}
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	st := &app.followSingers
	if st.scroll == nil || st.scroll.MaxY() < 600 {
		t.Fatalf("预置列表高度不足以测试滚动保持：maxY=%.1f", st.scroll.MaxY())
	}

	const wantY = float32(300)
	st.scroll.ScrollTo(0, wantY)
	tester.Frame()
	if absF32(st.scroll.Y()-wantY) > 2 {
		t.Fatalf("滚动定位未生效：Y=%.1f，期望 %.1f", st.scroll.Y(), wantY)
	}
	// 挑一张当前落在视口中上部的卡片，记录其屏幕坐标，验证追加后不只是 ScrollState
	// 字段没变，实际渲染出来的视口内容也没有位移。
	var anchorName string
	var anchorY float32
	for _, sg := range list {
		if r, ok := tester.Find(sg.Name); ok && r.Y > 40 && r.Y+r.H < 350 {
			anchorName, anchorY = sg.Name, r.Y
			break
		}
	}
	if anchorName == "" {
		t.Fatal("未找到视口内的锚点卡片")
	}

	// 1) 追加一页（在途异步 a.update 触发整页重建）后偏移不变。
	app.loadMoreFollowSingers(st)
	// 预置 40 张 + 第 2 页 30 张（b0..b29 无重复）= 70 张。
	waitFollowCond(t, tester, app, "第 2 页追加完成", func() bool { return st.page == 2 && len(st.singers) == 70 })
	tester.Frame()
	if y := st.scroll.Y(); absF32(y-wantY) > 2 {
		t.Fatalf("追加一页后滚动位置被改动：Y=%.1f，期望保持 %.1f", y, wantY)
	}
	if r := mustFind(t, tester, anchorName); absF32(r.Y-anchorY) > 1.5 {
		t.Fatalf("追加一页后可见卡片 %q 屏幕位置移动：%.2f → %.2f（视口发生了跳动）", anchorName, anchorY, r.Y)
	}

	// 2) 关注一位新歌手（前置插入 + invalidate 整页重建）后偏移不回顶。
	app.setSingerFollow(backend.FollowedSinger{Mid: "brand-new", Name: "新来的歌手"}, true)
	tester.Frame()
	if y := st.scroll.Y(); absF32(y-wantY) > 2 {
		t.Fatalf("关注重建后滚动位置被改动：Y=%.1f，期望保持 %.1f", y, wantY)
	}
	waitFollowToast(t, tester, "已关注")
	if y := st.scroll.Y(); absF32(y-wantY) > 2 {
		t.Fatalf("关注响应回填后滚动位置被改动：Y=%.1f，期望保持 %.1f", y, wantY)
	}

	// 3) 取消关注移除卡片重建后偏移仍不回顶。
	app.setSingerFollow(backend.FollowedSinger{Mid: "brand-new", Name: "新来的歌手"}, false)
	tester.Frame()
	if y := st.scroll.Y(); absF32(y-wantY) > 2 {
		t.Fatalf("取消关注重建后滚动位置被改动：Y=%.1f，期望保持 %.1f", y, wantY)
	}
	waitFollowToast(t, tester, "已取消关注")
	if y := st.scroll.Y(); absF32(y-wantY) > 2 {
		t.Fatalf("取消关注响应回填后滚动位置被改动：Y=%.1f，期望保持 %.1f", y, wantY)
	}

	// 4) 只有手动刷新才故意回顶（滚动后顶栏在 ScrollView 内已滚出视口，直接调按钮同一入口）。
	app.refreshFollowSingers(st)
	tester.Frame()
	tester.Advance(100 * time.Millisecond)
	tester.Frame()
	if y := st.scroll.Y(); y > 1 {
		t.Fatalf("手动刷新后应回顶，实际 Y=%.1f", y)
	}
}
