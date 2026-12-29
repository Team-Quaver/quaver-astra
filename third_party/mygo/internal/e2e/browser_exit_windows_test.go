//go:build windows && (amd64 || arm64)

package e2e

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestBrowserExit kills WebView2's browser process, which the app's pages
// share: each page tells that it is gone, and Reload or a navigation shows
// it again, as it was set up. A page that was still to come comes by itself.
// The helper runs in a user data folder of its own, so that the process
// killed is not that of the test process's pages.
func TestBrowserExit(t *testing.T) {
	// Not t.TempDir: see TestCookieViewReleased.
	folder, err := os.MkdirTemp("", "mygo-browser-exit-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		wait.Until(t, "WebView2's browser processes to let go of "+folder, func() bool { return os.RemoveAll(folder) == nil })
	})
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), "MYGO_E2E_BROWSER_EXIT=1", "WEBVIEW2_USER_DATA_FOLDER="+folder)
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "browser exit: recovered\n") {
		t.Errorf("exit: %v, output %q", err, out)
	}
}

// browserExitApp is the helper process of TestBrowserExit.
func browserExitApp() {
	mygo.App.WhenReady(func() {
		var frames atomic.Int32
		view := ui.NewSignal[*mygo.WebView](nil)
		host := mygo.NewWindow(mygo.WindowOptions{Title: "Web view", Width: 300, Height: 200, Content: ui.View(func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(countFrames(&frames)).Children(func() {
				webViewSlot(view, style.Of(style.Width(style.Fill), style.Height(style.Fill)))
			})
		})})
		go func() {
			defer mygo.App.Quit()
			if !wait.Poll(func() bool { return frames.Load() > 0 }) {
				fmt.Println("browser exit: the window drew no frame")
				return
			}
			if err := browserExits(host, view); err != nil {
				fmt.Println("browser exit:", err)
				return
			}
			fmt.Println("browser exit: recovered")
		}()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

// exitPage is a page of browserExits, and how often its process went.
type exitPage struct {
	*mygo.Page
	name string
	gone atomic.Int32
}

func newExitPage(name string, p *mygo.Page) *exitPage {
	e := &exitPage{Page: p, name: name}
	p.OnRenderProcessGone(func(reason string) {
		if reason == "browser-exited" {
			e.gone.Add(1)
		}
	})
	return e
}

// shows waits for the page to answer code with want.
func (p *exitPage) shows(code string, want any) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute) // only a hang meets it
	defer cancel()
	var got any
	var err error
	if !wait.Poll(func() bool { got, err = p.EvalContext(ctx, code); return err == nil && got == want }) {
		return fmt.Errorf("%s: %s is %v (%v), not %v", p.name, code, got, err, want)
	}
	return nil
}

