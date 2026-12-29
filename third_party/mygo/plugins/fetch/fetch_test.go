package fetch

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
)

func run(t *testing.T, s *service, req request) ([]part, error) {
	t.Helper()
	var parts []part
	err := s.fetch(context.Background(), req, func(p part) error {
		p.Chunk = append([]byte(nil), p.Chunk...)
		parts = append(parts, p)
		return nil
	})
	return parts, err
}

func header(p part, name string) string {
	for _, h := range p.Headers {
		if h[0] == name {
			return h[1]
		}
	}
	return ""
}

func body(parts []part) string {
	var b strings.Builder
	for _, p := range parts[1:] {
		b.Write(p.Chunk)
	}
	return b.String()
}

func TestFetch(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Header().Add("X-Multi", "a")
		w.Header().Add("X-Multi", "b")
		w.Header().Set("X-Origin", r.Header.Get("Origin"))
		w.Header().Set("X-Host", r.Host)
		w.WriteHeader(http.StatusCreated)
		io.WriteString(w, r.Method+" "+string(b))
	})
	mux.HandleFunc("/big", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, strings.Repeat("x", 3*chunkSize/2))
	})
	mux.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/echo", http.StatusFound)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	s := New(Options{}).Service.(*service)

	parts, err := run(t, s, request{
		URL:     srv.URL + "/echo",
		Method:  "POST",
		Headers: [][2]string{{"origin", "https://example.com"}, {"host", "api.test"}, {"content-length", "999"}},
		Body:    []byte("hi"),
	})
	if err != nil {
		t.Fatal(err)
	}
	head := parts[0]
	if head.Status != 201 || head.StatusText != "Created" || head.Redirected {
		t.Errorf("head = %+v", head)
	}
	if header(head, "x-origin") != "https://example.com" || header(head, "x-host") != "api.test" {
		t.Errorf("request headers were not sent: %v", head.Headers)
	}
	n := 0
	for _, h := range head.Headers {
		if h[0] == "x-multi" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("repeated header sent %d times: %v", n, head.Headers)
	}
	if got := body(parts); got != "POST hi" {
		t.Errorf("body = %q", got)
	}

	parts, err = run(t, s, request{URL: srv.URL + "/big", Method: "GET"})
	if err != nil || len(parts) < 3 || len(body(parts)) != 3*chunkSize/2 {
		t.Errorf("big body: %d parts, %v", len(parts), err)
	}
	for _, p := range parts[1:] {
		if len(p.Chunk) > chunkSize {
			t.Errorf("chunk of %d bytes", len(p.Chunk))
		}
	}

	parts, err = run(t, s, request{URL: srv.URL + "/redirect", Method: "GET"})
	if err != nil || parts[0].Status != 201 || !parts[0].Redirected || parts[0].URL != srv.URL+"/echo" {
		t.Errorf("followed redirect: %+v, %v", parts, err)
	}
	parts, err = run(t, s, request{URL: srv.URL + "/redirect", Method: "GET", Redirect: "manual"})
	if err != nil || parts[0].Status != 302 || header(parts[0], "location") != "/echo" {
		t.Errorf("manual redirect: %+v, %v", parts, err)
	}
	if _, err = run(t, s, request{URL: srv.URL + "/redirect", Method: "GET", Redirect: "error"}); err == nil {
		t.Error("redirect mode error followed a redirect")
	}
	if _, err = run(t, s, request{URL: "file:///etc/passwd", Method: "GET"}); err == nil {
		t.Error("fetched a file URL")
	}

	deny := New(Options{Allow: func(r *http.Request) bool { return r.URL.Path != "/echo" }}).Service.(*service)
	if _, err = run(t, deny, request{URL: srv.URL + "/echo", Method: "GET"}); err == nil || !strings.Contains(err.Error(), "does not allow") {
		t.Errorf("Allow: %v", err)
	}
}

