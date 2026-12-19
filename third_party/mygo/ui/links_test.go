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
		for p := range strings.FieldsSeq(string(out)) {
			if p == "net/http" || p == "crypto/tls" {
				t.Errorf("on %s, package ui links %s", goos, p)
			}
		}
	}
}

// TestBackendsImportNoHTTP checks that the desktops' backends do not import
// net/http, of which they would need only http.Header and constants: it
// costs an app that serves nothing over HTTP about 1 MB. Package mygo and
// golang.org/x/net/publicsuffix (through internal/contentrules) still do.
func TestBackendsImportNoHTTP(t *testing.T) {
	for _, goos := range []string{"darwin", "linux", "windows"} {
		cmd := exec.Command("go", "list", "-f", `{{join .Imports "\n"}}`, "../internal/"+goos)
		cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH=amd64", "CGO_ENABLED=0")
		cmd.Stderr = os.Stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("go list for %s: %v", goos, err)
		}
		for p := range strings.FieldsSeq(string(out)) {
			if p == "net/http" {
				t.Errorf("the backend internal/%s imports net/http", goos)
			}
		}
	}
}
