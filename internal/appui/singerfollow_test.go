package appui

import (
	"image"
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

	"github.com/egoist/mygo/ui"
)

// singerFollowViewFixture 造一个已登录、歌手 s1 详情已就绪、关注缓存已预置的歌手页。
// 缓存预置 loaded=true 可避免测试期间额外发出全量翻页请求干扰请求计数。
func singerFollowViewFixture(t *testing.T, mids map[string]bool, windowed bool, handler http.HandlerFunc) (*App, *ui.Tester, chan string) {
	t.Helper()
	reqCh := make(chan string, 32)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/singer/s1/follow" {
			reqCh <- r.Method + " " + r.URL.Path
		}
		handler(w, r)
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
	if mids == nil {
		mids = map[string]bool{}
	}
	app.followCache = singerFollowCache{loaded: true, mids: mids}
	app.followSingers = followSingersState{loaded: true, page: 1}
	app.Router = ui.NewRouter("/singer/s1?name=" + url.QueryEscape("周杰伦"))
	// windowed=true（frameLoopOff）只用于纯悬停动画断言，测试期间不触发后台 a.update；
	// 点击/确认类用例保持默认 Tester 口径，后台 a.update 只写状态，由 tester.Frame 统一重建。
	if windowed {
		windowMode(app)
	}
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	return app, tester, reqCh
}

// hoverSingerBtn 把指针移到关注按钮中心并推进过 140ms 淡入过渡。
func hoverSingerBtn(t *testing.T, tester *ui.Tester, label string) ui.Rect {
	t.Helper()
	r := mustFind(t, tester, label)
	tester.MoveTo(r.Center())
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	return r
}

// waitFollowToast 驱动帧直到界面出现指定 toast 文本（异步 HTTP 回包后轮询，不睡动画时间）。
func waitFollowToast(t *testing.T, tester *ui.Tester, exact string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		if tester.HasExactText(exact) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("未看到 toast %q；当前文本：%v", exact, tester.Texts())
}

// diffPixelsFrom 统计矩形内与参考底色色差明显的像素数。
func diffPixelsFrom(img image.Image, x0, y0, x1, y1 int, bg color.RGBA) int {
	n := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			c := color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 255}
			if absDiff(int(c.R), int(bg.R))+absDiff(int(c.G), int(bg.G))+absDiff(int(c.B), int(bg.B)) > 30 {
				n++
			}
		}
	}
	return n
}

