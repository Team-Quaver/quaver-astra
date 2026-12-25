// Package schemeserve joins package mygo, which serves the requests of
// the app's custom schemes, to package protocol, whose handlers answer
// them with net/http. Package mygo imports no net/http, so that apps that
// handle no scheme of their own link none of it (about 1 MB): package
// protocol sets these hooks when an app imports it.
package schemeserve

import (
	"context"
	"io"
)

// Request is a request of a page, or of a download, to a custom scheme.
type Request struct {
	Context context.Context
	Method  string
	URL     string
	// Header has canonical keys, as an http.Header.
	Header map[string][]string
	// Body is nil when ContentLength is 0. ContentLength is -1 when the
	// length is unknown.
	Body          io.ReadCloser
	ContentLength int64
	// RemoteAddr names the window asking, as "mygo:<id>".
	RemoteAddr string
}

// ResponseWriter writes the response of a Request, as an
// http.ResponseWriter and http.Flusher.
type ResponseWriter interface {
	// Header has canonical keys, as an http.Header.
	Header() map[string][]string
	WriteHeader(status int)
	Write(p []byte) (int, error)
	Flush()
}

// Handler serves the requests of a scheme.
type Handler func(w ResponseWriter, r *Request)

// The hooks of package protocol, nil until the app imports it. They are
// set by its init and only read afterwards.
var (
	// Lookup returns the handler of scheme, a lower-case name, or nil.
	Lookup func(scheme string) Handler
	// Handled reports whether scheme, of any case, has a handler.
	Handled func(scheme string) bool
	// Schemes returns the schemes that have a handler.
	Schemes func() []string
	// Sniff tells the content type of a body that names none, as
	// http.DetectContentType.
	Sniff func(b []byte) string
)
