package appui

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

// ===== 正在播放页右栏的播放队列 =====
//
// 右栏默认是歌词。点「队列」标签后队列从右缘滑入、取代歌词；点「歌词」
// 标签歌词再淡回来。播放条的队列钮只负责非播放页的停靠栏。

// queueNPApp 造一个「正在播放页开着、右栏切到队列」的界面，队列里三首。
func queueNPApp(t *testing.T) (*App, *ui.Tester) {
	t.Helper()
	app, tester := npTestApp(t, color.RGBA{R: 255, A: 255})
	app.PL.EnqueueMany([]player.Song{
		{Mid: "m2", Title: "七里香", Artists: "周杰伦", Interval: 269},
		{Mid: "m3", Title: "夜曲", Artists: "周杰伦", Interval: 269},
	})
	app.npQueue = true
	// 右栏的滑入从被建出来的那一帧起算，先渲染一帧再等它落定。
	tester.Frame()
	tester.Advance(450 * time.Millisecond)
	tester.Frame()
	return app, tester
}

// TestNowPlayingQueueReplacesLyrics：切到队列后右栏是队列，封面保留在左栏，
// 歌词不再和队列同时出现。
func TestNowPlayingQueueReplacesLyrics(t *testing.T) {
	_, tester := queueNPApp(t)

	const title = "播放列表 · 3 首"
	r, ok := tester.Find(title)
	if !ok {
		t.Fatalf("正在播放页上看不到播放列表；当前帧文本：%v", tester.Texts())
	}
	// 右栏从封面列之后开始：内容层左右 56 内边距 + 340 封面列 + 56 列间距。
	if min := float32(npPadX + npSideW + npGap); r.X < min {
		t.Errorf("播放列表标题 X=%v，应在封面右侧的右栏里（≥ %v）", r.X, min)
	}
	if r.Y < npPadY || r.Y > npPadY+queueHeadH {
		t.Errorf("播放列表标题 Y=%v，应落在右栏头行（%v~%v）", r.Y, npPadY, npPadY+queueHeadH)
	}
	if tester.HasText("那一年") {
		t.Error("队列显示时歌词不应同时留在右栏里")
	}
}

// TestNowPlayingQueueSlidesInFromRight：点「队列」标签时，队列从右缘滑入，
// 而不是直接钉在终态。
func TestNowPlayingQueueSlidesInFromRight(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 255, A: 255})
	app.PL.EnqueueMany([]player.Song{
		{Mid: "m2", Title: "七里香", Artists: "周杰伦", Interval: 269},
	})
	tester.Advance(450 * time.Millisecond)
	tester.Frame()

	if err := tester.Click("显示播放队列"); err != nil {
		t.Fatalf("点不到队列标签：%v", err)
	}
	tester.Frame()
	start, ok := tester.Find("播放列表 · 2 首")
	if !ok {
		t.Fatalf("切到队列后看不到播放列表；当前帧文本：%v", tester.Texts())
	}
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	end, _ := tester.Find("播放列表 · 2 首")
	if start.X <= end.X {
		t.Errorf("队列出现时 X=%v，落定后 X=%v——没有从右缘滑入", start.X, end.X)
	}
}

// TestNowPlayingLyricsFadeBackIn：从队列点「歌词」标签，歌词淡回来、队列让位。
func TestNowPlayingLyricsFadeBackIn(t *testing.T) {
	_, tester := queueNPApp(t)

	if err := tester.Click("显示歌词"); err != nil {
		t.Fatalf("点不到歌词标签：%v", err)
	}
	tester.Frame()
	tester.Advance(350 * time.Millisecond)
	tester.Frame()
	if !tester.HasText("那一年") {
		t.Fatalf("点歌词标签后歌词没有淡回来；当前帧文本：%v", tester.Texts())
	}
	if tester.HasText("播放列表 · 3 首") {
		t.Error("歌词显示时队列不应还留在右栏里")
	}
}

// TestNowPlayingQueueRowsAreClickable：右栏队列的行要收得到点击，而不是被
// 封面/背景层吃掉。
func TestNowPlayingQueueRowsAreClickable(t *testing.T) {
	app, tester := queueNPApp(t)

	if err := tester.Click("七里香"); err != nil {
		t.Fatalf("点不到队列里的行：%v", err)
	}
	tester.Frame()
	if cur, ok := app.PL.Current(); !ok || cur.Mid != "m2" {
		t.Fatalf("点了队列里的「七里香」后当前曲是 %q（ok=%v），应为 m2：点击被正在播放页吃掉了", cur.Mid, ok)
	}
}

