package appui

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/conf"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

func TestTierLabelsFiltersByAvailableTiers(t *testing.T) {
	tt := &player.TierTable{Tiers: []player.Tier{
		{ID: "128", Label: "标准音质", Rank: 10},
		{ID: "320", Label: "高品质 HQ", Rank: 20},
		{ID: "flac", Label: "无损 SQ", Rank: 40},
		{ID: "master", Label: "臻品母带", Rank: 60},
	}}

	ids, labels := tierLabels(tt, []string{"128", "flac"})
	if want := []string{"128", "flac"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("ids = %v, want %v", ids, want)
	}
	if want := []string{"标准音质", "无损 SQ"}; !reflect.DeepEqual(labels, want) {
		t.Fatalf("labels = %v, want %v", labels, want)
	}

	// nil 表示详情未就位/请求失败：退回完整档位表。
	ids, _ = tierLabels(tt, nil)
	if want := []string{"128", "320", "flac", "master"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("fallback ids = %v, want %v", ids, want)
	}

	// 详情确认没有已知档位时为空。
	ids, _ = tierLabels(tt, []string{})
	if len(ids) != 0 {
		t.Fatalf("empty ids = %v, want none", ids)
	}

	// 档位表未加载时用内置的常见档位兜底。
	ids, labels = tierLabels(nil, nil)
	if want := []string{"flac", "320", "128"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("nil table ids = %v, want %v", ids, want)
	}
	if want := []string{"FLAC 无损", "320K MP3", "128K MP3"}; !reflect.DeepEqual(labels, want) {
		t.Fatalf("nil table labels = %v, want %v", labels, want)
	}
}

// TestSettingsQualityOptionsFlat 音质设置要有独立标题，所有档位平铺可见，
// 点击直接写入默认音质，而不是收在下拉菜单里。
func TestSettingsQualityOptionsFlat(t *testing.T) {
	app := localCacheApp(t, &localCacheDirStub{})
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	if err := tester.Click("播放"); err != nil {
		t.Fatalf("点不到「播放」标签：%v", err)
	}
	tester.Frame()
	if !tester.HasText("音质") {
		t.Fatalf("播放设置缺少「音质」标题；文本：%v", tester.Texts())
	}
	for _, label := range []string{"FLAC 无损", "320K MP3", "128K MP3"} {
		if !tester.HasText(label) {
			t.Fatalf("音质档位 %q 没有平铺展示；文本：%v", label, tester.Texts())
		}
	}
	if err := tester.Click("128K MP3"); err != nil {
		t.Fatalf("点不到音质档位「128K MP3」：%v", err)
	}
	if got := app.Conf.String("Quality.DefaultQuality", ""); got != "128" {
		t.Fatalf("点击后默认音质 = %q，期望 128", got)
	}
}

// TestPlayingQualityTierPrefersStream 锁住菜单高亮语义：降档后高亮实际播出
// 的档位，而不是用户请求/默认档位。
func TestPlayingQualityTierPrefersStream(t *testing.T) {
	st := &player.StreamInfo{Tier: "flac", Degraded: true}
	if got := playingQualityTier("master", st); got != "flac" {
		t.Fatalf("playingQualityTier = %q, want flac", got)
	}
	if got := playingQualityTier("master", nil); got != "master" {
		t.Fatalf("playingQualityTier without stream = %q, want master", got)
	}
	if got := playingQualityTier("320", &player.StreamInfo{}); got != "320" {
		t.Fatalf("playingQualityTier with empty tier = %q, want 320", got)
	}
}

