package appui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/conf"
	"github.com/Team-Quaver/quaver-astra/internal/player"
	"github.com/Team-Quaver/quaver-astra/internal/streaminfo"

	"github.com/egoist/mygo/ui"
)

// ===== 正在播放页浮层（⋮ 菜单 / 音频流信息）测试夹具 =====

// npMenuApp 渲染一张「带两个歌手 + 专辑」的正在播放页。
// qrc 传 testQRCXML 时等逐字歌词就位（菜单的歌词大小行要有歌词才出现）；
// 传 "" 则是无歌词的场景。
func npMenuApp(t *testing.T, qrc string) (*App, *player.Player, *ui.Tester) {
	t.Helper()
	p := player.New(npBackend{qrc: qrc}, loadEngine{}, &nullPrefs{})
	p.PlayList([]player.Song{{
		Mid: "m1", Name: "晴天", Title: "晴天", Artists: "周杰伦 · 方文山",
		Album: "叶惠美", AlbumMid: "al1", AlbumPmid: "004NclXP3Equ1W", Interval: 269,
		Singers: []player.Singer{
			{Mid: "s1", Name: "周杰伦"},
			{Mid: "s2", Name: "方文山"},
		},
	}}, 0)
	if qrc != "" {
		deadline := time.Now().Add(3 * time.Second)
		for {
			if lines, st := p.LyricLines(); st == "ok" && len(lines) > 0 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("假歌词未就绪")
			}
			time.Sleep(2 * time.Millisecond)
		}
	}

	// 封面预置纯色块，免得 CoverCache 真去拉图。
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 255, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("生成封面失败：%v", err)
	}
	covers := NewCoverCache()
	for _, size := range []int{300, 500} {
		covers.PutRaw(coverURL("004NclXP3Equ1W", "al1", size), buf.Bytes())
	}

	app := &App{
		PL:            p,
		API:           backend.NewClient("http://127.0.0.1:1"),
		Conf:          conf.Open(t.TempDir()),
		Router:        ui.NewRouter("/daily"),
		Covers:        covers,
		npOpen:        ui.NewSignal(true),
		probedMid:     "m1", // 跳过封面取色：否则会异步拉图并改强调色
		daily:         songListState{loaded: true},
		singers:       map[string]*singerState{},
		albums:        map[string]*albumState{},
		playlist:      map[int64]*playlistState{},
		lastLyricLine: -2,
	}
	app.initSignals()
	tester := ui.NewTester(app.View, testWinW, testWinH)
	// 开门动画（上滑 + 淡入）落定再交互，否则按钮还在移动中，点不准。
	tester.Advance(450 * time.Millisecond)
	tester.Frame()
	return app, p, tester
}

// reopenNP 重新打开正在播放页并等动画落定（跳转后浮层/页面都被收起）。
func reopenNP(t *testing.T, app *App, tester *ui.Tester) {
	t.Helper()
	app.npOpen.Set(true)
	tester.Frame()
	tester.Advance(450 * time.Millisecond)
	tester.Frame()
}

// clickNP 打开 ⋮ 菜单后点一项。
func clickNP(t *testing.T, app *App, tester *ui.Tester, item string) {
	t.Helper()
	if err := tester.Click("更多操作"); err != nil {
		t.Fatalf("打不开 ⋮ 菜单：%v", err)
	}
	tester.Frame()
	if !app.npMoreOpen.Get() {
		t.Fatal("⋮ 菜单没开")
	}
	if err := tester.Click(item); err != nil {
		t.Fatalf("点不到菜单项 %q：%v", item, err)
	}
	tester.Frame()
}

// ===== ⋮ 菜单 =====

