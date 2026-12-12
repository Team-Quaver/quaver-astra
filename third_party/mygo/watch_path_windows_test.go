package mygo

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFileWatchUnchangedWindowsEntry(t *testing.T) {
	dir := t.TempDir()
	stamp := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)
	write := func(name string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("abc"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	write("original")
	write("replacement")
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	file, err := root.Open(".")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	entries, err := file.ReadDir(-1)
	if err != nil {
		t.Fatal(err)
	}
	info, err := root.Lstat("original")
	if err != nil {
		t.Fatal(err)
	}
	old := fileWatchEntryOf(info)
	for _, entry := range entries {
		if entry.Name() == "original" {
			read, err := entry.Info()
			if err != nil {
				t.Fatal(err)
			}
			id, ok := fileWatchIdentity(read)
			if !ok || id.volume == 0 || id.index == 0 {
				t.Skip("filesystem did not provide file IDs during enumeration")
			}
			if !fileWatchUnchangedEntry(entry, old) {
				t.Fatal("listing returned the unchanged file")
			}
			changed := old
			changed.mtime--
			if fileWatchUnchangedEntry(entry, changed) {
				t.Fatal("a changed modification time was ignored")
			}
		} else if fileWatchUnchangedEntry(entry, old) {
			t.Fatal("a different file with identical metadata was ignored")
		}
	}
}