// TestFetchHeaderBytes checks that a page reads and writes the bytes of
// headers as a character each: Response refuses others.
func TestFetchHeaderBytes(t *testing.T) {
	var sent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent = r.Header.Get("X-Name")
		c, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer c.Close()
		io.WriteString(c, "HTTP/1.1 404 \u7121\r\nX-UTF-8: \u5831.pdf\r\nX-Latin-1: caf\xe9\r\nContent-Length: 0\r\n\r\n")
	}))
	defer srv.Close()
	s := New(Options{Client: srv.Client()}).Service.(*service)

	parts, err := run(t, s, request{URL: srv.URL, Method: "GET", Headers: [][2]string{{"x-name", "caf\u00e9"}}})
	if err != nil {
		t.Fatal(err)
	}
	if sent != "caf\xe9" {
		t.Errorf("sent X-Name %q", sent)
	}
	head := parts[0]
	if want := "\u00e7\u0084\u00a1"; head.StatusText != want {
		t.Errorf("status text %q, want %q", head.StatusText, want)
	}
	if got, want := header(head, "x-utf-8"), "\u00e5\u00a0\u00b1.pdf"; got != want {
		t.Errorf("X-UTF-8 %q, want %q", got, want)
	}
	if got, want := header(head, "x-latin-1"), "caf\u00e9"; got != want {
		t.Errorf("X-Latin-1 %q, want %q", got, want)
	}
}

func TestFetchAllowRedirect(t *testing.T) {
	var deniedHits int
	mux := http.NewServeMux()
	mux.HandleFunc("/start", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/middle", http.StatusFound)
	})
	mux.HandleFunc("/middle", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/denied", http.StatusFound)
	})
	mux.HandleFunc("/denied", func(w http.ResponseWriter, r *http.Request) { deniedHits++ })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	s := New(Options{Client: srv.Client(), Allow: func(r *http.Request) bool {
		return r.URL.Path != "/denied"
	}}).Service.(*service)

	parts, err := run(t, s, request{URL: srv.URL + "/start", Method: "GET"})
	if err == nil || !strings.Contains(err.Error(), "does not allow") || len(parts) != 0 || deniedHits != 0 {
		t.Errorf("follow denied redirect: parts=%v, err=%v, denied hits=%d", parts, err, deniedHits)
	}
	parts, err = run(t, s, request{URL: srv.URL + "/middle", Method: "GET", Redirect: "manual"})
	if err != nil || len(parts) == 0 || parts[0].Status != http.StatusFound || deniedHits != 0 {
		t.Errorf("manual redirect: parts=%v, err=%v, denied hits=%d", parts, err, deniedHits)
	}
}

