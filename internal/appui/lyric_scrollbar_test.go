package appui

import (
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestLyricListHidesScrollbars 守住正在播放页歌词滚动时不出现滚动条。
//
// 用户反馈：歌词滚动时右侧会冒出一条滚动条。歌词是自动跟随滚动的，滚动条
// 只是噪点；而且它一出现就抢走右缘的按压（指针在容器上或拖滑块时都会显示，
// 系统开了「始终显示滚动条」时更是常驻）。修法是给歌词 ScrollView 加
// .Scrollbars(false)：滚动条与命中区都隐藏，但滚轮 / ScrollTo 仍可滚。
//
// 这条测试把系统偏好设成 AlwaysShowScrollbars：如果没关掉滚动条，右缘必现
// 滚动条，从右缘拖一下就会拖动滑块/翻页；关掉后同一位置只是歌词留白，拖拽
// 不再改变偏移。随后再滚一次滚轮，确认滚轮、3 秒静默期与回到当前句都还正常。
func TestLyricListHidesScrollbars(t *testing.T) {
	eng := &seekEngine{pos: 4.5}
	app, tester := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, lyricFollowQRC(40), "", eng)
	app.PL.StartTicker()
	waitLyricIndex(t, app, 3)
	tester.Frame()
	settleLyricFollow(t, app, tester)

	// 窗口口径：拖拽跨帧时不能每帧重建整棵树，否则滚动容器节点被换掉，
	// 测到的就不是滚动条命中区的问题。
	windowMode(app)
	tester.SetPreferences(ui.Preferences{AlwaysShowScrollbars: true, TextScale: 1})
	tester.Frame()

	lr := app.npListRect
	if lr.W <= 0 || lr.H <= 0 {
		t.Fatalf("没量到歌词列表几何：%+v", lr)
	}
	// 从歌词列表右上角（顶部留白，没有歌词行可点）往右下拖：若滚动条可见，
	// 这里会命中滑块或轨道并滚动；隐藏后既没有命中区也没有位移。
	x := lr.X + lr.W - 3
	before := app.npScroll.Y()
	tester.Drag(ui.Point{X: x, Y: lr.Y + 16}, ui.Point{X: x, Y: lr.Y + lr.H - 24})
	if got := app.npScroll.Y(); math.Abs(float64(got-before)) > 0.5 {
		t.Fatalf("拖歌词右缘把偏移从 %.1f 改成了 %.1f：歌词滚动条还在显示并抢按压", before, got)
	}

	// 滚轮仍要能滚，并且照旧进入 3 秒静默期（不自动把列表拽回当前句）。
	tester.MoveTo(ui.Point{X: lr.X + lr.W/2, Y: lr.Y + lr.H/2})
	tester.Frame()
	before = app.npScroll.Y()
	tester.Scroll(ui.Point{X: lr.X + lr.W/2, Y: lr.Y + lr.H/2}, 0, 160)
	tester.Frame()
	if got := app.npScroll.Y(); math.Abs(float64(got-before)) < 0.5 {
		t.Fatalf("隐藏滚动条后滚轮滚不动歌词列表（Y 仍是 %.1f）", got)
	}
	if !app.lyricFollowPaused(time.Now()) {
		t.Fatal("滚过歌词列表后没有进入 3 秒静默期")
	}
	if app.npFollow.active || app.npFollow.pending {
		t.Fatal("滚过歌词列表后跟随动画还在跑：会把用户正在看的歌词拽走")
	}

	// 静默期结束：回到当前句并重新对齐到封面中心，行为与改动前一致。
	leaveLyrics(t, app, tester)
	tester.Advance(lyricFollowPause + 100*time.Millisecond)
	tester.Frame()
	if app.lyricFollowPaused(time.Now()) {
		t.Fatal("3 秒静默期结束后仍然暂停跟随")
	}
	for i := 0; i < 120 && (app.npFollow.pending || app.npFollow.active); i++ {
		tester.Advance(16 * time.Millisecond)
	}
	if app.npFollow.pending || app.npFollow.active {
		t.Fatal("静默期结束后没有重新跟上当前句")
	}
	if app.npRowLine != 3 {
		t.Fatalf("静默期结束后当前句行号是 %d，期望 3", app.npRowLine)
	}
}