func browserExits(host *mygo.Window, view *ui.Signal[*mygo.WebView]) error {
	kill := func(pid int) error {
		p, err := os.FindProcess(pid)
		if err != nil {
			return err
		}
		defer p.Release()
		return p.Kill()
	}

	// The hidden web view of the cookie calls, which a session cookie
	// keeps, before any page shows.
	c := mygo.Cookie{Name: "mygo-browser-exit", Value: "kept", Domain: "mygo-browser-exit.test"}
	if err := mygo.Cookies.Set(c); err != nil {
		return fmt.Errorf("Set: %w", err)
	}
	procs := webViewProcesses()
	if len(procs) == 0 {
		return errors.New("no process of WebView2's runs after Set")
	}
	if err := kill(procs[0]); err != nil { // the app's child, the browser process
		return err
	}
	var err error
	if !wait.Poll(func() bool {
		_, err = mygo.Cookies.List(mygo.CookieFilter{Name: c.Name})
		return err == nil && !slices.Contains(webViewProcesses(), procs[0])
	}) {
		return fmt.Errorf("List after the browser process went: %w", err)
	}

	asked, answer := make(chan struct{}, 8), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/late" {
			asked <- struct{}{}
			<-answer
		}
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, "<!doctype html><title>Page</title><p>"+r.URL.Path)
	}))
	defer srv.Close()

	open := func(name string, o mygo.PageOptions) *exitPage {
		var w *mygo.Window
		mygo.RunOnMain(func() {
			w = mygo.NewWindow(mygo.WindowOptions{Title: name, Width: 300, Height: 200, Page: o})
		})
		return newExitPage(name, w.Page())
	}
	page := open("page", mygo.PageOptions{PreloadScript: "window.preloaded = true"})
	html := open("document", mygo.PageOptions{ZoomFactor: 1.5})
	html.SetZoomFactor(2)
	wv, err := host.NewWebView(mygo.WebViewOptions{})
	if err != nil {
		return err
	}
	setOnMain(view, wv)
	embedded := newExitPage("web view", wv.Page())
	all := []*exitPage{page, html, embedded}
	shown := func() error {
		return errors.Join(
			page.shows("location.pathname + window.preloaded", "/page/movedtrue"),
			html.shows("document.body.textContent", "A document"),
			embedded.shows("document.body.textContent", "/embedded"))
	}

	page.LoadURL(srv.URL + "/page")
	html.LoadHTML("<!doctype html><p>A document", "")
	embedded.LoadURL(srv.URL + "/embedded")
	if err := page.shows("document.body.textContent", "/page"); err != nil {
		return err
	}
	page.Eval(`history.pushState(null, "", "/page/moved")`)
	if err := shown(); err != nil {
		return err
	}
	// On ARM64 the zoom is the document's own (putZoom).
	const zoom = "devicePixelRatio * (document.documentElement.style.zoom || 1)"
	ratio, err := mygo.EvalAs[float64](page.Page, zoom)
	if err != nil {
		return err
	}
	if err := html.shows(zoom, ratio*2); err != nil {
		return err
	}

	// exits kills the browser process, and waits for every page to tell.
	exits := func(n int32) error {
		if err := kill(page.ProcessID()); err != nil {
			return err
		}
		for _, p := range all {
			if !wait.Poll(func() bool { return p.gone.Load() == n }) {
				return fmt.Errorf("%s: told %d times that it was gone, not %d", p.name, p.gone.Load(), n)
			}
			if _, err := p.Eval("1"); err == nil {
				return fmt.Errorf("%s: answers without a process", p.name)
			}
		}
		return nil
	}
	if err := exits(1); err != nil {
		return err
	}
	if got, want := page.URL(), srv.URL+"/page/moved"; got != want {
		return fmt.Errorf("the page that is gone is at %q, not %q", got, want)
	}
	page.SetZoomFactor(2)
	page.SetUserAgent("mygo-browser-exit")
	for _, p := range all {
		p.Reload()
	}
	if err := shown(); err != nil {
		return fmt.Errorf("after Reload: %w", err)
	}
	if err := errors.Join(
		html.shows(zoom, ratio*2),
		page.shows(zoom, ratio*2),
		page.shows("navigator.userAgent", "mygo-browser-exit"),
	); err != nil {
		return err
	}
	// The document is still the page's, for its next reload.
	html.Eval("document.body.textContent = 'Changed'")
	html.Reload()
	if err := html.shows("document.body.textContent", "A document"); err != nil {
		return fmt.Errorf("after another Reload: %w", err)
	}

	// Navigations bring the pages back too.
	if err := exits(2); err != nil {
		return err
	}
	page.LoadURL(srv.URL + "/page/moved")
	html.LoadHTML("<!doctype html><p>A document", "")
	embedded.LoadURL(srv.URL + "/embedded")
	if err := shown(); err != nil {
		return fmt.Errorf("after a navigation: %w", err)
	}

	// A page yet to come does without the app's help.
	late := open("late page", mygo.PageOptions{})
	late.LoadURL(srv.URL + "/late")
	<-asked
	if err := exits(3); err != nil {
		return err
	}
	close(answer)
	if err := late.shows("document.body.textContent", "/late"); err != nil {
		return err
	}
	if n := late.gone.Load(); n != 0 {
		return fmt.Errorf("the page yet to come told %d times that it was gone", n)
	}
	return nil
}
