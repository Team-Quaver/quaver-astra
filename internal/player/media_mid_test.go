package player

import (
	"sync"
	"testing"
)

// mediaMidBackend 记录起播时实际传给后端的 media_mid。
type mediaMidBackend struct {
	liveBackend
	mu  sync.Mutex
	got string
}

func (b *mediaMidBackend) Resolve(mid, mediaMid string, songType int64, tier string, dep []string, durationMs int64) (*StreamInfo, error) {
	b.mu.Lock()
	b.got = mediaMid
	b.mu.Unlock()
	return &StreamInfo{URL: "http://x/" + mid, Tier: tier, TierLabel: tier}, nil
}

// TestResolvePassesSongMediaMid 锁住取流契约：file.media_mid 必须随起播
// 一起交给后端。留空时后端只能用歌曲 mid 拼高档位文件名，上游按「文件
// 不存在」回退，无损/320K MP3 会静默掉到 320ogg。
func TestResolvePassesSongMediaMid(t *testing.T) {
	be := &mediaMidBackend{liveBackend: liveBackend{loggedIn: true}}
	p := New(be, &fakeEngine{}, fakePrefs{})
	p.OnNotify(func() {})
	p.Boot()
	p.PlayList([]Song{{Mid: "mid1", MediaMid: "media1", SongID: 1, SongType: 1, Interval: 100}}, 0)

	wait(t, func() bool { return p.Stream() != nil })
	be.mu.Lock()
	got := be.got
	be.mu.Unlock()
	if got != "media1" {
		t.Fatalf("Resolve mediaMid = %q, want %q", got, "media1")
	}
}

// TestRestoredSessionKeepsMediaMid 锁住会话存档里的 media_mid：重启后队列
// 从存档还原，按播放仍必须把 file.media_mid 交给后端。丢了它，高档位文件名
// 只能拿歌曲 mid 拼，上游按「文件不存在」静默降档——ZHU《Take My Soul》
// （mid=004GecVY3pnHa3 / media_mid=003WHNKV1CpO4Y）就是这么变成「有 FLAC
// 却播不到」的。
func TestRestoredSessionKeepsMediaMid(t *testing.T) {
	const (
		mid      = "004GecVY3pnHa3"
		mediaMid = "003WHNKV1CpO4Y"
	)
	prefs := newMapPrefs()
	p1 := New(&liveBackend{loggedIn: true}, &fakeEngine{}, prefs)
	p1.OnNotify(func() {})
	p1.Boot()
	p1.PlayList([]Song{{Mid: mid, MediaMid: mediaMid, SongID: 1, SongType: 1, Interval: 100}}, 0)
	wait(t, func() bool { return p1.Stream() != nil })
	p1.Close() // 同步落盘

	// —— 重启：队列从存档还原，不自动起播 ——
	be := &mediaMidBackend{liveBackend: liveBackend{loggedIn: true}}
	p2 := New(be, &fakeEngine{}, prefs)
	p2.OnNotify(func() {})
	p2.Boot()
	if q := p2.Queue(); len(q) != 1 || q[0].MediaMid != mediaMid {
		t.Fatalf("恢复的队列丢了 media_mid: %+v", q)
	}

	p2.PlayOrPause()
	wait(t, func() bool { return p2.Stream() != nil })
	be.mu.Lock()
	got := be.got
	be.mu.Unlock()
	if got != mediaMid {
		t.Fatalf("重启后 Resolve mediaMid = %q, want %q", got, mediaMid)
	}
}
