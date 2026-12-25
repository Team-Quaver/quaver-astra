//go:build !js

package mygo

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/bridge"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/protocol"
)

// TestIPCConfig checks that the bridge posts with fetch where fetchIPC
// says, to the schemes the window serves (#3131).
func TestIPCConfig(t *testing.T) {
	ipcOf := func(fetch bool) *bridge.IPC {
		t.Helper()
		defer func(f func() bool) { fetchIPC = f }(fetchIPC)
		fetchIPC = func() bool { return fetch }
		_, fw := testWindow(t, WindowOptions{})
		m := regexp.MustCompile(`\}\)\((\{.*\})\);$`).FindStringSubmatch(fw.Opts.UserScripts[0].Source)
		if m == nil {
			t.Fatal("no bridge configuration")
		}
		var cfg bridge.Config
		if err := json.Unmarshal([]byte(m[1]), &cfg); err != nil {
			t.Fatal(err)
		}
		return cfg.IPC
	}
	if ipc := ipcOf(false); ipc != nil {
		t.Errorf("ipc = %+v without fetchIPC", ipc)
	}
	if err := protocol.Handle("ipctest", http.NotFoundHandler()); err != nil {
		t.Fatal(err)
	}
	defer protocol.Unhandle("ipctest")
	ipc := ipcOf(true)
	if ipc == nil || ipc.Path != bridge.IPCPath || ipc.Origin != "mygo://localhost" ||
		!strings.Contains(","+strings.Join(ipc.Schemes, ",")+",", ",ipctest,") || !strings.Contains(","+strings.Join(ipc.Schemes, ",")+",", ",mygo,") {
		t.Errorf("ipc = %+v", ipc)
	}
}

// TestIPCRequest checks that a batch the bridge posts with fetch reaches
// Go as its messages, in order, and that other requests to the path go on
// to the scheme's handler.
func TestIPCRequest(t *testing.T) {
	svc := &testService{}
	bindForTest(t, "Svc", svc)
	var got []string
	if err := protocol.HandleFunc("ipctest", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = append(got, r.Method+" "+r.URL.Path+" "+string(b))
		w.WriteHeader(http.StatusTeapot)
	}); err != nil {
		t.Fatal(err)
	}
	defer protocol.Unhandle("ipctest")
	_, fw := readyWindow(t, WindowOptions{})
	s := secret(fw)

	var batch []string
	for i := 1; i <= 3; i++ {
		batch = append(batch, s+fmt.Sprintf(`{"t":"call","id":%d,"k":"tok","m":"Svc.Sum","a":[%d,1]}`, i, i))
	}
	rec := request(t, fw, "POST", "ipctest://localhost"+bridge.IPCPath, strings.NewReader(strings.Join(batch, "\n")))
	if rec.status != http.StatusNoContent {
		t.Errorf("batch: status %d %q", rec.status, rec.body.String())
	}
	for i := 1; i <= 3; i++ {
		m := received(t, fw, func(m map[string]any) bool { return m["t"] == "reply" && m["id"] == float64(i) })
		if m["v"] != float64(i+1) {
			t.Errorf("reply %d = %v", i, m)
		}
	}
	// The frontend's origin takes them from pages of other origins too.
	rec = request(t, fw, "POST", "mygo://localhost"+bridge.IPCPath, strings.NewReader(s+`{"t":"call","id":4,"k":"tok","m":"Svc.Sum","a":[4,1]}`))
	if rec.status != http.StatusNoContent {
		t.Errorf("frontend origin: status %d", rec.status)
	}
	received(t, fw, func(m map[string]any) bool { return m["t"] == "reply" && m["id"] == float64(4) })

	// Without the secret, or not a POST, the request is the app's.
	rec = request(t, fw, "POST", "ipctest://localhost"+bridge.IPCPath, strings.NewReader(`{"t":"call","id":5,"k":"tok","m":"Svc.Sum","a":[]}`))
	if rec.status != http.StatusTeapot {
		t.Errorf("POST without the secret: status %d", rec.status)
	}
	rec = request(t, fw, "GET", "ipctest://localhost"+bridge.IPCPath, nil)
	if rec.status != http.StatusTeapot {
		t.Errorf("GET: status %d", rec.status)
	}
	want := []string{"POST " + bridge.IPCPath + ` {"t":"call","id":5,"k":"tok","m":"Svc.Sum","a":[]}`, "GET " + bridge.IPCPath + " "}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("the handler got %q, want %q", got, want)
	}

	// The same batch held in memory, as every backend supplies it, goes
	// the same way, and a body without the secret held in memory reaches
	// the handler unread.
	var batch2 []string
	for i := 21; i <= 23; i++ {
		batch2 = append(batch2, s+fmt.Sprintf(`{"t":"call","id":%d,"k":"tok","m":"Svc.Sum","a":[%d,1]}`, i, i))
	}
	rec = &recorder{finished: make(chan struct{})}
	onMain(func() {
		fw.H.SchemeRequest(&platform.SchemeRequest{Context: context.Background(), Method: http.MethodPost, URL: "ipctest://localhost" + bridge.IPCPath, Header: http.Header{}, Body: platform.BytesBody([]byte(strings.Join(batch2, "\n"))), Responder: rec})
	})
	<-rec.finished
	for i := 21; i <= 23; i++ {
		m := received(t, fw, func(m map[string]any) bool { return m["t"] == "reply" && m["id"] == float64(i) })
		if m["v"] != float64(i+1) {
			t.Errorf("in-memory reply %d = %v", i, m)
		}
	}
	rec = &recorder{finished: make(chan struct{})}
	onMain(func() {
		fw.H.SchemeRequest(&platform.SchemeRequest{Context: context.Background(), Method: http.MethodPost, URL: "ipctest://localhost" + bridge.IPCPath, Header: http.Header{}, Body: platform.BytesBody([]byte(`{"t":"call","id":24,"k":"tok","m":"Svc.Sum","a":[]}`)), Responder: rec})
	})
	<-rec.finished
	if rec.status != http.StatusTeapot || !strings.Contains(got[len(got)-1], `"id":24`) {
		t.Errorf("in-memory body without the secret: status %d, handler got %q", rec.status, got[len(got)-1])
	}
}
