package automationdiscovery

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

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
