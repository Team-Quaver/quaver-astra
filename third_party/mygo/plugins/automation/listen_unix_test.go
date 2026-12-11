//go:build unix && !mygo_noinspector

package automation

import (
	"net"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// The socket is the user's alone from the start, without the process's
// umask changing while it is made, as it may be once the app runs, and
// closing it removes it.
func TestListenPrivate(t *testing.T) {
	old := syscall.Umask(0o022)
	defer syscall.Umask(old)
	dir, err := os.MkdirTemp("", "mygo-auto")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "a.sock")
	l, err := listen(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := syscall.Umask(0o022); got != 0o022 {
		t.Errorf("umask %o after listening, want 022", got)
	}
	fi, err := os.Lstat(path)
	if err != nil || fi.Mode().Type() != os.ModeSocket || fi.Mode().Perm() != 0o600 {
		t.Fatalf("socket %v, %v: want a socket with mode 0600", fi, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("%d entries beside the socket, want only it", len(entries)-1)
	}
	go func() {
		if c, err := l.Accept(); err == nil {
			c.Close()
		}
	}()
	c, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	l.Close()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("socket still there after Close: %v", err)
	}
}
