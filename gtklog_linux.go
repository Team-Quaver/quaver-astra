//go:build linux

package main

import (
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// GTK 4.24 的 AT-SPI selection 桥在每次 realize 一个 TAB_LIST 角色时，会把
// 任何 GtkAccessible 当成 GtkNotebook 的 tab list（gtkatspiselection.c 的
// IS_NOTEBOOK_TAB_LIST），对它调用 gtk_widget_get_parent。MyGo 原生 UI 的
// accessible 不是 GtkWidget，于是 GTK 打出
//
//	Gtk-CRITICAL: gtk_widget_get_parent: assertion 'GTK_IS_WIDGET (widget)' failed
//
// 这条 critical 不改变任何行为，但设置页/歌手页的 Tabs 每次重新 realize 都会
// 重复刷屏。下面的 isIgnoredGTKLog 按消息文本精确匹配吞掉它，以及右键菜单滑块
// 的负尺寸 warning；其余 Gtk 日志仍原样交给默认处理器，避免掩盖真正的 GTK 错误。
const gtkGetParentCritical = "gtk_widget_get_parent: assertion 'GTK_IS_WIDGET (widget)' failed"

// gtkSliderNegativeMinMarkers 是 GTK 4.24 右键菜单（GtkPopoverMenu）首次
// measure 时，其内部滚动条滑块（CSS 节点名为 slider 的 GtkGizmo）算出负的
// 最小尺寸（实测 -2）后所打 WARNING 的稳定片段。指针地址、方向
// （width/height）与数值每次都变，不能整句匹配；三段同时命中才认定是这一条
// 已知误报，实际日志形如：
//
//	GtkGizmo 0x10899db0 (slider) reported min width -2, but sizes must be >= 0
//
// GTK 一边打这条 warning 一边把负值 clamp 到 0，菜单的显示与交互都正常；
// MyGo 自绘 UI 不创建任何真实 GtkScale/GtkScrollbar/GtkSwitch，这个 slider
// 只可能来自 GtkPopoverMenu 内部的滚动窗口。应用与随仓库分发的框架都改不到
// 预编译 GTK 的 measure 实现，故按既有口径精确吞掉这一条，其余 Gtk 日志仍交
// 默认处理器，避免掩盖真正的 GTK 错误。
var gtkSliderNegativeMinMarkers = []string{
	"(slider)",
	"reported min",
	"but sizes must be >= 0",
}

// isIgnoredGTKLog 报告一条 Gtk 域日志是否是已知、不改变行为的 GTK 4.24
// 误报：AT-SPI 把 TAB_LIST accessible 误当 Notebook tab list 的 critical，
// 以及右键菜单滑块负最小尺寸的 warning。命中返回 true（吞掉）；其余返回
// false，由回调交给默认处理器原样输出。匹配刻意收窄到稳定子串，不按日志
// 级别一刀切，以免掩盖别的控件真正的 measure / accessibility 问题。
func isIgnoredGTKLog(message string) bool {
	if strings.Contains(message, gtkGetParentCritical) {
		return true
	}
	for _, marker := range gtkSliderNegativeMinMarkers {
		if !strings.Contains(message, marker) {
			return false
		}
	}
	return true
}

var (
	gtkLogDomain     = []byte("Gtk\x00")
	gtkLogFilter     gtkLogHandler
	gtkLogFilterOnce sync.Once
)

type gtkLogHandler struct {
	setLogHandler  uintptr
	defaultHandler uintptr
	callback       uintptr
}

// installGTKLogFilter 安装过滤上面列出的两类已知 GTK 误报的 GLib log
// handler：AT-SPI 的 gtk_widget_get_parent critical，与右键菜单滑块负尺寸
// warning。必须在 GTK 首次输出日志前调用（main 里紧跟崩溃日志安装之后即可）。
func installGTKLogFilter() {
	gtkLogFilterOnce.Do(func() {
		lib, err := purego.Dlopen("libglib-2.0.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		fn, err := purego.Dlsym(lib, "g_log_set_handler")
		if err != nil {
			return
		}
		def, err := purego.Dlsym(lib, "g_log_default_handler")
		if err != nil {
			return
		}
		h := &gtkLogFilter
		h.setLogHandler, h.defaultHandler = fn, def
		h.callback = purego.NewCallback(func(domain, level, message, data uintptr) {
			if isIgnoredGTKLog(goCString(message)) {
				return
			}
			purego.SyscallN(h.defaultHandler, domain, level, message, data)
		})
		// 同时接管 CRITICAL 与 WARNING：前者过滤 AT-SPI 误报，后者过滤
		// GtkPopoverMenu 滑块负尺寸误报。未命中的日志仍转发默认处理器。
		const (
			gLogLevelCritical = 1 << 3 // G_LOG_LEVEL_CRITICAL
			gLogLevelWarning  = 1 << 4 // G_LOG_LEVEL_WARNING
		)
		purego.SyscallN(h.setLogHandler,
			uintptr(unsafe.Pointer(&gtkLogDomain[0])),
			gLogLevelCritical|gLogLevelWarning,
			h.callback,
			0,
		)
	})
}

// goCString 读取 GLib 传入的 NUL 结尾 C 字符串；日志消息是 UTF-8，但这里
// 只用于匹配 ASCII 子串，不关心非法字节。
func goCString(p uintptr) string {
	if p == 0 {
		return ""
	}
	// 先取地址再解引用，避免 go vet 把 uintptr→unsafe.Pointer 当成误用。
	base := *(*unsafe.Pointer)(unsafe.Pointer(&p))
	if base == nil {
		return ""
	}
	var n int
	for *(*byte)(unsafe.Add(base, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(base), n))
}
