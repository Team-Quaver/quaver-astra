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

func periodValues(opts []topPeriodOption) []string {
	out := make([]string, len(opts))
	for i, o := range opts {
		out[i] = o.Value
	}
	return out
}

// TestRecentToplistPeriodsShapes 守期次生成口径：
// 周榜必须按 history.year/sub_period 给出的可用周次（上游二维数组、含缺周与尾部 0），
// 不能盲目按周生成出上游不存在的 YYYY_0 / 缺周（实测 QQ 对这些期次返回「请求需要签名」）；
// 日榜生成近三个月 YYYY-MM-DD；实时榜（YYYYMMDDHH）只列到天、不爆出两千条小时选项。
func TestRecentToplistPeriodsShapes(t *testing.T) {
	now := time.Date(2026, 12, 29, 11, 0, 0, 0, time.Local)
	cutoff := time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC)

	t.Run("weekly_from_nested_history", func(t *testing.T) {
		info := backend.ToplistInfo{
			UpdateType: 0, Period: "2026_52",
			History: backend.ToplistHistory{
				Year: []int{2026, 2025},
				// 2026 故意缺第 40 周，模拟国乐榜真实 history。
				SubPeriod: [][]int{{52, 52, 51, 50, 41, 44, 0}, {53, 52, 51}},
			},
		}
		opts := recentToplistPeriods(info, now)
		vals := periodValues(opts)
		if vals[0] != "" || opts[0].Label != "最新一期" {
			t.Fatalf("第一项必须是「最新一期」：%+v", opts[0])
		}
		joined := strings.Join(vals, ",")
		for _, want := range []string{"2026_52", "2026_41", "2026_44"} {
			if !strings.Contains(joined, want) {
				t.Errorf("缺少期次 %s；got %s", want, joined)
			}
		}
		for _, bad := range []string{"2026_40", "2026_0"} {
			for _, v := range vals {
				if v == bad {
					t.Errorf("不应生成不存在/无效的期次 %s", bad)
				}
			}
		}
		// 窗口外的周（第 39 周周日早于 9/29）与跨年旧周不应出现。
		for _, v := range vals {
			if v == "2026_39" || v == "2025_52" {
				t.Errorf("超出近三个月窗口的期次 %s 不该出现", v)
			}
		}
		// 去重检查（52 在同一行出现两次只保留一个）。
		count52 := 0
		for _, v := range vals {
			if v == "2026_52" {
				count52++
			}
		}
		if count52 != 1 {
			t.Errorf("2026_52 出现了 %d 次，期望去重为 1", count52)
		}
	})

	t.Run("weekly_fallback_without_history", func(t *testing.T) {
		opts := recentToplistPeriods(backend.ToplistInfo{UpdateType: 0, Period: "2026_52"}, now)
		if len(opts) < 12 || len(opts) > 16 {
			t.Fatalf("近三个月周榜应约 13~14 周，实际 %d 项：%v", len(opts), opts)
		}
	})

	t.Run("daily_three_months", func(t *testing.T) {
		info := backend.ToplistInfo{UpdateType: 1, Period: "2026-12-29"}
		opts := recentToplistPeriods(info, now)
		// 12-29 往前三个月是 09-29，含首尾共 92 天 + 「最新一期」= 93。
		if len(opts) < 90 || len(opts) > 94 {
			t.Fatalf("日榜近三个月期次数异常：%d", len(opts))
		}
		last := opts[len(opts)-1].Value
		d, err := time.ParseInLocation("2006-01-02", last, time.UTC)
		if err != nil || d.Before(cutoff) || d.Equal(cutoff.AddDate(0, 0, -2)) {
			t.Fatalf("最后一天 %q 超出近三个月窗口：%v", last, err)
		}
		for _, v := range opts[1:] {
			if !topDayPeriodRe.MatchString(v.Value) {
				t.Fatalf("日榜期次格式错误：%q", v.Value)
			}
		}
	})

	t.Run("hourly_one_per_day", func(t *testing.T) {
		info := backend.ToplistInfo{UpdateType: 2, Period: "2026122911"}
		opts := recentToplistPeriods(info, now)
		if len(opts) < 90 || len(opts) > 95 {
			t.Fatalf("实时榜应按天给约 92 项，实际 %d", len(opts))
		}
		if opts[1].Value != "2026122911" {
			t.Errorf("今天那一项应取当前最新小时期次，实际 %q", opts[1].Value)
		}
		if opts[2].Value != "2026122823" {
			t.Errorf("过去那一天应取 23 点档，实际 %q", opts[2].Value)
		}
	})

	t.Run("support_and_whitelist_override", func(t *testing.T) {
		if toplistHistorySupported(backend.ToplistInfo{ID: 133, Title: "音乐指数榜"}) {
			t.Error("period 为空且无 history 的榜（音乐指数榜）不可回溯")
		}
		if !toplistHistorySupported(backend.ToplistInfo{ID: 62, Title: "飙升榜", Period: "2026-12-29"}) {
			t.Error("period 非空的日榜应可回溯")
		}
		// 用户后续给清单时只需改 toplistHistoryAllowTitles，不用动视图代码。
		toplistHistoryAllowTitles = []string{" 热歌榜 "}
		defer func() { toplistHistoryAllowTitles = nil }()
		if !toplistHistorySupported(backend.ToplistInfo{ID: 26, Title: "热歌榜", Period: "2026-12-29"}) {
			t.Error("清单内榜单应可回溯")
		}
		if toplistHistorySupported(backend.ToplistInfo{ID: 62, Title: "飙升榜", Period: "2026-12-29"}) {
			t.Error("清单外榜单应被收窄掉")
		}
	})
}

