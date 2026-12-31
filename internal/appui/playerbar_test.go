package appui

import (
	"image/color"
	"slices"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/conf"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestPlayerBarProgressSpansWholeBar 是「整个控制条即进度条」的回归保护：
// 滑块就是整条播放条，不再是一条贴在窗口边缘、容易被裁掉的细轨。
func TestPlayerBarProgressSpansWholeBar(t *testing.T) {
	_, tester := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})
	tester.Advance(450 * time.Millisecond)
	tester.Frame()

	r, ok := tester.Find("播放进度")
	if !ok {
		t.Fatalf("seek rail not found; texts: %v", tester.Texts())
	}
	if r.H < barH-1 {
		t.Errorf("progress surface height = %.1f, want the whole %.0fpx control bar", r.H, barH)
	}
	if r.W < testWinW-2 {
		t.Errorf("progress surface width = %.1f, want the full window width %d", r.W, testWinW)
	}
}

func TestSeekFracSnapsToExactEndpoints(t *testing.T) {
	for _, tc := range []struct {
		x    float32
		want float32
	}{
		{-20, 0},
		{0, 0},
		{9, 0},
		{20, 0.02},
		{500, 0.5},
		{990, 1},
		{1000, 1},
		{1200, 1},
	} {
		if got := seekFracAt(tc.x, 1000); got != tc.want {
			t.Errorf("seekFracAt(%v, 1000) = %v, want %v", tc.x, got, tc.want)
		}
	}
	if got := seekFracAt(5, 0); got != 0 {
		t.Errorf("zero-width rail should seek to 0, got %v", got)
	}
}

func TestQualityLabelDefaultsToAuto(t *testing.T) {
	if got := qualityLabel("", false); got != "自动" {
		t.Fatalf("empty quality label = %q, want 自动", got)
	}
}

// closeNPBar 收起正在播放页并等开合动画落定：页面打开时播放条左侧是
// 页面动作排，歌曲信息区的右键菜单要在常驻形态下测。
func closeNPBar(t *testing.T, app *App, tester *ui.Tester) {
	t.Helper()
	app.npOpen.Set(false)
	tester.Advance(450 * time.Millisecond)
	tester.Frame()
}

// TestPlayerBarTrackMenuStructure 钉住播放条歌曲信息区的右键菜单：
// 跳转歌手（多歌手用子菜单）/ 跳转专辑 / 同名搜索，末尾再接打开评论与
// 与歌曲行同款的「添加到歌单」。
func TestPlayerBarTrackMenuStructure(t *testing.T) {
	app, _, tester := npMenuApp(t, "")
	closeNPBar(t, app, tester)
	if err := tester.RightClick("正在播放"); err != nil {
		t.Fatalf("右键播放条歌曲信息区失败：%v", err)
	}
	want := []string{"跳转歌手", "跳转专辑", "同名搜索", "-", "打开评论", "添加到歌单"}
	if got := tester.Menu(); !slices.Equal(got, want) {
		t.Fatalf("右键菜单 = %v，期望 %v", got, want)
	}
	tester.CloseMenu()
}

