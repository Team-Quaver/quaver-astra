//go:build ignore

// trim leaves in Go's build cache only what the job used, before main's
// jobs save it for the next runs: restored from the last save and saved
// again, it would otherwise keep what every commit of the last five days
// built (the go command trims entries unused for five days). The go
// command dates an entry it uses an hour or more old to now, so one used
// since the job set MYGO_GOCACHE_SINCE (Unix seconds) is no older than an
// hour before then.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func main() {
	since, err := strconv.ParseInt(os.Getenv("MYGO_GOCACHE_SINCE"), 10, 64)
	if err != nil {
		fmt.Fprintln(os.Stderr, "trim: MYGO_GOCACHE_SINCE is not set: keeping the cache whole")
		return
	}
	out, err := exec.Command("go", "env", "GOCACHE").Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, "trim:", err)
		os.Exit(1)
	}
	dir := strings.TrimSpace(string(out))
	cutoff := time.Unix(since, 0).Add(-time.Hour - time.Minute)
	dirs, _ := filepath.Glob(filepath.Join(dir, "[0-9a-f][0-9a-f]"))
	var kept, removed int
	var freed int64
	for _, d := range dirs {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range entries {
			info, err := e.Info()
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			if info.ModTime().Before(cutoff) {
				if os.Remove(filepath.Join(d, e.Name())) == nil {
					removed++
					freed += info.Size()
				}
			} else {
				kept++
			}
		}
	}
	fmt.Printf("trim: kept %d entries, removed %d (%d MB)\n", kept, removed, freed>>20)
}
