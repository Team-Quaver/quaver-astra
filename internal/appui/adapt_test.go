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
