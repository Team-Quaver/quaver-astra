//go:build linux

package main

import (
	"io"
	"os"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

func TestIsIgnoredGTKLog(t *testing.T) {
	// 用户实际遇到的日志（red.0w0.quaver-astra，GTK 4.24.2）：右键歌单 /
	// NP 页开关弹出原生 GtkPopoverMenu 时，内部滑块 gizmo measure 出负的
	// 最小尺寸。地址、方向与数值每次都变，这里一并覆盖。
	const realWidth = "(red.0w0.quaver-astra:232796): Gtk-WARNING **: 22:13:13.383: " +
		"GtkGizmo 0x10899db0 (slider) reported min width -2, but sizes must be >= 0"
	const realHeight = "(red.0w0.quaver-astra:232796): Gtk-WARNING **: 22:13:13.383: " +
		"GtkGizmo 0x108b0420 (slider) reported min height -2, but sizes must be >= 0"

	tests := []struct {
		name string
		msg  string
		want bool
	}{
		{"实际 width 警告", realWidth, true},
		{"实际 height 警告", realHeight, true},
		{"地址与数值变化仍命中", "GtkGizmo 0xdeadbeef (slider) reported min width -1, but sizes must be >= 0", true},
		{"原有 AT-SPI critical", gtkGetParentCritical, true},

		// 以下不得吞：匹配必须收窄到这一类已知误报，不能按级别或单个词一刀切。
		{"空消息", "", false},
		{"无关 Gtk-WARNING", "GtkLabel 0x1 (label) reported min width 5, but sizes must be >= 0", false},
		{"别的 gizmo 名不命中", "GtkGizmo 0x1 (gizmo) reported min width -2, but sizes must be >= 0", false},
		{"缺 slider 片段", "GtkGizmo 0x1 reported min width -2, but sizes must be >= 0", false},
		{"缺 reported min 片段", "GtkGizmo 0x1 (slider) min width -2, but sizes must be >= 0", false},
		{"natural 小于 min 的另一条警告不吞",
			"GtkGizmo 0x1 (slider) reported min width -2 and natural width -5 in measure() with for_size=10; natural size must be >= min size", false},
		{"普通 critical 不吞", "Gtk-CRITICAL: gtk_widget_show: assertion 'GTK_IS_WIDGET (widget)' failed", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isIgnoredGTKLog(tt.msg); got != tt.want {
				t.Fatalf("isIgnoredGTKLog(%q) = %v, want %v", tt.msg, got, tt.want)
			}
		})
	}
}

// TestIsIgnoredGDKLog 守 Gdk 域的匹配：只吞 GTK 4.24 重复 presentation
// 记账这一条，别的 Gdk warning 照常输出。
func TestIsIgnoredGDKLog(t *testing.T) {
	// 用户实际遇到的日志（red.0w0.quaver-astra，GTK 4.24.2）：同一帧收到
	// 两份不同展示时间的 feedback 时 GTK 打的一次性 warning。
	const realMsg = "Duplicate call to gdk_frame_timings_presented() with different values: " +
		"presentation time is 12.165ms off from expected"

	tests := []struct {
		name string
		msg  string
		want bool
	}{
		{"实际 warning", realMsg, true},
		{"数值与符号变化仍命中",
			"Duplicate call to gdk_frame_timings_presented() with different values: presentation time is -3.5ms off from expected", true},

		// 以下不得吞：Gdk 的其它 warning 都是真实问题，不能按域一刀切。
		{"submitted 那条不吞",
			"Duplicate call to gdk_frame_timings_submitted() with different values.", false},
		{"别的 Gdk warning 不吞",
			"Gdk-WARNING: gdk_surface_show: assertion 'GDK_IS_SURFACE (surface)' failed", false},
		{"只差前缀不吞",
			"Duplicate call to gdk_frame_timings_presented() with same values", false},
		{"空消息", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isIgnoredGDKLog(tt.msg); got != tt.want {
				t.Fatalf("isIgnoredGDKLog(%q) = %v, want %v", tt.msg, got, tt.want)
			}
		})
	}
}

