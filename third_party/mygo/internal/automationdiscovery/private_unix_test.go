//go:build (darwin && !ios) || (linux && !android)

package automationdiscovery

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestSocketPathLimit(t *testing.T) {
	const limit = len(syscall.RawSockaddrUnix{}.Path) - 1
	base := "/" + strings.Repeat("a", limit-len("/界/1-abc.sock")) + "界/1-abc"
	if path, err := Socket(base, false); err != nil || path != base+".sock" {
		t.Fatalf("at limit: %q, %v", path, err)
	}
	if path, err := Socket(base+"d", true); err != nil || len(path) > limit || filepath.Base(path) != "1-abcd.sock" {
		t.Fatalf("over limit: %q, %v", path, err)
	}
}

func TestPrivateDir(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", root)
	t.Setenv("HOME", root)
	dir, err := Dir(true)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Dir(false); err == nil {
		t.Fatal("accepted a directory other users can read")
	}
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := Dir(true); err == nil {
		t.Fatal("accepted a symlink")
	}
}
