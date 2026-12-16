package appui

import (
	"image/color"
	"testing"
	"time"
)

// TestCoverRedrawFromGoroutineWaitsForTesterFrame 守住封面异步回调的线程
// 口径：封面加载/挑档在后台协程完成，无窗口的 Tester 里没有主线程，直接
// 调 invalidateAsync 会在视图上下文外写 frame 信号，触发
// 「ui.Column made outside a view」并把测试帧拆坏。回调必须排到 Tester 的
// 下一帧，在 handler 里执行。
func TestCoverRedrawFromGoroutineWaitsForTesterFrame(t *testing.T) {
	app, tester := npTestApp(t, color.RGBA{R: 96, G: 148, B: 210, A: 255})
	tester.Advance(2 * time.Second)
	tester.Frame()
	windowMode(app)
	before := app.frame.Peek()

	done := make(chan struct{})
	go func() {
		defer close(done)
		app.coverRedrawAsync(app.invalidateAsync)()
	}()
	<-done

	if got := app.frame.Peek(); got != before {
		t.Fatalf("后台封面回调在视图线程之外直接重建了视图（frame %d → %d）", before, got)
	}
	tester.Frame()
	if got := app.frame.Peek(); got == before {
		t.Fatal("排到下一帧的后台回填没有在 Tester.Frame 里执行")
	}
}
