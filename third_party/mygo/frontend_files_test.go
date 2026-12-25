//go:build !js

package mygo

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/egoist/mygo/internal/schemeserve"
	"github.com/egoist/mygo/protocol"
)

type filesRecorder struct {
	header map[string][]string
	status int
	body   bytes.Buffer
}

func (r *filesRecorder) Header() map[string][]string { return r.header }
func (r *filesRecorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
}

func (r *filesRecorder) Write(p []byte) (int, error) {
	r.WriteHeader(statusOK)
	return r.body.Write(p)
}
func (r *filesRecorder) Flush() {}

// The frontend's file server, which package mygo has without net/http,
// answers the frontend's requests as protocol.FileServer does with it:
// statuses, the headers that matter and bodies.
func TestServeFilesAsFileServer(t *testing.T) {
	big := strings.Repeat("0123456789", 100)
	fsys := fstest.MapFS{
		"index.html":           {Data: []byte("<!doctype html><title>app</title>")},
		"assets/app.js":        {Data: []byte("console.log(1)")},
		"assets/app.css":       {Data: []byte("body{}")},
		"assets/logo.svg":      {Data: []byte("<svg></svg>")},
		"assets/data.json":     {Data: []byte(`{"a":1}`)},
		"video.mp4":            {Data: []byte(big)},
		"about/index.html":     {Data: []byte("<!doctype html><title>about</title>")},
		"notes/README":         {Data: []byte("plain text\n")},
		"notes/page.unknownxt": {Data: []byte("<html><body>hi</body></html>")},
		"notes/blob.unknownxt": {Data: []byte{0, 1, 2, 3, 4}},
		"empty.txt":            {Data: nil},
	}
	ref := protocol.FileServer(fsys)
	type req struct {
		method, path string
		header       map[string]string
	}
	for _, c := range []req{
		{"GET", "/", nil},
		{"GET", "", nil},
		{"GET", "/index.html", nil},
		{"GET", "/index.html?x=1", nil},
		{"GET", "/assets/app.js", nil},
		{"GET", "/assets/app.css", nil},
		{"GET", "/assets/logo.svg", nil},
		{"GET", "/assets/data.json", nil},
		{"GET", "/assets/missing.js", nil},
		{"GET", "/settings", nil},     // a client-side route
		{"GET", "/settings/a/b", nil}, // a nested one
		{"GET", "/about", nil},
		{"GET", "/about?tab=1", nil},
		{"GET", "/about/", nil},
		{"GET", "/assets/app.js/", nil},
		{"GET", "/notes/README", nil},
		{"GET", "/notes/page.unknownxt", nil},
		{"GET", "/notes/blob.unknownxt", nil},
		{"GET", "/empty.txt", nil},
		{"GET", "/../index.html", nil},
		{"HEAD", "/video.mp4", nil},
		{"GET", "/video.mp4", nil},
		{"GET", "/video.mp4", map[string]string{"Range": "bytes=0-9"}},
		{"GET", "/video.mp4", map[string]string{"Range": "bytes=990-"}},
		{"GET", "/video.mp4", map[string]string{"Range": "bytes=-5"}},
		{"GET", "/video.mp4", map[string]string{"Range": "bytes=10-5000"}},
		{"GET", "/video.mp4", map[string]string{"Range": "bytes=1000-"}},
		{"HEAD", "/video.mp4", map[string]string{"Range": "bytes=100-199"}},
	} {
		name := c.method + " " + c.path
		for k, v := range c.header {
			name += " " + k + ": " + v
		}
		t.Run(name, func(t *testing.T) {
			hr := httptest.NewRequest(c.method, "mygo://localhost"+c.path, nil)
			for k, v := range c.header {
				hr.Header.Set(k, v)
			}
			want := httptest.NewRecorder()
			ref.ServeHTTP(want, hr)

			r := &schemeserve.Request{Context: context.Background(), Method: c.method, URL: "mygo://localhost" + c.path, Header: map[string][]string{}}
			for k, v := range c.header {
				textproto.MIMEHeader(r.Header).Set(k, v)
			}
			got := &filesRecorder{header: map[string][]string{}}
			serveFiles(fsys, got, r)
			if got.status == 0 {
				got.status = statusOK
			}
			if got.status != want.Code {
				t.Fatalf("status %d, FileServer's %d", got.status, want.Code)
			}
			for _, h := range []string{"Content-Type", "Content-Range", "Location", "Accept-Ranges"} {
				if g, w := textproto.MIMEHeader(got.header).Get(h), want.Header().Get(h); g != w {
					t.Errorf("%s %q, FileServer's %q", h, g, w)
				}
			}
			// net/http leaves Content-Length out of the responses it writes
			// whole (the SPA's index.html), and writes it otherwise.
			if g, w := textproto.MIMEHeader(got.header).Get("Content-Length"), want.Header().Get("Content-Length"); w != "" && g != w {
				t.Errorf("Content-Length %q, FileServer's %q", g, w)
			}
			if !bytes.Equal(got.body.Bytes(), want.Body.Bytes()) {
				t.Errorf("body %q, FileServer's %q", got.body.Bytes(), want.Body.Bytes())
			}
		})
	}
}

// What net/http would sniff of a body: package mygo tells HTML, other text
// and bytes apart without it, for the frontend's files of extensions the
// system does not know.
func TestSniffContentTypeWithoutNetHTTP(t *testing.T) {
	defer func(s func([]byte) string) { schemeserve.Sniff = s }(schemeserve.Sniff)
	schemeserve.Sniff = nil
	for _, b := range []string{
		"<!DOCTYPE html><p>x", "  \n<html>", "<HEAD>", "<script>1</script>", "<!-- c -->",
		"plain text\n", "", "{\"a\":1}", "\x00\x01\x02", "a\x1bb",
	} {
		if got, want := sniffContentType([]byte(b)), http.DetectContentType([]byte(b)); got != want {
			t.Errorf("sniffContentType(%q) = %q, http.DetectContentType's %q", b, got, want)
		}
	}
}

func TestParseRange(t *testing.T) {
	for _, c := range []struct {
		s             string
		size          int64
		start, length int64
		ok            bool
	}{
		{"bytes=0-9", 100, 0, 10, true},
		{"bytes=90-", 100, 90, 10, true},
		{"bytes=-10", 100, 90, 10, true},
		{"bytes=-1000", 100, 0, 100, true},
		{"bytes=50-1000", 100, 50, 50, true},
		{"bytes=100-", 100, 0, 0, false},
		{"bytes=-0", 100, 0, 0, false},
		{"bytes=0-1,5-6", 100, 0, -1, true},
		{"items=0-1", 100, 0, -1, true},
		{"bytes=5-1", 100, 0, -1, true},
		{"bytes=x-1", 100, 0, -1, true},
	} {
		start, length, ok := parseRange(c.s, c.size)
		if start != c.start || length != c.length || ok != c.ok {
			t.Errorf("parseRange(%q, %d) = %d, %d, %v; want %d, %d, %v", c.s, c.size, start, length, ok, c.start, c.length, c.ok)
		}
	}
}
