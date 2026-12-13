package player

import (
	"sync"
	"testing"
)

// mimeBackend 给出的流带后端声明的 mime（真实链路上 /stream/resolve 会回
// audio/flac 之类），用来验证容器提示确实在 OpenURL 之前交到了引擎手上。
type mimeBackend struct {
	liveBackend
	mime string
}

func (b *mimeBackend) Resolve(mid, mediaMid string, songType int64, tier string, dep []string, durationMs int64) (*StreamInfo, error) {
	return &StreamInfo{
		URL: "http://x/" + mid + "/" + tier, Tier: tier, TierLabel: tier,
		Token: "token-" + mid, Mime: b.mime,
	}, nil
}

// hintEngine 记录容器提示与载入的先后顺序：中继 URL 没有文件后缀，引擎要靠
// 提示选解码器，晚于 OpenURL 到达就等于没给。
type hintEngine struct {
	fakeEngine
	mu   sync.Mutex
	seq  []string
	mime string
	tier string
}

func (e *hintEngine) SetFormatHint(mime, tier string) {
	e.mu.Lock()
	e.seq = append(e.seq, "hint")
	e.mime, e.tier = mime, tier
	e.mu.Unlock()
}

func (e *hintEngine) OpenURL(url string, startFrac, dur float64, autoplay bool) error {
	e.mu.Lock()
	e.seq = append(e.seq, "open")
	e.mu.Unlock()
	return e.fakeEngine.OpenURL(url, startFrac, dur, autoplay)
}

func (e *hintEngine) snapshot() ([]string, string, string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.seq...), e.mime, e.tier
}

// TestFormatHintReachesEngineBeforeOpenURL 锁住容器提示的下发时机与内容：
// 必须在引擎载入之前到达，且带上后端声明的 mime 与实际命中的档位。
func TestFormatHintReachesEngineBeforeOpenURL(t *testing.T) {
	be := &mimeBackend{liveBackend: liveBackend{loggedIn: true}, mime: "audio/flac"}
	be.tiers = &TierTable{Tiers: []Tier{{ID: "flac", Rank: 40}}}
	eng := &hintEngine{}
	p := New(be, eng, fakePrefs{})
	p.OnNotify(func() {})
	p.Boot()
	p.tiers = be.tiers

	p.PlayList([]Song{{Mid: "m1", SongID: 1, SongType: 1, Interval: 100}}, 0)
	wait(t, func() bool { return p.Stream() != nil })

	seq, mime, tier := eng.snapshot()
	if len(seq) == 0 || seq[0] != "hint" {
		t.Fatalf("容器提示必须先于载入到达，实际顺序 %v", seq)
	}
	if mime != "audio/flac" || tier != "flac" {
		t.Fatalf("提示内容 = (%q, %q)，want (audio/flac, flac)", mime, tier)
	}
}

// TestFormatHintSkippedWhenEngineLacksIt 引擎没实现可选接口时静默跳过：
// mpv 那条链自己会探测，不能因为多了个提示接口就把它判成不兼容。
func TestFormatHintSkippedWhenEngineLacksIt(t *testing.T) {
	be := &mimeBackend{liveBackend: liveBackend{loggedIn: true}, mime: "audio/flac"}
	be.tiers = &TierTable{Tiers: []Tier{{ID: "flac", Rank: 40}}}
	eng := &fakeEngine{}
	p := New(be, eng, fakePrefs{})
	p.OnNotify(func() {})
	p.Boot()
	p.tiers = be.tiers

	p.PlayList([]Song{{Mid: "m1", SongID: 1, SongType: 1, Interval: 100}}, 0)
	wait(t, func() bool { return p.Stream() != nil })
	if n := eng.loadedCount(); n != 1 {
		t.Fatalf("不支持提示的引擎应照常载入一次，实际 %d", n)
	}
}
