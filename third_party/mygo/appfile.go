package mygo

import (
	"encoding/base64"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

// Windows refuses to replace or delete a file that another program has
// open without sharing its deletion, as Go opens files, and antivirus
// software and indexers do while they scan new files; and it refuses to
// open a file while it is being replaced. The app's own files (window
// states, recovery copies, recent documents) are replaced in place, so
// their renames and reads retry for a few seconds while Windows reports
// them in use, rather than lose what they hold. The app's own reads share
// the file's deletion (readShared) and its replaces rename with POSIX
// semantics (renameOver), so that a goroutine reading an app file never
// keeps another from saving it.

// rename renames a file of the app, retrying while Windows reports it in
// use.
func rename(from, to string) error {
	return retryInUse(func() error { return os.Rename(from, to) })
}

// replaceAppFile renames from over to, its sibling, retrying while
// Windows reports it in use: a read by readAppFile does not, only another
// program holding to open without sharing its deletion.
func replaceAppFile(from, to string) error {
	return retryInUse(func() error { return renameOver(from, to) })
}

// readAppFile reads a file of the app, retrying while Windows reports it
// in use, or reports it missing while it is being replaced: Windows can
// fail to open the name for a moment while a rename replaces the file.
func readAppFile(path string) (data []byte, err error) {
	read := func() error {
		data, err = readShared(path)
		return err
	}
	for i := 1; ; i++ {
		err = retryInUse(read)
		if i == 5 || runtime.GOOS != "windows" || !errors.Is(err, fs.ErrNotExist) {
			return data, err
		}
		if !beingReplaced(path) {
			// A replace that finished since the read left the file in place.
			err = retryInUse(read)
			return data, err
		}
		time.Sleep(time.Duration(i) * 10 * time.Millisecond)
	}
}

// beingReplaced reports whether path is being replaced: writeAppFile's
// temporary sibling (createSibling) stays in place until its rename is
// done.
func beingReplaced(path string) bool {
	dir, base := filepath.Split(path)
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if name := e.Name(); strings.HasPrefix(name, "."+base+".") && strings.HasSuffix(name, ".tmp") {
			return true
		}
	}
	return false
}

func retryInUse(f func() error) error {
	for i := 1; ; i++ {
		err := f()
		if err == nil || i == 10 || runtime.GOOS != "windows" ||
			// ERROR_SHARING_VIOLATION, or ERROR_ACCESS_DENIED for a file
			// being deleted or replaced, or a directory holding an open file.
			!errors.Is(err, syscall.Errno(32)) && !errors.Is(err, syscall.Errno(5)) {
			return err
		}
		inUseWait(i)
	}
}

// inUseWait waits before the ith retry of what Windows reported in use;
// tests replace it.
var inUseWait = func(i int) { time.Sleep(time.Duration(i) * 100 * time.Millisecond) }

// nameToJSON returns a file name as a string of JSON can hold it, for the
// app's own files and what it hands to its first instance; nameFromJSON
// returns the name again. On Linux names are any bytes, as those in an
// archive packed on a Chinese or Japanese Windows, and JSON refuses all of
// a value for one string that is not UTF-8: such a name is its bytes in
// base64 after a NUL, which no name has.
func nameToJSON(name string) string {
	if utf8.ValidString(name) {
		return name
	}
	return "\x00" + base64.StdEncoding.EncodeToString([]byte(name))
}

func nameFromJSON(s string) string {
	if b, ok := strings.CutPrefix(s, "\x00"); ok {
		if name, err := base64.StdEncoding.DecodeString(b); err == nil {
			return string(name)
		}
	}
	return s
}

// eachName returns names, each as f returns it.
func eachName(names []string, f func(string) string) []string {
	list := make([]string, len(names))
	for i, name := range names {
		list[i] = f(name)
	}
	return list
}
