//go:build windows && (amd64 || arm64)

package windows

import (
	"os"
	"path/filepath"
	"testing"
)

// Every user's folder the shell knows is an absolute directory, and a
// kind it doesn't know is "".
func TestKnownFolder(t *testing.T) {
	for kind := range knownFolders {
		p := KnownFolder(kind)
		if p == "" || !filepath.IsAbs(p) {
			t.Errorf("%s: %q", kind, p)
			continue
		}
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			t.Errorf("%s: %q is not a directory", kind, p)
		}
	}
	if p := KnownFolder("attic"); p != "" {
		t.Errorf("an unknown kind: %q", p)
	}
}
