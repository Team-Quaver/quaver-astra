package appui

import (
	"testing"

	"github.com/Team-Quaver/quaver-astra/internal/backend"

	"github.com/egoist/mygo/ui"
)

// TestSearchSingerTabRendersAndJumps 搜索页「歌手」分类用歌手卡展示头像、
// 名称和歌曲数，点击落到歌手页。
func TestSearchSingerTabRendersAndJumps(t *testing.T) {
	app, tester := testApp(t)
	app.Router = ui.NewRouter("/search?kw=周杰伦")
	app.singers = map[string]*singerState{"s1": {loaded: true, name: "周杰伦"}}
	app.search = searchState{
		kw:        "周杰伦",
		tab:       ui.NewSignal(searchTabSingers),
		loadedTab: searchTabSingers,
		tabs: [searchTabCount]searchTabData{
			searchTabSingers: {
				loaded:  true,
				singers: []backend.SearchSinger{{Mid: "s1", Name: "周杰伦", SongNum: 128}},
			},
		},
	}
	tester.Frame()

	if !tester.HasText("周杰伦") || !tester.HasText("128 首") {
		t.Fatalf("歌手结果未渲染；文本：%v", tester.Texts())
	}
	if err := tester.Click("周杰伦"); err != nil {
		t.Fatalf("点击歌手卡失败：%v", err)
	}
	if got := app.Router.Path(); got != "/singer/s1" {
		t.Errorf("path = %q，期望 /singer/s1", got)
	}
	if got := app.Router.Query("name"); got != "周杰伦" {
		t.Errorf("name = %q，期望 周杰伦", got)
	}
}

// TestSearchTabSwitchReadsUntracked 守搜索页选标签的方式：标签信号由根
// Dynamic 跟踪（app.go 里 a.search.tab），切换会重建整个视图，视图体里只
// Untrack 读一次挑分支；直接 Get 会被 mygo 报成
// 「views.go:1408 reads a signal outside any binding」，而且切换标签后正文
// 不会跟着换。
func TestSearchTabSwitchReadsUntracked(t *testing.T) {
	app, tester := testApp(t)
	app.Router = ui.NewRouter("/search?kw=周杰伦")
	app.search = searchState{
		kw:        "周杰伦",
		tab:       ui.NewSignal(searchTabSongs),
		loadedTab: searchTabSongs,
		tabs: [searchTabCount]searchTabData{
			searchTabSongs: {loaded: true},
			searchTabSingers: {
				loaded:  true,
				singers: []backend.SearchSinger{{Mid: "s1", Name: "周杰伦", SongNum: 128}},
			},
		},
	}
	tester.Frame()
	tester.Frame()
	if tester.HasText("128 首") {
		t.Fatalf("还在歌曲标签就渲染了歌手结果")
	}

	app.search.tabSig().Set(searchTabSingers)
	tester.Frame()
	tester.Frame()
	if !tester.HasText("128 首") {
		t.Fatalf("切到歌手标签后正文未重建；文本：%v", tester.Texts())
	}
	for _, u := range tester.Untracked() {
		t.Fatalf("搜索页在绑定外读信号：%s", u)
	}
}

// TestSearchAlbumTabRendersAndJumps 搜索页「专辑」分类展示专辑名与
// 歌手/发行时间，点击落到专辑页。
func TestSearchAlbumTabRendersAndJumps(t *testing.T) {
	app, tester := testApp(t)
	app.Router = ui.NewRouter("/search?kw=周杰伦")
	app.albums = map[string]*albumState{"a1": {loaded: true, name: "叶惠美"}}
	app.search = searchState{
		kw:        "周杰伦",
		tab:       ui.NewSignal(searchTabAlbums),
		loadedTab: searchTabAlbums,
		tabs: [searchTabCount]searchTabData{
			searchTabAlbums: {
				loaded: true,
				albums: []backend.SearchAlbum{{
					Mid: "a1", Name: "叶惠美", Singer: "周杰伦", TimePublic: "2003-07-31",
				}},
			},
		},
	}
	tester.Frame()

	if !tester.HasText("叶惠美") || !tester.HasText("周杰伦 · 2003-07-31") {
		t.Fatalf("专辑结果未渲染；文本：%v", tester.Texts())
	}
	if err := tester.Click("叶惠美"); err != nil {
		t.Fatalf("点击专辑卡失败：%v", err)
	}
	if got := app.Router.Path(); got != "/album/a1" {
		t.Errorf("path = %q，期望 /album/a1", got)
	}
	if got := app.Router.Query("name"); got != "叶惠美" {
		t.Errorf("name = %q，期望 叶惠美", got)
	}
}