// TestToplistPeriodSwitchAndStaleDiscard 回归：
// 病根：切换榜单期次若只重拉数据而不复位分页/滚动，列表会停在旧期次的中段；
// 而在途的旧期次第一页/翻页请求晚到时，会把新期次的歌曲覆盖或拼进旧歌。
func TestToplistPeriodSwitchAndStaleDiscard(t *testing.T) {
	var mu sync.Mutex
	var requests []string
	latestGate := make(chan struct{})
	oldPage2Gate := make(chan struct{})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		period := r.URL.Query().Get("period")
		page := 1
		_, _ = fmt.Sscanf(r.URL.Query().Get("page"), "%d", &page)
		mu.Lock()
		requests = append(requests, fmt.Sprintf("p=%d period=%s", page, period))
		mu.Unlock()

		// 旧最新一期请求故意卡住，等切完新期次再回来。
		if period == "" {
			<-latestGate
		}
		if period == "2026_51" && page == 2 {
			<-oldPage2Gate
		}

		prefix := "latest"
		if period != "" {
			prefix = strings.ReplaceAll(period, "-", "")
		}
		perPage := 100
		total := 150
		from := (page-1)*perPage + 1
		to := min(total, page*perPage)
		var items []string
		for n := from; n <= to; n++ {
			items = append(items, fmt.Sprintf(`{"mid":"%s-m%d","id":%d,"type":1,"name":"%s-song%d"}`, period, n, n, prefix, n))
		}
		hasmore := page*perPage < total
		_, _ = fmt.Fprintf(w, `{"code":0,"msg":"ok","data":{"info":{"id":5,"title":"内地榜","songnum":150,"period":%q,"update_type":0,"history":{"year":[2026],"sub_period":[[52,51,50,49]]}},"songs":[%s],"total":%d,"hasmore":%v}}`,
			periodOrLatest(period), strings.Join(items, ","), total, hasmore)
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
	// 保持 Tester 默认口径（不开 frameLoopOff）：a.update 不会从后台 goroutine
	// 直接 bump frame 信号，只需 testMu 等状态落地后由 tester.Frame 驱动重建。
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame() // 触发 ensureToplist(period="")，它会卡在 latestGate 上

	st := app.toplists[5]
	if st == nil {
		t.Fatal("toplist state 未创建")
	}

	// 首次还在加载，先切到期次 2026_51；旧 period="" 请求仍在途。
	aSwitch := app.switchToplistPeriod
	aSwitch(st, 5, "2026_51")
	waitCond(t, tester, func() bool {
		app.testMu.Lock()
		defer app.testMu.Unlock()
		return st.loaded && !st.loading && len(st.songs) == 100
	}, "2026_51 第一页加载")

	close(latestGate)
	time.Sleep(80 * time.Millisecond) // 给迟到的旧请求足够时间尝试回填
	tester.Frame()

	app.testMu.Lock()
	if st.period != "2026_51" || len(st.songs) != 100 || st.songs[0].Mid != "2026_51-m1" {
		app.testMu.Unlock()
		t.Fatalf("迟到的旧期次覆盖了新期次数据：period=%q len=%d first=%+v", st.period, len(st.songs), st.songs[0].Mid)
	}
	if st.scroll == nil || st.scroll.Y() != 0 {
		app.testMu.Unlock()
		t.Fatal("切换期次后滚动位置未复位")
	}
	app.testMu.Unlock()

	// 翻到第 2 页（旧期次 2026_51 的第 2 页故意卡住），随后再切到 2026_50：
	// 2026_51 的第 2 页晚到后不能拼到 2026_50 的列表后面。
	app.loadToplistPage(st, 5, 2)
	waitCond(t, tester, func() bool { app.testMu.Lock(); defer app.testMu.Unlock(); return st.loadingMore }, "旧翻页进入 loadingMore")
	app.switchToplistPeriod(st, 5, "2026_50")
	waitCond(t, tester, func() bool {
		app.testMu.Lock()
		defer app.testMu.Unlock()
		return st.loaded && !st.loading && len(st.songs) == 100 && st.period == "2026_50"
	}, "2026_50 第一页加载")
	close(oldPage2Gate)
	time.Sleep(80 * time.Millisecond)
	tester.Frame()
	app.testMu.Lock()
	if len(st.songs) != 100 || st.page != 1 {
		app.testMu.Unlock()
		t.Fatalf("旧期次翻页污染了新期次列表：len=%d page=%d", len(st.songs), st.page)
	}
	// 当前期次正常触底翻页要带同一 period。
	app.testMu.Unlock()
	app.loadToplistPage(st, 5, 2)
	waitCond(t, tester, func() bool {
		app.testMu.Lock()
		defer app.testMu.Unlock()
		return !st.loadingMore && st.page == 2 && len(st.songs) == 150
	}, "新期次第 2 页追加")

	mu.Lock()
	joined := strings.Join(requests, " | ")
	mu.Unlock()
	if !strings.Contains(joined, "p=2 period=2026_50") {
		t.Fatalf("翻页未带同一 period：%s", joined)
	}
	if st.err != "" {
		t.Fatalf("不应有错误：%s", st.err)
	}
}

