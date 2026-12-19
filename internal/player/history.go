package player

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// ===== 本地播放历史 =====
//
// 记录在本机成功起播过的曲目，只存在本机配置目录下的独立文件里：
//   - 不放进 quaver-astra.json：历史是随听歌增长的无界列表，塞进配置
//     会让每次改音量/主题都重写整份历史；
//   - 不走听歌上报：开关关闭或离线时，本地历史仍然完整；
//   - 同一首歌（按 mid / 网盘 file id 识别）只留一条，重复播放把时间刷成
//     最近一次并移到最前，列表不会因为单曲循环或换音质铺满重复行；
//   - 只在真正起播（加载成功且开始播放）时记，加载失败、自动跳过的坏档
//     和页面里仅装载为暂停态都不算「播放过」。

const (
	playHistoryFile = "play-history.json"
	maxPlayHistory  = 500
)

// PlayRecord 是一条本地播放记录：曲目快照 + 最近一次在本机起播的时间。
type PlayRecord struct {
	Song     Song
	PlayedAt time.Time
}

type historyEntry struct {
	Song     sessionSong `json:"song"`
	PlayedAt time.Time   `json:"playedAt"`
}

type playHistory struct {
	mu      sync.Mutex
	path    string
	entries []PlayRecord // 最近播放在前
	// 落盘在独立 goroutine 里合并串行执行：add 会在 Play/PlayOrPause 的
	// UI 线程上调用，整份 JSON marshal + 写文件会让点击/暂停卡一下。dirty
	// 在写入期间再次 add 会合并到下一轮；waiters 让 Clear 这类必须立即生效
	// 的路径能等当前批写完。
	saving  bool
	dirty   bool
	waiters []chan struct{}
}

// newPlayHistory 从配置目录读取历史文件。Preferences 没有目录（测试里的
// 纯内存实现）时退化为仅内存，不产生任何磁盘副作用。
func newPlayHistory(prefs Preferences) *playHistory {
	h := &playHistory{}
	if d, ok := prefs.(interface{ Dir() string }); ok {
		if dir := d.Dir(); dir != "" {
			h.path = filepath.Join(dir, playHistoryFile)
		}
	}
	h.load()
	return h
}

