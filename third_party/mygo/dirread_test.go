//go:build !js

package mygo

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestReadDirBounded(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"b", "a", ".a.old-1", "c"} {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := readDirBounded(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	want := []string{".a.old-1", "a", "b", "c"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	if _, err := readDirBounded(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("a missing folder read without an error")
	}
}

// fakeEntry is a directory entry of a listing made up by a test.
type fakeEntry string

func (e fakeEntry) Name() string               { return string(e) }
func (e fakeEntry) IsDir() bool                { return false }
func (e fakeEntry) Type() os.FileMode          { return 0 }
func (e fakeEntry) Info() (os.FileInfo, error) { return nil, os.ErrNotExist }

func TestReadDirBoundedEndlessListing(t *testing.T) {
	// The same batch again and again, as the Windows volumes do whose
	// driver never ends a listing.
	calls := 0
	repeat := func(n int) ([]os.DirEntry, error) {
		calls++
		return []os.DirEntry{fakeEntry("a"), fakeEntry("b")}, nil
	}
	if _, err := readEntriesBounded("dir", repeat); !errors.Is(err, errDirLoop) {
		t.Fatalf("a repeating listing: err = %v, want errDirLoop", err)
	}
	if calls != 2 {
		t.Fatalf("a repeating listing was read %d times, want 2", calls)
	}

	// New names forever: given up on past maxDirEntries.
	next := 0
	endless := func(n int) ([]os.DirEntry, error) {
		batch := make([]os.DirEntry, n)
		for i := range batch {
			batch[i] = fakeEntry(strconv.Itoa(next))
			next++
		}
		return batch, nil
	}
	if _, err := readEntriesBounded("dir", endless); !errors.Is(err, errDirLoop) {
		t.Fatalf("an endless listing: err = %v, want errDirLoop", err)
	}
	if next > maxDirEntries+256 {
		t.Fatalf("an endless listing was read to %d entries, past %d", next, maxDirEntries+256)
	}

	// An error other than io.EOF is returned as is.
	broken := errors.New("broken")
	fail := func(n int) ([]os.DirEntry, error) { return nil, broken }
	if _, err := readEntriesBounded("dir", fail); err != broken {
		t.Fatalf("a failing listing: err = %v, want %v", err, broken)
	}
}
