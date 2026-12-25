//go:build darwin && !ios

package darwin

import (
	"sync"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo/internal/bridge"
	"github.com/egoist/mygo/internal/platform"
)

var (
	testSchemeTaskOnce    sync.Once
	testSchemeTaskClass   id
	testSchemeTaskRequest id
)

func testSchemeTask() id {
	testSchemeTaskOnce.Do(func() {
		testSchemeTaskClass = classDef("MyGoTestSchemeTask", "NSObject", nil, []objc.MethodDef{
			method("request", func(id, objc.SEL) id { return testSchemeTaskRequest }),
		})
	})
	return send(testSchemeTaskClass, "new")
}

// TestBridgeBodyNotCounted checks that the limits on request bodies leave
// the bridge's messages alone, which older WebKit brings as requests
// (BridgeFetch): the page never learns that one was refused.
func TestBridgeBodyNotCounted(t *testing.T) {
	load()
	if err := platform.SetSchemeBodyLimits(platform.SchemeBodyLimits{MaxRequestBodyBytes: 8, MaxInFlightRequestBodyBytes: 8}); err != nil {
		t.Fatal(err)
	}
	defer platform.SetSchemeBodyLimits(platform.SchemeBodyLimits{})
	defer func(prev func() bool) { webKitConvertsWithJSC = prev }(webKitConvertsWithJSC)
	withPool(func() {
		task := testSchemeTask()
		defer release(task)
		read := func(method, path, body string, streamed bool) (*platform.SchemeRequest, int) {
			url := send(class("NSURL"), "URLWithString:", uintptr(nsString("app://localhost"+path)))
			testSchemeTaskRequest = send(class("NSMutableURLRequest"), "requestWithURL:", uintptr(url))
			send(testSchemeTaskRequest, "setHTTPMethod:", uintptr(nsString(method)))
			b := []byte(body)
			data := send(class("NSData"), "dataWithBytes:length:", uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
			if streamed {
				stream := send(class("NSInputStream"), "inputStreamWithData:", uintptr(data))
				send(testSchemeTaskRequest, "setHTTPBodyStream:", uintptr(stream))
			} else {
				send(testSchemeTaskRequest, "setHTTPBody:", uintptr(data))
			}
			return readRequest(task)
		}

		// Older WebKit (BridgeFetch active): POSTs to the bridge path are
		// deferred to the core, whether sent as HTTPBody or HTTPBodyStream.
		webKitConvertsWithJSC = func() bool { return true }
		for _, streamed := range []bool{false, true} {
			for range 3 {
				req, status := read("POST", bridge.IPCPath, "a message", streamed)
				if b, _ := req.BodyBytes(); status != 0 || !req.BodyUncounted || string(b) != "a message" {
					t.Fatalf("bridge message (streamed=%v): status %d, uncounted %v, body %q", streamed, status, req.BodyUncounted, b)
				}
			}
		}
		if _, status := read("PUT", bridge.IPCPath, "a message", false); status != 413 {
			t.Errorf("PUT to bridge path over the limit: status %d, want 413", status)
		}
		if _, status := read("POST", "/upload", "a message", false); status != 413 {
			t.Errorf("an upload over the limit: status %d, want 413", status)
		}
		req, status := read("POST", "/upload", "12345678", false)
		if status != 0 || req.BodyUncounted {
			t.Errorf("an upload within the limits, after the messages: status %d, uncounted %v", status, req.BodyUncounted)
		}
		req.BodyReservation.Release()

		// WebKit 622+ (BridgeFetch off): the bridge never posts here, so
		// even POSTs to the bridge path are checked before copying.
		webKitConvertsWithJSC = func() bool { return false }
		if _, status := read("POST", bridge.IPCPath, "a message", false); status != 413 {
			t.Errorf("POST to bridge path without BridgeFetch: status %d, want 413", status)
		}
	})
}