// TestNowPlayingMoreMenuStructure 钉住菜单结构（对齐主项目 np-menu）：
// 同名搜索 / 跳转歌手（多歌手收进次级菜单）/ 跳转专辑 / 翻译 / 歌词大小 /
// 歌词延迟。旧 ContextMenu 的「显示翻译」与平铺的「跳转歌手：xxx」不得回来。
func TestNowPlayingMoreMenuStructure(t *testing.T) {
	app, _, tester := npMenuApp(t, testQRCXML)

	if err := tester.Click("更多操作"); err != nil {
		t.Fatalf("点不到 ⋮ 按钮：%v", err)
	}
	tester.Frame()
	if !app.npMoreOpen.Get() {
		t.Fatal("⋮ 菜单没开")
	}
	for _, want := range []string{
		"同名搜索", "跳转歌手", "跳转专辑", "翻译", "歌词大小", "100%", "歌词延迟", "0.0s",
	} {
		if !tester.HasText(want) {
			t.Errorf("菜单缺少 %q", want)
		}
	}
	if tester.HasText("跳转歌手：") {
		t.Errorf("多歌手应进次级菜单，不该在一级菜单平铺：%v", tester.Texts())
	}
	if tester.HasText("显示翻译") {
		t.Error("旧右键菜单的「显示翻译」不该回来")
	}
	if tester.HasText("无损 SQ") {
		t.Error("⋮ 菜单里混进了音质切换菜单的内容")
	}

	// 点「跳转歌手」打开次级菜单，列出各歌手；关掉主菜单后子菜单也一起收回。
	if err := tester.Click("跳转歌手"); err != nil {
		t.Fatalf("点不到「跳转歌手」：%v", err)
	}
	tester.Frame()
	if !app.npSingerOpen.Get() {
		t.Fatal("「跳转歌手」次级菜单没打开")
	}
	for _, name := range []string{"周杰伦", "方文山"} {
		if _, ok := tester.Find(name); !ok {
			t.Errorf("次级菜单缺少歌手 %q", name)
		}
	}
	app.npMoreOpen.Set(false)
	tester.Frame()
	tester.Frame()
	if app.npSingerOpen.Get() {
		t.Error("主菜单关闭后次级菜单仍开着")
	}
}

// TestNowPlayingMoreMenuNoLyricsHidesSizeRow：没有歌词就没有「歌词大小」行
// （调了也没东西可调）。
func TestNowPlayingMoreMenuNoLyricsHidesSizeRow(t *testing.T) {
	_, _, tester := npMenuApp(t, "")

	if err := tester.Click("更多操作"); err != nil {
		t.Fatalf("点不到 ⋮ 按钮：%v", err)
	}
	tester.Frame()
	if tester.HasText("歌词大小") {
		t.Error("无歌词时不该出现「歌词大小」行")
	}
	if !tester.HasText("翻译") {
		t.Error("翻译开关行应该照旧在")
	}
}

// TestNowPlayingMoreMenuJumps 钉住三组跳转：跳转前收起正在播放页（它盖在
// 路由页上面，不收起换了路由也看不见），浮层状态一并复位。多歌手的
// 「跳转歌手」经次级菜单选具体歌手。
func TestNowPlayingMoreMenuJumps(t *testing.T) {
	app, _, tester := npMenuApp(t, testQRCXML)
	// 目标页预置成已加载：跳转不该触发网络请求（测试后端必然拒连，
	// 回填协程会跟后续帧抢状态）。
	app.search.kw = "晴天"
	seedSinger(app)
	app.singers["s2"] = &singerState{loaded: true, name: "方文山"}
	seedAlbum(app)

	clickNP(t, app, tester, "同名搜索")
	if got := app.Router.Path(); got != "/search" {
		t.Errorf("同名搜索后 path = %q，期望 /search", got)
	}
	if got := app.Router.Query("kw"); got != "晴天" {
		t.Errorf("同名搜索 kw = %q，期望 晴天", got)
	}
	if app.npOpen.Get() || app.npMoreOpen.Get() {
		t.Error("跳转前应把正在播放页与菜单都收起")
	}

	reopenNP(t, app, tester)
	clickNP(t, app, tester, "跳转歌手")
	if !app.npSingerOpen.Get() {
		t.Fatal("「跳转歌手」次级菜单没打开")
	}
	if err := tester.Click("方文山"); err != nil {
		t.Fatalf("点不到次级菜单里的「方文山」：%v", err)
	}
	tester.Frame()
	if got := app.Router.Path(); got != "/singer/s2" {
		t.Errorf("跳转歌手后 path = %q，期望 /singer/s2", got)
	}
	if got := app.Router.Query("name"); got != "方文山" {
		t.Errorf("跳转歌手 name = %q，期望 方文山", got)
	}
	if app.npSingerOpen.Get() {
		t.Error("跳转后次级菜单应收起")
	}

	reopenNP(t, app, tester)
	clickNP(t, app, tester, "跳转专辑")
	if got := app.Router.Path(); got != "/album/al1" {
		t.Errorf("跳转专辑后 path = %q，期望 /album/al1", got)
	}
	if got := app.Router.Query("name"); got != "叶惠美" {
		t.Errorf("跳转专辑 name = %q，期望 叶惠美", got)
	}
}

