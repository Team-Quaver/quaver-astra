package appui

import (
	"fmt"
	"image/color"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

// seekEngine 是可写播放位置的假引擎：Paused 恒为 false，心跳才会把
// Position 同步进 Player。心跳在别的 goroutine 读位置，测试在 UI 线程改，
// 所以位置带锁。
type seekEngine struct {
	loadEngine
	mu  sync.Mutex
	pos float64
}

func (e *seekEngine) Position() float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.pos
}

func (e *seekEngine) Paused() bool { return false }

func (e *seekEngine) SeekTo(frac, dur float64) {
	e.mu.Lock()
	e.pos = frac * dur
	e.mu.Unlock()
}

// set 把位置挪到秒数 t，模拟播放推进到另一句。
func (e *seekEngine) set(t float64) {
	e.mu.Lock()
	e.pos = t
	e.mu.Unlock()
}

// TestLyricBlurTargetsNonCurrentLines 守住歌词模糊的取舍：当前句清晰、
// 其余句模糊；用户滚动后的 3s 静默期里整片都不模糊。
func TestLyricBlurTargetsNonCurrentLines(t *testing.T) {
	app := &App{}
	app.initSignals()
	now := time.Now()
	if got := app.lyricLineBlur(true, now); got != 0 {
		t.Errorf("当前句模糊量 = %v，期望 0", got)
	}
	if got := app.lyricLineBlur(false, now); got != npLyricBlur {
		t.Errorf("非当前句模糊量 = %v，期望 %v", got, npLyricBlur)
	}

	app.npFollowPause = now.Add(lyricFollowPause)
	if got := app.lyricLineBlur(false, now); got != 0 {
		t.Errorf("滚动静默期内非当前句模糊量 = %v，期望 0（正在找歌词，不能糊）", got)
	}
	if got := app.lyricLineBlur(false, now.Add(lyricFollowPause)); got != npLyricBlur {
		t.Errorf("静默期结束后模糊量 = %v，期望恢复 %v", got, npLyricBlur)
	}
}

// TestLyricFollowGlides 守住换行跟随是「缓动滚过去」而不是瞬间跳位：
// 当前句变了之后，列表偏移应当从原位逐步走到目标，走完才停下。
func TestLyricFollowGlides(t *testing.T) {
	var qrc strings.Builder
	qrc.WriteString(`<?xml version="1.0" encoding="utf-8"?><QrcInfos><LyricInfo LyricCount="1"><Lyric_1 LyricType="1" Lyrics="`)
	for i := 0; i < 40; i++ {
		fmt.Fprintf(&qrc, "&#10;[%d,1000]第%d句", (i+1)*1000, i+1)
	}
	qrc.WriteString(`" /></LyricInfo></QrcInfos>`)

	eng := &seekEngine{pos: 4.5}
	app, tester := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, qrc.String(), "", eng)
	// 心跳（200ms）把假引擎位置同步进 Player；等到第 4 句真正成为当前句。
	app.PL.StartTicker()
	deadline := time.Now().Add(3 * time.Second)
	for app.PL.LyricIndex(app.PL.Position()) != 3 {
		if time.Now().After(deadline) {
			t.Fatalf("播放位置未推进（pos=%.2f）", app.PL.Position())
		}
		time.Sleep(5 * time.Millisecond)
	}
	tester.Frame()

	if app.npFollow.pending {
		t.Fatal("当前句已经在视图里，不该退回瞬间跳转")
	}
	if !app.npFollow.active {
		t.Fatal("换行没有开始跟随动画")
	}
	from, to := app.npScroll.Y(), app.npFollow.to
	if to <= from {
		t.Fatalf("目标偏移 %.1f 不大于起点 %.1f", to, from)
	}

	// 走到一半：偏移应当落在两端之间，而不是已经在终点。
	// Advance 会按刷新率把动画帧跑完，不必再调 Frame——动画在跑时
	// Frame 会在冻结的时钟上重复渲染最多 20 帧，测试会慢一个数量级。
	tester.Advance(160 * time.Millisecond)
	mid := app.npScroll.Y()
	if mid <= from || mid >= app.npFollow.to {
		t.Fatalf("动画中途偏移 %.1f 不在 (%.1f, %.1f) 之间", mid, from, app.npFollow.to)
	}

	// 动画时长 320ms：再推进一段后应当停在终点。
	tester.Advance(300 * time.Millisecond)
	if app.npFollow.active {
		t.Fatal("动画超时仍未停下")
	}
	if got := app.npScroll.Y(); got != app.npFollow.to {
		t.Fatalf("停下时偏移 %.1f，不等于目标 %.1f", got, app.npFollow.to)
	}
}

