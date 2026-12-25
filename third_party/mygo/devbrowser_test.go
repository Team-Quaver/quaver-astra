//go:build mygo_devbrowser && !js

package mygo

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/egoist/mygo/internal/bridge"
	"github.com/egoist/mygo/internal/wait"
)

// These tests run with the tag of `mygo dev`'s builds:
//
//	go test -tags mygo_devbrowser -run DevBrowser .

// devBrowserServer serves browser tabs for the duration of t.
func devBrowserServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(devBrowserHandler())
	t.Cleanup(func() {
		srv.Close()
		devBrowser.Lock()
		tabs := devBrowser.tabs
		devBrowser.tabs = nil
		devBrowser.Unlock()
		for secret, tab := range tabs {
			endTab(secret, tab)
		}
	})
	return srv
}

// withFrontend serves fsys as the frontend for the duration of t.
func withFrontend(t *testing.T, fsys fstest.MapFS) {
	t.Helper()
	frontend.Lock()
	prev := frontend.fsys
	frontend.fsys = fsys
	frontend.Unlock()
	t.Cleanup(func() { SetFrontend(prev) })
}

// testTab is a browser tab: the session its bridge started, and the
// messages it heard.
type testTab struct {
	t      *testing.T
	srv    *httptest.Server
	cfg    bridge.Config
	cancel context.CancelFunc
	closed chan struct{}

	mu   sync.Mutex
	msgs []map[string]any
	seen chan struct{}
}

// openTab loads the bridge and connects to the tab's events, as a page
// does.
func openTab(t *testing.T, srv *httptest.Server) *testTab {
	t.Helper()
	res, err := http.Get(srv.URL + devBrowserPath + "bridge.js")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	m := regexp.MustCompile(`\}\)\((\{.*\})\);`).FindSubmatch(b)
	if m == nil {
		t.Fatalf("no bridge configuration in %.200q", b)
	}
	tab := &testTab{t: t, srv: srv, closed: make(chan struct{}), seen: make(chan struct{}, 1)}
	if err := json.Unmarshal(m[1], &tab.cfg); err != nil {
		t.Fatal(err)
	}
	if tab.cfg.Endpoint != devBrowserPath || tab.cfg.Secret == "" {
		t.Fatalf("bridge configuration %+v", tab.cfg)
	}
	if !bytes.Contains(b, []byte("__mygo")) {
		t.Fatal("bridge.js holds no bridge")
	}
	ctx, cancel := context.WithCancel(context.Background())
	tab.cancel = cancel
	req, _ := http.NewRequestWithContext(ctx, "GET", tab.url("events"), nil)
	ev, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if ev.StatusCode != http.StatusOK || ev.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("events: %s %s", ev.Status, ev.Header.Get("Content-Type"))
	}
	go func() {
		defer close(tab.closed)
		defer ev.Body.Close()
		sc := bufio.NewScanner(ev.Body)
		sc.Buffer(nil, 1<<20)
		for sc.Scan() {
			data, ok := strings.CutPrefix(sc.Text(), "data: ")
			if !ok {
				continue
			}
			var batch []map[string]any
			if err := json.Unmarshal([]byte(data), &batch); err != nil {
				t.Errorf("bad event %q: %v", data, err)
				return
			}
			tab.mu.Lock()
			tab.msgs = append(tab.msgs, batch...)
			tab.mu.Unlock()
			select {
			case tab.seen <- struct{}{}:
			default:
			}
		}
	}()
	t.Cleanup(tab.close)
	return tab
}

func (tab *testTab) url(name string) string {
	return tab.srv.URL + devBrowserPath + name + "?s=" + url.QueryEscape(tab.cfg.Secret)
}

// close closes the tab's event stream, as closing the tab does.
func (tab *testTab) close() {
	tab.cancel()
	<-tab.closed
}

// post posts messages as the bridge's fetch transport does.
func (tab *testTab) post(msgs ...string) {
	tab.t.Helper()
	var body []string
	for _, m := range msgs {
		body = append(body, tab.cfg.Secret+m)
	}
	req, _ := http.NewRequest("POST", tab.url("post"), strings.NewReader(strings.Join(body, "\n")))
	req.Header.Set("Origin", tab.srv.URL)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		tab.t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		tab.t.Fatalf("post: %s", res.Status)
	}
}

