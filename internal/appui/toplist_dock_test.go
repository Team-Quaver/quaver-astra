package appui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/conf"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

func toplistDockTestInfo() backend.ToplistInfo {
	return backend.ToplistInfo{
		ID: 5, Title: "内地榜", Songnum: 40, Listennum: 12340000,
		Period: "2026_52", UpdateType: 0, UpdateTime: "2026-12-24", UpdateTips: "每周更新",
		History: backend.ToplistHistory{Year: []int{2026}, SubPeriod: [][]int{{52, 51, 50, 49, 48, 47, 46, 45, 44, 43}}},
	}
}

// TestToplistPeriodDockGeometry 守期次 dock 的几何：与歌单搜索/排序完全同一套
// p 插值（p=0 在页头下方 36 高占位处右对齐列表右缘，p=1 收进吸顶条右侧并让出
// 滚动条滑位），占位高 36，不登记 songViewFilter，滚轮在控件上也能滚页面，
// 滚动形变 0 次整页 invalidate；窄窗（320）下不盖小封面、夹在 songDockLeftMin 右侧。
func TestToplistPeriodDockGeometry(t *testing.T) {
	info := toplistDockTestInfo()
	songs := listActionSongs(60)
	app := &App{
		PL:     player.New(npBackend{}, loadEngine{}, &nullPrefs{}),
		Conf:   conf.Open(t.TempDir()),
		Router: ui.NewRouter("/toplist/5"),
		Covers: NewCoverCache(),
		toplists: map[int64]*toplistState{5: {
			loaded: true, page: 1, info: info, songs: songs,
		}},
		playlist:      map[int64]*playlistState{},
		lastLyricLine: -2,
	}
	setToplistPeriodOptions(app.toplists[5], info)
	app.initSignals()
	windowMode(app)
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	tester.Frame()
	st := app.toplists[5]
	m := &st.sticky

	if _, ok := tester.Find("列表内搜索排序"); ok {
		t.Fatal("榜单页不该出现列表内搜索/排序 dock")
	}
	if app.songView.Load() != nil {
		t.Fatal("榜单期次 dock 不该往 a.songView 登记 songViewFilter")
	}
	if w := tester.OwnedWrites(); len(w) > 0 {
		t.Fatalf("期次 dock 视图体写了信号：%v", w)
	}
	if u := tester.Untracked(); len(u) > 0 {
		t.Fatalf("期次 dock 存在未订阅的信号读取：%v", u)
	}
	dock, ok := tester.Find("榜单期次回溯")
	if !ok {
		t.Fatalf("可回溯榜没有「榜单期次回溯」dock；文本：%v", tester.Texts())
	}
	span := m.headBottom - stickyBarHeight
	if m.p != 0 || absF32(dock.W-topPeriodDockW) > 0.5 || absF32(dock.H-songDockCtrlHeight) > 0.5 {
		t.Fatalf("p=0 dock 尺寸不对：dock=%+v p=%.3f", dock, m.p)
	}
	// 36 高占位：dock 高 30，垂直居中 -> dock.Y = headBottom + 3（相对页面根）。
	if absF32(dock.Y-(topBarH+m.headBottom+float32(songDockHeight-songDockCtrlHeight)/2)) > 1.5 {
		t.Fatalf("p=0 dock 没落在 36 高占位里：dock.Y=%.1f headBottom=%.1f", dock.Y, m.headBottom)
	}
	if wantRight := float32(testWinW - stickyBarPadX); absF32(dock.X+dock.W-wantRight) > 1.5 {
		t.Fatalf("p=0 dock 右缘 %.1f，期望 %.1f", dock.X+dock.W, wantRight)
	}
	selRect, ok := tester.Find("选择榜单期次")
	if !ok || absF32(selRect.W-topPeriodDockW) > 0.5 || absF32(selRect.X-dock.X) > 0.5 {
		t.Fatalf("下拉应填满 dock 槽位（右对齐）：sel=%+v dock=%+v", selRect, dock)
	}

	// 控件上滚轮转发给外层滚动。
	center := ui.Point{X: dock.X + dock.W/2, Y: dock.Y + dock.H/2}
	tester.Scroll(center, 0, 120)
	tester.Frame()
	if st.scroll.Y() <= 0 {
		t.Fatalf("在期次控件上滚轮没有滚动外层 ScrollView：Y=%.1f", st.scroll.Y())
	}
	st.scroll.ScrollTo(0, 0)
	tester.Frame()
	settleSticky(t, tester)

	// 半程：与封面同一个 p 插值，右缘在 (testWinW-24-188) 与 (testWinW-24-188-14) 之间。
	st.scroll.ScrollTo(0, span*0.5)
	tester.Frame()
	settleSticky(t, tester)
	dockMid := mustFind(t, tester, "榜单期次回溯")
	startX := float32(testWinW - stickyBarPadX - topPeriodDockW)
	wantMidX := startX + (-songDockBarInset)*m.p
	if absF32(dockMid.X-wantMidX) > 1.5 {
		t.Fatalf("半程 dock.X=%.1f，期望按 p=%.3f 插值到 %.1f", dockMid.X, m.p, wantMidX)
	}

	// 滚动形变期间 0 次整页 invalidate。
	before := app.invalidateN.Load()
	for _, y := range []float32{0, span * 0.25, span * 0.5, span * 0.75, span} {
		st.scroll.ScrollTo(0, y)
		tester.Frame()
		tester.Advance(40 * time.Millisecond)
	}
	settleSticky(t, tester)
	if got := app.invalidateN.Load() - before; got != 0 {
		t.Errorf("期次 dock 滚动形变触发了 %d 次整页重建（应为 0）", got)
	}
	if m.p < 0.99 {
		t.Fatalf("p 未到吸顶：%.3f", m.p)
	}
	dockFull := mustFind(t, tester, "榜单期次回溯")
	if wantRight := float32(testWinW - stickyBarPadX - songDockBarInset); absF32(dockFull.X+dockFull.W-wantRight) > 1.5 {
		t.Fatalf("p=1 dock 右缘 %.1f，期望 %.1f（让出滚动条滑位）", dockFull.X+dockFull.W, wantRight)
	}
	wantBarCenterY := float32(topBarH + (stickyBarHeight-songDockCtrlHeight)/2)
	if absF32(dockFull.Y-wantBarCenterY) > 1.5 {
		t.Fatalf("p=1 dock 应在吸顶条内垂直居中：Y=%.1f，期望 %.1f", dockFull.Y, wantBarCenterY)
	}
	coverFull := mustFind(t, tester, "榜单封面")
	if dockFull.X <= coverFull.X+coverFull.W {
		t.Fatalf("p=1 dock 盖住了小封面：dock.X=%.1f cover 右缘=%.1f", dockFull.X, coverFull.X+coverFull.W)
	}

	// 窄窗 320：p=0 与 p=1 都不盖小封面且 >= songDockLeftMin。
	tester.Resize(320, 720)
	st.scroll.ScrollTo(0, 0)
	tester.Frame()
	settleSticky(t, tester)
	dn0 := mustFind(t, tester, "榜单期次回溯")
	if dn0.X < songDockLeftMin-0.5 {
		t.Fatalf("窄窗 p=0 dock.X=%.1f 小于 songDockLeftMin=%d", dn0.X, songDockLeftMin)
	}
	st.scroll.ScrollTo(0, m.headBottom-stickyBarHeight)
	tester.Frame()
	settleSticky(t, tester)
	dn1 := mustFind(t, tester, "榜单期次回溯")
	cov1 := mustFind(t, tester, "榜单封面")
	if dn1.X < songDockLeftMin-0.5 || dn1.X < cov1.X+cov1.W {
		t.Fatalf("窄窗 p=1 dock 压到小封面/标题：dock=%+v cover=%+v", dn1, cov1)
	}
}

