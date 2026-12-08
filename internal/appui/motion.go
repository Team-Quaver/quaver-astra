package appui

import (
	"strings"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 动效语言：逐条对齐主项目（桌面版 Quaver）ui/src/style.css 的口径。
//
//	.route > .entering > *   opacity 0→1 + translateY(8px)，.26s
//	                         cubic-bezier(.22,.61,.36,1)，块间延迟 .04s 递增
//	Router                   页面替换只淡入，不做左右侧滑（newAppRouter）
//	.np                      上滑开合，.34s cubic-bezier(.32,.72,.24,1)
//	.nav a / .row            transition: background .14s
//	.pb-fill                 进度填充跟着位置缓动
//
// MyGo 里能走第一等 API 的都走第一等的：ElementTransition 管开合与位移，
// Element.Animate 管「目标值变化」的缓动。剩下两件事得自己按帧时钟算：
//
//   - 错峰入场：Animate 不支持延迟，而且每个元素各自起算，做不出「依次到达」
//   - 按事件重置的淡入：Animate 的值「从第一个目标开始」，没有「从 0 淡入」
//
// 自己算的那部分统一约定：**start 为零值时进度取 1**。于是首帧、以及任何
// 没跑过动画的渲染环境（测试）拿到的都是终态，不会把内容藏在透明里。

// 主项目的两条缓动曲线（都是 cubic-bezier）。
var (
	// easePage 对应 route-in：起步快、收尾长，界面出现得利落。
	easePage = bezier(0.22, 0.61, 0.36, 1)
	// easePanel 对应正在播放页的开合：更强调尾巴，像面板「弹」到位。
	easePanel = bezier(0.32, 0.72, 0.24, 1)
)

// hoverFade 是悬停/选中底色的过渡（主项目 transition: background .14s）。
var hoverFade = ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut}})

// bezier 返回 CSS cubic-bezier(x1,y1,x2,y2) 对应的缓动函数。
//
// CSS 的 cubic-bezier 是「以 x（时间进度）为自变量」的曲线，不能拿参数 t
// 直接当进度用——必须先按 x 反解出参数 t，再取 y。x1/x2 落在 [0,1] 时曲线
// 单调，牛顿迭代几次就够；不收敛时退回二分，保证任何输入都有结果。
func bezier(x1, y1, x2, y2 float32) ui.Easing {
	ax, bx, cx := bezierCoeffs(x1, x2)
	ay, by, cy := bezierCoeffs(y1, y2)
	sampleX := func(t float32) float32 { return ((ax*t+bx)*t + cx) * t }
	sampleY := func(t float32) float32 { return ((ay*t+by)*t + cy) * t }
	slopeX := func(t float32) float32 { return (3*ax*t+2*bx)*t + cx }

	return func(x float32) float32 {
		switch {
		case x <= 0:
			return 0
		case x >= 1:
			return 1
		}
		t := x
		converged := false
		for i := 0; i < 8; i++ {
			f := sampleX(t) - x
			if f < 1e-5 && f > -1e-5 {
				converged = true
				break
			}
			d := slopeX(t)
			if d < 1e-4 && d > -1e-4 {
				break
			}
			t = clampF32(t - f/d)
		}
		if !converged {
			// 牛顿迭代遇到平段会停在中途：二分把 t 收紧到 ±1e-4。
			lo, hi := float32(0), float32(1)
			for i := 0; i < 20; i++ {
				m := (lo + hi) / 2
				if sampleX(m) < x {
					lo = m
				} else {
					hi = m
				}
			}
			t = (lo + hi) / 2
		}
		return sampleY(t)
	}
}

// bezierCoeffs 把控制点的 x（或 y）分量换成标准三次多项式系数。
func bezierCoeffs(p1, p2 float32) (a, b, c float32) {
	c = 3 * p1
	b = 3*(p2-p1) - c
	a = 1 - c - b
	return a, b, c
}

// progress 是一个按帧时钟送到目标值的 0..1 进度（展开/收起、淡入/淡出）。
//
// 视图每帧重建，元素级的 Enter/Exit 与 Transition 都播不出来（父节点每次都是
// 新的），Animated 又绑死在建它的那个窗口上（同一个 App 被两个 Tester 打开就
// 会 panic）；所以整页/浮层的开合统一用它自己算：每帧取一次进度，套进
// LiveOpacity/LivePose，再由 animationFrame 要下一帧。
//
// 方向中途反转时从当前进度接着走，不跳回起点。
type progress struct {
	cur, from, goal float32
	at              time.Time
}

