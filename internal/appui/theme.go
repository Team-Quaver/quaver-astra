package appui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/Team-Quaver/quaver-astra/internal/colorprobe"
	"github.com/Team-Quaver/quaver-astra/internal/conf"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Quaver 调色板：暖灰纸面 + 墨色文字，不再沿用系统设置页那种冷白玻璃感。
// 这是 Astra 自己的视觉口径：像一张放在工作台上的唱片封套，而不是一块
// 悬浮的 macOS 面板。palWhite/palOLED 是两套可选的高对比外观：纯白与
// 纯黑（OLED），不改变默认纸面/深墨两套的暖调。
type palette struct {
	bg, card, side     style.Color
	ink, ink2          style.Color
	hover, line, heart style.Color
}

var (
	palLight = palette{
		bg:    style.Hex("#f3efe6"),
		card:  style.Hex("#fbf8f1"),
		side:  style.Hex("#e9e3d7"),
		ink:   style.Hex("#1d201c"),
		ink2:  style.Hex("#686a61"),
		hover: style.Hex("#e7e1d5"),
		line:  style.Hex("#d4cdbf"),
		heart: style.Hex("#d94b54"),
	}
	palDark = palette{
		bg:    style.Hex("#101412"),
		card:  style.Hex("#1a201c"),
		side:  style.Hex("#151a16"),
		ink:   style.Hex("#ece8dc"),
		ink2:  style.Hex("#9d9f94"),
		hover: style.Hex("#252c27"),
		line:  style.Hex("#374039"),
		heart: style.Hex("#ef666f"),
	}
	// 纯白把窗口铺满 #ffffff，卡片也保持纯白，靠描边分出层次：适合纸面
	// 之外的另一种干净口径，也让用户能彻底避开暖灰纸感。
	palWhite = palette{
		bg:    style.Hex("#ffffff"),
		card:  style.Hex("#ffffff"),
		side:  style.Hex("#f7f7f7"),
		ink:   style.Hex("#111111"),
		ink2:  style.Hex("#6b6b6b"),
		hover: style.Hex("#f2f2f2"),
		line:  style.Hex("#e3e3e3"),
		heart: style.Hex("#d94b54"),
	}
	// 纯黑（OLED）把窗口铺成 #000000，让 OLED 面板真正熄灯；卡片保持
	// 纯黑，仅用比常规深色更暗的描边与悬停底提供层级。
	palOLED = palette{
		bg:    style.Hex("#000000"),
		card:  style.Hex("#000000"),
		side:  style.Hex("#080808"),
		ink:   style.Hex("#f5f5f5"),
		ink2:  style.Hex("#a3a3a3"),
		hover: style.Hex("#1a1a1a"),
		line:  style.Hex("#2a2a2a"),
		heart: style.Hex("#ef666f"),
	}
)

// 主题模式键：system 跟随桌面，light/dark 强制明暗。具体用哪套浅色或
// 深色调色板由下面的 lightPaletteKey/darkPaletteKey 决定，跟随系统时
// 这两套变体会随桌面的明暗自动切换。
const (
	themeSystem = "system"
	themeLight  = "light"
	themeDark   = "dark"
)

// 浅色/深色主题的变体。默认是暖灰纸面与深墨，可选纯白与纯黑（OLED）。
const (
	lightPaletteKey = "Style.LightPalette"
	darkPaletteKey  = "Style.DarkPalette"

	lightPalettePaper = "paper"
	lightPaletteWhite = "white"
	darkPaletteInk    = "ink"
	darkPaletteOLED   = "oled"
)

// themeMode 把 Style.Theme 收口到已知取值：损坏或旧配置一律回到跟随系统。
func themeMode(raw string) string {
	switch raw {
	case themeLight, themeDark:
		return raw
	default:
		return themeSystem
	}
}

// forcedDark 报告强制主题的明暗。只有 system 返回 ok=false，由桌面决定。
func forcedDark(mode string) (dark, ok bool) {
	switch mode {
	case themeLight:
		return false, true
	case themeDark:
		return true, true
	}
	return false, false
}

// lightPaletteOf 返回存储里的浅色主题变体：paper（暖灰纸面）或 white（纯白）。
func lightPaletteOf(store *conf.Store) string {
	if store != nil && store.String(lightPaletteKey, lightPalettePaper) == lightPaletteWhite {
		return lightPaletteWhite
	}
	return lightPalettePaper
}

