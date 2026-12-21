package appui

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/conf"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

// TestCloudSongConversion 锁住网盘条目 → 播放器曲目的映射：取流需要的
// file_id/原始文件名、歌词/封面需要的 key，以及从匹配到的 QQ 曲目继承
// 曲长、歌手与专辑。
func TestCloudSongConversion(t *testing.T) {
	it := backend.CloudItem{
		Key: "k", FileID: "f", FileName: "a b.flac",
		Title: "标题", Artist: "歌手", Album: "专辑",
		HasCover: true, Playable: true,
		Song: &backend.Song{
			Mid: "qm", Interval: 180, Type: 3, ID: json.Number("42"),
			Singer: []backend.SingerRef{{ID: 7, Mid: "sm", Name: "歌手"}},
			Album:  &backend.AlbumRef{Mid: "am", Pmid: "ap", Name: "专辑"},
		},
	}
	s := cloudSong(it)
	if s.Mid != "cloud:k" || s.CloudFileID != "f" || s.CloudKey != "k" || s.CloudName != "a b.flac" {
		t.Fatalf("cloud 字段错误: %+v", s)
	}
	if !s.CloudHasCover || s.Interval != 180 || s.SongID != 42 || s.SongType != 3 {
		t.Fatalf("曲目字段错误: %+v", s)
	}
	if s.Artists != "歌手" || s.Album != "专辑" || s.AlbumMid != "am" || s.AlbumPmid != "ap" {
		t.Fatalf("展示字段错误: %+v", s)
	}
	if len(s.Singers) != 1 || s.Singers[0].Mid != "sm" {
		t.Fatalf("歌手列表错误: %+v", s.Singers)
	}
}

// TestCloudSongFallsBackToFileName 上游没匹配到曲库时，标题回退到文件名，
// 歌手回退为未知，曲长保持 0（由引擎载入后回报）。
func TestCloudSongFallsBackToFileName(t *testing.T) {
	s := cloudSong(backend.CloudItem{Key: "k", FileID: "f", FileName: "untitled.flac"})
	if s.Title != "untitled.flac" || s.Artists != "未知歌手" {
		t.Fatalf("回退字段错误: %+v", s)
	}
}

// TestImportedCoverOverridesStaleHasCover 守住导入封面后的即时生效：
// 库列表刷新前 HasCover 仍是旧值，当前播放曲目也应改用网盘封面接口。
func TestImportedCoverOverridesStaleHasCover(t *testing.T) {
	app := &App{API: backend.NewClient("http://example.test")}
	app.initSignals()
	song := player.Song{CloudFileID: "f", CloudKey: "k"}
	if got := app.songCoverURL(song, 300); got != "" {
		t.Fatalf("导入前封面地址 = %q，期望空（没有专辑封面）", got)
	}
	app.noteCloudCoverImported("k")
	if got, want := app.songCoverURL(song, 300), "http://example.test/cloud/cover/k"; got != want {
		t.Fatalf("导入后封面地址 = %q，期望 %q", got, want)
	}
	it := backend.CloudItem{Key: "k", FileID: "f"}
	if got, want := app.cloudCoverURL(it, 300), "http://example.test/cloud/cover/k"; got != want {
		t.Fatalf("列表封面地址 = %q，期望 %q", got, want)
	}
}

// TestCloudViewRendersSignedOut 网盘页在未登录时只展示提示，不触网。
func TestCloudViewRendersSignedOut(t *testing.T) {
	p := player.New(nil, nilEngine{}, &nullPrefs{})
	app := &App{
		PL:            p,
		Conf:          conf.Open(t.TempDir()),
		Router:        ui.NewRouter("/cloud"),
		Covers:        NewCoverCache(),
		playlist:      map[int64]*playlistState{},
		lastLyricLine: -2,
		cloud:         cloudState{loaded: true},
	}
	app.initSignals()
	tester := ui.NewTester(app.View, testWinW, testWinH)
	mustFind(t, tester, "音乐网盘")
	mustFind(t, tester, "登录 QQ 音乐后才能读取网盘列表。")
}

// TestCloudViewWithItemsDoesNotPanic：网盘页第一次打开时编辑对话框还
// 没有信号（零值 open 为 nil）。回归：屏幕末尾的 cloudEditDialog 直接
// ed.open.Get()，空指针 panic，整个网盘页一进就崩。
func TestCloudViewWithItemsDoesNotPanic(t *testing.T) {
	app := loggedApp(t)
	app.Router = ui.NewRouter("/cloud")
	app.cloud.loaded = true
	app.cloud.statusAt = time.Now()
	app.cloud.items = []backend.CloudItem{{
		Key: "k", FileID: "f", FileName: "a.flac",
		Title: "网盘歌", Artist: "歌手", Playable: true,
	}}
	tester := ui.NewTester(app.View, testWinW, testWinH)
	mustFind(t, tester, "音乐网盘")
	mustFind(t, tester, "网盘歌")
}

// cloudListBackend 在已登录假后端上把 Resolve 接通：起播后不会因为取流失败
// 自动跳过队列，当前曲才能稳稳停在测试选中的那一行。
type cloudListBackend struct{ loggedBackend }