// to 返回 now 时刻的进度与它是否还在动。at 为零值时直接落到目标（首帧与
// 没跑过动画的环境拿到的都是终态，不会把内容藏在透明里）。
func (p *progress) to(target float32, now time.Time, dur time.Duration, ease ui.Easing) (float32, bool) {
	if p.goal != target {
		p.from, p.goal, p.at = p.cur, target, now
	}
	if p.at.IsZero() {
		p.cur = target
		return target, false
	}
	el := now.Sub(p.at)
	switch {
	case el >= dur:
		p.cur = target
		return target, false
	case el <= 0:
		p.cur = p.from
		return p.cur, true
	}
	p.cur = p.from + (target-p.from)*ease(float32(el)/float32(dur))
	return p.cur, true
}

// motion 是一段按帧时钟推进的动画。
type motion struct {
	start time.Time
	delay time.Duration
	dur   time.Duration
	ease  ui.Easing
}

// at 返回缓动后的进度（0..1）与「是否还在动」。start 为零值时恒为 1
// （见文件头约定）。ease 为零值时按线性处理。
func (m motion) at(now time.Time) (float32, bool) {
	if m.start.IsZero() {
		return 1, false
	}
	ease := m.ease
	if ease == nil {
		ease = ui.EaseOut
	}
	el := now.Sub(m.start) - m.delay
	switch {
	case el <= 0:
		return 0, true
	case el >= m.dur:
		return 1, false
	}
	return ease(float32(el) / float32(m.dur)), true
}

// styleEnter 把元素摆成「从下方 dy 处淡入」的入场姿态。动画结束后不再碰
// 元素——不留残留的透明度与位移。
func (a *App) styleEnter(m motion, e ui.Element, dy float32) {
	c := ui.Current()
	k, moving := m.at(c.Now())
	if moving {
		a.animationFrame()
	}
	if k >= 1 {
		return
	}
	e.Style(ui.LiveOpacity(k))
	if dy != 0 {
		e.Style(style.Top(dy * (1 - k)))
	}
}

// styleFade 按进度把透明度从 from 送到 to（给不该位移的装饰层用）。
func (a *App) styleFade(m motion, e ui.Element, from, to float32) {
	c := ui.Current()
	k, moving := m.at(c.Now())
	if moving {
		a.animationFrame()
	}
	switch {
	case k >= 1:
		e.Style(ui.LiveOpacity(to))
	case k <= 0:
		e.Style(ui.LiveOpacity(from))
	default:
		e.Style(ui.LiveOpacity(from + (to-from)*k))
	}
}

// newAppRouter 建路由，并把页面替换统一成淡入：Router 默认的 Auto 会按
// 路径层级左右侧滑（进详情从右、返回从左、平级淡入），方向不一致；统一
// 成淡入后，唯一的位移来自 pageEnter 的「由下 8px 上滑」，首页去其他页、
// 返回以及其他页面之间跳转看起来就是同一个动作。
func newAppRouter(path string) *ui.Router {
	r := ui.NewRouter(path)
	r.Transition = ui.PageFade
	r.Animation = &ui.Animation{Duration: 260 * time.Millisecond, Ease: easePage}
	return r
}

// enterState 是路由页的错峰入场时钟。
type enterState struct {
	seen bool
	path string
	base time.Time // 零值 = 不播入场（首帧/启动）
}

// routeEnter 维护 {路径 → 入场时钟}：只有真正导航（路径变化）才起算，
// 启动首帧直接落终态，免得开机画面从空白淡进来。
func (a *App) routeEnter() *enterState {
	c := ui.Current()
	switch p := ui.Untrack(a.Router.Path); {
	case !a.enter.seen:
		a.enter.seen, a.enter.path = true, p
	case a.enter.path != p:
		a.enter.path, a.enter.base = p, c.Now()
	}
	return &a.enter
}

// enterBlock 让路由页里的第 i 个区块按主项目 route-in 的节奏入场。
// i 是区块在页面内的序号（0 起），块间 40ms 递增。
func (a *App) enterBlock(i int, e ui.Element) {
	st := a.routeEnter()
	a.styleEnter(motion{
		start: st.base,
		delay: time.Duration(i) * 40 * time.Millisecond,
		dur:   260 * time.Millisecond,
		ease:  easePage,
	}, e, 8)
}

