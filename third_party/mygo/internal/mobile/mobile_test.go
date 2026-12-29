package mobile

import (
	"errors"
	"net/textproto"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/mobile/wire"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
)

// fakeHost stands for the Swift or Kotlin host: its UI thread is a
// goroutine that runs what is posted to it, in turn.
type fakeHost struct {
	t  *testing.T
	ui chan func()

	mu    sync.Mutex
	calls []uint64
	// msgs are the raw bytes of each call, in the order of calls.
	msgs [][]byte
	// answer, when set, answers waited calls by number.
	answer func(op uint64, r *wire.Reader) []byte
	b      *Backend
}

func newFakeHost(t *testing.T) *fakeHost {
	h := &fakeHost{t: t, ui: make(chan func(), 64)}
	go func() {
		for f := range h.ui {
			f()
		}
	}()
	t.Cleanup(func() { close(h.ui) })
	return h
}

func (h *fakeHost) call(msg []byte) []byte {
	r := wire.Reader{Buf: msg}
	op := r.Uvarint()
	h.mu.Lock()
	h.calls = append(h.calls, op)
	h.msgs = append(h.msgs, append([]byte(nil), msg...))
	answer := h.answer
	h.mu.Unlock()
	if answer != nil {
		if b := answer(op, &r); b != nil {
			return b
		}
	}
	return []byte{}
}

func (h *fakeHost) post() { h.ui <- func() { h.b.t.drain() } }

// onUI runs f on the host's UI thread and waits for it.
func (h *fakeHost) onUI(f func()) {
	done := make(chan struct{})
	h.ui <- func() { f(); close(done) }
	<-done
}

func (h *fakeHost) called(op uint64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Contains(h.calls, op)
}

// app is an AppHandler that records what it heard.
type app struct {
	b     *Backend
	ready chan struct{}
	mu    sync.Mutex
	posts []func()
	urls  []string
	files []string
	// themes counts ThemeChanged.
	themes atomic.Int32
	// actions are the notification actions heard, "id action".
	actions []string
}

func (a *app) Ready() { close(a.ready) }
func (a *app) Dispatch() {
	a.mu.Lock()
	posts := a.posts
	a.posts = nil
	a.mu.Unlock()
	for _, f := range posts {
		f()
	}
}
func (a *app) QuitRequested() bool     { return true }
func (a *app) Terminating()            {}
func (a *app) HotkeyBound(int, string) {}
func (a *app) Activated(bool)          {}
func (a *app) DidBecomeActive()        {}
func (a *app) DidResignActive()        {}
func (a *app) OpenURLs(urls []string) {
	a.mu.Lock()
	a.urls = append(a.urls, urls...)
	a.mu.Unlock()
}
func (a *app) OpenFiles(files []string) {
	a.mu.Lock()
	a.files = append(a.files, files...)
	a.mu.Unlock()
}
func (a *app) MenuItemClicked(int)                               {}
func (a *app) ThemeChanged()                                     { a.themes.Add(1) }
func (a *app) DisplaysChanged()                                  {}
func (a *app) LocaleChanged()                                    {}
func (a *app) PowerEvent(string)                                 {}
func (a *app) NetworkChanged(platform.NetworkStatus)             {}
func (a *app) HotkeyPressed(int)                                 {}
func (a *app) NotificationClicked(string)                        {}
func (a *app) MediaCommand(platform.MediaCommand, time.Duration) {}
func (a *app) MemoryWarning()                                    {}
func (a *app) NotificationAction(id, action string) {
	a.mu.Lock()
	a.actions = append(a.actions, id+" "+action)
	a.mu.Unlock()
}

// startBackend runs a backend with a fake host, its loop on a goroutine of its
// own, the main thread, and returns them once the app is ready.
func startBackend(t *testing.T) (*Backend, *fakeHost) {
	b, h, _ := startBackendApp(t)
	return b, h
}