// TestPlayerBarTrackMenuJumps 三组跳转落到对应路由，并先收起正在播放页
// （它是盖在内容区上的常驻浮层，只换路由仍会盖住目标页）。
func TestPlayerBarTrackMenuJumps(t *testing.T) {
	app, _, tester := npMenuApp(t, "")
	closeNPBar(t, app, tester)
	seedSinger(app)
	app.singers["s2"] = &singerState{loaded: true, name: "方文山"}
	seedAlbum(app)
	app.search.kw = "晴天"

	if err := tester.RightClick("正在播放"); err != nil {
		t.Fatalf("右键播放条歌曲信息区失败：%v", err)
	}
	if err := tester.ChooseMenuItem("跳转歌手", "方文山"); err != nil {
		t.Fatalf("选择子菜单歌手失败：%v", err)
	}
	tester.Frame()
	if got := app.Router.Path(); got != "/singer/s2" {
		t.Errorf("跳转歌手后 path = %q，期望 /singer/s2", got)
	}
	if got := app.Router.Query("name"); got != "方文山" {
		t.Errorf("跳转歌手 name = %q，期望 方文山", got)
	}
	if app.npOpen.Get() {
		t.Error("跳转前应收起正在播放页")
	}

	reopenNP(t, app, tester)
	closeNPBar(t, app, tester)
	if err := tester.RightClick("正在播放"); err != nil {
		t.Fatalf("右键播放条歌曲信息区失败：%v", err)
	}
	if err := tester.ChooseMenuItem("跳转专辑"); err != nil {
		t.Fatalf("选择跳转专辑失败：%v", err)
	}
	tester.Frame()
	if got := app.Router.Path(); got != "/album/al1" {
		t.Errorf("跳转专辑后 path = %q，期望 /album/al1", got)
	}

	reopenNP(t, app, tester)
	closeNPBar(t, app, tester)
	if err := tester.RightClick("正在播放"); err != nil {
		t.Fatalf("右键播放条歌曲信息区失败：%v", err)
	}
	if err := tester.ChooseMenuItem("同名搜索"); err != nil {
		t.Fatalf("选择同名搜索失败：%v", err)
	}
	tester.Frame()
	if got := app.Router.Path(); got != "/search" {
		t.Errorf("同名搜索后 path = %q，期望 /search", got)
	}
	if got := app.Router.Query("kw"); got != "晴天" {
		t.Errorf("同名搜索 kw = %q，期望 晴天", got)
	}
}

// TestPlayerBarTrackMenuSingleSinger 单歌手时直接给菜单项，不套子菜单。
func TestPlayerBarTrackMenuSingleSinger(t *testing.T) {
	app, p, tester := npMenuApp(t, "")
	closeNPBar(t, app, tester)
	seedSinger(app)
	p.PlayList([]player.Song{{
		Mid: "m1", Name: "晴天", Artists: "周杰伦", Album: "叶惠美",
		AlbumMid: "al1", Interval: 269,
		Singers: []player.Singer{{Mid: "s1", Name: "周杰伦"}},
	}}, 0)
	tester.Frame()

	if err := tester.RightClick("正在播放"); err != nil {
		t.Fatalf("右键播放条歌曲信息区失败：%v", err)
	}
	if err := tester.ChooseMenuItem("跳转歌手"); err != nil {
		t.Fatalf("单歌手应可直接选择「跳转歌手」：%v", err)
	}
	tester.Frame()
	if got := app.Router.Path(); got != "/singer/s1" {
		t.Errorf("跳转歌手后 path = %q，期望 /singer/s1", got)
	}
}

// TestQualityLabelAtmos2IsPremium 钉住 atmos2 的展示名：它对应 QQ 音乐的
// 「臻品音质 2.0」（Q000），不是 5.1/7.1 全景声，播放条不能缩写成「全景声」。
func TestQualityLabelAtmos2IsPremium(t *testing.T) {
	if got := qualityLabel("atmos2", false); got != "臻品2.0" {
		t.Fatalf("atmos2 label = %q, want 臻品2.0", got)
	}
}

// TestPlayerBarDragPastWindowEdges 守住「拖出窗口也能到 0 和结尾」：
// 指针越过窗口左右边界时，位置仍要按越界坐标夹到两端，而不是停在
// 最后一次窗口内的采样值上。
func TestPlayerBarDragPastWindowEdges(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})
	tester.Advance(450 * time.Millisecond)
	tester.Frame()

	r, ok := tester.Find("播放进度")
	if !ok {
		t.Fatalf("seek rail not found; texts: %v", tester.Texts())
	}
	y := r.Y + r.H/2

	tester.PressButton(ui.Point{X: r.X + r.W*0.30, Y: y}, 0, 1)
	tester.MoveTo(ui.Point{X: r.X - 60, Y: y})
	tester.ReleaseButton(ui.Point{X: r.X - 60, Y: y}, 0)
	tester.Frame()
	if app.seekDragging.Load() {
		t.Fatal("拖出左边界后 seek 没有结束")
	}
	if app.seekFrac != 0 {
		t.Fatalf("拖出左边界 seek fraction = %v，期望 0", app.seekFrac)
	}

	tester.PressButton(ui.Point{X: r.X + r.W*0.70, Y: y}, 0, 1)
	tester.MoveTo(ui.Point{X: r.X + r.W + 60, Y: y})
	tester.ReleaseButton(ui.Point{X: r.X + r.W + 60, Y: y}, 0)
	tester.Frame()
	if app.seekFrac != 1 {
		t.Fatalf("拖出右边界 seek fraction = %v，期望 1", app.seekFrac)
	}
}