func (cloudListBackend) Resolve(string, string, int64, string, []string, int64) (*player.StreamInfo, error) {
	return &player.StreamInfo{URL: "test://stream", Tier: "flac", TierLabel: "FLAC"}, nil
}

func (cloudListBackend) ResolveCloud(string, string, string, int64) (*player.StreamInfo, error) {
	return &player.StreamInfo{URL: "test://stream", Tier: "weiyun", TierLabel: "微云"}, nil
}

// cloudTestItems 造一列可播网盘条目：定位/回顶与长列表虚拟化都要足够长，
// 每条都有非空 Key/FileID（定位按 songListKey 的 CloudFileID 口径匹配）。
func cloudTestItems(n int) []backend.CloudItem {
	items := make([]backend.CloudItem, n)
	for i := range items {
		items[i] = backend.CloudItem{
			Key:      fmt.Sprintf("key-%d", i+1),
			FileID:   fmt.Sprintf("cf-%d", i+1),
			FileName: fmt.Sprintf("file-%d.flac", i+1),
			Title:    fmt.Sprintf("网盘歌曲 %d", i+1),
			Artist:   "歌手",
			Album:    "专辑",
			Playable: true,
		}
	}
	return items
}

// cloudListApp 起一个已登录、微云已连接、带给定条目的音乐网盘页。
func cloudListApp(t *testing.T, items []backend.CloudItem) (*App, *player.Player, *ui.Tester) {
	t.Helper()
	p := player.New(cloudListBackend{}, loadEngine{}, &nullPrefs{})
	p.RefreshUser()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && !p.LoggedIn() {
		time.Sleep(10 * time.Millisecond)
	}
	if !p.LoggedIn() {
		t.Fatal("假后端登录态未就绪")
	}
	app := &App{
		PL:            p,
		Conf:          conf.Open(t.TempDir()),
		Router:        ui.NewRouter("/cloud"),
		Covers:        NewCoverCache(),
		playlist:      map[int64]*playlistState{},
		lastLyricLine: -2,
	}
	app.initSignals()
	app.cloud.loaded = true
	app.cloud.statusAt = time.Now()
	app.cloud.status.Configured = true
	app.cloud.stats.Total = len(items)
	app.cloud.setItems(items)
	return app, p, ui.NewTester(app.View, testWinW, testWinH)
}

// TestCloudListLocateAndBackToTop 守住音乐网盘页右下角的两个浮钮：
// 用户反馈「音乐网盘里面没有定位正在播放曲目，回归顶部」。
// 病根是网盘列表从没调用 songListActions，浮钮压根没建；列表又是全量行，
// 定位/回顶也没有可缓动的虚拟列表状态。这里钉住两个钮都在、定位把当前曲
// 滚进视口且是缓动而不是瞬跳，回到顶部把偏移拉回 0。
func TestCloudListLocateAndBackToTop(t *testing.T) {
	items := cloudTestItems(40)
	app, p, tester := cloudListApp(t, items)
	p.PlayList(app.cloud.songs, len(items)-1)
	app.invalidate()
	tester.Frame()
	tester.Frame()
	if _, ok := tester.Find("定位到正在播放"); !ok {
		t.Fatalf("网盘列表右下角没有定位钮；当前帧文本：%v", tester.Texts())
	}
	if _, ok := tester.Find("回到顶部"); ok {
		t.Fatal("网盘列表还在顶部时不该显示回到顶部")
	}

	if err := tester.Click("定位到正在播放"); err != nil {
		t.Fatalf("点击定位钮失败：%v", err)
	}
	tester.Advance(40 * time.Millisecond)
	mid := app.cloud.list.list.Offset()
	if mid <= 0 {
		t.Fatal("定位后在 40ms 内没有任何位移")
	}
	tester.Advance(600 * time.Millisecond)

	first, _ := app.cloud.list.list.Visible()
	if first <= 0 {
		t.Fatalf("定位后网盘列表仍在顶部：可见行首 %d", first)
	}
	if end := app.cloud.list.list.Offset(); mid >= end {
		t.Fatalf("定位是瞬跳：40ms 已到 %.0f（终点 %.0f）", mid, end)
	}
	if _, ok := tester.Find("网盘歌曲 40"); !ok {
		t.Fatalf("定位后当前曲没有出现在视口里；当前帧文本：%v", tester.Texts())
	}
	if _, ok := tester.Find("回到顶部"); !ok {
		t.Fatal("网盘列表滚下去后应出现回到顶部")
	}

	if err := tester.Click("回到顶部"); err != nil {
		t.Fatalf("点击回到顶部失败：%v", err)
	}
	tester.Advance(40 * time.Millisecond)
	mid = app.cloud.list.list.Offset()
	if mid <= 0 {
		t.Fatal("回顶是瞬跳：40ms 内已经回到 0")
	}
	tester.Advance(600 * time.Millisecond)
	if first, _ := app.cloud.list.list.Visible(); first != 0 {
		t.Fatalf("回到顶部后网盘列表停在 %d，想看到 0", first)
	}
	if off := app.cloud.list.list.Offset(); off != 0 {
		t.Fatalf("回到顶部后偏移是 %.1f，想回到 0", off)
	}
	if _, ok := tester.Find("网盘歌曲 1"); !ok {
		t.Fatalf("回到顶部后第一行不在视口里；当前帧文本：%v", tester.Texts())
	}
}

