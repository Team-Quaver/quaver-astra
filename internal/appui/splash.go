// splash.go —— 启动画面。不建独立窗口：直接在主窗口内容上盖一层
// Overlay，动画播完（或按 Escape 跳过）后整体淡出撤层，露出后面的界面。
//
// 编排（自窗口 Attach 起算）：
//
//	0.10s  无星 Logo 淡入（带一点上飘）
//	0.85s  星星亮起（缩放 + 淡入）
//	1.55s  “Quaver” 从左侧淡入、右移滑进字标位
//	2.10s  手写体 “Astra” 在其右侧浮现
//	2.70s  底部 “Built by Team Quaver” 淡入
//	4.00s  整体淡出，4.60s 撤层
package appui

import (
	"strings"
	"time"

	"github.com/Team-Quaver/quaver-astra/img"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 启动画面的四个矢量素材。星星与无星 Logo 共用 512 视图，叠加对位；
// 两个转曲字标以 Icon 方式绘制，颜色跟随 TextColor。
var (
	splashLogo = ui.MustParseSVG(appicon.QuaverAstraStarlessSVG)
	// 深色只提亮品牌色；保留母版的路径、叠放和透明背景，解析仅在启动时做一次。
	splashLogoDark = ui.MustParseSVG([]byte(strings.NewReplacer(
		"#0047d6", "#9ba5eb", "#525da1", "#9ba5eb",
		"#2f823d", "#a4c77d", "#73a152", "#a4c77d",
	).Replace(string(appicon.QuaverAstraStarlessSVG))))
	splashStar   = ui.MustParseSVG(appicon.QuaverAstraStarSVG)
	splashQuaver = ui.MustParseSVG(appicon.QuaverWordmarkSVG)
	splashAstra  = ui.MustParseSVG(appicon.AstraWordmarkSVG)
)

// 沿用 buildTheme 的结果：强制浅色、强制深色和跟随系统都走同一入口。
// 浅色保留奶油纸感，深色与主界面同底，星星和手写字提亮为暖铜色。
type splashPalette struct {
	bg, ink, accent, credits style.Color
	logo                     *ui.SVG
}

func splashColors(dark bool) splashPalette {
	if dark {
		return splashPalette{
			bg: palDark.bg, ink: style.Hex("#f3eee5"),
			accent: style.Hex("#dba88f"), credits: style.Hex("#b1aaa1"),
			logo: splashLogoDark,
		}
	}
	return splashPalette{
		bg: style.Hex("#fbf1d8"), ink: style.Hex("#33302b"),
		accent: style.Hex("#a16752"), credits: style.Hex("#796a57"),
		logo: splashLogo,
	}
}

// 时间轴常量。淡出开始后 fade 进度乘在背景与内容列上（Painter 的
// opacity 沿子树累乘），各阶段动画只管自己的透明度与位移。Escape 可随时
// 跳过（拨到淡出起点）。
const (
	splashLogoDelay    = 100 * time.Millisecond
	splashLogoDur      = 600 * time.Millisecond
	splashStarDelay    = 850 * time.Millisecond
	splashStarDur      = 550 * time.Millisecond
	splashQuaverDelay  = 1550 * time.Millisecond
	splashQuaverDur    = 550 * time.Millisecond
	splashAstraDelay   = 2100 * time.Millisecond
	splashAstraDur     = 600 * time.Millisecond
	splashCreditDelay  = 2700 * time.Millisecond
	splashCreditDur    = 600 * time.Millisecond
	splashFadeDelay    = 4000 * time.Millisecond
	splashFadeDur      = 600 * time.Millisecond
	splashSlide        = 64 // “Quaver” 右移滑入的行程（DIPs）
	splashLogoSize     = 180
	splashQuaverHeight = 40
	splashAstraHeight  = 46
	splashWordGap      = 16
)

// splashShow 报告本帧是否还需要启动画面；时间到后顺手把 splashDone
// 置真，后续帧直接跳过。splashAt 为零值（测试里直接构造 App、未走
// Attach）时恒不显示——与 motion/enterState「零值 = 不播」的约定一致。
func (a *App) splashShow() bool {
	c := ui.Current()
	if a.splashDone || a.splashAt.IsZero() {
		return false
	}
	if c.Now().Sub(a.splashAt) >= splashFadeDelay+splashFadeDur {
		a.splashDone = true
		return false
	}
	return true
}

// splash 构建整层启动画面，只在 splashShow 为真时由 View 调用。
func (a *App) splash() {
	c := ui.Current()
	now := c.Now()
	colors := splashColors(c.Theme().Dark)
	fk, fading := (motion{start: a.splashAt, delay: splashFadeDelay, dur: splashFadeDur, ease: ui.EaseOut}).at(now)
	if fading {
		a.animationFrame()
	}

	ui.Overlay(func() {
		// Escape 跳过（在 View 里处理）：把时钟拨到淡出起点，前面各阶段
		// 全部落终态。
		// TODO(mygo 1.0): .Style(style.Background(colors.bg)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Style(style.Opacity(1 - fk)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(style.Fill), style.Height(style.Fill), style.Background(colors.bg), style.Opacity(1-fk)).Label("启动画面")

		// TODO(mygo 1.0): .Style(style.Opacity(1 - fk)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		col := ui.Column().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Opacity(1-fk))
		col.Children(func() {
			ui.Spacer()
			a.splashMark(now, colors)
			a.splashWordmark(now, colors)
			ui.Spacer()
			a.splashCredit(now, colors)
		})
	})
}

// splashMark 是图标部分：无星 Logo 先淡入（带上飘），随后星星以缩放
// 亮起。星星用 Painter 直接画——单色素材，便于按进度缩放逐帧对位。
func (a *App) splashMark(now time.Time, colors splashPalette) {
	lk, lmoving := (motion{start: a.splashAt, delay: splashLogoDelay, dur: splashLogoDur, ease: easePage}).at(now)
	sk, smoving := (motion{start: a.splashAt, delay: splashStarDelay, dur: splashStarDur, ease: ui.EaseOut}).at(now)
	if lmoving || smoving {
		a.animationFrame()
	}

	// TODO(mygo 1.0): .Style(style.Opacity(lk)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	stack := ui.Box().Style(style.Width(splashLogoSize), style.Height(splashLogoSize)).Style(style.Opacity(lk))
	if lk < 1 {
		// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
		stack.Style(style.Top(14 * (1 - lk)))
	}
	stack.Children(func() {
		ui.Image(colors.logo).Style(style.Width(splashLogoSize), style.Height(splashLogoSize))
		ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0)).Style(style.Width(splashLogoSize), style.Height(splashLogoSize)).
			Draw(func(p *ui.Painter, r ui.Rect) {
				if sk <= 0 {
					return
				}
				s := splashLogoSize * (0.72 + 0.28*sk)
				d := (splashLogoSize - s) / 2
				p.Icon(splashStar, ui.Rect{X: r.X + d, Y: r.Y + d, W: s, H: s},
					colors.accent.Alpha(sk))
			})
	})
}