func periodOrLatest(p string) string {
	if p == "" {
		return "2026_52"
	}
	return p
}

func waitCond(t *testing.T, tester *ui.Tester, cond func() bool, what string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if tester != nil {
			tester.Frame()
		}
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("超时未等到：%s", what)
}

// TestToplistPeriodSelectorUI 守 UI 契约：
// 可回溯榜单页头出现「选择榜单期次」，切完期次列表与滚动复位；不可回溯榜单
// （上游 period 为空且 history 为空，例如音乐指数榜）不显示选择器，且不产生
// 视图体信号写入。
func TestToplistPeriodSelectorUI(t *testing.T) {
	info := backend.ToplistInfo{
		ID: 78, Title: "国乐榜", Songnum: 50, Period: "2026_52", UpdateType: 0,
		History: backend.ToplistHistory{Year: []int{2026}, SubPeriod: [][]int{{52, 51, 50}}},
	}
	songs := make([]player.Song, 60)
	for i := range songs {
		songs[i] = player.Song{Mid: fmt.Sprintf("w%d", i+1), SongID: int64(i + 1), Title: fmt.Sprintf("week song %d", i+1)}
	}
	p := player.New(npBackend{}, loadEngine{}, &nullPrefs{})
	app := &App{
		PL:     p,
		Conf:   conf.Open(t.TempDir()),
		Router: ui.NewRouter("/toplist/78"),
		Covers: NewCoverCache(),
		toplists: map[int64]*toplistState{78: {
			loaded: true, page: 1, info: info, songs: songs,
		}},
		playlist:      map[int64]*playlistState{},
		lastLyricLine: -2,
	}
	setToplistPeriodOptions(app.toplists[78], info)
	app.initSignals()
	windowMode(app)
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	if _, ok := tester.Find("选择榜单期次"); !ok {
		t.Fatalf("可回溯榜单没有出现期次选择器；文本：%v", tester.Texts())
	}
	if w := tester.OwnedWrites(); len(w) > 0 {
		t.Fatalf("视图体写了信号：%v", w)
	}
	if u := tester.Untracked(); len(u) > 0 {
		t.Fatalf("存在未订阅的信号读取：%v", u)
	}

	// 不可回溯榜单（period 空、history 空）：不出选择器。
	app.toplists[78].info.Period = ""
	app.toplists[78].info.History = backend.ToplistHistory{}
	app.toplists[78].periodVals = []string{""}
	app.invalidate()
	tester.Frame()
	if _, ok := tester.Find("选择榜单期次"); ok {
		t.Fatal("不可回溯榜单不该出现期次选择器")
	}
}

