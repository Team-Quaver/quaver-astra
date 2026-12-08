package appui

import (
	"testing"

	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestSongListDoubleClickActivatesRow：列表里的歌双击要播这一行，
// 即使两次点击之间视图被重建（列表节点换了）也要认成同一次双击。
//
// 回归：行内容上的 keepPress(OnPress) 会让内层行成为指针目标，
// ui.List 的行节点收不到按压，OnActivate 不再触发，双击播放整体失灵。
func TestSongListDoubleClickActivatesRow(t *testing.T) {
	app := newTestApp(t)
	st := &songListState{songs: []player.Song{
		{Mid: "aa", Title: "双击第一首", Artists: "甲", Interval: 200},
		{Mid: "bb", Title: "双击第二首", Artists: "乙", Interval: 200},
	}}
	plays := 0
	view := func() {
		ui.Box().Style(style.Width(600), style.Height(300)).Children(func() {
			app.songList(st, nil, func(i int) {
				if i != 0 {
					t.Errorf("双击播了第 %d 行，应为第 0 行", i)
				}
				plays++
			})
		})
	}
	tester := ui.NewTester(view, 600, 300)
	tester.Frame()

	r := mustFind(t, tester, "双击第一首")
	at := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}

	// 第一次点击不播；中间夹一次整树重建，模拟后台加载回填。
	tester.ClickCount(at, 1)
	if plays != 0 {
		t.Fatalf("单击就播放了")
	}
	app.invalidate()
	tester.Frame()

	tester.ClickCount(at, 1)
	if plays != 1 {
		t.Fatalf("双击（中间有重建）播了 %d 次，应为 1 次", plays)
	}
}

// TestPlainSongRowDoubleClick：不在 ui.List 里的歌行（歌手页整页滚动）
// 也要自己认双击，因为它没有 List 的 OnActivate 可依赖。
func TestPlainSongRowDoubleClick(t *testing.T) {
	app := newTestApp(t)
	st := &songListState{songs: []player.Song{
		{Mid: "aa", Title: "整页第一首", Artists: "甲", Interval: 200},
		{Mid: "bb", Title: "整页第二首", Artists: "乙", Interval: 200},
	}}
	got := -1
	view := func() {
		ui.Column().Children(func() {
			app.songRow(st, 0, func(i int) { got = i })
			app.songRow(st, 1, func(i int) { got = i })
		})
	}
	tester := ui.NewTester(view, 600, 300)
	tester.Frame()

	r := mustFind(t, tester, "整页第二首")
	at := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	tester.ClickCount(at, 1)
	app.invalidate()
	tester.Frame()
	tester.ClickCount(at, 1)
	if got != 1 {
		t.Fatalf("双击整页第二行后收到行号 %d，应为 1", got)
	}
}
