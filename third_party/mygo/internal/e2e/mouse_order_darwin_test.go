//go:build darwin && !ios

package e2e

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/darwin"
)

// TestWebViewMouseEventsStayOrderedWithAsyncIME checks that when an async
// NSTextInputContext (like a CJK input method on macOS) completes mouseUp
// before mouseDown — as happens on a fast trackpad tap-to-click (#3951) —
// the page still receives mousedown, mouseup, and click in order.
func TestWebViewMouseEventsStayOrderedWithAsyncIME(t *testing.T) {
	w := newWindow(t, mygo.WindowOptions{X: 120, Y: 120, Width: 360, Height: 260})
	w.Page().LoadHTML(`<body style="margin:0">
		<input id="field" style="width:200px;height:120px;border:0;display:block">
		<script>
			window.events = [];
			for (const type of ['mousedown', 'mouseup', 'click']) {
				document.addEventListener(type, e => window.events.push(e.type));
			}
		</script>
	</body>`, "")
	waitFor(t, w, "document.getElementById('field')")
	w.Focus()
	eventually(t, "window focused", w.IsFocused)
	waitOnScreen(w)

	h := w.NativeHandle()
	var ctx *darwin.TestDeferredInputContext
	mygo.RunOnMain(func() { ctx = darwin.TestDeferWebViewInputContext(h) })
	if ctx == nil {
		t.Fatal("failed to install deferred input context")
	}
	defer func() { mygo.RunOnMain(func() { ctx.Restore() }) }()

	// Click sends mouseDown and mouseUp back to back, like a light trackpad tap.
	mygo.RunOnMain(func() { darwin.TestClick(h, 50, 50) })

	var pending int
	mygo.RunOnMain(func() { pending = ctx.Pending() })
	if pending != 2 {
		t.Fatalf("deferred input context saw %d events, want 2", pending)
	}

	// Complete mouseUp (index 1) before mouseDown (index 0): nothing may reach
	// the page until mouseDown completes.
	mygo.RunOnMain(func() { ctx.Complete(1, false) })
	got, err := w.Page().Eval("window.events.join(',')")
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Fatalf("page events after out-of-order mouseUp = %q, want empty", got)
	}

	// Now complete mouseDown (index 0): the page receives mousedown, mouseup, click.
	mygo.RunOnMain(func() { ctx.Complete(0, false) })
	waitFor(t, w, "window.events.join(',') === 'mousedown,mouseup,click'")

	// Also verify that if inputContext disappears between mouseDown and mouseUp
	// while mouseDown is still pending, mouseUp waits behind mouseDown.
	if _, err := w.Page().Eval("window.events = []"); err != nil {
		t.Fatal(err)
	}
	mygo.RunOnMain(func() {
		darwin.TestAppPress(h, 100, 50, true)
		ctx.SetHidden(true)
		darwin.TestAppPress(h, 100, 50, false)
	})
	mygo.RunOnMain(func() { pending = ctx.Pending() })
	if pending != 3 {
		t.Fatalf("deferred input context saw %d events, want 3", pending)
	}
	got, err = w.Page().Eval("window.events.join(',')")
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Fatalf("page events while mouseDown pending and mouseUp had nil inputContext = %q, want empty", got)
	}
	mygo.RunOnMain(func() { ctx.Complete(2, false) })
	waitFor(t, w, "window.events.join(',') === 'mousedown,mouseup,click'")
}