// TestPlayerBarCanDragToZero is the regression guard for issue #1. A drag
// that begins on the bar itself must keep receiving moves after it crosses
// the cover and transport buttons; otherwise it loses pressed and cannot
// reach 0:00. The outer 10px still snaps to exact endpoints.
func TestPlayerBarCanDragToZero(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})
	tester.Advance(450 * time.Millisecond)
	tester.Frame()

	r, ok := tester.Find("播放进度")
	if !ok {
		t.Fatalf("seek rail not found; texts: %v", tester.Texts())
	}
	y := r.Y + r.H/2
	// Start in the empty part of the centre column, then drag left across
	// the cover, the favourite button and the transport controls.
	tester.PressButton(ui.Point{X: r.X + r.W*0.30, Y: y}, 0, 1)
	tester.Frame()
	tester.MoveTo(ui.Point{X: r.X + 2, Y: y})
	tester.Frame()
	tester.ReleaseButton(ui.Point{X: r.X + 2, Y: y}, 0)
	tester.Frame()

	if app.seekDragging.Load() {
		t.Fatal("seek drag did not finish")
	}
	if app.seekFrac != 0 {
		t.Fatalf("seek fraction = %v, want exact 0", app.seekFrac)
	}

	tester.PressButton(ui.Point{X: r.X + r.W*0.70, Y: y}, 0, 1)
	tester.Frame()
	tester.MoveTo(ui.Point{X: r.X + r.W - 2, Y: y})
	tester.Frame()
	tester.ReleaseButton(ui.Point{X: r.X + r.W - 2, Y: y}, 0)
	tester.Frame()
	if app.seekFrac != 1 {
		t.Fatalf("seek fraction at right edge = %v, want exact 1", app.seekFrac)
	}
}

// TestPlayerBarControlsStillWork 守住整条 bar 变成 slider 后按钮仍然可点：
// 按下按钮时手势必须留给按钮，而不是被全条 seek 面吃掉。
func TestPlayerBarControlsStillWork(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})
	tester.Advance(450 * time.Millisecond)
	tester.Frame()
	beforeSeek := app.seekFrac
	if err := tester.Click("播放队列"); err != nil {
		t.Fatalf("点不到队列按钮：%v", err)
	}
	tester.Frame()
	if !app.npQueue {
		t.Fatal("点击队列按钮被整条 seek 面吃掉了")
	}
	if app.seekFrac != beforeSeek {
		t.Fatal("点击控件不应同时触发整条 seek")
	}
}

// TestPlayerBarProgressFillUsesFullHeight 守住视觉还原：已播放部分的底色
// 必须铺满控制条高度，而不是只在中部画一条细线。
func TestPlayerBarProgressFillUsesFullHeight(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})
	tester.Advance(450 * time.Millisecond)
	app.seekDragging.Store(true)
	app.seekFrac = 0.5
	tester.Frame()
	r, ok := tester.Find("播放进度")
	if !ok {
		t.Fatalf("seek surface not found; texts: %v", tester.Texts())
	}
	img := tester.Image()
	if img == nil {
		t.Fatal("无法取得渲染结果")
	}
	filled := at(img, int(r.X+80), int(r.Y+4))
	empty := at(img, int(r.X+r.W-80), int(r.Y+4))
	if absDiff(int(filled.R), int(empty.R))+absDiff(int(filled.G), int(empty.G))+absDiff(int(filled.B), int(empty.B)) < 15 {
		t.Fatalf("progress fill not visible across bar height: filled=%v empty=%v", filled, empty)
	}
}

