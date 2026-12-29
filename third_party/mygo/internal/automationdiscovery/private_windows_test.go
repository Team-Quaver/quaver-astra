package automationdiscovery

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func shortTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "ma")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func deepShortSegments(root string) string {
	parts := []string{root}
	for i := range 12 {
		parts = append(parts, string(rune('a'+i))+"123456")
	}
	return filepath.Join(parts...)
}

func TestSocketPathLimit(t *testing.T) {
	const limit = len(syscall.RawSockaddrUnix{}.Path) - 1
	tmp := shortTempDir(t)
	t.Setenv("TMP", tmp)
	t.Setenv("TEMP", tmp)

	base := `C:\` + strings.Repeat("a", limit-len(`C:\界\1-abc.sock`)) + `界\1-abc`
	if path, err := Socket(base, false); err != nil || path != base+".sock" {
		t.Fatalf("at limit: %q, %v", path, err)
	}
	path, err := Socket(base+"d", true)
	if err != nil {
		t.Fatalf("over limit (create=true): %v", err)
	}
	if len(path) > limit || filepath.Base(path) != "1-abcd.sock" {
		t.Fatalf("over limit: %q (%d bytes)", path, len(path))
	}
	got, err := Socket(base+"d", false)
	if err != nil || got != path {
		t.Fatalf("over limit (create=false): %q, %v; want %q", got, err, path)
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatalf("listen %q: %v", path, err)
	}
	ln.Close()
}

func TestSocketFallbackWhenTempTooLong(t *testing.T) {
	baseRoot := shortTempDir(t)
	longLocal := deepShortSegments(baseRoot)
	longTemp := deepShortSegments(filepath.Join(baseRoot, "t"))
	if err := os.MkdirAll(longTemp, 0o700); err != nil {
		t.Fatal(err)
	}
	pd := shortTempDir(t)
	t.Setenv("LOCALAPPDATA", longLocal)
	t.Setenv("TMP", longTemp)
	t.Setenv("TEMP", longTemp)
	t.Setenv("ProgramData", pd)
	t.Setenv("USERPROFILE", longLocal)

	dir, err := Dir(true)
	if err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(dir, "12345-abcdefghij")
	if len(base+".sock") < socketPathLimit {
		t.Fatalf("expected base socket path >= %d bytes, got %d", socketPathLimit, len(base+".sock"))
	}
	// Before publisher creates the fallback dir, reader gets os.ErrNotExist.
	if _, err := Socket(base, false); !os.IsNotExist(err) {
		t.Fatalf("Socket(false) before create: %v; want os.ErrNotExist", err)
	}
	path, err := Socket(base, true)
	if err != nil {
		t.Fatalf("Socket(true): %v", err)
	}
	if len(path) >= socketPathLimit || !strings.HasPrefix(strings.ToLower(path), strings.ToLower(pd)+`\`) {
		t.Fatalf("Socket(true) = %q (%d bytes), want under %q", path, len(path), pd)
	}
	if got, err := Socket(base, false); err != nil || got != path {
		t.Fatalf("Socket(false) = %q, %v; want %q", got, err, path)
	}
	fi, err := os.Lstat(filepath.Dir(path))
	if err != nil || !private(filepath.Dir(path), fi) {
		t.Fatalf("fallback dir %q not private: %v", filepath.Dir(path), err)
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatalf("listen %q: %v", path, err)
	}
	ln.Close()
}

func TestSocketFallbackRejectsInsecureDir(t *testing.T) {
	baseRoot := shortTempDir(t)
	longLocal := deepShortSegments(baseRoot)
	tmp := shortTempDir(t)
	pd := shortTempDir(t)
	t.Setenv("LOCALAPPDATA", longLocal)
	t.Setenv("TMP", tmp)
	t.Setenv("TEMP", tmp)
	t.Setenv("ProgramData", pd)

	dir, err := Dir(true)
	if err != nil {
		t.Fatal(err)
	}
	uid, err := currentUserSID()
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(uid))
	cand := filepath.Join(tmp, "ma-"+hex.EncodeToString(sum[:4]))
	if err := os.MkdirAll(cand, 0o700); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("icacls", cand, "/grant", "*S-1-5-19:(OI)(CI)RX").CombinedOutput(); err != nil {
		t.Fatalf("icacls: %v: %s", err, out)
	}

	base := filepath.Join(dir, "12345-abcdefghij")
	if _, err := Socket(base, true); err == nil {
		t.Fatal("Socket(true) accepted or skipped an insecure fallback directory")
	}
	if _, err := Socket(base, false); err == nil {
		t.Fatal("Socket(false) accepted or skipped an insecure fallback directory")
	}
}

func TestSocketFallbackPermissionDenied(t *testing.T) {
	baseRoot := shortTempDir(t)
	longLocal := deepShortSegments(baseRoot)
	longTemp := deepShortSegments(filepath.Join(baseRoot, "t"))
	if err := os.MkdirAll(longTemp, 0o700); err != nil {
		t.Fatal(err)
	}
	pd := shortTempDir(t)
	home := shortTempDir(t)
	uid, err := currentUserSID()
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("icacls", pd, "/deny", "*"+uid+":(AD,WD)").CombinedOutput(); err != nil {
		t.Fatalf("icacls deny: %v: %s", err, out)
	}
	t.Cleanup(func() {
		exec.Command("icacls", pd, "/remove:d", "*"+uid).CombinedOutput()
	})

	t.Setenv("LOCALAPPDATA", longLocal)
	t.Setenv("TMP", longTemp)
	t.Setenv("TEMP", longTemp)
	t.Setenv("ProgramData", pd)
	t.Setenv("USERPROFILE", home)

	dir, err := Dir(true)
	if err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(dir, "12345-abcdefghij")
	path, err := Socket(base, true)
	if err != nil {
		t.Fatalf("Socket(true): %v", err)
	}
	if len(path) >= socketPathLimit || !strings.HasPrefix(strings.ToLower(path), strings.ToLower(home)+`\`) {
		t.Fatalf("Socket(true) = %q (%d bytes), want under %q", path, len(path), home)
	}
	if got, err := Socket(base, false); err != nil || got != path {
		t.Fatalf("Socket(false) = %q, %v; want %q", got, err, path)
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatalf("listen %q: %v", path, err)
	}
	ln.Close()
}

// Use an empty directory of the test's own. The extra grant applies
// only to future files, which would include the discovery records.
func TestPrivateDir(t *testing.T) {
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp(cache, "ma")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	t.Setenv("LOCALAPPDATA", root)
	dir, err := Dir(true)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("icacls", dir, "/grant", "*S-1-5-19:(OI)(IO)R").CombinedOutput(); err != nil {
		t.Fatalf("icacls: %v: %s", err, out)
	}
	if _, err := Dir(false); err == nil {
		t.Fatal("accepted an ACL granting LocalService read access to files")
	}
	if _, err := Dir(true); err == nil {
		t.Fatal("Dir(true) accepted or modified an existing directory with an extra ACE")
	}
}

func TestPrivateDirIgnoresParentInheritedACE(t *testing.T) {
	root := t.TempDir()
	if out, err := exec.Command("icacls", root, "/grant", "*S-1-5-19:(OI)(CI)RX").CombinedOutput(); err != nil {
		t.Fatalf("icacls: %v: %s", err, out)
	}

	// Fresh directory directly under a parent with an extra inherited ACE.
	t.Setenv("LOCALAPPDATA", root)
	dir, err := Dir(true)
	if err != nil {
		t.Fatalf("Dir(true) with extra inherited parent ACE: %v", err)
	}
	if got, err := Dir(false); err != nil || got != dir {
		t.Fatalf("Dir(false) = %q, %v; want %q", got, err, dir)
	}

	// Files created inside dir inherit only the private DACL, not parent ACEs.
	probe := filepath.Join(dir, "probe.tmp")
	if err := os.WriteFile(probe, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(probe)
	if err != nil {
		t.Fatal(err)
	}
	if !private(probe, fi) {
		t.Fatal("file created in discovery directory inherited an unexpected ACE")
	}

	// Fresh directory when intermediate parents also do not exist yet.
	nested := filepath.Join(root, "nested")
	t.Setenv("LOCALAPPDATA", nested)
	dir, err = Dir(true)
	if err != nil {
		t.Fatalf("Dir(true) with nested missing parent: %v", err)
	}
	if got, err := Dir(false); err != nil || got != dir {
		t.Fatalf("Dir(false) nested = %q, %v; want %q", got, err, dir)
	}

	// Pre-existing directory that already inherited the extra ACE must stay rejected.
	existingRoot := filepath.Join(root, "existing")
	existingDir := filepath.Join(existingRoot, "mygo-automation")
	if err := os.MkdirAll(existingDir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOCALAPPDATA", existingRoot)
	if _, err := Dir(true); err == nil {
		t.Fatal("Dir(true) accepted a pre-existing directory with an inherited extra ACE")
	}
}
