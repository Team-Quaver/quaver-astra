package appui

import (
	"fmt"
	"testing"

	"github.com/Team-Quaver/quaver-astra/internal/conf"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

// TestSongListBarDragSurvivesRebuild 守「每日 30 首 / 我喜欢的滚动条拖起来
// 卡手」：拖动滑块期间封面一张张加载完会 invalidate 重建视图，而滚动条的
// 拖动挂在滚动容器自己的节点上——重建换掉节点，拖动当场结束，于是拖一次
// 断一次。拖动期间必须把重建压后到松手。
func TestSongListBarDragSurvivesRebuild(t *testing.T) {
	songs := make([]player.Song, 0, 60)
	for i := range 60 {
		songs = append(songs, player.Song{
			Mid: fmt.Sprintf("m%d", i), SongID: int64(i), SongType: 1,
			Title: fmt.Sprintf("song %d", i), Interval: 200,
		})
	}
	app := &App{
		PL:            player.New(npBackend{}, loadEngine{}, &nullPrefs{}),
		Conf:          conf.Open(t.TempDir()),
		Router:        ui.NewRouter("/daily"),
		Covers:        NewCoverCache(),
		daily:         songListState{loaded: true, songs: songs},
		singers:       map[string]*singerState{},
		albums:        map[string]*albumState{},
		playlist:      map[int64]*playlistState{},
		lastLyricLine: -2,
	}
	app.initSignals()
	tester := ui.NewTester(app.View, testWinW, testWinH)
	tester.Frame()

	row, ok := tester.Find("song 0")
	if !ok {
		t.Fatalf("列表没建出来；当前文本：%v", tester.Texts())
	}
	// 滚动条挂在外层 ScrollView 右缘，滑块贴着滚动区顶部（页头已把列表
	// 首行推到下方，不能拿首行 y 当滑块位置）。
	_ = row
	r := app.daily.pageRect
	x := r.X + r.W - 3
	y := r.Y + 8
	tester.MoveTo(ui.Point{X: x, Y: y})
	tester.PressButton(ui.Point{X: x, Y: y}, 0, 1)
	if !app.barDrag.Load() {
		t.Fatal("按下滚动条后没有进入拖动态")
	}
	// 拖动途中来一次重建请求（封面加载完、后台回填都会这样）。
	app.invalidate()
	var last float64
	for i := 1; i <= 5; i++ {
		tester.MoveTo(ui.Point{X: x, Y: y + float32(i)*20})
		off := app.daily.list.Offset()
		if off <= last {
			t.Fatalf("第 %d 步拖动没有继续滚动：偏移 %.1f（上一动 %.1f）", i, off, last)
		}
		last = off
	}
	tester.ReleaseButton(ui.Point{X: x, Y: y + 100}, 0)
	if app.barDrag.Load() {
		t.Fatal("松开后仍停在拖动态")
	}
	if last < 100 {
		t.Fatalf("拖动几乎没滚动：%.1f", last)
	}
}
