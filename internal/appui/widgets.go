package appui

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// fmtTime 把秒数格式化成 m:ss。
func fmtTime(s float64) string {
	if s < 0 {
		s = 0
	}
	return fmt.Sprintf("%d:%02d", int(s)/60, int(s)%60)
}

// singersWithMid 过滤掉没有 mid 的歌手条目：没有 mid 就无法跳转，
// 菜单与列表行都不该把它算作可选项。
func singersWithMid(s player.Song) []player.Singer {
	out := make([]player.Singer, 0, len(s.Singers))
	for _, g := range s.Singers {
		if g.Mid != "" {
			out = append(out, g)
		}
	}
	return out
}

// singerJumpRoute 是歌手页路由（name 只用于页面标题的即时展示）。
func singerJumpRoute(g player.Singer) string {
	return "/singer/" + g.Mid + "?name=" + url.QueryEscape(g.Name)
}

// albumJumpRoute 返回专辑页路由。有些条目只有 pmid（形如 004xxx_1），
// 接口吃基名；amid 与 pmid 都为空时返回 ok=false。
func albumJumpRoute(s player.Song) (string, bool) {
	amid := s.AlbumMid
	if amid == "" {
		amid = strings.SplitN(s.AlbumPmid, "_", 2)[0]
	}
	if amid == "" {
		return "", false
	}
	name := s.Album
	if name == "" {
		name = "专辑"
	}
	return "/album/" + amid + "?name=" + url.QueryEscape(name), true
}

// sameNameSearchRoute 返回按歌名搜索的路由；没有歌名时返回 ok=false。
func sameNameSearchRoute(s player.Song) (string, bool) {
	kw := s.Name
	if kw == "" {
		kw = s.DisplayName()
	}
	if kw == "" {
		return "", false
	}
	return "/search?kw=" + url.QueryEscape(kw), true
}

// listState is the scroll position and geometry of a column of rows, kept
// by the app in 1.0: a ui.List scrolls it, in pixels, and only makes the
// rows in view.
type listState struct {
	scroll   *ui.ScrollState
	viewport float32
	rowH     float32
	reorder  func(rows []int, to int)
	key      func(int) any
}

func (l *listState) state() *ui.ScrollState {
	if l.scroll == nil {
		l.scroll = ui.NewScrollState()
	}
	return l.scroll
}

func (l *listState) height() float64 {
	if l.rowH <= 0 {
		return songRowHeight
	}
	return float64(l.rowH)
}

func (l *listState) ScrollTo(row int, align style.Alignment) {
	h := l.height()
	y := float64(row) * h
	switch align {
	case style.Center:
		y -= (float64(l.viewport) - h) / 2
	case style.End:
		y -= float64(l.viewport) - h
	}
	if y < 0 {
		y = 0
	}
	l.state().ScrollTo(0, float32(y))
}

func (l *listState) ScrollToOffset(y float64) {
	if y < 0 {
		y = 0
	}
	l.state().ScrollTo(0, float32(y))
}

// Offset 读滚动位置。这是每帧自己算的普通值，不在任何绑定里：页面由
// ui.Dynamic 每帧重建，不靠这次读触发重算，所以用 Untrack 说明是故意的
// （否则 mygo 会警告 “reads a signal outside any binding”）。
func (l *listState) Offset() float64 {
	return ui.Untrack(func() float64 { return float64(l.state().Y()) })
}

func (l *listState) Visible() (first, last int) {
	h := l.height()
	y := l.Offset()
	first = int(y / h)
	last = int((y + float64(l.viewport)) / h)
	return
}

