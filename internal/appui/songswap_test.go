package appui

import (
	"image/color"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/player"
)

// TestSongSwapNoteTracksDirection 钉住换曲滑动的方向语义：
// 下一首（nav +1）新内容从右往左，上一首（nav -1）从左往右；
// 首曲与同一首歌的重绘都不该起动画。
func TestSongSwapNoteTracksDirection(t *testing.T) {
	t0 := time.Unix(1000, 0)
	var s songSwap
	if s.note("a", "A", "Al", t0, 1) {
		t.Fatal("首曲出现时不该播换曲动画")
	}
	if s.note("a", "A", "Al", t0.Add(time.Second), 1) {
		t.Fatal("同一首歌重绘不该播换曲动画")
	}
	if !s.note("b", "B", "Bl", t0.Add(2*time.Second), 1) {
		t.Fatal("换曲没有起动画")
	}
	if s.dir != 1 {
		t.Fatalf("下一首的滑动方向 = %d，期望 +1", s.dir)
	}
	if s.prevTitle != "A" || s.prevSub != "Al" {
		t.Fatalf("上一首内容 = %q / %q，期望 A / Al", s.prevTitle, s.prevSub)
	}

	if k, moving := s.progress(t0.Add(2 * time.Second)); k != 0 || !moving {
		t.Fatalf("起点的进度 = %v（moving=%v），期望 0 且在动", k, moving)
	}
	at := t0.Add(2*time.Second + songSwapDur/2)
	if k, moving := s.progress(at); k <= 0 || k >= 1 || !moving {
		t.Fatalf("中段的进度 = %v（moving=%v），期望 0..1 之间且在动", k, moving)
	}
	end := t0.Add(2*time.Second + songSwapDur)
	if k, moving := s.progress(end); k != 1 || moving {
		t.Fatalf("终点的进度 = %v（moving=%v），期望 1 且已停", k, moving)
	}

	if !s.note("c", "C", "Cl", end.Add(time.Second), -1) {
		t.Fatal("第二次换曲没有起动画")
	}
	if s.dir != -1 {
		t.Fatalf("上一首的滑动方向 = %d，期望 -1", s.dir)
	}
	if s.prevTitle != "B" {
		t.Fatalf("上一首内容 = %q，期望 B", s.prevTitle)
	}
}

// TestSongSwapSyncDoesNotAnimate 页面关着/开合途中换的歌，重新打开时不能
// 补播一次滑动。sync 只同步内容，不留下起算时刻与旧层。
func TestSongSwapSyncDoesNotAnimate(t *testing.T) {
	t0 := time.Unix(2000, 0)
	var s songSwap
	s.note("a", "A", "Al", t0, 1)
	s.note("b", "B", "Bl", t0.Add(time.Second), 1)
	s.sync("c", "C", "Cl")
	if !s.at.IsZero() {
		t.Fatal("sync 之后还留着动画时钟")
	}
	if s.prevTitle != "" || s.prevSub != "" {
		t.Fatal("sync 之后还留着旧标题")
	}
	// sync 之后再换曲仍应正常滑动，但旧层只能是同步后的那一首（C），
	// 不能把 sync 之前的内容接上来。
	if !s.note("d", "D", "Dl", t0.Add(2*time.Second), 1) {
		t.Fatal("sync 之后的换曲没有起动画")
	}
	if s.prevTitle != "C" {
		t.Fatalf("旧标题 = %q，期望同步后的 C", s.prevTitle)
	}
}

// TestNowPlayingSongChangeDefersRebuildDuringSlide 守住换曲滑动的平滑：
// 滑动期间到达的异步数据（新封面、模糊底、取色、评论数）不能立刻整页重建。
// 回归：这些回调一落地就 invalidate，滑动那 240ms 里整页被重挂，两层文字
// 正要交叉淡出时被换掉，看起来就是滑动掉帧。
func TestNowPlayingSongChangeDefersRebuildDuringSlide(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})
	tester.Advance(450 * time.Millisecond)
	tester.Frame()
	windowMode(app)
	tester.Advance(300 * time.Millisecond)
	tester.Frame()

	app.PL.PlayList([]player.Song{
		{Mid: "m1", Title: "晴天", Artists: "周杰伦", Album: "叶惠美", AlbumPmid: "001Qu4I30VtaFH", Interval: 269},
		{Mid: "m2", Title: "七里香", Artists: "周杰伦", Album: "七里香", AlbumPmid: "001Qu4I30VtaFH", Interval: 299},
	}, 1)
	app.invalidate()
	tester.Frame()
	if app.npSwap.at.IsZero() {
		t.Fatal("换曲没有起滑动")
	}

	// 滑动途中模拟异步封面/取色回填。
	before := app.buildSeq
	app.invalidateAsync()
	tester.Advance(songSwapDur / 2)
	if app.buildSeq != before {
		t.Fatalf("滑动途中异步数据触发了整页重建：build %d→%d", before, app.buildSeq)
	}
	if !tester.HasText("晴天") {
		t.Fatal("滑动中段旧歌名已经被摘掉了")
	}
	// update 也走同一条压后路径：异步字段回填只改状态，不重建。
	app.update(func() {})
	tester.Advance(16 * time.Millisecond)
	if app.buildSeq != before {
		t.Fatalf("滑动途中 update 回填触发了整页重建：build %d→%d", before, app.buildSeq)
	}

	// 滑动落定、封面擦入还在跑：这次也不该立刻重建，等擦入收尾一起做。
	tester.Advance(songSwapDur)
	if app.npCoverWipeDir != 0 && app.buildSeq != before {
		t.Fatalf("封面擦入途中重建了：build %d→%d", before, app.buildSeq)
	}

	// 擦入结束后补上重建，旧层从树上摘掉。
	tester.Advance(npCoverWipeDur)
	if tester.HasText("晴天") {
		t.Fatal("动画收尾后旧歌名还挂在树上")
	}
	if !tester.HasText("七里香") {
		t.Fatalf("收尾后应只剩新歌名；当前文本：%v", tester.Texts())
	}
}

// TestNowPlayingSongChangeSlidesText 确认换曲滑动真的接在页面元信息上：
// 换曲瞬间旧的歌名还在（滑出层），动画结束后旧层被摘掉、只剩新歌名。
func TestNowPlayingSongChangeSlidesText(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 255, A: 255})
	tester.Advance(450 * time.Millisecond)
	tester.Frame()
	if app.npK < 1 {
		t.Fatalf("正在播放页还没落定：进度 %v", app.npK)
	}

	app.PL.PlayList([]player.Song{
		{Mid: "m1", Title: "晴天", Artists: "周杰伦", Album: "叶惠美", Interval: 269},
		{Mid: "m2", Title: "七里香", Artists: "周杰伦", Album: "七里香", Interval: 299},
	}, 0)
	app.PL.Next(false)
	app.invalidate()
	tester.Frame()

	if app.npSwap.at.IsZero() {
		t.Fatal("下一首没有起换曲滑动")
	}
	if app.npSwap.dir != 1 {
		t.Fatalf("下一首的滑动方向 = %d，期望 +1", app.npSwap.dir)
	}
	if !tester.HasText("晴天") {
		t.Fatal("换曲瞬间旧歌名应该还在滑出层里")
	}

	tester.Advance(songSwapDur + 40*time.Millisecond)
	tester.Frame()
	if tester.HasText("晴天") {
		t.Fatal("动画结束后旧歌名还挂在树上")
	}
	if !tester.HasText("七里香") {
		t.Fatalf("动画结束后应显示新歌名；当前文本：%v", tester.Texts())
	}
}
