//go:build linux

package smedia

import (
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

// mprisPosition 读 Player 接口的 Position 属性（微秒）。
func mprisPosition(t *testing.T, m *mpris) int64 {
	t.Helper()
	all, err := m.GetAll(mprisPlyr)
	if err != nil {
		t.Fatalf("GetAll 失败: %v", err)
	}
	v, ok := all["Position"]
	if !ok {
		t.Fatal("GetAll 缺少 Position")
	}
	us, ok := v.Value().(int64)
	if !ok {
		t.Fatalf("Position 类型 = %T，期望 int64", v.Value())
	}
	return us
}

// TestMPRISPositionAdvancesWhilePlaying 守住查询时现算的位置：快照只在
// 起播时锚定一次，若直接返回 snap.Position，整个播放期间 D-Bus 上的
// 进度都会停在起播值（用户反馈的“时间对不上”）。
func TestMPRISPositionAdvancesWhilePlaying(t *testing.T) {
	base := time.Date(2026, 12, 10, 16, 0, 0, 0, time.UTC)
	m := &mpris{
		snap: Snapshot{
			HasTrack: true, TrackID: "t1", Playing: true,
			Position: 120.25, Duration: 269.3,
		},
		snapAt: base,
		now:    func() time.Time { return base.Add(2500 * time.Millisecond) },
	}
	if got, want := mprisPosition(t, m), int64(122.75e6); got != want {
		t.Fatalf("Position = %dµs，期望 %dµs（快照 + 已播放时间）", got, want)
	}
}

// TestMPRISPositionFrozenWhenPaused 暂停后位置不再外推。
func TestMPRISPositionFrozenWhenPaused(t *testing.T) {
	base := time.Date(2026, 12, 10, 16, 0, 0, 0, time.UTC)
	m := &mpris{
		snap: Snapshot{
			HasTrack: true, TrackID: "t1", Playing: false,
			Position: 12.5, Duration: 269.3,
		},
		snapAt: base,
		now:    func() time.Time { return base.Add(5 * time.Second) },
	}
	if got, want := mprisPosition(t, m), int64(12.5e6); got != want {
		t.Fatalf("暂停时 Position = %dµs，期望 %dµs", got, want)
	}
}

// TestMPRISPositionClampedToDuration 外推不得越过曲目时长。
func TestMPRISPositionClampedToDuration(t *testing.T) {
	base := time.Date(2026, 12, 10, 16, 0, 0, 0, time.UTC)
	m := &mpris{
		snap: Snapshot{
			HasTrack: true, TrackID: "t1", Playing: true,
			Position: 268, Duration: 269.3,
		},
		snapAt: base,
		now:    func() time.Time { return base.Add(10 * time.Second) },
	}
	if got, want := mprisPosition(t, m), int64(269.3e6); got != want {
		t.Fatalf("Position = %dµs，期望夹到时长 %dµs", got, want)
	}
}

// TestMPRISPositionZeroWithoutTrack 无当前曲时不报残留进度。
func TestMPRISPositionZeroWithoutTrack(t *testing.T) {
	m := &mpris{snap: Snapshot{Position: 42, Playing: true}}
	if got := mprisPosition(t, m); got != 0 {
		t.Fatalf("无曲目时 Position = %d，期望 0", got)
	}
}

func TestMPRISMetadataIncludesLyrics(t *testing.T) {
	m := &mpris{snap: Snapshot{
		HasTrack: true,
		TrackID:  "track-1",
		Title:    "晴天",
		Duration: 269.3,
		Lyrics:   "[00:01.00]故事的小黄花",
	}}

	md := m.metadata()
	got, ok := md["xesam:asText"]
	if !ok {
		t.Fatal("Metadata 缺少 xesam:asText")
	}
	if text, _ := got.Value().(string); text != m.snap.Lyrics {
		t.Fatalf("xesam:asText = %q，期望 %q", text, m.snap.Lyrics)
	}
}

func TestMPRISMetadataOmitsEmptyLyrics(t *testing.T) {
	m := &mpris{snap: Snapshot{HasTrack: true, TrackID: "track-1", Title: "晴天"}}
	if _, ok := m.metadata()["xesam:asText"]; ok {
		t.Fatal("无歌词时不应上总线 xesam:asText")
	}
}

func TestMPRISStateSignatureTracksLyrics(t *testing.T) {
	m := &mpris{snap: Snapshot{HasTrack: true, TrackID: "track-1", Lyrics: "a"}}
	before := m.stateSig()
	m.snap.Lyrics = "b"
	if after := m.stateSig(); after == before {
		t.Fatal("歌词变化没有进入状态签名，PropertiesChanged 会漏发")
	}
}

func TestMPRISLoopStatusOnlyTrackOrPlaylist(t *testing.T) {
	for _, tc := range []struct {
		loop string
		want string
	}{
		{"one", "Track"},
		{"all", "Playlist"},
		{"off", "Playlist"},
	} {
		m := &mpris{snap: Snapshot{Loop: tc.loop}}
		if got := m.loopStatus(); got != tc.want {
			t.Errorf("Loop=%q 上报 %q，期望 %q", tc.loop, got, tc.want)
		}
	}
}

func TestMPRISNoneLoopFallsBackToPlaylist(t *testing.T) {
	var got string
	m := &mpris{cmds: &Commands{SetLoop: func(mode string) { got = mode }}}
	if err := m.Set(mprisPlyr, "LoopStatus", dbus.MakeVariant("None")); err != nil {
		t.Fatalf("Set LoopStatus 失败: %v", err)
	}
	if got != "all" {
		t.Fatalf("None 应回落到列表循环，实际 %q", got)
	}
}

// TestMPRISTrackPathEscapesCloudMid 守住网盘曲目上报：Mid 里的冒号不是合法
// object path 字符，不转义会让整条 Metadata（含 xesam:asText 歌词）发送失败。
func TestMPRISTrackPathEscapesCloudMid(t *testing.T) {
	ids := []string{"cloud:" + strings.Repeat("a", 40), "cloud_a", "cloud:61", "cloud:a_b"}
	seen := make(map[dbus.ObjectPath]string, len(ids))
	for _, id := range ids {
		m := &mpris{snap: Snapshot{HasTrack: true, TrackID: id, Lyrics: "[00:01.00]歌词"}}
		path := m.trackPath()
		if !path.IsValid() {
			t.Fatalf("TrackID %q 生成了非法 object path %q", id, path)
		}
		if prev, ok := seen[path]; ok {
			t.Fatalf("TrackID %q 与 %q 撞路径 %q", id, prev, path)
		}
		seen[path] = id
		if _, ok := m.metadata()["xesam:asText"]; !ok {
			t.Fatalf("TrackID %q 的歌词没有进入 Metadata", id)
		}
	}
}

// TestMPRISPositionStaleFreezesExtrapolation 回归 T6.5：传输态是播放但
// 引擎尚未确认真实出声（缓冲/卡顿）时，Position 不能用墙钟外推，Rate 也报 0。
func TestMPRISPositionStaleFreezesExtrapolation(t *testing.T) {
	base := time.Date(2026, 12, 10, 16, 0, 0, 0, time.UTC)
	m := &mpris{
		snap: Snapshot{
			HasTrack: true, TrackID: "t1", Playing: true, PositionStale: true,
			Position: 120.25, Duration: 269.3,
		},
		snapAt: base,
		now:    func() time.Time { return base.Add(2500 * time.Millisecond) },
	}
	if got, want := mprisPosition(t, m), int64(120.25e6); got != want {
		t.Fatalf("Position = %dµs，期望冻结在 %dµs", got, want)
	}
	if rate := m.playbackRate(); rate != 0 {
		t.Fatalf("缓冲中 Rate = %v，期望 0", rate)
	}
}

// TestMPRISDurationChangeReemitsMetadata 守住桌面端进度条能跟上曲长变化。
//
// 用户反馈：网盘歌曲「汇报给 dbus 的进度条有问题，但歌词是正常滚动的」——
// 进度条顶到最右、总长/剩余显示垃圾值，桌面端拖动也被夹在 1 秒以内。
// 病根：网盘未匹配条目起播时 Interval=0，播放器先用占位曲长 1 秒发出第一
// 条 Metadata（mpris:length=1s）；引擎载入后真实曲长回来，Update 只看到
// Duration 变了，却只重发 CanSeek/CanPlay/CanPause，没重发装着 mpris:length
// 的 Metadata，D-Bus 客户端一直停在 1 秒。这条测试钉住：同一曲目只有曲长
// 从 1 秒变 240 秒时，属性差异里必须包含 Metadata 且长度是 240000000µs。
func TestMPRISDurationChangeReemitsMetadata(t *testing.T) {
	old := Snapshot{
		HasTrack: true,
		TrackID:  "cloud:abc123",
		Title:    "网盘歌",
		Artist:   "歌手",
		Album:    "专辑",
		ArtURL:   "https://example/cover.jpg",
		Lyrics:   "[00:01.00]歌词",
		Playing:  true,
		Position: 0.5,
		Duration: 1,
	}
	s := old
	s.Duration = 240

	changed := mprisPropertyChanges(old, s)
	mv, ok := changed["Metadata"]
	if !ok {
		t.Fatalf("曲长从 1s 变 240s 后没有重发 Metadata，mpris:length 会永远停在旧值；changed=%v", changed)
	}
	md, ok := mv.Value().(map[string]dbus.Variant)
	if !ok {
		t.Fatalf("Metadata 类型 = %T，期望 map[string]dbus.Variant", mv.Value())
	}
	lv, ok := md["mpris:length"]
	if !ok {
		t.Fatal("重发的 Metadata 缺少 mpris:length")
	}
	got, ok := lv.Value().(int64)
	if !ok {
		t.Fatalf("mpris:length 类型 = %T，期望 int64", lv.Value())
	}
	if got != 240_000_000 {
		t.Fatalf("mpris:length = %dµs，期望 240000000µs（240 秒）", got)
	}
}

// TestMPRISPositionOnlyDoesNotReemitMetadata 反向守住不要为了修曲长而让每秒
// 的位置更新都重发 Metadata：Position 变化本身不改变任何 MPRIS 属性，diff
// 里不该出现 Metadata（MPRIS 的 Position 是查询时现算的）。
func TestMPRISPositionOnlyDoesNotReemitMetadata(t *testing.T) {
	old := Snapshot{
		HasTrack: true,
		TrackID:  "cloud:abc123",
		Title:    "网盘歌",
		Artist:   "歌手",
		Album:    "专辑",
		ArtURL:   "https://example/cover.jpg",
		Lyrics:   "[00:01.00]歌词",
		Playing:  true,
		Position: 10,
		Duration: 240,
	}
	s := old
	s.Position = 12.7

	changed := mprisPropertyChanges(old, s)
	if _, ok := changed["Metadata"]; ok {
		t.Fatalf("只有 Position 变化时不应重发 Metadata（会每秒刷总线）；changed=%v", changed)
	}
	if len(changed) != 0 {
		t.Fatalf("只有 Position 变化时不应产生任何属性差异，实得 %v", changed)
	}
}
