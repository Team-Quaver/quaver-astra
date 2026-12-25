package updatehttp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/wait"
)

// A gateway failing for a moment is asked again, and an error that stays
// is returned.
func TestHTTPGetRetries(t *testing.T) {
	defer func(r []time.Duration) { httpRetries = r }(httpRetries)
	httpRetries = []time.Duration{time.Millisecond, time.Millisecond}
	var tries atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/missing":
			tries.Add(1)
			http.NotFound(w, r)
		case r.URL.Path == "/down":
			tries.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
		case tries.Add(1) < 3:
			w.WriteHeader(http.StatusGatewayTimeout)
		default:
			io.WriteString(w, "ok")
		}
	}))
	defer srv.Close()
	body, err := Get(t.Context(), srv.URL+"/file")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(body)
	body.Close()
	if string(b) != "ok" || tries.Load() != 3 {
		t.Errorf("read %q in %d tries", b, tries.Load())
	}
	tries.Store(0)
	if _, err := Get(t.Context(), srv.URL+"/down"); err == nil || !strings.Contains(err.Error(), "503") || tries.Load() != 3 {
		t.Errorf("down: %v in %d tries", err, tries.Load())
	}
	tries.Store(0)
	if _, err := Get(t.Context(), srv.URL+"/missing"); err == nil || tries.Load() != 1 {
		t.Errorf("missing: %v in %d tries", err, tries.Load())
	}
	if got := retryAfter(" 5 "); got != 5*time.Second {
		t.Errorf("Retry-After 5: %v", got)
	}
}

// A server that accepts the connection and never answers is given up on,
// rather than holding a check open until the socket times out.
func TestHTTPGetHeaderTimeout(t *testing.T) {
	defer func(r []time.Duration, d time.Duration) {
		httpRetries, httpHeaderTimeout = r, d
	}(httpRetries, httpHeaderTimeout)
	httpRetries = []time.Duration{time.Millisecond}
	httpHeaderTimeout = 50 * time.Millisecond

	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		<-block
	}))
	defer srv.Close()
	defer close(block)

	if _, err := Get(t.Context(), srv.URL+"/file"); err == nil || !strings.Contains(err.Error(), "no response within") {
		t.Fatalf("a server that never answers: %v", err)
	}
	// The deadline holds for the app's transport too, which has none.
	SetClient(&http.Client{Transport: &http.Transport{}})
	defer SetClient(nil)
	if _, err := Get(t.Context(), srv.URL+"/file"); err == nil || !strings.Contains(err.Error(), "no response within") {
		t.Fatalf("a server that never answers, through the app's client: %v", err)
	}
}

// A body that stops arriving is given up on, rather than blocking the read
// of a download until the socket times out.
func TestHTTPGetStallGivesUp(t *testing.T) {
	defer func(d time.Duration) { httpStallTimeout = d }(httpStallTimeout)
	httpStallTimeout = 100 * time.Millisecond

	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		io.WriteString(w, "start")
		w.(http.Flusher).Flush()
		<-block
	}))
	defer srv.Close()
	defer close(block)

	body, err := Get(t.Context(), srv.URL+"/file")
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	if _, err := io.ReadAll(body); err == nil || !strings.Contains(err.Error(), "stalled") {
		t.Fatalf("reading a body that stopped ended with %v", err)
	}
}

// Even an immediately firing callback sees a fully initialized body.
func TestStalledBodyShortTimeout(t *testing.T) {
	defer func(d time.Duration) { httpStallTimeout = d }(httpStallTimeout)
	httpStallTimeout = time.Nanosecond
	for range 100 {
		ctx, cancel := context.WithCancel(t.Context())
		body := newStalledBody(io.NopCloser(strings.NewReader("")), cancel)
		wait.For(t, "the stalled body to cancel its request", ctx.Done())
		body.Close()
		if !body.stalled.Load() {
			t.Fatal("the body did not report a stall")
		}
	}
}

// A body that keeps arriving is not given up, however slowly it sends.
func TestHTTPGetKeepsASlowBody(t *testing.T) {
	defer func(d time.Duration) { httpStallTimeout = d }(httpStallTimeout)
	// Each byte comes well within the stall timeout, even on a loaded
	// runner whose sleeps overrun, and all of them take longer than it.
	httpStallTimeout = 400 * time.Millisecond

	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for range 10 {
			io.WriteString(w, "x")
			w.(http.Flusher).Flush()
			time.Sleep(50 * time.Millisecond)
		}
		<-block
	}))
	defer srv.Close()
	defer close(block)

	body, err := Get(t.Context(), srv.URL+"/file")
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	b, err := io.ReadAll(io.LimitReader(body, 10))
	if err != nil || len(b) != 10 {
		t.Fatalf("read %d bytes of a slow body: %v", len(b), err)
	}
}