// TestNowPlayingQueueRowsReorderByDrag：队列行可以拖着换序（正式版已有，
// 1.0 移植时漏掉了）。把第二首拖到列表顶部，队列顺序跟着变。
func TestNowPlayingQueueRowsReorderByDrag(t *testing.T) {
	app, tester := queueNPApp(t)
	// 当前曲是 m1「晴天」，左栏的曲名和队列里的行会同名；挑一首只在队列里
	// 出现的 m2，落到列表顶部（头行之下、m1 行的上半）→ m2 移到最前。
	row := mustFind(t, tester, "七里香")
	head := mustFind(t, tester, "播放列表 · 3 首")
	dragRows(tester, row.X+row.W/2, row.Y+row.H/2, row.X+row.W/2, head.Y+queueHeadH+5)
	tester.Frame()

	got := make([]string, 0)
	for _, s := range app.PL.Queue() {
		got = append(got, s.Mid)
	}
	want := []string{"m2", "m1", "m3"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("拖拽后队列顺序 = %v；want %v（行没有挂上 Reorder）", got, want)
	}
}

// TestQueueDockSlidesInFromRight：非播放页的停靠队列栏从右缘外侧滑入，
// 与正在播放页右栏的队列是同一个动作。
func TestQueueDockSlidesInFromRight(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 255, A: 255})
	app.PL.EnqueueMany([]player.Song{
		{Mid: "m2", Title: "七里香", Artists: "周杰伦", Interval: 269},
	})
	app.npOpen.Set(false)
	tester.Advance(450 * time.Millisecond)
	tester.Frame()

	app.queueOpen.Set(true)
	tester.Frame()
	start, ok := tester.Find("播放列表 · 2 首")
	if !ok {
		t.Fatalf("打开停靠队列后看不到播放列表；当前帧文本：%v", tester.Texts())
	}
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	end, _ := tester.Find("播放列表 · 2 首")
	if start.X <= end.X {
		t.Errorf("停靠队列出现时 X=%v，落定后 X=%v——没有从右缘滑入", start.X, end.X)
	}
}

// TestQueueReopensAtCurrentSong：展开队列时列表落在正在播放的那首上；
// 用户滚到别处再收起、重新打开，也要回到当前曲，而不是保留旧偏移。
func TestQueueReopensAtCurrentSong(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 255, A: 255})
	songs := make([]player.Song, 40)
	for i := range songs {
		songs[i] = player.Song{
			Mid:     fmt.Sprintf("q%02d", i),
			Title:   fmt.Sprintf("队列歌曲 %02d", i),
			Artists: "测试歌手",
		}
	}
	const current = 25
	app.PL.PlayList(songs, current)
	app.invalidate()
	app.npOpen.Set(false)
	tester.Frame()
	tester.Advance(450 * time.Millisecond)
	tester.Frame()

	openQueue := func() {
		t.Helper()
		if err := tester.Click("播放队列"); err != nil {
			t.Fatalf("点不到播放队列按钮：%v", err)
		}
		tester.Frame()
		first, last := app.queueList.Visible()
		if first > current || current > last {
			t.Fatalf("打开队列后当前曲 %d 不在可见行 %d~%d 里", current, first, last)
		}
	}

	openQueue()
	app.queueList.ScrollToOffset(0)
	tester.Frame()
	if first, _ := app.queueList.Visible(); first != 0 {
		t.Fatalf("列表没有滚回顶部，首行 = %d", first)
	}

	if err := tester.Click("播放队列"); err != nil {
		t.Fatalf("点不到收起队列按钮：%v", err)
	}
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	openQueue()
}

