//go:build !mygo_devbrowser && !js

package mygo

import (
	"os"
	"os/exec"
	"testing"
)

// TestDevBrowserTagged runs the tests of the browser tabs of `mygo dev`
// (devbrowser_test.go), which only builds with its tag have, so that
// go test ./... covers them.
func TestDevBrowserTagged(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the package again with the tag")
	}
	cmd := exec.Command("go", "test", "-count=1", "-tags", "mygo_devbrowser", "-run", "DevBrowser", ".")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go test -tags mygo_devbrowser: %v\n%s", err, out)
	}
}
