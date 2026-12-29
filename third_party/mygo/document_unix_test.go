//go:build darwin || linux

package mygo

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// inFullDiskSubprocess re-runs the test in a child process without the
// parent's -test.testlogfile (or profile outputs), so lowering RLIMIT_FSIZE
// does not make Go's test runner fail when flushing its own log.
func inFullDiskSubprocess(t *testing.T) bool {
	t.Helper()
	const env = "MYGO_TEST_FULL_DISK"
	if os.Getenv(env) == "1" {
		return false
	}
	cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$")
	cmd.Env = append(os.Environ(), env+"=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return true
}

// onAFullDisk runs f while no file takes more than 100 bytes, which stands
// in for the disk's end.
func onAFullDisk(t *testing.T, f func()) {
	t.Helper()
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
		t.Fatal(err)
	}
	full := limit
	full.Cur = 100
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &full); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
			t.Fatal(err)
		}
	}()
	f()
}

// TestDocumentSaveInPlaceOnAFullDisk writes a file in place that does not
// fit: the file keeps what it had, and the next save finds the file it knows,
// not one another app changed. A new file does not stay cut short.
func TestDocumentSaveInPlaceOnAFullDisk(t *testing.T) {
	if inFullDiskSubprocess(t) {
		return
	}
	ds := testDocs(t, DocumentsOptions[string]{Autosave: AutosaveOff})
	path := writeTemp(t, "a.txt", "one")
	if err := os.Link(path, path+".link"); err != nil {
		t.Skip(err)
	}
	d, _ := ds.Open(path)
	long := strings.Repeat("two", 100)
	d.Set(long)
	d.backup() // its writes must not meet the limit

	onAFullDisk(t, func() {
		if err := d.Save(); err == nil {
			t.Error("the save did not fail")
		}
	})
	if got := readString(t, path); got != "one" {
		t.Errorf("the file has %d bytes after a save that failed, want what it had", len(got))
	}
	if err := d.Save(); err != nil {
		t.Error("saving with room again:", err)
	}
	if got := readString(t, path); got != long {
		t.Errorf("the file has %d bytes after a save, want %d", len(got), len(long))
	}

	path = filepath.Join(t.TempDir(), "new.txt")
	onAFullDisk(t, func() {
		write := func(w io.Writer) error { _, err := io.WriteString(w, long); return err }
		if _, err := writeFileInPlace(path, write); err == nil {
			t.Error("writing a new file did not fail")
		}
	})
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Error("a new file that did not fit is there:", err)
	}
}

// TestDialogSaveCopyOnAFullDisk copies a file over another where it does not
// fit: the other keeps what it had.
func TestDialogSaveCopyOnAFullDisk(t *testing.T) {
	if inFullDiskSubprocess(t) {
		return
	}
	src := writeTemp(t, "export.txt", strings.Repeat("two", 100))
	dst := writeTemp(t, "old.txt", "one")
	onMain(func() { fb.OnSaveDialog = func(*platform.SaveDialogOptions) string { return dst } })
	t.Cleanup(func() { onMain(func() { fb.OnSaveDialog = nil }) })
	onAFullDisk(t, func() {
		if _, err := Dialog.SaveCopy(src, "old.txt"); err == nil {
			t.Error("the copy did not fail")
		}
	})
	if got := readString(t, dst); got != "one" {
		t.Errorf("the file has %d bytes after a copy that failed, want what it had", len(got))
	}
}
