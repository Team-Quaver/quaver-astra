//go:build !js

package mygo

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/bridge"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/protocol"
)

// Handlers see a body's length, which backends know, as servers' requests
// carry it: ContentLength 0 would mean no body, and httputil.ReverseProxy
// would forward none (#2177).
func TestProtocolContentLength(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(w, r.Body)
	}))
	defer upstream.Close()
	target, _ := url.Parse(upstream.URL)
	proxy := httputil.NewSingleHostReverseProxy(target)

	var length int64
	var noBody bool
	if err := protocol.HandleFunc("bodylen", func(w http.ResponseWriter, r *http.Request) {
		length, noBody = r.ContentLength, r.Body == http.NoBody
		if r.URL.Path == "/proxy" {
			r.Host = target.Host
			proxy.ServeHTTP(w, r)
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer protocol.Unhandle("bodylen")
	_, fw := testWindow(t, WindowOptions{})
	serve := func(path string, header http.Header, body io.ReadCloser) *recorder {
		t.Helper()
		rec := &recorder{finished: make(chan struct{})}
		if header == nil {
			header = http.Header{}
		}
		req := &platform.SchemeRequest{Context: context.Background(), Method: "POST", URL: "bodylen://localhost" + path, Header: header, Body: body, Responder: rec}
		onMain(func() { fw.H.SchemeRequest(req) })
		select {
		case <-rec.finished:
		case <-time.After(wait.Guard):
			t.Fatal("request did not finish")
		}
		return rec
	}

	const payload = `{"a":1}`
	rec := serve("/proxy", nil, platform.BytesBody([]byte(payload)))
	if length != int64(len(payload)) || rec.status != 200 || rec.body.String() != payload {
		t.Errorf("proxied: ContentLength %d, upstream answered %d %q", length, rec.status, rec.body.String())
	}
	serve("/", nil, platform.BytesBody(nil))
	if length != 0 || !noBody {
		t.Errorf("empty body: ContentLength %d, NoBody %v", length, noBody)
	}
	serve("/", nil, nil)
	if length != 0 || !noBody {
		t.Errorf("no body: ContentLength %d, NoBody %v", length, noBody)
	}
	// A body of another kind: the header tells its length, or it is unknown.
	serve("/", http.Header{"Content-Length": {"7"}}, io.NopCloser(strings.NewReader(payload)))
	if length != 7 {
		t.Errorf("Content-Length header: ContentLength %d", length)
	}
	serve("/", nil, io.NopCloser(strings.NewReader(payload)))
	if length != -1 {
		t.Errorf("unknown length: ContentLength %d", length)
	}
}

func TestProtocolReservationRelease(t *testing.T) {
	if err := protocol.SetBodyLimits(protocol.BodyLimits{MaxInFlightRequestBodyBytes: 1}); err != nil {
		t.Fatal(err)
	}
	defer protocol.SetBodyLimits(protocol.BodyLimits{})
	_, fw := testWindow(t, WindowOptions{})
	for _, mode := range []string{"finish", "panic", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			started := make(chan struct{})
			if err := protocol.HandleFunc("reserved", func(w http.ResponseWriter, r *http.Request) {
				close(started)
				switch mode {
				case "panic":
					panic("handler failed")
				case "cancel":
					<-r.Context().Done()
				}
			}); err != nil {
				t.Fatal(err)
			}
			defer protocol.Unhandle("reserved")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			rec := &recorder{finished: make(chan struct{})}
			req := &platform.SchemeRequest{Context: ctx, Method: "POST", URL: "reserved://localhost/", Body: platform.BytesBody([]byte("x")), Responder: rec}
			if status := req.BodyReservation.Reserve(1); status != 0 {
				t.Fatal(status)
			}
			onMain(func() { fw.H.SchemeRequest(req) })
			wait.For(t, "handler entry", started)
			cancel()
			wait.For(t, "response completion", rec.finished)
			var next platform.SchemeBodyReservation
			defer next.Release()
			if status := next.Reserve(1); status != 0 {
				t.Fatalf("after %s: status %d", mode, status)
			}
		})
	}
}

