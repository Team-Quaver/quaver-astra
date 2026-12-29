package appui

import (
	"image"
	"image/color"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"

	"github.com/egoist/mygo/ui"
)

// cardFollowFixture 造一个关注的歌手列表页夹具：服务端内存里维护一份关注歌手列表，
// 列表接口（num=20）与全量关注态缓存接口（num=100）都从这份列表出数，方便验证跨页一致性。
func cardFollowFixture(t *testing.T, windowed bool) (*App, chan string, func()) {
	t.Helper()
	reqCh := make(chan string, 32)
	var mu sync.Mutex
	serverSingers := []backend.FollowedSinger{
		{Mid: "s1", Name: "周杰伦"},
		{Mid: "s2", Name: "林俊杰"},
	}
	failUnfollow := false

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/user/followed-singers":
			out := make([]string, 0, len(serverSingers))
			for _, g := range serverSingers {
				out = append(out, `{"mid":"`+g.Mid+`","name":"`+g.Name+`","pic":""}`)
			}
			_, _ = w.Write([]byte(`{"code":0,"data":{"singers":[` + strings.Join(out, ",") + `],"hasmore":false}}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/singer/s1/follow":
			reqCh <- "DELETE /singer/s1/follow"
			if failUnfollow {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"code":-1,"msg":"网络抖动","data":null}`))
				return
			}
			kept := make([]backend.FollowedSinger, 0, len(serverSingers))
			for _, g := range serverSingers {
				if g.Mid != "s1" {
					kept = append(kept, g)
				}
			}
			serverSingers = kept
			_, _ = w.Write([]byte(`{"code":0,"data":{"ok":true}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/singer/s1/follow":
			reqCh <- "POST /singer/s1/follow"
			found := false
			for _, g := range serverSingers {
				if g.Mid == "s1" {
					found = true
				}
			}
			if !found {
				serverSingers = append([]backend.FollowedSinger{{Mid: "s1", Name: "周杰伦"}}, serverSingers...)
			}
			_, _ = w.Write([]byte(`{"code":0,"data":{"ok":true}}`))
		default:
			_, _ = w.Write([]byte(`{"code":0,"data":{"songlist":[],"singerlist":[],"list":[],"total":0}}`))
		}
	}))
	t.Cleanup(srv.Close)

	app := coverApp(t)
	app.API = backend.NewClient(srv.URL)
	app.singers = map[string]*singerState{}
	app.albums = map[string]*albumState{}
	seedSinger(app)
	st := app.singers["s1"]
	st.info.Avatar = ""
	st.profile.Pic = ""
	app.Covers.PutRaw(singerPicURL("s1", ""), solidCoverPNG(t, color.RGBA{G: 120, B: 200, A: 255}))
	app.Router = ui.NewRouter("/singers")
	if windowed {
		windowMode(app)
	}
	// Tester 由调用方在预置好 followSingers/followCache 后再建：NewTester 内部会先跑一帧，
	// 若预置晚于建 Tester 就会提前拉起后台拉取，在 windowMode 下与首帧布局并发重建树。
	flipFail := func() {
		mu.Lock()
		failUnfollow = !failUnfollow
		mu.Unlock()
	}
	return app, reqCh, flipFail
}

func pixelDiffCount(a, b image.Image, r ui.Rect) int {
	n := 0
	for y := int(r.Y) + 2; y < int(r.Y+r.H)-2; y++ {
		for x := int(r.X) + 2; x < int(r.X+r.W)-2; x++ {
			ca, cb := a.At(x, y), b.At(x, y)
			r1, g1, b1, _ := ca.RGBA()
			r2, g2, b2, _ := cb.RGBA()
			if absDiff(int(r1>>8), int(r2>>8))+absDiff(int(g1>>8), int(g2>>8))+absDiff(int(b1>>8), int(b2>>8)) > 24 {
				n++
			}
		}
	}
	return n
}

// TestFollowSingerCardGroupHover 列表卡片关注图标居中在圆头像内、蒙版默认透明、
// 悬停头像圆时 GroupHover 显现，显隐前后图标与卡片位置不动。
func TestFollowSingerCardGroupHover(t *testing.T) {
	app, _, _ := cardFollowFixture(t, true)
	app.followSingers = followSingersState{
		loaded: true, page: 1,
		singers: []backend.FollowedSinger{{Mid: "s1", Name: "周杰伦"}, {Mid: "s2", Name: "林俊杰"}},
	}
	app.followCache = singerFollowCache{loaded: true, mids: map[string]bool{"s1": true, "s2": true}}
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()

	card := mustFind(t, tester, "周杰伦")
	btn := mustFind(t, tester, "取消关注歌手")
	if absF32(btn.Center().X-(card.X+card.W/2)) > 1 || absF32(btn.Center().Y-(card.Y+card.W/2)) > 1 {
		t.Fatalf("卡片关注图标应居中于头像圆内：btn=%+v card=%+v", btn, card)
	}
	beforeImg := tester.Image()
	tester.MoveTo(ui.Point{X: card.X + card.W/2, Y: card.Y + card.W/2})
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	afterBtn := mustFind(t, tester, "取消关注歌手")
	afterCard := mustFind(t, tester, "周杰伦")
	if afterBtn != btn || afterCard != card {
		t.Fatalf("悬停显隐引起了位置/尺寸抖动：btn %+v→%+v，card %+v→%+v", btn, afterBtn, card, afterCard)
	}
	diff := pixelDiffCount(beforeImg, tester.Image(), cardAvatarSquare(card))
	if diff < 2000 {
		t.Fatalf("悬停头像圆后蒙版覆盖区域只变了 %d 个像素，蒙版没有覆盖整圆淡入", diff)
	}
}

// cardAvatarSquare 卡片圆头像的 1:1 外接方盒（卡片第一个子元素）。
func cardAvatarSquare(card ui.Rect) ui.Rect {
	return ui.Rect{X: card.X, Y: card.Y, W: card.W, H: card.W}
}

// TestFollowSingerCardUnfollowAndCrossPageSync 列表里取消关注（走同一个确认框）：
// 不触发卡片跳转，确认后卡片移除；切到歌手页显示 +（共享关注态），在歌手页再关注
// 后列表卡片同步回来，回到列表也仍是已关注 −。
func TestFollowSingerCardUnfollowAndCrossPageSync(t *testing.T) {
	app, reqCh, _ := cardFollowFixture(t, false)
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	waitFollowCond(t, app, "列表与关注态缓存就绪", func() bool {
		return app.followSingers.loaded && len(app.followSingers.singers) == 2 && app.followCache.loaded
	})
	tester.Frame()
	mustFind(t, tester, "周杰伦")
	mustFind(t, tester, "林俊杰")

	if err := tester.Click("取消关注歌手"); err != nil {
		t.Fatalf("点击卡片取消关注按钮失败：%v", err)
	}
	if got := app.Router.Path(); got != "/singers" {
		t.Fatalf("点卡片上的关注按钮不应触发卡片跳转，当前路由 %q", got)
	}
	tester.Frame()
	mustFind(t, tester, "确定取消关注「周杰伦」？")
	if err := tester.Click("取消关注"); err != nil {
		t.Fatalf("确认取消关注失败：%v", err)
	}
	select {
	case req := <-reqCh:
		if req != "DELETE /singer/s1/follow" {
			t.Fatalf("请求 = %q", req)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("确认后未发出取消关注请求")
	}
	waitFollowCond(t, app, "列表移除周杰伦卡片", func() bool {
		return !app.isSingerFollowed("s1") && !containsFollowedSinger(app.followSingers.singers, "s1")
	})
	tester.Frame()
	if tester.HasText("周杰伦") {
		t.Errorf("取消关注成功后列表里仍有周杰伦；当前文本：%v", tester.Texts())
	}
	mustFind(t, tester, "林俊杰")

	// 切到歌手页：共享同一份缓存，歌手页应显示未关注的 +（关注歌手）。
	app.Router.Push("/singer/s1?name=" + url.QueryEscape("周杰伦"))
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	if _, ok := tester.Find("关注歌手"); !ok {
		t.Fatalf("列表取消关注后歌手页仍不是未关注（+）状态；文本：%v", tester.Texts())
	}

	// 在歌手页关注回来 → 列表状态同步加回卡片。
	if err := tester.Click("关注歌手"); err != nil {
		t.Fatalf("歌手页点击关注失败：%v", err)
	}
	select {
	case req := <-reqCh:
		if req != "POST /singer/s1/follow" {
			t.Fatalf("请求 = %q", req)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("歌手页关注未发出 POST 请求")
	}
	waitFollowCond(t, app, "歌手页关注同步回列表缓存", func() bool {
		return app.isSingerFollowed("s1") && containsFollowedSinger(app.followSingers.singers, "s1")
	})
	waitFollowToast(t, tester, "已关注")

	app.Router.Push("/singers")
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	mustFind(t, tester, "周杰伦")
	mustFind(t, tester, "取消关注歌手")
}

// TestFollowSingerCardUnfollowFailureReloads 列表里取消关注失败：乐观移除的卡片
// 必须靠整页重载回来（服务端还没删掉它），关注态缓存也回滚为已关注，并给失败 toast。
func TestFollowSingerCardUnfollowFailureReloads(t *testing.T) {
	app, reqCh, flipFail := cardFollowFixture(t, false)
	flipFail() // 让 DELETE 返回 400
	app.followSingers = followSingersState{
		loaded: true, page: 1,
		singers: []backend.FollowedSinger{{Mid: "s1", Name: "周杰伦"}, {Mid: "s2", Name: "林俊杰"}},
	}
	app.followCache = singerFollowCache{loaded: true, mids: map[string]bool{"s1": true, "s2": true}}
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()

	if err := tester.Click("取消关注歌手"); err != nil {
		t.Fatalf("点击卡片取消关注按钮失败：%v", err)
	}
	tester.Frame()
	if err := tester.Click("取消关注"); err != nil {
		t.Fatalf("点击确认按钮失败：%v", err)
	}
	select {
	case <-reqCh:
	case <-time.After(2 * time.Second):
		t.Fatal("未收到 DELETE 请求")
	}
	waitFollowToast(t, tester, "取消关注失败：网络抖动")
	// 失败重置了 ps.loaded，视图重建后 ensureFollowSingers 重拉第 1 页，拿回服务端真实的两条歌手。
	waitFollowCond(t, app, "失败后整页重载回真实列表", func() bool {
		return app.followSingers.loaded && len(app.followSingers.singers) == 2 && app.isSingerFollowed("s1")
	})
	tester.Frame()
	mustFind(t, tester, "周杰伦")
	mustFind(t, tester, "林俊杰")

	// 确认框已关闭，不该还留着 AlertDialog 的取消按钮对。
	if app.unfollowDialogState().open.Get() {
		t.Error("确认操作后二次确认框应已关闭")
	}
}

// TestSingerFollowNilAPISafe 未接后端（API==nil）时关注入口与页面都应安全退化。
func TestSingerFollowNilAPISafe(t *testing.T) {
	app, _ := testApp(t)
	app.API = nil
	app.PL = coverApp(t).PL // 已登录的假 player
	app.requestToggleSingerFollow(backend.FollowedSinger{Mid: "s1", Name: "周杰伦"})
	app.setSingerFollow(backend.FollowedSinger{Mid: "s1", Name: "周杰伦"}, true)
	app.ensureFollowCache()
	app.loadMoreFollowSingers(&app.followSingers)
	if app.followCache.loading || app.followSingers.loadingMore {
		t.Fatal("API==nil 不应进入后台加载状态")
	}
	if app.unfollowDialogState().open.Get() {
		t.Fatal("API==nil 不应弹关注确认框")
	}
}
