//go:build linux

// MPRIS2 实现：org.mpris.MediaPlayer2 + org.mpris.MediaPlayer2.Player，
// 会话总线上注册 org.mpris.MediaPlayer2.<identity>。
package smedia

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/appid"

	"github.com/godbus/dbus/v5"
)

const (
	mprisPath  = dbus.ObjectPath("/org/mpris/MediaPlayer2")
	mprisRoot  = "org.mpris.MediaPlayer2"
	mprisPlyr  = "org.mpris.MediaPlayer2.Player"
	mprisProps = "org.freedesktop.DBus.Properties"
)

// New 连接会话总线并注册 MPRIS 服务；无 D-Bus 会话或名字被占时退化为 no-op。
func New(identity string, cmds *Commands) Controller {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return noop{}
	}
	m := &mpris{
		conn:  conn,
		cmds:  cmds,
		ident: identity,
	}
	for _, iface := range []string{mprisRoot, mprisProps} {
		if err := conn.Export(m, mprisPath, iface); err != nil {
			conn.Close()
			return noop{}
		}
	}
	// Player 接口的 Seek 用映射注册，避免与 io.Seeker 形参撞车触发 vet。
	if err := conn.ExportWithMap(m, map[string]string{"SeekRel": "Seek"}, mprisPath, mprisPlyr); err != nil {
		conn.Close()
		return noop{}
	}
	name := "org.mpris.MediaPlayer2." + busNameSuffix(identity)
	reply, err := conn.RequestName(name, dbus.NameFlagDoNotQueue|dbus.NameFlagReplaceExisting)
	if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		conn.Close()
		return noop{}
	}
	return m
}

// busNameSuffix 把应用名折算成合法的总线名末段（去掉标点等非法字符）。
func busNameSuffix(identity string) string {
	out := make([]rune, 0, len(identity))
	for _, r := range identity {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		return "app"
	}
	return string(out)
}

type mpris struct {
	conn *dbus.Conn
	cmds *Commands

	busName string

	ident string

	mu   sync.Mutex
	snap Snapshot
	// snapAt 是 snap.Position 的采样时刻。MPRIS 的 Position 是查询时
	// 现算的（查询方自己不一定按 Rate 外推），所以播放中要在快照位置上
	// 叠加这段已播放的时间；暂停/换曲/seek 都会经 Update 重新锚定。
	snapAt time.Time
	// now 可被测试替换，用来在不真的等待时钟的情况下验证进度外推。
	now func() time.Time
	// lastSig 记录上次已广播的状态签名，避免高频通知重复发 PropertiesChanged。
	lastSig string
	closed  bool
}

// D-Bus 标准属性错误（godbus 未内置常量）。
var (
	errUnknownProperty = &dbus.Error{Name: "org.freedesktop.DBus.Error.UnknownProperty"}
	errUnknownIface    = &dbus.Error{Name: "org.freedesktop.DBus.Error.UnknownInterface"}
)

func (m *mpris) AttachWindow(uintptr) {}

func (m *mpris) Update(s Snapshot) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	old := m.snap
	m.snap = s
	m.snapAt = m.clock()
	sig := m.stateSig()
	if sig == m.lastSig {
		m.mu.Unlock()
		return
	}
	changed := mprisPropertyChanges(old, s)
	m.lastSig = sig
	m.mu.Unlock()

	if len(changed) > 0 {
		m.conn.Emit(mprisPath, mprisProps+".PropertiesChanged",
			mprisPlyr, changed, []string{})
	}
}

