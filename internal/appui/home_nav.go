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
	homeGripWidth = 34
	homeGripH     = 120
	homeNavBlur   = 10

	// 展开时目录从右缘外滑入的距离：指针「靠近」时能看出它是被叫出来的，
	// 而不是本来就挂在那里。
	homeNavSlideFrom = 18.0
	// 点把手给的停留时间：够指针移进目录。
	homeNavClickHold = 2 * time.Second
	// 跳转的平滑滚动时长：滚动容器的节点每帧重建，引擎绑在节点上的滚动动画
	// 下一帧就丢，所以自己按帧时钟往 ScrollState 写偏移（见 homeScrollStep）。
	homeScrollDur = 480 * time.Millisecond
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

// homeQuickNav 构建右侧快捷跳转。
//
// 展开/收起由指针事件与一个到期定时器维护，而不是靠「每 420ms 重建一次视图
// 来续期」：
//
//   - 视图每帧重建，悬停节点随之换掉，OnHover(false) 收不到（旧节点已死）；
//     重建时把悬停标记清掉，帧尾的 rehover 会在指针仍在上面时重新 enter。
//   - 重建会带走按下的节点，release 落空、点击被吞（真实窗口里表现为
//     「点了没反应」）。所以把手与每一项都 keepPress：按下期间 invalidate
//     压后到松开。
//   - 展开/收起的淡入与位移是绘制期的（navStep 推进进度写进 navKSig，
//     只有 LiveOpacity/LivePose 的小绑定读它）：动画期间只重绘，不重建首页。
func (a *App) homeQuickNav(items []homeNavItem, active int) {
	c := ui.Current()
	st := &a.home
	t := ui.Untrack(func() *ui.Theme { return c.Theme() })
	// 读展开态：状态变化时 setHomeNav 会 invalidate 重建。退场期间（进度还没
	// 落回 0）目录仍然要建出来，否则淡出没东西可画。
	shown := st.navShown
	build := shown || a.navK > 0

	// 重建换掉了悬停节点：标记先清掉，帧尾 rehover 会重新报 enter。
	st.gripHover, st.layerHover = false, false

	// 把手先建，展开后的目录在它上面：两者右侧有几像素重叠，
	// 不能让一层隐形按钮挡住目录最右端的点击。
	grip := ui.ButtonBase().Style(s.Position(s.Absolute), s.Top(s.Percent(50)), s.Right(0), s.Radius(homeGripWidth/2), s.Align(s.Center), s.Justify(s.Center)).Style(s.TranslatePercent(0, -50)).Style(s.Width(homeGripWidth), s.Height(homeGripH)).
		FocusRing(false).Label("快捷跳转")
	grip.Style(s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.55))))
	grip.Children(func() {
		ui.Box().Style(s.Width(3), s.Height(30), s.Radius(2), s.Background(s.Palette.Accent.Alpha(0.6)))
	})
	// 把手贴着右缘、比可见的竖线宽：指针靠近右缘就能碰到它。
	grip.OnHover(func(in bool) { a.homeNavHover(&st.gripHover, in) })
	// 点把手也要能把目录叫出来：只改普通字段而不 invalidate，视图不会重建，
	// 看起来就是「侧边按钮没反应」。
	grip.OnClick(func() { a.homeNavKeep(homeNavClickHold) })
	a.keepPress(grip)

	if build {
		layer := ui.Column().Style(s.Position(s.Absolute), s.Top(s.Percent(50)), s.Right(homeNavEdge), s.Width(homeNavWidth), s.Gap(7), s.Align(s.End), s.ZIndex(10)).Style(s.TranslatePercent(0, -50)).
			IgnoreInput(!shown)
		layer.Children(func() {
			for i, it := range items {
				a.homeNavButton(t, it, i, i == active)
			}
		})
		layer.OnHover(func(in bool) { a.homeNavHover(&st.layerHover, in) })
		// 绘制期动效：目录淡入并从右缘滑到位。
		layer.Style(ui.LiveOpacity(func() float32 { return a.navLiveK() }),
			ui.LivePose(func() s.Transform { return s.Transform{X: (1 - a.navLiveK()) * homeNavSlideFrom} })).
			AccessHidden(!shown)
	}
	// 收起状态留一根很淡的竖线作为入口；展开后跟着目录一起淡出。
	grip.Style(ui.LiveOpacity(func() float32 { return 1 - a.navLiveK() }))
}

// navLiveK 是目录的绘制期展开进度（0 收起 → 1 展开）。
func (a *App) navLiveK() float32 {
	if a.navKSig == nil {
		if a.home.navShown {
			return 1
		}
		return 0
	}
	return a.navKSig.Get()
}

// boolToF32 把展开态换成进度目标。
func boolToF32(v bool) float32 {
	if v {
		return 1
	}
	return 0
}

// navStepArm 起一条目录开合的逐帧推进链（同时只跑一条）。
func (a *App) navStepArm() {
	if a.navStepping {
		return
	}
	a.navStepping = true
	ui.Current().After(16*time.Millisecond, a.navStep)
}