// pageEnter 给路由页的最外层容器挂上统一的入场（route-in 的单块版）：
// 整页由下 8px 淡入。首页那种分块错峰的页面自己再按序号调 enterBlock。
func (a *App) pageEnter(e ui.Element) ui.Element {
	a.enterBlock(0, e)
	return e
}

// ===== 播放位置的视觉平滑 =====

// posSmoother 把低频采样（tick 200ms 一次）的播放位置外推成每帧连续的
// 估计值，供逐字高亮插值使用。
//
// 播放位置的唯一真相源仍然是引擎时钟——换曲、暂停、跳转都会立刻
// 重新锚定；外推只作用在「两次采样之间」，误差被下一次采样抹掉，既不累积
// 也不回写给进度条或 seek。
type posSmoother struct {
	key string
	pos float64
	at  time.Time
}

// smooth 返回 now 时刻的位置估计。key 变化（换曲）或暂停时重新锚定。
func (s *posSmoother) smooth(now time.Time, pos float64, playing bool, key string) float64 {
	if key != s.key || !playing {
		s.key, s.pos, s.at = key, pos, now
		return pos
	}
	if pos != s.pos {
		// 新采样到位：重锚（位置回跳也走这里，seek 不会被误当成正常推进）。
		s.pos, s.at = pos, now
		return pos
	}
	el := now.Sub(s.at).Seconds()
	switch {
	case el <= 0:
		return s.pos
	case el > 1:
		// 采样长时间没来（卡住/缓冲）就别再往前推。
		return s.pos + 1
	}
	return s.pos + el
}

// lyricPosAt 是 now 时刻逐字高亮用的连续播放位置。绘制回调里用 Painter.Now
// 调用它，逐字进度随重绘推进，不必每帧重建视图。
func (a *App) lyricPosAt(now time.Time) float64 {
	key := ""
	if cur, ok := a.PL.Current(); ok {
		key = cur.Mid
	}
	return a.pos.smooth(now, a.PL.Position(), a.PL.Playing(), key)
}

// lyricPos 是逐字高亮用的连续播放位置。
func (a *App) lyricPos() float64 {
	return a.lyricPosAt(ui.Current().Now())
}

// ===== 逐字（QRC 卡拉OK）配色 =====

// 正在播放页歌词动效两档的存储值（Style.LyricMotion）：KTV 扫色 /
// 淡显高亮。只有带词级时间轴的歌词看得出差别，行级歌词两档长得一样。
const (
	lyricMotionKTV  = "ktv"
	lyricMotionFade = "fade"
)

// lyricKaraoke 报告动效档是否为 KTV 扫色；未知的存储值按默认档 KTV 处理。
func (a *App) lyricKaraoke() bool {
	return a.Conf.String("Style.LyricMotion", lyricMotionKTV) != lyricMotionFade
}

// 逐字配色：未唱的偏暗白，正在唱的词在两个色之间插值，唱完为纯白。
//
// 刻意不用封面强调色：亮暖封面下强调色掺白后与背景落进同一亮度区间，对比度
// 会掉到危险区（主项目同样踩过，最后也定成白色）。整行白字叠在左缘加深的
// 遮罩上，最坏情况也够读。
var (
	karaDim = style.RGBA(255, 255, 255, 0.4)
	karaLit = style.Hex("#ffffff")
)

func karaokeColor(fill float32) style.Color {
	switch {
	case fill >= 1:
		return karaLit
	case fill <= 0:
		return karaDim
	}
	return karaDim.Mix(karaLit, fill)
}

