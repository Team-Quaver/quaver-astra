package appui

import (
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/ui"
)

// ===== 歌名/歌手/专辑的单行内滚动 =====
//
// 用户反馈：走带控制条与正在播放页的歌名、歌手、专辑超长时被截断成「…」，
// 后半截看不到是谁。改成超长时在这一行里来回滚动。
//
// 这里守三条：
//  1. 滚动相位是「行首停 → 滑到行尾 → 停 → 滑回」的循环，且起点为零值时不动
//     （首帧、测试环境、桌面要求减少动效时都不会把文字藏起来）；
//  2. 超长时这两处真的在滚动——滚动是绘制期的，视图不重建；
//  3. 放得下时不滚动，也不占帧链（对照用例：短歌名同一时间窗内画面不变）。

// TestMarqueeOffsetPingPong 钉住滚动曲线：两端各停一段，行程内单调，
// 一个周期后回到行首。
func TestMarqueeOffsetPingPong(t *testing.T) {
	base := time.Unix(1_700_000_000, 0)
	dist := float32(120)
	travel := time.Duration(float64(dist) / marqueeSpeed * float64(time.Second))

	if got := marqueeOffsetAt(base, time.Time{}, dist); got != 0 {
		t.Errorf("起点为零值时应停在行首，实测 %v", got)
	}
	if got := marqueeOffsetAt(base, base, 0); got != 0 {
		t.Errorf("放得下（dist=0）时不应滚动，实测 %v", got)
	}
	if got := marqueeOffsetAt(base.Add(marqueeHold/2), base, dist); got != 0 {
		t.Errorf("行首停留期内应停在行首，实测 %v", got)
	}
	mid := marqueeOffsetAt(base.Add(marqueeHold+travel/2), base, dist)
	if mid <= 0 || mid >= dist {
		t.Errorf("去程中段应落在两端之间，实测 %v（溢出量 %v）", mid, dist)
	}
	if got := marqueeOffsetAt(base.Add(marqueeHold+travel), base, dist); got != dist {
		t.Errorf("滑到行尾应正好是溢出量 %v，实测 %v", dist, got)
	}
	if got := marqueeOffsetAt(base.Add(marqueeHold+travel+marqueeHold/2), base, dist); got != dist {
		t.Errorf("行尾停留期内应停在行尾，实测 %v", got)
	}
	back := marqueeOffsetAt(base.Add(2*marqueeHold+travel+travel/2), base, dist)
	if back <= 0 || back >= dist {
		t.Errorf("回程中段应落在两端之间，实测 %v", back)
	}
	if got := marqueeOffsetAt(base.Add(2*marqueeHold+2*travel), base, dist); got != 0 {
		t.Errorf("一个周期后应回到行首，实测 %v", got)
	}
}

// TestMarqueeTextFlattensNewlines：滚动只有一行，混进来的换行必须压成空格，
// 否则排版会变成两行、偏移算错。
func TestMarqueeTextFlattensNewlines(t *testing.T) {
	if got := marqueeText("晴天"); got != "晴天" {
		t.Errorf("没有换行时不应改动，实测 %q", got)
	}
	if got := marqueeText("晴天\n叶惠美\tLive"); got != "晴天 叶惠美 Live" {
		t.Errorf("换行/制表应压成空格，实测 %q", got)
	}
}

// marqueeRegionDiff 数两块画面在 r 里有明显差别的像素。
func marqueeRegionDiff(a, b *image.RGBA, r ui.Rect) int {
	area := rectPx(a, r)
	n := 0
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			ca, cb := at(a, x, y), at(b, x, y)
			if absDiff(int(ca.R), int(cb.R))+absDiff(int(ca.G), int(cb.G))+absDiff(int(ca.B), int(cb.B)) > 60 {
				n++
			}
		}
	}
	return n
}

// longSong 用同一 mid 换内容：换曲滑动、封面擦入与取色探测都不会被触发，
// 画面里唯一会动的就是这两行文字，滚动才测得准。
//
// 溢出量刻意只留几十到几百 DIP：测试的时间窗（约 3.3s）扣掉行首停留 1.6s
// 后只够滑一小段；若把文字堆到几千 DIP 宽，整条滑程要几十秒，采样点上的
// 位移落在缓动曲线起始的零点几 DIP 上，像素差会被字体度量与取整带走。
// 保持足够溢出才能让这段时间窗里真的看得出位移，又不至于把滑程拖到
// 测试等不起。
func longSong() player.Song {
	return player.Song{
		Mid: "m1", Title: strings.Repeat("晴天 ", 10),
		Artists: strings.Repeat("周杰伦 ", 10), Album: strings.Repeat("叶惠美 ", 10),
		AlbumPmid: "001Qu4I30VtaFH", Interval: 269,
	}
}

