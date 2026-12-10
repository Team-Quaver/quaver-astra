//go:build linux

package main

import "testing"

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
