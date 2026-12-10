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