// TestQueueFirstOpenCentersCurrentSongWithoutClipping：启动后第一次打开队列
// （包括配置里本来就记着展开）的第一帧就要把当前曲目居中显示。
//
// 回归：旧实现用缓存的 queueList.viewport 算居中偏移，而首次建列表时
// 视口还没量过（0），算出的偏移是 row*行高 + 半行，当前曲目顶在最上边被
// 列表裁掉一半。
func TestQueueFirstOpenCentersCurrentSongWithoutClipping(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 255, A: 255})
	songs := make([]player.Song, 40)
	for i := range songs {
		songs[i] = player.Song{
			Mid:     fmt.Sprintf("f%02d", i),
			Title:   fmt.Sprintf("首开队列歌曲 %02d", i),
			Artists: "测试歌手",
		}
	}
	const current = 25
	app.PL.PlayList(songs, current)
	app.invalidate()
	app.npOpen.Set(false)
	// 模拟启动时配置 Window.QueueOpen 就已经是展开状态：首帧直接建停靠栏。
	app.queueOpen.Set(true)
	app.queueJumpPending = true
	tester.Frame()

	if app.queueList.viewport <= 0 {
		t.Fatalf("首帧后列表视口仍未量到：%v", app.queueList.viewport)
	}
	off := app.queueList.Offset()
	want := float64(current)*queueRowH - (float64(app.queueList.viewport)-queueRowH)/2
	if math.Abs(off-want) > 1 {
		t.Fatalf("首开后滚动偏移 = %.1f，期望 %.1f（当前曲目应居中，而不是顶在列表顶部被削半）", off, want)
	}

	row, ok := tester.Find("首开队列歌曲 25")
	if !ok {
		t.Fatalf("首帧看不到当前曲目；当前文本：%v", tester.Texts())
	}
	head, ok := tester.Find("播放列表 · 40 首")
	if !ok {
		t.Fatalf("首帧看不到播放列表头行；当前文本：%v", tester.Texts())
	}
	if row.Y < head.Y+head.H {
		t.Errorf("当前曲目行 Y=%.1f 压在头行（%.1f~%.1f）下/被列表裁切", row.Y, head.Y, head.Y+head.H)
	}
	if row.Y+row.H > float32(testWinH-barH) {
		t.Errorf("当前曲目行底 %.1f 超出内容区底部 %.1f", row.Y+row.H, float32(testWinH)-barH)
	}
}

// TestNowPlayingQueueFirstOpenCentersCurrentSong：正在播放页右栏第一次切到
// 队列（npQueue 不落盘，每次都是首开）也要按右栏自己的视口高度居中，不能
// 拿停靠栏的旧测量值或 0 来算偏移。
func TestNowPlayingQueueFirstOpenCentersCurrentSong(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 255, A: 255})
	songs := make([]player.Song, 40)
	for i := range songs {
		songs[i] = player.Song{
			Mid:     fmt.Sprintf("n%02d", i),
			Title:   fmt.Sprintf("右栏队列歌曲 %02d", i),
			Artists: "测试歌手",
		}
	}
	const current = 25
	app.PL.PlayList(songs, current)
	app.invalidate()
	tester.Advance(450 * time.Millisecond)
	tester.Frame()

	if err := tester.Click("显示播放队列"); err != nil {
		t.Fatalf("点不到队列标签：%v", err)
	}
	tester.Frame()
	if app.queueList.viewport <= 0 {
		t.Fatalf("右栏队列视口未量到：%v", app.queueList.viewport)
	}
	off := app.queueList.Offset()
	want := float64(current)*queueRowH - (float64(app.queueList.viewport)-queueRowH)/2
	if math.Abs(off-want) > 1 {
		t.Fatalf("右栏队列首开滚动偏移 = %.1f，期望 %.1f（应按右栏视口居中）", off, want)
	}
	if _, ok := tester.Find("右栏队列歌曲 25"); !ok {
		t.Fatalf("右栏队列首开看不到当前曲目；当前文本：%v", tester.Texts())
	}
}

// TestQueueFallsBackToDockWhenNowPlayingCloses：收起正在播放页，队列还在，
// 而且回到顶栏下方的停靠栏——右栏只是队列在播放页上的形态。
func TestQueueFallsBackToDockWhenNowPlayingCloses(t *testing.T) {
	app, tester := queueNPApp(t)
	app.queueOpen.Set(true)

	app.npOpen.Set(false)
	tester.Frame()
	// 停靠栏从右缘外侧滑入，等它落定再找位置/点击。
	tester.Advance(400 * time.Millisecond)
	tester.Frame()

	r, ok := tester.Find("播放列表 · 3 首")
	if !ok {
		t.Fatalf("收起正在播放页后播放列表没了；当前帧文本：%v", tester.Texts())
	}
	if r.Y < 44 {
		t.Errorf("播放列表标题 Y=%v，收起正在播放页后应回到顶栏（46px）下方的停靠栏", r.Y)
	}
	if err := tester.Click("夜曲"); err != nil {
		t.Fatalf("点不到停靠栏里的队列行：%v", err)
	}
	tester.Frame()
	if cur, ok := app.PL.Current(); !ok || cur.Mid != "m3" {
		t.Fatalf("点了队列里的「夜曲」后当前曲是 %q（ok=%v），应为 m3", cur.Mid, ok)
	}
}

