package appui

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// 图标：主体路径移植自主项目 ui/src/lib/icons.ts / QML 版 Icons.js
// （24 网格线性风格，stroke-width 1.8）。COL 占位符替换为 currentColor，
// 使图标随文本色变化。
var iconBodies = map[string]string{
	"play":  `<path d="M8 5.5v13l10-6.5z" fill="COL" stroke="none"/>`,
	"pause": `<rect x="7" y="5" width="3.4" height="14" rx="1" fill="COL" stroke="none"/><rect x="13.6" y="5" width="3.4" height="14" rx="1" fill="COL" stroke="none"/>`,
	"prev":  `<path d="M7 5v14M20 5.5v13L10 12z" fill="COL" stroke="COL" stroke-width="1.6"/>`,
	"next":  `<path d="M17 5v14M4 5.5v13L14 12z" fill="COL" stroke="COL" stroke-width="1.6"/>`,
	"home":  `<path d="M4 11.2 12 4.5l8 6.7"/><path d="M6 10v9.5h12V10"/>`,
	// 无限电台：与其余导航图标同一条 1.8 描边，不用字体里的 ∞ 字形
	//（字体字形随平台/字重变化，还会带彩色次像素边缘）。
	"guess": `<path d="M12 12c-2.2-2.9-4.3-5-5.5-5a5 5 0 1 0 0 10c2.2 0 4.3-2.1 5.5-5c1.2 2.9 3.3 5 5.5 5a5 5 0 0 0 0-10c-2.2 0-4.3 2.1-5.5 5Z"/>`,
	"daily": `<rect x="4" y="5.5" width="16" height="15" rx="2"/><path d="M8 3.5v4M16 3.5v4M4 10h16"/><path d="M8 14h.01M12 14h.01M16 14h.01M8 17.5h.01M12 17.5h.01M16 17.5h.01"/>`,
	// 播放历史：时钟表盘 + 时针分针，与顶栏其余图标同一条 1.8 描边。
	"history":   `<circle cx="12" cy="12" r="8.5"/><path d="M12 7.2V12l3.4 2"/>`,
	"clock":     `<circle cx="12" cy="12" r="8.5"/><path d="M12 7.2V12l3.4 2"/>`,
	"heart":     `<path d="M12 20s-7-4.6-9-9c-1.3-3 .8-6.5 4-6.5 2 0 3.5 1.2 5 3 1.5-1.8 3-3 5-3 3.2 0 5.3 3.5 4 6.5-2 4.4-9 9-9 9z"/>`,
	"heartFill": `<path d="M12 20s-7-4.6-9-9c-1.3-3 .8-6.5 4-6.5 2 0 3.5 1.2 5 3 1.5-1.8 3-3 5-3 3.2 0 5.3 3.5 4 6.5-2 4.4-9 9-9 9z" fill="COL" stroke="COL"/>`,
	"star":      `<path d="M12 3.6l2.6 5.3 5.8.85-4.2 4.1 1 5.78L12 16.9l-5.2 2.73 1-5.78-4.2-4.1 5.8-.85z"/>`,
	"cloud":     `<path d="M7.5 18.5h9.8a3.7 3.7 0 0 0 .5-7.37 5.6 5.6 0 0 0-10.63-1.5A4.4 4.4 0 0 0 7.5 18.5Z"/>`,
	"list":      `<path d="M9 6h11M9 12h11M9 18h11"/><circle cx="4.5" cy="6" r="1.3" fill="COL" stroke="none"/><circle cx="4.5" cy="12" r="1.3" fill="COL" stroke="none"/><circle cx="4.5" cy="18" r="1.3" fill="COL" stroke="none"/>`,
	"search":    `<circle cx="11" cy="11" r="6.5"/><path d="M20 20l-4.4-4.4"/>`,
	"back":      `<path d="M14.5 5.5 8 12l6.5 6.5"/>`,
	"toTop":     `<path d="M12 19V6"/><path d="M6.5 11.5 12 6l5.5 5.5"/>`,
	// 排序方向箭头（列表内排序按钮选中态用）：短箭头，文字旁一眼可辨。
	"sortUp":   `<path d="M12 19V6"/><path d="M7 11l5-5 5 5"/>`,
	"sortDown": `<path d="M12 5v13"/><path d="M7 13l5 5 5-5"/>`,
	"locate":   `<circle cx="12" cy="12" r="5.5"/><path d="M12 3v3M12 18v3M3 12h3M18 12h3"/><circle cx="12" cy="12" r="1.6" fill="COL" stroke="none"/>`,
	"settings": `<circle cx="12" cy="12" r="3.1"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/>`,
	"collapse": `<path d="M11.5 6.5 6 12l5.5 5.5"/><path d="M18 6.5 12.5 12l5.5 5.5"/>`,
	"expand":   `<path d="M6 6.5 11.5 12 6 17.5"/><path d="M12.5 6.5 18 12l-5.5 5.5"/>`,
	"loopAll":  `<path d="M17 2l4 4-4 4"/><path d="M3 11V9a4 4 0 0 1 4-4h14"/><path d="M7 22l-4-4 4-4"/><path d="M21 13v2a4 4 0 0 1-4 4H3"/>`,
	// loopOne 的 “1” 用路径绘制（MyGo SVG 不支持 <text>）
	"loopOne": `<path d="M17 2l4 4-4 4"/><path d="M3 11V9a4 4 0 0 1 4-4h14"/><path d="M7 22l-4-4 4-4"/><path d="M21 13v2a4 4 0 0 1-4 4H3"/><path d="M10.8 9.8l1.6-1.2v6.8"/>`,
	"shuffle": `<path d="M17 3l4 4-4 4"/><path d="M21 7H7a4 4 0 0 0-4 4v1"/><path d="M17 21l4-4-4-4"/><path d="M3 17h2.5a4 4 0 0 0 3.3-1.8l5.4-8.4A4 4 0 0 1 17.5 5H21"/>`,
	"queue":   `<path d="M4 6h11M4 11h11M4 16h7"/><path d="M17 13.5v6l4.5-3z" fill="COL" stroke="none"/>`,
	"more":    `<circle cx="12" cy="5.5" r="1.7" fill="COL" stroke="none"/><circle cx="12" cy="12" r="1.7" fill="COL" stroke="none"/><circle cx="12" cy="18.5" r="1.7" fill="COL" stroke="none"/>`,
	"clear":   `<path d="M6 6l12 12M18 6 6 18"/>`,
	"note":    `<circle cx="8" cy="17.5" r="3"/><path d="M11 17.5V5.5l8-2v11"/><circle cx="16" cy="14.5" r="3"/>`,
	"user":    `<circle cx="12" cy="8.5" r="4"/><path d="M4.5 20c1.2-3.6 4.1-5.5 7.5-5.5s6.3 1.9 7.5 5.5"/>`,
	// 关注的歌手顶栏图标：左侧人像缩小左移、右侧带符尾的实心符头音符。不能用裸 user——
	// 右上角未登录头像/登录正是 user，17px 下用户会分不清个人中心和关注的歌手。
	"singer":     `<circle cx="7.5" cy="8.4" r="3.5"/><path d="M3 19.5c1-3.2 2.4-5 4.5-5s3.5 1.8 4.5 5"/><path d="M18.8 5.2v10.7M18.8 5.2c1.8.7 2.7 2.1 2.7 4.4"/><path d="M19.19 14.99C19.54 15.95 18.71 17.14 17.33 17.64C15.96 18.14 14.56 17.77 14.21 16.81C13.86 15.85 14.69 14.66 16.07 14.16C17.44 13.66 18.84 14.03 19.19 14.99Z" fill="COL" stroke="none"/>`,
	"volLow":     `<path d="M4 9v6h4l5 4V5L8 9H4z" fill="COL" stroke="none"/>`,
	"volMid":     `<path d="M4 9v6h4l5 4V5L8 9H4z" fill="COL" stroke="none"/><path d="M16 9a4.5 4.5 0 0 1 0 6"/>`,
	"volHigh":    `<path d="M4 9v6h4l5 4V5L8 9H4z" fill="COL" stroke="none"/><path d="M16 9a4.5 4.5 0 0 1 0 6"/><path d="M18.6 6.4a8 8 0 0 1 0 11.2"/>`,
	"volMute":    `<path d="M4 9v6h4l5 4V5L8 9H4z" fill="COL" stroke="none"/><path d="M16.5 9.5l5 5M21.5 9.5l-5 5"/>`,
	"plus":       `<path d="M12 5.5v13M5.5 12h13"/>`,
	"minus":      `<path d="M5.5 12h13"/>`,
	"winMin":     `<path d="M5.5 12h13"/>`,
	"winMax":     `<rect x="6" y="6" width="12" height="12" rx="1.6"/>`,
	"winRestore": `<rect x="6" y="8" width="10" height="10" rx="1.6"/><path d="M9 8V6.5A1.5 1.5 0 0 1 10.5 5h7A1.5 1.5 0 0 1 19 6.5v7a1.5 1.5 0 0 1-1.5 1.5H16"/>`,
	"winClose":   `<path d="M6.5 6.5l11 11M17.5 6.5l-11 11"/>`,
	"spinner":    `<circle cx="12" cy="12" r="8" opacity=".25"/><path d="M12 4a8 8 0 0 1 8 8"/>`,
	"retry":      `<path d="M20 12a8 8 0 1 1-2.34-5.66"/><path d="M20 4v4h-4"/>`,
	"trash":      `<path d="M4 7h16"/><path d="M9.5 7V5.2A1.2 1.2 0 0 1 10.7 4h2.6a1.2 1.2 0 0 1 1.2 1.2V7"/><path d="M6.3 7l.7 11.2A1.8 1.8 0 0 0 8.8 20h6.4a1.8 1.8 0 0 0 1.8-1.8L17.7 7"/><path d="M10 11v5.5M14 11v5.5"/>`,
	// 评论气泡与点赞（评论浮窗与正在播放页的入口）。thumbFill 是已赞态：
	// 同一个轮廓填实，颜色随文本色走。
	"comment":   `<path d="M7.9 20A9 9 0 1 0 4 16.1L2 22Z"/>`,
	"thumb":     `<path d="M7 10v12"/><path d="M15 5.88 14 10h5.83a2 2 0 0 1 1.92 2.56l-2.33 8A2 2 0 0 1 17.5 22H4a2 2 0 0 1-2-2v-8a2 2 0 0 1 2-2h2.76a2 2 0 0 0 1.79-1.11L12 2a3.13 3.13 0 0 1 3 3.88Z"/>`,
	"thumbFill": `<path d="M7 10v12"/><path d="M15 5.88 14 10h5.83a2 2 0 0 1 1.92 2.56l-2.33 8A2 2 0 0 1 17.5 22H4a2 2 0 0 1-2-2v-8a2 2 0 0 1 2-2h2.76a2 2 0 0 0 1.79-1.11L12 2a3.13 3.13 0 0 1 3 3.88Z" fill="COL" stroke="COL"/>`,
}

// Icons 是解析好的图标集（进程内一次构建）。
var Icons = func() map[string]*ui.SVG {
	out := make(map[string]*ui.SVG, len(iconBodies))
	for name, body := range iconBodies {
		svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` +
			strings.ReplaceAll(body, "COL", "currentColor") + `</svg>`
		out[name] = ui.MustParseSVG([]byte(svg))
	}
	return out
}()
