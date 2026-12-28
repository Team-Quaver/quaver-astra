package appui

import (
	"sort"
	"strings"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/player"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/egoist/mygo/ui"
)

// ===== 列表内搜索 + 排序 =====
//
// 歌单详情 / 每日 30 首 / 我喜欢 / 播放历史 / 音乐网盘五个页面的歌曲列表
// 支持不联网的列表内过滤与三档排序。这里只放纯逻辑：输入原始切片 +
// 搜索词 + 排序档，输出「显示行 → 原始下标」映射；视图层拿映射拼出显示
// 切片，所有列表操作（播放、删除、定位）都先映射回原始下标或直接作用在
// 显示切片上。
//
// 默认档 + 空搜索时映射为 nil（恒等），视图与旧实现完全一致：不重建切片、
// 不开拖拽之外的任何新路径。

// songViewOrder 是排序档位。
type songViewOrder int

const (
	songOrderDefault songViewOrder = iota // 页面原有顺序（即加入顺序）
	songOrderName                         // 按歌名拼音序
	songOrderArtist                       // 按歌手拼音序
)

// songViewFilter 是单个页面持久的搜索/排序状态。信号跨视图重建保留，
// 打字只重建列表子树，不重建吸顶覆盖层里的输入框。
type songViewFilter struct {
	query *ui.Signal[string]
	order *ui.Signal[int]
	// desc 是排序方向（true=倒序）：只对名字/歌手两档生效，默认档忽略，
	// 但方向本身随页面状态保留，切回名字/歌手时沿用上次的方向。
	desc *ui.Signal[bool]
}

func (f *songViewFilter) querySig() *ui.Signal[string] {
	if f.query == nil {
		f.query = ui.NewSignal("")
	}
	return f.query
}

func (f *songViewFilter) orderSig() *ui.Signal[int] {
	if f.order == nil {
		f.order = ui.NewSignal(int(songOrderDefault))
	}
	return f.order
}

func (f *songViewFilter) descSig() *ui.Signal[bool] {
	if f.desc == nil {
		f.desc = ui.NewSignal(false)
	}
	return f.desc
}

// isDefault 报告当前是否停在「默认顺序 + 空搜索」。默认档下列表必须与
// 旧实现完全一致（恒等映射），拖拽重排也只在此时放行。调用方在已经
// 跟踪信号的 Dynamic 里读它；视图体外层要读时先 Untrack。
func (f *songViewFilter) isDefault() bool {
	return songViewOrder(f.orderSig().Get()) == songOrderDefault &&
		strings.TrimSpace(f.querySig().Get()) == ""
}

// songCollator 是 zh 口音的大小写不敏感排序器：歌名/歌手按拼音序排，
// 与系统输入习惯一致。排序器可以复用，构造成本只付一次。
var songCollator = collate.New(language.Chinese, collate.IgnoreCase)

// songLess 报告 a 是否应排在 b 前面（大小写不敏感拼音序）。
func songLess(a, b string) bool {
	if a == b {
		return false
	}
	return songCollator.CompareString(strings.ToLower(a), strings.ToLower(b)) < 0
}

// songViewQuery 归一化搜索词：去首尾空格。匹配本身忽略大小写。
func songViewQuery(q string) string {
	return strings.TrimSpace(q)
}

// songMatches 报告歌曲是否命中搜索词：歌名 / 歌手 / 专辑任一字段
// 包含关键词即命中，忽略大小写。
func songMatches(s player.Song, q string) bool {
	if q == "" {
		return true
	}
	needle := strings.ToLower(q)
	fields := [3]string{s.DisplayName(), s.Artists, s.Album}
	for _, f := range fields {
		if f != "" && strings.Contains(strings.ToLower(f), needle) {
			return true
		}
	}
	return false
}

// songViewRows 计算「显示行 → 原始下标」映射。默认档 + 空搜索返回 nil
// （恒等，调用方直接用原切片）；否则返回过滤/排序后的下标序列，
// 稳定排序保证同键歌曲保持原相对顺序。
func songViewRows(songs []player.Song, query string, order songViewOrder) []int {
	return songViewRowsDir(songs, query, order, false)
}