// TestLyricFollowTargetIsStable 守住跟随目标不来回摆。
//
// 一帧里视图会建不止一趟，而 LayoutBounds 在布局前一直是同一份。若每趟
// build 都拿「本趟已推进的偏移」去当布局时的偏移，目标会被修正成另一个
// 值，下一趟再修回来：偏移一帧往前一帧往后，就是用户看到的「歌词抽搐」。
// 目标只应在行高变化时修正一次，之后保持不变。
func TestLyricFollowTargetIsStable(t *testing.T) {
	var qrc strings.Builder
	qrc.WriteString(`<?xml version="1.0" encoding="utf-8"?><QrcInfos><LyricInfo LyricCount="1"><Lyric_1 LyricType="1" Lyrics="`)
	for i := 0; i < 40; i++ {
		fmt.Fprintf(&qrc, "&#10;[%d,1000]第%d句", (i+1)*1000, i+1)
	}
	qrc.WriteString(`" /></LyricInfo></QrcInfos>`)

	eng := &seekEngine{pos: 4.5}
	app, tester := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, qrc.String(), "", eng)
	app.PL.StartTicker()
	deadline := time.Now().Add(3 * time.Second)
	for app.PL.LyricIndex(app.PL.Position()) != 3 {
		if time.Now().After(deadline) {
			t.Fatalf("播放位置未推进（pos=%.2f）", app.PL.Position())
		}
		time.Sleep(5 * time.Millisecond)
	}
	tester.Frame()
	if !app.npFollow.active {
		t.Fatal("换行没有开始跟随动画")
	}
	want := app.npFollow.to
	prev := app.npScroll.Y()
	for i := 0; i < 12 && app.npFollow.active; i++ {
		tester.Advance(16 * time.Millisecond)
		if !app.npFollow.active {
			break
		}
		if app.npFollow.to != want {
			t.Fatalf("第 %d 帧目标从 %.2f 变成 %.2f：跟随目标在来回摆", i, want, app.npFollow.to)
		}
		if app.npScroll.Y() < prev-0.01 {
			t.Fatalf("第 %d 帧偏移 %.2f 比上一帧 %.2f 还小：动画倒退", i, app.npScroll.Y(), prev)
		}
		prev = app.npScroll.Y()
	}
}

// lyricFollowQRC 生成 n 句、每句一秒的 QRC，测试滚动/换行用。
func lyricFollowQRC(n int) string {
	return lyricFollowQRCFrom(n, 1)
}

// lyricFollowQRCFrom 生成 n 句、每句一秒的 QRC，首句从第 first 秒开始。
// 首句从 0 开始对应真实歌词里无前奏的曲子：换曲后第一帧就已经有当前句，
// 跟随动画会在下一次页面重建前起步。
func lyricFollowQRCFrom(n, first int) string {
	var qrc strings.Builder
	qrc.WriteString(`<?xml version="1.0" encoding="utf-8"?><QrcInfos><LyricInfo LyricCount="1"><Lyric_1 LyricType="1" Lyrics="`)
	for i := 0; i < n; i++ {
		fmt.Fprintf(&qrc, "&#10;[%d,1000]第%d句", (first+i)*1000, i+1)
	}
	qrc.WriteString(`" /></LyricInfo></QrcInfos>`)
	return qrc.String()
}

