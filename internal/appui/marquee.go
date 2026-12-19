package appui

import (
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 单行内滚动：走带控制条与正在播放页的歌名 / 歌手 / 专辑。
//
// 这两处原先超长就截断成「…」，歌名、歌手与专辑的后半截看不到，得点开页面
// 或右键菜单才认得出是谁。改成：放得下就原样静止，放不下就在这一行里来回
// 滚动（行首停一下 → 滑到行尾 → 停一下 → 滑回行首）。
//
// 滚动必须是绘制期的（AGENTS.md 3.1 / 3.3）：
//   - 偏移按 Painter.Now 现算，用 Painter.RepaintNext 要下一帧，视图不重建。
//     整页重建会把悬停、提示与正在按下的节点一起换掉，播放条上尤其致命。
//   - 裁剪用 Painter.Clip 自己做，不依赖父容器是否设了 Overflow(Clip)：
//     文字是往左移出盒子的，只有自己裁才保证不画到邻居身上。
//   - 桌面要求「减少动态效果」时（Painter.ReduceMotion）不滚，停在行首。

const (
	// marqueeSpeed 是滚动速度（DIP/秒）。再快读不完一行，再慢等不到行尾。
	marqueeSpeed = 46.0
	// marqueeHold 是停在行首/行尾的时长：两端各留一口气，读得完一端。
	marqueeHold = 1600 * time.Millisecond
	// marqueeSlack 是判定「放得下」的容差（DIP）：亚像素误差不该让短文字也滚。
	marqueeSlack = 0.5
)

// marqueeRun 记一条滚动文字的起算时刻，以及它起算时的内容与溢出量。
type marqueeRun struct {
	text string
	dist float32
	at   time.Time
}

// marqueeState 按 key 记住每条滚动文字的起算时刻。视图每帧重建，元素自己
// 存不住状态，而「新出现的一行要先停在行首」必须跨重建保持，否则每来一次
// 重建（封面到位、歌词换行、播放心跳）文字就跳回行首。绘制回调在窗口线程
// 上跑，但测试与真实窗口可能交错，用锁兜住。
type marqueeState struct {
	mu   sync.Mutex
	runs map[string]marqueeRun
}

// start 返回 key 这条文字的起算时刻。内容或溢出量变了（换歌、窗口缩放、
// 从放得下变成放不下）就重新从行首起算；否则沿用旧的，滚动不会因为一次
// 重建而跳回行首。
func (m *marqueeState) start(key, text string, dist float32, now time.Time) time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.runs == nil {
		m.runs = map[string]marqueeRun{}
	}
	if r, ok := m.runs[key]; ok && r.text == text && r.dist-dist < 1 && dist-r.dist < 1 {
		return r.at
	}
	m.runs[key] = marqueeRun{text: text, dist: dist, at: now}
	return now
}

// rest 清掉 key 的起算时刻：文字放得下时不该留着上一首歌的时钟，等它再次
// 溢出时才从行首开始。
func (m *marqueeState) rest(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.runs, key)
}

// run 返回 key 当前记着的滚动（测试与诊断用）。
func (m *marqueeState) run(key string) (marqueeRun, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.runs[key]
	return r, ok
}

// marqueeOffsetAt 返回 now 时刻文字该左移多少 DIP：行首停 hold → 滑到行尾
// → 行尾停 hold → 滑回行首，循环。dist 是溢出量（文字宽 − 盒子宽），start
// 为零值或 dist 不为正时不动。
func marqueeOffsetAt(now, start time.Time, dist float32) float32 {
	if dist <= 0 || start.IsZero() {
		return 0
	}
	travel := time.Duration(float64(dist) / marqueeSpeed * float64(time.Second))
	if travel < time.Millisecond {
		travel = time.Millisecond
	}
	cycle := 2*marqueeHold + 2*travel
	el := now.Sub(start)
	if el < 0 {
		el = 0
	}
	el %= cycle
	switch {
	case el < marqueeHold:
		return 0
	case el < marqueeHold+travel:
		return dist * ui.EaseInOut(float32(el-marqueeHold)/float32(travel))
	case el < 2*marqueeHold+travel:
		return dist
	default:
		return dist * (1 - ui.EaseInOut(float32(el-2*marqueeHold-travel)/float32(travel)))
	}
}

// marqueeText 把换行/制表压成空格：滚动只有一行，歌名里混进来的换行会
// 让排版变成两行。
func marqueeText(s string) string {
	if !strings.ContainsAny(s, "\n\r\t") {
		return s
	}
	return strings.NewReplacer("\n", " ", "\r", " ", "\t", " ").Replace(s)
}

// marqueeLine 建一条单行文字：放得下就静止显示，放不下就在这一行内来回
// 滚动。attrs 只给文字样式（字号/字重/字距），字体族取主题的，颜色由 color
// 给——与原先 ui.Text 的写法保持一致。
//
// key 是这条文字在 App 里的身份：换曲滑动时新旧两层同时在树上，必须各用
// 各的 key，否则两层会互相把对方的起算时刻改掉，滚动每帧跳回行首。
func (a *App) marqueeLine(key, text string, th *ui.Theme, attrs style.Attr, color style.Color) ui.Element {
	clean := marqueeText(text)
	// 行高在建视图时量死：盒子没有子节点，高度必须自己给，否则布局塌成 0。
	height := ui.ShapeText(clean, style.Of(style.Font(th.Font), attrs), 0).Height
	box := ui.Box().Style(style.Width(style.Fill), style.Height(height), style.Overflow(style.Clip)).
		Role(ui.RoleText).Label(clean)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 {
			return
		}
		// 绘制期重新整形（走文本系统的缓存，命中即返回）：不把建视图时的
		// 排版留到绘制期用，字体代际变了也不会画错。
		l := ui.ShapeText(clean, style.Of(style.Font(p.Theme().Font), attrs), 0)
		if l == nil || l.Width <= 0 {
			return
		}
		dist := l.Width - r.W
		if dist <= marqueeSlack {
			// 放得下：停在行首，也不占帧链（不 RepaintNext）。
			a.marquee.rest(key)
			p.Text(l, r.X, r.Y, color)
			return
		}
		off := float32(0)
		if !p.ReduceMotion() {
			now := p.Now()
			off = marqueeOffsetAt(now, a.marquee.start(key, clean, dist, now), dist)
			// 滚动自己续帧：只要还在溢出，下一帧就再画这一条，视图不重建。
			p.RepaintNext()
		}
		p.Clip(r, 0, func() { p.Text(l, r.X-off, r.Y, color) })
	})
	return box
}
