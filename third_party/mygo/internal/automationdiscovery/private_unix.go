//go:build unix

package automationdiscovery

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
)

func socketPath(base string, create bool) (string, error) {
	path := base + ".sock"
	if runtime.GOOS == "darwin" && len(path) >= 104 || runtime.GOOS == "linux" && len(path) >= 108 {
		dir, err := privateDir(fmt.Sprintf("/tmp/mygo-automation-%d", os.Geteuid()), create)
		if err != nil {
			return "", err
		}
		path = filepath.Join(dir, filepath.Base(path))
	}
	return path, nil
}

func mkdirPrivate(dir string) error {
	return os.MkdirAll(dir, 0o700)
}

func private(_ string, fi os.FileInfo) bool {
	return fi.Mode().Perm() == 0o700 && fi.Sys().(*syscall.Stat_t).Uid == uint32(os.Geteuid())
}
