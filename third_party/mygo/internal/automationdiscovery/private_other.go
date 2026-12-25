//go:build !unix && !windows

package automationdiscovery

import "os"

// Discovery is available on desktops only.
func mkdirPrivate(dir string) error    { return os.MkdirAll(dir, 0o700) }
func private(string, os.FileInfo) bool { return false }