// TestQueueOpensDespiteStaleDrawnMenu 守住「打开队列像卡死」：设置页下拉
// 留下的 open 信号若已不在当前视图里，不能继续拦截 invalidate；否则正在
// 播放页的队列（plain bool + invalidate）永远不出现。
func TestQueueOpensDespiteStaleDrawnMenu(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 255, A: 255})
	app.PL.EnqueueMany([]player.Song{{Mid: "m2", Title: "七里香", Artists: "周杰伦"}})
	// A select left open on a page that is not built any more.
	app.selectOpen("stale").Set(true)
	tester.Frame()

	app.npQueue = true
	app.invalidate()
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	if !tester.HasText("播放列表 · 2 首") {
		t.Fatalf("队列没有出现（stale 下拉把 invalidate 一直挡住了）：%v", tester.Texts())
	}
}

// TestLongQueueOpensVirtualized：长队列打开时只建视口里的行。
//
// 回归：队列曾用 ScrollView + 逐行 Children 全量构建，2000 首的队列
// 一打开要造 2000 行（文本排版、封面请求），面板要顿几秒才出来。
// ui.List 只建可见行，这里用文本数量兜底，防止又退回全量构建。
func TestLongQueueOpensVirtualized(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 255, A: 255})
	songs := make([]player.Song, 1200)
	for i := range songs {
		songs[i] = player.Song{
			Mid:      fmt.Sprintf("m%d", i),
			Title:    fmt.Sprintf("虚拟化歌曲%d", i),
			Artists:  "测试歌手",
			Interval: 200,
		}
	}
	app.PL.EnqueueMany(songs)
	tester.Frame()

	if err := tester.Click("显示播放队列"); err != nil {
		t.Fatalf("点不到队列标签：%v", err)
	}
	tester.Frame()
	if !tester.HasText("虚拟化歌曲0") {
		t.Fatalf("长队列打开后看不到第一行；当前文本数 %d", len(tester.Texts()))
	}
	if n := len(tester.Texts()); n > 200 {
		t.Fatalf("长队列打开了 %d 段文本，说明整队行都被建了出来，应只建可见行", n)
	}
}

// queueMenuLabels 是与播放条歌曲信息区一致的菜单，末尾加一项从队列删除。
var queueMenuLabels = []string{
	"跳转歌手", "跳转专辑", "同名搜索", "-",
	"打开评论", "添加到歌单", "-", "从播放队列删除",
}

// TestQueueDockContentReflowsWithAnimation：打开/收起停靠队列时，主内容区
// 的可用宽度要跟着 340ms 的动画平滑收放（像把窗口慢慢缩窄），而不是面板
// 一出现就瞬间被挤掉 300px。用歌单页头行右端的「刷新」按钮量内容区右缘。
func TestQueueDockContentReflowsWithAnimation(t *testing.T) {
	app := loggedApp(t)
	app.Router = ui.NewRouter("/favlists")
	app.favLists = favListsState{loaded: true}
	tester := ui.NewTester(app.View, testWinW, 900)
	tester.Frame()

	right := func() float32 {
		t.Helper()
		r := mustFind(t, tester, "刷新")
		return r.X + r.W
	}

	full := right()
	app.queueOpen.Set(true)
	tester.Frame()
	tester.Advance(170 * time.Millisecond)
	tester.Frame()
	mid := right()
	if mid >= full-1 {
		t.Fatalf("打开队列 170ms 后内容区右缘仍为 %.1f（全宽 %.1f）：内容区没有跟着动画收窄", mid, full)
	}

	tester.Advance(300 * time.Millisecond)
	tester.Frame()
	end := right()
	if got := full - end; got < queueDockW-1 || got > queueDockW+1 {
		t.Fatalf("队列展开后内容区应让出 %vpx，实测 %.1f（右缘 %.1f→%.1f）", queueDockW, got, full, end)
	}
	if mid <= end {
		t.Fatalf("动画中段右缘 %.1f 已不大于落定的 %.1f：退化成瞬间收窄", mid, end)
	}

	// 收起时同样要平滑收回。
	app.queueOpen.Set(false)
	tester.Frame()
	tester.Advance(170 * time.Millisecond)
	tester.Frame()
	closing := right()
	if closing <= end+1 {
		t.Fatalf("收起 170ms 后内容区右缘仍为 %.1f（展开时 %.1f）：没有跟着退场动画变宽", closing, end)
	}
	tester.Advance(300 * time.Millisecond)
	tester.Frame()
	if got := right(); got < full-1 || got > full+1 {
		t.Fatalf("队列收起后内容区应恢复全宽 %.1f，实测右缘 %.1f", full, got)
	}
}

