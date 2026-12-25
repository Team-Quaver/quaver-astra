//go:build !js

package e2e

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const fileChooserPage = `<!doctype html><body style="margin:0;font:16px sans-serif">
<input id="single" type="file" style="position:fixed;left:-9999px">
<input id="multi" type="file" multiple style="position:fixed;left:-9999px">
<button id="btnSingle" type="button" style="position:fixed;left:0;top:0;width:200px;height:60px">Single</button>
<button id="btnMulti" type="button" style="position:fixed;left:0;top:70px;width:200px;height:60px">Multi</button>
<script>
const single = document.getElementById("single");
const multi = document.getElementById("multi");
document.getElementById("btnSingle").addEventListener("click", () => single.click());
document.getElementById("btnMulti").addEventListener("click", () => multi.click());
single.addEventListener("change", async () => {
	const file = single.files[0];
	if (!file) return;
	const res = await fetch("/upload", { method: "POST", body: file });
	window.uploadResult = await res.json();
});
multi.addEventListener("change", () => {
	window.multiFiles = Array.from(multi.files).map((f) => ({ name: f.name, size: f.size }));
});
window.fcReady = true;
</script>
</body>`

type uploadReport struct {
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

func startUploadServer(t *testing.T) (*httptest.Server, <-chan uploadReport) {
	t.Helper()
	uploads := make(chan uploadReport, 4)
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, fileChooserPage)
	})
	mux.HandleFunc("/upload", func(w http.ResponseWriter, r *http.Request) {
		h := sha256.New()
		n, err := io.Copy(h, r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		rep := uploadReport{Bytes: n, SHA256: hex.EncodeToString(h.Sum(nil))}
		uploads <- rep
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(rep)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, uploads
}

func writeTestFile(t *testing.T, dir, name string, size int) (path, sum string) {
	t.Helper()
	path = filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	chunk := make([]byte, 32*1024)
	for i := range chunk {
		chunk[i] = byte(i*31 + 7)
	}
	rem := size
	for rem > 0 {
		n := min(rem, len(chunk))
		if _, err := f.Write(chunk[:n]); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		_, _ = h.Write(chunk[:n])
		rem -= n
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path, hex.EncodeToString(h.Sum(nil))
}

// TestPageFileChooser verifies Page.OnFileChooser end to end: answering a
// single-file input streams the exact bytes from disk to an HTTP endpoint,
// answering a multiple-file input populates all chosen files, and Cancel
// dismisses without showing a dialog or clearing an existing selection.
func TestPageFileChooser(t *testing.T) {
	srv, uploads := startUploadServer(t)
	dir := t.TempDir()
	const fileSize = 4 * 1024 * 1024
	f1, wantSHA := writeTestFile(t, dir, "payload.bin", fileSize)
	f2, _ := writeTestFile(t, dir, "second.txt", 1234)

	w := newWindow(t, mygo.WindowOptions{Title: "File chooser", Width: 400, Height: 300})
	w.Page().LoadURL(srv.URL)
	waitFor(t, w, "window.fcReady")

	// Single file: answer with f1 and verify streamed bytes + SHA-256.
	seen := make(chan struct {
		page *mygo.Page
		mult bool
		dirs bool
	}, 1)
	off := w.Page().OnFileChooser(func(fc *mygo.FileChooser) {
		seen <- struct {
			page *mygo.Page
			mult bool
			dirs bool
		}{fc.Page(), fc.IsMultiple(), fc.AllowsDirectories()}
		if err := fc.SetFiles(f1); err != nil {
			t.Errorf("SetFiles(f1): %v", err)
		}
	})
	if !clickPage(w, 40, 25) {
		off()
		t.Skip("clicking a page is not automated on this platform")
	}
	info := wait.For(t, "single file chooser", seen)
	if info.page != w.Page() || info.mult || info.dirs {
		t.Errorf("single chooser = %+v", info)
	}
	rep := wait.For(t, "streamed upload", uploads)
	if rep.Bytes != fileSize || rep.SHA256 != wantSHA {
		t.Errorf("upload = %+v, want bytes=%d sha256=%s", rep, fileSize, wantSHA)
	}
	off()

	// Multiple files: answer with f1 and f2.
	multiSeen := make(chan bool, 1)
	off = w.Page().OnFileChooser(func(fc *mygo.FileChooser) {
		multiSeen <- fc.IsMultiple()
		if err := fc.SetFiles(f1, f2); err != nil {
			t.Errorf("SetFiles(f1, f2): %v", err)
		}
	})
	if !clickPage(w, 40, 95) {
		t.Fatal("clickPage on multi failed")
	}
	if !wait.For(t, "multiple file chooser", multiSeen) {
		t.Error("expected IsMultiple() == true for <input multiple>")
	}
	waitFor(t, w, `window.multiFiles && window.multiFiles.length === 2`)
	gotNames, err := mygo.EvalAs[string](w.Page(), `window.multiFiles.map(f => f.name + ":" + f.size).join(",")`)
	if err != nil {
		t.Fatalf("reading multiFiles: %v", err)
	}
	if want := "payload.bin:4194304,second.txt:1234"; gotNames != want {
		t.Errorf("multiFiles = %q, want %q", gotNames, want)
	}
	off()

	// Cancel: must not block on a system dialog and must keep prior files.
	canceled := make(chan struct{}, 1)
	off = w.Page().OnFileChooser(func(fc *mygo.FileChooser) {
		fc.Cancel()
		canceled <- struct{}{}
	})
	if !clickPage(w, 40, 95) {
		t.Fatal("clickPage for cancel failed")
	}
	wait.For(t, "file chooser cancel", canceled)
	count, err := mygo.EvalAs[float64](w.Page(), `document.getElementById("multi").files.length`)
	if err != nil {
		t.Fatalf("reading multi.files.length after cancel: %v", err)
	}
	if int(count) != 2 {
		t.Errorf("multi.files.length after Cancel = %v, want 2 (unchanged)", count)
	}
	off()
}

// TestWebViewFileChooser verifies Page.OnFileChooser on a WebView embedded
// inside a native UI window.
func TestWebViewFileChooser(t *testing.T) {
	srv, uploads := startUploadServer(t)
	dir := t.TempDir()
	const fileSize = 256 * 1024
	f1, wantSHA := writeTestFile(t, dir, "embed.bin", fileSize)

	view := ui.NewSignal[*mygo.WebView](nil)
	var frames atomic.Int32
	w := newWindow(t, mygo.WindowOptions{Title: "WebView file chooser", Width: 400, Height: 300, Content: ui.View(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Draw(countFrames(&frames)).Children(func() {
			webViewSlot(view, style.Grow(1))
		})
	})})
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })

	v, err := w.NewWebView(mygo.WebViewOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(v.Destroy)
	mygo.RunOnMain(func() { view.Set(v) })
	v.Page().LoadURL(srv.URL)
	waitForPage(t, v.Page(), "window.fcReady")

	off := v.Page().OnFileChooser(func(fc *mygo.FileChooser) {
		if fc.Page() != v.Page() {
			t.Errorf("fc.Page() = %v, want embedded page", fc.Page())
		}
		if err := fc.SetFiles(f1); err != nil {
			t.Errorf("SetFiles(f1): %v", err)
		}
	})
	defer off()

	w.Focus()
	if !click(w, 40, 25) {
		t.Skip("click automation not available on this platform")
	}
	rep := wait.For(t, "embedded upload", uploads)
	if rep.Bytes != fileSize || rep.SHA256 != wantSHA {
		t.Errorf("embedded upload = %+v, want bytes=%d sha256=%s", rep, fileSize, wantSHA)
	}
}