// heard waits for the message pred matches.
func (tab *testTab) heard(what string, pred func(m map[string]any) bool) map[string]any {
	tab.t.Helper()
	var found map[string]any
	wait.Until(tab.t, what, func() bool {
		tab.mu.Lock()
		defer tab.mu.Unlock()
		for _, m := range tab.msgs {
			if pred(m) {
				found = m
				return true
			}
		}
		return false
	})
	return found
}

// call calls a bound method from the tab and returns its reply.
func (tab *testTab) call(id int, method string, args ...any) map[string]any {
	tab.t.Helper()
	if args == nil {
		args = []any{}
	}
	a, _ := json.Marshal(args)
	tab.post(fmt.Sprintf(`{"t":"call","id":%d,"k":"tok","m":%q,"a":%s}`, id, method, a))
	return tab.heard("the reply of "+method, func(m map[string]any) bool {
		return m["t"] == "reply" && m["id"] == float64(id)
	})
}

// TestDevBrowserFrontend checks that the frontend the mygo scheme serves
// reaches browsers with the bridge at the start of its HTML pages, client
// routes included, and the rest untouched.
func TestDevBrowserFrontend(t *testing.T) {
	withFrontend(t, fstest.MapFS{
		"index.html": {Data: []byte("<!doctype html><html><head><title>x</title></head><body>hi</body></html>")},
		"app.js":     {Data: []byte("console.log('<head>')")},
	})
	srv := devBrowserServer(t)
	get := func(path string, header ...string) (*http.Response, string) {
		t.Helper()
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		for i := 0; i+1 < len(header); i += 2 {
			req.Header.Set(header[i], header[i+1])
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		return res, string(b)
	}
	want := "<head>" + bridgeTag + "<title>x</title>"
	for _, path := range []string{"/", "/index.html", "/settings/profile"} {
		res, body := get(path)
		if res.StatusCode != http.StatusOK || !strings.Contains(body, want) {
			t.Errorf("%s: %s %q", path, res.Status, body)
		}
		if res.ContentLength != int64(len(body)) {
			t.Errorf("%s: Content-Length %d for %d bytes", path, res.ContentLength, len(body))
		}
	}
	if res, body := get("/app.js"); res.StatusCode != http.StatusOK || body != "console.log('<head>')" {
		t.Errorf("app.js: %s %q", res.Status, body)
	}
	// A page the browser has, with the bridge, stays as it is.
	res, _ := get("/app.js")
	if lm := res.Header.Get("Last-Modified"); lm != "" {
		if res, body := get("/app.js", "If-Modified-Since", lm); res.StatusCode == http.StatusOK && body == "" {
			t.Errorf("conditional request: %s with no body", res.Status)
		}
	}
}

// TestDevBrowserInjectBridge checks where the bridge goes in a page.
func TestDevBrowserInjectBridge(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{`<html><HEAD lang="x"><title>t</title>`, `<html><HEAD lang="x">` + bridgeTag + `<title>t</title>`},
		{`<html lang="en"><body>`, `<html lang="en">` + bridgeTag + `<body>`},
		{`<p>fragment`, bridgeTag + `<p>fragment`},
		{`<header>not the head</header>`, bridgeTag + `<header>not the head</header>`},
	} {
		if got := string(injectBridge([]byte(tt.in))); got != tt.want {
			t.Errorf("injectBridge(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// TestDevBrowserProxy checks that the dev server's pages reach browsers
// with the bridge, whether it compresses them and sends them in chunks or
// not, and its other responses as they are.
func TestDevBrowserProxy(t *testing.T) {
	dev := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			if r.Host != r.Context().Value(http.LocalAddrContextKey).(interface{ String() string }).String() {
				t.Errorf("the dev server got Host %q", r.Host)
			}
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("Content-Encoding", "gzip")
			w.Header().Set("Etag", `"x"`)
			gz := gzip.NewWriter(w)
			_, _ = io.WriteString(gz, "<html><head></head><body>dev</body></html>")
			_ = gz.Close()
		case "/missing.html":
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, "<head>gone")
		default:
			w.Header().Set("Content-Type", "text/javascript")
			_, _ = io.WriteString(w, "export {}")
		}
	}))
	defer dev.Close()
	target, _ := url.Parse(dev.URL)
	srv := httptest.NewServer(devServerProxy(target))
	defer srv.Close()

	res, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(b) != "<html><head>"+bridgeTag+"</head><body>dev</body></html>" || res.Header.Get("Etag") != "" {
		t.Errorf("page: %q, Etag %q", b, res.Header.Get("Etag"))
	}
	res, _ = http.Get(srv.URL + "/main.js")
	b, _ = io.ReadAll(res.Body)
	res.Body.Close()
	if string(b) != "export {}" {
		t.Errorf("script: %q", b)
	}
	res, _ = http.Get(srv.URL + "/missing.html")
	b, _ = io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound || string(b) != "<head>gone" {
		t.Errorf("missing page: %s %q", res.Status, b)
	}
}

