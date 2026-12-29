package appui

import (
	"testing"

	"github.com/Team-Quaver/quaver-astra/internal/conf"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

// TestVirtualPlaylistHeaders 守四个虚拟歌单页改成正式歌单版式后的头部：
// 左侧封套 + 标题 / meta /「播放全部」，并保留各页原有能力（历史清空、
// 网盘授权状态）。用户反馈这四页原来只有一行标题，像列表而不是歌单。
func TestVirtualPlaylistHeaders(t *testing.T) {
	// 每日 30 首
	app := &App{
		PL:            player.New(npBackend{}, loadEngine{}, &nullPrefs{}),
		Conf:          conf.Open(t.TempDir()),
		Router:        ui.NewRouter("/daily"),
		Covers:        NewCoverCache(),
		daily:         songListState{loaded: true, songs: menuSongs},
		playlist:      map[int64]*playlistState{},
		lastLyricLine: -2,
	}
	app.initSignals()
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()
	mustFind(t, tester, "每日 30 首封面")
	mustFind(t, tester, "播放全部")
	if !tester.HasText("2 首") {
		t.Errorf("每日 30 首头部缺少歌曲数 meta；文本：%v", tester.Texts())
	}

	// 我喜欢：拖拽重排与浮钮照旧存在，头部是正式歌单版式。
	songs := listActionSongs(40)
	likedApp, likedPL, likedTester := likedListApp(t, songs)
	likedPL.PlayList(songs, len(songs)-1)
	likedApp.invalidate()
	likedTester.Frame()
	mustFind(t, likedTester, "我喜欢封面")
	mustFind(t, likedTester, "播放全部")
	if _, ok := likedTester.Find("定位到正在播放"); !ok {
		t.Fatalf("我喜欢页缺少右下浮钮；文本：%v", likedTester.Texts())
	}
	if likedApp.liked.list.reorder == nil {
		t.Fatal("我喜欢页的拖拽重排被歌单头改没了")
	}

	// 播放历史：头部有播放全部与清空历史，行右侧时间仍在。
	_, _, histTester := historyTestApp(t)
	if err := histTester.Click("播放历史"); err != nil {
		t.Fatal(err)
	}
	histTester.Frame()
	mustFind(t, histTester, "播放历史封面")
	mustFind(t, histTester, "播放全部")
	mustFind(t, histTester, "清空历史")
	if !histTester.HasText("今天") && !histTester.HasText("昨天") {
		t.Errorf("播放历史行右侧时间没有保留；文本：%v", histTester.Texts())
	}

	// 音乐网盘：已授权且有内容时显示歌单式头部与播放全部。
	cloudApp, _, cloudTester := cloudListApp(t, cloudTestItems(3))
	cloudTester.Frame()
	mustFind(t, cloudTester, "音乐网盘封面")
	mustFind(t, cloudTester, "播放全部")
	mustFind(t, cloudTester, "微云已连接")
	_ = cloudApp

	// 未授权时保持原样：不显示歌单式头部。
	cloudApp.cloud.status.Configured = false
	cloudTester.Frame()
	if _, ok := cloudTester.Find("音乐网盘封面"); ok {
		t.Fatal("未授权的音乐网盘不该显示歌单式头部")
	}
	if !cloudTester.HasText("音乐网盘") {
		t.Fatalf("未授权态缺少原页面标题；文本：%v", cloudTester.Texts())
	}
}
