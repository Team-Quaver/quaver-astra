package appui

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	"image/png"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Team-Quaver/quaver-astra/internal/player"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"golang.org/x/image/draw"
)

// 对齐 Quaver Astra 的托盘文案与曲目行口径。
const (
	trayProductName       = "Quaver Astra"
	trayIdleLabel         = "未在播放"
	trayTitleMaxCols      = 40
	trayTitleEllipsis     = "…"
	trayTrackSeparator    = " - "
	trayArtistSeparator   = " / "
	trayWindowShowLabel   = "显示 " + trayProductName
	trayDoubleClickWindow = 500 * time.Millisecond
	trayIconKey           = "Style.TrayIcon"
)

type trayIconStyle int

const (
	trayIconBlack trayIconStyle = iota // 浅色面板用的深色墨迹
	trayIconWhite                      // 深色面板用的浅色墨迹
	trayIconColor                      // 固定品牌色（仅 Linux 可选）
)

type trayIconMode struct{ key, label string }

// trayIconModes 是托盘图标档位：自动跟随面板，或手动指定墨迹/彩色。
// 彩色档只在 Linux 提供：macOS 菜单栏与 Windows 任务栏能可靠报告明暗，
// 模板/双色图标已经够用；Linux 的面板颜色没有统一查询方式。
var trayIconModes = func() []trayIconMode {
	modes := []trayIconMode{
		{"auto", "自动"},
		{"light", "浅色（深色面板）"},
		{"dark", "深色（浅色面板）"},
	}
	if traySupportsColorIcon() {
		modes = append(modes, trayIconMode{"color", "彩色"})
	}
	return modes
}()

type trayMenu struct {
	track  *mygo.MenuItem
	prev   *mygo.MenuItem
	toggle *mygo.MenuItem
	next   *mygo.MenuItem
	all    *mygo.MenuItem
	one    *mygo.MenuItem
	shuf   *mygo.MenuItem
}

