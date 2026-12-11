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

// gdkDuplicatePresentedWarning 是 GTK 4.24 起 GdkFrameClock 收到同一帧的
// 两份不同展示时间时打的 warning（gdk/gdkframetimings.c 的 g_warning_once，
// 只在 4.24 及以后存在）：
//
//	Duplicate call to gdk_frame_timings_presented() with different values: presentation time is 12.165ms off from expected
//
// GTK 自己的注释写明重复上报是允许的（duplicate calls are allowed），只是
// 两次数值不一致时提醒一句，先到的一份照旧保留，绘制与交互都不受影响；
// g_warning_once 也保证一个进程最多打一次。MyGo 自绘的 Wayland 曲面提交
// 路径改不到预编译 Gtk 的 presentation 记账，故按同一口径精确吞掉。
const gdkDuplicatePresentedWarning = "Duplicate call to gdk_frame_timings_presented() with different values: presentation time is"

// isIgnoredGDKLog 报告一条 Gdk 域日志是否是上面那条 presentation 记账提示。
// 只认这一句；Gdk 的其它 warning（曲面/输入/剪贴板）照常输出。
func isIgnoredGDKLog(message string) bool {
	return strings.Contains(message, gdkDuplicatePresentedWarning)
}

// glibLogIgnored 按日志域分派已知误报：Gtk 与 Gdk 各有一份收窄的匹配表，
// 其它域（GLib、应用自己的域）一律放行。
func glibLogIgnored(domain, message string) bool {
	switch domain {
	case "Gtk":
		return isIgnoredGTKLog(message)
	case "Gdk":
		return isIgnoredGDKLog(message)
	}
	return false
}

var (
	gtkLogDomain     = []byte("Gtk\x00")
	gdkLogDomain     = []byte("Gdk\x00")
	gtkLogFilter     gtkLogFilterState
	gtkLogFilterOnce sync.Once
)

// gLogField 镜像 GLib 的 GLogField：key 是字段名，value 指向值，length 是
// 字节数；length 小于 0 表示 value 是 NUL 结尾的字符串。
type gLogField struct {
	key    uintptr
	value  uintptr
	length int
}

// gLogWriterHandled 是 G_LOG_WRITER_HANDLED：writer 要么写成功，要么是
// 有意丢弃。未命中过滤的消息返回默认 writer 的结果，保持原样输出。
const gLogWriterHandled = 1

type gtkLogFilterState struct {
	setLogHandler  uintptr
	defaultHandler uintptr
	handlerCB      uintptr
	setWriter      uintptr
	defaultWriter  uintptr
	writerCB       uintptr
}

// installGTKLogFilter 安装过滤上面列出的已知 GTK/GDK 误报的 GLib log
// handler 与 writer：AT-SPI 的 gtk_widget_get_parent critical、右键菜单
// 滑块负尺寸 warning，以及 GTK 4.24 的重复 presentation 记账 warning。
// 必须在 GTK 首次输出日志前调用（main 里紧跟崩溃日志安装之后即可）。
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
		h.handlerCB = purego.NewCallback(func(domain, level, message, data uintptr) {
			if glibLogIgnored(goCString(domain), goCString(message)) {
				return
			}
			purego.SyscallN(h.defaultHandler, domain, level, message, data)
		})
		// 同时接管 CRITICAL 与 WARNING：前者过滤 AT-SPI 误报，后者过滤
		// GtkPopoverMenu 滑块负尺寸与 Gdk presentation 记账误报。未命中
		// 的日志仍转发默认处理器。两个域各注册一次。
		const (
			gLogLevelCritical = 1 << 3 // G_LOG_LEVEL_CRITICAL
			gLogLevelWarning  = 1 << 4 // G_LOG_LEVEL_WARNING
		)
		for _, dom := range [][]byte{gtkLogDomain, gdkLogDomain} {
			purego.SyscallN(h.setLogHandler,
				uintptr(unsafe.Pointer(&dom[0])),
				gLogLevelCritical|gLogLevelWarning,
				h.handlerCB,
				0,
			)
		}

		// GTK 4 的这两类消息是用 g_log_structured 打出来的：结构化日志
		// 绕过上面 g_log_set_handler 的 legacy 处理器，直接交给默认
		// writer（g_log_writer_default）。所以还要装一个 writer，在消息
		// 进默认 writer 之前按同一套规则拦下来；未命中的照原样转发。
		setWriter, err := purego.Dlsym(lib, "g_log_set_writer_func")
		if err != nil {
			return
		}
		defWriter, err := purego.Dlsym(lib, "g_log_writer_default")
		if err != nil {
			return
		}
		h.setWriter, h.defaultWriter = setWriter, defWriter
		h.writerCB = purego.NewCallback(func(level, fields, n, userData uintptr) uintptr {
			if gtkLogFieldsIgnored(fields, n) {
				return gLogWriterHandled
			}
			out, _, _ := purego.SyscallN(h.defaultWriter, level, fields, n, userData)
			return out
		})
		// g_log_set_writer_func 没有返回旧 writer 的接口，GLib 也只允许
		// 一个 writer；应用与 MyGo 都没装过，这里直接接管，未命中的日志
		// 交给 g_log_writer_default，输出与没装时一致。
		purego.SyscallN(h.setWriter, h.writerCB, 0, 0)
	})
}

// gtkLogFieldsIgnored 报告一条结构化日志是否属于已知误报：只有 Gtk 或 Gdk
// 域的 MESSAGE 命中 glibLogIgnored 才算。其它域（包括应用自己的日志）一律
// 不碰。
func gtkLogFieldsIgnored(fields, n uintptr) bool {
	if fields == 0 || n == 0 {
		return false
	}
	// 先取地址再解引用，避免 go vet 把 uintptr→unsafe.Pointer 当成误用。
	base := *(*unsafe.Pointer)(unsafe.Pointer(&fields))
	arr := unsafe.Slice((*gLogField)(base), int(n))
	domain, hasDomain := "", false
	message, hasMessage := "", false
	for i := range arr {
		switch goCString(arr[i].key) {
		case "GLIB_DOMAIN":
			domain, hasDomain = gLogFieldValue(&arr[i]), true
		case "MESSAGE":
			message, hasMessage = gLogFieldValue(&arr[i]), true
		}
	}
	return hasDomain && hasMessage && glibLogIgnored(domain, message)
}

// gLogFieldValue 读一个 GLogField 的值。GLib 的字符串字段通常是 NUL 结尾
// （length 为 -1），也可能带明确长度，两种都处理。
func gLogFieldValue(f *gLogField) string {
	if f.value == 0 {
		return ""
	}
	base := *(*unsafe.Pointer)(unsafe.Pointer(&f.value))
	if base == nil {
		return ""
	}
	if f.length >= 0 {
		return string(unsafe.Slice((*byte)(base), f.length))
	}
	var n int
	for *(*byte)(unsafe.Add(base, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(base), n))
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