// TestCloudListNoLocateWhenCurrentOutside 守住列表在顶部且当前曲不在网盘
// 列表时不出现定位钮（点了也没反应的钮不该占着右下角）。
func TestCloudListNoLocateWhenCurrentOutside(t *testing.T) {
	items := cloudTestItems(40)
	app, p, tester := cloudListApp(t, items)
	p.PlayList([]player.Song{{Mid: "other", Title: "别的歌", Interval: 180}}, 0)
	app.invalidate()
	tester.Frame()

	if _, ok := tester.Find("定位到正在播放"); ok {
		t.Fatal("当前曲不在网盘列表里，不该出现定位到正在播放")
	}
	if _, ok := tester.Find("回到顶部"); ok {
		t.Fatal("网盘列表在顶部时不该出现回到顶部")
	}
}

// TestCloudRowShowsHoverBackground 守住音乐网盘行在鼠标悬停时的底色。
//
// 用户反馈：「音乐网盘……鼠标放在歌曲上没有 Hover」。病根是网盘行只挂了
// hoverFade（颜色过渡），没挂 Hover 的目标底色；歌单/我喜欢的 songRow 对
// 非当前行挂了 SurfaceHover，网盘这一行漏了。这里直接量像素：指针移开与
// 悬停在行上，空白处像素必须真的变色。
func TestCloudRowShowsHoverBackground(t *testing.T) {
	app, _, tester := cloudListApp(t, cloudTestItems(3))
	// 用窗口口径：Tester 默认每帧重建整棵视图，悬停过渡会被下一帧的重建
	// 打断，量不到真实窗口里的悬停底色。
	windowMode(app)
	tester.Frame()
	tester.Frame()
	tester.MoveTo(ui.Point{X: 4, Y: 4})
	tester.Frame()

	row := mustFind(t, tester, "网盘歌曲 1")
	x, y := int(row.X+4), int(row.Y+row.H/2)
	img := tester.Image()
	if img == nil {
		t.Fatal("无法取得渲染结果")
	}
	before := at(img, x, y)

	if err := tester.Hover("网盘歌曲 1"); err != nil {
		t.Fatalf("悬停网盘行失败：%v", err)
	}
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	img = tester.Image()
	if img == nil {
		t.Fatal("无法取得渲染结果")
	}
	after := at(img, x, y)
	if diff := absDiff(int(before.R), int(after.R)) + absDiff(int(before.G), int(after.G)) + absDiff(int(before.B), int(after.B)); diff < 6 {
		t.Fatalf("网盘行悬停前后底色几乎没变（%v → %v，差 %d）——行上没有 Hover 底色", before, after, diff)
	}
}

// TestCloudListVirtualized 守住网盘列表走 ui.List 虚拟化：条目很多时只建
// 视口附近的行，不能又退回 ScrollView + 逐条全量建行。
func TestCloudListVirtualized(t *testing.T) {
	_, _, tester := cloudListApp(t, cloudTestItems(1200))
	tester.Frame()
	if !tester.HasText("网盘歌曲 1") {
		t.Fatalf("长网盘列表打开后看不到第一行；当前文本数 %d", len(tester.Texts()))
	}
	if n := len(tester.Texts()); n > 200 {
		t.Fatalf("长网盘列表打开了 %d 段文本，说明整库行都被建了出来，应只建可见行", n)
	}
}

// TestCloudRowContextMenuAndDoubleClick 守住改虚拟列表后网盘行原有的交互
// 一个都没漏：右键菜单全套条目、双击可播行起播该条目。
func TestCloudRowContextMenuAndDoubleClick(t *testing.T) {
	items := cloudTestItems(3)
	_, p, tester := cloudListApp(t, items)
	tester.Frame()

	if err := tester.RightClick("网盘歌曲 1"); err != nil {
		t.Fatalf("右键网盘行失败：%v", err)
	}
	want := []string{
		"播放", "下一首播放", "加入队列", "-",
		"编辑曲目信息", "重新刮削此条", "导入歌词文件…",
		"恢复自动刮削的歌词", "导入封面图片…",
	}
	if got := tester.Menu(); !slices.Equal(got, want) {
		t.Fatalf("网盘行右键菜单 = %v，期望 %v", got, want)
	}
	tester.CloseMenu()

	row := mustFind(t, tester, "网盘歌曲 2")
	at := ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2}
	tester.ClickCount(at, 1)
	if cur, ok := p.Current(); ok && cur.CloudKey != "" {
		t.Fatalf("单击就起播了网盘曲目：%q", cur.CloudKey)
	}
	tester.ClickCount(at, 1)
	tester.Frame()
	if cur, ok := p.Current(); !ok || cur.CloudKey != items[1].Key {
		t.Fatalf("双击网盘第二行后当前曲 = %q（ok=%v），应为 %q", cur.CloudKey, ok, items[1].Key)
	}
}