// waitLyricIndex 等心跳把假引擎的位置同步进 Player，直到 want 成为当前句。
func waitLyricIndex(t *testing.T, app *App, want int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for app.PL.LyricIndex(app.PL.Position()) != want {
		if time.Now().After(deadline) {
			t.Fatalf("播放位置未推进到第 %d 句（pos=%.2f）", want, app.PL.Position())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// settleLyricFollow 把还在路上的跟随动画走完，让测试从静止状态开始。
func settleLyricFollow(t *testing.T, app *App, tester *ui.Tester) {
	t.Helper()
	for i := 0; i < 60 && app.npFollow.active; i++ {
		tester.Advance(16 * time.Millisecond)
	}
	if app.npFollow.active || app.npFollow.pending {
		t.Fatal("跟随动画没有停下")
	}
}

// leaveLyrics 把指针移出歌词列。
//
// 悬停现在只撤销模糊、不再暂停跟随（见 lyricHover），所以滚动静默期的 3s
// 恢复不再依赖先移走指针；滚动用例移开鼠标只是模拟真实操作，并顺带覆盖
// 「移出指针不会续期滚动静默期」这条路径。
func leaveLyrics(t *testing.T, app *App, tester *ui.Tester) {
	t.Helper()
	tester.MoveTo(ui.Point{X: 40, Y: 660})
	if app.npLyricHover {
		t.Fatal("指针已移出歌词列，但仍被判为悬停")
	}
}

// TestLyricFollowPausesWhileUserScrolls 守住「用户滚动时别抢方向盘」：
// 用户滚过歌词列表后 3 秒内换行不自动跟随（否则正在找/点的歌词会被拽走），
// 停手 3 秒后再缓动回当前句。
func TestLyricFollowPausesWhileUserScrolls(t *testing.T) {
	eng := &seekEngine{pos: 4.5}
	app, tester := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, lyricFollowQRC(40), "", eng)
	app.PL.StartTicker()
	waitLyricIndex(t, app, 3)
	tester.Frame()
	settleLyricFollow(t, app, tester)

	before := app.npScroll.Y()
	// 在歌词列上滚一格（触控板/滚轮都走 InputScroll）。
	tester.Scroll(ui.Point{X: 700, Y: 350}, 0, 140)
	tester.Frame()
	if !app.lyricFollowPaused(time.Now()) {
		t.Fatal("滚过歌词列表后没有暂停跟随")
	}
	if app.npFollow.active || app.npFollow.pending {
		t.Fatal("滚动后跟随动画还在跑")
	}
	afterScroll := app.npScroll.Y()
	if afterScroll == before {
		t.Fatalf("滚动没有改变列表偏移（仍为 %.1f）", before)
	}

	// 暂停期间当前句前进：列表必须停在用户放下的地方。
	eng.set(6.5)
	waitLyricIndex(t, app, 5)
	tester.Frame()
	if app.npFollow.active || app.npFollow.pending {
		t.Fatal("暂停期间换行仍把列表拽走了")
	}
	if got := app.npScroll.Y(); got != afterScroll {
		t.Fatalf("暂停期间偏移从 %.1f 变成了 %.1f", afterScroll, got)
	}

	// 停手 3 秒后自动回到当前句。这里把指针移出歌词列只是模拟用户滚完挪开
	// 鼠标；新行为下悬停本身不再压制回归，移不移走滚动静默期都会按时结束。
	leaveLyrics(t, app, tester)
	tester.Advance(3 * time.Second)
	tester.Frame()
	if app.lyricFollowPaused(time.Now()) {
		t.Fatal("静默期结束后仍判定为暂停")
	}
	for i := 0; i < 40 && app.npFollow.active; i++ {
		tester.Advance(16 * time.Millisecond)
	}
	if got := app.npScroll.Y(); got == afterScroll {
		t.Fatal("静默期结束后没有把列表挪回当前句")
	}
}

// TestLyricFollowStaysResumedAfterScroll 守住复位之后不再被重新判成用户
// 滚动：跟随自己写偏移、列表布局再校正，若把这点差值当成滚动，3s 静默期
// 会被反复续上，歌词模糊就会周期性地闪。
func TestLyricFollowStaysResumedAfterScroll(t *testing.T) {
	eng := &seekEngine{pos: 4.5}
	app, tester := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, lyricFollowQRC(40), "", eng)
	app.PL.StartTicker()
	waitLyricIndex(t, app, 3)
	tester.Frame()
	settleLyricFollow(t, app, tester)

	tester.Scroll(ui.Point{X: 700, Y: 350}, 0, 140)
	tester.Frame()
	if !app.lyricFollowPaused(time.Now()) {
		t.Fatal("滚远后没有暂停跟随")
	}

	// 指针先移出歌词列：悬停期间静默期不会结束（见 lyricHover）。
	leaveLyrics(t, app, tester)
	tester.Advance(3 * time.Second)
	tester.Frame()
	// 让瞬移淡入与跟随动画都走完，再多跑几秒。
	for i := 0; i < 400; i++ {
		// 动画在跑时 Advance 本身就会逐帧渲染；动画停下后没有帧可跑，
		// 也就不会有新的偏移校正，这里静默推进时钟即可。
		tester.Advance(16 * time.Millisecond)
		if app.lyricFollowPaused(time.Now()) {
			t.Fatalf("复位后第 %d 帧又被判成用户滚动（偏移 %.1f，上帧 %.1f）",
				i, app.npScroll.Y(), app.npScrollSeen)
		}
	}
}

// TestLyricFollowDoesNotPauseAtListEnds 守住首句/末句不会触发假静默期：
// 这两句居中所需的偏移超出列表可滚动范围，布局会夹回 0 / MaxY。若把
// 这个夹回来的差值当成用户滚动，整片歌词的模糊就会突然消失 3 秒。
func TestLyricFollowDoesNotPauseAtListEnds(t *testing.T) {
	t.Run("first-line", func(t *testing.T) {
		eng := &seekEngine{pos: 0.9}
		app, tester := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, lyricFollowQRC(40), "", eng)
		app.PL.StartTicker()
		waitLyricIndex(t, app, 0)
		tester.Frame()
		for i := 0; i < 90; i++ {
			tester.Advance(16 * time.Millisecond)
			if app.lyricFollowPaused(time.Now()) {
				t.Fatalf("首句跟随第 %d 帧被误判成用户滚动（y=%.1f seen=%.1f）",
					i, app.npScroll.Y(), app.npScrollSeen)
			}
		}
	})

	t.Run("last-line", func(t *testing.T) {
		eng := &seekEngine{pos: 37.9}
		app, tester := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, lyricFollowQRC(40), "", eng)
		app.PL.StartTicker()
		waitLyricIndex(t, app, 37)
		tester.Frame()
		settleLyricFollow(t, app, tester)

		eng.set(39.9)
		waitLyricIndex(t, app, 39)
		tester.Frame()
		for i := 0; i < 90; i++ {
			tester.Advance(16 * time.Millisecond)
			if app.lyricFollowPaused(time.Now()) {
				t.Fatalf("末句跟随第 %d 帧被误判成用户滚动（y=%.1f seen=%.1f）",
					i, app.npScroll.Y(), app.npScrollSeen)
			}
		}
	})

	t.Run("last-two-lines", func(t *testing.T) {
		eng := &seekEngine{pos: 38.9}
		app, tester := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, lyricFollowQRC(40), "", eng)
		app.PL.StartTicker()
		waitLyricIndex(t, app, 38)
		tester.Frame()
		settleLyricFollow(t, app, tester)

		eng.set(39.9)
		waitLyricIndex(t, app, 39)
		tester.Frame()
		for i := 0; i < 90; i++ {
			tester.Advance(16 * time.Millisecond)
			if app.lyricFollowPaused(time.Now()) {
				t.Fatalf("末两行跟随第 %d 帧被误判成用户滚动（y=%.1f seen=%.1f）",
					i, app.npScroll.Y(), app.npScrollSeen)
			}
		}
	})
}

