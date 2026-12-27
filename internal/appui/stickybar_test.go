package appui

import (
	"fmt"
	"testing"

	"github.com/Team-Quaver/quaver-astra/internal/conf"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

// TestStickyHeaderAppearsAndKeepsFirstRowClear 守歌单详情页的吸顶条：
// 页头还在时收起不占位；滚到只剩歌曲列表时展开成 56 高的小封面 + 名称
// 条并贴在滚动区顶部；列表首行在条下方，不被挡住；滚动过程不触发整页
// invalidate（只靠响应式绑定重算这一条）。
func TestStickyHeaderAppearsAndKeepsFirstRowClear(t *testing.T) {
	app, _, tester := playlistOrderFixture(t, 60, 60)
	windowMode(app)
	st := app.playlist[77]
	tester.Frame()

	bar, ok := tester.Find("吸顶标题栏")
	if !ok {
		t.Fatalf("没找到吸顶条；文本：%v", tester.Texts())
	}
	if bar.H > 1 {
		t.Fatalf("页头还在时吸顶条应收起，实际高 %.1f", bar.H)
	}

	before := app.invalidateN.Load()
	// 精确滚到页头底边：此时吸顶条应完全展开，且歌曲第一行仍在条下方。
	st.scroll.ScrollTo(0, st.stickyAt)
	tester.Frame()
	tester.Frame()
	bar, ok = tester.Find("吸顶标题栏")
	if !ok {
		t.Fatalf("滚动后没找到吸顶条；文本：%v", tester.Texts())
	}
	if bar.H < stickyBarHeight-1 {
		t.Fatalf("页头滚出后吸顶条没展开：高 %.1f，期望 %.1f", bar.H, float32(stickyBarHeight))
	}
	if bar.Y > topBarH+1 {
		t.Errorf("吸顶条没有贴在滚动区顶部：y=%.1f（顶栏 %.1f）", bar.Y, topBarH)
	}
	first := mustFind(t, tester, "song 1")
	if first.Y < bar.Y+bar.H-1 {
		t.Errorf("吸顶条挡住列表首行：条底 %.1f，首行顶 %.1f", bar.Y+bar.H, first.Y)
	}
	if got := app.invalidateN.Load(); got != before {
		t.Errorf("滚动吸顶条触发了 %d 次整页重建（不应逐 tick invalidate）", got-before)
	}
}

// TestStickyHeaderOnVirtualAndDetailPages 守六类页面都接上了吸顶条：
// 歌手、歌单、每日 30 首、我喜欢、播放历史、音乐网盘。
func TestStickyHeaderOnVirtualAndDetailPages(t *testing.T) {
	assertSticky := func(t *testing.T, tester *ui.Tester, scroll func()) {
		t.Helper()
		scroll()
		tester.Frame()
		tester.Frame()
		bar, ok := tester.Find("吸顶标题栏")
		if !ok {
			t.Fatalf("页面缺少吸顶条；文本：%v", tester.Texts())
		}
		if bar.H < stickyBarHeight-1 {
			t.Fatalf("滚动后吸顶条没展开：高 %.1f", bar.H)
		}
	}

	// 歌手页
	t.Run("singer", func(t *testing.T) {
		app, tester, _ := singerScrollFixture(t)
		windowMode(app)
		tester.Frame()
		assertSticky(t, tester, func() {
			tester.Scroll(ui.Point{X: 500, Y: 500}, 0, 500)
		})
	})

	// 每日 30 首
	t.Run("daily", func(t *testing.T) {
		songs := listActionSongs(40)
		app := &App{
			PL:            player.New(npBackend{}, loadEngine{}, &nullPrefs{}),
			Conf:          conf.Open(t.TempDir()),
			Router:        ui.NewRouter("/daily"),
			Covers:        NewCoverCache(),
			daily:         songListState{loaded: true, songs: songs},
			playlist:      map[int64]*playlistState{},
			lastLyricLine: -2,
		}
		app.initSignals()
		windowMode(app)
		tester := ui.NewTester(app.View, testWinW, testWinH)
		tester.Frame()
		assertSticky(t, tester, func() {
			tester.Scroll(ui.Point{X: testWinW / 2, Y: testWinH / 2}, 0, 500)
		})
	})

	// 我喜欢
	t.Run("liked", func(t *testing.T) {
		app, _, tester := likedListApp(t, listActionSongs(40))
		windowMode(app)
		tester.Frame()
		assertSticky(t, tester, func() {
			tester.Scroll(ui.Point{X: testWinW / 2, Y: testWinH / 2}, 0, 500)
		})
	})

	// 播放历史（窗口压矮，两条记录也能滚起来）
	t.Run("history", func(t *testing.T) {
		app, p, tester := historyTestApp(t)
		// 多播几首，让内容高度足够滚过整个页头（否则 2 首只够展开一部分）。
		for i := range 10 {
			p.PlayNow(player.Song{
				Mid: fmt.Sprintf("hh%d", i), Title: fmt.Sprintf("历史曲目 %d", i), Artists: "歌手",
				SongID: int64(100 + i), SongType: 1, Interval: 180,
			})
			waitHistory(t, p, 3+i)
		}
		if err := tester.Click("播放历史"); err != nil {
			t.Fatal(err)
		}
		windowMode(app)
		tester.Resize(testWinW, 340)
		tester.Frame()
		assertSticky(t, tester, func() {
			tester.Scroll(ui.Point{X: testWinW / 2, Y: 200}, 0, 200)
		})
	})

	// 音乐网盘
	t.Run("cloud", func(t *testing.T) {
		app, _, tester := cloudListApp(t, cloudTestItems(20))
		windowMode(app)
		tester.Frame()
		assertSticky(t, tester, func() {
			tester.Scroll(ui.Point{X: testWinW / 2, Y: testWinH / 2}, 0, 500)
		})
	})
}