// songListState 是“一列歌”的通用状态：数据 + 分页 + 虚拟列表。
type songListState struct {
	songs    []player.Song
	page     int
	hasMore  bool
	loading  bool
	loaded   bool
	err      string
	fetching bool // 防并发重复拉
	list     listState
	viewport float32
	// source 是这一列歌所在的页面（评论浮窗顶部的「播放来源」，也决定
	// 右键菜单里出不出「评论」）。只有歌单/歌手/我喜欢/专辑/每日 30 首
	// 这些页面会填，其余页面留空。
	source string
	// rowRight 与 songs 平行：某一行有值时右边显示这段文字（播放历史显示
	// 最近播放时间），留空/缺项时退回歌曲时长。
	rowRight []string
	// hideCover 为真时行内不画封面（专辑页顶部已有大封面，行内重复只是噪声）。
	hideCover bool
	// scrollAnim 是本页自己驱动的平滑滚动：ListState.ScrollTo 按行瞬跳，
	// 定位/回顶要按像素缓动，见 listactions.go。
	scrollAnim listScrollAnim
	// listActionsAtTop 是右下角浮钮的「是否在顶部」布尔信号：只在布尔翻转时
	// 写它，偏移逐帧变化不重挂按钮节点（见 listactions.go: trackListAtTop）。
	listActionsAtTop *ui.Signal[bool]
	// pageScroll 非 nil 时表示整页滚动模式：列表放在外层 ScrollView 里，
	// 不再自己滚（Grow(1) + TrackScroll），页头可以随页面滚走并出现吸顶条。
	pageScroll *ui.ScrollState
	// pageTop 是列表首行在滚动内容里的 y 偏移；pageRect 是外层滚动视口
	// 上一帧的窗口盒（定位偏移与 Visible 口径）。
	pageTop  float32
	pageRect ui.Rect
	// sticky 是整页滚动时页头→吸顶条的连续形变状态（见 stickybar.go）。
	sticky stickyMorph
	// view 是列表内搜索/排序的持久状态（信号）；viewRows/viewSongs/
	// viewRight 是应用过滤后的显示态，默认档 + 空搜索时全部为 nil，
	// 列表回落到 songs，与旧实现完全一致（见 songview.go）。
	view      songViewFilter
	viewRows  []int
	viewSongs []player.Song
	viewRight []string
}

// songList 渲染歌曲列表（虚拟化 + 滚到尾部自动翻页）。
// loadMore(page) 由调用方实现（在 goroutine 里拉数据后回填）。
// songListKey 是列表行/激活回查共用的曲目身份键，与 player 的本地历史
// 同口径：网盘条目用 CloudFileID，曲库用 Mid，缺退回 SongID/SongType 与
// 名称歌手。网盘条目过去因 Mid 为空、SongID=0 被 ""==0 匹配到第一条网盘行，
// 对某一行回车会播错行；身份为空时返回 "" 并由调用方跳过。
func songListKey(s player.Song) string {
	if s.CloudFileID != "" {
		return "cloud:" + s.CloudFileID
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

func (a *App) songList(st *songListState, loadMore func(page int), doubleClick func(i int)) {
	if st.pageScroll != nil {
		// 整页滚动模式：listState 的偏移就是外层页面的滚动偏移，浮钮
		// 的「是否在顶部」与测试里的 Offset/Visible 都读同一份。
		st.list.scroll = st.pageScroll
	}
	a.advanceSongListScroll(st)
	// 显示切片：列表内搜索/排序生效时是过滤/排序后的切片，否则就是
	// st.songs（歌手/发现页/搜索页没有 view，恒等回落，行为不变）。
	display := st.displaySongs()
	if len(display) == 0 {
		msg := "什么都没有"
		if st.viewRows != nil {
			// 搜索/排序态下没有命中：明确提示，而不是“什么都没有”。
			msg = "没有匹配的歌曲"
		}
		if st.loading {
			msg = "加载中…"
		} else if st.err != "" {
			msg = st.err
		}
		ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(8), style.Padding(24)).Children(func() {
			if st.loading {
				ui.Spinner()
			}
			ui.Text(msg).Style(style.FontSize(fz(13)), style.TextColor(style.Palette.TextMuted))
		})
		return
	}
	key := songListKey
	lst := ui.List(display, key, func(s player.Song, r ui.ListRow) {
		// 行里的状态（当前曲、是否在播、是否收藏）是建行时读一次的普通
		// 值：外层 ui.Dynamic 每帧会整页重建，这里不需要绑定，Untrack
		// 说明这一读是故意的，不是漏了 s.Dynamic。
		// 列表里的行把按压留给 List 自己的行节点：把内容标成可点击会抢走
		// 指针目标，List 就收不到单击/双击，OnActivate 也就不再触发。
		idx := ui.Untrack(func() int { return r.Index() })
		ui.Untrack(func() ui.Element { return a.songRow(st, idx, nil) })
		el := r.Element()
		el.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Button == 0 && doubleClick != nil {
				a.rowPressed(songClickKey(s, idx), func() { doubleClick(idx) })
			}
		})
		a.keepPress(el)
	})
	// MadeWhileShown 让放在外层整页 ScrollView 里的 songList 也只创建/挂
	// 当前视口附近的行（虚拟列表本身仍保留全部高度），避免大列表在保留式
	// 视图里一次建出上千节点。在自带滚动区的页面里行为不变。
	lst.MadeWhileShown(func(player.Song) bool { return true })
	if st.pageScroll != nil {
		// 整页滚动：列表按全部行高撑开，滚动由外层 ScrollView 接管。
		lst.Style(style.Width(style.Fill), style.Padding(0, 0, 24, 0)).RowHeight(songRowHeight)
	} else {
		lst.Style(style.Grow(1)).RowHeight(songRowHeight).TrackScroll(st.list.state())
	}
	if doubleClick != nil {
		lst.OnActivate(func(s player.Song) {
			if a.rowActivatedRecently() {
				return
			}
			key := songListKey(s)
			if key == "" {
				return
			}
			for i := range display {
				if songListKey(display[i]) == key {
					doubleClick(i)
					return
				}
			}
		})
	}
	if st.list.reorder != nil {
		lst.Reorder(st.list.reorder)
	}
	// List 的虚拟行让 Size reader 一直是 0，量视口只能读布局后的 Bounds；
	// 每趟 build 都是新节点，布局前的 Bounds 为 0，不能覆盖上一帧的值。
	ui.Effect(func() {
		lst.Size().Get()
		ui.Current().Size().Get()
		if b := lst.Bounds(); b.H > 0 {
			if st.pageScroll != nil {
				if st.pageRect.H > 0 {
					y := ui.Untrack(func() float32 { return st.pageScroll.Y() })
					st.pageTop = b.Y - st.pageRect.Y + y
					st.viewport = st.pageRect.H
					st.list.viewport = st.pageRect.H
				}
			} else {
				st.viewport = b.H
			}
		}
	})

	// 接近尾部时翻页
	if st.hasMore && loadMore != nil && !st.loading && !st.fetching && len(display) > 0 {
		if _, last := st.list.Visible(); last >= len(display)-6 {
			st.fetching = true
			st.page++
			go loadMore(st.page)
		}
	}
}

