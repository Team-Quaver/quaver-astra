package appui

import (
	"image/color"
	"sync"
	"testing"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/smedia"
)

// recordingMedia 记录系统媒体中心收到的快照，供测试断言位置回写。
type recordingMedia struct {
	mu    sync.Mutex
	snaps []smedia.Snapshot
}

func (*recordingMedia) AttachWindow(uintptr) {}

func (r *recordingMedia) Update(s smedia.Snapshot) {
	r.mu.Lock()
	r.snaps = append(r.snaps, s)
	r.mu.Unlock()
}

func (*recordingMedia) Close() {}

func (r *recordingMedia) last() (smedia.Snapshot, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.snaps) == 0 {
		return smedia.Snapshot{}, false
	}
	return r.snaps[len(r.snaps)-1], true
}

// TestMediaPositionRefreshesDuringPlayback 守住播放心跳对媒体中心的回写：
// Update 原先只挂在 OnNotify（状态变化）上，整首歌的进度都停在起播时刻，
// D-Bus 查询 Position 得到的是旧值（用户反馈的“时间对不上”）。
func TestMediaPositionRefreshesDuringPlayback(t *testing.T) {
	eng := &seekEngine{pos: 30.4}
	app, _ := npTestAppEngine(t, color.RGBA{R: 96, G: 148, B: 210, A: 255}, testQRCXML, "", eng)
	rec := &recordingMedia{}
	app.media = rec
	// App.New 会注册 onTick；测试直接构造 App，得自己补上。
	app.PL.OnTick(app.onTick)
	app.PL.StartTicker()
	t.Cleanup(app.PL.Close)

	// 等心跳把第一次播放位置同步进来。
	waitPos := func(min float64) smedia.Snapshot {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for {
			if s, ok := rec.last(); ok && s.Playing && s.Position >= min {
				return s
			}
			if time.Now().After(deadline) {
				s, _ := rec.last()
				t.Fatalf("媒体中心未收到位置 >= %.1f 的播放中快照（最后快照 %+v）", min, s)
			}
			time.Sleep(2 * time.Millisecond)
		}
	}

	first := waitPos(30)
	if !first.HasTrack || first.TrackID != "m1" {
		t.Fatalf("快照曲目不对：%+v", first)
	}

	// 模拟播放推进：越过整秒后必须再回写一次，而不是停在 30.4。
	eng.set(31.6)
	next := waitPos(31.5)
	if next.Position < 31.5 {
		t.Fatalf("播放推进后媒体中心位置仍停在 %.2f", next.Position)
	}
}
