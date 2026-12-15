package appui

import (
	"strings"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/conf"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

// historyTestApp 造一个已经在本机播过两首歌的 App，停在设置页：
// 顶栏历史入口、历史页列表与清空动作都用这份真实 Player 状态驱动。
func historyTestApp(t *testing.T) (*App, *player.Player, *ui.Tester) {
	t.Helper()
	p := player.New(npBackend{}, loadEngine{}, conf.Open(t.TempDir()))
	p.PlayList([]player.Song{{
		Mid: "h1", Title: "晴天", Artists: "周杰伦", Album: "叶惠美",
		SongID: 1, SongType: 1, Interval: 269,
	}}, 0)
	waitHistory(t, p, 1)
	p.PlayNow(player.Song{
		Mid: "h2", Title: "七里香", Artists: "周杰伦", Album: "七里香",
		SongID: 2, SongType: 1, Interval: 299,
	})
	waitHistory(t, p, 2)

	app := &App{
		PL:            p,
		Conf:          conf.Open(t.TempDir()),
		Router:        ui.NewRouter("/settings"),
		Covers:        NewCoverCache(),
		singers:       map[string]*singerState{},
		albums:        map[string]*albumState{},
		playlist:      map[int64]*playlistState{},
		lastLyricLine: -2,
	}
	app.initSignals()
	return app, p, ui.NewTester(app.View, testWinW, testWinH)
}

func waitHistory(t *testing.T, p *player.Player, want int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if len(p.PlayHistory()) == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("播放历史条数没有到 %d，实际 %d", want, len(p.PlayHistory()))
}

// TestTopBarHistoryMenuItemOpensLocalHistory 顶栏播放历史入口是时钟图标，
// 点开后列出本机播放过的曲目，最近播放的在前。
func TestTopBarHistoryMenuItemOpensLocalHistory(t *testing.T) {
	if body := iconBodies["history"]; !strings.Contains(body, "<circle") || !strings.Contains(body, "M12 7.2") {
		t.Fatalf("播放历史图标不是时钟：%q", body)
	}
	var item *navItem
	for i := range navItems {
		if navItems[i].path == "/history" {
			item = &navItems[i]
			break
		}
	}
	if item == nil || item.icon != "history" || item.label != "播放历史" {
		t.Fatalf("顶栏缺少播放历史入口：%+v", item)
	}

	app, _, tester := historyTestApp(t)
	tester.Frame()
	if err := tester.Click("播放历史"); err != nil {
		t.Fatalf("点不到顶栏播放历史：%v", err)
	}
	tester.Frame()
	if got := app.Router.Path(); got != "/history" {
		t.Fatalf("点击后路由 = %q，期望 /history", got)
	}
	if !tester.HasText("2 首") {
		t.Fatalf("历史页没有显示条数；当前文本：%v", tester.Texts())
	}
	seven := mustFind(t, tester, "七里香")
	sunny := mustFind(t, tester, "晴天")
	if seven.Y >= sunny.Y {
		t.Errorf("播放历史没有按最近播放排序：七里香 Y=%.1f，晴天 Y=%.1f", seven.Y, sunny.Y)
	}
	if !tester.HasText("周杰伦 · 七里香") {
		t.Errorf("历史行缺少歌手/专辑；当前文本：%v", tester.Texts())
	}
}

// TestHistoryClearButtonClearsLocalRecords 清空历史要同时清掉 Player 里的
// 记录与页面列表，不能只把当前帧藏起来。
func TestHistoryClearButtonClearsLocalRecords(t *testing.T) {
	app, p, tester := historyTestApp(t)
	tester.Frame()
	if err := tester.Click("播放历史"); err != nil {
		t.Fatalf("点不到顶栏播放历史：%v", err)
	}
	tester.Frame()
	if err := tester.Click("清空历史"); err != nil {
		t.Fatalf("点不到清空历史：%v", err)
	}
	tester.Frame()
	if got := p.PlayHistory(); len(got) != 0 {
		t.Fatalf("清空后 Player 里还有 %d 条", len(got))
	}
	if !tester.HasText("还没有播放历史") {
		t.Fatalf("清空后历史页没有空状态；当前文本：%v", tester.Texts())
	}
	if app.Router.Path() != "/history" {
		t.Fatalf("清空历史不应离开页面，当前路由 %q", app.Router.Path())
	}
}

// TestHistoryEmptyState 没有本机播放记录时给出明确空状态，不显示加载中。
func TestHistoryEmptyState(t *testing.T) {
	p := player.New(npBackend{}, loadEngine{}, &nullPrefs{})
	app := &App{
		PL:            p,
		Conf:          conf.Open(t.TempDir()),
		Router:        ui.NewRouter("/history"),
		Covers:        NewCoverCache(),
		singers:       map[string]*singerState{},
		albums:        map[string]*albumState{},
		playlist:      map[int64]*playlistState{},
		lastLyricLine: -2,
	}
	app.initSignals()
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	if !tester.HasText("还没有播放历史") || !tester.HasText("在本地播放过的歌曲会出现在这里") {
		t.Fatalf("空历史页缺少引导文案；当前文本：%v", tester.Texts())
	}
}

// TestFormatPlayedAt 时间列按今天/昨天/同年/跨年逐级压缩，窄列才放得下。
func TestFormatPlayedAt(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 30, 0, 0, time.Local)
	cases := []struct {
		name string
		at   time.Time
		want string
	}{
		{"今天", time.Date(2026, 12, 15, 9, 8, 0, 0, time.Local), "今天 09:08"},
		{"昨天", time.Date(2026, 12, 14, 23, 59, 0, 0, time.Local), "昨天 23:59"},
		{"同年", time.Date(2026, 1, 2, 3, 4, 0, 0, time.Local), "01-02 03:04"},
		{"跨年", time.Date(2025, 12, 31, 20, 0, 0, 0, time.Local), "2025-12-31 20:00"},
		{"零值", time.Time{}, ""},
	}
	for _, tc := range cases {
		if got := formatPlayedAt(tc.at, now); got != tc.want {
			t.Errorf("%s: formatPlayedAt = %q, want %q", tc.name, got, tc.want)
		}
	}
}