// songRow 单行歌（54px）：序号/♪、封面、标题、歌手·专辑、红心、时长。
// extraMenu 让调用方追加菜单项（如歌单详情页的「从歌单删除」）。
func (a *App) songRow(st *songListState, i int, doubleClick func(i int), extraMenu ...func(m *ui.Menu, s player.Song, i int)) ui.Element {
	c := ui.Current()
	// Every rebuild makes these rows anew, so the theme is read once on
	// purpose: Untrack keeps it from looking like a missed binding.
	t := ui.Untrack(func() *ui.Theme { return c.Theme() })
	// 行号是显示行下标（过滤/排序后），取歌与行右侧文字都要走显示态，
	// 否则过滤后会按下标取错歌甚至越界。
	s := st.displaySongs()[i]
	cur, _ := a.PL.Current()
	isCur := cur.Mid == s.Mid
	playing := a.PL.Playing() && isCur
	loved := a.PL.IsLoved(s.Mid)

	row := ui.Row().Style(style.Width(style.Fill), style.Height(songRowHeight), style.Padding(0, 10, 0, 10), style.Gap(12), style.Align(style.Center), style.Radius(8), hoverFade).
		Label(s.DisplayName())
	row.Children(func() {
		// 序号列
		ui.Box().Style(style.Width(26), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			if playing {
				ui.Icon(Icons["note"]).Style(style.FontSize(fz(15)), style.TextColor(style.Palette.Accent), style.AlignSelf(style.Center))
			} else {
				ui.Textf("%02d", i+1).Style(style.FontSize(fz(12)), style.TextColor(style.Palette.TextMuted), style.AlignSelf(style.Center))
			}
		})
		// 封面
		if !st.hideCover {
			ui.Box().Style(style.Width(44), style.Height(44)).Style(style.Radius(6), style.Overflow(style.Clip), style.Background(style.Palette.SurfaceHover), style.Align(style.Center), style.Justify(style.Center)).Label("歌曲封面").Children(func() {
				ui.Icon(Icons["note"]).Style(style.FontSize(fz(18)), style.TextColor(style.Palette.TextMuted), style.AlignSelf(style.Center))
				if url := a.songCoverURL(s, 300); url != "" {
					a.coverImage(url)
				}
			})
		}
		// 标题 + 歌手
		ui.Column().Style(style.Grow(1), style.Gap(1)).Children(func() {
			ui.Text(s.DisplayName()).Style(style.FontSize(fz(14)), style.SingleLine(true), style.Ellipsis("…"))
			sub := s.Artists
			if s.Album != "" {
				sub += " · " + s.Album
			}
			ui.Text(sub).Style(style.FontSize(fz(12)), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
		})
		// 红心：每行常驻。未收藏是空心（正文色），已收藏是实心红。
		//
		// 以前只在 loved||hover 时才画，另外两种状态整行看不见红心：一旦
		// 「我喜欢」没同步上来（冷启动网络抖动、分页半途失败），收藏过的歌
		// 也一起变成空白，看上去就是「红心渲染不出来」。空心常驻后一眼可辨，
		// 也不用拿鼠标去把图标「擦」出来。
		//
		// 配色统一走 heartStyle（未收藏用正文色，不用 TextMuted：线框图标在
		// 深色底上再降一档亮度就没可读性了；已收藏是实心红）。
		hb := ui.ButtonBase().Style(style.Width(28), style.Height(28)).Style(style.Radius(14), style.Align(style.Center), style.Justify(style.Center)).Style(hoverFade, style.Hover(style.Background(style.Palette.SurfaceHover))).Group()
		hb.Children(func() {
			name, col := heartStyle(loved, false, t)
			// 悬停预演红心色，收藏状态由 GroupHover 的图标色表达，不需要重建视图。
			ui.Icon(Icons[name]).Style(style.FontSize(fz(16)), style.TextColor(col), style.AlignSelf(style.Center), style.GroupHover(style.TextColor(t.Danger))).
				Label(loveLabel(loved))
		})
		hb.OnClick(func() {
			a.PL.ToggleLove(s)
		})
		// 时长（播放历史页在右边显示最近播放时间）
		right := fmtTime(s.Interval)
		rightW := float32(44)
		if txt := st.rowRightAt(i); txt != "" {
			right = txt
			rightW = 108
		}
		ui.Text(right).Style(style.FontSize(fz(12)), style.TextColor(style.Palette.TextMuted), style.Width(rightW), style.TextAlign(style.End))
	})

	if !isCur {
		row.Style(style.Hover(style.Background(style.Palette.SurfaceHover)))
	}
	if isCur {
		row.Style(style.Background(a.rowTint(t)))
	}
	if doubleClick != nil {
		// A row outside a ui.List owns its double click: pressing it makes
		// it the pointer's target, so the press arrives here. Pairing by
		// time keeps the two clicks together even if a rebuild lands between
		// them and the engine sees a new element.
		key := songClickKey(s, i)
		row.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Button == 0 {
				a.rowPressed(key, func() { doubleClick(i) })
			}
		})
		a.keepPress(row)
	}

	row.ContextMenu(func(m *ui.Menu) {
		a.songContextMenu(m, s, loved, i, st.source, extraMenu...)
	})
	return row
}

