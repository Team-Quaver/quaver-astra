package appui

import (
	"fmt"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/conf"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

// toplistFixtureApp 造一个已加载完成的榜单页：直接预填状态，不经过后台 HTTP，
// 避免 Tester 布局期与 a.update 并发读写 st.songs。
func toplistFixtureApp(t *testing.T, n int) (*App, *ui.Tester) {
	t.Helper()
	songs := make([]player.Song, n)
	for i := range songs {
		songs[i] = player.Song{
			Mid: fmt.Sprintf("m%d", i+1), SongID: int64(i + 1), SongType: 1,
			Title: fmt.Sprintf("song %d", i+1), Artists: "歌手", Interval: 200,
		}
	}
	p := player.New(npBackend{}, loadEngine{}, &nullPrefs{})
	p.PlayList(songs, n-1)

	app := &App{
		PL:     p,
		Conf:   conf.Open(t.TempDir()),
		Router: ui.NewRouter("/toplist/26"),
		Covers: NewCoverCache(),
		toplists: map[int64]*toplistState{26: {
			loaded: true, page: 1,
			info:    backend.SonglistSummary{ID: 26, Title: "热歌榜", Songnum: int64(n), Listennum: 12340000},
			songs:   songs,
			hasMore: false,
		}},
		playlist:      map[int64]*playlistState{},
		lastLyricLine: -2,
	}
	app.initSignals()
	windowMode(app)
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	waitText(t, tester, "song 1")
	return app, tester
}

// TestToplistViewUsesPlaylistStickySkeleton 守榜单详情页的歌单版式：
// 页头→吸顶条的封面/标题连续形变（168→36）跟随滚动且不整页 invalidate；
// 保留榜单标题、歌曲数/播放量与播放全部；不做列表内搜索/排序，吸顶条右侧干净。
// 病根：旧榜单页是手写封面+标题行，直接铺 songList，没有吸顶形变也没有整页版式。
func TestToplistViewUsesPlaylistStickySkeleton(t *testing.T) {
	app, tester := toplistFixtureApp(t, 80)
	st := app.toplists[26]
	if _, ok := tester.Find("吸顶标题栏"); !ok {
		t.Fatalf("榜单页没有吸顶标题栏；文本：%v", tester.Texts())
	}
	if _, ok := tester.Find("列表内搜索排序"); ok {
		t.Fatal("榜单页不该出现列表内搜索/排序控件")
	}
	if _, ok := tester.Find("搜索歌单内歌曲"); ok {
		t.Fatal("榜单页不该出现搜索歌单输入框")
	}
	if !tester.HasText("80 首") || !tester.HasText("播放全部") {
		t.Fatalf("榜单页缺少歌曲数或播放全部；文本：%v", tester.Texts())
	}
	if w := tester.OwnedWrites(); len(w) > 0 {
		t.Fatalf("榜单页视图体写了信号：%v", w)
	}

	coverTop := mustFind(t, tester, "榜单封面")
	if absF32(coverTop.W-stickyCoverSize) > 1 {
		t.Fatalf("页头封面起始宽度应为 168，实际 %.1f", coverTop.W)
	}
	if st.sticky.headBottom <= 0 {
		t.Fatalf("页头底边未量到：%.1f", st.sticky.headBottom)
	}
	span := st.sticky.headBottom - stickyBarHeight
	before := app.invalidateN.Load()
	st.scroll.ScrollTo(0, span*0.5)
	tester.Frame()
	settleSticky(t, tester)
	if st.sticky.p < 0.48 || st.sticky.p > 0.52 {
		t.Fatalf("半程滚动后吸顶进度应为 0.5，实际 %.3f", st.sticky.p)
	}
	if got := app.invalidateN.Load() - before; got > 1 {
		t.Fatalf("滚动形变触发了 %d 次整页 invalidate，期望 ≤1（仅收尾）", got)
	}

	st.scroll.ScrollTo(0, span)
	tester.Frame()
	settleSticky(t, tester)
	coverFull := mustFind(t, tester, "榜单封面")
	if absF32(coverFull.W-stickySmallCover) > 1.5 || absF32(coverFull.H-stickySmallCover) > 1.5 {
		t.Fatalf("吸顶后封面应缩到 36，实际 %.1fx%.1f", coverFull.W, coverFull.H)
	}

	// 右下浮钮：当前曲在最后一首，滚动离开顶部后「回到顶部」应出现且点击回顶，
	// 过程中不靠偏移每帧整页 invalidate。
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	if err := tester.Click("回到顶部"); err != nil {
		t.Fatalf("点不到回到顶部：%v", err)
	}
	tester.Advance(600 * time.Millisecond)
	tester.Frame()
	if st.scroll.Y() > 1 {
		t.Fatalf("点击回到顶部后滚动位置仍在 %.1f", st.scroll.Y())
	}
}