// TestSingerPageFollowButtonHoverReveal 守住歌手页头像下方关注按钮的三条几何/显隐约定：
// 头像原位不动（覆盖层按固定坐标画）、按钮在占位盒正下方预留固定行、默认透明且 GroupHover 后显现，
// 悬停前后按钮矩形不跳动。
func TestSingerPageFollowButtonHoverReveal(t *testing.T) {
	_, tester, _ := singerFollowViewFixture(t, map[string]bool{}, true, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"ok":true}}`))
	})

	avatar := mustFind(t, tester, "歌手头像")
	if avatar.X != stickyCoverBaseX || avatar.Y != topBarH+stickyCoverBaseY || avatar.W != stickyCoverSize || avatar.H != stickyCoverSize {
		t.Fatalf("覆盖层头像位置变了：%+v", avatar)
	}
	btn, ok := tester.Find("关注歌手")
	if !ok {
		t.Fatalf("已登录歌手页应有「关注歌手」按钮；当前文本：%v", tester.Texts())
	}
	if btn.W < 24 || btn.W != btn.H {
		t.Errorf("关注按钮应是圆形小方盒，got %+.1f", btn)
	}
	if btn.Y < avatar.Y+avatar.H {
		t.Errorf("关注按钮 y=%.1f 应在 168 头像底边 %.1f 下方", btn.Y, avatar.Y+avatar.H)
	}
	if cx := btn.X + btn.W/2; cx < avatar.X || cx > avatar.X+avatar.W {
		t.Errorf("关注按钮中心 x=%.1f 未对齐在头像横向范围 [%.1f, %.1f] 内", cx, avatar.X, avatar.X+avatar.W)
	}

	img := tester.Image()
	bg := at(img, int(btn.X)-20, int(btn.Center().Y))
	before := diffPixelsFrom(img, int(btn.X)+2, int(btn.Y)+2, int(btn.X+btn.W)-2, int(btn.Y+btn.H)-2, bg)
	if before > 3 {
		t.Fatalf("未悬停时按钮区域已有 %d 个异色像素，默认应 Opacity(0) 不可见", before)
	}

	after := hoverSingerBtn(t, tester, "关注歌手")
	if absDiff(int(after.X*10), int(btn.X*10)) > 5 || absDiff(int(after.Y*10), int(btn.Y*10)) > 5 || after.W != btn.W || after.H != btn.H {
		t.Fatalf("悬停前后按钮位置/尺寸发生抖动：%+v → %+v", btn, after)
	}
	img = tester.Image()
	visible := diffPixelsFrom(img, int(btn.X)+2, int(btn.Y)+2, int(btn.X+btn.W)-2, int(btn.Y+btn.H)-2, bg)
	if visible < 20 {
		t.Fatalf("GroupHover 后按钮仍未显现（异色像素仅 %d 个）", visible)
	}
}

// TestSingerPageUnfollowNeedsConfirm 已关注显示 −（取消关注歌手）；点它只弹确认框不发请求，
// 点「取消」零请求且关注态不变；重新打开后点「取消关注」才发 DELETE 并同步取消态与 toast。
func TestSingerPageUnfollowNeedsConfirm(t *testing.T) {
	app, tester, reqCh := singerFollowViewFixture(t, map[string]bool{"s1": true}, false, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"ok":true}}`))
	})

	if _, ok := tester.Find("关注歌手"); ok {
		t.Fatal("已关注歌手不应显示「关注歌手」（+），应显示取消关注（−）")
	}
	hoverSingerBtn(t, tester, "取消关注歌手")
	if err := tester.Click("取消关注歌手"); err != nil {
		t.Fatalf("点击取消关注按钮失败：%v", err)
	}
	tester.Frame()
	if !app.unfollowDialogState().open.Get() {
		t.Fatal("点击已关注按钮后应先打开二次确认框，而不是直接取关")
	}
	mustFind(t, tester, "确定取消关注「周杰伦」？")
	mustFind(t, tester, "取消")
	mustFind(t, tester, "取消关注")

	if err := tester.Click("取消"); err != nil {
		t.Fatalf("点击确认框「取消」失败：%v", err)
	}
	tester.Advance(300 * time.Millisecond)
	tester.Frame()
	if app.unfollowDialogState().open.Get() {
		t.Fatal("点「取消」后确认框应关闭")
	}
	select {
	case req := <-reqCh:
		t.Fatalf("点「取消」不得发出任何关注请求，实际发出了 %s", req)
	default:
	}
	if !app.isSingerFollowed("s1") {
		t.Fatal("点「取消」后本地关注态不应改变")
	}
	if _, ok := tester.Find("取消关注歌手"); !ok {
		t.Fatal("取消后歌手页仍应显示已关注（−）按钮")
	}

	// 再次打开并确认取消关注。
	hoverSingerBtn(t, tester, "取消关注歌手")
	if err := tester.Click("取消关注歌手"); err != nil {
		t.Fatalf("再次点击取消关注失败：%v", err)
	}
	tester.Frame()
	if err := tester.Click("取消关注"); err != nil {
		t.Fatalf("点击确认按钮「取消关注」失败：%v", err)
	}
	var gotReq string
	select {
	case gotReq = <-reqCh:
	case <-time.After(2 * time.Second):
		t.Fatal("确认取消关注后未收到 DELETE 请求")
	}
	if gotReq != http.MethodDelete+" /singer/s1/follow" {
		t.Fatalf("取消关注请求 = %q，期望 DELETE /singer/s1/follow", gotReq)
	}
	waitFollowCond(t, app, "取消关注缓存已清除", func() bool { return !app.isSingerFollowed("s1") })
	waitFollowToast(t, tester, "已取消关注")
	if _, ok := tester.Find("关注歌手"); !ok {
		t.Fatal("取消关注成功后按钮应切回 +（关注歌手）")
	}
}