// TestNowPlayingMetaScrollsWhenOverflowing：正在播放页的歌名与「歌手 · 专辑」
// 超长时在单行内滚动，而不是截断成「…」。
func TestNowPlayingMetaScrollsWhenOverflowing(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})
	app.PL.PlayList([]player.Song{longSong()}, 0)
	tester.Advance(2 * time.Second)
	tester.Frame()

	for _, key := range []string{"np-title", "np-sub"} {
		run, ok := app.marquee.run(key)
		if !ok || run.dist <= 0 {
			t.Fatalf("%s 应进入单行滚动（run=%+v, ok=%v）", key, run, ok)
		}
	}

	// 左侧封面/信息列：封面落定后这里只有那两行文字会动。
	region := ui.Rect{X: npPadX, Y: npPadY, W: npSideW, H: testWinH - barH - npPadY - 24}
	base := tester.Image()
	moved := false
	// 与滚动开始前的基线比，而不是只比相邻两次采样：整段采样窗口可能正好
	// 落在行首/行尾停留或缓动起点，每 400ms 的相邻位移可能小到不足一像素
	// （字体度量不同时滑程更长），但相对基线的累计位移仍能证明文字在动。
	// 完全没滚动时每一帧都会与基线一致，断言仍然有效。
	for i := 0; i < 8 && !moved; i++ {
		tester.Advance(400 * time.Millisecond)
		if marqueeRegionDiff(base, tester.Image(), region) > 0 {
			moved = true
		}
	}
	if !moved {
		t.Error("正在播放页的歌名/歌手区域在滚动周期内没有变化：超长内容没有滚动")
	}
}

// TestNowPlayingMetaStaysStillWhenItFits 是上一条的对照：放得下时不滚动，
// 同一时间窗内那块区域不能有变化（顺带证明上一条的差异确实来自滚动）。
func TestNowPlayingMetaStaysStillWhenItFits(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})
	tester.Advance(2 * time.Second)
	tester.Frame()

	for _, key := range []string{"np-title", "np-sub"} {
		if run, ok := app.marquee.run(key); ok {
			t.Errorf("%s 放得下却记了滚动时钟（run=%+v）", key, run)
		}
	}

	region := ui.Rect{X: npPadX, Y: npPadY, W: npSideW, H: testWinH - barH - npPadY - 24}
	prev := tester.Image()
	for i := 0; i < 8; i++ {
		tester.Advance(400 * time.Millisecond)
		cur := tester.Image()
		if n := marqueeRegionDiff(prev, cur, region); n > 0 {
			t.Fatalf("放得下时不该滚动，第 %d 步却有 %d 个像素变了", i, n)
		}
		prev = cur
	}
}

// TestPlayerBarMetaScrollsWhenOverflowing：走带控制条上的歌名与歌手同理，
// 页面收起时那一块也在滚动。
func TestPlayerBarMetaScrollsWhenOverflowing(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})
	app.PL.PlayList([]player.Song{longSong()}, 0)
	closeNPBar(t, app, tester)
	tester.Advance(2 * time.Second)
	tester.Frame()

	for _, key := range []string{"bar-title", "bar-sub"} {
		run, ok := app.marquee.run(key)
		if !ok || run.dist <= 0 {
			t.Fatalf("%s 应进入单行滚动（run=%+v, ok=%v）", key, run, ok)
		}
	}

	r, ok := tester.Find("正在播放")
	if !ok {
		t.Fatalf("播放条歌曲信息区没找到；当前帧文本：%v", tester.Texts())
	}
	base := tester.Image()
	moved := false
	for i := 0; i < 8 && !moved; i++ {
		tester.Advance(400 * time.Millisecond)
		if marqueeRegionDiff(base, tester.Image(), r) > 0 {
			moved = true
		}
	}
	if !moved {
		t.Error("走带控制条的歌名/歌手区域在滚动周期内没有变化：超长内容没有滚动")
	}
}
