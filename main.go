// Quaver Astra（Native）—— 轻量化的 Quaver Astra 客户端。
// 全 Go：MyGo 原生 UI（无 WebView）+ Typhoeus-go 后端进程内嵌。
package main

import (
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"
	_ "unsafe"

	"github.com/Team-Quaver/quaver-astra/internal/appid"
	"github.com/Team-Quaver/quaver-astra/internal/appui"
	"github.com/Team-Quaver/quaver-astra/internal/backend"
	"github.com/Team-Quaver/quaver-astra/internal/buildinfo"
	"github.com/Team-Quaver/quaver-astra/internal/conf"
	"github.com/Team-Quaver/quaver-astra/internal/vault"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// MyGo 只从打包元数据/链接期变量读取系统侧应用 ID（Windows 资源、macOS
// bundle、Linux XDG / MPRIS 注册共用）；裸 go build 也要保持稳定，因此这里
// 在 init 前把它写入 MyGo 的包级元数据。值见 internal/appid。
//
//go:linkname mygoPackageIdentifier github.com/egoist/mygo.packageIdentifier
var mygoPackageIdentifier string

// version 由发布 CI 注入（取自 git tag）；本地 go build 保留 dev 标记，
// 由 buildinfo.Resolve 回落到工作区里的 git tag。
var version = "dev"

func init() { mygoPackageIdentifier = appid.Identifier }

// startupShowGrace 是窗口等首帧的上限。原生 UI 的窗口在隐藏状态下，
// 某些平台会推迟绘制；超过这个时间就显示窗口并让系统先画窗口底色，
// 不能因为「等就绪」把启动变成永远不出现的进程。启动动画约 4.6s，
// 保险丝不能抢在它前面把还没画完的第一帧显示出来。
const startupShowGrace = 5 * time.Second

func main() {
	// 必须早于 GTK/OpenGL 首次加载；见 gpu_linux.go。
	configureGPUEnvironment()

	// 崩溃日志落盘：GTK/GSK 里的段错误只写到 fd 2，终端一滚就没了。
	installCrashLog()
	// 过滤 GTK 4.24 的已知误报：把 MyGo 的 TAB_LIST accessible 误判成
	// GtkNotebook tab list 时的 gtk_widget_get_parent critical、右键菜单
	// （GtkPopoverMenu）内部滑块算出负最小尺寸的 Gtk-WARNING，以及 Wayland
	// 下同一帧收到两份 presentation feedback 的 Gdk-WARNING；
	// 见 gtklog_linux.go。
	installGTKLogFilter()
	if os.Getenv("QUAVER_DIAG") == "1" {
		// 诊断模式：让 MyGo 打印每帧耗时（超过 8 ms 才打），配合 freeze watch
		// 看是“没有帧”还是“帧很慢”。正常启动不会走到这里。
		_ = os.Setenv("MYGO_FRAME_STATS", "1")
		_ = os.Setenv("MYGO_TIMER_STATS", "1")
	}
	if os.Getenv("QUAVER_CRASH_TEST") == "1" {
		// 自检钩子：确认崩溃日志真的抓得到栈（不值得留在发布路径上，
		// 但排查期保留比再造一个构建方便）。
		var bad *int
		_ = *bad
	}

	// 桌面壳/二进制注册名统一为 Quaver Astra（应用菜单、托盘与系统注册表）。
	mygo.App.SetName("Quaver Astra")
	mygo.App.SetVersion(version)

	// 单实例锁：第二实例把命令行转交给首实例后直接退出。
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	cfgDir := configDir()
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		fatal(err)
	}

	store := conf.Open(cfgDir)
	// 内嵌后端（必须在构造前设好配置目录与缓存根目录）；凭证经管道交接、加密落盘。
	// 音乐缓存不再落在配置目录里：默认走平台缓存位置（Linux XDG_CACHE_HOME、
	// macOS ~/Library/Caches、Windows %LocalAppData%），用户可在设置 → 播放
	// 自定义；旧版落在 <配置目录>/cache/music 的那份由后端首次打开时搬过来。
	srv, err := backend.Start(cfgDir, appui.MusicCacheRoot(store), vault.Open(cfgDir))
	if err != nil {
		fatal(err)
	}
	defer srv.Shutdown()

	app := appui.New(srv.BaseURL(), store, vault.Open(cfgDir), buildinfo.Resolve(version))
	app.EnableUpdater()
	// 正常退出与异常返回两条路径都收口音频引擎；OnQuit 在事件循环结束后执行，
	// 不会被窗口关闭到托盘误触发。
	defer app.Close()
	mygo.App.OnQuit(app.Close)

	var mainWin *mygo.Window

	// 第二实例启动时把已有窗口拉回前台。
	mygo.App.OnSecondInstance(func(args []string, workingDir string) {
		if mainWin != nil {
			mainWin.Show()
			mainWin.Focus()
		}
	})

	mygo.App.WhenReady(func() {
		// 应用/窗口图标使用产品图标；托盘继续使用 tray.go 自己的模板，
		// 两者职责不同，不能互相替换。
		_ = mygo.App.Dock.SetIcon(appui.AppIconPNG())
		mainWin = mygo.NewWindow(mygo.WindowOptions{
			Title:     "Quaver Astra",
			Width:     1280,
			Height:    800,
			MinWidth:  940,
			MinHeight: 600,
			Frameless: true,
			// Linux Wayland 下 GTK 会给无边框窗口套一层 CSD 阴影/边框，
			// 表现为窗口周围一圈透明、可拖拽缩放的外壳。应用自己绘制
			// 完整界面，不要这层装饰；DisableShadow 也会让窗口保持
			// 无边框（仍可从内容边缘缩放）。macOS/Windows 的系统窗口
			// 阴影与这层 CSD 无关，保留。
			DisableShadow: runtime.GOOS == "linux",
			Hidden:        true,
			// 首帧前不能是一块纯白：Windows 的 DWM/显卡驱动初始化与
			// macOS 的 Metal drawable 都可能晚于窗口创建。按配置直接
			// 铺主题底色，系统明暗则跟随 MyGo 的 light-dark 选项。
			BackgroundColor: appui.WindowBackground(store),
			StateKey:        "main",
			Content:         ui.View(app.View),
		})
		_ = mainWin.SetIcon(appui.AppIconPNG())
		app.ApplyThemeSource()
		app.Attach(mainWin)
		// 保险丝：首帧始终没来（平台不画隐藏窗口、驱动/合成器异常）
		// 时也要把窗口交还给用户，而不是留一个没有窗口的后台进程。
		// 正常首帧先到就只显示一次；超时后主线程才执行 Show。
		var shown atomic.Bool
		show := startupShowOnce(&shown, func() {
			// 平台没有发首帧时，OnReadyToShow 不会来；在显示前
			// 再校准一次底色（尤其配置为深色时）。
			_ = app.ApplyWindowBackground()
			mainWin.Show()
		})
		mainWin.OnReadyToShow(show)
		time.AfterFunc(startupShowGrace, show)
	})
	if err := mygo.App.Run(); err != nil {
		// fatal 会直接 os.Exit，普通 defer 不再有机会执行；先收掉音频引擎。
		app.Close()
		fatal(err)
	}
}

// startupShowOnce 返回只会执行一次 fn 的显示回调。首帧与超时保险丝
// 可能同时到达；Show 虽幂等，但重复激活会抢焦点，这里只放行一次。
func startupShowOnce(shown *atomic.Bool, fn func()) func() {
	return func() {
		if shown.CompareAndSwap(false, true) {
			fn()
		}
	}
}

func configDir() string {
	if d := os.Getenv("QUAVER_CONFIG_DIR"); d != "" {
		return d
	}
	base, err := os.UserConfigDir()
	if err != nil {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, ".config", "quaver-astra")
	}
	return filepath.Join(base, "quaver-astra")
}

func fatal(err error) {
	os.Stderr.WriteString("quaver-astra: " + err.Error() + "\n")
	os.Exit(1)
}
