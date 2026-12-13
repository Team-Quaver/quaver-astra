package appui

import (
	"testing"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
)

func TestVIPLabelUsesStableEntitlementContract(t *testing.T) {
	for _, tc := range []struct {
		name string
		vip  backend.VIPInfo
		want string
	}{
		{name: "none", want: ""},
		{name: "green", vip: backend.VIPInfo{Identity: backend.VIPIdentity{Vip: 1}}, want: "绿钻"},
		{name: "huge green", vip: backend.VIPInfo{Identity: backend.VIPIdentity{HugeVip: 1}}, want: "豪华绿钻"},
		{name: "super wins", vip: backend.VIPInfo{Svip: 1}, want: "超级会员"},
		{name: "level is not entitlement", vip: backend.VIPInfo{Identity: backend.VIPIdentity{Level: 9}}, want: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := vipLabel(tc.vip); got != tc.want {
				t.Fatalf("vipLabel() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestToPlayerSongCarriesMediaMid 锁住 App 层到播放器的字段搬运：
// backend.Song.File.MediaMid 必须落到 player.Song.MediaMid，否则起播时
// 后端拿不到 media_mid，无损会被上游回退成 320ogg。
func TestToPlayerSongCarriesMediaMid(t *testing.T) {
	got := toPlayerSong(backend.Song{
		Mid:  "004GecVY3pnHa3",
		File: &backend.SongFile{MediaMid: "003WHNKV1CpO4Y"},
	})
	if got.MediaMid != "003WHNKV1CpO4Y" {
		t.Fatalf("MediaMid = %q, want 003WHNKV1CpO4Y", got.MediaMid)
	}

	if empty := toPlayerSong(backend.Song{Mid: "m"}); empty.MediaMid != "" {
		t.Fatalf("无 file 时 MediaMid 应为空，实得 %q", empty.MediaMid)
	}
}

// TestToPlayerSongFallsBackToTopLevelMediaMid 锁住顶层 media_mid 这条兜底：
// 部分接口把它平铺在歌曲上而不是 file 下，搬运层必须照样交给播放器，
// 否则这类来源的歌会静默丢掉无损。
func TestToPlayerSongFallsBackToTopLevelMediaMid(t *testing.T) {
	top := toPlayerSong(backend.Song{Mid: "004GecVY3pnHa3", MediaMid: "003WHNKV1CpO4Y"})
	if top.MediaMid != "003WHNKV1CpO4Y" {
		t.Fatalf("顶层 media_mid 未搬运：%q", top.MediaMid)
	}

	// 两处都有时以 file 为准（上游取链的第一顺位）。
	both := toPlayerSong(backend.Song{
		Mid:      "004GecVY3pnHa3",
		MediaMid: "顶层",
		File:     &backend.SongFile{MediaMid: "003WHNKV1CpO4Y"},
	})
	if both.MediaMid != "003WHNKV1CpO4Y" {
		t.Fatalf("file.media_mid 应优先，实得 %q", both.MediaMid)
	}
}
