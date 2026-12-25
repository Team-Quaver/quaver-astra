//go:build windows

package mygo

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The socket keeps older MyGos' name, in the user's temporary folder.
func TestSingleInstanceSocketWindows(t *testing.T) {
	path, old, err := singleInstanceSocket("MyGoTest-WindowsSocket")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(os.TempDir(), "mygo--1-"+singleInstanceHash("MyGoTest-WindowsSocket")+".sock")
	if len(want) < 100 && path != want || old != "" {
		t.Fatalf("socket %q, old %q; want %q, \"\"", path, old, want)
	}
}

// Under a temporary folder too long for a socket path, as of a long user
// name, the socket goes to a shorter folder of the user's, not to a
// \tmp that does not exist.
func TestSingleInstanceSocketLongTemp(t *testing.T) {
	long := filepath.Join(t.TempDir(), strings.Repeat("长", 30))
	if err := os.Mkdir(long, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMP", long)
	t.Setenv("TEMP", long)
	if os.TempDir() != long {
		t.Skipf("the temporary folder is %s, not %s", os.TempDir(), long)
	}
	path, _, err := singleInstanceSocket("MyGoTest-LongTemp")
	if err != nil {
		t.Fatal(err)
	}
	if len(path) >= 100 || strings.HasPrefix(path, long) {
		t.Fatalf("socket %q (%d bytes)", path, len(path))
	}
	if info, err := os.Stat(filepath.Dir(path)); err != nil || !info.IsDir() {
		t.Fatalf("socket %q: its folder: %v", path, err)
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	ln.Close()
	os.Remove(path)
}

// The peer of a connection of this process is of its user.
func TestPeerUserWindowsSameUser(t *testing.T) {
	sock := filepath.Join(shortTempDir(t), "peer.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			close(accepted)
			return
		}
		accepted <- conn
	}()
	client, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	server, ok := <-accepted
	if !ok {
		t.Fatal("accept failed")
	}
	defer server.Close()
	uid, err := peerUser(server)
	if err != nil {
		t.Fatalf("peerUser: %v", err)
	}
	if uid != os.Getuid() {
		t.Fatalf("peerUser = %d, want %d", uid, os.Getuid())
	}
}
