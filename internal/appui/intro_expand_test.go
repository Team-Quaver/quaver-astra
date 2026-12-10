package appui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/player"
)

// TestSingerIntroExpandRebuilds 守歌手页简介的「展开 / 收起」：点击后
// 必须自己发起一次重建。歌手页的简介行是按构建时的 st.expand 决定截断
// 行数与按钮文字的，只改字段不 invalidate 的话，窗口口径下要等整页因
// 别的原因重建才看得到变化——用户看到的就是「点了没反应」。
func TestSingerIntroExpandRebuilds(t *testing.T) {
	app, _, tester := menuTestApp(t)
	seedSinger(app)
	app.Router.Push("/singer/s1?name=周杰伦")
	tester.Frame()
	tester.Frame()
	// 窗口口径：不再每帧替应用重建，只有 invalidate 才会重建。
	windowMode(app)
	// 打开面板的过场动画也在 invalidate；等它跑完，之后的重建只可能来自点击。
	tester.Advance(2 * time.Second)
	settled := app.frame.Peek()
	tester.Frame()
	if got := app.frame.Peek(); got != settled {
		t.Fatalf("动画结束后仍每帧重建（frame %d→%d），测不出点击是否触发重建", settled, got)
	}

	if err := tester.Click("展开"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if got := tester.Texts(); !slices.Contains(got, "收起") {
		t.Fatalf("点击「展开」后文字没有变成「收起」：%v", got)
	}

	if err := tester.Click("收起"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if got := tester.Texts(); !slices.Contains(got, "展开") {
		t.Fatalf("点击「收起」后文字没有变回「展开」：%v", got)
	}
}

// TestAlbumIntroExpandRebuilds 同上，守住专辑页的同一处逻辑。
func TestAlbumIntroExpandRebuilds(t *testing.T) {
	app, _, tester := menuTestApp(t)
	seedAlbum(app)
	app.albums["al1"].info.Desc = "周杰伦的第四张录音室专辑。"
	app.Router.Push("/album/al1?name=叶惠美")
	tester.Frame()
	tester.Frame()
	windowMode(app)
	tester.Advance(2 * time.Second)

	if err := tester.Click("展开"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if got := tester.Texts(); !slices.Contains(got, "收起") {
		t.Fatalf("专辑页点击「展开」后文字没有变成「收起」：%v", got)
	}
}

// TestPlaylistIntroExpandRebuilds 同上，守住歌单页的简介展开。
func TestPlaylistIntroExpandRebuilds(t *testing.T) {
	app, _, tester := menuTestApp(t)
	songs := []player.Song{menuSongs[0]}
	app.playlist[7] = &playlistState{
		loaded: true,
		info: backend.SonglistSummary{
			ID: 7, Title: "测试歌单", Desc: "这是歌单简介。", Songnum: 1,
		},
		songs: songs,
		list:  songListState{songs: songs, loaded: true},
	}
	app.Router.Push("/playlist/7")
	tester.Frame()
	tester.Frame()
	windowMode(app)
	tester.Advance(2 * time.Second)

	if err := tester.Click("展开"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if got := tester.Texts(); !slices.Contains(got, "收起") {
		t.Fatalf("歌单页点击「展开」后文字没有变成「收起」：%v", got)
	}
}

// TestRouteQueryReadsUntracked 守路由页读取查询参数的方式：页面正文是在
// MyGo routeView 的 Untrack 里建出来的，直接读 r.Query 会被报成
// 「reads a signal outside any binding」（用户日志里的 app.go:980）。
// 歌手/专辑的 name 与搜索的 kw 都只在建页时用一次，应显式 Untrack。
func TestRouteQueryReadsUntracked(t *testing.T) {
	app, _, tester := menuTestApp(t)
	seedSinger(app)
	seedAlbum(app)

	for _, path := range []string{
		"/singer/s1?name=周杰伦",
		"/album/al1?name=叶惠美",
		"/search?kw=周杰伦",
	} {
		app.Router.Push(path)
		tester.Frame()
		tester.Frame()
		// 只看路由派发这一处：别的页面正文里本来就有的未绑定读取（如
		// 搜索页标签的 tabSig().Get()）不在这次修复范围内。
		for _, u := range tester.Untracked() {
			if strings.Contains(u, "/internal/appui/app.go:") {
				t.Fatalf("打开 %s 后路由仍在绑定外读查询参数：%s", path, u)
			}
		}
	}
}