// TestNowPlayingMoreMenuTranslation 辅助行三档互斥：翻译、音译、关闭。
func TestNowPlayingMoreMenuTranslation(t *testing.T) {
	_, p, tester := npMenuApp(t, testQRCXML)

	if err := tester.Click("更多操作"); err != nil {
		t.Fatalf("点不到 ⋮ 按钮：%v", err)
	}
	tester.Frame()
	if err := tester.Click("翻译"); err != nil {
		t.Fatalf("点不到翻译按钮：%v", err)
	}
	tester.Frame()
	if got := p.LyricAuxMode(); got != "translation" {
		t.Errorf("点翻译后 mode=%q，期望 translation", got)
	}
	if err := tester.Click("音译"); err != nil {
		t.Fatalf("点不到音译按钮：%v", err)
	}
	tester.Frame()
	if got := p.LyricAuxMode(); got != "romanization" {
		t.Errorf("点音译后 mode=%q，期望 romanization", got)
	}
	if err := tester.Click("关闭"); err != nil {
		t.Fatalf("点不到关闭按钮：%v", err)
	}
	tester.Frame()
	if got := p.LyricAuxMode(); got != "off" {
		t.Errorf("点关闭后 mode=%q，期望 off", got)
	}
}

// TestNowPlayingMoreMenuLyricSize 歌词大小步进写 Style.LyricScale（整数百分比），
// 读数跟着走，到顶/到底不再动。
func TestNowPlayingMoreMenuLyricSize(t *testing.T) {
	app, _, tester := npMenuApp(t, testQRCXML)

	if err := tester.Click("更多操作"); err != nil {
		t.Fatalf("点不到 ⋮ 按钮：%v", err)
	}
	tester.Frame()
	r, ok := tester.Find("歌词大小调节")
	if !ok {
		t.Fatal("找不到歌词大小步进器")
	}
	up := func() {
		tester.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H*0.25})
		tester.Frame()
	}
	down := func() {
		tester.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H*0.75})
		tester.Frame()
	}

	up()
	if !tester.HasText("110%") {
		t.Errorf("放大一档后读数应为 110%%，帧内文本：%v", tester.Texts())
	}
	if got := app.Conf.Float("Style.LyricScale", 0); got != 110 {
		t.Errorf("Style.LyricScale = %v，期望 110", got)
	}
	down()
	down()
	if !tester.HasText("90%") {
		t.Errorf("缩小两档后读数应为 90%%，帧内文本：%v", tester.Texts())
	}
	// 一路放大到顶：0.7–1.5 的上界是 150%。
	for range 8 {
		up()
	}
	if !tester.HasText("150%") {
		t.Errorf("读数应停在 150%%，帧内文本：%v", tester.Texts())
	}
	if got := app.Conf.Float("Style.LyricScale", 0); got != 150 {
		t.Errorf("Style.LyricScale = %v，期望封顶 150", got)
	}
}

// TestNowPlayingMoreMenuLyricSizeAppliesAtOnce 守「正在播放页的歌词大小调节
// 不即时生效」。
//
// 病根：歌词字号是建行时按 Style.LyricScale 算死的（lyricColumnLine），而步进
// 器改完值没有任何重建——真实窗口空闲时不逐帧重绘，歌词行就一直停在旧字号。
// Tester 每帧强制整树重建，会把这条掩盖，所以用窗口口径（frameLoopOff）跑。
//
// 修法是让歌词列的局部 Dynamic 订阅缩放信号（npLyricPane），只重建这一块：
// 整页重建会把按住的步进器换掉，按住连发当场断掉（见下一条测试）。
func TestNowPlayingMoreMenuLyricSizeAppliesAtOnce(t *testing.T) {
	app, _, tester := npMenuApp(t, testQRCXML)
	windowMode(app)

	if err := tester.Click("更多操作"); err != nil {
		t.Fatalf("打不开 ⋮ 菜单：%v", err)
	}
	r, ok := tester.Find("歌词大小调节")
	if !ok {
		t.Fatal("找不到歌词大小步进器")
	}
	before := mustFind(t, tester, "第二年")

	tester.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H*0.25})

	if got := app.Conf.Float("Style.LyricScale", 0); got != 110 {
		t.Fatalf("Style.LyricScale = %v，期望 110", got)
	}
	if !tester.HasText("110%") {
		t.Errorf("读数没跟着步进走；帧内文本：%v", tester.Texts())
	}
	after := mustFind(t, tester, "第二年")
	if after.H <= before.H+0.5 {
		t.Fatalf("放大一档后歌词行高没变（%.1f → %.1f）：字号改动没有落到界面上", before.H, after.H)
	}
	if !app.npMoreOpen.Get() {
		t.Error("调字号把 ⋮ 菜单关掉了")
	}
}

