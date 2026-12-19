package appui

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"

	"github.com/Team-Quaver/quaver-astra/internal/conf"
	"github.com/Team-Quaver/quaver-astra/internal/player"
)

// 按歌曲记录的歌词延迟（用户微调歌词同步）。
//
// 正数 = 歌词更晚出现（延后），负数 = 更早出现（提前）。调的是「歌词渲染器
// 看到的时钟」而不是播放本身：歌词行高亮/逐字扫色取 position − delay，
// 点击歌词行跳转再把 delay 加回去（seek(行时间 + delay)），点哪行屏幕就停在
// 哪行。
//
// 这是本地、一歌一项的无界数据，不进 quaver-astra.json（与播放历史同一取舍：
// 配置是全局有限键集合，每次改音量/主题都会整份重写）。存在配置目录下的独立
// lyric-delay.json；文件读坏/写失败只影响本机持久化，不影响本次会话内生效。
const (
	lyricDelayFile  = "lyric-delay.json"
	lyricDelayStep  = 100 // ms，0.1s 一档
	lyricDelayLimit = 10_000
	// lyricDelayMaxEntries 与播放历史同一取舍：按歌记录不能无上限增长；
	// 超限淘汰最久未调整的条目（只影响本地微调，不阻断当前曲）。
	lyricDelayMaxEntries = 500
)

type lyricDelayState struct {
	mu     sync.Mutex
	loaded bool
	path   string
	values map[string]int
	order  []string // 最近调整在末尾，用于超限淘汰
}

func (d *lyricDelayState) loadLocked(store *conf.Store) {
	if d.loaded {
		return
	}
	d.loaded = true
	d.values = map[string]int{}
	if store == nil {
		return
	}
	if dir := store.Dir(); dir != "" {
		d.path = filepath.Join(dir, lyricDelayFile)
	}
	if d.path == "" {
		return
	}
	b, err := os.ReadFile(d.path)
	if err != nil {
		if !os.IsNotExist(err) {
			fmt.Fprintf(os.Stderr, "appui: 读取歌词延迟失败（%v）\n", err)
		}
		return
	}
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		fmt.Fprintf(os.Stderr, "appui: 解析歌词延迟失败（%v）\n", err)
		return
	}
	for k, v := range raw {
		f, ok := v.(float64)
		if !ok || math.IsNaN(f) || math.IsInf(f, 0) || math.Abs(f) > lyricDelayLimit {
			continue
		}
		ms := normalizeLyricDelay(int(math.Round(f)))
		if ms != 0 {
			d.values[k] = ms
			d.order = append(d.order, k)
		}
	}
	for len(d.order) > lyricDelayMaxEntries {
		oldest := d.order[0]
		d.order = d.order[1:]
		delete(d.values, oldest)
	}
}

func (d *lyricDelayState) persistLocked() {
	if d.path == "" {
		return
	}
	b, err := json.Marshal(d.values)
	if err != nil {
		fmt.Fprintf(os.Stderr, "appui: 编码歌词延迟失败（%v）\n", err)
		return
	}
	dir := filepath.Dir(d.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		fmt.Fprintf(os.Stderr, "appui: 创建歌词延迟目录失败（%v）\n", err)
		return
	}
	tmp := d.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		fmt.Fprintf(os.Stderr, "appui: 保存歌词延迟失败（%v）\n", err)
		return
	}
	if err := os.Rename(tmp, d.path); err != nil {
		fmt.Fprintf(os.Stderr, "appui: 写入歌词延迟失败（%v）\n", err)
		_ = os.Remove(tmp)
	}
}

func (d *lyricDelayState) get(store *conf.Store, key string) int {
	if key == "" {
		return 0
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.loadLocked(store)
	return d.values[key]
}

func (d *lyricDelayState) set(store *conf.Store, key string, ms int) bool {
	if key == "" {
		return false
	}
	ms = normalizeLyricDelay(ms)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.loadLocked(store)
	if d.values[key] == ms {
		return false
	}
	if ms == 0 {
		delete(d.values, key)
	} else {
		d.values[key] = ms
		// 移到末尾；超上限时淘汰最久未调整的条目。
		for i, k := range d.order {
			if k == key {
				d.order = append(d.order[:i], d.order[i+1:]...)
				break
			}
		}
		d.order = append(d.order, key)
		for len(d.order) > lyricDelayMaxEntries {
			oldest := d.order[0]
			d.order = d.order[1:]
			delete(d.values, oldest)
		}
	}
	d.persistLocked()
	return true
}

// normalizeLyricDelay 夹到 ±10s 并对齐 0.1s 一档（与主项目 lib/lyric-delay.ts
// 同口径）。
func normalizeLyricDelay(ms int) int {
	if ms > lyricDelayLimit {
		ms = lyricDelayLimit
	}
	if ms < -lyricDelayLimit {
		ms = -lyricDelayLimit
	}
	return int(math.Round(float64(ms)/lyricDelayStep)) * lyricDelayStep
}

// lyricDelaySongKey 是歌词延迟按歌曲存储的身份键：曲库歌曲用 mid，网盘条目
// 用 key/file id，缺省退回数字 id/歌名歌手，与本地播放历史同一口径。
func lyricDelaySongKey(s player.Song) string {
	if s.CloudKey != "" {
		return "cloud:" + s.CloudKey
	}
	if s.CloudFileID != "" {
		return "cloudfile:" + s.CloudFileID
	}
	if s.Mid != "" {
		return "mid:" + s.Mid
	}
	if s.SongID > 0 {
		return fmt.Sprintf("id:%d/%d", s.SongID, s.SongType)
	}
	name, artists := s.DisplayName(), s.Artists
	if name == "" && artists == "" {
		return ""
	}
	return "name:" + name + "\x00" + artists
}

// fmtLyricDelay 是菜单读数："+1.5s" / "-0.5s" / "0.0s"。
func fmtLyricDelay(ms int) string {
	sign := ""
	if ms > 0 {
		sign = "+"
	}
	return fmt.Sprintf("%s%.1fs", sign, float64(ms)/1000)
}

// lyricDelayMs 返回当前曲的歌词延迟（毫秒；正 = 歌词延后出现）。
func (a *App) lyricDelayMs(s player.Song) int {
	if a == nil {
		return 0
	}
	return a.lyricDelay.get(a.Conf, lyricDelaySongKey(s))
}

// setLyricDelayMs 写入当前曲的歌词延迟并触发重建，让歌词高亮/逐字进度与菜单
// 读数一起挪到新值。暂停中也生效（不依赖播放心跳）。
func (a *App) setLyricDelayMs(s player.Song, ms int) {
	if a == nil {
		return
	}
	if a.lyricDelay.set(a.Conf, lyricDelaySongKey(s), ms) {
		// 只走歌词口径：浮层开着时压后到关掉再补，不拆菜单。
		a.invalidateLyric()
	}
}

func (a *App) stepLyricDelay(s player.Song, dir int) {
	a.setLyricDelayMs(s, a.lyricDelayMs(s)+dir*lyricDelayStep)
}

// lyricClockAt 是歌词渲染看到的时钟：播放位置减去本曲延迟（正数让歌词更晚
// 出现，负数让歌词提前）。
func (a *App) lyricClockAt(pos float64) float64 {
	if a == nil || a.PL == nil {
		return pos
	}
	cur, ok := a.PL.Current()
	if !ok {
		return pos
	}
	return pos - float64(a.lyricDelayMs(cur))/1000
}
