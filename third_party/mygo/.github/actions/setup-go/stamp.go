//go:build ignore

// stamp sets deterministic modification times on every git-tracked file and
// directory from its git blob SHA-1. Go's test cache hashes the (size, mode,
// mtime) of repo files and directories opened during tests (e.g. testdata,
// go.mod, source files parsed by tests); fresh checkouts reset every mtime to
// now, which otherwise causes Go's test cache to miss even when content is
// identical. Because the mtime is derived from each blob's content hash, any
// content change still produces a new mtime and invalidates the cache.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// epochFromHash maps hash bytes to a millisecond-precision timestamp in
// 2001..2023 (safely before Go's 2s modTimeCutoff and older than any fresh
// generated artifact, and lossless across ext4, APFS, and NTFS).
func epochFromHash(b []byte) time.Time {
	sec := int64(1_000_000_000) + int64(binary.BigEndian.Uint32(b[0:4])%700_000_000)
	msec := int64(binary.BigEndian.Uint16(b[4:6]) % 1000)
	return time.Unix(sec, msec*1_000_000).UTC()
}

func main() {
	out, err := exec.Command("git", "ls-files", "-s", "-z").Output()
	if err != nil {
		fmt.Fprintf(os.Stderr, "stamp: git ls-files: %v\n", err)
		os.Exit(1)
	}

	type fileEntry struct {
		name string
		sha  string
	}
	dirFiles := map[string][]fileEntry{}
	dirSubdirs := map[string]map[string]struct{}{}

	for _, rec := range bytes.Split(out, []byte{0}) {
		if len(rec) == 0 {
			continue
		}
		meta, relBytes, ok := bytes.Cut(rec, []byte{'\t'})
		if !ok {
			continue
		}
		fields := bytes.Fields(meta)
		if len(fields) < 2 {
			continue
		}
		shaHex := string(fields[1])
		shaBytes, err := hex.DecodeString(shaHex)
		if err != nil || len(shaBytes) < 6 {
			continue
		}
		rel := string(relBytes)
		fsPath := filepath.FromSlash(rel)
		info, err := os.Lstat(fsPath)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		t := epochFromHash(shaBytes)
		_ = os.Chtimes(fsPath, t, t)

		d := path.Dir(rel)
		dirFiles[d] = append(dirFiles[d], fileEntry{name: path.Base(rel), sha: shaHex})
		for d != "." && d != "/" {
			parent := path.Dir(d)
			if dirSubdirs[parent] == nil {
				dirSubdirs[parent] = map[string]struct{}{}
			}
			dirSubdirs[parent][path.Base(d)] = struct{}{}
			if _, ok := dirFiles[parent]; !ok {
				dirFiles[parent] = nil
			}
			d = parent
		}
	}

	dirs := make([]string, 0, len(dirFiles))
	for d := range dirFiles {
		dirs = append(dirs, d)
	}
	sort.Slice(dirs, func(i, j int) bool {
		ci, cj := strings.Count(dirs[i], "/"), strings.Count(dirs[j], "/")
		if ci != cj {
			return ci > cj
		}
		return dirs[i] > dirs[j]
	})

	for _, d := range dirs {
		h := sha256.New()
		files := dirFiles[d]
		sort.Slice(files, func(i, j int) bool { return files[i].name < files[j].name })
		for _, f := range files {
			fmt.Fprintf(h, "f:%s:%s\n", f.name, f.sha)
		}
		if subs := dirSubdirs[d]; len(subs) > 0 {
			names := make([]string, 0, len(subs))
			for s := range subs {
				names = append(names, s)
			}
			sort.Strings(names)
			for _, s := range names {
				fmt.Fprintf(h, "d:%s\n", s)
			}
		}
		sum := h.Sum(nil)
		t := epochFromHash(sum)
		_ = os.Chtimes(filepath.FromSlash(d), t, t)
	}
}