// splashWordmark 是 “Quaver Astra” 字标：先 “Quaver” 从左侧右移滑入
// 占位，随后手写体 “Astra” 在其右侧浮现。轨道宽度一开始就把两个词都
// 算上，整体始终在窗口水平居中。
func (a *App) splashWordmark(now time.Time, colors splashPalette) {
	qk, qmoving := (motion{start: a.splashAt, delay: splashQuaverDelay, dur: splashQuaverDur, ease: easePage}).at(now)
	ak, amoving := (motion{start: a.splashAt, delay: splashAstraDelay, dur: splashAstraDur, ease: ui.EaseOut}).at(now)
	if qmoving || amoving {
		a.animationFrame()
	}

	qws, qhs := splashQuaver.Size()
	qw := fz(splashQuaverHeight) * qws / qhs
	aws, ahs := splashAstra.Size()
	aw := fz(splashAstraHeight) * aws / ahs

	// TODO(mygo 1.0): .Width(qw + fz(splashWordGap) + aw) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	track := ui.Box().Style(style.Width(qw+fz(splashWordGap)+aw), style.Height(fz(58)))
	track.Children(func() {
		// TODO(mygo 1.0): .Style(style.TextColor(colors.ink)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Left(-splashSlide * (1 - qk)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Style(style.Opacity(qk)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(splashQuaver).Style(style.FontSize(fz(splashQuaverHeight)), style.TextColor(colors.ink), style.Position(style.Absolute), style.Top(fz(10)), style.Left(-splashSlide*(1-qk)), style.Opacity(qk)).Label("Quaver")
		// TODO(mygo 1.0): .Style(style.FontSize(fz(splashAstraHeight * (0.9 + 0.1*ak)))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Style(style.TextColor(colors.accent)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Left(qw + fz(splashWordGap)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Style(style.Opacity(ak)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(splashAstra).Style(style.FontSize(fz(splashAstraHeight*(0.9+0.1*ak))), style.TextColor(colors.accent), style.Position(style.Absolute), style.Top(0), style.Left(qw+fz(splashWordGap)), style.Opacity(ak)).Label("Astra")
	})
}

// splashCredit 是底部的 “Built by Team Quaver”。
func (a *App) splashCredit(now time.Time, colors splashPalette) {
	ck, cmoving := (motion{start: a.splashAt, delay: splashCreditDelay, dur: splashCreditDur, ease: easePage}).at(now)
	if cmoving {
		a.animationFrame()
	}
	// TODO(mygo 1.0): .Style(style.TextColor(colors.credits)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Style(style.Opacity(ck)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text("Built by Team Quaver").Style(style.FontSize(fz(13)), style.TextColor(colors.credits), style.Padding(0, 0, 30, 0), style.Opacity(ck))
}
