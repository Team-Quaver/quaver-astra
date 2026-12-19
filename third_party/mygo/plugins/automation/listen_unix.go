//go:build unix && !mygo_noinspector

package automation

import (
	"net"
	"os"
	"path/filepath"
)

// listenPrivate makes the socket readable and writable by the user alone,
// from the start: it is made in a directory of its own, which only the
// user can enter, and moved to path once its mode leaves the others out.
// The process's umask, which the files the app's goroutines make at the
// same time would share, is left alone.
func listenPrivate(path string) (net.Listener, error) {
	dir, err := os.MkdirTemp(filepath.Dir(path), ".ma")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	tmp := filepath.Join(dir, "s")
	l, err := net.Listen("unix", tmp)
	if err != nil {
		return nil, err
	}
	ul := l.(*net.UnixListener)
	// Closed, it removes the socket where it ends up, not where it was made.
	ul.SetUnlinkOnClose(false)
	if err := os.Chmod(tmp, 0o600); err != nil {
		ul.Close()
		return nil, err
	}
	if err := os.Rename(tmp, path); err != nil {
		ul.Close()
		return nil, err
	}
	return &unlinking{ul, path}, nil
}
