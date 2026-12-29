//go:build darwin && !ios

package mygo

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestDocumentSaveInASandbox saves as an app in the App Sandbox does, which
// may write the files the user chose and create nothing next to them: a file
// that exists, a new one, and a copy of a file. It runs itself again in such
// a sandbox.
func TestDocumentSaveInASandbox(t *testing.T) {
	const env = "MYGO_TEST_SANDBOX"
	dir := os.Getenv(env)
	if dir == "" {
		dir, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "old.txt"), []byte("one"), 0o644); err != nil {
			t.Fatal(err)
		}
		profile := fmt.Sprintf("(version 1)(allow default)(deny file-write* (subpath %q))", dir)
		for _, name := range []string{"old.txt", "new.txt", "copy.txt"} {
			profile += fmt.Sprintf("(allow file-write* (literal %q))", filepath.Join(dir, name))
		}
		cmd := exec.Command("/usr/bin/sandbox-exec", "-p", profile, os.Args[0], "-test.run=^"+t.Name()+"$")
		cmd.Env = append(os.Environ(), env+"="+dir)
		out, err := cmd.CombinedOutput()
		if strings.Contains(string(out), "sandbox_apply") {
			t.Skip("in a sandbox already")
		}
		if err != nil {
			t.Errorf("%v\n%s", err, out)
		}
		return
	}

	if _, err := os.Create(filepath.Join(dir, "beside.txt")); !os.IsPermission(err) {
		t.Fatal("the sandbox lets a file be created next to the chosen ones:", err)
	}
	ds := testDocs(t, DocumentsOptions[string]{Autosave: AutosaveOff})
	path := filepath.Join(dir, "old.txt")
	d, err := ds.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	d.Set("two")
	if err := d.Save(); err != nil {
		t.Error("saving a file that exists:", err)
	}
	if got := readString(t, path); got != "two" {
		t.Errorf("the file that exists has %q", got)
	}

	path = filepath.Join(dir, "new.txt")
	if err := d.SaveAs(path); err != nil {
		t.Error("saving a new file:", err)
	}
	if got, err := os.ReadFile(path); string(got) != "two" {
		t.Errorf("the new file has %q, %v", got, err)
	}

	path = filepath.Join(dir, "copy.txt")
	onMain(func() { fb.OnSaveDialog = func(*platform.SaveDialogOptions) string { return path } })
	if _, err := Dialog.SaveCopy(filepath.Join(dir, "old.txt"), "copy.txt"); err != nil {
		t.Error("copying to a new file:", err)
	}
	if got, err := os.ReadFile(path); string(got) != "two" {
		t.Errorf("the copy has %q, %v", got, err)
	}
}