// mprisPropertyChanges 计算从 old 到 s 需要在 org.freedesktop.DBus.Properties
// 上广播的属性差异。它不依赖 D-Bus 连接，方便直接拿两个快照做回归测试。
//
// Metadata 也必须跟着曲长变化重发：mpris:length 在 Metadata 里，网盘曲目起播
// 时曲长还是占位 1 秒，引擎载入后才变成真实时长；只重发 CanSeek 不重发
// Metadata 会让桌面端进度条一直卡在 1 秒。
func mprisPropertyChanges(old, s Snapshot) map[string]dbus.Variant {
	changed := map[string]dbus.Variant{}
	if old.Playing != s.Playing || old.HasTrack != s.HasTrack {
		changed["PlaybackStatus"] = dbus.MakeVariant(playbackStatusOf(s))
	}
	if old.Loop != s.Loop {
		changed["LoopStatus"] = dbus.MakeVariant(loopStatusOf(s))
	}
	if old.Shuffle != s.Shuffle {
		changed["Shuffle"] = dbus.MakeVariant(s.Shuffle)
	}
	if old.Volume != s.Volume {
		changed["Volume"] = dbus.MakeVariant(s.Volume)
	}
	if old.HasTrack != s.HasTrack || old.Duration != s.Duration {
		changed["CanSeek"] = dbus.MakeVariant(s.HasTrack && s.Duration > 0)
		changed["CanPlay"] = dbus.MakeVariant(s.HasTrack)
		changed["CanPause"] = dbus.MakeVariant(s.HasTrack)
	}
	if old.HasTrack != s.HasTrack {
		changed["CanGoNext"] = dbus.MakeVariant(s.HasTrack)
		changed["CanGoPrevious"] = dbus.MakeVariant(s.HasTrack)
	}
	if old.HasTrack != s.HasTrack || old.TrackID != s.TrackID || old.Title != s.Title ||
		old.Artist != s.Artist || old.Album != s.Album || old.ArtURL != s.ArtURL ||
		old.Lyrics != s.Lyrics || old.Duration != s.Duration {
		changed["Metadata"] = dbus.MakeVariant(metadataOf(s))
	}
	return changed
}

func (m *mpris) Close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	m.mu.Unlock()
	m.conn.ReleaseName(m.busName)
	m.conn.Close()
}

// ===== 状态投影 =====

// clock 返回当前时间；测试可替换 now 来模拟时间流逝。
func (m *mpris) clock() time.Time {
	if m.now != nil {
		return m.now()
	}
	return time.Now()
}

// positionLocked 返回“此刻”的播放位置：快照位置 + 快照以来的播放时间。
// MPRIS 没有 rate-based 外推机制（不像 MPNowPlayingInfo 的 Rate），
// 查询方拿到什么就是什么；只回上次 Update 时的旧位置会让进度条停住。
// 调用方需持有 m.mu。
func (m *mpris) positionLocked() float64 {
	s := m.snap
	if !s.HasTrack {
		return 0
	}
	pos := s.Position
	if s.Playing && !s.PositionStale && !m.snapAt.IsZero() {
		pos += m.clock().Sub(m.snapAt).Seconds()
	}
	if pos < 0 {
		pos = 0
	}
	if s.Duration > 0 && pos > s.Duration {
		pos = s.Duration
	}
	return pos
}

func (m *mpris) playbackStatus() string {
	return playbackStatusOf(m.snap)
}

func playbackStatusOf(s Snapshot) string {
	if s.HasTrack && s.Playing {
		return "Playing"
	}
	if s.HasTrack {
		return "Paused"
	}
	return "Stopped"
}

func (m *mpris) playbackRate() float64 {
	if m.snap.HasTrack && m.snap.Playing && !m.snap.PositionStale {
		return 1.0
	}
	return 0.0
}

func (m *mpris) loopStatus() string {
	return loopStatusOf(m.snap)
}

func loopStatusOf(s Snapshot) string {
	if s.Loop == "one" {
		return "Track"
	}
	return "Playlist"
}

func (m *mpris) metadata() map[string]dbus.Variant {
	return metadataOf(m.snap)
}

func metadataOf(s Snapshot) map[string]dbus.Variant {
	md := map[string]dbus.Variant{}
	if !s.HasTrack {
		return md
	}
	md["mpris:trackid"] = dbus.MakeVariant(trackPathOf(s))
	md["xesam:title"] = dbus.MakeVariant(s.Title)
	if s.Artist != "" {
		md["xesam:artist"] = dbus.MakeVariant([]string{s.Artist})
	}
	if s.Album != "" {
		md["xesam:album"] = dbus.MakeVariant(s.Album)
	}
	if s.ArtURL != "" {
		md["mpris:artUrl"] = dbus.MakeVariant(s.ArtURL)
	}
	if s.Lyrics != "" {
		md["xesam:asText"] = dbus.MakeVariant(s.Lyrics)
	}
	md["mpris:length"] = dbus.MakeVariant(int64(s.Duration * 1e6))
	return md
}

func (m *mpris) trackPath() dbus.ObjectPath {
	return trackPathOf(m.snap)
}