// TestLyricFollowAlignsCurrentLineToCoverCenter 守住用户画的红线：当前句
// 必须落在封面正中，首句和末句也不例外。首尾留白按封面中心分配，不能
// 再用「列表中心」或固定 160px 留白把首末句夹在两端。
func TestLyricFollowAlignsCurrentLineToCoverCenter(t *testing.T) {
	cases := []struct {
		name string
		pos  float64
		idx  int
	}{
		{"first-line", 0.9, 0},
		{"middle-line", 20.9, 20},
		{"last-line", 39.9, 39},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			eng := &seekEngine{pos: tc.pos}
			app, tester := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, lyricFollowQRC(40), "", eng)
			app.PL.StartTicker()
			waitLyricIndex(t, app, tc.idx)

			// 第一帧只建行、量不到几何；之后由 followLyricRow 请求的帧
			// 把跟随动画走完。
			tester.Frame()
			for i := 0; i < 200 && (app.npFollow.pending || app.npFollow.active); i++ {
				tester.Advance(16 * time.Millisecond)
			}
			if app.npFollow.pending || app.npFollow.active {
				t.Fatal("跟随没有停下")
			}
			if app.npRowLine != tc.idx {
				t.Fatalf("跟随目标行是 %d，期望 %d", app.npRowLine, tc.idx)
			}

			lineCenter := app.npRowRect.Y + app.npRowRect.H/2
			coverCenter := app.npCoverRect.Y + app.npCoverRect.H/2
			if app.npCoverRect.H <= 0 {
				t.Fatal("封面几何未量到")
			}
			if d := lineCenter - coverCenter; d < -0.6 || d > 0.6 {
				t.Fatalf("当前句中心 Y=%.2f，封面中心 Y=%.2f，偏差 %.2f",
					lineCenter, coverCenter, d)
			}
		})
	}
}

func TestDebugBlurFlicker(t *testing.T) {
	eng := &seekEngine{pos: 4.5}
	app, tester := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, lyricFollowQRC(40), "", eng)
	app.PL.StartTicker()
	waitLyricIndex(t, app, 3)
	tester.Frame()
	settleLyricFollow(t, app, tester)

	tester.Scroll(ui.Point{X: 700, Y: 350}, 0, 140)
	tester.Frame()
	tester.Advance(3 * time.Second)
	tester.Frame()

	latest := map[int]float32{}
	curFlag := map[int]bool{}
	debugBlurHook = func(i int, cur bool, v float32) {
		latest[i] = v
		curFlag[i] = cur
	}
	defer func() { debugBlurHook = nil }()

	prev := map[int]float32{}
	changes := map[int]int{}
	for f := 0; f < 400; f++ {
		tester.Advance(16 * time.Millisecond)
		if f < 120 {
			prev = map[int]float32{}
			for i, v := range latest {
				prev[i] = v
			}
			continue
		}
		for i, v := range latest {
			if p, ok := prev[i]; ok && (v-p > 0.02 || p-v > 0.02) {
				changes[i]++
			}
			prev[i] = v
		}
	}
	for i, n := range changes {
		if n > 2 {
			t.Logf("line %d changed %d times in 280 frames (cur=%v last=%.3f)", i, n, curFlag[i], latest[i])
		}
	}
}

// TestLyricHoverUnblursButKeepsFollowing 守住用户要的取舍：指针停在歌词上
// 时整片不模糊，但【不】抢自动跟随的方向盘——换行照样把当前句滚到中心；
// 只有用户自己滚轮 / 拖滚动条才暂停跟随。鼠标移走后模糊目标立即恢复，不再
// 多等 3s：悬停从未暂停跟随，没有「等回归」这回事。
func TestLyricHoverUnblursButKeepsFollowing(t *testing.T) {
	eng := &seekEngine{pos: 4.5}
	app, tester := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, lyricFollowQRC(40), "", eng)
	app.PL.StartTicker()
	waitLyricIndex(t, app, 3)
	tester.Frame()
	settleLyricFollow(t, app, tester)

	// 指针停在歌词列上：非当前句不再模糊。
	tester.MoveTo(ui.Point{X: 700, Y: 350})
	tester.Frame()
	if !app.npLyricHover {
		t.Fatal("指针在歌词列上，却没有被判为悬停")
	}
	if got := app.lyricLineBlur(false, time.Now()); got != 0 {
		t.Fatalf("悬停期间非当前句模糊量 = %v，期望 0", got)
	}

	// 悬停期间当前句前进：自动跟随照常把列表带到新句，鼠标停着不抢方向盘。
	before := app.npScroll.Y()
	eng.set(6.5)
	waitLyricIndex(t, app, 5)
	tester.Frame()
	if app.lyricFollowPaused(time.Now()) {
		t.Fatal("单纯悬停不该暂停跟随（只有用户自行滚动才暂停）")
	}
	if !app.npFollow.active && !app.npFollow.pending {
		t.Fatal("悬停期间换行没有启动自动跟随")
	}
	for i := 0; i < 60 && (app.npFollow.active || app.npFollow.pending); i++ {
		tester.Advance(16 * time.Millisecond)
	}
	if app.npFollow.active || app.npFollow.pending {
		t.Fatal("悬停期间的跟随动画没有走完")
	}
	if got := app.npScroll.Y(); got == before {
		t.Fatal("悬停期间换行后列表没有自动滚动")
	}

	// 鼠标移走：模糊目标立即恢复，且不进入滚动静默期（并没有真的滚过）。
	leaveLyrics(t, app, tester)
	tester.Frame()
	if app.npLyricHover {
		t.Fatal("指针移出后悬停标记仍在")
	}
	if app.lyricFollowPaused(time.Now()) {
		t.Fatal("单纯移走鼠标不该进入滚动静默期")
	}
	if got := app.lyricLineBlur(false, time.Now()); got != npLyricBlur {
		t.Fatalf("移走指针后模糊量 = %v，期望立即恢复 %v（不必再等 3s）", got, npLyricBlur)
	}
}