func TestFetchRedirectDowngradeRefused(t *testing.T) {
	var hits int
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		io.WriteString(w, r.Header.Get("Authorization"))
	}))
	defer target.Close()
	var tls *httptest.Server
	tls = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/next":
			io.WriteString(w, r.Header.Get("Authorization"))
		case "/secure":
			http.Redirect(w, r, tls.URL+"/next", http.StatusTemporaryRedirect)
		case "/chain":
			http.Redirect(w, r, tls.URL+"/middle", http.StatusTemporaryRedirect)
		case "/middle":
			http.Redirect(w, r, target.URL+"/next", http.StatusTemporaryRedirect)
		case "/ftp":
			http.Redirect(w, r, "ftp://127.0.0.1/next", http.StatusTemporaryRedirect)
		default:
			http.Redirect(w, r, target.URL+"/next", http.StatusTemporaryRedirect)
		}
	}))
	defer tls.Close()
	s := New(Options{Client: tls.Client()}).Service.(*service)
	req := func(path string) request {
		return request{
			URL:     tls.URL + path,
			Method:  "POST",
			Headers: [][2]string{{"Authorization", "Bearer SECRET"}},
			Body:    []byte(`{"n":1}`),
		}
	}

	// An https to http redirect is refused before the plaintext hop:
	// credentials and body never reach it, and no part is sent.
	parts, err := run(t, s, req("/items"))
	if err == nil || !strings.Contains(err.Error(), "https-to-http") {
		t.Errorf("downgrade redirect: err=%v, want refused", err)
	}
	if hits != 0 || len(parts) != 0 {
		t.Errorf("downgrade redirect: parts=%v, http target hits=%d", parts, hits)
	}

	// The downgrade at the end of an https chain is refused too.
	if _, err = run(t, s, req("/chain")); err == nil || !strings.Contains(err.Error(), "https-to-http") || hits != 0 {
		t.Errorf("chain downgrade: err=%v, hits=%d, want refused", err, hits)
	}

	// A redirect to a non-http(s) scheme is refused by the wrapper,
	// not left to the transport.
	if _, err = run(t, s, req("/ftp")); err == nil || !strings.Contains(err.Error(), "refused a redirect") || hits != 0 {
		t.Errorf("ftp redirect: err=%v, hits=%d, want refused", err, hits)
	}

	// A client policy that rewrites the scheme to http after the
	// first check is refused on the re-check.
	mutating := New(Options{Client: &http.Client{
		Transport: tls.Client().Transport,
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			r.URL.Scheme = "http"
			return nil
		},
	}}).Service.(*service)
	if _, err = run(t, mutating, req("/secure")); err == nil || !strings.Contains(err.Error(), "https-to-http") || hits != 0 {
		t.Errorf("mutated downgrade: err=%v, hits=%d, want refused", err, hits)
	}

	// Manual mode returns the downgrade response itself, unfollowed.
	manual := req("/items")
	manual.Redirect = "manual"
	parts, err = run(t, s, manual)
	if err != nil || len(parts) == 0 || parts[0].Status != http.StatusTemporaryRedirect || hits != 0 {
		t.Errorf("manual downgrade: parts=%v, err=%v, hits=%d", parts, err, hits)
	}

	// An https to https redirect still follows, headers intact.
	parts, err = run(t, s, req("/secure"))
	if err != nil {
		t.Fatal(err)
	}
	if parts[0].Status != 200 || !parts[0].Redirected || body(parts) != "Bearer SECRET" {
		t.Errorf("secure redirect: %+v body %q", parts[0], body(parts))
	}
}

func TestFetchEmptyBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		fmt.Fprintf(w, "%s %v %q %q", r.Method, r.TransferEncoding, r.Header.Get("Content-Length"), b)
	}))
	defer srv.Close()
	s := New(Options{}).Service.(*service)
	for _, method := range []string{"POST", "PUT", "PATCH"} {
		parts, err := run(t, s, request{URL: srv.URL, Method: method, Body: []byte{}})
		if err != nil {
			t.Fatal(err)
		}
		if got, want := body(parts), method+` [] "0" ""`; got != want {
			t.Errorf("%s with an empty body: the server got %s, want %s", method, got, want)
		}
	}
}

func TestFetchFiltersCookieHeaders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Set-Cookie", "session=secret; HttpOnly; Path=/")
		w.Header().Add("Set-Cookie", "other=value; Path=/")
		w.Header().Set("Set-Cookie2", "legacy=secret")
		w.Header().Set("X-Visible", "yes")
	}))
	defer srv.Close()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := srv.Client()
	client.Jar = jar
	s := New(Options{Client: client}).Service.(*service)
	parts, err := run(t, s, request{URL: srv.URL, Method: "GET"})
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range parts[0].Headers {
		if strings.EqualFold(h[0], "Set-Cookie") || strings.EqualFold(h[0], "Set-Cookie2") {
			t.Errorf("cookie header sent to the page: %v", h)
		}
	}
	if header(parts[0], "x-visible") != "yes" {
		t.Error("ordinary response header was filtered")
	}
	r, err := http.NewRequest("GET", srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	if cookies := jar.Cookies(r.URL); len(cookies) != 2 {
		t.Errorf("Go cookie jar = %v; want both cookies retained", cookies)
	}
}

func TestFetchStops(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "first")
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)
	s := New(Options{}).Service.(*service)

	// A streamed body arrives as it is written, and the request stops
	// when the page stops taking it.
	var got []string
	stop := io.ErrClosedPipe
	err := s.fetch(context.Background(), request{URL: srv.URL, Method: "GET"}, func(p part) error {
		if p.Chunk != nil {
			got = append(got, string(p.Chunk))
			return stop
		}
		return nil
	})
	if err != stop || len(got) != 1 || got[0] != "first" {
		t.Errorf("got %q, %v", got, err)
	}
}