// TestNowPlayingQueueRowContextMenu：正在播放页右栏的队列行有右键菜单，
// 内容与播放条歌曲信息区一致，最后一项把这首从播放队列删掉。
func TestNowPlayingQueueRowContextMenu(t *testing.T) {
	app, tester := queueNPApp(t)

	if err := tester.RightClick("七里香"); err != nil {
		t.Fatalf("右键队列行失败：%v", err)
	}
	if got := tester.Menu(); !slices.Equal(got, queueMenuLabels) {
		t.Fatalf("队列行右键菜单 = %v，期望 %v", got, queueMenuLabels)
	}
	if err := tester.ChooseMenuItem("从播放队列删除"); err != nil {
		t.Fatalf("选择「从播放队列删除」失败：%v", err)
	}
	tester.Frame()
	for _, s := range app.PL.Queue() {
		if s.Mid == "m2" {
			t.Fatalf("从播放队列删除后 m2 仍在队列：%v", app.PL.Queue())
		}
	}
	if app.PL.QueueLen() != 2 {
		t.Fatalf("删除后队列应为 2 首，实测 %d", app.PL.QueueLen())
	}
}

// TestQueueDockRowContextMenu：主界面右侧停靠队列的行走同一套右键菜单，
// 不是只有正在播放页才有。
func TestQueueDockRowContextMenu(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 255, A: 255})
	app.PL.EnqueueMany([]player.Song{
		{Mid: "m2", Title: "七里香", Artists: "周杰伦", Interval: 269},
	})
	app.npOpen.Set(false)
	tester.Advance(450 * time.Millisecond)
	tester.Frame()

	app.queueOpen.Set(true)
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()

	if err := tester.RightClick("七里香"); err != nil {
		t.Fatalf("右键停靠队列行失败：%v", err)
	}
	if got := tester.Menu(); !slices.Equal(got, queueMenuLabels) {
		t.Fatalf("停靠队列行右键菜单 = %v，期望 %v", got, queueMenuLabels)
	}
	if err := tester.ChooseMenuItem("从播放队列删除"); err != nil {
		t.Fatalf("选择「从播放队列删除」失败：%v", err)
	}
	tester.Frame()
	for _, s := range app.PL.Queue() {
		if s.Mid == "m2" {
			t.Fatalf("从播放队列删除后 m2 仍在队列：%v", app.PL.Queue())
		}
	}
}

// TestQueueDockSlidesOutOnClose：收起停靠队列时不能瞬间从树上消失，
// 先滑向右缘、淡出，退场落定后再移除。
func TestQueueDockSlidesOutOnClose(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 255, A: 255})
	app.PL.EnqueueMany([]player.Song{
		{Mid: "m2", Title: "七里香", Artists: "周杰伦", Interval: 269},
	})
	app.npOpen.Set(false)
	tester.Advance(450 * time.Millisecond)
	tester.Frame()

	app.queueOpen.Set(true)
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	open, ok := tester.Find("播放列表 · 2 首")
	if !ok {
		t.Fatalf("停靠队列没有打开；当前帧文本：%v", tester.Texts())
	}

	app.queueOpen.Set(false)
	tester.Frame()
	tester.Advance(100 * time.Millisecond)
	tester.Frame()
	mid, ok := tester.Find("播放列表 · 2 首")
	if !ok {
		t.Fatal("收起停靠队列时面板立刻从树上消失，退场动画没有机会播放")
	}
	if mid.X <= open.X {
		t.Errorf("退场中标题 X=%v，不应小于/等于展开时的 %v——没有向右滑出", mid.X, open.X)
	}

	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	if tester.HasText("播放列表 · 2 首") {
		t.Error("退场动画落定后停靠队列应已从树上移除")
	}
}
