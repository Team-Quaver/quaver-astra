package appui

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// stickyBarHeight 是吸顶条完全展开时的高度（小封面 36 + 上下留白）。
const stickyBarHeight = 56

// stickyProgress 根据外层滚动位置给出吸顶条的展开进度：大头部底边滚到
// 离视口顶 stickyBarHeight 时开始出现，底边滚出视口时完全展开。读 sc.Y()
// 是响应式的——绑定只重算这一个样式，不重建整页，也不逐帧 invalidate。
func stickyProgress(sc *ui.ScrollState, headBottom *float32) float32 {
	if sc == nil || headBottom == nil {
		return 0
	}
	// 先读 sc.Y()：首帧头部还没量到时 hb 为 0，如果这时提前返回，样式
	// 绑定就订阅不到滚动信号，之后滚动也不会重算。
	y := sc.Y()
	hb := *headBottom
	if hb <= 0 {
		return 0
	}
	p := (y - (hb - stickyBarHeight)) / stickyBarHeight
	if p <= 0 {
		return 0
	}
	if p >= 1 {
		return 1
	}
	return p
}

// stickyHeaderBar 是页头滚出后吸顶展示的「小封面 + 名称」条。它放在大头部
// 之后、列表之前，height 与 opacity 都由滚动位置响应式驱动：头部还在时
// 高度为 0 不占位；头部滚出时无缝展开并粘在视口顶部，列表首行始终在条
// 下方，不会被盖住。
func (a *App) stickyHeaderBar(sc *ui.ScrollState, headBottom *float32, cover func() ui.Element, name string) ui.Element {
	c := ui.Current()
	t := ui.Untrack(func() *ui.Theme { return c.Theme() })
	bar := ui.Row().Style(
		style.Width(style.Fill),
		style.Position(style.Sticky),
		style.Top(0),
		style.ZIndex(5),
		style.Overflow(style.Clip),
		style.Background(t.Background),
		// 长度属性把 0 当作「未设置」（退回内容高度 56），所以收起时给一个
		// 极小的正高度，同时 opacity 归零——视觉与占位都是 0。
		style.Height(func() float32 {
			p := stickyProgress(sc, headBottom)
			if p <= 0 {
				return 0.01
			}
			return p * stickyBarHeight
		}),
		style.Opacity(func() float32 { return stickyProgress(sc, headBottom) }),
	).Label("吸顶标题栏")
	// 收起时不挂内容：既不会被读屏/测试当成可见文字，也不会在高度只有
	// 0.01 时仍去占命中区。Show 只订阅滚动信号，不重建整页。
	ui.Show(func() bool { return stickyProgress(sc, headBottom) > 0 }, func() {
		inner := ui.Row().Style(style.Width(style.Fill), style.Height(stickyBarHeight), style.Align(style.Center), style.Gap(12))
		inner.Children(func() {
			cover()
			ui.Text(name).Style(style.FontSize(fz(15)), style.FontWeight(800), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1))
		})
	})
	return bar
}

// stickySmallCover 是吸顶条左侧的小封面：有图时铺图，没图时退回图标。
func (a *App) stickySmallCover(icon, url string, round bool) ui.Element {
	c := ui.Current()
	t := ui.Untrack(func() *ui.Theme { return c.Theme() })
	size := float32(36)
	radius := float32(6)
	if round {
		radius = 18
	}
	box := ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(radius), style.Overflow(style.Clip), style.Background(t.SurfaceHover), style.Align(style.Center), style.Justify(style.Center))
	box.Children(func() {
		ui.Icon(Icons[icon]).Style(style.FontSize(fz(18)), style.TextColor(t.TextMuted), style.AlignSelf(style.Center))
		if url != "" {
			a.coverImage(url)
		}
	})
	return box
}

// measureStickyHead 在布局后量一次大头部底边在滚动内容里的位置，交给
// stickyProgress 判断何时吸顶。滚动容器/头部尺寸变化会重新触发；读取
// sc.Y 用 Untrack，避免每次滚动都重跑这个测量。
func (a *App) measureStickyHead(head, sv ui.Element, sc *ui.ScrollState, dst *float32) {
	ui.Effect(func() {
		if !head.Valid() || !sv.Valid() {
			return
		}
		head.Size().Get()
		sv.Size().Get()
		ui.Current().Size().Get()
		b := head.Bounds()
		sb := sv.Bounds()
		if b.H <= 0 || sb.H <= 0 {
			return
		}
		y := ui.Untrack(func() float32 {
			if sc == nil {
				return 0
			}
			return sc.Y()
		})
		*dst = b.Y + b.H - sb.Y + y
	})
}