// buildTrayMenu 构造对齐 Quaver Astra 的托盘菜单。抽成纯构造便于锁住
// 项目顺序、中文文案与单选/勾选类型。
func (a *App) buildTrayMenu() (*mygo.Menu, *trayMenu) {
	menu := &trayMenu{
		track:  &mygo.MenuItem{Label: trayIdleLabel, Disabled: true},
		prev:   &mygo.MenuItem{Label: "上一曲", Click: func(*mygo.MenuItem, *mygo.Window) { a.PL.Prev() }},
		toggle: &mygo.MenuItem{Label: "播放", Click: func(*mygo.MenuItem, *mygo.Window) { a.PL.PlayOrPause() }},
		next:   &mygo.MenuItem{Label: "下一曲", Click: func(*mygo.MenuItem, *mygo.Window) { a.PL.Next(false) }},
		all:    &mygo.MenuItem{Label: "列表循环", Type: mygo.MenuItemRadio, Click: func(*mygo.MenuItem, *mygo.Window) { a.PL.SetMode("all") }},
		one:    &mygo.MenuItem{Label: "单曲循环", Type: mygo.MenuItemRadio, Click: func(*mygo.MenuItem, *mygo.Window) { a.PL.SetMode("one") }},
		shuf:   &mygo.MenuItem{Label: "随机播放", Type: mygo.MenuItemCheckbox, Click: func(it *mygo.MenuItem, _ *mygo.Window) { a.PL.SetShuffle(it.IsChecked()) }},
	}
	root := mygo.NewMenu([]*mygo.MenuItem{
		menu.track,
		menu.prev,
		menu.toggle,
		menu.next,
		{Label: "循环模式", Submenu: []*mygo.MenuItem{menu.all, menu.one, mygo.Separator(), menu.shuf}},
		mygo.Separator(),
		{Label: trayWindowShowLabel, Click: func(*mygo.MenuItem, *mygo.Window) { a.showWindow() }},
		{Label: "检查更新…", Click: func(*mygo.MenuItem, *mygo.Window) { updater.CheckForUpdates() }},
		mygo.Separator(),
		{Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
	})
	return root, menu
}

// setupTray 创建托盘。Linux 缺少 AppIndicator 时只记录告警，不影响主窗口；
// 播放控制仍可从播放条使用。
func (a *App) setupTray() {
	silenceAppIndicatorDeprecationWarning()
	root, menu := a.buildTrayMenu()
	if !trayReportsShellAppearance() {
		a.refreshTrayDesktopAppearance()
	}
	style := a.trayIconStyle()
	icon, iconErr := trayIcon(style)
	if iconErr != nil {
		fmt.Fprintf(os.Stderr, "appui: 托盘图标生成失败（%v）\n", iconErr)
	}
	opts := mygo.TrayOptions{
		Icon:           icon,
		IconIsTemplate: false,
		ToolTip:        trayProductName,
	}
	// AppIndicator has no separate right-click entry point: it needs the menu
	// attached to the icon, which the panel opens on secondary click. macOS
	// would otherwise open that menu on a single left click, so only Linux
	// keeps it attached; the other backends pop it up from OnRightClick.
	if trayNeedsAttachedMenu() {
		opts.Menu = root
	}
	tray, err := mygo.NewTray(opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "appui: 托盘不可用（%v）\n", err)
		return
	}
	a.tray = tray
	a.trayRoot = root
	a.trayItems = menu
	if iconErr == nil && !trayReportsShellAppearance() {
		// 初始图标已经按当前桌面外观建好；先记下状态，避免订阅后的
		// 第二次读取重复写图标。
		a.trayIconFor = style
		a.trayIconDone = true
	}
	if !trayReportsShellAppearance() {
		// 先完成一次读取和初始图标，再订阅变化；订阅后的第二次读取补上
		// 读取与订阅之间的窗口。
		a.trayDesktopWatchOff = trayWatchDesktopAppearance(a.setTrayDesktopAppearance)
		a.refreshTrayDesktopAppearance()
	}
	// 左键只认双击：第一次点击只记时间，第二次落在系统级双击窗口内才
	// 把主窗口拉回前台。单击不隐藏、不切换，避免误触让窗口消失。
	tray.OnClick(a.trayLeftClicked)
	a.trayThemeOff = mygo.Theme.OnUpdated(a.updateTrayIcon)
	if !trayNeedsAttachedMenu() {
		tray.OnRightClick(a.trayRightClicked)
		// macOS 菜单栏与 Windows 任务栏会直接报告自己的明暗；系统外观
		// 变化不一定同时触发 Theme.OnUpdated。
		tray.OnAppearanceChange(a.updateTrayIcon)
	}
	a.updateTrayIcon()
	a.syncTray()
}

// trayIconStyle 返回当前托盘图标样式。
//
// 托盘属于桌面面板，不属于应用窗口：不能直接拿应用自己的 Style.Theme
// 当答案。macOS/Windows 的托盘后端能报告菜单栏/任务栏的明暗；Linux 的
// AppIndicator 不能，于是读取并监听桌面设置 Portal 的配色（见 tray_linux.go）。
// 自动判断仍有歧义时，用户可以在设置里手动指定。
func (a *App) trayIconStyle() trayIconStyle {
	mode := "auto"
	if a.Conf != nil {
		mode = a.Conf.String(trayIconKey, "auto")
	}
	if style, forced := trayIconModeStyle(mode); forced {
		return style
	}
	if a.trayShellDark() {
		return trayIconWhite
	}
	return trayIconBlack
}

// trayIconModeStyle 解析手动指定的图标档位。unknown/auto 不强制。
func trayIconModeStyle(mode string) (trayIconStyle, bool) {
	switch mode {
	case "light":
		// 浅色图标给深色面板用。
		return trayIconWhite, true
	case "dark":
		// 深色图标给浅色面板用。
		return trayIconBlack, true
	case "color":
		if traySupportsColorIcon() {
			return trayIconColor, true
		}
	}
	return trayIconBlack, false
}

