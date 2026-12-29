//go:build !js

package mygo

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"mime"
	"net/textproto"
	"net/url"
	"os"
	"path"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"unsafe"

	"github.com/egoist/mygo/internal/bridge"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/schemehost"
	"github.com/egoist/mygo/internal/schemeserve"
)

// Custom schemes are served by the handlers of package protocol, which
// sets the hooks of package schemeserve when the app imports it: package
// mygo imports no net/http, so that apps that handle no scheme of their
// own link none of it. The mygo scheme serves the app's frontend
// (SetFrontend) unless a handler of package protocol serves it.

// schemeHandler returns the handler of scheme, a lower-case name: the
// app's, or the frontend's for the mygo scheme. Nil when none.
func schemeHandler(scheme string) schemeserve.Handler {
	if schemeserve.Lookup != nil {
		if h := schemeserve.Lookup(scheme); h != nil {
			return h
		}
	}
	if scheme == frontendScheme {
		return frontendHandler()
	}
	return nil
}

// isHandled reports whether the app handles scheme (package protocol).
func isHandled(scheme string) bool {
	return schemeserve.Handled != nil && schemeserve.Handled(scheme)
}

// appSchemes returns the schemes windows must handle: the app's and the
// frontend's.
func appSchemes() []string {
	var out []string
	if schemeserve.Schemes != nil {
		out = schemeserve.Schemes()
	}
	if !slices.Contains(out, frontendScheme) {
		out = append(out, frontendScheme)
	}
	return out
}

func (h *windowHandler) SchemeRequest(req *platform.SchemeRequest) {
	if h.w.ipcRequest(req) {
		return
	}
	serveSchemeRequest(h.w, req)
}

// stringOf shares b as a string without copying it: b must not be
// modified while the string exists. A request body is never modified
// once it arrives, and the string's pointer keeps its bytes alive
// until the messages sharing it are decoded.
func stringOf(b []byte) string { return unsafe.String(unsafe.SliceData(b), len(b)) }

// ipcRequest takes a batch of messages the bridge posted with fetch
// (bridge.IPC), a line each with the window's secret, as the script
// message handler takes them one by one, and reports whether req was one.
// Other requests to the path, without the secret, go on to the scheme's
// handler. Main thread only.
func (w *Window) ipcRequest(req *platform.SchemeRequest) bool {
	if req.Method != "POST" || req.Body == nil || w.secret == "" {
		return false
	}
	if u, err := url.Parse(req.URL); err != nil || u.Path != bridge.IPCPath {
		return false
	}
	body, ok := req.BodyBytes()
	if !ok {
		// A body that streams (every backend holds its body in memory):
		// read it whole, and put it back for the handler.
		body, _ = io.ReadAll(req.Body)
		req.Body = platform.BytesBody(body)
	}
	if !bytes.HasPrefix(body, stringBytes(w.secret)) {
		return false
	}
	// Split the batch in place, its messages sharing its bytes: no copy of
	// the whole batch.
	for line := range bytes.SplitSeq(body, []byte{'\n'}) {
		w.handleMessage(stringOf(line))
	}
	req.BodyReservation.Release()
	req.Responder.Respond(statusNoContent, nil)
	req.Responder.Finish()
	return true
}

// serveSchemeRequest runs on the main thread when the webview requests a
// custom scheme.
func serveSchemeRequest(w *Window, req *platform.SchemeRequest) {
	if req.RejectStatus == 0 {
		req.RejectStatus = req.CountBody()
	}
	if req.RejectStatus != 0 {
		// The backend refused the body (protocol.SetBodyLimits): answer
		// without the handler, with CORS headers so the page reads the
		// status.
		header := textproto.MIMEHeader{}
		allowCORS(w, header, &schemeserve.Request{Method: req.Method, Header: req.Header})
		req.Responder.Respond(req.RejectStatus, header)
		req.Responder.Finish()
		return
	}
	scheme, _, _ := strings.Cut(req.URL, ":")
	go serveScheme(w, schemeHandler(strings.ToLower(scheme)), req)
}

