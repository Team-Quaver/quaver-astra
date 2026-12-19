package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// The bundle path is removed and recreated by buildApp, so a config
// name holding separators must not let it climb out of its directory.
func TestIOSBundlePathStaysInDir(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"../../pwned", `..\pwned`, "a/b", "My App"} {
		bundle := iosBundlePath(dir, &Config{Name: name})
		rel, err := filepath.Rel(dir, bundle)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			t.Errorf("name %q: bundle %q escapes %q", name, bundle, dir)
		}
		if filepath.Dir(bundle) != dir {
			t.Errorf("name %q: bundle %q is not directly in %q", name, bundle, dir)
		}
	}
	if got := iosBundlePath(dir, &Config{Name: "My App"}); got != filepath.Join(dir, "My App.app") {
		t.Errorf("a plain name: bundle %q, want %q", got, filepath.Join(dir, "My App.app"))
	}
	if got := iosBundlePath(dir, &Config{}); got != filepath.Join(dir, "app.app") {
		t.Errorf("an empty name: bundle %q, want %q", got, filepath.Join(dir, "app.app"))
	}
}