// A body the backend refused (protocol.SetBodyLimits) is answered with
// its status, and the handler never runs.
func TestProtocolRejectedBody(t *testing.T) {
	called := false
	if err := protocol.HandleFunc("rejected", func(w http.ResponseWriter, r *http.Request) {
		called = true
	}); err != nil {
		t.Fatal(err)
	}
	defer protocol.Unhandle("rejected")
	_, fw := testWindow(t, WindowOptions{})
	rec := &recorder{finished: make(chan struct{})}
	req := &platform.SchemeRequest{Context: t.Context(), Method: "POST", URL: "rejected://localhost/", RejectStatus: 413, Responder: rec}
	onMain(func() { fw.H.SchemeRequest(req) })
	wait.For(t, "response", rec.finished)
	if rec.status != 413 || called {
		t.Errorf("status %d, handler called %v", rec.status, called)
	}
}

// A backend does not count the bodies posted to the bridge's path, whose
// messages the limits leave alone: those that are not the bridge's count
// before their handler runs, while backends that do not defer counting
// (as phones' hosts) are left alone.
func TestProtocolBridgePathBody(t *testing.T) {
	if err := protocol.SetBodyLimits(protocol.BodyLimits{MaxInFlightRequestBodyBytes: 8}); err != nil {
		t.Fatal(err)
	}
	defer protocol.SetBodyLimits(protocol.BodyLimits{})
	svc := &testService{}
	bindForTest(t, "BridgeBodySvc", svc)
	var called int
	if err := protocol.HandleFunc("bridgepath", func(w http.ResponseWriter, r *http.Request) {
		called++
		if r.URL.Path == bridge.IPCPath {
			var other platform.SchemeBodyReservation
			if status := other.Reserve(1); status != 503 {
				t.Errorf("another body beside the one being served: status %d, want 503", status)
				other.Release()
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer protocol.Unhandle("bridgepath")
	_, fw := readyWindow(t, WindowOptions{})

	// A genuine bridge message larger than the limit is handled and leaves
	// the budget untouched.
	ipcBody := secret(fw) + `{"t":"call","id":1,"k":"tok","m":"BridgeBodySvc.Sum","a":[2,3]}`
	rec := &recorder{finished: make(chan struct{})}
	req := &platform.SchemeRequest{Context: t.Context(), Method: "POST", URL: "bridgepath://localhost" + bridge.IPCPath, Body: platform.BytesBody([]byte(ipcBody)), BodyUncounted: true, Responder: rec}
	onMain(func() { fw.H.SchemeRequest(req) })
	wait.For(t, "ipc response", rec.finished)
	if rec.status != http.StatusNoContent || called != 0 {
		t.Fatalf("ipc message: status %d, handler called %d", rec.status, called)
	}
	if m := received(t, fw, func(m map[string]any) bool { return m["t"] == "reply" && m["id"] == float64(1) }); m["v"] != float64(5) {
		t.Fatalf("ipc reply = %v, want 5", m)
	}

	// Non-bridge posts to the bridge path are counted and refused when over.
	for _, tc := range []struct {
		body   string
		status int
		called int
	}{{"12345678", 200, 1}, {"123456789", 413, 1}, {"12345678", 200, 2}} {
		rec := &recorder{finished: make(chan struct{})}
		req := &platform.SchemeRequest{Context: t.Context(), Method: "POST", URL: "bridgepath://localhost" + bridge.IPCPath, Body: platform.BytesBody([]byte(tc.body)), BodyUncounted: true, Responder: rec}
		onMain(func() { fw.H.SchemeRequest(req) })
		wait.For(t, "response", rec.finished)
		if rec.status != tc.status || called != tc.called {
			t.Errorf("%d bytes: status %d after %d calls, want %d after %d", len(tc.body), rec.status, called, tc.status, tc.called)
		}
	}

	// A body without BodyUncounted (as phones' hosts pass) is not counted here.
	rec = &recorder{finished: make(chan struct{})}
	req = &platform.SchemeRequest{Context: t.Context(), Method: "POST", URL: "bridgepath://localhost/mobile", Body: platform.BytesBody([]byte("123456789")), Responder: rec}
	onMain(func() { fw.H.SchemeRequest(req) })
	wait.For(t, "mobile response", rec.finished)
	if rec.status != 200 || called != 3 {
		t.Errorf("unflagged body: status %d after %d calls, want 200 after 3", rec.status, called)
	}
}