// The statuses MyGo answers with itself, as net/http names them.
const (
	statusOK                  = 200
	statusPartialContent      = 206
	statusMovedPermanently    = 301
	statusNoContent           = 204
	statusNotModified         = 304
	statusBadRequest          = 400
	statusNotFound            = 404
	statusRangeNotSatisfiable = 416
	statusInternalServerError = 500
)

func serveScheme(win *Window, h schemeserve.Handler, req *platform.SchemeRequest) {
	rw := &schemeWriter{req: req, header: textproto.MIMEHeader{}}
	defer func() {
		if r := recover(); r != nil {
			log.Printf("mygo: panic serving %s: %v\n%s", req.URL, r, debug.Stack())
			if !rw.wroteHeader {
				rw.header = textproto.MIMEHeader{}
				rw.WriteHeader(statusInternalServerError)
			}
		}
		rw.finish()
	}()
	// The body's bytes count against protocol.SetBodyLimits until the
	// handler returns, panics included.
	defer req.BodyReservation.Release()
	if h == nil {
		rw.WriteHeader(statusNotFound)
		return
	}
	if _, err := url.Parse(req.URL); err != nil {
		rw.WriteHeader(statusBadRequest)
		return
	}
	// Handlers tell the page asking with CallerPage(r.Context()).
	ctx := context.WithValue(context.WithValue(req.Context, callerKey{}, win.top()), pageKey{}, win.pg)
	r := &schemeserve.Request{
		Context:    ctx,
		Method:     req.Method,
		URL:        req.URL,
		Header:     req.Header,
		Body:       req.Body,
		RemoteAddr: "mygo:" + strconv.Itoa(win.id),
	}
	if r.Header == nil {
		r.Header = map[string][]string{}
	}
	// A server request's ContentLength 0 means no body, -1 an unknown
	// length: a backend's ReadCloser hides it, and WebKit leaves the
	// header out for a fetch's body.
	if r.Body != nil {
		if b, ok := r.Body.(interface{ Len() int }); ok {
			r.ContentLength = int64(b.Len())
		} else if cl := textproto.MIMEHeader(r.Header).Get("Content-Length"); cl != "" {
			r.ContentLength, _ = strconv.ParseInt(cl, 10, 64)
		} else {
			r.ContentLength = -1
		}
		if r.ContentLength == 0 {
			r.Body = nil
		}
	}
	if allowCORS(win, rw.header, r) {
		rw.WriteHeader(statusNoContent) // a preflight, answered here
		return
	}
	h(rw, r)
}

// allowCORS lets the app's own pages read responses of custom schemes,
// which are other origins than theirs: the frontend, another scheme, or
// the dev server fetching thumbs://localhost/ for example. It sets the
// CORS headers for those origins, which handlers may still override, and
// reports whether the request is a preflight it answered. Pages of other
// sites get no CORS headers, unless the window trusts them
// (PageOptions.TrustedOrigins).
func allowCORS(win *Window, header textproto.MIMEHeader, r *schemeserve.Request) (preflight bool) {
	reqHeader := textproto.MIMEHeader(r.Header)
	origin := reqHeader.Get("Origin")
	if origin == "" || origin == "null" || !win.isTrusted(appOrigin(origin)) {
		return false
	}
	header.Set("Access-Control-Allow-Origin", origin)
	header.Set("Access-Control-Expose-Headers", "*")
	header.Add("Vary", "Origin")
	method := reqHeader.Get("Access-Control-Request-Method")
	if r.Method != "OPTIONS" || method == "" {
		return false
	}
	header.Set("Access-Control-Allow-Methods", method)
	if h := reqHeader.Get("Access-Control-Request-Headers"); h != "" {
		header.Set("Access-Control-Allow-Headers", h)
	}
	header.Set("Access-Control-Max-Age", "600")
	return true
}

// schemeHosts is set where the webview serves custom schemes at
// http://[<host>.]<scheme>.localhost (WebView2) or
// https://[<host>.]<scheme>.localhost (Android WebView). Elsewhere, such an
// origin is a server on the loopback interface, not the app's.
var schemeHosts = runtime.GOOS == "windows" || runtime.GOOS == "android"

// schemeHostScheme is the scheme of those loopback URLs on this platform.
var schemeHostScheme = defaultSchemeHostScheme()