// TestLyricFollowPausesOnScrollbarDrag 守住拖动滚动条也暂停：拖动不经过
// 元素事件，只能靠帧与帧之间的偏移差认出来。
func TestLyricFollowPausesOnScrollbarDrag(t *testing.T) {
	eng := &seekEngine{pos: 4.5}
	app, tester := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, lyricFollowQRC(40), "", eng)
	app.PL.StartTicker()
	waitLyricIndex(t, app, 3)
	tester.Frame()
	settleLyricFollow(t, app, tester)

	before := app.npScroll.Y()
	// 引擎在下一帧建视图前改掉偏移，正如拖动滚动条拇指。
	app.npScroll.ScrollTo(0, app.npScroll.Y()+96)
	tester.Frame()
	if !app.lyricFollowPaused(time.Now()) {
		t.Fatal("拖动滚动条后没有暂停跟随")
	}
	if app.npScroll.Y() == before {
		t.Fatal("模拟的拖动没有改变偏移")
	}
}

// TestLyricFollowIgnoresLayoutCorrection 守住跟随动画不会被布局校正误判成
// 用户滚动：列表布局会把动画写进去的偏移再校正一点，若把这点差值当用户
// 滚动，动画刚起步就被取消，当前句只会一路往下走、不回正中。
func TestLyricFollowIgnoresLayoutCorrection(t *testing.T) {
	eng := &seekEngine{pos: 4.5}
	app, tester := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, lyricFollowQRC(40), "", eng)
	app.PL.StartTicker()
	waitLyricIndex(t, app, 3)
	tester.Frame()
	if !app.npFollow.active && !app.npFollow.pending {
		t.Fatal("换行后没有开始跟随")
	}
	// 模拟列表布局对动画偏移的校正（真实布局里由 TrackScroll 写回）。
	app.npScroll.ScrollTo(0, app.npScroll.Y()+4)
	tester.Frame()
	if app.lyricFollowPaused(time.Now()) {
		t.Fatal("布局校正被误判成用户滚动，跟随被暂停")
	}
	if !app.npFollow.active && !app.npFollow.pending {
		t.Fatal("跟随被布局校正打断了")
	}
}

// TestLyricFollowFadesBackWhenFarAway 守住滚远之后回来不是硬切：当前句
// 不在已建的行里时只能瞬移，但这一跳要淡入，而不是直接把画面换掉。
func TestLyricFollowFadesBackWhenFarAway(t *testing.T) {
	eng := &seekEngine{pos: 4.5}
	app, tester := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, lyricFollowQRC(40), "", eng)
	app.PL.StartTicker()
	waitLyricIndex(t, app, 3)
	tester.Frame()
	settleLyricFollow(t, app, tester)

	// 滚到列表另一头：当前句早已不在构建出来的行里。
	tester.Scroll(ui.Point{X: 700, Y: 350}, 0, 2400)
	tester.Frame()
	if !app.lyricFollowPaused(time.Now()) {
		t.Fatal("滚远后没有暂停跟随")
	}
	far := app.npScroll.Y()

	leaveLyrics(t, app, tester)
	tester.Advance(3 * time.Second)
	tester.Frame()
	if app.npSnapAt.IsZero() {
		t.Fatal("回到当前句的瞬移没有淡入")
	}
	if app.npScroll.Y() == far {
		t.Fatal("静默期结束后没有回到当前句")
	}

	// 淡入 220ms 后收干净，不留半透明。
	tester.Advance(300 * time.Millisecond)
	tester.Frame()
	if !app.npSnapAt.IsZero() {
		t.Fatal("淡入没有结束")
	}
}