// karaokeRubyLine lays out a whole lyric line once, colors its words from
// the word timeline, and draws QRC ruby above the word rectangles of that
// same layout. It is the shared implementation for both now-playing
// layouts: keeping the base line as one paragraph preserves Latin spaces,
// kerning and wrap points, while shaping first gives the ruby exact word
// positions instead of a second, differently wrapped row of word boxes.
//
// 高亮按 Style.LyricMotion 分两档：KTV 扫色——基底按「已唱亮 / 未唱暗」
// 二值上色，正在唱的词内再把亮色版本按进度裁剪叠上去，边界随时间从左到右
// 推进；淡显高亮——整词在暗亮两色间随进度渐变。
//
// The position is read when the line is painted, not when it is made: the
// drawing asks for the next frame with p.RepaintNext while the current line
// plays. The old view-level animation frame rebuilt the whole view 60 times
// a second, which is what cost the hovers, tooltips and presses elsewhere.
func (a *App) karaokeRubyLine(ql player.QrcLine, current bool, size float32, width float32, align style.Alignment, colorAt func(float32) style.Color, shadow bool) {
	// Shape with text alone: colors do not change the metrics, so the layout
	// and the ruby positions are fixed as the row is made. The colored spans
	// are made in Draw from the live position.
	baseSpans, starts := a.qrcWordSpans(ql.Words, nil, size, func(float32) style.Color { return karaLit })
	if len(baseSpans) == 0 {
		return
	}
	font := ui.Font{Family: a.lyricFontFamily(), Size: fz(size), Weight: 800}
	// Shape at the start edge: Painter.RichText has no alignment, so the base
	// text is always painted from boxX, and the alignment offset is applied
	// there once for both the base and the ruby. Shaping with the real align
	// would fold the offset into CaretAt and shift ruby a second time on
	// Center/End lines.
	fontStyle := style.Of(style.Font(font.Family), style.FontSize(font.Size), style.FontWeight(font.Weight))
	layout := ui.ShapeRichTextWith(baseSpans, fontStyle, ui.TextShape{Width: width, Align: style.Start})
	h := layout.Height

	ktv := a.lyricKaraoke()
	wordStarts := make([]int, len(ql.Words)+1)
	for i, w := range ql.Words {
		wordStarts[i+1] = wordStarts[i] + len([]rune(w.Text))
	}

	rubySize := fz(size * 0.45)
	rubyH := float32(0)
	if ql.HasRuby() {
		// A ruby line is as tall as the small kana above it, not as tall as
		// the base glyphs. Using the base font's ascent+descent here left a
		// band of dead space between the kana and the lyric.
		m := ui.Font{Family: a.lyricFontFamily(), Size: rubySize, Weight: 800}.Metrics()
		rubyH = m.Ascent + m.Descent
	}

	label := ql.Text
	for _, w := range ql.Words {
		if ruby := rubyText(w.Ruby); ruby != "" {
			label += " " + ruby
		}
	}
	lineH := h
	rowH := lineH
	if ql.HasRuby() {
		rowH = lineH + rubyH
	}
	box := ui.Box().Style(style.Width(style.Fill), style.Height(rowH)).Role(ui.RoleText).Label(label)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		pos := a.lyricPosAt(p.Now())
		fills := ql.WordFills(pos, nil)
		spans, _ := a.qrcWordSpans(ql.Words, fills, size, func(fill float32) style.Color {
			if ktv && current && fill < 1 {
				return colorAt(0)
			}
			return colorAt(fill)
		})
		var lit []ui.Span
		if ktv && current {
			lit, _ = a.qrcWordSpans(ql.Words, nil, size, func(float32) style.Color { return colorAt(1) })
		}
		var sweep []karaokeSweepWord
		if ktv && current {
			sweep = make([]karaokeSweepWord, 0, len(fills))
			for i, fill := range fills {
				if fill <= 0 || fill >= 1 || i+1 >= len(wordStarts) {
					continue
				}
				scx, scy, sch := layout.CaretAt(ui.TextCaretPosition{Index: wordStarts[i]})
				ecx, _, _ := layout.CaretAt(ui.TextCaretPosition{Index: wordStarts[i+1]})
				if ecx <= scx {
					// 词被折行拆开（长西文词）时行内扫不动，唱完整词由基底翻亮。
					continue
				}
				sweep = append(sweep, karaokeSweepWord{
					x0: scx, x1: ecx, sx: scx + (ecx-scx)*fill, y: scy, h: sch,
				})
			}
		}

		baseY := r.Y + rubyH
		if shadow {
			shadowSpans := make([]ui.Span, 0, len(spans))
			for _, sp := range spans {
				sp.Style = style.Of(sp.Style, style.TextColor(style.RGBA(0, 0, 0, 0.34)))
				shadowSpans = append(shadowSpans, sp)
			}
			p.RichText(r.X, baseY+8, width, shadowSpans...)
		}
		boxX := r.X
		lw := layout.Width
		switch align {
		case style.Center:
			boxX += (r.W - lw) / 2
		case style.End:
			boxX += r.W - lw
		}
		p.RichText(boxX, baseY, width, spans...)
		if ktv && current {
			karaokeSweep(p, boxX, baseY, width, sweep, size, lit)
		}

		rubyIndex := 0
		for _, w := range ql.Words {
			ruby := rubyText(w.Ruby)
			if w.HasSpace() {
				continue
			}
			if ruby == "" {
				rubyIndex++
				continue
			}
			if rubyIndex >= len(starts) {
				continue
			}
			start := textRuneOffset(spans, starts[rubyIndex])
			end := start + len([]rune(w.Text))
			rubyIndex++
			startX, startY, startH := layout.CaretAt(ui.TextCaretPosition{Index: start})
			endX, endY, _ := layout.CaretAt(ui.TextCaretPosition{Index: end})
			x := startX
			if endY == startY && endX > startX {
				x = (startX + endX) / 2
			}
			rubySpan := ui.Span{
				Text: ruby,
				Style: style.Of(style.Font(a.lyricFontFamily()),
					style.FontSize(rubySize),
					style.TextColor(style.RGBA(255, 255, 255, 0.52))),
			}
			rw := p.ShapeText(rubySpan.Text, rubySpan.Style, 0).Width
			if !current {
				p.RichText(boxX+x-rw/2, r.Y+startY, 0, rubySpan)
				continue
			}
			rx, ry := boxX+x-rw/2, r.Y+startY
			if !ktv {
				// 淡显高亮：注音整段按自己的时间轴在暗亮两色间渐变。
				rubySpan.Style = style.Of(rubySpan.Style, style.TextColor(karaokeColor(rubyFill(w.Ruby, pos)).Alpha(0.78)))
				p.RichText(rx, ry, 0, rubySpan)
				continue
			}
			// 注音跟着扫色：底色停在暗态，亮色按注音自己的时间轴从左到右
			// 裁上去。注音太小，不再叠羽化带。
			rubySpan.Style = style.Of(rubySpan.Style, style.TextColor(karaokeColor(0).Alpha(0.78)))
			p.RichText(rx, ry, 0, rubySpan)
			if rf := rubyFill(w.Ruby, pos); rf > 0 {
				litRuby := rubySpan
				litRuby.Style = style.Of(litRuby.Style, style.TextColor(karaokeColor(1).Alpha(0.78)))
				p.Clip(ui.Rect{X: rx, Y: ry, W: rw * min(rf, 1), H: startH}, 0, func() {
					p.RichText(rx, ry, 0, litRuby)
				})
			}
		}
		if current && a.PL.Playing() && pos < ql.End() {
			p.RepaintNext()
		}
	})
}

