package websocket

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandshakeRequiresRequestedSubprotocol(t *testing.T) {
	for _, tc := range []struct {
		name, header string
		protocols    []string
		wantOpen     bool
	}{
		{"missing", "", []string{"chat"}, false},
		{"empty", "Sec-WebSocket-Protocol: \r\n", []string{"chat"}, false},
		{"selected", "Sec-WebSocket-Protocol: chat\r\n", []string{"chat", "v2"}, true},
		{"duplicate subprotocol headers", "Sec-WebSocket-Protocol: chat\r\nSec-WebSocket-Protocol: v2\r\n", []string{"chat", "v2"}, false},
		{"not requested", "", nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				nc, rw, err := http.NewResponseController(w).Hijack()
				if err != nil {
					t.Error(err)
					return
				}
				defer nc.Close()
				rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " + acceptKey(r.Header.Get("Sec-WebSocket-Key")) + "\r\n" + tc.header + "\r\n")
				rw.Flush()
			}))
			defer srv.Close()
			s := New(Options{}).Service.(*service)
			events, _ := open(t, s, connectOptions{ID: "test", URL: srv.URL, Protocols: tc.protocols})
			ev := next(t, events)
			if tc.wantOpen {
				if ev.Type != "open" {
					t.Fatalf("handshake: %+v", ev)
				}
			} else if ev.Type != "close" || ev.Code != 1006 || ev.Clean || ev.Error == "" {
				t.Fatalf("unacknowledged subprotocol should fail the handshake: %+v", ev)
			}
		})
	}
}

func TestHandshakeMultiLineHeaders(t *testing.T) {
	for _, tc := range []struct {
		name     string
		headers  func(accept string) string
		wantOpen bool
	}{
		{
			name: "multiple Connection headers",
			headers: func(accept string) string {
				return "Upgrade: websocket\r\nConnection: keep-alive\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " + accept + "\r\n"
			},
			wantOpen: true,
		},
		{
			name: "duplicate Sec-WebSocket-Accept headers",
			headers: func(accept string) string {
				return "Upgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " + accept + "\r\nSec-WebSocket-Accept: " + accept + "\r\n"
			},
			wantOpen: false,
		},
		{
			name: "Sec-WebSocket-Extensions on second header line",
			headers: func(accept string) string {
				return "Upgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " + accept + "\r\nSec-WebSocket-Extensions: \r\nSec-WebSocket-Extensions: permessage-deflate\r\n"
			},
			wantOpen: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				nc, rw, err := http.NewResponseController(w).Hijack()
				if err != nil {
					t.Error(err)
					return
				}
				defer nc.Close()
				rw.WriteString("HTTP/1.1 101 Switching Protocols\r\n" + tc.headers(acceptKey(r.Header.Get("Sec-WebSocket-Key"))) + "\r\n")
				rw.Flush()
			}))
			defer srv.Close()
			s := New(Options{}).Service.(*service)
			events, _ := open(t, s, connectOptions{ID: "test", URL: srv.URL})
			ev := next(t, events)
			if tc.wantOpen {
				if ev.Type != "open" {
					t.Fatalf("handshake: %+v", ev)
				}
			} else if ev.Type != "close" || ev.Code != 1006 || ev.Clean || ev.Error == "" {
				t.Fatalf("invalid handshake headers should fail: %+v", ev)
			}
		})
	}
}

// TestHandshakeHeaderBytes checks that the characters of a header a page
// gives are sent as a byte each.
func TestHandshakeHeaderBytes(t *testing.T) {
	var sent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent = r.Header.Get("X-Name")
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	if _, _, err := dial(t.Context(), srv.Client(), srv.URL, nil, [][2]string{{"x-name", "caf\u00e9"}}, nil, 1<<20); err == nil {
		t.Fatal("a refused handshake opened a connection")
	}
	if sent != "caf\xe9" {
		t.Errorf("sent X-Name %q", sent)
	}
}