// TestToplistPeriodDockPopupAtTopAndSticky 用真实点击在 p=0 与 p=1 两个位置
// 实测期次下拉：能点开、弹层不被覆盖层裁切或遮挡、跨 invalidate 存活、点选后
// 列表切到该期数据且弹层收起；弹层关掉后列表行与右下浮钮照常可点。
func TestToplistPeriodDockPopupAtTopAndSticky(t *testing.T) {
	var mu sync.Mutex
	var periodsSeen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Query().Get("period")
		mu.Lock()
		periodsSeen = append(periodsSeen, p)
		mu.Unlock()
		retP := p
		if retP == "" {
			retP = "2026_52"
		}
		var items []string
		for i := 1; i <= 40; i++ {
			name := fmt.Sprintf("P-%s-song%d", retP, i)
			items = append(items, fmt.Sprintf(`{"mid":"%s-%d","id":%d,"type":1,"name":%q}`, retP, i, i, name))
		}
		_, _ = fmt.Fprintf(w, `{"code":0,"msg":"ok","data":{"info":{"id":5,"title":"内地榜","songnum":40,"listennum":12340000,"period":%q,"update_type":0,"history":{"year":[2026],"sub_period":[[52,51,50,49]]}},"songs":[%s],"total":40,"hasmore":false}}`,
			retP, strings.Join(items, ","))
	}))
	defer srv.Close()

	app := &App{
		API:           backend.NewClient(srv.URL),
		PL:            player.New(npBackend{}, loadEngine{}, &nullPrefs{}),
		Conf:          conf.Open(t.TempDir()),
		Router:        ui.NewRouter("/toplist/5"),
		Covers:        NewCoverCache(),
		toplists:      map[int64]*toplistState{},
		playlist:      map[int64]*playlistState{},
		lastLyricLine: -2,
	}
	app.initSignals()
	// 不开 frameLoopOff：后台 a.update 不直接 bump frame，等 testMu 下状态落地后由 tester.Frame 驱动。
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	waitCond(t, tester, func() bool {
		app.testMu.Lock()
		defer app.testMu.Unlock()
		st := app.toplists[5]
		return st != nil && st.loaded && len(st.songs) == 40
	}, "首次加载 2026_52")
	tester.Frame()

	// 两个位置各切一次：p=0 从最新切到 2026_51，p=1 切到 2026_50。
	stages := []struct {
		period string
		scroll bool
	}{{"2026_51", false}, {"2026_50", true}}

	for _, stage := range stages {
		st := app.toplists[5]
		m := &st.sticky
		if stage.scroll {
			span := m.headBottom - stickyBarHeight
			st.scroll.ScrollTo(0, span)
			tester.Frame()
			settleSticky(t, tester)
			if m.p < 0.99 {
				t.Fatalf("吸顶态 p 未到位：%.3f", m.p)
			}
			// 吸顶态先验证 dock 位置在吸顶条内、首行不被弹层残留挡住。
			dock := mustFind(t, tester, "榜单期次回溯")
			if absF32(dock.Y-(topBarH+float32(stickyBarHeight-songDockCtrlHeight)/2)) > 1.5 {
				t.Fatalf("吸顶态 dock 不在吸顶条内：%+v", dock)
			}
		}

		if err := tester.Click("选择榜单期次"); err != nil {
			t.Fatalf("scroll=%v 点不开期次选择器：%v", stage.scroll, err)
		}
		tester.Frame()
		openSig := app.selectOpen("topPeriod:5")
		if !openSig.Peek() {
			t.Fatalf("scroll=%v 点击后 open 信号未置真", stage.scroll)
		}

		// 弹层开着时触发一次普通 invalidate + 整帧：弹层必须存活且选项仍可命中。
		app.invalidate()
		tester.Frame()
		if !openSig.Peek() {
			t.Fatalf("scroll=%v 一次 invalidate 就收起了期次弹层", stage.scroll)
		}

		wantLabel := toplistPeriodLabeler(st.periods)(stage.period)
		optRect := mustFind(t, tester, wantLabel)
		if optRect.W <= 0 || optRect.H <= 0 || optRect.X < 0 || optRect.X+optRect.W > testWinW || optRect.Y < 0 || optRect.Y+optRect.H > testWinH {
			t.Fatalf("期次弹层选项超出窗口（被裁切/移出屏幕）：rect=%+v win=%dx%d", optRect, testWinW, testWinH)
		}
		if err := tester.Click(wantLabel); err != nil {
			t.Fatalf("scroll=%v 点不到弹层选项 %q（被覆盖或遮挡）：%v", stage.scroll, wantLabel, err)
		}

		wantSong := "P-" + stage.period + "-song1"
		waitCond(t, tester, func() bool {
			app.testMu.Lock()
			defer app.testMu.Unlock()
			return st.period == stage.period && st.loaded && !st.loading && len(st.songs) == 40 && st.songs[0].DisplayName() == wantSong
		}, "点击弹层选项后列表切到 "+stage.period)
		tester.Frame()
		if openSig.Peek() {
			t.Fatalf("scroll=%v 选完期次后弹层未收起", stage.scroll)
		}
		if !tester.HasText(wantSong) {
			t.Fatalf("scroll=%v 视图未渲染新期次歌曲 %q", stage.scroll, wantSong)
		}

		// 弹层关掉后列表行与右下浮钮不残留遮挡：
		// 先滚动离开顶部，点「回到顶部」能真的回到 0；再双击一行能正常触发播放。
		st.scroll.ScrollTo(0, 300)
		tester.Frame()
		tester.Advance(50 * time.Millisecond)
		tester.Frame()
		if err := tester.Click("回到顶部"); err != nil {
			t.Fatalf("scroll=%v 弹层关闭后「回到顶部」被挡：%v", stage.scroll, err)
		}
		tester.Advance(600 * time.Millisecond)
		tester.Frame()
		if st.scroll.Y() > 1 {
			t.Fatalf("回到顶部后 Y=%.1f", st.scroll.Y())
		}
		// 滚回列表往下一点，确认列表行本身可点（单击不遮挡弹层残留）。
		if err := tester.Click(wantSong); err != nil {
			t.Fatalf("scroll=%v 列表行 %q 被残留遮挡点不到：%v", stage.scroll, wantSong, err)
		}
	}

	mu.Lock()
	defer mu.Unlock()
	for _, want := range []string{"2026_51", "2026_50"} {
		found := false
		for _, got := range periodsSeen {
			if got == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("后端未收到期次 %s，实际请求：%v", want, periodsSeen)
		}
	}
}
