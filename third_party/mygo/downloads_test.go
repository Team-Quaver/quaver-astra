//go:build !js

package mygo

import (
	"cmp"
	"errors"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/fake"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/protocol"
	"github.com/egoist/mygo/ui"
)

func TestDownloadEvents(t *testing.T) {
	dir := t.TempDir()
	App.SetPath(PathDownloads, dir)
	defer App.SetPath(PathDownloads, "")
	w, fw := testWindow(t, WindowOptions{})

	// The default path is the suggested name in Downloads, numbered.
	os.WriteFile(filepath.Join(dir, "report.csv"), nil, 0o644)
	start := func(url, name string) string {
		return onMainValue(func() string { return fw.H.DownloadStarted(url, name) })
	}
	if got := start("https://x/r", "report.csv"); got != filepath.Join(dir, "report (2).csv") {
		t.Errorf("path = %q", got)
	}
	if got := start("https://x/r", "../../etc/passwd"); got != filepath.Join(dir, "passwd") {
		t.Errorf("unsafe name: path = %q", got)
	}
	off := w.Page().OnWillDownload(func(e *DownloadEvent) { e.PreventDefault() })
	if got := start("https://x/r", "a.txt"); got != "" {
		t.Errorf("a prevented download got path %q", got)
	}
	off()

	// Custom schemes are downloaded from their handler.
	if err := protocol.HandleFunc("dltest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="data.json"`)
		w.Write([]byte(`{"ok":true}`))
	}); err != nil {
		t.Fatal(err)
	}
	defer protocol.Unhandle("dltest")
	done := make(chan *Download, 1)
	defer w.Page().OnDownloadDone(func(d *Download) { done <- d })()
	onMain(func() { fw.H.SchemeDownload("dltest://localhost/export") })
	select {
	case d := <-done:
		if d.Err != nil || filepath.Base(d.Path) != "data.json" {
			t.Fatalf("download = %+v", d)
		}
		if b, _ := os.ReadFile(d.Path); string(b) != `{"ok":true}` {
			t.Errorf("saved %q", b)
		}
	case <-time.After(wait.Guard):
		t.Fatal("the scheme download did not finish")
	}
}

// A download is saved whole, under the name the app or the server gives it
// where the system takes the name. Windows wrote "export 10:30.csv" into a
// stream of an empty file "export 10", and reported it as saved.
func TestDownloadNames(t *testing.T) {
	w, fw := testWindow(t, WindowOptions{})
	defer App.SetPath(PathDownloads, "")
	name := ""
	if err := protocol.HandleFunc("dlnames", func(w http.ResponseWriter, r *http.Request) {
		if name != "" {
			w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
		}
		w.Write([]byte("the content"))
	}); err != nil {
		t.Fatal(err)
	}
	defer protocol.Unhandle("dlnames")
	done := make(chan *Download, 1)
	defer w.Page().OnDownloadDone(func(d *Download) { done <- d })()
	for _, tt := range []struct{ name, windows string }{
		{"export.csv", "export.csv"},
		{"export 10:30.csv", "export 10_30.csv"},
		{`<a>|"b"?*.txt`, "_a___b___.txt"},
		{"NUL", "_NUL"},
		{"", "download"},
	} {
		dir := t.TempDir()
		App.SetPath(PathDownloads, dir)
		name = tt.name
		want := cmp.Or(tt.name, "download")
		if runtime.GOOS == "windows" {
			want = tt.windows
		}
		onMain(func() { fw.H.SchemeDownload("dlnames://localhost/") })
		select {
		case d := <-done:
			if d.Err != nil || d.Path != filepath.Join(dir, want) {
				t.Errorf("%q: download = %+v, want the name %q", tt.name, d, want)
			}
		case <-time.After(wait.Guard):
			t.Fatalf("%q: the download did not finish", tt.name)
		}
		files, err := os.ReadDir(dir)
		if err != nil || len(files) != 1 || files[0].Name() != want {
			t.Errorf("%q: the directory has %v, %v, want %q", tt.name, files, err, want)
		}
		if b, _ := os.ReadFile(filepath.Join(dir, want)); string(b) != "the content" {
			t.Errorf("%q: saved %q", tt.name, b)
		}
	}
	if got := windowsFileName("export 10:30\t.csv. ."); got != "export 10_30_.csv" {
		t.Errorf("windowsFileName = %q", got)
	}
}

