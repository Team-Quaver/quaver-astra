package appui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/conf"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

// ===== 列表内搜索 + 排序：纯逻辑 =====

func songViewSongs() []player.Song {
	return []player.Song{
		{Mid: "a", Title: "晴天", Artists: "周杰伦", Album: "叶惠美"},
		{Mid: "b", Title: "Apple", Artists: "bob", Album: "Mix"},
		{Mid: "c", Title: "爱情转移", Artists: "陈奕迅", Album: "认了吧"},
		{Mid: "d", Title: "稻香", Artists: "周杰伦", Album: "魔杰座"},
		{Mid: "e", Title: "Banana", Artists: "Alice", Album: "Fruit"},
		{Mid: "f", Title: "晴天", Artists: "陈奕迅", Album: "Other"},
	}
}

func viewTitles(songs []player.Song, rows []int) []string {
	if rows == nil {
		out := make([]string, len(songs))
		for i, s := range songs {
			out[i] = s.DisplayName()
		}
		return out
	}
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = songs[r].DisplayName()
	}
	return out
}

// TestSongViewDefaultIdentity 守住「默认档 + 空搜索时列表与旧实现完全一致」：
// 映射返回 nil（恒等），不重建切片。
func TestSongViewDefaultIdentity(t *testing.T) {
	songs := songViewSongs()
	if rows := songViewRows(songs, "", songOrderDefault); rows != nil {
		t.Fatalf("默认档 + 空搜索应返回 nil 恒等映射，实际 %v", rows)
	}
	if rows := songViewRows(songs, "   ", songOrderDefault); rows != nil {
		t.Fatalf("纯空白搜索词应视作空，实际 %v", rows)
	}
}

// TestSongViewNameOrderPinyinStable 守住名字排序：按拼音序（爱情转移 →
// 稻香 → 富士山下 → 七里香 → 晴天），英文大小写不敏感，同名保持原顺序。
func TestSongViewNameOrderPinyinStable(t *testing.T) {
	songs := songViewSongs()
	rows := songViewRows(songs, "", songOrderName)
	got := viewTitles(songs, rows)
	want := []string{"Apple", "Banana", "爱情转移", "稻香", "晴天", "晴天"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("名字排序 = %v，期望 %v", got, want)
	}
	// 同名两首「晴天」：原始下标 0 在前、5 在后（稳定）。
	idx := map[string]int{}
	for i, r := range rows {
		idx[fmt.Sprintf("%s#%d", songs[r].Title, i)] = r
	}
	if rows[4] != 0 || rows[5] != 5 {
		t.Fatalf("同名歌曲顺序不稳定：rows=%v（期望 ...0,5）", rows)
	}
}

// TestSongViewArtistOrder 守住歌手排序：按拼音序（Alice → bob → 陈奕迅 →
// 周杰伦），同歌手保持页面原顺序（周杰伦的两首 晴天 在 稻香 前）。
func TestSongViewArtistOrder(t *testing.T) {
	songs := songViewSongs()
	rows := songViewRows(songs, "", songOrderArtist)
	got := viewTitles(songs, rows)
	want := []string{"Banana", "Apple", "爱情转移", "晴天", "晴天", "稻香"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("歌手排序 = %v，期望 %v", got, want)
	}
	// 周杰伦：原始 0（晴天）在 3（稻香）前。
	if rows[4] != 0 || rows[5] != 3 {
		t.Fatalf("同歌手顺序不稳定：rows=%v", rows)
	}
}

// TestSongViewSearchMatchesNameArtistAlbum 守住搜索：歌名 / 歌手 / 专辑
// 任一字段包含关键词即命中，忽略大小写与首尾空格。
func TestSongViewSearchMatchesNameArtistAlbum(t *testing.T) {
	songs := songViewSongs()
	cases := []struct {
		q    string
		want []string
	}{
		{"晴天", []string{"晴天", "晴天"}},    // 歌名
		{"周杰伦", []string{"晴天", "稻香"}},   // 歌手
		{"魔杰座", []string{"稻香"}},         // 专辑
		{"  APPLE ", []string{"Apple"}}, // 大小写 + 空格
		{"fruit", []string{"Banana"}},   // 专辑小写命中
		{"不存在", []string{}},             // 无命中
	}
	for _, tc := range cases {
		rows := songViewRows(songs, tc.q, songOrderDefault)
		got := viewTitles(songs, rows)
		if fmt.Sprint(got) != fmt.Sprint(tc.want) {
			t.Errorf("搜索 %q = %v，期望 %v", tc.q, got, tc.want)
		}
	}
}

// TestSongViewSearchAndSortCombined 守住搜索与排序可叠加：过滤后仍按
// 所选档位排。
func TestSongViewSearchAndSortCombined(t *testing.T) {
	songs := songViewSongs()
	rows := songViewRows(songs, "周杰伦", songOrderName)
	got := viewTitles(songs, rows)
	want := []string{"稻香", "晴天"} // 稻香(d) 在 晴天(a) 前
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("搜索+名字排序 = %v，期望 %v", got, want)
	}
}

// TestSongViewRowMapping 守住「显示行 → 原始下标」映射：过滤+排序后每行
// 都能映射回正确的原始歌（删除/定位靠它）。
func TestSongViewRowMapping(t *testing.T) {
	songs := songViewSongs()
	rows := songViewRows(songs, "周杰伦", songOrderName)
	if len(rows) != 2 || rows[0] != 3 || rows[1] != 0 {
		t.Fatalf("映射 = %v，期望 [3 0]", rows)
	}
	// applySongView 产出平行数组与 rowRight。
	st := songListState{
		songs:    songs,
		rowRight: []string{"r0", "r1", "r2", "r3", "r4", "r5"},
		view:     songViewFilter{query: ui.NewSignal("周杰伦"), order: ui.NewSignal(int(songOrderName))},
	}
	applySongView(&st)
	if len(st.viewSongs) != 2 || st.viewSongs[0].Mid != "d" || st.viewSongs[1].Mid != "a" {
		t.Fatalf("viewSongs = %v", st.viewSongs)
	}
	if st.originalIndex(0) != 3 || st.originalIndex(1) != 0 {
		t.Fatalf("originalIndex = %d,%d", st.originalIndex(0), st.originalIndex(1))
	}
	if st.rowRightAt(0) != "r3" || st.rowRightAt(1) != "r0" {
		t.Fatalf("rowRight 没跟着映射重排：%q,%q", st.rowRightAt(0), st.rowRightAt(1))
	}
	// 回到默认档 + 空搜索：显示态清空，回落原始列表。
	st.view.query.Set("")
	st.view.order.Set(int(songOrderDefault))
	applySongView(&st)
	if st.viewRows != nil || st.viewSongs != nil || st.viewRight != nil {
		t.Fatal("默认档应清空显示态（恒等回落）")
	}
	if st.displaySongs()[0].Mid != "a" {
		t.Fatal("默认档 displaySongs 应回落原始切片")
	}
}

// ===== 五个页面的控件/排序/过滤/操作 =====

// dockRect 取控件行的矩形（Label 唯一）。
func dockRect(t *testing.T, tester *ui.Tester) ui.Rect {
	t.Helper()
	r, ok := tester.Find("列表内搜索排序")
	if !ok {
		t.Fatalf("找不到列表内搜索排序控件；文本：%v", tester.Texts())
	}
	return r
}