// TestToplistPeriodSelectorClickSwitches 走真实下拉点击链路：打开选择器、
// 点选历史期次标签后必须触发切换并把请求 period 发给后端，且不因整页重建
// 丢掉弹层（沿用 SelectOpen 的持久 open 信号 + drawnMenuOpen 压后）。
func TestToplistPeriodSelectorClickSwitches(t *testing.T) {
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
		songName := "song-" + retP
		_, _ = fmt.Fprintf(w, `{"code":0,"msg":"ok","data":{"info":{"id":78,"title":"国乐榜","songnum":1,"period":%q,"update_type":0,"history":{"year":[2026],"sub_period":[[52,51]]}},"songs":[{"mid":"m-%s","id":1,"type":1,"name":%q}],"total":1,"hasmore":false}}`,
			retP, retP, songName)
	}))
	defer srv.Close()

	app := &App{
		API:           backend.NewClient(srv.URL),
		PL:            player.New(npBackend{}, loadEngine{}, &nullPrefs{}),
		Conf:          conf.Open(t.TempDir()),
		Router:        ui.NewRouter("/toplist/78"),
		Covers:        NewCoverCache(),
		toplists:      map[int64]*toplistState{},
		playlist:      map[int64]*playlistState{},
		lastLyricLine: -2,
	}
	app.initSignals()
	// 不开 frameLoopOff：后台 a.update 只写状态并标 dirty，不直接重建；
	// 等 testMu 下状态落地后再由主 goroutine 调 tester.Frame()。
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	// 等请求彻底落完、主 goroutine 空闲后再驱动 Frame。
	waitCond(t, tester, func() bool {
		app.testMu.Lock()
		defer app.testMu.Unlock()
		st := app.toplists[78]
		return st != nil && st.loaded && len(st.songs) == 1
	}, "首次加载 2026_52")
	tester.Frame()
	if !tester.HasText("song-2026_52") {
		t.Fatalf("首帧未显示 2026_52 歌曲：%v", tester.Texts())
	}

	if err := tester.Click("选择榜单期次"); err != nil {
		t.Fatalf("点不开期次选择器：%v", err)
	}
	tester.Frame()

	// 找下拉里的 2026_51 对应标签（排除当前已选态以外的标签冲突）。
	st := app.toplists[78]
	wantLabel := toplistPeriodLabeler(st.periods)("2026_51")
	if wantLabel == "" {
		t.Fatal("options 里没有 2026_51")
	}
	if err := tester.Click(wantLabel); err != nil {
		t.Fatalf("点不到期次选项 %q：%v", wantLabel, err)
	}
	waitCond(t, tester, func() bool {
		app.testMu.Lock()
		defer app.testMu.Unlock()
		return st.period == "2026_51" && st.loaded && !st.loading && len(st.songs) == 1 && st.songs[0].DisplayName() == "song-2026_51"
	}, "点击选项后切换到 2026_51")
	tester.Frame()
	if !tester.HasText("song-2026_51") {
		t.Fatalf("切换后视图未显示 2026_51 歌曲：%v", tester.Texts())
	}
	if app.selectOpen("topPeriod:78").Peek() {
		t.Fatal("选完期次后下拉没有收起")
	}
	mu.Lock()
	defer mu.Unlock()
	found := false
	for _, p := range periodsSeen {
		if p == "2026_51" {
			found = true
		}
	}
	if !found {
		t.Fatalf("后端请求未收到 period=2026_51：%v", periodsSeen)
	}
}
