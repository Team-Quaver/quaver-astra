package appui

import (
	"fmt"
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/conf"

	"github.com/Team-Quaver/quaver-astra/internal/player"
)

// TestLyricDelayMovesCurrentLineAndSeek：延迟调的是歌词渲染时钟——
// 位置 1.9s 时第二句当前，延后 0.2s 后（时钟 1.7s）回到第一句；点歌词行
// 跳转要把延迟加回行起始时间，否则点第二句会被唱到第一句上。
func TestLyricDelayMovesCurrentLineAndSeek(t *testing.T) {
	eng := &seekEngine{}
	app, tester := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, testQRCXML, "", eng)
	tester.Advance(450 * time.Millisecond)
	app.PL.SeekTo(1.9 / 269)
	tester.Frame()

	large := mustFind(t, tester, "第二年")
	cur, _ := app.PL.Current()
	app.setLyricDelayMs(cur, 200)
	tester.Frame()
	small := mustFind(t, tester, "第二年")
	if small.H >= large.H-0.5 {
		t.Fatalf("延后 0.2s 后第二句没有退出当前句（行高 %.1f → %.1f）", large.H, small.H)
	}

	// 延迟 0.5s：第二句起始 2.0s 应跳到 2.5s 才成为当前句。
	app.setLyricDelayMs(cur, 500)
	tester.Frame()
	if err := tester.Click("第二年"); err != nil {
		t.Fatalf("点不到歌词行：%v", err)
	}
	if got := eng.Position(); math.Abs(got-2.5) > 0.02 {
		t.Fatalf("延迟 0.5s 时点第二句 seek 到 %.2fs，期望 2.50s", got)
	}
}

// TestLyricDelayFollowsSongSwitch：延迟按歌曲隔离，切到另一首后读数/时钟
// 回到该曲自己的值。
func TestLyricDelayFollowsSongSwitch(t *testing.T) {
	app, p, _ := npMenuApp(t, testQRCXML)
	s1, _ := p.Current()
	app.setLyricDelayMs(s1, 400)
	if got := app.lyricDelayMs(s1); got != 400 {
		t.Fatalf("m1 delay = %d", got)
	}
	if got := app.lyricClockAt(2.0); math.Abs(got-1.6) > 1e-6 {
		t.Errorf("m1 时钟 = %.2f，期望 1.60", got)
	}
	// 直接换当前曲（不经过菜单）：同一 App 的 store 应按新曲键返回 0。
	p.PlayList([]player.Song{{Mid: "m2", Title: "第二首", Artists: "周杰伦", Interval: 200}}, 0)
	deadline := time.Now().Add(3 * time.Second)
	for {
		cur, ok := p.Current()
		_, st := p.LyricLines()
		if ok && cur.Mid == "m2" && st == "ok" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("切到 m2 后歌词未就绪")
		}
		time.Sleep(2 * time.Millisecond)
	}
	if got := app.lyricDelayMs(s1); got != 400 {
		t.Errorf("切歌后 m1 的延迟没保住：%d", got)
	}
	cur2, _ := p.Current()
	if got := app.lyricDelayMs(cur2); got != 0 {
		t.Errorf("m2 的 delay = %d，期望 0", got)
	}
	if got := app.lyricClockAt(2.0); math.Abs(got-2.0) > 1e-6 {
		t.Errorf("m2 时钟 = %.2f，期望 2.00", got)
	}
}

// TestLyricDelayPersistedEntriesAreBounded：一歌一项的歌词延迟不能无上限
// 落盘；超过上限时按最久未调整淘汰，当前曲始终保留。
func TestLyricDelayPersistedEntriesAreBounded(t *testing.T) {
	dir := t.TempDir()
	app := &App{Conf: conf.Open(dir)}
	for i := 0; i < lyricDelayMaxEntries+25; i++ {
		app.setLyricDelayMs(player.Song{Mid: fmt.Sprintf("m%d", i)}, 100)
	}
	if got := len(app.lyricDelay.values); got > lyricDelayMaxEntries {
		t.Fatalf("歌词延迟条目 = %d，超过上限 %d", got, lyricDelayMaxEntries)
	}
	// 新写入的歌必须保留，最旧的应被淘汰。
	if got := app.lyricDelayMs(player.Song{Mid: fmt.Sprintf("m%d", lyricDelayMaxEntries+24)}); got != 100 {
		t.Fatalf("最新曲目延迟 = %d，期望 100", got)
	}
	if got := app.lyricDelayMs(player.Song{Mid: "m0"}); got != 0 {
		t.Fatalf("最旧曲目延迟 = %d，应已被淘汰为 0", got)
	}
}
