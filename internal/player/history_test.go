package player

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/conf"
)

// TestPlayHistoryRecordsPlayedSongsAndPersists 是本地播放历史的主链路：
// 成功起播才记，最近播放在前，换音质不重复，重启后仍能读回。
func TestPlayHistoryRecordsPlayedSongsAndPersists(t *testing.T) {
	dir := t.TempDir()
	prefs := conf.Open(dir)
	eng := &fakeEngine{}
	be := &liveBackend{loggedIn: true}
	p := New(be, eng, prefs)

	p.PlayList([]Song{
		{
			Mid: "a", Title: "晴天", Artists: "周杰伦", Album: "叶惠美",
			AlbumMid: "al1", SongID: 1, SongType: 1, MediaMid: "ma", Interval: 100,
		},
		{
			Mid: "b", Title: "夜曲", Artists: "周杰伦", Album: "十一月的萧邦",
			SongID: 2, SongType: 1, Interval: 100,
		},
	}, 0)
	wait(t, func() bool { return !p.Loading() && len(p.PlayHistory()) == 1 })

	h := p.PlayHistory()
	if h[0].Song.Mid != "a" || h[0].PlayedAt.IsZero() {
		t.Fatalf("首条播放历史 = %+v，期望 a 且带时间", h[0])
	}
	if h[0].Song.MediaMid != "ma" || h[0].Song.Album != "叶惠美" {
		t.Fatalf("历史里的曲目快照丢了字段：%+v", h[0].Song)
	}

	// 第二首：最近播放在前。
	p.Jump(1)
	wait(t, func() bool { return !p.Loading() && len(p.PlayHistory()) == 2 })
	h = p.PlayHistory()
	if h[0].Song.Mid != "b" || h[1].Song.Mid != "a" {
		t.Fatalf("播放历史顺序 = %s,%s，期望 b,a", h[0].Song.Mid, h[1].Song.Mid)
	}
	firstB := h[0].PlayedAt

	// 换音质是同一轮播放：不能把 b 拆成两条，也不该把时间往后刷新。
	p.SwitchQuality("320")
	wait(t, func() bool { return !p.Loading() })
	time.Sleep(20 * time.Millisecond)
	h = p.PlayHistory()
	if len(h) != 2 || h[0].Song.Mid != "b" {
		t.Fatalf("换音质后历史 = %+v，期望仍只有 a,b 两条", h)
	}
	if !h[0].PlayedAt.Equal(firstB) {
		t.Errorf("换音质不应更新时间：%v → %v", firstB, h[0].PlayedAt)
	}

	// 重新播 a：同一首歌只留一条，移到最前并刷新时间。
	p.Jump(0)
	// 重播不改变条数（仍为 2），必须等第一条真的换成 a，否则会在后台
	// recordPlayed 落地前读到旧顺序 b,a（-race 下还会把落盘留到 TempDir 清理之后）。
	wait(t, func() bool {
		h := p.PlayHistory()
		return !p.Loading() && len(h) == 2 && h[0].Song.Mid == "a"
	})
	h = p.PlayHistory()
	if h[0].Song.Mid != "a" || h[1].Song.Mid != "b" {
		t.Fatalf("重播后历史顺序 = %s,%s，期望 a,b", h[0].Song.Mid, h[1].Song.Mid)
	}

	// 独立文件落盘；重启（同一配置目录）能读回完整快照。
	if _, err := os.Stat(filepath.Join(dir, playHistoryFile)); err != nil {
		t.Fatalf("播放历史没有落盘：%v", err)
	}
	p2 := New(&liveBackend{loggedIn: true}, &fakeEngine{}, prefs)
	restored := p2.PlayHistory()
	if len(restored) != 2 || restored[0].Song.Mid != "a" || restored[1].Song.Mid != "b" {
		t.Fatalf("重启后历史 = %+v，期望 a,b", restored)
	}
	if restored[0].Song.MediaMid != "ma" || restored[0].Song.Album != "叶惠美" {
		t.Fatalf("重启后曲目快照不完整：%+v", restored[0].Song)
	}

	// 清空也要落盘。
	p2.ClearPlayHistory()
	if got := p2.PlayHistory(); len(got) != 0 {
		t.Fatalf("清空后还有 %d 条", len(got))
	}
	p3 := New(&liveBackend{loggedIn: true}, &fakeEngine{}, prefs)
	if got := p3.PlayHistory(); len(got) != 0 {
		t.Fatalf("清空后重启又出现了 %d 条", len(got))
	}
}