// darkPaletteOf 返回存储里的深色主题变体：ink（深墨）或 oled（纯黑 OLED）。
func darkPaletteOf(store *conf.Store) string {
	if store != nil && store.String(darkPaletteKey, darkPaletteInk) == darkPaletteOLED {
		return darkPaletteOLED
	}
	return darkPaletteInk
}

// paletteFor 按明暗选出调色板；具体变体来自用户的浅色/深色主题设置。
func paletteFor(store *conf.Store, dark bool) palette {
	if dark {
		if darkPaletteOf(store) == darkPaletteOLED {
			return palOLED
		}
		return palDark
	}
	if lightPaletteOf(store) == lightPaletteWhite {
		return palWhite
	}
	return palLight
}

func (a *App) lightPalette() string { return lightPaletteOf(a.Conf) }
func (a *App) darkPalette() string  { return darkPaletteOf(a.Conf) }
func (a *App) paletteFor(dark bool) palette {
	return paletteFor(a.Conf, dark)
}

const (
	accentModeKey   = "Style.AccentMode"
	accentCustomKey = "Style.AccentCustom"
)

// defaultAccent 是不依赖封面、桌面主题或用户配置的 Quaver 默认青色。
var defaultAccent = style.Hex("#19c2d8")

// npBase 是正在播放页深色模式的兜底底色，npScrim* 是它的压暗遮罩（上→下）。
//
// 深色模式保持「模糊封面 + 深色遮罩」：封面底色任意，深色遮罩 + 白字永远
// 压得住。浅色模式沿用同一结构，但把遮罩换成覆盖在模糊封面上的浅色蒙版，
// 文字改走主题墨色（见 npPageFor），歌词与元信息仍然清晰可读。
// 遮罩只做轻度压暗——底图已经铺满模糊封面，压太狠会把封面氛围色也吃掉。
var (
	npBase                = style.Hex("#0b0e19")
	npScrimTop            = style.RGBA(0, 0, 0, 0.2)
	npScrimBottom         = style.RGBA(0, 0, 0, 0.52)
	npBlurOpacity float32 = 0.55
)

// npPop* 是正在播放页浮层（⋮ 菜单、音频流信息）深色模式的玻璃口径，对齐
// 主项目 .np-menu / .np-qinfo。浅色模式不沿用恒定深玻璃，浮层跟着主题翻面
// （见 npPopFor）。
var (
	npPopBg     = style.RGBA(0x10, 0x13, 0x1c, 0.85) // #10131cd9
	npPopBorder = style.RGBA(255, 255, 255, 0.1)     // #ffffff1a
	npPopText   = style.Hex("#ffffff")               // 悬停/强调字
	npPopDim    = style.RGBA(255, 255, 255, 0.73)    // #fffb 常规项字
	npPopText2  = style.RGBA(255, 255, 255, 0.53)    // #fff8 次级字
	npPopHover  = style.RGBA(255, 255, 255, 0.08)    // #ffffff14 项悬停底
	npPopLine   = style.RGBA(255, 255, 255, 0.1)     // 头行下的分隔线
)

// npPageColors 是正在播放页一套外观的全部颜色。浅色模式下底图仍是模糊封面，
// 但上面盖一层浅色蒙版（scrimTop/Bottom），文字改用主题墨色；深色模式与
// 原来的深色口径逐项一致。
type npPageColors struct {
	base style.Color

	scrimTop, scrimBottom style.Color
	leftScrim             style.Color
	mistAlpha             float32
	blur                  float32

	ink, inkMuted style.Color
	lyric         style.Color
	aux, auxDim   style.Color
	karaokeDim    style.Color
	karaokeLit    style.Color

	coverBg, coverBorder, coverInk, coverShadow style.Color

	pillBorder, pillHover, pillInk style.Color

	tabBg, tabInk, tabInkActive, tabActiveBg, tabHover style.Color

	lyricRowOpacity float32
}

