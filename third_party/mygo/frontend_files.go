//go:build !js

package mygo

import (
	"bytes"
	"io"
	"io/fs"
	"mime"
	"net/textproto"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/egoist/mygo/internal/schemeserve"
)

// serveFiles serves the app's frontend from fsys, as protocol.FileServer
// serves files with net/http, which package mygo leaves out (see
// schemeserve): a file with the content type of its extension, or else of
// its first bytes; index.html for a directory, and for an unknown path
// without an extension, so that client side routers work; and a single
// range of bytes, which media elements ask for. A directory without
// index.html is not found rather than listed.
func serveFiles(fsys fs.FS, w schemeserve.ResponseWriter, r *schemeserve.Request) {
	header := textproto.MIMEHeader(w.Header())
	u, err := url.Parse(r.URL)
	if err != nil {
		w.WriteHeader(statusBadRequest)
		return
	}
	upath := u.Path
	if !strings.HasPrefix(upath, "/") {
		upath = "/" + upath
	}
	name := strings.TrimPrefix(path.Clean(upath), "/")
	if name == "" {
		name = "."
	}
	info, err := fs.Stat(fsys, name)
	if err != nil && path.Ext(name) == "" {
		if info, err = fs.Stat(fsys, "index.html"); err != nil || info.IsDir() {
			notFound(w)
			return
		}
		header.Set("Content-Type", "text/html; charset=utf-8")
		serveFile(fsys, "index.html", info, w, r, false)
		return
	}
	if strings.HasSuffix(upath, "/index.html") {
		redirect(w, u, "./") // as net/http: a directory's index is the directory
		return
	}
	if err != nil {
		notFound(w)
		return
	}
	if info.IsDir() {
		if !strings.HasSuffix(upath, "/") {
			redirect(w, u, path.Base(upath)+"/")
			return
		}
		name = path.Join(name, "index.html")
		if info, err = fs.Stat(fsys, name); err != nil || info.IsDir() {
			notFound(w)
			return
		}
	} else if strings.HasSuffix(upath, "/") {
		redirect(w, u, "../"+path.Base(upath))
		return
	}
	serveFile(fsys, name, info, w, r, true)
}

// serveFile serves the file name of fsys, whose info is info, the range
// that r asks for if ranges is set.
func serveFile(fsys fs.FS, name string, info fs.FileInfo, w schemeserve.ResponseWriter, r *schemeserve.Request, ranges bool) {
	header := textproto.MIMEHeader(w.Header())
	f, err := fsys.Open(name)
	if err != nil {
		notFound(w)
		return
	}
	defer func() { f.Close() }()
	size := info.Size()
	if header.Get("Content-Type") == "" {
		ctype := mime.TypeByExtension(path.Ext(name))
		if ctype == "" {
			// The first bytes tell, as net/http sniffs them: read them, then
			// start again.
			var buf [512]byte
			n, _ := io.ReadFull(f, buf[:])
			ctype = sniffContentType(buf[:n])
			if s, ok := f.(io.Seeker); ok {
				_, err = s.Seek(0, io.SeekStart)
			} else {
				f.Close()
				f, err = fsys.Open(name)
			}
			if err != nil {
				w.WriteHeader(statusInternalServerError)
				return
			}
		}
		header.Set("Content-Type", ctype)
	}
	status, start, length := statusOK, int64(0), size
	if ranges {
		header.Set("Accept-Ranges", "bytes")
		if rng := textproto.MIMEHeader(r.Header).Get("Range"); rng != "" && textproto.MIMEHeader(r.Header).Get("If-Range") == "" {
			s, l, ok := parseRange(rng, size)
			switch {
			case !ok:
				// As http.Error answers it.
				header.Del("Accept-Ranges")
				header.Set("Content-Type", "text/plain; charset=utf-8")
				header.Set("X-Content-Type-Options", "nosniff")
				header.Set("Content-Range", "bytes */"+strconv.FormatInt(size, 10))
				w.WriteHeader(statusRangeNotSatisfiable)
				_, _ = io.WriteString(w, "invalid range: failed to overlap\n")
				return
			case l >= 0:
				status, start, length = statusPartialContent, s, l
				header.Set("Content-Range", "bytes "+strconv.FormatInt(s, 10)+"-"+strconv.FormatInt(s+l-1, 10)+"/"+strconv.FormatInt(size, 10))
			}
		}
	}
	header.Set("Content-Length", strconv.FormatInt(length, 10))
	w.WriteHeader(status)
	if r.Method == "HEAD" {
		return
	}
	if start > 0 {
		if s, ok := f.(io.Seeker); ok {
			if _, err := s.Seek(start, io.SeekStart); err != nil {
				return
			}
		} else if _, err := io.CopyN(io.Discard, f, start); err != nil {
			return
		}
	}
	_, _ = io.CopyN(w, f, length)
}