// TestVolumePopoverFollowsPlayerVolume：音量浮窗打开时对齐播放器真实
// 音量；外部（静音/快捷键/系统媒体中心）改动后，百分比文本跟着信号更新，
// 而不是停在打开时的旧值。
func TestVolumePopoverFollowsPlayerVolume(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})
	tester.Advance(450 * time.Millisecond)
	app.PL.SetVolume(0.42)

	if err := tester.Click("音量"); err != nil {
		t.Fatalf("点不到音量按钮：%v", err)
	}
	tester.Frame()
	if !tester.HasText("42%") {
		t.Fatalf("打开音量浮窗后应显示 42%%；当前文本：%v", tester.Texts())
	}

	app.PL.SetVolume(0.7)
	app.onTick()
	tester.Frame()
	if !tester.HasText("70%") {
		t.Fatalf("播放器音量变化后浮窗应显示 70%%；当前文本：%v", tester.Texts())
	}
}

// TestPlayerBarBackgroundFollowsPureThemes 钉住纯白/纯黑（OLED）模式的
// 播放条底色：整窗纯色时不能还露出默认的暖纸或近黑色带。
func TestPlayerBarBackgroundFollowsPureThemes(t *testing.T) {
	cases := []struct {
		name        string
		dark        bool
		light       string
		darkVariant string
		want        style.Color
	}{
		{"纯白", false, lightPaletteWhite, "", palWhite.card},
		{"纯黑 OLED", true, "", darkPaletteOLED, palOLED.card},
		{"默认浅色", false, "", "", style.Hex("#fbf8f1")},
		{"默认深色", true, "", "", style.Hex("#171c18")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := &App{Conf: conf.Open(t.TempDir())}
			if tc.light != "" {
				app.Conf.Set(lightPaletteKey, tc.light)
			}
			if tc.darkVariant != "" {
				app.Conf.Set(darkPaletteKey, tc.darkVariant)
			}
			got := app.barBg(&ui.Theme{Dark: tc.dark})
			if got != tc.want {
				t.Errorf("播放条底色 = %v，期望 %v", got, tc.want)
			}
		})
	}
}

// TestPlayerBarCursorOnlyWhileSeekDragging 钉住走带控制的光标：
// 用户反馈鼠标只要停在播放条上就变横向拖拽光标，且悬停在按钮上也被污染。
// 病根是 bar 根节点写死了 style.Cursor(style.CursorResizeEW)，导致子控件
// 不设光标时一路继承到它。修法是平时不设光标（默认箭头，子按钮自己的光标
// 优先），只用 style.Pressed(style.Cursor(style.CursorResizeEW)) 在按住
// bar 本体（seekDragging）期间切 ew-resize。这条测试守住：平时箭头、按钮
// 光标不变、按住拖动（含捕获后移出 bar）为 ew-resize、松开恢复。
func TestPlayerBarCursorOnlyWhileSeekDragging(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})
	tester.Advance(450 * time.Millisecond)
	tester.Frame()

	r := mustFind(t, tester, "播放进度")
	// 顶边内侧 4px 不压任何子控件，必落在 bar 本体上。
	blank := ui.Point{X: r.X + r.W*0.5, Y: r.Y + 4}
	tester.MoveTo(ui.Point{X: r.X + 50, Y: r.Y - 80})
	if got := tester.Cursor(); got != style.CursorDefault {
		t.Fatalf("bar 外光标 = %v，期望默认箭头", got)
	}

	tester.MoveTo(blank)
	if got := tester.Cursor(); got != style.CursorDefault {
		t.Fatalf("仅悬停播放条时光标 = %v，期望默认箭头而非拖拽光标", got)
	}

	// 子按钮自己的光标不被 bar 污染。
	btnR := mustFind(t, tester, "播放/暂停")
	tester.MoveTo(btnR.Center())
	btnCursor := tester.Cursor()
	if btnCursor == style.CursorResizeEW {
		t.Fatalf("悬停播放/暂停按钮不应显示横向拖拽光标")
	}
	tester.PressButton(btnR.Center(), 0, 1)
	if app.seekDragging.Load() {
		t.Fatal("按在子按钮上不应进入 seekDragging")
	}
	if got := tester.Cursor(); got != btnCursor {
		t.Fatalf("按下子按钮时光标 = %v，期望保持按钮自身光标 %v", got, btnCursor)
	}
	tester.ReleaseButton(btnR.Center(), 0)

	// 按住 bar 本体开始 seek：光标变 ew-resize，捕获期间移出 bar 也不掉。
	tester.PressButton(blank, 0, 1)
	if !app.seekDragging.Load() {
		t.Fatal("按在播放条空白处应进入 seekDragging")
	}
	if got := tester.Cursor(); got != style.CursorResizeEW {
		t.Fatalf("拖拽中光标 = %v，期望 ew-resize", got)
	}
	tester.MoveTo(ui.Point{X: r.X + r.W*0.8, Y: r.Y - 160})
	if got := tester.Cursor(); got != style.CursorResizeEW {
		t.Fatalf("拖拽捕获移出播放条后光标 = %v，期望仍为 ew-resize", got)
	}

	// 松开恢复箭头（不在拖拽态）。
	tester.ReleaseButton(ui.Point{X: r.X + r.W*0.8, Y: r.Y - 160}, 0)
	tester.Frame()
	if app.seekDragging.Load() {
		t.Fatal("松开后 seekDragging 未结束")
	}
	tester.MoveTo(blank)
	if got := tester.Cursor(); got != style.CursorDefault {
		t.Fatalf("松开并回到播放条后光标 = %v，期望恢复默认箭头", got)
	}
}