// A download keeps its name from others until it ends, also while its file
// is not there yet.
func TestDownloadsOfOneName(t *testing.T) {
	dir := t.TempDir()
	App.SetPath(PathDownloads, dir)
	defer App.SetPath(PathDownloads, "")
	w, fw := testWindow(t, WindowOptions{})
	other, fother := testWindow(t, WindowOptions{})
	start := func(fw *fake.Window, name, want string) string {
		t.Helper()
		path := onMainValue(func() string { return fw.H.DownloadStarted("https://x/"+name, name) })
		if path != filepath.Join(dir, want) {
			t.Errorf("%s is saved at %q, want %s", name, path, want)
		}
		return path
	}
	finish := func(fw *fake.Window, path string) {
		onMain(func() { fw.H.DownloadFinished("https://x/", path, errors.New("no network")) })
	}

	first := start(fw, "a.txt", "a.txt")
	start(fw, "a.txt", "a (2).txt")
	start(fother, "a.txt", "a (3).txt") // of another window
	start(fw, "b.txt", "b.txt")
	finish(fw, first)
	first = start(fw, "a.txt", "a.txt")

	// Where a listener saves it counts, and the name it gave up is free.
	saved := filepath.Join(dir, "c.txt")
	off := w.Page().OnWillDownload(func(e *DownloadEvent) { e.Path = saved })
	start(fw, "d.txt", "c.txt")
	off()
	start(fw, "c.txt", "c (2).txt")
	start(fw, "d.txt", "d.txt")

	// So is that of a download a listener prevented.
	off = w.Page().OnWillDownload(func(e *DownloadEvent) { e.PreventDefault() })
	onMain(func() { fw.H.DownloadStarted("https://x/e.txt", "e.txt") })
	off()

	// A listener that runs the event loop, as for a dialog, may see others
	// start.
	nested := false
	off = w.Page().OnWillDownload(func(e *DownloadEvent) {
		if !nested {
			nested = true
			if got := fw.H.DownloadStarted("https://x/e.txt", "e.txt"); got != filepath.Join(dir, "e (2).txt") {
				t.Errorf("a download that started within another's listener is saved at %q", got)
			}
		}
	})
	start(fw, "e.txt", "e.txt")
	off()

	// A window that closes reports no end of its downloads.
	other.Destroy()
	start(fw, "a.txt", "a (3).txt")
	finish(fw, first)
}

func TestDownloadProgressAndControl(t *testing.T) {
	dir := t.TempDir()
	App.SetPath(PathDownloads, dir)
	defer App.SetPath(PathDownloads, "")
	w, fw := testWindow(t, WindowOptions{})

	var c *DownloadControl
	off := w.Page().OnWillDownload(func(e *DownloadEvent) {
		if c = ControlDownload(e); ControlDownload(e) != c {
			t.Error("ControlDownload returned other controls for the same event")
		}
	})
	defer off()
	path := onMainValue(func() string { return fw.H.DownloadStarted("https://x/big", "big.bin") })
	if c == nil {
		t.Fatal("no download was heard of")
	}
	onMain(func() {}) // nothing to watch yet: the next turn of the main loop
	var progress [][2]int64
	c.OnProgress(func(received, total int64) { progress = append(progress, [2]int64{received, total}) })
	defer c.OnProgress(func(int64, int64) {})()
	onMain(func() { downloadProgressed(fw.H, "https://x/big", path, 100, 500) })
	onMain(func() { downloadProgressed(fw.H, "https://x/big", path, 500, 500) })
	onMain(func() { downloadProgressed(fw.H, "https://x/other", path, 1, 1) }) // not this download
	if len(progress) != 2 || progress[0] != [2]int64{100, 500} || progress[1] != [2]int64{500, 500} {
		t.Errorf("progress = %v, want [[100 500] [500 500]]", progress)
	}

	if err := c.Pause(); err != nil {
		t.Errorf("Pause: %v", err)
	}
	if err := c.Resume(); err != nil {
		t.Errorf("Resume: %v", err)
	}
	c.Cancel()
	controls := onMainValue(func() []string {
		return append([]string(nil), fw.DownloadControls...)
	})
	// OnProgress has the engine watch it: once, though it is called twice.
	want := []string{"watch https://x/big " + path, "pause https://x/big " + path, "resume https://x/big " + path, "cancel https://x/big " + path}
	if !slices.Equal(controls, want) {
		t.Errorf("controls = %v, want %v", controls, want)
	}

	done := make(chan *Download, 1)
	defer w.Page().OnDownloadDone(func(d *Download) { done <- d })()
	stopped := errors.New("stopped")
	onMain(func() { fw.H.DownloadFinished("https://x/big", path, stopped) })
	select {
	case d := <-done:
		if d.URL != "https://x/big" || d.Path != path {
			t.Errorf("OnDownloadDone got %+v, want the download of https://x/big at %q", d, path)
		}
		if !errors.Is(d.Err, stopped) || !errors.Is(d.Err, ErrDownloadCanceled) {
			t.Errorf("Err = %v, want %v and ErrDownloadCanceled", d.Err, stopped)
		}
	case <-time.After(wait.Guard):
		t.Fatal("the download did not end")
	}
	// Progress of an ended download reaches no listener, nor do controls.
	onMain(func() { downloadProgressed(fw.H, "https://x/big", path, 600, 500) })
	if len(progress) != 2 {
		t.Errorf("progress after the end = %v", progress)
	}
	if err := c.Pause(); err == nil {
		t.Error("Pause of an ended download returned no error")
	}
}