// TestLyricFollowResetsOnSongChange 守住换曲时清空跟随：上一首滚到的位置
// 和还在跑的动画不能带进新歌，否则新歌第一句会把列表从深处拽回顶部。
func TestLyricFollowResetsOnSongChange(t *testing.T) {
	app := &App{lastLyricLine: 9}
	app.initSignals()
	app.npScroll.ScrollTo(0, 320)
	app.npFollow = lyricFollow{active: true, line: 9, from: 100, to: 320}

	app.resetLyricFollowOnSongChange("m1")
	if app.npSongKey != "m1" {
		t.Fatalf("曲目键未记下：%q", app.npSongKey)
	}
	if app.npScroll.Y() != 0 {
		t.Fatalf("换曲后偏移应为 0，实得 %.1f", app.npScroll.Y())
	}
	if app.npFollow.active || app.npFollow.pending {
		t.Fatal("换曲后不该留着上一首的跟随动画")
	}
	if app.lastLyricLine != -2 {
		t.Fatalf("换曲后当前行号应重置，实得 %d", app.lastLyricLine)
	}

	// 同一首歌里继续播放（例如重开正在播放页）不能被当成换曲。
	app.npScroll.ScrollTo(0, 42)
	app.npFollow = lyricFollow{active: true, line: 4, from: 100, to: 320}
	app.resetLyricFollowOnSongChange("m1")
	// An unbound ScrollState applies ScrollTo at its next layout, so read the
	// follow animation rather than Y to know the reset did not happen.
	if !app.npFollow.active || app.npFollow.line != 4 {
		t.Fatal("同一首歌不该重置歌词跟随")
	}
}

// TestLyricHoverDoesNotRebuild 守住悬停进出歌词列【不】重建整棵视图：模糊量
// 是行上的响应式样式（订阅 npLyricHoverSig），写信号就够。
//
// 重建会把指针下面的节点换掉：tooltip 先收再重新计时弹出，悬停底色从零重新
// 过渡。歌词滚动时行不断从指针下面经过，悬停进出每帧都在发生——整页重建会把
// tooltip 与 hover 搅成一片闪烁。
func TestLyricHoverDoesNotRebuild(t *testing.T) {
	eng := &seekEngine{pos: 0}
	app, tester := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, lyricFollowQRC(40), "", eng)
	tester.Frame()
	tester.Frame()

	before := app.invalidateN.Load()
	tester.MoveTo(ui.Point{X: 700, Y: 350})
	if !app.npLyricHover {
		t.Fatal("指针在歌词列上，却没有被判为悬停")
	}
	if got := app.invalidateN.Load(); got != before {
		t.Fatalf("指针移进歌词列请求了 %d 次重建：模糊量是响应式样式，不该重建整页", got-before)
	}
	if got := app.lyricLineBlur(false, time.Now()); got != 0 {
		t.Fatalf("悬停期间非当前句模糊量 = %v，期望 0", got)
	}

	before = app.invalidateN.Load()
	tester.MoveTo(ui.Point{X: 40, Y: 660})
	if app.npLyricHover {
		t.Fatal("指针移出后悬停标记仍在")
	}
	if got := app.invalidateN.Load(); got != before {
		t.Fatalf("指针移出歌词列请求了 %d 次重建：模糊量是响应式样式，不该重建整页", got-before)
	}
	if got := app.lyricLineBlur(false, time.Now()); got != npLyricBlur {
		t.Fatalf("移走指针后模糊量 = %v，期望立即恢复 %v", got, npLyricBlur)
	}
}

// TestLyricFollowSyncsImmediatelyOnSongSwitch 守住「切歌时不等 3 秒才同步
// 当前歌词」。
//
// 病根：换曲时 reset 把列表滚回顶部，但 ScrollState.ScrollTo 要等下一次布局
// 才真正改 Y；紧接着 advanceLyricFollow 读到上一首的旧偏移、以为用户滚了
// 歌词，于是误开 3s 静默期，新歌开头 3 秒歌词不跟随也不居中。修法是换曲
// 那一帧把旧偏移按「自己滚的」吸收掉并清零基准。
func TestLyricFollowSyncsImmediatelyOnSongSwitch(t *testing.T) {
	b := midLyricBackend{
		npBackend: npBackend{qrc: testQRCXML},
		byMid:     map[string]string{"m1": testQRCXML, "m2": "[0,1000]换了一首"},
	}
	app, tester := npTestAppEngineBackend(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, testQRCXML, "", loadEngine{}, b)
	app.PL.EnqueueNext(player.Song{Mid: "m2", Title: "第二首", Artists: "周杰伦", Album: "叶惠美", AlbumPmid: "001Qu4I30VtaFH", Interval: 200})
	tester.Advance(450 * time.Millisecond)
	tester.Frame()
	if app.npSongKey != "m1" {
		t.Fatalf("首曲 npSongKey = %q，期望 m1", app.npSongKey)
	}

	// 先滚歌词，制造非零偏移并进入 3s 静默期。
	tester.Scroll(ui.Point{X: 700, Y: 350}, 0, 180)
	tester.Frame()
	if app.npScroll.Y() == 0 {
		t.Fatal("滚动没有产生非零偏移，测不到换曲时的旧偏移")
	}
	if !app.lyricFollowPaused(time.Now()) {
		t.Fatal("滚动后没有进入静默期")
	}

	// 换曲：reset 应清掉静默期，并且不能把旧偏移误判成用户滚动。
	app.PL.Jump(1)
	deadline := time.Now().Add(3 * time.Second)
	for {
		cur, ok := app.PL.Current()
		lines, st := app.PL.LyricLines()
		if ok && cur.Mid == "m2" && st == "ok" && len(lines) == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("换曲后新歌词未就绪")
		}
		time.Sleep(2 * time.Millisecond)
	}
	tester.Frame()

	if app.lyricFollowPaused(time.Now()) {
		t.Fatal("切歌后仍被 3s 静默期挡住，歌词没有立即同步")
	}
	if !app.npFollow.pending && !app.npFollow.active {
		t.Fatal("切歌后没有立即把当前句纳入跟随")
	}
	if app.npSongKey != "m2" {
		t.Errorf("换曲后 npSongKey = %q，期望 m2", app.npSongKey)
	}
}

