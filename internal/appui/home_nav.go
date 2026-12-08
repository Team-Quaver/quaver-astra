package appui

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 首页右侧快捷跳转：一份悬浮在内容之上的区块目录。
//
// 它只在指针靠近右侧中部时展开，离开后自动收回，避免与首页的封面和卡片
// 抢注意力。跳转交给滚动容器平滑滚到对应区块；无限电台一项回到整页顶部，
// 不会打断正在播放的电台。
const (
	homeNavWidth  = 148
	homeNavEdge   = 16
	homeNavDelay  = 420 * time.Millisecond
	homeNavFade   = 180 * time.Millisecond
	homeGripWidth = 26
	homeGripH     = 96
	homeNavBlur   = 10
)

// homeNavItem 是快捷跳转的一项：显示名 + 目标区块。
type homeNavItem struct {
	label  string
	anchor ui.Element
	// top 表示这一项跳回页面顶部，而不是把某个区块顶到顶部。
	top bool
}

// navFrost 是按钮自己的磨砂背景：先把按钮下方的页面内容糊掉，再罩一层
// 随状态变化的主题色。底色和边框仍在同一层里画，文字不会被一起糊掉。
type navFrost struct {
	blur float32
	tint s.Color
}

func (f navFrost) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	glass.Blur{Radius: f.blur}.PaintMaterial(p, box, radii)
	p.FillRadii(box, radii, f.tint)
}

// homeQuickNav 构建右侧快捷跳转。navShown 由前几帧的指针位置维护：
// 收起时只留一条很窄的把手，指针碰到把手或已经展开的目录时展开。
func (a *App) homeQuickNav(items []homeNavItem, active int) {
	c := ui.Current()
	st := &a.home
	now := c.Now()
	t := ui.Untrack(func() *ui.Theme { return c.Theme() })

	// 把手先建，展开后的目录在它上面：两者右侧有几像素重叠，
	// 不能让一层隐形按钮挡住目录最右端的点击。
	grip := ui.ButtonBase().Style(s.Position(s.Absolute), s.Top(s.Percent(50)), s.Right(4), s.Radius(homeGripWidth/2), s.Align(s.Center), s.Justify(s.Center)).Style(s.TranslatePercent(0, -50)).Style(s.Width(homeGripWidth), s.Height(homeGripH)).
		FocusRing(false).Label("快捷跳转")
	grip.Style(s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.55))))
	grip.Children(func() {
		ui.Box().Style(s.Width(3), s.Height(30), s.Radius(2), s.Background(s.Palette.Accent.Alpha(0.6)))
	})
	grip.OnHover(func(in bool) {
		if in {
			st.gripHoverAt = ui.Current().Now()
			if st.gripHover {
				// 重建换掉节点后，指针下同一位置的元素会再报一次 enter；
				// 只续期，不再 invalidate，否则整页会重建-enter-重建地死循环。
				return
			}
			st.gripHover = true
		} else {
			if !st.gripHover {
				return
			}
			st.gripHover = false
		}
		a.invalidate()
	})
	gripHovered := st.gripHover && now.Before(st.gripHoverAt.Add(homeNavDelay))
	// 点把手也要能把目录叫出来：只改普通字段而不 invalidate，视图不会重建，
	// 看起来就是「侧边按钮没反应」。点击给一段更长的停留时间，够指针移进
	// 目录；悬停的延长只加不减，不会把点击给的时间改短。
	grip.OnClick(func() {
		st.navShown = true
		if end := now.Add(2 * time.Second); st.navHideAt.Before(end) {
			st.navHideAt = end
		}
		a.invalidate()
	})

	// 视图每次重建都会换掉悬停节点，OnHover(false) 有时收不到；给两边都
	// 加一个时间窗，指针真的离开后由到期重建把它收起来。
	layerHovered := st.layerHover && now.Before(st.layerHoverAt.Add(homeNavDelay))
	// Decide whether the directory shows before making it, so that its
	// input follows the state of this frame rather than the last.
	switch {
	case gripHovered || layerHovered:
		st.navShown = true
		if end := now.Add(homeNavDelay); st.navHideAt.Before(end) {
			st.navHideAt = end
		}
		// 指针一直在把手/目录上时，延长到期后继续续期，而不是 420ms 后收起。
		c.After(homeNavDelay, a.invalidate)
	case st.navShown && !now.Before(st.navHideAt):
		st.navShown = false
	case st.navShown:
		c.After(st.navHideAt.Sub(now), a.invalidate)
	}

	layer := ui.Column().Style(s.Position(s.Absolute), s.Top(s.Percent(50)), s.Right(homeNavEdge), s.Width(homeNavWidth), s.Gap(7), s.Align(s.End), s.ZIndex(10)).Style(s.TranslatePercent(0, -50)).
		IgnoreInput(!st.navShown)
	layer.Children(func() {
		for i, it := range items {
			a.homeNavButton(t, it, i, i == active)
		}
	})
	layer.OnHover(func(in bool) {
		if in {
			st.layerHoverAt = ui.Current().Now()
			if st.layerHover {
				return // 同 grip：重复 enter 只续期，不再触发重建
			}
			st.layerHover = true
		} else {
			if !st.layerHover {
				return
			}
			st.layerHover = false
		}
		a.invalidate()
	})

	vis := float32(0)
	if st.navShown {
		vis = 1
	}
	k := vis
	layer.Style(ui.LiveOpacity(k), s.TranslatePercent(0, 0), s.Y((1-k)*10)).
		AccessHidden(!st.navShown)

	// 收起状态留一根很淡的竖线作为入口；展开后跟着目录一起淡出。
	grip.Style(ui.LiveOpacity(1 - k))
}

