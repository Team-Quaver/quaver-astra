//go:build !js

package mygo

import (
	"runtime"
	"testing"
)

// TestPathReturnsUserHomeDirError ensures home-dependent paths propagate UserHomeDir errors.
func TestPathReturnsUserHomeDirError(t *testing.T) {
	t.Setenv("HOME", "")
	if runtime.GOOS == "windows" {
		t.Setenv("USERPROFILE", "")
	}
	if runtime.GOOS == "linux" {
		t.Setenv("XDG_CONFIG_HOME", "")
	}

	if runtime.GOOS == "darwin" {
		t.Chdir(t.TempDir())
	}

	for _, name := range []PathName{PathHome, PathMusic, PathDownloads} {
		t.Run(string(name), func(t *testing.T) {
			App.mu.Lock()
			old := App.paths[name]
			App.mu.Unlock()
			App.SetPath(name, "")
			t.Cleanup(func() { App.SetPath(name, old) })
			path, err := App.Path(name)
			if path != "" || err == nil {
				t.Errorf("path=%q, err=%v", path, err)
			}
		})
	}
	if runtime.GOOS == "darwin" {
		App.mu.Lock()
		old := App.paths[PathLogs]
		App.mu.Unlock()
		App.SetPath(PathLogs, "")
		t.Cleanup(func() { App.SetPath(PathLogs, old) })
		path, err := App.Path(PathLogs)
		if path != "" || err == nil {
			t.Errorf("path=%q, err=%v", path, err)
		}
	}

	for _, name := range []PathName{PathTemp, PathExe} {
		path, err := App.Path(name)
		if path == "" || err != nil {
			t.Errorf("%s path=%q, err=%v", name, path, err)
		}
	}
}