// devTabService is bound for the tests of tabs.
type devTabService struct{ canceled chan error }

func (devTabService) Hello(name string) string { return "hello " + name }
func (devTabService) Caller(ctx context.Context) int {
	if w := CallerWindow(ctx); w != nil {
		return w.ID()
	}
	return -1
}
func (s devTabService) Wait(ctx context.Context) error {
	<-ctx.Done()
	s.canceled <- ctx.Err()
	return ctx.Err()
}

// TestDevBrowserCalls checks that a tab calls Go methods as a window's
// page does, reporting the first window that shows a page as its caller,
// and hears events and channels.
func TestDevBrowserCalls(t *testing.T) {
	svc := devTabService{canceled: make(chan error, 1)}
	bindForTest(t, "Tab", svc)
	bindForTest(t, "Cut", cutter{})
	ping := newEventForTest[string](t, "devtab:ping")
	w, _ := readyWindow(t, WindowOptions{})
	srv := devBrowserServer(t)
	tab := openTab(t, srv)
	if tab.cfg.WindowID != w.ID() {
		t.Errorf("windowId = %d, want %d", tab.cfg.WindowID, w.ID())
	}

	if m := tab.call(1, "Tab.Hello", "tab"); m["ok"] != true || m["v"] != "hello tab" || m["k"] != "tok" {
		t.Errorf("Hello: %v", m)
	}
	if m := tab.call(2, "Tab.Caller"); m["v"] != float64(w.ID()) {
		t.Errorf("Caller: %v, want window %d", m, w.ID())
	}
	if m := tab.call(3, "Tab.Missing"); m["ok"] != false || m["e"] != "method Tab.Missing is not bound" {
		t.Errorf("Missing: %v", m)
	}

	// Events wait for the tab's DOM, as a window's.
	if err := ping.Emit(w, "before"); err != nil {
		t.Fatal(err)
	}
	tab.post(`{"t":"dom-ready"}`)
	tab.heard("the event held until dom-ready", func(m map[string]any) bool { return m["t"] == "event" && m["p"] == "before" })
	if err := ping.Emit(w, "emit"); err != nil {
		t.Fatal(err)
	}
	tab.heard("Emit to the window it stands in for", func(m map[string]any) bool { return m["p"] == "emit" })
	if err := ping.Broadcast("all"); err != nil {
		t.Fatal(err)
	}
	tab.heard("Broadcast", func(m map[string]any) bool { return m["p"] == "all" })

	// A channel streams to the tab, and ends.
	m := tab.call(4, "Cut.Cut", 7, 8)
	if m["ok"] != false {
		t.Errorf("Cut: %v", m)
	}
	tab.heard("the channel's value", func(m map[string]any) bool { return m["t"] == "chan" && m["c"] == float64(8) && m["p"] == float64(7) })
	tab.heard("the channel's end", func(m map[string]any) bool { return m["t"] == "chan" && m["c"] == float64(8) && m["end"] == true })

	// Closing the tab cancels its calls.
	tab.post(`{"t":"call","id":5,"k":"tok","m":"Tab.Wait","a":[]}`)
	tab.close()
	if err := wait.For(t, "the call's context canceled", svc.canceled); err != context.Canceled {
		t.Errorf("Wait's context: %v", err)
	}
	wait.Until(t, "the tab's session to end", func() bool { return len(devBrowserTabs(nil)) == 0 })
}