type midLyricBackend struct {
	npBackend
	byMid map[string]string
}

func (b midLyricBackend) FetchLyric(mid string, trans, roma bool) (string, string, string, error) {
	if q, ok := b.byMid[mid]; ok {
		return q, "", "", nil
	}
	return b.npBackend.FetchLyric(mid, trans, roma)
}

// lyricFollowMultiApp 用 40 句歌词 + 两首歌的队列，位置停在 4.5s（第 4 句），
// 用来测在 NP 队列里/页外切歌再回到歌词时是否还对齐当前句。
func lyricFollowMultiApp(t *testing.T) (*App, *seekEngine, *ui.Tester) {
	t.Helper()
	eng := &seekEngine{pos: 4.5}
	qrc := lyricFollowQRC(40)
	b := midLyricBackend{
		npBackend: npBackend{qrc: qrc},
		byMid:     map[string]string{"m1": qrc, "m2": lyricFollowQRC(30)},
	}
	app, tester := npTestAppEngineBackend(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, qrc, "", eng, b)
	app.PL.EnqueueNext(player.Song{Mid: "m2", Title: "七里香", Artists: "周杰伦", Album: "叶惠美", AlbumPmid: "001Qu4I30VtaFH", Interval: 299})
	app.PL.StartTicker()
	waitLyricIndex(t, app, 3)
	tester.Advance(450 * time.Millisecond)
	tester.Frame()
	settleLyricFollow(t, app, tester)
	if app.npScroll.Y() <= 0 {
		t.Fatalf("首曲当前句没有产生非零滚动偏移（Y=%.1f）", app.npScroll.Y())
	}
	return app, eng, tester
}

func waitLyricFollowCurrent(t *testing.T, app *App, tester *ui.Tester, text string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		cur, ok := app.PL.Current()
		lines, st := app.PL.LyricLines()
		if ok && cur.Mid == "m2" && st == "ok" && len(lines) == 30 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("切到第二首后歌词未就绪")
		}
		time.Sleep(2 * time.Millisecond)
	}
	for i := 0; i < 80 && (app.npFollow.active || app.npFollow.pending); i++ {
		tester.Advance(16 * time.Millisecond)
	}
	tester.Frame()
	// 再多走一点，让刚起步的动画/布局也落定。
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	r := mustFind(t, tester, text)
	focus := app.npLyricFocusY(app.npListRect)
	if d := (r.Y + r.H/2) - focus; d > 8 || d < -8 {
		t.Fatalf("当前句 %q 中心 %.1f 没对齐封面中心 %.1f（偏差 %.1f，scrollY=%.1f）",
			text, r.Y+r.H/2, focus, d, app.npScroll.Y())
	}
}

// TestLyricFollowSyncsAfterSongSwitchInNPQueue 守住「在正在播放页队列里切歌，
// 再切回歌词位置不对」。
func TestLyricFollowSyncsAfterSongSwitchInNPQueue(t *testing.T) {
	app, _, tester := lyricFollowMultiApp(t)

	if err := tester.Click("显示播放队列"); err != nil {
		t.Fatalf("切不到队列：%v", err)
	}
	tester.Frame()
	app.PL.Jump(1)
	deadline := time.Now().Add(3 * time.Second)
	for {
		cur, ok := app.PL.Current()
		lines, st := app.PL.LyricLines()
		if ok && cur.Mid == "m2" && st == "ok" && len(lines) == 30 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("队列里切到第二首后歌词未就绪")
		}
		time.Sleep(2 * time.Millisecond)
	}
	waitLyricIndex(t, app, 3)
	tester.Frame()
	if err := tester.Click("显示歌词"); err != nil {
		t.Fatalf("切不回歌词：%v", err)
	}
	tester.Frame()
	if app.lyricFollowPaused(time.Now()) {
		t.Fatal("队列里切歌后回歌词仍被 3s 静默期挡住")
	}
	waitLyricFollowCurrent(t, app, tester, "第4句")
}

// TestLyricFollowSyncsAfterSongSwitchOutsideNP 守住「在正在播放页外切歌，
// 再打开正在播放页歌词位置不对」。
func TestLyricFollowSyncsAfterSongSwitchOutsideNP(t *testing.T) {
	app, _, tester := lyricFollowMultiApp(t)

	app.npOpen.Set(false)
	tester.Frame()
	tester.Advance(450 * time.Millisecond)
	tester.Frame()
	app.PL.Jump(1)
	deadline := time.Now().Add(3 * time.Second)
	for {
		cur, ok := app.PL.Current()
		lines, st := app.PL.LyricLines()
		if ok && cur.Mid == "m2" && st == "ok" && len(lines) == 30 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("页外切到第二首后歌词未就绪")
		}
		time.Sleep(2 * time.Millisecond)
	}
	waitLyricIndex(t, app, 3)
	app.npOpen.Set(true)
	tester.Frame()
	tester.Advance(450 * time.Millisecond)
	tester.Frame()
	if app.lyricFollowPaused(time.Now()) {
		t.Fatal("页外切歌后打开正在播放页仍被 3s 静默期挡住")
	}
	waitLyricFollowCurrent(t, app, tester, "第4句")
}