// startBackendApp is startBackend, with the app's handler.
func startBackendApp(t *testing.T) (*Backend, *fakeHost, *app) {
	h := newFakeHost(t)
	theHost = h
	t.Cleanup(func() { theHost = nil })
	b := New()
	h.b = b
	a := &app{b: b, ready: make(chan struct{})}
	inited := make(chan error, 1)
	go func() {
		if err := b.Init(a, platform.AppOptions{}); err != nil {
			inited <- err
			return
		}
		inited <- nil
		b.Run()
	}()
	if err := wait.For(t, "the app to be initialized", inited); err != nil {
		t.Fatal(err)
	}
	wait.For(t, "the app to be ready", a.ready)
	t.Cleanup(b.Quit)
	return b, h, a
}

// Phones can share a file but cannot select it in a file manager.
func TestRevealItemUnsupported(t *testing.T) {
	b, h := startBackend(t)
	var err error
	onMain(b, func() {
		b.Shell().(platform.FileManager).RevealItem("/report.pdf", func(e error) { err = e })
	})
	if !errors.Is(err, errors.ErrUnsupported) || h.called(wire.CallShareFile) {
		t.Fatalf("RevealItem = %v, shared = %v", err, h.called(wire.CallShareFile))
	}
	onMain(b, func() { b.Shell().(platform.FileManager).ShowItemInFolder("/report.pdf") })
	h.onUI(func() {}) // drain the share request
	if !h.called(wire.CallShareFile) {
		t.Error("ShowItemInFolder did not share the file")
	}
}

// TestOpenFilesEvent keeps all staged paths in one OnOpenFile delivery.
func TestOpenFilesEvent(t *testing.T) {
	_, h, a := startBackendApp(t)
	h.onUI(func() {
		deliver(encodeEvent(func(w *wire.Writer) {
			w.Uvarint(wire.EventOpenURLs)
			w.Strings([]string{
				"file:///cache/shared/one%20file.md",
				"file:///cache/shared/中文.md",
				"file:///cache/shared/100%2520.md",
				"file://localhost/cache/shared/localhost.md",
			})
		}), true)
	})
	wait.Until(t, "the opened files", func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return len(a.files) == 4
	})
	a.mu.Lock()
	got := slices.Clone(a.files)
	a.mu.Unlock()
	if want := []string{
		"/cache/shared/one file.md",
		"/cache/shared/中文.md",
		"/cache/shared/100%20.md",
		"/cache/shared/localhost.md",
	}; !slices.Equal(got, want) {
		t.Fatalf("opened files %q, want %q", got, want)
	}
}

// onMain runs f on the backend's main thread and waits for it.
func onMain(b *Backend, f func()) {
	a := b.h.(*app)
	done := make(chan struct{})
	a.mu.Lock()
	a.posts = append(a.posts, func() { f(); close(done) })
	a.mu.Unlock()
	b.Signal()
	<-done
}

// winHandler hears of a window; what a test does not set panics.
type winHandler struct {
	platform.WindowHandler
	willNavigate func(platform.Navigation) bool
	scheme       func(*platform.SchemeRequest)
}

func (w *winHandler) WillNavigate(n platform.Navigation) bool { return w.willNavigate(n) }
func (w *winHandler) SchemeRequest(r *platform.SchemeRequest) { w.scheme(r) }

func encodeEvent(f func(w *wire.Writer)) []byte {
	var w wire.Writer
	f(&w)
	return w.Buf
}

// A handler of an event the UI thread waits for may make calls of the
// host, which the UI thread runs while it waits.
func TestCallWhileHostWaits(t *testing.T) {
	b, h := startBackend(t)
	h.answer = func(op uint64, r *wire.Reader) []byte {
		switch op {
		case wire.CallUserAgent:
			var w wire.Writer
			w.String("Agent/1")
			return w.Buf
		}
		return nil
	}
	var ua string
	wh := &winHandler{willNavigate: func(n platform.Navigation) bool {
		ua = b.windows[1].UserAgent()
		return n.URL == "https://allowed.example/"
	}}
	onMain(b, func() {
		if _, err := b.NewWindow(&platform.WindowOptions{}, wh); err != nil {
			t.Error(err)
		}
	})
	for _, c := range []struct {
		url   string
		allow bool
	}{{"https://allowed.example/", true}, {"https://other.example/", false}} {
		var reply []byte
		h.onUI(func() {
			reply = deliver(encodeEvent(func(w *wire.Writer) {
				w.Uvarint(wire.EventWillNavigate)
				w.Int(1)
				w.String(c.url)
				w.Bool(true)
				w.Bool(true)
				w.Bool(false)
				w.Bool(false)
			}), true)
		})
		if got := (&wire.Reader{Buf: reply}).Bool(); got != c.allow {
			t.Errorf("WillNavigate(%s) = %v, want %v", c.url, got, c.allow)
		}
	}
	if ua != "Agent/1" {
		t.Errorf("UserAgent = %q, want the host's", ua)
	}
}