// npPageFor 按本帧主题取正在播放页配色。t.Dark 由 buildThemeFor 显式写入，
// 不依赖 mygo 的 IsDark()（Linux 上会被桌面 portal 覆盖，见 appearance）。
func npPageFor(t *ui.Theme) npPageColors {
	if t.Dark {
		return npPageColors{
			base:         npBase,
			scrimTop:     npScrimTop,
			scrimBottom:  npScrimBottom,
			leftScrim:    style.RGBA(6, 8, 13, 0.62),
			mistAlpha:    0.34,
			blur:         npBlurOpacity * 0.62,
			ink:          style.Hex("#ffffff"),
			inkMuted:     style.RGBA(255, 255, 255, 0.62),
			lyric:        style.Hex("#ffffff"),
			aux:          style.RGBA(255, 255, 255, 0.72),
			auxDim:       style.RGBA(255, 255, 255, 0.42),
			karaokeDim:   karaDim,
			karaokeLit:   karaLit,
			coverBg:      style.RGBA(255, 255, 255, 0.07),
			coverBorder:  style.RGBA(255, 255, 255, 0.10),
			coverInk:     style.RGBA(255, 255, 255, 0.35),
			coverShadow:  style.RGBA(0, 0, 0, 0.52),
			pillBorder:   style.RGBA(255, 255, 255, 0.30),
			pillHover:    style.RGBA(255, 255, 255, 0.12),
			pillInk:      style.Hex("#ffffff"),
			tabBg:        style.RGBA(10, 12, 18, 0.32),
			tabInk:       style.RGBA(255, 255, 255, 0.58),
			tabInkActive: style.Hex("#ffffff"),
			tabActiveBg:  style.RGBA(255, 255, 255, 0.16),
			tabHover:     style.RGBA(255, 255, 255, 0.10),

			lyricRowOpacity: 0.34,
		}
	}
	return npPageColors{
		base:        t.Background,
		scrimTop:    t.Background.Alpha(0.30),
		scrimBottom: t.Background.Alpha(0.62),
		leftScrim:   t.Background.Alpha(0.66),
		mistAlpha:   0.18,
		blur:        0.30,
		ink:         t.Text,
		inkMuted:    t.TextMuted,
		lyric:       t.Text,
		aux:         t.Text.Alpha(0.78),
		auxDim:      t.Text.Alpha(0.52),
		// 浅色下小字注音与未唱词都要看得清：0.58 的墨色在浅底上只有约 4:1，
		// 提高到 0.76（对暖灰纸面约 7:1）后再配合主题墨色。
		karaokeDim:   t.Text.Alpha(0.76),
		karaokeLit:   t.Text,
		coverBg:      t.Text.Alpha(0.05),
		coverBorder:  t.Text.Alpha(0.10),
		coverInk:     t.Text.Alpha(0.32),
		coverShadow:  style.RGBA(0, 0, 0, 0.20),
		pillBorder:   t.Text.Alpha(0.26),
		pillHover:    t.Text.Alpha(0.08),
		pillInk:      t.Text,
		tabBg:        t.Surface.Alpha(0.66),
		tabInk:       t.TextMuted,
		tabInkActive: t.Text,
		tabActiveBg:  t.Text.Alpha(0.10),
		tabHover:     t.Text.Alpha(0.07),

		// 浅色下墨色与浅底本就比白字/深底对比更弱，非当前句留一点余量，
		// 保证「正在看的那一句之外」也还能读（用户要求保持歌词可见度）。
		lyricRowOpacity: 0.55,
	}
}

// npPopPalette 是正在播放页浮层的配色；浅色模式跟主题走。
type npPopPalette struct {
	dark                                      bool
	bg, border, text, dim, text2, hover, line style.Color
}

func npPopFor(t *ui.Theme) npPopPalette {
	if t.Dark {
		return npPopPalette{
			dark: true,
			bg:   npPopBg, border: npPopBorder, text: npPopText,
			dim: npPopDim, text2: npPopText2, hover: npPopHover, line: npPopLine,
		}
	}
	return npPopPalette{
		bg:     t.Surface.Alpha(0.96),
		border: t.Border,
		text:   t.Text,
		dim:    t.Text.Alpha(0.78),
		text2:  t.TextMuted,
		hover:  t.SurfaceHover,
		line:   t.Border,
	}
}

// tintState 是封面取色的动态主题色。
type tintState struct {
	mu     sync.Mutex
	ok     bool
	res    colorprobe.Result
	accent style.Color
	glow   style.Color
}

func (t *tintState) set(r colorprobe.Result, dark bool) {
	rr, gg, bb := colorprobe.Accent(r, dark)
	g1, g2, g3 := colorprobe.Glow(r)
	t.mu.Lock()
	t.ok = true
	t.res = r
	t.accent = style.RGB(rr, gg, bb)
	t.glow = style.RGB(g1, g2, g3)
	t.mu.Unlock()
}

func (t *tintState) result() (colorprobe.Result, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.res, t.ok
}

func (t *tintState) get() (accent, glow style.Color, ok bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.accent, t.glow, t.ok
}