// TestNowPlayingMoreMenuLyricSizeHoldKeepsRepeating 守住「调字号不能整页重建」：
// 步进器一按下就改值，按住还会连发，整页重建会把按住的节点换掉、连发当场
// 断掉（AGENTS.md「按压期间不重建」）。
func TestNowPlayingMoreMenuLyricSizeHoldKeepsRepeating(t *testing.T) {
	app, _, tester := npMenuApp(t, testQRCXML)
	windowMode(app)

	if err := tester.Click("更多操作"); err != nil {
		t.Fatalf("打不开 ⋮ 菜单：%v", err)
	}
	// 先让开场那批异步回填（封面/模糊底/跟随落定）自己重建完：它们与字号无关，
	// 却会整页重建，撞上按住的步进器——那不是这条测试要守的东西。
	tester.Advance(600 * time.Millisecond)
	r, ok := tester.Find("歌词大小调节")
	if !ok {
		t.Fatal("找不到歌词大小步进器")
	}
	p := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H*0.25}
	frame := app.frame.Peek()

	tester.PressButton(p, 0, 1)
	tester.Advance(900 * time.Millisecond)

	if got := app.Conf.Float("Style.LyricScale", 100); got <= 110 {
		t.Fatalf("按住 900ms 后 Style.LyricScale = %v：连发被重建打断了", got)
	}
	if app.frame.Peek() != frame {
		t.Fatalf("按住期间整页重建了（frame %d → %d）：按住的步进器会被换掉", frame, app.frame.Peek())
	}
	tester.ReleaseButton(p, 0)
}

// ===== 音质胶囊：只读音频流信息浮窗 =====

// TestNowPlayingQualityInfoRows 缓存命中：浮窗直接给参数行 + 档位徽标，
// 并且是只读的——切档菜单（各音质档位）不得出现。
func TestNowPlayingQualityInfoRows(t *testing.T) {
	app, _, tester := npMenuApp(t, testQRCXML)
	app.npQInfo.seed("test://stream", &streaminfo.Info{
		Codec: "FLAC", SampleRate: 48000, BitDepth: 24, Bitrate: 1411, Channels: 2,
	})

	if err := tester.Click("音质"); err != nil {
		t.Fatalf("点不到音质胶囊：%v", err)
	}
	tester.Frame()
	if !app.npQInfoOpen.Get() {
		t.Fatal("音质胶囊浮窗没开")
	}
	if app.qualityOpen.Get() {
		t.Error("音质胶囊浮窗不该动播放条的切档状态")
	}
	if tester.HasText("无损 SQ") {
		t.Error("音质胶囊浮窗里不该出现音质切换项")
	}
	for _, want := range []string{
		"音频流信息", "FLAC", "编码格式", "48 kHz", "24 bit", "1411 kbps", "2（立体声）",
	} {
		if !tester.HasText(want) {
			t.Errorf("流信息浮窗缺少 %q", want)
		}
	}
}

// TestNowPlayingQualityInfoPending 没缓存：先「探测中…」，探测回来落参数行。
func TestNowPlayingQualityInfoPending(t *testing.T) {
	_, _, tester := npMenuApp(t, testQRCXML)

	release := make(chan struct{})
	called := make(chan struct{})
	var once sync.Once
	old := streamFetch
	streamFetch = func(string, int64, float64) *streaminfo.Info {
		once.Do(func() { close(called) })
		<-release
		return &streaminfo.Info{Codec: "MP3", SampleRate: 44100, Bitrate: 320, Channels: 2}
	}
	t.Cleanup(func() {
		streamFetch = old
		select {
		case <-release:
		default:
			close(release)
		}
	})

	if err := tester.Click("音质"); err != nil {
		t.Fatalf("点不到音质胶囊：%v", err)
	}
	tester.Frame()
	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("流参数探测没跑起来")
	}
	if !tester.HasText("探测中…") {
		t.Error("探测未完成时应显示「探测中…」")
	}
	if tester.HasText("编码格式") {
		t.Error("探测中不该已有参数行")
	}

	close(release)
	deadline := time.Now().Add(2 * time.Second)
	for !tester.HasText("编码格式") {
		if time.Now().After(deadline) {
			t.Fatalf("探测完成后参数行没出来，帧内文本：%v", tester.Texts())
		}
		time.Sleep(5 * time.Millisecond)
		tester.Frame()
	}
	if !tester.HasText("44.1 kHz") || !tester.HasText("320 kbps") {
		t.Errorf("参数行不对，帧内文本：%v", tester.Texts())
	}
}

