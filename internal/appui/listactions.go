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
// 和 songRow 的高亮口径一致，只认 Mid：没有 Mid 的条目（例如尚未落库的
// 本地占位）本来也无法稳定定位。
func (a *App) songRowIndex(songs []player.Song) int {
	cur, ok := a.PL.Current()
	if !ok || cur.Mid == "" {
		return -1
	}
	for i := range songs {
		if songs[i].Mid == cur.Mid {
			return i
		}
	}
	return -1
}

// scrollSongListToRow 平滑滚到第 row 行并把它居中；行高固定，目标偏移可以
// 直接算出来，不需要先瞬跳再回头校准。
func (a *App) scrollSongListToRow(st *songListState, row int) {
	if row < 0 {
		return
	}
	h := float64(st.viewport)
	if h <= 0 {
		// 首帧还没量到视口：退回瞬跳，至少不会不动。
		st.list.ScrollTo(row, s.Center)
		return
	}
	maxY := float64(len(st.songs))*songRowHeight - h
	target := float64(row)*songRowHeight - (h-songRowHeight)/2
	a.scrollSongListTo(st, max(0, min(target, maxY)))
}

// scrollSongListToTop 平滑回到列表顶部。
func (a *App) scrollSongListToTop(st *songListState) {
	a.scrollSongListTo(st, 0)
}

func (a *App) scrollSongListTo(st *songListState, y float64) {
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

// advanceSongListScroll 在每帧建列表前把偏移推到缓动曲线的当前位置。它必须
// 在 ui.List 之前调用：偏移请求要在本帧布局时被列表消费。
func (a *App) advanceSongListScroll(st *songListState) {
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

// songListActions 在页面右下角铺两个圆钮。locateIndex < 0 时只留「回到顶部」，
// atTop 为真时只留定位钮；两个都没必要时整组不建，免得空占一层命中区。
func (a *App) songListActions(locateIndex int, atTop bool, locate, top func()) {
	if locateIndex < 0 && atTop {
		return
	}
	ui.Column().Style(s.Position(s.Absolute), s.Right(listActionRight), s.Bottom(listActionBottom), s.Gap(listActionGap), s.Align(s.End), s.ZIndex(10)).Children(func() {
		// 回到顶部在定位钮上方：它随滚动出现/消失时，定位钮的位置不动，
		// 不会出现「点完定位、按钮从指针下溜走」的错位。
		if locateIndex >= 0 {
			if !atTop {
				a.listActionButton("toTop", "回到顶部", top)
			}
			a.listActionButton("locate", "定位到正在播放", locate)
		} else if !atTop {
			a.listActionButton("toTop", "回到顶部", top)
		}
	})
}

// listActionButton 是右下角的单枚玻璃圆钮。文字标签供 tooltip 与读屏使用，
// 视觉上只留图标，避免在列表内容上压出一块文字浮层。
func (a *App) listActionButton(icon, label string, onClick func()) {
	// TODO(mygo 1.0): .Style(s.BorderWidth(s.Palette.Border.Alpha(0.8))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): transitions are the attribute ui, with s.Enter(…) and s.Exit(…), in 1.0
	b := ui.ButtonBase().Style(s.Width(listActionSize), s.Height(listActionSize)).Style(s.Radius(listActionSize/2), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border.Alpha(0.8))).FocusRing(false).Style(hoverFade)
	b.Label(label)
	b.Tooltip(label)
	b.Children(func() {
		ui.Icon(Icons[icon]).Style(s.FontSize(fz(17)), s.TextColor(s.Palette.Text), s.AlignSelf(s.Center))
	})

	tint := s.Palette.Surface.Alpha(0.72)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if false {
		tint = s.Palette.SurfaceHover.Alpha(0.92)
		// TODO(mygo 1.0): .Border is an attribute now: put s.Border(…) in the element's Style, given a signal or a function of the state
		b.Style(s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	b.Material(navFrost{blur: 12, tint: tint})
	// TODO(mygo 1.0): .Shadow is an attribute now: put s.Style(s.Shadow(…)) in the element's Style, given a signal or a function of the state
	b.Style(s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 22, Spread: 0, Color: s.RGBA(0, 0, 0, 0.22)}))

	b.OnClick(func() {
		onClick()
	})
}