// An update's request follows redirects only to HTTPS, or over the loopback,
// and not past ten.
func TestUpdateCheckRedirect(t *testing.T) {
	req := func(u string) *http.Request {
		r, err := http.NewRequest("GET", u, nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	via := []*http.Request{req("https://example.com/feed.json")}
	if err := checkRedirect(req("https://cdn.example.com/feed.json"), via); err != nil {
		t.Errorf("to HTTPS: %v", err)
	}
	if err := checkRedirect(req("http://cdn.example.com/feed.json"), via); err == nil {
		t.Error("to plain HTTP: followed")
	}
	if err := checkRedirect(req("http://127.0.0.1:8080/feed.json"), via); err != nil {
		t.Errorf("over the loopback: %v", err)
	}
	many := make([]*http.Request, 10)
	for i := range many {
		many[i] = via[0]
	}
	if err := checkRedirect(req("https://cdn.example.com/feed.json"), many); err == nil {
		t.Error("an eleventh redirect: followed")
	}

	// Get gives up on a refused redirect at once: asked again, the
	// server would only redirect again.
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		http.Redirect(w, r, "http://updates.example.invalid/feed.json", http.StatusFound)
	}))
	defer srv.Close()
	if _, err := Get(context.Background(), srv.URL+"/feed.json"); !errors.Is(err, errRedirect) {
		t.Errorf("Get = %v", err)
	}
	if n := asked.Load(); n != 1 {
		t.Errorf("asked %d times", n)
	}
}

type updateTestTransport struct{ base http.RoundTripper }

func (t updateTestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-Update-Test", "custom")
	return t.base.RoundTrip(r)
}

func readUpdateBody(t *testing.T, body io.ReadCloser, err error) string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	b, err := io.ReadAll(body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The app's client reaches a server that only it trusts, through its own
// transport, and the updater's rules for redirects hold over its own.
func TestUpdaterHTTPClient(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/unsafe":
			http.Redirect(w, r, "http://example.invalid/file", http.StatusFound)
		case "/redirect":
			http.Redirect(w, r, "/ok", http.StatusFound)
		default:
			_, _ = io.WriteString(w, "ok "+r.Header.Get("X-Update-Test"))
		}
	}))
	defer srv.Close()
	t.Cleanup(func() { SetClient(nil) })
	defer func(r []time.Duration) { httpRetries = r }(httpRetries)
	httpRetries = nil

	// The default client does not trust the test's certificate.
	if _, err := Get(t.Context(), srv.URL+"/ok"); err == nil {
		t.Fatal("the default client trusted the test server's certificate")
	}

	redirects := 0
	client := &http.Client{
		Transport: updateTestTransport{srv.Client().Transport},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			redirects++
			return nil
		},
		// Ignored: it would end the download of a large archive.
		Timeout: time.Nanosecond,
	}
	SetClient(client)
	// Changing the client afterwards does not change the updater's copy.
	client.Transport = http.DefaultTransport
	body, err := Get(t.Context(), srv.URL+"/redirect")
	if got := readUpdateBody(t, body, err); got != "ok custom" || redirects != 1 {
		t.Fatalf("response %q, redirects %d", got, redirects)
	}

	// A redirect to plain HTTP is refused, though the app's CheckRedirect
	// allows everything, before the app's is asked.
	if _, err := Get(t.Context(), srv.URL+"/unsafe"); !errors.Is(err, errRedirect) {
		t.Fatalf("unsafe redirect: %v", err)
	}
	if redirects != 1 {
		t.Errorf("the app's CheckRedirect saw the unsafe redirect: %d", redirects)
	}

	// Nor may the app's CheckRedirect turn an allowed redirect into one.
	SetClient(&http.Client{
		Transport: srv.Client().Transport,
		CheckRedirect: func(req *http.Request, _ []*http.Request) error {
			req.URL.Scheme, req.URL.Host = "http", "example.invalid"
			return nil
		},
	})
	if _, err := Get(t.Context(), srv.URL+"/redirect"); !errors.Is(err, errRedirect) {
		t.Fatalf("redirect changed by the app's CheckRedirect: %v", err)
	}

	// The app's refusal is the updater's too, and not tried again.
	refused := errors.New("refused by the app")
	SetClient(&http.Client{
		Transport:     srv.Client().Transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return refused },
	})
	if _, err := Get(t.Context(), srv.URL+"/redirect"); !errors.Is(err, refused) || !errors.Is(err, errRedirect) {
		t.Fatalf("redirect the app refused: %v", err)
	}

	// nil restores the default client, which does not trust the server.
	SetClient(nil)
	if _, err := Get(t.Context(), srv.URL+"/ok"); err == nil {
		t.Fatal("nil did not restore the default client")
	}
}