// songContextMenu 填充歌曲的右键菜单。歌单/榜单的完整行与首页「新歌速递」
// 的紧凑行共用它，两处能力不会各自漂移。
//
// source 是这一行所在页面（评论浮窗顶部的「播放来源」）；为空时菜单里
// 不出「评论」项——只在歌单/歌手/我喜欢/专辑/每日 30 首这些页面提供。
//
// extraMenu 是页面专属的追加项。只有调用方确实有追加项时才传回调；
// 传 nil 时这里不会再补前置分隔线，避免「添加到歌单」后面出现两条
// 紧挨着的分隔线（从首页进入非自建歌单时曾触发）。
func (a *App) songContextMenu(m *ui.Menu, s player.Song, loved bool, row int, source string, extraMenu ...func(m *ui.Menu, s player.Song, row int)) {
	// 下一首播放：排到当前曲之后等着，不打断当前播放（主项目
	// enqueueNext 的语义）。队列还空着时 EnqueueNext 会直接起播，
	// toast 文案跟着分叉，否则「什么都没发生」。
	c := ui.Current()
	m.Item("下一首播放").OnClick(func() {
		name := s.DisplayName()
		if name == "" {
			name = "这首歌"
		}
		_, playing := a.PL.Current()
		a.PL.EnqueueNext(s)
		if playing {
			c.Toast("已插队：" + name + "（下一首播放）")
		} else {
			c.Toast("开始播放：" + name)
		}
	})
	m.Item("添加到队列").OnClick(func() {
		a.PL.EnqueueMany([]player.Song{s})
		c.Toast("已加入队列")
	})
	m.Separator()
	label := "收藏"
	if loved {
		label = "取消收藏"
	}
	m.Item(label).OnClick(func() {
		a.PL.ToggleLove(s)
	})
	// 添加到歌单：列出用户自建歌单，末尾固定一个「加入至新建歌单」。
	m.Submenu("添加到歌单", func(m *ui.Menu) {
		a.addToPlaylistItems(m, s)
	})
	// 调用方追加的菜单项（歌单详情页的「从歌单删除」等）。
	if len(extraMenu) > 0 && extraMenu[0] != nil {
		m.Separator()
		extraMenu[0](m, s, row)
	}
	m.Separator()
	m.Submenu("跳转至", func(m *ui.Menu) {
		m.Submenu("歌手", func(m *ui.Menu) {
			shown := false
			for _, g := range singersWithMid(s) {
				shown = true
				g := g
				m.Item(g.Name).OnClick(func() {
					a.Router.Push(singerJumpRoute(g))
				})
			}
			if !shown {
				m.Item("没有歌手信息").Disabled(true)
			}
		})
		m.Submenu("专辑", func(m *ui.Menu) {
			target, ok := albumJumpRoute(s)
			name := s.Album
			if name == "" {
				name = "专辑"
			}
			m.Item(name).Disabled(!ok).OnClick(func() {
				a.Router.Push(target)
			})
		})
		if target, ok := sameNameSearchRoute(s); ok {
			m.Item("同名搜索").OnClick(func() {
				a.Router.Push(target)
			})
		} else {
			m.Item("同名搜索").Disabled(true)
		}
	})
	m.Submenu("更多操作", func(m *ui.Menu) {
		m.Item("复制歌曲链接").Disabled(s.Mid == "").OnClick(func() {
			c.WriteClipboard("https://y.qq.com/n/ryqq/songDetail/" + s.Mid)
			c.Toast("已复制歌曲链接")
		})
		m.Item("复制歌曲名称").OnClick(func() {
			text := s.DisplayName()
			if s.Subtitle != "" {
				text += " " + s.Subtitle
			}
			c.WriteClipboard(text)
			c.Toast("已复制：" + s.DisplayName())
		})
	})
	// 评论：只有标明来源的页面才出这一项（见 source）。评论接口按数字
	// 歌曲 id 取，没有 id 的条目（网盘/异常条目）置灰。
	if source != "" {
		m.Separator()
		m.Item("评论").Disabled(s.SongID == 0).OnClick(func() {
			a.openComments(s, source)
		})
	}
}

