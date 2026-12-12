package ui

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestLinksNoHTTP checks that package ui links no HTTP stack on any
// desktop: apps that keep the network out of their own packages check
// what those link, and a UI package that brings net/http and crypto/tls
// fails that, though it connects to nothing. On Linux it links the
// backend, for the bridge to assistive technology (access_linux.go).
func TestLinksNoHTTP(t *testing.T) {
	for _, goos := range []string{"darwin", "linux", "windows"} {
		cmd := exec.Command("go", "list", "-deps", ".")
		cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH=amd64", "CGO_ENABLED=0")
		cmd.Stderr = os.Stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("go list for %s: %v", goos, err)
		}
		for _, p := range strings.Fields(string(out)) {
			if p == "net/http" || p == "crypto/tls" {
				t.Errorf("on %s, package ui links %s", goos, p)
			}
		}
	}
}
