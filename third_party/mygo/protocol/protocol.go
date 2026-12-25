// Package protocol serves custom URL schemes, such as app://, from Go with
// net/http handlers, for the pages of an app's windows:
//
//	protocol.Handle("thumbs", protocol.FileServer(os.DirFS(cacheDir)))
//	win.Page().LoadURL("thumbs://localhost/")
//
// Pages served this way are loaded like regular web pages: they can use
// fetch, ES modules and relative URLs. Handlers run on their own
// goroutines and responses are streamed to the page; mygo.CallerPage and
// mygo.CallerWindow of the request's Context tell which page asks.
//
// It is a package of its own so that apps that handle no scheme link no
// net/http: the app's frontend (mygo.SetFrontend), which the mygo scheme
// serves, needs none of it.
package protocol

import (
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"sync"

	"github.com/egoist/mygo/internal/schemeserve"
)

var handlers struct {
	sync.RWMutex
	m map[string]http.Handler
}

var reservedSchemes = map[string]bool{
	"http": true, "https": true, "file": true, "about": true, "data": true, "blob": true,
	"javascript": true, "ws": true, "wss": true, "ftp": true, "mailto": true, "webkit": true,
}

func init() {
	schemeserve.Lookup = lookup
	schemeserve.Handled = IsHandled
	schemeserve.Schemes = schemes
	schemeserve.Sniff = http.DetectContentType
}

// Handle serves requests for scheme with handler. Schemes must be
// registered before the windows that use them are created.
//
// The mygo scheme serves the app's frontend (mygo.SetFrontend) unless it
// is handled here.
func Handle(scheme string, handler http.Handler) error {
	scheme = strings.ToLower(scheme)
	if !validScheme(scheme) {
		return fmt.Errorf("mygo: invalid scheme %q", scheme)
	}
	if reservedSchemes[scheme] {
		return fmt.Errorf("mygo: scheme %q is reserved", scheme)
	}
	handlers.Lock()
	if handlers.m == nil {
		handlers.m = map[string]http.Handler{}
	}
	handlers.m[scheme] = handler
	handlers.Unlock()
	return nil
}

// HandleFunc is Handle for a handler function.
func HandleFunc(scheme string, fn func(http.ResponseWriter, *http.Request)) error {
	return Handle(scheme, http.HandlerFunc(fn))
}

// Unhandle removes the handler of scheme. Pages requesting it get an error.
func Unhandle(scheme string) {
	handlers.Lock()
	delete(handlers.m, strings.ToLower(scheme))
	handlers.Unlock()
}

// IsHandled reports whether scheme has a handler.
func IsHandled(scheme string) bool {
	handlers.RLock()
	defer handlers.RUnlock()
	_, ok := handlers.m[strings.ToLower(scheme)]
	return ok
}

func validScheme(s string) bool {
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '+' || r == '-' || r == '.') {
			return false
		}
	}
	return true
}

func schemes() []string {
	handlers.RLock()
	defer handlers.RUnlock()
	out := make([]string, 0, len(handlers.m))
	for s := range handlers.m {
		out = append(out, s)
	}
	return out
}

// lookup returns the handler of scheme as package mygo calls it.
func lookup(scheme string) schemeserve.Handler {
	handlers.RLock()
	h := handlers.m[scheme]
	handlers.RUnlock()
	if h == nil {
		return nil
	}
	return func(w schemeserve.ResponseWriter, req *schemeserve.Request) {
		body := req.Body
		if body == nil || req.ContentLength == 0 {
			body = http.NoBody
		}
		r, err := http.NewRequestWithContext(req.Context, req.Method, req.URL, body)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		r.Header = req.Header
		if r.Header == nil {
			r.Header = http.Header{}
		}
		r.RequestURI = r.URL.RequestURI()
		r.RemoteAddr = req.RemoteAddr
		r.ContentLength = req.ContentLength
		h.ServeHTTP(&responseWriter{w}, r)
	}
}

// responseWriter is the http.ResponseWriter and http.Flusher of a
// scheme's request.
type responseWriter struct{ w schemeserve.ResponseWriter }

func (w *responseWriter) Header() http.Header         { return w.w.Header() }
func (w *responseWriter) WriteHeader(status int)      { w.w.WriteHeader(status) }
func (w *responseWriter) Write(p []byte) (int, error) { return w.w.Write(p) }
func (w *responseWriter) Flush()                      { w.w.Flush() }

// FileServer serves files from fsys and falls back to index.html for
// unknown paths without an extension, so client side routers work. Files
// are served with their content type and support range requests. Pages
// cannot play audio and video from a custom scheme on Linux: serve them
// over loopback HTTP, with net/http and this handler (docs/frontend.md).
func FileServer(fsys fs.FS) http.Handler {
	files := http.FileServerFS(fsys)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name == "" {
			name = "."
		}
		if _, err := fs.Stat(fsys, name); err != nil && path.Ext(name) == "" {
			index, err := fs.ReadFile(fsys, "index.html")
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(index)
			return
		}
		files.ServeHTTP(w, r)
	})
}