func textRuneOffset(spans []ui.Span, spanIndex int) int {
	n := 0
	for i := 0; i < spanIndex && i < len(spans); i++ {
		n += len([]rune(spans[i].Text))
	}
	return n
}

// karaFeatherAlpha 是扫色边界前羽化亮带的透明度：两条从边界向外递减的
// 亮带把「亮/暗」硬边抹成一小段渐变，读感接近 AMLL 的发光前沿。
var karaFeatherAlpha = [2]float32{0.66, 0.33}

// karaFeatherW 是单条羽化带的宽度，按字号比例。
const karaFeatherW = 0.16

// karaokeSweepWord 是当前句里一个正在唱的词：词首/词尾与已唱边界都在建视图
// 时算好（相对整句排版），绘制时只加行首偏移。不能把 layout/fills 留到
// 绘制回调里再算——它们所依赖的复用缓冲已经被后面的行覆盖。
type karaokeSweepWord struct {
	x0, x1 float32 // 词首/词尾的 x
	sx     float32 // 已唱到的边界 x
	y, h   float32
}

// karaokeSweep 在整句排版上推进卡拉OK扫色：对每个正在唱的词，把亮色整句
// 裁剪到「从词首唱到的位置」再画一遍，词内于是同时存在亮暗两段，边界随时
// 间从左到右走。
func karaokeSweep(p *ui.Painter, boxX, baseY, width float32, sweep []karaokeSweepWord, size float32, litSpans []ui.Span) {
	var band []ui.Span
	for _, w := range sweep {
		x0, x1 := boxX+w.x0, boxX+w.x1
		y, h := baseY+w.y, w.h
		sx := boxX + w.sx
		p.Clip(ui.Rect{X: x0, Y: y, W: sx - x0, H: h}, 0, func() {
			p.RichText(boxX, baseY, width, litSpans...)
		})
		// 边界前的羽化亮带：越靠边界越亮，往未唱区淡出；唱到词尾时带宽
		// 压缩到零，羽化收进词内，不会突然掉到下一个词上。
		fw := size * karaFeatherW
		for k, alpha := range karaFeatherAlpha {
			bx := sx + fw*float32(k)
			bw := min(fw, x1-bx)
			if bw <= 0 {
				continue
			}
			band = band[:0]
			for _, sp := range litSpans {
				sp.Style = style.Of(sp.Style, style.TextColor(style.RGBA(255, 255, 255, alpha)))
				band = append(band, sp)
			}
			p.Clip(ui.Rect{X: bx, Y: y, W: bw, H: h}, 0, func() {
				p.RichText(boxX, baseY, width, band...)
			})
		}
	}
}

