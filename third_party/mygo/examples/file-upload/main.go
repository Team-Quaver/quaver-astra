// File upload demonstrates Page.OnFileChooser: the user picks a file once in
// the host app (mygo.Dialog.Open), reviews it, and hands that path straight to
// the embedded page's <input type="file">. The browser streams the file from
// disk to a local 127.0.0.1 HTTP server that computes a streaming SHA-256
// without buffering the file in memory.
//
//	go run ./examples/file-upload
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/egoist/mygo"
)

type pendingSelection struct {
	mu       sync.Mutex
	path     string
	lastSent string
}

func (s *pendingSelection) set(path string) {
	s.mu.Lock()
	s.path = path
	s.mu.Unlock()
}

// take atomically returns and clears the pending path so it is used at most once.
func (s *pendingSelection) take() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.path
	s.path = ""
	if p != "" {
		s.lastSent = p
	}
	return p
}

func (s *pendingSelection) clear() {
	s.mu.Lock()
	s.path = ""
	s.mu.Unlock()
}

func (s *pendingSelection) last() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastSent
}

// PickedFile is returned to the page when the user chooses a file in the host.
type PickedFile struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// Uploader is bound to the page so it can ask the host to open the native file dialog.
type Uploader struct {
	sel *pendingSelection
}

// ChooseFile lets the user pick a file in the host app and stages it for the
// next <input type="file"> request on the page.
func (u *Uploader) ChooseFile(ctx context.Context) (*PickedFile, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: mygo.CallerWindow(ctx),
		Title:  "Choose a file to upload",
	})
	if err != nil || len(paths) == 0 {
		return nil, err
	}
	path := paths[0]
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	u.sel.set(path)
	return &PickedFile{Name: filepath.Base(path), Size: info.Size()}, nil
}

// ClearChoice drops any staged selection that has not been consumed yet.
func (u *Uploader) ClearChoice() { u.sel.clear() }

func sha256File(path string) (int64, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return 0, "", err
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

const uploadPage = `<!doctype html>
<html>
<head>
  <title>File Upload</title>
  <style>
    :root { color-scheme: light dark; font-family: system-ui, sans-serif; }
    body { margin: 24px; max-width: 640px; }
    button { font: inherit; margin: 0 8px 12px 0; padding: 6px 12px; }
    pre { background: rgba(128,128,128,.12); padding: 12px; border-radius: 8px; min-height: 120px; white-space: pre-wrap; }
  </style>
</head>
<body>
  <h2>Disk-backed WebView file upload</h2>
  <p>Pick a file once in the host app, then click the page's file input. The host answers <code>Page.OnFileChooser</code> with the staged path and the browser streams it directly from disk to <code>POST /upload</code>.</p>
  <div>
    <button id="hostPick" type="button">1. Choose file in host app…</button>
    <button id="clearPick" type="button">Clear staged choice</button>
  </div>
  <div style="margin: 8px 0 12px">
    <label for="fileInput">2. Embedded page's <code>&lt;input type="file"&gt;</code>: </label>
    <input id="fileInput" type="file">
  </div>
  <pre id="log"></pre>
  <script>
    const logEl = document.getElementById("log");
    const log = (line) => { logEl.textContent += line + "\n"; };
    const input = document.getElementById("fileInput");

    document.getElementById("hostPick").addEventListener("click", async () => {
      try {
        const picked = await mygo.call("Uploader.ChooseFile");
        if (!picked) {
          log("host dialog canceled");
          return;
        }
        log("staged in host: " + picked.name + " (" + picked.size + " bytes)");
      } catch (e) {
        log("error: " + e.message);
      }
    });

    document.getElementById("clearPick").addEventListener("click", async () => {
      await mygo.call("Uploader.ClearChoice");
      log("cleared staged choice (next click opens the system dialog)");
    });

    input.addEventListener("change", async () => {
      const file = input.files[0];
      if (!file) return;
      log("streaming " + file.name + " (" + file.size + " bytes) to /upload…");
      try {
        // Stream the File directly as the request body without buffering it in JS memory.
        const res = await fetch("/upload", { method: "POST", body: file });
        const data = await res.json();
        log("uploaded " + data.bytes + " bytes");
        log("  stream sha256: " + data.sha256);
        if (data.diskSha256) {
          log("  disk   sha256: " + data.diskSha256 + (data.match ? " (MATCH)" : " (MISMATCH)"));
        }
      } catch (e) {
        log("upload failed: " + e.message);
      }
    });
  </script>
</body>
</html>`

func main() {
	sel := &pendingSelection{}

	// Serve the upload form and POST /upload over a real loopback HTTP server
	// rather than package protocol, which buffers request bodies in memory.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	baseURL := "http://" + ln.Addr().String()

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, uploadPage)
	})
	mux.HandleFunc("/upload", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		h := sha256.New()
		n, err := io.Copy(h, r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		gotSHA := hex.EncodeToString(h.Sum(nil))
		resp := struct {
			Bytes      int64  `json:"bytes"`
			SHA256     string `json:"sha256"`
			DiskSHA256 string `json:"diskSha256,omitempty"`
			Match      bool   `json:"match,omitempty"`
		}{
			Bytes:  n,
			SHA256: gotSHA,
		}
		if path := sel.last(); path != "" {
			if diskN, diskSHA, err := sha256File(path); err == nil {
				resp.DiskSHA256 = diskSHA
				resp.Match = diskN == n && diskSHA == gotSHA
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})

	srv := &http.Server{Handler: mux}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Println("http server:", err)
		}
	}()
	defer srv.Close()

	mygo.Bind(&Uploader{sel: sel})

	app := mygo.App
	app.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:  "File Upload",
			Width:  680,
			Height: 460,
			Page: mygo.PageOptions{
				TrustedOrigins: []string{baseURL},
			},
		})
		win.Page().OnDidNavigate(func(string) { sel.clear() })
		win.Page().OnFileChooser(func(fc *mygo.FileChooser) {
			path := sel.take()
			if path == "" {
				return // let the system file dialog open
			}
			if err := fc.SetFiles(path); err != nil {
				log.Println("file chooser:", err)
				fc.Cancel()
			}
		})
		win.Page().LoadURL(baseURL)
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
