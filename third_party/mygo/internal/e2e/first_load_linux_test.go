//go:build linux && !android && (amd64 || arm64 || loong64)

package e2e

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/wait"
)

// TestNewWebViewsLoad opens web views one after another, each loading a
// page of the same site as soon as it is made. WebKitGTK gives each the web
// process of the one closed before it, and from 2.54 its network process
// dropped the first load of about one in a hundred of them, under load
// (#3605): the page stayed blank, without an error.
func TestNewWebViewsLoad(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<!doctype html><title>loaded</title>")
	}))
	defer server.Close()
	for i := range 40 {
		w := newWindow(t, mygo.WindowOptions{Title: "First load", Width: 200, Height: 100})
		finished := make(chan struct{}, 4)
		w.Page().OnDidFinishLoad(func() { offer(finished, struct{}{}) })
		if err := w.Page().LoadURL(server.URL + "/" + strconv.Itoa(i)); err != nil {
			t.Fatal(err)
		}
		wait.For(t, "the first load of web view "+strconv.Itoa(i+1), finished)
		w.Destroy()
	}
}