// TestLyricFollowSongSwitchResetThenSeekStaysAligned 守住真实窗口里的
// 「切歌后跳转时间，歌词跑回顶部、当前句对不上、模糊还在」。
//
// 病根：换曲时把列表重置到顶部若只对旧 ScrollState 调 ScrollTo(0)（或等
// 下一次整页重建才清「回到顶部」标记），真实窗口不会每帧重建：换曲后的第一
// 帧若已有一句歌词（首句时间戳为 0），跟随动画会在下一次重建之前通过 Timer
// 把 Y 写成非零；旧偏移/标记因此被误判，npPassOff 继续拿 0 当基准，下一次
// 换句算出的目标少掉整段已滚距离，列表于是向上跳到接近顶部；用户滚动也会
// 被当成自己滚的，静默期不触发，歌词模糊一直挂着。
//
// 修法：换曲直接换一个新的 ScrollState，从 Y=0 起步、不需要跨帧等待清零。
func TestLyricFollowSongSwitchResetThenSeekStaysAligned(t *testing.T) {
	eng := &seekEngine{pos: 12.5}
	qrc := lyricFollowQRCFrom(40, 0)
	app, tester := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, qrc, "", eng)
	app.PL.EnqueueNext(player.Song{Mid: "m2", Title: "七里香", Artists: "周杰伦", Album: "叶惠美", AlbumPmid: "001Qu4I30VtaFH", Interval: 299})
	app.PL.StartTicker()
	waitLyricIndex(t, app, 12)
	tester.Advance(450 * time.Millisecond)
	tester.Frame()
	settleLyricFollow(t, app, tester)
	if app.npScroll.Y() <= 0 {
		t.Fatalf("首曲当前句没有产生非零滚动偏移（Y=%.1f）", app.npScroll.Y())
	}
	// 让整页开合/标题/跟随的收尾一起落定，再切窗口口径。
	tester.Advance(700 * time.Millisecond)
	tester.Frame()

	// 窗口口径：只有应用自己请求重建时才重挂视图（Tester 默认每帧重建会把
	// 重置问题掩盖掉）。
	windowMode(app)

	// 切到首句时间为 0 的新歌：重建后的第一帧就会开始跟随。
	app.PL.Jump(1)
	deadline := time.Now().Add(3 * time.Second)
	for {
		cur, ok := app.PL.Current()
		lines, st := app.PL.LyricLines()
		if ok && cur.Mid == "m2" && st == "ok" && len(lines) == 40 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("切到第二首后歌词未就绪")
		}
		time.Sleep(2 * time.Millisecond)
	}
	app.invalidate()
	tester.Frame()

	// 不重建视图，让跟随动画通过帧链把偏移写成非零。
	tester.Advance(96 * time.Millisecond)
	if app.npScroll.Y() <= 0.5 {
		t.Fatalf("新歌首句跟随动画没有推进偏移（Y=%.1f）", app.npScroll.Y())
	}

	// 跳转时间到第 21 句。
	eng.set(20.5)
	app.PL.SeekTo(20.5 / 299)
	app.invalidate()
	tester.Frame()
	for i := 0; i < 80 && (app.npFollow.active || app.npFollow.pending); i++ {
		tester.Advance(16 * time.Millisecond)
	}
	tester.Advance(16 * time.Millisecond)
	tester.Frame()
	atLine := func(text string) float32 {
		t.Helper()
		r := mustFind(t, tester, text)
		focus := app.npLyricFocusY(app.npListRect)
		return (r.Y + r.H/2) - focus
	}
	if d := atLine("第21句"); d < -8 || d > 8 {
		t.Fatalf("跳转后当前句中心偏差 %.1f（scrollY=%.1f，follow=%+v，row=%d/%+v，off=%.1f）", d, app.npScroll.Y(), app.npFollow, app.npRowLine, app.npRowRect, app.npPassOff)
	}

	// 再前进到下一句：旧实现会在这一步拿着过期的 0 基准偏移，把列表
	// 从当前位置猛地拉回接近顶部。
	eng.set(21.5)
	app.PL.SeekTo(21.5 / 299)
	app.invalidate()
	tester.Frame()
	for i := 0; i < 80 && (app.npFollow.active || app.npFollow.pending); i++ {
		tester.Advance(16 * time.Millisecond)
	}
	tester.Advance(16 * time.Millisecond)
	tester.Frame()
	if d := atLine("第22句"); d < -8 || d > 8 {
		t.Fatalf("下一句没有对齐封面中心，偏差 %.1f（scrollY=%.1f，follow=%+v，row=%d/%+v，off=%.1f）", d, app.npScroll.Y(), app.npFollow, app.npRowLine, app.npRowRect, app.npPassOff)
	}
	if app.npScroll.Y() < 300 {
		t.Fatalf("歌词被拉回顶部：第 22 句时 scrollY=%.1f", app.npScroll.Y())
	}
}
