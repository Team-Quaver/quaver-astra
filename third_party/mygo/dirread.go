package mygo

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
)

// maxDirEntries is the most entries readDirBounded reads from a directory.
const maxDirEntries = 100000

// errDirLoop is a directory whose listing does not end.
var errDirLoop = errors.New("the directory listing does not end")

// readDirBounded is os.ReadDir (sorted by name) for the app's own
// folders, read in batches and given up on once a name comes back or the
// listing passes maxDirEntries. On some Windows volumes, whose file system
// driver does not end a listing, os.ReadDir and filepath.Glob never
// return: they gather the same entries again and again, hundreds of
// megabytes a second, until memory runs out.
func readDirBounded(dir string) ([]os.DirEntry, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readEntriesBounded(dir, f.ReadDir)
}

// readEntriesBounded is readDirBounded over readDir, os.File.ReadDir's
// signature, so that tests can give it a listing that never ends.
func readEntriesBounded(dir string, readDir func(n int) ([]os.DirEntry, error)) ([]os.DirEntry, error) {
	var out []os.DirEntry
	seen := map[string]bool{}
	for {
		batch, err := readDir(256)
		for _, e := range batch {
			if seen[e.Name()] {
				return nil, fmt.Errorf("%s: %w (%s again)", dir, errDirLoop, e.Name())
			}
			seen[e.Name()] = true
			out = append(out, e)
		}
		if len(out) > maxDirEntries {
			return nil, fmt.Errorf("%s: %w (more than %d entries)", dir, errDirLoop, maxDirEntries)
		}
		if err == io.EOF {
			sort.Slice(out, func(i, j int) bool { return out[i].Name() < out[j].Name() })
			return out, nil
		}
		if err != nil {
			return nil, err
		}
	}
}