// assertDockFollowsCover 守住「控件与封面走同一条形变进度」：
//
//   - p=0：控件在列表右上角，页头底边之下、第一行之上，右缘 = 列表内容右缘；
//   - p≈0.5：控件位置介于起终点之间，与封面进度一致（p 同一个值驱动）；
//   - p=1：控件收进吸顶条内右侧，右缘让出滚动条滑位，垂直居中于 56 条。
//
// 用户反馈：「搜索/排序要放在吸顶上面，动画跟着封面走」。病根是封面/标题
// 画在固定覆盖层里由 p 驱动，如果控件另起定时器或另算进度，就会和封面
// 脱节；这里钉住两者共用 stickyLive(m) 的同一个 p。
func assertDockFollowsCover(t *testing.T, tester *ui.Tester, m *stickyMorph, scroll *ui.ScrollState, coverLabel string, firstRow string) {
	t.Helper()
	tester.Frame()
	tester.Frame()
	if m.headBottom <= 0 {
		t.Fatal("页头底边没有量到")
	}
	span := m.headBottom - stickyBarHeight
	if span <= 0 {
		t.Fatalf("页头底边 %.1f 不足一个吸顶条高", m.headBottom)
	}
	// p=0：控件在页头底边之下、第一行之上，右对齐列表内容。
	dock := dockRect(t, tester)
	if dock.Y < m.headBottom || dock.Y+dock.H > mustFind(t, tester, firstRow).Y+0.5 {
		t.Fatalf("p=0 控件不在页头下/首行上：dock=%+v headBottom=%.1f row=%+v", dock, m.headBottom, mustFind(t, tester, firstRow))
	}
	if absF32(dock.W-songDockW) > 1.5 || songDockW != 374 {
		t.Fatalf("控件宽 %.1f（songDockW=%d），期望 374", dock.W, songDockW)
	}
	wantRight := float32(testWinW) - stickyBarPadX
	if absF32(dock.X+dock.W-wantRight) > 1.5 {
		t.Fatalf("p=0 控件右缘 %.1f，期望 %.1f（列表内容右缘）", dock.X+dock.W, wantRight)
	}
	if m.p != 0 {
		t.Fatalf("顶部应收起 p=0，实际 %.3f", m.p)
	}
	coverTop := mustFind(t, tester, coverLabel)
	if absF32(coverTop.W-stickyCoverSize) > 1 {
		t.Fatalf("顶部封面应为 168，实际 %.1f", coverTop.W)
	}

	// p≈0.5：控件与封面同一条进度。
	scroll.ScrollTo(0, span*0.5)
	tester.Frame()
	settleSticky(t, tester)
	if absF32(m.p-0.5) > 0.03 {
		t.Fatalf("半程落定 p=%.3f，期望 0.5", m.p)
	}
	dockMid := dockRect(t, tester)
	coverMid := mustFind(t, tester, coverLabel)
	wantMidW := float32(stickyCoverSize) + (stickySmallCover-stickyCoverSize)*m.p
	if absF32(coverMid.W-wantMidW) > 2.5 {
		t.Fatalf("半程封面宽 %.1f，期望 %.1f（与 p=%.3f 一致）", coverMid.W, wantMidW, m.p)
	}
	// 控件 X/Y 也应是起终点的同一个 p 插值。
	startX := float32(testWinW) - stickyBarPadX - songDockW
	endX := startX - songDockBarInset
	wantX := startX + (endX-startX)*m.p
	if absF32(dockMid.X-wantX) > 2 {
		t.Fatalf("半程控件 x=%.1f，期望 %.1f（按 p=%.3f 插值）", dockMid.X, wantX, m.p)
	}
	if dockMid.Y >= dock.Y {
		t.Fatalf("半程控件 y=%.1f 没有向上移动（p=0 时 %.1f）", dockMid.Y, dock.Y)
	}

	// p=1：控件在吸顶条内右侧，垂直居中于 56 条，右缘让出滚动条滑位。
	scroll.ScrollTo(0, span)
	tester.Frame()
	settleSticky(t, tester)
	if absF32(m.p-1) > 0.01 {
		t.Fatalf("完全吸顶 p=%.3f，期望 1", m.p)
	}
	dockFull := dockRect(t, tester)
	wantFullRight := float32(testWinW) - stickyBarPadX - songDockBarInset
	if absF32(dockFull.X+dockFull.W-wantFullRight) > 1.5 {
		t.Fatalf("p=1 控件右缘 %.1f，期望 %.1f（让出滚动条滑位）", dockFull.X+dockFull.W, wantFullRight)
	}
	bar, ok := tester.Find("吸顶标题栏")
	if !ok {
		t.Fatal("找不到吸顶条")
	}
	if absF32((dockFull.Y+dockFull.H/2)-(bar.Y+bar.H/2)) > 1.5 || dockFull.Y < bar.Y || dockFull.Y+dockFull.H > bar.Y+bar.H {
		t.Fatalf("p=1 控件没有垂直居中于吸顶条：dock=%+v bar=%+v", dockFull, bar)
	}
	coverFull := mustFind(t, tester, coverLabel)
	if absF32(coverFull.W-stickySmallCover) > 1.5 {
		t.Fatalf("完全吸顶封面应为 36，实际 %.1f", coverFull.W)
	}
}

// TestPlaylistDockFollowsCover 歌单详情（自建与非自建）的控件形变位置。
func TestPlaylistDockFollowsCover(t *testing.T) {
	app, _, tester := playlistOrderFixture(t, 60, 60)
	windowMode(app)
	assertDockFollowsCover(t, tester, &app.playlist[77].sticky, app.playlist[77].scroll, "歌单封面", "song 1")
}

// TestLikedDockFollowsCover 「我喜欢」的控件形变位置。
func TestLikedDockFollowsCover(t *testing.T) {
	app, _, tester := likedListApp(t, listActionSongs(40))
	windowMode(app)
	assertDockFollowsCover(t, tester, &app.liked.sticky, app.liked.pageScroll, "我喜欢封面", "song 1")
}

// TestDailyDockFollowsCover 「每日 30 首」的控件形变位置。
func TestDailyDockFollowsCover(t *testing.T) {
	app := &App{
		PL:            player.New(npBackend{}, loadEngine{}, &nullPrefs{}),
		Conf:          conf.Open(t.TempDir()),
		Router:        ui.NewRouter("/daily"),
		Covers:        NewCoverCache(),
		daily:         songListState{loaded: true, songs: listActionSongs(40)},
		playlist:      map[int64]*playlistState{},
		lastLyricLine: -2,
	}
	app.initSignals()
	tester := ui.NewTester(app.View, testWinW, testWinH)
	windowMode(app)
	assertDockFollowsCover(t, tester, &app.daily.sticky, app.daily.pageScroll, "每日 30 首封面", "song 1")
}