func defaultSchemeHostScheme() string {
	if runtime.GOOS == "android" {
		return "https"
	}
	return "http"
}

// appOrigin maps the origin WebView2 or Android WebView gives pages of a
// custom scheme, <webScheme>://<scheme>.localhost or
// <webScheme>://<host>.<scheme>.localhost, back to <scheme>://localhost or
// <scheme>://<host>, as the rest of MyGo names it.
func appOrigin(origin string) string {
	if !schemeHosts {
		return origin
	}
	return schemehost.AppOriginOf(origin, schemeHostScheme, isAppScheme)
}

func isAppScheme(scheme string) bool { return scheme == frontendScheme || isHandled(scheme) }

// appURL maps a URL WebView2 or Android WebView gives a page of a custom
// scheme back to that scheme's, as the platform backend does for Page.URL.
func appURL(raw string) string {
	if !schemeHosts {
		return raw
	}
	return schemehost.AppURLOf(raw, schemeHostScheme, isAppScheme)
}

// appURLs maps the URLs of text, a stack, that WebView2 or Android WebView
// gives scripts of custom schemes back to those schemes' (appURL), leaving
// the rest as it is. A URL ends at a space or a parenthesis, as in V8's frames
// ("at f (http://app.localhost/main.js:3:7)"), and only its scheme and host
// change, so the end matters only after the host.
func appURLs(text string) string {
	prefix := schemeHostScheme + "://"
	if !schemeHosts || !strings.Contains(text, prefix) {
		return text
	}
	var b strings.Builder
	for {
		i := strings.Index(text, prefix)
		if i < 0 {
			break
		}
		b.WriteString(text[:i])
		rest := text[i+len(prefix):]
		end := strings.IndexAny(rest, "/?# \t\r\n()")
		if end < 0 {
			end = len(rest)
		}
		host := rest[:end]
		if scheme, h, ok := schemehost.AppHost(host, isAppScheme); ok && !strings.ContainsAny(host, ":@") {
			b.WriteString(scheme + "://" + h)
		} else {
			b.WriteString(prefix + host)
		}
		text = rest[end:]
	}
	b.WriteString(text)
	return b.String()
}

// schemeWriter is the schemeserve.ResponseWriter of custom scheme requests. Body
// bytes are buffered and handed to the main thread in chunks, or written
// to backends that take them on this goroutine.
type schemeWriter struct {
	req         *platform.SchemeRequest
	header      textproto.MIMEHeader
	status      int
	wroteHeader bool
	buf         []byte
	// chunked is set once the body filled a chunk: the next ones are
	// allocated whole.
	chunked    bool
	sentHeader bool
	finished   bool
	// body takes the body from this goroutine, if the backend can
	// (platform.SchemeBodyWriter); err is its first error.
	body platform.SchemeBodyWriter
	err  error
	// queued holds a token per chunk waiting for the main thread.
	queued chan struct{}
}

const (
	schemeChunk = 256 << 10
	// A handler faster than the main thread waits once this many chunks
	// wait for it, so a large body does not pile up in memory.
	schemeQueued = 4
)

func (w *schemeWriter) Header() map[string][]string { return w.header }

func (w *schemeWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	w.status = status
}

func (w *schemeWriter) Write(p []byte) (int, error) {
	if err := w.writeErr(); err != nil {
		return 0, err
	}
	if !w.wroteHeader {
		w.WriteHeader(statusOK)
	}
	for n := 0; n < len(p); {
		if w.buf == nil && w.chunked {
			w.buf = make([]byte, 0, schemeChunk)
		}
		k := min(len(p)-n, schemeChunk-len(w.buf))
		w.buf = append(w.buf, p[n:n+k]...)
		n += k
		if len(w.buf) == schemeChunk {
			w.chunked = true
			w.Flush()
			if err := w.writeErr(); err != nil {
				return n, err
			}
		}
	}
	return len(p), nil
}

// writeErr reports why the body can no longer be written.
func (w *schemeWriter) writeErr() error {
	if w.err != nil {
		return w.err
	}
	return w.req.Context.Err()
}

