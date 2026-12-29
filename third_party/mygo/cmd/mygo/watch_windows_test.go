//go:build windows

package main

import (
	"maps"
	"path/filepath"
	"syscall"
	"testing"
)

// TestSnapshotHeldDirectory snapshots trees while a directory of theirs is
// held with the right to delete it, as what moves a directory in holds it:
// the directory is there before os.Rename returns. Opened as os.Open opens
// a directory it is refused then, and the watcher took it for missing: when
// two looks found it so, it reported the directory, and its files after.
func TestSnapshotHeldDirectory(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"assets/new/logo.svg": "x"})
	inputs := map[string]*buildInputs{
		"embedded directory": {embedTrees: []string{dir}}, "resource": {trees: []string{dir}},
		"resources": {resources: dir}, "native library": {natives: []string{dir}},
	}
	free := map[string]map[string]string{}
	for what, in := range inputs {
		free[what] = snapshot(in)
	}
	p, err := syscall.UTF16PtrFromString(filepath.Join(dir, "assets"))
	if err != nil {
		t.Fatal(err)
	}
	const del = 0x00010000 // DELETE
	h, err := syscall.CreateFile(p, del|syscall.SYNCHRONIZE,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE, nil, syscall.OPEN_EXISTING,
		syscall.FILE_FLAG_BACKUP_SEMANTICS|syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.CloseHandle(h)
	for what, in := range inputs {
		if got := snapshot(in); !maps.Equal(got, free[what]) {
			t.Errorf("%s: %v while a directory is held, %v before", what, got, free[what])
		}
	}
}