// trayShellDark 判断托盘所在面板是否为深色。
func (a *App) trayShellDark() bool {
	if tray := a.tray; tray != nil && trayReportsShellAppearance() {
		return tray.Dark()
	}
	if dark, ok := a.trayDesktopAppearance(); ok {
		return dark
	}
	// 没有桌面信息时退回 MyGo 的明暗。它在 Linux 上可能被应用自己的
	// Theme.SetSource 覆盖，因此只作为最后的兜底。
	return mygo.Theme.IsDark()
}

// refreshTrayDesktopAppearance 只在启动阶段同步读取桌面配色；后续变化由
// Portal 的 SettingChanged 信号推入，避免每次重绘托盘都阻塞在 D-Bus 上。
func (a *App) refreshTrayDesktopAppearance() {
	dark, ok := trayReadDesktopDark()
	a.setTrayDesktopAppearance(dark, ok)
}

func (a *App) setTrayDesktopAppearance(dark, ok bool) {
	a.trayDesktopMu.Lock()
	changed := a.trayDesktopKnown != ok || (ok && a.trayDesktopIsDark != dark)
	a.trayDesktopIsDark = dark
	a.trayDesktopKnown = ok
	a.trayDesktopMu.Unlock()
	if changed {
		// Portal 信号来自 D-Bus goroutine。SetIcon 会同步回到主线程，
		// 这里先异步投递，避免退出时主线程等待订阅协程造成互锁。
		a.update(a.updateTrayIcon)
	}
}

func (a *App) trayDesktopAppearance() (bool, bool) {
	a.trayDesktopMu.Lock()
	defer a.trayDesktopMu.Unlock()
	return a.trayDesktopIsDark, a.trayDesktopKnown
}

// updateTrayIcon 在面板/系统外观变化后重新生成托盘图标。重复调用是幂等的：
// 只有目标样式真的变了才碰原生托盘。
func (a *App) updateTrayIcon() {
	a.trayIconMu.Lock()
	defer a.trayIconMu.Unlock()
	tray := a.tray
	if tray == nil {
		return
	}
	style := a.trayIconStyle()
	if a.trayIconDone && a.trayIconFor == style {
		return
	}
	icon, err := trayIcon(style)
	if err != nil {
		fmt.Fprintf(os.Stderr, "appui: 托盘图标生成失败（%v）\n", err)
		return
	}
	if err := tray.SetIcon(icon, false); err != nil {
		fmt.Fprintf(os.Stderr, "appui: 托盘图标更新失败（%v）\n", err)
		return
	}
	a.trayIconFor = style
	a.trayIconDone = true
}

// trayView 是托盘菜单一次刷新所需的最小快照。
type trayView struct {
	track   string
	enabled bool
	playing bool
	mode    string
	shuf    bool
}

func (a *App) traySnapshot() trayView {
	queueLen := a.PL.QueueLen()
	cur, has := a.PL.Current()
	v := trayView{
		track:   trayIdleLabel,
		enabled: queueLen > 0,
		playing: a.PL.Playing(),
		mode:    a.PL.Mode(),
		shuf:    a.PL.Shuffle(),
	}
	if has {
		v.track = trayTitleLine(cur)
	}
	return v
}

// syncTray 把 player 的状态投影到原生菜单。通知高频到达，只有可见状态变化时
// 才调用 MyGo 的菜单更新接口。
func (a *App) syncTray() {
	if a.trayItems == nil {
		return
	}
	v := a.traySnapshot()
	sig := fmt.Sprintf("%s\x00%t\x00%t\x00%s\x00%t", v.track, v.enabled, v.playing, v.mode, v.shuf)
	a.update(func() {
		if sig == a.traySig {
			return
		}
		a.traySig = sig
		it := a.trayItems
		it.track.SetLabel(v.track)
		it.prev.SetEnabled(v.enabled)
		it.next.SetEnabled(v.enabled)
		if v.playing {
			it.toggle.SetLabel("暂停")
		} else {
			it.toggle.SetLabel("播放")
		}
		it.toggle.SetEnabled(v.enabled)
		it.all.SetChecked(v.mode == "all")
		it.one.SetChecked(v.mode == "one")
		it.shuf.SetChecked(v.shuf)
	})
}

