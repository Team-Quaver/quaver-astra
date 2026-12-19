//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import "testing"

// A load that ends with the cancellation of the connection made ahead of it
// is tried again, for the server's certificate to be what fails it, but not
// forever, and no other failure is.
func TestCanceledWithPreconnect(t *testing.T) {
	saved := gQuarkFromString
	t.Cleanup(func() { gQuarkFromString = saved })
	const ioErrors, others = 7, 8
	gQuarkFromString = func(*byte) uint32 { return ioErrors }

	const page = "https://127.0.0.1:8443/"
	for _, c := range []struct {
		name   string
		uri    string
		domain uint32
		code   int32
		want   bool
	}{
		{"canceled with the connection", page, ioErrors, 19, true},
		{"another I/O error", page, ioErrors, 39, false},
		{"the same code of another domain", page, others, 19, false},
		{"without TLS", "http://127.0.0.1:8080/", ioErrors, 19, false},
	} {
		w := &window{}
		if got := w.canceledWithPreconnect(c.uri, c.domain, c.code); got != c.want {
			t.Errorf("%s: tried again = %v, want %v", c.name, got, c.want)
		}
	}

	w := &window{}
	tries := 0
	for tries <= maxCanceledLoads && w.canceledWithPreconnect(page, ioErrors, 19) {
		tries++
	}
	if tries != maxCanceledLoads {
		t.Errorf("tried again %d times, want %d", tries, maxCanceledLoads)
	}
}

// A page the app loads before the failed one is loaded again stays.
func TestLoadForgetsRetry(t *testing.T) {
	savedIdle, savedURI, savedHTML := gIdleAddFull, webkitWebViewLoadURI, webkitWebViewLoadHTML
	t.Cleanup(func() { gIdleAddFull, webkitWebViewLoadURI, webkitWebViewLoadHTML = savedIdle, savedURI, savedHTML })
	gIdleAddFull = func(int32, ptr, ptr, ptr) uint32 { return 1 }
	webkitWebViewLoadURI = func(ptr, *byte) {}
	webkitWebViewLoadHTML = func(ptr, *byte, *byte) {}

	for name, load := range map[string]func(w *window){
		"LoadURL":  func(w *window) { w.LoadURL("https://example.com/") },
		"LoadHTML": func(w *window) { w.LoadHTML("<p>", "") },
	} {
		w := &window{}
		w.loadAgain("https://127.0.0.1:8443/")
		load(w)
		if w.tlsRetry != "" {
			t.Errorf("%s: %s would be loaded again over it", name, w.tlsRetry)
		}
	}
}
