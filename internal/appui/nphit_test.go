package appui

import (
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

// TestNowPlayingBlocksClicksUnderneath 钉住正在播放页的指针遮挡：页面展开
// 后，落在封套、内边距、歌词留白这些「没有控件的空白处」的点击，不能再
// 穿透到被盖住的路由页。
//
// 用户反馈：正在播放页上双击会播到下面歌单里的歌/打开别的歌单。病根是
// MyGo 的命中测试只回报会响应指针的节点：NP 根节点没有指针处理器，空白处
// 的按压会一路落到下面那一页的行上。这里拿「每日 30 首」的一行做靶子，
// 在 NP 封套覆盖的位置双击，当前曲目必须不变。
func TestNowPlayingBlocksClicksUnderneath(t *testing.T) {
	app, p, tester := npMenuApp(t, "")

	// 下层的靶子：每日 30 首列表里的两行。行首落在 NP 封套下方。
	app.daily = songListState{
		loaded: true,
		source: "每日 30 首",
		songs: []player.Song{
			{Mid: "under1", Title: "下一层的歌", Artists: "甲", Interval: 200},
			{Mid: "under2", Title: "再下一首", Artists: "乙", Interval: 200},
		},
	}
	app.invalidate()
	tester.Frame()
	tester.Advance(450 * time.Millisecond)
	tester.Frame()

	r := mustFind(t, tester, "下一层的歌")
	at := ui.Point{X: r.X + 2, Y: r.Y + r.H/2}
	tester.ClickCount(at, 1)
	app.invalidate()
	tester.Frame()
	tester.ClickCount(at, 1)
	tester.Frame()

	if cur, ok := p.Current(); !ok || cur.Mid != "m1" {
		t.Fatalf("正在播放页空白处的双击穿透到了下一层，当前曲目变成 %q", cur.Mid)
	}
}