// trayClickTracker turns the backend's individual click callbacks into the
// only tray gesture that opens the app: a left double-click. A single click
// stays inert, as it does in platform shells.
type trayClickTracker struct {
	mu   sync.Mutex
	last time.Time
}

// click reports whether now completes a double-click. It also starts a new
// sequence after the previous click fell outside the window.
func (c *trayClickTracker) click(now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.last.IsZero() {
		if dt := now.Sub(c.last); dt >= 0 && dt <= trayDoubleClickWindow {
			c.last = time.Time{}
			return true
		}
	}
	c.last = now
	return false
}

func (c *trayClickTracker) reset() {
	c.mu.Lock()
	c.last = time.Time{}
	c.mu.Unlock()
}

// trayLeftClicked receives every primary click from the platform. Linux's
// AppIndicator emits Activate for each one once MyGo connects its signal;
// Windows and macOS report the same click through OnClick.
func (a *App) trayLeftClicked() {
	if !a.trayClicks.click(time.Now()) {
		return
	}
	a.update(a.showWindow)
}

// trayRightClicked opens the menu only for platforms whose tray backend does
// not attach one itself. SetMenu is temporary so a left click can never open
// the menu there, then PopUpMenu shows it at the pointer.
func (a *App) trayRightClicked() {
	a.trayClicks.reset()
	if a.tray == nil || a.trayRoot == nil {
		return
	}
	a.tray.SetMenu(a.trayRoot)
	defer a.tray.SetMenu(nil)
	a.tray.PopUpMenu()
}

// showWindow brings the existing main window to the foreground, whether it
// was hidden, minimized, or merely behind other windows.
func (a *App) showWindow() {
	if a.Win == nil || a.Win.IsDestroyed() {
		return
	}
	if a.Win.IsMinimized() {
		a.Win.Restore()
	}
	a.Win.Show()
	a.Win.Focus()
}

// closeWindow 按设置处理窗口关闭：默认收进托盘，也可直接退出应用。
// 没有托盘时无法「收到托盘」，退回真正的关闭。
func (a *App) closeWindow() {
	if a.Win == nil || a.Win.IsDestroyed() {
		return
	}
	action := "tray"
	if a.Conf != nil {
		action = a.Conf.String("Window.CloseAction", "tray")
	}
	if action == "quit" {
		mygo.App.Quit()
		return
	}
	if a.tray != nil {
		a.Win.Hide()
		return
	}
	// 关闭按钮的回调正处在一帧 UI 的构建/事件处理中。直接 Close 会同步销毁
	// GtkGLArea，随后这一帧仍在退场动效里绘制模糊底，OpenGL context 已经没了，
	// libepoxy 会在 glFramebufferTexture2D 首次解析入口时断言崩溃。把销毁排到
	// 当前帧之后，让正在播放页的退出动画先安全收尾。
	a.quitStarted.Store(true)
	a.update(func() {
		if a.Win == nil || a.Win.IsDestroyed() {
			return
		}
		a.Win.Close()
	})
}