// TestHistoryDockFollowsCover 「播放历史」的控件形变位置。
func TestHistoryDockFollowsCover(t *testing.T) {
	app, p, tester := historyTestApp(t)
	for i := range 20 {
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
	tester.Advance(400 * time.Millisecond)
	assertDockFollowsCover(t, tester, &app.history.sticky, app.history.pageScroll, "播放历史封面", "历史曲目 19")
}

// TestCloudDockFollowsCover 「音乐网盘」正式版式的控件形变位置。
func TestCloudDockFollowsCover(t *testing.T) {
	app, _, tester := cloudListApp(t, cloudTestItems(20))
	windowMode(app)
	assertDockFollowsCover(t, tester, &app.cloud.list.sticky, app.cloud.scroll, "音乐网盘封面", "网盘歌曲 1")
}

// TestCloudNonFormalNoDock 未授权/空态的非正式版式不出控件。
func TestCloudNonFormalNoDock(t *testing.T) {
	app, _, tester := cloudListApp(t, cloudTestItems(3))
	app.cloud.status.Configured = false
	tester.Frame()
	if _, ok := tester.Find("列表内搜索排序"); ok {
		t.Fatal("未授权的音乐网盘不该出现列表内搜索/排序控件")
	}
}

// TestDockScrollAndMorphDoesNotRebuild 守住滚动与形变期间整页重建次数为 0，
// 落定后帧链停掉。
func TestDockScrollAndMorphDoesNotRebuild(t *testing.T) {
	app, _, tester := playlistOrderFixture(t, 60, 60)
	windowMode(app)
	tester.Frame()
	st := app.playlist[77]
	m := &st.sticky
	span := m.headBottom - stickyBarHeight
	before := app.invalidateN.Load()
	for _, y := range []float32{0, span * 0.25, span * 0.5, span * 0.75, span} {
		st.scroll.ScrollTo(0, y)
		tester.Frame()
		tester.Advance(40 * time.Millisecond)
	}
	settleSticky(t, tester)
	if got := app.invalidateN.Load(); got != before {
		t.Errorf("滚动与形变过程触发了 %d 次整页重建（应为 0）", got-before)
	}
	if m.p != m.target {
		t.Errorf("落定后进度没到目标：p=%.4f target=%.4f", m.p, m.target)
	}
	if app.paintTicking {
		t.Error("落定后绘制期帧链仍在空转")
	}
}

// TestDockInteractiveAtAllPositions 守住命中区与输入在 p=0 / p≈0.5 / p=1
// 三个位置都跟着控件走：排序按钮能点、搜索框能打字。
func TestDockInteractiveAtAllPositions(t *testing.T) {
	app, _, tester := playlistOrderFixture(t, 60, 60)
	windowMode(app)
	tester.Frame()
	tester.Frame()
	st := app.playlist[77]
	m := &st.sticky
	span := m.headBottom - stickyBarHeight

	check := func(t *testing.T, p float32) {
		t.Helper()
		if absF32(m.p-p) > 0.03 {
			t.Fatalf("当前 p=%.3f，期望 %.2f", m.p, p)
		}
		if err := tester.Click("排序：名字"); err != nil {
			t.Fatalf("p=%.2f 点不到排序：名字：%v", p, err)
		}
		if got := st.list.view.orderSig().Get(); got != int(songOrderName) {
			t.Fatalf("p=%.2f 点排序：名字后档位 = %d", p, got)
		}
		if err := tester.Click("排序：默认"); err != nil {
			t.Fatalf("p=%.2f 点不到排序：默认：%v", p, err)
		}
		if err := tester.Focus("搜索歌单内歌曲"); err != nil {
			t.Fatalf("p=%.2f 搜索框拿不到焦点：%v", p, err)
		}
		tester.Type("song 1")
		if got := st.list.view.querySig().Get(); got != "song 1" {
			t.Fatalf("p=%.2f 搜索框输入没进去：%q", p, got)
		}
		st.list.view.querySig().Set("")
		tester.Frame()
	}

	check(t, 0)
	st.scroll.ScrollTo(0, span*0.5)
	tester.Frame()
	settleSticky(t, tester)
	check(t, 0.5)
	st.scroll.ScrollTo(0, span)
	tester.Frame()
	settleSticky(t, tester)
	check(t, 1)
}

// TestDockScrollWheelStillScrolls 守住鼠标停在控件上滚轮仍能滚页面。
func TestDockScrollWheelStillScrolls(t *testing.T) {
	app, _, tester := playlistOrderFixture(t, 60, 60)
	windowMode(app)
	tester.Frame()
	st := app.playlist[77]
	before := st.scroll.Y()
	dock := dockRect(t, tester)
	tester.Scroll(ui.Point{X: dock.X + dock.W/2, Y: dock.Y + dock.H/2}, 0, 120)
	tester.Frame()
	if st.scroll.Y() <= before+1 {
		t.Fatalf("在控件上滚滚轮没有滚动页面：%.1f -> %.1f", before, st.scroll.Y())
	}
}

// TestDockTypingKeepsInputNode 守住打字期间输入框节点与焦点不丢（中文输入法
// 组字不能被打断）：打字只重建列表子树，不重建吸顶覆盖层里的控件。
func TestDockTypingKeepsInputNode(t *testing.T) {
	app, _, tester := playlistOrderFixture(t, 60, 60)
	windowMode(app)
	tester.Frame()
	st := app.playlist[77]
	if err := tester.Focus("搜索歌单内歌曲"); err != nil {
		t.Fatal(err)
	}
	if !tester.Focused("搜索歌单内歌曲") {
		t.Fatal("搜索框拿不到焦点")
	}
	before := app.invalidateN.Load()
	tester.Compose("晴", 1)
	tester.Type("晴")
	tester.Frame()
	if got := app.invalidateN.Load(); got != before {
		t.Fatalf("打字触发了 %d 次整页重建（应只重建列表子树）", got-before)
	}
	if !tester.Focused("搜索歌单内歌曲") {
		t.Fatal("输入过程中焦点丢了（输入框节点被换掉）")
	}
	active, _ := tester.TextInputActive()
	if !active {
		t.Fatal("输入过程中窗口不再处于文本输入态")
	}
	// 继续打字，第二次输入仍进同一个输入框。
	tester.Type("天")
	if got := app.invalidateN.Load(); got != before {
		t.Fatalf("继续打字触发了 %d 次整页重建", got-before)
	}
	if got := st.list.view.querySig().Get(); got != "晴天" {
		t.Fatalf("连续输入后查询词 = %q，期望 晴天", got)
	}
	if !tester.Focused("搜索歌单内歌曲") {
		t.Fatal("连续输入后焦点丢了")
	}
}

// TestLikedFilterAndSort 守住「我喜欢」页的过滤、三档排序与回到默认恢复原顺序。
func TestLikedFilterAndSort(t *testing.T) {
	songs := []player.Song{
		{Mid: "m1", Title: "晴天", Artists: "周杰伦", Album: "叶惠美"},
		{Mid: "m2", Title: "Apple", Artists: "bob", Album: "Mix"},
		{Mid: "m3", Title: "爱情转移", Artists: "陈奕迅", Album: "认了吧"},
		{Mid: "m4", Title: "稻香", Artists: "周杰伦", Album: "魔杰座"},
	}
	app, _, tester := likedListApp(t, songs)
	windowMode(app)
	tester.Frame()
	st := &app.liked

	if err := tester.Focus("搜索歌单内歌曲"); err != nil {
		t.Fatal(err)
	}
	tester.Type("周杰伦")
	tester.Frame()
	if len(st.viewSongs) != 2 {
		t.Fatalf("搜索周杰伦应剩 2 行，实际 %d", len(st.viewSongs))
	}
	if _, ok := tester.Find("Apple"); ok {
		t.Fatal("过滤后不该还显示 Apple")
	}

	st.view.querySig().Set("")
	tester.Frame()
	if err := tester.Click("排序：名字"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	got := viewTitles(st.songs, st.viewRows)
	want := []string{"Apple", "爱情转移", "稻香", "晴天"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("名字排序 = %v，期望 %v", got, want)
	}
	if err := tester.Click("排序：歌手"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	got = viewTitles(st.songs, st.viewRows)
	want = []string{"Apple", "爱情转移", "晴天", "稻香"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("歌手排序 = %v，期望 %v", got, want)
	}
	if err := tester.Click("排序：默认"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if st.viewRows != nil {
		t.Fatalf("回到默认档后应恢复恒等映射，实际 %v", st.viewRows)
	}
	if got := viewTitles(st.displaySongs(), nil); fmt.Sprint(got) != fmt.Sprint([]string{"晴天", "Apple", "爱情转移", "稻香"}) {
		t.Fatalf("回到默认后顺序 = %v", got)
	}
}

// TestLikedReorderDisabledWhileFiltered 守住「非默认排序或搜索有内容时
// 关闭拖拽重排，回到默认且搜索清空后恢复」。
func TestLikedReorderDisabledWhileFiltered(t *testing.T) {
	app, _, tester := likedListApp(t, listActionSongs(12))
	windowMode(app)
	tester.Frame()
	st := &app.liked
	if st.list.reorder == nil {
		t.Fatal("默认态应开启拖拽重排")
	}
	if err := tester.Click("排序：名字"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if st.list.reorder != nil {
		t.Fatal("非默认排序下应关闭拖拽重排")
	}
	if err := tester.Click("排序：默认"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if st.list.reorder == nil {
		t.Fatal("回到默认排序后应恢复拖拽重排")
	}
	if err := tester.Focus("搜索歌单内歌曲"); err != nil {
		t.Fatal(err)
	}
	tester.Type("song")
	tester.Frame()
	if st.list.reorder != nil {
		t.Fatal("搜索有内容时应关闭拖拽重排")
	}
	st.view.querySig().Set("")
	tester.Frame()
	if st.list.reorder == nil {
		t.Fatal("清空搜索后应恢复拖拽重排")
	}
}

// TestPlaylistReorderDisabledWhileFiltered 守住自建歌单的拖拽重排同样在
// 过滤/排序时关闭、恢复后重开。
func TestPlaylistReorderDisabledWhileFiltered(t *testing.T) {
	app, _, tester := playlistOrderFixture(t, 10, 100)
	windowMode(app)
	tester.Frame()
	st := app.playlist[77]
	if st.list.list.reorder == nil {
		t.Fatal("自建歌单默认态应开启拖拽重排")
	}
	st.list.view.orderSig().Set(int(songOrderName))
	tester.Frame()
	if st.list.list.reorder != nil {
		t.Fatal("非默认排序下应关闭拖拽重排")
	}
	st.list.view.orderSig().Set(int(songOrderDefault))
	tester.Frame()
	if st.list.list.reorder == nil {
		t.Fatal("恢复默认排序后应重新开启拖拽重排")
	}
}

// TestPlaylistPlayAllUsesDisplayList 守住「播放全部」作用在显示列表上：
// 排序后从显示列表第 0 首起播，队列顺序与显示顺序一致。
func TestPlaylistPlayAllUsesDisplayList(t *testing.T) {
	app, _, tester := playlistOrderFixture(t, 6, 100)
	windowMode(app)
	tester.Frame()
	st := app.playlist[77]
	st.list.view.orderSig().Set(int(songOrderName))
	tester.Frame()
	if err := tester.Click("播放全部"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := app.PL.Current(); ok {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	cur, ok := app.PL.Current()
	if !ok {
		t.Fatal("播放全部没有起播")
	}
	// 显示列表第 0 首是「song 1」按名字排序仍排第一（song 1 < song 2 ...）。
	if cur.DisplayName() != "song 1" {
		t.Fatalf("起播曲目 = %q，期望显示列表第 0 首 song 1", cur.DisplayName())
	}
	if q := app.PL.Queue(); len(q) != 6 {
		t.Fatalf("队列长度 = %d，期望 6（显示列表全部）", len(q))
	}
}

// TestPlaylistDoubleClickPlaysDisplayedSong 守住双击播放作用在显示列表上：
// 过滤/排序后双击某行，播的是那首歌而不是原始下标同位置的那首。
func TestPlaylistDoubleClickPlaysDisplayedSong(t *testing.T) {
	app, _, tester := playlistOrderFixture(t, 6, 100)
	windowMode(app)
	tester.Frame()
	st := app.playlist[77]
	// 按名字倒序无法选，选歌手档：fixture 里歌没有歌手，用搜索来换行序。
	// 搜「song 5」只剩一行，双击它必须播 song 5。
	if err := tester.Focus("搜索歌单内歌曲"); err != nil {
		t.Fatal(err)
	}
	tester.Type("song 5")
	tester.Frame()
	if len(st.list.viewSongs) != 1 || st.list.viewSongs[0].DisplayName() != "song 5" {
		t.Fatalf("过滤后应只剩 song 5，实际 %v", viewTitles(st.songs, st.list.viewRows))
	}
	for range 2 {
		if err := tester.Click("song 5"); err != nil {
			t.Fatalf("点不到过滤后的行：%v", err)
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := app.PL.Current(); ok {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	cur, ok := app.PL.Current()
	if !ok || cur.DisplayName() != "song 5" {
		t.Fatalf("双击过滤后的行播了 %q（ok=%v），期望 song 5", cur.DisplayName(), ok)
	}
}

// TestPlaylistDeleteMapsToOriginalIndex 守住「从歌单删除」在过滤/排序后
// 映射回原始下标，删的是显示行对应的那首歌。
func TestPlaylistDeleteMapsToOriginalIndex(t *testing.T) {
	app, _, tester := playlistOrderFixture(t, 6, 100)
	windowMode(app)
	tester.Frame()
	st := app.playlist[77]
	// 搜索「song 3」只剩 song 3；右键它点「从歌单删除」，删掉的必须是 song 3。
	if err := tester.Focus("搜索歌单内歌曲"); err != nil {
		t.Fatal(err)
	}
	tester.Type("song 3")
	tester.Frame()
	if len(st.list.viewSongs) != 1 || st.list.viewSongs[0].DisplayName() != "song 3" {
		t.Fatalf("过滤后应只剩 song 3，实际 %v", viewTitles(st.songs, st.list.viewRows))
	}
	if err := tester.RightClick("song 3"); err != nil {
		t.Fatalf("右键过滤后的行失败：%v", err)
	}
	if err := tester.ChooseMenuItem("从歌单删除"); err != nil {
		t.Fatalf("点不到从歌单删除：%v", err)
	}
	tester.Frame()
	found := false
	for _, s := range st.songs {
		if s.Title == "song 3" {
			found = true
		}
	}
	if found {
		t.Fatalf("删错了歌：song 3 还在；剩余 %v", viewTitles(st.songs, nil))
	}
	if len(st.songs) != 5 {
		t.Fatalf("删除后应剩 5 首，实际 %d", len(st.songs))
	}
}

// TestHistoryRowRightFollowsView 守住播放历史的 rowRight（最近播放时间）
// 跟着过滤/排序一起重排，行右侧时间对应的是那一行自己的时间。
func TestHistoryRowRightFollowsView(t *testing.T) {
	app, p, tester := historyTestApp(t)
	// 再放几首，保证有时间列且顺序与歌名序不同。
	for i := range 4 {
		p.PlayNow(player.Song{
			Mid: fmt.Sprintf("hhx%d", i), Title: fmt.Sprintf("%c歌", 'D'-rune(i)), Artists: "歌手",
			SongID: int64(200 + i), SongType: 1, Interval: 180,
		})
		waitHistory(t, p, 3+i)
	}
	if err := tester.Click("播放历史"); err != nil {
		t.Fatal(err)
	}
	windowMode(app)
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	st := &app.history
	// 记录原始行右侧时间，按名字排序后逐行核对。
	st.view.orderSig().Set(int(songOrderName))
	tester.Frame()
	if len(st.viewRight) != len(st.songs) {
		t.Fatalf("viewRight 长度 %d 与歌曲数 %d 不一致", len(st.viewRight), len(st.songs))
	}
	for i, r := range st.viewRows {
		if st.viewRight[i] != st.rowRight[r] {
			t.Fatalf("第 %d 显示行的时间 %q 不是原始第 %d 行的时间 %q", i, st.viewRight[i], r, st.rowRight[r])
		}
		if got := st.rowRightAt(i); got != st.rowRight[r] {
			t.Fatalf("rowRightAt(%d)=%q，期望 %q", i, got, st.rowRight[r])
		}
	}
}

// TestCloudFilterSortAndQueue 守住音乐网盘：过滤/排序作用在 items 与
// songs 平行数组上，playCloudSong 的队列按显示顺序起播。
func TestCloudFilterSortAndQueue(t *testing.T) {
	items := cloudTestItems(4)
	items[0].Title = "晴天"
	items[1].Title = "Apple"
	items[2].Title = "爱情转移"
	items[3].Title = "稻香"
	app, p, tester := cloudListApp(t, items)
	windowMode(app)
	tester.Frame()
	st := &app.cloud
	if len(st.viewItems) != 0 {
		t.Fatalf("默认态不应有显示态，实际 %d 项", len(st.viewItems))
	}
	if err := tester.Click("排序：名字"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if len(st.viewItems) != 4 {
		t.Fatalf("排序后 viewItems 应 4 项，实际 %d", len(st.viewItems))
	}
	got := make([]string, len(st.viewItems))
	for i, it := range st.viewItems {
		got[i] = it.Title
	}
	want := []string{"Apple", "爱情转移", "稻香", "晴天"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("网盘名字排序 = %v，期望 %v", got, want)
	}
	// songs 与 items 平行：viewSongs 顺序必须一致。
	if len(st.list.viewSongs) != 4 || st.list.viewSongs[0].Title != "Apple" {
		t.Fatalf("viewSongs 没跟着 items 重排：%v", st.list.viewSongs)
	}
	// 起播「稻香」：队列按显示顺序（Apple, 爱情转移, 稻香, 晴天）。
	var target backend.CloudItem
	for _, it := range st.viewItems {
		if it.Title == "稻香" {
			target = it
		}
	}
	app.playCloudSong(st, target)
	tester.Frame()
	q := p.Queue()
	if len(q) != 4 {
		t.Fatalf("网盘队列长度 = %d，期望 4", len(q))
	}
	qt := make([]string, len(q))
	for i, s := range q {
		qt[i] = s.DisplayName()
	}
	if fmt.Sprint(qt) != fmt.Sprint(want) {
		t.Fatalf("网盘队列顺序 = %v，期望显示顺序 %v", qt, want)
	}
	if cur, ok := p.Current(); !ok || cur.DisplayName() != "稻香" {
		t.Fatalf("起播曲目 = %q（ok=%v），期望 稻香", cur.DisplayName(), ok)
	}
}

// TestCloudFilterNoMatchShowsHint 过滤无命中时给出提示，不显示旧列表。
func TestCloudFilterNoMatchShowsHint(t *testing.T) {
	app, _, tester := cloudListApp(t, cloudTestItems(4))
	windowMode(app)
	tester.Frame()
	if err := tester.Focus("搜索歌单内歌曲"); err != nil {
		t.Fatal(err)
	}
	tester.Type("不存在的东西")
	tester.Frame()
	if !tester.HasText("没有匹配的歌曲") {
		t.Fatalf("网盘过滤无命中应提示没有匹配的歌曲；文本：%v", tester.Texts())
	}
	_ = app
}

// TestDailyFilterAndSort 守住「每日 30 首」的搜索过滤与三档排序。
func TestDailyFilterAndSort(t *testing.T) {
	app := &App{
		PL:            player.New(npBackend{}, loadEngine{}, &nullPrefs{}),
		Conf:          conf.Open(t.TempDir()),
		Router:        ui.NewRouter("/daily"),
		Covers:        NewCoverCache(),
		daily:         songListState{loaded: true, songs: songViewSongs()},
		playlist:      map[int64]*playlistState{},
		lastLyricLine: -2,
	}
	app.initSignals()
	tester := ui.NewTester(app.View, testWinW, testWinH)
	windowMode(app)
	tester.Frame()
	st := &app.daily
	if err := tester.Focus("搜索歌单内歌曲"); err != nil {
		t.Fatal(err)
	}
	tester.Type("周杰伦")
	tester.Frame()
	if got := viewTitles(st.viewSongs, nil); fmt.Sprint(got) != fmt.Sprint([]string{"晴天", "稻香"}) {
		t.Fatalf("每日 30 首搜索周杰伦 = %v", got)
	}
	st.view.querySig().Set("")
	if err := tester.Click("排序：名字"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if got := viewTitles(st.viewSongs, nil); fmt.Sprint(got) != fmt.Sprint([]string{"Apple", "Banana", "爱情转移", "稻香", "晴天", "晴天"}) {
		t.Fatalf("每日 30 首名字排序 = %v", got)
	}
	if err := tester.Click("排序：默认"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if st.viewRows != nil {
		t.Fatalf("回到默认档后应恒等映射，实际 %v", st.viewRows)
	}
}

// TestHistoryFilterAndSort 守住播放历史的搜索过滤与排序（显示行与 rowRight
// 都跟着重排）。
func TestHistoryFilterAndSort(t *testing.T) {
	app, p, tester := historyTestApp(t)
	// 再放几首：标题首字母倒序，保证时间顺序与名字序不同。
	for i := range 4 {
		p.PlayNow(player.Song{
			Mid: fmt.Sprintf("hhf%d", i), Title: fmt.Sprintf("%c歌", 'D'-rune(i)), Artists: "歌手",
			SongID: int64(300 + i), SongType: 1, Interval: 180,
		})
		waitHistory(t, p, 3+i)
	}
	if err := tester.Click("播放历史"); err != nil {
		t.Fatal(err)
	}
	windowMode(app)
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	st := &app.history
	if err := tester.Focus("搜索歌单内歌曲"); err != nil {
		t.Fatal(err)
	}
	tester.Type("D歌")
	tester.Frame()
	if len(st.viewSongs) != 1 || st.viewSongs[0].DisplayName() != "D歌" {
		t.Fatalf("历史搜索 D歌 应剩 1 行，实际 %v", viewTitles(st.viewSongs, nil))
	}
	st.view.querySig().Set("")
	if err := tester.Click("排序：名字"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	got := viewTitles(st.viewSongs, nil)
	want := []string{"A歌", "B歌", "C歌", "D歌", "七里香", "晴天"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("历史名字排序 = %v，期望 %v", got, want)
	}
	if err := tester.Click("排序：默认"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if st.viewRows != nil {
		t.Fatalf("历史回到默认应恒等映射，实际 %v", st.viewRows)
	}
}

// TestPlaylistFilterAndSort 守住歌单详情页的过滤与排序顺序（默认/名字/歌手）。
func TestPlaylistFilterAndSort(t *testing.T) {
	app, _, tester := playlistOrderFixture(t, 6, 100)
	windowMode(app)
	tester.Frame()
	st := &app.playlist[77].list
	if err := tester.Focus("搜索歌单内歌曲"); err != nil {
		t.Fatal(err)
	}
	tester.Type("song 4")
	tester.Frame()
	if len(st.viewSongs) != 1 || st.viewSongs[0].DisplayName() != "song 4" {
		t.Fatalf("歌单搜索 song 4 应剩 1 行，实际 %v", viewTitles(st.viewSongs, nil))
	}
	st.view.querySig().Set("")
	if err := tester.Click("排序：名字"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	got := viewTitles(st.viewSongs, nil)
	want := []string{"song 1", "song 2", "song 3", "song 4", "song 5", "song 6"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("歌单名字排序 = %v，期望 %v", got, want)
	}
	if err := tester.Click("排序：默认"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if st.viewRows != nil {
		t.Fatalf("歌单回到默认应恒等映射，实际 %v", st.viewRows)
	}
}

// TestPlaylistNonCreatedPrefetchOnSort 守住非自建歌单还有页没拉完时，一旦
// 选了非默认排序就后台拉齐剩余页；拉齐后按全部歌曲排序，拉不齐按已加载
// 部分排序、不报错中断。
func TestPlaylistNonCreatedPrefetchOnSort(t *testing.T) {
	newServer := func(failPage2 bool) (*App, *ui.Tester, chan struct{}) {
		// 第一页在首帧前放行；后续页（排序触发）要等测试点完排序、帧跑完
		// 再放行，避免后台回包与 Tester 正在跑的那一帧并发改样式表。
		start := make(chan struct{})
		gate2 := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/detail") {
				<-start
				if strings.Contains(r.URL.RawQuery, "page=2") {
					<-gate2
				}
				page := 1
				_, _ = fmt.Sscanf(r.URL.Query().Get("page"), "%d", &page)
				if page == 2 && failPage2 {
					_, _ = w.Write([]byte(`{"code":500,"msg":"boom","data":{}}`))
					return
				}
				names := []string{"E", "C", "A", "F", "B", "D"}
				from := (page - 1) * 3
				var items []string
				for i := from; i < from+3 && i < len(names); i++ {
					items = append(items, fmt.Sprintf(`{"mid":"m%d","id":%d,"type":1,"name":"%s歌"}`, i+1, i+1, names[i]))
				}
				hasmore := 0
				if page == 1 {
					hasmore = 1
				}
				_, _ = fmt.Fprintf(w, `{"code":0,"msg":"ok","data":{"info":{"id":88,"title":"他人歌单","songnum":6},`+
					`"songs":[%s],"hasmore":%d,"total":6}}`, strings.Join(items, ","), hasmore)
				return
			}
			_, _ = w.Write([]byte(`{"code":0,"msg":"ok","data":{"ok":true}}`))
		}))
		t.Cleanup(srv.Close)
		app := &App{
			API:           backend.NewClient(srv.URL),
			PL:            player.New(npBackend{}, loadEngine{}, &nullPrefs{}),
			Conf:          conf.Open(t.TempDir()),
			Router:        ui.NewRouter("/playlist/88"),
			Covers:        NewCoverCache(),
			playlist:      map[int64]*playlistState{},
			lastLyricLine: -2,
		}
		app.initSignals()
		tester := ui.NewTester(app.View, testWinW, testWinH)
		close(start)
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			tester.Frame()
			app.testMu.Lock()
			st := app.playlist[88]
			ok := st != nil && st.loaded && !st.loading && len(st.songs) == 3
			app.testMu.Unlock()
			if ok {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		tester.Frame()
		return app, tester, gate2
	}

	t.Run("loads-remaining-pages", func(t *testing.T) {
		app, tester, gate := newServer(false)
		tester.Frame()
		st := app.playlist[88]
		if !st.hasMore || len(st.songs) != 3 {
			t.Fatalf("初始应只加载首页 3 首且 hasMore=true：%d 首 hasMore=%v", len(st.songs), st.hasMore)
		}
		if err := tester.Click("排序：名字"); err != nil {
			t.Fatal(err)
		}
		close(gate)
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			tester.Frame()
			app.testMu.Lock()
			done := len(st.songs) == 6 && !st.prefetching
			app.testMu.Unlock()
			if done {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		tester.Frame()
		if len(st.songs) != 6 {
			t.Fatalf("非默认排序后应拉齐 6 首，实际 %d", len(st.songs))
		}
		got := viewTitles(st.list.viewSongs, nil)
		want := []string{"A歌", "B歌", "C歌", "D歌", "E歌", "F歌"}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("拉齐后名字排序 = %v，期望 %v", got, want)
		}
	})

	t.Run("partial-on-failure", func(t *testing.T) {
		app, tester, gate := newServer(true)
		tester.Frame()
		st := app.playlist[88]
		if err := tester.Click("排序：名字"); err != nil {
			t.Fatal(err)
		}
		close(gate)
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			tester.Frame()
			app.testMu.Lock()
			done := !st.prefetching
			app.testMu.Unlock()
			if done {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		tester.Frame()
		if len(st.songs) != 3 {
			t.Fatalf("第二页失败时应保留已加载的 3 首，实际 %d", len(st.songs))
		}
		got := viewTitles(st.list.viewSongs, nil)
		want := []string{"A歌", "C歌", "E歌"}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("拉不齐按已加载部分排序 = %v，期望 %v", got, want)
		}
	})
}

// TestLocateUsesDisplayedIndex 守住「定位到正在播放」作用在显示列表上：
// 过滤后当前曲在显示列表中间，定位滚到的是显示行而不是原始下标。
func TestLocateUsesDisplayedIndex(t *testing.T) {
	app, _, tester := playlistOrderFixture(t, 60, 60)
	windowMode(app)
	tester.Frame()
	st := app.playlist[77]
	// 过滤 "song 5" 命中 song 5、song 50..59（共 11 行）；当前曲 song 59 在
	// 显示列表第 10 行（原始下标 58）。
	if err := tester.Focus("搜索歌单内歌曲"); err != nil {
		t.Fatal(err)
	}
	tester.Type("song 5")
	tester.Frame()
	found := false
	for i, s := range st.list.viewSongs {
		if s.DisplayName() == "song 59" {
			found = true
			if i != 10 {
				t.Fatalf("song 59 应在显示第 10 行，实际 %d", i)
			}
		}
	}
	if !found {
		t.Fatalf("过滤后没看到 song 59：%v", viewTitles(st.list.viewSongs, nil))
	}
	app.PL.PlayList(st.list.viewSongs, 10)
	app.invalidate()
	tester.Frame()
	if _, ok := tester.Find("定位到正在播放"); !ok {
		t.Fatalf("过滤后当前曲在显示列表里，应出现定位钮；文本：%v", tester.Texts())
	}
	if err := tester.Click("定位到正在播放"); err != nil {
		t.Fatal(err)
	}
	tester.Advance(600 * time.Millisecond)
	if st.scroll.Y() <= 0 {
		t.Fatal("定位到正在播放没有滚动")
	}
	row := mustFind(t, tester, "song 59")
	bar, _ := tester.Find("吸顶标题栏")
	if row.Y < bar.Y+bar.H-1 || row.Y+row.H > float32(testWinH) {
		t.Fatalf("定位后当前曲不在视口内：row=%+v bar=%+v", row, bar)
	}
}

// TestDockNarrowWindowClampsLeftOfCover 守住窄窗上控件不被夹到小封面
// （x 24..60）上：控件左缘始终 >= 小标题起点（72），窗口再窄也不盖封面。
func TestDockNarrowWindowClampsLeftOfCover(t *testing.T) {
	app, _, tester := likedListApp(t, listActionSongs(40))
	windowMode(app)
	tester.Resize(420, 700)
	tester.Frame()
	tester.Frame()
	st := &app.liked
	st.pageScroll.ScrollTo(0, st.sticky.headBottom-stickyBarHeight)
	tester.Frame()
	settleSticky(t, tester)
	dock := dockRect(t, tester)
	cover := mustFind(t, tester, "我喜欢封面")
	if dock.X < cover.X+cover.W {
		t.Fatalf("窄窗吸顶时控件左缘 %.1f 压到了小封面（%.1f..%.1f）", dock.X, cover.X, cover.X+cover.W)
	}
}

// TestDockNoUntrackedOrOwnedWrites 守住视图体里不写信号、绑定外不读信号：
// 搜索/排序信号只在列表子树与控件局部 Dynamic 里读，点排序/打字在事件
// 处理器里写。带控件跑完整页构建，不应报 untracked 读或 owned 写。
func TestDockNoUntrackedOrOwnedWrites(t *testing.T) {
	app, _, tester := playlistOrderFixture(t, 30, 30)
	windowMode(app)
	tester.Frame()
	if u := tester.Untracked(); len(u) > 0 {
		t.Fatalf("视图在绑定外读信号：%v", u)
	}
	if w := tester.OwnedWrites(); len(w) > 0 {
		t.Fatalf("视图体里写信号：%v", w)
	}
	// 点排序、打字之后再查一遍。
	if err := tester.Click("排序：名字"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if err := tester.Focus("搜索歌单内歌曲"); err != nil {
		t.Fatal(err)
	}
	tester.Type("song")
	tester.Frame()
	if u := tester.Untracked(); len(u) > 0 {
		t.Fatalf("交互后视图在绑定外读信号：%v", u)
	}
	if w := tester.OwnedWrites(); len(w) > 0 {
		t.Fatalf("交互后视图体里写信号：%v", w)
	}
}

// TestDockComposingSurvivesInvalidate 守住搜索框组字期间不被整页重建清掉。
//
// 用户反馈：中文输入法在搜索框里组字时，后台回填（非自建歌单搜索触发
// 拉齐、网盘刮削轮询、我喜欢同步）落到整页重建，输入框节点被换掉，组字
// 中的预编辑文本被清空，只能重打。
// 病根：重建守卫只压「按住/拖滚动条/下拉菜单/浮层」，没看输入框
// Composing()；重建换节点时焦点虽由引擎按路径恢复，但预编辑文本不随
// 焦点 carry。这里钉住：组字中 invalidate 不重建，组字提交后继续打字能
// 得到完整词，且打字本身仍只重建列表子树（invalidateN 不增）。
func TestDockComposingSurvivesInvalidate(t *testing.T) {
	app, _, tester := playlistOrderFixture(t, 60, 60)
	windowMode(app)
	tester.Frame()
	st := app.playlist[77]
	if err := tester.Focus("搜索歌单内歌曲"); err != nil {
		t.Fatal(err)
	}
	tester.Compose("晴", 1)
	if !tester.Focused("搜索歌单内歌曲") {
		t.Fatal("组字时搜索框没有焦点")
	}
	if !app.composingInput() {
		t.Fatal("组字态没被识别")
	}
	// 模拟后台回填触发的整页重建。
	before := app.invalidateN.Load()
	app.invalidate()
	tester.Frame()
	if got := app.invalidateN.Load(); got <= before {
		t.Fatalf("invalidate 没有计数（测试夹具失效）：%d -> %d", before, got)
	}
	// 组字（预编辑文本）必须还在：新节点会让 MarkedRange 为空、Composing
	// 为假，之后提交就只剩新打的字。
	if !app.composingInput() {
		t.Fatal("整页重建清掉了组字态（输入框节点被换掉）")
	}
	if client := tester.TextInputState().Client; client != nil {
		if r, ok := client.MarkedRange(); !ok || r.End-r.Start != 1 {
			t.Fatalf("组字区间丢了：%+v ok=%v，期望覆盖 1 个字符的「晴」", r, ok)
		}
	}
	// 提交组字后再打一个字，得到完整词「晴天」。
	tester.Type("晴")
	tester.Type("天")
	tester.Frame()
	if got := st.list.view.querySig().Get(); got != "晴天" {
		t.Fatalf("组字被整页重建清掉了：查询词 = %q，期望 晴天", got)
	}
	if !tester.Focused("搜索歌单内歌曲") {
		t.Fatal("组字期间焦点丢了")
	}
}

// TestDockComposingPendingRebuildApplied 守住组字期间压后的重建在组字结束
// 后确实补上：后台改了页面可见状态，组字结束后的帧里必须看到新状态。
func TestDockComposingPendingRebuildApplied(t *testing.T) {
	app, _, tester := playlistOrderFixture(t, 60, 60)
	windowMode(app)
	tester.Frame()
	st := app.playlist[77]
	if err := tester.Focus("搜索歌单内歌曲"); err != nil {
		t.Fatal(err)
	}
	tester.Compose("晴", 1)
	// 后台回填写一个页面可见状态（页头 meta 的歌曲数）并请求重建。
	app.update(func() { st.info.Songnum = 12345 })
	tester.Frame()
	if tester.HasText("12345 首") {
		t.Fatal("组字期间整页重建不该生效")
	}
	// 提交组字：Watch 立刻补上压后的重建，新状态可见。
	tester.Type("晴")
	tester.Frame()
	if !tester.HasText("12345 首") {
		t.Fatalf("组字结束后压后的重建没有补上；文本：%v", tester.Texts())
	}
}

// TestDockComposingHoldHasUpperBound 守住组字压后有上限：输入法异常一直
// 不清组字态时，约 3 秒后无条件放行重建，不能把整页重建永久压死。
func TestDockComposingHoldHasUpperBound(t *testing.T) {
	app, _, tester := playlistOrderFixture(t, 60, 60)
	windowMode(app)
	tester.Frame()
	st := app.playlist[77]
	if err := tester.Focus("搜索歌单内歌曲"); err != nil {
		t.Fatal(err)
	}
	tester.Compose("晴", 1)
	app.update(func() { st.info.Songnum = 54321 })
	tester.Frame()
	if tester.HasText("54321 首") {
		t.Fatal("组字期间不该整页重建")
	}
	// 连续多次 invalidate 不应让压后计时重置，也不应永久压死：推进超过
	// composingHoldMax 后重查定时器放行。
	deadline := tester.Now().Add(composingHoldMax + 500*time.Millisecond)
	for tester.Now().Before(deadline) {
		app.invalidate()
		tester.Advance(100 * time.Millisecond)
		if tester.HasText("54321 首") {
			return
		}
	}
	t.Fatalf("组字压后超过 %v 仍没有放行重建", composingHoldMax)
}

// TestDockComposingStuckRecoversForLaterRebuilds 守住组字态卡住并被放行
// 后，后续重建恢复正常（不会因为旧引用永远 Composing 一直压后）。
func TestDockComposingStuckRecoversForLaterRebuilds(t *testing.T) {
	app, _, tester := playlistOrderFixture(t, 60, 60)
	windowMode(app)
	tester.Frame()
	st := app.playlist[77]
	if err := tester.Focus("搜索歌单内歌曲"); err != nil {
		t.Fatal(err)
	}
	tester.Compose("晴", 1)
	app.update(func() { st.info.Songnum = 111 })
	tester.Advance(composingHoldMax + 300*time.Millisecond)
	tester.Frame()
	if !tester.HasText("111 首") {
		t.Fatalf("到点放行后重建没生效；文本：%v", tester.Texts())
	}
	// 放行重建换了新节点；再改状态并 invalidate 应立即重建，不被压死。
	app.update(func() { st.info.Songnum = 222 })
	tester.Frame()
	if !tester.HasText("222 首") {
		t.Fatalf("放行后后续重建仍被压死；文本：%v", tester.Texts())
	}
}

// ===== 正序 / 倒序 =====

// TestSongViewDescIsReverseOfAsc 守住倒序定义：名字/歌手的倒序 = 正序
// 结果的逆序（含同名项——同名项在倒序里的相对顺序正好反过来，不是稳定
// 排序 + 反向比较器那样仍保持原顺序）。
func TestSongViewDescIsReverseOfAsc(t *testing.T) {
	songs := songViewSongs()
	for _, order := range []songViewOrder{songOrderName, songOrderArtist} {
		asc := songViewRowsDir(songs, "", order, false)
		desc := songViewRowsDir(songs, "", order, true)
		if len(asc) != len(desc) {
			t.Fatalf("order=%d 正/倒序长度不一致：%d vs %d", order, len(asc), len(desc))
		}
		for i := range asc {
			if desc[i] != asc[len(asc)-1-i] {
				t.Fatalf("order=%d 倒序不是正序逆序：asc=%v desc=%v", order, asc, desc)
			}
		}
	}
	// 名字倒序里两首同名「晴天」：原始 5 在 0 前（正序是 0 在 5 前）。
	descName := songViewRowsDir(songs, "", songOrderName, true)
	if descName[0] != 5 || descName[1] != 0 {
		t.Fatalf("同名项倒序顺序不对：%v（期望前两项 5,0）", descName)
	}
}

// TestSongViewDefaultIgnoresDirection 守住默认档永远是页面原顺序，方向
// 对它无效（恒等映射）。
func TestSongViewDefaultIgnoresDirection(t *testing.T) {
	songs := songViewSongs()
	if rows := songViewRowsDir(songs, "", songOrderDefault, true); rows != nil {
		t.Fatalf("默认档倒序应仍恒等返回 nil，实际 %v", rows)
	}
	// 搜索 + 默认档 + 倒序：过滤按原顺序，不反转。
	rows := songViewRowsDir(songs, "周杰伦", songOrderDefault, true)
	if got := viewTitles(songs, rows); fmt.Sprint(got) != fmt.Sprint([]string{"晴天", "稻香"}) {
		t.Fatalf("默认档倒序搜索 = %v，期望保持原顺序", got)
	}
}

// TestSongViewSearchSortDirectionCombined 守住搜索 + 排序 + 方向三者叠加。
func TestSongViewSearchSortDirectionCombined(t *testing.T) {
	songs := songViewSongs()
	rows := songViewRowsDir(songs, "周杰伦", songOrderName, true)
	if got := viewTitles(songs, rows); fmt.Sprint(got) != fmt.Sprint([]string{"晴天", "稻香"}) {
		t.Fatalf("搜索+名字+倒序 = %v，期望 [晴天 稻香]", got)
	}
	rows = songViewRowsDir(songs, "周杰伦", songOrderArtist, true)
	if got := viewTitles(songs, rows); fmt.Sprint(got) != fmt.Sprint([]string{"稻香", "晴天"}) {
		t.Fatalf("搜索+歌手+倒序 = %v，期望 [稻香 晴天]", got)
	}
	// applySongView 读 desc 信号。
	st := songListState{
		songs: songs,
		view:  songViewFilter{query: ui.NewSignal("周杰伦"), order: ui.NewSignal(int(songOrderName)), desc: ui.NewSignal(true)},
	}
	applySongView(&st)
	if len(st.viewSongs) != 2 || st.viewSongs[0].Mid != "a" || st.viewSongs[1].Mid != "d" {
		t.Fatalf("applySongView 倒序结果不对：%v", st.viewSongs)
	}
}

// TestDockDirectionOnSelectedOption 守住「方向状态放在排序选项上」：
// 选中的名字/歌手档显示方向箭头（稳定 Label「排序方向：正序/倒序」），
// 未选中档与默认档不显示；再点当前选中的名字/歌手档切换正序/倒序
// （倒序 = 正序逆序），切档沿用方向；默认档没有方向元素、再点默认无效；
// 点档位只重建控件局部与列表子树，不触发整页重建。
func TestDockDirectionOnSelectedOption(t *testing.T) {
	songs := []player.Song{
		{Mid: "m1", Title: "晴天", Artists: "周杰伦"},
		{Mid: "m2", Title: "Apple", Artists: "bob"},
		{Mid: "m3", Title: "晴天", Artists: "陈奕迅"},
		{Mid: "m4", Title: "稻香", Artists: "周杰伦"},
	}
	app, _, tester := likedListApp(t, songs)
	windowMode(app)
	tester.Frame()
	st := &app.liked

	if _, ok := tester.Find("排序方向：正序"); ok {
		t.Fatal("默认档不该显示方向箭头")
	}
	if _, ok := tester.Find("排序方向：倒序"); ok {
		t.Fatal("默认档不该显示倒序箭头")
	}
	// 默认档再点一次：选中默认不变、方向不变、列表仍恒等。
	before := app.invalidateN.Load()
	if err := tester.Click("排序：默认"); err != nil {
		t.Fatalf("默认档按钮点不到：%v", err)
	}
	tester.Frame()
	if st.viewRows != nil || st.view.descSig().Get() {
		t.Fatalf("再点默认档不应改变任何状态：rows=%v desc=%v", st.viewRows, st.view.descSig().Get())
	}
	if got := app.invalidateN.Load(); got != before {
		t.Fatalf("点默认档触发了 %d 次整页重建", got-before)
	}

	// 点未选中的名字档：选中并显示正序箭头。
	if err := tester.Click("排序：名字"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if got := app.invalidateN.Load(); got != before {
		t.Fatalf("点排序档触发了 %d 次整页重建（应只重建控件局部与列表子树）", got-before)
	}
	asc := append([]int(nil), st.viewRows...)
	if got := viewTitles(st.songs, asc); fmt.Sprint(got) != fmt.Sprint([]string{"Apple", "稻香", "晴天", "晴天"}) {
		t.Fatalf("名字正序 = %v", got)
	}
	arrowAsc, ok := tester.Find("排序方向：正序")
	if !ok {
		t.Fatalf("选中名字档应出现「排序方向：正序」；文本：%v", tester.Texts())
	}
	if _, ok := tester.Find("排序方向：倒序"); ok {
		t.Fatal("正序时不该出现倒序箭头")
	}
	// 方向箭头在选中的名字档按钮内（不另起独立按钮）。
	nameBtn := mustFind(t, tester, "排序：名字")
	if arrowAsc.X < nameBtn.X || arrowAsc.X+arrowAsc.W > nameBtn.X+nameBtn.W+0.5 {
		t.Fatalf("方向箭头不在名字档按钮内：arrow=%+v btn=%+v", arrowAsc, nameBtn)
	}
	if _, ok := tester.Find("排序方向：正序"); !ok {
		t.Fatal("名字档选中后应能按方向 Label 查到")
	}

	// 再点一次当前选中的名字档：切倒序，列表是刚才正序的严格逆序。
	if err := tester.Click("排序：名字"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if got := app.invalidateN.Load(); got != before {
		t.Fatalf("切方向触发了 %d 次整页重建", got-before)
	}
	if _, ok := tester.Find("排序方向：倒序"); !ok {
		t.Fatalf("名字倒序应出现「排序方向：倒序」；文本：%v", tester.Texts())
	}
	if _, ok := tester.Find("排序方向：正序"); ok {
		t.Fatal("倒序时不该还挂着正序箭头")
	}
	desc := append([]int(nil), st.viewRows...)
	if len(desc) != len(asc) {
		t.Fatalf("倒序长度 %d 与正序 %d 不一致", len(desc), len(asc))
	}
	for i := range asc {
		if desc[i] != asc[len(asc)-1-i] {
			t.Fatalf("倒序不是正序逆序：asc=%v desc=%v", asc, desc)
		}
	}
	if got := viewTitles(st.songs, desc); fmt.Sprint(got) != fmt.Sprint([]string{"晴天", "晴天", "稻香", "Apple"}) {
		t.Fatalf("名字倒序 = %v", got)
	}

	// 切到歌手档：沿用上次方向（倒序）。
	if err := tester.Click("排序：歌手"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if _, ok := tester.Find("排序方向：倒序"); !ok {
		t.Fatalf("切到歌手档应沿用倒序；文本：%v", tester.Texts())
	}
	if got := viewTitles(st.songs, st.viewRows); fmt.Sprint(got) != fmt.Sprint([]string{"稻香", "晴天", "晴天", "Apple"}) {
		t.Fatalf("歌手倒序 = %v", got)
	}
	// 再点一次歌手档：回正序。
	if err := tester.Click("排序：歌手"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if _, ok := tester.Find("排序方向：正序"); !ok {
		t.Fatalf("再点歌手档应切回正序；文本：%v", tester.Texts())
	}
	if got := viewTitles(st.songs, st.viewRows); fmt.Sprint(got) != fmt.Sprint([]string{"Apple", "晴天", "晴天", "稻香"}) {
		t.Fatalf("歌手正序 = %v", got)
	}

	// 切回默认：恒等映射、没有方向箭头；此前方向（正序）保留在状态里。
	if err := tester.Click("排序：默认"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if st.viewRows != nil {
		t.Fatalf("默认档应恒等映射，实际 %v", st.viewRows)
	}
	if _, ok := tester.Find("排序方向：正序"); ok {
		t.Fatal("默认档不该显示方向箭头")
	}
	if _, ok := tester.Find("排序方向：倒序"); ok {
		t.Fatal("默认档不该显示方向箭头")
	}
	if st.view.descSig().Get() {
		t.Fatal("切回默认不应改动保存的方向")
	}
}

// TestDockDirectionDefaultShowsNoArrow 守住默认档没有方向元素，且再点默认
// 档点击无效（方向保留为上次的值、列表恒等）。
func TestDockDirectionDefaultShowsNoArrow(t *testing.T) {
	app, _, tester := playlistOrderFixture(t, 6, 100)
	windowMode(app)
	tester.Frame()
	st := app.playlist[77].list
	// 先切名字 + 倒序，再回默认。
	if err := tester.Click("排序：名字"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if err := tester.Click("排序：名字"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if _, ok := tester.Find("排序方向：倒序"); !ok {
		t.Fatalf("名字档再点应切到倒序；文本：%v", tester.Texts())
	}
	if err := tester.Click("排序：默认"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if _, ok := tester.Find("排序方向：倒序"); ok {
		t.Fatal("默认档不该显示倒序箭头")
	}
	if _, ok := tester.Find("排序方向：正序"); ok {
		t.Fatal("默认档不该显示正序箭头")
	}
	if st.viewRows != nil {
		t.Fatalf("默认档 + 倒序应恒等映射，实际 %v", st.viewRows)
	}
	// 默认档再点一次：无效，方向仍保留为倒序。
	if err := tester.Click("排序：默认"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !st.view.descSig().Get() {
		t.Fatal("默认档再点默认不应清除已保存的方向")
	}
	if st.viewRows != nil {
		t.Fatalf("默认档再点默认不应改变列表，实际 %v", st.viewRows)
	}
}

// TestDockDirectionKeepsReorderDisabled 守住非默认档（含倒序）下拖拽重排
// 继续关闭，回到默认且搜索清空后恢复。
func TestDockDirectionKeepsReorderDisabled(t *testing.T) {
	app, _, tester := likedListApp(t, listActionSongs(12))
	windowMode(app)
	tester.Frame()
	st := &app.liked
	if err := tester.Click("排序：名字"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if err := tester.Click("排序：名字"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if _, ok := tester.Find("排序方向：倒序"); !ok {
		t.Fatalf("名字档再点应切到倒序；文本：%v", tester.Texts())
	}
	if st.list.reorder != nil {
		t.Fatal("名字倒序下拖拽重排仍应关闭")
	}
	if err := tester.Click("排序：默认"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if st.list.reorder == nil {
		t.Fatal("回到默认档后应恢复拖拽重排")
	}
}