// TestIgnoredGlibLogDispatch 守按域分派：Gtk 与 Gdk 各认各的，别的域一律
// 放行，避免把应用自己的日志（域为空）也吞掉。
func TestIgnoredGlibLogDispatch(t *testing.T) {
	const gdkMsg = "Duplicate call to gdk_frame_timings_presented() with different values: " +
		"presentation time is 1.0ms off from expected"
	cases := []struct {
		domain, message string
		want            bool
	}{
		{"Gtk", gtkGetParentCritical, true},
		{"Gdk", gdkMsg, true},
		{"Gtk", gdkMsg, false},
		{"Gdk", gtkGetParentCritical, false},
		{"GLib", gdkMsg, false},
		{"", gdkMsg, false},
	}
	for _, c := range cases {
		t.Run(c.domain+"/"+c.message[:8], func(t *testing.T) {
			if got := glibLogIgnored(c.domain, c.message); got != c.want {
				t.Fatalf("glibLogIgnored(%q, %q) = %v, want %v", c.domain, c.message, got, c.want)
			}
		})
	}
}

// glogTestField 造一条测试用的结构化日志字段。length < 0 表示值以 NUL
// 结尾（GLib 的常见形态），>= 0 表示给定了明确长度。
type glogTestField struct {
	key    string
	value  string
	length int
}

// testFieldKeep 让字段的 key/value 字节与数组活到测试结束：gLogField 里
// 存的是 uintptr，GC 不会跟着它保活，必须自己留着。
var (
	testFieldKeep  [][]byte
	testFieldArray [][]gLogField
)

// glogTestFields 把字段建成 GLib 的 GLogField 数组，返回数组地址与长度。
func glogTestFields(t *testing.T, in []glogTestField) (uintptr, uintptr) {
	t.Helper()
	arr := make([]gLogField, len(in))
	for i, f := range in {
		var k, v []byte
		if f.length >= 0 {
			k, v = []byte(f.key), []byte(f.value)
		} else {
			k, v = append([]byte(f.key), 0), append([]byte(f.value), 0)
		}
		testFieldKeep = append(testFieldKeep, k, v)
		arr[i] = gLogField{key: uintptr(unsafe.Pointer(&k[0])), value: uintptr(unsafe.Pointer(&v[0])), length: f.length}
	}
	testFieldArray = append(testFieldArray, arr)
	return uintptr(unsafe.Pointer(&arr[0])), uintptr(len(arr))
}

