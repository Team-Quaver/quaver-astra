package appui

import (
	"image/color"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

// waitFollowCond 等后台 HTTP 回填落地（网络异步，不能用动画 Advance 代替）。
func waitFollowCond(t *testing.T, app *App, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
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
	waitFollowCond(t, app, "第一页关注的歌手加载完成", func() bool {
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
		waitFollowCond(t, app, "首屏错误回填", func() bool { return app.followSingers.loaded && app.followSingers.err != "" })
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
		waitFollowCond(t, app, "重试后拿到空列表", func() bool { return app.followSingers.loaded && app.followSingers.err == "" })
		tester.Frame()
		mustFind(t, tester, "还没有关注任何歌手")
		mustFind(t, tester, "0 位")
	})

	t.Run("加载更多翻页并去重", func(t *testing.T) {
		var mu sync.Mutex
		var queries []string
		app, _ := followPageFixture(t, func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			queries = append(queries, r.URL.RawQuery)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Query().Get("page") {
			case "1":
				// 第一页少给几条（服务端自定义页大小不影响翻页语义），hasmore=true。
				_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"singers":[{"mid":"s1","name":"歌手一"},{"mid":"s2","name":"歌手二"}],"hasmore":true}}`))
			case "2":
				// 第二页故意带回重复的 s2（中途取关导致分页前移），页面应去重。
				_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"singers":[{"mid":"s2","name":"歌手二"},{"mid":"s3","name":"歌手三"},{"mid":"s4","name":"歌手四"}],"hasmore":false}}`))
			default:
				_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"singers":[],"hasmore":false}}`))
			}
		})
		tester := ui.NewTester(app.View, testWinW, testWinH)
		tester.Frame()
		tester.Advance(400 * time.Millisecond)
		waitFollowCond(t, app, "第一页就绪", func() bool { return app.followSingers.loaded })
		tester.Frame()
		mustFind(t, tester, "加载更多")
		mustFind(t, tester, "歌手一")
		if _, ok := tester.Find("歌手三"); ok {
			t.Fatal("未翻页前不应出现第二页的歌手三")
		}

		if err := tester.Click("加载更多"); err != nil {
			t.Fatalf("点击加载更多失败：%v", err)
		}
		tester.Advance(400 * time.Millisecond)
		tester.Frame()
		waitFollowCond(t, app, "第二页合并完成", func() bool {
			return app.followSingers.page == 2 && len(app.followSingers.singers) == 4 && !app.followSingers.hasMore
		})
		tester.Frame()
		mustFind(t, tester, "歌手三")
		mustFind(t, tester, "歌手四")
		mustFind(t, tester, "4 位")
		if _, ok := tester.Find("加载更多"); ok {
			t.Error("hasmore=false 后不应再显示「加载更多」")
		}

		mu.Lock()
		q := append([]string(nil), queries...)
		mu.Unlock()
		if len(q) != 2 {
			t.Fatalf("请求次数 = %d，期望 2 次：%v", len(q), q)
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
