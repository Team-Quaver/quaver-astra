//go:build !js

package mygo

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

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
	t.Cleanup(func() { Updater.SetHTTPClient(nil) })
	defer func(r []time.Duration) { httpRetries = r }(httpRetries)
	httpRetries = nil

	// The default client does not trust the test's certificate.
	if _, err := httpGet(t.Context(), srv.URL+"/ok"); err == nil {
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
	Updater.SetHTTPClient(client)
	// Changing the client afterwards does not change the updater's copy.
	client.Transport = http.DefaultTransport
	body, err := httpGet(t.Context(), srv.URL+"/redirect")
	if got := readUpdateBody(t, body, err); got != "ok custom" || redirects != 1 {
		t.Fatalf("response %q, redirects %d", got, redirects)
	}

	// A redirect to plain HTTP is refused, though the app's CheckRedirect
	// allows everything, before the app's is asked.
	if _, err := httpGet(t.Context(), srv.URL+"/unsafe"); !errors.Is(err, errRedirect) {
		t.Fatalf("unsafe redirect: %v", err)
	}
	if redirects != 1 {
		t.Errorf("the app's CheckRedirect saw the unsafe redirect: %d", redirects)
	}

	// Nor may the app's CheckRedirect turn an allowed redirect into one.
	Updater.SetHTTPClient(&http.Client{
		Transport: srv.Client().Transport,
		CheckRedirect: func(req *http.Request, _ []*http.Request) error {
			req.URL.Scheme, req.URL.Host = "http", "example.invalid"
			return nil
		},
	})
	if _, err := httpGet(t.Context(), srv.URL+"/redirect"); !errors.Is(err, errRedirect) {
		t.Fatalf("redirect changed by the app's CheckRedirect: %v", err)
	}

	// The app's refusal is the updater's too, and not tried again.
	refused := errors.New("refused by the app")
	Updater.SetHTTPClient(&http.Client{
		Transport:     srv.Client().Transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return refused },
	})
	if _, err := httpGet(t.Context(), srv.URL+"/redirect"); !errors.Is(err, refused) || !errors.Is(err, errRedirect) {
		t.Fatalf("redirect the app refused: %v", err)
	}

	// nil restores the default client, which does not trust the server.
	Updater.SetHTTPClient(nil)
	if _, err := httpGet(t.Context(), srv.URL+"/ok"); err == nil {
		t.Fatal("nil did not restore the default client")
	}
}