// qrcWordSpans turns QRC words into one paragraph's spans. Space-only words
// stay in the span list: they carry the advance that separates Latin words.
// starts records the first span of each word so ruby can locate its base
// word in the shared layout.
func (a *App) qrcWordSpans(words []player.QrcWord, fills []float32, size float32, colorAt func(float32) style.Color) ([]ui.Span, []int) {
	spans := make([]ui.Span, 0, len(words))
	starts := make([]int, 0, len(words))
	for i, w := range words {
		if w.Text == "" {
			continue
		}
		fill := float32(0)
		if i < len(fills) {
			fill = fills[i]
		}
		idx := len(spans)
		spans = append(spans, ui.Span{
			Text: w.Text,
			Style: style.Of(style.Font(a.lyricFontFamily()),
				style.FontSize(fz(size)),
				style.FontWeight(800),
				style.TextColor(colorAt(fill))),
		})
		if !w.HasSpace() {
			starts = append(starts, idx)
		}
	}
	return spans, starts
}

// qrcRubyLine 画带振假名（QRC [kana:]）的逐字歌词行。
//
// MyGo 的 RichText 没有 ruby/词上方注音，所以这里把每个 QRC 词拆成一个
// 纵向小单元：上假名、下原文。整行用 Wrap 排，换行行为与普通文本一致；
// 当前句仍按每个词的时间轴着色，注音也按自己的时间轴淡入。
func (a *App) qrcRubyLine(ql player.QrcLine, current bool, size float32) {
	pos := a.lyricPos()
	if current && a.PL.Playing() && pos < ql.End() {
		a.animationFrame()
	}
	fills := ql.WordFills(pos, a.karaBuf[:0])
	a.karaBuf = fills

	row := ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.End), style.GapX(0), style.GapY(1))
	row.Label(ql.Text)
	row.Children(func() {
		for i, w := range ql.Words {
			if w.Text == "" {
				continue
			}
			fill := float32(0)
			if i < len(fills) {
				fill = fills[i]
			}
			base := style.Hex("#ffffff")
			weight := 500
			if current {
				base = karaokeColor(fill)
				weight = 800
			}
			word := ui.Column().Style(style.NoShrink(true), style.Align(style.Center), style.Gap(0))
			word.Children(func() {
				if ruby := rubyText(w.Ruby); ruby != "" {
					col := style.RGBA(255, 255, 255, 0.52)
					if current {
						col = karaokeColor(rubyFill(w.Ruby, pos)).Alpha(0.78)
					}
					ui.Text(ruby).Style(style.Font(a.lyricFontFamily()), style.FontSize(fz(size*0.45)), style.TextColor(col), style.SingleLine(true))
				} else {
					// 没有注音的词也占住假名那一行，避免同一句里基线忽上忽下。
					ui.Box().Style(style.Height(size * 0.5))
				}
				ui.Text(w.Text).Style(style.Font(a.lyricFontFamily()), style.FontSize(fz(size)), style.FontWeight(style.Weight(
					weight)), style.TextColor(base))
			})
		}
	})
}

func rubyText(spans []player.RubySpan) string {
	if len(spans) == 0 {
		return ""
	}
	var b strings.Builder
	for _, span := range spans {
		b.WriteString(span.Text)
	}
	return b.String()
}

func rubyFill(spans []player.RubySpan, pos float64) float32 {
	if len(spans) == 0 {
		return 0
	}
	var total float32
	for _, span := range spans {
		total += span.Fill(pos)
	}
	return total / float32(len(spans))
}