// loveLabel 是红心的无障碍名（也供 UI 测试定位）：图标本身对读屏是隐形的。
func loveLabel(loved bool) string {
	if loved {
		return "取消收藏"
	}
	return "收藏"
}

// rowTint 当前播放行的底色。
func (a *App) rowTint(t *ui.Theme) style.Color {
	return t.Accent.Alpha(0.1)
}

// playListNow 用列表替换队列并播放第 i 首。
func (a *App) playListNow(songs []player.Song, i int) {
	if len(songs) == 0 {
		return
	}
	a.PL.PlayList(songs, i)
}

// playFrom 与 playListNow 相同，但记下播放来源（评论浮窗顶部的「播放来源」）。
func (a *App) playFrom(songs []player.Song, i int, source string) {
	if len(songs) == 0 {
		return
	}
	if i >= 0 && i < len(songs) {
		a.setPlayOrigin(songs[i], source)
	}
	a.PL.PlayList(songs, i)
}

// sectionHeader 是区块标题（右侧可选动作）。
func sectionHeader(title string, action func()) {
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
		ui.Text(title).Style(style.FontSize(fz(16)), style.FontWeight(800))
		ui.Box().Style(style.Width(22), style.Height(2), style.Background(style.Palette.Accent.Alpha(0.72)), style.Margin(0, 0, 0, 1))
		ui.Spacer()
		if action != nil {
			action()
		}
	})
}

