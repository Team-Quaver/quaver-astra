package appui

import (
	"fmt"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/conf"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

// settleSticky 让吸顶形变的极轻收尾缓动有时间落定。
func settleSticky(t *testing.T, tester *ui.Tester) {
	t.Helper()
	tester.Advance(300 * time.Millisecond)
	tester.Frame()
}

// TestStickyMorphFollowsScrollAcrossFourPositions 守用户反馈的「吸顶条滚到
// 后面就吸不住了」与后续的连续形变要求：
//
// 根因：旧实现依赖 MyGo 的 Position Sticky，且由滚动信号直接推高度/Show，
// Sticky 的位移受父内容盒与自身在流内的高度约束，滚动到列表深处并伴随
// 重建时容易失效；同时旧封面/标题是占位条里另建的「小封面+文字」，切换
// 是硬切，没有连续形变，也没有滚动惯性。
//
// 现在改成滚动容器外的固定覆盖层：顶部 / 中间 / 完全吸顶 / 列表最底部
// 四个位置，背景条始终钉在页面顶部（y ≈ 顶栏底边）且高 56；大封面从
// 168 连续缩到吸顶条左侧的 36（位置同步上移），标题同理；滚动与形变过程
// 整页重建次数为 0；完全吸顶时列表首行仍在条下方；落定后动画帧停掉。
func TestStickyMorphFollowsScrollAcrossFourPositions(t *testing.T) {
	app, _, tester := playlistOrderFixture(t, 60, 60)
	windowMode(app)
	st := app.playlist[77]
	m := &st.sticky
	tester.Frame()
	if !m.headReady {
		t.Fatal("页头底边没有量到，吸顶进度无从算起")
	}
	span := m.headBottom - stickyBarHeight
	if span <= 0 {
		t.Fatalf("页头底边 %.1f 不足一个吸顶条高 %.1f", m.headBottom, float32(stickyBarHeight))
	}
	bar, ok := tester.Find("吸顶标题栏")
	if !ok {
		t.Fatalf("没找到吸顶背景条；文本：%v", tester.Texts())
	}
	if m.p != 0 || m.target != 0 {
		t.Fatalf("顶部应收起：p=%.3f target=%.3f", m.p, m.target)
	}
	if absF32(bar.Y-topBarH) > 1 || absF32(bar.H-stickyBarHeight) > 0.5 {
		t.Fatalf("顶部背景条位置/高度不对：y=%.1f h=%.1f（顶栏 %.1f）", bar.Y, bar.H, topBarH)
	}
	coverTop := mustFind(t, tester, "歌单封面")
	if absF32(coverTop.W-stickyCoverSize) > 1 || absF32(coverTop.H-stickyCoverSize) > 1 {
		t.Fatalf("顶部大封面尺寸应为 168，实际 %.1fx%.1f", coverTop.W, coverTop.H)
	}

	before := app.invalidateN.Load()

	// 中间：滚到半程并让弹簧落定，p≈0.5，封面尺寸介于 168 与 36 之间。
	st.scroll.ScrollTo(0, span*0.5)
	tester.Frame()
	if m.target < 0.45 || m.target > 0.55 {
		t.Fatalf("半程目标进度应为 0.5 左右，实际 %.3f", m.target)
	}
	if lag := m.target - m.p; lag <= 0 || lag > stickyFollowMaxLag+0.002 {
		t.Fatalf("半程应紧贴目标且保留极轻收尾：p=%.3f target=%.3f lag=%.3f", m.p, m.target, lag)
	}
	settleSticky(t, tester)
	if absF32(m.p-0.5) > 0.02 {
		t.Fatalf("半程落定 p=%.3f，期望 0.5", m.p)
	}
	bar, _ = tester.Find("吸顶标题栏")
	if absF32(bar.Y-topBarH) > 1 || absF32(bar.H-stickyBarHeight) > 0.5 {
		t.Fatalf("半程背景条位置/高度不对：y=%.1f h=%.1f", bar.Y, bar.H)
	}
	coverMid := mustFind(t, tester, "歌单封面")
	wantMid := float32(stickyCoverSize) + (stickySmallCover-stickyCoverSize)*0.5
	if absF32(coverMid.W-wantMid) > 2 || absF32(coverMid.H-wantMid) > 2 {
		t.Fatalf("半程封面尺寸应连续插值到 %.1f，实际 %.1fx%.1f", wantMid, coverMid.W, coverMid.H)
	}

	// 完全吸顶：滚到「页头底边 - 吸顶条高」，p=1，小封面在吸顶条左侧；
	// 列表首行（song 1）仍完整落在条下方。
	st.scroll.ScrollTo(0, span)
	tester.Frame()
	settleSticky(t, tester)
	if absF32(m.p-1) > 0.005 {
		t.Fatalf("完全吸顶 p=%.3f，期望 1", m.p)
	}
	bar, _ = tester.Find("吸顶标题栏")
	if absF32(bar.Y-topBarH) > 1 || absF32(bar.H-stickyBarHeight) > 0.5 {
		t.Fatalf("完全吸顶时背景条没钉在顶部：y=%.1f h=%.1f", bar.Y, bar.H)
	}
	coverFull := mustFind(t, tester, "歌单封面")
	if absF32(coverFull.W-stickySmallCover) > 1.5 || absF32(coverFull.H-stickySmallCover) > 1.5 {
		t.Fatalf("完全吸顶小封面应为 36，实际 %.1fx%.1f", coverFull.W, coverFull.H)
	}
	if absF32(coverFull.X-stickyCoverBaseX) > 1.5 || absF32(coverFull.Y-(topBarH+stickyCoverSmallY)) > 1.5 {
		t.Fatalf("完全吸顶小封面位置不对：(%.1f, %.1f)，期望 (%.1f, %.1f)",
			coverFull.X, coverFull.Y, float32(stickyCoverBaseX), float32(topBarH+stickyCoverSmallY))
	}
	first := mustFind(t, tester, "song 1")
	if first.Y < bar.Y+bar.H-1 {
		t.Errorf("吸顶条挡住列表首行：条底 %.1f，首行顶 %.1f", bar.Y+bar.H, first.Y)
	}
	title := mustFind(t, tester, "自建")
	if title.X < stickyTitleTargetX-2 {
		t.Errorf("吸顶标题没有移到小封面右侧：x=%.1f，期望 ≈%d", title.X, stickyTitleTargetX)
	}

	// 列表最底部：继续滚到 MaxY，吸顶条仍贴顶、封面保持小尺寸，不再脱开。
	st.scroll.ScrollTo(0, st.scroll.MaxY())
	tester.Frame()
	settleSticky(t, tester)
	if absF32(st.scroll.Y()-st.scroll.MaxY()) > 1 {
		t.Fatalf("没有滚到列表底部：y=%.1f max=%.1f", st.scroll.Y(), st.scroll.MaxY())
	}
	bar, _ = tester.Find("吸顶标题栏")
	if absF32(bar.Y-topBarH) > 1 || absF32(bar.H-stickyBarHeight) > 0.5 {
		t.Fatalf("滚到列表底部吸顶条脱开了：y=%.1f h=%.1f", bar.Y, bar.H)
	}
	coverEnd := mustFind(t, tester, "歌单封面")
	if absF32(coverEnd.W-stickySmallCover) > 1.5 || absF32(coverEnd.Y-(topBarH+stickyCoverSmallY)) > 1.5 {
		t.Fatalf("列表底部封面形变退回：%.1fx%.1f at (%.1f, %.1f)", coverEnd.W, coverEnd.H, coverEnd.X, coverEnd.Y)
	}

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

// TestStickyMorphProgressMonotonic 守住形变进度随滚动单调：依次往下滚
// 过几个位置，p 不会倒退；并且回落时能平滑缩回大封面。
func TestStickyMorphProgressMonotonic(t *testing.T) {
	app, _, tester := playlistOrderFixture(t, 60, 60)
	windowMode(app)
	st := app.playlist[77]
	m := &st.sticky
	tester.Frame()
	tester.Frame()
	span := m.headBottom - stickyBarHeight
	ys := []float32{0, span * 0.25, span * 0.5, span * 0.75, span, span + 200, st.scroll.MaxY()}
	prev := float32(-1)
	for _, y := range ys {
		st.scroll.ScrollTo(0, y)
		tester.Frame()
		// 动画进行中多次采样，p 应持续向前而不是忽大忽小。
		last := m.p
		for i := 0; i < 20; i++ {
			tester.Advance(16 * time.Millisecond)
			if m.p < last-1e-4 {
				t.Fatalf("y=%.0f 时进度倒退：%.4f -> %.4f", y, last, m.p)
			}
			last = m.p
		}
		settleSticky(t, tester)
		if m.p < prev-1e-4 {
			t.Fatalf("滚动到 y=%.0f 后进度倒退：%.4f -> %.4f", y, prev, m.p)
		}
		prev = m.p
	}
	if absF32(prev-1) > 0.005 {
		t.Fatalf("滚到底部后进度没到 1：%.3f", prev)
	}
	// 往回滚到顶部，封面/标题慢慢还原。
	st.scroll.ScrollTo(0, 0)
	tester.Frame()
	settleSticky(t, tester)
	if absF32(m.p) > 0.005 {
		t.Fatalf("滚回顶部后进度没归零：%.3f", m.p)
	}
	cover := mustFind(t, tester, "歌单封面")
	if absF32(cover.W-stickyCoverSize) > 1 {
		t.Fatalf("滚回顶部后大封面没有还原：宽 %.1f", cover.W)
	}
}

// TestStickyCollapsedDoesNotBlockClicks 守「收起态不拦点击」：
// 固定覆盖层铺满页面且 ZIndex 更高，但收起时必须把指针透传给页头按钮，
// 否则点「播放全部」会被透明层截胡。同时六个页面都要接上形变层。
func TestStickyCollapsedDoesNotBlockClicks(t *testing.T) {
	app, pl, tester := likedListApp(t, listActionSongs(12))
	windowMode(app)
	tester.Frame()
	tester.Frame()
	m := &app.liked.sticky
	if m.p != 0 {
		t.Fatalf("初始应收起：p=%.3f", m.p)
	}
	if err := tester.Click("播放全部"); err != nil {
		t.Fatalf("收起态下「播放全部」点不到（被覆盖层截了点击）：%v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cur, ok := pl.Current(); ok && cur.Mid == "m1" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if cur, ok := pl.Current(); !ok || cur.Mid != "m1" {
		t.Fatalf("收起态点击没有落到页头按钮：current=%q ok=%v", cur.Mid, ok)
	}
	// 列表行也必须在覆盖层下面正常响应双击（覆盖层铺满页面但 IgnoreInput）。
	for range 2 {
		if err := tester.Click("song 2"); err != nil {
			t.Fatalf("收起态下列表行点不到（被覆盖层截了点击）：%v", err)
		}
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cur, ok := pl.Current(); ok && cur.Mid == "m2" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if cur, ok := pl.Current(); !ok || cur.Mid != "m2" {
		t.Fatalf("收起态双击列表行没有生效：current=%q ok=%v", cur.Mid, ok)
	}
}

// TestStickyMorphOnAllSixPages 守住六类页面都接上了新的固定形变层：
// 歌手（圆形头像）、歌单、每日 30 首、我喜欢、播放历史、音乐网盘；滚到
// 深处后吸顶条都在顶部，封面缩到 36 并落在条左侧。
func TestStickyMorphOnAllSixPages(t *testing.T) {
	check := func(t *testing.T, app *App, tester *ui.Tester, scroll *ui.ScrollState, m *stickyMorph, coverLabel string) {
		t.Helper()
		windowMode(app)
		tester.Frame()
		tester.Frame()
		scroll.ScrollTo(0, scroll.MaxY()*0.8)
		tester.Frame()
		settleSticky(t, tester)
		bar, ok := tester.Find("吸顶标题栏")
		if !ok {
			t.Fatalf("页面缺少吸顶条；文本：%v", tester.Texts())
		}
		if absF32(bar.Y-topBarH) > 1 || absF32(bar.H-stickyBarHeight) > 0.5 {
			t.Fatalf("吸顶条位置/高度不对：y=%.1f h=%.1f", bar.Y, bar.H)
		}
		if m.p < 0.99 {
			t.Fatalf("滚到深处后进度应为 1，实际 %.3f", m.p)
		}
		cov := mustFind(t, tester, coverLabel)
		if absF32(cov.W-stickySmallCover) > 1.5 || absF32(cov.H-stickySmallCover) > 1.5 {
			t.Fatalf("%s 没缩成小封面：%.1fx%.1f", coverLabel, cov.W, cov.H)
		}
	}

	t.Run("playlist", func(t *testing.T) {
		app, _, tester := playlistOrderFixture(t, 60, 60)
		check(t, app, tester, app.playlist[77].scroll, &app.playlist[77].sticky, "歌单封面")
	})
	t.Run("singer", func(t *testing.T) {
		app, tester, st := singerScrollFixture(t)
		check(t, app, tester, st.scroll, &st.sticky, "歌手头像")
	})
	t.Run("daily", func(t *testing.T) {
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
		check(t, app, tester, app.daily.pageScroll, &app.daily.sticky, "每日 30 首封面")
	})
	t.Run("liked", func(t *testing.T) {
		app, _, tester := likedListApp(t, listActionSongs(40))
		check(t, app, tester, app.liked.pageScroll, &app.liked.sticky, "我喜欢封面")
	})
	t.Run("history", func(t *testing.T) {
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
		// 等路由入场动画结束，位置测量才是最终态。
		tester.Advance(400 * time.Millisecond)
		check(t, app, tester, app.history.pageScroll, &app.history.sticky, "播放历史封面")
	})
	t.Run("cloud", func(t *testing.T) {
		app, _, tester := cloudListApp(t, cloudTestItems(20))
		check(t, app, tester, app.cloud.scroll, &app.cloud.list.sticky, "音乐网盘封面")
	})
}

func absF32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// TestStickyExpandedBlocksBarClicksButNotBelow 守展开态点击边界：
// 用户看到一条完全不透明的吸顶条，点上去不能穿透到被它遮住的列表行
// （否则会误触看不见的行起播）。要求只拦 56 高条区，且不拦条下方行、
// 滚轮与滚动条。
func TestStickyExpandedBlocksBarClicksButNotBelow(t *testing.T) {
	app, pl, tester := likedListApp(t, listActionSongs(40))
	windowMode(app)
	tester.Frame()
	span := app.liked.sticky.headBottom - stickyBarHeight
	// 滚到条区下面正好压住第 3 首（song 3）：页头下方现在是 36 高的
	// 搜索/排序控件占位（原来 16 高），首行与后续行整体下移 20，滚动量
	// 相应加 20 才能让第 3 行中心落在顶栏下 56 高条区里。
	app.liked.pageScroll.ScrollTo(0, span+188)
	tester.Frame()
	settleSticky(t, tester)
	if app.liked.sticky.p < 0.99 {
		t.Fatalf("展开态 p=%.3f，期望 1", app.liked.sticky.p)
	}
	bar, ok := tester.Find("吸顶标题栏")
	if !ok {
		t.Fatalf("没找到吸顶条；文本：%v", tester.Texts())
	}
	under := mustFind(t, tester, "song 3")
	pt := ui.Point{X: 200, Y: bar.Y + bar.H/2}
	if pt.Y < under.Y || pt.Y > under.Y+under.H {
		t.Fatalf("夹具位置不对：条中心 y=%.1f，song 3 在 y=%.1f..%.1f", pt.Y, under.Y, under.Y+under.H)
	}
	// 在条区双击被遮住的 song 3：不应起播。
	for range 2 {
		tester.ClickAt(pt)
	}
	if cur, ok := pl.Current(); ok {
		t.Fatalf("展开态点击条区穿透到了被遮住的行：current=%q", cur.Mid)
	}
	// 条下方的行仍可双击起播。
	for range 2 {
		if err := tester.Click("song 5"); err != nil {
			t.Fatalf("条下方行点不到：%v", err)
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cur, ok := pl.Current(); ok && cur.Mid == "m5" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if cur, ok := pl.Current(); !ok || cur.Mid != "m5" {
		t.Fatalf("条下方行没有响应双击：current=%q ok=%v", cur.Mid, ok)
	}
	// 鼠标停在条上滚滚轮仍应滚页面（条把滚轮转发给外层 ScrollState）。
	before := app.liked.pageScroll.Y()
	tester.Scroll(ui.Point{X: 500, Y: bar.Y + bar.H/2}, 0, 120)
	tester.Frame()
	tester.Frame()
	if got := app.liked.pageScroll.Y(); got <= before+1 {
		t.Fatalf("在吸顶条上滚滚轮没有滚动页面：%.1f -> %.1f", before, got)
	}
}

// TestStickyActiveClearedOnLeave 守离开吸顶页后注销当前吸顶状态：
// paintTick 不再继续推进已卸载页面的弹簧。
func TestStickyActiveClearedOnLeave(t *testing.T) {
	app, _, tester := likedListApp(t, listActionSongs(20))
	windowMode(app)
	tester.Frame()
	if app.stickyActive != &app.liked.sticky {
		t.Fatal("吸顶页构建后没有登记 stickyActive")
	}
	app.liked.pageScroll.ScrollTo(0, 60)
	tester.Frame()
	app.Router.Push("/settings")
	tester.Frame()
	if app.stickyActive != nil {
		t.Fatal("离开吸顶页后 stickyActive 仍指向已卸载页面的形变状态")
	}
}

// TestStickyFollowLagAndSettle 守用户反馈「形变慢半拍、不跟手」：
// 旧临界阻尼弹簧对匀速滚动的稳态滞后是 2v/ω（ω=14 时几乎落后整个形变
// 行程）。现在改成带上限的一阶指数跟随：持续滚动每 16ms 40px 时滞后
// 峰值 ≤0.05、稳态 ≤0.03；停止后 ≤150ms 落定且不过冲；整页重建 0 次。
func TestStickyFollowLagAndSettle(t *testing.T) {
	newApp := func() (*App, *player.Player, *ui.Tester) {
		app, pl, tester := likedListApp(t, listActionSongs(40))
		windowMode(app)
		tester.Frame()
		tester.Frame()
		return app, pl, tester
	}

	t.Run("continuous-scroll-then-stop", func(t *testing.T) {
		app, _, tester := newApp()
		m := &app.liked.sticky
		before := app.invalidateN.Load()
		var peak, steady float32
		for i := 0; i < 3; i++ {
			tester.Scroll(ui.Point{X: 500, Y: 350}, 0, 40)
			lag := absF32(m.p - m.target)
			if lag > peak {
				peak = lag
			}
			if i > 0 && lag > steady {
				steady = lag
			}
		}
		if peak > 0.05 {
			t.Fatalf("持续滚动滞后峰值 %.3f，超过 0.05（p=%.3f target=%.3f）", peak, m.p, m.target)
		}
		if steady > 0.03 {
			t.Fatalf("持续滚动稳态滞后 %.3f，超过 0.03", steady)
		}
		// 停止滚动：逐帧落定，必须 ≤150ms、单调、不过冲。
		if m.p == m.target {
			t.Fatalf("夹具没有留下收尾空间：p=target=%.3f", m.p)
		}
		start := tester.Now()
		prev := m.p
		frames := 0
		for m.p != m.target && frames < 40 {
			tester.Frame()
			frames++
			if m.p < prev-1e-5 {
				t.Fatalf("落定时进度倒退：%.4f -> %.4f", prev, m.p)
			}
			if m.p > m.target+1e-5 {
				t.Fatalf("落定过冲：p=%.4f target=%.4f", m.p, m.target)
			}
			prev = m.p
		}
		if elapsed := tester.Now().Sub(start); elapsed > 150*time.Millisecond {
			t.Fatalf("停止滚动后落定 %v，超过 150ms（%d 帧）", elapsed, frames)
		}
		if got := app.invalidateN.Load(); got != before {
			t.Fatalf("跟随过程触发了 %d 次整页重建（应为 0）", got-before)
		}
		if app.paintTicking {
			t.Error("落定后绘制期帧链仍在空转")
		}
	})

	t.Run("big-jump", func(t *testing.T) {
		app, _, tester := newApp()
		m := &app.liked.sticky
		before := app.invalidateN.Load()
		app.liked.pageScroll.ScrollTo(0, m.headBottom+300)
		tester.Frame()
		if lag := absF32(m.p - m.target); lag > 0.05 {
			t.Fatalf("大跳后滞后 %.3f，超过 0.05（p=%.3f target=%.3f）", lag, m.p, m.target)
		}
		start := tester.Now()
		prev := m.p
		frames := 0
		for m.p != m.target && frames < 40 {
			tester.Frame()
			frames++
			if m.p < prev-1e-5 {
				t.Fatalf("大跳落定进度倒退：%.4f -> %.4f", prev, m.p)
			}
			if m.p > m.target+1e-5 {
				t.Fatalf("大跳落定过冲：p=%.4f target=%.4f", m.p, m.target)
			}
			prev = m.p
		}
		if elapsed := tester.Now().Sub(start); elapsed > 150*time.Millisecond {
			t.Fatalf("大跳后落定 %v，超过 150ms（%d 帧）", elapsed, frames)
		}
		if got := app.invalidateN.Load(); got != before {
			t.Fatalf("大跳形变触发了 %d 次整页重建（应为 0）", got-before)
		}
	})
}