// TestPlayerBarHoverBrightensProgressFill 钉住悬停进度提亮提醒：
// 期望鼠标停在走带控制上时进度填充/播放头相对提亮，离开复位，且提亮
// 不能靠 invalidate() 重建视图（否则会杀掉悬停/按下中的子节点）。
// 这条测试断言：悬停 bar 与悬停其子按钮时填充亮度都高于非悬停，离开
// bar 后亮度回落到原水平。
func TestPlayerBarHoverBrightensProgressFill(t *testing.T) {
	eng := &seekEngine{}
	eng.set(60) // 60/269 ≈ 22.3%，前 120px 落在填充区内
	app, tester := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, testQRCXML, "", eng)
	app.PL.SeekTo(60.0 / 269.0)
	tester.Advance(450 * time.Millisecond)
	tester.Frame()

	r := mustFind(t, tester, "播放进度")
	fillW := r.W * float32(app.PL.Position()/app.PL.Duration())
	if fillW < 150 {
		t.Fatalf("填充宽度过小（%.1f），无法稳定采样", fillW)
	}
	meanFill := func() float64 {
		tester.Frame()
		img := tester.Image()
		var sum float64
		var n float64
		// 避开 1px 顶边线（r.Y..r.Y+1）与子控件主体（y ≥ r.Y+14）。
		for y := int(r.Y + 3); y <= int(r.Y+6); y++ {
			for x := int(r.X + 40); x <= int(r.X+120); x++ {
				c := at(img, x, y)
				sum += float64(int(c.R)+int(c.G)+int(c.B)) / 3
				n++
			}
		}
		return sum / n
	}

	outside := ui.Point{X: r.X + 60, Y: r.Y - 100}
	tester.MoveTo(outside)
	baseLum := meanFill()

	// 落在 bar 顶边空白处。
	tester.MoveTo(ui.Point{X: r.X + 60, Y: r.Y + 4})
	if !app.barHover.Load() {
		t.Fatal("指针在播放条上时 barHover 应为 true")
	}
	hoverLum := meanFill()
	if hoverLum <= baseLum+3 {
		t.Fatalf("悬停后进度填充未提亮：非悬停亮度 %.2f，悬停亮度 %.2f", baseLum, hoverLum)
	}

	// 指针移到子按钮（走带键）上时，bar 仍在 hover 链里，提亮应保持。
	btnR := mustFind(t, tester, "播放/暂停")
	tester.MoveTo(btnR.Center())
	if !app.barHover.Load() {
		t.Fatal("指针在走带子控件上时 bar 仍应处于悬停态")
	}
	if got := meanFill(); got <= baseLum+3 {
		t.Fatalf("悬停走带按钮时进度填充未提亮：亮度 %.2f（基线 %.2f）", got, baseLum)
	}

	// 离开播放条后复位。
	tester.MoveTo(outside)
	if app.barHover.Load() {
		t.Fatal("离开播放条后 barHover 应复位为 false")
	}
	if got := meanFill(); got > baseLum+1 {
		t.Fatalf("离开播放条后填充亮度未复位：%.2f（基线 %.2f）", got, baseLum)
	}
}
