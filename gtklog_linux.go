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
// 重复刷屏。这里只吞掉这一条（按消息文本精确匹配），其余 Gtk critical 仍原样
// 交给默认处理器，避免掩盖真正的 GTK 错误。
const gtkGetParentCritical = "gtk_widget_get_parent: assertion 'GTK_IS_WIDGET (widget)' failed"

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

// installGTKLogFilter 安装只过滤上述误报的 GLib log handler。必须在 GTK
// 首次输出日志前调用（main 里紧跟崩溃日志安装之后即可）。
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
			if strings.Contains(goCString(message), gtkGetParentCritical) {
				return
			}
			purego.SyscallN(h.defaultHandler, domain, level, message, data)
		})
		const gLogLevelCritical = 1 << 3 // G_LOG_LEVEL_CRITICAL
		purego.SyscallN(h.setLogHandler,
			uintptr(unsafe.Pointer(&gtkLogDomain[0])),
			gLogLevelCritical,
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