// cloneHeader copies h, as http.Header.Clone: the values of all its keys
// share one slice.
func cloneHeader(h map[string][]string) map[string][]string {
	if h == nil {
		return nil
	}
	n := 0
	for _, v := range h {
		n += len(v)
	}
	all := make([]string, n)
	out := make(map[string][]string, len(h))
	for k, v := range h {
		if v == nil {
			out[k] = nil
			continue
		}
		n = copy(all, v)
		out[k] = all[:n:n]
		all = all[n:]
	}
	return out
}

// Flush sends buffered data to the page, as an http.Flusher.
func (w *schemeWriter) Flush() {
	if !w.wroteHeader {
		w.WriteHeader(statusOK)
	}
	if !w.sentHeader {
		w.sentHeader = true
		if w.header.Get("Content-Type") == "" && w.status != statusNoContent && w.status != statusNotModified {
			w.header.Set("Content-Type", sniffContentType(w.buf))
		}
		status, header, resp := w.status, cloneHeader(w.header), w.req.Responder
		if body, ok := resp.(platform.SchemeBodyWriter); ok {
			// The body goes to the backend from here, once it responded.
			onMain(func() { resp.Respond(status, header) })
			w.body = body
		} else {
			postMain(func() { resp.Respond(status, header) })
		}
	}
	switch {
	case len(w.buf) == 0:
	case w.body != nil:
		if w.err == nil {
			w.err = w.body.WriteBody(w.buf)
		}
		w.buf = w.buf[:0] // written: the buffer is free again
	default:
		chunk, resp := w.buf, w.req.Responder
		w.buf = nil
		if w.queued == nil {
			w.queued = make(chan struct{}, schemeQueued)
		}
		w.queued <- struct{}{}
		if !postMain(func() { resp.Write(chunk); <-w.queued }) {
			<-w.queued
		}
	}
}

func (w *schemeWriter) finish() {
	if w.finished {
		return
	}
	w.finished = true
	w.Flush()
	resp := w.req.Responder
	postMain(resp.Finish)
}

// frontendHandler serves mygo:// when the app has no handler of its own.
func frontendHandler() schemeserve.Handler {
	frontend.Lock()
	fsys := frontend.fsys
	frontend.Unlock()
	if fsys == nil && IsDev() {
		// `mygo dev` without a dev server: the files on disk.
		if dir := os.Getenv("MYGO_FRONTEND_DIST"); dir != "" {
			fsys = os.DirFS(dir)
		}
	}
	if fsys == nil {
		return noFrontend
	}
	return func(w schemeserve.ResponseWriter, r *schemeserve.Request) { serveFiles(fsys, w, r) }
}

func noFrontend(w schemeserve.ResponseWriter, r *schemeserve.Request) {
	textproto.MIMEHeader(w.Header()).Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(statusNotFound)
	_, _ = w.Write([]byte(`<!doctype html>
<meta charset="utf-8">
<title>No frontend</title>
<style>body{font:15px/1.5 system-ui,sans-serif;margin:3em;color:#444}code{font-size:90%}</style>
<h1>No frontend</h1>
<p>Run the app with <code>mygo dev</code>, which loads <code>devUrl</code> from mygo.config.ts,
or build it with <code>mygo build</code>, which embeds <code>frontendDist</code>.</p>
`))
}

func (h *windowHandler) SchemeDownload(rawURL string) { go downloadScheme(h, rawURL) }