func TestDownloadControlPrevented(t *testing.T) {
	dir := t.TempDir()
	App.SetPath(PathDownloads, dir)
	defer App.SetPath(PathDownloads, "")
	w, fw := testWindow(t, WindowOptions{})
	var c *DownloadControl
	defer w.Page().OnWillDownload(func(e *DownloadEvent) { c = ControlDownload(e) })()
	defer w.Page().OnWillDownload(func(e *DownloadEvent) { e.PreventDefault() })()
	if path := onMainValue(func() string { return fw.H.DownloadStarted("https://x/no", "no.bin") }); path != "" {
		t.Fatalf("a prevented download goes to %q", path)
	}
	if err := c.Pause(); err == nil {
		t.Error("Pause of a prevented download returned no error")
	}
	c.Cancel()
	c.OnProgress(func(int64, int64) {})
	if got := onMainValue(func() []string { return fw.DownloadControls }); len(got) != 0 {
		t.Errorf("controls of a prevented download reached the engine: %v", got)
	}
}

func TestDownloadSchemePanic(t *testing.T) {
	dir := t.TempDir()
	App.SetPath(PathDownloads, dir)
	defer App.SetPath(PathDownloads, "")
	w, fw := testWindow(t, WindowOptions{})
	if err := protocol.HandleFunc("dlpanic", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/part" {
			w.Header().Set("Content-Disposition", `attachment; filename="part.bin"`)
			w.Write([]byte("half"))
		}
		panic("boom")
	}); err != nil {
		t.Fatal(err)
	}
	defer protocol.Unhandle("dlpanic")
	done := make(chan *Download, 1)
	defer w.Page().OnDownloadDone(func(d *Download) { done <- d })()
	for _, tt := range []struct{ url, path string }{
		{"dlpanic://localhost/none", ""},
		{"dlpanic://localhost/part", filepath.Join(dir, "part.bin")},
	} {
		onMain(func() { fw.H.SchemeDownload(tt.url) })
		select {
		case d := <-done:
			if d.Err == nil || d.Path != tt.path {
				t.Errorf("%s: download = %+v, want an error and the path %q", tt.url, d, tt.path)
			}
		case <-time.After(wait.Guard):
			t.Fatalf("%s: the download did not finish", tt.url)
		}
		if tt.path != "" {
			if _, err := os.Stat(tt.path); !os.IsNotExist(err) {
				t.Errorf("%s: the partial file was left behind (%v)", tt.url, err)
			}
		}
	}
}