// trayTitleLine 生成「歌名 - 歌手」；无曲目返回占位。这里沿用 songTitle：
// Title 是主名+版本后缀，Subtitle 是说明文字，不进托盘标题。
func trayTitleLine(song player.Song) string {
	name := oneLine(song.DisplayName())
	if name == "" {
		return trayIdleLabel
	}
	names := make([]string, 0, len(song.Singers))
	for _, singer := range song.Singers {
		if s := oneLine(singer.Name); s != "" {
			names = append(names, s)
		}
	}
	if len(names) == 0 && song.Artists != "" {
		for _, s := range strings.Split(song.Artists, "/") {
			if s = oneLine(s); s != "" {
				names = append(names, s)
			}
		}
	}
	full := name
	if len(names) > 0 {
		full += trayTrackSeparator + strings.Join(names, trayArtistSeparator)
	}
	return clampDisplayCols(full, trayTitleMaxCols)
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// displayCols 按 East Asian Width 简化口径量宽：CJK/全角/emoji 记 2 列。
// 原生菜单宽度跟像素走，不能用 rune 数量近似中文标题。
func displayCols(s string) int {
	n := 0
	for _, r := range s {
		n += runeCols(r)
	}
	return n
}

func runeCols(r rune) int {
	if unicode.IsControl(r) {
		return 0
	}
	if r >= 0x1100 &&
		(r <= 0x115f ||
			(r >= 0x2e80 && r <= 0xa4cf && r != 0x303f) ||
			(r >= 0xac00 && r <= 0xd7a3) ||
			(r >= 0xf900 && r <= 0xfaff) ||
			(r >= 0xfe30 && r <= 0xfe4f) ||
			(r >= 0xff00 && r <= 0xff60) ||
			(r >= 0xffe0 && r <= 0xffe6) ||
			(r >= 0x1f300 && r <= 0x1faff) ||
			(r >= 0x20000 && r <= 0x3fffd)) {
		return 2
	}
	return 1
}

// clampDisplayCols 超宽时保留开头并在尾巴补省略号；省略号自身占一列。
func clampDisplayCols(s string, max int) string {
	if max <= 0 {
		return ""
	}
	if displayCols(s) <= max {
		return s
	}
	if max <= displayCols(trayTitleEllipsis) {
		return trayTitleEllipsis
	}
	budget := max - displayCols(trayTitleEllipsis)
	out := make([]rune, 0, len(s))
	used := 0
	for _, r := range s {
		w := runeCols(r)
		if used+w > budget {
			break
		}
		out = append(out, r)
		used += w
	}
	trimmed := strings.TrimRightFunc(string(out), func(r rune) bool {
		return unicode.IsSpace(r) || r == '-' || r == '/'
	})
	return trimmed + trayTitleEllipsis
}

// trayIconLightShell 是托盘图标的 alpha 母版（黑色墨迹）。深色面板会把它
// 重新着色成纯白，浅色面板保持黑色；两份资产形状完全一致，没必要存两份。
//
//go:embed assets/tray-icon-light-shell.png
var trayIconLightShell []byte

// trayIcon 把随包母图缩到 32px（16pt @2x）。深色外壳用白色墨迹，浅色外壳
// 用黑色墨迹；彩色档直接使用产品图标；macOS 后端还会按菜单栏高度再归一。
func trayIcon(style trayIconStyle) ([]byte, error) {
	if style == trayIconColor {
		src, err := png.Decode(bytes.NewReader(AppIconPNG()))
		if err != nil {
			return nil, err
		}
		return encodeTrayIcon(scaleTrayIcon(src))
	}
	src, err := png.Decode(bytes.NewReader(trayIconLightShell))
	if err != nil {
		return nil, err
	}
	dst := scaleTrayIcon(src)
	ink := uint8(0)
	if style == trayIconWhite {
		// 原来的 #cccccc 在 16px 面板上仍显灰，用户看到的反馈是「几乎
		// 不可见」；深色面板上的托盘图标应当是纯白。
		ink = 255
	}
	for i := 3; i < len(dst.Pix); i += 4 {
		if dst.Pix[i] == 0 {
			continue
		}
		dst.Pix[i-3] = ink
		dst.Pix[i-2] = ink
		dst.Pix[i-1] = ink
	}
	return encodeTrayIcon(dst)
}

func scaleTrayIcon(src image.Image) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	return dst
}

func encodeTrayIcon(img image.Image) ([]byte, error) {
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