func (t *tintState) reset() {
	t.mu.Lock()
	t.ok = false
	t.mu.Unlock()
}

// appearance 解析本帧的明暗外观：Style.Theme 是唯一真相源，只有 system
// 才跟随桌面（c.Theme().Dark）。
//
// 为什么不直接信 mygo 的 Theme.IsDark：mygo 的 Linux 后端 SetSource("light")
// 只清了 GTK 的 gtk-application-prefer-dark-theme，IsDark() 紧接着又去问
// XDG portal 的 color-scheme —— 深色桌面上 portal 说是深色，于是「强制浅色」
// 被 portal 覆盖，浅色模式完全无法生效（详见 setTheme 的注释）。
// 这里自己拿主意，跨平台行为一致。
func (a *App) appearance() bool {
	if dark, ok := forcedDark(themeMode(a.Conf.String("Style.Theme", themeSystem))); ok {
		return dark
	}
	return ui.Current().Theme().Dark
}

// baseFontSize 是应用设计的基准字号（DIP）：界面上写死的字号都以它为参照。
const baseFontSize = 14

// fontScale 是系统文字缩放对应用字号的缩放，每帧随主题更新；字号跟着
// 系统设置走，fz 负责折算。
var fontScale float32 = 1

func fz(v float32) float32 { return v * fontScale }

// styleAccent 把强调色派生成悬停/按下态：深色提亮、浅色压暗。
func styleAccent(t *ui.Theme, accent style.Color, dark bool) {
	accent.A = 255
	t.Accent = accent
	t.Selection = accent.Alpha(0.25)
	t.Focus = accent.Alpha(0.55)
	// 自定义色和系统色可能很亮（例如黄色、青色），固定白字会失去可读性。
	// 在黑白中选择 WCAG 对比度更高的一边。
	black, white := style.Hex("#18181b"), style.Hex("#ffffff")
	if colorLuminance(accent) > 0.179 { // 黑/白对比度相等的亮度分界
		t.AccentText = black
	} else {
		t.AccentText = white
	}
	if dark {
		t.AccentHover = accent.Mix(white, 0.18)
		t.AccentPressed = accent.Mix(white, 0.3)
	} else {
		t.AccentHover = accent.Mix(black, 0.12)
		t.AccentPressed = accent.Mix(black, 0.22)
	}
}

// colorLuminance 返回 WCAG 相对亮度。
func colorLuminance(c style.Color) float64 {
	linear := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
}

// parseAccentColor 解析配置中的 #rgb/#rgba/#rrggbb/#rrggbbaa。强调色始终
// 按不透明色使用；损坏或手工写错的配置不会让 ui.Hex panic。
func parseAccentColor(s string) (style.Color, bool) {
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	switch len(h) {
	case 3, 4:
		var rgb [3]uint8
		for i := range len(h) {
			v, err := strconv.ParseUint(h[i:i+1], 16, 8)
			if err != nil {
				return style.Color{}, false
			}
			if i < len(rgb) {
				rgb[i] = uint8(v) * 17
			}
		}
		return style.RGB(rgb[0], rgb[1], rgb[2]), true
	case 6, 8:
		v, err := strconv.ParseUint(h, 16, 32)
		if err != nil {
			return style.Color{}, false
		}
		if len(h) == 8 {
			v >>= 8 // 配置可兼容 #rrggbbaa，但强调色固定不透明。
		}
		return style.RGB(uint8(v>>16), uint8(v>>8), uint8(v)), true
	default:
		return style.Color{}, false
	}
}

func colorHex(c style.Color) string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

// accentMode 把未知配置收口到默认青色，便于旧版本和手工编辑配置升级。
func (a *App) accentMode() string {
	mode := a.Conf.String(accentModeKey, "default")
	switch mode {
	case "default", "cover", "system", "custom":
		return mode
	default:
		return "default"
	}
}

// configuredAccent 返回本帧的强调色和播放进度辅色。封面模式保留取色器
// 调出的 glow；其余模式让进度条与控件使用同一个用户选择的颜色。
func (a *App) configuredAccent() (accent, glow style.Color) {
	c := ui.Current()
	accent = defaultAccent
	glow = defaultAccent
	switch a.accentMode() {
	case "cover":
		if tinted, g, ok := a.tint.get(); ok {
			return tinted, g
		}
	case "system":
		if system := c.Preferences().Accent; system.A > 0 {
			system.A = 255
			return system, system
		}
	case "custom":
		if custom, ok := parseAccentColor(a.Conf.String(accentCustomKey, "")); ok {
			return custom, custom
		}
	}
	return accent, glow
}