func trackPathOf(s Snapshot) dbus.ObjectPath {
	id := s.TrackID
	if id == "" {
		id = "no-track"
	} else {
		id = objectPathElement(id)
	}
	return dbus.ObjectPath(fmt.Sprintf("/org/mpris/MediaPlayer2/Track/%s", id))
}

// objectPathElement 把曲目标识转成 D-Bus object path 元素。网盘曲目的 Mid
// 形如 "cloud:<sha1>"，冒号等字符在 object path 里非法；直接拼进去会让
// godbus 编码失败，整条 PropertiesChanged（包括 xesam:asText 歌词）被丢弃。
// 非法字节统一转成 _XX，并连下划线本身也转义，保证不同标识不会撞成同一路径。
func objectPathElement(id string) string {
	const hex = "0123456789abcdef"
	var b strings.Builder
	b.Grow(len(id))
	for i := 0; i < len(id); i++ {
		c := id[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
			b.WriteByte(c)
		default:
			b.WriteByte('_')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&0x0f])
		}
	}
	return b.String()
}

func (m *mpris) stateSig() string {
	return fmt.Sprintf("%s\x00%t\x00%t\x00%s\x00%t\x00%.4f\x00%.4f\x00%s\x00%s\x00%s\x00%s\x00%s",
		m.snap.TrackID, m.snap.HasTrack, m.snap.Playing, m.snap.Loop, m.snap.Shuffle,
		m.snap.Volume, m.snap.Duration, m.snap.Title, m.snap.Artist, m.snap.Album,
		m.snap.ArtURL, m.snap.Lyrics)
}

// ===== org.mpris.MediaPlayer2（根接口）=====

func (m *mpris) Raise() *dbus.Error {
	if m.cmds != nil && m.cmds.Raise != nil {
		m.cmds.Raise()
	}
	return nil
}

func (m *mpris) Quit() *dbus.Error {
	if m.cmds != nil && m.cmds.Quit != nil {
		m.cmds.Quit()
	}
	return nil
}

// ===== org.mpris.MediaPlayer2.Player =====

func (m *mpris) PlayPause() *dbus.Error {
	if m.cmds != nil && m.cmds.PlayPause != nil {
		m.cmds.PlayPause()
	}
	return nil
}

func (m *mpris) Play() *dbus.Error {
	if m.cmds != nil && m.cmds.Play != nil {
		m.cmds.Play()
	}
	return nil
}

func (m *mpris) Pause() *dbus.Error {
	if m.cmds != nil && m.cmds.Pause != nil {
		m.cmds.Pause()
	}
	return nil
}

func (m *mpris) Stop() *dbus.Error {
	if m.cmds != nil && m.cmds.Stop != nil {
		m.cmds.Stop()
	}
	return nil
}

func (m *mpris) Next() *dbus.Error {
	if m.cmds != nil && m.cmds.Next != nil {
		m.cmds.Next()
	}
	return nil
}

func (m *mpris) Previous() *dbus.Error {
	if m.cmds != nil && m.cmds.Prev != nil {
		m.cmds.Prev()
	}
	return nil
}

// SeekRel 相对跳转，offset 单位微秒（经 ExportWithMap 映射为 D-Bus 的 Seek）。
func (m *mpris) SeekRel(offset int64) *dbus.Error {
	delta := float64(offset) / 1e6
	m.mu.Lock()
	pos, dur := m.positionLocked(), m.snap.Duration
	m.mu.Unlock()
	if m.cmds == nil || m.cmds.Seek == nil {
		return nil
	}
	m.cmds.Seek(delta)
	// 目标位置必须从“此刻”的位置算起：拿上次 Update 的旧位置当基点，
	// Seeked 报出去的时间和实际跳到的位置会差出整整一段播放时间。
	target := pos + delta
	if dur > 0 && target > dur {
		target = dur
	}
	if target < 0 {
		target = 0
	}
	m.emitSeeked(target)
	return nil
}