// TestNowPlayingQualityInfoUnavailable 探测不出东西（未知容器/取不到头）：
// 流信息不可用。
func TestNowPlayingQualityInfoUnavailable(t *testing.T) {
	app, _, tester := npMenuApp(t, testQRCXML)
	app.npQInfo.seed("test://stream", nil)

	if err := tester.Click("音质"); err != nil {
		t.Fatalf("点不到音质胶囊：%v", err)
	}
	tester.Frame()
	if !tester.HasText("流信息不可用") {
		t.Errorf("探测失败应显示「流信息不可用」，帧内文本：%v", tester.Texts())
	}
}

// TestNowPlayingQualityPillIndependentFromPlayerBar 守住「正在播放页的音质胶囊
// 与播放控制条互相独立」：正在播放页只展示流参数，切档仍只在播放条上。
func TestNowPlayingQualityPillIndependentFromPlayerBar(t *testing.T) {
	app, _, tester := npMenuApp(t, testQRCXML)
	app.npQInfo.seed("test://stream", nil)

	// 正在播放页：开的是流信息浮窗，播放条的切档状态不该动。
	if err := tester.Click("音质"); err != nil {
		t.Fatalf("点不到正在播放页的音质胶囊：%v", err)
	}
	tester.Frame()
	if !app.npQInfoOpen.Get() || app.qualityOpen.Get() {
		t.Fatalf("npQInfoOpen=%v qualityOpen=%v，两套状态应互不联动", app.npQInfoOpen.Get(), app.qualityOpen.Get())
	}
	if !tester.HasText("音频流信息") {
		t.Error("正在播放页的音质胶囊应弹出音频流信息浮窗")
	}
	if tester.HasText("无损 SQ") {
		t.Error("切档菜单不该被带到正在播放页")
	}

	// 收起正在播放页后，播放条胶囊照旧弹切档菜单，且不带出流信息浮窗。
	app.npOpen.Set(false)
	app.npQInfoOpen.Set(false)
	tester.Frame()
	tester.Advance(450 * time.Millisecond) // 等退场动画把浮层摘掉
	tester.Frame()
	if err := tester.Click("FLAC"); err != nil {
		t.Fatalf("点不到播放条的音质胶囊：%v", err)
	}
	tester.Frame()
	if !app.qualityOpen.Get() {
		t.Error("播放条胶囊应打开切档菜单")
	}
	if app.npQInfoOpen.Get() {
		t.Error("播放条胶囊不该动正在播放页浮窗的状态")
	}
	if !tester.HasText("FLAC 无损") {
		t.Error("播放条胶囊应弹出切档菜单")
	}
	if tester.HasText("音频流信息") {
		t.Error("播放条的切档菜单里不该出现流信息浮窗")
	}
}