// A request of the app's scheme is answered with calls of the host, in
// order.
func TestSchemeRequest(t *testing.T) {
	b, h := startBackend(t)
	wh := &winHandler{scheme: func(r *platform.SchemeRequest) {
		h := textproto.MIMEHeader(r.Header)
		if r.URL != "mygo://localhost/index.html" || h.Get("Accept") != "text/html" || h.Get("Origin") != "https://mygo.localhost" {
			t.Errorf("request %s %v", r.URL, r.Header)
		}
		r.Responder.Respond(200, map[string][]string{"Content-Type": {"text/html"}})
		r.Responder.Write([]byte("<p>hi"))
		r.Responder.Finish()
	}}
	onMain(b, func() { b.NewWindow(&platform.WindowOptions{}, wh) })
	h.onUI(func() {
		deliver(encodeEvent(func(w *wire.Writer) {
			w.Uvarint(wire.EventSchemeRequest)
			w.Int(1)
			w.Int(7)
			w.String("GET")
			w.String("mygo://localhost/index.html")
			w.Strings([]string{"accept", "text/html", "origin", "https://mygo.localhost"})
			w.Bytes(nil)
			w.Bool(false)
		}), true)
	})
	wait.Until(t, "the response to finish", func() bool { return h.called(wire.CallSchemeFinish) })
	for _, op := range []uint64{wire.CallSchemeRespond, wire.CallSchemeData} {
		if !h.called(op) {
			t.Errorf("no call %d", op)
		}
	}
}

// A message box answers once the host tells which button was chosen.
func TestMessageBox(t *testing.T) {
	b, h := startBackend(t)
	got := make(chan int, 1)
	onMain(b, func() {
		b.Dialogs().ShowMessageBox(nil, &platform.MessageBoxOptions{Message: "Sure?", Buttons: []string{"Yes", "No"}},
			func(r platform.MessageBoxResult, err error) { got <- r.Response })
	})
	wait.Until(t, "the message box", func() bool { return h.called(wire.CallMessageBox) })
	h.onUI(func() {
		deliver(encodeEvent(func(w *wire.Writer) {
			w.Uvarint(wire.EventMessageBoxResult)
			w.Int(1) // the request
			w.Int(1) // No
		}), true)
	})
	if r := wait.For(t, "the answer", got); r != 1 {
		t.Errorf("Response = %d, want 1", r)
	}
}

// The app's badge reaches the host, which sets the icon, and is what Badge
// reports; text that is not a non-negative count leaves it as it was.
func TestAppBadge(t *testing.T) {
	t.Run("sets and clears", func(t *testing.T) {
		b, h := startBackend(t)
		var mu sync.Mutex
		var counts []int
		h.answer = func(op uint64, r *wire.Reader) []byte {
			if op == wire.CallSetAppBadge {
				mu.Lock()
				counts = append(counts, r.Int())
				mu.Unlock()
			}
			return nil
		}
		badge := func(label string) string {
			got := make(chan string, 1)
			onMain(b, func() {
				b.App().SetBadge(label)
				got <- b.App().Badge()
			})
			return wait.For(t, "the badge", got)
		}
		if got := badge("3"); got != "3" {
			t.Errorf("Badge = %q, want 3", got)
		}
		if got := badge("new"); got != "3" {
			t.Errorf("Badge after text = %q, want 3", got)
		}
		if got := badge("-1"); got != "3" {
			t.Errorf("Badge after negative = %q, want 3", got)
		}
		if got := badge(""); got != "" {
			t.Errorf("Badge after clearing = %q, want none", got)
		}
		if got := badge("5"); got != "5" {
			t.Errorf("Badge = %q, want 5", got)
		}
		if got := badge("0"); got != "" {
			t.Errorf("Badge after zero = %q, want none", got)
		}
		// Leave a non-zero badge to check the next backend starts clean.
		if got := badge("7"); got != "7" {
			t.Errorf("Badge = %q, want 7", got)
		}
		wait.Until(t, "the host to receive badge calls", func() bool {
			mu.Lock()
			defer mu.Unlock()
			return len(counts) >= 5
		})
		mu.Lock()
		gotCounts := slices.Clone(counts)
		mu.Unlock()
		wantCounts := []int{3, 0, 5, 0, 7}
		if !slices.Equal(gotCounts, wantCounts) {
			t.Errorf("SetAppBadge counts = %v, want %v", gotCounts, wantCounts)
		}
	})
	t.Run("isolated per backend", func(t *testing.T) {
		b, _ := startBackend(t)
		got := make(chan string, 1)
		onMain(b, func() { got <- b.App().Badge() })
		if v := wait.For(t, "initial badge", got); v != "" {
			t.Errorf("initial Badge = %q, want none", v)
		}
	})
}