// parseRange parses the value of a Range header for a body of size bytes.
// It returns the one range it asks for, or a length of -1 when the whole
// body is served instead: several ranges, which a server may answer with
// the whole body, or a header it does not understand. ok is false when
// the range is outside the body.
func parseRange(s string, size int64) (start, length int64, ok bool) {
	spec, found := strings.CutPrefix(s, "bytes=")
	if !found || strings.Contains(spec, ",") {
		return 0, -1, true
	}
	first, last, found := strings.Cut(strings.TrimSpace(spec), "-")
	if !found {
		return 0, -1, true
	}
	first, last = strings.TrimSpace(first), strings.TrimSpace(last)
	if first == "" {
		// The last bytes: -n.
		n, err := strconv.ParseInt(last, 10, 64)
		if err != nil || n < 0 {
			return 0, -1, true
		}
		if n == 0 || size == 0 {
			return 0, 0, false
		}
		n = min(n, size)
		return size - n, n, true
	}
	i, err := strconv.ParseInt(first, 10, 64)
	if err != nil || i < 0 {
		return 0, -1, true
	}
	if i >= size {
		return 0, 0, false
	}
	j := size - 1
	if last != "" {
		if j, err = strconv.ParseInt(last, 10, 64); err != nil || j < i {
			return 0, -1, true
		}
		j = min(j, size-1)
	}
	return i, j - i + 1, true
}

func notFound(w schemeserve.ResponseWriter) {
	header := textproto.MIMEHeader(w.Header())
	header.Set("Content-Type", "text/plain; charset=utf-8")
	header.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(statusNotFound)
	_, _ = io.WriteString(w, "404 page not found\n")
}

// redirect sends the request to location, relative to its URL u, with u's
// query.
func redirect(w schemeserve.ResponseWriter, u *url.URL, location string) {
	if u.RawQuery != "" {
		location += "?" + u.RawQuery
	}
	textproto.MIMEHeader(w.Header()).Set("Location", location)
	w.WriteHeader(statusMovedPermanently)
}

// sniffContentType tells the content type of a body that names none: as
// http.DetectContentType when the app links net/http for its schemes
// (package protocol), which every response of their handlers does. The
// frontend's files, whose extensions tell their types, are otherwise
// HTML, other text or bytes.
func sniffContentType(b []byte) string {
	if schemeserve.Sniff != nil {
		return schemeserve.Sniff(b)
	}
	b = b[:min(len(b), 512)]
	t := bytes.TrimLeft(b, "\t\n\x0c\r ")
	for _, sig := range []string{"<!doctype html", "<html", "<head", "<body", "<script", "<!--"} {
		if len(t) >= len(sig) && strings.EqualFold(string(t[:len(sig)]), sig) {
			return "text/html; charset=utf-8"
		}
	}
	for _, c := range b {
		if c <= 0x08 || c == 0x0b || 0x0e <= c && c <= 0x1a || 0x1c <= c && c <= 0x1f {
			return "application/octet-stream"
		}
	}
	return "text/plain; charset=utf-8"
}