func (h *playHistory) load() {
	if h.path == "" {
		return
	}
	b, err := os.ReadFile(h.path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(os.Stderr, "player: 读取播放历史失败（%v）\n", err)
		}
		return
	}
	var f struct {
		Entries []historyEntry `json:"entries"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		fmt.Fprintf(os.Stderr, "player: 解析播放历史失败（%v）\n", err)
		return
	}
	seen := make(map[string]struct{}, len(f.Entries))
	out := make([]PlayRecord, 0, len(f.Entries))
	for _, e := range f.Entries {
		song := sessionToSong(e.Song)
		key := playHistoryKey(song)
		if key == "" || e.PlayedAt.IsZero() {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, PlayRecord{Song: song, PlayedAt: e.PlayedAt})
		if len(out) >= maxPlayHistory {
			break
		}
	}
	h.entries = out
}

// add 记一次播放：已有同一首歌则替换并移到最前，然后原子落盘。
func (h *playHistory) add(song Song, at time.Time) {
	if h == nil {
		return
	}
	key := playHistoryKey(song)
	if key == "" || at.IsZero() {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]PlayRecord, 0, len(h.entries)+1)
	out = append(out, PlayRecord{Song: song, PlayedAt: at})
	for _, r := range h.entries {
		if playHistoryKey(r.Song) == key {
			continue
		}
		out = append(out, r)
	}
	if len(out) > maxPlayHistory {
		out = out[:maxPlayHistory]
	}
	h.entries = out
	h.schedulePersistLocked()
}

func (h *playHistory) list() []PlayRecord {
	if h == nil {
		return nil
	}
	// 读快照前把在途批次落完：调用方（历史页/测试）拿到的列表与磁盘一致。
	h.flush()
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.entries) == 0 {
		return nil
	}
	return append([]PlayRecord(nil), h.entries...)
}

func (h *playHistory) clear() {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.entries = nil
	h.schedulePersistLocked()
	h.mu.Unlock()
	h.flush()
}

// schedulePersistLocked 安排一次合并落盘，调用方持有 h.mu。
func (h *playHistory) schedulePersistLocked() {
	if h.path == "" {
		return
	}
	h.dirty = true
	if h.saving {
		return
	}
	h.saving = true
	go h.persistLoop()
}

func (h *playHistory) persistLoop() {
	for {
		h.mu.Lock()
		if !h.dirty {
			h.saving = false
			for _, ch := range h.waiters {
				close(ch)
			}
			h.waiters = nil
			h.mu.Unlock()
			return
		}
		h.dirty = false
		b, err := h.encodeLocked()
		h.mu.Unlock()
		if err != nil {
			fmt.Fprintf(os.Stderr, "player: 编码播放历史失败（%v）\n", err)
			continue
		}
		h.writeBytes(b)
	}
}

// flush 等正在排队的批次写完；Clear 用它保证紧接着新建的 Player 能读到
// 空历史，不把旧快照写回去。
func (h *playHistory) flush() {
	if h == nil {
		return
	}
	h.mu.Lock()
	if !h.saving {
		h.mu.Unlock()
		return
	}
	ch := make(chan struct{})
	h.waiters = append(h.waiters, ch)
	h.mu.Unlock()
	<-ch
}

func (h *playHistory) encodeLocked() ([]byte, error) {
	f := struct {
		Entries []historyEntry `json:"entries"`
	}{Entries: make([]historyEntry, 0, len(h.entries))}
	for _, r := range h.entries {
		f.Entries = append(f.Entries, historyEntry{
			Song:     songToSession(r.Song),
			PlayedAt: r.PlayedAt,
		})
	}
	return json.Marshal(f)
}

func (h *playHistory) writeBytes(b []byte) {
	dir := filepath.Dir(h.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		fmt.Fprintf(os.Stderr, "player: 创建播放历史目录失败（%v）\n", err)
		return
	}
	f, err := os.CreateTemp(dir, playHistoryFile+".*.tmp")
	if err != nil {
		fmt.Fprintf(os.Stderr, "player: 保存播放历史失败（%v）\n", err)
		return
	}
	tmp := f.Name()
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		fmt.Fprintf(os.Stderr, "player: 保存播放历史失败（%v）\n", err)
		return
	}
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		fmt.Fprintf(os.Stderr, "player: 保存播放历史失败（%v）\n", err)
		return
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		fmt.Fprintf(os.Stderr, "player: 保存播放历史失败（%v）\n", err)
		return
	}
	if err := os.Rename(tmp, h.path); err != nil {
		fmt.Fprintf(os.Stderr, "player: 写入播放历史失败（%v）\n", err)
		_ = os.Remove(tmp)
	}
}

// playHistoryKey 是曲目在本地历史里的身份键。网盘条目用 file id，
// 曲库歌曲用 mid，缺失时退回数字 id / 名称，保证同一首歌只占一行。
func playHistoryKey(s Song) string {
	if s.CloudFileID != "" {
		return "cloud:" + s.CloudFileID
	}
	if s.Mid != "" {
		return "mid:" + s.Mid
	}
	if s.SongID > 0 {
		return fmt.Sprintf("id:%d/%d", s.SongID, s.SongType)
	}
	name := s.DisplayName()
	if name == "" && s.Artists == "" {
		return ""
	}
	return "name:" + name + "\x00" + s.Artists
}

// PlayHistory 返回本地播放历史快照（最近播放在前）。
func (p *Player) PlayHistory() []PlayRecord {
	return p.history.list()
}

// ClearPlayHistory 清空本地播放历史并落盘。
func (p *Player) ClearPlayHistory() {
	if p.history == nil {
		return
	}
	p.history.clear()
	p.notifyChange()
}

// takeHistoryMarkLocked 标记当前这轮播放已记入历史，返回是否需要补记。
// 调用方必须持有 p.mu。
func (p *Player) takeHistoryMarkLocked() bool {
	if p.historyMarked || p.stream == nil || p.loading {
		return false
	}
	p.historyMarked = true
	return true
}

func (p *Player) recordPlayed(song Song) {
	if p.history == nil {
		return
	}
	p.history.add(song, time.Now())
}
