package appui

import (
	"fmt"
	"image/color"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

// singerScrollFixture 造一个三块内容都够长的歌手页，用来验证滚动位置。
func singerScrollFixture(t *testing.T) (*App, *ui.Tester, *singerState) {
	t.Helper()
	app, _, tester := menuTestApp(t)
	songs := func(prefix string, n int) []player.Song {
		out := make([]player.Song, n)
		for i := range out {
			out[i] = player.Song{
				Mid:      fmt.Sprintf("%s%d", prefix, i),
				Name:     fmt.Sprintf("%s 歌曲 %02d", prefix, i),
				Title:    fmt.Sprintf("%s 歌曲 %02d", prefix, i),
				Interval: 180,
			}
		}
		return out
	}
	st := &singerState{
		loaded:   true,
		name:     "周杰伦",
		info:     backend.SingerBase{Name: "周杰伦"},
		profile:  backend.SingerProfile{Name: "周杰伦"},
		hot:      songs("hot", 40),
		news:     songs("new", 40),
		hotTotal: 40,
	}
	for i := range 60 {
		// Mid/Pmid 留空：这个用例只关心滚动，不触发专辑封面下载。
		st.albums = append(st.albums, backend.SingerAlbum{Name: fmt.Sprintf("专辑 %02d", i)})
	}
	st.albumN = int64(len(st.albums))
	st.tab = ui.NewSignal(0)
	st.info.Avatar = ""
	app.singers["s1"] = st
	app.Covers.PutRaw(singerPicURL("s1", ""), solidCoverPNG(t, color.RGBA{R: 220, G: 40, B: 40, A: 255}))
	app.Router.Push("/singer/s1?name=周杰伦")
	tester.Frame()
	tester.Advance(2 * time.Second)
	tester.Frame()
	return app, tester, st
}

// TestSingerScrollSurvivesRebuildAndTabSwitch 守住歌手页「滚下去又自己回顶」：
// 根因是歌手页的 ScrollView 没有绑定持久 ScrollState，任何整页重建或标签
// 切换都会新建滚动容器，把偏移丢回 0。三个 Tag 都必须保留滚动位置。
func TestSingerScrollSurvivesRebuildAndTabSwitch(t *testing.T) {
	app, tester, st := singerScrollFixture(t)
	// 窗口口径：帧只滚动，不会每帧重建整棵树；后面的 invalidate 才模拟
	// 后台回填/展开收起引起的重建。
	windowMode(app)
	tester.Frame()

	prev := float32(0)
	for _, tab := range []int{0, 1, 2} {
		st.tabSig().Set(tab)
		tester.Frame()
		tester.Frame()
		if tab > 0 {
			if got := st.scroll.Y(); math.Abs(float64(got-prev)) > 1 {
				t.Fatalf("从上一标签切到 tab=%d 后滚动位置从 %.1f 跳到 %.1f", tab, prev, got)
			}
		}

		tester.Scroll(ui.Point{X: 500, Y: 500}, 0, 500)
		off := st.scroll.Y()
		if off <= 0 {
			t.Fatalf("tab=%d 向下滚动没有生效，偏移 %.1f", tab, off)
		}
		prev = off
		tester.Frame()
		tester.Frame()
		if got := st.scroll.Y(); math.Abs(float64(got-off)) > 1 {
			t.Fatalf("tab=%d 重建后滚动位置从 %.1f 跳到 %.1f", tab, off, got)
		}
		app.invalidate()
		tester.Frame()
		if got := st.scroll.Y(); math.Abs(float64(got-off)) > 1 {
			t.Fatalf("tab=%d 强制重建后滚动位置从 %.1f 跳到 %.1f", tab, off, got)
		}
	}
}

func pinnedHeadDesc() string {
	return strings.Repeat("这是一段足够长的简介，用来验证展开和收起时封面与头像不会被带着上下移动。", 5)
}

func assertHeadPinned(t *testing.T, tester *ui.Tester, titleLabel, coverLabel string) {
	t.Helper()
	title := mustFind(t, tester, titleLabel)
	cover := mustFind(t, tester, coverLabel)
	if math.Abs(float64(cover.Y-title.Y)) > 0.5 {
		t.Errorf("%s 顶 y=%.1f，标题 %q 顶 y=%.1f：封面/头像没有与标题顶部对齐",
			coverLabel, cover.Y, titleLabel, title.Y)
	}
	if cover.X >= title.X {
		t.Errorf("%s x=%.1f 不在标题 %q x=%.1f 左边", coverLabel, cover.X, titleLabel, title.X)
	}

	if err := tester.Click("展开"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	expandedTitle := mustFind(t, tester, titleLabel)
	expandedCover := mustFind(t, tester, coverLabel)
	if math.Abs(float64(expandedCover.Y-cover.Y)) > 0.5 || math.Abs(float64(expandedCover.X-cover.X)) > 0.5 {
		t.Errorf("展开后 %s 从 (%.1f,%.1f) 移到 (%.1f,%.1f)：应固定在标题旁",
			coverLabel, cover.X, cover.Y, expandedCover.X, expandedCover.Y)
	}
	if math.Abs(float64(expandedTitle.Y-title.Y)) > 0.5 {
		t.Errorf("展开后标题从 y=%.1f 移到 y=%.1f", title.Y, expandedTitle.Y)
	}

	if err := tester.Click("收起"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	collapsedCover := mustFind(t, tester, coverLabel)
	if math.Abs(float64(collapsedCover.Y-cover.Y)) > 0.5 || math.Abs(float64(collapsedCover.X-cover.X)) > 0.5 {
		t.Errorf("收起后 %s 从 (%.1f,%.1f) 移到 (%.1f,%.1f)：应固定在标题旁",
			coverLabel, cover.X, cover.Y, collapsedCover.X, collapsedCover.Y)
	}
}

// TestDetailHeadsPinCoverTopAligned 守住专辑/歌单/歌手三个详情页的信息头：
// 封面/头像固定在标题旁顶部对齐，展开或收起简介都不能让它垂直居中漂移。
func TestDetailHeadsPinCoverTopAligned(t *testing.T) {
	desc := pinnedHeadDesc()
	cover := solidCoverPNG(t, color.RGBA{G: 160, B: 220, A: 255})

	t.Run("歌手", func(t *testing.T) {
		app, _, tester := menuTestApp(t)
		seedSinger(app)
		st := app.singers["s1"]
		st.info.Name = "测试歌手"
		st.profile.Name = "测试歌手"
		st.profile.Desc = desc
		st.info.Avatar = ""
		st.profile.Pic = ""
		app.Covers.PutRaw(singerPicURL("s1", ""), cover)
		app.Router.Push("/singer/s1?name=测试歌手")
		tester.Frame()
		tester.Advance(2 * time.Second)
		tester.Frame()
		assertHeadPinned(t, tester, "测试歌手", "歌手头像")
		if _, ok := tester.Find("歌曲封面"); !ok {
			t.Error("歌手页歌曲行不应被全局去掉封面")
		}
	})

	t.Run("专辑", func(t *testing.T) {
		app, _, tester := menuTestApp(t)
		seedAlbum(app)
		st := app.albums["al1"]
		st.info.Name = "测试专辑"
		st.info.Desc = desc
		st.info.Pmid = "al1"
		app.Covers.PutRaw(coverURL("al1", "al1", 300), cover)
		app.Router.Push("/album/al1?name=测试专辑")
		tester.Frame()
		tester.Advance(2 * time.Second)
		tester.Frame()
		assertHeadPinned(t, tester, "测试专辑", "专辑封面")
	})

	t.Run("歌单", func(t *testing.T) {
		app, _, tester := menuTestApp(t)
		songs := []player.Song{menuSongs[0]}
		app.playlist[7] = &playlistState{
			loaded: true,
			info: backend.SonglistSummary{
				ID: 7, Title: "测试歌单", Desc: desc, Songnum: 1,
			},
			songs: songs,
			list:  songListState{songs: songs, loaded: true},
		}
		app.Router.Push("/playlist/7")
		tester.Frame()
		tester.Advance(2 * time.Second)
		tester.Frame()
		assertHeadPinned(t, tester, "测试歌单", "歌单封面")
	})
}

// TestAlbumPageOmitsRepeatedSongCovers 守住专辑页的冗余展示：顶部已经有
// 专辑封面，所属歌曲每行再画同一张封面没有意义；只隐藏这一页的行内封面，
// 其它列表（如歌手页）照旧保留。
func TestAlbumPageOmitsRepeatedSongCovers(t *testing.T) {
	app, _, tester := menuTestApp(t)
	seedAlbum(app)
	st := app.albums["al1"]
	st.info.Name = "专辑标题"
	st.info.Pmid = "al1"
	songs := make([]player.Song, 0, 6)
	for i := range 6 {
		songs = append(songs, player.Song{
			Mid:      fmt.Sprintf("al-song-%d", i),
			Name:     fmt.Sprintf("专辑曲目 %d", i+1),
			Title:    fmt.Sprintf("专辑曲目 %d", i+1),
			Artists:  "周杰伦",
			Album:    "专辑标题",
			AlbumMid: "al1",
			Interval: 200,
		})
	}
	st.songs = songs
	st.total = int64(len(songs))
	st.list.songs = songs
	app.Covers.PutRaw(coverURL("al1", "al1", 300), solidCoverPNG(t, color.RGBA{R: 230, A: 255}))
	app.Router.Push("/album/al1?name=专辑标题")
	tester.Frame()
	tester.Advance(2 * time.Second)
	tester.Frame()

	if _, ok := tester.Find("专辑封面"); !ok {
		t.Fatal("专辑页顶部缺少专辑自己的封面")
	}
	if _, ok := tester.Find("歌曲封面"); ok {
		t.Fatal("专辑页的歌曲行仍在重复画封面")
	}
	mustFind(t, tester, "专辑曲目 1")
}