// TestDevBrowserWithoutWindow checks a tab opened while no window shows a
// page: its calls have no caller window, and EmitPage reaches it.
func TestDevBrowserWithoutWindow(t *testing.T) {
	for _, w := range Windows() {
		if !w.content {
			t.Skip("a window of another test shows a page")
		}
	}
	bindForTest(t, "Tab", devTabService{})
	srv := devBrowserServer(t)
	tab := openTab(t, srv)
	if tab.cfg.WindowID != 0 {
		t.Errorf("windowId = %d", tab.cfg.WindowID)
	}
	if m := tab.call(1, "Tab.Caller"); m["v"] != float64(-1) {
		t.Errorf("Caller: %v", m)
	}
}

// TestDevBrowserRejects checks that only this machine's pages of the
// same origin reach the bridge.
func TestDevBrowserRejects(t *testing.T) {
	withFrontend(t, fstest.MapFS{"index.html": {Data: []byte("<head>")}})
	srv := devBrowserServer(t)
	tab := openTab(t, srv)
	do := func(method, rawURL string, header ...string) int {
		t.Helper()
		var body io.Reader
		if method == "POST" {
			body = strings.NewReader(tab.cfg.Secret + `{"t":"dom-ready"}`)
		}
		req, _ := http.NewRequest(method, rawURL, body)
		for i := 0; i+1 < len(header); i += 2 {
			if header[i] == "Host" {
				req.Host = header[i+1]
				continue
			}
			req.Header.Set(header[i], header[i+1])
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	bridgeURL := srv.URL + devBrowserPath + "bridge.js"
	for _, tt := range []struct {
		name   string
		code   int
		method string
		url    string
		header []string
	}{
		{"a rebinding name", 403, "GET", srv.URL + "/", []string{"Host", "evil.example:80"}},
		{"bridge.js from another site", 403, "GET", bridgeURL, []string{"Sec-Fetch-Site", "cross-site"}},
		{"bridge.js from another port", 403, "GET", bridgeURL, []string{"Sec-Fetch-Site", "same-site"}},
		{"events of another origin", 403, "GET", tab.url("events"), []string{"Origin", "http://evil.example"}},
		{"post of another origin", 403, "POST", tab.url("post"), []string{"Origin", "http://evil.example"}},
		{"post without an origin", 403, "POST", tab.url("post"), nil},
		{"post of an unknown session", 410, "POST", srv.URL + devBrowserPath + "post?s=nope", []string{"Origin", srv.URL}},
		{"a get of post", 405, "GET", tab.url("post"), nil},
		{"events of an unknown session", 204, "GET", srv.URL + devBrowserPath + "events?s=nope", nil},
		{"events of a connected tab", 204, "GET", tab.url("events"), nil},
		{"ping", 204, "GET", srv.URL + devBrowserPath + "ping", nil},
		{"the address bar", 200, "GET", bridgeURL, []string{"Sec-Fetch-Site", "none"}},
		{"localhost", 200, "GET", srv.URL + "/", []string{"Host", "localhost"}},
	} {
		if code := do(tt.method, tt.url, tt.header...); code != tt.code {
			t.Errorf("%s: %d, want %d", tt.name, code, tt.code)
		}
	}
}

func TestDevBrowserLoopbackHost(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost":        true,
		"LOCALHOST:5173":   true,
		"127.0.0.1:80":     true,
		"127.1.2.3":        true,
		"[::1]:5173":       true,
		"::1":              true,
		"example.com":      false,
		"localhost.evil":   false,
		"192.168.1.2:80":   false,
		"0.0.0.0:5173":     false,
		"":                 false,
		"127.0.0.1.nip.io": false,
	} {
		if got := isLoopbackHost(host); got != want {
			t.Errorf("isLoopbackHost(%q) = %v", host, got)
		}
	}
}

// TestDevBrowserSweep checks that tabs that load the bridge but never
// connect end.
func TestDevBrowserSweep(t *testing.T) {
	srv := devBrowserServer(t)
	res, err := http.Get(srv.URL + devBrowserPath + "bridge.js")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	tab := openTab(t, srv)
	if n := len(devBrowserTabs(nil)); n != 2 {
		t.Fatalf("%d tabs", n)
	}
	sweepTabs(time.Now().Add(unconnectedTabTTL + time.Second))
	tabs := devBrowserTabs(nil)
	if len(tabs) != 1 || tabs[0].secret != tab.cfg.Secret {
		t.Errorf("after the sweep: %d tabs", len(tabs))
	}
}