// songViewRowsDir 是带方向的 songViewRows。倒序定义为「正序结果的逆序」：
// 先按正序稳定排好，再整体反转——同名项在倒序里的相对顺序正好反过来，
// 与正序严格互逆（不能改成稳定排序 + 反向比较器：那样同名项仍保持原
// 顺序，不是正序的逆）。默认档永远是页面原顺序，方向对它无效。
func songViewRowsDir(songs []player.Song, query string, order songViewOrder, desc bool) []int {
	query = songViewQuery(query)
	if query == "" && order == songOrderDefault {
		return nil
	}
	rows := make([]int, 0, len(songs))
	for i := range songs {
		if songMatches(songs[i], query) {
			rows = append(rows, i)
		}
	}
	switch order {
	case songOrderName:
		sortSongRows(songs, rows, func(s player.Song) string { return s.DisplayName() })
	case songOrderArtist:
		sortSongRows(songs, rows, func(s player.Song) string { return s.Artists })
	}
	if desc && order != songOrderDefault {
		for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
			rows[i], rows[j] = rows[j], rows[i]
		}
	}
	return rows
}

// sortSongRows 按取出的键对下标做稳定排序：同名/同歌手保持页面原顺序。
func sortSongRows(songs []player.Song, rows []int, key func(player.Song) string) {
	sort.SliceStable(rows, func(i, j int) bool {
		return songLess(key(songs[rows[i]]), key(songs[rows[j]]))
	})
}

// remapStrings 把平行数组按显示映射重排（播放历史的行右侧时间等）。
func remapStrings(src []string, rows []int) []string {
	if len(src) == 0 {
		return nil
	}
	out := make([]string, len(rows))
	for i, r := range rows {
		if r >= 0 && r < len(src) {
			out[i] = src[r]
		}
	}
	return out
}

// applySongView 按 st.view 的搜索词与排序档重算显示切片，写回
// st.viewRows / st.viewSongs / st.viewRight。
//
// 必须在列表子树的 ui.Dynamic 里调用：它要读搜索/排序信号（让打字与
// 点排序只重建列表子树），写的是普通字段。默认档 + 空搜索时清空显示态，
// 视图回落到 st.songs，与旧实现完全一致。
func applySongView(st *songListState) {
	rows := songViewRowsDir(st.songs, st.view.querySig().Get(), songViewOrder(st.view.orderSig().Get()), st.view.descSig().Get())
	if rows == nil {
		st.viewRows, st.viewSongs, st.viewRight = nil, nil, nil
		return
	}
	st.viewRows = rows
	songs := make([]player.Song, len(rows))
	for i, r := range rows {
		songs[i] = st.songs[r]
	}
	st.viewSongs = songs
	st.viewRight = remapStrings(st.rowRight, rows)
}

// applyCloudView 是网盘版的 applySongView：rows 仍按 songs（与 items
// 平行）算，同时产出 viewItems 供行渲染与 playCloudSong 使用。
func applyCloudView(st *cloudState) {
	rows := songViewRowsDir(st.songs, st.list.view.querySig().Get(), songViewOrder(st.list.view.orderSig().Get()), st.list.view.descSig().Get())
	if rows == nil {
		st.viewRows, st.viewItems = nil, nil
		st.list.viewRows, st.list.viewSongs = nil, nil
		return
	}
	st.viewRows = rows
	items := make([]backend.CloudItem, len(rows))
	songs := make([]player.Song, len(rows))
	for i, r := range rows {
		items[i] = st.items[r]
		songs[i] = st.songs[r]
	}
	st.viewItems = items
	st.list.viewRows = rows
	st.list.viewSongs = songs
}

// displayItems 返回当前应渲染的网盘条目：有过滤/排序结果时用显示切片，
// 否则回落原始 items（默认档）。
func (st *cloudState) displayItems() []backend.CloudItem {
	if st.viewItems != nil {
		return st.viewItems
	}
	return st.items
}

// displaySongs 返回与 displayItems 平行的播放器曲目显示切片。
func (st *cloudState) displaySongs() []player.Song {
	if st.list.viewSongs != nil {
		return st.list.viewSongs
	}
	return st.songs
}

// displaySongs 返回当前应渲染的切片：有显示态时是过滤/排序后的切片，
// 否则是原始切片（默认档）。
func (st *songListState) displaySongs() []player.Song {
	if st.viewSongs != nil {
		return st.viewSongs
	}
	return st.songs
}

// originalIndex 把显示行下标映射回原始切片下标；恒等映射时原样返回。
func (st *songListState) originalIndex(i int) int {
	if st.viewRows != nil && i >= 0 && i < len(st.viewRows) {
		return st.viewRows[i]
	}
	return i
}

// rowRightAt 返回显示行右侧的附加文字（播放历史的最近播放时间），
// 越界或没有显示态时回退原始下标。
func (st *songListState) rowRightAt(i int) string {
	src := st.rowRight
	if st.viewRight != nil {
		src = st.viewRight
	}
	if i >= 0 && i < len(src) {
		return src[i]
	}
	return ""
}