// linkButton 是文字按钮。
func linkButton(label string, onClick func()) ui.Element {
	b := ui.ButtonBase().Style(style.Padding(4, 8), style.Radius(6), style.Hover(style.Background(style.Palette.SurfaceHover), style.TextColor(style.Palette.Text))).Children(func() {
		ui.Text(label).Style(style.FontSize(fz(12.5)), style.TextColor(style.Palette.TextMuted))
	})
	b.OnClick(func() {
		onClick()
	})
	return b
}

// primaryBtn 主按钮。
func primaryBtn(label string, onClick func()) {
	ui.PrimaryButton(label).OnClick(func() {
		onClick()
	})
}

// plainBtn 次按钮。
func plainBtn(label string, onClick func()) {
	ui.Button(label).OnClick(func() {
		onClick()
	})
}

// scrollState returns the scroll state p points to, made when it is nil:
// a state struct's zero value works before its view is bound.
func scrollState(p **ui.ScrollState) *ui.ScrollState {
	if *p == nil {
		*p = ui.NewScrollState()
	}
	return *p
}

// keepPress marks an element as owning the pointer from press to release.
// While it does, invalidate holds the view back: rebuilding would replace
// the pressed element and the release that clicks it or ends its drag
// would go to a node that is no longer there. Only an invalidation actually
// held back rebuilds on release: rebuilding after every plain click would
// replace the row between the two clicks of a double click.
func (a *App) keepPress(el ui.Element) ui.Element {
	return el.OnPress(a.setHold)
}

// setHold begins or ends a press that owns the pointer, rebuilding on
// release only when an invalidation waited for it.
func (a *App) setHold(down bool) {
	if down {
		a.holdAt.Store(a.viewNow().UnixNano())
		a.hold.Store(true)
		return
	}
	a.holdAt.Store(0)
	a.hold.Store(false)
	if a.heldInvalidate.Swap(false) {
		// 松手后的点击还在本次事件里派发：把压后的整页重建排到下一拍，
		// 免得先把按下的节点换掉、点击落空（浮钮/播放条按钮都靠这条）。
		if onViewThread() {
			ui.Current().After(0, a.invalidateNow)
		} else {
			a.invalidateNow()
		}
		// 整页重建会连歌词子树一起刷新，被压后的那一次不用再单独补。
		a.lyricDeferred.Store(false)
		a.scheduleListTopFlush()
		return
	}
	a.scheduleLyricDeferredFlush()
	a.scheduleListTopFlush()
}

// setBarDrag 是 ui.OnBarDrag 的回调：指针开始/结束拖一条滚动条的滑块。
// 拖动期间重建视图会换掉滚动容器，拖动当场结束；所以与按住一样把
// invalidate 压后到松手，松开时把等着的重建立刻补上。
func (a *App) setBarDrag(dragging bool) {
	a.barDrag.Store(dragging)
	if dragging {
		return
	}
	if a.heldInvalidate.Swap(false) {
		a.invalidateNow()
		a.lyricDeferred.Store(false)
		a.scheduleListTopFlush()
		return
	}
	a.scheduleLyricDeferredFlush()
	a.scheduleListTopFlush()
}

// rowDoubleClickWindow is how long two presses on the same row count as a
// double click. The engine also pairs them by element; this runs by time so
// a rebuild between the presses does not split the pair.
const rowDoubleClickWindow = 400 * time.Millisecond

// rowPressed notes a press on the row named key and plays it when the
// previous press was on the same row within rowDoubleClickWindow.
func (a *App) rowPressed(key string, play func()) {
	if key == "" {
		return
	}
	now := ui.Current().Now()
	if a.lastClickKey == key && !a.lastClickAt.IsZero() && now.Sub(a.lastClickAt) <= rowDoubleClickWindow {
		a.lastClickKey, a.lastClickAt = "", time.Time{}
		a.lastActivateAt = now
		play()
		return
	}
	a.lastClickKey, a.lastClickAt = key, now
}

// rowActivatedRecently reports whether rowPressed just played a row: a
// list's OnActivate hears the same double click, and would play it again.
func (a *App) rowActivatedRecently() bool {
	return !a.lastActivateAt.IsZero() && ui.Current().Now().Sub(a.lastActivateAt) < 200*time.Millisecond
}

// songClickKey names a song row for double-click pairing.
func songClickKey(s player.Song, i int) string {
	if s.Mid != "" {
		return s.Mid
	}
	if s.SongID != 0 || s.SongType != 0 {
		return fmt.Sprint(s.SongID, "/", s.SongType)
	}
	return fmt.Sprint("row/", i)
}