// heartStyle 返回红心按钮该用的图标名与颜色。
//
// 未收藏（「无红心」状态）用正文色，不用 TextMuted：红心是一枚只有轮廓的线框
// 图标，笔画在 16~17px 下只有 1.2px 上下，抗锯齿会把覆盖率再砍一半；底色上再
// 降一档亮度就没有可读性了（用户报的「无红心状态的红心在深色模式无可读性」）。
// 正文色在浅/深两套主题下都是 10:1 以上的对比度（有回归测试守着）。
//
// 悬停时预演红心色（告诉用户点下去会变成什么），已收藏则是实心红心。
func heartStyle(loved, hover bool, t *ui.Theme) (icon string, col style.Color) {
	switch {
	case loved:
		return "heartFill", t.Danger
	case hover:
		return "heart", t.Danger
	}
	return "heart", t.Text
}

// transportHeartStyle 是走带控制（播放条）上的红心配色：用户要求走带控制
// 实心态为中性色（跟正文色 t.Text 一类），不再用 Danger 红；未收藏描边态与
// 悬停预演保持 heartStyle 的现状。列表行与正在播放页仍用 heartStyle（实心红）。
func transportHeartStyle(loved, hover bool, t *ui.Theme) (icon string, col style.Color) {
	if loved {
		return "heartFill", t.Text
	}
	return heartStyle(false, hover, t)
}

// fontModeNames 是字体设置的模式值与展示名。system 使用 Fontconfig 的默认
// sans-serif，避免 MyGo 的 system-ui 展开把 CJK fallback 错选到日文字体。
var fontModeNames = []struct{ key, label string }{
	{"system", "系统"},
	{"serif", "衬线"},
	{"sans-serif", "非衬线"},
	{"monospace", "等宽"},
	{"custom", "自定义"},
}

// configuredFont 把设置里的字体模式解析成传给 MyGo 的 family list。
// 自定义模式允许写 family list（逗号分隔），空值回到系统默认。
func (a *App) configuredFont(modeKey, customKey string) string {
	switch a.Conf.String(modeKey, "system") {
	case "serif":
		return "serif"
	case "sans-serif":
		return "sans-serif"
	case "monospace":
		return "monospace"
	case "custom":
		if family := strings.TrimSpace(a.Conf.String(customKey, "")); family != "" {
			return family
		}
	}
	return "sans-serif"
}

// lyricFontFamily 是歌词文字（包括翻译和逐字高亮）的 family list。
func (a *App) lyricFontFamily() string {
	return a.configuredFont("Style.LyricFontMode", "Style.LyricFontCustom")
}

// buildTheme 组装本帧的 Quaver 风格主题（明暗、系统字号和可选强调色）。
// 跟随系统时，它只是当前外观的一份快照；viewBody 会用 buildThemeFor 同时
// 给出明暗两套，交给 SetThemes 跟随桌面。
func (a *App) buildTheme() *ui.Theme {
	dark := a.appearance()
	base := ui.LightTheme()
	if dark {
		base = ui.DarkTheme()
	}
	t := a.buildThemeFor(dark, base)
	a.dark.Store(dark)
	return t
}

// buildThemeFor assembles Quaver's palette over base: base is LightTheme or
// DarkTheme, and dark says which palette to use (the selected light or dark
// variant).
func (a *App) buildThemeFor(dark bool, base *ui.Theme) *ui.Theme {
	c := ui.Current()
	p := a.paletteFor(dark)
	t := *base
	t.Dark = dark
	t.Background = p.bg
	t.Surface = p.card
	t.SurfaceHover = p.hover
	t.Border = p.line
	t.Text = p.ink
	t.TextMuted = p.ink2
	t.Danger = p.heart
	t.Radius = 10
	// 强调色（含悬停/按下/选择/焦点环）统一从用户选择解析，避免某些
	// 状态退回 MyGo 默认蓝。
	accent, glow := a.configuredAccent()
	styleAccent(&t, accent, dark)
	a.glowNow = glow

	prefs := c.Preferences()
	fontScale = prefs.TextScale
	if fontScale <= 0 {
		fontScale = 1
	}
	t.Font = a.configuredFont("Style.FontMode", "Style.FontCustom")
	t.FontSize = fz(baseFontSize)
	return &t
}
