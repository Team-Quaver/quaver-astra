package appui

import (
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/player"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 歌单 / 我喜欢这类歌曲列表右下角的两个悬浮动作：定位到正在播放的
// 那一行，以及回到列表顶部。按钮浮在内容之上，不占列表的布局空间。
const (
	listActionSize   = 38
	listActionRight  = 22
	listActionBottom = 22
	listActionGap    = 10

	// songRowHeight 与 songRow 的行高同一口径：虚拟列表按固定行高估算
	// 目标位置，改一处必须改另一处。
	songRowHeight = 54
	// listScrollDur 是定位/回顶的缓动时长，跟页面入场同一节奏。
	listScrollDur = 320 * time.Millisecond
)

// listScrollAnim 是一场由应用层驱动的列表滚动。ListState.ScrollTo 只能按行
// 瞬跳；这里改走 ScrollToOffset 的像素偏移，由 advanceSongListScroll 每帧
// 推进，虚拟列表也能像页面 Scroll 一样平滑。
type listScrollAnim struct {
	active   bool
	from, to float64
	start    time.Time
}

// songRowIndex 返回当前播放曲目在 songs 里的下标；不在列表里返回 -1。
// 身份口径与列表行共用 songListKey（网盘 CloudFileID / Mid / SongID+SongType
// / 名称歌手）：过去只比 Mid，网盘条目 Mid 为空时明明在列表里也被判成不在，
// 定位钮因此直接消失。
func (a *App) songRowIndex(songs []player.Song) int {
	cur, ok := a.PL.Current()
	if !ok {
		return -1
	}
	key := songListKey(cur)
	if key == "" {
		return -1
	}
	for i := range songs {
		if songListKey(songs[i]) == key {
			return i
		}
	}
	return -1
}

// scrollSongListToRow 平滑滚到第 row 行并把它居中；列表行高以 listState
// 登记的为准（歌单/我喜欢仍是 songRowHeight 54，网盘是 58），目标偏移可以
// 直接算出来，不需要先瞬跳再回头校准。
func (a *App) scrollSongListToRow(st *songListState, row int) {
	if row < 0 {
		return
	}
	h := float64(st.viewport)
	rowH := st.list.height()
	if st.pageScroll != nil {
		// 整页滚动：列表首行在内容里有 pageTop 的页头偏移，定位目标要把
		// 它算进去；上限取外层滚动容器当前的 MaxY。
		if h <= 0 {
			target := float64(st.pageTop) + float64(row)*rowH
			a.scrollPageListTo(st, target)
			return
		}
		target := float64(st.pageTop) + float64(row)*rowH - (h-rowH)/2
		// 目标不按当前 MaxY 夹紧：布局后内容高度可能还在变化；ScrollState
		// 会按最终布局的真实上限夹好。
		a.scrollPageListTo(st, max(0, target))
		return
	}
	if h <= 0 {
		// 首帧还没量到视口：退回瞬跳，至少不会不动。
		st.list.ScrollTo(row, s.Center)
		return
	}
	maxY := float64(len(st.songs))*rowH - h
	target := float64(row)*rowH - (h-rowH)/2
	a.scrollSongListTo(st, max(0, min(target, maxY)))
}

// scrollSongListToTop 平滑回到列表顶部。
func (a *App) scrollSongListToTop(st *songListState) {
	a.scrollSongListTo(st, 0)
}

func (a *App) scrollSongListTo(st *songListState, y float64) {
	if st.pageScroll != nil {
		a.scrollPageListTo(st, y)
		return
	}
	c := ui.Current()
	if c.Preferences().ReduceMotion {
		st.list.ScrollToOffset(max(0, y))
		st.scrollAnim = listScrollAnim{}
		return
	}
	st.scrollAnim = listScrollAnim{
		active: true,
		from:   st.list.Offset(),
		to:     max(0, y),
		start:  c.Now(),
	}
	a.animationFrame()
}

// scrollPageListTo 是整页滚动模式的定位/回顶缓动：目标写在持久的外层
// ScrollState 上，视图重建不会把动画节点一起丢掉。
func (a *App) scrollPageListTo(st *songListState, y float64) {
	c := ui.Current()
	if c.Preferences().ReduceMotion {
		st.pageScroll.ScrollTo(0, float32(max(0, y)))
		st.scrollAnim = listScrollAnim{}
		return
	}
	st.scrollAnim = listScrollAnim{
		active: true,
		from:   float64(st.pageScroll.Y()),
		to:     max(0, y),
		start:  c.Now(),
	}
	a.animationFrame()
}

// advanceSongListScroll 在每帧建列表前把偏移推到缓动曲线的当前位置。它必须
// 在 ui.List 之前调用：偏移请求要在本帧布局时被列表消费。
func (a *App) advanceSongListScroll(st *songListState) {
	if st.pageScroll != nil {
		a.advanceScrollTo(&st.scrollAnim, st.pageScroll)
		return
	}
	a.advanceScrollTo(&st.scrollAnim, st.list.state())
}

// advanceScrollTo 推进一场应用层驱动的平滑滚动：目标写在持久 ScrollState
// 上，视图重建不会把动画节点一起丢掉。
func (a *App) advanceScrollTo(an *listScrollAnim, sc *ui.ScrollState) {
	c := ui.Current()
	if !an.active {
		return
	}
	k := float32(c.Now().Sub(an.start)) / float32(listScrollDur)
	if k >= 1 {
		sc.ScrollTo(0, float32(an.to))
		an.active = false
		return
	}
	e := easePage(k)
	sc.ScrollTo(0, float32(an.from+(an.to-an.from)*float64(e)))
	a.animationFrame()
}

// deferredBoolSignal 是一次被按住 / 拖滚动条 / 下拉框压后的布尔信号翻转。
type deferredBoolSignal struct {
	sig   *ui.Signal[bool]
	value bool
}

// listAtTopSignal 取页面持久的「浮钮是否在顶部」布尔信号：首次按当前滚动
// 位置初始化，避免进页第一帧闪一下多余的按钮。
func (a *App) listAtTopSignal(p **ui.Signal[bool], atTop func() bool) *ui.Signal[bool] {
	if *p == nil {
		*p = ui.NewSignal(ui.Untrack(atTop))
	}
	return *p
}

// trackListAtTop 在页面侧订阅实际在滚的容器偏移，但只在 atTop 布尔值真正
// 翻转时才写信号。浮钮的局部 Dynamic 只订阅这个布尔信号，偏移每帧变化不会
// 反复重挂按钮节点——用户按住浮钮（或正在跑定位缓动）时节点才不会被换掉。
func (a *App) trackListAtTop(sig *ui.Signal[bool], atTop func() bool) {
	ui.Effect(func() {
		if sig == nil {
			return
		}
		a.setListAtTop(sig, atTop())
	})
}

// setListAtTop 只在布尔值变化时写信号；按住 / 拖滚动条 / 下拉框期间压后并
// 记下最后一次翻转，手势结束后的下一拍只补写一次这个布尔信号（见
// scheduleListTopFlush），不走根重建，免得松手点击被换树吃掉。
func (a *App) setListAtTop(sig *ui.Signal[bool], value bool) {
	if sig == nil || sig.Peek() == value {
		return
	}
	if press, menu := a.pressOrMenuGuard(); press || menu {
		a.listTopMu.Lock()
		a.listTopPending = &deferredBoolSignal{sig: sig, value: value}
		a.listTopMu.Unlock()
		a.listTopPendingOK.Store(true)
		return
	}
	a.listTopMu.Lock()
	a.listTopPending = nil
	a.listTopMu.Unlock()
	a.listTopPendingOK.Store(false)
	sig.Set(value)
}

// scheduleListTopFlush 把被手势/下拉框压后的布尔翻转排到下一拍。
func (a *App) scheduleListTopFlush() {
	if !a.listTopPendingOK.Load() {
		return
	}
	if !onViewThread() {
		a.flushListTop()
		return
	}
	ui.Current().After(0, a.flushListTop)
}

// flushListTop 在按住 / 拖滚动条 / 下拉框结束后补写一次被压后的布尔信号；
// 仍被别的守卫挡着时留到下一次手势结束。
func (a *App) flushListTop() {
	if !a.listTopPendingOK.Load() {
		return
	}
	if press, menu := a.pressOrMenuGuard(); press || menu {
		return
	}
	a.listTopMu.Lock()
	p := a.listTopPending
	a.listTopPending = nil
	a.listTopPendingOK.Store(false)
	a.listTopMu.Unlock()
	if p != nil && p.sig != nil && p.sig.Peek() != p.value {
		p.sig.Set(p.value)
	}
}

// songListActions 在页面右下角铺两个圆钮。浮钮的局部 ui.Dynamic 只订阅页面
// 侧的 atTop 布尔信号（见 trackListAtTop），不再直接读 ScrollState.Y()：
// 偏移逐帧变化不会重挂按钮节点，只有「是否在顶部」真正翻转时才增减按钮。
//
// 回顶只看滚动位置；定位按 songListKey 口径判断当前曲是否在本列表，在列表里
// 才建（不在列表就隐藏，不留点了没反应的按钮）。列表在顶部且当前曲不在列表
// 时整组不建，免得空占一层命中区。
func (a *App) songListActions(songs []player.Song, atTop *ui.Signal[bool], locate func(idx int), top func()) {
	ui.Dynamic(func() {
		locateIndex := a.songRowIndex(songs)
		at := true
		if atTop != nil {
			at = atTop.Get()
		}
		if locateIndex < 0 && at {
			return
		}
		ui.Column().Style(s.Position(s.Absolute), s.Right(listActionRight), s.Bottom(listActionBottom), s.Gap(listActionGap), s.Align(s.End), s.ZIndex(10)).Children(func() {
			// 回到顶部在定位钮上方：它随滚动出现/消失时，定位钮的位置不动，
			// 不会出现「点完定位、按钮从指针下溜走」的错位。
			if !at {
				a.listActionButton("toTop", "回到顶部", top)
			}
			if locateIndex >= 0 {
				a.listActionButton("locate", "定位到正在播放", func() { locate(locateIndex) })
			}
		})
	})
}

// listActionButton 是右下角的单枚玻璃圆钮。文字标签供 tooltip 与读屏使用，
// 视觉上只留图标，避免在列表内容上压出一块文字浮层。
func (a *App) listActionButton(icon, label string, onClick func()) {
	b := ui.ButtonBase().Style(s.Width(listActionSize), s.Height(listActionSize)).Style(s.Radius(listActionSize/2), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border.Alpha(0.8))).FocusRing(false).Style(hoverFade)
	b.Label(label)
	b.Tooltip(label)
	b.Children(func() {
		ui.Icon(Icons[icon]).Style(s.FontSize(fz(17)), s.TextColor(s.Palette.Text), s.AlignSelf(s.Center))
	})

	tint := s.Palette.Surface.Alpha(0.72)
	b.Style(s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.92)), s.BorderWidth(1), s.BorderColor(s.Palette.Border)))
	b.Material(navFrost{blur: 12, tint: tint})
	b.Style(s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 22, Spread: 0, Color: s.RGBA(0, 0, 0, 0.22)}))

	b = a.keepPress(b)
	b.OnClick(func() {
		onClick()
	})
}