// SetPosition 绝对跳转；trackId 不匹配当前曲目时丢弃（MPRIS 规范要求）。
func (m *mpris) SetPosition(trackId dbus.ObjectPath, position int64) *dbus.Error {
	m.mu.Lock()
	current := m.trackPath()
	trackID := m.snap.TrackID
	dur := m.snap.Duration
	m.mu.Unlock()
	if trackId != current {
		return nil
	}
	if m.cmds == nil || m.cmds.SetPosition == nil {
		return nil
	}
	pos := float64(position) / 1e6
	if pos < 0 {
		pos = 0
	}
	if dur > 0 && pos > dur {
		pos = dur
	}
	m.cmds.SetPosition(pos, trackID)
	m.emitSeeked(pos)
	return nil
}

func (m *mpris) OpenUri(string) *dbus.Error { return nil }

// emitSeeked 规范要求 seek 完成后发 Seeked 信号；这里在命令下发时
// 以目标位置近似（引擎时钟的位置随后经 Update 刷新到进度条）。
func (m *mpris) emitSeeked(posSec float64) {
	m.conn.Emit(mprisPath, mprisPlyr+".Seeked", int64(posSec*1e6))
}

// ===== org.freedesktop.DBus.Properties =====

func (m *mpris) Get(iface, prop string) (dbus.Variant, *dbus.Error) {
	all, err := m.GetAll(iface)
	if err != nil {
		return dbus.Variant{}, err
	}
	v, ok := all[prop]
	if !ok {
		return dbus.Variant{}, errUnknownProperty
	}
	return v, nil
}

func (m *mpris) GetAll(iface string) (map[string]dbus.Variant, *dbus.Error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch iface {
	case mprisRoot:
		return map[string]dbus.Variant{
			"CanQuit":             dbus.MakeVariant(true),
			"CanRaise":            dbus.MakeVariant(true),
			"HasTrackList":        dbus.MakeVariant(false),
			"Identity":            dbus.MakeVariant(m.ident),
			"DesktopEntry":        dbus.MakeVariant(appid.Identifier),
			"SupportedUriSchemes": dbus.MakeVariant([]string{"http", "https"}),
			"SupportedMimeTypes":  dbus.MakeVariant([]string{}),
		}, nil
	case mprisPlyr:
		s := m.snap
		return map[string]dbus.Variant{
			"PlaybackStatus": dbus.MakeVariant(m.playbackStatus()),
			"LoopStatus":     dbus.MakeVariant(m.loopStatus()),
			"Rate":           dbus.MakeVariant(m.playbackRate()),
			"Shuffle":        dbus.MakeVariant(s.Shuffle),
			"Metadata":       dbus.MakeVariant(m.metadata()),
			"Volume":         dbus.MakeVariant(s.Volume),
			"Position":       dbus.MakeVariant(int64(m.positionLocked() * 1e6)),
			"MinimumRate":    dbus.MakeVariant(1.0),
			"MaximumRate":    dbus.MakeVariant(1.0),
			"CanGoNext":      dbus.MakeVariant(s.HasTrack),
			"CanGoPrevious":  dbus.MakeVariant(s.HasTrack),
			"CanPlay":        dbus.MakeVariant(s.HasTrack),
			"CanPause":       dbus.MakeVariant(s.HasTrack),
			"CanSeek":        dbus.MakeVariant(s.HasTrack && s.Duration > 0),
			"CanControl":     dbus.MakeVariant(true),
		}, nil
	}
	return nil, errUnknownIface
}

func (m *mpris) Set(iface, prop string, val dbus.Variant) *dbus.Error {
	if iface != mprisPlyr {
		return errUnknownIface
	}
	if m.cmds == nil {
		return nil
	}
	switch prop {
	case "LoopStatus":
		if m.cmds.SetLoop == nil {
			return nil
		}
		switch s, _ := val.Value().(string); s {
		case "Track":
			m.cmds.SetLoop("one")
		case "Playlist", "None":
			m.cmds.SetLoop("all")
		}
	case "Shuffle":
		if m.cmds.SetShuffle != nil {
			if b, ok := val.Value().(bool); ok {
				m.cmds.SetShuffle(b)
			}
		}
	case "Volume":
		if m.cmds.SetVolume != nil {
			if f, ok := val.Value().(float64); ok {
				if f < 0 {
					f = 0
				}
				if f > 1 {
					f = 1
				}
				m.cmds.SetVolume(f)
			}
		}
	case "Rate":
		// 仅支持 1.0，忽略其他写入。
	case "Position":
		// 规范规定 Position 不可写。
	default:
		return errUnknownProperty
	}
	return nil
}