// TestSingerPageFollowOptimisticAndRollback 未关注点击直接 POST（无需确认）：
// 服务端未返回前缓存与按钮已乐观翻转；服务端返回业务失败时回滚原状态并 toast 原因。
func TestSingerPageFollowOptimisticAndRollback(t *testing.T) {
	gate := make(chan struct{})
	var mu sync.Mutex
	fail := false
	app, tester, reqCh := singerFollowViewFixture(t, map[string]bool{}, false, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		f := fail
		mu.Unlock()
		if f {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":-1,"msg":"上游拒绝","data":null}`))
			return
		}
		// 卡住宿主响应，验证「服务端还没回，UI 已经乐观变了」。
		select {
		case <-gate:
		case <-time.After(3 * time.Second):
		}
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"ok":true}}`))
	})

	hoverSingerBtn(t, tester, "关注歌手")
	if err := tester.Click("关注歌手"); err != nil {
		t.Fatalf("点击关注按钮失败：%v", err)
	}
	select {
	case req := <-reqCh:
		if req != http.MethodPost+" /singer/s1/follow" {
			t.Fatalf("关注请求 = %q，期望 POST", req)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("点击未关注按钮未发出 POST 请求（未关注不应弹确认框）")
	}
	if app.unfollowDialogState().open.Get() {
		t.Fatal("未关注时点 + 不应弹确认框")
	}
	if !app.isSingerFollowed("s1") {
		t.Fatal("服务端未回包前缓存未做乐观更新")
	}
	tester.Frame()
	if _, ok := tester.Find("取消关注歌手"); !ok {
		t.Fatal("乐观更新后按钮应立即切为 −（取消关注歌手）")
	}
	close(gate)
	waitFollowToast(t, tester, "已关注")

	// 失败回滚：服务端 400 时取消关注退回「仍已关注」，关注退回「未关注」并给失败 toast。
	mu.Lock()
	fail = true
	mu.Unlock()
	app.setSingerFollow(backend.FollowedSinger{Mid: "s1", Name: "周杰伦"}, false)
	waitFollowToast(t, tester, "取消关注失败：上游拒绝")
	waitFollowCond(t, app, "取消失败回滚回已关注", func() bool { return app.isSingerFollowed("s1") })

	app.testMu.Lock()
	app.followCache.mids["s1"] = false
	app.testMu.Unlock()
	app.setSingerFollow(backend.FollowedSinger{Mid: "s1", Name: "周杰伦"}, true)
	waitFollowToast(t, tester, "关注失败：上游拒绝")
	if app.isSingerFollowed("s1") {
		t.Fatal("关注失败后缓存应回滚为未关注")
	}
	tester.Frame()
	if _, ok := tester.Find("关注歌手"); !ok {
		t.Fatal("关注失败回滚后按钮应退回 +（关注歌手）")
	}
}

// TestFollowCachePagesCapAndTouched 验证关注态全量缓存：按 100/页翻完 hasmore、
// touched 本地乐观态不被旧快照冲掉、hasmore 恒 true 时严格停在 20 页硬上限。
func TestFollowCachePagesCapAndTouched(t *testing.T) {
	t.Run("翻页去重并保留本地操作", func(t *testing.T) {
		var mu sync.Mutex
		var pages []string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			pages = append(pages, r.URL.RawQuery)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Query().Get("page") == "1" {
				_, _ = w.Write([]byte(`{"code":0,"data":{"singers":[{"mid":"m1"},{"mid":"m2"}],"hasmore":true}}`))
				return
			}
			_, _ = w.Write([]byte(`{"code":0,"data":{"singers":[{"mid":"m2"},{"mid":"m3"}],"hasmore":false}}`))
		}))
		defer srv.Close()
		app := coverApp(t)
		app.API = backend.NewClient(srv.URL)
		app.followCache = singerFollowCache{
			mids:    map[string]bool{"mLocal": true, "m1": false},
			touched: map[string]bool{"mLocal": true, "m1": true},
		}
		app.ensureFollowCache()
		waitFollowCond(t, app, "全量缓存拉取完成", func() bool { return app.followCache.loaded })
		// m1 被本地显式取消（touched 且当前 false），服务端快照虽有 m1 也不应复活它。
		if app.isSingerFollowed("m1") {
			t.Fatal("本地刚取消的 m1 被服务端旧快照覆盖复活了")
		}
		if !app.isSingerFollowed("m2") || !app.isSingerFollowed("m3") || !app.isSingerFollowed("mLocal") {
			t.Fatalf("合并后的关注集合不对：%+v", app.followCache.mids)
		}
		mu.Lock()
		defer mu.Unlock()
		if len(pages) != 2 {
			t.Fatalf("请求页数 = %d，期望 2：%v", len(pages), pages)
		}
		for i, raw := range pages {
			v, _ := url.ParseQuery(raw)
			if v.Get("page") != strconv.Itoa(i+1) || v.Get("num") != "100" {
				t.Errorf("第 %d 页 query = %q", i+1, raw)
			}
		}
	})

	t.Run("20 页硬上限截断", func(t *testing.T) {
		var count int
		var mu sync.Mutex
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			count++
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":0,"data":{"singers":[{"mid":"x"}],"hasmore":true}}`))
		}))
		defer srv.Close()
		app := coverApp(t)
		app.API = backend.NewClient(srv.URL)
		app.ensureFollowCache()
		waitFollowCond(t, app, "上限截断完成", func() bool { return app.followCache.loaded })
		mu.Lock()
		n := count
		mu.Unlock()
		if n != singerFollowCacheMaxPages {
			t.Fatalf("hasmore 恒 true 时应只请求 %d 页，实际 %d 次", singerFollowCacheMaxPages, n)
		}
	})

	t.Run("失败退避不随视图重建重试风暴", func(t *testing.T) {
		var count atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			count.Add(1)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"code":-1,"msg":"bad gateway"}`))
		}))
		defer srv.Close()
		app := coverApp(t)
		app.API = backend.NewClient(srv.URL)
		app.ensureFollowCache()
		waitFollowCond(t, app, "首次失败落 failed 标记", func() bool { return app.followCache.failed && !app.followCache.loading })
		// 模拟多次视图重建再次触发 ensure：不应再发请求。
		for i := 0; i < 5; i++ {
			app.ensureFollowCache()
		}
		if got := count.Load(); got != 1 {
			t.Fatalf("缓存拉取失败后自动重试了 %d 次，期望只保留首次 1 次（手动刷新再放开）", got)
		}
	})
}

// TestSingerPageUnauthHidesFollowButton 未登录歌手页不显示关注按钮（避免点了没用的死按钮），
// 也不拉取关注缓存。
func TestSingerPageUnauthHidesFollowButton(t *testing.T) {
	app, tester := testApp(t)
	app.singers = map[string]*singerState{}
	seedSinger(app)
	st := app.singers["s1"]
	st.info.Avatar = ""
	st.profile.Pic = ""
	app.Covers.PutRaw(singerPicURL("s1", ""), solidCoverPNG(t, color.RGBA{G: 120, A: 255}))
	app.Router = ui.NewRouter("/singer/s1?name=周杰伦")
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	if _, ok := tester.Find("关注歌手"); ok {
		t.Fatal("未登录歌手页不应显示关注按钮")
	}
	if _, ok := tester.Find("取消关注歌手"); ok {
		t.Fatal("未登录歌手页不应显示取消关注按钮")
	}
	mustFind(t, tester, "歌手头像")
}