// A plugin view the host refuses (no view of that type in this app,
// the Swift host's error reply) must not stay registered as a child
// of its parent: every retried creation would otherwise leave
// another dead child behind for the parent's lifetime.
func TestFailedPluginViewNotRetained(t *testing.T) {
	b, h := startBackend(t)
	wh := &winHandler{}
	var parent *window
	onMain(b, func() {
		w, err := b.NewWindow(&platform.WindowOptions{Surface: true}, wh)
		if err != nil {
			t.Fatalf("parent window: %v", err)
		}
		parent = w.(*window)
	})
	h.answer = func(op uint64, r *wire.Reader) []byte {
		if op != wire.CallCreateWindow {
			return nil
		}
		// The host's refusal of a view type this app lacks.
		var w wire.Writer
		w.String("mygo: no view no.such.view in this app")
		w.Int(0)
		return w.Buf
	}
	for i := range 3 {
		onMain(b, func() {
			if _, err := b.makeWindow(&platform.WindowOptions{}, wh, parent, "no.such.view", "{}"); err == nil {
				t.Fatalf("attempt %d: makeWindow succeeded, want host error", i)
			}
		})
	}
	if len(parent.children) != 0 {
		t.Fatalf("after 3 refused plugin views, parent.children has %d dead entries, want 0", len(parent.children))
	}
}

// TestMainBeforeInit checks that before Init only the goroutine main runs on
// passes for the main thread, so that a goroutine main starts before
// App.Run waits for the app instead of panicking as main would (#3678).
func TestMainBeforeInit(t *testing.T) {
	b := &Backend{}
	if !b.IsMainThread() {
		t.Error("with no main started, every goroutine should pass for the main thread")
	}
	defer mainGoroutine.Store(0)
	type result struct{ main, off bool }
	got := make(chan result)
	go runMain(func() {
		off := make(chan bool)
		go func() { off <- b.IsMainThread() }()
		got <- result{b.IsMainThread(), <-off}
	})
	if r := <-got; !r.main || r.off {
		t.Errorf("main passes for the main thread: %v, a goroutine it starts: %v; want true, false", r.main, r.off)
	}
}

// TestMainThreadAskedAsInitRuns asks from a goroutine main starts before
// App.Run while Run's Init takes the main thread: under -race, the two
// must not race.
func TestMainThreadAskedAsInitRuns(t *testing.T) {
	h := newFakeHost(t)
	theHost = h
	t.Cleanup(func() { theHost = nil })
	b := New()
	h.b = b
	a := &app{b: b, ready: make(chan struct{})}
	defer mainGoroutine.Store(0)
	off, inited := make(chan bool), make(chan error, 1)
	go runMain(func() {
		go func() { off <- b.IsMainThread() }()
		inited <- b.Init(a, platform.AppOptions{})
	})
	if err := wait.For(t, "the app to be initialized", inited); err != nil {
		t.Fatal(err)
	}
	if wait.For(t, "a goroutine main starts to ask", off) {
		t.Error("a goroutine main starts passes for the main thread")
	}
}
