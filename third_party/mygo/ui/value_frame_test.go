package ui_test

import (
	"fmt"
	"runtime"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// labelsView is a column of 1000 labels, none virtualized.
func labelsView() func() {
	labels := make([]string, 1000)
	for i := range labels {
		labels[i] = fmt.Sprintf("Item %d", i)
	}
	return func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			for _, label := range labels {
				ui.Text(label).Style(style.FontSize(12), style.Padding(1, 2))
			}
		})
	}
}

// BenchmarkValueFrame runs frames of 1000 labels where nothing changed.
func BenchmarkValueFrame(b *testing.B) {
	tt := ui.NewTester(labelsView(), 300, 600)
	for range 10 {
		tt.Frame()
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		tt.Frame()
	}
}

// TestValueFrameRetainedHeap logs the Go heap a window of 1000 labels
// keeps once warmed, after another such window was made and let go.
func TestValueFrameRetainedHeap(t *testing.T) {
	view := labelsView()
	warm := ui.NewTester(view, 300, 600)
	for range 10 {
		warm.Frame()
	}
	runtime.KeepAlive(warm)
	warm = nil
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	tt := ui.NewTester(view, 300, 600)
	for range 10 {
		tt.Frame()
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	t.Logf("retained Go heap for the warmed 1000-label view: %d bytes", int64(after.HeapAlloc)-int64(before.HeapAlloc))
	runtime.KeepAlive(tt)
}