// TestProfileLogoutResetsQuality 退出登录时通过界面路径重置默认音质与
// 会话级切档：否则下一位登录账号会沿用上一位账号选过的档位。
func TestProfileLogoutResetsQuality(t *testing.T) {
	app, tester, _ := profileApp(t, `{}`)
	app.Conf.Set(player.DefaultQualityKey, "128")
	app.PL.SwitchQuality("128")
	if err := tester.Click("退出登录"); err != nil {
		t.Fatalf("点不到「退出登录」：%v", err)
	}
	for i := 0; i < 300 && app.PL.LoggedIn(); i++ {
		tester.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if app.PL.LoggedIn() {
		t.Fatal("退出登录未完成")
	}
	if got := app.Conf.String(player.DefaultQualityKey, ""); got != "" {
		t.Fatalf("退出登录后默认音质应清空，实得 %q", got)
	}
	if got := app.PL.Quality(); got != "320" {
		t.Fatalf("退出登录后音质应回落到未登录最高档位 320，实得 %q", got)
	}
}

// qualityTestBackend 是登录态与档位表都可控的假后端。
type qualityTestBackend struct {
	logged atomic.Bool
	tiers  player.TierTable
}

func (b *qualityTestBackend) LoginStatus() (bool, error) { return b.logged.Load(), nil }
func (b *qualityTestBackend) UserInfo() (player.UserInfo, error) {
	return player.UserInfo{Name: "Neo"}, nil
}
func (b *qualityTestBackend) LikedPage(int, int) ([]player.Song, int64, bool, error) {
	return nil, 0, false, nil
}
func (b *qualityTestBackend) Playlists() ([]player.PlaylistRef, error) { return nil, nil }
func (b *qualityTestBackend) GuessSongs(int) ([]player.Song, error)    { return nil, nil }
func (b *qualityTestBackend) Tiers() (*player.TierTable, error) {
	t := b.tiers
	return &t, nil
}
func (b *qualityTestBackend) Resolve(string, string, int64, string, []string, int64) (*player.StreamInfo, error) {
	return nil, nil
}
func (b *qualityTestBackend) ReportListenTime(player.ListenReport) (player.ListenReportResult, error) {
	return player.ListenReportResult{OK: true}, nil
}
func (b *qualityTestBackend) FetchLyric(string, bool, bool) (string, string, string, error) {
	return "", "", "", nil
}
func (b *qualityTestBackend) LikeSong(int64, int64, bool) error { return nil }

// TestQuickLoginResetsQuality 登录成功也走同一套重置：默认音质回到新账号
// 权限的最高档位，而不是保留退出前的 128 或旧档位表。
func TestQuickLoginResetsQuality(t *testing.T) {
	be := &qualityTestBackend{}
	be.tiers = player.TierTable{Max: "master", Tiers: []player.Tier{{ID: "master", Rank: 90}}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/login/qq-quick" {
			be.logged.Store(true)
		}
		_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{}}`))
	}))
	t.Cleanup(srv.Close)

	store := conf.Open(t.TempDir())
	store.Set(player.DefaultQualityKey, "128")
	p := player.New(be, nilEngine{}, store)
	app := &App{
		PL:            p,
		API:           backend.NewClient(srv.URL),
		Conf:          store,
		Router:        ui.NewRouter("/settings"),
		Covers:        NewCoverCache(),
		playlist:      map[int64]*playlistState{},
		lastLyricLine: -2,
	}
	app.Router.Push("/login")
	app.initSignals()
	app.login = loginState{
		auto:  true,
		mode:  loginQuick,
		quick: &backend.QQQuickAccount{UIN: 1, Nickname: "Neo"},
	}
	done := app.startQuickLogin(&app.login)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if p.LoggedIn() && p.Quality() == "master" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	// 播放器就位发生在后台协程回填 Router 之前；等整次更新收尾再退出，
	// 避免遗留协程与下一个用例的 Tester 争用 MyGo 的全局响应式状态。
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("快速登录后台协程未收尾")
	}
	if !p.LoggedIn() {
		t.Fatal("快速登录成功后播放器还没切到已登录")
	}
	if got := store.String(player.DefaultQualityKey, ""); got != "" {
		t.Fatalf("登录成功后默认音质应清空并由账号权限决定，实得 %q", got)
	}
	if got := p.Quality(); got != "master" {
		t.Fatalf("登录后音质 = %q，期望账号最高档位 master", got)
	}
}