// TestNowPlayingMoreMenuLyricDelay 歌词延迟行：−/+ 按 0.1s 步进、读数带符号、
// 点读数归零；按歌曲独立记录，并能在新的 App 上从磁盘恢复。
func TestNowPlayingMoreMenuLyricDelay(t *testing.T) {
	app, p, tester := npMenuApp(t, testQRCXML)
	cur, _ := p.Current()

	if err := tester.Click("更多操作"); err != nil {
		t.Fatalf("打不开 ⋮ 菜单：%v", err)
	}
	tester.Frame()
	if !tester.HasText("歌词延迟") {
		t.Fatalf("菜单缺少「歌词延迟」行；当前帧文本：%v", tester.Texts())
	}
	inc := func() {
		if err := tester.Click("歌词延后 0.1 秒"); err != nil {
			t.Fatalf("点不到延后按钮：%v", err)
		}
		tester.Frame()
	}
	dec := func() {
		if err := tester.Click("歌词提前 0.1 秒"); err != nil {
			t.Fatalf("点不到提前按钮：%v", err)
		}
		tester.Frame()
	}

	inc()
	inc()
	if got := app.lyricDelayMs(cur); got != 200 {
		t.Fatalf("两次延后后 delay = %d ms，期望 200", got)
	}
	if !tester.HasText("+0.2s") {
		t.Errorf("读数应为 +0.2s；当前帧文本：%v", tester.Texts())
	}
	if !app.npMoreOpen.Get() {
		t.Error("调歌词延迟把 ⋮ 菜单关掉了")
	}

	// 落盘到配置目录的独立文件，而不是写进 quaver-astra.json。
	if b, err := os.ReadFile(filepath.Join(app.Conf.Dir(), lyricDelayFile)); err != nil {
		t.Errorf("歌词延迟没有落盘：%v", err)
	} else if !strings.Contains(string(b), "200") {
		t.Errorf("落盘内容 %q 缺少延迟值 200", b)
	}
	fresh := &App{Conf: conf.Open(app.Conf.Dir())}
	if got := fresh.lyricDelayMs(cur); got != 200 {
		t.Errorf("重启后 delay = %d ms，期望从磁盘恢复 200", got)
	}

	if err := tester.Click("重置歌词延迟"); err != nil {
		t.Fatalf("点不到读数归零按钮：%v", err)
	}
	tester.Frame()
	if got := app.lyricDelayMs(cur); got != 0 {
		t.Errorf("归零后 delay = %d ms，期望 0", got)
	}
	if !tester.HasText("0.0s") {
		t.Errorf("读数应为 0.0s；当前帧文本：%v", tester.Texts())
	}

	dec()
	if got := app.lyricDelayMs(cur); got != -100 {
		t.Errorf("提前一档后 delay = %d ms，期望 -100", got)
	}
	if !tester.HasText("-0.1s") {
		t.Errorf("读数应为 -0.1s；当前帧文本：%v", tester.Texts())
	}
}

// TestLyricDelayPerSongAndBounds：延迟按歌曲独立记录（另一首从 0 开始），
// 并夹在 ±10s 内、对齐 0.1s 一档。
func TestLyricDelayPerSongAndBounds(t *testing.T) {
	dir := t.TempDir()
	app := &App{Conf: conf.Open(dir)}
	s1 := player.Song{Mid: "m1"}
	s2 := player.Song{Mid: "m2"}

	app.setLyricDelayMs(s1, 300)
	if got := app.lyricDelayMs(s1); got != 300 {
		t.Fatalf("m1 delay = %d，期望 300", got)
	}
	if got := app.lyricDelayMs(s2); got != 0 {
		t.Errorf("m2 的 delay = %d，另一首歌应仍为 0", got)
	}
	// 新 App 从同一目录恢复；清掉 m1 后文件里的条目也删掉。
	app2 := &App{Conf: conf.Open(dir)}
	if got := app2.lyricDelayMs(s1); got != 300 {
		t.Errorf("新实例恢复 m1 delay = %d，期望 300", got)
	}
	app2.setLyricDelayMs(s1, 0)
	app3 := &App{Conf: conf.Open(dir)}
	if got := app3.lyricDelayMs(s1); got != 0 {
		t.Errorf("归零落盘后新实例 delay = %d，期望 0", got)
	}

	app.setLyricDelayMs(s2, 99_999)
	if got := app.lyricDelayMs(s2); got != lyricDelayLimit {
		t.Errorf("上界钳制 = %d，期望 %d", got, lyricDelayLimit)
	}
	app.setLyricDelayMs(s2, -99_999)
	if got := app.lyricDelayMs(s2); got != -lyricDelayLimit {
		t.Errorf("下界钳制 = %d，期望 -%d", got, -lyricDelayLimit)
	}
	// 0.1s 粒度：250ms 归到最近的 0.1s（300ms）。
	app.setLyricDelayMs(s2, 250)
	if got := app.lyricDelayMs(s2); got != 300 {
		t.Errorf("粒度对齐 = %d，期望 300", got)
	}
	if got := fmtLyricDelay(0); got != "0.0s" {
		t.Errorf("fmtLyricDelay(0) = %q", got)
	}
	if got := fmtLyricDelay(1500); got != "+1.5s" {
		t.Errorf("fmtLyricDelay(1500) = %q", got)
	}
	if got := fmtLyricDelay(-500); got != "-0.5s" {
		t.Errorf("fmtLyricDelay(-500) = %q", got)
	}
}