func slowScheme(t *testing.T, proto string, size int) {
	t.Helper()
	if err := protocol.HandleFunc(proto, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="big.bin"`)
		chunk := make([]byte, 64<<10)
		for sent := 0; sent < size; sent += len(chunk) {
			w.Write(chunk)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			time.Sleep(5 * time.Millisecond)
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { protocol.Unhandle(proto) })
}

func TestSchemeDownloadCanceled(t *testing.T) {
	dir := t.TempDir()
	App.SetPath(PathDownloads, dir)
	defer App.SetPath(PathDownloads, "")
	w, fw := testWindow(t, WindowOptions{})
	slowScheme(t, "dlcancel", 512<<10)
	var canceled atomic.Bool
	first := make(chan struct{}, 1)
	off := w.Page().OnWillDownload(func(e *DownloadEvent) {
		e.Path = filepath.Join(dir, "big.bin")
		c := ControlDownload(e)
		c.OnProgress(func(received, total int64) {
			if !canceled.Swap(true) {
				c.Cancel()
				first <- struct{}{}
			}
		})
	})
	defer off()
	done := make(chan *Download, 1)
	defer w.Page().OnDownloadDone(func(d *Download) { done <- d })()
	onMain(func() { fw.H.SchemeDownload("dlcancel://localhost/file") })
	wait.For(t, "the first progress", first)
	d := wait.For(t, "the canceled download to end", done)
	if !errors.Is(d.Err, ErrDownloadCanceled) {
		t.Errorf("Err = %v, want ErrDownloadCanceled", d.Err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "big.bin")); err == nil && len(b) == 512<<10 {
		t.Error("the canceled download saved the whole file")
	}
}

func startPausedSchemeDownload(t *testing.T) (*Window, *fake.Window, chan struct{}) {
	t.Helper()
	dir := t.TempDir()
	App.SetPath(PathDownloads, dir)
	t.Cleanup(func() { App.SetPath(PathDownloads, "") })
	w, fw := testWindow(t, WindowOptions{})
	closed := make(chan struct{})
	if err := protocol.HandleFunc("dlpause", func(rw http.ResponseWriter, r *http.Request) {
		defer close(closed)
		rw.Header().Set("Content-Disposition", `attachment; filename="big.bin"`)
		chunk := make([]byte, 64<<10)
		for sent := 0; sent < 512<<10; sent += len(chunk) {
			rw.Write(chunk)
			if f, ok := rw.(http.Flusher); ok {
				f.Flush()
			}
			time.Sleep(5 * time.Millisecond)
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { protocol.Unhandle("dlpause") })
	paused := make(chan struct{}, 1)
	off := w.Page().OnWillDownload(func(e *DownloadEvent) {
		e.Path = filepath.Join(dir, "big.bin")
		c := ControlDownload(e)
		c.OnProgress(func(received, total int64) {
			select {
			case <-paused:
			default:
				if err := c.Pause(); err == nil {
					close(paused)
				}
			}
		})
	})
	t.Cleanup(off)
	onMain(func() { fw.H.SchemeDownload("dlpause://localhost/file") })
	wait.For(t, "the first progress", paused)
	return w, fw, closed
}

func TestSchemeDownloadPausedWindowDestroy(t *testing.T) {
	w, _, closed := startPausedSchemeDownload(t)
	// The handler is blocked in Write: destroying the window must let it go.
	w.Destroy()
	wait.For(t, "the handler to return", closed)
}

func TestSchemeDownloadPausedUserClose(t *testing.T) {
	_, fw, closed := startPausedSchemeDownload(t)
	// Closing from the close button goes through the handler, not Destroy.
	onMain(func() {
		fw.H.ShouldClose()
		fw.H.Closed()
	})
	wait.For(t, "the handler to return", closed)
}

func TestSchemeDownloadControlsLater(t *testing.T) {
	dir := t.TempDir()
	App.SetPath(PathDownloads, dir)
	defer App.SetPath(PathDownloads, "")
	w, fw := testWindow(t, WindowOptions{})
	const chunk, chunks = 1 << 10, 4
	wrote := make(chan struct{})
	more := make(chan struct{})
	if err := protocol.HandleFunc("dllater", func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Content-Disposition", `attachment; filename="later.bin"`)
		rw.Write(make([]byte, chunk))
		wrote <- struct{}{}
		<-more
		for range chunks - 1 {
			rw.Write(make([]byte, chunk))
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer protocol.Unhandle("dllater")
	started := make(chan *DownloadControl, 1)
	defer w.Page().OnWillDownload(func(e *DownloadEvent) { started <- ControlDownload(e) })()
	done := make(chan *Download, 1)
	defer w.Page().OnDownloadDone(func(d *Download) { done <- d })()

	onMain(func() { fw.H.SchemeDownload("dllater://localhost/a") })
	c := wait.For(t, "the download to start", started)
	wait.For(t, "the first write", wrote)
	if err := c.Pause(); err != nil {
		t.Fatal(err)
	}
	close(more)
	if err := c.Resume(); err != nil {
		t.Fatal(err)
	}
	got := wait.For(t, "the download to end", done)
	if got.Err != nil {
		t.Fatalf("ended with %v, want no error", got.Err)
	}
	if b, err := os.ReadFile(got.Path); err != nil || len(b) != chunk*chunks {
		t.Fatalf("saved %d bytes (%v), want %d", len(b), err, chunk*chunks)
	}
	if err := c.Pause(); err == nil {
		t.Error("Pause of an ended download returned no error")
	}

	more = make(chan struct{})
	onMain(func() { fw.H.SchemeDownload("dllater://localhost/b") })
	c = wait.For(t, "the second download to start", started)
	wait.For(t, "its first write", wrote)
	c.Cancel()
	close(more)
	got = wait.For(t, "the canceled download to end", done)
	if !errors.Is(got.Err, ErrDownloadCanceled) {
		t.Fatalf("Err = %v, want ErrDownloadCanceled", got.Err)
	}
	if _, err := os.Stat(got.Path); !os.IsNotExist(err) {
		t.Errorf("the canceled download's file was left behind (%v)", err)
	}
}

func TestDownloadWatchedFromListener(t *testing.T) {
	dir := t.TempDir()
	App.SetPath(PathDownloads, dir)
	defer App.SetPath(PathDownloads, "")
	w, fw := testWindow(t, WindowOptions{})
	var seen [][2]int64
	defer w.Page().OnWillDownload(func(e *DownloadEvent) {
		c := ControlDownload(e)
		c.OnProgress(func(received, total int64) { seen = append(seen, [2]int64{received, total}) })
		c.OnProgress(func(int64, int64) {})
	})()
	controls := func() []string {
		return onMainValue(func() []string { return append([]string(nil), fw.DownloadControls...) })
	}
	var path string
	// Asked in the same turn, the engine would not know the download yet.
	if early := onMainValue(func() []string {
		path = fw.H.DownloadStarted("https://x/w", "w.bin")
		return controls()
	}); len(early) != 0 {
		t.Fatalf("controls before the backend kept the download = %v", early)
	}
	onMain(func() {}) // the next turn of the main loop
	if got, want := controls(), []string{"watch https://x/w " + path}; !slices.Equal(got, want) {
		t.Fatalf("controls = %v, want %v", got, want)
	}
	onMain(func() { downloadProgressed(fw.H, "https://x/w", path, 1, 2) })
	if len(seen) != 1 || seen[0] != [2]int64{1, 2} {
		t.Errorf("progress = %v, want [[1 2]]", seen)
	}
	onMain(func() { fw.H.DownloadFinished("https://x/w", path, nil) })
}

func TestDownloadControlsNested(t *testing.T) {
	dir := t.TempDir()
	App.SetPath(PathDownloads, dir)
	defer App.SetPath(PathDownloads, "")
	w, fw := testWindow(t, WindowOptions{})
	wrote := make(chan struct{})
	more := make(chan struct{})
	if err := protocol.HandleFunc("dlnested", func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Content-Disposition", `attachment; filename="outer.bin"`)
		rw.Write(make([]byte, 1<<10))
		wrote <- struct{}{}
		<-more
		rw.Write(make([]byte, 1<<10))
	}); err != nil {
		t.Fatal(err)
	}
	defer protocol.Unhandle("dlnested")
	var outer, inner *DownloadControl
	var innerPath string
	defer w.Page().OnWillDownload(func(e *DownloadEvent) {
		c := ControlDownload(e)
		if e.URL == "https://x/inner" {
			inner = c
			return
		}
		outer = c
		// The dialog's event loop hears of another download.
		innerPath = fw.H.DownloadStarted("https://x/inner", "inner.bin")
	})()
	done := make(chan *Download, 2)
	defer w.Page().OnDownloadDone(func(d *Download) { done <- d })()

	onMain(func() { fw.H.SchemeDownload("dlnested://localhost/outer") })
	wait.For(t, "the first write", wrote)
	if outer == nil || inner == nil || outer == inner {
		t.Fatalf("controls: outer %p, inner %p", outer, inner)
	}
	if err := inner.Pause(); err != nil {
		t.Errorf("inner Pause: %v", err)
	}
	if err := outer.Pause(); err != nil {
		t.Errorf("outer Pause: %v", err)
	}
	// Only the engine's download reaches the engine.
	got := onMainValue(func() []string { return append([]string(nil), fw.DownloadControls...) })
	if want := []string{"pause https://x/inner " + innerPath}; !slices.Equal(got, want) {
		t.Errorf("controls = %v, want %v", got, want)
	}
	close(more)
	if err := outer.Resume(); err != nil {
		t.Fatal(err)
	}
	if d := wait.For(t, "the scheme download to end", done); d.Err != nil || d.URL != "dlnested://localhost/outer" {
		t.Fatalf("ended %+v", d)
	}
	onMain(func() { fw.H.DownloadFinished("https://x/inner", innerPath, platform.ErrDownloadCanceled) })
	inner.Cancel() // ended: nothing to cancel
	if d := wait.For(t, "the engine's download to end", done); !errors.Is(d.Err, ErrDownloadCanceled) || errors.Unwrap(d.Err) != nil {
		t.Errorf("Err = %v, want ErrDownloadCanceled itself (platform's equals it)", d.Err)
	}
}

// A handler tells the page whose download it serves, as it does for the
// page's other requests: that of a window, or of a web view in one.
func TestDownloadSchemeCaller(t *testing.T) {
	dir := t.TempDir()
	App.SetPath(PathDownloads, dir)
	defer App.SetPath(PathDownloads, "")
	w, fw := testWindow(t, WindowOptions{})
	show := ui.NewSignal(true)
	host, v, _, fv := webViewWindow(t, show)
	type caller struct {
		win  *Window
		page *Page
	}
	asked := make(chan caller, 1)
	if err := protocol.HandleFunc("dlcaller", func(w http.ResponseWriter, r *http.Request) {
		asked <- caller{CallerWindow(r.Context()), CallerPage(r.Context())}
		w.Write([]byte("ok"))
	}); err != nil {
		t.Fatal(err)
	}
	defer protocol.Unhandle("dlcaller")
	for _, tt := range []struct {
		name string
		fw   *fake.Window
		want caller
	}{
		{"window", fw, caller{w, w.Page()}},
		{"web view", fv.Window, caller{host, v.Page()}},
	} {
		done := make(chan *Download, 1)
		off := tt.want.page.OnDownloadDone(func(d *Download) { done <- d })
		onMain(func() { tt.fw.H.SchemeDownload("dlcaller://localhost/a.txt") })
		select {
		case d := <-done:
			if d.Err != nil {
				t.Errorf("%s: %v", tt.name, d.Err)
			}
			if got := wait.For(t, tt.name+"'s ask", asked); got != tt.want {
				t.Errorf("%s: the handler was asked by %v, want %v", tt.name, got, tt.want)
			}
		case <-time.After(wait.Guard):
			t.Fatalf("%s: the download did not finish", tt.name)
		}
		off()
	}
}

// A web view's download is the web view's engine's: its controls reach
// that, not the page of the window it shows in.
func TestWebViewDownloadControls(t *testing.T) {
	dir := t.TempDir()
	App.SetPath(PathDownloads, dir)
	defer App.SetPath(PathDownloads, "")
	show := ui.NewSignal(true)
	host, v, _, fv := webViewWindow(t, show)
	var c *DownloadControl
	defer v.Page().OnWillDownload(func(e *DownloadEvent) { c = ControlDownload(e) })()
	path := onMainValue(func() string { return fv.H.DownloadStarted("https://x/v", "v.bin") })
	if c == nil {
		t.Fatal("the web view's page heard of no download")
	}
	c.Cancel()
	controls := func(fw *fake.Window) []string {
		return onMainValue(func() []string { return append([]string(nil), fw.DownloadControls...) })
	}
	if got, want := controls(fv.Window), []string{"cancel https://x/v " + path}; !slices.Equal(got, want) {
		t.Errorf("the web view's controls = %v, want %v", got, want)
	}
	if got := controls(onMainValue(func() *fake.Window { return host.native.(*fake.Window) })); len(got) != 0 {
		t.Errorf("the host window's controls = %v, want none", got)
	}
}