// navStep 推进一帧目录开合：写 navKSig（只重绘），播完再按需重建一次，把
// 收起后的目录从树上摘掉。
func (a *App) navStep() {
	c := ui.Current()
	k, moving := a.navProg.to(boolToF32(a.home.navShown), c.Now(), homeNavFade, easePanel)
	a.navK = k
	if a.navKSig != nil {
		a.navKSig.Set(k)
	}
	if moving {
		c.After(16*time.Millisecond, a.navStep)
		return
	}
	a.navStepping = false
	if !a.home.navShown && k == 0 {
		a.invalidate()
	}
}

// homeNavHover 记下指针在不在把手/目录上。展开与到期检查都从这里出发。
func (a *App) homeNavHover(flag *bool, in bool) {
	*flag = in
	if in {
		a.homeNavKeep(homeNavDelay)
		return
	}
	// 离开：按 navHideAt 到期收起（见 homeNavExpire）。
	a.homeNavArm()
}

// homeNavKeep 把目录展开，并保证它至少再停 d 这么久。
func (a *App) homeNavKeep(d time.Duration) {
	st := &a.home
	now := ui.Current().Now()
	if end := now.Add(d); st.navHideAt.Before(end) {
		st.navHideAt = end
	}
	a.setHomeNav(true)
	a.homeNavArm()
}

// setHomeNav 切换展开态：普通字段给视图与测试，invalidate 让视图重建
// （目录的输入态/内容跟着变），淡入淡出本身走绘制期（navStep）。
func (a *App) setHomeNav(shown bool) {
	st := &a.home
	if st.navShown == shown {
		return
	}
	st.navShown = shown
	a.invalidate()
	a.navStepArm()
}

// homeNavArm 排一次到期检查（只排一个，避免每个指针事件都排）。
func (a *App) homeNavArm() {
	st := &a.home
	if a.navTimer {
		return
	}
	a.navTimer = true
	d := st.navHideAt.Sub(ui.Current().Now())
	if d < 30*time.Millisecond {
		d = 30 * time.Millisecond
	}
	ui.Current().After(d, a.homeNavExpire)
}

// homeNavExpire 到期检查：指针还在把手/目录上就再等一轮，否则收起。
// 定时器不依赖重建，所以真实窗口里（只在信号变化时出帧）也能收回。
func (a *App) homeNavExpire() {
	st := &a.home
	a.navTimer = false
	if !st.navShown {
		return
	}
	now := ui.Current().Now()
	if st.gripHover || st.layerHover {
		if end := now.Add(homeNavDelay); st.navHideAt.Before(end) {
			st.navHideAt = end
		}
		a.homeNavArm()
		return
	}
	if now.Before(st.navHideAt) {
		a.homeNavArm()
		return
	}
	a.setHomeNav(false)
}

// homeScrollTo 平滑滚到 target：记下起点与目标，逐帧往 ScrollState 写偏移。
func (a *App) homeScrollTo(target float32) {
	st := &a.home
	if st.scroll == nil {
		return
	}
	st.scrollFrom = st.scroll.Y()
	st.scrollTo = target
	st.scrollAt = ui.Current().Now()
	st.scrolling = true
	if a.scrollStepping {
		return
	}
	a.scrollStepping = true
	ui.Current().After(16*time.Millisecond, a.homeScrollStep)
}

// homeScrollStep 推进一帧平滑滚动。ScrollTo 不带 Animation 时引擎立刻把
// 容器滚到位，所以每帧写一个插值偏移就是平滑滚动；滚动容器的节点每帧重建，
// 引擎自己的滚动动画（绑在节点上）撑不过一帧。
func (a *App) homeScrollStep() {
	st := &a.home
	c := ui.Current()
	el := c.Now().Sub(st.scrollAt)
	if el >= homeScrollDur {
		st.scroll.ScrollTo(0, st.scrollTo)
		st.scrolling = false
		a.scrollStepping = false
		// 落定后高亮跟到实际所在的区块。
		a.invalidate()
		return
	}
	k := easePanel(float32(el) / float32(homeScrollDur))
	st.scroll.ScrollTo(0, st.scrollFrom+(st.scrollTo-st.scrollFrom)*k)
	c.After(16*time.Millisecond, a.homeScrollStep)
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
			a.homeScrollTo(0)
			return
		}
		// 平滑 ScrollIntoView 绑在当帧的滚动容器节点上，而视图每帧重建，
		// 动画会在下一帧被丢掉；ScrollTo 不带 Animation 又是瞬间跳过去。
		// 改成自己按帧时钟往持久 ScrollState 写偏移（homeScrollStep）。
		if r := it.anchor.LayoutBounds(); r.H > 0 {
			a.homeScrollTo(a.home.scroll.Y() + r.Y - a.home.scrollRect.Y)
		}
	})
	// 按下期间不让视图重建：重建会带走按下的节点，release 落空、点击被吞。
	a.keepPress(b)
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
	if st.scrolling || ui.Untrack(st.scroll.Scrolling) {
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
