package update

import (
	"archive/tar"
	"bytes"
	"compress/flate"
	"compress/gzip"
	"encoding/json/v2"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestUpdateFilePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits")
	}
	modes := map[string]os.FileMode{"readonly": 0444, "executable": 0555, "shared": 0660}
	old := writeTree(t, map[string]string{"readonly": "old", "executable": "same", "shared": "old"})
	src := writeTree(t, map[string]string{"readonly": "new", "executable": "same", "shared": "new"})
	var entries []string
	for name, mode := range modes {
		entries = append(entries, name)
		if err := os.Chmod(filepath.Join(src, name), mode); err != nil {
			t.Fatal(err)
		}
	}
	for _, kind := range []string{"archive", "delta"} {
		t.Run(kind, func(t *testing.T) {
			var buf bytes.Buffer
			dst := filepath.Join(t.TempDir(), "app")
			var err error
			if kind == "archive" {
				err = WriteArchive(&buf, src, entries)
				if err == nil {
					err = ExtractArchive(bytes.NewReader(buf.Bytes()), dst)
				}
			} else {
				err = WriteDelta(&buf, "1.0.0", "1.1.0", old, src, nil)
				if err == nil {
					err = ApplyDelta(bytes.NewReader(buf.Bytes()), int64(buf.Len()), "1.0.0", "1.1.0", old, dst)
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			for name, mode := range modes {
				info, err := os.Stat(filepath.Join(dst, name))
				if err != nil {
					t.Fatal(err)
				}
				if got := info.Mode().Perm(); got != mode {
					t.Errorf("%s mode = %o, want %o", name, got, mode)
				}
			}
		})
	}
}

// WriteArchive gives the named executables mode 0755 whatever their mode
// on disk, as a build on Windows leaves no executable bit on its files,
// and leaves other files 0644.
func TestWriteArchiveExecutable(t *testing.T) {
	src := writeTree(t, map[string]string{"app": "app", "config": "config", "dir/config": "config"})
	if runtime.GOOS != "windows" {
		if err := os.Chmod(filepath.Join(src, "app"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if err := WriteArchive(&buf, src, []string{"app", "config", "dir"}, "app"); err != nil {
		t.Fatal(err)
	}
	gz, err := gzip.NewReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	modes := map[string]int64{}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		modes[hdr.Name] = hdr.Mode
	}
	if modes["app"] != 0o755 {
		t.Errorf("mode of the executable = %o, want 755", modes["app"])
	}
	if modes["config"] != 0o644 {
		t.Errorf("mode of a file = %o, want 644", modes["config"])
	}
	if runtime.GOOS == "windows" && modes["dir/"] != 0o755 {
		t.Errorf("mode of a directory = %o, want 755", modes["dir/"])
	}
}

// WriteDelta gives the named executables mode 0755 whatever their mode on
// disk, as a build on Windows leaves no executable bit on its files, and
// normalizes other files to 0644 on Windows.
func TestWriteDeltaExecutable(t *testing.T) {
	old := writeTree(t, map[string]string{"app": "old", "config": "old"})
	src := writeTree(t, map[string]string{"app": "new", "config": "new"})
	if runtime.GOOS != "windows" {
		if err := os.Chmod(filepath.Join(src, "app"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if err := WriteDelta(&buf, "1.0.0", "1.1.0", old, src, []string{"app", "config"}, "app"); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	var indexLen uint64
	k, ok := uvarints(raw[len(deltaMagic):], &indexLen)
	if !ok {
		t.Fatal("cannot read delta index length")
	}
	start := int64(len(deltaMagic)) + k
	js, err := io.ReadAll(flate.NewReader(bytes.NewReader(raw[start : start+int64(indexLen)])))
	if err != nil {
		t.Fatal(err)
	}
	var index deltaIndex
	if err := json.Unmarshal(js, &index); err != nil {
		t.Fatal(err)
	}
	modes := map[string]uint32{}
	for _, e := range index.Entries {
		modes[e.Path] = e.Mode
	}
	if modes["app"] != 0o755 {
		t.Errorf("delta mode of the executable = %o, want 755", modes["app"])
	}
	if modes["config"] != 0o644 {
		t.Errorf("delta mode of a file = %o, want 644", modes["config"])
	}
	if runtime.GOOS != "windows" {
		dst := filepath.Join(t.TempDir(), "app")
		if err := ApplyDelta(bytes.NewReader(raw), int64(len(raw)), "1.0.0", "1.1.0", old, dst); err != nil {
			t.Fatal(err)
		}
		for name, want := range map[string]os.FileMode{"app": 0o755, "config": 0o644} {
			info, err := os.Stat(filepath.Join(dst, name))
			if err != nil {
				t.Fatal(err)
			}
			if got := info.Mode().Perm(); got != want {
				t.Errorf("applied %s mode = %o, want %o", name, got, want)
			}
		}
	}
}
