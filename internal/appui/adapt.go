package appui

import (
	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/player"
)

// apiAdapter 把 *backend.Client 适配成 player.Backend。
type apiAdapter struct {
	c         *backend.Client
	seedCache func() string
}

func newAPIAdapter(c *backend.Client, cacheSeed func() string) apiAdapter {
	return apiAdapter{c: c, seedCache: cacheSeed}
}

func (a apiAdapter) LoginStatus() (bool, error) {
	st, err := a.c.LoginStatus()
	return st.LoggedIn, err
}

func (a apiAdapter) UserInfo() (player.UserInfo, error) {
	me, err := a.c.UserMe()
	if err != nil {
		return player.UserInfo{}, err
	}
	out := player.UserInfo{Name: me.BaseInfo.Name, Avatar: me.BaseInfo.Avatar}
	if vip, err := a.c.UserVIP(); err == nil {
		out.VipLabel = vipLabel(vip)
	}
	return out, nil
}

// vipLabel 按后端稳定权益契约取最高有效档位。三个字段是独立布尔权益，
// 不能沿用旧 vip_login_base 里 svip/HugeVip 的同名异义，也不能把 level 当档位。
func vipLabel(vip backend.VIPInfo) string {
	switch {
	case vip.Svip != 0:
		return "超级会员"
	case vip.Identity.HugeVip != 0:
		return "豪华绿钻"
	case vip.Identity.Vip != 0:
		return "绿钻"
	}
	return ""
}

func toPlayerSong(s backend.Song) player.Song {
	out := player.Song{
		Mid:      s.Mid,
		Name:     s.Name,
		Title:    s.Title,
		Subtitle: s.Subtitle,
		Artists:  s.Artists(),
		Interval: s.Duration(),
		SongType: int64(s.Type),
	}
	for _, g := range s.Singer {
		out.Singers = append(out.Singers, player.Singer{ID: g.ID, Mid: g.Mid, Name: g.Name})
	}
	if s.ID != "" {
		if v, err := s.ID.Int64(); err == nil {
			out.SongID = v
		}
	}
	if s.Album != nil {
		out.Album = s.Album.Name
		out.AlbumPmid = s.Album.Pmid
		out.AlbumMid = s.Album.Mid
	}
	out.MediaMid = s.MediaMidOf()
	return out
}

func toPlayerSongs(songs []backend.Song) []player.Song {
	out := make([]player.Song, 0, len(songs))
	for _, s := range songs {
		out = append(out, toPlayerSong(s))
	}
	return out
}

func (a apiAdapter) LikedPage(page, num int) ([]player.Song, int64, bool, error) {
	d, err := a.c.Liked(page, num)
	if err != nil {
		return nil, 0, false, err
	}
	return toPlayerSongs(d.Songs), d.Total, d.Hasmore != 0, nil
}

func (a apiAdapter) Playlists() ([]player.PlaylistRef, error) {
	res, err := a.c.CreatedSonglists()
	if err != nil {
		return nil, err
	}
	out := make([]player.PlaylistRef, 0, len(res.Playlists))
	for _, p := range res.Playlists {
		if p.DirID == 201 { // “我喜欢”虚拟歌单
			continue
		}
		out = append(out, player.PlaylistRef{ID: p.ID, DirID: p.DirID, Title: p.Title, Cover: p.Picurl})
	}
	return out, nil
}

func (a apiAdapter) Tiers() (*player.TierTable, error) {
	t, err := a.c.StreamTiers()
	if err != nil {
		return nil, err
	}
	out := &player.TierTable{Max: t.Max}
	for _, ti := range t.AllTiers {
		out.Tiers = append(out.Tiers, player.Tier{ID: ti.ID, Label: ti.Label, Rank: ti.Rank, Locked: ti.Locked})
	}
	return out, nil
}

func (a apiAdapter) Resolve(mid, mediaMid string, songType int64, tier string, deprioritize []string, durationMs int64) (*player.StreamInfo, error) {
	r, err := a.c.ResolveStream(mid, mediaMid, int(songType), tier, true, deprioritize, durationMs, a.cacheSeed())
	if err != nil {
		return nil, err
	}
	return &player.StreamInfo{
		URL:       a.c.Base + r.Path,
		Tier:      r.Tier,
		TierLabel: r.TierLabel,
		Degraded:  r.Degraded,
		Size:      r.Size,
		Token:     r.Token,
		Mime:      r.Mime,
	}, nil
}

// ResolveCloud 是 player 的微云取流能力：网盘文件按 file_id 直接出流，
// 复用后端 /stream/resolve 的令牌、Range 与 QMCv1 解密链路。
func (a apiAdapter) ResolveCloud(mid, fileID, name string, durationMs int64) (*player.StreamInfo, error) {
	r, err := a.c.ResolveCloudStream(mid, fileID, name, durationMs, a.cacheSeed())
	if err != nil {
		return nil, err
	}
	return &player.StreamInfo{
		URL:       a.c.Base + r.Path,
		Tier:      r.Tier,
		TierLabel: r.TierLabel,
		Degraded:  r.Degraded,
		Size:      r.Size,
		Token:     r.Token,
		Mime:      r.Mime,
	}, nil
}

// FetchCloudLyric 读取网盘条目的刮削/导入歌词。
func (a apiAdapter) FetchCloudLyric(key string) (string, string, string, error) {
	l, err := a.c.CloudLyric(key)
	if err != nil {
		return "", "", "", err
	}
	return l.Lyric, l.Trans, l.Roma, nil
}

// cacheSeed 返回本地缓存的前端半种：关闭本地缓存（缺省）或尚未生成时为空，
// 后端会跳过缓存命中与落盘。种子与缓存索引绑定，换种子等于换账号缓存。
func (a apiAdapter) cacheSeed() string {
	if a.seedCache == nil {
		return ""
	}
	return a.seedCache()
}

func (a apiAdapter) ReportListenTime(report player.ListenReport) (player.ListenReportResult, error) {
	res, err := a.c.ReportListenTime(backend.SoundPowerReport{
		StreamToken:        report.StreamToken,
		SongID:             report.SongID,
		Mid:                report.Mid,
		AudioTimeMS:        report.AudioTimeMS,
		PlayDurationSecond: report.Seconds,
		SongType:           int(report.SongType),
		SingerID:           report.SingerID,
		CoSinger:           report.CoSinger,
	})
	return player.ListenReportResult{OK: res.OK, Reason: res.Reason}, err
}

func (a apiAdapter) FetchLyric(mid string, trans, roma bool) (string, string, string, error) {
	// qrc=true：上游把逐字歌词塞在同一个 Lyric 字段里（XML 信封），
	// 没有逐字时间轴时自动回落普通 LRC。player 侧先按 QRC 解析、
	// 解析不出逐字再按行级解析（见 player.ParseQRC）。trans/roma 同时取，
	// 切辅助行档位时就不用再走网络。
	l, err := a.c.Lyric(mid, trans, roma, true)
	if err != nil {
		return "", "", "", err
	}
	return l.Lyric, l.Trans, l.Roma, nil
}

func (a apiAdapter) GuessSongs(rounds int) ([]player.Song, error) {
	res, err := a.c.RecommendGuess(rounds)
	if err != nil {
		return nil, err
	}
	return toPlayerSongs(res.Songs), nil
}

func (a apiAdapter) LikeSong(songID, writeType int64, like bool) error {
	return a.c.SongLike(songID, writeType, like)
}