// TestGTKLogFieldsIgnored 守 writer 的判定：结构化日志只有在 Gtk 或 Gdk
// 域、MESSAGE 命中已知误报时才吞，别的域、别的消息一律放行。
func TestGTKLogFieldsIgnored(t *testing.T) {
	const sliderMsg = "GtkGizmo 0x10899db0 (slider) reported min width -2, but sizes must be >= 0"
	const gdkMsg = "Duplicate call to gdk_frame_timings_presented() with different values: " +
		"presentation time is 12.165ms off from expected"
	cases := []struct {
		name   string
		fields []glogTestField
		want   bool
	}{
		{"Gtk 域滑块负尺寸", []glogTestField{
			{"GLIB_DOMAIN", "Gtk", -1},
			{"MESSAGE", sliderMsg, -1},
		}, true},
		{"Gtk 域 AT-SPI critical", []glogTestField{
			{"GLIB_DOMAIN", "Gtk", -1},
			{"MESSAGE", gtkGetParentCritical, -1},
		}, true},
		{"Gdk 域重复 presentation", []glogTestField{
			{"GLIB_DOMAIN", "Gdk", -1},
			{"MESSAGE", gdkMsg, -1},
		}, true},
		{"Gdk 域别的 warning 不吞", []glogTestField{
			{"GLIB_DOMAIN", "Gdk", -1},
			{"MESSAGE", "gdk_surface_show: assertion 'GDK_IS_SURFACE (surface)' failed", -1},
		}, false},
		{"别的域不吞", []glogTestField{
			{"GLIB_DOMAIN", "GLib", -1},
			{"MESSAGE", sliderMsg, -1},
		}, false},
		{"没有 GLIB_DOMAIN 不吞", []glogTestField{
			{"MESSAGE", sliderMsg, -1},
		}, false},
		{"Gtk 域无关消息不吞", []glogTestField{
			{"GLIB_DOMAIN", "Gtk", -1},
			{"MESSAGE", "GtkLabel 0x1 (label) reported min width 5, but sizes must be >= 0", -1},
		}, false},
		{"明确长度而非 NUL 结尾也认", []glogTestField{
			{"GLIB_DOMAIN", "Gtk", len("Gtk")},
			{"MESSAGE", sliderMsg, len(sliderMsg)},
		}, true},
	}
	// 字段顺序在 GLib 里不固定：domain 放后面也要认。
	cases = append(cases, struct {
		name   string
		fields []glogTestField
		want   bool
	}{"字段顺序无关", []glogTestField{
		{"MESSAGE", sliderMsg, -1},
		{"GLIB_DOMAIN", "Gtk", -1},
	}, true})

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fields, n := glogTestFields(t, c.fields)
			if got := gtkLogFieldsIgnored(fields, n); got != c.want {
				t.Fatalf("gtkLogFieldsIgnored = %v, want %v", got, c.want)
			}
		})
	}

	if gtkLogFieldsIgnored(0, 0) {
		t.Fatal("空字段数组应放行")
	}
}

// TestInstallGTKLogFilterWiresWriter 确认过滤真的装到了 GLib 的 writer
// 上：gtklog_linux.go 的注释里说 structured 日志绕过 legacy handler，只装
// handler 会像之前那样漏掉 GTK 4 的滑块 warning。
func TestInstallGTKLogFilterWiresWriter(t *testing.T) {
	installGTKLogFilter()
	if gtkLogFilter.handlerCB == 0 || gtkLogFilter.setLogHandler == 0 || gtkLogFilter.defaultHandler == 0 {
		t.Fatalf("legacy handler 没装好：callback=%#x set=%#x default=%#x",
			gtkLogFilter.handlerCB, gtkLogFilter.setLogHandler, gtkLogFilter.defaultHandler)
	}
	if gtkLogFilter.writerCB == 0 || gtkLogFilter.setWriter == 0 || gtkLogFilter.defaultWriter == 0 {
		t.Fatalf("writer 没装上：callback=%#x set=%#x default=%#x",
			gtkLogFilter.writerCB, gtkLogFilter.setWriter, gtkLogFilter.defaultWriter)
	}
}