// TestPlayHistoryWaitsForActualPlayback 只装载成暂停态（删掉当前曲后自动
// 就位下一首）不算播放过；按下播放才开始记，之后暂停续播不重复记。
func TestPlayHistoryWaitsForActualPlayback(t *testing.T) {
	p := New(&liveBackend{loggedIn: true}, &fakeEngine{}, fakePrefs{})
	p.PlayList([]Song{
		{Mid: "a", Title: "稻香", SongID: 1, SongType: 1, Interval: 100},
		{Mid: "b", Title: "七里香", SongID: 2, SongType: 1, Interval: 100},
	}, 0)
	wait(t, func() bool { return !p.Loading() && len(p.PlayHistory()) == 1 })

	p.RemoveAt(0) // 删当前曲：下一首只装载为暂停态
	wait(t, func() bool { return !p.Loading() })
	if got := p.PlayHistory(); len(got) != 1 || got[0].Song.Mid != "a" {
		t.Fatalf("暂停态装载被误记为播放：%+v", got)
	}

	p.Play()
	wait(t, func() bool { return len(p.PlayHistory()) == 2 })
	if got := p.PlayHistory(); got[0].Song.Mid != "b" {
		t.Fatalf("按下播放后第一条应是 b，实得 %+v", got)
	}

	p.Pause()
	p.Play()
	time.Sleep(20 * time.Millisecond)
	if got := p.PlayHistory(); len(got) != 2 {
		t.Fatalf("暂停续播不应重复记录：%+v", got)
	}
}

// TestPlayHistoryPausedSetEngineDoesNotPoisonNext 回归：暂停态切后端后
// historyKeep 曾经被无条件置位且没有身份校验，Next() 起播新歌时永远不会
// 重置 historyMarked → 下一首整个丢失在本地播放历史里。
func TestPlayHistoryPausedSetEngineDoesNotPoisonNext(t *testing.T) {
	p := New(&liveBackend{loggedIn: true}, &fakeEngine{}, conf.Open(t.TempDir()))
	p.PlayList([]Song{
		{Mid: "a", Title: "稻香", SongID: 1, SongType: 1, Interval: 100},
		{Mid: "b", Title: "七里香", SongID: 2, SongType: 1, Interval: 100},
	}, 0)
	wait(t, func() bool { return !p.Loading() && len(p.PlayHistory()) == 1 })

	p.Pause()
	p.SetEngine(&fakeEngine{})
	p.Next(false)
	wait(t, func() bool { return !p.Loading() && len(p.PlayHistory()) == 2 })
	got := p.PlayHistory()
	if len(got) != 2 || got[0].Song.Mid != "b" || got[1].Song.Mid != "a" {
		t.Fatalf("暂停态切后端后下一首历史 = %+v，期望 [b a]", got)
	}
}

// TestPlayHistoryIgnoresFailedLoads 加载失败/自动跳过的坏档不算播放历史。
func TestPlayHistoryIgnoresFailedLoads(t *testing.T) {
	eng := &fakeEngine{openErr: func(string, float64) (string, bool) {
		return "mpv 载入失败", false
	}}
	p := New(&liveBackend{loggedIn: true}, eng, fakePrefs{})
	p.PlayList([]Song{{Mid: "bad", SongID: 1, SongType: 1, Interval: 100}}, 0)
	wait(t, func() bool { return !p.Loading() && p.Error() != "" })
	if got := p.PlayHistory(); len(got) != 0 {
		t.Fatalf("打不开的曲目被记进历史：%+v", got)
	}
}

// TestPlayHistoryCapsAndDedupes 历史有上限，且同一身份键只占一行：
// 单曲循环或反复听同一首不会把整页铺满重复记录。
func TestPlayHistoryCapsAndDedupes(t *testing.T) {
	h := newPlayHistory(fakePrefs{})
	base := time.Unix(1_700_000_000, 0)
	for i := 0; i < maxPlayHistory+8; i++ {
		h.add(Song{Mid: fmt.Sprintf("m%d", i)}, base.Add(time.Duration(i)*time.Second))
	}
	got := h.list()
	if len(got) != maxPlayHistory {
		t.Fatalf("历史上限 = %d，期望 %d", len(got), maxPlayHistory)
	}

	h.add(got[len(got)-1].Song, base.Add(24*time.Hour))
	got = h.list()
	if len(got) != maxPlayHistory {
		t.Fatalf("重播旧歌后条数 = %d，期望仍为 %d", len(got), maxPlayHistory)
	}
	if got[0].Song.Mid != "m8" {
		t.Fatalf("重播后旧歌没有移到最前：%s", got[0].Song.Mid)
	}
}