// homeNavButton 是目录里的一项。激活项用强调色和更长的一道线标记，
// 与首页区块标题的短横线保持同一套语言。
func (a *App) homeNavButton(t *ui.Theme, it homeNavItem, index int, active bool) {
	lineW := float32(12)
	lineCol := t.TextMuted.Alpha(0.6)
	ink := t.Text
	if active {
		lineW = 20
		lineCol = t.Accent
		ink = t.Accent
	}

	b := ui.ButtonBase().Style(s.Height(32), s.Padding(0, 12), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1), s.BorderColor(t.Border.Alpha(0.75))).Style(hoverFade).Style(s.Hover(s.Background(t.SurfaceHover.Alpha(0.5))))
	b.Label("跳转到" + it.label)
	b.Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(it.label).Style(s.FontSize(fz(12.5)), s.FontWeight(700), s.TextColor(ink))
			ui.Box().Style(s.Width(lineW), s.Height(2), s.Radius(1), s.Background(lineCol))
		})
	})

	tint := t.Surface.Alpha(0.62)
	switch {
	case active:
		tint = t.Accent.Alpha(0.24)
		b.Style(s.BorderWidth(1), s.BorderColor(t.Accent.Alpha(0.35)))
	case false:
		tint = t.SurfaceHover.Alpha(0.78)
		b.Style(s.BorderWidth(1), s.BorderColor(t.Border))
	}
	b.Material(navFrost{blur: homeNavBlur, tint: tint})
	b.Style(s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 18, Spread: 0, Color: s.RGBA(0, 0, 0, 0.16)}))

	b.OnClick(func() {
		a.home.navActive = index
		defer a.invalidate()
		if it.top {
			// 无限电台是首页第一块内容，点它看的是整页开头（问候和日期），
			// 不是把电台卡片顶到最上面。
			a.home.scroll.ScrollTo(0, 0)
		} else if it.anchor.Valid() {
			// 平滑 ScrollIntoView 绑在当帧的滚动容器节点上，而视图每帧
			// 重建，动画会在下一帧被丢掉（点了没反应）。改成直接给
			// 持久 ScrollState 一个目标偏移。
			if r := it.anchor.LayoutBounds(); r.H > 0 {
				target := a.home.scroll.Y() + r.Y - a.home.scrollRect.Y
				a.home.scroll.ScrollTo(0, target)
			}
		}
	})
}

// homeActiveSection 按当前滚动位置选出目录里应高亮的区块。
// 同一行的两个入口（无限电台 / 新歌速递）起点相同，保留用户刚点过的那个。
func (a *App) homeActiveSection(items []homeNavItem) int {
	st := &a.home
	active := st.navActive
	if active < 0 || active >= len(items) {
		active = 0
	}
	// 点击后的平滑滚动还没落位：保持用户刚点的项，否则滚动途中
	// 高亮会先退回第一项再一路追过去，看起来像点错了。
	if ui.Untrack(st.scroll.Scrolling) {
		return active
	}
	threshold := float32(topBarH + 128)
	best, bestY := -1, float32(-1e9)
	for i, it := range items {
		r := it.anchor.LayoutBounds()
		if r.W <= 0 && r.H <= 0 {
			continue
		}
		if r.Y <= threshold && r.Y > bestY {
			best, bestY = i, r.Y
		}
	}
	if best < 0 {
		return active
	}
	if cur := items[active].anchor.LayoutBounds(); cur.W > 0 || cur.H > 0 {
		if d := cur.Y - bestY; d > -1 && d < 1 {
			return active
		}
	}
	return best
}