// captureStderr 把进程的 stderr 接到管道上执行 fn，返回期间写出的内容。
// GLib 的默认 writer 与 legacy handler 都直接用 write(2) 写 stderr，测的是
// 真实 fd，所以不能换成 bytes.Buffer。
func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	old, err := unix.Dup(2)
	if err != nil {
		t.Fatal(err)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := unix.Dup3(int(w.Fd()), 2, 0); err != nil {
		t.Fatal(err)
	}
	restored := false
	defer func() {
		if restored {
			return
		}
		_ = unix.Dup3(old, 2, 0)
		_ = unix.Close(old)
		_ = w.Close()
		_ = r.Close()
	}()

	fn()

	if err := unix.Dup3(old, 2, 0); err != nil {
		t.Fatal(err)
	}
	restored = true
	if err := unix.Close(old); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// TestInstalledWriterDropsGTKSliderWarning 端到端验证：装好的 writer 必须
// 让 GTK 4 那种结构化日志里的滑块 warning 真的不出现在 stderr 上，而同一
// 域的其它 warning 照常输出。用一次真实的 g_log_structured 调用模拟 GTK，
// 不依赖图形环境。
func TestInstalledWriterDropsGTKSliderWarning(t *testing.T) {
	installGTKLogFilter()
	lib, err := purego.Dlopen("libglib-2.0.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Skipf("没有 libglib: %v", err)
	}
	structured, err := purego.Dlsym(lib, "g_log_structured")
	if err != nil {
		t.Skipf("没有 g_log_structured: %v", err)
	}

	const (
		gLogLevelWarning = 1 << 4
		sliderMsg        = "GtkGizmo 0x10899db0 (slider) reported min width -2, but sizes must be >= 0"
		controlMsg       = "structured control message"
	)
	domain := append([]byte("Gtk"), 0)
	key := append([]byte("MESSAGE"), 0)
	call := func(msg string) {
		v := append([]byte(msg), 0)
		purego.SyscallN(structured,
			uintptr(unsafe.Pointer(&domain[0])),
			uintptr(gLogLevelWarning),
			uintptr(unsafe.Pointer(&key[0])),
			uintptr(unsafe.Pointer(&v[0])),
			0, // 可变参数以 NULL 结尾
		)
		runtime.KeepAlive(domain)
		runtime.KeepAlive(key)
		runtime.KeepAlive(v)
	}

	got := captureStderr(t, func() {
		call(sliderMsg)
		call(controlMsg)
	})
	if strings.Contains(got, "reported min") {
		t.Fatalf("滑块 warning 仍写到了 stderr：%q", got)
	}
	if !strings.Contains(got, controlMsg) {
		t.Fatalf("同域的普通 warning 被误吞或没写出来：%q", got)
	}
}

// TestInstalledHandlerDropsGdkDuplicatePresented 端到端验证 legacy handler
// 装到了 Gdk 域：那条重复 presentation 的 warning 不出现在 stderr 上，同域
// 其它 warning 照常输出。GDK 的 warning 走 g_log（非结构化），只测 writer
// 会漏掉这条。
func TestInstalledHandlerDropsGdkDuplicatePresented(t *testing.T) {
	installGTKLogFilter()
	lib, err := purego.Dlopen("libglib-2.0.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Skipf("没有 libglib: %v", err)
	}
	glog, err := purego.Dlsym(lib, "g_log")
	if err != nil {
		t.Skipf("没有 g_log: %v", err)
	}

	const (
		gLogLevelWarning = 1 << 4
		duplicateMsg     = "Duplicate call to gdk_frame_timings_presented() with different values: " +
			"presentation time is 12.165ms off from expected"
		// 用 ASCII：GLib 默认 writer 会按 locale 字符集转码 stderr，C locale 下
		// 中文会被替换成 '?'，断言就会随环境误报。
		controlMsg = "Gdk domain plain warning"
	)
	domain := append([]byte("Gdk"), 0)
	format := append([]byte("%s"), 0)
	call := func(msg string) {
		v := append([]byte(msg), 0)
		purego.SyscallN(glog,
			uintptr(unsafe.Pointer(&domain[0])),
			uintptr(gLogLevelWarning),
			uintptr(unsafe.Pointer(&format[0])),
			uintptr(unsafe.Pointer(&v[0])),
		)
		runtime.KeepAlive(domain)
		runtime.KeepAlive(format)
		runtime.KeepAlive(v)
	}

	got := captureStderr(t, func() {
		call(duplicateMsg)
		call(controlMsg)
	})
	if strings.Contains(got, "Duplicate call to gdk_frame_timings_presented") {
		t.Fatalf("重复 presentation warning 仍写到了 stderr：%q", got)
	}
	if !strings.Contains(got, controlMsg) {
		t.Fatalf("Gdk 域普通 warning 被误吞或没写出来：%q", got)
	}
}