// downloadScheme serves a URL of a custom scheme into a download.
func downloadScheme(h *windowHandler, rawURL string) {
	scheme, _, _ := strings.Cut(rawURL, ":")
	handler := schemeHandler(strings.ToLower(scheme))
	finish := func(path string, err error) {
		postMain(func() { h.DownloadFinished(rawURL, path, err) })
	}
	// As serveScheme: handlers tell the page with CallerPage(r.Context()).
	ctx := context.WithValue(context.WithValue(context.Background(), callerKey{}, h.w.top()), pageKey{}, h.w.pg)
	if _, err := url.Parse(rawURL); err != nil || handler == nil {
		finish("", fmt.Errorf("mygo: cannot download %s", rawURL))
		return
	}
	req := &schemeserve.Request{
		Context:    ctx,
		Method:     "GET",
		URL:        rawURL,
		Header:     map[string][]string{},
		RemoteAddr: "mygo:" + strconv.Itoa(h.w.id),
	}
	rw := &downloadWriter{h: h, url: rawURL, header: textproto.MIMEHeader{}}
	func() {
		// As serveScheme: a handler that panics fails its download, not
		// the app, which a panic on this goroutine would end.
		defer func() {
			if r := recover(); r != nil {
				log.Printf("mygo: panic serving %s: %v\n%s", rawURL, r, debug.Stack())
				rw.wrote = true // what was not started does not start
				if rw.err == nil {
					rw.err = fmt.Errorf("mygo: downloading %s: panic: %v", rawURL, r)
				}
			}
		}()
		handler(rw, req)
	}()
	rw.WriteHeader(statusOK) // nothing written
	if rw.file == nil {
		if rw.err != nil {
			finish(rw.path, rw.err) // "" unless the file could not be made
		}
		return // canceled
	}
	if err := rw.file.Close(); rw.err == nil {
		rw.err = err
	}
	if rw.err != nil {
		os.Remove(rw.path)
	}
	finish(rw.path, rw.err)
}

// downloadWriter writes a response into the file OnWillDownload chose.
// A scheme download is the app's own handler served into a file, so its
// controls (DownloadControl) report what it wrote and hold its Write
// while it is paused.
type downloadWriter struct {
	h      *windowHandler
	url    string
	header textproto.MIMEHeader
	wrote  bool
	path   string
	file   *os.File
	err    error
	// ctl is its controls' write, nil unless the app controls it.
	ctl func(w *downloadWriter, n int) error
}

func (d *downloadWriter) Header() map[string][]string { return d.header }

// Flush has nothing to send: the body is written to the file as it comes.
func (d *downloadWriter) Flush() {}

func (d *downloadWriter) WriteHeader(status int) {
	if d.wrote {
		return
	}
	d.wrote = true
	if status >= 400 {
		d.err = fmt.Errorf("mygo: downloading %s: %d", d.url, status)
		return
	}
	name := ""
	if _, params, err := mime.ParseMediaType(d.header.Get("Content-Disposition")); err == nil {
		name = params["filename"]
	}
	if name == "" {
		if u, err := url.Parse(d.url); err == nil {
			name = path.Base(u.Path)
		}
	}
	onMain(func() {
		servingScheme = true // DownloadStarted resets it
		d.path = d.h.DownloadStarted(d.url, name)
		d.ctl, schemeControl = schemeControl, nil
	})
	if d.path == "" {
		return
	}
	d.file, d.err = os.Create(d.path)
	if d.err != nil {
		d.file = nil
	}
}

func (d *downloadWriter) Write(b []byte) (int, error) {
	d.WriteHeader(statusOK)
	if d.file == nil || d.err != nil {
		return len(b), nil // canceled: drain
	}
	if d.ctl != nil {
		if d.err = d.ctl(d, len(b)); d.err != nil {
			return len(b), nil
		}
	}
	n, err := d.file.Write(b)
	if err != nil {
		d.err = err
	}
	return n, err
}

// write runs before each write of n bytes of a scheme download, on its
// writer's goroutine: it holds the writer while the download is paused,
// returns ErrDownloadCanceled once it was canceled, and reports the
// progress every 64 KiB; the end reports the rest (ended).
func (c *DownloadControl) write(w *downloadWriter, n int) error {
	c.mu.Lock()
	for c.paused && !c.stopped {
		wake := c.wake
		c.mu.Unlock()
		<-wake
		c.mu.Lock()
	}
	stopped := c.stopped
	c.mu.Unlock()
	if stopped {
		return ErrDownloadCanceled
	}
	if c.written == 0 {
		c.length, _ = strconv.ParseInt(w.header.Get("Content-Length"), 10, 64)
	}
	c.written += int64(n)
	if c.written-c.reported >= 64<<10 {
		c.reported = c.written
		received, total := c.written, c.length
		postMain(func() { downloadProgressed(w.h, w.url, w.path, received, total) })
	}
	return nil
}
