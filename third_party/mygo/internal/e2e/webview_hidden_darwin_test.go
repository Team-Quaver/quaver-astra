//go:build darwin && !ios

package e2e

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/darwin"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestContentWindowWebViewOutOfWindow swaps two web views in one slot of
// native UI, as a mail reader keeps a spare: the one the content does not
// show is out of the window, where WebKit frees its page's graphics and
// caches (#3381), and still loads and runs its page; placed again, it is
// back in the window, visible, and takes clicks.
func TestContentWindowWebViewOutOfWindow(t *testing.T) {
	view := ui.NewSignal[*mygo.WebView](nil)
	w := newWindow(t, mygo.WindowOptions{Title: "Spare web view", Width: 400, Height: 300, Content: ui.View(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
			webViewSlot(view, style.Grow(1))
		})
	})})
	inWindow := func(i int) bool {
		return onMain(func() bool { return darwin.TestWebViewInWindow(w.NativeHandle(), i) })
	}
	visibility := func(v *mygo.WebView) string {
		s, _ := mygo.EvalAs[string](v.Page(), "document.visibilityState")
		return s
	}

	shown, err := w.NewWebView(mygo.WebViewOptions{})
	if err != nil {
		t.Fatal(err)
	}
	spare, err := w.NewWebView(mygo.WebViewOptions{})
	if err != nil {
		t.Fatal(err)
	}
	mygo.RunOnMain(func() { view.Set(shown) })
	shown.Page().LoadHTML(webViewPage, "")
	spare.Page().LoadHTML(webViewPage, "")
	waitForPage(t, shown.Page(), "window.ready")
	// Never placed, the spare loads out of the window.
	waitForPage(t, spare.Page(), "window.ready")
	eventually(t, "the shown web view in the window", func() bool { return inWindow(0) })
	if inWindow(1) {
		t.Error("the spare web view is in the window before the content shows it")
	}
	eventually(t, "the spare's page hidden", func() bool { return visibility(spare) == "hidden" })

	mygo.RunOnMain(func() { view.Set(spare) })
	eventually(t, "the spare in the window", func() bool { return inWindow(1) })
	eventually(t, "the first web view out of the window", func() bool { return !inWindow(0) })
	eventually(t, "the spare's page visible", func() bool { return visibility(spare) == "visible" })
	eventually(t, "the first page hidden", func() bool { return visibility(shown) == "hidden" })
	// Out of the window, its page still runs.
	if n, err := mygo.EvalAs[float64](shown.Page(), "1 + 1"); err != nil || n != 2 {
		t.Errorf("the hidden page evaluated 1 + 1 to %v (%v)", n, err)
	}

	mygo.RunOnMain(func() { view.Set(shown) })
	eventually(t, "the first web view back in the window", func() bool { return inWindow(0) })
	eventually(t, "the spare out of the window", func() bool { return !inWindow(1) })
	eventually(t, "the first page visible again", func() bool { return visibility(shown) == "visible" })
	w.Focus()
	click(w, 200, 150)
	eventually(t, "the click on the page back in the window", func() bool {
		n, _ := mygo.EvalAs[float64](shown.Page(), "window.clicks || 0")
		return n == 1
	})
}
